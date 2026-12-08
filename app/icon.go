package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

// trayIcon is the icon of the item in the menu bar: a balloon, the bladder
// of the flapper blown up, with its knot and a wavy string, drawn in ink on
// clear: black as a template, which macOS colors for the menu bar, or a
// color for the trays of the other systems, which have no templates. A
// highlight is left clear on the balloon, so that it reads as round. 44
// pixels, for 22 points on a Retina screen.
func trayIcon(ink color.NRGBA) []byte {
	const size = 44
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	clamp := func(v float64) float64 { return math.Max(0, math.Min(1, v)) }

	// The balloon: an egg, wider at the top.
	const cx, cy, rx, ry = 22.0, 15.5, 12.0, 14.0
	balloon := func(x, y float64) float64 {
		dy := (y - cy) / ry
		w := rx * (1 - 0.12*dy) // narrower toward the knot
		e := math.Hypot((x-cx)/w, dy)
		return clamp((1 - e) * ry * 0.9)
	}
	// The highlight: a small clear oval at the top left.
	highlight := func(x, y float64) float64 {
		u, v := (x-16.5)/2.4, (y-9.5)/3.6
		return clamp((1 - math.Hypot(u, v)) * 3)
	}
	// The knot: a small triangle under the balloon.
	knot := func(x, y float64) float64 {
		if y < 29 || y > 32.5 {
			return 0
		}
		half := 1 + (y-29)*0.6
		return clamp(half + 0.5 - math.Abs(x-cx))
	}
	// The string: a wave down from the knot.
	str := func(x, y float64) float64 {
		if y < 32 || y > 43 {
			return 0
		}
		sx := cx + 2.2*math.Sin((y-32)/11*2*math.Pi)
		return clamp(1.3 + 0.5 - math.Abs(x-sx))
	}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			a := balloon(px, py) * (1 - highlight(px, py))
			a = math.Max(a, knot(px, py))
			a = math.Max(a, str(px, py))
			if a > 0 {
				img.SetNRGBA(x, y, color.NRGBA{ink.R, ink.G, ink.B, uint8(a * float64(ink.A))})
			}
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}
