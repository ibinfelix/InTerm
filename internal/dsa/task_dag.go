package dsa

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// CycleStatus reports the latest validation outcome of TaskDAG for FR-11.
type CycleStatus string

const (
	CycleStatusEmpty    CycleStatus = "EMPTY"
	CycleStatusOK       CycleStatus = "OK"
	CycleStatusDetected CycleStatus = "CYCLE_DETECTED"
)

// TaskNode holds minimal metadata for a VS Code task vertex in TaskDAG.
type TaskNode struct {
	Label        string   `json:"label"`
	Command      string   `json:"command"`
	Args         []string `json:"args,omitempty"`
	DependsOn    []string `json:"dependsOn,omitempty"`
	DependsOrder string   `json:"dependsOrder,omitempty"` // "sequence" (default) or "parallel"
	IsBackground bool     `json:"isBackground"`
	IsDefault    bool     `json:"isDefault"`
	Cwd          string   `json:"cwd,omitempty"`
}

// CycleError describes a detected circular dependency chain in TaskDAG.
type CycleError struct {
	Cycle []string
}

func (e *CycleError) Error() string {
	return fmt.Sprintf("circular task dependency detected: %s", strings.Join(e.Cycle, " -> "))
}

var (
	ErrTaskNotFound   = errors.New("dsa: task not found in DAG")
	ErrEmptyTaskLabel = errors.New("dsa: empty task label")
)

// TaskDAGStats exposes live read-only instrumentation metrics for FR-11.
type TaskDAGStats struct {
	TaskCount        int         `json:"taskCount"`
	EdgeCount        int         `json:"edgeCount"`
	LastSortOrder    []string    `json:"lastSortOrder"`
	CycleStatus      CycleStatus `json:"cycleStatus"`
	CyclePath        []string    `json:"cyclePath,omitempty"`
	TotalCycleChecks uint64      `json:"totalCycleChecks"`
}

// TaskDAG implements a Directed Acyclic Graph (Adjacency List) with Kahn's
// topological sort and DFS cycle detection in O(V + E) time.
type TaskDAG struct {
	mu    sync.RWMutex
	tasks map[string]TaskNode
	// deps[task] = prerequisites that must run BEFORE task
	deps map[string]map[string]struct{}
	// rev[prereq] = tasks that depend ON prereq
	rev       map[string]map[string]struct{}
	edgeCount int

	lastSortOrder    []string
	cycleStatus      CycleStatus
	cyclePath        []string
	totalCycleChecks uint64
}

// NewTaskDAG creates an empty TaskDAG.
func NewTaskDAG() *TaskDAG {
	return &TaskDAG{
		tasks:       make(map[string]TaskNode),
		deps:        make(map[string]map[string]struct{}),
		rev:         make(map[string]map[string]struct{}),
		cycleStatus: CycleStatusEmpty,
	}
}

// Reset clears all vertices and edges while preserving totalCycleChecks history.
func (g *TaskDAG) Reset() {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.tasks = make(map[string]TaskNode)
	g.deps = make(map[string]map[string]struct{})
	g.rev = make(map[string]map[string]struct{})
	g.edgeCount = 0
	g.lastSortOrder = nil
	g.cycleStatus = CycleStatusEmpty
	g.cyclePath = nil
}

// LoadTasks replaces the graph contents with a workspace's parsed VS Code tasks
// and wires all declared dependsOn edges in O(V + E) time.
func (g *TaskDAG) LoadTasks(nodes []TaskNode) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.tasks = make(map[string]TaskNode, len(nodes))
	g.deps = make(map[string]map[string]struct{}, len(nodes))
	g.rev = make(map[string]map[string]struct{}, len(nodes))
	g.edgeCount = 0
	g.lastSortOrder = nil
	g.cyclePath = nil

	for _, n := range nodes {
		if strings.TrimSpace(n.Label) == "" {
			return ErrEmptyTaskLabel
		}
		g.tasks[n.Label] = n
		if g.deps[n.Label] == nil {
			g.deps[n.Label] = make(map[string]struct{})
		}
		if g.rev[n.Label] == nil {
			g.rev[n.Label] = make(map[string]struct{})
		}
	}

	for _, n := range nodes {
		for _, dep := range n.DependsOn {
			dep = strings.TrimSpace(dep)
			if dep == "" {
				continue
			}
			if _, exists := g.tasks[dep]; !exists {
				return fmt.Errorf("%w: %q referenced by %q", ErrTaskNotFound, dep, n.Label)
			}
			if _, dup := g.deps[n.Label][dep]; !dup {
				g.deps[n.Label][dep] = struct{}{}
				g.rev[dep][n.Label] = struct{}{}
				g.edgeCount++
			}
		}
	}

	if len(g.tasks) == 0 {
		g.cycleStatus = CycleStatusEmpty
		return nil
	}

	_, err := g.topologicalSortLocked()
	return err
}

