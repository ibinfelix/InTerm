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
			// Filter any external dependsOn references not declared in tasks.json so all defined
			// tasks still load into TaskDAG (while preserving all internal edges for cycle detection).
			known := make(map[string]struct{}, len(tasks))
			for _, t := range tasks {
				known[t.Label] = struct{}{}
			}
			dagNodes := make([]dsa.TaskNode, len(tasks))
			for i, t := range tasks {
				cp := t
				if len(t.DependsOn) > 0 {
					filtered := make([]string, 0, len(t.DependsOn))
					for _, dep := range t.DependsOn {
						if _, ok := known[dep]; ok {
							filtered = append(filtered, dep)
						}
					}
					cp.DependsOn = filtered
				}
				dagNodes[i] = cp
			}
			if dagErr := m.TaskDAG.LoadTasks(dagNodes); dagErr != nil {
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

	batch := &taskBatch{} // FR-21: only the first pill of this launch may open maximized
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

	// Execute prerequisite waves honoring strict topological dependency ordering (S4):
	// Every task strictly waits for all of its own prerequisites in TaskDAG before starting.
	// - Finite prerequisites (e.g., `docker compose up -d`, `db:start`, `build`) run to completion
	//   and must exit with code 0 before dependents launch.
	// - Background prerequisites (`isBackground: true`, e.g., DB daemon) launch into their own pill
	//   and signal readiness (detected listening port, ready log cue, or 2.5s warmup) before
	//   dependents launch.
	// - Leaf tasks of a parallel compound task launch simultaneously into separate Top Bar pills
	//   once their respective prerequisites are satisfied.
	if len(levels) > 1 {
		// Determine which tasks have a downstream task depending on them (excluding empty composite root)
		hasRealDependents := make(map[string]bool)
		allTaskSet := make(map[string]bool)
		for _, wave := range levels {
			for _, lbl := range wave {
				allTaskSet[lbl] = true
			}
		}
		for lbl := range allTaskSet {
			t, ok := m.TaskDAG.GetTask(lbl)
			if !ok {
				continue
			}
			// If this task is the composite target with no command, its direct deps are leaf services
			// unless another task with a command ALSO depends on them.
			if lbl == targetLabel && strings.TrimSpace(workspace.FormatTaskCommand(t)) == "" {
				continue
			}
			for _, dep := range t.DependsOn {
				if allTaskSet[dep] {
					hasRealDependents[dep] = true
				}
			}
		}

		// Launch immediate Wave-0 leaf tasks synchronously if there are NO multi-hop dependencies
		// (preserves instant UI/test pill creation for flat parallel tasks like `dev-all -> [api, web]`).
		if len(levels) == 2 && targetTask.DependsOrder == "parallel" && strings.TrimSpace(workspace.FormatTaskCommand(targetTask)) == "" {
			launchedAny := false
			for _, depLabel := range levels[0] {
				depTask, exists := m.TaskDAG.GetTask(depLabel)
				if !exists {
					continue
				}
				cmd := workspace.FormatTaskCommand(depTask)
				if cmd == "" {
					continue
				}
				cwd := depTask.Cwd
				if cwd == "" {
					cwd = wsRoot
				}
				res := m.executeCommandInternal(cmd, true, "task: "+depTask.Label, cwd, false, batch.next(), "")
				if res.Started {
					launchedAny = true
				}
			}
			return ExecuteResult{Started: launchedAny, Stacked: launchedAny}
		}

		// Multi-level or sequential DAG: execute wave-by-wave with strict completion/readiness barriers!
		prereqWaves := levels[:len(levels)-1]
		go func() {
			for _, wave := range prereqWaves {
				runWaveSequential := targetTask.DependsOrder == "sequence"
				if runWaveSequential {
					for _, depLabel := range wave {
						if err := m.runPrereqTaskWithBarrier(depLabel, wsRoot, hasRealDependents[depLabel], emit, batch); err != nil {
							emit("pty:output", OutputPayload{
								TargetID: "main",
								Data:     fmt.Sprintf("\r\n\x1b[31m[TaskDAG Aborted] %s\x1b[0m\r\n", err.Error()),
							})
							return
						}
					}
					continue
				}

				// Within a wave, tasks have no dependencies on each other -> run concurrently,
				// waiting on all prerequisites in this wave before advancing to the next wave!
				var wg sync.WaitGroup
				var failMu sync.Mutex
				var firstErr error
				for _, depLabel := range wave {
					wg.Add(1)
					go func(lbl string) {
						defer wg.Done()
						if err := m.runPrereqTaskWithBarrier(lbl, wsRoot, hasRealDependents[lbl], emit, batch); err != nil {
							failMu.Lock()
							if firstErr == nil {
								firstErr = err
							}
							failMu.Unlock()
						}
					}(depLabel)
				}
				wg.Wait()
				if firstErr != nil {
					emit("pty:output", OutputPayload{
						TargetID: "main",
						Data:     fmt.Sprintf("\r\n\x1b[31m[TaskDAG Aborted] %s\x1b[0m\r\n", firstErr.Error()),
					})
					return
				}
			}

			// All prerequisite waves satisfied -> launch target task (if it defines its own command)
			if strings.TrimSpace(workspace.FormatTaskCommand(targetTask)) != "" {
				m.launchTargetTask(targetTask, wsRoot, forceStack || targetTask.DependsOrder == "parallel", batch)
			}
		}()

		return ExecuteResult{Started: true, Stacked: true}
	}

	return m.launchTargetTask(targetTask, wsRoot, forceStack, batch)
}

