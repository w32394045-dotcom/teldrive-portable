//go:build windows

package desktop

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

// The window is the drive's face on this machine: a small native window that says
// where the drive is, opens it in the browser, and offers the one thing a phone
// needs to get in - the address and a code to scan. It is not a control panel
// standing in for the interface; the interface is the web page, and the button
// that says so is the biggest thing here.
//
// Everything is drawn with GDI against user32/gdi32 directly. The layout is a
// fixed set of rectangles, it does not need widgets, and not depending on a
// toolkit is what keeps the binary static and free of cgo.

var (
	procRegisterClassExW       = user32.NewProc("RegisterClassExW")
	procCreateWindowExW        = user32.NewProc("CreateWindowExW")
	procDefWindowProcW         = user32.NewProc("DefWindowProcW")
	procDestroyWindow          = user32.NewProc("DestroyWindow")
	procGetMessageW            = user32.NewProc("GetMessageW")
	procTranslateMessage       = user32.NewProc("TranslateMessage")
	procDispatchMessageW       = user32.NewProc("DispatchMessageW")
	procPostQuitMessage        = user32.NewProc("PostQuitMessage")
	procPostMessageW           = user32.NewProc("PostMessageW")
	procPostThreadMessageW     = user32.NewProc("PostThreadMessageW")
	procSendMessageW           = user32.NewProc("SendMessageW")
	procSetWindowPos           = user32.NewProc("SetWindowPos")
	procGetWindowTextW         = user32.NewProc("GetWindowTextW")
	procSetTimer               = user32.NewProc("SetTimer")
	procKillTimer              = user32.NewProc("KillTimer")
	procSetForegroundWindow    = user32.NewProc("SetForegroundWindow")
	procLoadCursorW            = user32.NewProc("LoadCursorW")
	procLoadIconW              = user32.NewProc("LoadIconW")
	procCreateIconFromRes      = user32.NewProc("CreateIconFromResourceEx")
	procGetCursorPos           = user32.NewProc("GetCursorPos")
	procMessageBoxW            = user32.NewProc("MessageBoxW")
	procCreatePopupMenu        = user32.NewProc("CreatePopupMenu")
	procAppendMenuW            = user32.NewProc("AppendMenuW")
	procTrackPopupMenu         = user32.NewProc("TrackPopupMenu")
	procDestroyMenu            = user32.NewProc("DestroyMenu")
	procOpenClipboard          = user32.NewProc("OpenClipboard")
	procEmptyClipboard         = user32.NewProc("EmptyClipboard")
	procSetClipboardData       = user32.NewProc("SetClipboardData")
	procCloseClipboard         = user32.NewProc("CloseClipboard")
	procIsDialogMessageW       = user32.NewProc("IsDialogMessageW")
	procGetDlgItem             = user32.NewProc("GetDlgItem")
	procGetClientRect          = user32.NewProc("GetClientRect")
	procGetWindowRect          = user32.NewProc("GetWindowRect")
	procScreenToClient         = user32.NewProc("ScreenToClient")
	procShowWindow             = user32.NewProc("ShowWindow")
	procInvalidateRect         = user32.NewProc("InvalidateRect")
	procGetDpiForWindow        = user32.NewProc("GetDpiForWindow")
	procGetSystemMetrics       = user32.NewProc("GetSystemMetrics")
	procMonitorFromWindow      = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW        = user32.NewProc("GetMonitorInfoW")
	procTrackMouseEvent        = user32.NewProc("TrackMouseEvent")
	procFindWindowW            = user32.NewProc("FindWindowW")
	procBeginPaint             = user32.NewProc("BeginPaint")
	procEndPaint               = user32.NewProc("EndPaint")
	procDrawIconEx             = user32.NewProc("DrawIconEx")
	procDrawTextW              = user32.NewProc("DrawTextW")
	procFillRect               = user32.NewProc("FillRect")
	procGetDC                  = user32.NewProc("GetDC")
	procReleaseDC              = user32.NewProc("ReleaseDC")
	procCreateFontW            = gdi32.NewProc("CreateFontW")
	procCreateSolidBrush       = gdi32.NewProc("CreateSolidBrush")
	procCreatePen              = gdi32.NewProc("CreatePen")
	procSelectObject           = gdi32.NewProc("SelectObject")
	procDeleteObject           = gdi32.NewProc("DeleteObject")
	procRoundRect              = gdi32.NewProc("RoundRect")
	procEllipse                = gdi32.NewProc("Ellipse")
	procSetBkMode              = gdi32.NewProc("SetBkMode")
	procSetTextColor           = gdi32.NewProc("SetTextColor")
	procMoveToEx               = gdi32.NewProc("MoveToEx")
	procLineTo                 = gdi32.NewProc("LineTo")
	procBitBlt                 = gdi32.NewProc("BitBlt")
	procCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procDeleteDC               = gdi32.NewProc("DeleteDC")
	procGetStockObject         = gdi32.NewProc("GetStockObject")
	procDwmSetWindowAttribute  = dwmapi.NewProc("DwmSetWindowAttribute")
	procShellNotifyIconW       = shell32.NewProc("Shell_NotifyIconW")
	procUserDefaultUILanguage  = kernel32.NewProc("GetUserDefaultUILanguage")
	procGetModuleHandleW       = kernel32.NewProc("GetModuleHandleW")
	procGlobalAlloc            = kernel32.NewProc("GlobalAlloc")
	procGlobalLock             = kernel32.NewProc("GlobalLock")
	procGlobalUnlock           = kernel32.NewProc("GlobalUnlock")
	procRtlMoveMemory          = kernel32.NewProc("RtlMoveMemory")
	procCoInitializeEx         = ole32.NewProc("CoInitializeEx")
	procGetCurrentThreadID     = kernel32.NewProc("GetCurrentThreadId")
)

