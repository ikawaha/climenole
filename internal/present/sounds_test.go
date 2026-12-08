package present

import "testing"

// Each name of Sounds has a sound on each system.
func TestSounds(t *testing.T) {
	for _, s := range Sounds {
		if freedesktopSounds[s] == "" || windowsSounds[s] == "" {
			t.Errorf("%s: freedesktop %q, windows %q", s, freedesktopSounds[s], windowsSounds[s])
		}
	}
	if len(freedesktopSounds) != len(Sounds) || len(windowsSounds) != len(Sounds) {
		t.Errorf("more sounds than names: %d, %d", len(freedesktopSounds), len(windowsSounds))
	}
}