// runPrereqTaskWithBarrier launches a prerequisite task as a Top Bar pill and waits until
// it either finishes cleanly (finite task) or becomes ready (background daemon task) before
// allowing downstream dependent tasks to start.
func (m *Manager) runPrereqTaskWithBarrier(label, wsRoot string, hasDependents bool, emit EventEmitter, batch *taskBatch) error {
	depTask, exists := m.TaskDAG.GetTask(label)
	if !exists {
		return fmt.Errorf("prerequisite task %q not found", label)
	}
	cmd := workspace.FormatTaskCommand(depTask)
	if cmd == "" {
		return nil
	}
	cwd := depTask.Cwd
	if cwd == "" {
		cwd = wsRoot
	}

	res := m.executeCommandInternal(cmd, true, "task: "+depTask.Label, cwd, false, batch.next(), "")
	if !res.Started {
		if res.Collision != nil {
			// Prerequisite service (e.g., DB) is ALREADY running in another pill -> treat as ready!
			return nil
		}
		if res.Error != "" {
			return fmt.Errorf("prerequisite task %q failed to start: %s", label, res.Error)
		}
		return fmt.Errorf("prerequisite task %q failed to start", label)
	}

	// If no downstream task waits on this pill (e.g. a sibling leaf service), return immediately
	if !hasDependents {
		return nil
	}

	m.mu.RLock()
	mp := m.procs[res.ProcessID]
	m.mu.RUnlock()
	if mp == nil {
		return nil
	}

	// Background daemon prerequisite (e.g., postgres/redis/docker watch): wait for port/ready cue or warmup
	if depTask.IsBackground {
		select {
		case code := <-mp.exitCh:
			if code != 0 {
				return fmt.Errorf("background prerequisite %q exited prematurely with code %d", label, code)
			}
			return nil
		case <-mp.readyCh:
			return nil
		case <-time.After(2500 * time.Millisecond):
			return nil
		}
	}

	// Finite prerequisite (e.g., `docker compose up -d`, `migrate`, `build`): MUST exit 0 before next wave!
	code := <-mp.exitCh
	if code != 0 {
		return fmt.Errorf("prerequisite task %q exited with code %d", label, code)
	}
	_ = emit
	return nil
}

func (m *Manager) launchTargetTask(task dsa.TaskNode, wsRoot string, forceStack bool, batch *taskBatch) ExecuteResult {
	cmd := workspace.FormatTaskCommand(task)
	if cmd == "" {
		return ExecuteResult{Started: true}
	}
	cwd := task.Cwd
	if cwd == "" {
		cwd = wsRoot
	}
	stackImmediately := forceStack || task.IsBackground
	return m.executeCommandInternal(cmd, stackImmediately, "task: "+task.Label, cwd, false, batch.next(), "")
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
		Env:       m.pillEnvFor(""), // FR-22 discovery (a prerequisite run has no pill of its own)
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
