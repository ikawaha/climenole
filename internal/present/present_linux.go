package present

import (
	"context"
	"os"
	"os/exec"

	"github.com/ikawaha/climenole/internal/service"
)

// notifyCenter shows n with notify-send (the notification server of the
// desktop, by D-Bus), urgent for error and attention, which stay until
// clicked on most desktops. The texts are arguments after --.
func notifyCenter(n service.Notice) bool {
	if _, err := exec.LookPath("notify-send"); err != nil {
		return false
	}
	urgency := "normal"
	if n.Sticky() {
		urgency = "critical"
	}
	title := n.Title
	if w := n.Where(); w != "" {
		title += " — " + w
	}
	return start("notify-send", "--app-name=climenole", "--urgency="+urgency, "--", title, n.Text())
}

// soundDir is where the freedesktop sound theme is.
const soundDir = "/usr/share/sounds/freedesktop/stereo/"

// soundCommand plays the sound of the freedesktop theme for name: by
// canberra-gtk-play, which follows the theme of the desktop, or by paplay.
func soundCommand(name string) *exec.Cmd {
	id := freedesktopSounds[name]
	if _, err := exec.LookPath("canberra-gtk-play"); err == nil {
		return exec.Command("canberra-gtk-play", "--id="+id, "--description=climenole")
	}
	if _, err := exec.LookPath("paplay"); err != nil {
		return nil
	}
	file := soundDir + id + ".oga"
	if _, err := os.Stat(file); err != nil {
		file = soundDir + "bell.oga"
	}
	return exec.Command("paplay", file)
}

// speechCommand reads text aloud by spd-say (speech-dispatcher), or by
// espeak-ng; nil when there is neither. The text is an argument after --.
func speechCommand(ctx context.Context, text string) *exec.Cmd {
	if _, err := exec.LookPath("spd-say"); err == nil {
		return exec.CommandContext(ctx, "spd-say", "--wait", "--", text)
	}
	if _, err := exec.LookPath("espeak-ng"); err == nil {
		return exec.CommandContext(ctx, "espeak-ng", "--", text)
	}
	return nil
}
