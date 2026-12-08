package main

import (
	"context"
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
		path := herdrApp()
		if path == "" {
			return
		}
		cmd = exec.CommandContext(ctx, path, "do", "agent.focus", "--terminal", id)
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
