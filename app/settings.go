package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"

	"github.com/ikawaha/climenole/internal/config"
)

// settings are what the app keeps between its runs, in its state file:
// ~/.local/state/climenole/state.json (config.StatePath).
type settings struct {
	Muted bool `json:"muted"`

	path string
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
