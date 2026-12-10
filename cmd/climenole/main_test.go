package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestHookAction(t *testing.T) {
	tests := []struct {
		in                      hookInput
		level, msg, source, ack string
	}{
		{hookInput{HookEventName: "Notification", Message: "Claude needs your permission", Cwd: "/a/proj"}, "attention", "Claude needs your permission", "proj", ""},
		{hookInput{HookEventName: "Stop", Cwd: "/a/proj"}, "success", "Claude finished", "proj", ""},
		{hookInput{HookEventName: "Stop", StopHookActive: true}, "", "", "", ""},
		{hookInput{HookEventName: "Notification"}, "attention", "Claude is waiting for you", "", ""},
		{hookInput{HookEventName: "UserPromptSubmit", Cwd: "/a/proj"}, "", "", "", "proj"},
		{hookInput{HookEventName: "PostToolUse", Cwd: "/a/proj", ToolName: "Bash"}, "", "", "", "proj"},
		{hookInput{HookEventName: "PostToolUse", Cwd: "/a/proj", ToolName: "mcp__climenole__notify"}, "", "", "", ""},
		{hookInput{HookEventName: "UserPromptSubmit"}, "", "", "", ""},
	}
	for _, tt := range tests {
		a := hookAction(tt.in)
		if a.send.Level != tt.level || a.send.Message != tt.msg || a.send.Source != tt.source || a.ack != tt.ack {
			t.Errorf("%+v: got %+v", tt.in, a)
		}
	}
}

func TestHookActionSession(t *testing.T) {
	const id = "9f1c2d3e-4b5a-6c7d-8e9f-0a1b2c3d4e5f"
	if a := hookAction(hookInput{HookEventName: "Stop", Cwd: "/a/proj", SessionID: id}); a.send.Session != id {
		t.Errorf("send: session %q", a.send.Session)
	}
	if a := hookAction(hookInput{HookEventName: "UserPromptSubmit", Cwd: "/a/proj", SessionID: id}); a.ack != "proj" || a.session != id {
		t.Errorf("ack: %+v", a)
	}
	if a := hookAction(hookInput{HookEventName: "PostToolUse", Cwd: "/a/proj", ToolName: "Bash", SessionID: id}); !a.toolEnded {
		t.Errorf("PostToolUse: %+v, want tool_ended", a)
	}
	if a := hookAction(hookInput{HookEventName: "UserPromptSubmit", Cwd: "/a/proj", SessionID: id}); a.toolEnded {
		t.Errorf("UserPromptSubmit: %+v, want no tool_ended", a)
	}
	if a := hookAction(hookInput{HookEventName: "PreToolUse", Cwd: "/a/proj", ToolName: "Bash", SessionID: id}); a.started != "proj" || a.session != id || a.ack != "" {
		t.Errorf("PreToolUse: %+v, want started, without ack", a)
	}
	if a := hookAction(hookInput{HookEventName: "PreToolUse", Cwd: "/a/proj", ToolName: "mcp__climenole__notify"}); a.started != "" {
		t.Errorf("PreToolUse of climenole: %+v, want nothing", a)
	}
	if a := hookAction(hookInput{HookEventName: "SessionEnd", Cwd: "/a/proj", SessionID: id}); a.ended != "proj" || a.session != id || a.ack != "" || a.send.Message != "" {
		t.Errorf("SessionEnd: %+v, want ended", a)
	}
	// Without the ID, which session ended is not known: nothing is sent.
	if a := hookAction(hookInput{HookEventName: "SessionEnd", Cwd: "/a/proj"}); a.ended != "" || a.send.Message != "" {
		t.Errorf("SessionEnd without an ID: %+v, want nothing", a)
	}
	// What the API would refuse is left out, not sent.
	if a := hookAction(hookInput{HookEventName: "Stop", Cwd: "/a/proj", SessionID: "a b"}); a.send.Session != "" {
		t.Errorf("not an ID: session %q", a.send.Session)
	}
}

func TestHookActionProjectDir(t *testing.T) {
	// A cd in the middle of the session keeps its source: the directory it
	// started in, when Claude Code tells it.
	if a := hookAction(hookInput{HookEventName: "Stop", Cwd: "/a/proj/raycast", ProjectDir: "/a/proj"}); a.send.Source != "proj" {
		t.Errorf("after a cd: source %q, want proj", a.send.Source)
	}
	if a := hookAction(hookInput{HookEventName: "UserPromptSubmit", Cwd: "/b/other", ProjectDir: "/a/proj"}); a.ack != "proj" {
		t.Errorf("after a cd: ack %q, want proj", a.ack)
	}
	// Without it, the working directory.
	if a := hookAction(hookInput{HookEventName: "Stop", Cwd: "/a/proj/raycast"}); a.send.Source != "raycast" {
		t.Errorf("without the project dir: source %q, want raycast", a.send.Source)
	}
}

