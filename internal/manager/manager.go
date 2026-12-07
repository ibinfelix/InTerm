package manager

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"interm/internal/dsa"
	"interm/internal/pty"
	"interm/internal/version"
	"interm/internal/workspace"
)

type managedProc struct {
	id            string
	command       string
	label         string
	cwd           string
	wsTag         string
	session       *pty.Session
	ring          *dsa.RingBuffer
	rawReplay     strings.Builder
	partial       string
	stacked         bool
	inlineOnly      bool
	interactiveMain bool
	seenStart       bool
	preStartBuf     string
	lastConPTYRow   int
	timerStarted    bool
	timeoutMs       int
	exited        bool
	dismissed     bool
	port          int
	urgency              dsa.AttentionPriority
	reason               string
	lastOutputAt         time.Time
	lastActivityAt       time.Time // last genuine new output line (FR-19 activity promotion)
	suppressPromoteUntil time.Time
	exitCode             int
	exitCh               chan int
	readyCh              chan struct{}
	readyOnce            sync.Once
	timer                *time.Timer
	idleTimer     stoppable
	blockTimer    stoppable    // pending blockedDebounce check (S10)
	blockedReport statusReport // last root OSC 7501 blocked report, for the attention reason
	lastInputAt   time.Time    // last SendInput to this pill (a BEL right after a keystroke is a reaction, not a request)
	answeredLine  uint64       // 1 + the RingBuffer index of the line being typed on at the last input; 0 = none
	openView      string       // FR-21: "maximize" when this pill should open in the main pane once stacked
	ownerID       string       // FR-22: pill that started this one through the control interface ("" = user)
	capture       *captureSink // debug-only raw output recorder (INTERM_CAPTURE_DIR, S10); nil when disabled
	signals       termSignalScanner // OSC 7501 / BEL / OSC 9 / OSC 777 scanner (S10, DEV-008); PTY reader only
	agentStatus   bool              // pill reported OSC 7501 status: its reports are authoritative, heuristics off
	agentState    string            // last root OSC 7501 state (idle/working/blocked/done/error)
	agentApp      string            // app= from the last OSC 7501 report, e.g. "claude-code"
	attnSource    string            // what raised AWAITING_DECISION: "status", "signal" or "pattern"
	attnHold      bool              // attention was raised by the chunk being processed: don't clear it on that same output
	mu            sync.Mutex
}

// Manager orchestrates ConPTY sessions, all six /internal/dsa/ structures,
// auto-stacking timers, instant-stack keywords, and Wails v3 bindings.
type Manager struct {
	mu           sync.RWMutex
	promoteMu    sync.Mutex // FR-19: serializes activity promotions
	frontSince   time.Time  // when the current front pill took the front through activity
	cwd          string
	workspaceTag string
	shell        pty.ShellResolution
	emit         EventEmitter
	quitFn       func()
	backdropFn   func(BackdropMode, ThemeMode)
	attentionFn  func(flash bool) // FR-6 taskbar flash (S10): true = start flashing, false = stop
	controlPipe  string                  // FR-22: named pipe address handed to every spawned ConPTY
	controlStatF func() dsa.ControlStats // FR-22/FR-11: live counters of the control server
	after        func(time.Duration, func()) stoppable // attention timers; replay tests swap in a virtual clock
	now          func() time.Time                      // attention clock (time.Now; virtual in replay tests)
	attnFlashing bool
	pickDirFn    func() (string, error)
	settings     Settings
	historyStore *HistoryStore
	wsStore      *workspace.Store
	detector     *workspace.Detector
	wsInfo       workspace.WorkspaceInfo
	gitStatus    workspace.GitStatus
	wsTasks      []dsa.TaskNode
	defaultTaskLabel string
	wsTaskError  string
	bookmarks    []workspace.Bookmark
	allowExit    atomic.Bool

	activeFg  *managedProc
	procs     map[string]*managedProc
	mainRing  *dsa.RingBuffer
	lastMainOut string
	idSeq     atomic.Uint64
	history   []string
	cols      int
	rows      int

	// Core DSA instances (Milestone 1)
	ProcessStack   *dsa.ProcessStack
	AttentionQueue *dsa.AttentionQueue
	CommandTrie    *dsa.CommandTrie
	CollisionGuard *dsa.CollisionGuard
	TaskDAG        *dsa.TaskDAG
}

// NewManager initializes the Manager with all six /internal/dsa/ modules and PowerShell resolution (FR-1).
func NewManager(initialCwd string, emit EventEmitter) (*Manager, error) {
	shell, err := pty.ResolvePowerShell()
	if err != nil {
		return nil, err
	}

	cwd := strings.TrimSpace(initialCwd)
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	if abs, err := filepath.Abs(cwd); err == nil {
		cwd = abs
	}

	if emit == nil {
		emit = func(string, any) {}
	}

	mgr := &Manager{
		cwd:            cwd,
		workspaceTag:   filepath.Base(cwd),
		shell:          shell,
		emit:           emit,
		settings:       DefaultSettings(),
		after:          realAfter,
		now:            time.Now,
		historyStore:   NewHistoryStore(""),
		wsStore:        workspace.NewStore(""),
		detector:       workspace.NewDetector(),
		procs:          make(map[string]*managedProc),
		mainRing:       dsa.NewRingBuffer(dsa.DefaultRingBufferCapacity),
		cols:           120,
		rows:           30,
		ProcessStack:   dsa.NewProcessStack(),
		AttentionQueue: dsa.NewAttentionQueue(),
		CommandTrie:    dsa.NewCommandTrie(),
		CollisionGuard: dsa.NewCollisionGuard(),
		TaskDAG:        dsa.NewTaskDAG(),
	}

	// Restore persisted settings.json (FR-17)
	if saved, ok := restoreSettings(mgr.wsStore); ok {
		mgr.settings = saved
	}

	// Restore persisted workspaces.json bookmarks (FR-16)
	if bms, err := mgr.wsStore.LoadBookmarks(); err == nil {
		mgr.bookmarks = bms
	}

	// Restore persisted history into CommandTrie (FR-8)
	if entries, err := mgr.historyStore.Load(); err == nil {
		// Load oldest -> newest into history nav slice
		for i := len(entries) - 1; i >= 0; i-- {
			mgr.CommandTrie.LoadEntry(entries[i])
			mgr.history = append(mgr.history, entries[i].Command)
		}
	}

	// Initial workspace & tasks detection (FR-12, FR-13, FR-14)
	mgr.RefreshWorkspace()

	return mgr, nil
}

// SetEmitter attaches or replaces the Wails event emitter.
func (m *Manager) SetEmitter(emit EventEmitter) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if emit != nil {
		m.emit = emit
	}
}

// SetQuitFunc registers the Wails application quit callback for FR-10 Safe Exit.
func (m *Manager) SetQuitFunc(fn func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.quitFn = fn
}

// stoppable is a pending timer (*time.Timer satisfies it).
type stoppable interface{ Stop() bool }

func realAfter(d time.Duration, f func()) stoppable { return time.AfterFunc(d, f) }

// SetAttentionFunc registers the FR-6 taskbar flash hook: called with true when a pill starts awaiting a
// decision (and flashTaskbarOnAttention is on), and with false once no pill is waiting any more.
func (m *Manager) SetAttentionFunc(fn func(flash bool)) {
	m.mu.Lock()
	m.attentionFn = fn
	m.mu.Unlock()
}

