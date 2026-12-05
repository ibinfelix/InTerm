package control

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"interm/internal/dsa"
	"interm/internal/manager"
)

var pipeSeq atomic.Int64

// newTestManager is a real Manager whose settings/history/bookmarks live in t.TempDir() (guardrail 3).
func newTestManager(t *testing.T) *manager.Manager {
	t.Helper()
	mgr, err := manager.NewManager("", nil)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	mgr.UseIsolatedStores(t.TempDir())
	t.Cleanup(mgr.Shutdown)
	return mgr
}

// startServer serves mgr on a unique test pipe. caller, when non-nil, replaces job-based caller identity.
func startServer(t *testing.T, mgr *manager.Manager, caller *atomic.Value) *Server {
	t.Helper()
	s := NewServer(mgr)
	s.name = fmt.Sprintf(`\\.\pipe\interm-test-%d-%d`, os.Getpid(), pipeSeq.Add(1))
	s.pollEach = 20 * time.Millisecond
	if caller != nil {
		s.identify = func(int) (string, bool) {
			id, _ := caller.Load().(string)
			return id, id != ""
		}
	}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	mgr.SetControlServer(s.Name(), s.Stats)
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func dial(t *testing.T, s *Server) *Client {
	t.Helper()
	c, err := Dial(s.Name(), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func as(caller *atomic.Value, id string) { caller.Store(id) }

func waitFor(t *testing.T, what string, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// TestPermissionsFollowOwnership covers decision D4 on a real Manager and pipe: anyone may read, only pills
// may run, and only the owning pill may input/kill/restart. Restart keeps the owner.
func TestPermissionsFollowOwnership(t *testing.T) {
	mgr := newTestManager(t)
	var caller atomic.Value
	as(&caller, "")
	s := startServer(t, mgr, &caller)

	// Outside any pill: read-only.
	var list struct{ Pills []dsa.ProcessInfo }
	c := dial(t, s)
	if err := c.Call(MethodList, nil, &list); err != nil {
		t.Fatalf("list from outside InTerm must work: %v", err)
	}
	if err := c.Call(MethodRun, RunParams{Command: "Start-Sleep -Seconds 30"}, nil); codeOf(err) != CodePermissionDenied {
		t.Fatalf("run from outside any pill must be denied, got %v", err)
	}

	// A user pill (OwnerID "").
	user := mgr.ExecuteCommand("Start-Sleep -Seconds 31", true)
	if !user.Stacked {
		t.Fatalf("user pill did not start: %+v", user)
	}

	// Agent A starts a pill it owns. Identity is resolved per connection, so each caller dials anew.
	as(&caller, "proc-agent-a")
	a := dial(t, s)
	var run struct{ ID, Owner string }
	if err := a.Call(MethodRun, RunParams{Command: "Start-Sleep -Seconds 32", Label: "a-sleeper"}, &run); err != nil {
		t.Fatal(err)
	}
	info, ok := mgr.PillStatus(run.ID)
	if !ok || info.OwnerID != "proc-agent-a" || run.Owner != "proc-agent-a" || info.Label != "a-sleeper" {
		t.Fatalf("agent pill must be owned by its caller, got %+v (ok %v)", info, ok)
	}

	as(&caller, "proc-agent-b")
	b := dial(t, s)
	for _, m := range []string{MethodInput, MethodKill, MethodRestart} {
		var err error
		if m == MethodInput {
			err = b.Call(m, InputParams{ID: run.ID, Text: "x"}, nil)
		} else {
			err = b.Call(m, IDParams{ID: run.ID}, nil)
		}
		if codeOf(err) != CodePermissionDenied {
			t.Errorf("%s on another agent's pill must be denied, got %v", m, err)
		}
	}
	if err := a.Call(MethodKill, IDParams{ID: user.ProcessID}, nil); codeOf(err) != CodePermissionDenied {
		t.Errorf("kill on a user pill must be denied, got %v", err)
	}
	if _, ok := mgr.PillStatus(user.ProcessID); !ok {
		t.Fatal("a denied kill must not remove the user pill")
	}

	// Reads work on any pill.
	var found struct{ Pills []dsa.ProcessInfo }
	if err := b.Call(MethodSearch, manager.PillQuery{Query: "a-sleeper"}, &found); err != nil || len(found.Pills) != 1 || found.Pills[0].ID != run.ID {
		t.Fatalf("search must find the agent pill, got %+v (err %v)", found, err)
	}
	if err := b.Call(MethodStatus, IDParams{ID: user.ProcessID}, nil); err != nil {
		t.Fatalf("status on any pill must work: %v", err)
	}

	// The owner may input, restart (ownership survives) and kill.
	if err := a.Call(MethodInput, InputParams{ID: run.ID, Text: "\r"}, nil); err != nil {
		t.Fatalf("owner input: %v", err)
	}
	var restarted struct{ ID string }
	if err := a.Call(MethodRestart, IDParams{ID: run.ID}, &restarted); err != nil {
		t.Fatalf("owner restart: %v", err)
	}
	if info, ok := mgr.PillStatus(restarted.ID); !ok || info.OwnerID != "proc-agent-a" {
		t.Fatalf("a restarted agent pill must keep its owner, got %+v", info)
	}
	if err := a.Call(MethodKill, IDParams{ID: restarted.ID}, nil); err != nil {
		t.Fatalf("owner kill: %v", err)
	}
	if _, ok := mgr.PillStatus(restarted.ID); ok {
		t.Fatal("kill must remove the pill")
	}

	st := s.Stats()
	if !st.Listening || st.Denied < 5 || st.Calls < 12 || st.Connections < 3 {
		t.Fatalf("inspector counters not updated: %+v", st)
	}
	if mgr.GetDSAStats().Control != st {
		t.Fatal("the DSA Inspector must expose the control counters")
	}
	_ = mgr.KillOrDismissProcess(user.ProcessID)
}

// TestRunCollisionReturnsExistingPill: FR-7 conflicts come back to the agent as an error with the existing
// pill's id, and the user gets no toast.
func TestRunCollisionReturnsExistingPill(t *testing.T) {
	var mu sync.Mutex
	var toasts int
	mgr, err := manager.NewManager("", func(name string, _ any) {
		if name == "collision:detected" {
			mu.Lock()
			toasts++
			mu.Unlock()
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	mgr.UseIsolatedStores(t.TempDir())
	t.Cleanup(mgr.Shutdown)
	var caller atomic.Value
	as(&caller, "proc-agent")
	s := startServer(t, mgr, &caller)
	c := dial(t, s)

	var first struct{ ID string }
	if err := c.Call(MethodRun, RunParams{Command: "Start-Sleep -Seconds 33"}, &first); err != nil {
		t.Fatal(err)
	}
	err = c.Call(MethodRun, RunParams{Command: "Start-Sleep -Seconds 33"}, nil)
	var rpcErr *Error
	if codeOf(err) != CodeCollision {
		t.Fatalf("expected a collision error, got %v", err)
	}
	rpcErr = err.(*Error)
	var match dsa.CollisionMatch
	if json.Unmarshal(rpcErr.Data, &match) != nil || match.ExistingProcessID != first.ID || !strings.Contains(rpcErr.Message, first.ID) {
		t.Fatalf("collision must name the existing pill %s, got %q %s", first.ID, rpcErr.Message, rpcErr.Data)
	}
	mu.Lock()
	defer mu.Unlock()
	if toasts != 0 {
		t.Fatal("an agent's collision must not show the user a toast")
	}
	_ = mgr.KillOrDismissProcess(first.ID)
}

// TestWaitOutputAndExit: wait until=pattern / exit, output tail, and errors for bad requests.
func TestWaitOutputAndExit(t *testing.T) {
	mgr := newTestManager(t)
	var caller atomic.Value
	as(&caller, "proc-agent")
	s := startServer(t, mgr, &caller)
	c := dial(t, s)

	var run struct{ ID string }
	if err := c.Call(MethodRun, RunParams{Command: "Write-Output 'ready on port-free marker 4242'; Start-Sleep -Milliseconds 700; exit 3"}, &run); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Reached bool
		Pill    dsa.ProcessInfo
	}
	if err := c.Call(MethodWait, WaitParams{ID: run.ID, Until: UntilPattern, Pattern: `marker \d+`, TimeoutMs: 10000}, &got); err != nil || !got.Reached {
		t.Fatalf("wait for pattern: %+v %v", got, err)
	}
	var out struct{ Output string }
	if err := c.Call(MethodOutput, OutputParams{ID: run.ID, Lines: 20}, &out); err != nil || !strings.Contains(out.Output, "marker 4242") || strings.Contains(out.Output, "\x1b") {
		t.Fatalf("output must be the ANSI-stripped tail, got %q (%v)", out.Output, err)
	}
	if err := c.Call(MethodWait, WaitParams{ID: run.ID, Until: UntilExit, TimeoutMs: 10000}, &got); err != nil || !got.Reached || got.Pill.Status == dsa.ProcessRunning || got.Pill.ExitCode != 3 {
		t.Fatalf("wait for exit: %+v %v", got, err)
	}
	// A port that never comes: the pill already exited, so wait returns at once with reached=false.
	var port struct {
		Reached bool
		Reason  string
	}
	if err := c.Call(MethodWait, WaitParams{ID: run.ID, Until: UntilPort, TimeoutMs: 10000}, &port); err != nil || port.Reached || port.Reason != "exited" {
		t.Fatalf("wait for a port on an exited pill: %+v %v", port, err)
	}

	for _, tc := range []struct {
		method string
		params any
		code   int
	}{
		{"nope", nil, CodeMethodNotFound},
		{MethodStatus, IDParams{ID: "proc-missing"}, CodeNotFound},
		{MethodStatus, nil, CodeInvalidParams},
		{MethodWait, WaitParams{ID: run.ID, Until: "soon"}, CodeInvalidParams},
		{MethodWait, WaitParams{ID: run.ID, Until: UntilPattern, Pattern: "("}, CodeInvalidParams},
		{MethodRun, RunParams{Command: "  "}, CodeInvalidParams},
		{MethodRun, RunParams{Command: "dir", Cwd: `Z:\definitely\missing`}, CodeInternal},
	} {
		if err := c.Call(tc.method, tc.params, nil); codeOf(err) != tc.code {
			t.Errorf("%s %+v: expected code %d, got %v", tc.method, tc.params, tc.code, err)
		}
	}
}

// TestWaitTimesOut: a pill that never prints the pattern times out with CodeTimeout.
func TestWaitTimesOut(t *testing.T) {
	mgr := newTestManager(t)
	var caller atomic.Value
	as(&caller, "proc-agent")
	s := startServer(t, mgr, &caller)
	c := dial(t, s)
	var run struct{ ID string }
	if err := c.Call(MethodRun, RunParams{Command: "Start-Sleep -Seconds 34"}, &run); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	err := c.Call(MethodWait, WaitParams{ID: run.ID, Until: UntilPattern, Pattern: "never", TimeoutMs: 300}, nil)
	if codeOf(err) != CodeTimeout || time.Since(start) > 5*time.Second {
		t.Fatalf("expected a prompt timeout, got %v after %v", err, time.Since(start))
	}
	_ = mgr.KillOrDismissProcess(run.ID)
}

// TestProtocolErrors: malformed lines get JSON-RPC errors; notifications get no reply.
func TestProtocolErrors(t *testing.T) {
	mgr := newTestManager(t)
	s := startServer(t, mgr, nil)
	if resp, reply := s.handleLine("", []byte("{not json")); !reply || resp.Error == nil || resp.Error.Code != CodeParseError {
		t.Fatalf("parse error expected, got %+v", resp)
	}
	if resp, _ := s.handleLine("", []byte(`{"jsonrpc":"1.0","id":1,"method":"list"}`)); resp.Error == nil || resp.Error.Code != CodeInvalidRequest {
		t.Fatalf("invalid request expected, got %+v", resp)
	}
	if _, reply := s.handleLine("", []byte(`{"jsonrpc":"2.0","method":"list"}`)); reply {
		t.Fatal("a notification (no id) must not get a reply")
	}
}

// TestPipeIsCurrentUserOnly: the DACL grants the current user and SYSTEM only and denies network logons.
func TestPipeIsCurrentUserOnly(t *testing.T) {
	sddl, err := pipeSDDL()
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^D:P\(D;;GA;;;NU\)\(A;;GA;;;S-1-5-[0-9-]+\)\(A;;GA;;;SY\)$`).MatchString(sddl) {
		t.Fatalf("unexpected pipe security descriptor %q", sddl)
	}
	if strings.Contains(sddl, ";;;WD)") || strings.Contains(sddl, ";;;AU)") || strings.Contains(sddl, ";;;BU)") {
		t.Fatalf("the pipe must not be open to everyone/users: %q", sddl)
	}
}

// TestEndToEndCallerIdentityFromRealPill runs this test binary inside a real InTerm pill. It reaches the
// pipe through the inherited INTERM_PIPE, is identified by FR-9 job membership (no stubs), owns the pill it
// starts, is denied on a user pill, and the test process itself (outside every job) stays read-only.
func TestEndToEndCallerIdentityFromRealPill(t *testing.T) {
	mgr := newTestManager(t)
	s := startServer(t, mgr, nil) // real identity: Manager.PillForPID

	victim := mgr.ExecuteCommand("Start-Sleep -Seconds 35", true)
	if !victim.Stacked {
		t.Fatalf("victim pill did not start: %+v", victim)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(helperEnv, "agent")
	t.Setenv(helperVictimEnv, victim.ProcessID)
	helper := mgr.ExecuteCommand(`& `+strconv.Quote(exe)+` -test.run=NO_TESTS_IN_HELPER`, true)
	if !helper.Stacked {
		t.Fatalf("helper pill did not start: %+v", helper)
	}
	var out string
	waitFor(t, "the helper pill to finish", 30*time.Second, func() bool {
		out = mgr.GetLastOutput(helper.ProcessID, 40)
		return strings.Contains(out, "HELPER_DONE") || strings.Contains(out, "DIAL_ERR")
	})
	m := regexp.MustCompile(`RUN_OK (\S+) OWNER (\S+)`).FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("helper could not start a pill:\n%s", out)
	}
	if m[2] != helper.ProcessID {
		t.Fatalf("the caller must be identified as its own pill %s by job membership, got %s", helper.ProcessID, m[2])
	}
	if !strings.Contains(out, fmt.Sprintf("KILL_VICTIM_ERR %d", CodePermissionDenied)) {
		t.Fatalf("killing a user pill from an agent must be denied:\n%s", out)
	}
	if !strings.Contains(out, "KILL_OWN_OK") {
		t.Fatalf("killing its own pill must work:\n%s", out)
	}
	if _, ok := mgr.PillStatus(victim.ProcessID); !ok {
		t.Fatal("the user pill must survive")
	}

	// This test process is in no pill's job: it may read but not run.
	c := dial(t, s)
	if err := c.Call(MethodRun, RunParams{Command: "Start-Sleep -Seconds 1"}, nil); codeOf(err) != CodePermissionDenied {
		t.Fatalf("a process outside InTerm's job objects must not start pills, got %v", err)
	}
	_ = mgr.KillOrDismissProcess(victim.ProcessID)
	_ = mgr.KillOrDismissProcess(helper.ProcessID)
}

// TestResultsSpellOutOwnerAndWaitGoal: agent feedback from the S12 run. User-owned pills carry an explicit
// "ownerId":"" and wait results say which condition was reached.
func TestResultsSpellOutOwnerAndWaitGoal(t *testing.T) {
	mgr := newTestManager(t)
	var caller atomic.Value
	as(&caller, "proc-agent")
	s := startServer(t, mgr, &caller)
	c := dial(t, s)

	user := mgr.ExecuteCommand("Write-Output 'hello marker'; Start-Sleep -Seconds 36", true)
	var raw json.RawMessage
	if err := c.Call(MethodStatus, IDParams{ID: user.ProcessID}, &raw); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"ownerId":""`) {
		t.Fatalf("user-owned pills must report an explicit empty owner, got %s", raw)
	}
	var got struct {
		Reached bool
		Until   string
		Pattern string
	}
	if err := c.Call(MethodWait, WaitParams{ID: user.ProcessID, Until: UntilPattern, Pattern: "hello marker", TimeoutMs: 10000}, &got); err != nil {
		t.Fatal(err)
	}
	if !got.Reached || got.Until != UntilPattern || got.Pattern != "hello marker" {
		t.Fatalf("wait must report the reached condition, got %+v", got)
	}
	_ = mgr.KillOrDismissProcess(user.ProcessID)
}

// TestAttentionOnlyForTheCallersPill: `attention` (S13, FR-6) acts on the calling pill only; callers
// outside a pill are denied, and an unknown pill gets NotFound.
func TestAttentionOnlyForTheCallersPill(t *testing.T) {
	mgr := newTestManager(t)
	var caller atomic.Value
	as(&caller, "")
	s := startServer(t, mgr, &caller)
	c := dial(t, s)
	if err := c.Call(MethodAttend, AttentionParams{}, nil); codeOf(err) != CodePermissionDenied {
		t.Fatalf("outside a pill: %v", err)
	}
	as(&caller, "proc-gone")
	if err := dial(t, s).Call(MethodAttend, AttentionParams{}, nil); codeOf(err) != CodeNotFound {
		t.Fatalf("unknown pill: %v", err)
	}
	pill := mgr.ExecuteCommand("Start-Sleep -Seconds 39", true)
	as(&caller, pill.ProcessID) // identity is resolved per connection
	c = dial(t, s)
	var res struct {
		ID        string
		Attention bool
	}
	if err := c.Call(MethodAttend, AttentionParams{Reason: "needs approval"}, &res); err != nil || res.ID != pill.ProcessID || !res.Attention {
		t.Fatalf("attention on own pill: %v %+v", err, res)
	}
	if err := c.Call(MethodAttend, AttentionParams{Clear: true}, &res); err != nil || res.Attention {
		t.Fatalf("clear: %v %+v", err, res)
	}
	_ = mgr.KillOrDismissProcess(pill.ProcessID)
}

// TestPIDsOnlyForOwnedPills: reads hide the Windows PID of pills the caller didn't start, and a denial tells
// the agent to ask the user instead of working around it (S13 gate finding).
func TestPIDsOnlyForOwnedPills(t *testing.T) {
	mgr := newTestManager(t)
	var caller atomic.Value
	as(&caller, "proc-agent")
	s := startServer(t, mgr, &caller)
	c := dial(t, s)
	user := mgr.ExecuteCommand("Start-Sleep -Seconds 41", true)
	var mine struct{ ID string }
	if err := c.Call(MethodRun, RunParams{Command: "Start-Sleep -Seconds 42"}, &mine); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "both pills to have a PID", 10*time.Second, func() bool {
		u, _ := mgr.PillStatus(user.ProcessID)
		m, _ := mgr.PillStatus(mine.ID)
		return u.PID > 0 && m.PID > 0
	})
	var list struct{ Pills []dsa.ProcessInfo }
	if err := c.Call(MethodList, nil, &list); err != nil {
		t.Fatal(err)
	}
	for _, p := range list.Pills {
		if p.ID == user.ProcessID && p.PID != 0 {
			t.Fatal("list must hide the PID of the user's pill")
		}
		if p.ID == mine.ID && p.PID == 0 {
			t.Fatal("list must show the PID of the caller's own pill")
		}
	}
	var st dsa.ProcessInfo
	if err := c.Call(MethodStatus, IDParams{ID: user.ProcessID}, &st); err != nil || st.PID != 0 {
		t.Fatalf("status must hide the PID: %v %d", err, st.PID)
	}
	err := c.Call(MethodKill, IDParams{ID: user.ProcessID}, nil)
	if codeOf(err) != CodePermissionDenied || !strings.Contains(err.Error(), "Ask the user") || !strings.Contains(err.Error(), "Stop-Process") {
		t.Fatalf("denial must point the agent to the user: %v", err)
	}
	_ = mgr.KillOrDismissProcess(user.ProcessID)
	_ = mgr.KillOrDismissProcess(mine.ID)
}
