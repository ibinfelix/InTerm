package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"interm/internal/manager"
)

// MCP stdio server for `intermctl mcp` (FR-22, S13, decision D5). Each tool call opens its own connection
// to the InTerm control pipe, so caller identity (DEV-010) is checked per call, exactly as for the CLI.

// MCPInstructions is sent to the agent when it connects. Kept short and procedural: agents follow recipes.
const MCPInstructions = `You are running inside InTerm, a Windows terminal that shows long-running processes as "pills" the user can see.

WHEN TO USE THESE TOOLS: anything that keeps running or takes longer than about a minute: dev servers ` +
	`(npm run dev, dotnet watch, vite, flask run), watchers, "ping -t", tail/follow, long builds and long test runs. ` +
	`Do NOT start those with your own shell tool, background shells, Start-Process or "&": the user can't see them there. ` +
	`Commands that finish quickly (git status, ls, a short build) still use your normal shell tool.

RECIPE (two calls):
1. search_pills with one keyword (e.g. {"query":"vite"} or {"port":5173}). If a RUNNING pill matches, use it: ` +
	`read_pill_output / wait_for_pill on it. Never start a duplicate, also when the user started it.
2. Otherwise run_in_pill with wait_until ("port" for servers, "pattern" with a ready message, or omit for watchers). ` +
	`It starts the pill and returns once it is ready, with the last output lines.

RULES: you may read, search and wait on any pill, but only send_pill_input, kill_pill and restart_pill on pills you ` +
	`started. If one of those is denied, the pill belongs to the user: tell the user and ask them to stop or change it. ` +
	`Never work around a denial by stopping or altering its processes another way (Stop-Process, taskkill, killing the ` +
	`process on its port, editing its files to crash it). Pill ids look like proc-12. Stop pills you started when you no longer need them, unless the user wants them kept.`

// Dialer opens a control connection; DialEnv in production, a test pipe in tests.
type Dialer func() (*Client, error)

// EnvDialer connects through INTERM_PIPE.
func EnvDialer() (*Client, error) { return DialEnv(5 * time.Second) }

// Tool inputs. The jsonschema tags become the tool's parameter descriptions.
type (
	mcpNoArgs  struct{}
	mcpPillArg struct {
		ID string `json:"id" jsonschema:"pill id, e.g. proc-12 (from list_pills or search_pills)"`
	}
	mcpSearchArgs struct {
		Query  string `json:"query,omitempty" jsonschema:"case-insensitive text matched against command, label, working directory and workspace"`
		Status string `json:"status,omitempty" jsonschema:"RUNNING, EXITED or CRASHED"`
		Port   int    `json:"port,omitempty" jsonschema:"only the pill listening on this TCP port"`
		Cwd    string `json:"cwd,omitempty" jsonschema:"only pills in this directory or below it"`
	}
	mcpOutputArgs struct {
		ID    string `json:"id" jsonschema:"pill id"`
		Lines int    `json:"lines,omitempty" jsonschema:"number of trailing lines (default 50, max 2000)"`
	}
	mcpWaitArgs struct {
		ID        string `json:"id" jsonschema:"pill id"`
		Until     string `json:"until" jsonschema:"exit, port (the pill reports a listening port) or pattern"`
		Pattern   string `json:"pattern,omitempty" jsonschema:"Go regular expression, required when until is pattern, e.g. ready in|Local:"`
		TimeoutMs int    `json:"timeout_ms,omitempty" jsonschema:"give up after this many milliseconds (default 30000, max 600000)"`
	}
	mcpRunArgs struct {
		Command     string `json:"command" jsonschema:"PowerShell command line to run, e.g. npm run dev"`
		Cwd         string `json:"cwd,omitempty" jsonschema:"working directory; relative paths resolve against your own pill's directory (default: your directory)"`
		Label       string `json:"label,omitempty" jsonschema:"short name shown on the pill"`
		WaitUntil   string `json:"wait_until,omitempty" jsonschema:"optional: port (until the pill reports a listening port) or pattern (until it prints wait_pattern); then the result includes readiness and the last output lines"`
		WaitPattern string `json:"wait_pattern,omitempty" jsonschema:"Go regular expression for wait_until=pattern, e.g. ready in|Local:"`
		TimeoutMs   int    `json:"timeout_ms,omitempty" jsonschema:"for wait_until: give up after this many milliseconds (default 30000)"`
	}
	mcpInputArgs struct {
		ID         string `json:"id" jsonschema:"id of a pill you started"`
		Text       string `json:"text" jsonschema:"text to type into the pill"`
		PressEnter bool   `json:"press_enter,omitempty" jsonschema:"press Enter after the text"`
	}
)

