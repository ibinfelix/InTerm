package manager

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"interm/internal/dsa"
	"interm/internal/workspace"
)

func TestWorkspaceDetectionTasksDAGAndCommandTrieIndexing(t *testing.T) {
	wsDir := t.TempDir()
	vscodeDir := filepath.Join(wsDir, ".vscode")
	if err := os.MkdirAll(vscodeDir, 0o755); err != nil {
		t.Fatal(err)
	}

	tasksJSON := `{
		// Test JSONC tasks file
		"version": "2.0.0",
		"tasks": [
			{
				"label": "prep",
				"type": "shell",
				"command": "Write-Output",
				"args": ["PREP_OK"],
			},
			{
				"label": "build",
				"type": "shell",
				"command": "Write-Output",
				"args": ["BUILD_OK"],
				"dependsOn": "prep",
				"group": { "kind": "build", "isDefault": true },
			},
		],
	}`
	if err := os.WriteFile(filepath.Join(vscodeDir, "tasks.json"), []byte(tasksJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr, err := NewManager(wsDir, nil)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	// Isolate persistent stores so tests don't touch user's %APPDATA%
	mgr.wsStore = workspace.NewStore(t.TempDir())
	mgr.historyStore = NewHistoryStore(filepath.Join(t.TempDir(), "history.json"))
	defer mgr.Shutdown()

	state := mgr.GetWorkspaceState()
	if !state.Info.HasTasksJSON || state.DefaultTaskLabel != "build" || len(state.Tasks) != 2 {
		t.Fatalf("unexpected workspace state: %+v", state)
	}

	// Verify dynamic CommandTrie indexing of `task <label>` (FR-8 & FR-13)
	res := mgr.SearchCommands("task bu", 5)
	if res.Mode != dsa.QueryModePrefix || res.GhostText != "task build" {
		t.Fatalf("expected 'task build' in CommandTrie, got %+v", res)
	}

	// Verify TaskDAG stats populated for FR-11 Inspector
	dagStats := mgr.TaskDAG.Stats()
	if dagStats.TaskCount != 2 || dagStats.EdgeCount != 1 || dagStats.CycleStatus != dsa.CycleStatusOK {
		t.Fatalf("unexpected TaskDAG stats: %+v", dagStats)
	}
}

func TestWorkspaceCircularTaskRejectionAndBookmarkSwitching(t *testing.T) {
	wsA := t.TempDir()
	wsB := t.TempDir()

	// Create cyclic tasks.json in wsA
	vscodeA := filepath.Join(wsA, ".vscode")
	_ = os.MkdirAll(vscodeA, 0o755)
	cyclic := `{
		"version": "2.0.0",
		"tasks": [
			{ "label": "a", "command": "echo a", "dependsOn": "b" },
			{ "label": "b", "command": "echo b", "dependsOn": "a" }
		]
	}`
	_ = os.WriteFile(filepath.Join(vscodeA, "tasks.json"), []byte(cyclic), 0o644)

	mgr, err := NewManager(wsA, nil)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	mgr.wsStore = workspace.NewStore(t.TempDir())
	mgr.historyStore = NewHistoryStore(filepath.Join(t.TempDir(), "history.json"))
	mgr.bookmarks = nil
	defer mgr.Shutdown()

	// Circular task must be rejected cleanly
	runRes := mgr.RunVSCodeTask("a", false)
	if runRes.Started || !strings.Contains(strings.ToLower(runRes.Error), "circular") {
		t.Fatalf("expected circular dependency rejection, got %+v", runRes)
	}

	// Bookmark wsA, start a stacked process tagged with wsA, then switch to wsB
	mgr.BookmarkCurrentWorkspace("Alpha")
	procRes := mgr.ExecuteCommand("Start-Sleep -Seconds 10", true)
	if !procRes.Started || !procRes.Stacked {
		t.Fatalf("expected stacked process in wsA, got %+v", procRes)
	}

	if err := mgr.SwitchWorkspace(wsB); err != nil {
		t.Fatalf("SwitchWorkspace(wsB) failed: %v", err)
	}

	// Running pill from wsA must remain alive and keep its originating workspace tag!
	info, ok := mgr.ProcessStack.Get(procRes.ProcessID)
	if !ok || info.Status != dsa.ProcessRunning || info.WorkspaceTag != filepath.Base(wsA) {
		t.Fatalf("expected pill to remain running with wsA tag %q, got %+v ok=%v", filepath.Base(wsA), info, ok)
	}

	// Switching to wsB clears stale tasks from wsA in TaskDAG
	if mgr.TaskDAG.Stats().TaskCount != 0 {
		t.Fatalf("expected TaskDAG reset on workspace switch to wsB, got %+v", mgr.TaskDAG.Stats())
	}
}
