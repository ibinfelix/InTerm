package manager

import (
	"testing"
	"time"

	"interm/internal/dsa"
)

// TestHookAttentionRaisesAndClears: FR-22 `attention` (S13, FR-6 / BL-005) raises AWAITING_DECISION on the
// caller's pill at once, survives the agent's OSC 7501 idle report (the idle_prompt hook fires while idle),
// and clears on --clear, on the user's input, or when the agent starts working again.
func TestHookAttentionRaisesAndClears(t *testing.T) {
	mgr, mp, _ := newAttentionTestPill(t)
	if err := mgr.ProcessStack.Push(dsa.ProcessInfo{ID: mp.id, Command: mp.command, Label: mp.label, Status: dsa.ProcessRunning}); err != nil {
		t.Fatal(err)
	}
	if err := mgr.SetPillAttention("proc-missing", true, ""); err != ErrNotAPill {
		t.Fatalf("unknown pill: %v", err)
	}

	if err := mgr.SetPillAttention(mp.id, true, "Claude needs your permission to use Bash"); err != nil {
		t.Fatal(err)
	}
	if u, reason, src := urgencyOf(mp); u != dsa.PriorityAwaitingDecision || reason != "Claude needs your permission to use Bash" || src != hookAttnSource {
		t.Fatalf("hook must raise immediately: %v %q %q", u, reason, src)
	}
	if top, ok := mgr.AttentionQueue.Peek(); !ok || top.ProcessID != mp.id {
		t.Fatal("the pill must top the AttentionQueue")
	}
	mgr.handleChunk(mp, []byte("\x1b]7501;state=idle:app=claude-code\x07"))
	if u, _, _ := urgencyOf(mp); u != dsa.PriorityAwaitingDecision {
		t.Fatal("an idle report must not clear hook attention")
	}
	if err := mgr.SetPillAttention(mp.id, false, ""); err != nil {
		t.Fatal(err)
	}
	if u, _, _ := urgencyOf(mp); u != dsa.PriorityRunning {
		t.Fatal("--clear must clear hook attention")
	}

	_ = mgr.SetPillAttention(mp.id, true, "")
	if _, reason, _ := urgencyOf(mp); reason != "claude is waiting for you" {
		t.Fatalf("default reason: %q", reason)
	}
	_ = mgr.SendInput(mp.id, "y")
	if u, _, _ := urgencyOf(mp); u != dsa.PriorityRunning {
		t.Fatal("the user's input must clear hook attention")
	}

	_ = mgr.SetPillAttention(mp.id, true, "")
	mgr.handleChunk(mp, []byte("\x1b]7501;state=working:app=claude-code\x07"))
	if u, _, _ := urgencyOf(mp); u != dsa.PriorityRunning {
		t.Fatal("the agent working again must clear hook attention")
	}

	// Attention never downgrades something more urgent, and --clear leaves attention it didn't raise.
	mgr.publishUrgency(mp, dsa.PriorityConflict, "port 5173 in use")
	_ = mgr.SetPillAttention(mp.id, true, "")
	_ = mgr.SetPillAttention(mp.id, false, "")
	if u, _, _ := urgencyOf(mp); u != dsa.PriorityConflict {
		t.Fatal("hook attention must not replace a port conflict")
	}
}

// TestOwnerExitReleasesAgentPills: when an agent's pill exits, the pills it started keep running and pass
// to the user (FR-22 ownership lifecycle, S13).
func TestOwnerExitReleasesAgentPills(t *testing.T) {
	mgr, owner, _ := newAttentionTestPill(t)
	child := &managedProc{id: "proc-child", command: "npm run dev", label: "npm run dev", ring: dsa.NewRingBuffer(16), stacked: true, ownerID: owner.id, exitCh: make(chan int, 1)}
	other := &managedProc{id: "proc-other", command: "vite", label: "vite", ring: dsa.NewRingBuffer(16), stacked: true, ownerID: "proc-someone", exitCh: make(chan int, 1)}
	owner.exitCh = make(chan int, 1)
	for _, mp := range []*managedProc{owner, child, other} {
		if err := mgr.ProcessStack.Push(dsa.ProcessInfo{ID: mp.id, Command: mp.command, Label: mp.label, Status: dsa.ProcessRunning, OwnerID: mp.ownerID}); err != nil {
			t.Fatal(err)
		}
		mgr.mu.Lock()
		mgr.procs[mp.id] = mp
		mgr.mu.Unlock()
	}
	mgr.handleExit(owner, 0, time.Second)

	if info, _ := mgr.ProcessStack.Get(child.id); info.OwnerID != "" || info.Status != dsa.ProcessRunning {
		t.Fatalf("the agent's pill must keep running, owned by the user: %+v", info)
	}
	child.mu.Lock()
	if child.ownerID != "" {
		t.Fatal("managedProc ownership must be released too")
	}
	child.mu.Unlock()
	if info, _ := mgr.ProcessStack.Get(other.id); info.OwnerID != "proc-someone" {
		t.Fatal("pills of other owners must keep their owner")
	}
}

// TestAgentSetupPromptedIsOneWay: once the first-launch agent prompt was handled, a stale settings copy
// can't bring it back (DEV-011).
func TestAgentSetupPromptedIsOneWay(t *testing.T) {
	mgr, _, _ := newAttentionTestPill(t)
	s := mgr.GetSettings()
	if s.AgentSetupPrompted {
		t.Fatal("defaults must not be prompted yet")
	}
	s.AgentSetupPrompted = true
	mgr.UpdateSettings(s)
	s.AgentSetupPrompted = false
	if got := mgr.UpdateSettings(s); !got.AgentSetupPrompted {
		t.Fatal("agentSetupPrompted must stay true")
	}
}
