package manager

import (
	"encoding/json"
	"os"
	"path/filepath"

	"interm/internal/dsa"
)

// AppDataDir resolves %APPDATA%/InTerm (or fallback under user config dir) per SRS Section 6.
func AppDataDir() string {
	if appData := os.Getenv("APPDATA"); appData != "" {
		return filepath.Join(appData, "InTerm")
	}
	if cfg, err := os.UserConfigDir(); err == nil && cfg != "" {
		return filepath.Join(cfg, "InTerm")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".interm")
}

// HistoryStore persists CommandTrie history entries to %APPDATA%/InTerm/history.json (FR-8).
type HistoryStore struct {
	path string
}

// NewHistoryStore creates a HistoryStore pointing to %APPDATA%/InTerm/history.json (or custom path in tests).
func NewHistoryStore(customPath string) *HistoryStore {
	p := customPath
	if p == "" {
		p = filepath.Join(AppDataDir(), "history.json")
	}
	return &HistoryStore{path: p}
}

// Load reads persisted command entries and returns them. Missing file returns empty slice cleanly.
func (hs *HistoryStore) Load() ([]dsa.CommandEntry, error) {
	data, err := os.ReadFile(hs.path)
	if err != nil {
		if os.IsNotExist(err) {
			return []dsa.CommandEntry{}, nil
		}
		return nil, err
	}
	var entries []dsa.CommandEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return []dsa.CommandEntry{}, err
	}
	return entries, nil
}

// Save atomically writes history entries to disk.
func (hs *HistoryStore) Save(entries []dsa.CommandEntry) error {
	if err := os.MkdirAll(filepath.Dir(hs.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	tmp := hs.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, hs.path)
}
