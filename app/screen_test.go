package main

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Two screens as Wails tells them: the primary 1440x900 one, and a
// 2560x1440 one at its right whose top is 300 points above it.
var testScreens = []*application.Screen{
	{ID: "1", IsPrimary: true, Bounds: application.Rect{X: 0, Y: 0, Width: 1440, Height: 900}},
	{ID: "2", Bounds: application.Rect{X: 1440, Y: -300, Width: 2560, Height: 1440}},
}

func TestScreenAtMouse(t *testing.T) {
	tests := []struct {
		name string
		x, y float64 // in the points of AppKit: Y up from the bottom of the primary screen
		want string
	}{
		{"primary", 100, 100, "1"},
		{"top left of the primary", 0, 900, "1"},
		{"the other screen", 2000, 500, "2"},
		{"above the primary, on the other screen", 1500, 1100, "2"},
		{"bottom edge of the primary", 10, 0, "1"},
		{"nowhere", -50, -50, "1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := screenAtMouse(testScreens, tt.x, tt.y); got.ID != tt.want {
				t.Errorf("screen %s, want %s", got.ID, tt.want)
			}
		})
	}
}

func TestScreenByID(t *testing.T) {
	if got := screenByID(testScreens, "2"); got.ID != "2" {
		t.Errorf("screen %s, want 2", got.ID)
	}
	if got := screenByID(testScreens, "gone"); got.ID != "1" {
		t.Errorf("a screen taken away: %s, want the primary", got.ID)
	}
	if got := primaryOf(nil); got != fallbackScreen {
		t.Errorf("no screens: %+v", got)
	}
}

func TestFlashArea(t *testing.T) {
	s := &application.Screen{
		Bounds:   application.Rect{X: 1512, Y: 0, Width: 3440, Height: 1440},
		WorkArea: application.Rect{X: 1512, Y: 31, Width: 3440, Height: 1340}, // the Dock below
	}
	want := application.Rect{X: 1512, Y: 31, Width: 3440, Height: 1409}
	if got := flashArea(s); got != want {
		t.Errorf("%+v, want %+v", got, want)
	}
}
