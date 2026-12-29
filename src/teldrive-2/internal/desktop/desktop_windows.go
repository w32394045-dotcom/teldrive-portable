//go:build windows

package desktop

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

// The shell is written directly against user32/shell32 rather than through a
// toolkit. It is one window, one tray icon and one WebView2; every Go GUI toolkit
// on Windows wants cgo, and this project builds with CGO_ENABLED=0 on purpose: a
// portable drive is copied between machines, and a static binary with nothing to
// install is the only kind that survives that.

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
)

const (
	classNameButton = "BUTTON"
	classNameStatic = "STATIC"
	classNameEdit   = "EDIT"
	wndClassPrompt  = "TeldrivePortablePrompt"

	// Styles for the one dialog this package draws with stock controls.
	wsOverlapped  = 0x00000000
	wsCaption     = 0x00C00000
	wsSysMenu     = 0x00080000
	wsChild       = 0x40000000
	wsVisible     = 0x10000000
	wsTabStop     = 0x00010000
	wsBorder      = 0x00800000
	bsPushButton  = 0x00000000
	ssLeft        = 0x00000000
	esLeft        = 0x0000
	esReadOnly    = 0x0800
	esAutoHScroll = 0x0080
	esPassword    = 0x0020
	defaultGuiObj = 17 // DEFAULT_GUI_FONT

	wmDestroy    = 0x0002
	wmSetFont    = 0x0030
	wmClose      = 0x0010
	wmCommand    = 0x0111
	wmTimer      = 0x0113
	wmNull       = 0x0000
	wmQuit       = 0x0012
	wmLButtonUp  = 0x0202
	wmLButtonDbl = 0x0203
	wmRButtonUp  = 0x0205
	wmApp        = 0x8000
	wmAppTray    = wmApp + 1

	// Window placement flags.
	swpNoZOrder = 0x0004
	swpNoMove   = 0x0002

	// System metrics.
	smxScreen = 0
	smyScreen = 1

	nimAdd     = 0x00000000
	nimModify  = 0x00000001
	nimDelete  = 0x00000002
	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004
	nifInfo    = 0x00000010
	niifInfo   = 0x00000001
	// idiApplication and idcArrow are stock resources; both are MAKEINTRESOURCE
	// values rather than handles to files.
	idiApplication = 32512
	idcArrow       = 32512

	mfString      = 0x00000000
	mfSeparator   = 0x00000800
	tpmReturnCmd  = 0x0100
	tpmRightAlign = 0x0008
	cfUnicodeText = 13
	gmemMoveable  = 0x0002

	mbOK            = 0x00000000
	mbIconError     = 0x00000010
	mbIconInfo      = 0x00000040
	mbSetForeground = 0x00010000

	promptInputID  = 2001
	promptOKID     = 2002
	promptCancelID = 2003

	idMenuShow = 3100
	idMenuOpen = 3101
	idMenuCopy = 3102
	idMenuQuit = 3103
)

const (
	// trayIconID is any value, as long as it is stable for the life of the icon.
	trayIconID = 1
	// timerRefresh keeps the tooltip and the window's badge honest.
	timerRefresh = 1
	// refreshIntervalMS is deliberately slow: the numbers barely move, and a
	// program that wakes up continuously just to redraw a tooltip is a bug.
	refreshIntervalMS = 2000
	// maxTooltip is the notification area's limit, in characters.
	maxTooltip = 120
)

