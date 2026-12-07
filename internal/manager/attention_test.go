package manager

import (
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"interm/internal/dsa"
	"interm/internal/workspace"
)

// newAttentionTestPill returns a manager plus a synthetic running, stacked pill that already passed
// StartSentinel, so handleChunk goes straight to attention handling (S10, FR-6, DEV-008).
func newAttentionTestPill(t *testing.T) (*Manager, *managedProc, *fakeClock) {
	t.Helper()
	mgr, err := NewManager("", nil)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	mgr.wsStore = workspace.NewStore(t.TempDir())
	mgr.historyStore = NewHistoryStore(filepath.Join(t.TempDir(), "history.json"))
	t.Cleanup(mgr.Shutdown)
	clk := &fakeClock{}
	mgr.after = clk.after
	mgr.now = clk.nowTime
	mgr.settings = DefaultSettings() // never depend on the developer's real %APPDATA%\InTerm\settings.json

	mp := &managedProc{
		id:        "proc-attn",
		command:   "claude",
		label:     "claude",
		cwd:       mgr.cwd,
		ring:      dsa.NewRingBuffer(256),
		stacked:   true,
		seenStart: true,
		urgency:   dsa.PriorityRunning,
	}
	mgr.mu.Lock()
	mgr.procs[mp.id] = mp
	mgr.mu.Unlock()
	t.Cleanup(func() {
		mp.mu.Lock()
		mp.exited = true
		if mp.idleTimer != nil {
			mp.idleTimer.Stop()
		}
		mp.mu.Unlock()
	})
	return mgr, mp, clk
}

func urgencyOf(mp *managedProc) (dsa.AttentionPriority, string, string) {
	mp.mu.Lock()
	defer mp.mu.Unlock()
	return mp.urgency, mp.reason, mp.attnSource
}

func TestOSC7501BlockedRaisesAndAgentStateClears(t *testing.T) {
	mgr, mp, clk := newAttentionTestPill(t)

	mgr.handleChunk(mp, []byte("\x1b]7501;state=idle:app=claude-code\x07"))
	if u, _, _ := urgencyOf(mp); u != dsa.PriorityRunning {
		t.Fatalf("idle must not raise attention, got %v", u)
	}

	mgr.handleChunk(mp, []byte("\x1b]7501;state=blocked:kind=permission:app=claude-code:msg="+b64("Bash: git status")+"\x07"))
	clk.advance(blockedDebounce)
	u, reason, src := urgencyOf(mp)
	if u != dsa.PriorityAwaitingDecision || src != "status" {
		t.Fatalf("blocked must raise AWAITING_DECISION from status, got %v %q", u, src)
	}
	if reason != "Claude Code needs permission: Bash: git status" {
		t.Fatalf("unexpected reason %q", reason)
	}

	// Arrow keys / Enter in the picker: the agent is still blocked until it says otherwise.
	_ = mgr.SendInput(mp.id, "\x1b[B")
	_ = mgr.SendInput(mp.id, "\r")
	if u, _, _ := urgencyOf(mp); u != dsa.PriorityAwaitingDecision {
		t.Fatalf("input must not clear status-driven attention, got %v", u)
	}

	// Picker output with decision words must not matter: heuristics are off for status-driven pills.
	mgr.handleChunk(mp, []byte("Do you want to proceed? [y/N]\r\n"))

	mgr.handleChunk(mp, []byte("\x1b]7501;state=working:app=claude-code\x07"))
	if u, reason, _ := urgencyOf(mp); u != dsa.PriorityRunning || reason != "" {
		t.Fatalf("working must clear attention, got %v %q", u, reason)
	}

	// heuristics stay off after the agent moved on
	mgr.handleChunk(mp, []byte("Do you want to continue? (y/n)\r\n"))
	if u, _, _ := urgencyOf(mp); u != dsa.PriorityRunning {
		t.Fatalf("decision text must not raise attention on a status-driven pill, got %v", u)
	}
}

func TestOSC7501ChildRecordsAndQuestionKind(t *testing.T) {
	mgr, mp, clk := newAttentionTestPill(t)
	// a background child record (e.g. a dev server Claude started) must not drive the pill
	mgr.handleChunk(mp, []byte("\x1b]7501;state=blocked:id=bash/1\x07"))
	clk.advance(blockedDebounce)
	if u, _, _ := urgencyOf(mp); u != dsa.PriorityRunning {
		t.Fatalf("child records must be ignored, got %v", u)
	}
	mgr.handleChunk(mp, []byte("\x1b]7501;state=blocked:kind=question:app=antigravity\x1b\\"))
	clk.advance(blockedDebounce)
	if u, reason, _ := urgencyOf(mp); u != dsa.PriorityAwaitingDecision || reason != "Antigravity has a question" {
		t.Fatalf("got %v %q", u, reason)
	}
	mgr.handleChunk(mp, []byte("\x1b]7501;state=clear\x07"))
	if u, _, _ := urgencyOf(mp); u != dsa.PriorityRunning {
		t.Fatalf("clear must clear attention, got %v", u)
	}
}

