package dsa

import (
	"errors"
	"sync"
	"time"
)

// ProcessStatus represents the lifecycle state of a managed background process.
type ProcessStatus string

const (
	ProcessRunning ProcessStatus = "RUNNING"
	ProcessExited  ProcessStatus = "EXITED"
	ProcessCrashed ProcessStatus = "CRASHED"
)

// ProcessInfo captures the metadata displayed on a Top Process Stack Bar pill.
type ProcessInfo struct {
	ID           string        `json:"id"`
	PID          int           `json:"pid"`
	Command      string        `json:"command"`
	Label        string        `json:"label"`
	Cwd          string        `json:"cwd"`
	WorkspaceTag string        `json:"workspaceTag"`
	Status       ProcessStatus `json:"status"`
	ExitCode     int           `json:"exitCode"`
	Port         int           `json:"port,omitempty"`
	StartedAt    time.Time     `json:"startedAt"`
	EndedAt      *time.Time    `json:"endedAt,omitempty"`
	// OwnerID is the pill that started this one through the FR-22 control interface ("" = the user).
	// Always serialized, so agents see an explicit "" for user-owned pills.
	OwnerID string `json:"ownerId"`
}

// ProcessStackStats exposes live read-only instrumentation metrics for FR-11.
type ProcessStackStats struct {
	ActiveCount     int      `json:"activeCount"`
	RunningCount    int      `json:"runningCount"`
	TraversalOrder  []string `json:"traversalOrder"`
	TotalInserts    uint64   `json:"totalInserts"`
	TotalDeletes    uint64   `json:"totalDeletes"`
	TotalLookups    uint64   `json:"totalLookups"`
	TotalPromotions uint64   `json:"totalPromotions"`
	AgentOwnedCount int      `json:"agentOwnedCount"` // pills started by an agent (FR-22)
}

var (
	ErrDuplicateProcessID = errors.New("dsa: duplicate process id")
	ErrEmptyProcessID     = errors.New("dsa: empty process id")
	ErrProcessNotFound    = errors.New("dsa: process not found")
)

type processNode struct {
	info ProcessInfo
	prev *processNode
	next *processNode
}

// ProcessStack implements an ordered top-bar process stack backed by a
// Doubly Linked List + Hash Map (ID -> *processNode) plus a PID index for
// O(1) insert, delete, lookup, and promotion.
type ProcessStack struct {
	mu      sync.RWMutex
	head    *processNode
	tail    *processNode
	byID    map[string]*processNode
	byPID   map[int]*processNode
	count   int
	running int

	totalInserts    uint64
	totalDeletes    uint64
	totalLookups    uint64
	totalPromotions uint64
}

// NewProcessStack initializes an empty ProcessStack.
func NewProcessStack() *ProcessStack {
	return &ProcessStack{
		byID:  make(map[string]*processNode),
		byPID: make(map[int]*processNode),
	}
}

// Push appends a process to the tail of the stack in O(1) time so existing
// Alt+1..9 pill positions remain stable.
func (ps *ProcessStack) Push(info ProcessInfo) error {
	ps.mu.Lock()
	defer ps.mu.Unlock()

	if info.ID == "" {
		return ErrEmptyProcessID
	}
	if _, exists := ps.byID[info.ID]; exists {
		return ErrDuplicateProcessID
	}
	if info.Status == "" {
		info.Status = ProcessRunning
	}
	if info.StartedAt.IsZero() {
		info.StartedAt = time.Now()
	}

	node := &processNode{info: cloneProcessInfo(info)}
	if ps.tail == nil {
		ps.head = node
		ps.tail = node
	} else {
		node.prev = ps.tail
		ps.tail.next = node
		ps.tail = node
	}

	ps.byID[info.ID] = node
	if info.PID > 0 {
		ps.byPID[info.PID] = node
	}
	ps.count++
	if info.Status == ProcessRunning {
		ps.running++
	}
	ps.totalInserts++
	return nil
}

