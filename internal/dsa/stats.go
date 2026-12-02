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
}
