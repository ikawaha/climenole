// Command climenole is the flapper of Claude: it taps the user on the
// shoulder when Claude tells it to, by MCP (the notify tool) or by a hook of
// Claude Code.
//
//	climenole serve            serve without the app (notification center, sound, voice)
//	climenole send MESSAGE     send a notification
//	climenole hook             send the notification of a hook of Claude Code (stdin)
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
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/ikawaha/climenole/internal/config"
	"github.com/ikawaha/climenole/internal/present"
	"github.com/ikawaha/climenole/internal/server"
	"github.com/ikawaha/climenole/internal/service"
)

const usage = `climenole: the flapper of Claude

Usage:
  climenole serve [-addr ADDR]           serve without the app: notification center, sound, voice
  climenole send [flags] MESSAGE         send a notification
  climenole hook [flags]                 send the notification of a hook of Claude Code, read from stdin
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
	svc := service.New(&present.Headless{})
	path, err := config.Path()
	if err != nil {
		return err
	}
	config.Watch(ctx, path, config.WatchInterval,
		func(c *config.Config) {
			svc.SetStyles(c.Styles(service.DefaultStyles()))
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
	if err := fs.Parse(args); err != nil {
		return err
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
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	c := &http.Client{Timeout: timeout}
	res, err := c.Post("http://"+addr()+"/api/notifications", "application/json", bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("climenole does not answer at %s (is the app or `climenole serve` running?): %w", addr(), err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("%s: %s", res.Status, strings.TrimSpace(string(body)))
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
}

// cmdHook sends the notification of a hook of Claude Code: Notification
// (Claude asks for a permission or waits for input) as attention, Stop and
// SubagentStop (Claude finished its answer) as success. It never fails, so
// that the hook never stops Claude: it only tells on stderr what went wrong.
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
	p := hookPayload(in)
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
	if err := post(p, 2*time.Second); err != nil {
		fmt.Fprintln(os.Stderr, "climenole hook:", err)
	}
}

// hookPayload is the notification of a hook event; no message for an
// event climenole does not tell of.
func hookPayload(in hookInput) sendPayload {
	p := sendPayload{Source: filepath.Base(in.Cwd)}
	if in.Cwd == "" {
		p.Source = ""
	}
	switch in.HookEventName {
	case "Notification":
		p.Level = service.Attention
		p.Message = in.Message
		if p.Message == "" {
			p.Message = "Claude is waiting for you"
		}
	case "Stop":
		if in.StopHookActive {
			return sendPayload{}
		}
		p.Level, p.Message = service.Success, "Claude finished"
	case "SubagentStop":
		p.Level, p.Message = service.Info, "A subagent finished"
	default:
		p.Level, p.Message = service.Info, in.Message
	}
	return p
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
	fmt.Fprintf(out, "\nbanner: %d seconds\n", c.BannerSeconds())
	return nil
}
