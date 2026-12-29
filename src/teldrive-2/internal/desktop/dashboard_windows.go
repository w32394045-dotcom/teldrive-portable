//go:build windows

package desktop

import (
	"fmt"
	"strings"
	"unsafe"
)

// The dashboard is everything inside the window: the title bar, the card that
// opens the drive, and the card that lets a phone in. The layout is computed once
// per paint and reused by hit testing, so a control cannot be drawn in one place
// and clicked in another.

type shellLayout struct {
	bar       boxT
	minimize  boxT
	close     boxT
	heroIcon  boxT
	heroTitle boxT
	heroText  boxT
	pill      boxT
	address   boxT
	addrLabel boxT
	addrText  boxT
	open      boxT
	copy      boxT
	remote    boxT
	remLabel  boxT
	remAddr   boxT
	remHint   boxT
	remoteAct boxT
	pending   boxT
	qr        boxT
	footer    boxT
	quit      boxT
}

func (w *shellWindow) layout() shellLayout {
	pad := w.scaled(pagePadding)
	barH := w.scaled(barHeight)
	bar := boxT{0, 0, w.width, barH}

	control := w.scaled(46)
	closeBox := boxT{w.width - control, 0, w.width, barH}
	minBox := boxT{closeBox.left - control, 0, closeBox.left, barH}

	contentTop := barH + w.scaled(22)
	iconSize := w.scaled(54)
	heroIcon := boxT{pad, contentTop, pad + iconSize, contentTop + iconSize}

	// Status pill: right-aligned on the hero line.
	pillH := w.scaled(26)
	pill := boxT{w.width - pad - w.pillWidth, contentTop + w.scaled(8), w.width - pad, contentTop + w.scaled(8) + pillH}

	heroTitle := boxT{heroIcon.right + w.scaled(16), contentTop - w.scaled(6), pill.left - w.scaled(12), contentTop + w.scaled(27)}
	heroText := boxT{heroTitle.left, contentTop + w.scaled(29), pill.left - w.scaled(12), contentTop + w.scaled(49)}

	cardTop := contentTop + iconSize + w.scaled(26)
	cardH := w.scaled(88)
	address := boxT{pad, cardTop, w.width - pad, cardTop + cardH}

	buttonH := w.scaled(34)
	buttonY := address.top + (cardH-buttonH)/2
	openW := w.scaled(132)
	copyW := w.scaled(88)
	openBox := boxT{address.right - w.scaled(20) - openW, buttonY, address.right - w.scaled(20), buttonY + buttonH}
	copyBox := boxT{openBox.left - w.scaled(10) - copyW, buttonY, openBox.left - w.scaled(10), buttonY + buttonH}

	addrLabel := boxT{address.left + w.scaled(20), address.top + w.scaled(14), copyBox.left - w.scaled(16), address.top + w.scaled(30)}
	addrText := boxT{address.left + w.scaled(20), address.top + w.scaled(34), copyBox.left - w.scaled(16), address.top + w.scaled(62)}

	remoteTop := address.bottom + w.scaled(16)
	remoteH := w.scaled(150)
	remote := boxT{pad, remoteTop, w.width - pad, remoteTop + remoteH}

	qrSize := w.scaled(108)
	qrBox := boxT{remote.right - w.scaled(20) - qrSize, remote.top + w.scaled(21), remote.right - w.scaled(20), remote.top + w.scaled(21) + qrSize}

	remLabel := boxT{remote.left + w.scaled(20), remote.top + w.scaled(18), qrBox.left - w.scaled(20), remote.top + w.scaled(34)}
	remAddr := boxT{remote.left + w.scaled(20), remote.top + w.scaled(36), qrBox.left - w.scaled(20), remote.top + w.scaled(60)}
	remHint := boxT{remote.left + w.scaled(20), remote.top + w.scaled(64), qrBox.left - w.scaled(20), remote.top + w.scaled(104)}
	pendingBox := boxT{remote.left + w.scaled(20), remote.bottom - w.scaled(16) - w.scaled(28), 0, remote.bottom - w.scaled(16)}
	pendingBox.right = pendingBox.left + w.pendingWidth

	// When the network is off, the right side of the card is a way to turn it on
	// rather than empty space.
	var remoteAct boxT
	if w.status.NetworkAddress == "" {
		width := w.scaled(112)
		height := w.scaled(34)
		top := remote.top + (remoteH-height)/2
		remoteAct = boxT{remote.right - w.scaled(20) - width, top, remote.right - w.scaled(20), top + height}
	}

	footerTop := w.height - w.scaled(50)
	quitH := w.scaled(28)
	quitW := w.scaled(64)
	quitBox := boxT{w.width - pad - quitW, footerTop, w.width - pad, footerTop + quitH}
	footer := boxT{pad, footerTop + w.scaled(4), quitBox.left - w.scaled(16), footerTop + w.scaled(24)}

	return shellLayout{
		bar: bar, minimize: minBox, close: closeBox,
		heroIcon: heroIcon, heroTitle: heroTitle, heroText: heroText, pill: pill,
		address: address, addrLabel: addrLabel, addrText: addrText, open: openBox, copy: copyBox,
		remote: remote, remLabel: remLabel, remAddr: remAddr, remHint: remHint,
		remoteAct: remoteAct, pending: pendingBox, qr: qrBox,
		footer: footer, quit: quitBox,
	}
}