func TestBellNotificationRaisesAndInputClears(t *testing.T) {
	mgr, mp, _ := newAttentionTestPill(t)
	mp.command, mp.label = "some-tool", "some-tool"

	// BEL arrives together with output in the same chunk: it must survive that chunk's own scan.
	mgr.handleChunk(mp, []byte("Finished step 3\r\n\x07"))
	u, reason, src := urgencyOf(mp)
	if u != dsa.PriorityAwaitingDecision || src != "signal" || reason != "terminal bell" {
		t.Fatalf("BEL must raise attention, got %v %q %q", u, reason, src)
	}
	// any keystroke (not only Enter) answers it
	_ = mgr.SendInput(mp.id, "y")
	if u, _, _ := urgencyOf(mp); u != dsa.PriorityRunning {
		t.Fatalf("input must clear signal attention, got %v", u)
	}
}

func TestNotificationClearsOnNewOutput(t *testing.T) {
	mgr, mp, _ := newAttentionTestPill(t)
	mp.command, mp.label = "some-tool", "some-tool"

	mgr.handleChunk(mp, []byte("\x1b]9;Build needs input\x07"))
	if u, reason, _ := urgencyOf(mp); u != dsa.PriorityAwaitingDecision || reason != "notification: Build needs input" {
		t.Fatalf("OSC 9 must raise attention, got %v %q", u, reason)
	}
	mgr.handleChunk(mp, []byte("resuming...\r\ncompiled 12 files\r\n"))
	if u, _, _ := urgencyOf(mp); u != dsa.PriorityRunning {
		t.Fatalf("new non-prompt output must clear a stale notification, got %v", u)
	}
}

func TestTitleBELAndProgressAreNotAttention(t *testing.T) {
	mgr, mp, _ := newAttentionTestPill(t)
	mgr.handleChunk(mp, []byte("\x1b]0;✳ Claude Code\x07\x1b]9;4;1;40\x07\x1b]777;INTERM_START\x07working\r\n"))
	if u, reason, _ := urgencyOf(mp); u != dsa.PriorityRunning {
		t.Fatalf("title/progress/sentinel OSCs must not raise attention, got %v %q", u, reason)
	}
}

func TestPatternAttentionStillWorksAndClearsOnAnyKey(t *testing.T) {
	mgr, mp, _ := newAttentionTestPill(t)
	mp.command, mp.label = "npm init", "npm init"
	mgr.handleChunk(mp, []byte("Is this OK? (yes/no) "))
	u, _, src := urgencyOf(mp)
	if u != dsa.PriorityAwaitingDecision || src != "pattern" {
		t.Fatalf("pattern prompt must raise attention, got %v %q", u, src)
	}
	_ = mgr.SendInput(mp.id, "y")
	if u, _, _ := urgencyOf(mp); u != dsa.PriorityRunning {
		t.Fatalf("a keystroke must clear pattern attention, got %v", u)
	}
	if strings.Contains(mp.reason, "Is this OK") {
		t.Fatalf("reason must be cleared, got %q", mp.reason)
	}
}

func TestTaskbarFlashFollowsAttention(t *testing.T) {
	mgr, mp, clk := newAttentionTestPill(t)
	var calls []bool
	var mu sync.Mutex
	mgr.SetAttentionFunc(func(flash bool) {
		mu.Lock()
		calls = append(calls, flash)
		mu.Unlock()
	})
	got := func() []bool {
		mu.Lock()
		defer mu.Unlock()
		return append([]bool(nil), calls...)
	}

	mgr.handleChunk(mp, []byte("\x1b]7501;state=blocked:kind=permission\x07"))
	clk.advance(blockedDebounce)
	mgr.handleChunk(mp, []byte("\x1b]7501;state=blocked:kind=question\x07")) // still waiting: no second flash
	mgr.handleChunk(mp, []byte("\x1b]7501;state=working\x07"))
	if c := got(); !reflect.DeepEqual(c, []bool{true, false}) {
		t.Fatalf("expected flash then stop, got %v", c)
	}

	// turned off in Options: no flash at all
	s := mgr.GetSettings()
	s.FlashTaskbarOnAttention = false
	mgr.UpdateSettings(s)
	mgr.handleChunk(mp, []byte("\x1b]7501;state=blocked\x07"))
	clk.advance(blockedDebounce)
	if c := got(); len(c) != 2 {
		t.Fatalf("setting off must not flash, got %v", c)
	}
}

