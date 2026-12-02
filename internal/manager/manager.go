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
	id           string
	command      string
	label        string
	cwd          string
	session      *pty.Session
	ring         *dsa.RingBuffer
	rawReplay    strings.Builder
	partial      string
	stacked      bool
	exited       bool
	dismissed    bool
	port         int
	urgency      dsa.AttentionPriority
	reason       string
	lastOutputAt time.Time
	timer        *time.Timer
	idleTimer    *time.Timer
	mu           sync.Mutex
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
	backdropFn   func(BackdropMode)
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

// SetBackdropFunc registers the live Windows backdrop switcher for FR-17.
func (m *Manager) SetBackdropFunc(fn func(BackdropMode)) {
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
	m.settings = next
	emit := m.emit
	backdropFn := m.backdropFn
	wsStore := m.wsStore
	m.mu.Unlock()

	if wsStore != nil {
		_ = wsStore.SaveSettingsJSON(next)
	}
	if backdropFn != nil {
		backdropFn(next.WindowBackdrop)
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

	// FR-7 Collision Guardrail pre-spawn check
	if !bypassCollision {
		if match, conflict := m.CollisionGuard.CheckCommand(cwd, trimmed); conflict {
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
	label := customLabel
	if label == "" {
		label = trimmed
	}

	procID := fmt.Sprintf("proc-%d", m.idSeq.Add(1))
	mp := &managedProc{
		id:      procID,
		command: trimmed,
		label:   label,
		cwd:     cwd,
		ring:    dsa.NewRingBuffer(dsa.DefaultRingBufferCapacity),
		stacked: instantStack,
		urgency: dsa.PriorityRunning,
	}

	if !instantStack {
		emit("pty:output", OutputPayload{
			TargetID: "main",
			Data:     fmt.Sprintf("\r\n\x1b[38;5;81m❯\x1b[0m \x1b[1m%s\x1b[0m\r\n", trimmed),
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

	// Start FR-3 Grace Period Timer (default 1500ms)
	if timeoutMs <= 0 {
		timeoutMs = 1500
	}
	mp.mu.Lock()
	if !mp.exited {
		mp.timer = time.AfterFunc(time.Duration(timeoutMs)*time.Millisecond, func() {
			m.promoteToStack(mp, wsTag, sess.PID(), true)
		})
	}
	mp.mu.Unlock()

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
	m.CollisionGuard.RegisterCommand(mp.id, mp.cwd, mp.command)

	m.mu.Lock()
	if m.activeFg == mp {
		m.activeFg = nil
	}
	emit := m.emit
	m.mu.Unlock()

	if fromTimer {
		pos := m.ProcessStack.Len()
		emit("pty:output", OutputPayload{
			TargetID: "main",
			Data:     fmt.Sprintf("\r\n\x1b[38;5;81m↳ Detached to Process Stack [Alt+%d]: %s\x1b[0m\r\n", pos, mp.label),
		})
	}

	emit("process:added", ProcessStatePayload{
		Process:       info,
		Urgency:       dsa.PriorityRunning.String(),
		InitialReplay: replay,
	})
}

func (m *Manager) handleChunk(mp *managedProc, data []byte) {
	text := string(data)

	mp.mu.Lock()
	// Append full raw bytes into replay buffer until promoted (capped reasonably at 256KB)
	if !mp.stacked && mp.rawReplay.Len() < 256*1024 {
		mp.rawReplay.WriteString(text)
	}
	// Ingest normalized lines into fixed-capacity RingBuffer (FR-3 / NFR Bounded Memory)
	combined := mp.partial + strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(combined, "\n")
	if len(lines) > 1 {
		mp.ring.AppendLines(lines[:len(lines)-1])
	}
	mp.partial = lines[len(lines)-1]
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

	m.mu.Lock()
	if m.activeFg == mp {
		m.activeFg = nil
	}
	exitMode := m.settings.ExitPillMode
	emit := m.emit
	m.mu.Unlock()

	if !isStacked {
		m.mu.Lock()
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