type msg struct {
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

// tray is the single live program: one window, one tray icon. The window
// procedure is a package function because the system calls it, so the state it
// needs lives here.
type tray struct {
	cb   Callbacks
	win  *shellWindow
	icon uintptr
	text shellText

	hasIcon     bool
	lastAddress string
	notified    bool
}

var (
	currentMu   sync.Mutex
	current     *tray
	uiThreadID  uintptr
	promptMu    sync.Mutex
	promptValue string
	promptOK    bool
)

func utf16Ptr(value string) *uint16 {
	pointer, err := syscall.UTF16PtrFromString(value)
	if err != nil {
		// Only possible when the string contains a NUL, which no label here does.
		return nil
	}
	return pointer
}

func call(proc *syscall.LazyProc, args ...uintptr) (uintptr, error) {
	result, _, err := proc.Call(args...)
	if result == 0 {
		if err != nil && !errors.Is(err, syscall.Errno(0)) {
			return 0, err
		}
	}
	return result, nil
}

// Run creates the window and the tray icon, then pumps messages until the user
// quits. It blocks, and it must be called from the goroutine that owns the main
// thread, because that is where the window queue and the WebView2 live.
func Run(callbacks Callbacks) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// Without this the process is DPI-virtualised by Windows, which would scale
	// the window a second time on top of the measurements this package makes.
	becomeDPIAware()

	// WebView2 is COM; apartment threading is what its callbacks expect.
	_, _, _ = procCoInitializeEx.Call(0, 2) // COINIT_APARTMENTTHREADED

	instance, _, _ := procGetModuleHandleW.Call(0)
	app := &tray{cb: callbacks, icon: loadAppIcon(), text: shellTextFor(languageID())}
	win := newShellWindow(app)
	app.win = win
	if err := win.create(instance); err != nil {
		return err
	}

	thread, _, _ := procGetCurrentThreadID.Call()
	currentMu.Lock()
	current = app
	uiThreadID = thread
	currentMu.Unlock()

	// A missing notification area is worth saying out loud but not worth
	// refusing to start over: the window still works, and closing it then quits.
	if err := app.addIcon(); err != nil {
		callbacks.log("desktop.tray_icon", "error", err)
	}
	procSetTimer.Call(win.hwnd, timerRefresh, refreshIntervalMS, 0)
	if !callbacks.StartHidden {
		// A window the person just started should be the one they see, not
		// something that appears behind whatever was already open.
		win.show()
	}

	var message msg
	for {
		result, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
		if int32(result) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&message)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&message)))
	}

	app.removeIcon()
	currentMu.Lock()
	current = nil
	uiThreadID = 0
	currentMu.Unlock()
	return nil
}

// Stop ends the message loop, the programmatic form of the tray's quit item. A
// caller that decided to shut down (the server stopped itself, or a test is
// finished) uses this instead of waiting for a click.
func Stop() {
	currentMu.Lock()
	thread := uiThreadID
	currentMu.Unlock()
	if thread != 0 {
		procPostThreadMessageW.Call(thread, wmQuit, 0, 0)
	}
}

// FocusExisting brings the running program's window forward. It is what a second
// double-click means; it returns false when nothing is running.
func FocusExisting() bool { return focusExisting() }

// becomeDPIAware makes the process per-monitor DPI aware, so a measurement in
// this package stays the same physical size on every screen. It is best-effort:
// the first call is the modern one, the second exists on Windows before 1703.
func becomeDPIAware() {
	if err := user32.Load(); err != nil {
		return
	}
	if context := user32.NewProc("SetProcessDpiAwarenessContext"); context.Find() == nil {
		// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 is (HANDLE)-4.
		if result, _, _ := context.Call(^uintptr(3)); result != 0 {
			return
		}
	}
	if aware := user32.NewProc("SetProcessDPIAware"); aware.Find() == nil {
		aware.Call()
	}
}

func (t *tray) addIcon() error {
	data := t.iconData()
	data.uFlags = nifMessage | nifIcon | nifTip
	copy(data.szTip[:], syscall.StringToUTF16(truncate(t.tooltip(), maxTooltip)))
	added, _, callErr := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&data)))
	if added == 0 {
		return fmt.Errorf("the notification area did not accept the icon: %v", callErr)
	}
	t.hasIcon = true
	return nil
}

func (t *tray) removeIcon() {
	if !t.hasIcon {
		return
	}
	t.hasIcon = false
	data := t.iconData()
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&data)))
}

func (t *tray) iconData() notifyIconDataW {
	data := notifyIconDataW{
		hWnd:             t.hwnd(),
		uID:              trayIconID,
		uCallbackMessage: wmAppTray,
		hIcon:            t.icon,
	}
	// The size is what tells the shell which version of the structure it was
	// handed; letting it read past the fields this program fills would be worse.
	data.cbSize = uint32(unsafe.Sizeof(data))
	return data
}

