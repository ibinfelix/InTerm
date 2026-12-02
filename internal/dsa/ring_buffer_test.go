package dsa

import (
	"fmt"
	"reflect"
	"sync"
	"testing"
)

func TestRingBufferWrapAroundAndEviction(t *testing.T) {
	rb := NewRingBuffer(4)
	if rb.Cap() != 4 || rb.Len() != 0 {
		t.Fatalf("unexpected initial cap=%d len=%d", rb.Cap(), rb.Len())
	}

	for i := 1; i <= 6; i++ {
		rb.Append(fmt.Sprintf("line-%d", i))
	}

	if rb.Len() != 4 {
		t.Fatalf("expected strictly bounded len=4, got %d", rb.Len())
	}
	wantAll := []string{"line-3", "line-4", "line-5", "line-6"}
	if got := rb.All(); !reflect.DeepEqual(got, wantAll) {
		t.Fatalf("All() got %v want %v", got, wantAll)
	}
	wantTail := []string{"line-5", "line-6"}
	if got := rb.Tail(2); !reflect.DeepEqual(got, wantTail) {
		t.Fatalf("Tail(2) got %v want %v", got, wantTail)
	}

	v, ok := rb.ReadAt(0)
	if !ok || v != "line-3" {
		t.Fatalf("ReadAt(0) got %q ok=%v, want line-3", v, ok)
	}
	if _, ok := rb.ReadAt(4); ok {
		t.Fatal("ReadAt out-of-bounds should return false")
	}

	stats := rb.Stats()
	if stats.TotalAppended != 6 || stats.TotalEvicted != 2 || stats.FillPercent != 100.0 || stats.TotalReads == 0 {
		t.Fatalf("unexpected ring buffer stats: %+v", stats)
	}
}

func TestRingBufferDefaultCapacity(t *testing.T) {
	rb := NewRingBuffer(0)
	if rb.Cap() != DefaultRingBufferCapacity {
		t.Fatalf("expected default capacity %d, got %d", DefaultRingBufferCapacity, rb.Cap())
	}

	lines := make([]string, 2500)
	for i := range lines {
		lines[i] = fmt.Sprintf("log-%d", i)
	}
	rb.AppendLines(lines)

	stats := rb.Stats()
	if stats.Length != 2000 || stats.TotalEvicted != 500 || stats.TotalAppended != 2500 {
		t.Fatalf("unexpected stats after 2500 lines: %+v", stats)
	}

	rb.Clear()
	if rb.Len() != 0 {
		t.Fatalf("expected len 0 after Clear, got %d", rb.Len())
	}
}

func TestRingBufferConcurrency(t *testing.T) {
	rb := NewRingBuffer(64)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				rb.Append(fmt.Sprintf("g%d-l%d", g, j))
				_ = rb.Tail(5)
				_ = rb.Stats()
			}
		}(i)
	}
	wg.Wait()
	if rb.Len() != 64 {
		t.Fatalf("expected full bounded buffer 64, got %d", rb.Len())
	}
}
