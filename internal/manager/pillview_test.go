package manager

import (
	"path/filepath"
	"sync"
	"testing"

	"interm/internal/dsa"
	"interm/internal/workspace"
)

// TestOpenViewForNewPillOrigins covers the FR-21 matrix (S11): which new pills open maximized in each mode.
func TestOpenViewForNewPillOrigins(t *testing.T) {
	cases := []struct {
		name    string
		origin  pillOrigin
		view    NewPillView
		keyword bool
		want    string
	}{
		{"user maximize", originUser, NewPillMaximize, false, OpenViewMaximize},
		{"user maximize keyword", originUser, NewPillMaximize, true, OpenViewMaximize},
		{"user minimized", originUser, NewPillMinimized, false, ""},
		{"user minimized keyword", originUser, NewPillMinimized, true, OpenViewMaximize},
		{"first task maximize", originTaskFirst, NewPillMaximize, false, OpenViewMaximize},
		{"first task minimized", originTaskFirst, NewPillMinimized, false, ""},
		{"later task pill", originTaskChild, NewPillMaximize, true, ""},
		{"restart", originRestart, NewPillMaximize, true, ""},
		{"agent maximize", originAgent, NewPillMaximize, false, ""},
		{"agent keyword", originAgent, NewPillMinimized, true, ""},
		{"empty view is maximize", originUser, "", false, OpenViewMaximize},
	}
	for _, tc := range cases {
		if got := openViewFor(tc.origin, tc.view, tc.keyword); got != tc.want {
			t.Errorf("%s: openViewFor = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestTaskBatchOnlyFirstPillMaximizes: concurrent wave launches still hand out exactly one first pill.
func TestTaskBatchOnlyFirstPillMaximizes(t *testing.T) {
	b := &taskBatch{}
	var mu sync.Mutex
	firsts := 0
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if b.next() == originTaskFirst {
				mu.Lock()
				firsts++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if firsts != 1 {
		t.Fatalf("expected exactly one first pill per task launch, got %d", firsts)
	}
	var none *taskBatch
	if none.next() != originTaskChild {
		t.Fatal("a nil batch must never maximize")
	}
}

// TestPromoteToStackCarriesOpenView: process:added tells the frontend to open the pill in the main pane.
func TestPromoteToStackCarriesOpenView(t *testing.T) {
	var mu sync.Mutex
	var added []ProcessStatePayload
	mgr, err := NewManager("", func(name string, data any) {
		if p, ok := data.(ProcessStatePayload); ok && name == "process:added" {
			mu.Lock()
			added = append(added, p)
			mu.Unlock()
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	mgr.wsStore = workspace.NewStore(t.TempDir())
	mgr.historyStore = NewHistoryStore(filepath.Join(t.TempDir(), "history.json"))
	t.Cleanup(mgr.Shutdown)

	for _, id := range []string{"proc-max", "proc-min"} {
		mp := &managedProc{id: id, command: "vite", label: "vite", ring: dsa.NewRingBuffer(64), urgency: dsa.PriorityRunning}
		if id == "proc-max" {
			mp.openView = OpenViewMaximize
		}
		mgr.promoteToStack(mp, "", 0, true)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(added) != 2 || added[0].OpenView != OpenViewMaximize || added[1].OpenView != "" || !added[0].PromotedFromMain {
		t.Fatalf("unexpected process:added payloads: %+v", added)
	}
}

// TestNewPillViewSettingPersistsAndDefaults: old settings.json files get "maximize"; "minimized" survives;
// unknown values fall back to the default (FR-21, release gate migration check).
func TestNewPillViewSettingPersistsAndDefaults(t *testing.T) {
	store := workspace.NewStore(t.TempDir())
	for _, tc := range []struct {
		saved map[string]any
		want  NewPillView
	}{
		{map[string]any{"theme": "dark"}, NewPillMaximize}, // v1.0.0 file without the key
		{map[string]any{"newPillView": "minimized"}, NewPillMinimized},
		{map[string]any{"newPillView": "sideways"}, NewPillMaximize},
	} {
		if err := store.SaveSettingsJSON(tc.saved); err != nil {
			t.Fatal(err)
		}
		s, ok := restoreSettings(store)
		if !ok {
			t.Fatal("settings.json not loaded")
		}
		if s.NewPillView != tc.want {
			t.Errorf("saved %v: newPillView = %q, want %q", tc.saved, s.NewPillView, tc.want)
		}
	}
	if DefaultSettings().NewPillView != NewPillMaximize {
		t.Fatal("default newPillView must be maximize")
	}
}
