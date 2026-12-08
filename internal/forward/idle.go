package forward

import (
	"context"
	"errors"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"time"
)

// idlePattern finds the idle time of the HID system, in nanoseconds, in
// the output of ioreg.
var idlePattern = regexp.MustCompile(`"HIDIdleTime" = (\d+)`)

// IdleTime is how long the keyboard, the mouse and the trackpad of the Mac
// have not been used, by ioreg. It is not known on other systems.
func IdleTime() (time.Duration, error) {
	if runtime.GOOS != "darwin" {
		return 0, errors.ErrUnsupported
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ioreg", "-c", "IOHIDSystem", "-d", "4", "-r", "-k", "HIDIdleTime").Output()
	if err != nil {
		return 0, err
	}
	return parseIdle(out)
}

// parseIdle reads the idle time in the output of ioreg.
func parseIdle(out []byte) (time.Duration, error) {
	m := idlePattern.FindSubmatch(out)
	if m == nil {
		return 0, errors.New("no HIDIdleTime in the output of ioreg")
	}
	ns, err := strconv.ParseInt(string(m[1]), 10, 64)
	if err != nil {
		return 0, err
	}
	return time.Duration(ns), nil
}
