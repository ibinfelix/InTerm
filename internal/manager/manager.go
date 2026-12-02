package manager

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"interm/internal/dsa"
	"interm/internal/pty"
)

// EventEmitter abstracts Wails v3 event emission so Manager is cleanly unit-testable.
type EventEmitter func(eventName string, data any)

// OutputPayload is emitted over Wails events for both main viewport and stacked processes.
type OutputPayload struct {
	TargetID string `json:"targetId"` // "main" or processID
	Data     string `json:"data"`
}

// CommandDonePayload notifies the frontend when a foreground command completes.
type CommandDonePayload struct {
	Command  string `json:"command"`
	ExitCode int    `json:"exitCode"`
	Duration int64  `json:"durationMs"`
}

// InitState returns bootstrap data for the frontend on startup.
type InitState struct {
	Cwd        string              `json:"cwd"`
	Shell      pty.ShellResolution `json:"shell"`
	Processes  []dsa.ProcessInfo   `json:"processes"`
	History    []string            `json:"history"`
}

// Manager orchestrates ConPTY sessions, DSA structures, and Wails IPC bindings.
type Manager struct {
	mu           sync.RWMutex
	cwd          string
	shell        pty.ShellResolution
	emit         EventEmitter
	activeFg     *pty.Session
	activeFgCmd  string
	history      []string
	cols         int
	rows         int

	// Core DSA instances (Milestone 1)
	ProcessStack   *dsa.ProcessStack
	AttentionQueue *dsa.AttentionQueue
	CommandTrie    *dsa.CommandTrie
	CollisionGuard *dsa.CollisionGuard
	TaskDAG        *dsa.TaskDAG
	RingBuffers    map[string]*dsa.RingBuffer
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

	return &Manager{
		cwd:            cwd,
		shell:          shell,
		emit:           emit,
		cols:           120,
		rows:           30,
		ProcessStack:   dsa.NewProcessStack(),
		AttentionQueue: dsa.NewAttentionQueue(),
		CommandTrie:    dsa.NewCommandTrie(),
		CollisionGuard: dsa.NewCollisionGuard(),
		TaskDAG:        dsa.NewTaskDAG(),
		RingBuffers:    make(map[string]*dsa.RingBuffer),
	}, nil
}

// SetEmitter attaches or replaces the event emitter after Wails app creation.
func (m *Manager) SetEmitter(emit EventEmitter) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if emit != nil {
		m.emit = emit
	}
}

// GetInitState returns initial shell, cwd, processes, and command history for the UI.
func (m *Manager) GetInitState() InitState {
	m.mu.RLock()
	defer m.mu.RUnlock()

	hist := make([]string, len(m.history))
	copy(hist, m.history)
	return InitState{
		Cwd:       m.cwd,
		Shell:     m.shell,
		Processes: m.ProcessStack.List(),
		History:   hist,
	}
}

// ExecuteCommand handles commands submitted from the Blended Pinned Command Dock (FR-2).
func (m *Manager) ExecuteCommand(command string, forceStack bool) error {
	trimmed := strings.TrimSpace(command)
	if trimmed == "" {
		return nil
	}

	m.mu.Lock()
	m.history = append(m.history, trimmed)
	m.CommandTrie.Insert(trimmed, dsa.SourceHistory, 1)
	cwd := m.cwd
	shellPath := m.shell.Path
	cols, rows := m.cols, m.rows
	emit := m.emit
	m.mu.Unlock()

	// Echo command prompt header cleanly in the main viewport
	emit("pty:output", OutputPayload{
		TargetID: "main",
		Data:     fmt.Sprintf("\r\n\x1b[38;5;81m❯\x1b[0m \x1b[1m%s\x1b[0m\r\n", trimmed),
	})

	// Handle built-in directory changes (cd / Set-Location / sl) directly so cwd persists
	if nextDir, isCD := m.tryResolveCD(trimmed, cwd); isCD {
		if err := m.ChangeDirectory(nextDir); err != nil {
			emit("pty:output", OutputPayload{
				TargetID: "main",
				Data:     fmt.Sprintf("\x1b[31mcd: %s\x1b[0m\r\n", err.Error()),
			})
			return err
		}
		emit("pty:command_done", CommandDonePayload{Command: trimmed, ExitCode: 0, Duration: 0})
		return nil
	}

	// Handle clear / cls cleanly in main viewport
	lower := strings.ToLower(trimmed)
	if lower == "clear" || lower == "cls" {
		emit("pty:clear", map[string]string{"targetId": "main"})
		emit("pty:command_done", CommandDonePayload{Command: trimmed, ExitCode: 0, Duration: 0})
		return nil
	}

	startedAt := time.Now()
	sess, err := pty.StartSession(pty.SessionOptions{
		Command:   trimmed,
		Cwd:       cwd,
		Cols:      cols,
		Rows:      rows,
		ShellPath: shellPath,
		OnChunk: func(data []byte) {
			emit("pty:output", OutputPayload{
				TargetID: "main",
				Data:     string(data),
			})
		},
		OnExit: func(exitCode int, _ error) {
			m.mu.Lock()
			if m.activeFgCmd == trimmed {
				m.activeFg = nil
				m.activeFgCmd = ""
			}
			m.mu.Unlock()

			if exitCode != 0 {
				emit("pty:output", OutputPayload{
					TargetID: "main",
					Data:     fmt.Sprintf("\r\n\x1b[31m[exited with code %d]\x1b[0m\r\n", exitCode),
				})
			}
			emit("pty:command_done", CommandDonePayload{
				Command:  trimmed,
				ExitCode: exitCode,
				Duration: time.Since(startedAt).Milliseconds(),
			})
		},
	})
	if err != nil {
		emit("pty:output", OutputPayload{
			TargetID: "main",
			Data:     fmt.Sprintf("\x1b[31mError starting ConPTY: %s\x1b[0m\r\n", err.Error()),
		})
		return err
	}

	m.mu.Lock()
	m.activeFg = sess
	m.activeFgCmd = trimmed
	m.mu.Unlock()

	return nil
}

// SendInput writes raw keystrokes to either "main" foreground session or a stacked processID.
func (m *Manager) SendInput(targetID, data string) error {
	m.mu.RLock()
	fg := m.activeFg
	m.mu.RUnlock()

	if targetID == "main" && fg != nil {
		return fg.Write([]byte(data))
	}
	return nil
}

// Resize updates ConPTY dimensions for the main viewport or a stacked process.
func (m *Manager) Resize(targetID string, cols, rows int) error {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	m.mu.Lock()
	if targetID == "main" {
		m.cols = cols
		m.rows = rows
	}
	fg := m.activeFg
	m.mu.Unlock()

	if targetID == "main" && fg != nil {
		return fg.Resize(cols, rows)
	}
	return nil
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
	m.mu.Unlock()

	emit("pty:cwd", map[string]string{"cwd": resolved})
	return nil
}

// Shutdown terminates any running foreground or stacked sessions cleanly.
func (m *Manager) Shutdown() {
	m.mu.Lock()
	fg := m.activeFg
	m.activeFg = nil
	m.mu.Unlock()

	if fg != nil {
		_ = fg.Kill()
	}
}

func (m *Manager) tryResolveCD(cmd, currentCwd string) (string, bool) {
	// Support drive switch like "D:" or "C:"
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