var dwmapi = syscall.NewLazyDLL("dwmapi.dll")

const (
	// The class name is what a second double-click looks for, so it is part of
	// the program's interface to itself and must stay stable.
	wndClassShell = "TeldrivePortableHome"

	wsPopup       = 0x80000000
	wsExAppWindow = 0x00040000
	csDropShadow  = 0x00020000
	csRedraw      = 0x00000001
	csVREDRAW     = 0x00000002

	// ShowWindow commands.
	swHide     = 0
	swShow     = 5
	swMinimize = 6

	// Messages the shell handles itself.
	wmPaint       = 0x000F
	wmKeyDown     = 0x0100
	wmEraseBkgnd  = 0x0014
	wmNcCalcSize  = 0x0083
	wmNcHitTest   = 0x0084
	wmActivate    = 0x0006
	wmMouseMove   = 0x0200
	wmMouseLeave  = 0x02A3
	wmDpiChanged  = 0x02E0
	wmPrint       = 0x0317
	wmPrintClient = 0x0318
	wmAppShowHome = wmApp + 5

	// WM_NCHITTEST results.
	htClient   = 1
	htCaption  = 2
	waInactive = 0

	vkEscape = 0x1B

	monitorDefaultToNearest = 2

	// DWM attributes.
	dwmwaUseImmersiveDarkMode   = 20
	dwmwaWindowCornerPreference = 33
	dwmwaBorderColor            = 34
	dwmwpRound                  = 2

	// Text drawing.
	transparentBk = 1
	dtLeft        = 0x00000000
	dtRight       = 0x00000002
	dtCenter      = 0x00000001
	dtVCenter     = 0x00000004
	dtSingleLine  = 0x00000020
	dtEndEllipsis = 0x00008000
	dtNoPrefix    = 0x00000800
	dtWordBreak   = 0x00000010
	dtCalcRect    = 0x00000400

	// Stock objects.
	nullPenObject = 8

	cleartypeQuality = 5
	defaultCharset   = 1
	fontFace         = "Microsoft YaHei UI"
	fwNormal         = 400
	fwSemibold       = 600
	diNormal         = 3
	srcCopy          = 0x00CC0020

	tmeLeave = 0x0002

	// The window's measurements, in logical pixels at 96 DPI.
	windowWidth  = 640
	windowHeight = 470
	barHeight    = 46
	pagePadding  = 26

	// Timers. timerRefresh is declared with the tray, which owns it.
	timerCopied      = 2
	copiedIntervalMS = 1400

	// Control identifiers, used for both drawing and hit testing so a control can
	// never be drawn in one place and clicked in another.
	btnNone = iota
	btnOpen
	btnCopy
	btnMinimize
	btnClose
	btnPending
	btnQuit
	btnSettings
)

