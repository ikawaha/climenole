package main

import (
	"image/color"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// screenAtCursor is nil: the pointer is not known on Linux, and the banners
// go to the primary screen.
func screenAtCursor([]*application.Screen) *application.Screen { return nil }

// setTrayIcon gives the item in the tray the balloon in blue, which shows on
// light and dark panels.
func setTrayIcon(t *application.SystemTray) {
	t.SetIcon(trayIcon(color.NRGBA{0x34, 0x78, 0xf6, 0xff}))
}

// overlays tells whether banners and flashes can be shown: on X11, but not
// on Wayland, where an app cannot place its windows nor keep them above
// the others. They are told by notifications there.
var overlays = os.Getenv("XDG_SESSION_TYPE") != "wayland" && os.Getenv("WAYLAND_DISPLAY") == ""

// systemLanguages are none beyond LC_ALL and LANG, which systemLang reads.
func systemLanguages() []string { return nil }
