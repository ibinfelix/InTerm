package workspace

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// WorkspaceInfo describes a detected project workspace for a directory (FR-12).
type WorkspaceInfo struct {
	Cwd           string   `json:"cwd"`
	Root          string   `json:"root"`
	Name          string   `json:"name"`
	HasWorkspace  bool     `json:"hasWorkspace"`
	HasVSCode     bool     `json:"hasVSCode"`
	HasTasksJSON  bool     `json:"hasTasksJson"`
	TasksJSONPath string   `json:"tasksJsonPath,omitempty"`
	IsGitRepo     bool     `json:"isGitRepo"`
	GitRoot       string   `json:"gitRoot,omitempty"`
	Markers       []string `json:"markers"`
}

// Detector walks upward from a cwd to find workspace markers and caches results in memory (FR-12).
type Detector struct {
	mu    sync.RWMutex
	cache map[string]WorkspaceInfo
}

// NewDetector initializes a workspace Detector with an in-memory cache.
func NewDetector() *Detector {
	return &Detector{
		cache: make(map[string]WorkspaceInfo),
	}
}

// Invalidate clears the in-memory detection cache (e.g., if workspace files changed).
func (d *Detector) Invalidate() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.cache = make(map[string]WorkspaceInfo)
}

// Detect resolves workspace metadata for cwd by walking upward toward the filesystem root.
// Results are cached in memory by normalized cwd for instant prompt updates.
func (d *Detector) Detect(cwd string) WorkspaceInfo {
	norm := normalizePath(cwd)
	if norm == "" {
		return WorkspaceInfo{}
	}

	d.mu.RLock()
	if cached, ok := d.cache[norm]; ok {
		d.mu.RUnlock()
		return cached
	}
	d.mu.RUnlock()

	info := d.walkUpward(norm)

	d.mu.Lock()
	d.cache[norm] = info
	d.mu.Unlock()
	return info
}

func (d *Detector) walkUpward(startDir string) WorkspaceInfo {
	info := WorkspaceInfo{
		Cwd:     startDir,
		Root:    startDir,
		Name:    filepath.Base(startDir),
		Markers: []string{},
	}

	markerSet := make(map[string]struct{})
	curr := startDir
	var primaryRoot string

	for {
		dirMarkers, hasVSCode, tasksPath, hasGit := inspectDir(curr)
		if hasGit && !info.IsGitRepo {
			info.IsGitRepo = true
			info.GitRoot = curr
		}
		if hasVSCode && !info.HasVSCode {
			info.HasVSCode = true
		}
		if tasksPath != "" && !info.HasTasksJSON {
			info.HasTasksJSON = true
			info.TasksJSONPath = tasksPath
		}
		if len(dirMarkers) > 0 {
			for _, m := range dirMarkers {
				markerSet[m] = struct{}{}
			}
			if primaryRoot == "" {
				primaryRoot = curr
			}
		}

		parent := filepath.Dir(curr)
		if parent == curr {
			break
		}
		curr = parent
	}

	if primaryRoot != "" {
		info.HasWorkspace = true
		info.Root = primaryRoot
		info.Name = filepath.Base(primaryRoot)
	} else if info.IsGitRepo {
		info.HasWorkspace = true
		info.Root = info.GitRoot
		info.Name = filepath.Base(info.GitRoot)
	}

	markers := make([]string, 0, len(markerSet))
	for m := range markerSet {
		markers = append(markers, m)
	}
	sort.Strings(markers)
	info.Markers = markers
	return info
}

func inspectDir(dir string) (markers []string, hasVSCode bool, tasksPath string, hasGit bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, false, "", false
	}

	found := make(map[string]struct{})
	for _, entry := range entries {
		name := entry.Name()
		lower := strings.ToLower(name)
		switch {
		case lower == ".git":
			hasGit = true
			found[".git"] = struct{}{}
		case lower == ".vscode" && entry.IsDir():
			hasVSCode = true
			candidate := filepath.Join(dir, name, "tasks.json")
			if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
				tasksPath = candidate
				found[".vscode/tasks.json"] = struct{}{}
			}
		case lower == "package.json":
			found["package.json"] = struct{}{}
		case lower == "go.mod":
			found["go.mod"] = struct{}{}
		case lower == "pyproject.toml":
			found["pyproject.toml"] = struct{}{}
		case strings.HasSuffix(lower, ".sln"):
			found["*.sln"] = struct{}{}
		case strings.HasSuffix(lower, ".csproj"):
			found["*.csproj"] = struct{}{}
		}
	}

	markers = make([]string, 0, len(found))
	for m := range found {
		markers = append(markers, m)
	}
	return markers, hasVSCode, tasksPath, hasGit
}

func normalizePath(p string) string {
	trimmed := strings.TrimSpace(p)
	if trimmed == "" {
		return ""
	}
	if abs, err := filepath.Abs(trimmed); err == nil {
		return filepath.Clean(abs)
	}
	return filepath.Clean(trimmed)
}