// Palette: the drive's dark surface and its warm accent, so the shell looks like
// the program it belongs to rather than like a dialog that came with Windows.
var (
	colourWindow    = rgb(11, 10, 9)
	colourBarBorder = rgb(28, 26, 24)
	colourCard      = rgb(18, 17, 16)
	colourCardEdge  = rgb(34, 31, 29)
	colourText      = rgb(233, 228, 221)
	colourMuted     = rgb(147, 139, 130)
	colourFaint     = rgb(109, 102, 95)
	colourAccent    = rgb(248, 199, 144)
	colourAccentInk = rgb(33, 26, 19)
	colourAccentHot = rgb(255, 215, 168)
	colourAccentOff = rgb(74, 62, 48)
	colourHover     = rgb(29, 27, 25)
	colourPressed   = rgb(38, 35, 32)
	colourCloseHot  = rgb(196, 43, 28)
	colourWhite     = rgb(255, 255, 255)
	colourSuccess   = rgb(143, 191, 127)
	colourWarning   = rgb(232, 180, 95)
	colourDanger    = rgb(224, 106, 90)
	colourQR        = rgb(245, 241, 236)
	colourQRInk     = rgb(20, 16, 13)
	colourDivider   = rgb(30, 28, 26)
)

func rgb(r, g, b uint32) uintptr { return uintptr(r | g<<8 | b<<16) }

// mix blends two colours as if the top were laid over the base. GDI has no alpha,
// so the shell computes the blended value once instead of asking for one.
func mix(base, top uintptr, amount float64) uintptr {
	if amount <= 0 {
		return base
	}
	if amount >= 1 {
		return top
	}
	channel := func(shift uint) uintptr {
		b := float64((base >> shift) & 0xff)
		t := float64((top >> shift) & 0xff)
		return uintptr(b*(1-amount) + t*amount + 0.5)
	}
	return channel(0) | channel(8)<<8 | channel(16)<<16
}

type boxT struct{ left, top, right, bottom int32 }

func (b boxT) width() int32  { return b.right - b.left }
func (b boxT) height() int32 { return b.bottom - b.top }
func (b boxT) contains(x, y int32) bool {
	return x >= b.left && x < b.right && y >= b.top && y < b.bottom
}
func (b boxT) inset(dx, dy int32) boxT {
	return boxT{b.left + dx, b.top + dy, b.right - dx, b.bottom - dy}
}

type point struct{ x, y int32 }

type paintStruct struct {
	hdc         uintptr
	fErase      int32
	rcPaint     boxT
	fRestore    int32
	fIncUpdate  int32
	rgbReserved [32]byte
}

type trackMouseEventT struct {
	cbSize      uint32
	dwFlags     uint32
	hwndTrack   uintptr
	dwHoverTime uint32
}

type monitorInfoT struct {
	cbSize    uint32
	rcMonitor boxT
	rcWork    boxT
	dwFlags   uint32
}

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

type shellFonts struct {
	hero   uintptr
	title  uintptr
	body   uintptr
	small  uintptr
	tiny   uintptr
	button uintptr
}

