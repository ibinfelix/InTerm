package manager

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"interm/internal/dsa"
	"interm/internal/pty"
	"interm/internal/workspace"
)

// FR-22 Agent Control Interface: the Manager side of internal/control (S12). The control server owns the
// pipe, caller identity and permission checks; these methods only expose pills and launch agent-owned ones.

// Discovery environment variables (FR-22) given to every ConPTY InTerm spawns.
const (
	EnvInterm          = "INTERM"
	EnvInterPipe       = "INTERM_PIPE"
	EnvInterProcessID  = "INTERM_PROCESS_ID"
	intermctlExeName   = "intermctl.exe"
	controlOutputLimit = 2000
)

// SetControlServer records the control pipe address for pill environments and the server's live counters
// for the DSA Inspector. Call before the first command runs.
func (m *Manager) SetControlServer(pipe string, stats func() dsa.ControlStats) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.controlPipe = pipe
	m.controlStatF = stats
}

func (m *Manager) controlStats() dsa.ControlStats {
	m.mu.RLock()
	fn := m.controlStatF
	m.mu.RUnlock()
	if fn == nil {
		return dsa.ControlStats{}
	}
	return fn()
}

// pillEnvFor builds a spawned ConPTY's environment: InTerm's own environment with any inherited INTERM_*
// discovery values replaced by this instance's (InTerm may itself run inside another InTerm's pill), the
// directory of intermctl.exe on PATH, and the agent status opt-ins (DEV-008).
func (m *Manager) pillEnvFor(procID string) []string {
	m.mu.RLock()
	pipe := m.controlPipe
	m.mu.RUnlock()
	return pillEnvWith(os.Environ(), pipe, procID, intermctlDir())
}

func pillEnvWith(base []string, pipe, procID, toolDir string) []string {
	drop := []string{EnvInterm + "=", EnvInterPipe + "=", EnvInterProcessID + "="}
	env := make([]string, 0, len(base)+3)
	for _, kv := range base {
		skip := false
		for _, prefix := range drop {
			if len(kv) >= len(prefix) && strings.EqualFold(kv[:len(prefix)], prefix) {
				skip = true
				break
			}
		}
		if skip {
			continue
		}
		if toolDir != "" && len(kv) >= 5 && strings.EqualFold(kv[:5], "PATH=") {
			kv = kv[:5] + toolDir + string(os.PathListSeparator) + kv[5:]
		}
		env = append(env, kv)
	}
	env = append(env, EnvInterm+"=1")
	if pipe != "" {
		env = append(env, EnvInterPipe+"="+pipe)
	}
	if procID != "" {
		env = append(env, EnvInterProcessID+"="+procID)
	}
	return pillEnv(env)
}

// intermctlDir is the directory holding intermctl.exe next to the running InTerm executable, or "".
func intermctlDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	dir := filepath.Dir(exe)
	if _, err := os.Stat(filepath.Join(dir, intermctlExeName)); err != nil {
		return ""
	}
	return dir
}

// PillForPID identifies which live pill (or foreground command) the process pid runs in. First by FR-9
// Job Object membership; then, because PowerShell 7 starts native commands outside the pill's job, by
// process ancestry back to the pill's root process, with every parent link checked by creation time
// (DEV-010). Environment variables are never trusted for this.
func (m *Manager) PillForPID(pid int) (string, bool) {
	type live struct {
		id   string
		sess *pty.Session
	}
	m.mu.RLock()
	procs := make([]live, 0, len(m.procs))
	for _, mp := range m.procs {
		mp.mu.Lock()
		if mp.session != nil && !mp.exited {
			procs = append(procs, live{mp.id, mp.session})
		}
		mp.mu.Unlock()
	}
	m.mu.RUnlock()
	for _, p := range procs {
		if p.sess.ContainsPID(pid) {
			return p.id, true
		}
	}
	for _, ref := range pty.ProcessAncestry(pid, 32) {
		for _, p := range procs {
			if p.sess.IsRoot(ref) {
				return p.id, true
			}
		}
	}
	return "", false
}

// ListPills returns every Top Bar pill in stack order (FR-22 list).
func (m *Manager) ListPills() []dsa.ProcessInfo { return m.ProcessStack.List() }

// PillStatus returns one pill (FR-22 status).
func (m *Manager) PillStatus(id string) (dsa.ProcessInfo, bool) { return m.ProcessStack.Get(id) }

// PillQuery filters ListPills for FR-22 search. Empty fields match everything.
type PillQuery struct {
	Query  string `json:"query"`  // case-insensitive substring of command, label, cwd or workspace tag
	Status string `json:"status"` // RUNNING | EXITED | CRASHED
	Port   int    `json:"port"`   // listening port, resolved through CollisionGuard
	Cwd    string `json:"cwd"`    // the pill's working directory (exact, case-insensitive) or a parent of it
}

