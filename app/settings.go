package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/ikawaha/climenole/internal/config"
)

// settings are what the app keeps between its runs, in its state file:
// ~/.local/state/climenole/state.json (config.StatePath).
type settings struct {
	Muted bool `json:"muted"`
	// QuietUntil is until when the notifications are quiet; zero for not.
	QuietUntil time.Time `json:"quiet_until,omitzero"`
	// TodoOnTop is whether the window of the TODOs keeps on top of the
	// others.
	TodoOnTop bool `json:"todo_on_top,omitempty"`

	path string
	mu   sync.Mutex // the fields, and the file
}

// setMuted keeps whether the notifications are muted.
func (s *settings) setMuted(on bool) {
	s.mu.Lock()
	s.Muted = on
	s.mu.Unlock()
	s.save()
}

// setQuiet keeps until when the notifications are quiet.
func (s *settings) setQuiet(until time.Time) {
	s.mu.Lock()
	s.QuietUntil = until
	s.mu.Unlock()
	s.save()
}

// setTodoOnTop keeps whether the window of the TODOs keeps on top.
func (s *settings) setTodoOnTop(on bool) {
	s.mu.Lock()
	s.TodoOnTop = on
	s.mu.Unlock()
	s.save()
}

func loadSettings() *settings {
	s := &settings{}
	path, err := config.StatePath()
	if err != nil {
		log.Printf("settings: %v", err)
		return s
	}
	s.path = path
	if b, err := os.ReadFile(s.path); err == nil {
		if err := json.Unmarshal(b, s); err != nil {
			log.Printf("settings: %v", err)
		}
	}
	return s
}

func (s *settings) save() {
	if s.path == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		log.Printf("settings: %v", err)
		return
	}
	if err := os.WriteFile(s.path, b, 0o600); err != nil {
		log.Printf("settings: %v", err)
	}
}
