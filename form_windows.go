package main

// form: Fenster mit fest platzierten Bedienelementen für Einstellungen und
// „Über“. Alle Maße in Punkten bei 96 dpi; beim Verschieben auf einen Monitor mit
// anderer Skalierung wird alles neu berechnet (WM_DPICHANGED).

import (
	"fmt"
	"unsafe"
)

const (
	fontNormal = iota
	fontBold
	fontSmall
	fontTitle
	fontCount
)

type control struct {
	hwnd       uintptr
	id         int
	x, y, w, h int
	font       int
}

type form struct {
	hwnd           uintptr
	dpi, fontDpi   uint32
	w, h           int // Innenmaße
	style, exStyle uint32
	ctls           []*control
	byID           map[int]*control
	fonts          [fontCount]uintptr
}

// create legt das (noch unsichtbare) Fenster auf dem Hauptmonitor an, damit es
// gleich dessen Skalierung bekommt.
func (f *form) create(class, title string, style, exStyle uint32, proc uintptr) error {
	if err := registerClass(class, proc); err != nil {
		return err
	}
	work := primaryWorkArea()
	f.style, f.exStyle = style, exStyle
	h, _, err := procCreateWindowExW.Call(uintptr(exStyle), uintptr(unsafe.Pointer(w16(class))),
		uintptr(unsafe.Pointer(w16(title))), uintptr(style), uintptr(work.Left+40), uintptr(work.Top+40), 100, 100,
		0, 0, hInstance, 0)
	if h == 0 {
		return fmt.Errorf("Fenster %s: %v", class, err)
	}
	f.hwnd = h
	f.byID = map[int]*control{}
	f.dpi = 96
	if procGetDpiForWindow.Find() == nil {
		if r, _, _ := procGetDpiForWindow.Call(h); r != 0 {
			f.dpi = uint32(r)
		}
	}
	f.makeFonts()
	if appIconBig != 0 {
		sendMsg(h, wmSetIcon, 1, appIconBig) // ICON_BIG
		sendMsg(h, wmSetIcon, 0, appIconSmall)
	}
	return nil
}

func (f *form) makeFonts() {
	if f.fontDpi == f.dpi {
		return
	}
	old := f.fonts
	mk := func(pt, weight int) uintptr {
		height := -int32((pt*int(f.dpi) + 36) / 72)
		r, _, _ := procCreateFontW.Call(uintptr(height), 0, 0, 0, uintptr(weight), 0, 0, 0, defaultCharset,
			0, 0, clearTypeQuality, 0, uintptr(unsafe.Pointer(w16("Segoe UI"))))
		return r
	}
	f.fonts[fontNormal] = mk(9, fwNormal)
	f.fonts[fontBold] = mk(9, fwSemiBold)
	f.fonts[fontSmall] = mk(8, fwNormal)
	f.fonts[fontTitle] = mk(15, fwSemiBold)
	f.fontDpi = f.dpi
	for _, c := range f.ctls {
		sendMsg(c.hwnd, wmSetFont, f.fonts[c.font], 1)
	}
	for _, h := range old {
		if h != 0 {
			procDeleteObject.Call(h)
		}
	}
}

// add legt ein Bedienelement an (sichtbar, Position erst mit layout()).
func (f *form) add(class, text string, style uint32, id, x, y, w, h, font int) *control {
	hwnd, _, err := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(w16(class))), uintptr(unsafe.Pointer(w16(text))),
		uintptr(wsChild|wsVisible|style), 0, 0, 0, 0, f.hwnd, uintptr(id), hInstance, 0)
	c := &control{hwnd: hwnd, id: id, x: x, y: y, w: w, h: h, font: font}
	if hwnd == 0 {
		logf("Bedienelement %s: %v", class, err)
		return c
	}
	sendMsg(hwnd, wmSetFont, f.fonts[font], 0)
	f.ctls = append(f.ctls, c)
	if id != 0 {
		f.byID[id] = c
	}
	return c
}

// fontOf liefert die Schriftart eines Bedienelements (-1 = unbekannt).
func (f *form) fontOf(hwnd uintptr) int {
	for _, c := range f.ctls {
		if c.hwnd == hwnd {
			return c.font
		}
	}
	return -1
}

func (f *form) ctl(id int) uintptr {
	if c := f.byID[id]; c != nil {
		return c.hwnd
	}
	return 0
}

