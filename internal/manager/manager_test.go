package manager

import (
	"path/filepath"
	"sync"
	"testing"
	"time"

	"interm/internal/workspace"
)

func TestInstantStackKeywordMatching(t *testing.T) {
	mgr, err := NewManager("", nil)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}

	cases := []struct {
		cmd  string
		want bool
	}{
		{"claude", true},
		{"claude --resume", true},
		{"npm run dev", true},
		{"NPM RUN DEV -- --port 3000", true},
		{"dotnet watch run", true},
		{"vite", true},
		{"uvicorn app:main --reload", true},
		{"git status", false},
		{"npm run build", false},
		{"vitest", false}, // Must not falsely match "vite" prefix without token boundary
	}

	for _, tc := range cases {
		if got := mgr.MatchesInstantStackKeyword(tc.cmd); got != tc.want {
			t.Errorf("MatchesInstantStackKeyword(%q) = %v, want %v", tc.cmd, got, tc.want)
		}
	}

	inlineCases := []struct {
		cmd  string
		want bool
	}{
		{"dir", true},
		{"tree /f", true},
		{"git branch", true},
		{"git status", true},
		{"ls -la", true},
		{"man ls", true},
		{"Get-Help Get-Process", true},
		{"less README.md", true},
		{"docker run --help", true},
		{"git commit -h", true},
		{"go help build", true},
		{"tail -n 20 app.log", true},
		{"tail -f app.log", false},
		{"Start-Sleep -Seconds 10", false},
		{"npm run dev", false},
	}
	for _, tc := range inlineCases {
		if got := isInlineOnlyCommand(tc.cmd); got != tc.want {
			t.Errorf("isInlineOnlyCommand(%q) = %v, want %v", tc.cmd, got, tc.want)
		}
	}
	if !isInteractiveInlineCommand("man ls") || !isInteractiveInlineCommand("less README.md") || isInteractiveInlineCommand("dir") {
		t.Error("unexpected isInteractiveInlineCommand classification")
	}
}

func TestAutoStackGraceTimerAndProcessKill(t *testing.T) {
	var mu sync.Mutex
	addedCh := make(chan ProcessStatePayload, 2)
	removedCh := make(chan string, 2)

	mgr, err := NewManager("", func(eventName string, data any) {
		mu.Lock()
		defer mu.Unlock()
		switch eventName {
		case "process:added":
			if p, ok := data.(ProcessStatePayload); ok {
				addedCh <- p
			}
		case "process:removed":
			if m, ok := data.(map[string]string); ok {
				removedCh <- m["id"]
			}
		}
	})
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	mgr.wsStore = workspace.NewStore(t.TempDir())
	mgr.historyStore = NewHistoryStore(filepath.Join(t.TempDir(), "history.json"))
	defer mgr.Shutdown()

	// Use short 150ms grace timer for fast automated verification
	s := mgr.GetSettings()
	s.AutoStackTimeoutMs = 150
	mgr.UpdateSettings(s)

	res := mgr.ExecuteCommand("Start-Sleep -Seconds 15", false)
	if !res.Started || res.Stacked {
		t.Fatalf("expected foreground start before grace period, got %+v", res)
	}

	var stacked ProcessStatePayload
	select {
	case stacked = <-addedCh:
	case <-time.After(4 * time.Second):
		t.Fatal("timed out waiting for auto-stack promotion")
	}

	if mgr.ProcessStack.Len() != 1 || mgr.ProcessStack.RunningCount() != 1 {
		t.Fatalf("expected 1 running stacked process, got len=%d running=%d", mgr.ProcessStack.Len(), mgr.ProcessStack.RunningCount())
	}

	// Kill running process cleanly via FR-5/FR-9
	if !mgr.KillOrDismissProcess(stacked.Process.ID) {
		t.Fatal("expected KillOrDismissProcess to return true")
	}

	select {
	case id := <-removedCh:
		if id != stacked.Process.ID {
			t.Fatalf("removed id got %q want %q", id, stacked.Process.ID)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("timed out waiting for process:removed event")
	}

	if mgr.ProcessStack.Len() != 0 {
		t.Fatalf("expected empty ProcessStack after kill, got %d", mgr.ProcessStack.Len())
	}
}

func TestManualCtrlEnterStackAndRestart(t *testing.T) {
	mgr, err := NewManager("", nil)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	mgr.wsStore = workspace.NewStore(t.TempDir())
	mgr.historyStore = NewHistoryStore(filepath.Join(t.TempDir(), "history.json"))
	defer mgr.Shutdown()

	res := mgr.ExecuteCommand("Start-Sleep -Seconds 10", true)
	if !res.Started || !res.Stacked || res.ProcessID == "" {
		t.Fatalf("expected immediate manual stack, got %+v", res)
	}
	if mgr.ProcessStack.Len() != 1 {
		t.Fatalf("expected 1 stacked process, got %d", mgr.ProcessStack.Len())
	}

	restarted := mgr.RestartProcess(res.ProcessID)
	if !restarted.Started || !restarted.Stacked || restarted.ProcessID == res.ProcessID {
		t.Fatalf("expected restarted process with fresh ID, got %+v", restarted)
	}
	if mgr.ProcessStack.Len() != 1 {
		t.Fatalf("expected 1 process after restart, got %d", mgr.ProcessStack.Len())
	}

	mgr.KillOrDismissProcess(restarted.ProcessID)
	if mgr.ProcessStack.Len() != 0 {
		t.Fatalf("expected 0 processes after cleanup, got %d", mgr.ProcessStack.Len())
	}
}
