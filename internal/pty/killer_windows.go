//go:build windows

package pty

import (
	"fmt"
	"os/exec"
	"strconv"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// JobGuard wraps a Windows Job Object configured with JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
// so every child process spawned under a ConPTY session is terminated atomically (FR-9).
type JobGuard struct {
	handle windows.Handle
}

// AttachJobObject creates a Windows Job Object and assigns the target PID to it.
func AttachJobObject(pid int) (*JobGuard, error) {
	if pid <= 0 {
		return nil, fmt.Errorf("pty: invalid pid %d", pid)
	}

	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, fmt.Errorf("CreateJobObject: %w", err)
	}

	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{
			LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE,
		},
	}
	if _, err := windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		_ = windows.CloseHandle(job)
		return nil, fmt.Errorf("SetInformationJobObject: %w", err)
	}

	procHandle, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		_ = windows.CloseHandle(job)
		return nil, fmt.Errorf("OpenProcess(%d): %w", pid, err)
	}
	defer windows.CloseHandle(procHandle)

	if err := windows.AssignProcessToJobObject(job, procHandle); err != nil {
		_ = windows.CloseHandle(job)
		return nil, fmt.Errorf("AssignProcessToJobObject(%d): %w", pid, err)
	}

	return &JobGuard{handle: job}, nil
}

var procIsProcessInJob = windows.NewLazySystemDLL("kernel32.dll").NewProc("IsProcessInJob")

// Contains reports whether pid runs inside this Job Object, i.e. belongs to this session's process tree.
// FR-22 uses it to identify which pill a control-pipe caller runs in (children inherit the job).
func (jg *JobGuard) Contains(pid int) bool {
	if jg == nil || jg.handle == 0 || pid <= 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var in int32
	r, _, _ := procIsProcessInJob.Call(uintptr(h), uintptr(jg.handle), uintptr(unsafe.Pointer(&in)))
	return r != 0 && in != 0
}

// Terminate kills all processes inside the Job Object and closes the handle.
func (jg *JobGuard) Terminate() error {
	if jg == nil || jg.handle == 0 {
		return nil
	}
	h := jg.handle
	jg.handle = 0
	errTerm := windows.TerminateJobObject(h, 1)
	errClose := windows.CloseHandle(h)
	if errTerm != nil {
		return errTerm
	}
	return errClose
}

// Close releases the Job Object handle (which also triggers KILL_ON_JOB_CLOSE).
func (jg *JobGuard) Close() error {
	if jg == nil || jg.handle == 0 {
		return nil
	}
	h := jg.handle
	jg.handle = 0
	return windows.CloseHandle(h)
}

// KillProcessTree terminates a Windows process and all of its descendants cleanly (FR-9).
// Uses the Windows Job Object when attached, falling back to `taskkill /PID <pid> /T /F`.
func KillProcessTree(pid int, job *JobGuard) error {
	var jobErr error
	if job != nil {
		jobErr = job.Terminate()
	}

	if pid > 0 {
		cmd := exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/T", "/F")
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		_ = cmd.Run() // Ignore exit status if process already terminated via Job Object
	}

	return jobErr
}
