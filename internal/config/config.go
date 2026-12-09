// Package config reads the config of climenole, which the user writes by
// hand: how each level is told, and how long a banner stays. The app and
// `climenole serve` read the same file, and take a change of it without a
// restart (Watch).
//
// The files follow the XDG Base Directory Specification on macOS as on
// Linux, as those of ebira:
//
//   - the config: $XDG_CONFIG_HOME/climenole/config.yaml (~/.config), or the
//     file named by $CLIMENOLE_CONFIG.
//   - the state the app keeps itself, such as mute: $XDG_STATE_HOME/climenole/state.json
//     (~/.local/state), or the file named by $CLIMENOLE_SETTINGS.
package config

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/ikawaha/climenole/internal/forward"
	"github.com/ikawaha/climenole/internal/present"
	"github.com/ikawaha/climenole/internal/service"
)

// DefaultBannerSeconds is how long a banner that is not sticky stays.
const DefaultBannerSeconds = 8

// WatchInterval is how often Watch looks at the file.
const WatchInterval = 2 * time.Second

// maxBannerSeconds is the longest a banner that is not sticky may stay.
const maxBannerSeconds = 600

// Config is the content of config.yaml. Everything is optional: what it
// leaves out is the default.
type Config struct {
	// Levels changes how each level is told, by its name (info, success,
	// warning, error, attention).
	Levels  map[string]Level `yaml:"levels"`
	Banner  Banner           `yaml:"banner"`
	Forward Forward          `yaml:"forward"`
	Hooks   Hooks            `yaml:"hooks"`
}

// Hooks is about what the hooks of Claude Code tell.
type Hooks struct {
	// QuietTurnSeconds is how short a turn is not told to have finished:
	// a success that comes sooner after the user answered is only kept in
	// the history, as the user is likely still looking. 0 tells every
	// turn; 30 when left out.
	QuietTurnSeconds *int `yaml:"quiet_turn_seconds"`
	// StallMinutes is how long a working session in which nothing moves
	// (no tool runs) is taken to have stalled, which is told once. 0 never;
	// 5 when left out. It needs the PreToolUse hook.
	StallMinutes *int `yaml:"stall_minutes"`
}

// DefaultStallMinutes is hooks.stall_minutes when left out.
const DefaultStallMinutes = 5

// maxStallMinutes is the longest hooks.stall_minutes.
const maxStallMinutes = 1440

// DefaultQuietTurnSeconds is hooks.quiet_turn_seconds when left out.
const DefaultQuietTurnSeconds = 30

// maxQuietTurnSeconds is the longest hooks.quiet_turn_seconds.
const maxQuietTurnSeconds = 3600

// Forward is a command run on notifications while the user is away from the
// Mac, which sends them on, as to a phone.
type Forward struct {
	// Command is run by /bin/sh -c with the notification in CLIMENOLE_ID,
	// CLIMENOLE_LEVEL, CLIMENOLE_TITLE, CLIMENOLE_MESSAGE, CLIMENOLE_TODO, CLIMENOLE_SOURCE
	// and CLIMENOLE_AT; empty for none.
	Command string `yaml:"command"`
	// Levels are the levels forwarded; error and attention when left out.
	Levels []string `yaml:"levels"`
	// AwayMinutes is how long the Mac must not have been used for a
	// notification to be forwarded; 0 for always, 5 when left out.
	AwayMinutes *int `yaml:"away_minutes"`
}

// The defaults of forward.
var (
	DefaultForwardLevels = []string{service.Error, service.Attention}
	DefaultAwayMinutes   = 5
)

// maxAwayMinutes is the longest forward.away_minutes.
const maxAwayMinutes = 1440

// Level is how a level is told; a field left out keeps the default.
type Level struct {
	Title    *string   `yaml:"title"`
	Channels *[]string `yaml:"channels"` // [] for none: the notification is only kept in the history
	Sound    *string   `yaml:"sound"`
}

// Banner is about the banners.
type Banner struct {
	// Seconds is how long a banner that is not sticky stays; 0 for the
	// default.
	Seconds int `yaml:"seconds"`
	// Screen is the screen the banners are shown on: mouse (the default)
	// for the one with the mouse pointer, or primary for the one with the
	// menu bar.
	Screen string `yaml:"screen"`
}

// The screens a banner may be shown on.
const (
	ScreenMouse   = "mouse"
	ScreenPrimary = "primary"
)

// Screens are the values of banner.screen.
var Screens = []string{ScreenMouse, ScreenPrimary}

// Path is the path of the config: $CLIMENOLE_CONFIG, or
// $XDG_CONFIG_HOME/climenole/config.yaml (~/.config/climenole/config.yaml).
func Path() (string, error) {
	if p := os.Getenv("CLIMENOLE_CONFIG"); p != "" {
		return p, nil
	}
	d, err := base("XDG_CONFIG_HOME", ".config")
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "climenole", "config.yaml"), nil
}

