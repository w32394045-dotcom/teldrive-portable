//go:build windows

package desktop

import (
	"errors"
	"syscall"
	"unsafe"
)

const (
	gmemMoveable  = 0x0002
	cfUnicodeText = 13
)

// CopyToClipboard puts text on the clipboard, replacing whatever was there.
func CopyToClipboard(text string) error {
	if text == "" {
		return errors.New("nothing to copy")
	}
	opened, _, _ := procOpenClipboard.Call(0)
	if opened == 0 {
		return errors.New("the clipboard is in use")
	}
	defer procCloseClipboard.Call()

	procEmptyClipboard.Call()
	encoded, err := syscall.UTF16FromString(text)
	if err != nil {
		return err
	}
	size := uintptr(len(encoded) * 2)
	handle, _, _ := procGlobalAlloc.Call(gmemMoveable, size)
	if handle == 0 {
		return errors.New("the clipboard allocation failed")
	}
	target, _, _ := procGlobalLock.Call(handle)
	if target == 0 {
		return errors.New("the clipboard allocation could not be locked")
	}
	// The move is done by the system: the destination is a uintptr handed back
	// by the allocator, not a Go pointer.
	procRtlMoveMemory.Call(target, uintptr(unsafe.Pointer(&encoded[0])), size)
	procGlobalUnlock.Call(handle)
	if result, _, _ := procSetClipboardData.Call(cfUnicodeText, handle); result == 0 {
		return errors.New("the clipboard rejected the text")
	}
	return nil
}
