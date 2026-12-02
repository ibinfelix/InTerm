package dsa

import (
	"sync"
	"time"
)

// AttentionPriority defines urgency tiers ordered from highest urgency (1) to lowest (4).
type AttentionPriority int

const (
	PriorityConflict         AttentionPriority = 1
	PriorityAwaitingDecision AttentionPriority = 2
	PriorityError            AttentionPriority = 3
	PriorityRunning          AttentionPriority = 4
)

// String returns the canonical SRS label for an AttentionPriority.
func (p AttentionPriority) String() string {
	switch p {
	case PriorityConflict:
		return "CONFLICT"
	case PriorityAwaitingDecision:
		return "AWAITING_DECISION"
	case PriorityError:
		return "ERROR"
	case PriorityRunning:
		return "RUNNING"
	default:
		return "UNKNOWN"
	}
}

// AttentionItem represents a prioritized process inside the AttentionQueue.
type AttentionItem struct {
	ProcessID string            `json:"processId"`
	Label     string            `json:"label"`
	Priority  AttentionPriority `json:"priority"`
	State     string            `json:"state"`
	Reason    string            `json:"reason,omitempty"`
	UpdatedAt time.Time         `json:"updatedAt"`
	seq       uint64
}

// AttentionQueueStats exposes live read-only instrumentation metrics for FR-11.
type AttentionQueueStats struct {
	Size           int             `json:"size"`
	TopItems       []AttentionItem `json:"topItems"`
	TotalPushes    uint64          `json:"totalPushes"`
	TotalPops      uint64          `json:"totalPops"`
	TotalUpdates   uint64          `json:"totalUpdates"`
	TotalHeapifies uint64          `json:"totalHeapifies"`
}

// AttentionQueue is a scratch-built Binary Min-Heap with an O(1) index map
// supporting O(log n) Push/Pop/UpdatePriority/Remove and O(1) Peek.
type AttentionQueue struct {
	mu    sync.RWMutex
	heap  []AttentionItem
	index map[string]int
	seq   uint64

	totalPushes    uint64
	totalPops      uint64
	totalUpdates   uint64
	totalHeapifies uint64
}

// NewAttentionQueue initializes an empty Min-Heap AttentionQueue.
func NewAttentionQueue() *AttentionQueue {
	return &AttentionQueue{
		heap:  make([]AttentionItem, 0),
		index: make(map[string]int),
	}
}

// PushOrUpdate inserts a new item or updates an existing process's urgency in O(log n) time.
func (aq *AttentionQueue) PushOrUpdate(item AttentionItem) {
	aq.mu.Lock()
	defer aq.mu.Unlock()

	if item.ProcessID == "" {
		return
	}
	if item.Priority < PriorityConflict || item.Priority > PriorityRunning {
		item.Priority = PriorityRunning
	}
	if item.State == "" {
		item.State = item.Priority.String()
	}
	if item.UpdatedAt.IsZero() {
		item.UpdatedAt = time.Now()
	}

	aq.seq++
	item.seq = aq.seq

	if idx, exists := aq.index[item.ProcessID]; exists {
		oldPriority := aq.heap[idx].Priority
		aq.heap[idx] = item
		aq.totalUpdates++
		if item.Priority < oldPriority {
			aq.siftUp(idx)
		} else {
			aq.siftDown(idx)
			aq.siftUp(idx)
		}
		return
	}

	idx := len(aq.heap)
	aq.heap = append(aq.heap, item)
	aq.index[item.ProcessID] = idx
	aq.totalPushes++
	aq.siftUp(idx)
}

// Peek returns the highest-urgency item in O(1) time without removing it.
func (aq *AttentionQueue) Peek() (AttentionItem, bool) {
	aq.mu.RLock()
	defer aq.mu.RUnlock()

	if len(aq.heap) == 0 {
		return AttentionItem{}, false
	}
	return aq.heap[0], true
}

// Pop removes and returns the highest-urgency item in O(log n) time.
func (aq *AttentionQueue) Pop() (AttentionItem, bool) {
	aq.mu.Lock()
	defer aq.mu.Unlock()

	n := len(aq.heap)
	if n == 0 {
		return AttentionItem{}, false
	}

	top := aq.heap[0]
	delete(aq.index, top.ProcessID)
	aq.totalPops++

	lastIdx := n - 1
	if lastIdx == 0 {
		aq.heap = aq.heap[:0]
		return top, true
	}

	aq.heap[0] = aq.heap[lastIdx]
	aq.index[aq.heap[0].ProcessID] = 0
	aq.heap = aq.heap[:lastIdx]
	aq.siftDown(0)
	return top, true
}

