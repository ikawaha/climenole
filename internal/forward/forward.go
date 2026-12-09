// Package forward runs a command of the user on the notifications of some
// levels while the user is away from the Mac, so that the command sends them
// on, as to a phone (ntfy, Pushover, a webhook of Slack). climenole knows no
// service: the command does.
//
// The command is run by /bin/sh -c (PowerShell on Windows), one at a time
// and in order, with the notification in environment variables
// (CLIMENOLE_TITLE and others), never in the command line.
package forward

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ikawaha/climenole/internal/service"
)

// Timeout is how long the command may run.
const Timeout = time.Minute

// waitDelay is how long the command has, after it is killed for the timeout,
// to close its output.
const waitDelay = 5 * time.Second

// waiting is how many notifications may wait for the command.
const waiting = 100

// maxOutput is how much of the output of the command goes to the log.
const maxOutput = 2048

// Rule is when and how notifications are forwarded.
type Rule struct {
	// Command is the command line run by /bin/sh -c; "" forwards nothing.
	Command string
	// Levels are the levels forwarded.
	Levels []string
	// Away is how long the Mac must not have been used for a notification
	// to be forwarded; 0 forwards it always.
	Away time.Duration
}

// Vars are the environment variables the command reads the notification
// from.
var Vars = []string{
	"CLIMENOLE_ID", "CLIMENOLE_LEVEL", "CLIMENOLE_TITLE", "CLIMENOLE_MESSAGE", "CLIMENOLE_TODO", "CLIMENOLE_SOURCE", "CLIMENOLE_AT",
}

// Forwarder forwards notifications by the rule it has.
type Forwarder struct {
	rule  atomic.Pointer[Rule]
	queue chan service.Notice
	// idle is how long the Mac has not been used; replaced in the tests.
	idle func() (time.Duration, error)
	// done is called after each notification taken from the queue, with
	// whether the command ran; for the tests.
	done func(n service.Notice, ran bool)
}

// New makes a Forwarder with no rule: it forwards nothing until SetRule.
func New() *Forwarder {
	f := &Forwarder{queue: make(chan service.Notice, waiting), idle: IdleTime}
	f.rule.Store(&Rule{})
	return f
}

// SetRule changes the rule, also of the notifications waiting.
func (f *Forwarder) SetRule(r Rule) {
	r.Levels = slices.Clone(r.Levels)
	f.rule.Store(&r)
}

// Rule is the rule now.
func (f *Forwarder) Rule() Rule { return *f.rule.Load() }

// Start runs the command on the notifications given, one at a time and in
// order, until ctx ends.
func (f *Forwarder) Start(ctx context.Context) {
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case n := <-f.queue:
				ran := f.handle(ctx, n)
				if f.done != nil {
					f.done(n, ran)
				}
			}
		}
	}()
}

// Wrap is p that also gives the forwarder each notification it tells.
// Notifications not told, as while muted or quiet, are not forwarded.
func (f *Forwarder) Wrap(p service.Presenter) service.Presenter {
	return presenter{p: p, f: f}
}

type presenter struct {
	p service.Presenter
	f *Forwarder
}

func (w presenter) Present(ctx context.Context, n service.Notice) []string {
	told := w.p.Present(ctx, n)
	w.f.Forward(n)
	return told
}

// Forward puts n in the queue when its level is forwarded. Whether the user
// is away is told when its turn comes. It tells false when n is not taken.
func (f *Forwarder) Forward(n service.Notice) bool {
	r := f.rule.Load()
	if r.Command == "" || !slices.Contains(r.Levels, n.Level) {
		return false
	}
	select {
	case f.queue <- n:
		return true
	default:
		slog.Warn("forward: too many notifications wait; this one is not forwarded", "id", n.ID)
		return false
	}
}

// handle runs the command on n if the rule still says so, and tells whether
// it ran.
func (f *Forwarder) handle(ctx context.Context, n service.Notice) bool {
	r := f.rule.Load()
	if r.Command == "" || !slices.Contains(r.Levels, n.Level) {
		return false
	}
	if r.Away > 0 {
		idle, err := f.idle()
		switch {
		case err != nil:
			// Better told twice than not at all.
			slog.Warn("forward: cannot tell whether the user is away; forwarded", "err", err)
		case idle < r.Away:
			return false
		}
	}
	run(ctx, r.Command, n)
	return true
}

// shellCommand runs line by /bin/sh -c, or by PowerShell on Windows. Not by
// cmd /C there: cmd puts the values of %VARIABLES% into the line before it
// reads it, so that a message with & would run a command of its own;
// PowerShell does not with $env:VARIABLES.
func shellCommand(ctx context.Context, line string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		return exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", line)
	}
	return exec.CommandContext(ctx, "/bin/sh", "-c", line)
}

// Env is the environment variables of the command on n.
func Env(n service.Notice) []string {
	return []string{
		"CLIMENOLE_ID=" + strconv.FormatInt(n.ID, 10),
		"CLIMENOLE_LEVEL=" + n.Level,
		"CLIMENOLE_TITLE=" + n.Title,
		"CLIMENOLE_MESSAGE=" + n.Message,
		"CLIMENOLE_TODO=" + n.Todo,
		"CLIMENOLE_SOURCE=" + n.Source,
		"CLIMENOLE_AT=" + n.At.Format(time.RFC3339),
	}
}

// run runs line on n in the home directory. It is not tried again when it
// fails; the log tells of it.
func run(ctx context.Context, line string, n service.Notice) {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	cmd := shellCommand(ctx, line)
	cmd.WaitDelay = waitDelay
	if home, err := os.UserHomeDir(); err == nil {
		cmd.Dir = home
	}
	// Variables of the same names the process has (as a climenole run by a
	// test) are not the notification's.
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.Contains(Vars, name)
	})
	cmd.Env = append(env, Env(n)...)
	out := &headWriter{max: maxOutput}
	cmd.Stdout, cmd.Stderr = out, out
	start := time.Now()
	err := cmd.Run()
	attrs := []any{"id", n.ID, "level", n.Level, "took", time.Since(start).Round(time.Millisecond)}
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		slog.Warn("forward: the command timed out", append(attrs, "timeout", Timeout, "output", out.String())...)
	case err != nil:
		slog.Warn("forward: the command failed", append(attrs, "err", err, "output", out.String())...)
	default:
		slog.Info("forward: forwarded", attrs...)
	}
}

// headWriter keeps the first max bytes written to it.
type headWriter struct {
	buf bytes.Buffer
	max int
	cut bool
}

func (w *headWriter) Write(p []byte) (int, error) {
	room := w.max - w.buf.Len()
	if len(p) > room {
		w.cut = true
	}
	if room > 0 {
		w.buf.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

func (w *headWriter) String() string {
	if w.cut {
		return w.buf.String() + "..."
	}
	return w.buf.String()
}
