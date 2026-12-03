package manager

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

func TestParallelVSCodeTaskLaunchesSeparatePills(t *testing.T) {
	wsDir := t.TempDir()
	vscodeDir := filepath.Join(wsDir, ".vscode")
	_ = os.MkdirAll(vscodeDir, 0o755)

	parallelJSON := `{
		"version": "2.0.0",
		"tasks": [
			{ "label": "api", "type": "shell", "command": "Start-Sleep", "args": ["-Seconds", "10"] },
			{ "label": "web", "type": "shell", "command": "Start-Sleep", "args": ["-Seconds", "10"] },
			{ "label": "dev-all", "dependsOn": ["api", "web"], "dependsOrder": "parallel" }
		]
	}`
	_ = os.WriteFile(filepath.Join(vscodeDir, "tasks.json"), []byte(parallelJSON), 0o644)

	mainOutputs := 0
	mgr, err := NewManager(wsDir, func(eventName string, data any) {
		if eventName == "pty:output" {
			if payload, ok := data.(OutputPayload); ok && payload.TargetID == "main" {
				mainOutputs++
			}
		}
	})
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	mgr.wsStore = workspace.NewStore(t.TempDir())
	mgr.historyStore = NewHistoryStore(filepath.Join(t.TempDir(), "history.json"))
	defer mgr.Shutdown()

	res := mgr.RunVSCodeTask("dev-all", false)
	if !res.Started || !res.Stacked {
		t.Fatalf("expected parallel task to spawn stacked pills, got %+v", res)
	}
	if mgr.ProcessStack.Len() != 2 {
		t.Fatalf("expected 2 separate pills in ProcessStack for parallel tasks, got %d", mgr.ProcessStack.Len())
	}
	if mainOutputs != 0 {
		t.Fatalf("expected 0 main-pane outputs when launching parallel pills, got %d", mainOutputs)
	}
}

func TestTaskDependencyWaitsForPrerequisiteBeforeLaunchingDependent(t *testing.T) {
	wsDir := t.TempDir()
	vscodeDir := filepath.Join(wsDir, ".vscode")
	_ = os.MkdirAll(vscodeDir, 0o755)

	markerFile := filepath.Join(wsDir, "db_ready.txt")
	// `db` creates markerFile after 400ms; `backend` only writes "BACKEND_OK" if markerFile already exists!
	tasksJSON := `{
		"version": "2.0.0",
		"tasks": [
			{
				"label": "db",
				"type": "shell",
				"command": "Start-Sleep -Milliseconds 400; Set-Content -Path '` + strings.ReplaceAll(markerFile, `\`, `\\`) + `' -Value 'READY'"
			},
			{
				"label": "backend",
				"type": "shell",
				"dependsOn": ["db"],
				"command": "if (Test-Path '` + strings.ReplaceAll(markerFile, `\`, `\\`) + `') { Set-Content -Path '` + strings.ReplaceAll(filepath.Join(wsDir, "backend_ok.txt"), `\`, `\\`) + `' -Value 'OK' }"
			}
		]
	}`
	_ = os.WriteFile(filepath.Join(vscodeDir, "tasks.json"), []byte(tasksJSON), 0o644)

	mgr, err := NewManager(wsDir, nil)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	mgr.wsStore = workspace.NewStore(t.TempDir())
	mgr.historyStore = NewHistoryStore(filepath.Join(t.TempDir(), "history.json"))
	defer mgr.Shutdown()

	res := mgr.RunVSCodeTask("backend", false)
	if !res.Started {
		t.Fatalf("expected backend task chain to start, got %+v", res)
	}

	// Wait up to 8s for backend_ok.txt to appear (proving db finished BEFORE backend ran!)
	okFile := filepath.Join(wsDir, "backend_ok.txt")
	deadline := false
	for i := 0; i < 80; i++ {
		if data, err := os.ReadFile(okFile); err == nil && strings.Contains(string(data), "OK") {
			deadline = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !deadline {
		t.Fatal("backend did not wait for db prerequisite (backend_ok.txt was not created)")
	}
}
