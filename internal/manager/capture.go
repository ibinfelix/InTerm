package manager

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"
)

// captureDirEnv names the debug-only environment variable that turns on raw PTY capture (S10, BL-005).
// When set to a directory, every process's raw ConPTY output is appended to
// "<dir>/<timestamp>_<id>_<label>.jsonl", one JSON object per chunk:
//
//	{"t": <ms since capture start>, "d": "<raw chunk, escape sequences included>"}
//	{"t": <ms>, "resize": [cols, rows]}   (initial size and every resize, so replays render at the right width)
//	{"t": <ms>, "in": "<bytes InTerm itself wrote back to the process, e.g. the OSC 7501 reply>"}
//	{"t": <ms>, "key": <n>}   (user input of n bytes was sent; the content is never recorded)
//
// These recordings become scanner test fixtures (internal/manager/testdata/agents/). When the variable is
// unset (the default), capture is fully disabled and costs nothing.
const captureDirEnv = "INTERM_CAPTURE_DIR"

var unsafeFileChars = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// captureSink records one process's raw output chunks with relative timestamps.
type captureSink struct {
	mu    sync.Mutex
	f     *os.File
	enc   *json.Encoder
	start time.Time
}

type captureRecord struct {
	T      int64  `json:"t"`
	D      string `json:"d,omitempty"`
	Resize []int  `json:"resize,omitempty"`
	In     string `json:"in,omitempty"`
	Key    int    `json:"key,omitempty"`
}

// newCaptureSink opens a capture file for a process, or returns nil when capture is disabled or the
// file can't be created (capture must never break process handling).
func newCaptureSink(id, label string) *captureSink {
	dir := os.Getenv(captureDirEnv)
	if dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil
	}
	name := unsafeFileChars.ReplaceAllString(label, "_")
	if len(name) > 40 {
		name = name[:40]
	}
	path := filepath.Join(dir, fmt.Sprintf("%s_%s_%s.jsonl", time.Now().Format("20060102-150405"), id, name))
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil
	}
	return &captureSink{f: f, enc: json.NewEncoder(f), start: time.Now()}
}

// write appends one raw chunk. Safe on a nil sink.
func (c *captureSink) write(data []byte) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.f == nil {
		return
	}
	_ = c.enc.Encode(captureRecord{T: time.Since(c.start).Milliseconds(), D: string(data)})
}

// resize records the terminal size. Safe on a nil sink.
func (c *captureSink) resize(cols, rows int) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.f == nil {
		return
	}
	_ = c.enc.Encode(captureRecord{T: time.Since(c.start).Milliseconds(), Resize: []int{cols, rows}})
}

// input records bytes InTerm wrote to the process on its own (protocol replies). Safe on a nil sink.
func (c *captureSink) input(data []byte) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.f == nil {
		return
	}
	_ = c.enc.Encode(captureRecord{T: time.Since(c.start).Milliseconds(), In: string(data)})
}

// key records that n bytes of user input were sent (not their content). Safe on a nil sink.
func (c *captureSink) key(n int) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.f == nil {
		return
	}
	_ = c.enc.Encode(captureRecord{T: time.Since(c.start).Milliseconds(), Key: n})
}

// close flushes and closes the capture file. Safe on a nil sink and safe to call twice.
func (c *captureSink) close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.f != nil {
		_ = c.f.Close()
		c.f = nil
	}
}
