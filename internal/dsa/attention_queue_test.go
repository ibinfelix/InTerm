package dsa

import (
	"fmt"
	"sync"
	"testing"
)

func TestAttentionQueueOrderingAndUpdates(t *testing.T) {
	aq := NewAttentionQueue()

	if _, ok := aq.Peek(); ok {
		t.Fatal("expected empty Peek to return false")
	}

	aq.PushOrUpdate(AttentionItem{ProcessID: "p-run", Label: "vite", Priority: PriorityRunning})
	aq.PushOrUpdate(AttentionItem{ProcessID: "p-err", Label: "dotnet", Priority: PriorityError})
	aq.PushOrUpdate(AttentionItem{ProcessID: "p-dec", Label: "claude", Priority: PriorityAwaitingDecision, Reason: "[y/N]"})
	aq.PushOrUpdate(AttentionItem{ProcessID: "p-conf", Label: "api", Priority: PriorityConflict, Reason: "port 3000"})

	top, ok := aq.Peek()
	if !ok || top.ProcessID != "p-conf" || top.Priority != PriorityConflict {
		t.Fatalf("expected conflict at top, got %+v ok=%v", top, ok)
	}

	// Non-destructive TopN(3)
	top3 := aq.TopN(3)
	if len(top3) != 3 || top3[0].ProcessID != "p-conf" || top3[1].ProcessID != "p-dec" || top3[2].ProcessID != "p-err" {
		t.Fatalf("unexpected TopN(3): %+v", top3)
	}
	if aq.Len() != 4 {
		t.Fatalf("TopN must not mutate heap; len=%d", aq.Len())
	}

	// Demote p-conf to RUNNING, promote p-run to AWAITING_DECISION
	aq.PushOrUpdate(AttentionItem{ProcessID: "p-conf", Label: "api", Priority: PriorityRunning})
	aq.PushOrUpdate(AttentionItem{ProcessID: "p-run", Label: "vite", Priority: PriorityAwaitingDecision})

	// p-dec was inserted before updated p-run, so p-dec surfaces first (FIFO tie-break)
	first, _ := aq.Pop()
	second, _ := aq.Pop()
	third, _ := aq.Pop()
	fourth, _ := aq.Pop()

	got := []string{first.ProcessID, second.ProcessID, third.ProcessID, fourth.ProcessID}
	want := []string{"p-dec", "p-run", "p-err", "p-conf"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("pop order got %v want %v", got, want)
		}
	}

	stats := aq.Stats()
	if stats.TotalPushes != 4 || stats.TotalUpdates != 2 || stats.TotalPops != 4 || stats.TotalHeapifies == 0 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
}

func TestAttentionQueueRemoveArbitrary(t *testing.T) {
	aq := NewAttentionQueue()
	aq.PushOrUpdate(AttentionItem{ProcessID: "a", Priority: PriorityRunning})
	aq.PushOrUpdate(AttentionItem{ProcessID: "b", Priority: PriorityError})
	aq.PushOrUpdate(AttentionItem{ProcessID: "c", Priority: PriorityConflict})
	aq.PushOrUpdate(AttentionItem{ProcessID: "d", Priority: PriorityAwaitingDecision})

	if !aq.Remove("b") {
		t.Fatal("expected Remove(b) to succeed")
	}
	if aq.Remove("nonexistent") {
		t.Fatal("expected Remove(nonexistent) to return false")
	}
	if aq.Len() != 3 {
		t.Fatalf("expected len 3, got %d", aq.Len())
	}

	p1, _ := aq.Pop()
	p2, _ := aq.Pop()
	p3, _ := aq.Pop()
	if p1.ProcessID != "c" || p2.ProcessID != "d" || p3.ProcessID != "a" {
		t.Fatalf("unexpected heap order after removal: %s, %s, %s", p1.ProcessID, p2.ProcessID, p3.ProcessID)
	}
}

func TestAttentionQueueConcurrency(t *testing.T) {
	aq := NewAttentionQueue()
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			id := fmt.Sprintf("p-%d", n)
			aq.PushOrUpdate(AttentionItem{ProcessID: id, Priority: AttentionPriority((n % 4) + 1)})
			_, _ = aq.Peek()
			_ = aq.Stats()
			aq.Remove(id)
		}(i)
	}
	wg.Wait()
	if aq.Len() != 0 {
		t.Fatalf("expected empty queue, got %d", aq.Len())
	}
}
