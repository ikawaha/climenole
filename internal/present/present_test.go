package present

import (
	"testing"

	"github.com/ikawaha/flapper/internal/service"
)

func TestSpeechOf(t *testing.T) {
	tests := []struct {
		n    service.Notice
		want string
	}{
		{service.Notice{Message: "done"}, "done"},
		{service.Notice{Message: "done", Source: "proj"}, "proj: done"},
		{service.Notice{Message: "it waits", Todo: "Approve it", Source: "proj"}, "proj: Approve it"},
	}
	for _, tt := range tests {
		if got := SpeechOf(tt.n); got != tt.want {
			t.Errorf("%+v: %q, want %q", tt.n, got, tt.want)
		}
	}
}
