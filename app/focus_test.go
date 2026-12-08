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
