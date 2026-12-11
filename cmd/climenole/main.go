// Command climenole is the flapper of Claude: it taps the user on the
// shoulder when Claude tells it to, by MCP (the notify tool) or by a hook of
// Claude Code.
//
//	climenole serve            serve without the app (notification center, sound, voice)
//	climenole send MESSAGE     send a notification
//	climenole hook             tell the event of a hook of Claude Code (stdin): send, or acknowledge
//	climenole ack ID|-source S acknowledge notifications
//	climenole snooze ID MIN    tell a notification again after minutes
//	climenole quiet [DUR|off]  make the notifications quiet for a while, end it, or tell
//	climenole mcp [-add]       print (or run) the command that registers climenole with Claude Code
//	climenole config [-init]   check the config (~/.config/climenole/config.yaml) and print how each level is told
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ikawaha/climenole/internal/config"
	"github.com/ikawaha/climenole/internal/forward"
	"github.com/ikawaha/climenole/internal/present"
	"github.com/ikawaha/climenole/internal/server"
	"github.com/ikawaha/climenole/internal/service"
)

const usage = `climenole: the flapper of Claude

Usage:
  climenole serve [-addr ADDR]           serve without the app: notification center, sound, voice
  climenole send [flags] MESSAGE         send a notification (-repeat-every MIN -repeat-for MIN: until acknowledged)
  climenole hook [flags]                 tell the event of a hook of Claude Code, read from stdin
  climenole ack ID | -source SOURCE      acknowledge a notification, or all the open ones of a source
  climenole snooze ID MINUTES            tell a notification again after minutes
  climenole quiet [DURATION | off]       make the notifications quiet for a while (90, 1h30m), end it (off), or tell whether they are
  climenole mcp [-add] [-scope SCOPE]    print (or run) the command that registers climenole with Claude Code
  climenole config [-init]               check the config and print how each level is told; -init writes an example

The address is 127.0.0.1:7320, or CLIMENOLE_ADDR.
The config is $XDG_CONFIG_HOME/climenole/config.yaml (~/.config), or CLIMENOLE_CONFIG.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch cmd, args := os.Args[1], os.Args[2:]; cmd {
	case "serve":
		err = cmdServe(args)
	case "send":
		err = cmdSend(args)
	case "hook":
		cmdHook(args, os.Stdin)
	case "ack":
		err = cmdAck(args)
	case "snooze":
		err = cmdSnooze(args)
	case "quiet":
		err = cmdQuiet(args, os.Stdout)
	case "mcp":
		err = cmdMCP(args)
	case "config":
		err = cmdConfig(args, os.Stdout)
	case "help", "-h", "--help":
		fmt.Print(usage)
	default:
		err = fmt.Errorf("unknown command %q\n\n%s", cmd, usage)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "climenole:", err)
		os.Exit(1)
	}
}

// addr is the address of climenole.
func addr() string {
	if a := os.Getenv("CLIMENOLE_ADDR"); a != "" {
		return a
	}
	return server.DefaultAddr
}

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	a := fs.String("addr", addr(), "address to listen on (loopback only)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	l, err := server.Listen(*a)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	fw := forward.New()
	fw.Start(ctx)
	svc := service.New(fw.Wrap(&present.Headless{}))
	path, err := config.Path()
	if err != nil {
		return err
	}
	config.Watch(ctx, path, config.WatchInterval,
		func(c *config.Config) {
			svc.SetStyles(c.Styles(service.DefaultStyles()))
			svc.SetQuietTurn(c.QuietTurn())
			svc.SetStallAfter(c.StallAfter())
			fw.SetRule(c.ForwardRule())
			slog.Info("config applied", "path", path)
		},
		func(err error) { slog.Error("config not applied; the one before stays", "err", err) })
	slog.Info("climenole serves", "mcp", "http://"+*a+"/mcp")
	return server.Serve(ctx, l, server.New(svc, *a))
}

// stringsFlag is a flag that may be given more than once.
type stringsFlag []string

func (s *stringsFlag) String() string { return strings.Join(*s, ",") }
func (s *stringsFlag) Set(v string) error {
	for _, x := range strings.Split(v, ",") {
		if x = strings.TrimSpace(x); x != "" {
			*s = append(*s, x)
		}
	}
	return nil
}

// sendPayload is the body of POST /api/notifications.
type sendPayload struct {
	Message  string   `json:"message"`
	Title    string   `json:"title,omitempty"`
	Level    string   `json:"level,omitempty"`
	Source   string   `json:"source,omitempty"`
	Channels []string `json:"channels,omitempty"`
	Sound    string   `json:"sound,omitempty"`
	Repeat   *repeat  `json:"repeat,omitempty"`
	App      string   `json:"app,omitempty"`
	Todo     string   `json:"todo,omitempty"`
	Branch   string   `json:"branch,omitempty"`
	Terminal string   `json:"terminal,omitempty"`
	Session  string   `json:"session,omitempty"`
}

// repeat is the repeat of a notification.
type repeat struct {
	EveryMinutes int `json:"every_minutes"`
	ForMinutes   int `json:"for_minutes"`
}

func cmdSend(args []string) error {
	fs := flag.NewFlagSet("send", flag.ContinueOnError)
	var p sendPayload
	var channels stringsFlag
	fs.StringVar(&p.Title, "title", "", "title")
	fs.StringVar(&p.Level, "level", "info", "info, success, warning, error or attention")
	fs.StringVar(&p.Source, "source", "", "what it is about, such as the name of the project")
	fs.Var(&channels, "channel", "notification, banner, flash, sound or speech; may be repeated or comma separated")
	fs.StringVar(&p.Sound, "sound", "", "a sound of the system (Glass, Ping, Basso, ...)")
	fs.StringVar(&p.Todo, "todo", "", "what the user is asked to do, which heads the item in the TODO list")
	fs.StringVar(&p.Branch, "branch", "", "the git branch of the session, shown with -source")
	fs.StringVar(&p.Terminal, "terminal", "", "where the session runs in its terminal app, to go back to on a click (herdr:<terminal>, tty:<device>)")
	fs.StringVar(&p.App, "app", "", "the bundle identifier of the app brought to the front when the notification is clicked (com.apple.Terminal)")
	every := fs.Int("repeat-every", 0, "tell it again every this many minutes until it is acknowledged (with -repeat-for)")
	span := fs.Int("repeat-for", 0, "minutes after which it is no longer told again")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if (*every == 0) != (*span == 0) {
		return errors.New("send: give both -repeat-every and -repeat-for")
	}
	if *every > 0 {
		p.Repeat = &repeat{EveryMinutes: *every, ForMinutes: *span}
	}
	p.Message = strings.Join(fs.Args(), " ")
	if p.Message == "" {
		return errors.New("send: no message")
	}
	p.Channels = channels
	return post(p, 5*time.Second)
}

// post sends p to climenole.
func post(p sendPayload, timeout time.Duration) error {
	return postJSON("/api/notifications", p, timeout, nil)
}

// postJSON posts in as JSON to the path of climenole, and decodes the
// response into out unless it is nil.
func postJSON(path string, in any, timeout time.Duration, out any) error {
	b, err := json.Marshal(in)
	if err != nil {
		return err
	}
	c := &http.Client{Timeout: timeout}
	res, err := c.Post("http://"+addr()+path, "application/json", bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("climenole does not answer at %s (is the app or `climenole serve` running?): %w", addr(), err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("%s: %s", res.Status, strings.TrimSpace(string(body)))
	}
	if out != nil {
		return json.Unmarshal(body, out)
	}
	return nil
}

// hookInput is what Claude Code gives a hook on stdin; only the fields
// climenole uses.
type hookInput struct {
	HookEventName    string `json:"hook_event_name"`
	Message          string `json:"message"`
	NotificationType string `json:"notification_type"`
	Cwd              string `json:"cwd"`
	StopHookActive   bool   `json:"stop_hook_active"`
	ToolName         string `json:"tool_name"`
	SessionID        string `json:"session_id"`
	// ProjectDir is CLAUDE_PROJECT_DIR, which Claude Code gives its
	// hooks: the directory the session started in.
	ProjectDir string `json:"-"`
}

// dir is the directory the source and the branch of the session come
// from: the one it started in, so that a cd of Claude in the middle of the
// session (into a sub directory, or another repository) does not make it
// another session. The working directory when it is not known.
func (in hookInput) dir() string {
	if in.ProjectDir != "" {
		return in.ProjectDir
	}
	return in.Cwd
}

// cmdHook tells climenole the event of a hook of Claude Code. Notification
// (Claude asks for a permission or waits for input) is sent as attention,
// Stop (Claude finished its answer) as success, SubagentStop as info.
// UserPromptSubmit (the user answered) and PostToolUse (a tool ran, as after
// the user gave a permission) acknowledge the open notifications of the
// session, by its source. SessionEnd acknowledges them too, and the session
// is listed no more. It never fails, so that the hook never stops
// Claude: it only tells on stderr what went wrong.
func cmdHook(args []string, stdin io.Reader) {
	fs := flag.NewFlagSet("hook", flag.ContinueOnError)
	level := fs.String("level", "", "level, instead of the one of the event")
	message := fs.String("message", "", "message, instead of the one of the event")
	var channels stringsFlag
	fs.Var(&channels, "channel", "channels, instead of the ones of the level")
	if err := fs.Parse(args); err != nil {
		return
	}
	var in hookInput
	if err := json.NewDecoder(io.LimitReader(stdin, 1<<20)).Decode(&in); err != nil && !errors.Is(err, io.EOF) {
		fmt.Fprintln(os.Stderr, "climenole hook: read the input:", err)
	}
	in.ProjectDir = os.Getenv("CLAUDE_PROJECT_DIR")
	a := hookAction(in)
	if a.ended != "" {
		body := map[string]string{"source": a.ended, "session": a.session}
		if err := postJSON("/api/sessions/ended", body, 2*time.Second, nil); err != nil {
			fmt.Fprintln(os.Stderr, "climenole hook:", err)
		}
		return
	}
	if a.started != "" {
		body := map[string]string{"source": a.started}
		if a.session != "" {
			body["session"] = a.session
		}
		if err := postJSON("/api/sessions/tool-started", body, 2*time.Second, nil); err != nil {
			fmt.Fprintln(os.Stderr, "climenole hook:", err)
		}
		return
	}
	if a.ack != "" {
		// Where the session runs, as with a notification: known again soon
		// after a restart of the app.
		body := map[string]any{"source": a.ack}
		if a.session != "" {
			body["session"] = a.session
		}
		if a.toolEnded {
			body["tool_ended"] = true
		}
		if app := terminalApp(os.Getenv); app != "" {
			body["app"] = app
		}
		if branch := gitBranch(in.dir()); branch != "" {
			body["branch"] = branch
		}
		if terminal := sessionTerminal(os.Getenv, ancestorTTY); terminal != "" {
			body["terminal"] = terminal
		}
		if err := postJSON("/api/notifications/ack", body, 2*time.Second, nil); err != nil {
			fmt.Fprintln(os.Stderr, "climenole hook:", err)
		}
		return
	}
	p := a.send
	if p.Message == "" && *message == "" {
		return
	}
	if *level != "" {
		p.Level = *level
	}
	if *message != "" {
		p.Message = *message
	}
	p.Channels = channels
	p.App = terminalApp(os.Getenv)
	p.Branch = gitBranch(in.dir())
	p.Terminal = sessionTerminal(os.Getenv, ancestorTTY)
	if err := post(p, 2*time.Second); err != nil {
		fmt.Fprintln(os.Stderr, "climenole hook:", err)
	}
}

// bundleID is the form of a bundle identifier, as the API takes it.
var bundleID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,254}$`)

