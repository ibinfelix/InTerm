package control

import (
	"context"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"interm/internal/manager"
)

// connectMCP runs the InTerm MCP server against dial and returns a connected MCP client session.
func connectMCP(t *testing.T, dial Dialer) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	srv := NewMCPServer(dial, "test")
	st, ct := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	client := mcp.NewClient(&mcp.Implementation{Name: "test-agent", Version: "v0"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func toolText(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

func callMCP(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: protocol error %v", name, err)
	}
	return toolText(t, res), res.IsError
}

// TestMCPToolsAndInstructions: the nine FR-22 tools exist, read-only ones are annotated as such, and the
// server tells the agent to search before starting servers.
func TestMCPToolsAndInstructions(t *testing.T) {
	cs := connectMCP(t, func() (*Client, error) { return nil, ErrNotInInterm })
	if ins := cs.InitializeResult().Instructions; !strings.Contains(ins, "search_pills") || !strings.Contains(ins, "Commands that finish quickly") {
		t.Fatalf("instructions must say to search first, got %q", cs.InitializeResult().Instructions)
	}
	tools, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	readOnly := map[string]bool{}
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
		readOnly[tool.Name] = tool.Annotations != nil && tool.Annotations.ReadOnlyHint
	}
	sort.Strings(names)
	want := "kill_pill,list_pills,pill_status,read_pill_output,restart_pill,run_in_pill,search_pills,send_pill_input,wait_for_pill"
	if strings.Join(names, ",") != want {
		t.Fatalf("tools = %v, want %s", names, want)
	}
	for _, n := range []string{"list_pills", "search_pills", "pill_status", "read_pill_output", "wait_for_pill"} {
		if !readOnly[n] {
			t.Errorf("%s must be annotated read-only", n)
		}
	}
	for _, n := range []string{"run_in_pill", "send_pill_input", "kill_pill", "restart_pill"} {
		if readOnly[n] {
			t.Errorf("%s must not be annotated read-only", n)
		}
	}

	// Outside InTerm every tool answers with a readable error, not a protocol failure.
	text, isErr := callMCP(t, cs, "list_pills", nil)
	if !isErr || !strings.Contains(text, "not running inside an InTerm pill") {
		t.Fatalf("outside InTerm: %q (isError %v)", text, isErr)
	}
}

// TestMCPToolsDriveRealPills: an agent session through MCP finds, starts, reads, types into and stops pills,
// gets collisions and denials as tool errors, and can't touch the user's pill.
func TestMCPToolsDriveRealPills(t *testing.T) {
	mgr := newTestManager(t)
	var caller atomic.Value
	as(&caller, "proc-agent")
	s := startServer(t, mgr, &caller)
	cs := connectMCP(t, func() (*Client, error) { return Dial(s.Name(), 3*time.Second) })

	user := mgr.ExecuteCommand("Start-Sleep -Seconds 37", true)
	if text, isErr := callMCP(t, cs, "search_pills", map[string]any{"query": "Start-Sleep -Seconds 37"}); isErr || !strings.Contains(text, user.ProcessID) || !strings.Contains(text, `"ownerId": ""`) {
		t.Fatalf("search_pills must find the user's pill: %s", text)
	}
	text, isErr := callMCP(t, cs, "run_in_pill", map[string]any{"command": "Write-Output 'mcp ready'; Read-Host 'name'; Start-Sleep -Seconds 38", "label": "mcp-pill"})
	if isErr {
		t.Fatalf("run_in_pill: %s", text)
	}
	var id string
	for _, p := range mgr.SearchPills(manager.PillQuery{Query: "mcp-pill"}) {
		id = p.ID
	}
	if id == "" || !strings.Contains(text, id) {
		t.Fatalf("run_in_pill must return the new pill id, got %s", text)
	}
	if text, isErr := callMCP(t, cs, "run_in_pill", map[string]any{"command": "Write-Output 'mcp ready'; Read-Host 'name'; Start-Sleep -Seconds 38"}); !isErr || !strings.Contains(text, "already running in pill "+id) {
		t.Fatalf("a duplicate run must be a tool error naming %s, got %q", id, text)
	}
	if text, isErr := callMCP(t, cs, "wait_for_pill", map[string]any{"id": id, "until": "pattern", "pattern": "mcp ready", "timeout_ms": 10000}); isErr || !strings.Contains(text, `"reached": true`) {
		t.Fatalf("wait_for_pill: %s", text)
	}
	if text, isErr := callMCP(t, cs, "send_pill_input", map[string]any{"id": id, "text": "agent-typed", "press_enter": true}); isErr {
		t.Fatalf("send_pill_input on its own pill: %s", text)
	}
	waitFor(t, "the typed input in the pill output", 10*time.Second, func() bool {
		text, _ := callMCP(t, cs, "read_pill_output", map[string]any{"id": id, "lines": 20})
		return strings.Contains(text, "agent-typed")
	})
	for _, tool := range []string{"kill_pill", "restart_pill"} {
		if text, isErr := callMCP(t, cs, tool, map[string]any{"id": user.ProcessID}); !isErr || !strings.Contains(text, "permission denied") {
			t.Fatalf("%s on the user's pill must be denied, got %q", tool, text)
		}
	}
	// wait_until: one call starts a pill and returns once it is ready, with its output.
	text, isErr = callMCP(t, cs, "run_in_pill", map[string]any{"command": "Write-Output 'srv ready now'; Start-Sleep -Seconds 36",
		"wait_until": "pattern", "wait_pattern": "srv ready", "timeout_ms": 15000})
	if isErr || !strings.Contains(text, `"reached": true`) || !strings.Contains(text, "srv ready now") {
		t.Fatalf("run_in_pill with wait_until must report readiness and output: %s", text)
	}
	if text, isErr := callMCP(t, cs, "kill_pill", map[string]any{"id": id}); isErr {
		t.Fatalf("kill_pill on its own pill: %s", text)
	}
	if _, ok := mgr.PillStatus(id); ok {
		t.Fatal("kill_pill must remove the pill")
	}
	_ = mgr.KillOrDismissProcess(user.ProcessID)
}