// syncTaskbarAttention starts the taskbar flash when a pill newly awaits a decision, and stops it when
// none is waiting (or the setting was turned off).
func (m *Manager) syncTaskbarAttention(newlyWaiting bool) {
	m.mu.RLock()
	procs := make([]*managedProc, 0, len(m.procs))
	for _, mp := range m.procs {
		procs = append(procs, mp)
	}
	m.mu.RUnlock()

	waiting := false
	for _, mp := range procs {
		mp.mu.Lock()
		w := mp.urgency == dsa.PriorityAwaitingDecision && mp.stacked && !mp.exited && !mp.dismissed
		mp.mu.Unlock()
		if w {
			waiting = true
			break
		}
	}

	m.mu.Lock()
	fn := m.attentionFn
	enabled := m.settings.FlashTaskbarOnAttention
	call, flash := false, false
	switch {
	case waiting && enabled && newlyWaiting:
		call, flash = true, true
		m.attnFlashing = true
	case m.attnFlashing && (!waiting || !enabled):
		call, flash = true, false
		m.attnFlashing = false
	}
	m.mu.Unlock()
	if call && fn != nil {
		fn(flash)
	}
}

// SetBackdropFunc registers the live Windows backdrop & Light/Dark material switcher for FR-17 / S4.
func (m *Manager) SetBackdropFunc(fn func(BackdropMode, ThemeMode)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.backdropFn = fn
}

// SetPickDirFunc registers the native Windows directory picker callback for FR-16.
func (m *Manager) SetPickDirFunc(fn func() (string, error)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pickDirFn = fn
}

// AllowExit returns true if safe exit has already been confirmed by the user.
func (m *Manager) AllowExit() bool {
	return m.allowExit.Load()
}

// GetInitState returns initial shell, cwd, processes, history, and settings.
func (m *Manager) GetInitState() InitState {
	m.mu.RLock()
	defer m.mu.RUnlock()

	hist := make([]string, len(m.history))
	copy(hist, m.history)

	return InitState{
		Cwd:       m.cwd,
		Shell:     m.shell,
		Processes: m.listProcessPayloadsLocked(),
		History:   hist,
		Settings:  m.settings,
		Version:   version.String(),
		Workspace: WorkspaceState{
			Info:             m.wsInfo,
			Git:              m.gitStatus,
			Tasks:            append([]dsa.TaskNode(nil), m.wsTasks...),
			DefaultTaskLabel: m.defaultTaskLabel,
			TaskError:        m.wsTaskError,
			Bookmarks:        append([]workspace.Bookmark(nil), m.bookmarks...),
		},
	}
}

// GetSettings returns the active settings.
func (m *Manager) GetSettings() Settings {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.settings
}

// UpdateSettings updates and persists runtime settings to settings.json (FR-17).
func (m *Manager) UpdateSettings(next Settings) Settings {
	m.mu.Lock()
	if next.AutoStackTimeoutMs <= 0 {
		next.AutoStackTimeoutMs = 1500
	}
	if next.ExitPillMode != ExitPillAutoDismissClean {
		next.ExitPillMode = ExitPillPersistent
	}
	if next.WindowBackdrop == "" {
		next.WindowBackdrop = BackdropAcrylic
	}
	if next.Theme != ThemeLight && next.Theme != ThemeDark {
		next.Theme = ThemeLight
	}
	if next.NewPillView != NewPillMinimized {
		next.NewPillView = NewPillMaximize
	}
	next.AttentionTone = normalizeAttentionTone(next.AttentionTone)
	// DEV-011: one-way, so a stale copy of the settings can never bring the first-launch prompt back
	next.AgentSetupPrompted = next.AgentSetupPrompted || m.settings.AgentSetupPrompted
	m.settings = next
	emit := m.emit
	backdropFn := m.backdropFn
	wsStore := m.wsStore
	m.mu.Unlock()

	if wsStore != nil {
		_ = wsStore.SaveSettingsJSON(next)
	}
	if backdropFn != nil {
		backdropFn(next.WindowBackdrop, next.Theme)
	}
	emit("settings:updated", next)
	m.syncTaskbarAttention(false)
	return next
}

// MatchesInstantStackKeyword checks whether command starts with any configured FR-3 instant-stack prefix.
func (m *Manager) MatchesInstantStackKeyword(command string) bool {
	m.mu.RLock()
	keywords := m.settings.InstantStackKeywords
	m.mu.RUnlock()

	lowerCmd := strings.ToLower(strings.TrimSpace(command))
	if lowerCmd == "" {
		return false
	}
	for _, kw := range keywords {
		normKW := strings.ToLower(strings.TrimSpace(kw))
		if normKW == "" {
			continue
		}
		if lowerCmd == normKW || strings.HasPrefix(lowerCmd, normKW+" ") || strings.HasPrefix(lowerCmd, normKW+"\t") {
			return true
		}
	}
	return false
}

// ExecuteCommand handles commands submitted from the Blended Pinned Command Dock (FR-2, FR-3, FR-7, FR-11).
func (m *Manager) ExecuteCommand(command string, forceStack bool) ExecuteResult {
	return m.executeCommandInternal(command, forceStack, "", "", false, originUser, "")
}

// ExecuteCommandBypassCollision executes a command after user explicitly picks [Run Anyway] (FR-7).
func (m *Manager) ExecuteCommandBypassCollision(command string, forceStack bool) ExecuteResult {
	m.CollisionGuard.RecordBypass()
	return m.executeCommandInternal(command, forceStack, "", "", true, originUser, "")
}

// pillOrigin is why a pill is being created; it decides the FR-21 open view.
type pillOrigin int

const (
	originUser      pillOrigin = iota // typed in the dock (Enter / Ctrl+Enter), Run Anyway, single task launch
	originTaskFirst                   // the first pill of a TaskDAG launch
	originTaskChild                   // the second and later pills of the same TaskDAG launch
	originRestart                     // a restart replaces an existing pill (the frontend restores its view)
	originAgent                       // started by an AI agent through FR-22 (S12+): never takes over the screen
)

// taskBatch hands out originTaskFirst once per TaskDAG launch, then originTaskChild.
type taskBatch struct{ claimed atomic.Bool }

func (b *taskBatch) next() pillOrigin {
	if b != nil && b.claimed.CompareAndSwap(false, true) {
		return originTaskFirst
	}
	return originTaskChild
}

// openViewFor applies FR-21: maximize every user-created pill in "maximize" mode; in "minimized" mode only
// Instant-Stack Keyword commands. Restarts, later pills of a task batch and agent pills never auto-maximize.
func openViewFor(origin pillOrigin, view NewPillView, keyword bool) string {
	switch origin {
	case originUser, originTaskFirst:
		if view != NewPillMinimized || keyword {
			return OpenViewMaximize
		}
	}
	return ""
}

// SearchCommands queries CommandTrie (exact prefix -> fuzzy fallback) for FR-2 & FR-8.
func (m *Manager) SearchCommands(query string, limit int) dsa.SearchResult {
	return m.CommandTrie.Search(query, limit)
}

// GetHighestPriorityProcessID peeks the top urgency item from AttentionQueue for Alt+D (FR-6).
func (m *Manager) GetHighestPriorityProcessID() string {
	if item, ok := m.AttentionQueue.Peek(); ok {
		return item.ProcessID
	}
	return ""
}

