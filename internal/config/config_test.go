package config

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ikawaha/climenole/internal/service"
)

func TestLoadMissingIsDefaults(t *testing.T) {
	c, err := Load(filepath.Join(t.TempDir(), "none.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	got := c.Styles(service.DefaultStyles())
	want := service.DefaultStyles()
	for _, l := range Levels {
		if got[l].Title != want[l].Title || !slices.Equal(got[l].Channels, want[l].Channels) || got[l].Sound != want[l].Sound {
			t.Errorf("%s: %+v, want %+v", l, got[l], want[l])
		}
	}
	if c.BannerSeconds() != DefaultBannerSeconds {
		t.Errorf("banner seconds %d", c.BannerSeconds())
	}
	if c.BannerScreen() != ScreenMouse {
		t.Errorf("banner screen %q", c.BannerScreen())
	}
}

func TestStyles(t *testing.T) {
	c, err := Parse([]byte(`
levels:
  success:
    channels: [sound]
  attention:
    title: 出番です
    channels: [banner, sound, flash, speech]
    sound: Hero
  info:
    channels: []
banner:
  seconds: 15
  screen: primary
`))
	if err != nil {
		t.Fatal(err)
	}
	s := c.Styles(service.DefaultStyles())
	if !slices.Equal(s[service.Success].Channels, []string{service.Sound}) || s[service.Success].Sound != "Glass" || s[service.Success].Title != "Done" {
		t.Errorf("success: %+v", s[service.Success])
	}
	if a := s[service.Attention]; a.Title != "出番です" || a.Sound != "Hero" || len(a.Channels) != 4 {
		t.Errorf("attention: %+v", a)
	}
	if ch := s[service.Info].Channels; ch == nil || len(ch) != 0 {
		t.Errorf("info: channels %#v, want empty", ch)
	}
	if s[service.Warning].Title != "Heads up" {
		t.Errorf("warning changed: %+v", s[service.Warning])
	}
	if c.BannerSeconds() != 15 {
		t.Errorf("banner seconds %d", c.BannerSeconds())
	}
	if c.BannerScreen() != ScreenPrimary {
		t.Errorf("banner screen %q", c.BannerScreen())
	}
	// The defaults are not changed.
	if got := service.DefaultStyles()[service.Success].Channels; len(got) != 2 {
		t.Errorf("defaults changed: %v", got)
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct{ name, yaml, want string }{
		{"unknown field", "levels:\n  info:\n    chanels: [banner]\n", "chanels"},
		{"unknown level", "levels:\n  urgent:\n    channels: [banner]\n", "no such level"},
		{"unknown channel", "levels:\n  info:\n    channels: [popup]\n", `no such channel "popup"`},
		{"unknown sound", "levels:\n  info:\n    sound: Beep\n", `no such sound "Beep"`},
		{"empty title", "levels:\n  info:\n    title: \" \"\n", "title: empty"},
		{"banner seconds", "banner:\n  seconds: -1\n", "banner.seconds"},
		{"banner screen", "banner:\n  screen: left\n", `no such screen "left"`},
		{"all at once", "levels:\n  info:\n    channels: [popup]\n    sound: Beep\n", "sound"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(tt.yaml))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err %v, want %q", err, tt.want)
			}
		})
	}
}

func TestExampleIsValid(t *testing.T) {
	if _, err := Parse([]byte(Example)); err != nil {
		t.Fatal(err)
	}
}

func TestWatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	// Written whole, by a rename: Watch would apply the empty file that
	// os.WriteFile leaves for a moment, were it the same at two checks
	// (as under -race, with checks every 10ms).
	write := func(s string) {
		tmp := path + ".tmp"
		if err := os.WriteFile(tmp, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(tmp, path); err != nil {
			t.Fatal(err)
		}
	}
	write("banner:\n  seconds: 3\n")

	var mu sync.Mutex
	var applied []int
	var failed []error
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	Watch(ctx, path, 10*time.Millisecond,
		func(c *Config) { mu.Lock(); applied = append(applied, c.BannerSeconds()); mu.Unlock() },
		func(err error) { mu.Lock(); failed = append(failed, err); mu.Unlock() })
	waitFor := func(what string, ok func() bool) {
		t.Helper()
		for i := 0; i < 200; i++ {
			mu.Lock()
			done := ok()
			mu.Unlock()
			if done {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s: applied %v, failed %v", what, applied, failed)
	}
	waitFor("the first apply", func() bool { return len(applied) == 1 && applied[0] == 3 })

	write("banner:\n  seconds: 40\n") // a different size, so seen even if the time is the same
	waitFor("the change", func() bool { return len(applied) == 2 && applied[1] == 40 })

	write("banner:\n  seconds: oops\n")
	waitFor("the failure", func() bool { return len(failed) == 1 })
	mu.Lock()
	if len(applied) != 2 {
		t.Errorf("a broken config was applied: %v", applied)
	}
	mu.Unlock()
}

func TestPaths(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // the home directory on Windows
	for _, k := range []string{"CLIMENOLE_CONFIG", "CLIMENOLE_SETTINGS", "XDG_CONFIG_HOME", "XDG_STATE_HOME"} {
		t.Setenv(k, "")
	}
	check := func(name string, f func() (string, error), want string) {
		t.Helper()
		got, err := f()
		if err != nil || got != want {
			t.Errorf("%s: %q, %v; want %q", name, got, err, want)
		}
	}
	check("config", Path, filepath.Join(home, ".config", "climenole", "config.yaml"))
	check("state", StatePath, filepath.Join(home, ".local", "state", "climenole", "state.json"))
	check("todos", TodosPath, filepath.Join(home, ".local", "state", "climenole", "todos.json"))

	x := t.TempDir() // absolute on each system
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(x, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(x, "state"))
	check("config with XDG", Path, filepath.Join(x, "config", "climenole", "config.yaml"))
	check("state with XDG", StatePath, filepath.Join(x, "state", "climenole", "state.json"))

	// A relative XDG directory is ignored, as the specification says.
	t.Setenv("XDG_CONFIG_HOME", "relative")
	check("config with a relative XDG", Path, filepath.Join(home, ".config", "climenole", "config.yaml"))

	t.Setenv("CLIMENOLE_CONFIG", filepath.Join(x, "c.yaml"))
	t.Setenv("CLIMENOLE_SETTINGS", filepath.Join(x, "s.json"))
	check("config by CLIMENOLE_CONFIG", Path, filepath.Join(x, "c.yaml"))
	check("state by CLIMENOLE_SETTINGS", StatePath, filepath.Join(x, "s.json"))
}

func TestForwardRule(t *testing.T) {
	c, err := Parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	if r := c.ForwardRule(); r.Command != "" {
		t.Errorf("no forward: %+v", r)
	}

	c, err = Parse([]byte("forward:\n  command: echo hi\n"))
	if err != nil {
		t.Fatal(err)
	}
	r := c.ForwardRule()
	if r.Command != "echo hi" || !slices.Equal(r.Levels, DefaultForwardLevels) || r.Away != 5*time.Minute {
		t.Errorf("defaults: %+v", r)
	}

	c, err = Parse([]byte("forward:\n  command: echo hi\n  levels: [warning]\n  away_minutes: 0\n"))
	if err != nil {
		t.Fatal(err)
	}
	r = c.ForwardRule()
	if !slices.Equal(r.Levels, []string{"warning"}) || r.Away != 0 {
		t.Errorf("set: %+v", r)
	}
}

func TestForwardErrors(t *testing.T) {
	tests := []struct{ name, yaml, want string }{
		{"level", "forward:\n  command: x\n  levels: [urgent]\n", `no such level "urgent"`},
		{"away", "forward:\n  command: x\n  away_minutes: -1\n", "forward.away_minutes"},
		{"no command", "forward:\n  levels: [error]\n", "forward.command: empty"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(tt.yaml))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err %v, want %q", err, tt.want)
			}
		})
	}
}

func TestQuietTurn(t *testing.T) {
	tests := []struct {
		yaml string
		want time.Duration
	}{
		{"", 30 * time.Second},
		{"hooks:\n  quiet_turn_seconds: 0\n", 0},
		{"hooks:\n  quiet_turn_seconds: 90\n", 90 * time.Second},
	}
	for _, tt := range tests {
		c, err := Parse([]byte(tt.yaml))
		if err != nil {
			t.Fatal(err)
		}
		if got := c.QuietTurn(); got != tt.want {
			t.Errorf("%q: QuietTurn = %s, want %s", tt.yaml, got, tt.want)
		}
	}
	for _, y := range []string{"hooks:\n  quiet_turn_seconds: -1\n", "hooks:\n  quiet_turn_seconds: 3601\n"} {
		if _, err := Parse([]byte(y)); err == nil || !strings.Contains(err.Error(), "hooks.quiet_turn_seconds") {
			t.Errorf("%q: err %v, want hooks.quiet_turn_seconds", y, err)
		}
	}
}

func TestStallAfter(t *testing.T) {
	tests := []struct {
		yaml string
		want time.Duration
	}{
		{"", 5 * time.Minute},
		{"hooks:\n  stall_minutes: 0\n", 0},
		{"hooks:\n  stall_minutes: 3\n", 3 * time.Minute},
	}
	for _, tt := range tests {
		c, err := Parse([]byte(tt.yaml))
		if err != nil {
			t.Fatal(err)
		}
		if got := c.StallAfter(); got != tt.want {
			t.Errorf("%q: StallAfter = %s, want %s", tt.yaml, got, tt.want)
		}
	}
	for _, y := range []string{"hooks:\n  stall_minutes: -1\n", "hooks:\n  stall_minutes: 1441\n"} {
		if _, err := Parse([]byte(y)); err == nil || !strings.Contains(err.Error(), "hooks.stall_minutes") {
			t.Errorf("%q: err %v, want hooks.stall_minutes", y, err)
		}
	}
}
