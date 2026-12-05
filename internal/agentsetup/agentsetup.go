// Package agentsetup connects AI coding agents to InTerm (FR-22 / FR-6, S13, DEV-011): it registers the
// `intermctl mcp` server with Claude Code and Antigravity CLI and adds the Claude Code Notification hook.
// It only acts when the user asks (first-launch prompt or the Options Menu button), and can undo itself.
package agentsetup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ServerName is the MCP server name registered with each agent.
const ServerName = "interm"

// HookCommand is the Claude Code Notification hook command. intermctl resolves through the pill's PATH, so
// one registration works for every InTerm instance; outside InTerm the hook does nothing.
const HookCommand = "intermctl attention --hook"

// HookMatcher selects the Claude Code notifications that mean "the agent waits for the user".
const HookMatcher = "permission_prompt|idle_prompt"

// AgentStatus is one agent's state.
type AgentStatus struct {
	Installed bool   `json:"installed"`
	MCP       bool   `json:"mcp"`
	Hook      bool   `json:"hook"` // Claude Code only
	Error     string `json:"error,omitempty"`
}

// Status covers every supported agent.
type Status struct {
	Claude      AgentStatus `json:"claude"`
	Antigravity AgentStatus `json:"antigravity"`
}

// Done reports whether every installed agent is fully set up.
func (s Status) Done() bool {
	c := !s.Claude.Installed || (s.Claude.MCP && s.Claude.Hook)
	a := !s.Antigravity.Installed || s.Antigravity.MCP
	return c && a
}

// Runner runs an agent CLI and returns its combined output.
type Runner func(ctx context.Context, exe string, args ...string) ([]byte, error)

// Setup holds the environment; tests replace every field.
type Setup struct {
	Home string                       // user profile directory (holds .claude\settings.json)
	Look func(string) (string, error) // exec.LookPath
	Run  Runner                       // runs a CLI without a console window
}

// New returns a Setup for the current user.
func New() *Setup {
	home, _ := os.UserHomeDir()
	return &Setup{Home: home, Look: exec.LookPath, Run: runHidden}
}

const cliTimeout = 20 * time.Second

func (s *Setup) settingsPath() string { return filepath.Join(s.Home, ".claude", "settings.json") }

func (s *Setup) run(exe string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), cliTimeout)
	defer cancel()
	out, err := s.Run(ctx, exe, args...)
	return strings.TrimSpace(string(out)), err
}

// Status inspects both agents. It never changes anything.
func (s *Setup) Status() Status {
	var st Status
	if exe, err := s.Look("claude"); err == nil {
		st.Claude.Installed = true
		_, err := s.run(exe, "mcp", "get", ServerName)
		st.Claude.MCP = err == nil
		hook, herr := s.hasHook()
		st.Claude.Hook = hook
		if herr != nil {
			st.Claude.Error = herr.Error()
		}
	}
	if exe, err := s.Look("agy"); err == nil {
		st.Antigravity.Installed = true
		out, err := s.run(exe, "mcp", "list")
		if err != nil {
			st.Antigravity.Error = firstLine(out, err)
		}
		st.Antigravity.MCP = err == nil && listsServer(out)
	}
	return st
}

// Install registers InTerm with every installed agent that isn't set up yet.
func (s *Setup) Install() Status {
	st := s.Status()
	if exe, err := s.Look("claude"); err == nil {
		if !st.Claude.MCP {
			if out, err := s.run(exe, "mcp", "add", "--scope", "user", ServerName, "--", "intermctl", "mcp"); err != nil {
				st.Claude.Error = "claude mcp add: " + firstLine(out, err)
			}
		}
		if !st.Claude.Hook {
			if err := s.editSettings(addHook); err != nil {
				st.Claude.Error = "hook: " + err.Error()
			}
		}
	}
	if exe, err := s.Look("agy"); err == nil && !st.Antigravity.MCP {
		if out, err := s.run(exe, "mcp", "add", ServerName, "intermctl", "mcp"); err != nil {
			st.Antigravity.Error = "agy mcp add: " + firstLine(out, err)
		}
	}
	return s.withErrors(st)
}

// Uninstall removes everything Install added.
func (s *Setup) Uninstall() Status {
	var st Status
	if exe, err := s.Look("claude"); err == nil {
		if out, err := s.run(exe, "mcp", "remove", "--scope", "user", ServerName); err != nil && !notFound(out) {
			st.Claude.Error = "claude mcp remove: " + firstLine(out, err)
		}
		if err := s.editSettings(removeHook); err != nil {
			st.Claude.Error = "hook: " + err.Error()
		}
	}
	if exe, err := s.Look("agy"); err == nil {
		if out, err := s.run(exe, "mcp", "remove", ServerName); err != nil && !notFound(out) {
			st.Antigravity.Error = "agy mcp remove: " + firstLine(out, err)
		}
	}
	return s.withErrors(st)
}