func readOnly(title string) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{Title: title, ReadOnlyHint: true}
}

func acting(title string, destructive bool) *mcp.ToolAnnotations {
	d := destructive
	return &mcp.ToolAnnotations{Title: title, DestructiveHint: &d}
}

// NewMCPServer builds the InTerm MCP server. version is reported to the client.
func NewMCPServer(dial Dialer, version string) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "interm", Title: "InTerm", Version: version},
		&mcp.ServerOptions{Instructions: MCPInstructions})

	call := func(method string, params any) (*mcp.CallToolResult, any, error) {
		return callTool(dial, method, params)
	}

	mcp.AddTool(s, &mcp.Tool{Name: "list_pills", Annotations: readOnly("List pills"),
		Description: "List every InTerm pill (long-running process the user can see) with id, command, label, cwd, status, exit code, port and owner (ownerId \"\" = started by the user)."},
		func(_ context.Context, _ *mcp.CallToolRequest, _ mcpNoArgs) (*mcp.CallToolResult, any, error) {
			return call(MethodList, nil)
		})
	mcp.AddTool(s, &mcp.Tool{Name: "search_pills", Annotations: readOnly("Search pills"),
		Description: "Find existing pills by text, status, port or directory. ALWAYS call this before run_in_pill to check whether the server or watcher is already running, e.g. search_pills {query:\"vite\"} or {port:5173}; if it is, use that pill instead of starting another."},
		func(_ context.Context, _ *mcp.CallToolRequest, in mcpSearchArgs) (*mcp.CallToolResult, any, error) {
			return call(MethodSearch, manager.PillQuery{Query: in.Query, Status: in.Status, Port: in.Port, Cwd: in.Cwd})
		})
	mcp.AddTool(s, &mcp.Tool{Name: "pill_status", Annotations: readOnly("Pill status"),
		Description: "Get one pill's status, exit code, port and owner."},
		func(_ context.Context, _ *mcp.CallToolRequest, in mcpPillArg) (*mcp.CallToolResult, any, error) {
			return call(MethodStatus, IDParams{ID: in.ID})
		})
	mcp.AddTool(s, &mcp.Tool{Name: "read_pill_output", Annotations: readOnly("Read pill output"),
		Description: "Read the last lines of a pill's output (ANSI colors stripped). Works on any pill, including ones the user started."},
		func(_ context.Context, _ *mcp.CallToolRequest, in mcpOutputArgs) (*mcp.CallToolResult, any, error) {
			return call(MethodOutput, OutputParams{ID: in.ID, Lines: in.Lines})
		})
	mcp.AddTool(s, &mcp.Tool{Name: "wait_for_pill", Annotations: readOnly("Wait for pill"),
		Description: "Block until a pill exits (until=exit), reports a listening port (until=port), or prints a regular expression (until=pattern). Returns reached=false with reason \"exited\" if the pill ended first. Use after run_in_pill to wait until a server is ready."},
		func(_ context.Context, _ *mcp.CallToolRequest, in mcpWaitArgs) (*mcp.CallToolResult, any, error) {
			return call(MethodWait, WaitParams{ID: in.ID, Until: in.Until, Pattern: in.Pattern, TimeoutMs: in.TimeoutMs})
		})
	mcp.AddTool(s, &mcp.Tool{Name: "run_in_pill", Annotations: acting("Run in a new pill", false),
		Description: "Start a long-running command (dev server, watcher, ping -t, long build or test run) in a new InTerm pill that you own and the user can see, instead of a background shell. Call search_pills first. Set wait_until=port for servers to get one result once the server is ready (pill id, port, last output lines). If the same command already runs in that directory, this fails with the existing pill's id: use that pill."},
		func(_ context.Context, _ *mcp.CallToolRequest, in mcpRunArgs) (*mcp.CallToolResult, any, error) {
			return runAndWait(dial, in)
		})
	mcp.AddTool(s, &mcp.Tool{Name: "send_pill_input", Annotations: acting("Type into a pill", false),
		Description: "Type text into a pill you started (e.g. answer a prompt, or press a dev server shortcut). Denied for pills you did not start."},
		func(_ context.Context, _ *mcp.CallToolRequest, in mcpInputArgs) (*mcp.CallToolResult, any, error) {
			text := in.Text
			if in.PressEnter {
				text += "\r"
			}
			return call(MethodInput, InputParams{ID: in.ID, Text: text})
		})
	mcp.AddTool(s, &mcp.Tool{Name: "kill_pill", Annotations: acting("Stop a pill", true),
		Description: "Stop a pill you started and its whole process tree, and remove it. Denied for pills you did not start."},
		func(_ context.Context, _ *mcp.CallToolRequest, in mcpPillArg) (*mcp.CallToolResult, any, error) {
			return call(MethodKill, IDParams{ID: in.ID})
		})
	mcp.AddTool(s, &mcp.Tool{Name: "restart_pill", Annotations: acting("Restart a pill", true),
		Description: "Restart a pill you started (kill it and run the same command again). Returns the new pill id. Denied for pills you did not start."},
		func(_ context.Context, _ *mcp.CallToolRequest, in mcpPillArg) (*mcp.CallToolResult, any, error) {
			return call(MethodRestart, IDParams{ID: in.ID})
		})
	return s
}

