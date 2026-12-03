//go:build windows

package pty

// Minimal ConPTY host (DEV-008, S10). Adapted from github.com/UserExistsError/conpty v0.1.4
// (MIT License, Copyright (c) 2020 UserExistsError) with one change: the pseudo console functions come
// from a selectable DLL, so InTerm can use the bundled Microsoft conpty.dll (which passes OSC replies
// such as the OSC 7501 probe answer through to the child) and fall back to the Windows built-in one.

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ErrConPtyUnsupported is returned when no pseudo console implementation is available.
var ErrConPtyUnsupported = errors.New("ConPTY is not available on this version of Windows")

const (
	stillActive                      uint32  = 259
	sOK                              uintptr = 0
	procThreadAttributePseudoconsole uintptr = 0x20016
)

// conptyAPI is one pseudo console implementation (kernel32 or a bundled conpty.dll).
type conptyAPI struct {
	create, resize, close *windows.LazyProc
	bundled               bool
}

func (a *conptyAPI) available() error {
	for _, p := range []*windows.LazyProc{a.create, a.resize, a.close} {
		if err := p.Find(); err != nil {
			return err
		}
	}
	return nil
}

func inboxConpty() *conptyAPI {
	k := windows.NewLazySystemDLL("kernel32.dll")
	return &conptyAPI{create: k.NewProc("CreatePseudoConsole"), resize: k.NewProc("ResizePseudoConsole"), close: k.NewProc("ClosePseudoConsole")}
}

// loadConpty loads a conpty.dll by absolute path. It exports the same three functions as kernel32.
func loadConpty(path string) (*conptyAPI, error) {
	d := windows.NewLazyDLL(path)
	if err := d.Load(); err != nil {
		return nil, fmt.Errorf("load %s: %w", path, err)
	}
	api := &conptyAPI{create: d.NewProc("CreatePseudoConsole"), resize: d.NewProc("ResizePseudoConsole"), close: d.NewProc("ClosePseudoConsole"), bundled: true}
	if err := api.available(); err != nil {
		return nil, err
	}
	return api, nil
}

func packCoord(cols, rows int) uintptr {
	return uintptr((int32(int16(rows)) << 16) | int32(int16(cols)))
}

// conPty is a child process attached to a pseudo console.
type conPty struct {
	api                          *conptyAPI
	hpc                          windows.Handle
	pi                           *windows.ProcessInformation
	ptyIn, ptyOut, cmdIn, cmdOut windows.Handle
}

type conPtyArgs struct {
	cols, rows int
	workDir    string
	env        []string
}

// startConPty starts commandLine attached to a new pseudo console created by api.
func startConPty(api *conptyAPI, commandLine string, args conPtyArgs) (*conPty, error) {
	if err := api.available(); err != nil {
		return nil, ErrConPtyUnsupported
	}
	var cmdIn, cmdOut, ptyIn, ptyOut windows.Handle
	if err := windows.CreatePipe(&ptyIn, &cmdIn, nil, 0); err != nil {
		return nil, fmt.Errorf("CreatePipe: %v", err)
	}
	if err := windows.CreatePipe(&cmdOut, &ptyOut, nil, 0); err != nil {
		closeHandles(ptyIn, cmdIn)
		return nil, fmt.Errorf("CreatePipe: %v", err)
	}

	var hpc windows.Handle
	if ret, _, _ := api.create.Call(packCoord(args.cols, args.rows), uintptr(ptyIn), uintptr(ptyOut), 0, uintptr(unsafe.Pointer(&hpc))); ret != sOK {
		closeHandles(ptyIn, ptyOut, cmdIn, cmdOut)
		return nil, fmt.Errorf("CreatePseudoConsole failed with status 0x%x", ret)
	}

	pi, err := createProcessAttachedToPTY(hpc, commandLine, args.workDir, args.env)
	if err != nil {
		closeHandles(ptyIn, ptyOut, cmdIn, cmdOut)
		api.close.Call(uintptr(hpc))
		return nil, fmt.Errorf("failed to create console process: %v", err)
	}
	return &conPty{api: api, hpc: hpc, pi: pi, ptyIn: ptyIn, ptyOut: ptyOut, cmdIn: cmdIn, cmdOut: cmdOut}, nil
}

