package pty

import (
	"fmt"
	"os"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// helperEnv makes the test binary act as a child process inside a ConPTY (see runVTInputEchoHelper).
const helperEnv = "INTERM_PTY_TEST_HELPER"

// TestMain unpacks the bundled ConPTY into a temp dir so tests never touch %LOCALAPPDATA%\InTerm.
func TestMain(m *testing.M) {
	if os.Getenv(helperEnv) == "vt-input-echo" {
		runVTInputEchoHelper()
		os.Exit(0)
	}
	dir, err := os.MkdirTemp("", "interm-conpty-*")
	if err != nil {
		panic(err)
	}
	os.Setenv(conptyDirEnv, dir)
	code := m.Run()
	os.RemoveAll(dir) // best effort: OpenConsole.exe may still be exiting
	os.Exit(code)
}

// runVTInputEchoHelper behaves like an agent CLI in raw mode: VT input on, sends the OSC 7501 probe,
// and prints every chunk it receives on stdin as RECV "<quoted>", until it sees "MARK" or times out.
func runVTInputEchoHelper() {
	in := windows.Handle(os.Stdin.Fd())
	var mode uint32
	_ = windows.GetConsoleMode(in, &mode)
	mode = (mode &^ (windows.ENABLE_LINE_INPUT | windows.ENABLE_ECHO_INPUT | windows.ENABLE_PROCESSED_INPUT)) | windows.ENABLE_VIRTUAL_TERMINAL_INPUT
	if err := windows.SetConsoleMode(in, mode); err != nil {
		fmt.Printf("MODEERR %v\r\n", err)
	}
	got := make(chan string, 64)
	go func() {
		buf := make([]byte, 256)
		for {
			n, err := os.Stdin.Read(buf)
			if n > 0 {
				got <- string(buf[:n])
			}
			if err != nil {
				return
			}
		}
	}()
	os.Stdout.WriteString("\x1b]7501;?\x07")
	deadline := time.After(5 * time.Second)
	acc := ""
	for {
		select {
		case s := <-got:
			fmt.Printf("RECV %q\r\n", s)
			acc += s
			if len(acc) >= 4 && acc[len(acc)-4:] == "MARK" {
				fmt.Printf("HELPERDONE\r\n")
				return
			}
		case <-deadline:
			fmt.Printf("HELPERDONE\r\n")
			return
		}
	}
}