func (t *tray) hwnd() uintptr {
	if t.win != nil {
		return t.win.hwnd
	}
	return 0
}

func (t *tray) status() Status {
	if t.cb.Status == nil {
		return Status{}
	}
	return t.cb.Status()
}

func (t *tray) tooltip() string {
	snapshot := t.status()
	tip := t.cb.title()
	if snapshot.Address != "" {
		tip += " · " + snapshot.Address
	}
	if snapshot.Pending > 0 {
		tip += " · " + fmt.Sprintf(t.text.Pending, snapshot.Pending)
	}
	if snapshot.Detail != "" && snapshot.Address == "" {
		tip += " · " + snapshot.Detail
	}
	return tip
}

// refresh keeps the tooltip and the "somebody is waiting" balloon current. It
// runs on the UI thread and only reads what the poller prepared.
func (t *tray) refresh() {
	snapshot := t.status()
	data := t.iconData()
	data.uFlags = nifTip
	copy(data.szTip[:], syscall.StringToUTF16(truncate(t.tooltip(), maxTooltip)))
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&data)))
	t.lastAddress = snapshot.Address

	// A device asking for access is the one event worth interrupting for: the
	// whole feature is a person deciding, and a request waits only ten minutes.
	if snapshot.Pending > 0 && !t.notified {
		t.notified = true
		t.balloon("Teldrive", fmt.Sprintf(t.text.Pending, snapshot.Pending))
	}
	if snapshot.Pending == 0 {
		t.notified = false
	}
}

func (t *tray) balloon(title, message string) {
	data := t.iconData()
	data.uFlags = nifInfo
	copy(data.szInfoTitle[:], syscall.StringToUTF16(title))
	copy(data.szInfo[:], syscall.StringToUTF16(message))
	data.dwInfoFlags = niifInfo
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&data)))
}

// menu is the right-click menu. It is rebuilt each time it is shown, which is
// cheaper than keeping it in sync with the state it displays.
func (t *tray) menu() {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	appendItem := func(flags, id uintptr, text string) {
		procAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(utf16Ptr(text))))
	}
	appendItem(mfString, idMenuShow, t.text.TrayOpen)
	appendItem(mfString, idMenuOpen, t.text.OpenInBrowser)
	appendItem(mfString, idMenuCopy, t.text.TrayCopy)
	appendItem(mfSeparator, 0, "")
	appendItem(mfString, idMenuQuit, t.text.TrayQuit)

	var cursor point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&cursor)))
	// Without the foreground hand-off the menu stays up after the click that
	// dismissed it; this is the documented sequence for a tray menu.
	procSetForegroundWindow.Call(t.hwnd())
	command, _, _ := procTrackPopupMenu.Call(menu, tpmReturnCmd|tpmRightAlign,
		uintptr(cursor.x), uintptr(cursor.y), 0, t.hwnd(), 0)
	procPostMessageW.Call(t.hwnd(), wmNull, 0, 0)
	if command != 0 {
		t.command(int(command))
	}
}

func (t *tray) command(id int) {
	switch id {
	case idMenuShow:
		t.showHome()
	case idMenuOpen:
		t.openLocal()
	case idMenuCopy:
		t.copyAddress()
	case idMenuQuit:
		t.quit()
	}
}

// showHome brings the window back after it was hidden to the tray, or after the
// program was started quietly at login.
func (t *tray) showHome() {
	if t.win != nil {
		t.win.show()
	}
}

// openLocal opens the drive itself in the browser, from the tray.
func (t *tray) openLocal() {
	if t.cb.Open == nil {
		return
	}
	address := t.status().Address
	if address == "" {
		address = t.lastAddress
	}
	if address == "" {
		return
	}
	if err := t.cb.Open(address); err != nil {
		t.cb.log("open url failed", "error", err)
	}
}

