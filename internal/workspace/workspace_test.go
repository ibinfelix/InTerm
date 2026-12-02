package workspace

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDetectorWalksUpwardAndCaches(t *testing.T) {
	root := t.TempDir()
	vscodeDir := filepath.Join(root, ".vscode")
	subDir := filepath.Join(root, "src", "nested")
	if err := os.MkdirAll(vscodeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vscodeDir, "tasks.json"), []byte(`{"version":"2.0.0","tasks":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}

	det := NewDetector()
	info := det.Detect(subDir)
	if !info.HasWorkspace || !info.HasVSCode || !info.HasTasksJSON || !info.IsGitRepo {
		t.Fatalf("expected full workspace markers, got %+v", info)
	}
	if filepath.Clean(info.Root) != filepath.Clean(root) {
		t.Fatalf("expected root %q, got %q", root, info.Root)
	}

	// Second call hits memory cache cleanly
	cached := det.Detect(subDir)
	if cached.Root != info.Root || len(cached.Markers) != len(info.Markers) {
		t.Fatalf("cache mismatch: %+v vs %+v", cached, info)
	}
}

func TestParseTasksJSONCAndWorkspaceFolderSubstitution(t *testing.T) {
	jsonc := `{
		// Single-line comment with http://example.com
		"version": "2.0.0",
		/* Multi-line
		   comment */
		"tasks": [
			{
				"label": "lint",
				"type": "shell",
				"command": "eslint",
				"args": ["${workspaceFolder}/src",],
			},
			{
				"label": "build",
				"type": "shell",
				"command": "npm",
				"args": ["run", "build"],
				"dependsOn": "lint",
				"group": {
					"kind": "build",
					"isDefault": true,
				},
				"options": {
					"cwd": "${workspaceFolder}",
				},
			},
			{
				"label": "dev",
				"type": "shell",
				"command": "vite",
				"dependsOn": ["lint", "build"],
				"dependsOrder": "parallel",
				"isBackground": true,
			},
		],
	}`

	parsed, err := ParseTasksJSONC([]byte(jsonc), `C:\proj\demo`)
	if err != nil {
		t.Fatalf("ParseTasksJSONC failed: %v", err)
	}
	if len(parsed.Tasks) != 3 {
		t.Fatalf("expected 3 tasks, got %d", len(parsed.Tasks))
	}
	if parsed.DefaultLabel != "build" {
		t.Fatalf("expected default task 'build', got %q", parsed.DefaultLabel)
	}
	if parsed.Tasks[0].Args[0] != `C:\proj\demo/src` {
		t.Fatalf("expected ${workspaceFolder} substitution, got %q", parsed.Tasks[0].Args[0])
	}
	if len(parsed.Tasks[1].DependsOn) != 1 || parsed.Tasks[1].DependsOn[0] != "lint" {
		t.Fatalf("expected single string dependsOn parsed, got %+v", parsed.Tasks[1].DependsOn)
	}
	if !parsed.Tasks[2].IsBackground || parsed.Tasks[2].DependsOrder != "parallel" || len(parsed.Tasks[2].DependsOn) != 2 {
		t.Fatalf("unexpected dev task metadata: %+v", parsed.Tasks[2])
	}
}

func TestParseGitPorcelainV2(t *testing.T) {
	sample := `# branch.oid 1234567890abcdef
# branch.head feature/glass-ui
# branch.upstream origin/feature/glass-ui
# branch.ab +2 -1
1 M. N... 100644 100644 100644 abc def staged.go
1 .M N... 100644 100644 100644 abc def modified.go
1 MM N... 100644 100644 100644 abc def both.go
? untracked.txt
? notes.md
`
	st := ParseGitPorcelainV2(sample)
	if !st.IsRepo || st.Branch != "feature/glass-ui" || st.Ahead != 2 || st.Behind != 1 {
		t.Fatalf("unexpected branch/ahead/behind: %+v", st)
	}
	if st.Staged != 2 || st.Modified != 2 || st.Untracked != 2 {
		t.Fatalf("expected 2 staged, 2 modified, 2 untracked; got %+v", st)
	}
}

func TestStoreBookmarksAndSettingsRoundTrip(t *testing.T) {
	store := NewStore(t.TempDir())
	now := time.Now().UTC().Truncate(time.Second)

	bookmarks := []Bookmark{
		{Name: "Older", Path: `C:\old`, LastOpened: now.Add(-time.Hour)},
		{Name: "Newer", Path: `C:\new`, LastOpened: now},
	}
	if err := store.SaveBookmarks(bookmarks); err != nil {
		t.Fatalf("SaveBookmarks failed: %v", err)
	}

	loaded, err := store.LoadBookmarks()
	if err != nil {
		t.Fatalf("LoadBookmarks failed: %v", err)
	}
	if len(loaded) != 2 || loaded[0].Name != "Newer" {
		t.Fatalf("expected sorted bookmarks with Newer first, got %+v", loaded)
	}

	type testCfg struct {
		Mode string `json:"mode"`
	}
	if err := store.SaveSettingsJSON(testCfg{Mode: "mica"}); err != nil {
		t.Fatalf("SaveSettingsJSON failed: %v", err)
	}
	var got testCfg
	ok, err := store.LoadSettingsJSON(&got)
	if err != nil || !ok || got.Mode != "mica" {
		t.Fatalf("LoadSettingsJSON got %+v ok=%v err=%v", got, ok, err)
	}
}
