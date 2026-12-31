//go:build windows

package tray

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

// The tray is written directly against user32/shell32. No cgo and no GUI
// toolkit are needed: teldrive.exe stays one small statically-linked binary.

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
)

var (
	procRegisterClassExW       = user32.NewProc("RegisterClassExW")
	procUnregisterClassW       = user32.NewProc("UnregisterClassW")
	procCreateWindowExW        = user32.NewProc("CreateWindowExW")
	procDefWindowProcW         = user32.NewProc("DefWindowProcW")
	procDestroyWindow          = user32.NewProc("DestroyWindow")
	procGetMessageW            = user32.NewProc("GetMessageW")
	procTranslateMessage       = user32.NewProc("TranslateMessage")
	procDispatchMessageW       = user32.NewProc("DispatchMessageW")
	procPostQuitMessage        = user32.NewProc("PostQuitMessage")
	procPostMessageW           = user32.NewProc("PostMessageW")
	procRegisterWindowMessageW = user32.NewProc("RegisterWindowMessageW")
	procGetCursorPos           = user32.NewProc("GetCursorPos")
	procSetForegroundWindow    = user32.NewProc("SetForegroundWindow")
	procLoadCursorW            = user32.NewProc("LoadCursorW")
	procLoadIconW              = user32.NewProc("LoadIconW")
	procCreateIconFromRes      = user32.NewProc("CreateIconFromResourceEx")
	procDestroyIcon            = user32.NewProc("DestroyIcon")
	procCreatePopupMenu        = user32.NewProc("CreatePopupMenu")
	procAppendMenuW            = user32.NewProc("AppendMenuW")
	procTrackPopupMenu         = user32.NewProc("TrackPopupMenu")
	procDestroyMenu            = user32.NewProc("DestroyMenu")
	procShellNotifyIconW       = shell32.NewProc("Shell_NotifyIconW")
	procGetModuleHandleW       = kernel32.NewProc("GetModuleHandleW")
	procCoInitializeEx         = syscall.NewLazyDLL("ole32.dll").NewProc("CoInitializeEx")
)

const (
	wndClassTray = "TeldriveTrayWindow"

	wmDestroy      = 0x0002
	wmClose        = 0x0010
	wmCommand      = 0x0111
	wmNull         = 0x0000
	wmQuit         = 0x0012
	wmQueryEnd     = 0x0011
	wmEndSession   = 0x0016
	wmLButtonUp    = 0x0202
	wmRButtonUp    = 0x0205
	wmApp          = 0x8000
	wmTrayCallback = wmApp + 1
	wmTrayClose    = wmApp + 2
	wsExToolWindow = 0x00000080
	idcArrow       = 32512
	idiApplication = 32512

	nimAdd      = 0x00000000
	nimModify   = 0x00000001
	nimDelete   = 0x00000002
	nifMessage  = 0x00000001
	nifIcon     = 0x00000002
	nifTip      = 0x00000004
	nifInfo     = 0x00000010
	niifInfo    = 0x00000001
	niifError   = 0x00000003
	niifNoSound = 0x00000010

	mfString     = 0x00000000
	mfSeparator  = 0x00000800
	tpmReturnCmd = 0x0100
	tpmRightBtn  = 0x0002

	idMenuCopy = 3102
	idMenuOpen = 3101
	idMenuQuit = 3103

	trayIconID  = 1
	menuCopy    = "复制链接"
	menuOpen    = "打开浏览器"
	menuQuit    = "退出"
	copiedTitle = "Teldrive"
	copiedText  = "链接已复制"
	copyFailed  = "复制链接失败"
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct{ x, y int32 }

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type notifyIconDataW struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
}

// Options is the set of actions the tray exposes. The callbacks run on the
// message-loop thread and must return quickly; the launcher's callbacks only
// start a browser, write the clipboard, or cancel a context.
type Options struct {
	URL  string
	Open func() error
	Copy func() error
	Quit func()
}

// Tray is one notification-area icon and its hidden message window.
type Tray struct {
	opts Options
	hwnd uintptr
	icon uintptr

	closeOnce sync.Once
	done      chan struct{}
}

var (
	activeMu    sync.Mutex
	activeTray  *Tray
	taskbarMsg  uint32
	trayWndProc = syscall.NewCallback(wndProc)
)

// Supported reports whether this build can create a notification-area icon.
func Supported() bool { return true }

// Start creates the tray icon on a dedicated UI thread and returns once the
// shell accepted it. Close must be called before the process exits.
func Start(opts Options) (*Tray, error) {
	if opts.Quit == nil {
		return nil, errors.New("tray quit callback is required")
	}
	t := &Tray{opts: opts, done: make(chan struct{})}
	ready := make(chan error, 1)

	activeMu.Lock()
	if activeTray != nil {
		activeMu.Unlock()
		return nil, errors.New("tray is already running")
	}
	activeTray = t
	activeMu.Unlock()

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		err := t.run(ready)
		if err != nil {
			activeMu.Lock()
			if activeTray == t {
				activeTray = nil
			}
			activeMu.Unlock()
		}
		close(t.done)
	}()
	if err := <-ready; err != nil {
		<-t.done
		return nil, err
	}
	return t, nil
}

