package workspace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Bookmark represents a saved workspace entry persisted in workspaces.json (FR-16).
type Bookmark struct {
	Name       string    `json:"name"`
	Path       string    `json:"path"`
	LastOpened time.Time `json:"last_opened"`
}

// AppDataDir returns %APPDATA%/InTerm (or fallback) per SRS Section 6.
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

// Store persists workspaces.json (FR-16) and settings.json (FR-17) locally under %APPDATA%/InTerm/.
type Store struct {
	workspacesPath string
	settingsPath   string
}

// NewStore creates a Store under baseDir (defaults to %APPDATA%/InTerm/).
func NewStore(baseDir string) *Store {
	if strings.TrimSpace(baseDir) == "" {
		baseDir = AppDataDir()
	}
	return &Store{
		workspacesPath: filepath.Join(baseDir, "workspaces.json"),
		settingsPath:   filepath.Join(baseDir, "settings.json"),
	}
}

// LoadBookmarks reads saved workspace bookmarks sorted by most recently opened.
func (s *Store) LoadBookmarks() ([]Bookmark, error) {
	data, err := os.ReadFile(s.workspacesPath)
	if err != nil {
		if os.IsNotExist(err) {
			return []Bookmark{}, nil
		}
		return nil, err
	}
	var list []Bookmark
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, err
	}
	sortBookmarks(list)
	return list, nil
}

// SaveBookmarks atomically writes bookmarks to workspaces.json.
func (s *Store) SaveBookmarks(list []Bookmark) error {
	cp := make([]Bookmark, len(list))
	copy(cp, list)
	sortBookmarks(cp)
	return atomicWriteJSON(s.workspacesPath, cp)
}

// LoadSettingsJSON reads raw settings.json bytes into dest. Returns (false, nil) if file doesn't exist.
func (s *Store) LoadSettingsJSON(dest any) (bool, error) {
	data, err := os.ReadFile(s.settingsPath)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	if err := json.Unmarshal(data, dest); err != nil {
		return false, err
	}
	return true, nil
}

// SaveSettingsJSON atomically persists settings to settings.json.
func (s *Store) SaveSettingsJSON(src any) error {
	return atomicWriteJSON(s.settingsPath, src)
}

func sortBookmarks(list []Bookmark) {
	sort.Slice(list, func(i, j int) bool {
		if list[i].LastOpened.Equal(list[j].LastOpened) {
			return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name)
		}
		return list[i].LastOpened.After(list[j].LastOpened)
	})
}

func atomicWriteJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
