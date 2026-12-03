package manager

import (
	"path/filepath"
	"strings"
	"testing"

	"interm/internal/dsa"
	"interm/internal/workspace"
)

// TestPillEnvDiscovery: FR-22 discovery variables are set for this instance, inherited INTERM_* values from
// a parent InTerm are replaced, intermctl's folder goes first on PATH, and DEV-008 opt-ins stay.
func TestPillEnvDiscovery(t *testing.T) {
	base := []string{`Path=C:\Windows`, "INTERM_PIPE=" + `\\.\pipe\interm-1`, "interm_process_id=proc-old", "INTERM=1", "HOME=x"}
	env := pillEnvWith(base, `\\.\pipe\interm-2`, "proc-9", `C:\InTerm`)
	join := "\n" + strings.Join(env, "\n") + "\n"
	for _, want := range []string{"\nINTERM=1\n", "\nINTERM_PIPE=" + `\\.\pipe\interm-2` + "\n", "\nINTERM_PROCESS_ID=proc-9\n",
		"\nPath=" + `C:\InTerm;C:\Windows` + "\n", "\nHOME=x\n", "\nAGY_CLI_OSC7501=on\n"} {
		if !strings.Contains(join, want) {
			t.Errorf("missing %q in %q", strings.TrimSpace(want), env)
		}
	}
	if strings.Contains(join, "interm-1") || strings.Contains(join, "proc-old") || strings.Count(strings.ToUpper(join), "\nINTERM=") != 1 {
		t.Fatalf("inherited discovery values must be replaced, got %q", env)
	}
	if env := pillEnvWith([]string{"PATH=x"}, "", "", ""); strings.Contains(strings.Join(env, " "), "INTERM_PIPE") || env[0] != "PATH=x" {
		t.Fatalf("without a pipe or tool dir nothing extra may appear: %q", env)
	}
}

// TestSearchPillsFilters: query/status/cwd/port filters over ProcessStack, port via CollisionGuard (FR-22).
func TestSearchPillsFilters(t *testing.T) {
	mgr, err := NewManager("", nil)
	if err != nil {
		t.Fatal(err)
	}
	mgr.wsStore = workspace.NewStore(t.TempDir())
	mgr.historyStore = NewHistoryStore(filepath.Join(t.TempDir(), "history.json"))
	t.Cleanup(mgr.Shutdown)

	pills := []dsa.ProcessInfo{
		{ID: "p1", Command: "dotnet watch run", Label: "dotnet watch run", Cwd: `C:\src\api`, WorkspaceTag: "api", Status: dsa.ProcessRunning},
		{ID: "p2", Command: "npm run dev", Label: "web", Cwd: `C:\src\web`, Status: dsa.ProcessRunning, OwnerID: "p9"},
		{ID: "p3", Command: "go test ./...", Label: "go test ./...", Cwd: `C:\src\api\tests`, Status: dsa.ProcessExited},
	}
	for _, p := range pills {
		if err := mgr.ProcessStack.Push(p); err != nil {
			t.Fatal(err)
		}
	}
	mgr.CollisionGuard.RegisterPort("p2", 5173)

	ids := func(q PillQuery) string {
		var out []string
		for _, p := range mgr.SearchPills(q) {
			out = append(out, p.ID)
		}
		return strings.Join(out, ",")
	}
	for _, tc := range []struct {
		q    PillQuery
		want string
	}{
		{PillQuery{}, "p1,p2,p3"},
		{PillQuery{Query: "DOTNET"}, "p1"},
		{PillQuery{Query: "web"}, "p2"},
		{PillQuery{Status: "exited"}, "p3"},
		{PillQuery{Cwd: `c:\SRC\api`}, "p1,p3"},
		{PillQuery{Cwd: `C:\src\ap`}, ""},
		{PillQuery{Port: 5173}, "p2"},
		{PillQuery{Port: 9999}, ""},
		{PillQuery{Query: "go", Status: "RUNNING"}, ""},
	} {
		if got := ids(tc.q); got != tc.want {
			t.Errorf("%+v: got %q, want %q", tc.q, got, tc.want)
		}
	}
	if n := mgr.ProcessStack.Stats().AgentOwnedCount; n != 1 {
		t.Fatalf("AgentOwnedCount = %d, want 1", n)
	}
	if out, ok := mgr.PillOutput("p-missing", 5); ok || out != "" {
		t.Fatal("output of an unknown pill must report not found")
	}
}
