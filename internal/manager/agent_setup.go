package manager

import (
	"sync"

	"interm/internal/agentsetup"
)

// DEV-011 (S13): connecting Claude Code and Antigravity to InTerm (MCP server + Claude Notification hook)
// when the user asks, from the first-launch prompt or Options -> AI Agents.

var (
	agentSetupMu sync.Mutex
	agentSetup   = agentsetup.New()
)

// AgentSetupStatus reports which installed agents are connected. Read-only.
func (m *Manager) AgentSetupStatus() agentsetup.Status {
	agentSetupMu.Lock()
	defer agentSetupMu.Unlock()
	return agentSetup.Status()
}

// SetUpAgents registers InTerm with every installed agent and adds the Claude Code hook.
func (m *Manager) SetUpAgents() agentsetup.Status {
	agentSetupMu.Lock()
	defer agentSetupMu.Unlock()
	return agentSetup.Install()
}

// RemoveAgentSetup undoes SetUpAgents.
func (m *Manager) RemoveAgentSetup() agentsetup.Status {
	agentSetupMu.Lock()
	defer agentSetupMu.Unlock()
	return agentSetup.Uninstall()
}