// terminalApp is the bundle identifier of the app the hook runs in, which
// macOS gives the processes an app starts in __CFBundleIdentifier: the
// terminal of the session of Claude Code, to bring to the front when its
// notification is clicked. "" when not known.
func terminalApp(getenv func(string) string) string {
	id := getenv("__CFBundleIdentifier")
	if !bundleID.MatchString(id) {
		return ""
	}
	return id
}

// herdrTerminal and ttyDevice are the forms of what sessionTerminal tells,
// as the API takes them.
var (
	herdrTerminal = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	ttyDevice     = regexp.MustCompile(`^/dev/tty[A-Za-z0-9]{1,16}$`)
)

// sessionTerminal is where the session of the hook runs in its terminal
// app, to go back to it on a click: herdr:<terminal> in Herdr, which names
// its terminals in HC_TERMINAL_ID, or else tty:<device>, the terminal
// device of Claude Code, by which Terminal and iTerm2 find their tabs. ""
// when neither is known.
func sessionTerminal(getenv func(string) string, tty func() string) string {
	if id := getenv("HC_TERMINAL_ID"); herdrTerminal.MatchString(id) {
		return "herdr:" + id
	}
	if t := tty(); ttyDevice.MatchString(t) {
		return "tty:" + t
	}
	return ""
}

