package main

// Fenster mit den vollständigen Lizenztexten (aus dem Über-Dialog).

import (
	"strings"
	"syscall"
)

const (
	idLicText = 301 + iota
	idLicClose
)

var licWin struct{ form }

var licProcCB = syscall.NewCallback(licProc)

func showLicenses() {
	f := &licWin.form
	if f.hwnd == 0 {
		if err := f.create("PastaKeysLicenses", "PastaKeys – Lizenzen", wsOverlapped|wsCaption|wsSysMenu,
			wsExControlParent, licProcCB); err != nil {
			logf("Lizenzen: %v", err)
			return
		}
		const W, H, M = 600, 520, 12
		text := strings.ReplaceAll(licenseTexts(), "\n", "\r\n") // das Textfeld will Windows-Zeilenenden
		f.add("EDIT", text, esMultiline|esAutoVScroll|esReadOnly|wsVScroll|wsBorder|wsTabStop, idLicText,
			M, M, W-2*M, H-3*M-28, fontNormal)
		f.add("BUTTON", "Schließen", bsDefPushButton|wsTabStop, idLicClose, W-M-100, H-M-28, 100, 28, fontNormal)
		f.w, f.h = W, H
		f.layout()
	}
	if !windowVisible(f.hwnd) {
		f.center(aboutWin.hwnd)
	}
	f.present()
	procSetFocus.Call(f.ctl(idLicClose))
}

func licProc(hwnd, m, wp, lp uintptr) uintptr {
	f := &licWin.form
	switch uint32(m) {
	case wmCommand:
		switch int(loword(wp)) {
		case idLicClose, idOK, idCancel:
			f.hide()
			return 0
		}
	case wmCtlColorStatic: // schreibgeschütztes Textfeld: weiß wie das Fenster
		return ctlColor(wp, sysColor(colorWindowText))
	case wmClose:
		f.hide()
		return 0
	case dmGetDefID:
		return dcHasDefID<<16 | idLicClose
	case wmDpiChanged:
		f.dpiChanged(wp, lp)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, m, wp, lp)
	return r
}