func (m *Manager) executeCommandInternal(command string, forceStack bool, customLabel string, customCwd string, bypassCollision bool, origin pillOrigin, owner string) ExecuteResult {
	trimmed := strings.TrimSpace(command)
	if trimmed == "" {
		return ExecuteResult{Started: false}
	}

	// FR-11 :stats alias toggles Live DSA Inspector modal
	if origin != originAgent && strings.EqualFold(trimmed, ":stats") {
		m.mu.RLock()
		emit := m.emit
		m.mu.RUnlock()
		emit("ui:toggle_stats", map[string]bool{"toggle": true})
		return ExecuteResult{Started: true}
	}

	// FR-13 `task <label>` VS Code task runner via TaskDAG
	if origin != originAgent && customLabel == "" && len(trimmed) > 5 && strings.EqualFold(trimmed[:5], "task ") {
		taskLabel := strings.TrimSpace(trimmed[5:])
		if taskLabel != "" {
			m.recordHistory(trimmed)
			return m.RunVSCodeTask(taskLabel, forceStack)
		}
	}

	m.mu.Lock()
	cwd := m.cwd
	if customCwd != "" {
		cwd = customCwd
	}
	wsTag := m.workspaceTag
	if customCwd != "" {
		wsTag = filepath.Base(cwd)
	}
	shellPath := m.shell.Path
	cols, rows := m.cols, m.rows
	timeoutMs := m.settings.AutoStackTimeoutMs
	newPillView := m.settings.NewPillView
	emit := m.emit
	m.mu.Unlock()

	// Built-in directory change (only for foreground prompt commands)
	if !forceStack && customCwd == "" {
		if nextDir, isCD := m.tryResolveCD(trimmed, cwd); isCD {
			m.recordHistory(trimmed)
			emit("pty:output", OutputPayload{
				TargetID: "main",
				Data:     fmt.Sprintf("\r\n\x1b[38;5;81m❯\x1b[0m \x1b[1m%s\x1b[0m\r\n", trimmed),
			})
			if err := m.ChangeDirectory(nextDir); err != nil {
				emit("pty:output", OutputPayload{
					TargetID: "main",
					Data:     fmt.Sprintf("\x1b[31mcd: %s\x1b[0m\r\n", err.Error()),
				})
				return ExecuteResult{Started: false, Error: err.Error()}
			}
			emit("pty:command_done", CommandDonePayload{Command: trimmed, ExitCode: 0, Duration: 0})
			return ExecuteResult{Started: true}
		}

		lower := strings.ToLower(trimmed)
		if lower == "clear" || lower == "cls" {
			emit("pty:clear", map[string]string{"targetId": "main"})
			emit("pty:command_done", CommandDonePayload{Command: trimmed, ExitCode: 0, Duration: 0})
			return ExecuteResult{Started: true}
		}
	}

	// FR-7 Collision Guardrail pre-spawn check (key named VS Code tasks by label so distinct tasks don't false-collide)
	// An agent's label is only a display name: agent pills key on the command (FR-22, S13).
	guardSig := trimmed
	if customLabel != "" && origin != originAgent {
		guardSig = customLabel
	}
	if !bypassCollision {
		match, conflict := m.CollisionGuard.CheckCommand(cwd, guardSig)
		if !conflict {
			// FR-7: also the port the command asks for, before it fails to bind (S14 user tests, E2)
			match, conflict = m.CollisionGuard.CheckPort(commandPort(trimmed), "")
		}
		if conflict {
			existingLabel := trimmed
			if existing, ok := m.ProcessStack.Get(match.ExistingProcessID); ok {
				existingLabel = existing.Label
			}
			if origin == originAgent { // FR-22: the agent gets the conflict as an error, the user no toast
				return ExecuteResult{Started: false, Collision: &match}
			}
			emit("collision:detected", map[string]any{
				"command":       trimmed,
				"forceStack":    forceStack,
				"match":         match,
				"existingLabel": existingLabel,
			})
			return ExecuteResult{
				Started:   false,
				Collision: &match,
			}
		}
	}

	m.recordHistory(trimmed)

	keyword := m.MatchesInstantStackKeyword(trimmed)
	instantStack := forceStack || keyword
	inlineOnly := !instantStack && isInlineOnlyCommand(trimmed)
	interactiveMain := !instantStack && isInteractiveInlineCommand(trimmed)
	label := customLabel
	if label == "" {
		label = trimmed
	}

	if timeoutMs <= 0 {
		timeoutMs = 1500
	}

	procID := fmt.Sprintf("proc-%d", m.idSeq.Add(1))
	mp := &managedProc{
		id:              procID,
		command:         trimmed,
		label:           label,
		cwd:             cwd,
		wsTag:           wsTag,
		ring:            dsa.NewRingBuffer(dsa.DefaultRingBufferCapacity),
		stacked:         instantStack,
		inlineOnly:      inlineOnly,
		interactiveMain: interactiveMain,
		lastConPTYRow:   1,
		timeoutMs:       timeoutMs,
		urgency:         dsa.PriorityRunning,
		exitCh:          make(chan int, 1),
		readyCh:         make(chan struct{}),
		capture:         newCaptureSink(procID, label),
		openView:        openViewFor(origin, newPillView, keyword),
		ownerID:         owner,
	}

	if !instantStack {
		emit("pty:output", OutputPayload{
			TargetID: "main",
			SourceID: procID,
			Data:     fmt.Sprintf("\r\n\x1b[38;5;81m❯\x1b[0m \x1b[1m%s\x1b[0m\r\n", trimmed),
		})
		emit("pty:fg_started", map[string]any{
			"command":     trimmed,
			"interactive": interactiveMain,
		})
	}

	startedAt := time.Now()
	mp.capture.resize(cols, rows)
	sess, err := pty.StartSession(pty.SessionOptions{
		Command:   trimmed,
		Cwd:       cwd,
		Cols:      cols,
		Rows:      rows,
		Env:       m.pillEnvFor(procID), // FR-22 discovery + agent status opt-ins (DEV-008)
		ShellPath: shellPath,
		OnChunk: func(data []byte) {
			m.handleChunk(mp, data)
		},
		OnExit: func(exitCode int, _ error) {
			m.handleExit(mp, exitCode, time.Since(startedAt))
		},
	})
	if err != nil {
		emit("pty:output", OutputPayload{
			TargetID: "main",
			Data:     fmt.Sprintf("\x1b[31mError starting ConPTY: %s\x1b[0m\r\n", err.Error()),
		})
		return ExecuteResult{Started: false, Error: err.Error()}
	}

	mp.mu.Lock()
	mp.session = sess
	mp.mu.Unlock()

	m.mu.Lock()
	m.procs[procID] = mp
	if !instantStack {
		m.activeFg = mp
	}
	m.mu.Unlock()

	if instantStack {
		m.promoteToStack(mp, wsTag, sess.PID(), false)
		return ExecuteResult{Started: true, Stacked: true, ProcessID: procID}
	}

	// Note: For non-inline commands, the FR-3 grace period timer begins once PowerShell
	// emits StartSentinel (in handleChunk), so cold shell startup time (~1s on Windows)
	// never falsely detaches short commands like `dir` or `git branch`.
	return ExecuteResult{Started: true, Stacked: false, ProcessID: procID}
}

func (m *Manager) promoteToStack(mp *managedProc, wsTag string, pid int, fromTimer bool) {
	mp.mu.Lock()
	if mp.exited || (fromTimer && mp.stacked) {
		mp.mu.Unlock()
		return
	}
	mp.stacked = true
	if mp.timer != nil {
		mp.timer.Stop()
		mp.timer = nil
	}
	replay := mp.rawReplay.String()
	openView := mp.openView
	owner := mp.ownerID
	mp.mu.Unlock()

	info := dsa.ProcessInfo{
		ID:           mp.id,
		PID:          pid,
		Command:      mp.command,
		Label:        mp.label,
		Cwd:          mp.cwd,
		WorkspaceTag: wsTag,
		Status:       dsa.ProcessRunning,
		StartedAt:    time.Now(),
		OwnerID:      owner,
	}

	_ = m.ProcessStack.Push(info)
	m.AttentionQueue.PushOrUpdate(dsa.AttentionItem{
		ProcessID: mp.id,
		Label:     mp.label,
		Priority:  dsa.PriorityRunning,
	})
	guardSig := mp.command
	if mp.label != "" && mp.label != mp.command && owner == "" {
		guardSig = mp.label
	}
	m.CollisionGuard.RegisterCommand(mp.id, mp.cwd, guardSig)

	m.mu.Lock()
	if m.activeFg == mp {
		m.activeFg = nil
	}
	emit := m.emit
	m.mu.Unlock()

	if fromTimer {
		// Pill animates directly into Top Process Stack Bar without writing extra lines
		// into the main viewport (preserves main pane scroll position per FS1).
	}

	emit("process:added", ProcessStatePayload{
		Process:          info,
		Urgency:          dsa.PriorityRunning.String(),
		InitialReplay:    replay,
		PromotedFromMain: fromTimer,
		OpenView:         openView,
	})
	m.raiseIfBlocked(mp) // an agent that was already blocked before its pill reached the stack (S10)
}

