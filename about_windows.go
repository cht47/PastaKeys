package main

// „Über PastaKeys“ unter Windows – dieselben Angaben wie der GTK-Dialog
// (Konstanten in main.go).

import (
	"syscall"
	"unsafe"
)

const (
	idAboutClose = 201 + iota
	idAboutWeb
	idAboutLic
)

var aboutWin struct {
	form
	icon     uintptr // gezeichnet in WM_PAINT, passend zur Skalierung
	iconDpi  uint32
	iconSize int // Kantenlänge bei 96 dpi
	iconY    int
}

var aboutProcCB = syscall.NewCallback(aboutProc)

func createAbout() error {
	f := &aboutWin.form
	if err := f.create("PastaKeysAbout", "Über PastaKeys", wsOverlapped|wsCaption|wsSysMenu,
		wsExControlParent|wsExDlgModalFrame, aboutProcCB); err != nil {
		return err
	}
	const W, M = 400, 24
	y := M
	aboutWin.iconSize, aboutWin.iconY = 96, y
	y += 96 + 8
	line := func(text string, font, h int) {
		f.add("STATIC", text, ssCenter|ssNoPrefix, 0, M, y, W-2*M, h, font)
		y += h
	}
	line("PastaKeys", fontTitle, 34)
	line("Version "+version, fontNormal, 22)
	y += 8
	line(appComment, fontNormal, f.textHeight(appComment, fontNormal, W-2*M))
	y += 10
	if appWebsite != "" {
		// Link so breit wie die Adresse, damit er mittig steht wie die Zeilen darüber
		lw := min(W-2*M, f.textWidth(appWebsite, fontNormal)+6)
		f.add("SysLink", `<a href="`+appWebsite+`">`+appWebsite+`</a>`, wsTabStop, idAboutWeb, M+(W-2*M-lw)/2, y, lw, 20, fontNormal)
		y += 28
	}
	line(appCopyright, fontSmall, 18)
	y += 10
	line("Autor: "+appAuthor, fontNormal, 20)
	if appAssistant != "" {
		line("Programmiert mit "+appAssistant, fontNormal, 20)
	}
	line("Lizenz: "+appLicenseName, fontNormal, 20)
	// Vollständige Lizenztexte (PastaKeys und Go) – die Go-Lizenz verlangt den Hinweis
	linkText := "Lizenztexte anzeigen (PastaKeys und Go)"
	lw := min(W-2*M, f.textWidth(linkText, fontSmall)+6)
	lic := f.add("SysLink", "<a>Lizenztexte anzeigen</a> (PastaKeys und Go)", wsTabStop, idAboutLic, M+(W-2*M-lw)/2, y+2, lw, 18, fontSmall)
	if lic.hwnd == 0 { // ohne Common Controls 6 (Programm ohne Manifest gebaut)
		f.add("BUTTON", "Lizenztexte", bsPushButton|wsTabStop, idAboutLic, M+(W-2*M-120)/2, y, 120, 26, fontNormal)
	}
	y += 26
	y += 16
	f.add("BUTTON", "Schließen", bsDefPushButton|wsTabStop, idAboutClose, W-M-100, y, 100, 28, fontNormal)
	y += 28 + 16
	f.w, f.h = W, y
	f.layout()
	return nil
}

func uiShowAbout() {
	f := &aboutWin.form
	if f.hwnd == 0 {
		if err := createAbout(); err != nil {
			logf("Über: %v", err)
			return
		}
	}
	if !windowVisible(f.hwnd) {
		// Über dem Einstellungsfenster, wenn das offen ist – sonst mittig auf dem Hauptmonitor.
		f.center(settingsWin.hwnd)
	}
	f.present()
	procSetFocus.Call(f.ctl(idAboutClose))
}

func aboutPaint(hwnd uintptr) {
	a := &aboutWin
	if a.icon == 0 || a.iconDpi != a.dpi {
		if a.icon != 0 {
			procDestroyIcon.Call(a.icon)
		}
		a.icon = iconFromSVG(appIconSVG(), int(scale(a.iconSize, a.dpi)))
		a.iconDpi = a.dpi
	}
	var ps paintStruct
	dc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	defer procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	size := scale(a.iconSize, a.dpi)
	x := (scale(a.w, a.dpi) - size) / 2
	procDrawIconEx.Call(dc, uintptr(x), uintptr(scale(a.iconY, a.dpi)), a.icon, uintptr(size), uintptr(size), 0, 0, diNormal)
}

func aboutProc(hwnd, m, wp, lp uintptr) uintptr {
	f := &aboutWin.form
	switch uint32(m) {
	case wmPaint:
		aboutPaint(hwnd)
		return 0
	case wmCommand:
		switch int(loword(wp)) {
		case idAboutClose, idOK, idCancel:
			f.hide()
			return 0
		case idAboutLic:
			showLicenses()
			return 0
		}
	case wmNotify:
		if h := (*nmhdr)(ptr(lp)); h.IDFrom == idAboutWeb && (h.Code == nmClick || h.Code == nmReturn) {
			go openWithDefaultApp(appWebsite)
			return 0
		} else if h.IDFrom == idAboutLic && (h.Code == nmClick || h.Code == nmReturn) {
			showLicenses()
			return 0
		}
	case wmCtlColorStatic:
		fg := sysColor(colorWindowText)
		if f.fontOf(lp) == fontSmall {
			fg = sysColor(colorGrayText)
		}
		return ctlColor(wp, fg)
	case wmClose:
		f.hide()
		return 0
	case dmGetDefID:
		return dcHasDefID<<16 | idAboutClose
	case wmDpiChanged:
		f.dpiChanged(wp, lp)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, m, wp, lp)
	return r
}
