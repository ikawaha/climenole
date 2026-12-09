package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>

// mouseLocation is where the mouse pointer is, in points, with (0, 0) at the
// bottom left of the primary screen and Y up, as AppKit tells it.
static NSPoint mouseLocation(void) {
	return [NSEvent mouseLocation];
}
*/
import "C"

import (
	"image/color"
	"os/exec"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// mouseLocation is where the mouse pointer is, in the points of AppKit: Y up
// from the bottom of the primary screen. [NSEvent mouseLocation] may be
// called off the main thread.
func mouseLocation() (x, y float64) {
	p := C.mouseLocation()
	return float64(p.x), float64(p.y)
}

// screenAtCursor is the screen of all with the mouse pointer.
func screenAtCursor(all []*application.Screen) *application.Screen {
	x, y := mouseLocation()
	return screenAtMouse(all, x, y)
}

// setTrayIcon gives the item in the menu bar the balloon, as a template that
// macOS colors for the menu bar.
func setTrayIcon(t *application.SystemTray) {
	t.SetTemplateIcon(trayIcon(color.NRGBA{A: 255}))
}

// overlays tells whether banners and flashes can be shown: they can.
const overlays = true

// systemLanguages are the languages the user prefers, the first first, by
// AppleLanguages.
func systemLanguages() []string {
	out, err := exec.Command("defaults", "read", "-g", "AppleLanguages").Output()
	if err != nil {
		return nil
	}
	return strings.FieldsFunc(string(out), func(r rune) bool { return strings.ContainsRune("(),\" \n", r) })
}