// ------------------------------------------------------------------ painting --

func (w *shellWindow) paint(hwnd uintptr) {
	var ps paintStruct
	dc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	if dc == 0 {
		return
	}
	if w.width > 0 && w.height > 0 {
		// The window paints into a memory bitmap and copies it in one go: text
		// and rounded cards drawn straight to the screen flicker on resize and
		// on the first paint after a theme change.
		mem, _, _ := procCreateCompatibleDC.Call(dc)
		bitmap, _, _ := procCreateCompatibleBitmap.Call(dc, uintptr(w.width), uintptr(w.height))
		previous, _, _ := procSelectObject.Call(mem, bitmap)
		w.draw(mem)
		procBitBlt.Call(dc, 0, 0, uintptr(w.width), uintptr(w.height), mem, 0, 0, srcCopy)
		procSelectObject.Call(mem, previous)
		procDeleteObject.Call(bitmap)
		procDeleteDC.Call(mem)
	}
	procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
}

func (w *shellWindow) draw(dc uintptr) {
	l := w.layout()
	w.fill(dc, boxT{0, 0, w.width, w.height}, colourWindow)
	w.drawBar(dc, l)
	w.drawHero(dc, l)
	w.drawAddressCard(dc, l)
	w.drawRemoteCard(dc, l)
	w.drawFooter(dc, l)
}

func (w *shellWindow) drawBar(dc uintptr, l shellLayout) {
	w.fill(dc, boxT{0, l.bar.bottom - 1, l.bar.right, l.bar.bottom}, colourBarBorder)
	iconSize := w.scaled(17)
	iconLeft := w.scaled(20)
	procDrawIconEx.Call(dc, uintptr(iconLeft), uintptr((l.bar.height()-iconSize)/2),
		w.icon, uintptr(iconSize), uintptr(iconSize), 0, 0, diNormal)
	titleColour := colourText
	if !w.active {
		titleColour = colourMuted
	}
	w.text(dc, w.t.cb.title(),
		boxT{iconLeft + iconSize + w.scaled(10), l.bar.top, l.minimize.left - w.scaled(12), l.bar.bottom},
		w.fonts.title, titleColour, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis|dtNoPrefix)

	w.captionButton(dc, l.minimize, btnMinimize)
	w.captionButton(dc, l.close, btnClose)
}

func (w *shellWindow) drawHero(dc uintptr, l shellLayout) {
	procDrawIconEx.Call(dc, uintptr(l.heroIcon.left), uintptr(l.heroIcon.top),
		w.iconHi, uintptr(l.heroIcon.width()), uintptr(l.heroIcon.height()), 0, 0, diNormal)
	titleColour := colourText
	if !w.active {
		titleColour = colourMuted
	}
	w.text(dc, "Teldrive", l.heroTitle, w.fonts.hero, titleColour,
		dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis|dtNoPrefix)
	w.text(dc, w.status.Detail, l.heroText, w.fonts.small, colourMuted,
		dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis|dtNoPrefix)
	w.statusPill(dc, l.pill)
}

