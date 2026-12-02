//go:build windows

package manager

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"interm/internal/dsa"
	"interm/internal/pty"
	"interm/internal/workspace"
)

// WorkspaceState aggregates detected workspace metadata, Git status, parsed VS Code tasks,
// and saved bookmarks for the frontend workspace strip and Options menu (FR-12..FR-16).
type WorkspaceState struct {
	Info             workspace.WorkspaceInfo `json:"info"`
	Git              workspace.GitStatus     `json:"git"`
	Tasks            []dsa.TaskNode          `json:"tasks"`
	DefaultTaskLabel string                  `json:"defaultTaskLabel,omitempty"`
	TaskError        string                  `json:"taskError,omitempty"`
	Bookmarks        []workspace.Bookmark    `json:"bookmarks"`
}

// GetWorkspaceState returns the currently cached workspace, Git, tasks, and bookmarks state.
func (m *Manager) GetWorkspaceState() WorkspaceState {
	m.mu.RLock()
	defer m.mu.RUnlock()

	tasks := make([]dsa.TaskNode, len(m.wsTasks))
	copy(tasks, m.wsTasks)
	bms := make([]workspace.Bookmark, len(m.bookmarks))
	copy(bms, m.bookmarks)

	return WorkspaceState{
		Info:             m.wsInfo,
		Git:              m.gitStatus,
		Tasks:            tasks,
		DefaultTaskLabel: m.defaultTaskLabel,
		TaskError:        m.wsTaskError,
		Bookmarks:        bms,
	}
}

// RefreshWorkspace re-detects workspace markers (FR-12), loads .vscode/tasks.json into TaskDAG
// and CommandTrie (FR-13, FR-8), and triggers async Git status refresh (FR-14).
func (m *Manager) RefreshWorkspace() WorkspaceState {
	m.mu.RLock()
	cwd := m.cwd
	det := m.detector
	m.mu.RUnlock()

	info := det.Detect(cwd)
	var tasks []dsa.TaskNode
	var defaultLabel string
	var taskErrStr string

	if info.HasTasksJSON && info.TasksJSONPath != "" {
		parsed, err := workspace.ParseTasksFile(info.TasksJSONPath, info.Root)
		if err != nil {
			taskErrStr = err.Error()
			m.TaskDAG.Reset()
			m.CommandTrie.ReplaceTasks(nil)
		} else {
			tasks = parsed.Tasks
			defaultLabel = parsed.DefaultLabel
			if dagErr := m.TaskDAG.LoadTasks(tasks); dagErr != nil {
				taskErrStr = dagErr.Error()
			}
			taskCmds := make([]string, 0, len(tasks))
			for _, t := range tasks {
				taskCmds = append(taskCmds, "task "+t.Label)
			}
			m.CommandTrie.ReplaceTasks(taskCmds)
		}
	} else {
		m.TaskDAG.Reset()
		m.CommandTrie.ReplaceTasks(nil)
	}

	m.mu.Lock()
	m.wsInfo = info
	if info.Name != "" {
		m.workspaceTag = info.Name
	} else {
		m.workspaceTag = filepath.Base(cwd)
	}
	m.wsTasks = tasks
	m.defaultTaskLabel = defaultLabel
	m.wsTaskError = taskErrStr
	if !info.IsGitRepo {
		m.gitStatus = workspace.GitStatus{IsRepo: false}
	}
	emit := m.emit
	m.mu.Unlock()

	state := m.GetWorkspaceState()
	emit("workspace:updated", state)

	if info.IsGitRepo {
		m.RefreshGitStatusAsync()
	} else {
		emit("workspace:git", workspace.GitStatus{IsRepo: false})
	}
	return state
}

