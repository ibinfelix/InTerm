package pty

import (
	"sync"
	"time"
)

const (
	// DefaultFlushInterval matches SRS Section 6 NFR (16ms ticker -> 60 FPS).
	DefaultFlushInterval = 16 * time.Millisecond
	// DefaultFlushThreshold matches SRS Section 6 NFR (4KB immediate flush).
	DefaultFlushThreshold = 4096
)

// Batcher coalesces high-frequency ConPTY output chunks and flushes either
// every interval (16ms) or immediately when buffered bytes reach threshold (4KB).
type Batcher struct {
	mu        sync.Mutex
	buf       []byte
	threshold int
	interval  time.Duration
	onFlush   func([]byte)
	stopCh    chan struct{}
	doneCh    chan struct{}
	closed    bool
}

// NewBatcher creates and starts a Batcher.
func NewBatcher(interval time.Duration, threshold int, onFlush func([]byte)) *Batcher {
	if interval <= 0 {
		interval = DefaultFlushInterval
	}
	if threshold <= 0 {
		threshold = DefaultFlushThreshold
	}
	b := &Batcher{
		buf:       make([]byte, 0, threshold),
		threshold: threshold,
		interval:  interval,
		onFlush:   onFlush,
		stopCh:    make(chan struct{}),
		doneCh:    make(chan struct{}),
	}
	go b.loop()
	return b
}

// Write appends chunk bytes to the batch buffer, flushing immediately if threshold is met.
func (b *Batcher) Write(p []byte) {
	if len(p) == 0 {
		return
	}

	var toEmit []byte
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return
	}
	b.buf = append(b.buf, p...)
	if len(b.buf) >= b.threshold {
		toEmit = make([]byte, len(b.buf))
		copy(toEmit, b.buf)
		b.buf = b.buf[:0]
	}
	b.mu.Unlock()

	if len(toEmit) > 0 && b.onFlush != nil {
		b.onFlush(toEmit)
	}
}

// Close stops the ticker goroutine and flushes any remaining buffered bytes synchronously.
func (b *Batcher) Close() {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return
	}
	b.closed = true
	close(b.stopCh)
	b.mu.Unlock()

	<-b.doneCh
	b.flush()
}

func (b *Batcher) loop() {
	defer close(b.doneCh)
	ticker := time.NewTicker(b.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			b.flush()
		case <-b.stopCh:
			return
		}
	}
}

func (b *Batcher) flush() {
	b.mu.Lock()
	if len(b.buf) == 0 {
		b.mu.Unlock()
		return
	}
	out := make([]byte, len(b.buf))
	copy(out, b.buf)
	b.buf = b.buf[:0]
	b.mu.Unlock()

	if b.onFlush != nil {
		b.onFlush(out)
	}
}