// statusPill is the one-glance answer to "is it running".
func (w *shellWindow) statusPill(dc uintptr, box boxT) {
	colour := colourWarning
	label := w.t.text.Starting
	switch {
	case w.status.Ready && w.status.Address != "":
		colour = colourSuccess
		label = w.t.text.Running
	case strings.HasPrefix(w.status.Detail, "服务已停止"):
		colour = colourDanger
		label = w.t.text.Stopped
	}
	w.fillRound(dc, box, box.height()/2, mix(colourWindow, colour, 0.14), mix(colourWindow, colour, 0.22))
	dot := w.scaled(7)
	centreY := (box.top + box.bottom) / 2
	dotLeft := box.left + w.scaled(12)
	w.ellipse(dc, boxT{dotLeft, centreY - dot/2, dotLeft + dot, centreY + dot/2}, colour)
	w.text(dc, label,
		boxT{dotLeft + dot + w.scaled(8), box.top, box.right - w.scaled(12), box.bottom},
		w.fonts.tiny, colour, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix)
}

func (w *shellWindow) drawAddressCard(dc uintptr, l shellLayout) {
	w.card(dc, l.address)
	w.text(dc, w.t.text.LocalAddress, l.addrLabel, w.fonts.tiny, colourMuted,
		dtLeft|dtVCenter|dtSingleLine|dtNoPrefix)
	address := w.status.Address
	colour := colourAccent
	if address == "" {
		address = "…"
		colour = colourFaint
	}
	if !w.active {
		colour = mix(colour, colourWindow, 0.15)
	}
	w.text(dc, address, l.addrText, w.fonts.body, colour,
		dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis|dtNoPrefix)

	w.primaryButton(dc, l.open, w.t.text.OpenDrive, w.canOpen())
	label := w.t.text.CopyAddress
	if w.copied {
		label = w.t.text.Copied
	}
	w.ghostButton(dc, l.copy, label, w.canOpen(), w.copied, w.hover == btnCopy)
}

func (w *shellWindow) drawRemoteCard(dc uintptr, l shellLayout) {
	w.card(dc, l.remote)
	w.text(dc, w.t.text.RemoteAccess, l.remLabel, w.fonts.tiny, colourMuted,
		dtLeft|dtVCenter|dtSingleLine|dtNoPrefix)

	network := w.status.NetworkAddress
	pending := w.status.Pending
	if network == "" {
		w.text(dc, w.t.text.RemoteOff, l.remAddr, w.fonts.body, colourMuted,
			dtLeft|dtVCenter|dtSingleLine|dtNoPrefix)
		w.text(dc, w.t.text.RemoteOffHint, l.remHint, w.fonts.tiny, colourFaint,
			dtLeft|dtWordBreak|dtNoPrefix)
		w.ghostButton(dc, l.remoteAct, w.t.text.Settings, w.canOpen(), false, w.hover == btnSettings)
		return
	}
	w.text(dc, network, l.remAddr, w.fonts.body, colourText,
		dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis|dtNoPrefix)
	w.text(dc, w.t.text.RemoteHint, l.remHint, w.fonts.tiny, colourMuted,
		dtLeft|dtWordBreak|dtNoPrefix)
	w.qrCode(dc, l.qr)

	if pending > 0 {
		// The one line that should be acted on wins over the hint above it.
		message := fmt.Sprintf(w.t.text.Pending, pending)
		action := " · " + w.t.text.PendingAction
		amount := 0.10
		if w.hover == btnPending {
			amount = 0.18
		}
		w.fillRound(dc, l.pending, w.scaled(8), mix(colourCard, colourWarning, amount),
			mix(colourCard, colourWarning, amount+0.10))
		w.text(dc, message,
			boxT{l.pending.left + w.scaled(12), l.pending.top, l.pending.right, l.pending.bottom},
			w.fonts.small, colourWarning, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix)
		messageWidth := w.measureText(w.fonts.small, message)
		w.text(dc, action,
			boxT{l.pending.left + w.scaled(12) + messageWidth, l.pending.top, l.pending.right, l.pending.bottom},
			w.fonts.small, mix(colourWarning, colourWindow, 0.35), dtLeft|dtVCenter|dtSingleLine|dtNoPrefix)
	}
}

