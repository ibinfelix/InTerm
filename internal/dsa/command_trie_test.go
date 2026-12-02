package dsa

import (
	"fmt"
	"sync"
	"testing"
)

func TestCommandTriePrefixAndGhostText(t *testing.T) {
	ct := NewCommandTrie()
	ct.Insert("git status", SourceHistory, 5)
	ct.Insert("git stash", SourceHistory, 2)
	ct.Insert("git diff", SourceHistory, 3)
	ct.Insert("dotnet watch", SourceHistory, 4)

	res := ct.Search("git st", 5)
	if res.Mode != QueryModePrefix {
		t.Fatalf("expected prefix mode, got %s", res.Mode)
	}
	if res.GhostText != "git status" {
		t.Fatalf("expected highest-frequency ghostText 'git status', got %q", res.GhostText)
	}
	if len(res.Suggestions) < 2 || res.Suggestions[0].Command != "git status" || res.Suggestions[1].Command != "git stash" {
		t.Fatalf("unexpected prefix suggestions: %+v", res.Suggestions)
	}
	if !res.Suggestions[0].IsPrefix || len(res.Suggestions[0].MatchedIndices) != len("git st") {
		t.Fatalf("unexpected matched indices on prefix match: %+v", res.Suggestions[0])
	}

	stats := ct.Stats()
	if stats.EntryCount != 4 || stats.LastQueryMode != QueryModePrefix || stats.TotalPrefixHits != 1 || stats.LastLookupSteps == 0 {
		t.Fatalf("unexpected trie stats: %+v", stats)
	}
}

func TestCommandTrieFuzzySubsequenceAndTypoTolerance(t *testing.T) {
	ct := NewCommandTrie()
	ct.Insert("dotnet watch", SourceHistory, 3)
	ct.Insert("git status", SourceHistory, 4)
	ct.Insert("npm run dev", SourceHistory, 5)
	ct.Insert("vite", SourceHistory, 2)

	// SRS FR-8 Example 1: subsequence matching ("dnt wtch" -> "dotnet watch")
	sub := ct.Search("dnt wtch", 5)
	if sub.Mode != QueryModeFuzzy {
		t.Fatalf("expected fuzzy mode for subsequence query, got %s", sub.Mode)
	}
	if sub.GhostText != "" {
		t.Fatalf("expected empty ghostText on pure fuzzy fallback, got %q", sub.GhostText)
	}
	if len(sub.Suggestions) == 0 || sub.Suggestions[0].Command != "dotnet watch" {
		t.Fatalf("expected 'dotnet watch' top match for 'dnt wtch', got %+v", sub.Suggestions)
	}
	// Verify matched indices are strictly increasing and map to query runes
	prev := -1
	for _, idx := range sub.Suggestions[0].MatchedIndices {
		if idx <= prev || idx >= len("dotnet watch") {
			t.Fatalf("invalid matched indices: %v", sub.Suggestions[0].MatchedIndices)
		}
		prev = idx
	}

	// SRS FR-8 Example 2: bounded edit-distance typo ("gti st" -> "git status")
	typo := ct.Search("gti st", 5)
	if typo.Mode != QueryModeFuzzy {
		t.Fatalf("expected fuzzy mode for typo query, got %s", typo.Mode)
	}
	if len(typo.Suggestions) == 0 || typo.Suggestions[0].Command != "git status" {
		t.Fatalf("expected 'git status' top match for 'gti st', got %+v", typo.Suggestions)
	}

	// Single-token transposition typo ("vtie" -> "vite") and multi-word typo ("git stauts" -> "git status")
	v := ct.Search("vtie", 5)
	if len(v.Suggestions) == 0 || v.Suggestions[0].Command != "vite" {
		t.Fatalf("expected 'vite' top match for 'vtie', got %+v", v.Suggestions)
	}
	gs := ct.Search("git stauts", 5)
	if len(gs.Suggestions) == 0 || gs.Suggestions[0].Command != "git status" {
		t.Fatalf("expected 'git status' top match for 'git stauts', got %+v", gs.Suggestions)
	}

	stats := ct.Stats()
	if stats.TotalFuzzyHits != 4 || stats.LastQueryMode != QueryModeFuzzy {
		t.Fatalf("expected 4 fuzzy hits, got %+v", stats)
	}
}

func TestCommandTrieReplaceTasksAndRemovePruning(t *testing.T) {
	ct := NewCommandTrie()
	ct.Insert("git status", SourceHistory, 2)
	ct.ReplaceTasks([]string{"task build", "task dev"})

	if ct.Stats().EntryCount != 3 {
		t.Fatalf("expected 3 entries, got %d", ct.Stats().EntryCount)
	}

	// Switching workspaces replaces old tasks without touching user history
	ct.ReplaceTasks([]string{"task test"})
	if ct.Stats().EntryCount != 2 {
		t.Fatalf("expected 2 entries after ReplaceTasks, got %d", ct.Stats().EntryCount)
	}
	if res := ct.Search("task b", 5); len(res.Suggestions) != 0 && res.Suggestions[0].Command == "task build" {
		t.Fatalf("stale task 'task build' should have been removed: %+v", res.Suggestions)
	}

	// History export excludes SourceTask entries
	hist := ct.ExportHistory()
	if len(hist) != 1 || hist[0].Command != "git status" {
		t.Fatalf("ExportHistory should only return history entries, got %+v", hist)
	}

	// Pruning verifies nodeCount returns to 1 (root only)
	if !ct.Remove("git status") || !ct.Remove("task test") {
		t.Fatal("expected Remove to succeed for existing entries")
	}
	if ct.Stats().NodeCount != 1 || ct.Stats().EntryCount != 0 {
		t.Fatalf("expected only root node remaining, got %+v", ct.Stats())
	}
}

func TestCommandTrieConcurrency(t *testing.T) {
	ct := NewCommandTrie()
	var wg sync.WaitGroup
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			cmd := fmt.Sprintf("npm run task-%d", n)
			ct.Insert(cmd, SourceHistory, 1)
			_ = ct.Search("npm", 5)
			_ = ct.Search("nm tsk", 5)
			_ = ct.Stats()
		}(i)
	}
	wg.Wait()
	if ct.Stats().EntryCount != 24 {
		t.Fatalf("expected 24 entries, got %d", ct.Stats().EntryCount)
	}
}
