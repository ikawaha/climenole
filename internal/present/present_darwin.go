package present

import (
	"context"
	"os/exec"

	"github.com/ikawaha/climenole/internal/service"
)

// notifyCenter shows n in the notification center with osascript. The texts
// are arguments of the script, never a part of it.
func notifyCenter(n service.Notice) bool {
	return start("osascript",
		"-e", "on run argv",
		"-e", "display notification (item 2 of argv) with title (item 1 of argv) subtitle (item 3 of argv)",
		"-e", "end run",
		"--", n.Title, n.Message, n.Source)
}

// soundCommand plays the sound of the system name.
func soundCommand(name string) *exec.Cmd {
	return exec.Command("afplay", "/System/Library/Sounds/"+name+".aiff")
}

// speechCommand reads text aloud, or is nil when it cannot. The text is an
// argument after --.
func speechCommand(ctx context.Context, text string) *exec.Cmd {
	if _, err := exec.LookPath("say"); err != nil {
		return nil
	}
	return exec.CommandContext(ctx, "say", "--", text)
}