// Get retrieves a process by its ID in O(1) time.
func (ps *ProcessStack) Get(id string) (ProcessInfo, bool) {
	ps.mu.Lock()
	defer ps.mu.Unlock()

	ps.totalLookups++
	node, ok := ps.byID[id]
	if !ok {
		return ProcessInfo{}, false
	}
	return cloneProcessInfo(node.info), true
}

// GetByPID retrieves a process by its OS PID in O(1) time.
func (ps *ProcessStack) GetByPID(pid int) (ProcessInfo, bool) {
	ps.mu.Lock()
	defer ps.mu.Unlock()

	ps.totalLookups++
	if pid <= 0 {
		return ProcessInfo{}, false
	}
	node, ok := ps.byPID[pid]
	if !ok {
		return ProcessInfo{}, false
	}
	return cloneProcessInfo(node.info), true
}

// Update mutates a process entry in place in O(1) time, maintaining running
// counts and PID index consistency.
func (ps *ProcessStack) Update(id string, mutate func(p *ProcessInfo)) error {
	ps.mu.Lock()
	defer ps.mu.Unlock()

	ps.totalLookups++
	node, ok := ps.byID[id]
	if !ok {
		return ErrProcessNotFound
	}

	oldPID := node.info.PID
	oldStatus := node.info.Status

	mutate(&node.info)
	// Preserve immutable ID.
	node.info.ID = id

	if oldPID != node.info.PID {
		if oldPID > 0 && ps.byPID[oldPID] == node {
			delete(ps.byPID, oldPID)
		}
		if node.info.PID > 0 {
			ps.byPID[node.info.PID] = node
		}
	}

	if oldStatus == ProcessRunning && node.info.Status != ProcessRunning {
		ps.running--
	} else if oldStatus != ProcessRunning && node.info.Status == ProcessRunning {
		ps.running++
	}
	return nil
}

// Promote moves an existing process node to the head of the stack in O(1) time.
func (ps *ProcessStack) Promote(id string) error {
	ps.mu.Lock()
	defer ps.mu.Unlock()

	ps.totalLookups++
	node, ok := ps.byID[id]
	if !ok {
		return ErrProcessNotFound
	}
	if node == ps.head {
		ps.totalPromotions++
		return nil
	}

	ps.unlink(node)
	node.prev = nil
	node.next = ps.head
	if ps.head != nil {
		ps.head.prev = node
	} else {
		ps.tail = node
	}
	ps.head = node
	ps.totalPromotions++
	return nil
}

// MoveRelative repositions sourceID immediately before or after targetID in O(1) time
// using Doubly Linked List pointer relinking (supports drag-and-drop pill reordering).
func (ps *ProcessStack) MoveRelative(sourceID, targetID string, after bool) error {
	ps.mu.Lock()
	defer ps.mu.Unlock()

	ps.totalLookups += 2
	if sourceID == targetID {
		return nil
	}
	src, ok := ps.byID[sourceID]
	if !ok {
		return ErrProcessNotFound
	}
	dst, ok := ps.byID[targetID]
	if !ok {
		return ErrProcessNotFound
	}

	ps.unlink(src)
	if after {
		src.prev = dst
		src.next = dst.next
		if dst.next != nil {
			dst.next.prev = src
		} else {
			ps.tail = src
		}
		dst.next = src
	} else {
		src.next = dst
		src.prev = dst.prev
		if dst.prev != nil {
			dst.prev.next = src
		} else {
			ps.head = src
		}
		dst.prev = src
	}

	ps.totalPromotions++
	return nil
}

// HeadID returns the ID of the node currently at the front of the stack in O(1) time.
func (ps *ProcessStack) HeadID() string {
	ps.mu.RLock()
	defer ps.mu.RUnlock()
	if ps.head == nil {
		return ""
	}
	return ps.head.info.ID
}

