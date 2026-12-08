package main

import "testing"

func TestHookPayload(t *testing.T) {
	tests := []struct {
		in                 hookInput
		level, msg, source string
	}{
		{hookInput{HookEventName: "Notification", Message: "Claude needs your permission", Cwd: "/a/proj"}, "attention", "Claude needs your permission", "proj"},
		{hookInput{HookEventName: "Stop", Cwd: "/a/proj"}, "success", "Claude finished", "proj"},
		{hookInput{HookEventName: "Stop", StopHookActive: true}, "", "", ""},
		{hookInput{HookEventName: "Notification"}, "attention", "Claude is waiting for you", ""},
	}
	for _, tt := range tests {
		p := hookPayload(tt.in)
		if p.Level != tt.level || p.Message != tt.msg || p.Source != tt.source {
			t.Errorf("%+v: got %+v", tt.in, p)
		}
	}
}
