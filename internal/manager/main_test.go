package manager

import (
	"os"
	"testing"
)

// TestMain unpacks the bundled ConPTY (internal/pty, DEV-008) into a temp dir so tests never touch
// %LOCALAPPDATA%\InTerm.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "interm-conpty-*")
	if err != nil {
		panic(err)
	}
	os.Setenv("INTERM_CONPTY_DIR", dir)
	// never record into a developer's capture folder when the suite runs inside a capturing InTerm
	os.Unsetenv(captureDirEnv)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
