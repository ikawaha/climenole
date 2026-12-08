package present

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"

	"git.sr.ht/~jackmordaunt/go-toast/v2"

	"github.com/ikawaha/climenole/internal/service"
)

// notifyCenter shows n as a toast, silent: the sound channel plays the
// sound. error and attention stay longer.
func notifyCenter(n service.Notice) bool {
	title := n.Title
	if w := n.Where(); w != "" {
		title += " — " + w
	}
	t := toast.Notification{AppID: "climenole", Title: title, Body: n.Text(), Audio: toast.Silent, Duration: toast.Short}
	if n.Sticky() {
		t.Duration = toast.Long
	}
	if err := t.Push(); err != nil {
		slog.Warn("toast", "err", err)
		return false
	}
	return true
}

// The scripts of PowerShell, which read the file and the text from the
// environment: they are never a part of a script.
const (
	soundScript  = `(New-Object Media.SoundPlayer $env:CLIMENOLE_SOUND_FILE).PlaySync()`
	speechScript = `Add-Type -AssemblyName System.Speech; (New-Object System.Speech.Synthesis.SpeechSynthesizer).Speak($env:CLIMENOLE_SPEECH)`
)

// powershell runs script with the variables env.
func powershell(ctx context.Context, script string, env ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Env = append(os.Environ(), env...)
	return cmd
}

// soundCommand plays the sound of Windows (C:\Windows\Media) for name.
func soundCommand(name string) *exec.Cmd {
	dir := filepath.Join(os.Getenv("SystemRoot"), "Media")
	file := filepath.Join(dir, windowsSounds[name])
	if _, err := os.Stat(file); err != nil {
		file = filepath.Join(dir, windowsSounds["Glass"])
	}
	return powershell(context.Background(), soundScript, "CLIMENOLE_SOUND_FILE="+file)
}

// speechCommand reads text aloud by System.Speech.
func speechCommand(ctx context.Context, text string) *exec.Cmd {
	return powershell(ctx, speechScript, "CLIMENOLE_SPEECH="+text)
}
