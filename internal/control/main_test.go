package control

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"time"
)

// helperEnv turns the test binary into a process inside an InTerm pill that talks to INTERM_PIPE
// (TestEndToEndCallerIdentityFromRealPill).
const (
	helperEnv       = "INTERM_CONTROL_TEST_HELPER"
	helperVictimEnv = "INTERM_CONTROL_TEST_VICTIM"
)

func TestMain(m *testing.M) {
	if os.Getenv(helperEnv) == "agent" {
		runAgentHelper()
		os.Exit(0)
	}
	dir, err := os.MkdirTemp("", "interm-conpty-*")
	if err != nil {
		panic(err)
	}
	os.Setenv("INTERM_CONPTY_DIR", dir) // bundled ConPTY (DEV-008) unpacked away from %LOCALAPPDATA%
	os.Unsetenv("INTERM_CAPTURE_DIR")
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func codeOf(err error) int {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return 0
}

// runAgentHelper behaves like an agent: start an owned pill, try to kill a pill it doesn't own, then kill
// its own pill. One result line per step.
func runAgentHelper() {
	c, err := DialEnv(5 * time.Second)
	if err != nil {
		fmt.Printf("DIAL_ERR %v\r\n", err)
		return
	}
	defer c.Close()

	var run struct {
		ID    string `json:"id"`
		Owner string `json:"owner"`
	}
	if err := c.Call(MethodRun, RunParams{Command: "Start-Sleep -Seconds 30", Label: "helper-child"}, &run); err != nil {
		fmt.Printf("RUN_ERR %d %v\r\n", codeOf(err), err)
	} else {
		fmt.Printf("RUN_OK %s OWNER %s\r\n", run.ID, run.Owner)
	}
	if err := c.Call(MethodKill, IDParams{ID: os.Getenv(helperVictimEnv)}, nil); err != nil {
		fmt.Printf("KILL_VICTIM_ERR %d\r\n", codeOf(err))
	} else {
		fmt.Printf("KILL_VICTIM_OK\r\n")
	}
	if run.ID != "" {
		if err := c.Call(MethodKill, IDParams{ID: run.ID}, nil); err != nil {
			fmt.Printf("KILL_OWN_ERR %d\r\n", codeOf(err))
		} else {
			fmt.Printf("KILL_OWN_OK\r\n")
		}
	}
	fmt.Printf("HELPER_DONE\r\n")
}
