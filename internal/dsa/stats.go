package dsa

// AllDSAStats aggregates live read-only instrumentation metrics across all six
// /internal/dsa/ modules for the FR-11 Live DSA Inspector (Ctrl+Shift+I / :stats).
type AllDSAStats struct {
	ProcessStack           ProcessStackStats          `json:"processStack"`
	AttentionQueue         AttentionQueueStats        `json:"attentionQueue"`
	CommandTrie            CommandTrieStats           `json:"commandTrie"`
	RingBuffers            map[string]RingBufferStats `json:"ringBuffers"`
	TotalRingBufferEvicted uint64                     `json:"totalRingBufferEvicted"`
	CollisionGuard         CollisionGuardStats        `json:"collisionGuard"`
	TaskDAG                TaskDAGStats               `json:"taskDag"`
	Control                ControlStats               `json:"control"`
}

// ControlStats instruments the FR-22 agent control interface for the FR-11 Inspector.
type ControlStats struct {
	Listening   bool   `json:"listening"`
	Connections uint64 `json:"connections"`
	Calls       uint64 `json:"calls"`
	Denied      uint64 `json:"denied"`
}