// AddTask inserts or updates a single task vertex.
func (g *TaskDAG) AddTask(task TaskNode) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if strings.TrimSpace(task.Label) == "" {
		return ErrEmptyTaskLabel
	}
	g.tasks[task.Label] = task
	if g.deps[task.Label] == nil {
		g.deps[task.Label] = make(map[string]struct{})
	}
	if g.rev[task.Label] == nil {
		g.rev[task.Label] = make(map[string]struct{})
	}
	return nil
}

// AddDependency adds a directed edge indicating taskLabel depends on dependsOnLabel.
func (g *TaskDAG) AddDependency(taskLabel, dependsOnLabel string) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if _, ok := g.tasks[taskLabel]; !ok {
		return fmt.Errorf("%w: %q", ErrTaskNotFound, taskLabel)
	}
	if _, ok := g.tasks[dependsOnLabel]; !ok {
		return fmt.Errorf("%w: %q", ErrTaskNotFound, dependsOnLabel)
	}
	if _, exists := g.deps[taskLabel][dependsOnLabel]; !exists {
		g.deps[taskLabel][dependsOnLabel] = struct{}{}
		g.rev[dependsOnLabel][taskLabel] = struct{}{}
		g.edgeCount++
	}
	return nil
}

// GetTask retrieves a task definition by label.
func (g *TaskDAG) GetTask(label string) (TaskNode, bool) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	t, ok := g.tasks[label]
	return t, ok
}

// TopologicalSort computes a full valid execution order across all loaded tasks
// using Kahn's algorithm in O(V + E) time, rejecting cycles with *CycleError.
func (g *TaskDAG) TopologicalSort() ([]string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.topologicalSortLocked()
}

func (g *TaskDAG) topologicalSortLocked() ([]string, error) {
	g.totalCycleChecks++
	if len(g.tasks) == 0 {
		g.cycleStatus = CycleStatusEmpty
		g.lastSortOrder = []string{}
		g.cyclePath = nil
		return []string{}, nil
	}

	inDegree := make(map[string]int, len(g.tasks))
	ready := make([]string, 0)
	for label := range g.tasks {
		deg := len(g.deps[label])
		inDegree[label] = deg
		if deg == 0 {
			ready = append(ready, label)
		}
	}
	sort.Strings(ready)

	order := make([]string, 0, len(g.tasks))
	for len(ready) > 0 {
		curr := ready[0]
		ready = ready[1:]
		order = append(order, curr)

		dependents := sortedKeys(g.rev[curr])
		for _, dep := range dependents {
			inDegree[dep]--
			if inDegree[dep] == 0 {
				ready = insertSorted(ready, dep)
			}
		}
	}

	if len(order) != len(g.tasks) {
		cycle := g.findCycleLocked(nil)
		g.cycleStatus = CycleStatusDetected
		g.cyclePath = cycle
		g.lastSortOrder = nil
		return nil, &CycleError{Cycle: cycle}
	}

	g.cycleStatus = CycleStatusOK
	g.cyclePath = nil
	g.lastSortOrder = order
	return append([]string(nil), order...), nil
}