func (w *shellWindow) drawFooter(dc uintptr, l shellLayout) {
	w.text(dc, w.t.text.FooterHint, l.footer, w.fonts.tiny, colourFaint,
		dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis|dtNoPrefix)
	colour := colourMuted
	if w.hover == btnQuit {
		w.fillRound(dc, l.quit, w.scaled(7), colourHover, colourHover)
		colour = colourText
	}
	w.text(dc, w.t.text.Quit, l.quit, w.fonts.small, colour, dtCenter|dtVCenter|dtSingleLine|dtNoPrefix)
}

// card is the rounded surface every block sits on.
func (w *shellWindow) card(dc uintptr, box boxT) {
	w.fillRound(dc, box, w.scaled(14), colourCard, colourCardEdge)
}

func (w *shellWindow) primaryButton(dc uintptr, box boxT, label string, enabled bool) {
	fill := colourAccent
	ink := colourAccentInk
	if !enabled {
		fill = colourAccentOff
		ink = colourFaint
	} else if w.hover == btnOpen {
		fill = colourAccentHot
	}
	w.fillRound(dc, box, w.scaled(9), fill, fill)
	w.text(dc, label, box, w.fonts.button, ink, dtCenter|dtVCenter|dtSingleLine|dtNoPrefix)
}

func (w *shellWindow) ghostButton(dc uintptr, box boxT, label string, enabled, highlighted, hovered bool) {
	if box.width() <= 0 {
		return
	}
	fill := mix(colourCard, colourWhite, 0.05)
	border := colourCardEdge
	ink := colourMuted
	if enabled {
		ink = colourText
	}
	if hovered && enabled {
		fill = colourHover
		border = mix(colourCardEdge, colourWhite, 0.1)
	}
	if highlighted {
		ink = colourAccent
	}
	w.fillRound(dc, box, w.scaled(9), fill, border)
	w.text(dc, label, box, w.fonts.small, ink, dtCenter|dtVCenter|dtSingleLine|dtNoPrefix)
}

func (w *shellWindow) captionButton(dc uintptr, box boxT, id int) {
	glyph := colourMuted
	if !w.active {
		glyph = colourFaint
	}
	if w.hover == id {
		if id == btnClose {
			w.fill(dc, box, colourCloseHot)
			glyph = colourWhite
		} else {
			w.fill(dc, box, colourHover)
			glyph = colourText
		}
	}
	cx := (box.left + box.right) / 2
	cy := (box.top + box.bottom) / 2
	half := w.scaled(5)
	switch id {
	case btnMinimize:
		w.line(dc, cx-half, cy, cx+half, cy, glyph)
	case btnClose:
		w.line(dc, cx-half, cy-half, cx+half, cy+half, glyph)
		w.line(dc, cx+half, cy-half, cx-half, cy+half, glyph)
	}
}

// qrCode paints the address as a scannable code. It is drawn module by module:
// an image file would have to be a second copy of the same information, and a
// bitmap scaled to the DPI is a blurred code.
func (w *shellWindow) qrCode(dc uintptr, box boxT) {
	w.fillRound(dc, box, w.scaled(10), colourQR, colourQR)
	if len(w.qr) == 0 {
		return
	}
	const quiet = 2
	modules := int32(len(w.qr)) + quiet*2
	scale := box.width() / modules
	if scale < 1 {
		scale = 1
	}
	drawn := modules * scale
	left := box.left + (box.width()-drawn)/2
	top := box.top + (box.height()-drawn)/2
	for y := range w.qr {
		for x, black := range w.qr[y] {
			if !black {
				continue
			}
			px := left + int32(x+quiet)*scale
			py := top + int32(y+quiet)*scale
			w.fill(dc, boxT{px, py, px + scale, py + scale}, colourQRInk)
		}
	}
}