var (
	// Strips erase-display, alt-screen toggles, ConPTY input/focus init modes, cursor flicker,
	// and OSC window-title updates for non-interactive foreground main-pane output so previous
	// queries remain intact in xterm.js scrollback (S6).
	mainPaneStripRegex = regexp.MustCompile(`\x1b\[[0-3]?J|\x1b\[\?(?:1049|25|9001|1004)[hl]|\x1b\]0;[^\x07\x1b]*(?:\x07|\x1b\\)`)
	mainPaneCUPRegex   = regexp.MustCompile(`\x1b\[(\d*)(?:;(\d*))?[Hf]`)
)

// sanitizeMainPaneChunk converts Windows ConPTY absolute screen positioning and strips display
// erases for non-interactive foreground output so prior commands stay scrollable in main history.
func sanitizeMainPaneChunk(text string, lastRow *int) string {
	s := mainPaneStripRegex.ReplaceAllString(text, "")
	if s == "" {
		return ""
	}
	if *lastRow <= 0 {
		*lastRow = 1
	}

	matches := mainPaneCUPRegex.FindAllStringSubmatchIndex(s, -1)
	if len(matches) == 0 {
		*lastRow += strings.Count(s, "\n")
		return s
	}

	var out strings.Builder
	out.Grow(len(s))
	pos := 0
	for _, m := range matches {
		if m[0] > pos {
			lit := s[pos:m[0]]
			out.WriteString(lit)
			*lastRow += strings.Count(lit, "\n")
		}

		row := 1
		if m[2] >= 0 && m[3] > m[2] {
			if n, err := strconv.Atoi(s[m[2]:m[3]]); err == nil && n > 0 {
				row = n
			}
		}
		col := 1
		if m[4] >= 0 && m[5] > m[4] {
			if n, err := strconv.Atoi(s[m[4]:m[5]]); err == nil && n > 0 {
				col = n
			}
		}

		if row > *lastRow {
			diff := row - *lastRow
			if diff > 4 {
				diff = 4
			}
			out.WriteString(strings.Repeat("\r\n", diff))
			if col > 1 {
				out.WriteString(fmt.Sprintf("\x1b[%dC", col-1))
			}
			*lastRow = row
		} else if row == *lastRow {
			if col > 1 {
				out.WriteString(fmt.Sprintf("\r\x1b[%dC", col-1))
			} else if out.Len() > 0 {
				out.WriteByte('\r')
			}
		}
		// If row < *lastRow, ignore upward cursor jump so previous scrollback/lines are never overwritten.
		pos = m[1]
	}

	if pos < len(s) {
		lit := s[pos:]
		out.WriteString(lit)
		*lastRow += strings.Count(lit, "\n")
	}
	return out.String()
}

func (m *Manager) handleChunk(mp *managedProc, data []byte) {
	mp.capture.write(data) // raw bytes, before any sentinel/sanitizer filtering (no-op unless capturing)
	if sig := mp.signals.scan(data); sig.Queries > 0 || len(sig.Reports) > 0 || len(sig.Notify) > 0 {
		if sig.Queries > 0 {
			// Answer agent CLIs' OSC 7501 probe so they start reporting working/blocked/idle (S10, DEV-008).
			mp.mu.Lock()
			sess := mp.session
			mp.mu.Unlock()
			if sess != nil {
				mp.capture.input(osc7501Reply)
				go func() { _ = sess.Write(osc7501Reply) }()
			}
		}
		m.applyTermSignals(mp, sig)
	}
	text := string(data)

	mp.mu.Lock()
	// Buffer and discard Windows ConPTY's initial clear-screen/title bootstrap noise emitted
	// before PowerShell outputs StartSentinel, so foreground commands never erase main scrollback (S6).
	sawStart := false
	if !mp.seenStart {
		mp.preStartBuf += text
		if idx := strings.Index(mp.preStartBuf, pty.StartSentinel); idx >= 0 {
			sawStart = true
			mp.seenStart = true
			text = mp.preStartBuf[idx+len(pty.StartSentinel):]
			mp.preStartBuf = ""
		} else if len(mp.preStartBuf) > 4096 {
			// Safety valve for raw/non-PowerShell sessions that never emit StartSentinel
			mp.seenStart = true
			text = mp.preStartBuf
			mp.preStartBuf = ""
		} else {
			mp.mu.Unlock()
			return
		}
	} else if strings.Contains(text, pty.StartSentinel) {
		text = strings.ReplaceAll(text, pty.StartSentinel, "")
	}

	if sawStart && !mp.stacked && !mp.inlineOnly && !mp.timerStarted && !mp.exited {
		mp.timerStarted = true
		wsTag := mp.wsTag
		ms := mp.timeoutMs
		if ms <= 0 {
			ms = 1500
		}
		mp.timer = time.AfterFunc(time.Duration(ms)*time.Millisecond, func() {
			mp.mu.Lock()
			var pid int
			if mp.session != nil {
				pid = mp.session.PID()
			}
			mp.mu.Unlock()
			m.promoteToStack(mp, wsTag, pid, true)
		})
	}

	if text == "" {
		mp.mu.Unlock()
		return
	}

	// Append full raw bytes into replay buffer until promoted (capped reasonably at 256KB)
	if !mp.stacked && mp.rawReplay.Len() < 256*1024 {
		mp.rawReplay.WriteString(text)
	}
	// Ingest normalized lines into fixed-capacity RingBuffer (FR-3 / NFR Bounded Memory)
	prevLines := mp.ring.Stats().TotalAppended
	combined := mp.partial + strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(combined, "\n")
	if len(lines) > 1 {
		mp.ring.AppendLines(lines[:len(lines)-1])
	}
	mp.partial = lines[len(lines)-1]
	newLinesAppended := mp.ring.Stats().TotalAppended > prevLines
	mp.lastOutputAt = time.Now()
	isStacked := mp.stacked
	isExited := mp.exited

	emitData := text
	if !isStacked && !mp.interactiveMain {
		emitData = sanitizeMainPaneChunk(text, &mp.lastConPTYRow)
	}

	// Reset idle-after-question timer for FR-6 interactive AI agent detection
	if mp.idleTimer != nil {
		mp.idleTimer.Stop()
	}
	if isStacked && !isExited {
		mp.idleTimer = m.after(1800*time.Millisecond, func() {
			m.scanAndNotify(mp, true, false)
		})
	}
	mp.mu.Unlock()

	if isStacked && !isExited {
		m.scanAndNotify(mp, false, newLinesAppended)
		// Check readiness signal for background prerequisite tasks (S4)
		cleanText := strings.TrimSpace(StripANSI(text))
		if cleanText != "" && looksReadyForDependents(cleanText) {
			mp.signalReady()
		}
		// FS3 & S4: Promote pill ONLY on genuine new output lines, NEVER on drawer-open resize repaints
		if newLinesAppended && cleanText != "" {
			m.promoteOnActivity(mp)
		}
	}

	if emitData == "" {
		return
	}

	m.mu.RLock()
	emit := m.emit
	m.mu.RUnlock()

	target := "main"
	sourceID := mp.id
	if isStacked {
		target = mp.id
		sourceID = ""
	}
	emit("pty:output", OutputPayload{
		TargetID: target,
		SourceID: sourceID,
		Data:     emitData,
	})
}