func createProcessAttachedToPTY(hpc windows.Handle, commandLine, workDir string, env []string) (*windows.ProcessInformation, error) {
	cmdLine, err := windows.UTF16PtrFromString(commandLine)
	if err != nil {
		return nil, err
	}
	var currentDirectory *uint16
	if workDir != "" {
		if currentDirectory, err = windows.UTF16PtrFromString(workDir); err != nil {
			return nil, err
		}
	}
	var envBlock *uint16
	flags := uint32(windows.EXTENDED_STARTUPINFO_PRESENT)
	if env != nil {
		flags |= uint32(windows.CREATE_UNICODE_ENVIRONMENT)
		envBlock = createEnvBlock(env)
	}

	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return nil, err
	}
	defer attrs.Delete()
	// The attribute value is the HPCON itself (not a pointer to it), as CreateProcess expects; reinterpret
	// the handle's bits as the pointer-typed argument.
	hpcValue := *(*unsafe.Pointer)(unsafe.Pointer(&hpc))
	if err := attrs.Update(procThreadAttributePseudoconsole, hpcValue, unsafe.Sizeof(hpc)); err != nil {
		return nil, fmt.Errorf("UpdateProcThreadAttribute: %v", err)
	}
	si := &windows.StartupInfoEx{ProcThreadAttributeList: attrs.List()}
	si.Cb = uint32(unsafe.Sizeof(*si))
	// Never inherit InTerm's own std handles; the child must use the pseudo console's.
	si.Flags |= windows.STARTF_USESTDHANDLES

	var pi windows.ProcessInformation
	if err := windows.CreateProcess(nil, cmdLine, nil, nil, false, flags, envBlock, currentDirectory, &si.StartupInfo, &pi); err != nil {
		return nil, err
	}
	return &pi, nil
}

// createEnvBlock builds a UTF-16 environment block (see syscall.createEnvBlock).
func createEnvBlock(envv []string) *uint16 {
	if len(envv) == 0 {
		return &utf16.Encode([]rune("\x00\x00"))[0]
	}
	length := 0
	for _, s := range envv {
		length += len(s) + 1
	}
	length++
	b := make([]byte, length)
	i := 0
	for _, s := range envv {
		copy(b[i:], s)
		i += len(s) + 1 // NUL separator (b is zeroed)
	}
	return &utf16.Encode([]rune(string(b)))[0]
}

// closeHandles closes every valid handle and returns the first error.
func closeHandles(handles ...windows.Handle) error {
	var err error
	for _, h := range handles {
		if h != windows.InvalidHandle && h != 0 {
			if e := windows.CloseHandle(h); err == nil {
				err = e
			}
		}
	}
	return err
}

// Close closes the pseudo console (terminating the attached process) and all handles.
func (c *conPty) Close() error {
	c.api.close.Call(uintptr(c.hpc))
	return closeHandles(c.pi.Process, c.pi.Thread, c.ptyIn, c.ptyOut, c.cmdIn, c.cmdOut)
}

// Wait blocks until the process exits and returns its exit code.
func (c *conPty) Wait(ctx context.Context) (uint32, error) {
	for {
		if err := ctx.Err(); err != nil {
			return stillActive, fmt.Errorf("wait canceled: %v", err)
		}
		ret, _ := windows.WaitForSingleObject(c.pi.Process, 1000)
		if ret != uint32(windows.WAIT_TIMEOUT) {
			var exitCode uint32 = stillActive
			err := windows.GetExitCodeProcess(c.pi.Process, &exitCode)
			return exitCode, err
		}
	}
}

func (c *conPty) Resize(cols, rows int) error {
	if ret, _, _ := c.api.resize.Call(uintptr(c.hpc), packCoord(cols, rows)); ret != sOK {
		return fmt.Errorf("ResizePseudoConsole failed with status 0x%x", ret)
	}
	return nil
}

func (c *conPty) Read(p []byte) (int, error) {
	var n uint32
	err := windows.ReadFile(c.cmdOut, p, &n, nil)
	return int(n), err
}

func (c *conPty) Write(p []byte) (int, error) {
	var n uint32
	err := windows.WriteFile(c.cmdIn, p, &n, nil)
	return int(n), err
}

func (c *conPty) Pid() int { return int(c.pi.ProcessId) }
