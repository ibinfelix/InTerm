package pty

import (
	"bytes"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestBundledConptyIsActive(t *testing.T) {
	if got := ConptyBackend(); got != "bundled "+bundledConptyVersion {
		t.Fatalf("expected the bundled ConPTY, got %q", got)
	}
	// unpacked into the test dir, never %LOCALAPPDATA%
	if _, err := os.Stat(os.Getenv(conptyDirEnv) + `\` + bundledConptyVersion + `\OpenConsole.exe`); err != nil {
		t.Fatalf("OpenConsole.exe not unpacked beside conpty.dll: %v", err)
	}
}

func TestUnpackBundledConptyIsIdempotent(t *testing.T) {
	root := t.TempDir()
	dll1, err := unpackBundledConpty(root)
	if err != nil {
		t.Fatal(err)
	}
	st1, _ := os.Stat(dll1)
	time.Sleep(20 * time.Millisecond)
	dll2, err := unpackBundledConpty(root)
	if err != nil || dll2 != dll1 {
		t.Fatalf("second unpack: %v %q", err, dll2)
	}
	st2, _ := os.Stat(dll2)
	if !st2.ModTime().Equal(st1.ModTime()) {
		t.Fatal("identical files must not be rewritten (a running InTerm holds them open)")
	}
}

// TestBundledConptyPassesOSCReplies is the DEV-008 regression test: an OSC reply written to the pseudo
// console's input must reach a raw-VT-input child. The Windows built-in ConPTY drops it, which is why agent
// CLIs never saw InTerm's answer to their OSC 7501 probe.
func TestBundledConptyPassesOSCReplies(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var out bytes.Buffer
	var sess *Session
	answered := make(chan struct{})
	var once sync.Once
	sess, err = StartSession(SessionOptions{
		Command:    strconv.Quote(exe) + " -test.run=^$",
		RawCommand: true,
		Env:        append(os.Environ(), helperEnv+"=vt-input-echo"),
		OnChunk: func(data []byte) {
			mu.Lock()
			out.Write(data)
			hasQuery := bytes.Contains(out.Bytes(), []byte("\x1b]7501;?"))
			mu.Unlock()
			if hasQuery {
				once.Do(func() { close(answered) })
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Kill()

	select {
	case <-answered:
	case <-time.After(10 * time.Second):
		t.Fatal("helper never sent the OSC 7501 probe")
	}
	if err := sess.Write([]byte("\x1b]7501;?\x1b\\")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	_ = sess.Write([]byte("MARK"))

	select {
	case <-sess.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("helper did not exit")
	}
	mu.Lock()
	text := out.String()
	mu.Unlock()
	if strings.Contains(text, "MODEERR") {
		t.Fatalf("helper could not enable VT input: %q", text)
	}
	if !strings.Contains(text, `RECV "\x1b]7501;?\x1b\\"`) {
		t.Fatalf("OSC reply did not reach the child through ConPTY; child saw:\n%s", text)
	}
}
