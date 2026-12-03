package manager

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCaptureSinkDisabledByDefault(t *testing.T) {
	t.Setenv(captureDirEnv, "")
	sink := newCaptureSink("proc-1", "claude")
	if sink != nil {
		t.Fatalf("expected nil sink when %s is unset", captureDirEnv)
	}
	// nil sinks must be safe to use
	sink.write([]byte("ignored"))
	sink.close()
}

func TestCaptureSinkWritesRawChunks(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(captureDirEnv, dir)

	sink := newCaptureSink("proc-7", `claude --model "x"/y`)
	if sink == nil {
		t.Fatal("expected a capture sink when the capture dir is set")
	}
	chunks := []string{"\x1b[2J\x1b[H", "Do you want to proceed?\r\n", "\x07", "\x1b]9;Claude needs your permission\x07"}
	sink.resize(120, 30)
	for _, c := range chunks {
		sink.write([]byte(c))
	}
	sink.close()
	sink.close() // double close is safe
	sink.write([]byte("after close is ignored"))

	files, err := filepath.Glob(filepath.Join(dir, "*_proc-7_*.jsonl"))
	if err != nil || len(files) != 1 {
		t.Fatalf("expected exactly one capture file, got %v (err %v)", files, err)
	}
	f, err := os.Open(files[0])
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	var got []captureRecord
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var r captureRecord
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			t.Fatalf("invalid JSONL line %q: %v", sc.Text(), err)
		}
		got = append(got, r)
	}
	if len(got) != len(chunks)+1 {
		t.Fatalf("expected %d records (1 resize + %d chunks), got %d", len(chunks)+1, len(chunks), len(got))
	}
	if len(got[0].Resize) != 2 || got[0].Resize[0] != 120 || got[0].Resize[1] != 30 || got[0].D != "" {
		t.Fatalf("first record should be the 120x30 resize, got %+v", got[0])
	}
	got = got[1:]
	for i, r := range got {
		if r.D != chunks[i] {
			t.Errorf("record %d: got %q, want %q (raw bytes must round-trip exactly)", i, r.D, chunks[i])
		}
		if i > 0 && r.T < got[i-1].T {
			t.Errorf("record %d: timestamps must be non-decreasing", i)
		}
	}
}

func TestCaptureSinkRecordsKeyLengthOnly(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(captureDirEnv, dir)
	sink := newCaptureSink("proc-9", "claude")
	sink.key(len("hunter2"))
	sink.close()
	files, _ := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	if len(files) != 1 {
		t.Fatalf("expected one capture file, got %v", files)
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"key":7`) || strings.Contains(string(raw), "hunter2") {
		t.Fatalf("key records must hold the length only, got %s", raw)
	}
}