// RefreshGitStatusAsync runs non-blocking `git status --porcelain=v2 --branch` (FR-14).
func (m *Manager) RefreshGitStatusAsync() {
	m.mu.RLock()
	dir := m.cwd
	isGit := m.wsInfo.IsGitRepo
	emit := m.emit
	m.mu.RUnlock()

	if !isGit || dir == "" {
		return
	}

	go func(targetDir string) {
		st := workspace.FetchGitStatus(context.Background(), targetDir)
		m.mu.Lock()
		// Ignore stale result if cwd changed while git was running
		if m.cwd != targetDir {
			m.mu.Unlock()
			return
		}
		m.gitStatus = st
		m.mu.Unlock()

		emit("workspace:git", st)
	}(dir)
}

// RunVSCodeTask resolves dependsOn via TaskDAG and runs the task chain in topological order (FR-13).
func (m *Manager) RunVSCodeTask(label string, forceStack bool) ExecuteResult {
	targetLabel := strings.TrimSpace(label)
	if targetLabel == "" {
		return ExecuteResult{Started: false, Error: "task label required"}
	}

	m.mu.RLock()
	emit := m.emit
	wsRoot := m.wsInfo.Root
	shellPath := m.shell.Path
	cols, rows := m.cols, m.rows
	m.mu.RUnlock()

	targetTask, ok := m.TaskDAG.GetTask(targetLabel)
	if !ok {
		msg := fmt.Sprintf("VS Code task %q not found in .vscode/tasks.json", targetLabel)
		emit("pty:output", OutputPayload{
			TargetID: "main",
			Data:     fmt.Sprintf("\r\n\x1b[31m[task] %s\x1b[0m\r\n", msg),
		})
		return ExecuteResult{Started: false, Error: msg}
	}

	levels, err := m.TaskDAG.ExecutionLevels(targetLabel)
	if err != nil {
		var cycleErr *dsa.CycleError
		errText := err.Error()
		if errors.As(err, &cycleErr) {
			errText = cycleErr.Error()
		}
		emit("pty:output", OutputPayload{
			TargetID: "main",
			Data:     fmt.Sprintf("\r\n\x1b[31m[TaskDAG Error] %s\x1b[0m\r\n", errText),
		})
		return ExecuteResult{Started: false, Error: errText}
	}

	// Execute prerequisite waves (all levels before the final target wave) synchronously in a goroutine
	if len(levels) > 1 {
		prereqWaves := levels[:len(levels)-1]
		emit("pty:output", OutputPayload{
			TargetID: "main",
			Data:     fmt.Sprintf("\r\n\x1b[38;5;81m[TaskDAG]\x1b[0m Running prerequisites for \x1b[1m%s\x1b[0m (%s)\r\n", targetLabel, targetTask.DependsOrder),
		})

		go func() {
			for _, wave := range prereqWaves {
				if targetTask.DependsOrder == "parallel" && len(wave) > 1 {
					var wg sync.WaitGroup
					var failMu sync.Mutex
					var firstFail string
					for _, depLabel := range wave {
						wg.Add(1)
						go func(lbl string) {
							defer wg.Done()
							if code := m.runTaskBlocking(lbl, wsRoot, shellPath, cols, rows, emit); code != 0 {
								failMu.Lock()
								if firstFail == "" {
									firstFail = fmt.Sprintf("prerequisite task %q exited with code %d", lbl, code)
								}
								failMu.Unlock()
							}
						}(depLabel)
					}
					wg.Wait()
					if firstFail != "" {
						emit("pty:output", OutputPayload{
							TargetID: "main",
							Data:     fmt.Sprintf("\r\n\x1b[31m[TaskDAG Aborted] %s\x1b[0m\r\n", firstFail),
						})
						return
					}
				} else {
					for _, depLabel := range wave {
						if code := m.runTaskBlocking(depLabel, wsRoot, shellPath, cols, rows, emit); code != 0 {
							emit("pty:output", OutputPayload{
								TargetID: "main",
								Data:     fmt.Sprintf("\r\n\x1b[31m[TaskDAG Aborted] prerequisite task %q exited with code %d\x1b[0m\r\n", depLabel, code),
							})
							return
						}
					}
				}
			}

			// All prerequisites succeeded -> launch target task
			m.launchTargetTask(targetTask, wsRoot, forceStack)
		}()

		return ExecuteResult{Started: true, Stacked: targetTask.IsBackground || forceStack}
	}

	return m.launchTargetTask(targetTask, wsRoot, forceStack)
}

