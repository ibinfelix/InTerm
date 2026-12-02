//go:build windows

package main

import (
	"unsafe"

	"golang.org/x/sys/windows"

	"interm/internal/manager"
)

const (
	dwmwaSystemBackdropType = 38
	dwmsbtNone              = 1
	dwmsbtMainWindow        = 2 // Mica
	dwmsbtTransientWindow   = 3 // Acrylic
)

var (
	modDwmapi               = windows.NewLazySystemDLL("dwmapi.dll")
	procDwmSetWindowAttr    = modDwmapi.NewProc("DwmSetWindowAttribute")
)

// applyWindowsBackdrop dynamically updates Windows 11 DWM backdrop (Acrylic / Mica / Solid Dark)
// at runtime when the user changes Window Backdrop in FR-17 Options Menu.
func applyWindowsBackdrop(hwndPtr unsafe.Pointer, mode manager.BackdropMode) {
	if hwndPtr == nil {
		return
	}
	var val uint32
	switch mode {
	case manager.BackdropMica:
		val = dwmsbtMainWindow
	case manager.BackdropSolidDark:
		val = dwmsbtNone
	default:
		val = dwmsbtTransientWindow
	}
	_, _, _ = procDwmSetWindowAttr.Call(
		uintptr(hwndPtr),
		uintptr(dwmwaSystemBackdropType),
		uintptr(unsafe.Pointer(&val)),
		uintptr(unsafe.Sizeof(val)),
	)
}