// Remove deletes a specific process from the heap in O(log n) time.
func (aq *AttentionQueue) Remove(processID string) bool {
	aq.mu.Lock()
	defer aq.mu.Unlock()

	idx, ok := aq.index[processID]
	if !ok {
		return false
	}

	delete(aq.index, processID)
	lastIdx := len(aq.heap) - 1
	if idx == lastIdx {
		aq.heap = aq.heap[:lastIdx]
		return true
	}

	aq.heap[idx] = aq.heap[lastIdx]
	aq.index[aq.heap[idx].ProcessID] = idx
	aq.heap = aq.heap[:lastIdx]

	aq.siftDown(idx)
	aq.siftUp(idx)
	return true
}

// TopN returns up to n highest-priority items without mutating the heap.
func (aq *AttentionQueue) TopN(n int) []AttentionItem {
	aq.mu.RLock()
	defer aq.mu.RUnlock()
	return aq.topNLocked(n)
}

// Len returns the current number of tracked processes.
func (aq *AttentionQueue) Len() int {
	aq.mu.RLock()
	defer aq.mu.RUnlock()
	return len(aq.heap)
}

// Stats returns a read-only live instrumentation snapshot for FR-11.
func (aq *AttentionQueue) Stats() AttentionQueueStats {
	aq.mu.RLock()
	defer aq.mu.RUnlock()

	return AttentionQueueStats{
		Size:           len(aq.heap),
		TopItems:       aq.topNLocked(3),
		TotalPushes:    aq.totalPushes,
		TotalPops:      aq.totalPops,
		TotalUpdates:   aq.totalUpdates,
		TotalHeapifies: aq.totalHeapifies,
	}
}

func (aq *AttentionQueue) topNLocked(n int) []AttentionItem {
	if n <= 0 || len(aq.heap) == 0 {
		return []AttentionItem{}
	}
	if n > len(aq.heap) {
		n = len(aq.heap)
	}

	// Copy heap slice to a temporary min-heap to extract top-N non-destructively.
	tmp := make([]AttentionItem, len(aq.heap))
	copy(tmp, aq.heap)

	out := make([]AttentionItem, 0, n)
	for i := 0; i < n && len(tmp) > 0; i++ {
		out = append(out, tmp[0])
		last := len(tmp) - 1
		tmp[0] = tmp[last]
		tmp = tmp[:last]
		siftDownSlice(tmp, 0)
	}
	return out
}

func lessAttention(a, b AttentionItem) bool {
	if a.Priority != b.Priority {
		return a.Priority < b.Priority
	}
	return a.seq < b.seq
}

func (aq *AttentionQueue) siftUp(idx int) {
	aq.totalHeapifies++
	for idx > 0 {
		parent := (idx - 1) / 2
		if !lessAttention(aq.heap[idx], aq.heap[parent]) {
			break
		}
		aq.swap(idx, parent)
		idx = parent
	}
}

func (aq *AttentionQueue) siftDown(idx int) {
	aq.totalHeapifies++
	n := len(aq.heap)
	for {
		left := 2*idx + 1
		right := 2*idx + 2
		smallest := idx

		if left < n && lessAttention(aq.heap[left], aq.heap[smallest]) {
			smallest = left
		}
		if right < n && lessAttention(aq.heap[right], aq.heap[smallest]) {
			smallest = right
		}
		if smallest == idx {
			break
		}
		aq.swap(idx, smallest)
		idx = smallest
	}
}

func (aq *AttentionQueue) swap(i, j int) {
	aq.heap[i], aq.heap[j] = aq.heap[j], aq.heap[i]
	aq.index[aq.heap[i].ProcessID] = i
	aq.index[aq.heap[j].ProcessID] = j
}

func siftDownSlice(h []AttentionItem, idx int) {
	n := len(h)
	for {
		left := 2*idx + 1
		right := 2*idx + 2
		smallest := idx
		if left < n && lessAttention(h[left], h[smallest]) {
			smallest = left
		}
		if right < n && lessAttention(h[right], h[smallest]) {
			smallest = right
		}
		if smallest == idx {
			break
		}
		h[idx], h[smallest] = h[smallest], h[idx]
		idx = smallest
	}
}
