package manager

import (
	"sync"

	"interm/internal/agentsetup"
	"interm/internal/version"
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

// AppVersion is the release version shown in the Options Menu ("v1.1.0", or "dev" for unstamped builds; BL-009).
func (m *Manager) AppVersion() string { return version.String() }
