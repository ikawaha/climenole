package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// The bundle identifiers of the terminal apps whose tabs climenole finds by
// the terminal device.
const (
	appleTerminal = "com.apple.Terminal"
	iTerm         = "com.googlecode.iterm2"
)

// goBack brings the app of a notification to the front and, when the
// terminal it ran in is known, that terminal in the app: the terminal of
// Herdr (herdr:<id>), or the tab of Terminal or iTerm2 of the device
// (tty:<device>). What cannot be found is left as it is: the app is in
// front.
func goBack(app, terminal string) {
	if app != "" {
		activate(app)
	}
	kind, id, ok := strings.Cut(terminal, ":")
	if !ok {
		return
	}
	var cmd *exec.Cmd
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	switch {
	case kind == "herdr":
		showHerdr(ctx, id)
		return
	case kind == "tty" && app == appleTerminal:
		cmd = exec.CommandContext(ctx, "osascript", append(scriptArgs(terminalScript), "--", id)...)
	case kind == "tty" && app == iTerm:
		cmd = exec.CommandContext(ctx, "osascript", append(scriptArgs(iTermScript), "--", id)...)
	default:
		return
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		log.Printf("go back to %s: %v: %s", terminal, err, out)
	}
}

// showHerdr shows the terminal id in the window of Herdr: its space, its
// tab and its pane, found in the list of the window, or else by
// agent.focus, which shows it in its tab of the space shown.
func showHerdr(ctx context.Context, id string) {
	path := herdrApp()
	if path == "" {
		return
	}
	do := func(args ...string) bool {
		out, err := exec.CommandContext(ctx, path, append([]string{"do"}, args...)...).CombinedOutput()
		if err != nil || !bytes.Contains(out, []byte(`"ok": true`)) && !bytes.Contains(out, []byte(`"ok":true`)) {
			log.Printf("herdr-app do %v: %v: %s", args, err, out)
			return false
		}
		return true
	}
	if ls, err := exec.CommandContext(ctx, path, "ls").Output(); err == nil {
		if space, tab, ok := herdrPlace(ls, id); ok {
			if do("space.select", "--id", space) && do("tab.select", "--id", tab) {
				do("pane.focus", "--terminal", id)
				return
			}
		}
	}
	do("agent.focus", "--terminal", id)
}

// herdrList is what herdr-app ls tells: the spaces of the window, their
// tabs, and the terminals in them, with their sub-agents.
type herdrList struct {
	Spaces []struct {
		ID   string `json:"id"`
		Tabs []struct {
			ID        string          `json:"id"`
			Terminals []herdrTerminal `json:"terminals"`
		} `json:"tabs"`
	} `json:"spaces"`
}

type herdrTerminal struct {
	Terminal  string          `json:"terminal"`
	SubAgents []herdrTerminal `json:"sub_agents"`
}

// herdrPlace is the space and the tab of the terminal id in ls, the output
// of herdr-app ls, also as a sub-agent.
func herdrPlace(ls []byte, id string) (space, tab string, ok bool) {
	var l herdrList
	if err := json.Unmarshal(ls, &l); err != nil {
		return "", "", false
	}
	var in func([]herdrTerminal) bool
	in = func(ts []herdrTerminal) bool {
		for _, t := range ts {
			if t.Terminal == id || in(t.SubAgents) {
				return true
			}
		}
		return false
	}
	for _, s := range l.Spaces {
		for _, t := range s.Tabs {
			if in(t.Terminals) {
				return s.ID, t.ID, true
			}
		}
	}
	return "", "", false
}

// herdrApp is the path of the command of the Herdr app, which can show a
// terminal; "" when it is not installed.
func herdrApp() string {
	if p, err := exec.LookPath("herdr-app"); err == nil {
		return p
	}
	// An app started from the Finder has not the PATH of the shell.
	if home, err := os.UserHomeDir(); err == nil {
		p := filepath.Join(home, ".local", "bin", "herdr-app")
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
			return p
		}
	}
	return ""
}

// scriptArgs are the arguments of osascript for script, a line each. The
// device is given after --, as item 1 of argv: never a part of the script.
func scriptArgs(script string) []string {
	var args []string
	for _, line := range strings.Split(strings.TrimSpace(script), "\n") {
		args = append(args, "-e", strings.TrimSpace(line))
	}
	return args
}

// terminalScript selects the tab of Terminal of the device item 1 of argv.
const terminalScript = `
on run argv
tell application "Terminal"
repeat with w in windows
repeat with t in tabs of w
if tty of t is (item 1 of argv) then
set selected of t to true
set index of w to 1
activate
return
end if
end repeat
end repeat
end tell
end run`

// iTermScript selects the session of iTerm2 of the device item 1 of argv.
const iTermScript = `
on run argv
tell application "iTerm2"
repeat with w in windows
repeat with t in tabs of w
repeat with s in sessions of t
if tty of s is (item 1 of argv) then
select w
select t
select s
activate
return
end if
end repeat
end repeat
end repeat
end tell
end run`
