//go:build windows

package main

import (
	"unsafe"

	"golang.org/x/sys/windows"

	"interm/internal/manager"
)

const (
	dwmwaUseImmersiveDarkMode   = 20
	dwmwaWindowCornerPreference = 33
	dwmwaSystemBackdropType     = 38

	dwmwcpRound           = 2
	dwmsbtNone            = 1
	dwmsbtMainWindow      = 2 // Mica
	dwmsbtTransientWindow = 3 // Acrylic

	wtaNonClient       = 1
	wtncaNoDrawCaption = 0x00000001
	wtncaNoDrawIcon    = 0x00000002
	wtncaNoSysMenu     = 0x00000004
	wtncaMaskAll       = wtncaNoDrawCaption | wtncaNoDrawIcon | wtncaNoSysMenu
)

type dwmMargins struct {
	cxLeftWidth    int32
	cxRightWidth   int32
	cyTopHeight    int32
	cyBottomHeight int32
}

type wtaOptions struct {
	dwFlags uint32
	dwMask  uint32
}

var (
	modDwmapi                        = windows.NewLazySystemDLL("dwmapi.dll")
	procDwmSetWindowAttr             = modDwmapi.NewProc("DwmSetWindowAttribute")
	procDwmExtendFrameIntoClientArea = modDwmapi.NewProc("DwmExtendFrameIntoClientArea")

	modUxtheme               = windows.NewLazySystemDLL("uxtheme.dll")
	procSetWindowThemeAttrib = modUxtheme.NewProc("SetWindowThemeAttribute")
)

// applyWindowsBackdrop applies Windows 11 DWM Acrylic / Mica translucency matching
// either Light (bright frosted glass) or Dark mode while suppressing DWM caption painting.
func applyWindowsBackdrop(hwndPtr unsafe.Pointer, mode manager.BackdropMode, theme manager.ThemeMode) {
	if hwndPtr == nil {
		return
	}
	hwnd := uintptr(hwndPtr)

	// Suppress DWM painting of titlebar/icon/sysmenu WITHOUT stripping WS_SYSMENU
	opts := wtaOptions{
		dwFlags: wtncaMaskAll,
		dwMask:  wtncaMaskAll,
	}
	_, _, _ = procSetWindowThemeAttrib.Call(
		hwnd,
		uintptr(wtaNonClient),
		uintptr(unsafe.Pointer(&opts)),
		uintptr(unsafe.Sizeof(opts)),
	)

	// Match DWM Acrylic/Mica brightness to Light vs Dark mode
	darkMode := uint32(1)
	if theme == manager.ThemeLight {
		darkMode = 0
	}
	_, _, _ = procDwmSetWindowAttr.Call(
		hwnd,
		uintptr(dwmwaUseImmersiveDarkMode),
		uintptr(unsafe.Pointer(&darkMode)),
		uintptr(unsafe.Sizeof(darkMode)),
	)

	cornerPref := uint32(dwmwcpRound)
	_, _, _ = procDwmSetWindowAttr.Call(
		hwnd,
		uintptr(dwmwaWindowCornerPreference),
		uintptr(unsafe.Pointer(&cornerPref)),
		uintptr(unsafe.Sizeof(cornerPref)),
	)

	var margins dwmMargins
	var backdropVal uint32

	switch mode {
	case manager.BackdropMica:
		margins = dwmMargins{-1, -1, -1, -1}
		backdropVal = dwmsbtMainWindow
	case manager.BackdropSolidDark:
		margins = dwmMargins{1, 1, 1, 1}
		backdropVal = dwmsbtNone
	default: // BackdropAcrylic
		margins = dwmMargins{-1, -1, -1, -1}
		backdropVal = dwmsbtTransientWindow
	}

	_, _, _ = procDwmExtendFrameIntoClientArea.Call(
		hwnd,
		uintptr(unsafe.Pointer(&margins)),
	)
	_, _, _ = procDwmSetWindowAttr.Call(
		hwnd,
		uintptr(dwmwaSystemBackdropType),
		uintptr(unsafe.Pointer(&backdropVal)),
		uintptr(unsafe.Sizeof(backdropVal)),
	)
}