// ExecutionLevels resolves the prerequisite subgraph for targetLabel into
// topological waves (level 0 has no prerequisites; final level contains targetLabel).
// Supports both FR-13 "sequence" (flatten waves) and "parallel" (run each wave concurrently).
func (g *TaskDAG) ExecutionLevels(targetLabel string) ([][]string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if _, ok := g.tasks[targetLabel]; !ok {
		return nil, fmt.Errorf("%w: %q", ErrTaskNotFound, targetLabel)
	}

	g.totalCycleChecks++

	// Collect reachable prerequisite subgraph via BFS.
	sub := make(map[string]struct{})
	queue := []string{targetLabel}
	sub[targetLabel] = struct{}{}
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		for prereq := range g.deps[curr] {
			if _, seen := sub[prereq]; !seen {
				sub[prereq] = struct{}{}
				queue = append(queue, prereq)
			}
		}
	}

	inDegree := make(map[string]int, len(sub))
	wave := make([]string, 0)
	for label := range sub {
		deg := 0
		for prereq := range g.deps[label] {
			if _, inSub := sub[prereq]; inSub {
				deg++
			}
		}
		inDegree[label] = deg
		if deg == 0 {
			wave = append(wave, label)
		}
	}
	sort.Strings(wave)

	waves := make([][]string, 0)
	visited := 0
	flatOrder := make([]string, 0, len(sub))

	for len(wave) > 0 {
		waves = append(waves, wave)
		flatOrder = append(flatOrder, wave...)
		visited += len(wave)

		nextWave := make([]string, 0)
		for _, curr := range wave {
			for _, dependent := range sortedKeys(g.rev[curr]) {
				if _, inSub := sub[dependent]; !inSub {
					continue
				}
				inDegree[dependent]--
				if inDegree[dependent] == 0 {
					nextWave = append(nextWave, dependent)
				}
			}
		}
		sort.Strings(nextWave)
		wave = nextWave
	}

	if visited != len(sub) {
		cycle := g.findCycleLocked(sub)
		g.cycleStatus = CycleStatusDetected
		g.cyclePath = cycle
		return nil, &CycleError{Cycle: cycle}
	}

	g.cycleStatus = CycleStatusOK
	g.cyclePath = nil
	g.lastSortOrder = flatOrder
	return waves, nil
}

// Stats returns a read-only live instrumentation snapshot for FR-11.
func (g *TaskDAG) Stats() TaskDAGStats {
	g.mu.RLock()
	defer g.mu.RUnlock()

	return TaskDAGStats{
		TaskCount:        len(g.tasks),
		EdgeCount:        g.edgeCount,
		LastSortOrder:    append([]string(nil), g.lastSortOrder...),
		CycleStatus:      g.cycleStatus,
		CyclePath:        append([]string(nil), g.cyclePath...),
		TotalCycleChecks: g.totalCycleChecks,
	}
}

// findCycleLocked runs a 3-color DFS over the dependency edges to extract a concrete cycle path.
func (g *TaskDAG) findCycleLocked(subset map[string]struct{}) []string {
	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := make(map[string]int, len(g.tasks))
	stack := make([]string, 0)
	posInStack := make(map[string]int)

	nodes := make([]string, 0, len(g.tasks))
	for label := range g.tasks {
		if subset != nil {
			if _, ok := subset[label]; !ok {
				continue
			}
		}
		nodes = append(nodes, label)
	}
	sort.Strings(nodes)

	var cycle []string
	var dfs func(u string) bool
	dfs = func(u string) bool {
		color[u] = gray
		posInStack[u] = len(stack)
		stack = append(stack, u)

		for _, v := range sortedKeys(g.deps[u]) {
			if subset != nil {
				if _, ok := subset[v]; !ok {
					continue
				}
			}
			if color[v] == gray {
				start := posInStack[v]
				cycle = append([]string(nil), stack[start:]...)
				cycle = append(cycle, v)
				return true
			}
			if color[v] == white {
				if dfs(v) {
					return true
				}
			}
		}

		stack = stack[:len(stack)-1]
		delete(posInStack, u)
		color[u] = black
		return false
	}

	for _, n := range nodes {
		if color[n] == white {
			if dfs(n) {
				return cycle
			}
		}
	}
	return cycle
}

func sortedKeys(m map[string]struct{}) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func insertSorted(slice []string, val string) []string {
	idx := sort.SearchStrings(slice, val)
	slice = append(slice, "")
	copy(slice[idx+1:], slice[idx:])
	slice[idx] = val
	return slice
}