// ancestorTTY is the terminal device of the nearest of the processes above
// this one that has one: Claude Code, whose hooks run without. "" when none
// has.
func ancestorTTY() string {
	pid := os.Getppid()
	for range 8 {
		if pid <= 1 {
			break
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		out, err := exec.CommandContext(ctx, "ps", "-o", "ppid=,tty=", "-p", strconv.Itoa(pid)).Output()
		cancel()
		if err != nil {
			return ""
		}
		f := strings.Fields(string(out))
		if len(f) != 2 {
			return ""
		}
		if f[1] != "??" && f[1] != "?" {
			return "/dev/" + f[1]
		}
		if pid, err = strconv.Atoi(f[0]); err != nil {
			return ""
		}
	}
	return ""
}

// gitBranch is the git branch checked out in dir, or "" when dir is not in
// a repository, the head is detached, or git takes too long: a hook must
// not keep Claude waiting.
func gitBranch(dir string) string {
	if dir == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--abbrev-ref", "HEAD").Output()
	if err != nil {
		return ""
	}
	b := strings.TrimSpace(string(out))
	if b == "HEAD" || len(b) > 200 {
		return ""
	}
	return b
}

// action is what a hook event does: send a notification, acknowledge the
// open notifications of a source (of the session, when it is known), tell
// that a tool of the session starts, or that the session ended; none for
// an event climenole does not tell of.
type action struct {
	send      sendPayload
	ack       string
	started   string
	ended     string
	session   string
	toolEnded bool
}

// sessionID is the form of the ID of a session, as the API takes it.
var sessionID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// hookAction is the action of a hook event.
func hookAction(in hookInput) action {
	source := ""
	if d := in.dir(); d != "" {
		source = filepath.Base(d)
	}
	session := ""
	if sessionID.MatchString(in.SessionID) {
		session = in.SessionID
	}
	p := sendPayload{Source: source, Session: session}
	switch in.HookEventName {
	case "UserPromptSubmit", "PostToolUse":
		// The tools of climenole are no answer of the user: notify, run by
		// Claude, would acknowledge the very notification it sent.
		if source == "" || strings.HasPrefix(in.ToolName, "mcp__climenole__") {
			return action{}
		}
		return action{ack: source, session: session, toolEnded: in.HookEventName == "PostToolUse"}
	case "PreToolUse":
		// Not an acknowledgement: a PreToolUse hook may ask for a
		// permission at the same time (examples/1password-wait.sh). The
		// tools of climenole are not counted, as their end is not.
		if source == "" || strings.HasPrefix(in.ToolName, "mcp__climenole__") {
			return action{}
		}
		return action{started: source, session: session}
	case "SessionEnd":
		// The session is gone (/exit, /clear, the terminal closed): its
		// TODOs have nobody left to answer them. Without its ID, which
		// session ended is not known.
		if source == "" || session == "" {
			return action{}
		}
		return action{ended: source, session: session}
	case "Notification":
		p.Level = service.Attention
		p.Message = in.Message
		if p.Message == "" {
			p.Message = "Claude is waiting for you"
		}
	case "Stop":
		if in.StopHookActive {
			return action{}
		}
		p.Level, p.Message = service.Success, "Claude finished"
	case "SubagentStop":
		p.Level, p.Message = service.Info, "A subagent finished"
	default:
		p.Level, p.Message = service.Info, in.Message
	}
	return action{send: p}
}

// cmdAck acknowledges a notification by its ID, or the open ones of a
// source.
func cmdAck(args []string) error {
	fs := flag.NewFlagSet("ack", flag.ContinueOnError)
	source := fs.String("source", "", "acknowledge all the open notifications of this source")
	if err := fs.Parse(args); err != nil {
		return err
	}
	body := map[string]any{}
	switch {
	case *source != "" && fs.NArg() == 0:
		body["source"] = *source
	case *source == "" && fs.NArg() == 1:
		id, err := strconv.ParseInt(fs.Arg(0), 10, 64)
		if err != nil {
			return fmt.Errorf("ack: %q is not an ID", fs.Arg(0))
		}
		body["id"] = id
	default:
		return errors.New("ack: give an ID, or -source")
	}
	var res struct {
		Acknowledged []int64 `json:"acknowledged"`
	}
	if err := postJSON("/api/notifications/ack", body, 5*time.Second, &res); err != nil {
		return err
	}
	fmt.Printf("acknowledged %d\n", len(res.Acknowledged))
	return nil
}

// cmdSnooze tells a notification again after minutes.
func cmdSnooze(args []string) error {
	if len(args) != 2 {
		return errors.New("snooze: give an ID and minutes")
	}
	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil {
		return fmt.Errorf("snooze: %q is not an ID", args[0])
	}
	min, err := strconv.Atoi(args[1])
	if err != nil {
		return fmt.Errorf("snooze: %q is not minutes", args[1])
	}
	var res struct {
		SnoozedUntil string `json:"snoozed_until"`
	}
	if err := postJSON(fmt.Sprintf("/api/notifications/%d/snooze", id), map[string]int{"minutes": min}, 5*time.Second, &res); err != nil {
		return err
	}
	fmt.Println("told again at", res.SnoozedUntil)
	return nil
}

func cmdMCP(args []string) error {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	add := fs.Bool("add", false, "run the command instead of printing it; a climenole registered before is replaced")
	scope := fs.String("scope", "user", "scope of the registration: user, project or local")
	if err := fs.Parse(args); err != nil {
		return err
	}
	claudeArgs := []string{"mcp", "add", "--transport", "http", "--scope", *scope, "climenole", "http://" + addr() + "/mcp"}
	if !*add {
		fmt.Println("claude " + strings.Join(claudeArgs, " "))
		return nil
	}
	_ = exec.Command("claude", "mcp", "remove", "--scope", *scope, "climenole").Run()
	cmd := exec.Command("claude", claudeArgs...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

// cmdConfig checks config.yaml and prints how each level is told with it;
// with -init, it writes an example where there is no config yet.
func cmdConfig(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("config", flag.ContinueOnError)
	initialize := fs.Bool("init", false, "write an example config where there is none")
	if err := fs.Parse(args); err != nil {
		return err
	}
	path, err := config.Path()
	if err != nil {
		return err
	}
	if *initialize {
		if _, err := os.Stat(path); err == nil {
			return fmt.Errorf("%s exists already", path)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(config.Example), 0o600); err != nil {
			return err
		}
		fmt.Fprintln(out, "wrote", path)
	}
	c, err := config.Load(path)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	state := "ok"
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		state = "none: the defaults; climenole config -init writes an example"
	}
	fmt.Fprintf(out, "config: %s (%s)\n\n", path, state)
	styles := c.Styles(service.DefaultStyles())
	for _, level := range config.Levels {
		st := styles[level]
		channels := strings.Join(st.Channels, ", ")
		if channels == "" {
			channels = "(none)"
		}
		sound := st.Sound
		if sound == "" || !slices.Contains(st.Channels, service.Sound) {
			sound = "-"
		}
		fmt.Fprintf(out, "%-10s %-16s %-36s %s\n", level, st.Title, channels, sound)
	}
	fmt.Fprintf(out, "\nbanner: %d seconds, on the screen of the %s\n", c.BannerSeconds(), map[string]string{config.ScreenMouse: "mouse pointer", config.ScreenPrimary: "menu bar"}[c.BannerScreen()])
	if q := c.QuietTurn(); q > 0 {
		fmt.Fprintf(out, "hooks: a turn shorter than %s is not told to have finished\n", q)
	} else {
		fmt.Fprintln(out, "hooks: every turn is told to have finished")
	}
	if d := c.StallAfter(); d > 0 {
		fmt.Fprintf(out, "hooks: a session in which nothing moved for %s is told to have stalled\n", d)
	} else {
		fmt.Fprintln(out, "hooks: a session is never told to have stalled")
	}
	switch r := c.ForwardRule(); {
	case r.Command == "":
		fmt.Fprintln(out, "forward: none")
	default:
		when := "always"
		if r.Away > 0 {
			when = fmt.Sprintf("when the Mac has not been used for %s", r.Away)
		}
		fmt.Fprintf(out, "forward: %s, %s\n  %s\n", strings.Join(r.Levels, ", "), when, r.Command)
		if fi, err := os.Stat(path); err == nil && fi.Mode().Perm()&0o077 != 0 {
			fmt.Fprintf(out, "  warning: others may read %s (%s); chmod 600 it if the command holds a secret\n", path, fi.Mode().Perm())
		}
	}
	return nil
}

// quietState is the state of quiet, as /api/quiet tells it.
type quietState struct {
	Muted      bool   `json:"muted"`
	QuietUntil string `json:"quiet_until"`
}

// cmdQuiet makes the notifications quiet for a while (minutes, or a
// duration such as 1h30m), ends it (off), or tells whether they are.
func cmdQuiet(args []string, out io.Writer) error {
	var st quietState
	switch len(args) {
	case 0:
		res, err := (&http.Client{Timeout: 5 * time.Second}).Get("http://" + addr() + "/api/quiet")
		if err != nil {
			return fmt.Errorf("climenole does not answer at %s: %w", addr(), err)
		}
		defer res.Body.Close()
		if err := json.NewDecoder(res.Body).Decode(&st); err != nil {
			return err
		}
	case 1:
		minutes, err := quietMinutes(args[0])
		if err != nil {
			return err
		}
		if err := postJSON("/api/quiet", map[string]int{"minutes": minutes}, 5*time.Second, &st); err != nil {
			return err
		}
	default:
		return errors.New("quiet: give a duration (90, 1h30m) or off")
	}
	switch {
	case st.QuietUntil != "":
		fmt.Fprintln(out, "quiet until", st.QuietUntil)
	case st.Muted:
		fmt.Fprintln(out, "muted (until unmuted in the menu)")
	default:
		fmt.Fprintln(out, "not quiet")
	}
	return nil
}

// quietMinutes is the minutes of a duration as quiet takes it: off, a
// number of minutes, or a duration of Go such as 1h30m.
func quietMinutes(s string) (int, error) {
	if s == "off" {
		return 0, nil
	}
	if n, err := strconv.Atoi(s); err == nil && n > 0 {
		return n, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d < time.Minute {
		return 0, fmt.Errorf("quiet: %q is not a duration of a minute or more (90, 1h30m) nor off", s)
	}
	return int(d.Round(time.Minute) / time.Minute), nil
}