// shellWindow is the one window the program owns. Every method runs on the UI
// thread, which is also the thread that owns the tray icon and the timers.
type shellWindow struct {
	t    *tray
	hwnd uintptr

	icon   uintptr
	iconHi uintptr
	fonts  shellFonts

	dpi   int32
	scale float64

	width  int32
	height int32

	dark   bool
	active bool

	hover    int
	tracking bool
	copied   bool

	status Status

	// qr is the code for the network address, regenerated only when that address
	// changes: encoding a QR on every timer tick would be pure waste.
	qrFor  string
	qrSize int32
	qr     [][]bool

	// pillWidth is the widest the status pill can get, measured once per font.
	pillWidth int32
	// pendingWidth is the width of the "devices waiting" pill, measured when the
	// count changes rather than on every mouse move.
	pendingWidth int32
}

func newShellWindow(t *tray) *shellWindow {
	return &shellWindow{t: t, dpi: 96, scale: 1, dark: true, active: true}
}

// scaled converts a 96-DPI measurement to the window's own pixels.
func (w *shellWindow) scaled(value int32) int32 {
	scaled := int32(float64(value)*w.scale + 0.5)
	if scaled < 1 {
		return 1
	}
	return scaled
}

func (w *shellWindow) create(instance uintptr) error {
	w.icon = loadAppIcon()
	w.iconHi = loadLargeIcon()
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	background, _, _ := procCreateSolidBrush.Call(colourWindow)
	class := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		style:         csDropShadow | csRedraw | csVREDRAW,
		lpfnWndProc:   syscall.NewCallback(windowProc),
		hInstance:     instance,
		hIcon:         w.iconHi,
		hCursor:       cursor,
		hbrBackground: background,
		lpszClassName: utf16Ptr(wndClassShell),
	}
	if _, err := call(procRegisterClassExW, uintptr(unsafe.Pointer(&class))); err != nil {
		return fmt.Errorf("register the window: %w", err)
	}
	hwnd, err := call(procCreateWindowExW,
		wsExAppWindow,
		uintptr(unsafe.Pointer(utf16Ptr(wndClassShell))),
		uintptr(unsafe.Pointer(utf16Ptr(w.t.cb.title()))),
		wsPopup,
		0x80000000, 0x80000000, // CW_USEDEFAULT
		uintptr(windowWidth), uintptr(windowHeight),
		0, 0, instance, 0)
	if err != nil || hwnd == 0 {
		return fmt.Errorf("create the window: %v", err)
	}
	w.hwnd = hwnd
	w.updateDPI(hwnd)
	w.width = w.scaled(windowWidth)
	w.height = w.scaled(windowHeight)
	w.createFonts()
	w.applyChrome()
	if x, y, ok := centreOnMonitor(hwnd, w.width, w.height); ok {
		procSetWindowPos.Call(hwnd, 0, uintptr(x), uintptr(y), uintptr(w.width), uintptr(w.height), swpNoZOrder)
	} else {
		procSetWindowPos.Call(hwnd, 0, 0, 0, uintptr(w.width), uintptr(w.height), swpNoZOrder|swpNoMove)
	}
	return nil
}

func (w *shellWindow) updateDPI(hwnd uintptr) {
	dpi, _, _ := procGetDpiForWindow.Call(hwnd)
	if dpi == 0 {
		dpi = 96
	}
	w.dpi = int32(dpi)
	w.scale = float64(dpi) / 96.0
	if w.scale < 1 {
		w.scale = 1
	}
}

func (w *shellWindow) createFonts() {
	size := func(pixels int32, weight uintptr) uintptr {
		handle, _, _ := procCreateFontW.Call(
			uintptr(-w.scaled(pixels)), 0, 0, 0, weight,
			0, 0, 0, // italic, underline, strike
			defaultCharset, 0, 0, cleartypeQuality, 0,
			uintptr(unsafe.Pointer(utf16Ptr(fontFace))),
		)
		return handle
	}
	w.fonts = shellFonts{
		hero:   size(24, fwSemibold),
		title:  size(13, fwSemibold),
		body:   size(15, fwNormal),
		small:  size(12, fwNormal),
		tiny:   size(11, fwNormal),
		button: size(13, fwSemibold),
	}
	// The status pill is sized for its longest word so the layout does not move
	// when the drive switches between starting and running.
	widest := w.measureText(w.fonts.tiny, w.t.text.Running)
	for _, label := range []string{w.t.text.Starting, w.t.text.Stopped} {
		if width := w.measureText(w.fonts.tiny, label); width > widest {
			widest = width
		}
	}
	w.pillWidth = widest + w.scaled(12+7+8+12) // padding, dot, gap, padding
}

