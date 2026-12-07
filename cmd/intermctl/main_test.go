package main

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"interm/internal/agentsetup"
	"interm/internal/control"
	"interm/internal/manager"
	"interm/internal/workspace"
)

func TestBuildRequestFromArgs(t *testing.T) {
	cases := []struct {
		argv   []string
		method string
		params any
	}{
		{[]string{"list"}, control.MethodList, nil},
		{[]string{"search", "dotnet", "--port", "5000"}, control.MethodSearch, manager.PillQuery{Query: "dotnet", Port: 5000}},
		{[]string{"search", "--status=RUNNING", "--cwd", `C:\src`}, control.MethodSearch, manager.PillQuery{Status: "RUNNING", Cwd: `C:\src`}},
		{[]string{"status", "proc-3"}, control.MethodStatus, control.IDParams{ID: "proc-3"}},
		{[]string{"output", "proc-3", "--lines", "20"}, control.MethodOutput, control.OutputParams{ID: "proc-3", Lines: 20}},
		{[]string{"wait", "proc-3", "--until", "pattern", "--pattern", "ready in", "--timeout", "9000"}, control.MethodWait,
			control.WaitParams{ID: "proc-3", Until: "pattern", Pattern: "ready in", TimeoutMs: 9000}},
		{[]string{"run", "dotnet", "watch", "--label", "api"}, control.MethodRun, control.RunParams{Command: "dotnet watch", Label: "api"}},
		{[]string{"run", "--cwd", "web", "--", "npm", "run", "dev", "--port", "3000"}, control.MethodRun,
			control.RunParams{Command: "npm run dev --port 3000", Cwd: "web"}},
		{[]string{"input", "proc-4", "rs", "--enter"}, control.MethodInput, control.InputParams{ID: "proc-4", Text: "rs\r"}},
		{[]string{"kill", "proc-4"}, control.MethodKill, control.IDParams{ID: "proc-4"}},
		{[]string{"restart", "proc-4"}, control.MethodRestart, control.IDParams{ID: "proc-4"}},
	}
	for _, tc := range cases {
		a, err := parseArgs(tc.argv)
		if err != nil {
			t.Fatalf("%v: %v", tc.argv, err)
		}
		method, params, err := buildRequest(a.pos[0], a.pos[1:], a)
		if err != nil {
			t.Fatalf("%v: %v", tc.argv, err)
		}
		if method != tc.method || !reflect.DeepEqual(params, tc.params) {
			t.Errorf("%v: got %s %#v, want %s %#v", tc.argv, method, params, tc.method, tc.params)
		}
	}
}

func TestUsageErrorsAndNotInInterm(t *testing.T) {
	t.Setenv("INTERM_PIPE", "")
	for _, argv := range [][]string{{"status"}, {"wait", "proc-1"}, {"run"}, {"input", "proc-1"}, {"frobnicate"}, {"list", "--nope"}, {"output", "p", "--lines", "x"}} {
		var out, errOut bytes.Buffer
		if code := run(argv, nil, &out, &errOut); code != exitUsage {
			t.Errorf("%v: exit %d, want %d (%s)", argv, code, exitUsage, errOut.String())
		}
	}
	var out, errOut bytes.Buffer
	if code := run([]string{"list"}, nil, &out, &errOut); code != exitNoInterm || !strings.Contains(errOut.String(), "not running inside InTerm") {
		t.Fatalf("outside InTerm: exit %d, %q", code, errOut.String())
	}
	if code := run([]string{"--help"}, nil, &out, &errOut); code != exitOK {
		t.Fatalf("--help must succeed, got %d", code)
	}
}

// BL-009: the uninstaller runs `intermctl agents remove`.
func TestAgentsRemove(t *testing.T) {
	old := removeAgents
	t.Cleanup(func() { removeAgents = old })
	calls := 0
	removeAgents = func() agentsetup.Status {
		calls++
		return agentsetup.Status{Claude: agentsetup.AgentStatus{Installed: true}}
	}
	var out, errOut bytes.Buffer
	if code := run([]string{"agents", "remove"}, strings.NewReader(""), &out, &errOut); code != exitOK || calls != 1 {
		t.Fatalf("agents remove: code %d calls %d stderr %q", code, calls, errOut.String())
	}
	if !strings.Contains(out.String(), "Claude Code: InTerm removed") || strings.Contains(out.String(), "Antigravity") {
		t.Fatalf("unexpected output %q", out.String())
	}

	removeAgents = func() agentsetup.Status {
		return agentsetup.Status{Antigravity: agentsetup.AgentStatus{Installed: true, Error: "agy mcp remove: boom"}}
	}
	out.Reset()
	errOut.Reset()
	if code := run([]string{"agents", "remove"}, strings.NewReader(""), &out, &errOut); code != exitError || !strings.Contains(errOut.String(), "boom") {
		t.Fatalf("a failed removal must report it: code %d stderr %q", code, errOut.String())
	}
	if code := run([]string{"agents"}, strings.NewReader(""), &out, &errOut); code != exitUsage {
		t.Fatalf("agents without remove must be a usage error, got %d", code)
	}
}

// Smoke test: after uninstall + reinstall the first-launch agent toast never came back, because
// agentSetupPrompted survives in %APPDATA%\InTerm. The uninstaller's --reset-prompt clears it.
func TestAgentsRemoveResetPrompt(t *testing.T) {
	oldRemove, oldStore := removeAgents, settingsStore
	t.Cleanup(func() { removeAgents, settingsStore = oldRemove, oldStore })
	removeAgents = func() agentsetup.Status { return agentsetup.Status{} }
	store := workspace.NewStore(t.TempDir())
	settingsStore = func() *workspace.Store { return store }
	if err := store.SaveSettingsJSON(map[string]any{"theme": "dark", "agentSetupPrompted": true}); err != nil {
		t.Fatal(err)
	}
	load := func() map[string]any {
		var m map[string]any
		if _, err := store.LoadSettingsJSON(&m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	var out, errOut bytes.Buffer
	if code := run([]string{"agents", "remove"}, strings.NewReader(""), &out, &errOut); code != exitOK || load()["agentSetupPrompted"] != true {
		t.Fatalf("without --reset-prompt the flag must stay set (Options -> Remove), code %d", code)
	}
	if code := run([]string{"agents", "remove", "--reset-prompt"}, strings.NewReader(""), &out, &errOut); code != exitOK {
		t.Fatalf("code %d, stderr %q", code, errOut.String())
	}
	if m := load(); m["agentSetupPrompted"] != false || m["theme"] != "dark" {
		t.Fatalf("expected the flag cleared and other keys kept, got %v", m)
	}
}
