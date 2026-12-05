package agentsetup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeAgents simulates the claude and agy CLIs and records their calls.
type fakeAgents struct {
	claude, agy       bool
	claudeMCP, agyMCP bool
	calls             []string
}

func (f *fakeAgents) setup(t *testing.T) *Setup {
	home := t.TempDir()
	return &Setup{
		Home: home,
		Look: func(name string) (string, error) {
			if (name == "claude" && f.claude) || (name == "agy" && f.agy) {
				return name + ".exe", nil
			}
			return "", errors.New("not found")
		},
		Run: func(_ context.Context, exe string, args ...string) ([]byte, error) {
			call := exe + " " + strings.Join(args, " ")
			f.calls = append(f.calls, call)
			switch {
			case strings.HasPrefix(call, "claude.exe mcp get"):
				if !f.claudeMCP {
					return []byte("No MCP server found with name: interm"), errors.New("exit 1")
				}
			case strings.HasPrefix(call, "claude.exe mcp add"):
				f.claudeMCP = true
			case strings.HasPrefix(call, "claude.exe mcp remove"):
				f.claudeMCP = false
			case strings.HasPrefix(call, "agy.exe mcp list"):
				if f.agyMCP {
					return []byte("NAME    TYPE   STATUS   COMMAND/URL\ninterm  stdio  enabled  intermctl mcp\n"), nil
				}
				return []byte("NAME    TYPE   STATUS   COMMAND/URL\n"), nil
			case strings.HasPrefix(call, "agy.exe mcp add"):
				f.agyMCP = true
			case strings.HasPrefix(call, "agy.exe mcp remove"):
				f.agyMCP = false
			}
			return nil, nil
		},
	}
}