// applyChrome asks the compositor for the modern window treatments: rounded
// corners, a dark frame and a border in the shell's own colour. All three are
// best-effort - Windows 10 ignores some of them, and a system without dwmapi
// ignores all of them.
func (w *shellWindow) applyChrome() {
	if err := dwmapi.Load(); err != nil || w.hwnd == 0 {
		return
	}
	dark := int32(1)
	procDwmSetWindowAttribute.Call(w.hwnd, dwmwaUseImmersiveDarkMode,
		uintptr(unsafe.Pointer(&dark)), 4)
	round := int32(dwmwpRound)
	procDwmSetWindowAttribute.Call(w.hwnd, dwmwaWindowCornerPreference,
		uintptr(unsafe.Pointer(&round)), 4)
	border := uint32(colourCardEdge)
	procDwmSetWindowAttribute.Call(w.hwnd, dwmwaBorderColor,
		uintptr(unsafe.Pointer(&border)), 4)
}

func (w *shellWindow) invalidate() {
	if w.hwnd != 0 {
		procInvalidateRect.Call(w.hwnd, 0, 0)
	}
}

func (w *shellWindow) show() {
	if w.hwnd == 0 {
		return
	}
	procShowWindow.Call(w.hwnd, swShow)
	procSetForegroundWindow.Call(w.hwnd)
	w.tick()
	w.invalidate()
}

func (w *shellWindow) hide() {
	if w.hwnd != 0 {
		procShowWindow.Call(w.hwnd, swHide)
	}
}

func (w *shellWindow) minimize() {
	if w.hwnd != 0 {
		procShowWindow.Call(w.hwnd, swMinimize)
	}
}

// tick keeps the window in step with the drive. It runs on the UI thread from the
// refresh timer, so it only reads what the poller prepared.
func (w *shellWindow) tick() {
	if w.t.cb.Status == nil {
		return
	}
	next := w.t.cb.Status()
	if next != w.status {
		pendingChanged := next.Pending != w.status.Pending
		w.status = next
		w.ensureQR()
		if pendingChanged {
			w.measurePending()
		}
		w.invalidate()
	}
}

// measurePending sizes the "devices waiting" pill for the current count.
func (w *shellWindow) measurePending() {
	if w.status.Pending <= 0 {
		w.pendingWidth = 0
		return
	}
	message := fmt.Sprintf(w.t.text.Pending, w.status.Pending)
	action := " 路 " + w.t.text.PendingAction
	w.pendingWidth = w.measureText(w.fonts.small, message) +
		w.measureText(w.fonts.small, action) + w.scaled(24)
}

// onCopiedTimer ends the "copied" confirmation.
func (w *shellWindow) onCopiedTimer() {
	procKillTimer.Call(w.hwnd, timerCopied)
	if w.copied {
		w.copied = false
		w.invalidate()
	}
}

// openLocal opens the drive itself in the browser: the window is the shell, the
// web page is the interface.
func (w *shellWindow) openLocal() {
	w.openURL(w.status.Address)
}

func (w *shellWindow) openURL(url string) {
	if url == "" || w.t.cb.Open == nil {
		return
	}
	if err := w.t.cb.Open(url); err != nil {
		w.t.cb.log("open url failed", "url", url, "error", err)
	}
}

