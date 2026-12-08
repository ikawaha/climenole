package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
)

// settings are what the app keeps between its runs, in
// ~/Library/Application Support/climenole/settings.json.
type settings struct {
	Muted bool `json:"muted"`

	path string
}

func loadSettings() *settings {
	s := &settings{}
	dir, err := os.UserConfigDir()
	if err != nil {
		return s
	}
	s.path = filepath.Join(dir, "climenole", "settings.json")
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