func (t *tray) copyAddress() {
	if t.cb.Copy == nil {
		return
	}
	address := t.status().Address
	if address == "" {
		address = t.lastAddress
	}
	if address == "" {
		return
	}
	if err := t.cb.Copy(address); err != nil {
		t.cb.log("copy address failed", "error", err)
	}
}

func (t *tray) quit() {
	if t.cb.Quit != nil {
		t.cb.Quit()
	}
	procPostQuitMessage.Call(0)
}

// Message shows a modal information box.
func Message(title, message string) {
	procMessageBoxW.Call(0,
		uintptr(unsafe.Pointer(utf16Ptr(message))),
		uintptr(unsafe.Pointer(utf16Ptr(title))),
		mbOK|mbIconInfo|mbSetForeground)
}

// Error shows a modal error box.
func Error(title, message string) {
	procMessageBoxW.Call(0,
		uintptr(unsafe.Pointer(utf16Ptr(message))),
		uintptr(unsafe.Pointer(utf16Ptr(title))),
		mbOK|mbIconError|mbSetForeground)
}

// Prompt asks for one line of text, masked when secret, and returns ok=false
// when the user cancels or closes the box. It runs its own modal message loop,
// so it must be called from the goroutine that owns the main thread and before
// the shell's own loop.
func Prompt(title, message string, secret bool) (string, bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	instance, _, _ := procGetModuleHandleW.Call(0)
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	class := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(promptProc),
		hInstance:     instance,
		hCursor:       cursor,
		hbrBackground: 16, // COLOR_BTNFACE + 1, the dialog grey
		lpszClassName: utf16Ptr(wndClassPrompt),
	}
	_, _ = call(procRegisterClassExW, uintptr(unsafe.Pointer(&class)))

	dialog, err := call(procCreateWindowExW,
		0x00000008, // WS_EX_TOPMOST: the prompt must not end up behind another window
		uintptr(unsafe.Pointer(utf16Ptr(wndClassPrompt))),
		uintptr(unsafe.Pointer(utf16Ptr(title))),
		wsOverlapped|wsCaption|wsSysMenu|wsVisible,
		0x80000000, 0x80000000, 460, 200,
		0, 0, instance, 0)
	if err != nil || dialog == 0 {
		return "", false
	}

	promptMu.Lock()
	promptValue, promptOK = "", false
	promptMu.Unlock()

	create := func(class, text string, style uint32, x, y, width, height int32, id uintptr) uintptr {
		handle, _ := call(procCreateWindowExW, 0,
			uintptr(unsafe.Pointer(utf16Ptr(class))),
			uintptr(unsafe.Pointer(utf16Ptr(text))),
			uintptr(wsChild|wsVisible|style),
			uintptr(x), uintptr(y), uintptr(width), uintptr(height),
			dialog, id, instance, 0)
		return handle
	}
	label := create(classNameStatic, message, ssLeft, 16, 14, 420, 40, 0)
	editStyle := uint32(esLeft | esAutoHScroll | wsBorder | wsTabStop)
	if secret {
		editStyle |= esPassword
	}
	edit := create(classNameEdit, "", editStyle, 16, 58, 420, 26, promptInputID)
	ok := create(classNameButton, "OK", bsPushButton|wsTabStop, 226, 100, 100, 30, promptOKID)
	cancel := create(classNameButton, "Cancel", bsPushButton|wsTabStop, 336, 100, 100, 30, promptCancelID)

	font, _, _ := procGetStockObject.Call(defaultGuiObj)
	for _, control := range []uintptr{label, edit, ok, cancel} {
		if control != 0 && font != 0 {
			procSendMessageW.Call(control, wmSetFont, font, 1)
		}
	}
	procSetForegroundWindow.Call(dialog)

	var event msg
	for {
		result, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&event)), 0, 0, 0)
		if int32(result) <= 0 {
			break
		}
		// IsDialogMessageW gives the box the tab order and the Enter key without
		// needing a dialog resource.
		handled, _, _ := procIsDialogMessageW.Call(dialog, uintptr(unsafe.Pointer(&event)))
		if handled != 0 {
			continue
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&event)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&event)))
	}

	promptMu.Lock()
	defer promptMu.Unlock()
	return promptValue, promptOK
}

