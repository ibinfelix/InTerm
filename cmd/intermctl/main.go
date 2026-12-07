// Command intermctl controls InTerm pills from inside an InTerm pill (FR-22, S12): list, search, read and
// wait on pills, start pills owned by the calling pill, and type into, kill or restart those.
//
// It reaches its InTerm instance through INTERM_PIPE, which InTerm sets in every pill.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"interm/internal/agentsetup"
	"interm/internal/control"
	"interm/internal/dsa"
	"interm/internal/manager"
	"interm/internal/version"
	"interm/internal/workspace"
)

// Exit codes.
const (
	exitOK         = 0
	exitError      = 1 // the operation failed (denied, not found, collision, timeout, ...)
	exitUsage      = 2
	exitNoInterm   = 3 // not inside InTerm, or InTerm is not reachable
	exitNotReached = 4 // wait finished without reaching the condition (the pill exited)
)

const usage = `intermctl — control InTerm pills from inside an InTerm pill

Usage:
  intermctl list                                   all pills (owner "user" = started by the user)
  intermctl search [<text>] [--status S] [--port N] [--cwd DIR]
                                                   find pills (search before starting a server)
  intermctl status <id>                            one pill
  intermctl output <id> [--lines N]                ANSI-stripped output tail (default 50 lines)
  intermctl wait <id> --until exit|port|pattern [--pattern REGEX] [--timeout MS]
                                                   block until the pill exits, listens on a port, or
                                                   prints the pattern (default timeout 30000 ms)
  intermctl run <command> [--cwd DIR] [--label L]  start a pill owned by this pill
  intermctl input <id> <text> [--enter]            type into a pill this pill started
  intermctl kill <id>                              stop a pill this pill started
  intermctl restart <id>                           restart a pill this pill started
  intermctl attention [--clear] [--reason TEXT]    mark (or clear) this pill as waiting for the user
  intermctl attention --hook                       same, for agent hooks: reads the hook's JSON from
                                                   stdin, never fails (e.g. a Claude Code Notification hook)
  intermctl agents remove [--reset-prompt]         unregister InTerm from Claude Code and Antigravity
                                                   (MCP server, hook, skill); the uninstaller runs it with
                                                   --reset-prompt so a reinstall offers setup again
  intermctl --version                              print the version
  intermctl mcp                                    run the InTerm MCP server over stdio, for AI agents:
                                                   claude mcp add --scope user interm -- intermctl mcp

Options:
  --json    print the raw JSON result
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

type args struct {
	pos   []string
	flags map[string]string
}

var valueFlags = map[string]bool{"status": true, "port": true, "cwd": true, "lines": true, "until": true,
	"pattern": true, "timeout": true, "label": true, "reason": true}

var boolFlags = map[string]bool{"json": true, "enter": true, "help": true, "clear": true, "hook": true, "version": true, "reset-prompt": true}

// parseArgs accepts flags anywhere (--k v, --k=v); "--" ends flag parsing.
func parseArgs(in []string) (args, error) {
	a := args{flags: map[string]string{}}
	for i := 0; i < len(in); i++ {
		s := in[i]
		if s == "--" {
			a.pos = append(a.pos, in[i+1:]...)
			break
		}
		if s == "-h" {
			a.flags["help"] = "true"
			continue
		}
		if !strings.HasPrefix(s, "--") || len(s) == 2 {
			a.pos = append(a.pos, s)
			continue
		}
		key, val, hasVal := strings.Cut(s[2:], "=")
		switch {
		case boolFlags[key]:
			a.flags[key] = "true"
		case valueFlags[key]:
			if !hasVal {
				if i+1 >= len(in) {
					return a, fmt.Errorf("--%s needs a value", key)
				}
				i++
				val = in[i]
			}
			a.flags[key] = val
		default:
			return a, fmt.Errorf("unknown option --%s", key)
		}
	}
	return a, nil
}

func (a args) intFlag(name string) (int, error) {
	v, ok := a.flags[name]
	if !ok {
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("--%s must be a number", name)
	}
	return n, nil
}

func run(argv []string, stdin io.Reader, stdout, stderr io.Writer) int {
	a, err := parseArgs(argv)
	if err != nil {
		fmt.Fprintf(stderr, "intermctl: %v\n\n%s", err, usage)
		return exitUsage
	}
	if a.flags["version"] != "" || (len(a.pos) > 0 && a.pos[0] == "version") {
		fmt.Fprintf(stdout, "intermctl %s\n", version.String())
		return exitOK
	}
	if len(a.pos) == 0 || a.flags["help"] != "" || a.pos[0] == "help" {
		fmt.Fprint(stdout, usage)
		if len(a.pos) == 0 && a.flags["help"] == "" {
			return exitUsage
		}
		return exitOK
	}
	cmd, rest := a.pos[0], a.pos[1:]
	asJSON := a.flags["json"] != ""

	switch {
	case cmd == "mcp":
		// FR-22 / D5: MCP over stdio. Tools report "not inside InTerm" themselves, so the agent's MCP
		// registration works in every terminal.
		srv := control.NewMCPServer(control.EnvDialer, version.Version)
		if err := srv.Run(context.Background(), &mcp.StdioTransport{}); err != nil && !errors.Is(err, io.EOF) {
			fmt.Fprintf(stderr, "intermctl mcp: %v\n", err)
			return exitError
		}
		return exitOK
	case cmd == "attention" && a.flags["hook"] != "":
		return hookAttention(stdin, a.flags["clear"] != "", stderr)
	case cmd == "agents":
		return agentsCommand(rest, a.flags["reset-prompt"] != "", stdout, stderr)
	}

	method, params, err := buildRequest(cmd, rest, a)
	if err != nil {
		fmt.Fprintf(stderr, "intermctl: %v\n\n%s", err, usage)
		return exitUsage
	}

	timeout := 5 * time.Second
	c, err := control.DialEnv(timeout)
	if err != nil {
		fmt.Fprintf(stderr, "intermctl: %v\n", err)
		return exitNoInterm
	}
	defer c.Close()

	var raw json.RawMessage
	if err := c.Call(method, params, &raw); err != nil {
		var rpcErr *control.Error
		if errors.As(err, &rpcErr) {
			if asJSON {
				b, _ := json.Marshal(rpcErr)
				fmt.Fprintln(stdout, string(b))
			}
			fmt.Fprintf(stderr, "intermctl: %s\n", rpcErr.Message)
			return exitError
		}
		fmt.Fprintf(stderr, "intermctl: %v\n", err)
		return exitNoInterm
	}
	if asJSON {
		fmt.Fprintln(stdout, string(raw))
		if method == control.MethodWait && !waitReached(raw) {
			return exitNotReached
		}
		return exitOK
	}
	return printHuman(stdout, method, raw)
}

func buildRequest(cmd string, rest []string, a args) (string, any, error) {
	needID := func() (string, error) {
		if len(rest) < 1 || strings.TrimSpace(rest[0]) == "" {
			return "", fmt.Errorf("%s needs a pill id", cmd)
		}
		return rest[0], nil
	}
	switch cmd {
	case "list":
		return control.MethodList, nil, nil
	case "attention":
		return control.MethodAttend, control.AttentionParams{Clear: a.flags["clear"] != "", Reason: a.flags["reason"]}, nil
	case "search":
		port, err := a.intFlag("port")
		if err != nil {
			return "", nil, err
		}
		return control.MethodSearch, manager.PillQuery{Query: strings.Join(rest, " "), Status: a.flags["status"], Port: port, Cwd: a.flags["cwd"]}, nil
	case "status", "kill", "restart":
		id, err := needID()
		if err != nil {
			return "", nil, err
		}
		return cmd, control.IDParams{ID: id}, nil
	case "output":
		id, err := needID()
		if err != nil {
			return "", nil, err
		}
		lines, err := a.intFlag("lines")
		if err != nil {
			return "", nil, err
		}
		return control.MethodOutput, control.OutputParams{ID: id, Lines: lines}, nil
	case "wait":
		id, err := needID()
		if err != nil {
			return "", nil, err
		}
		ms, err := a.intFlag("timeout")
		if err != nil {
			return "", nil, err
		}
		until := a.flags["until"]
		if until == "" {
			return "", nil, errors.New("wait needs --until exit|port|pattern")
		}
		return control.MethodWait, control.WaitParams{ID: id, Until: until, Pattern: a.flags["pattern"], TimeoutMs: ms}, nil
	case "run":
		if len(rest) == 0 {
			return "", nil, errors.New("run needs a command")
		}
		return control.MethodRun, control.RunParams{Command: strings.Join(rest, " "), Cwd: a.flags["cwd"], Label: a.flags["label"]}, nil
	case "input":
		if len(rest) < 2 {
			return "", nil, errors.New("input needs a pill id and text")
		}
		text := strings.Join(rest[1:], " ")
		if a.flags["enter"] != "" {
			text += "\r"
		}
		return control.MethodInput, control.InputParams{ID: rest[0], Text: text}, nil
	}
	return "", nil, fmt.Errorf("unknown command %q", cmd)
}

func waitGoal(until, pattern string) string {
	switch until {
	case control.UntilPort:
		return "a listening port"
	case control.UntilPattern:
		return "/" + pattern + "/"
	}
	return until
}

func waitReached(raw json.RawMessage) bool {
	var r struct{ Reached bool }
	_ = json.Unmarshal(raw, &r)
	return r.Reached
}

func printPills(w io.Writer, pills []dsa.ProcessInfo) {
	if len(pills) == 0 {
		fmt.Fprintln(w, "no pills")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tSTATUS\tPORT\tOWNER\tLABEL\tCWD")
	for _, p := range pills {
		port, owner := "-", "user"
		if p.Port > 0 {
			port = strconv.Itoa(p.Port)
		}
		if p.OwnerID != "" {
			owner = p.OwnerID
		}
		status := string(p.Status)
		if p.Status != dsa.ProcessRunning {
			status = fmt.Sprintf("%s(%d)", p.Status, p.ExitCode)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", p.ID, status, port, owner, p.Label, p.Cwd)
	}
	_ = tw.Flush()
}

func printHuman(w io.Writer, method string, raw json.RawMessage) int {
	switch method {
	case control.MethodList, control.MethodSearch:
		var r struct{ Pills []dsa.ProcessInfo }
		_ = json.Unmarshal(raw, &r)
		printPills(w, r.Pills)
	case control.MethodStatus:
		var p dsa.ProcessInfo
		_ = json.Unmarshal(raw, &p)
		printPills(w, []dsa.ProcessInfo{p})
	case control.MethodOutput:
		var r struct{ Output string }
		_ = json.Unmarshal(raw, &r)
		fmt.Fprintln(w, r.Output)
	case control.MethodWait:
		var r struct {
			Reached bool
			Until   string
			Pattern string
			Reason  string
			Pill    dsa.ProcessInfo
		}
		_ = json.Unmarshal(raw, &r)
		if !r.Reached {
			fmt.Fprintf(w, "not reached: pill %s %s before %s (exit code %d)\n", r.Pill.ID, r.Reason, waitGoal(r.Until, r.Pattern), r.Pill.ExitCode)
			return exitNotReached
		}
		switch r.Until {
		case control.UntilExit:
			fmt.Fprintf(w, "reached: pill %s exited with %s (exit code %d)\n", r.Pill.ID, r.Pill.Status, r.Pill.ExitCode)
		case control.UntilPort:
			fmt.Fprintf(w, "reached: pill %s is listening on port %d\n", r.Pill.ID, r.Pill.Port)
		default:
			fmt.Fprintf(w, "reached: pill %s printed /%s/ (%s)\n", r.Pill.ID, r.Pattern, r.Pill.Status)
		}
	case control.MethodRun:
		var r struct{ ID string }
		_ = json.Unmarshal(raw, &r)
		fmt.Fprintf(w, "started pill %s\n", r.ID)
	case control.MethodRestart:
		var r struct{ ID string }
		_ = json.Unmarshal(raw, &r)
		fmt.Fprintf(w, "restarted as pill %s\n", r.ID)
	case control.MethodKill:
		fmt.Fprintln(w, "killed")
	case control.MethodInput:
		fmt.Fprintln(w, "sent")
	case control.MethodAttend:
		var r struct {
			ID        string
			Attention bool
		}
		_ = json.Unmarshal(raw, &r)
		if r.Attention {
			fmt.Fprintf(w, "pill %s is waiting for the user\n", r.ID)
		} else {
			fmt.Fprintf(w, "pill %s attention cleared\n", r.ID)
		}
	}
	return exitOK
}

// hookAttention serves agent hooks (FR-6 / BL-005, S13), e.g. Claude Code's Notification hook. The hook's
// JSON arrives on stdin; its "message" becomes the pill's attention reason. It always exits 0 so a hook can
// never disturb the agent, also when the agent runs outside InTerm.
func hookAttention(stdin io.Reader, clear bool, stderr io.Writer) int {
	var hook struct {
		Message string `json:"message"`
	}
	if stdin != nil {
		if b, err := io.ReadAll(io.LimitReader(stdin, 64<<10)); err == nil && len(strings.TrimSpace(string(b))) > 0 {
			_ = json.Unmarshal(b, &hook)
		}
	}
	c, err := control.DialEnv(2 * time.Second)
	if err != nil {
		return exitOK // not inside InTerm: nothing to mark
	}
	defer c.Close()
	if err := c.Call(control.MethodAttend, control.AttentionParams{Clear: clear, Reason: hook.Message}, nil); err != nil {
		fmt.Fprintf(stderr, "intermctl attention: %v\n", err)
	}
	return exitOK
}

// removeAgents undoes InTerm's agent setup (DEV-011). A variable so tests never touch the real agent configs.
var removeAgents = func() agentsetup.Status { return agentsetup.New().Uninstall() }

// agentsCommand runs `intermctl agents remove` (BL-009): the uninstaller calls it so Claude Code and
// Antigravity are not left with an MCP server, hook and skill pointing at a deleted intermctl.exe.
func agentsCommand(rest []string, resetPrompt bool, stdout, stderr io.Writer) int {
	if len(rest) != 1 || rest[0] != "remove" {
		fmt.Fprintln(stderr, "intermctl: usage: intermctl agents remove [--reset-prompt]")
		return exitUsage
	}
	st := removeAgents()
	if resetPrompt {
		// The uninstall undid the setup, so the next install's first launch offers it again (DEV-011).
		if err := resetAgentPrompt(settingsStore()); err != nil {
			fmt.Fprintf(stderr, "intermctl: settings.json: %v\n", err)
		}
	}
	failed := false
	for _, ag := range []struct {
		name string
		s    agentsetup.AgentStatus
	}{{"Claude Code", st.Claude}, {"Antigravity", st.Antigravity}} {
		switch {
		case ag.s.Error != "":
			failed = true
			fmt.Fprintf(stderr, "intermctl: %s: %s\n", ag.name, ag.s.Error)
		case ag.s.Installed:
			fmt.Fprintf(stdout, "%s: InTerm removed\n", ag.name)
		}
	}
	if failed {
		return exitError
	}
	return exitOK
}

// settingsStore is InTerm's %APPDATA%\InTerm store. A variable so tests use a temp dir.
var settingsStore = func() *workspace.Store { return workspace.NewStore("") }

// resetAgentPrompt clears agentSetupPrompted in settings.json and keeps every other key as it is.
func resetAgentPrompt(store *workspace.Store) error {
	var raw map[string]any
	ok, err := store.LoadSettingsJSON(&raw)
	if err != nil || !ok || raw["agentSetupPrompted"] != true {
		return err
	}
	raw["agentSetupPrompted"] = false
	return store.SaveSettingsJSON(raw)
}
