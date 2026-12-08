//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var (
	user32DLL           = syscall.NewLazyDLL("user32.dll")
	procFindWindowW     = user32DLL.NewProc("FindWindowW")
	procGetForeground   = user32DLL.NewProc("GetForegroundWindow")
	procFlashWindowEx   = user32DLL.NewProc("FlashWindowEx")
)

const flashwTray = 0x00000002

type flashWInfo struct {
	cbSize    uint32
	hwnd      uintptr
	dwFlags   uint32
	uCount    uint32
	dwTimeout uint32
}

// flashTaskbarIcon pulses Velt's Windows taskbar button 3 times without stealing focus
// whenever a download arrives from Firefox while Velt is in the background or minimized.
func flashTaskbarIcon() {
	titlePtr, err := syscall.UTF16PtrFromString("Velt")
	if err != nil {
		return
	}
	hwnd, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(titlePtr)))
	if hwnd == 0 {
		return
	}
	fg, _, _ := procGetForeground.Call()
	if fg == hwnd {
		return
	}
	info := flashWInfo{
		cbSize:    uint32(unsafe.Sizeof(flashWInfo{})),
		hwnd:      hwnd,
		dwFlags:   flashwTray,
		uCount:    3,
		dwTimeout: 0,
	}
	_, _, _ = procFlashWindowEx.Call(uintptr(unsafe.Pointer(&info)))
}
