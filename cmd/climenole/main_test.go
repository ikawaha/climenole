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
