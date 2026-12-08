// Package present tells notifications with what the system has, for
// `climenole serve` without the app, and the sounds and the voices of the
// app:
//
//   - macOS: osascript for the notification center, afplay for a sound and
//     say for a voice.
//   - Linux: notify-send, canberra-gtk-play or paplay (the freedesktop
//     sound theme), and spd-say or espeak-ng.
//   - Windows: a toast, and PowerShell for a sound (C:\Windows\Media) and a
//     voice (System.Speech).
//
// The texts are arguments or environment variables of the commands, never
// a part of a command line or a script.
package present

import (
	"context"
	"log/slog"
	"os/exec"
	"slices"
	"sync"
	"time"

	"github.com/ikawaha/climenole/internal/service"
)

// Sounds are the names of the sounds: those of macOS, in
// /System/Library/Sounds. The other systems play one of their own for each
// (sounds.go).
var Sounds = []string{"Basso", "Blow", "Bottle", "Frog", "Funk", "Glass", "Hero", "Morse", "Ping", "Pop", "Purr", "Sosumi", "Submarine", "Tink"}

// maxSpeech is how many characters of a message are read aloud.
const maxSpeech = 200

// commandTimeout is how long a sound or a voice may take.
const commandTimeout = 30 * time.Second

// Voice plays sounds and reads messages aloud, one voice at a time so that
// notifications that come together do not talk over each other.
type Voice struct {
	speaking sync.Mutex
}

// PlaySound plays the sound of the system name, without waiting for it to
// end. It tells false for a name that is not one of Sounds.
func (v *Voice) PlaySound(name string) bool {
	if !slices.Contains(Sounds, name) {
		return false
	}
	cmd := soundCommand(name)
	if cmd == nil {
		return false
	}
	return startCmd(cmd)
}

// Speak reads text aloud after the voices before it, without waiting.
func (v *Voice) Speak(text string) bool {
	if r := []rune(text); len(r) > maxSpeech {
		text = string(r[:maxSpeech])
	}
	if speechCommand(context.Background(), text) == nil {
		return false
	}
	go func() {
		v.speaking.Lock()
		defer v.speaking.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
		defer cancel()
		if cmd := speechCommand(ctx, text); cmd != nil {
			if err := cmd.Run(); err != nil {
				slog.Warn("speech", "command", cmd.Path, "err", err)
			}
		}
	}()
	return true
}

// start runs a command of the system in the background.
func start(name string, args ...string) bool {
	return startCmd(exec.Command(name, args...))
}

// startCmd runs cmd in the background, for commandTimeout at most.
func startCmd(cmd *exec.Cmd) bool {
	if err := cmd.Start(); err != nil {
		slog.Warn("start", "command", cmd.Path, "err", err)
		return false
	}
	t := time.AfterFunc(commandTimeout, func() { _ = cmd.Process.Kill() })
	go func() {
		_ = cmd.Wait()
		t.Stop()
	}()
	return true
}

// SpeechOf is what is read aloud of n: what to do when it is said, or else
// what happened.
func SpeechOf(n service.Notice) string {
	text := n.Message
	if n.Todo != "" {
		text = n.Todo
	}
	if n.Source != "" {
		return n.Source + ": " + text
	}
	return text
}

// Headless tells notifications without the app: in the notification center
// of the system, with sounds and voices. It has no banner nor flash, and
// tells those in the notification center instead.
type Headless struct {
	Voice Voice
}

var _ service.Presenter = (*Headless)(nil)

// Present tells n.
func (h *Headless) Present(_ context.Context, n service.Notice) []string {
	var told []string
	center := false
	for _, c := range n.Channels {
		switch c {
		case service.Notification, service.Banner, service.Flash:
			if !center && notifyCenter(n) {
				told = append(told, service.Notification)
			}
			center = true
		case service.Sound:
			if h.Voice.PlaySound(n.Sound) {
				told = append(told, c)
			}
		case service.Speech:
			if h.Voice.Speak(SpeechOf(n)) {
				told = append(told, c)
			}
		}
	}
	return told
}