// scanAndNotify runs the FR-6 tail heuristics (decision patterns, ports). newOutput reports whether the
// chunk that triggered the scan appended new lines; such output clears a heuristic AWAITING_DECISION that
// is no longer on screen (FR-6 clearing). Pills reporting OSC 7501 status skip the decision heuristics.
func (m *Manager) scanAndNotify(mp *managedProc, idleAfterOutput, newOutput bool) {
	mp.mu.Lock()
	if !mp.stacked || mp.exited || mp.dismissed {
		mp.mu.Unlock()
		return
	}
	tail := mp.ring.Tail(12)
	partial := mp.partial
	// FR-6: lines up to the one the user last typed on hold an answered prompt (its echo keeps it in the tail)
	answered := 0
	if mp.answeredLine > 0 {
		first := int64(mp.ring.Stats().TotalAppended) - int64(len(tail)) // ring index of tail[0]
		answered = int(max(0, min(int64(mp.answeredLine)-first, int64(len(tail)+1))))
	}
	oldPort := mp.port
	oldUrgency := mp.urgency
	oldReason := mp.reason
	statusDriven := mp.agentStatus
	heuristicAttn := oldUrgency == dsa.PriorityAwaitingDecision && (mp.attnSource == "signal" || mp.attnSource == "pattern")
	held := mp.attnHold
	if !idleAfterOutput {
		mp.attnHold = false // the hold covers only the scan of the chunk that raised the attention
	}
	mp.mu.Unlock()

	scan := ScanProcessTail(tail, partial, idleAfterOutput, answered)
	newPort := oldPort
	newUrgency := oldUrgency
	newReason := oldReason
	changed := false

	if statusDriven && oldPort > 0 {
		// An agent TUI (OSC 7501) echoes other pills' URLs, e.g. Vite's "Local: http://127.0.0.1:5173" read
		// back through FR-22 `output`; it never listens itself. Release a port claimed before it reported.
		newPort = 0
		changed = true
		m.CollisionGuard.ReleasePorts(mp.id)
		_ = m.ProcessStack.Update(mp.id, func(p *dsa.ProcessInfo) { p.Port = 0 })
	}
	if !statusDriven && scan.DetectedPort > 0 && scan.DetectedPort != oldPort {
		newPort = scan.DetectedPort
		changed = true
		mp.signalReady()
		if match, conflict := m.CollisionGuard.CheckPort(newPort, mp.id); conflict {
			newUrgency = dsa.PriorityConflict
			newReason = fmt.Sprintf("port :%d conflicts with %s", newPort, match.ExistingProcessID)
		} else {
			m.CollisionGuard.RegisterPort(mp.id, newPort)
		}
		_ = m.ProcessStack.Update(mp.id, func(p *dsa.ProcessInfo) {
			p.Port = newPort
		})
	}

	newSource := ""
	switch {
	case statusDriven:
		// the agent's OSC 7501 reports decide AWAITING_DECISION (applyTermSignals)
	case scan.NeedsAttention && scan.Urgency < newUrgency:
		newUrgency = scan.Urgency
		newReason = scan.Reason
		newSource = "pattern"
		changed = true
	case newOutput && !held && heuristicAttn && !scan.NeedsAttention:
		// new non-prompt output followed the prompt: it was answered or abandoned (FR-6 clearing)
		newUrgency = dsa.PriorityRunning
		newReason = ""
		changed = true
	}

	if !changed {
		return
	}

	mp.mu.Lock()
	mp.port = newPort
	if newUrgency != oldUrgency {
		mp.attnSource = newSource
	}
	mp.mu.Unlock()
	m.publishUrgency(mp, newUrgency, newReason)
}

// publishUrgency stores a pill's urgency and pushes it to the AttentionQueue and the frontend.
func (m *Manager) publishUrgency(mp *managedProc, urgency dsa.AttentionPriority, reason string) {
	mp.mu.Lock()
	old := mp.urgency
	mp.urgency = urgency
	mp.reason = reason
	mp.mu.Unlock()
	if (old == dsa.PriorityAwaitingDecision) != (urgency == dsa.PriorityAwaitingDecision) {
		defer m.syncTaskbarAttention(urgency == dsa.PriorityAwaitingDecision)
	}

	m.AttentionQueue.PushOrUpdate(dsa.AttentionItem{
		ProcessID: mp.id,
		Label:     mp.label,
		Priority:  urgency,
		Reason:    reason,
	})

	info, ok := m.ProcessStack.Get(mp.id)
	if !ok {
		return
	}
	m.mu.RLock()
	emit := m.emit
	m.mu.RUnlock()
	emit("process:updated", ProcessStatePayload{
		Process:       info,
		Urgency:       urgency.String(),
		UrgencyReason: reason,
	})
}

const (
	// blockedDebounce is how long an OSC 7501 blocked state must last before the pill blinks, so brief
	// transitional reports don't flicker the pill or flash the taskbar.
	blockedDebounce = 400 * time.Millisecond
	// authBlockedDebounce applies to kind=auth: Antigravity CLI 1.5 reports "blocked kind=auth: Sign in
	// required" for ~0.4 s at every startup before going idle. A real sign-in prompt waits much longer.
	authBlockedDebounce = 3 * time.Second
	// bellAfterInputGrace ignores a BEL that follows input to the same pill this closely: pagers and line
	// editors ring the bell in reaction to keys (e.g. less at end of file), not to ask for attention.
	bellAfterInputGrace = time.Second
)

// applyTermSignals turns OSC 7501 reports and generic notifications into pill attention (FR-6, DEV-008).
//   - OSC 7501 (root record only; child records such as background shells are ignored): blocked raises
//     AWAITING_DECISION once it has lasted blockedDebounce; any other state clears it. Once a pill reports
//     status, it is authoritative.
//   - BEL / OSC 9 / OSC 777;notify raise AWAITING_DECISION for pills without OSC 7501 status.
func (m *Manager) applyTermSignals(mp *managedProc, sig termSignals) {
	mp.mu.Lock()
	var root *statusReport
	for i := range sig.Reports {
		r := &sig.Reports[i]
		if r.ID != "" {
			continue
		}
		mp.agentStatus = true
		if r.App != "" {
			mp.agentApp = r.App
		}
		if r.State == "clear" {
			mp.agentState = ""
		} else {
			mp.agentState = r.State
		}
		root = r
	}
	if root != nil && root.State == "blocked" {
		mp.blockedReport = *root
	}
	notify := ""
	if !mp.agentStatus {
		recentInput := !mp.lastInputAt.IsZero() && m.now().Sub(mp.lastInputAt) < bellAfterInputGrace
		for _, n := range sig.Notify {
			if n == "bell" && recentInput {
				continue // reaction to the user's own keystroke
			}
			notify = n
		}
	}
	publishable := mp.stacked && !mp.exited && !mp.dismissed
	old, oldSource := mp.urgency, mp.attnSource
	// any root report settles a pending blocked check: blocked re-arms it below, other states cancel it
	if root != nil && mp.blockTimer != nil {
		mp.blockTimer.Stop()
		mp.blockTimer = nil
	}
	mp.mu.Unlock()

	switch {
	case root != nil && root.State == "blocked":
		if old == dsa.PriorityAwaitingDecision && oldSource == "status" {
			m.raiseIfBlocked(mp) // already blinking: just refresh the reason (e.g. next question)
			return
		}
		wait := blockedDebounce
		if root.Kind == "auth" {
			wait = authBlockedDebounce
		}
		mp.mu.Lock()
		mp.blockTimer = m.after(wait, func() { m.raiseIfBlocked(mp) })
		mp.mu.Unlock()
	case root != nil && root.State == "idle" && oldSource == hookAttnSource:
		// a Notification hook (idle_prompt) fires exactly while the agent is idle: keep its attention
	case root != nil:
		if publishable && old == dsa.PriorityAwaitingDecision {
			m.setAttnSource(mp, "", false)
			m.publishUrgency(mp, dsa.PriorityRunning, "")
		}
	case notify != "":
		if publishable && old > dsa.PriorityAwaitingDecision {
			reason := "terminal bell"
			if notify != "bell" {
				reason = "notification: " + notify
			}
			m.setAttnSource(mp, "signal", true)
			m.publishUrgency(mp, dsa.PriorityAwaitingDecision, reason)
		}
	}
}

