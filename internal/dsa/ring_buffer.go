package dsa

import "sync"

// DefaultRingBufferCapacity is the SRS-specified fixed capacity (2,000 lines).
const DefaultRingBufferCapacity = 2000

// RingBufferStats exposes live read-only instrumentation metrics for FR-11.
type RingBufferStats struct {
	Capacity      int     `json:"capacity"`
	Length        int     `json:"length"`
	FillPercent   float64 `json:"fillPercent"`
	TotalAppended uint64  `json:"totalAppended"`
	TotalEvicted  uint64  `json:"totalEvicted"`
	TotalReads    uint64  `json:"totalReads"`
}

// RingBuffer is a fixed-capacity circular buffer providing O(1) append and
// O(1) random read while keeping per-process log memory strictly bounded.
type RingBuffer struct {
	mu            sync.RWMutex
	buf           []string
	cap           int
	head          int // index of oldest line
	count         int
	totalAppended uint64
	totalEvicted  uint64
	totalReads    uint64
}

// NewRingBuffer allocates a fixed-capacity RingBuffer. Non-positive capacities
// default to DefaultRingBufferCapacity (2,000 lines).
func NewRingBuffer(capacity int) *RingBuffer {
	if capacity <= 0 {
		capacity = DefaultRingBufferCapacity
	}
	return &RingBuffer{
		buf: make([]string, capacity),
		cap: capacity,
	}
}

// Append writes a single line in O(1) time, evicting the oldest line when full.
func (rb *RingBuffer) Append(line string) {
	rb.mu.Lock()
	defer rb.mu.Unlock()

	if rb.count == rb.cap {
		rb.buf[rb.head] = line
		rb.head = (rb.head + 1) % rb.cap
		rb.totalEvicted++
	} else {
		writeIdx := (rb.head + rb.count) % rb.cap
		rb.buf[writeIdx] = line
		rb.count++
	}
	rb.totalAppended++
}

// AppendLines appends multiple lines sequentially in O(len(lines)) time.
func (rb *RingBuffer) AppendLines(lines []string) {
	rb.mu.Lock()
	defer rb.mu.Unlock()

	for _, line := range lines {
		if rb.count == rb.cap {
			rb.buf[rb.head] = line
			rb.head = (rb.head + 1) % rb.cap
			rb.totalEvicted++
		} else {
			writeIdx := (rb.head + rb.count) % rb.cap
			rb.buf[writeIdx] = line
			rb.count++
		}
		rb.totalAppended++
	}
}

// ReadAt reads the line at chronological logicalIndex (0 = oldest) in O(1) time.
func (rb *RingBuffer) ReadAt(logicalIndex int) (string, bool) {
	rb.mu.Lock()
	defer rb.mu.Unlock()

	rb.totalReads++
	if logicalIndex < 0 || logicalIndex >= rb.count {
		return "", false
	}
	idx := (rb.head + logicalIndex) % rb.cap
	return rb.buf[idx], true
}

// Tail returns up to the last n lines in chronological order (oldest -> newest).
func (rb *RingBuffer) Tail(n int) []string {
	rb.mu.Lock()
	defer rb.mu.Unlock()

	rb.totalReads++
	if n <= 0 || rb.count == 0 {
		return []string{}
	}
	if n > rb.count {
		n = rb.count
	}

	out := make([]string, n)
	start := rb.count - n
	for i := 0; i < n; i++ {
		out[i] = rb.buf[(rb.head+start+i)%rb.cap]
	}
	return out
}

// All returns all currently buffered lines in chronological order.
func (rb *RingBuffer) All() []string {
	return rb.Tail(rb.Cap())
}

// Len returns the current number of buffered lines.
func (rb *RingBuffer) Len() int {
	rb.mu.RLock()
	defer rb.mu.RUnlock()
	return rb.count
}

// Cap returns the fixed capacity of the ring buffer.
func (rb *RingBuffer) Cap() int {
	rb.mu.RLock()
	defer rb.mu.RUnlock()
	return rb.cap
}

// Clear resets the buffer contents while preserving lifetime instrumentation counters.
func (rb *RingBuffer) Clear() {
	rb.mu.Lock()
	defer rb.mu.Unlock()

	for i := range rb.buf {
		rb.buf[i] = ""
	}
	rb.head = 0
	rb.count = 0
}

// Stats returns a read-only live instrumentation snapshot for FR-11.
func (rb *RingBuffer) Stats() RingBufferStats {
	rb.mu.RLock()
	defer rb.mu.RUnlock()

	fill := 0.0
	if rb.cap > 0 {
		fill = (float64(rb.count) / float64(rb.cap)) * 100.0
	}
	return RingBufferStats{
		Capacity:      rb.cap,
		Length:        rb.count,
		FillPercent:   fill,
		TotalAppended: rb.totalAppended,
		TotalEvicted:  rb.totalEvicted,
		TotalReads:    rb.totalReads,
	}
}
