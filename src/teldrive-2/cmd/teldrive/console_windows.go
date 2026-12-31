//go:build windows

package main

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")

	procAttachConsole    = kernel32.NewProc("AttachConsole")
	procGetStdHandle     = kernel32.NewProc("GetStdHandle")
	procGetFileType      = kernel32.NewProc("GetFileType")
	procSetConsoleOutput = kernel32.NewProc("SetConsoleOutputCP")
	procGetConsoleWindow = kernel32.NewProc("GetConsoleWindow")
	procMessageBoxW      = user32.NewProc("MessageBoxW")
	procShowWindow       = user32.NewProc("ShowWindow")
)

const (
	stdOutputHandle = ^uintptr(10) // (DWORD)-11
	attachParent    = ^uintptr(0)  // ATTACH_PARENT_PROCESS
)

// attachParentConsole reconnects stdout/stderr for the GUI-subsystem build when
// it was launched from cmd/PowerShell, so `teldrive version`, `check`, and
// `run` still behave like command-line tools. Double-clicked starts have no
// parent console and stay silent, with the tray icon as their only UI.
func attachParentConsole() {
	attached, _, _ := procAttachConsole.Call(attachParent)
	if attached == 0 {
		return
	}
	if file, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout, os.Stderr = file, file
	}
	if file, err := os.OpenFile("CONIN$", os.O_RDONLY, 0); err == nil {
		os.Stdin = file
	}
}

// consoleOutputAvailable reports whether stdout is a real console or pipe. A
// GUI-subsystem exe started by double-click has no usable standard handle.
func consoleOutputAvailable() bool {
	handle, _, _ := procGetStdHandle.Call(stdOutputHandle)
	if handle == 0 || handle == ^uintptr(0) {
		return false
	}
	kind, _, _ := procGetFileType.Call(handle)
	return kind != 0 // FILE_TYPE_UNKNOWN means there is no usable handle
}

// reportStartupFailure shows a native message box when there is no console to
// print to. Autostart failures stay in the log so boot is not interrupted.
func reportStartupFailure(err error) {
	if err == nil || consoleOutputAvailable() {
		return
	}
	for _, arg := range os.Args[1:] {
		if arg == "--autostart" || arg == "--autostart=true" {
			return
		}
	}
	message := "Teldrive 无法启动：\n\n" + err.Error() + "\n\n日志：%LOCALAPPDATA%\\Teldrive\\logs\\teldrive.log"
	title := "Teldrive"
	ptrMessage, _ := syscall.UTF16PtrFromString(message)
	ptrTitle, _ := syscall.UTF16PtrFromString(title)
	const mbIconError, mbSetForeground = 0x00000010, 0x00010000
	_, _, _ = procMessageBoxW.Call(0, uintptr(unsafe.Pointer(ptrMessage)), uintptr(unsafe.Pointer(ptrTitle)), mbIconError|mbSetForeground)
}

// enableUTF8Console switches the attached console to UTF-8 so the launcher hint
// (which is Chinese) is readable on a system whose default console code page is
// a legacy one such as 936. Best effort: if there is no console, or the call
// fails, output falls back to whatever the console already uses.
func enableUTF8Console() {
	const utf8CodePage = 65001
	_, _, _ = procSetConsoleOutput.Call(uintptr(utf8CodePage))
}

// minimizeConsoleWindow hides the console when the app is started at login, so an
// autostart does not throw a black window in the user's face every boot.
func minimizeConsoleWindow() {
	const swMinimize = 6
	handle, _, _ := procGetConsoleWindow.Call()
	if handle == 0 {
		return
	}
	_, _, _ = procShowWindow.Call(handle, uintptr(swMinimize))
}