// raiseIfBlocked raises AWAITING_DECISION if the agent is still blocked and the pill is on the stack.
// Called when the blocked debounce elapses, and when a pill is promoted to the stack while blocked.
func (m *Manager) raiseIfBlocked(mp *managedProc) {
	mp.mu.Lock()
	mp.blockTimer = nil
	ok := mp.agentState == "blocked" && mp.stacked && !mp.exited && !mp.dismissed
	report, app := mp.blockedReport, mp.agentApp
	old, oldReason := mp.urgency, mp.reason
	mp.mu.Unlock()
	if !ok {
		return
	}
	reason := blockedReason(app, &report)
	if old > dsa.PriorityAwaitingDecision || (old == dsa.PriorityAwaitingDecision && reason != oldReason) {
		m.setAttnSource(mp, "status", false)
		m.publishUrgency(mp, dsa.PriorityAwaitingDecision, reason)
	}
}

func (m *Manager) setAttnSource(mp *managedProc, source string, hold bool) {
	mp.mu.Lock()
	mp.attnSource = source
	mp.attnHold = hold
	mp.mu.Unlock()
}

// blockedReason is the pill's attention reason for an OSC 7501 blocked report.
func blockedReason(app string, r *statusReport) string {
	who := map[string]string{"claude-code": "Claude Code", "antigravity": "Antigravity"}[app]
	if who == "" {
		who = "Agent"
	}
	what := map[string]string{"permission": "needs permission", "question": "has a question", "auth": "needs sign-in"}[r.Kind]
	if what == "" {
		what = "is waiting for you"
	}
	if r.Msg != "" {
		return who + " " + what + ": " + r.Msg
	}
	return who + " " + what
}

func (m *Manager) recordHistory(cmd string) {
	m.mu.Lock()
	if len(m.history) == 0 || m.history[len(m.history)-1] != cmd {
		m.history = append(m.history, cmd)
	}
	store := m.historyStore
	m.mu.Unlock()

	m.CommandTrie.Insert(cmd, dsa.SourceHistory, 1)
	if store != nil {
		entries := m.CommandTrie.ExportHistory()
		go func() {
			_ = store.Save(entries)
		}()
	}
}

func (m *Manager) handleExit(mp *managedProc, exitCode int, duration time.Duration) {
	mp.capture.close()
	mp.mu.Lock()
	mp.exited = true
	mp.exitCode = exitCode
	if mp.timer != nil {
		mp.timer.Stop()
		mp.timer = nil
	}
	if mp.idleTimer != nil {
		mp.idleTimer.Stop()
		mp.idleTimer = nil
	}
	if mp.partial != "" {
		mp.ring.Append(mp.partial)
		mp.partial = ""
	}
	isStacked := mp.stacked
	mp.mu.Unlock()

	m.releaseOwnedPills(mp.id) // FR-22: an exiting agent's pills keep running and pass to the user

	mp.signalReady()
	select {
	case mp.exitCh <- exitCode:
	default:
	}

	m.mu.Lock()
	if m.activeFg == mp {
		m.activeFg = nil
	}
	exitMode := m.settings.ExitPillMode
	emit := m.emit
	m.mu.Unlock()

	if !isStacked {
		// Record last foreground command's clean output for `@main` tagging (FS1)
		tailLines := mp.ring.Tail(40)
		cleanLines := make([]string, 0, len(tailLines))
		for _, l := range tailLines {
			if c := strings.TrimSpace(StripANSI(l)); c != "" {
				cleanLines = append(cleanLines, c)
			}
		}

		m.mu.Lock()
		if len(cleanLines) > 0 {
			m.mainRing.AppendLines(cleanLines)
			m.lastMainOut = strings.Join(cleanLines, "\n")
		}
		delete(m.procs, mp.id)
		m.mu.Unlock()

		if exitCode != 0 {
			emit("pty:output", OutputPayload{
				TargetID: "main",
				SourceID: mp.id,
				Data:     fmt.Sprintf("\r\n\x1b[31m[exited with code %d]\x1b[0m\r\n", exitCode),
			})
		}
		emit("pty:command_done", CommandDonePayload{
			Command:  mp.command,
			ExitCode: exitCode,
			Duration: duration.Milliseconds(),
		})
		// FR-14: Refresh Git status asynchronously after foreground command completion
		m.RefreshGitStatusAsync()
		return
	}

	// Stacked process exited: clean CollisionGuard and update ProcessStack/AttentionQueue
	m.CollisionGuard.UnregisterProcess(mp.id)

	now := time.Now()
	status := dsa.ProcessExited
	urgency := dsa.PriorityRunning
	if exitCode != 0 {
		status = dsa.ProcessCrashed
		urgency = dsa.PriorityError
		m.AttentionQueue.PushOrUpdate(dsa.AttentionItem{
			ProcessID: mp.id,
			Label:     mp.label,
			Priority:  dsa.PriorityError,
			Reason:    fmt.Sprintf("exited with code %d", exitCode),
		})
	} else {
		m.AttentionQueue.Remove(mp.id)
	}

	mp.mu.Lock()
	mp.urgency = urgency
	if exitCode != 0 {
		mp.reason = fmt.Sprintf("exited with code %d", exitCode)
	}
	mp.mu.Unlock()
	m.syncTaskbarAttention(false) // an exiting pill no longer waits on the user (stops the flash if it was the last)

	_ = m.ProcessStack.Update(mp.id, func(p *dsa.ProcessInfo) {
		p.Status = status
		p.ExitCode = exitCode
		p.EndedAt = &now
	})

	info, ok := m.ProcessStack.Get(mp.id)
	if !ok {
		return
	}

	autoDismissSec := 0
	if exitCode == 0 && exitMode == ExitPillAutoDismissClean {
		autoDismissSec = 3
		time.AfterFunc(3*time.Second, func() {
			m.DismissProcess(mp.id)
		})
	}

	emit("process:updated", ProcessStatePayload{
		Process:        info,
		Urgency:        urgency.String(),
		UrgencyReason:  mp.reason,
		AutoDismissSec: autoDismissSec,
	})
}

// SendInput writes raw keystrokes to either "main" foreground session or a stacked processID.
func (m *Manager) SendInput(targetID, data string) error {
	m.mu.RLock()
	var mp *managedProc
	if targetID == "main" {
		mp = m.activeFg
	} else {
		mp = m.procs[targetID]
	}
	m.mu.RUnlock()

	if mp == nil {
		return nil
	}
	mp.mu.Lock()
	sess := mp.session
	// FR-6 clearing: any input answers a heuristic prompt. OSC 7501 attention follows the agent's own
	// reports instead, so moving through a picker doesn't stop the blink while it is still blocked.
	if data != "" {
		mp.lastInputAt = m.now()
		if mp.ring != nil {
			mp.answeredLine = mp.ring.Stats().TotalAppended + 1 // the partial line, where the answer is echoed
		}
		mp.capture.key(len(data)) // capture mode only: that a key was sent, never its content
	}
	clearDecision := targetID != "main" && data != "" && mp.urgency == dsa.PriorityAwaitingDecision && mp.attnSource != "status"
	if clearDecision {
		mp.attnSource = ""
	}
	mp.mu.Unlock()

	if clearDecision {
		m.publishUrgency(mp, dsa.PriorityRunning, "")
	}

	if sess == nil {
		return nil
	}
	return sess.Write([]byte(data))
}

// Resize updates ConPTY dimensions for the main viewport or a stacked process.
func (m *Manager) Resize(targetID string, cols, rows int) error {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	m.mu.Lock()
	var mp *managedProc
	if targetID == "main" {
		m.cols = cols
		m.rows = rows
		mp = m.activeFg
	} else {
		mp = m.procs[targetID]
	}
	m.mu.Unlock()

	if mp == nil {
		return nil
	}
	mp.mu.Lock()
	sess := mp.session
	mp.capture.resize(cols, rows)
	if targetID != "main" {
		// Suppress ConPTY resize repaint from falsely triggering activity auto-promote (S4)
		mp.suppressPromoteUntil = time.Now().Add(900 * time.Millisecond)
	}
	mp.mu.Unlock()
	if sess == nil {
		return nil
	}
	return sess.Resize(cols, rows)
}

