package manager

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"interm/internal/dsa"
	"interm/internal/pty"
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
	stacked       bool
	inlineOnly    bool
	timerStarted  bool
	timeoutMs     int
	exited        bool
	dismissed     bool
	port          int
	urgency              dsa.AttentionPriority
	reason               string
	lastOutputAt         time.Time
	lastPromotedAt       time.Time
	suppressPromoteUntil time.Time
	exitCode             int
	exitCh               chan int
	readyCh              chan struct{}
	readyOnce            sync.Once
	timer                *time.Timer
	idleTimer     *time.Timer
	mu            sync.Mutex
}

// Manager orchestrates ConPTY sessions, all six /internal/dsa/ structures,
// auto-stacking timers, instant-stack keywords, and Wails v3 bindings.
type Manager struct {
	mu           sync.RWMutex
	cwd          string
	workspaceTag string
	shell        pty.ShellResolution
	emit         EventEmitter
	quitFn       func()
	backdropFn   func(BackdropMode, ThemeMode)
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
	var savedSettings Settings
	if ok, err := mgr.wsStore.LoadSettingsJSON(&savedSettings); err == nil && ok {
		if savedSettings.AutoStackTimeoutMs <= 0 {
			savedSettings.AutoStackTimeoutMs = 1500
		}
		if savedSettings.ExitPillMode != ExitPillAutoDismissClean {
			savedSettings.ExitPillMode = ExitPillPersistent
		}
		if savedSettings.WindowBackdrop == "" {
			savedSettings.WindowBackdrop = BackdropAcrylic
		}
		if savedSettings.Theme != ThemeLight && savedSettings.Theme != ThemeDark {
			savedSettings.Theme = ThemeLight
		}
		if len(savedSettings.InstantStackKeywords) == 0 {
			savedSettings.InstantStackKeywords = DefaultSettings().InstantStackKeywords
		}
		mgr.settings = savedSettings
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
	return m.executeCommandInternal(command, forceStack, "", "", false)
}

// ExecuteCommandBypassCollision executes a command after user explicitly picks [Run Anyway] (FR-7).
func (m *Manager) ExecuteCommandBypassCollision(command string, forceStack bool) ExecuteResult {
	m.CollisionGuard.RecordBypass()
	return m.executeCommandInternal(command, forceStack, "", "", true)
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

func (m *Manager) executeCommandInternal(command string, forceStack bool, customLabel string, customCwd string, bypassCollision bool) ExecuteResult {
	trimmed := strings.TrimSpace(command)
	if trimmed == "" {
		return ExecuteResult{Started: false}
	}

	// FR-11 :stats alias toggles Live DSA Inspector modal
	if strings.EqualFold(trimmed, ":stats") {
		m.mu.RLock()
		emit := m.emit
		m.mu.RUnlock()
		emit("ui:toggle_stats", map[string]bool{"toggle": true})
		return ExecuteResult{Started: true}
	}

	// FR-13 `task <label>` VS Code task runner via TaskDAG
	if customLabel == "" && len(trimmed) > 5 && strings.EqualFold(trimmed[:5], "task ") {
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
	guardSig := trimmed
	if customLabel != "" {
		guardSig = customLabel
	}
	if !bypassCollision {
		if match, conflict := m.CollisionGuard.CheckCommand(cwd, guardSig); conflict {
			existingLabel := trimmed
			if existing, ok := m.ProcessStack.Get(match.ExistingProcessID); ok {
				existingLabel = existing.Label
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

	instantStack := forceStack || m.MatchesInstantStackKeyword(trimmed)
	inlineOnly := !instantStack && isInlineOnlyCommand(trimmed)
	label := customLabel
	if label == "" {
		label = trimmed
	}

	if timeoutMs <= 0 {
		timeoutMs = 1500
	}

	procID := fmt.Sprintf("proc-%d", m.idSeq.Add(1))
	mp := &managedProc{
		id:         procID,
		command:    trimmed,
		label:      label,
		cwd:        cwd,
		wsTag:      wsTag,
		ring:       dsa.NewRingBuffer(dsa.DefaultRingBufferCapacity),
		stacked:    instantStack,
		inlineOnly: inlineOnly,
		timeoutMs:  timeoutMs,
		urgency:    dsa.PriorityRunning,
		exitCh:     make(chan int, 1),
		readyCh:    make(chan struct{}),
	}

	if !instantStack {
		emit("pty:output", OutputPayload{
			TargetID: "main",
			Data:     fmt.Sprintf("\r\n\x1b[38;5;81m❯\x1b[0m \x1b[1m%s\x1b[0m\r\n", trimmed),
		})
		emit("pty:fg_started", map[string]any{
			"command":     trimmed,
			"interactive": isInteractiveInlineCommand(trimmed),
		})
	}

	startedAt := time.Now()
	sess, err := pty.StartSession(pty.SessionOptions{
		Command:   trimmed,
		Cwd:       cwd,
		Cols:      cols,
		Rows:      rows,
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
	}

	_ = m.ProcessStack.Push(info)
	m.AttentionQueue.PushOrUpdate(dsa.AttentionItem{
		ProcessID: mp.id,
		Label:     mp.label,
		Priority:  dsa.PriorityRunning,
	})
	guardSig := mp.command
	if mp.label != "" && mp.label != mp.command {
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
		Process:       info,
		Urgency:       dsa.PriorityRunning.String(),
		InitialReplay: replay,
	})
}

func (m *Manager) handleChunk(mp *managedProc, data []byte) {
	text := string(data)

	// Detect & strip invisible post-boot start sentinel so FR-3 grace timer only measures
	// actual command runtime (excluding Windows PowerShell cold-start overhead).
	sawStart := false
	if strings.Contains(text, pty.StartSentinel) {
		sawStart = true
		text = strings.ReplaceAll(text, pty.StartSentinel, "")
	}

	mp.mu.Lock()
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

	// Reset idle-after-question timer for FR-6 interactive AI agent detection
	if mp.idleTimer != nil {
		mp.idleTimer.Stop()
	}
	if isStacked && !isExited {
		mp.idleTimer = time.AfterFunc(1800*time.Millisecond, func() {
			m.scanAndNotify(mp, true)
		})
	}
	mp.mu.Unlock()

	if isStacked && !isExited {
		m.scanAndNotify(mp, false)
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

	m.mu.RLock()
	emit := m.emit
	m.mu.RUnlock()

	target := "main"
	if isStacked {
		target = mp.id
	}
	emit("pty:output", OutputPayload{
		TargetID: target,
		Data:     text,
	})
}

func (m *Manager) scanAndNotify(mp *managedProc, idleAfterOutput bool) {
	mp.mu.Lock()
	if !mp.stacked || mp.exited || mp.dismissed {
		mp.mu.Unlock()
		return
	}
	tail := mp.ring.Tail(12)
	partial := mp.partial
	oldPort := mp.port
	oldUrgency := mp.urgency
	oldReason := mp.reason
	mp.mu.Unlock()

	scan := ScanProcessTail(tail, partial, idleAfterOutput)
	newPort := oldPort
	newUrgency := oldUrgency
	newReason := oldReason
	changed := false

	if scan.DetectedPort > 0 && scan.DetectedPort != oldPort {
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

	if scan.NeedsAttention && scan.Urgency < newUrgency {
		newUrgency = scan.Urgency
		newReason = scan.Reason
		changed = true
	}

	if !changed {
		return
	}

	mp.mu.Lock()
	mp.port = newPort
	mp.urgency = newUrgency
	mp.reason = newReason
	mp.mu.Unlock()

	m.AttentionQueue.PushOrUpdate(dsa.AttentionItem{
		ProcessID: mp.id,
		Label:     mp.label,
		Priority:  newUrgency,
		Reason:    newReason,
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
		Urgency:       newUrgency.String(),
		UrgencyReason: newReason,
	})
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
	clearDecision := targetID != "main" && mp.urgency == dsa.PriorityAwaitingDecision && strings.ContainsAny(data, "\r\n")
	if clearDecision {
		mp.urgency = dsa.PriorityRunning
		mp.reason = ""
	}
	mp.mu.Unlock()

	if clearDecision {
		m.AttentionQueue.PushOrUpdate(dsa.AttentionItem{
			ProcessID: mp.id,
			Label:     mp.label,
			Priority:  dsa.PriorityRunning,
		})
		if info, ok := m.ProcessStack.Get(mp.id); ok {
			m.mu.RLock()
			emit := m.emit
			m.mu.RUnlock()
			emit("process:updated", ProcessStatePayload{
				Process: info,
				Urgency: dsa.PriorityRunning.String(),
			})
		}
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
	return m.executeCommandInternal(info.Command, true, info.Label, info.Cwd, true)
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

func (m *Manager) promoteOnActivity(mp *managedProc) {
	if m.ProcessStack.Len() <= 1 || m.ProcessStack.HeadID() == mp.id {
		return
	}

	now := time.Now()
	mp.mu.Lock()
	// Ignore ConPTY repaint bursts triggered when the user opens or resizes a pill drawer (S4)
	if now.Before(mp.suppressPromoteUntil) {
		mp.mu.Unlock()
		return
	}
	// Debounce rapid bursts so two noisy servers don't thrash the bar every 16ms
	if !mp.lastPromotedAt.IsZero() && now.Sub(mp.lastPromotedAt) < 400*time.Millisecond {
		mp.mu.Unlock()
		return
	}
	mp.lastPromotedAt = now
	mp.mu.Unlock()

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