func writeSettings(t *testing.T, s *Setup, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(s.settingsPath()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.settingsPath(), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readSettings(t *testing.T, s *Setup) string {
	t.Helper()
	b, err := os.ReadFile(s.settingsPath())
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestInstallAndUninstallBothAgents: DEV-011 one-click setup registers the MCP server with both agents and
// merges the hook into settings.json without losing the user's settings or hooks; Uninstall undoes only
// what InTerm added.
func TestInstallAndUninstallBothAgents(t *testing.T) {
	f := &fakeAgents{claude: true, agy: true}
	s := f.setup(t)
	original := `{
  "theme": "light-ansi",
  "enabledPlugins": {"frontend-design@anthropic-plugin-directory": true},
  "cleanupPeriodDays": 30,
  "hooks": {"Notification": [{"matcher": "", "hooks": [{"type": "command", "command": "my-notifier.exe"}]}]}
}`
	writeSettings(t, s, original)

	if st := s.Status(); st.Done() || !st.Claude.Installed || st.Claude.MCP || st.Claude.Hook || st.Antigravity.MCP {
		t.Fatalf("fresh status: %+v", st)
	}
	st := s.Install()
	if !st.Done() || !st.Claude.MCP || !st.Claude.Hook || !st.Antigravity.MCP || st.Claude.Error != "" {
		t.Fatalf("after install: %+v", st)
	}
	got := readSettings(t, s)
	for _, want := range []string{`"theme": "light-ansi"`, `"frontend-design@anthropic-plugin-directory": true`, `"cleanupPeriodDays": 30`,
		`"my-notifier.exe"`, `"command": "intermctl attention --hook"`, `"matcher": "permission_prompt|idle_prompt"`} {
		if !strings.Contains(got, want) {
			t.Errorf("settings.json lost or lacks %s:\n%s", want, got)
		}
	}
	if b, _ := os.ReadFile(s.settingsPath() + ".interm-backup"); string(b) != original {
		t.Fatal("the previous settings.json must be backed up")
	}
	joined := strings.Join(f.calls, "\n")
	for _, want := range []string{"claude.exe mcp add --scope user interm -- intermctl mcp", "agy.exe mcp add interm intermctl mcp"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing CLI call %q in\n%s", want, joined)
		}
	}

	// Idempotent: a second install changes nothing.
	f.calls = nil
	s.Install()
	if strings.Contains(strings.Join(f.calls, "\n"), "mcp add") || strings.Count(readSettings(t, s), "intermctl attention") != 1 {
		t.Fatalf("second install must be a no-op: %v", f.calls)
	}

	st = s.Uninstall()
	if st.Claude.MCP || st.Claude.Hook || st.Antigravity.MCP {
		t.Fatalf("after uninstall: %+v", st)
	}
	got = readSettings(t, s)
	if strings.Contains(got, "intermctl") || !strings.Contains(got, "my-notifier.exe") || !strings.Contains(got, `"theme": "light-ansi"`) {
		t.Fatalf("uninstall must remove only InTerm's hook:\n%s", got)
	}
}

// TestHookOnlyFileAndMissingAgents: a settings.json that held only InTerm's hook is cleaned completely; a
// missing settings.json is created; agents that aren't installed are skipped.
func TestHookOnlyFileAndMissingAgents(t *testing.T) {
	f := &fakeAgents{claude: true}
	s := f.setup(t)
	st := s.Install()
	if !st.Done() || st.Antigravity.Installed {
		t.Fatalf("claude-only install: %+v", st)
	}
	if strings.Contains(strings.Join(f.calls, "\n"), "agy") {
		t.Fatal("a missing agent must not be called")
	}
	s.Uninstall()
	if got := strings.TrimSpace(readSettings(t, s)); got != "{}" {
		t.Fatalf("only InTerm's hook was there, expected {} got %s", got)
	}

	none := (&fakeAgents{}).setup(t)
	if st := none.Status(); !st.Done() || st.Claude.Installed || st.Antigravity.Installed {
		t.Fatalf("no agents: %+v", st)
	}
}

// TestInvalidSettingsLeftUntouched: a settings.json InTerm can't parse is never rewritten.
func TestInvalidSettingsLeftUntouched(t *testing.T) {
	f := &fakeAgents{claude: true}
	s := f.setup(t)
	writeSettings(t, s, `{ "theme": "dark", // comment`)
	st := s.Install()
	if st.Claude.Hook || !strings.Contains(st.Claude.Error, "not valid JSON") {
		t.Fatalf("invalid JSON must be reported: %+v", st)
	}
	if readSettings(t, s) != `{ "theme": "dark", // comment` {
		t.Fatal("invalid settings.json must be left unchanged")
	}
	if !st.Claude.MCP {
		t.Fatal("the MCP registration is independent of the hook")
	}
}

// TestSkillInstallUpdateRemove: setup installs the interm skill for both agents, rewrites an outdated copy,
// and Uninstall removes only a skill that InTerm wrote.
func TestSkillInstallUpdateRemove(t *testing.T) {
	f := &fakeAgents{claude: true, agy: true}
	s := f.setup(t)
	if st := s.Status(); st.Claude.Skill || st.Antigravity.Skill || st.Done() {
		t.Fatalf("fresh profile must report no skill, got %+v", st)
	}
	st := s.Install()
	if !st.Claude.Skill || !st.Antigravity.Skill || !st.Done() {
		t.Fatalf("Install must install the skill for both agents, got %+v", st)
	}
	for _, p := range []string{s.claudeSkillPath(), s.agySkillPath()} {
		b, err := os.ReadFile(p)
		if err != nil || !strings.Contains(string(b), "name: interm") || !strings.Contains(string(b), skillMarker) {
			t.Fatalf("%s: unexpected skill file (%v)", p, err)
		}
	}

	// an older version counts as missing and is rewritten
	if err := os.WriteFile(s.claudeSkillPath(), []byte("---\nname: interm\nmetadata:\n  installed-by: InTerm\n---\nold\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if s.Status().Claude.Skill {
		t.Fatal("an outdated skill must not count as installed")
	}
	if !s.Install().Claude.Skill {
		t.Fatal("Install must rewrite an outdated skill")
	}

	// Uninstall removes InTerm's skill (and its folder) but never a foreign one with the same name
	foreign := []byte("---\nname: interm\n---\nsomeone else's\n")
	if err := os.WriteFile(s.agySkillPath(), foreign, 0o644); err != nil {
		t.Fatal(err)
	}
	s.Uninstall()
	if _, err := os.Stat(filepath.Dir(s.claudeSkillPath())); !os.IsNotExist(err) {
		t.Fatalf("Claude skill folder must be removed, stat err = %v", err)
	}
	if b, err := os.ReadFile(s.agySkillPath()); err != nil || string(b) != string(foreign) {
		t.Fatal("a skill InTerm did not write must be left alone")
	}
}