// Remove deletes a process node by ID in O(1) time.
func (ps *ProcessStack) Remove(id string) (ProcessInfo, bool) {
	ps.mu.Lock()
	defer ps.mu.Unlock()

	node, ok := ps.byID[id]
	if !ok {
		return ProcessInfo{}, false
	}

	ps.unlink(node)
	delete(ps.byID, id)
	if node.info.PID > 0 && ps.byPID[node.info.PID] == node {
		delete(ps.byPID, node.info.PID)
	}
	ps.count--
	if node.info.Status == ProcessRunning {
		ps.running--
	}
	ps.totalDeletes++
	return cloneProcessInfo(node.info), true
}

// GetByPosition returns the 0-based positional entry (for Alt+1..9 shortcuts).
func (ps *ProcessStack) GetByPosition(index int) (ProcessInfo, bool) {
	ps.mu.Lock()
	defer ps.mu.Unlock()

	ps.totalLookups++
	if index < 0 || index >= ps.count {
		return ProcessInfo{}, false
	}
	curr := ps.head
	for i := 0; i < index && curr != nil; i++ {
		curr = curr.next
	}
	if curr == nil {
		return ProcessInfo{}, false
	}
	return cloneProcessInfo(curr.info), true
}

// NextAfter returns the ID immediately following currentID (wrapping to head)
// to support Ctrl+Tab cycling in O(1) time.
func (ps *ProcessStack) NextAfter(currentID string) (ProcessInfo, bool) {
	ps.mu.Lock()
	defer ps.mu.Unlock()

	ps.totalLookups++
	if ps.head == nil {
		return ProcessInfo{}, false
	}
	node, ok := ps.byID[currentID]
	if !ok || node.next == nil {
		return cloneProcessInfo(ps.head.info), true
	}
	return cloneProcessInfo(node.next.info), true
}

// List returns all processes ordered from head to tail.
func (ps *ProcessStack) List() []ProcessInfo {
	ps.mu.RLock()
	defer ps.mu.RUnlock()

	out := make([]ProcessInfo, 0, ps.count)
	for curr := ps.head; curr != nil; curr = curr.next {
		out = append(out, cloneProcessInfo(curr.info))
	}
	return out
}

// Len returns the number of nodes in the stack.
func (ps *ProcessStack) Len() int {
	ps.mu.RLock()
	defer ps.mu.RUnlock()
	return ps.count
}

// RunningCount returns the number of processes currently in ProcessRunning state.
func (ps *ProcessStack) RunningCount() int {
	ps.mu.RLock()
	defer ps.mu.RUnlock()
	return ps.running
}

// Stats returns a read-only live instrumentation snapshot for FR-11.
func (ps *ProcessStack) Stats() ProcessStackStats {
	ps.mu.RLock()
	defer ps.mu.RUnlock()

	order := make([]string, 0, ps.count)
	owned := 0
	for curr := ps.head; curr != nil; curr = curr.next {
		order = append(order, curr.info.ID)
		if curr.info.OwnerID != "" {
			owned++
		}
	}
	return ProcessStackStats{
		AgentOwnedCount: owned,
		ActiveCount:     ps.count,
		RunningCount:    ps.running,
		TraversalOrder:  order,
		TotalInserts:    ps.totalInserts,
		TotalDeletes:    ps.totalDeletes,
		TotalLookups:    ps.totalLookups,
		TotalPromotions: ps.totalPromotions,
	}
}

func (ps *ProcessStack) unlink(node *processNode) {
	if node.prev != nil {
		node.prev.next = node.next
	} else {
		ps.head = node.next
	}
	if node.next != nil {
		node.next.prev = node.prev
	} else {
		ps.tail = node.prev
	}
	node.prev = nil
	node.next = nil
}

func cloneProcessInfo(in ProcessInfo) ProcessInfo {
	cp := in
	if in.EndedAt != nil {
		t := *in.EndedAt
		cp.EndedAt = &t
	}
	return cp
}