func TestTaskbarFlashStopsWhenWaitingPillExits(t *testing.T) {
	mgr, mp, clk := newAttentionTestPill(t)
	var last []bool
	mgr.SetAttentionFunc(func(flash bool) { last = append(last, flash) })
	mgr.handleChunk(mp, []byte("\x1b]7501;state=blocked\x07"))
	clk.advance(blockedDebounce)
	mgr.handleExit(mp, 0, 0)
	if !reflect.DeepEqual(last, []bool{true, false}) {
		t.Fatalf("exit of the only waiting pill must stop the flash, got %v", last)
	}
}

func TestOldSettingsJSONKeepsNewDefaults(t *testing.T) {
	store := workspace.NewStore(t.TempDir())
	// a v1.0.0 settings.json: no flashTaskbarOnAttention key
	if err := store.SaveSettingsJSON(map[string]any{
		"exitPillMode":         "persistent",
		"autoStackTimeoutMs":   2000,
		"instantStackKeywords": []string{"claude"},
		"windowBackdrop":       "mica",
		"theme":                "dark",
	}); err != nil {
		t.Fatal(err)
	}
	s, ok := restoreSettings(store)
	if !ok {
		t.Fatal("settings.json not loaded")
	}
	if !s.FlashTaskbarOnAttention {
		t.Fatal("flashTaskbarOnAttention missing from an old settings.json must default to on")
	}
	if !s.AttentionSound {
		t.Fatal("attentionSound missing from an old settings.json must default to on (DEV-012)")
	}
	if s.AttentionTone != DefaultAttentionTone {
		t.Fatalf("attentionTone missing from an old settings.json must default to %q, got %q", DefaultAttentionTone, s.AttentionTone)
	}
	for tone, want := range map[string]string{"doorbell": "doorbell", "church-bell": DefaultAttentionTone} {
		if err := store.SaveSettingsJSON(map[string]any{"attentionTone": tone}); err != nil {
			t.Fatal(err)
		}
		if s, _ := restoreSettings(store); s.AttentionTone != want {
			t.Fatalf("attentionTone %q must load as %q, got %q", tone, want, s.AttentionTone)
		}
	}
	if s.AutoStackTimeoutMs != 2000 || s.WindowBackdrop != "mica" || s.Theme != "dark" || len(s.InstantStackKeywords) != 1 {
		t.Fatalf("existing values must survive, got %+v", s)
	}

	// an explicit false is kept
	if err := store.SaveSettingsJSON(map[string]any{"flashTaskbarOnAttention": false, "attentionSound": false}); err != nil {
		t.Fatal(err)
	}
	if s, _ := restoreSettings(store); s.FlashTaskbarOnAttention || s.AttentionSound {
		t.Fatal("explicit false must be preserved")
	}
}

func TestBlockedDebounce(t *testing.T) {
	mgr, mp, clk := newAttentionTestPill(t)
	// a blocked report that is superseded within the debounce never blinks
	mgr.handleChunk(mp, []byte("\x1b]7501;state=blocked:kind=permission\x07"))
	clk.advance(blockedDebounce / 2)
	mgr.handleChunk(mp, []byte("\x1b]7501;state=working\x07"))
	clk.advance(blockedDebounce)
	if u, _, _ := urgencyOf(mp); u != dsa.PriorityRunning {
		t.Fatalf("short blocked blip must not raise attention, got %v", u)
	}
	// auth waits longer: still quiet at 400 ms, raised at 3 s
	mgr.handleChunk(mp, []byte("\x1b]7501;state=blocked:kind=auth:app=antigravity\x07"))
	clk.advance(blockedDebounce)
	if u, _, _ := urgencyOf(mp); u != dsa.PriorityRunning {
		t.Fatalf("auth must not raise before %v, got %v", authBlockedDebounce, u)
	}
	clk.advance(authBlockedDebounce)
	if u, reason, _ := urgencyOf(mp); u != dsa.PriorityAwaitingDecision || reason != "Antigravity needs sign-in" {
		t.Fatalf("a lasting auth prompt must raise attention, got %v %q", u, reason)
	}
}

func TestBlockedBeforeStackingIsAppliedOnPromotion(t *testing.T) {
	mgr, mp, clk := newAttentionTestPill(t)
	mp.mu.Lock()
	mp.stacked = false // still in the main pane
	mp.mu.Unlock()
	mgr.handleChunk(mp, []byte("\x1b]7501;state=blocked:kind=question:app=claude-code\x07"))
	clk.advance(blockedDebounce)
	if u, _, _ := urgencyOf(mp); u != dsa.PriorityRunning {
		t.Fatalf("an unstacked pill must not blink, got %v", u)
	}
	mgr.promoteToStack(mp, "", 0, false)
	if u, reason, _ := urgencyOf(mp); u != dsa.PriorityAwaitingDecision || reason != "Claude Code has a question" {
		t.Fatalf("a pill promoted while blocked must blink at once, got %v %q", u, reason)
	}
}

