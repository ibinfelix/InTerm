package pty

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"unicode/utf16"
)

// ErrShellNotFound is returned when neither pwsh.exe nor powershell.exe can be located.
var ErrShellNotFound = errors.New("pty: neither pwsh.exe nor powershell.exe found on system")

// ShellResolution describes the resolved PowerShell executable per FR-1.
type ShellResolution struct {
	Path       string `json:"path"`
	Kind       string `json:"kind"` // "pwsh" or "powershell"
	IsFallback bool   `json:"isFallback"`
}

// ResolvePowerShell implements FR-1: resolve pwsh.exe (PowerShell 7+) on PATH,
// falling back cleanly to Windows powershell.exe if pwsh is not installed.
func ResolvePowerShell() (ShellResolution, error) {
	return resolvePowerShellWithLookup(exec.LookPath)
}

func resolvePowerShellWithLookup(lookPath func(string) (string, error)) (ShellResolution, error) {
	for _, candidate := range []string{"pwsh.exe", "pwsh"} {
		if p, err := lookPath(candidate); err == nil && p != "" {
			return ShellResolution{Path: p, Kind: "pwsh", IsFallback: false}, nil
		}
	}
	for _, candidate := range []string{"powershell.exe", "powershell"} {
		if p, err := lookPath(candidate); err == nil && p != "" {
			return ShellResolution{Path: p, Kind: "powershell", IsFallback: true}, nil
		}
	}
	if sysRoot := os.Getenv("SystemRoot"); sysRoot != "" {
		fallback := filepath.Join(sysRoot, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
		if _, err := os.Stat(fallback); err == nil {
			return ShellResolution{Path: fallback, Kind: "powershell", IsFallback: true}, nil
		}
	}
	return ShellResolution{}, ErrShellNotFound
}

// EncodePowerShellScript encodes a PowerShell script as UTF-16LE Base64 for -EncodedCommand,
// avoiding Windows command-line quoting/escaping bugs.
func EncodePowerShellScript(script string) string {
	utf16Units := utf16.Encode([]rune(script))
	buf := make([]byte, len(utf16Units)*2)
	for i, u := range utf16Units {
		binary.LittleEndian.PutUint16(buf[i*2:], u)
	}
	return base64.StdEncoding.EncodeToString(buf)
}

// BuildCommandLine constructs a PowerShell invocation that runs a command cleanly
// inside ConPTY while preserving ANSI color output, UTF-8 encoding, and exact exit codes.
func BuildCommandLine(shellPath, command string) string {
	// Ensure UTF-8 output and propagate exit code cleanly from both native binaries and PS cmdlets.
	wrapped := fmt.Sprintf(
		"$OutputEncoding = [Console]::InputEncoding = [Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false); "+
			"$LASTEXITCODE = 0; "+
			"& { %s }; "+
			"$__ok = $?; "+
			"if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE } elseif (-not $__ok) { exit 1 } else { exit 0 }",
		command,
	)
	encoded := EncodePowerShellScript(wrapped)
	return fmt.Sprintf(`"%s" -NoLogo -NoProfile -NonInteractive -EncodedCommand %s`, shellPath, encoded)
}

// StartSentinel is an invisible OSC sequence emitted by PowerShell immediately after
// shell startup completes and right before executing the user's command. This ensures
// PowerShell boot latency is never counted toward the FR-3 1500ms auto-stack timer.
const StartSentinel = "\x1b]777;INTERM_START\x07"

// BuildInteractiveCommandLine launches a command inside an interactive ConPTY PowerShell
// (allowing interactive prompts, TUIs, and AI agents that read directly from stdin).
func BuildInteractiveCommandLine(shellPath, command string) string {
	wrapped := fmt.Sprintf(
		"$OutputEncoding = [Console]::InputEncoding = [Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false); "+
			"[Console]::Write([char]27 + ']777;INTERM_START' + [char]7); "+
			"$LASTEXITCODE = 0; "+
			"%s; "+
			"$__ok = $?; "+
			"if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE } elseif (-not $__ok) { exit 1 } else { exit 0 }",
		command,
	)
	encoded := EncodePowerShellScript(wrapped)
	return fmt.Sprintf(`"%s" -NoLogo -NoProfile -EncodedCommand %s`, shellPath, encoded)
}
