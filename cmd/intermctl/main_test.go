package main

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"interm/internal/control"
	"interm/internal/manager"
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