func (w *shellWindow) copyLocal() {
	if w.status.Address == "" || w.t.cb.Copy == nil {
		return
	}
	if err := w.t.cb.Copy(w.status.Address); err != nil {
		w.t.cb.log("copy address failed", "error", err)
		return
	}
	w.copied = true
	procSetTimer.Call(w.hwnd, timerCopied, copiedIntervalMS, 0)
	w.invalidate()
}

// windowProc is the message procedure of the shell window. The tray icon sends
// its clicks here too: one window, one loop, no second place for state to live.
func windowProc(hwnd, message, wParam, lParam uintptr) uintptr {
	currentMu.Lock()
	app := current
	currentMu.Unlock()
	if app == nil || app.win == nil || app.win.hwnd != hwnd {
		result, _, _ := procDefWindowProcW.Call(hwnd, message, wParam, lParam)
		return result
	}
	win := app.win

	switch message {
	case wmNcCalcSize:
		// The whole window is client area: the title bar is drawn by the window.
		if wParam != 0 {
			return 0
		}
	case wmNcHitTest:
		x := int32(int16(lParam & 0xffff))
		y := int32(int16((lParam >> 16) & 0xffff))
		at := point{x, y}
		procScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&at)))
		if win.hitCaption(at.x, at.y) {
			return htCaption
		}
		return htClient
	case wmActivate:
		active := uint16(wParam&0xffff) != waInactive
		if win.active != active {
			win.active = active
			win.invalidate()
		}
		return 0
	case wmPaint:
		win.paint(hwnd)
		return 0
	case wmPrint, wmPrintClient:
		// Screenshot tools and the shell's thumbnail preview ask the window to
		// draw itself into a DC. The window draws every pixel itself, so this is
		// the same drawing code, into somebody else's device context.
		win.draw(wParam)
		return 0
	case wmEraseBkgnd:
		return 1
	case wmMouseMove:
		win.onMouseMove(int32(int16(lParam&0xffff)), int32(int16((lParam>>16)&0xffff)))
		return 0
	case wmMouseLeave:
		win.onMouseLeave()
		return 0
	case wmLButtonUp:
		win.onClick(int32(int16(lParam&0xffff)), int32(int16((lParam>>16)&0xffff)))
		return 0
	case wmKeyDown:
		if wParam == vkEscape && app.hasIcon {
			win.hide()
			return 0
		}
	case wmTimer:
		if wParam == timerCopied {
			win.onCopiedTimer()
			return 0
		}
		app.refresh()
		win.tick()
		return 0
	case wmDpiChanged:
		win.onDpiChanged(hwnd)
		return 0
	case wmAppShowHome:
		win.show()
		return 0
	case wmAppTray:
		switch uint32(lParam) {
		case wmLButtonUp, wmLButtonDbl:
			// A click on the icon brings the window forward: that is what people
			// expect from a program that lives in the tray.
			win.show()
		case wmRButtonUp:
			app.menu()
		}
		return 0
	case wmClose:
		if app.hasIcon {
			// Closing the window hides it. The drive keeps serving: it is a
			// service with a window, not a program that stops when the window
			// does. Quitting is what the tray menu's item says.
			win.hide()
			return 0
		}
		app.quit()
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	result, _, _ := procDefWindowProcW.Call(hwnd, message, wParam, lParam)
	return result
}

func (w *shellWindow) onDpiChanged(hwnd uintptr) {
	w.updateDPI(hwnd)
	w.createFonts()
	w.width = w.scaled(windowWidth)
	w.height = w.scaled(windowHeight)
	w.applyChrome()
	// Keep the window where it is and give it the size the new DPI asks for. The
	// suggested rectangle Windows passes is deliberately not followed: this window
	// has a fixed layout, and only its scale changes when it changes monitors.
	var current boxT
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&current)))
	procSetWindowPos.Call(hwnd, 0, uintptr(current.left), uintptr(current.top),
		uintptr(w.width), uintptr(w.height), swpNoZOrder)
	w.invalidate()
}

