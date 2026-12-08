package main

import (
	"math"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/ikawaha/climenole/internal/config"
)

// fallbackScreen is the screen assumed when the app knows of none.
var fallbackScreen = &application.Screen{
	IsPrimary: true,
	Bounds:    application.Rect{Width: 1440, Height: 900},
	WorkArea:  application.Rect{Width: 1440, Height: 900},
}

// screens are the screens now, the primary one (with the menu bar) first.
func screens() []*application.Screen {
	all := application.Get().Screen.GetAll()
	if len(all) == 0 {
		return []*application.Screen{fallbackScreen}
	}
	return all
}

// bannerScreen is the screen to show the banners on, as the config says
// (config.ScreenMouse or config.ScreenPrimary).
func bannerScreen(which string) *application.Screen {
	all := screens()
	if which == config.ScreenPrimary {
		return primaryOf(all)
	}
	if s := screenAtCursor(all); s != nil {
		return s
	}
	return primaryOf(all)
}

// screenAtMouse is the screen of all with the mouse pointer at (x, y), in
// the points of AppKit (Y up from the bottom of the primary screen), or the
// primary screen when none has it.
func screenAtMouse(all []*application.Screen, x, y float64) *application.Screen {
	primary := primaryOf(all)
	// The screens of Wails have Y down from the top of the primary screen.
	pt := application.Point{
		X: int(math.Floor(x)),
		Y: int(math.Floor(float64(primary.Bounds.Height) - y)),
	}
	for _, s := range all {
		if s.Bounds.Contains(pt) {
			return s
		}
	}
	// The pointer at the very bottom edge is just outside of its screen.
	pt.Y--
	for _, s := range all {
		if s.Bounds.Contains(pt) {
			return s
		}
	}
	return primary
}

// screenByID is the screen of id among all, or the primary one when it is
// gone (a display was taken away).
func screenByID(all []*application.Screen, id string) *application.Screen {
	for _, s := range all {
		if s.ID == id {
			return s
		}
	}
	return primaryOf(all)
}

// primaryOf is the primary screen of all.
func primaryOf(all []*application.Screen) *application.Screen {
	for _, s := range all {
		if s.IsPrimary {
			return s
		}
	}
	if len(all) > 0 {
		return all[0]
	}
	return fallbackScreen
}

// flashArea is where the flash panel of s goes: the whole screen below the
// menu bar. AppKit moves a panel that covers the menu bar down below it,
// which would push its bottom edge off the screen; the Dock is covered,
// being below the panel.
func flashArea(s *application.Screen) application.Rect {
	top := max(s.WorkArea.Y, s.Bounds.Y)
	return application.Rect{X: s.Bounds.X, Y: top, Width: s.Bounds.Width, Height: s.Bounds.Y + s.Bounds.Height - top}
}