// StatePath is the path of the state the app keeps itself, such as mute:
// $CLIMENOLE_SETTINGS, or $XDG_STATE_HOME/climenole/state.json
// (~/.local/state/climenole/state.json).
func StatePath() (string, error) {
	if p := os.Getenv("CLIMENOLE_SETTINGS"); p != "" {
		return p, nil
	}
	d, err := base("XDG_STATE_HOME", ".local/state")
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "climenole", "state.json"), nil
}

// TodosPath is the path of the TODOs the app keeps between its runs:
// todos.json beside the state (StatePath).
func TodosPath() (string, error) {
	p, err := StatePath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(p), "todos.json"), nil
}

// base is the directory of the variable env of XDG, or def under the home
// directory when it is not set or not absolute, as the specification says.
func base(env, def string) (string, error) {
	if d := os.Getenv(env); filepath.IsAbs(d) {
		return d, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, def), nil
}

// Load reads the file at path. A file that does not exist is an empty
// config, the defaults.
func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return &Config{}, nil
	}
	if err != nil {
		return nil, err
	}
	return Parse(b)
}

// Parse reads a config from YAML, refusing fields it does not know (a
// misspelled one would be ignored otherwise) and values that are not valid.
func Parse(b []byte) (*Config, error) {
	c := &Config{}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(c); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return c, nil
}

// Levels are the names of the levels.
var Levels = []string{service.Info, service.Success, service.Warning, service.Error, service.Attention}

// Channels are the names of the channels.
var Channels = []string{service.Notification, service.Banner, service.Flash, service.Sound, service.Speech}

// Validate tells what is wrong with c, all of it at once.
func (c *Config) Validate() error {
	var errs []error
	for name, l := range c.Levels {
		if !slices.Contains(Levels, name) {
			errs = append(errs, fmt.Errorf("levels.%s: no such level (%s)", name, strings.Join(Levels, ", ")))
			continue
		}
		if l.Channels != nil {
			for _, ch := range *l.Channels {
				if !slices.Contains(Channels, ch) {
					errs = append(errs, fmt.Errorf("levels.%s.channels: no such channel %q (%s)", name, ch, strings.Join(Channels, ", ")))
				}
			}
		}
		if l.Sound != nil && !slices.Contains(present.Sounds, *l.Sound) {
			errs = append(errs, fmt.Errorf("levels.%s.sound: no such sound %q (%s)", name, *l.Sound, strings.Join(present.Sounds, ", ")))
		}
		if l.Title != nil && strings.TrimSpace(*l.Title) == "" {
			errs = append(errs, fmt.Errorf("levels.%s.title: empty; leave it out for the default", name))
		}
	}
	if c.Banner.Seconds < 0 || c.Banner.Seconds > maxBannerSeconds {
		errs = append(errs, fmt.Errorf("banner.seconds: %d is not from 1 to %d (0 for the default)", c.Banner.Seconds, maxBannerSeconds))
	}
	if c.Banner.Screen != "" && !slices.Contains(Screens, c.Banner.Screen) {
		errs = append(errs, fmt.Errorf("banner.screen: no such screen %q (%s)", c.Banner.Screen, strings.Join(Screens, ", ")))
	}
	for _, l := range c.Forward.Levels {
		if !slices.Contains(Levels, l) {
			errs = append(errs, fmt.Errorf("forward.levels: no such level %q (%s)", l, strings.Join(Levels, ", ")))
		}
	}
	if m := c.Forward.AwayMinutes; m != nil && (*m < 0 || *m > maxAwayMinutes) {
		errs = append(errs, fmt.Errorf("forward.away_minutes: %d is not from 0 to %d", *m, maxAwayMinutes))
	}
	if q := c.Hooks.QuietTurnSeconds; q != nil && (*q < 0 || *q > maxQuietTurnSeconds) {
		errs = append(errs, fmt.Errorf("hooks.quiet_turn_seconds: %d is not from 0 to %d", *q, maxQuietTurnSeconds))
	}
	if m := c.Hooks.StallMinutes; m != nil && (*m < 0 || *m > maxStallMinutes) {
		errs = append(errs, fmt.Errorf("hooks.stall_minutes: %d is not from 0 to %d", *m, maxStallMinutes))
	}
	if strings.TrimSpace(c.Forward.Command) == "" && (c.Forward.Levels != nil || c.Forward.AwayMinutes != nil) {
		errs = append(errs, errors.New("forward.command: empty; the other fields of forward do nothing without it"))
	}
	return errors.Join(errs...)
}

// Styles are the styles of the levels: defaults, changed by c.
func (c *Config) Styles(defaults map[string]service.Style) map[string]service.Style {
	out := make(map[string]service.Style, len(defaults))
	for name, st := range defaults {
		st.Channels = slices.Clone(st.Channels)
		if l, ok := c.Levels[name]; ok {
			if l.Title != nil {
				st.Title = strings.TrimSpace(*l.Title)
			}
			if l.Channels != nil {
				st.Channels = slices.Clone(*l.Channels)
			}
			if l.Sound != nil {
				st.Sound = *l.Sound
			}
		}
		out[name] = st
	}
	return out
}

// BannerSeconds is how long a banner that is not sticky stays.
func (c *Config) BannerSeconds() int {
	if c.Banner.Seconds > 0 {
		return c.Banner.Seconds
	}
	return DefaultBannerSeconds
}

