// Package config reads ~/.climenole/config.yaml, which the user writes by
// hand: how each level is told, and how long a banner stays. The app and
// `climenole serve` read the same file, and take a change of it without a
// restart (Watch). What the app changes itself, such as mute, is kept apart
// in its settings.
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
	Levels map[string]Level `yaml:"levels"`
	Banner Banner           `yaml:"banner"`
}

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
}

// Path is the path of config.yaml: CLIMENOLE_CONFIG, or
// ~/.climenole/config.yaml.
func Path() (string, error) {
	if p := os.Getenv("CLIMENOLE_CONFIG"); p != "" {
		return p, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".climenole", "config.yaml"), nil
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

// Watch calls apply with the config at path, now and each time the file
// changes (checked every interval), until ctx ends. A file that cannot be
// read or is not valid is told to fail, and apply is not called: what was
// applied before stays.
func Watch(ctx context.Context, path string, interval time.Duration, apply func(*Config), fail func(error)) {
	var last string // the size and the time of the file read last; "" before the first
	check := func() {
		stamp := "none"
		if fi, err := os.Stat(path); err == nil {
			stamp = fmt.Sprint(fi.Size(), fi.ModTime().UnixNano())
		}
		if stamp == last {
			return
		}
		last = stamp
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
const Example = `# ~/.climenole/config.yaml: how climenole tells each level.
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
`
