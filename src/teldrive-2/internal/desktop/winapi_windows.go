//go:build windows

package desktop

import (
	"syscall"
	"unsafe"
)

// Minimal Win32 bindings for the two native actions the web UI cannot do for
// itself: choosing a folder on this computer and copying text to the clipboard.
// The v2 window/tray shell that used to live here has been removed.
// utf16Ptr returns a NUL-terminated UTF-16 pointer for a Win32 call.
func utf16Ptr(value string) *uint16 {
	pointer, err := syscall.UTF16PtrFromString(value)
	if err != nil {
		return nil
	}
	return pointer
}

var _ = unsafe.Pointer(nil)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
)

var (
	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procOpenClipboard    = user32.NewProc("OpenClipboard")
	procCloseClipboard   = user32.NewProc("CloseClipboard")
	procEmptyClipboard   = user32.NewProc("EmptyClipboard")
	procSetClipboardData = user32.NewProc("SetClipboardData")
	procGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	procGlobalLock       = kernel32.NewProc("GlobalLock")
	procGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
	procRtlMoveMemory    = kernel32.NewProc("RtlMoveMemory")
)
