package main

import "testing"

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
		{hookInput{HookEventName: "PostToolUse", Cwd: "/a/proj"}, "", "", "", "proj"},
		{hookInput{HookEventName: "UserPromptSubmit"}, "", "", "", ""},
	}
	for _, tt := range tests {
		a := hookAction(tt.in)
		if a.send.Level != tt.level || a.send.Message != tt.msg || a.send.Source != tt.source || a.ack != tt.ack {
			t.Errorf("%+v: got %+v", tt.in, a)
		}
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
