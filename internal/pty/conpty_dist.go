//go:build windows

package pty

import (
	"bytes"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Vendored Microsoft ConPTY (DEV-008, S10). See conptydist/README.md for provenance and hashes.
const bundledConptyVersion = "1.25.261109001"

//go:embed conptydist/conpty.dll
var bundledConptyDLL []byte

//go:embed conptydist/OpenConsole.exe
var bundledOpenConsole []byte

const (
	// conptyBackendEnv selects the pseudo console implementation: "inbox" forces the Windows built-in ConPTY.
	conptyBackendEnv = "INTERM_CONPTY"
	// conptyDirEnv overrides where the bundled files are unpacked (tests use a temp dir).
	conptyDirEnv = "INTERM_CONPTY_DIR"
)

var (
	backendOnce sync.Once
	backend     *conptyAPI
	backendErr  error // why the bundled ConPTY wasn't used (nil when it is)
)

func conptyDistRoot() string {
	if dir := os.Getenv(conptyDirEnv); dir != "" {
		return dir
	}
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "InTerm", "conpty")
}

// activeConpty returns the pseudo console API to use: the bundled conpty.dll when it can be unpacked and
// loaded, otherwise the Windows built-in one. Resolved once per process.
func activeConpty() *conptyAPI {
	backendOnce.Do(func() {
		if strings.EqualFold(os.Getenv(conptyBackendEnv), "inbox") {
			backendErr = fmt.Errorf("%s=inbox", conptyBackendEnv)
			backend = inboxConpty()
			return
		}
		dll, err := unpackBundledConpty(conptyDistRoot())
		if err == nil {
			var api *conptyAPI
			if api, err = loadConpty(dll); err == nil {
				backend = api
				return
			}
		}
		backendErr = err
		backend = inboxConpty()
	})
	return backend
}

// ConptyBackend describes the pseudo console in use, e.g. "bundled 1.25.261109001" or
// "inbox (reason)". For diagnostics and the FR-11 inspector.
func ConptyBackend() string {
	api := activeConpty()
	if api.bundled {
		return "bundled " + bundledConptyVersion
	}
	if backendErr != nil {
		return "inbox (" + backendErr.Error() + ")"
	}
	return "inbox"
}

// unpackBundledConpty writes conpty.dll and OpenConsole.exe into <root>/<version>/ (conpty.dll looks for
// OpenConsole.exe beside itself) and returns the DLL path. Files already present with identical content are
// left alone, so a running InTerm that holds them open never blocks a second instance.
func unpackBundledConpty(root string) (string, error) {
	dir := filepath.Join(root, bundledConptyVersion)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	files := []struct {
		name string
		data []byte
	}{
		{"OpenConsole.exe", bundledOpenConsole},
		{"conpty.dll", bundledConptyDLL},
	}
	for _, f := range files {
		if err := writeIfDifferent(filepath.Join(dir, f.name), f.data); err != nil {
			return "", err
		}
	}
	return filepath.Join(dir, "conpty.dll"), nil
}

func writeIfDifferent(path string, data []byte) error {
	if existing, err := os.ReadFile(path); err == nil && bytes.Equal(existing, data) {
		return nil
	}
	tmp := fmt.Sprintf("%s.%d.tmp", path, os.Getpid())
	if err := os.WriteFile(tmp, data, 0o755); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
