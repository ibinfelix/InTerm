package agentsetup

import (
	"context"
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

// runHidden runs a console CLI from the GUI process without flashing a console window.
func runHidden(ctx context.Context, exe string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	return cmd.CombinedOutput()
}
