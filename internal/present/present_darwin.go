package present

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"sync"

	"github.com/ikawaha/climenole/internal/service"
)

// notifyCenter shows n in the notification center with osascript. The texts
// are arguments of the script, never a part of it.
func notifyCenter(n service.Notice) bool {
	return start("osascript",
		"-e", "on run argv",
		"-e", "display notification (item 2 of argv) with title (item 1 of argv) subtitle (item 3 of argv)",
		"-e", "end run",
		"--", n.Title, n.Text(), n.Where())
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
	if v := voiceOf(text); v != "" {
		return exec.CommandContext(ctx, "say", "-v", v, "--", text)
	}
	return exec.CommandContext(ctx, "say", "--", text)
}

// voiceOf is the voice to read text in: "" for the voice of the system,
// which reads the language of the system; a voice of the language of text
// when it is another, so that a Japanese voice does not read English.
func voiceOf(text string) string {
	l := textLang(text)
	if l == "" || l == systemLang() {
		return ""
	}
	return voiceFor(sayVoices(), l)
}

// systemLang is the first language of the user in the system, or of LANG.
var systemLang = sync.OnceValue(func() string {
	if out, err := exec.Command("defaults", "read", "-g", "AppleLanguages").Output(); err == nil {
		for _, f := range strings.FieldsFunc(string(out), func(r rune) bool { return strings.ContainsRune("()\",\n\t ", r) }) {
			if l := langOf(f); l != "" {
				return l
			}
		}
	}
	return langOf(os.Getenv("LANG"))
})

// sayVoices is the list of the voices of say (say -v ?).
var sayVoices = sync.OnceValue(func() string {
	out, _ := exec.Command("say", "-v", "?").Output()
	return string(out)
})
