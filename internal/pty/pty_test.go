package pty

import (
	"bytes"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestResolvePowerShellFallback(t *testing.T) {
	// Primary pwsh.exe available
	res, err := resolvePowerShellWithLookup(func(file string) (string, error) {
		if file == "pwsh.exe" {
			return `C:\Program Files\PowerShell\7\pwsh.exe`, nil
		}
		return "", errors.New("not found")
	})
	if err != nil || res.Kind != "pwsh" || res.IsFallback {
		t.Fatalf("expected pwsh primary resolution, got %+v err=%v", res, err)
	}

	// Fallback to powershell.exe when pwsh is absent
	res, err = resolvePowerShellWithLookup(func(file string) (string, error) {
		if file == "powershell.exe" {
			return `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`, nil
		}
		return "", errors.New("not found")
	})
	if err != nil || res.Kind != "powershell" || !res.IsFallback {
		t.Fatalf("expected powershell fallback resolution, got %+v err=%v", res, err)
	}
}

func TestBatcherThresholdAndInterval(t *testing.T) {
	var mu sync.Mutex
	var flushes [][]byte

	b := NewBatcher(20*time.Millisecond, 1024, func(chunk []byte) {
		mu.Lock()
		flushes = append(flushes, chunk)
		mu.Unlock()
	})

	// Immediate flush on hitting 1024-byte threshold
	b.Write(bytes.Repeat([]byte("A"), 1024))
	mu.Lock()
	if len(flushes) != 1 || len(flushes[0]) != 1024 {
		mu.Unlock()
		t.Fatalf("expected immediate 1024B flush, got %d flushes", len(flushes))
	}
	mu.Unlock()

	// Coalesced small writes flushed via interval ticker
	b.Write([]byte("hello "))
	b.Write([]byte("world"))
	time.Sleep(50 * time.Millisecond)
	b.Close()

	mu.Lock()
	defer mu.Unlock()
	if len(flushes) < 2 || string(flushes[1]) != "hello world" {
		t.Fatalf("expected coalesced 'hello world' flush, got %q", flushes)
	}
}

func TestConPTYRealExecutionAndExitCode(t *testing.T) {
	var mu sync.Mutex
	var out bytes.Buffer
	exitCh := make(chan int, 1)

	sess, err := StartSession(SessionOptions{
		Command: `Write-Output "INTERM_PTY_OK"`,
		Cols:    100,
		Rows:    25,
		OnChunk: func(data []byte) {
			mu.Lock()
			out.Write(data)
			mu.Unlock()
		},
		OnExit: func(code int, _ error) {
			exitCh <- code
		},
	})
	if err != nil {
		t.Fatalf("StartSession failed: %v", err)
	}

	select {
	case code := <-exitCh:
		if code != 0 {
			t.Fatalf("expected exit code 0, got %d (output: %q)", code, out.String())
		}
	case <-time.After(10 * time.Second):
		_ = sess.Kill()
		t.Fatal("ConPTY session timed out")
	}

	mu.Lock()
	captured := out.String()
	mu.Unlock()
	if !strings.Contains(captured, "INTERM_PTY_OK") {
		t.Fatalf("expected output to contain INTERM_PTY_OK, got %q", captured)
	}
}
