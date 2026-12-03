package manager

import (
	"testing"
	"time"

	"interm/internal/dsa"
)

func portOf(mgr *Manager, mp *managedProc) int {
	mp.mu.Lock()
	p := mp.port
	mp.mu.Unlock()
	info, _ := mgr.ProcessStack.Get(mp.id)
	if info.Port != p {
		return -1 // ProcessStack and the pill disagree
	}
	return p
}

// TestAgentPillNeverClaimsEchoedPorts reproduces the S12 agent run: Claude's pill showed Vite's
// "Local: http://127.0.0.1:5173" (read back through `intermctl output`) and FR-4 credited it with port 5173,
// so `search --port 5173` found the agent instead of the server and the port stuck after Vite stopped.
func TestAgentPillNeverClaimsEchoedPorts(t *testing.T) {
	mgr, mp, clk := newAttentionTestPill(t)
	if err := mgr.ProcessStack.Push(dsa.ProcessInfo{ID: mp.id, Command: mp.command, Label: mp.label, Status: dsa.ProcessRunning}); err != nil {
		t.Fatal(err)
	}

	// Before its first OSC 7501 report the pill is scanned like any other and claims the echoed port.
	mgr.handleChunk(mp, []byte("  Local:   http://127.0.0.1:5173/\r\n"))
	clk.advance(3 * time.Second)
	if p := portOf(mgr, mp); p != 5173 {
		t.Fatalf("precondition: an ordinary pill printing a URL claims its port, got %d", p)
	}

	// The agent reports status: the claim is released on the next scan, in CollisionGuard too.
	mgr.handleChunk(mp, []byte("\x1b]7501;state=idle:app=claude-code\x07"))
	mgr.handleChunk(mp, []byte("working...\r\n"))
	clk.advance(3 * time.Second)
	if p := portOf(mgr, mp); p != 0 {
		t.Fatalf("an OSC 7501 agent pill must release an echoed port, got %d", p)
	}
	if _, conflict := mgr.CollisionGuard.CheckPort(5173, ""); conflict {
		t.Fatal("the released port must be free for the real server")
	}
	if len(mgr.SearchPills(PillQuery{Port: 5173})) != 0 {
		t.Fatal("search --port 5173 must not find the agent")
	}

	// Later URLs in the agent's TUI are never attributed to it.
	mgr.handleChunk(mp, []byte("  ➜  Local:   http://localhost:3000/\r\n"))
	clk.advance(3 * time.Second)
	if p := portOf(mgr, mp); p != 0 {
		t.Fatalf("an OSC 7501 agent pill must not claim ports, got %d", p)
	}
}
