package dsa

import (
	"fmt"
	"reflect"
	"sync"
	"testing"
)

func TestProcessStackBasicOperations(t *testing.T) {
	ps := NewProcessStack()

	if err := ps.Push(ProcessInfo{}); err != ErrEmptyProcessID {
		t.Fatalf("expected ErrEmptyProcessID, got %v", err)
	}

	if err := ps.Push(ProcessInfo{ID: "p1", PID: 101, Command: "npm run dev"}); err != nil {
		t.Fatalf("push p1 failed: %v", err)
	}
	if err := ps.Push(ProcessInfo{ID: "p2", PID: 102, Command: "vite"}); err != nil {
		t.Fatalf("push p2 failed: %v", err)
	}
	if err := ps.Push(ProcessInfo{ID: "p3", PID: 103, Command: "claude"}); err != nil {
		t.Fatalf("push p3 failed: %v", err)
	}
	if err := ps.Push(ProcessInfo{ID: "p2", PID: 999}); err != ErrDuplicateProcessID {
		t.Fatalf("expected ErrDuplicateProcessID, got %v", err)
	}

	if ps.Len() != 3 || ps.RunningCount() != 3 {
		t.Fatalf("unexpected counts len=%d running=%d", ps.Len(), ps.RunningCount())
	}

	p, ok := ps.Get("p2")
	if !ok || p.PID != 102 {
		t.Fatalf("expected p2 pid=102, got %+v ok=%v", p, ok)
	}
	pByPID, ok := ps.GetByPID(103)
	if !ok || pByPID.ID != "p3" {
		t.Fatalf("expected p3 by pid=103, got %+v ok=%v", pByPID, ok)
	}

	// Promote p3 to head -> order [p3, p1, p2]
	if err := ps.Promote("p3"); err != nil {
		t.Fatalf("promote p3 failed: %v", err)
	}
	stats := ps.Stats()
	wantOrder := []string{"p3", "p1", "p2"}
	if !reflect.DeepEqual(stats.TraversalOrder, wantOrder) {
		t.Fatalf("traversal order got %v want %v", stats.TraversalOrder, wantOrder)
	}

	// Positional lookup & Ctrl+Tab cycling
	pos1, ok := ps.GetByPosition(1)
	if !ok || pos1.ID != "p1" {
		t.Fatalf("position 1 got %+v ok=%v", pos1, ok)
	}
	next, ok := ps.NextAfter("p2")
	if !ok || next.ID != "p3" {
		t.Fatalf("NextAfter tail should wrap to head p3, got %+v", next)
	}

	// Update status and PID
	if err := ps.Update("p1", func(info *ProcessInfo) {
		info.Status = ProcessExited
		info.ExitCode = 0
		info.PID = 201
	}); err != nil {
		t.Fatalf("update p1 failed: %v", err)
	}
	if ps.RunningCount() != 2 {
		t.Fatalf("expected running count 2, got %d", ps.RunningCount())
	}
	if _, ok := ps.GetByPID(101); ok {
		t.Fatal("old PID 101 should have been removed from PID index")
	}
	if updated, ok := ps.GetByPID(201); !ok || updated.ID != "p1" {
		t.Fatalf("new PID 201 lookup failed: %+v ok=%v", updated, ok)
	}

	// Remove middle node p1 -> order [p3, p2]
	removed, ok := ps.Remove("p1")
	if !ok || removed.ID != "p1" {
		t.Fatalf("remove p1 failed: %+v ok=%v", removed, ok)
	}
	stats = ps.Stats()
	if !reflect.DeepEqual(stats.TraversalOrder, []string{"p3", "p2"}) {
		t.Fatalf("unexpected order after remove: %v", stats.TraversalOrder)
	}
	if stats.TotalInserts != 3 || stats.TotalDeletes != 1 || stats.TotalPromotions != 1 || stats.TotalLookups == 0 {
		t.Fatalf("unexpected instrumentation stats: %+v", stats)
	}
}

func TestProcessStackConcurrency(t *testing.T) {
	ps := NewProcessStack()
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			id := fmt.Sprintf("proc-%d", n)
			_ = ps.Push(ProcessInfo{ID: id, PID: 1000 + n, Command: "test"})
			_, _ = ps.Get(id)
			_ = ps.Promote(id)
			_ = ps.Stats()
			ps.Remove(id)
		}(i)
	}
	wg.Wait()
	if ps.Len() != 0 {
		t.Fatalf("expected empty stack after concurrent push/remove, got %d", ps.Len())
	}
}

func TestProcessStackMoveRelativeAndHeadID(t *testing.T) {
	ps := NewProcessStack()
	_ = ps.Push(ProcessInfo{ID: "a", PID: 1})
	_ = ps.Push(ProcessInfo{ID: "b", PID: 2})
	_ = ps.Push(ProcessInfo{ID: "c", PID: 3})
	_ = ps.Push(ProcessInfo{ID: "d", PID: 4})

	if ps.HeadID() != "a" {
		t.Fatalf("expected head 'a', got %q", ps.HeadID())
	}

	// Move 'd' before 'b' -> [a, d, b, c]
	if err := ps.MoveRelative("d", "b", false); err != nil {
		t.Fatalf("MoveRelative before failed: %v", err)
	}
	if got := ps.Stats().TraversalOrder; !reflect.DeepEqual(got, []string{"a", "d", "b", "c"}) {
		t.Fatalf("order got %v want [a d b c]", got)
	}

	// Move 'a' after 'c' -> [d, b, c, a]
	if err := ps.MoveRelative("a", "c", true); err != nil {
		t.Fatalf("MoveRelative after failed: %v", err)
	}
	if got := ps.Stats().TraversalOrder; !reflect.DeepEqual(got, []string{"d", "b", "c", "a"}) {
		t.Fatalf("order got %v want [d b c a]", got)
	}
	if ps.HeadID() != "d" {
		t.Fatalf("expected new head 'd', got %q", ps.HeadID())
	}
}
