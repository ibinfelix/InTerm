package pty

import (
	"bytes"
	"os"
	"regexp"
	"strconv"
	"sync"
	"testing"
	"time"
)

// TestSessionContainsPIDFollowsJob: FR-22 caller identity. A grandchild started inside the session is in
// the session's FR-9 Job Object; this test process is not.
func TestSessionContainsPIDFollowsJob(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var out bytes.Buffer
	sess, err := StartSession(SessionOptions{
		Command:    strconv.Quote(exe) + " -test.run=^$",
		RawCommand: true,
		Env:        append(os.Environ(), helperEnv+"=spawn-child"),
		OnChunk: func(data []byte) {
			mu.Lock()
			out.Write(data)
			mu.Unlock()
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Kill()

	childRe := regexp.MustCompile(`CHILD (\d+)`)
	var child int
	deadline := time.Now().Add(10 * time.Second)
	for child == 0 && time.Now().Before(deadline) {
		mu.Lock()
		if m := childRe.FindSubmatch(out.Bytes()); m != nil {
			child, _ = strconv.Atoi(string(m[1]))
		}
		mu.Unlock()
		time.Sleep(50 * time.Millisecond)
	}
	if child == 0 {
		mu.Lock()
		defer mu.Unlock()
		t.Fatalf("helper never reported its child PID, output %q", out.String())
	}

	if !sess.ContainsPID(sess.PID()) {
		t.Error("the session's own process must be in its job")
	}
	if !sess.ContainsPID(child) {
		t.Error("a grandchild started inside the session must be in its job")
	}
	if sess.ContainsPID(os.Getpid()) {
		t.Error("a process outside the session must not be in its job")
	}
	_ = sess.Kill()
	if sess.ContainsPID(child) {
		t.Error("after Kill the job is gone, so nothing may match")
	}
}

// TestAncestryReachesRootUnderPowerShell: PowerShell 7 starts native commands outside the session's job,
// so FR-22 falls back to process ancestry (DEV-010). A grandchild started from the shell must lead back to
// the session root; this test process must not.
func TestAncestryReachesRootUnderPowerShell(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var out bytes.Buffer
	sess, err := StartSession(SessionOptions{
		Command: `& ` + strconv.Quote(exe) + ` -test.run=NO_TESTS_IN_HELPER`,
		Env:     append(os.Environ(), helperEnv+"=spawn-child"),
		OnChunk: func(data []byte) {
			mu.Lock()
			out.Write(data)
			mu.Unlock()
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Kill()

	childRe := regexp.MustCompile(`CHILD (\d+)`)
	var child int
	deadline := time.Now().Add(15 * time.Second)
	for child == 0 && time.Now().Before(deadline) {
		mu.Lock()
		if m := childRe.FindSubmatch(out.Bytes()); m != nil {
			child, _ = strconv.Atoi(string(m[1]))
		}
		mu.Unlock()
		time.Sleep(50 * time.Millisecond)
	}
	if child == 0 {
		t.Fatal("helper never reported its child PID")
	}
	leadsToRoot := func(pid int) bool {
		for _, ref := range ProcessAncestry(pid, 32) {
			if sess.IsRoot(ref) {
				return true
			}
		}
		return false
	}
	if !leadsToRoot(child) {
		t.Fatalf("grandchild %d must lead back to the session root %d, chain %+v", child, sess.PID(), ProcessAncestry(child, 32))
	}
	if leadsToRoot(os.Getpid()) {
		t.Fatal("a process outside the session must not lead to its root")
	}
	_ = sess.Kill()
	if leadsToRoot(child) {
		t.Fatal("after Kill the session root must no longer match")
	}
}
