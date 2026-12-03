//go:build windows

package pty

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// ProcRef names a process by PID plus creation time, so a reused PID never matches an older process.
type ProcRef struct {
	PID     int
	Created uint64 // FILETIME, 100 ns since 1601
}

// processCreated returns pid's creation time (0 if the process can't be opened).
func processCreated(pid int) uint64 {
	if pid <= 0 {
		return 0
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(h)
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &created, &exited, &kernel, &user); err != nil {
		return 0
	}
	return uint64(created.HighDateTime)<<32 | uint64(created.LowDateTime)
}

// ProcessAncestry returns pid and its live ancestors, nearest first, up to maxDepth entries. A parent link
// counts only if the parent is still running and was created before its child; otherwise the parent PID
// was reused by an unrelated process and the walk stops (DEV-010).
func ProcessAncestry(pid, maxDepth int) []ProcRef {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)
	parent := map[uint32]uint32{}
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		parent[pe.ProcessID] = pe.ParentProcessID
	}

	var chain []ProcRef
	cur := uint32(pid)
	created := processCreated(int(cur))
	for len(chain) < maxDepth && cur != 0 && created != 0 {
		chain = append(chain, ProcRef{PID: int(cur), Created: created})
		next, ok := parent[cur]
		if !ok || next == 0 || next == cur {
			break
		}
		nextCreated := processCreated(int(next))
		if nextCreated == 0 || nextCreated > created {
			break // parent gone, or its PID now belongs to a younger, unrelated process
		}
		cur, created = next, nextCreated
	}
	return chain
}