func promptProc(hwnd, message, wParam, lParam uintptr) uintptr {
	switch message {
	case wmCommand:
		switch int(wParam & 0xffff) {
		case promptOKID:
			buffer := make([]uint16, 512)
			length, _, _ := procGetWindowTextW.Call(childHandle(hwnd, promptInputID),
				uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
			promptMu.Lock()
			promptValue = syscall.UTF16ToString(buffer[:length])
			promptOK = true
			promptMu.Unlock()
			procDestroyWindow.Call(hwnd)
		case promptCancelID:
			procDestroyWindow.Call(hwnd)
		}
		return 0
	case wmClose:
		procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	result, _, _ := procDefWindowProcW.Call(hwnd, message, wParam, lParam)
	return result
}

func childHandle(parent uintptr, id uintptr) uintptr {
	handle, _, _ := procGetDlgItem.Call(parent, id)
	return handle
}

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
	// The move is done by the system rather than by unsafe.Slice: the destination
	// is a uintptr the allocator handed back, and turning that into a Go pointer
	// is exactly the conversion vet exists to question.
	procRtlMoveMemory.Call(target, uintptr(unsafe.Pointer(&encoded[0])), size)
	procGlobalUnlock.Call(handle)
	if result, _, _ := procSetClipboardData.Call(cfUnicodeText, handle); result == 0 {
		return errors.New("the clipboard rejected the text")
	}
	return nil
}

// loadAppIcon turns the embedded icon file into an HICON. Windows wants the DIB
// out of the .ico container, so the directory at the front is walked here.
func loadAppIcon() uintptr {
	image, err := faviconBytes()
	if err != nil || len(image) < 22 {
		fallback, _, _ := procLoadIconW.Call(0, idiApplication)
		return fallback
	}
	index := bestIconIndex(image, 16)
	if index < 0 {
		fallback, _, _ := procLoadIconW.Call(0, idiApplication)
		return fallback
	}
	return iconFromImage(image, index)
}

// loadLargeIcon pulls the largest image out of the embedded icon file, for the
// taskbar and the window's title bar.
func loadLargeIcon() uintptr {
	image, err := faviconBytes()
	if err != nil || len(image) < 22 {
		return loadAppIcon()
	}
	index := bestIconIndex(image, 256)
	if index < 0 {
		return loadAppIcon()
	}
	return iconFromImage(image, index)
}

// bestIconIndex finds the smallest image that is at least minimum pixels wide (or
// the largest one when none is), because a 16-pixel source drawn at 32 is a blur.
func bestIconIndex(image []byte, minimum int) int {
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
		if width >= minimum && (bestSize == 0 || width < bestSize) {
			best, bestSize = index, width
		}
	}
	if best >= 0 {
		return best
	}
	for index := 0; index < count; index++ {
		offset := 6 + index*16
		if offset+16 > len(image) {
			break
		}
		width := int(image[offset])
		if width == 0 {
			width = 256
		}
		if width > bestSize {
			best, bestSize = index, width
		}
	}
	return best
}

func iconFromImage(image []byte, index int) uintptr {
	offset := 6 + index*16
	if offset+16 > len(image) {
		return 0
	}
	size := int(image[offset+8]) | int(image[offset+9])<<8 | int(image[offset+10])<<16 | int(image[offset+11])<<24
	start := int(image[offset+12]) | int(image[offset+13])<<8 | int(image[offset+14])<<16 | int(image[offset+15])<<24
	if start < 0 || size <= 0 || start+size > len(image) {
		return 0
	}
	handle, _, _ := procCreateIconFromRes.Call(
		uintptr(unsafe.Pointer(&image[start])), uintptr(size), 1, 0x00030000, 0, 0, 0)
	if handle == 0 {
		fallback, _, _ := procLoadIconW.Call(0, idiApplication)
		return fallback
	}
	return handle
}

func truncate(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit])
}