// RestartProcess implements FR-5 (Alt+R): terminates the existing process tree
// and re-runs the exact same command in its original cwd.
func (m *Manager) RestartProcess(processID string) ExecuteResult {
	info, ok := m.ProcessStack.Get(processID)
	if !ok {
		return ExecuteResult{Started: false, Error: "process not found"}
	}

	m.KillOrDismissProcess(processID)
	// Always remove the old pill before spawning the replacement cleanly
	m.DismissProcess(processID)
	return m.executeCommandInternal(info.Command, true, info.Label, info.Cwd, true, originRestart, info.OwnerID) // a restarted agent pill stays the agent's
}

// KillOrDismissProcess implements FR-5 & FR-9 (Alt+K / ×):
// kills the Windows process tree if running, or removes the pill if already exited.
func (m *Manager) KillOrDismissProcess(processID string) bool {
	m.mu.RLock()
	mp := m.procs[processID]
	m.mu.RUnlock()

	if mp == nil {
		return m.DismissProcess(processID)
	}

	mp.mu.Lock()
	alreadyExited := mp.exited
	sess := mp.session
	mp.mu.Unlock()

	if alreadyExited {
		return m.DismissProcess(processID)
	}

	if sess != nil {
		_ = sess.Kill()
	}
	return m.DismissProcess(processID)
}

// ReorderProcess moves sourceID before or after targetID in ProcessStack in O(1) time (FS3).
func (m *Manager) ReorderProcess(sourceID, targetID string, after bool) []string {
	if err := m.ProcessStack.MoveRelative(sourceID, targetID, after); err != nil {
		return m.ProcessStack.Stats().TraversalOrder
	}
	order := m.ProcessStack.Stats().TraversalOrder
	m.mu.RLock()
	emit := m.emit
	m.mu.RUnlock()
	emit("process:reordered", map[string]any{
		"order": order,
	})
	return order
}

// FR-19 activity promotion, made sticky (v1.1.0 user tests): two busy pills (an agent and `ping -t`) used
// to trade the front several times a second. The front pill now keeps its place for promoteMinHold, then
// yields to a busy pill once it has itself gone quiet for promoteQuietFront, or after promoteMaxHold.
const (
	promoteMinHold    = 3 * time.Second
	promoteQuietFront = 1500 * time.Millisecond
	promoteMaxHold    = 12 * time.Second
)

func (m *Manager) promoteOnActivity(mp *managedProc) {
	now := m.now()
	mp.mu.Lock()
	// Ignore ConPTY repaint bursts triggered when the user opens or resizes a pill drawer (S4)
	if now.Before(mp.suppressPromoteUntil) {
		mp.mu.Unlock()
		return
	}
	mp.lastActivityAt = now
	mp.mu.Unlock()

	headID := m.ProcessStack.HeadID()
	if m.ProcessStack.Len() <= 1 || headID == mp.id {
		return
	}

	m.promoteMu.Lock()
	defer m.promoteMu.Unlock()
	held := now.Sub(m.frontSince)
	if held < promoteMinHold {
		return
	}
	if held < promoteMaxHold {
		m.mu.RLock()
		front := m.procs[headID]
		m.mu.RUnlock()
		if front != nil {
			front.mu.Lock()
			quiet := now.Sub(front.lastActivityAt)
			front.mu.Unlock()
			if quiet < promoteQuietFront {
				return
			}
		}
	}
	m.frontSince = now

	if err := m.ProcessStack.Promote(mp.id); err != nil {
		return
	}
	order := m.ProcessStack.Stats().TraversalOrder
	m.mu.RLock()
	emit := m.emit
	m.mu.RUnlock()
	emit("process:reordered", map[string]any{
		"order":      order,
		"promotedId": mp.id,
	})
}

// DismissProcess removes a process pill from ProcessStack, AttentionQueue, and CollisionGuard.
func (m *Manager) DismissProcess(processID string) bool {
	m.mu.Lock()
	mp := m.procs[processID]
	if mp != nil {
		mp.mu.Lock()
		if mp.dismissed {
			mp.mu.Unlock()
			m.mu.Unlock()
			return false
		}
		mp.dismissed = true
		if mp.timer != nil {
			mp.timer.Stop()
			mp.timer = nil
		}
		if mp.idleTimer != nil {
			mp.idleTimer.Stop()
			mp.idleTimer = nil
		}
		mp.mu.Unlock()
		delete(m.procs, processID)
	}
	emit := m.emit
	m.mu.Unlock()

	_, removed := m.ProcessStack.Remove(processID)
	m.AttentionQueue.Remove(processID)
	m.CollisionGuard.UnregisterProcess(processID)

	if removed || mp != nil {
		emit("process:removed", map[string]string{"id": processID})
		return true
	}
	return false
}

// GetProcessTail returns the bounded RingBuffer lines for a process (for inspection/tests).
func (m *Manager) GetProcessTail(processID string, n int) []string {
	m.mu.RLock()
	mp := m.procs[processID]
	m.mu.RUnlock()
	if mp == nil {
		return []string{}
	}
	return mp.ring.Tail(n)
}

// GetLastOutput returns the latest ANSI-stripped output snippet for `@` tagging (FS1):
// supports targetID == "main" (main terminal last output) or any stacked processID.
func (m *Manager) GetLastOutput(targetID string, maxLines int) string {
	if maxLines <= 0 {
		maxLines = 15
	}
	if targetID == "main" {
		m.mu.RLock()
		last := m.lastMainOut
		m.mu.RUnlock()
		if last != "" {
			lines := strings.Split(last, "\n")
			if len(lines) > maxLines {
				lines = lines[len(lines)-maxLines:]
			}
			return strings.Join(lines, "\n")
		}
		tail := m.mainRing.Tail(maxLines)
		return strings.Join(tail, "\n")
	}

	m.mu.RLock()
	mp := m.procs[targetID]
	m.mu.RUnlock()
	if mp == nil {
		return ""
	}

	mp.mu.Lock()
	tail := mp.ring.Tail(maxLines * 2)
	partial := mp.partial
	mp.mu.Unlock()

	clean := make([]string, 0, len(tail)+1)
	for _, l := range tail {
		if s := strings.TrimSpace(StripANSI(l)); s != "" {
			clean = append(clean, s)
		}
	}
	if s := strings.TrimSpace(StripANSI(partial)); s != "" {
		clean = append(clean, s)
	}
	if len(clean) > maxLines {
		clean = clean[len(clean)-maxLines:]
	}
	return strings.Join(clean, "\n")
}

// GetDSAStats returns a unified read-only telemetry snapshot of all 6 DSA modules (FR-11).
func (m *Manager) GetDSAStats() dsa.AllDSAStats {
	m.mu.RLock()
	rbStats := make(map[string]dsa.RingBufferStats, len(m.procs))
	var totalEvicted uint64
	for id, mp := range m.procs {
		if mp.ring != nil {
			s := mp.ring.Stats()
			rbStats[id] = s
			totalEvicted += s.TotalEvicted
		}
	}
	m.mu.RUnlock()

	return dsa.AllDSAStats{
		ProcessStack:           m.ProcessStack.Stats(),
		AttentionQueue:         m.AttentionQueue.Stats(),
		CommandTrie:            m.CommandTrie.Stats(),
		RingBuffers:            rbStats,
		TotalRingBufferEvicted: totalEvicted,
		CollisionGuard:         m.CollisionGuard.Stats(),
		TaskDAG:                m.TaskDAG.Stats(),
		Control:                m.controlStats(),
	}
}

// KillAllAndExit implements FR-10 ([Kill All & Exit]): terminates all Windows process trees and quits.
func (m *Manager) KillAllAndExit() {
	m.allowExit.Store(true)
	m.Shutdown()

	m.mu.RLock()
	quit := m.quitFn
	m.mu.RUnlock()
	if quit != nil {
		quit()
	}
}

