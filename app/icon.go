package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

// trayIcon is the icon of the item in the menu bar: the flapper, a bladder
// on the end of a short stick, drawn in black on clear as a template, which
// macOS colors for the menu bar. 44 pixels, for 22 points on a Retina screen.
func trayIcon() []byte {
	const size = 44
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	cover := func(d, w float64) float64 { return math.Max(0, math.Min(1, w+0.5-d)) }
	// The stick, from the bottom left to the bladder.
	ax, ay, bx, by := 7.0, 38.0, 22.0, 23.0
	seg := func(x, y float64) float64 {
		dx, dy := bx-ax, by-ay
		t := math.Max(0, math.Min(1, ((x-ax)*dx+(y-ay)*dy)/(dx*dx+dy*dy)))
		return math.Hypot(x-(ax+t*dx), y-(ay+t*dy))
	}
	// The bladder: an ellipse leaning along the stick, filled.
	cx, cy, rx, ry := 28.5, 15.5, 12.0, 9.0
	ang := math.Pi / 4
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			u := (px-cx)*math.Cos(ang) - (py-cy)*math.Sin(ang)
			v := (px-cx)*math.Sin(ang) + (py-cy)*math.Cos(ang)
			e := math.Hypot(u/rx, v/ry)
			a := math.Max(0, math.Min(1, (1-e)*rx+0.5))
			a = math.Max(a, cover(seg(px, py), 2))
			if a > 0 {
				img.SetNRGBA(x, y, color.NRGBA{A: uint8(a * 255)})
			}
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}