// BannerScreen is the screen the banners are shown on: ScreenMouse or
// ScreenPrimary.
func (c *Config) BannerScreen() string {
	if c.Banner.Screen != "" {
		return c.Banner.Screen
	}
	return ScreenMouse
}

// QuietTurn is how short a turn is not told to have finished; 0 for every
// turn told.
func (c *Config) QuietTurn() time.Duration {
	q := DefaultQuietTurnSeconds
	if c.Hooks.QuietTurnSeconds != nil {
		q = *c.Hooks.QuietTurnSeconds
	}
	return time.Duration(q) * time.Second
}

// StallAfter is how long a working session in which nothing moves is
// taken to have stalled; 0 for never.
func (c *Config) StallAfter() time.Duration {
	m := DefaultStallMinutes
	if c.Hooks.StallMinutes != nil {
		m = *c.Hooks.StallMinutes
	}
	return time.Duration(m) * time.Minute
}

// ForwardRule is when and how notifications are forwarded; a rule of no
// command when the config has none.
func (c *Config) ForwardRule() forward.Rule {
	f := c.Forward
	if strings.TrimSpace(f.Command) == "" {
		return forward.Rule{}
	}
	r := forward.Rule{Command: f.Command, Levels: slices.Clone(DefaultForwardLevels), Away: time.Duration(DefaultAwayMinutes) * time.Minute}
	if f.Levels != nil {
		r.Levels = slices.Clone(f.Levels)
	}
	if f.AwayMinutes != nil {
		r.Away = time.Duration(*f.AwayMinutes) * time.Minute
	}
	return r
}

// Watch calls apply with the config at path, now and each time the file
// changes (checked every interval, and read when it is the same at two
// checks in a row), until ctx ends. A file that cannot be read or is not
// valid is told to fail, and apply is not called: what was
// applied before stays.
func Watch(ctx context.Context, path string, interval time.Duration, apply func(*Config), fail func(error)) {
	// last is the size and the time of the file read last ("" before the
	// first), and seen those of a change not read yet: a change is read
	// when it is seen the same twice in a row, so that a file being written
	// (truncated, not written yet) is not read.
	var last, seen string
	first := true
	check := func() {
		stamp := "none"
		if fi, err := os.Stat(path); err == nil {
			stamp = fmt.Sprint(fi.Size(), fi.ModTime().UnixNano())
		}
		if stamp == last {
			seen = ""
			return
		}
		if !first && stamp != seen {
			seen = stamp
			return
		}
		first, last, seen = false, stamp, ""
		c, err := Load(path)
		if err != nil {
			fail(fmt.Errorf("%s: %w", path, err))
			return
		}
		apply(c)
	}
	check()
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				check()
			}
		}
	}()
}

// Example is a config.yaml with every field, for the user to start from.
const Example = `# ~/.config/climenole/config.yaml: how climenole tells each level.
# Every field is optional; what is left out is the default.
# Changes are taken without a restart.

levels:
  # info:      {title: Claude,          channels: [notification]}
  # success:   {title: Done,            channels: [notification, sound], sound: Glass}
  # warning:   {title: Heads up,        channels: [banner, sound],       sound: Funk}
  # error:     {title: Failed,          channels: [banner, sound, flash], sound: Basso}
  # attention: {title: Waiting for you, channels: [banner, sound, flash], sound: Ping}
  #
  # channels: notification, banner, flash, sound, speech ([] for none)
  # sound: Basso, Blow, Bottle, Frog, Funk, Glass, Hero, Morse, Ping, Pop, Purr, Sosumi, Submarine, Tink
  attention:
    channels: [banner, sound, flash, speech]

banner:
  seconds: 8 # how long a banner of info, success and warning stays
  screen: mouse # mouse: the screen with the mouse pointer; primary: the one with the menu bar

# forward runs a command on notifications while you are away from the Mac,
# to send them on, as to your phone. The notification is in the variables
# CLIMENOLE_ID, CLIMENOLE_LEVEL, CLIMENOLE_TITLE, CLIMENOLE_MESSAGE, CLIMENOLE_TODO,
# CLIMENOLE_SOURCE and CLIMENOLE_AT: use them as "$CLIMENOLE_MESSAGE", never
# pasted into the command. What is sent leaves this Mac; keep this file to
# yourself (chmod 600) when the command holds a secret.
# forward:
#   command: curl -fsS -H "Title: $CLIMENOLE_TITLE" -d "$CLIMENOLE_MESSAGE" https://ntfy.sh/<a long random topic>
#   levels: [error, attention]  # the default
#   away_minutes: 5             # forward when the Mac has not been used this long; 0 for always

# hooks:
#   # A turn that ends sooner than this after you answered is not told to
#   # have finished (the success of the Stop hook is only kept in the
#   # history): you are likely still looking. 0 tells every turn.
#   quiet_turn_seconds: 30      # the default
#   # A session in which Claude works but nothing moved for this long (no
#   # tool runs) is told to have stalled, once. It needs the PreToolUse
#   # hook. 0 never.
#   stall_minutes: 5            # the default
`