// Close removes the icon, stops the message loop, and waits for its thread.
// It is safe to call more than once.
func (t *Tray) Close() {
	if t == nil {
		return
	}
	t.closeOnce.Do(func() {
		activeMu.Lock()
		hwnd := t.hwnd
		activeMu.Unlock()
		if hwnd != 0 {
			procPostMessageW.Call(hwnd, wmTrayClose, 0, 0)
		}
		<-t.done
		activeMu.Lock()
		if activeTray == t {
			activeTray = nil
		}
		activeMu.Unlock()
		if t.icon != 0 {
			procDestroyIcon.Call(t.icon)
			t.icon = 0
		}
	})
}

func (t *Tray) run(ready chan<- error) error {
	_, _, _ = procCoInitializeEx.Call(0, 2) // COINIT_APARTMENTTHREADED
	instance, _, _ := procGetModuleHandleW.Call(0)
	taskbar, _, _ := procRegisterWindowMessageW.Call(ptrString("TaskbarCreated"))
	taskbarMsg = uint32(taskbar)
	icon := loadTrayIcon()
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)

	className := utf16Ptr(wndClassTray)
	class := wndClassExW{
		hInstance:     instance,
		lpfnWndProc:   trayWndProc,
		hCursor:       cursor,
		hIcon:         icon,
		hIconSm:       icon,
		lpszClassName: className,
	}
	class.cbSize = uint32(unsafe.Sizeof(class))
	atom, _, regErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&class)))
	if atom == 0 && !errors.Is(regErr, syscall.Errno(1410)) { // ERROR_CLASS_ALREADY_EXISTS
		if icon != 0 {
			procDestroyIcon.Call(icon)
		}
		err := fmt.Errorf("register tray window class: %w", regErr)
		ready <- err
		return err
	}

	hwnd, _, createErr := procCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(utf16Ptr("Teldrive"))),
		0, 0, 0, 0, 0, 0, 0, instance, 0,
	)
	if hwnd == 0 {
		_, _, _ = procUnregisterClassW.Call(uintptr(unsafe.Pointer(className)), instance)
		if icon != 0 {
			procDestroyIcon.Call(icon)
		}
		err := fmt.Errorf("create tray window: %w", createErr)
		ready <- err
		return err
	}
	activeMu.Lock()
	t.hwnd, t.icon = hwnd, icon
	activeMu.Unlock()
	if err := t.addIcon(); err != nil {
		procDestroyWindow.Call(hwnd)
		_, _, _ = procUnregisterClassW.Call(uintptr(unsafe.Pointer(className)), instance)
		if icon != 0 {
			procDestroyIcon.Call(icon)
			t.icon = 0
		}
		ready <- err
		return err
	}
	ready <- nil

	var message winMsg
	for {
		result, _, getErr := procGetMessageW.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
		if int32(result) == -1 {
			return fmt.Errorf("tray message loop: %w", getErr)
		}
		if result == 0 {
			return nil
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&message)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&message)))
	}
}

func (t *Tray) addIcon() error {
	data := t.iconData()
	data.uFlags = nifMessage | nifIcon | nifTip
	fillUTF16(data.szTip[:], "Teldrive · "+t.opts.URL)
	result, _, callErr := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&data)))
	if result == 0 {
		return fmt.Errorf("notification area rejected the tray icon: %w (hwnd=0x%x icon=0x%x size=%d)", callErr, data.hWnd, data.hIcon, data.cbSize)
	}
	return nil
}

func (t *Tray) removeIcon() {
	if t == nil || t.hwnd == 0 {
		return
	}
	data := t.iconData()
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&data)))
}

func (t *Tray) iconData() notifyIconDataW {
	activeMu.Lock()
	hwnd, icon := t.hwnd, t.icon
	activeMu.Unlock()
	data := notifyIconDataW{hWnd: hwnd, uID: trayIconID, uCallbackMessage: wmTrayCallback, hIcon: icon}
	data.cbSize = uint32(unsafe.Sizeof(data))
	return data
}

func (t *Tray) balloon(title, text string, failed bool) {
	data := t.iconData()
	data.uFlags = nifInfo
	data.uVersion = 5000
	fillUTF16(data.szInfoTitle[:], title)
	fillUTF16(data.szInfo[:], text)
	flags := uint32(niifInfo | niifNoSound)
	if failed {
		flags = niifError | niifNoSound
	}
	data.dwInfoFlags = flags
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&data)))
}

func (t *Tray) invokeOpen() {
	if t.opts.Open == nil {
		return
	}
	_ = t.opts.Open()
}

