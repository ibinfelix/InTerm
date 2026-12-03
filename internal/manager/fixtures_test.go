package manager

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"interm/internal/dsa"
)

// fakeClock is a virtual scheduler for Manager.after: timers fire only when the test advances time, in
// due order, so recorded sessions replay deterministically with their real inter-chunk gaps.
type fakeClock struct {
	mu     sync.Mutex
	now    time.Duration
	timers []*fakeTimer
}

type fakeTimer struct {
	at    time.Duration
	f     func()
	clock *fakeClock
	done  bool // fired or stopped
}

func (c *fakeClock) after(d time.Duration, f func()) stoppable {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := &fakeTimer{at: c.now + d, f: f, clock: c}
	c.timers = append(c.timers, t)
	return t
}

func (t *fakeTimer) Stop() bool {
	t.clock.mu.Lock()
	defer t.clock.mu.Unlock()
	was := !t.done
	t.done = true
	return was
}

// advanceTo runs every timer due at or before target (including timers scheduled by those callbacks).
func (c *fakeClock) advanceTo(target time.Duration) {
	for {
		c.mu.Lock()
		sort.SliceStable(c.timers, func(i, j int) bool { return c.timers[i].at < c.timers[j].at })
		var next *fakeTimer
		for _, t := range c.timers {
			if !t.done && t.at <= target {
				next = t
				break
			}
		}
		if next == nil {
			if target > c.now {
				c.now = target
			}
			c.mu.Unlock()
			return
		}
		next.done = true
		if next.at > c.now {
			c.now = next.at
		}
		c.mu.Unlock()
		next.f()
	}
}

// nowTime is the virtual wall clock for Manager.now.
func (c *fakeClock) nowTime() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Unix(0, 0).Add(c.now)
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	target := c.now + d
	c.mu.Unlock()
	c.advanceTo(target)
}

type captureLine struct {
	T   int64  `json:"t"`
	D   string `json:"d"`
	In  string `json:"in"`
	Key int    `json:"key"`
}

// attnChange is one observed change of a pill's attention state during a replay.
type attnChange struct {
	At      time.Duration
	Urgency dsa.AttentionPriority
	Reason  string
}

// replayFixture feeds a recorded session (internal/manager/testdata/agents, S10) through handleChunk on
// virtual time, as a stacked pill, and returns every attention change plus the number of taskbar flashes.
func replayFixture(t *testing.T, name, label string) ([]attnChange, int) {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", "agents", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	mgr, mp, clk := newAttentionTestPill(t)
	mp.command, mp.label = label, label
	flashes := 0
	mgr.SetAttentionFunc(func(flash bool) {
		if flash {
			flashes++
		}
	})

	var changes []attnChange
	lastU, lastR := dsa.PriorityRunning, ""
	observe := func() {
		u, r, _ := urgencyOf(mp)
		if u != lastU || r != lastR {
			clk.mu.Lock()
			now := clk.now
			clk.mu.Unlock()
			changes = append(changes, attnChange{At: now, Urgency: u, Reason: r})
			lastU, lastR = u, r
		}
	}

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var rec captureLine
		if err := json.Unmarshal(sc.Bytes(), &rec); err != nil {
			t.Fatalf("%s: bad record: %v", name, err)
		}
		clk.advanceTo(time.Duration(rec.T) * time.Millisecond)
		observe()
		if rec.Key > 0 { // user input happened here (content is never recorded)
			_ = mgr.SendInput(mp.id, strings.Repeat("x", rec.Key))
			observe()
		}
		if rec.D != "" { // "in" (InTerm's own replies) and "resize" records are not pill output
			mgr.handleChunk(mp, []byte(rec.D))
			observe()
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	clk.advance(5 * time.Second) // let idle/debounce timers after the last chunk run
	observe()
	return changes, flashes
}

// TestAgentFixturesRaiseAttentionOnlyWhileBlocked replays real Claude Code / Antigravity sessions recorded
// on the bundled ConPTY (S10 exit gate, DEV-008): each blocked question blinks exactly once, then clears.
func TestAgentFixturesRaiseAttentionOnlyWhileBlocked(t *testing.T) {
	cases := []struct {
		fixture, label string
		reasons        []string // expected reason prefix of each AWAITING_DECISION period, in order
	}{
		{"claude-session-question.jsonl", "claude",
			[]string{"Claude Code has a question: answer: If InTerm's ProcessStack pills could talk"}},
		{"claude-question.jsonl", "claude",
			[]string{"Claude Code has a question: answer: If InTerm's ConPTY sessions were ducks"}},
		// Antigravity 1.5 reports "blocked kind=auth" for ~0.4 s at startup: the debounce must swallow it.
		{"agy-question-auth-blip.jsonl", "agy",
			[]string{"Antigravity has a question: Which absurd coworkers"}},
	}
	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			changes, flashes := replayFixture(t, tc.fixture, tc.label)
			var periods []attnChange
			for i, c := range changes {
				if c.Urgency == dsa.PriorityAwaitingDecision && (i == 0 || changes[i-1].Urgency != dsa.PriorityAwaitingDecision) {
					periods = append(periods, c)
				}
			}
			if len(periods) != len(tc.reasons) {
				t.Fatalf("expected %d attention period(s), got %d: %+v", len(tc.reasons), len(periods), changes)
			}
			for i, p := range periods {
				if !strings.HasPrefix(p.Reason, tc.reasons[i]) {
					t.Errorf("period %d reason %q, want prefix %q", i, p.Reason, tc.reasons[i])
				}
			}
			if last := changes[len(changes)-1]; last.Urgency != dsa.PriorityRunning {
				t.Fatalf("attention must clear when the agent moves on, ended with %+v", last)
			}
			if flashes != len(tc.reasons) {
				t.Fatalf("expected %d taskbar flash(es), got %d", len(tc.reasons), flashes)
			}
		})
	}
}

// TestLogFixturesNeverRaiseAttention: ordinary dev-server, build/test, git and REPL output recorded in
// InTerm must not trigger FR-6 attention (no false positives), including idle-timer heuristic scans.
func TestLogFixturesNeverRaiseAttention(t *testing.T) {
	cases := []struct{ fixture, label string }{
		{"log-npm-run-dev-vite.jsonl", "npm run dev"},
		{"log-go-test-pass.jsonl", "go test ./internal/..."},
		{"log-go-test-setup-failed.jsonl", "go test ./internal/..."},
		{"log-dir.jsonl", "dir"},
		{"log-git-pull.jsonl", "git pull origin main"},
		{"log-git-log-pager.jsonl", "git log"},
		{"log-node-repl.jsonl", "node"},
	}
	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			changes, flashes := replayFixture(t, tc.fixture, tc.label)
			if len(changes) != 0 || flashes != 0 {
				t.Fatalf("false positive: %+v (flashes %d)", changes, flashes)
			}
		})
	}
}