// runAndWait starts a pill and, with WaitUntil, waits for it in the same tool call (fewer agent round trips).
func runAndWait(dial Dialer, in mcpRunArgs) (*mcp.CallToolResult, any, error) {
	raw, fail := rawCall(dial, MethodRun, RunParams{Command: in.Command, Cwd: in.Cwd, Label: in.Label})
	if fail != nil || in.WaitUntil == "" {
		return result(raw, fail)
	}
	var started struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(raw, &started)
	waited, fail := rawCall(dial, MethodWait, WaitParams{ID: started.ID, Until: in.WaitUntil, Pattern: in.WaitPattern, TimeoutMs: in.TimeoutMs})
	out := map[string]any{"id": started.ID, "started": json.RawMessage(raw)}
	if fail != nil {
		out["wait_error"] = firstText(fail)
	} else {
		out["wait"] = json.RawMessage(waited)
	}
	if tail, f := rawCall(dial, MethodOutput, OutputParams{ID: started.ID, Lines: 15}); f == nil {
		out["output"] = json.RawMessage(tail)
	}
	b, _ := json.Marshal(out)
	return result(b, nil)
}

// rawCall runs one control request on a fresh connection; a failure comes back as a tool error result.
func rawCall(dial Dialer, method string, params any) (json.RawMessage, *mcp.CallToolResult) {
	c, err := dial()
	if err != nil {
		msg := err.Error()
		if errors.Is(err, ErrNotInInterm) {
			msg = "InTerm is not reachable: this agent is not running inside an InTerm pill (INTERM_PIPE is not set). The InTerm tools only work when the agent is started from an InTerm pill."
		}
		return nil, toolError(msg)
	}
	defer c.Close()
	var raw json.RawMessage
	if err := c.Call(method, params, &raw); err != nil {
		var rpcErr *Error
		if errors.As(err, &rpcErr) {
			msg := rpcErr.Message
			if len(rpcErr.Data) > 0 {
				msg += "\n" + string(rpcErr.Data)
			}
			return nil, toolError(msg)
		}
		return nil, toolError(fmt.Sprintf("InTerm connection failed: %v", err))
	}
	return raw, nil
}

func result(raw json.RawMessage, fail *mcp.CallToolResult) (*mcp.CallToolResult, any, error) {
	if fail != nil {
		return fail, nil, nil
	}
	var pretty any
	text := string(raw)
	if json.Unmarshal(raw, &pretty) == nil {
		if b, err := json.MarshalIndent(pretty, "", "  "); err == nil {
			text = string(b)
		}
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
}

func firstText(r *mcp.CallToolResult) string {
	for _, c := range r.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			return tc.Text
		}
	}
	return ""
}

// callTool runs one control request on a fresh connection and turns the outcome into tool content.
// Failures (not inside InTerm, denied, collision, timeout) are tool errors the agent can read, not
// protocol errors.
func callTool(dial Dialer, method string, params any) (*mcp.CallToolResult, any, error) {
	return result(rawCall(dial, method, params))
}

func toolError(msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: msg}}}
}
