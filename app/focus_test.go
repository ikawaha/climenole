package main

import (
	"slices"
	"testing"
)

func TestScriptArgs(t *testing.T) {
	args := scriptArgs(terminalScript)
	if args[0] != "-e" || args[1] != "on run argv" || args[len(args)-1] != "end run" {
		t.Errorf("args %q", args)
	}
	// The device is never in the script.
	if slices.ContainsFunc(args, func(a string) bool { return a == "--" }) {
		t.Errorf("-- in the script: %q", args)
	}
	for i := 0; i < len(args); i += 2 {
		if args[i] != "-e" || args[i+1] == "" {
			t.Fatalf("args %q", args)
		}
	}
}

// goBack does nothing for what it does not know, and returns.
func TestGoBackUnknown(t *testing.T) {
	goBack("", "")
	goBack("", "nothing")
	goBack("", "tty:/dev/ttys001") // no app: not Terminal nor iTerm2
}

func TestHerdrPlace(t *testing.T) {
	ls := []byte(`{"spaces": [
	  {"id": "sp1", "tabs": [{"id": "tb1", "terminals": [{"terminal": "t1", "sub_agents": []}]}]},
	  {"id": "sp2", "tabs": [
	    {"id": "tb2", "terminals": [{"terminal": "t1d", "sub_agents": []}]},
	    {"id": "tb3", "terminals": [{"terminal": "t1h", "sub_agents": [{"terminal": "t2a", "sub_agents": []}]}]}
	  ]}
	]}`)
	tests := []struct{ id, space, tab string }{
		{"t1d", "sp2", "tb2"},
		{"t1", "sp1", "tb1"},
		{"t2a", "sp2", "tb3"}, // a sub-agent
	}
	for _, tt := range tests {
		space, tab, ok := herdrPlace(ls, tt.id)
		if !ok || space != tt.space || tab != tt.tab {
			t.Errorf("%s: %q %q %v", tt.id, space, tab, ok)
		}
	}
	if _, _, ok := herdrPlace(ls, "t9"); ok {
		t.Error("no such terminal")
	}
	if _, _, ok := herdrPlace([]byte("not json"), "t1"); ok {
		t.Error("not json")
	}
}