// layout setzt Schriften, Positionen und Fenstergröße für f.dpi.
func (f *form) layout() {
	f.makeFonts()
	for _, c := range f.ctls {
		procSetWindowPos.Call(c.hwnd, 0, uintptr(scale(c.x, f.dpi)), uintptr(scale(c.y, f.dpi)),
			uintptr(scale(c.w, f.dpi)), uintptr(scale(c.h, f.dpi)), swpNoZOrder|swpNoActivate)
	}
	r := rect{Right: scale(f.w, f.dpi), Bottom: scale(f.h, f.dpi)}
	if procAdjustWindowRectExForDpi.Find() == nil {
		procAdjustWindowRectExForDpi.Call(uintptr(unsafe.Pointer(&r)), uintptr(f.style), 0, uintptr(f.exStyle), uintptr(f.dpi))
	}
	procSetWindowPos.Call(f.hwnd, 0, 0, 0, uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), swpNoMove|swpNoZOrder|swpNoActivate)
}

// dpiChanged: Fenster wurde auf einen Monitor mit anderer Skalierung gezogen.
func (f *form) dpiChanged(wp, lp uintptr) {
	f.dpi = uint32(loword(wp))
	suggested := (*rect)(ptr(lp))
	procSetWindowPos.Call(f.hwnd, 0, uintptr(suggested.Left), uintptr(suggested.Top), 0, 0, swpNoSize|swpNoZOrder|swpNoActivate)
	f.layout()
	procInvalidateRect.Call(f.hwnd, 0, 1)
}

func primaryWorkArea() rect {
	mon, _, _ := procMonitorFromPoint.Call(0, monitorPrimary) // Punkt (0,0) liegt immer auf dem Hauptmonitor
	mi := monitorInfo{}
	mi.Size = uint32(unsafe.Sizeof(mi))
	procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi)))
	return mi.Work
}

// center setzt das Fenster mittig über parent (wenn sichtbar), sonst mittig auf
// den Hauptmonitor – nicht auf den Monitor mit dem Mauszeiger.
func (f *form) center(parent uintptr) {
	area := primaryWorkArea()
	if parent != 0 && windowVisible(parent) {
		procGetWindowRect.Call(parent, uintptr(unsafe.Pointer(&area)))
	}
	var r rect
	procGetWindowRect.Call(f.hwnd, uintptr(unsafe.Pointer(&r)))
	w, h := r.Right-r.Left, r.Bottom-r.Top
	x := area.Left + (area.Right-area.Left-w)/2
	y := area.Top + (area.Bottom-area.Top-h)/2
	procSetWindowPos.Call(f.hwnd, 0, uintptr(x), uintptr(y), 0, 0, swpNoSize|swpNoZOrder|swpNoActivate)
}

// present zeigt das Fenster und holt es nach vorne.
func (f *form) present() {
	procShowWindow.Call(f.hwnd, swShowNormal)
	procSetForegroundWindow.Call(f.hwnd)
}

func (f *form) hide() { procShowWindow.Call(f.hwnd, swHide) }

// textHeight misst, wie hoch text mit Zeilenumbruch bei Breite w (96 dpi) wird.
func (f *form) textHeight(text string, font, w int) int {
	dc, _, _ := procGetDC.Call(f.hwnd)
	defer procReleaseDC.Call(f.hwnd, dc)
	old, _, _ := procSelectObject.Call(dc, f.fonts[font])
	defer procSelectObject.Call(dc, old)
	r := rect{Right: scale(w, f.dpi)}
	procDrawTextW.Call(dc, uintptr(unsafe.Pointer(w16(text))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), dtCalcRect|dtWordBreak|dtNoPrefix)
	return int(r.Bottom-r.Top)*96/int(f.dpi) + 2
}

// textWidth misst, wie breit text in einer Zeile wird (96 dpi).
func (f *form) textWidth(text string, font int) int {
	dc, _, _ := procGetDC.Call(f.hwnd)
	defer procReleaseDC.Call(f.hwnd, dc)
	old, _, _ := procSelectObject.Call(dc, f.fonts[font])
	defer procSelectObject.Call(dc, old)
	var r rect
	procDrawTextW.Call(dc, uintptr(unsafe.Pointer(w16(text))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), dtCalcRect|dtSingleLine|dtNoPrefix)
	return int(r.Right-r.Left)*96/int(f.dpi) + 2
}

// ctlColor färbt beschriftete Elemente: Hintergrund wie das Fenster, Text in fg.
func ctlColor(hdc uintptr, fg uintptr) uintptr {
	bg, _, _ := procGetSysColor.Call(colorWindow)
	procSetTextColor.Call(hdc, fg)
	procSetBkColor.Call(hdc, bg)
	brush, _, _ := procGetSysColorBrush.Call(colorWindow)
	return brush
}

func sysColor(i int) uintptr {
	r, _, _ := procGetSysColor.Call(uintptr(i))
	return r
}

func setText(hwnd uintptr, s string) {
	procSetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(w16(s))))
}