func (m *Manager) launchTargetTask(task dsa.TaskNode, wsRoot string, forceStack bool) ExecuteResult {
	cmd := workspace.FormatTaskCommand(task)
	if cmd == "" {
		return ExecuteResult{Started: true}
	}
	cwd := task.Cwd
	if cwd == "" {
		cwd = wsRoot
	}
	stackImmediately := forceStack || task.IsBackground
	return m.executeCommandInternal(cmd, stackImmediately, "task: "+task.Label, cwd, false)
}

func (m *Manager) runTaskBlocking(label, wsRoot, shellPath string, cols, rows int, emit EventEmitter) int {
	task, ok := m.TaskDAG.GetTask(label)
	if !ok {
		return 1
	}
	cmd := workspace.FormatTaskCommand(task)
	if cmd == "" {
		return 0
	}
	cwd := task.Cwd
	if cwd == "" {
		cwd = wsRoot
	}

	emit("pty:output", OutputPayload{
		TargetID: "main",
		Data:     fmt.Sprintf("\x1b[90m  ▸ [prereq] %s: %s\x1b[0m\r\n", task.Label, cmd),
	})

	exitCh := make(chan int, 1)
	sess, err := pty.StartSession(pty.SessionOptions{
		Command:   cmd,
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
			exitCh <- exitCode
		},
	})
	if err != nil {
		emit("pty:output", OutputPayload{
			TargetID: "main",
			Data:     fmt.Sprintf("\x1b[31m  ✗ [prereq %s] %s\x1b[0m\r\n", task.Label, err.Error()),
		})
		return 1
	}
	_ = sess
	return <-exitCh
}

// OpenInVSCode implements FR-15 quick-action chip (`code .`).
func (m *Manager) OpenInVSCode() error {
	m.mu.RLock()
	dir := m.wsInfo.Root
	if dir == "" {
		dir = m.cwd
	}
	m.mu.RUnlock()

	cmd := exec.Command("cmd", "/c", "code", ".")
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}

// OpenInExplorer implements FR-15 quick-action chip (`explorer .`).
func (m *Manager) OpenInExplorer() error {
	m.mu.RLock()
	dir := m.cwd
	m.mu.RUnlock()

	cmd := exec.Command("explorer.exe", dir)
	return cmd.Start()
}

// GetWorkspaces returns saved workspace bookmarks (FR-16).
func (m *Manager) GetWorkspaces() []workspace.Bookmark {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]workspace.Bookmark, len(m.bookmarks))
	copy(out, m.bookmarks)
	return out
}

// BookmarkCurrentWorkspace saves the active cwd (or workspace root) to workspaces.json (FR-16).
func (m *Manager) BookmarkCurrentWorkspace(customName string) []workspace.Bookmark {
	m.mu.RLock()
	path := m.cwd
	defaultName := m.workspaceTag
	m.mu.RUnlock()

	name := strings.TrimSpace(customName)
	if name == "" {
		name = defaultName
	}
	if name == "" {
		name = filepath.Base(path)
	}
	return m.upsertBookmark(name, path)
}

// PickAndBookmarkWorkspace opens the native Windows directory picker and saves the chosen folder (FR-16).
func (m *Manager) PickAndBookmarkWorkspace() ([]workspace.Bookmark, error) {
	m.mu.RLock()
	pick := m.pickDirFn
	m.mu.RUnlock()

	if pick == nil {
		return m.GetWorkspaces(), errors.New("directory picker unavailable")
	}
	dir, err := pick()
	if err != nil || strings.TrimSpace(dir) == "" {
		return m.GetWorkspaces(), err
	}
	return m.upsertBookmark(filepath.Base(dir), dir), nil
}

