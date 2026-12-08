package main

import (
	"image/color"
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"
)

var getCursorPos = syscall.NewLazyDLL("user32.dll").NewProc("GetCursorPos")

// screenAtCursor is the screen with the mouse pointer, by GetCursorPos in
// physical pixels; nil when it is not known.
func screenAtCursor([]*application.Screen) *application.Screen {
	var p struct{ X, Y int32 }
	if r, _, _ := getCursorPos.Call(uintptr(unsafe.Pointer(&p))); r == 0 {
		return nil
	}
	return application.Get().Screen.ScreenNearestPhysicalPoint(application.Point{X: int(p.X), Y: int(p.Y)})
}

// setTrayIcon gives the item in the tray the balloon in blue, which shows on
// light and dark taskbars: Windows has no template icons.
func setTrayIcon(t *application.SystemTray) {
	t.SetIcon(trayIcon(color.NRGBA{0x34, 0x78, 0xf6, 0xff}))
}

// overlays tells whether banners and flashes can be shown: they can.
const overlays = true

// systemLanguages are the languages of the user interface of Windows, the
// first first (ja-JP, en-US).
func systemLanguages() []string {
	langs, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil {
		return nil
	}
	return langs
}
