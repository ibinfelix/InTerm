package manager

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompletePathCommandsAndExecutables(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "frontend", "src"), 0o755)
	_ = os.MkdirAll(filepath.Join(dir, "docs"), 0o755)
	_ = os.MkdirAll(filepath.Join(dir, "my folder"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "README.md"), []byte("hi"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "frontend", "app.exe"), []byte("bin"), 0o644)

	// cd only suggests directories
	resCD := completePathInDir("cd ", dir, 6)
	if !resCD.Active || len(resCD.Suggestions) != 3 {
		t.Fatalf("expected 3 dirs for 'cd ', got %+v", resCD)
	}
	for _, s := range resCD.Suggestions {
		if !s.IsDir {
			t.Fatalf("cd should only suggest directories, got file %+v", s)
		}
	}

	// Prefix completion + quoting for spaces
	resSpace := completePathInDir("cd my", dir, 6)
	if len(resSpace.Suggestions) == 0 || !strings.Contains(resSpace.Suggestions[0].FullCommand, `"my folder\"`) {
		t.Fatalf("expected quoted directory path for 'cd my', got %+v", resSpace)
	}

	// Direct executable path completion (.\frontend\ap -> .\frontend\app.exe)
	resExe := completePathInDir(`.\frontend\ap`, dir, 6)
	if !resExe.Active || len(resExe.Suggestions) == 0 || resExe.Suggestions[0].FullCommand != `.\frontend\app.exe` {
		t.Fatalf("expected executable completion '.\\frontend\\app.exe', got %+v", resExe)
	}
	if resExe.GhostText != `.\frontend\app.exe` {
		t.Fatalf("expected ghost text '.\\frontend\\app.exe', got %q", resExe.GhostText)
	}

	// Non-path command does not activate path completion
	resNonPath := completePathInDir("git status", dir, 6)
	if resNonPath.Active {
		t.Fatalf("expected non-path command not to activate path completion, got %+v", resNonPath)
	}
}