func (t *Tray) invokeCopy() {
	if t.opts.Copy == nil {
		return
	}
	if err := t.opts.Copy(); err != nil {
		t.balloon(copiedTitle, copyFailed, true)
		return
	}
	t.balloon(copiedTitle, copiedText, false)
}

func (t *Tray) requestQuit() {
	if t.opts.Quit != nil {
		t.opts.Quit()
	}
}

func (t *Tray) dispatch(command uint32) {
	switch command {
	case idMenuCopy:
		t.invokeCopy()
	case idMenuOpen:
		t.invokeOpen()
	case idMenuQuit:
		t.requestQuit()
	}
}

func (t *Tray) showMenu(hwnd uintptr) {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)
	appendMenu := func(flags, id, text uintptr) {
		_, _, _ = procAppendMenuW.Call(menu, flags, id, text)
	}
	appendMenu(mfString, idMenuCopy, uintptr(unsafe.Pointer(utf16Ptr(menuCopy))))
	appendMenu(mfString, idMenuOpen, uintptr(unsafe.Pointer(utf16Ptr(menuOpen))))
	appendMenu(mfSeparator, 0, 0)
	appendMenu(mfString, idMenuQuit, uintptr(unsafe.Pointer(utf16Ptr(menuQuit))))

	var cursor point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&cursor)))
	procSetForegroundWindow.Call(hwnd)
	command, _, _ := procTrackPopupMenu.Call(
		menu, tpmReturnCmd|tpmRightBtn,
		uintptr(cursor.x), uintptr(cursor.y), 0, hwnd, 0,
	)
	procPostMessageW.Call(hwnd, wmNull, 0, 0)
	if command != 0 {
		t.dispatch(uint32(command))
	}
}

func wndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	activeMu.Lock()
	t := activeTray
	activeMu.Unlock()
	if t == nil {
		result, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
		return result
	}
	switch message {
	case wmTrayCallback:
		switch uint32(lParam & 0xffff) {
		case wmLButtonUp:
			t.invokeOpen()
		case wmRButtonUp:
			t.showMenu(hwnd)
		}
		return 0
	case wmCommand:
		t.dispatch(uint32(wParam & 0xffff))
		return 0
	case wmClose:
		// Installer upgrades and "taskkill" without /F close the process this
		// way. Treat it as a request for the application to stop gracefully;
		// the icon is removed once Run returns and Close is called.
		t.requestQuit()
		return 0
	case wmQueryEnd:
		return 1
	case wmEndSession:
		if wParam != 0 {
			t.requestQuit()
		}
		return 0
	case wmTrayClose:
		t.removeIcon()
		procDestroyWindow.Call(hwnd)
		procPostQuitMessage.Call(0)
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	default:
		if taskbarMsg != 0 && message == taskbarMsg {
			_ = t.addIcon()
			return 0
		}
	}
	result, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return result
}

func loadTrayIcon() uintptr {
	image := trayIcon
	if len(image) >= 22 {
		count := int(image[4]) | int(image[5])<<8
		best, bestSize := -1, 0
		for index := 0; index < count; index++ {
			offset := 6 + index*16
			if offset+16 > len(image) {
				break
			}
			width := int(image[offset])
			if width == 0 {
				width = 256
			}
			if width >= 16 && (bestSize == 0 || width < bestSize) {
				best, bestSize = index, width
			}
		}
		if best < 0 && count > 0 {
			best = 0
		}
		if best >= 0 {
			offset := 6 + best*16
			if offset+16 <= len(image) {
				size := int(image[offset+8]) | int(image[offset+9])<<8 | int(image[offset+10])<<16 | int(image[offset+11])<<24
				start := int(image[offset+12]) | int(image[offset+13])<<8 | int(image[offset+14])<<16 | int(image[offset+15])<<24
				if start > 0 && size > 0 && start+size <= len(image) {
					handle, _, _ := procCreateIconFromRes.Call(
						uintptr(unsafe.Pointer(&image[start])), uintptr(size), 1, 0x00030000, 0, 0, 0)
					if handle != 0 {
						return handle
					}
				}
			}
		}
	}
	fallback, _, _ := procLoadIconW.Call(0, idiApplication)
	return fallback
}

func utf16Ptr(value string) *uint16 {
	pointer, err := syscall.UTF16PtrFromString(value)
	if err != nil {
		return nil
	}
	return pointer
}

func ptrString(value string) uintptr {
	pointer := utf16Ptr(value)
	if pointer == nil {
		return 0
	}
	return uintptr(unsafe.Pointer(pointer))
}

func fillUTF16(target []uint16, text string) {
	if len(target) == 0 {
		return
	}
	encoded, _ := syscall.UTF16FromString(text)
	if len(encoded) > len(target) {
		encoded = encoded[:len(target)-1]
		encoded = append(encoded, 0)
	}
	copy(target, encoded)
}

// menuLabelsForTest keeps the exact user-visible Chinese labels in one place.
func menuLabelsForTest() []string { return []string{menuCopy, menuOpen, menuQuit} }
