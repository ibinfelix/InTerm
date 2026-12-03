package manager

import (
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"interm/internal/dsa"
	"interm/internal/pty"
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
	if !stacked.PromotedFromMain {
		t.Fatal("expected timer-promoted process to report PromotedFromMain=true so main pane clears its warmup output")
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

func TestSanitizeMainPaneChunkPreservesScrollbackAndColors(t *testing.T) {
	lastRow := 1

	// Screen clears, title OSC, cursor flicker, and row-1 home should be stripped while SGR colors survive
	raw := "\x1b[2J\x1b[3J\x1b]0;pwsh.exe\x07\x1b[?25l\x1b[1;1H\x1b[32mLINE1\x1b[0m\x1b[2;1HLINE2\x1b[3;1HLINE3\x1b[1;1Hoverwrite-attempt\x1b[?25h"
	got := sanitizeMainPaneChunk(raw, &lastRow)

	if strings.Contains(got, "\x1b[2J") || strings.Contains(got, "\x1b[3J") || strings.Contains(got, "\x1b[1;1H") {
		t.Fatalf("expected screen-clear / cursor-home sequences stripped, got %q", got)
	}
	if !strings.Contains(got, "\x1b[32mLINE1\x1b[0m") {
		t.Fatalf("expected SGR ANSI colors preserved, got %q", got)
	}
	if !strings.Contains(got, "\r\nLINE2\r\nLINE3") {
		t.Fatalf("expected ConPTY row jumps converted to newlines, got %q", got)
	}
	if lastRow != 3 {
		t.Fatalf("expected lastRow=3, got %d", lastRow)
	}
}

func TestPreSentinelConPTYNoiseDiscardedAndSourceTagged(t *testing.T) {
	var mu sync.Mutex
	var outputs []OutputPayload

	mgr, err := NewManager("", func(eventName string, data any) {
		if eventName == "pty:output" {
			if p, ok := data.(OutputPayload); ok {
				mu.Lock()
				outputs = append(outputs, p)
				mu.Unlock()
			}
		}
	})
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	mgr.wsStore = workspace.NewStore(t.TempDir())
	mgr.historyStore = NewHistoryStore(filepath.Join(t.TempDir(), "history.json"))
	defer mgr.Shutdown()

	mp := &managedProc{
		id:            "proc-test-1",
		command:       "dir",
		label:         "dir",
		cwd:           mgr.cwd,
		wsTag:         "test",
		ring:          dsa.NewRingBuffer(128),
		inlineOnly:    true,
		lastConPTYRow: 1,
	}

	// Simulate ConPTY initial screen wipe arriving BEFORE StartSentinel
	mgr.handleChunk(mp, []byte("\x1b[?9001h\x1b[2J\x1b[m\x1b[H"))
	mu.Lock()
	if len(outputs) != 0 {
		mu.Unlock()
		t.Fatalf("expected pre-sentinel ConPTY bootstrap noise to be buffered/discarded, got %+v", outputs)
	}
	mu.Unlock()

	// Now StartSentinel arrives followed by actual output
	mgr.handleChunk(mp, []byte(pty.StartSentinel+"\x1b[2J\x1b[1;1Hhello scrollback\r\n"))
	mu.Lock()
	defer mu.Unlock()
	if len(outputs) != 1 {
		t.Fatalf("expected 1 output payload after StartSentinel, got %d", len(outputs))
	}
	if outputs[0].TargetID != "main" || outputs[0].SourceID != "proc-test-1" {
		t.Fatalf("expected target=main sourceId=proc-test-1, got %+v", outputs[0])
	}
	if strings.Contains(outputs[0].Data, "\x1b[2J") || !strings.Contains(outputs[0].Data, "hello scrollback") {
		t.Fatalf("unexpected sanitized payload: %q", outputs[0].Data)
	}
}