func TestBellRightAfterInputIsIgnored(t *testing.T) {
	mgr, mp, clk := newAttentionTestPill(t)
	mp.command, mp.label = "git log", "git log"
	_ = mgr.SendInput(mp.id, "j")
	clk.advance(100 * time.Millisecond)
	mgr.handleChunk(mp, []byte("\x07"))
	if u, _, _ := urgencyOf(mp); u != dsa.PriorityRunning {
		t.Fatalf("a bell reacting to a keystroke must be ignored, got %v", u)
	}
	clk.advance(2 * bellAfterInputGrace)
	mgr.handleChunk(mp, []byte("\x07"))
	if u, _, _ := urgencyOf(mp); u != dsa.PriorityAwaitingDecision {
		t.Fatalf("a bell long after input must still raise attention, got %v", u)
	}
	// explicit notifications always count, even right after input
	_ = mgr.SendInput(mp.id, "q") // clears
	mgr.handleChunk(mp, []byte("\x1b]9;Tests finished\x07"))
	if u, _, _ := urgencyOf(mp); u != dsa.PriorityAwaitingDecision {
		t.Fatalf("OSC 9 right after input must raise attention, got %v", u)
	}
}

// FR-19 (v1.1.0 user tests): two busy pills must not trade the front several times a second.
func TestActivityPromotionKeepsTheFrontSticky(t *testing.T) {
	mgr, _, clk := newAttentionTestPill(t)
	mk := func(id string) *managedProc {
		mp := &managedProc{id: id, command: id, label: id, ring: dsa.NewRingBuffer(16), stacked: true}
		mgr.mu.Lock()
		mgr.procs[id] = mp
		mgr.mu.Unlock()
		if err := mgr.ProcessStack.Push(dsa.ProcessInfo{ID: id, Label: id}); err != nil {
			t.Fatal(err)
		}
		return mp
	}
	a, b := mk("proc-a"), mk("proc-b")
	if mgr.ProcessStack.HeadID() != "proc-a" {
		t.Fatalf("setup: expected proc-a in front, got %s", mgr.ProcessStack.HeadID())
	}
	at := func(d time.Duration, mp *managedProc, wantFront string) {
		t.Helper()
		clk.advance(d - clk.now)
		mgr.promoteOnActivity(mp)
		if got := mgr.ProcessStack.HeadID(); got != wantFront {
			t.Fatalf("t=%v after %s output: front = %s, want %s", d, mp.id, got, wantFront)
		}
	}
	at(0, b, "proc-b")                      // first activity promotes at once
	at(500*time.Millisecond, a, "proc-b")   // within the minimum hold
	at(3400*time.Millisecond, b, "proc-b")  // the front keeps talking...
	at(3500*time.Millisecond, a, "proc-b")  // ...so it keeps the front after the hold
	at(11900*time.Millisecond, b, "proc-b") //
	at(12*time.Second, a, "proc-a")         // but not forever
	at(12100*time.Millisecond, b, "proc-a") // new hold
	at(17*time.Second, b, "proc-b")         // the front went quiet: the busy pill takes over
}

// v1.1.0 user tests (D2): typing an answer and pressing Enter rang the bell again.
func TestAnsweringAPromptDoesNotRaiseItAgain(t *testing.T) {
	mgr, mp, _ := newAttentionTestPill(t)
	mgr.handleChunk(mp, []byte("Preparing the release...\r\nDeploy to production? [y/N]: "))
	if u, _, _ := urgencyOf(mp); u != dsa.PriorityAwaitingDecision {
		t.Fatalf("setup: the prompt must raise attention, got %v", u)
	}
	_ = mgr.SendInput(mp.id, "y")
	mgr.handleChunk(mp, []byte("y")) // the echo
	_ = mgr.SendInput(mp.id, "\r")
	mgr.handleChunk(mp, []byte("\r\nYou answered: y\r\ndeploying... 1\r\n"))
	if u, reason, _ := urgencyOf(mp); u != dsa.PriorityRunning {
		t.Fatalf("an answered prompt must not raise attention again, got %v %q", u, reason)
	}
	mgr.handleChunk(mp, []byte("Roll back? [y/N]: "))
	if u, _, _ := urgencyOf(mp); u != dsa.PriorityAwaitingDecision {
		t.Fatalf("a new prompt must still raise attention, got %v", u)
	}
}