func TestQuietMinutes(t *testing.T) {
	tests := []struct {
		in   string
		want int
		ok   bool
	}{
		{"off", 0, true}, {"90", 90, true}, {"1h30m", 90, true}, {"45m", 45, true},
		{"0", 0, false}, {"30s", 0, false}, {"soon", 0, false}, {"-5", 0, false},
	}
	for _, tt := range tests {
		got, err := quietMinutes(tt.in)
		if (err == nil) != tt.ok || got != tt.want {
			t.Errorf("%q: %d, %v", tt.in, got, err)
		}
	}
}

func TestTerminalApp(t *testing.T) {
	tests := map[string]string{
		"com.apple.Terminal":     "com.apple.Terminal",
		"dev.herdr.app":          "dev.herdr.app",
		"":                       "",
		"com.apple.Terminal; rm": "",
		"-flag":                  "",
	}
	for in, want := range tests {
		got := terminalApp(func(k string) string {
			if k == "__CFBundleIdentifier" {
				return in
			}
			return ""
		})
		if got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestGitBranch(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	if got := gitBranch(dir); got != "" {
		t.Errorf("not a repository: %q", got)
	}
	if got := gitBranch(""); got != "" {
		t.Errorf("no dir: %q", got)
	}
	global := filepath.Join(t.TempDir(), "gitconfig") // no settings of the user
	if err := os.WriteFile(global, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+global, "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	run("init", "-q", "-b", "feat/todo")
	run("commit", "-q", "--allow-empty", "-m", "x")
	if got := gitBranch(dir); got != "feat/todo" {
		t.Errorf("branch %q", got)
	}
	run("checkout", "-q", "--detach")
	if got := gitBranch(dir); got != "" {
		t.Errorf("detached: %q", got)
	}
}

func TestSessionTerminal(t *testing.T) {
	env := func(kv map[string]string) func(string) string { return func(k string) string { return kv[k] } }
	tty := func(s string) func() string { return func() string { return s } }
	tests := []struct {
		name string
		env  map[string]string
		tty  string
		want string
	}{
		{"herdr", map[string]string{"HC_TERMINAL_ID": "t1k"}, "/dev/ttys014", "herdr:t1k"},
		{"tty", nil, "/dev/ttys014", "tty:/dev/ttys014"},
		{"neither", nil, "", ""},
		{"a bad id", map[string]string{"HC_TERMINAL_ID": "t1; rm -rf ~"}, "", ""},
		{"a bad tty", nil, "/dev/pts/3", ""},
	}
	for _, tt := range tests {
		if got := sessionTerminal(env(tt.env), tty(tt.tty)); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestAncestorTTY(t *testing.T) {
	// Run by go test, which may or may not have a terminal above it: only
	// the form is checked.
	if got := ancestorTTY(); got != "" && !ttyDevice.MatchString(got) && !strings.HasPrefix(got, "/dev/") {
		t.Errorf("tty %q", got)
	}
}

func TestHookAckTellsWhere(t *testing.T) {
	// When the user answers, the hook acknowledges the source, and tells
	// where the session runs, as it does with a notification.
	var got map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/notifications/ack" {
			t.Errorf("path %s", r.URL.Path)
		}
		json.NewDecoder(r.Body).Decode(&got)
		w.Write([]byte(`{"acknowledged":[]}`))
	}))
	defer srv.Close()
	t.Setenv("CLIMENOLE_ADDR", strings.TrimPrefix(srv.URL, "http://"))
	t.Setenv("__CFBundleIdentifier", "dev.herdr.app")
	t.Setenv("HC_TERMINAL_ID", "t1k")
	dir := filepath.Join(t.TempDir(), "proj")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	in := `{"hook_event_name":"UserPromptSubmit","cwd":` + jsonString(dir) + `}`
	cmdHook(nil, strings.NewReader(in))
	want := map[string]string{"source": "proj", "app": "dev.herdr.app", "terminal": "herdr:t1k"}
	if len(got) != len(want) {
		t.Fatalf("ack = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("ack[%s] = %q, want %q", k, got[k], v)
		}
	}
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