// RenameWorkspace renames an existing bookmarked workspace by path (FR-16 / FR-17).
func (m *Manager) RenameWorkspace(path, newName string) []workspace.Bookmark {
	trimmedName := strings.TrimSpace(newName)
	normTarget := strings.ToLower(filepath.Clean(path))
	if trimmedName == "" {
		return m.GetWorkspaces()
	}

	m.mu.Lock()
	for i := range m.bookmarks {
		if strings.ToLower(filepath.Clean(m.bookmarks[i].Path)) == normTarget {
			m.bookmarks[i].Name = trimmedName
			break
		}
	}
	bms := m.persistBookmarksLocked()
	emit := m.emit
	m.mu.Unlock()

	emit("workspace:bookmarks", bms)
	return bms
}

// RemoveWorkspace deletes a bookmarked workspace by path (FR-16 / FR-17).
func (m *Manager) RemoveWorkspace(path string) []workspace.Bookmark {
	normTarget := strings.ToLower(filepath.Clean(path))

	m.mu.Lock()
	filtered := make([]workspace.Bookmark, 0, len(m.bookmarks))
	for _, b := range m.bookmarks {
		if strings.ToLower(filepath.Clean(b.Path)) != normTarget {
			filtered = append(filtered, b)
		}
	}
	m.bookmarks = filtered
	bms := m.persistBookmarksLocked()
	emit := m.emit
	m.mu.Unlock()

	emit("workspace:bookmarks", bms)
	return bms
}

// SwitchWorkspace switches main prompt cwd to the bookmarked path, refreshes workspace/tasks/git,
// and preserves all running Top Bar pills tagged with their originating workspace (FR-16).
func (m *Manager) SwitchWorkspace(path string) error {
	if err := m.ChangeDirectory(path); err != nil {
		return err
	}

	normTarget := strings.ToLower(filepath.Clean(path))
	m.mu.Lock()
	for i := range m.bookmarks {
		if strings.ToLower(filepath.Clean(m.bookmarks[i].Path)) == normTarget {
			m.bookmarks[i].LastOpened = time.Now().UTC()
			if m.bookmarks[i].Name != "" {
				m.workspaceTag = m.bookmarks[i].Name
			}
			break
		}
	}
	bms := m.persistBookmarksLocked()
	emit := m.emit
	m.mu.Unlock()

	emit("workspace:bookmarks", bms)
	return nil
}

// OpenWorkspaceInNewWindow launches an independent InTerm instance initialized at path (FR-16).
func (m *Manager) OpenWorkspaceInNewWindow(path string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "--cwd", filepath.Clean(path))
	return cmd.Start()
}

func (m *Manager) upsertBookmark(name, path string) []workspace.Bookmark {
	cleaned := filepath.Clean(path)
	normTarget := strings.ToLower(cleaned)
	now := time.Now().UTC()

	m.mu.Lock()
	found := false
	for i := range m.bookmarks {
		if strings.ToLower(filepath.Clean(m.bookmarks[i].Path)) == normTarget {
			m.bookmarks[i].Name = name
			m.bookmarks[i].LastOpened = now
			found = true
			break
		}
	}
	if !found {
		m.bookmarks = append(m.bookmarks, workspace.Bookmark{
			Name:       name,
			Path:       cleaned,
			LastOpened: now,
		})
	}
	bms := m.persistBookmarksLocked()
	emit := m.emit
	m.mu.Unlock()

	emit("workspace:bookmarks", bms)
	return bms
}

func (m *Manager) persistBookmarksLocked() []workspace.Bookmark {
	if m.wsStore != nil {
		_ = m.wsStore.SaveBookmarks(m.bookmarks)
	}
	out := make([]workspace.Bookmark, len(m.bookmarks))
	copy(out, m.bookmarks)
	return out
}
