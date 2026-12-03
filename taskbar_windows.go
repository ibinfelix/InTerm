//go:build windows

package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// FR-6 (S10, BL-005): flash InTerm's taskbar button while a pill awaits a decision and InTerm is not the
// foreground window. FLASHW_TIMERNOFG keeps flashing until the window comes to the foreground.

var (
	modUser32               = windows.NewLazySystemDLL("user32.dll")
	procFlashWindowEx       = modUser32.NewProc("FlashWindowEx")
	procGetForegroundWindow = modUser32.NewProc("GetForegroundWindow")
)

const (
	flashwStop       = 0x0
	flashwTray       = 0x2
	flashwTimerNoFG  = 0xC
	flashCountRepeat = 0 // with FLASHW_TIMERNOFG: until foreground
)

type flashWInfo struct {
	cbSize    uint32
	hwnd      uintptr
	dwFlags   uint32
	uCount    uint32
	dwTimeout uint32
}

// flashTaskbar starts (flash=true) or stops the taskbar flash for hwnd. Starting is skipped when InTerm
// is already the foreground window: the user is looking at the blinking pill.
func flashTaskbar(hwndPtr unsafe.Pointer, flash bool) {
	hwnd := uintptr(hwndPtr)
	if hwnd == 0 || procFlashWindowEx.Find() != nil {
		return
	}
	info := flashWInfo{hwnd: hwnd, dwFlags: flashwStop}
	if flash {
		if fg, _, _ := procGetForegroundWindow.Call(); fg == hwnd {
			return
		}
		info.dwFlags = flashwTray | flashwTimerNoFG
		info.uCount = flashCountRepeat
	}
	info.cbSize = uint32(unsafe.Sizeof(info))
	procFlashWindowEx.Call(uintptr(unsafe.Pointer(&info)))
}
