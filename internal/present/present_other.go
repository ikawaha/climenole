//go:build !darwin && !linux && !windows

package present

import (
	"context"
	"os/exec"

	"github.com/ikawaha/climenole/internal/service"
)

// Other systems have no notification center, sound nor voice climenole
// knows.

func notifyCenter(service.Notice) bool                { return false }
func soundCommand(string) *exec.Cmd                   { return nil }
func speechCommand(context.Context, string) *exec.Cmd { return nil }