// ensureQR encodes the network address when it changes. Encoding is cheap but not
// free, and the status is polled every two seconds.
func (w *shellWindow) ensureQR() {
	address := w.status.NetworkAddress
	if address == w.qrFor {
		return
	}
	w.qrFor = address
	w.qr = nil
	if address == "" {
		return
	}
	matrix, err := encodeQR(address)
	if err != nil {
		w.t.cb.log("desktop.qr_failed", "error", err)
		return
	}
	w.qr = matrix
}

// --------------------------------------------------------------- primitives --

func (w *shellWindow) measureText(font uintptr, value string) int32 {
	if font == 0 || value == "" {
		return 0
	}
	dc, _, _ := procGetDC.Call(0)
	if dc == 0 {
		return 0
	}
	defer procReleaseDC.Call(0, dc)
	previous, _, _ := procSelectObject.Call(dc, font)
	box := boxT{}
	procDrawTextW.Call(dc, uintptr(unsafe.Pointer(utf16Ptr(value))), ^uintptr(0),
		uintptr(unsafe.Pointer(&box)), dtCalcRect|dtSingleLine|dtNoPrefix)
	procSelectObject.Call(dc, previous)
	return box.width()
}

func (w *shellWindow) fill(dc uintptr, box boxT, colour uintptr) {
	if box.width() <= 0 || box.height() <= 0 {
		return
	}
	brush, _, _ := procCreateSolidBrush.Call(colour)
	procFillRect.Call(dc, uintptr(unsafe.Pointer(&box)), brush)
	procDeleteObject.Call(brush)
}

func (w *shellWindow) fillRound(dc uintptr, box boxT, radius int32, fill, border uintptr) {
	if box.width() <= 0 || box.height() <= 0 {
		return
	}
	brush, _, _ := procCreateSolidBrush.Call(fill)
	pen, _, _ := procCreatePen.Call(0, 1, border)
	previousBrush, _, _ := procSelectObject.Call(dc, brush)
	previousPen, _, _ := procSelectObject.Call(dc, pen)
	procRoundRect.Call(dc, uintptr(box.left), uintptr(box.top), uintptr(box.right), uintptr(box.bottom),
		uintptr(radius*2), uintptr(radius*2))
	procSelectObject.Call(dc, previousBrush)
	procSelectObject.Call(dc, previousPen)
	procDeleteObject.Call(brush)
	procDeleteObject.Call(pen)
}

func (w *shellWindow) ellipse(dc uintptr, box boxT, colour uintptr) {
	brush, _, _ := procCreateSolidBrush.Call(colour)
	nullPen, _, _ := procGetStockObject.Call(nullPenObject)
	previousBrush, _, _ := procSelectObject.Call(dc, brush)
	previousPen, _, _ := procSelectObject.Call(dc, nullPen)
	procEllipse.Call(dc, uintptr(box.left), uintptr(box.top), uintptr(box.right), uintptr(box.bottom))
	procSelectObject.Call(dc, previousBrush)
	procSelectObject.Call(dc, previousPen)
	procDeleteObject.Call(brush)
}

func (w *shellWindow) line(dc uintptr, x1, y1, x2, y2 int32, colour uintptr) {
	pen, _, _ := procCreatePen.Call(0, 1, colour)
	previous, _, _ := procSelectObject.Call(dc, pen)
	procMoveToEx.Call(dc, uintptr(x1), uintptr(y1), 0)
	procLineTo.Call(dc, uintptr(x2), uintptr(y2))
	procSelectObject.Call(dc, previous)
	procDeleteObject.Call(pen)
}

func (w *shellWindow) text(dc uintptr, value string, box boxT, font, colour uintptr, format uintptr) {
	if value == "" || font == 0 {
		return
	}
	procSetBkMode.Call(dc, transparentBk)
	procSetTextColor.Call(dc, colour)
	previous, _, _ := procSelectObject.Call(dc, font)
	procDrawTextW.Call(dc, uintptr(unsafe.Pointer(utf16Ptr(value))), ^uintptr(0),
		uintptr(unsafe.Pointer(&box)), format)
	procSelectObject.Call(dc, previous)
}