// hitCaption reports whether a point belongs to the title bar and should drag the
// window. The bar's buttons stay clickable.
func (w *shellWindow) hitCaption(x, y int32) bool {
	bar := boxT{0, 0, w.width, w.scaled(barHeight)}
	if !bar.contains(x, y) {
		return false
	}
	switch w.buttonAt(x, y) {
	case btnMinimize, btnClose:
		return false
	}
	return true
}

// buttonAt finds the control under a point. Every control is listed here and only
// here, so hit testing and drawing cannot drift apart.
func (w *shellWindow) buttonAt(x, y int32) int {
	l := w.layout()
	switch {
	case l.close.contains(x, y):
		return btnClose
	case l.minimize.contains(x, y):
		return btnMinimize
	case l.open.contains(x, y) && w.canOpen():
		return btnOpen
	case l.copy.contains(x, y) && w.canOpen():
		return btnCopy
	case l.quit.contains(x, y):
		return btnQuit
	case l.pending.contains(x, y) && w.status.Pending > 0:
		return btnPending
	case l.remoteAct.width() > 0 && l.remoteAct.contains(x, y) && w.canOpen():
		return btnSettings
	}
	return btnNone
}

func (w *shellWindow) canOpen() bool {
	return w.status.Ready && w.status.Address != ""
}

func (w *shellWindow) onMouseMove(x, y int32) {
	if !w.tracking && w.hwnd != 0 {
		event := trackMouseEventT{
			cbSize:    uint32(unsafe.Sizeof(trackMouseEventT{})),
			dwFlags:   tmeLeave,
			hwndTrack: w.hwnd,
		}
		procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&event)))
		w.tracking = true
	}
	if next := w.buttonAt(x, y); next != w.hover {
		w.hover = next
		w.invalidate()
	}
}

func (w *shellWindow) onMouseLeave() {
	w.tracking = false
	if w.hover != btnNone {
		w.hover = btnNone
		w.invalidate()
	}
}

func (w *shellWindow) onClick(x, y int32) {
	switch w.buttonAt(x, y) {
	case btnOpen:
		w.openLocal()
	case btnCopy:
		w.copyLocal()
	case btnMinimize:
		w.minimize()
	case btnClose:
		if w.t.hasIcon {
			w.hide()
			return
		}
		w.t.quit()
	case btnPending:
		// The approval list belongs to the interface, so it opens there.
		w.openURL(strings.TrimSuffix(w.status.Address, "/") + "/settings/lan")
	case btnSettings:
		w.openURL(strings.TrimSuffix(w.status.Address, "/") + "/settings/lan")
	case btnQuit:
		w.t.quit()
	}
}

// centreOnMonitor puts a window in the middle of the monitor it will appear on,
// in that monitor's own pixels.
func centreOnMonitor(hwnd uintptr, width, height int32) (int32, int32, bool) {
	monitor, _, _ := procMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
	if monitor == 0 {
		return 0, 0, false
	}
	area := monitorInfoT{cbSize: uint32(unsafe.Sizeof(monitorInfoT{}))}
	if ok, _, _ := procGetMonitorInfoW.Call(monitor, uintptr(unsafe.Pointer(&area))); ok == 0 {
		return 0, 0, false
	}
	x := area.rcWork.left + (area.rcWork.width()-width)/2
	y := area.rcWork.top + (area.rcWork.height()-height)/2
	if y < area.rcWork.top {
		y = area.rcWork.top
	}
	return x, y, true
}

// focusExisting brings the running program's window forward, so a second
// double-click shows that window instead of starting a second program. It
// returns false when nothing is running.
func focusExisting() bool {
	hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(utf16Ptr(wndClassShell))), 0)
	if hwnd == 0 {
		return false
	}
	procPostMessageW.Call(hwnd, wmAppShowHome, 0, 0)
	return true
}

// languageID is the language the shell's own words are written in: the system's,
// because the window has to speak before the drive answers.
func languageID() uint32 {
	id, _, _ := procUserDefaultUILanguage.Call()
	return uint32(id)
}