// SearchPills finds existing pills, e.g. "is the dotnet API already running?" (FR-22 search). It walks the
// ProcessStack and resolves ports through CollisionGuard.
func (m *Manager) SearchPills(q PillQuery) []dsa.ProcessInfo {
	portOwner := ""
	if q.Port > 0 {
		match, ok := m.CollisionGuard.CheckPort(q.Port, "")
		if !ok {
			return []dsa.ProcessInfo{}
		}
		portOwner = match.ExistingProcessID
	}
	needle := strings.ToLower(strings.TrimSpace(q.Query))
	cwd := strings.ToLower(filepath.Clean(strings.TrimSpace(q.Cwd)))
	out := []dsa.ProcessInfo{}
	for _, p := range m.ProcessStack.List() {
		if portOwner != "" && p.ID != portOwner {
			continue
		}
		if q.Status != "" && !strings.EqualFold(string(p.Status), q.Status) {
			continue
		}
		if q.Cwd != "" {
			pc := strings.ToLower(filepath.Clean(p.Cwd))
			if pc != cwd && !strings.HasPrefix(pc, strings.TrimSuffix(cwd, `\`)+`\`) {
				continue
			}
		}
		if needle != "" {
			hay := strings.ToLower(p.Command + "\n" + p.Label + "\n" + p.Cwd + "\n" + p.WorkspaceTag)
			if !strings.Contains(hay, needle) {
				continue
			}
		}
		out = append(out, p)
	}
	return out
}

// PillOutput is the ANSI-stripped RingBuffer tail of a Top Bar pill (FR-22 output).
func (m *Manager) PillOutput(id string, lines int) (string, bool) {
	if _, ok := m.ProcessStack.Get(id); !ok {
		return "", false
	}
	if lines <= 0 {
		lines = 50
	}
	if lines > controlOutputLimit {
		lines = controlOutputLimit
	}
	return m.GetLastOutput(id, lines), true
}

// PillOutputMatches reports whether the pill's recent output matches re (FR-22 wait until=pattern).
func (m *Manager) PillOutputMatches(id string, re *regexp.Regexp) bool {
	out, ok := m.PillOutput(id, 500)
	return ok && re.MatchString(out)
}

// RunForAgent starts a pill owned by the calling pill (FR-22 run). It always stacks, never takes over the
// screen (FR-21), and returns a CollisionGuard conflict as Collision instead of showing the user a toast.
func (m *Manager) RunForAgent(owner, command, cwd, label string) ExecuteResult {
	m.mu.RLock()
	base := m.cwd
	m.mu.RUnlock()
	if mp := m.proc(owner); mp != nil {
		base = mp.cwd // relative paths and the default cwd follow the agent's own pill
	}
	switch {
	case cwd == "":
		cwd = base
	case !filepath.IsAbs(cwd):
		cwd = filepath.Join(base, cwd)
	}
	if info, err := os.Stat(cwd); err != nil || !info.IsDir() {
		return ExecuteResult{Started: false, Error: "cwd is not a directory: " + cwd}
	}
	m.mu.RLock()
	sameAsMain := strings.EqualFold(filepath.Clean(cwd), filepath.Clean(m.cwd))
	m.mu.RUnlock()
	if sameAsMain {
		cwd = "" // keep the main workspace tag instead of tagging by folder name
	}
	return m.executeCommandInternal(command, true, strings.TrimSpace(label), cwd, false, originAgent, owner)
}

func (m *Manager) proc(id string) *managedProc {
	if id == "" {
		return nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.procs[id]
}

// UseIsolatedStores points settings, bookmarks and history at dir and resets settings to the defaults.
// For tests in other packages (guardrail 3: never touch %APPDATA%\InTerm).
func (m *Manager) UseIsolatedStores(dir string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.wsStore = workspace.NewStore(dir)
	m.historyStore = NewHistoryStore(filepath.Join(dir, "history.json"))
	m.settings = DefaultSettings()
}

// ErrNotAPill means the caller runs in a foreground command, not in a Top Bar pill.
var ErrNotAPill = errors.New("the calling process is not running in a Top Bar pill")

// hookAttnSource marks AWAITING_DECISION raised through FR-22 `attention` (e.g. a Claude Code Notification
// hook). Like other non-status attention it clears on any input to the pill.
const hookAttnSource = "hook"

// SetPillAttention marks or clears AWAITING_DECISION on the caller's own pill (FR-22 attention, FR-6 /
// BL-005 enhancement, S13). Clearing only affects attention the hook raised.
func (m *Manager) SetPillAttention(id string, on bool, reason string) error {
	mp := m.proc(id)
	if mp == nil {
		return ErrNotAPill
	}
	mp.mu.Lock()
	ok := mp.stacked && !mp.exited && !mp.dismissed
	old, source, label := mp.urgency, mp.attnSource, mp.label
	mp.mu.Unlock()
	if !ok {
		return ErrNotAPill
	}
	if on {
		if old < dsa.PriorityAwaitingDecision {
			return nil // already showing something more urgent (a port conflict)
		}
		reason = strings.TrimSpace(reason)
		if reason == "" {
			reason = label + " is waiting for you"
		}
		m.setAttnSource(mp, hookAttnSource, false)
		m.publishUrgency(mp, dsa.PriorityAwaitingDecision, reason)
		return nil
	}
	if old == dsa.PriorityAwaitingDecision && source == hookAttnSource {
		m.setAttnSource(mp, "", false)
		m.publishUrgency(mp, dsa.PriorityRunning, "")
	}
	return nil
}

// releaseOwnedPills hands every pill started by ownerID back to the user when the owner exits (FR-22
// ownership lifecycle, S13). The pills keep running.
func (m *Manager) releaseOwnedPills(ownerID string) {
	for _, p := range m.ProcessStack.List() {
		if p.OwnerID != ownerID {
			continue
		}
		_ = m.ProcessStack.Update(p.ID, func(info *dsa.ProcessInfo) { info.OwnerID = "" })
		urgency, reason := dsa.PriorityRunning, ""
		if mp := m.proc(p.ID); mp != nil {
			mp.mu.Lock()
			mp.ownerID = ""
			urgency, reason = mp.urgency, mp.reason
			mp.mu.Unlock()
		}
		info, ok := m.ProcessStack.Get(p.ID)
		if !ok {
			continue
		}
		m.mu.RLock()
		emit := m.emit
		m.mu.RUnlock()
		emit("process:updated", ProcessStatePayload{Process: info, Urgency: urgency.String(), UrgencyReason: reason})
	}
}
