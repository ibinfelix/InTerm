package manager

import (
	"path/filepath"
	"testing"

	"interm/internal/dsa"
	"interm/internal/workspace"
)

func TestScanProcessTailDecisionsPortsAndErrors(t *testing.T) {
	// Decision prompt with ANSI escape codes
	res := ScanProcessTail([]string{
		"\x1b[32mVite v6.1.0 ready in 210 ms\x1b[0m",
		"  ➜  Local:   http://localhost:5173/",
		"\x1b[33mAllow agent to modify package.json? [y/N]\x1b[0m",
	}, "", false)

	if res.DetectedPort != 5173 {
		t.Fatalf("expected detected port 5173, got %d", res.DetectedPort)
	}
	if res.Urgency != dsa.PriorityAwaitingDecision || !res.NeedsAttention {
		t.Fatalf("expected AWAITING_DECISION urgency, got %+v", res)
	}

	// Listening on :XXXX pattern + Error pattern
	errRes := ScanProcessTail([]string{
		"Listening on :8080",
		"Error: listen EADDRINUSE: address already in use :::8080",
	}, "", false)
	if errRes.DetectedPort != 8080 {
		t.Fatalf("expected port 8080, got %d", errRes.DetectedPort)
	}
	if errRes.Urgency != dsa.PriorityError || !errRes.IsError {
		t.Fatalf("expected ERROR urgency, got %+v", errRes)
	}

	// Idle-after-question heuristic
	idleRes := ScanProcessTail([]string{
		"Which database driver would you like to configure?",
	}, "", true)
	if idleRes.Urgency != dsa.PriorityAwaitingDecision {
		t.Fatalf("expected idle question to trigger AWAITING_DECISION, got %+v", idleRes)
	}
}

func TestHistoryStorePersistenceRoundTrip(t *testing.T) {
	tmpFile := filepath.Join(t.TempDir(), "history.json")
	store := NewHistoryStore(tmpFile)

	trie := dsa.NewCommandTrie()
	trie.Insert("git status", dsa.SourceHistory, 3)
	trie.Insert("dotnet watch", dsa.SourceHistory, 2)
	trie.ReplaceTasks([]string{"task build"}) // Must NOT be persisted to history.json

	if err := store.Save(trie.ExportHistory()); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	loaded, err := store.Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if len(loaded) != 2 {
		t.Fatalf("expected 2 persisted history entries (excluding tasks), got %d", len(loaded))
	}

	trie2 := dsa.NewCommandTrie()
	for _, e := range loaded {
		trie2.LoadEntry(e)
	}
	search := trie2.Search("dnt wtch", 5)
	if search.Mode != dsa.QueryModeFuzzy || len(search.Suggestions) == 0 || search.Suggestions[0].Command != "dotnet watch" {
		t.Fatalf("expected fuzzy match 'dotnet watch' after reload, got %+v", search)
	}
}

func TestCollisionGuardPreSpawnAndStatsAlias(t *testing.T) {
	statsToggled := false
	collisionEmitted := false
	mgr, err := NewManager("", func(eventName string, _ any) {
		if eventName == "ui:toggle_stats" {
			statsToggled = true
		}
		if eventName == "collision:detected" {
			collisionEmitted = true
		}
	})
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	mgr.wsStore = workspace.NewStore(t.TempDir())
	mgr.historyStore = NewHistoryStore(filepath.Join(t.TempDir(), "history.json"))
	defer mgr.Shutdown()

	// :stats triggers DSA Inspector toggle without spawning a process
	res := mgr.ExecuteCommand(":stats", false)
	if !res.Started || !statsToggled {
		t.Fatalf("expected :stats to emit ui:toggle_stats, res=%+v toggled=%v", res, statsToggled)
	}

	// Launch long-running stacked process, then try duplicate command -> collision
	first := mgr.ExecuteCommand("Start-Sleep -Seconds 15", true)
	if !first.Started || !first.Stacked {
		t.Fatalf("expected first process to start, got %+v", first)
	}

	dup := mgr.ExecuteCommand("Start-Sleep -Seconds 15", true)
	if dup.Started || dup.Collision == nil || dup.Collision.ExistingProcessID != first.ProcessID || !collisionEmitted {
		t.Fatalf("expected collision with %s, got %+v emitted=%v", first.ProcessID, dup, collisionEmitted)
	}

	// [Run Anyway] bypasses CollisionGuard and increments bypassed counter
	bypass := mgr.ExecuteCommandBypassCollision("Start-Sleep -Seconds 15", true)
	if !bypass.Started || !bypass.Stacked {
		t.Fatalf("expected bypass execution to succeed, got %+v", bypass)
	}
	if s := mgr.GetDSAStats(); s.CollisionGuard.BypassedCollisions != 1 {
		t.Fatalf("expected 1 bypassed collision, got %+v", s.CollisionGuard)
	}
	if topID := mgr.GetHighestPriorityProcessID(); topID == "" {
		t.Fatal("expected non-empty GetHighestPriorityProcessID for Alt+D")
	}
}