// withErrors re-reads the status and keeps errors from the operation that just ran.
func (s *Setup) withErrors(op Status) Status {
	st := s.Status()
	if op.Claude.Error != "" {
		st.Claude.Error = op.Claude.Error
	}
	if op.Antigravity.Error != "" {
		st.Antigravity.Error = op.Antigravity.Error
	}
	return st
}

func listsServer(out string) bool {
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) > 0 && f[0] == ServerName {
			return true
		}
	}
	return false
}

func notFound(out string) bool {
	o := strings.ToLower(out)
	return strings.Contains(o, "not found") || strings.Contains(o, "no mcp server") || strings.Contains(o, "does not exist")
}

func firstLine(out string, err error) string {
	if line, _, _ := strings.Cut(strings.TrimSpace(out), "\n"); line != "" {
		return strings.TrimSpace(line)
	}
	return err.Error()
}

// --- ~/.claude/settings.json -------------------------------------------------------------------------

func (s *Setup) readSettings() (map[string]any, []byte, error) {
	raw, err := os.ReadFile(s.settingsPath())
	if errors.Is(err, os.ErrNotExist) {
		return map[string]any{}, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	root := map[string]any{}
	if len(bytes.TrimSpace(raw)) > 0 {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&root); err != nil {
			return nil, raw, fmt.Errorf("%s is not valid JSON, left unchanged: %v", s.settingsPath(), err)
		}
	}
	return root, raw, nil
}

func (s *Setup) hasHook() (bool, error) {
	root, _, err := s.readSettings()
	if err != nil {
		return false, err
	}
	for _, entry := range notificationEntries(root) {
		for _, h := range entryHooks(entry) {
			if isOurHook(h) {
				return true, nil
			}
		}
	}
	return false, nil
}

// editSettings applies change to settings.json, keeping a backup of the previous file. It writes only if
// change reports a modification.
func (s *Setup) editSettings(change func(root map[string]any) bool) error {
	root, raw, err := s.readSettings()
	if err != nil {
		return err
	}
	if !change(root) {
		return nil
	}
	path := s.settingsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if raw != nil {
		if err := os.WriteFile(path+".interm-backup", raw, 0o600); err != nil {
			return err
		}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(root); err != nil {
		return err
	}
	tmp := path + ".interm-tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func notificationEntries(root map[string]any) []any {
	hooks, _ := root["hooks"].(map[string]any)
	entries, _ := hooks["Notification"].([]any)
	return entries
}

func entryHooks(entry any) []any {
	m, _ := entry.(map[string]any)
	hs, _ := m["hooks"].([]any)
	return hs
}

func isOurHook(h any) bool {
	m, _ := h.(map[string]any)
	cmd, _ := m["command"].(string)
	return strings.Contains(cmd, "intermctl attention")
}

func addHook(root map[string]any) bool {
	for _, entry := range notificationEntries(root) {
		for _, h := range entryHooks(entry) {
			if isOurHook(h) {
				return false
			}
		}
	}
	hooks, ok := root["hooks"].(map[string]any)
	if !ok {
		hooks = map[string]any{}
		root["hooks"] = hooks
	}
	entries, _ := hooks["Notification"].([]any)
	hooks["Notification"] = append(entries, map[string]any{
		"matcher": HookMatcher,
		"hooks":   []any{map[string]any{"type": "command", "command": HookCommand}},
	})
	return true
}

func removeHook(root map[string]any) bool {
	hooks, ok := root["hooks"].(map[string]any)
	if !ok {
		return false
	}
	entries, _ := hooks["Notification"].([]any)
	changed := false
	kept := entries[:0:0]
	for _, entry := range entries {
		m, ok := entry.(map[string]any)
		if !ok {
			kept = append(kept, entry)
			continue
		}
		var rest []any
		removed := false
		for _, h := range entryHooks(entry) {
			if isOurHook(h) {
				removed = true
				continue
			}
			rest = append(rest, h)
		}
		if removed {
			changed = true
			if len(rest) == 0 {
				continue // the entry only held our hook
			}
			m["hooks"] = rest
		}
		kept = append(kept, m)
	}
	if !changed {
		return false
	}
	if len(kept) == 0 {
		delete(hooks, "Notification")
	} else {
		hooks["Notification"] = kept
	}
	if len(hooks) == 0 {
		delete(root, "hooks")
	}
	return true
}
