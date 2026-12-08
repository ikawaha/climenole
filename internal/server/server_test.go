package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ikawaha/climenole/internal/service"
)

type nop struct{}

func (nop) Present(context.Context, service.Notice) []string { return nil }

func TestGuard(t *testing.T) {
	h := New(service.New(nop{}), "127.0.0.1:7320")
	tests := []struct {
		name, host, origin string
		want               int
	}{
		{"loopback", "127.0.0.1:7320", "", http.StatusOK},
		{"localhost", "localhost:7320", "", http.StatusOK},
		{"rebinding", "evil.example:7320", "", http.StatusForbidden},
		{"web page", "127.0.0.1:7320", "https://evil.example", http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/api/notifications", strings.NewReader(`{"message":"m"}`))
			r.Host = tt.host
			if tt.origin != "" {
				r.Header.Set("Origin", tt.origin)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tt.want {
				t.Errorf("status %d, want %d: %s", w.Code, tt.want, w.Body)
			}
		})
	}
}

func TestListenLoopbackOnly(t *testing.T) {
	if _, err := Listen("0.0.0.0:0"); err == nil {
		t.Fatal("listened beyond the loopback")
	}
	l, err := Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	l.Close()
}
