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

// mouseLocation is where the mouse pointer is, in the points of AppKit: Y up
// from the bottom of the primary screen. [NSEvent mouseLocation] may be
// called off the main thread.
func mouseLocation() (x, y float64) {
	p := C.mouseLocation()
	return float64(p.x), float64(p.y)
}
