package dsa

import (
	"fmt"
	"sync"
	"testing"
)

func TestCollisionGuardCommandsAndPorts(t *testing.T) {
	cg := NewCollisionGuard()

	if _, conflict := cg.CheckCommand(`C:\Users\dev\app`, "npm run dev"); conflict {
		t.Fatal("expected no conflict on empty guard")
	}

	cg.RegisterCommand("p1", `C:\Users\dev\app\`, "  npm   run   dev ")
	cg.RegisterPort("p1", 5173)

	// Case, slash, and whitespace normalization should collide
	match, conflict := cg.CheckCommand("c:/users/dev/app", "NPM RUN DEV")
	if !conflict || match.Kind != CollisionCommand || match.ExistingProcessID != "p1" {
		t.Fatalf("expected command collision with p1, got %+v conflict=%v", match, conflict)
	}

	// Port collision for another process, ignored for self
	if _, selfConflict := cg.CheckPort(5173, "p1"); selfConflict {
		t.Fatal("process should not collide with its own port")
	}
	portMatch, portConflict := cg.CheckPort(5173, "p2")
	if !portConflict || portMatch.Kind != CollisionPort || portMatch.ExistingProcessID != "p1" || portMatch.Port != 5173 {
		t.Fatalf("expected port collision with p1:5173, got %+v conflict=%v", portMatch, portConflict)
	}

	// Simulate user choosing [Run Anyway] on one conflict
	cg.RecordBypass()

	stats := cg.Stats()
	if stats.ActiveKeys != 1 || stats.ActivePorts != 1 || stats.PreventedCollisions != 1 || stats.BypassedCollisions != 1 || stats.TotalChecks != 4 {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	// Unregister clears both key and port
	cg.UnregisterProcess("p1")
	if _, conflict := cg.CheckCommand(`C:\Users\dev\app`, "npm run dev"); conflict {
		t.Fatal("expected no conflict after UnregisterProcess")
	}
	if _, conflict := cg.CheckPort(5173, "p2"); conflict {
		t.Fatal("expected no port conflict after UnregisterProcess")
	}
}

func TestCollisionGuardConcurrency(t *testing.T) {
	cg := NewCollisionGuard()
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			id := fmt.Sprintf("p-%d", n)
			cg.RegisterCommand(id, `C:\work`, fmt.Sprintf("cmd-%d", n))
			cg.RegisterPort(id, 3000+n)
			_, _ = cg.CheckCommand(`C:\work`, fmt.Sprintf("cmd-%d", n))
			_, _ = cg.CheckPort(3000+n, "other")
			_ = cg.Stats()
			cg.UnregisterProcess(id)
		}(i)
	}
	wg.Wait()
	if s := cg.Stats(); s.ActiveKeys != 0 || s.ActivePorts != 0 {
		t.Fatalf("expected empty guard after cleanup, got %+v", s)
	}
}

func TestCollisionGuardReleasePortsKeepsCommand(t *testing.T) {
	cg := NewCollisionGuard()
	cg.RegisterCommand("p1", `C:\src`, "claude")
	cg.RegisterPort("p1", 5173)
	cg.RegisterPort("p2", 8080)
	cg.ReleasePorts("p1")
	if _, conflict := cg.CheckPort(5173, ""); conflict {
		t.Fatal("released port must be free")
	}
	if _, conflict := cg.CheckPort(8080, ""); !conflict {
		t.Fatal("other processes' ports must stay registered")
	}
	if _, conflict := cg.CheckCommand(`C:\src`, "claude"); !conflict {
		t.Fatal("ReleasePorts must keep the command key")
	}
	cg.ReleasePorts("nobody") // no-op
}
