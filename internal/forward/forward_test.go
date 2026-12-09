package forward

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ikawaha/climenole/internal/service"
)

// start makes a forwarder whose idle time is idle, and a channel on which
// each notification taken from the queue comes with whether it ran.
func start(t *testing.T, idle func() (time.Duration, error)) (*Forwarder, chan bool) {
	t.Helper()
	f := New()
	f.idle = idle
	done := make(chan bool, 10)
	f.done = func(_ service.Notice, ran bool) { done <- ran }
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	f.Start(ctx)
	return f, done
}

func wait(t *testing.T, done chan bool) bool {
	t.Helper()
	select {
	case ran := <-done:
		return ran
	case <-time.After(10 * time.Second):
		t.Fatal("timed out")
		return false
	}
}

// envCommand is a command that writes the variables of the notification
// to out, by the shell of the system.
func envCommand(out string) string {
	if runtime.GOOS == "windows" {
		return `[IO.File]::WriteAllText('` + out + `', ($env:CLIMENOLE_ID, $env:CLIMENOLE_LEVEL, $env:CLIMENOLE_TITLE, $env:CLIMENOLE_MESSAGE, $env:CLIMENOLE_SOURCE, $env:CLIMENOLE_AT) -join '|')`
	}
	return `printf '%s|%s|%s|%s|%s|%s' "$CLIMENOLE_ID" "$CLIMENOLE_LEVEL" "$CLIMENOLE_TITLE" "$CLIMENOLE_MESSAGE" "$CLIMENOLE_SOURCE" "$CLIMENOLE_AT" > ` + out
}

// ok is a command that does nothing and succeeds.
var ok = map[bool]string{true: "exit 0", false: "true"}[runtime.GOOS == "windows"]

func idleFor(d time.Duration) func() (time.Duration, error) {
	return func() (time.Duration, error) { return d, nil }
}

func TestForwardEnv(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out")
	t.Setenv("CLIMENOLE_TITLE", "from the process") // not the notification's
	f, done := start(t, idleFor(time.Hour))
	f.SetRule(Rule{
		Command: envCommand(out),
		Levels:  []string{service.Attention},
		Away:    5 * time.Minute,
	})
	at := time.Date(2026, 12, 8, 22, 0, 0, 0, time.UTC)
	// A message that would do harm in a command line does not.
	n := service.Notice{ID: 7, Level: service.Attention, Title: "Waiting", Message: "it's $(rm -rf ~) `x`", Source: "climenole", At: at}
	if !f.Forward(n) {
		t.Fatal("not taken")
	}
	if !wait(t, done) {
		t.Fatal("not run")
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	want := "7|attention|Waiting|it's $(rm -rf ~) `x`|climenole|2026-12-08T22:00:00Z"
	if string(b) != want {
		t.Errorf("got %q, want %q", b, want)
	}
}

func TestForwardRule(t *testing.T) {
	var idle time.Duration
	var idleErr error
	f, done := start(t, func() (time.Duration, error) { return idle, idleErr })
	attention := service.Notice{Level: service.Attention}

	if f.Forward(attention) {
		t.Error("taken with no rule")
	}
	f.SetRule(Rule{Command: ok, Levels: []string{service.Error, service.Attention}, Away: 5 * time.Minute})
	if f.Forward(service.Notice{Level: service.Info}) {
		t.Error("info taken")
	}

	idle = time.Minute // at the Mac
	f.Forward(attention)
	if wait(t, done) {
		t.Error("run while the user is at the Mac")
	}

	idle = 10 * time.Minute // away
	f.Forward(attention)
	if !wait(t, done) {
		t.Error("not run while the user is away")
	}

	idleErr = errors.New("no ioreg") // not known: forwarded
	f.Forward(attention)
	if !wait(t, done) {
		t.Error("not run when the idle time is not known")
	}

	idleErr = nil
	idle = 0
	f.SetRule(Rule{Command: ok, Levels: []string{service.Attention}}) // always
	f.Forward(attention)
	if !wait(t, done) {
		t.Error("not run with no away")
	}
}

// fakePresenter tells every notice on the notification center.
type fakePresenter struct{ got []service.Notice }

func (p *fakePresenter) Present(_ context.Context, n service.Notice) []string {
	p.got = append(p.got, n)
	return []string{service.Notification}
}

func TestWrap(t *testing.T) {
	f, done := start(t, idleFor(time.Hour))
	f.SetRule(Rule{Command: ok, Levels: []string{service.Attention}})
	inner := &fakePresenter{}
	p := f.Wrap(inner)
	told := p.Present(context.Background(), service.Notice{Level: service.Attention})
	if len(told) != 1 || len(inner.got) != 1 {
		t.Errorf("told %v, inner %v", told, inner.got)
	}
	if !wait(t, done) {
		t.Error("not forwarded")
	}
}

func TestParseIdle(t *testing.T) {
	d, err := parseIdle([]byte(`  |   "HIDIdleTime" = 62314725875` + "\n"))
	if err != nil || d != 62314725875*time.Nanosecond {
		t.Errorf("%v, %v", d, err)
	}
	if _, err := parseIdle([]byte("nothing")); err == nil || !strings.Contains(err.Error(), "HIDIdleTime") {
		t.Errorf("err %v", err)
	}
}

func TestIdleTime(t *testing.T) {
	d, err := IdleTime()
	if errors.Is(err, errors.ErrUnsupported) {
		t.Skip(err)
	}
	if err != nil || d < 0 {
		t.Errorf("%v, %v", d, err)
	}
}
