package main

import (
	"testing"
	"time"
)

func TestNextMorning(t *testing.T) {
	jst := time.FixedZone("JST", 9*60*60)
	tests := []struct{ now, want time.Time }{
		{time.Date(2026, 12, 8, 18, 0, 0, 0, jst), time.Date(2026, 12, 9, 9, 0, 0, 0, jst)},
		{time.Date(2026, 12, 8, 7, 30, 0, 0, jst), time.Date(2026, 12, 8, 9, 0, 0, 0, jst)},
		{time.Date(2026, 12, 8, 9, 0, 0, 0, jst), time.Date(2026, 12, 9, 9, 0, 0, 0, jst)},
		{time.Date(2026, 12, 31, 23, 0, 0, 0, jst), time.Date(2027, 1, 1, 9, 0, 0, 0, jst)},
	}
	for _, tt := range tests {
		if got := nextMorning(tt.now); !got.Equal(tt.want) {
			t.Errorf("%v: %v, want %v", tt.now, got, tt.want)
		}
	}
}
