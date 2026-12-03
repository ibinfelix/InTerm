package dsa

import (
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// CollisionKind identifies whether a conflict matched a command signature or a port.
type CollisionKind string

const (
	CollisionCommand CollisionKind = "COMMAND"
	CollisionPort    CollisionKind = "PORT"
)

// CollisionMatch describes an existing active process that collides with a candidate spawn or port.
type CollisionMatch struct {
	Kind              CollisionKind `json:"kind"`
	ExistingProcessID string        `json:"existingProcessId"`
	Key               string        `json:"key,omitempty"`
	Port              int           `json:"port,omitempty"`
}

// CollisionGuardStats exposes live read-only instrumentation metrics for FR-11.
type CollisionGuardStats struct {
	ActiveKeys          int      `json:"activeKeys"`
	ActivePorts         int      `json:"activePorts"`
	TrackedKeys         []string `json:"trackedKeys"`
	TrackedPorts        []int    `json:"trackedPorts"`
	TotalChecks         uint64   `json:"totalChecks"`
	PreventedCollisions uint64   `json:"preventedCollisions"`
	BypassedCollisions  uint64   `json:"bypassedCollisions"`
}

// CollisionGuard tracks active (working_dir, command_signature) pairs and detected
// listening ports in O(1) hash maps/sets to guard against duplicate servers/agents.
type CollisionGuard struct {
	mu          sync.RWMutex
	keyToProc   map[string]string
	portToProc  map[int]string
	procToKey   map[string]string
	procToPorts map[string]map[int]struct{}

	totalChecks         uint64
	preventedCollisions uint64
	bypassedCollisions  uint64
}

// NewCollisionGuard initializes an empty CollisionGuard.
func NewCollisionGuard() *CollisionGuard {
	return &CollisionGuard{
		keyToProc:   make(map[string]string),
		portToProc:  make(map[int]string),
		procToKey:   make(map[string]string),
		procToPorts: make(map[string]map[int]struct{}),
	}
}

// NormalizeCollisionKey produces a canonical composite key for (workingDir, commandSignature).
func NormalizeCollisionKey(workingDir, commandSignature string) string {
	dir := strings.TrimSpace(workingDir)
	if dir != "" {
		dir = filepath.Clean(dir)
		dir = strings.ToLower(strings.ReplaceAll(dir, "\\", "/"))
	}
	cmd := strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(commandSignature)), " "))
	return dir + "::" + cmd
}

// CheckCommand checks in O(1) time whether an active process already owns (workingDir, commandSignature).
func (cg *CollisionGuard) CheckCommand(workingDir, commandSignature string) (CollisionMatch, bool) {
	cg.mu.Lock()
	defer cg.mu.Unlock()

	cg.totalChecks++
	key := NormalizeCollisionKey(workingDir, commandSignature)
	if existingID, exists := cg.keyToProc[key]; exists {
		cg.preventedCollisions++
		return CollisionMatch{
			Kind:              CollisionCommand,
			ExistingProcessID: existingID,
			Key:               key,
		}, true
	}
	return CollisionMatch{}, false
}

// CheckPort checks in O(1) time whether another active process already holds port.
func (cg *CollisionGuard) CheckPort(port int, ignoreProcessID string) (CollisionMatch, bool) {
	cg.mu.Lock()
	defer cg.mu.Unlock()

	cg.totalChecks++
	if port <= 0 {
		return CollisionMatch{}, false
	}
	if existingID, exists := cg.portToProc[port]; exists && existingID != ignoreProcessID {
		cg.preventedCollisions++
		return CollisionMatch{
			Kind:              CollisionPort,
			ExistingProcessID: existingID,
			Port:              port,
		}, true
	}
	return CollisionMatch{}, false
}

// RegisterCommand records an active (workingDir, commandSignature) -> processID binding in O(1) time.
func (cg *CollisionGuard) RegisterCommand(processID, workingDir, commandSignature string) string {
	cg.mu.Lock()
	defer cg.mu.Unlock()

	key := NormalizeCollisionKey(workingDir, commandSignature)
	if processID == "" || strings.HasSuffix(key, "::") {
		return key
	}
	cg.keyToProc[key] = processID
	cg.procToKey[processID] = key
	return key
}

// RegisterPort records a listening port owned by processID in O(1) time.
func (cg *CollisionGuard) RegisterPort(processID string, port int) {
	cg.mu.Lock()
	defer cg.mu.Unlock()

	if processID == "" || port <= 0 {
		return
	}
	cg.portToProc[port] = processID
	if cg.procToPorts[processID] == nil {
		cg.procToPorts[processID] = make(map[int]struct{})
	}
	cg.procToPorts[processID][port] = struct{}{}
}

// UnregisterProcess removes all command keys and ports associated with processID in O(1) amortized time.
func (cg *CollisionGuard) UnregisterProcess(processID string) {
	cg.mu.Lock()
	defer cg.mu.Unlock()

	if key, ok := cg.procToKey[processID]; ok {
		if cg.keyToProc[key] == processID {
			delete(cg.keyToProc, key)
		}
		delete(cg.procToKey, processID)
	}
	if ports, ok := cg.procToPorts[processID]; ok {
		for port := range ports {
			if cg.portToProc[port] == processID {
				delete(cg.portToProc, port)
			}
		}
		delete(cg.procToPorts, processID)
	}
}

// ReleasePorts drops every port registered to processID but keeps its command key, e.g. when a port was
// attributed to a process that doesn't actually listen on it.
func (cg *CollisionGuard) ReleasePorts(processID string) {
	cg.mu.Lock()
	defer cg.mu.Unlock()
	for port := range cg.procToPorts[processID] {
		if cg.portToProc[port] == processID {
			delete(cg.portToProc, port)
		}
	}
	delete(cg.procToPorts, processID)
}

// RecordBypass adjusts telemetry when a user explicitly chooses [Run Anyway] on a collision toast.
func (cg *CollisionGuard) RecordBypass() {
	cg.mu.Lock()
	defer cg.mu.Unlock()

	if cg.preventedCollisions > 0 {
		cg.preventedCollisions--
	}
	cg.bypassedCollisions++
}

// Stats returns a read-only live instrumentation snapshot for FR-11.
func (cg *CollisionGuard) Stats() CollisionGuardStats {
	cg.mu.RLock()
	defer cg.mu.RUnlock()

	keys := make([]string, 0, len(cg.keyToProc))
	for k := range cg.keyToProc {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	ports := make([]int, 0, len(cg.portToProc))
	for p := range cg.portToProc {
		ports = append(ports, p)
	}
	sort.Ints(ports)

	return CollisionGuardStats{
		ActiveKeys:          len(cg.keyToProc),
		ActivePorts:         len(cg.portToProc),
		TrackedKeys:         keys,
		TrackedPorts:        ports,
		TotalChecks:         cg.totalChecks,
		PreventedCollisions: cg.preventedCollisions,
		BypassedCollisions:  cg.bypassedCollisions,
	}
}