// ChangeDirectory updates the active working directory and notifies the frontend.
func (m *Manager) ChangeDirectory(target string) error {
	m.mu.RLock()
	base := m.cwd
	emit := m.emit
	m.mu.RUnlock()

	resolved := target
	if resolved == "~" || strings.HasPrefix(resolved, "~/") || strings.HasPrefix(resolved, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			resolved = filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(resolved, "~"), "/"))
		}
	} else if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(base, resolved)
	}
	resolved = filepath.Clean(resolved)

	info, err := os.Stat(resolved)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("not a directory: %s", resolved)
	}

	m.mu.Lock()
	m.cwd = resolved
	m.workspaceTag = filepath.Base(resolved)
	m.mu.Unlock()

	emit("pty:cwd", map[string]string{"cwd": resolved})
	// FR-12, FR-13, FR-14: Immediately refresh workspace detection, tasks, and Git status
	m.RefreshWorkspace()
	return nil
}

// Shutdown terminates every running foreground and stacked process tree cleanly (FR-9).
func (m *Manager) Shutdown() {
	m.mu.Lock()
	sessions := make([]*pty.Session, 0, len(m.procs)+1)
	if m.activeFg != nil {
		m.activeFg.mu.Lock()
		if m.activeFg.timer != nil {
			m.activeFg.timer.Stop()
		}
		if m.activeFg.session != nil && !m.activeFg.exited {
			sessions = append(sessions, m.activeFg.session)
		}
		m.activeFg.mu.Unlock()
		m.activeFg = nil
	}
	for _, mp := range m.procs {
		mp.mu.Lock()
		if mp.timer != nil {
			mp.timer.Stop()
		}
		if mp.idleTimer != nil {
			mp.idleTimer.Stop()
		}
		if mp.session != nil && !mp.exited {
			sessions = append(sessions, mp.session)
		}
		mp.mu.Unlock()
	}
	m.mu.Unlock()

	var wg sync.WaitGroup
	for _, s := range sessions {
		wg.Add(1)
		go func(sess *pty.Session) {
			defer wg.Done()
			_ = sess.Kill()
		}(s)
	}
	wg.Wait()
}

func (m *Manager) listProcessPayloadsLocked() []ProcessStatePayload {
	procs := m.ProcessStack.List()
	out := make([]ProcessStatePayload, 0, len(procs))
	for _, p := range procs {
		urgency := dsa.PriorityRunning.String()
		reason := ""
		if mp, ok := m.procs[p.ID]; ok {
			mp.mu.Lock()
			urgency = mp.urgency.String()
			reason = mp.reason
			mp.mu.Unlock()
		}
		out = append(out, ProcessStatePayload{
			Process:       p,
			Urgency:       urgency,
			UrgencyReason: reason,
		})
	}
	return out
}

func (m *Manager) tryResolveCD(cmd, currentCwd string) (string, bool) {
	if len(cmd) == 2 && cmd[1] == ':' && ((cmd[0] >= 'a' && cmd[0] <= 'z') || (cmd[0] >= 'A' && cmd[0] <= 'Z')) {
		return strings.ToUpper(cmd) + `\`, true
	}

	fields := strings.Fields(cmd)
	if len(fields) == 0 {
		return "", false
	}
	head := strings.ToLower(fields[0])
	if head != "cd" && head != "set-location" && head != "sl" {
		return "", false
	}
	if len(fields) == 1 {
		if home, err := os.UserHomeDir(); err == nil {
			return home, true
		}
		return currentCwd, true
	}

	rest := strings.TrimSpace(cmd[len(fields[0]):])
	rest = strings.Trim(rest, `"'`)
	if rest == "" {
		return currentCwd, true
	}
	return rest, true
}

func (mp *managedProc) signalReady() {
	mp.readyOnce.Do(func() {
		if mp.readyCh != nil {
			close(mp.readyCh)
		}
	})
}

func looksReadyForDependents(cleanLine string) bool {
	lower := strings.ToLower(cleanLine)
	for _, cue := range []string{
		"ready to accept connections",
		"database system is ready",
		"listening on",
		"started successfully",
		"server running",
		"ready in ",
		"healthy",
		"now listening on",
		"waiting for connections",
	} {
		if strings.Contains(lower, cue) {
			return true
		}
	}
	return false
}

// isInlineOnlyCommand identifies read-only, listing, search, pager, and help commands
// (e.g., dir, tree, git branch, man, get-help, less, --help, -h) that should stay in
// the main viewport without auto-promoting into a Top Bar pill unless Ctrl+Enter is used (S5).
func isInlineOnlyCommand(cmd string) bool {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(cmd)))
	if len(fields) == 0 {
		return false
	}

	// Universal help-wordbank flag check anywhere in the command (e.g. `git commit --help`, `docker -h`, `go help build`)
	for i, tok := range fields {
		switch tok {
		case "--help", "-h", "-?", "/?", "man", "get-help":
			return true
		case "help":
			if i == 0 || i == 1 {
				return true
			}
		}
	}

	head := fields[0]
	switch head {
	case "dir", "ls", "gci", "get-childitem", "tree", "pwd", "gl", "get-location",
		"cat", "type", "gc", "get-content", "echo", "write-output", "write-host",
		"whoami", "hostname", "where", "where.exe", "which", "ipconfig", "env",
		"get-item", "get-process", "ps", "cls", "clear",
		"man", "help", "get-help", "less", "more", "head", "rg", "grep",
		"findstr", "select-string", "tldr", "info", "systeminfo", "netstat",
		"get-command", "gcm", "get-alias", "gal", "get-member", "gm":
		return true
	case "tail":
		// Keep `tail` inline unless following (`-f` / `--follow` / `-wait`)
		for _, f := range fields[1:] {
			if f == "-f" || f == "--follow" || f == "-wait" {
				return false
			}
		}
		return true
	case "git":
		if len(fields) >= 2 {
			switch fields[1] {
			case "status", "branch", "log", "diff", "show", "remote", "tag", "rev-parse", "config", "stash", "help":
				return true
			}
		}
	}
	return false
}

// isInteractiveInlineCommand identifies inline commands (like man, less, more, get-help,
// git log/diff) that typically open an interactive pager expecting direct keyboard input
// (arrows, Space, Enter, q, Ctrl+C) in the main xterm.js viewport (S5).
func isInteractiveInlineCommand(cmd string) bool {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(cmd)))
	if len(fields) == 0 {
		return false
	}
	switch fields[0] {
	case "man", "get-help", "less", "more", "help":
		return true
	case "git":
		if len(fields) >= 2 && (fields[1] == "log" || fields[1] == "diff" || fields[1] == "show" || fields[1] == "help") {
			return true
		}
	}
	return false
}

// restoreSettings loads settings.json (FR-17). Keys missing from an older file keep their defaults
// (e.g. flashTaskbarOnAttention from a 1.0 settings.json loads as on).
func restoreSettings(store *workspace.Store) (Settings, bool) {
	saved := DefaultSettings()
	if ok, err := store.LoadSettingsJSON(&saved); err != nil || !ok {
		return Settings{}, false
	}
	if saved.AutoStackTimeoutMs <= 0 {
		saved.AutoStackTimeoutMs = 1500
	}
	if saved.ExitPillMode != ExitPillAutoDismissClean {
		saved.ExitPillMode = ExitPillPersistent
	}
	if saved.WindowBackdrop == "" {
		saved.WindowBackdrop = BackdropAcrylic
	}
	if saved.Theme != ThemeLight && saved.Theme != ThemeDark {
		saved.Theme = ThemeLight
	}
	if saved.NewPillView != NewPillMinimized {
		saved.NewPillView = NewPillMaximize
	}
	saved.AttentionTone = normalizeAttentionTone(saved.AttentionTone)
	if len(saved.InstantStackKeywords) == 0 {
		saved.InstantStackKeywords = DefaultSettings().InstantStackKeywords
	}
	return saved, true
}
