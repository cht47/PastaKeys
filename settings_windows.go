package main

// Einstellungsfenster unter Windows – dieselben Felder wie das GTK-Fenster
// (ui_linux.c), Logik gemeinsam in settings.go.

import (
	"math"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

const (
	idCtrl = 101 + iota
	idShift
	idAlt
	idSuper
	idKey
	idHint
	idLayout
	idWait
	idWaitVal
	idDelay
	idDelayVal
	idHold
	idHoldVal
	idAbortC
	idClear
	idEnter
	idDead
	idNotify
	idAuto
	idStatus
	idAboutLink
	idClose
	idSave
)

// slider: Schieberegler mit Werten min…max in Schritten von step (Position = Wert/step).
type slider struct {
	id, valID int
	min, max  int
	step      float64
	unit      string
	digits    int
}

var sliders = []slider{
	{idWait, idWaitVal, 1, 20, 500, "s", 1}, // 0,5 … 10 s
	{idDelay, idDelayVal, 1, 30, 10, "ms", 0},
	{idHold, idHoldVal, 1, 20, 5, "ms", 0},
}

var settingsWin struct {
	form
	statusOK bool
	loading  bool // beim Befüllen keine Hinweis-Aktualisierung
}

var settingsProcCB = syscall.NewCallback(settingsProc)

func createSettings() error {
	f := &settingsWin.form
	if err := f.create("PastaKeysSettings", "PastaKeys – Einstellungen",
		wsOverlapped|wsCaption|wsSysMenu|wsMinimizeBox, wsExControlParent, settingsProcCB); err != nil {
		return err
	}
	const W, M, LW = 540, 18, 130
	const CX = M + LW + 12
	const CW = W - CX - M
	y := M
	heading := func(text string) {
		f.add("STATIC", text, ssLeft|ssNoPrefix, 0, M, y, W-2*M, 20, fontBold)
		y += 28
	}
	label := func(text string, dy int) {
		f.add("STATIC", text, ssRight|ssNoPrefix, 0, M, y+dy, LW, 20, fontNormal)
	}
	check := func(id int, text string, x, w int) {
		f.add("BUTTON", text, bsAutoCheckbox|wsTabStop, id, x, y, w, 22, fontNormal)
	}
	combo := func(id int, w int, items []string) {
		c := f.add("COMBOBOX", "", cbsDropDownList|wsTabStop|wsVScroll, id, CX, y, w, 320, fontNormal)
		for _, it := range items {
			sendMsg(c.hwnd, cbAddString, 0, uintptr(unsafe.Pointer(w16(it))))
		}
	}
	small := func(id int, text string, h int) {
		f.add("STATIC", text, ssLeft|ssNoPrefix, id, CX, y, CW, h, fontSmall)
	}
	separator := func() {
		f.add("STATIC", "", ssEtchedHorz, 0, M, y, W-2*M, 2, fontNormal)
		y += 14
	}

	heading("Tastenkombination & Eingabe")
	label("Modifier", 3)
	check(idCtrl, "Strg", CX, 60)
	check(idShift, "Shift", CX+66, 62)
	check(idAlt, "Alt", CX+134, 50)
	check(idSuper, "Windows-Taste", CX+190, 130)
	y += 30
	label("Taste", 4)
	combo(idKey, 110, keyLabels())
	y += 32
	small(idHint, "", 46)
	y += 50
	var layouts []string
	for _, l := range layoutNames {
		layouts = append(layouts, l.label)
	}
	label("Tastaturlayout", 4)
	combo(idLayout, 180, layouts)
	y += 36

	sliderRow := func(text string, s slider, hint string) {
		label(text, 5)
		t := f.add("msctls_trackbar32", "", tbsNoTicks|wsTabStop, s.id, CX-6, y, CW-58, 28, fontNormal)
		sendMsg(t.hwnd, tbmSetRangeMin, 0, uintptr(s.min))
		sendMsg(t.hwnd, tbmSetRangeMax, 1, uintptr(s.max))
		sendMsg(t.hwnd, tbmSetLineSize, 0, 1)
		sendMsg(t.hwnd, tbmSetPageSize, 0, 2)
		f.add("STATIC", "", ssRight|ssNoPrefix, s.valID, W-M-58, y+5, 58, 20, fontNormal)
		y += 30
		if hint != "" {
			small(0, hint, 16)
			y += 24
		} else {
			y += 6
		}
	}
	sliderRow("Vorlaufzeit", sliders[0], "Zeit, um in die Konsole zu klicken und den Hotkey loszulassen")
	sliderRow("Pause je Zeichen", sliders[1], "Erhöhen, wenn in der Konsole Zeichen verloren gehen")
	sliderRow("Haltezeit je Taste", sliders[2], "")

	separator()
	heading("Optionen")
	for _, o := range []struct {
		id   int
		text string
	}{
		{idAbortC, "Tippen mit Strg+C sofort abbrechen"},
		{idClear, "Zwischenablage nach dem Tippen leeren"},
		{idEnter, "Am Ende Enter drücken"},
		{idDead, "Nach ^ ´ ` eine Leertaste senden (Tottasten)"},
		{idNotify, "Hinweis „Eingabe beginnt in … s“ anzeigen"},
		{idAuto, "Beim Anmelden automatisch starten"},
	} {
		check(o.id, o.text, M, W-2*M)
		y += 24
	}
	y += 6
	separator()
	f.add("STATIC", "", ssLeft|ssNoPrefix, idStatus, M, y, W-2*M, 36, fontNormal)
	y += 44

	// Fußzeile: links die Version (Link zu „Über PastaKeys“), rechts die Knöpfe
	link := f.add("SysLink", "PastaKeys "+version+" · <a>Über PastaKeys</a>", wsTabStop, idAboutLink, M, y+6, 240, 20, fontNormal)
	if link.hwnd == 0 { // ohne Common Controls 6 (Programm ohne Manifest gebaut)
		f.add("BUTTON", "Über PastaKeys", bsPushButton|wsTabStop, idAboutLink, M, y, 120, 28, fontNormal)
	}
	f.add("BUTTON", "Schließen", bsPushButton|wsTabStop, idClose, W-M-2*100-8, y, 100, 28, fontNormal)
	f.add("BUTTON", "Speichern", bsDefPushButton|wsTabStop, idSave, W-M-100, y, 100, 28, fontNormal)
	y += 28 + M
	f.w, f.h = W, y
	f.layout()
	return nil
}

func uiSettingsShow(cfg Config, status string, ok bool) {
	f := &settingsWin.form
	if f.hwnd == 0 {
		if err := createSettings(); err != nil {
			logf("Einstellungen: %v", err)
			uiMessage(true, "Einstellungen", err.Error())
			return
		}
	}
	settingsWin.loading = true
	setCheck(idCtrl, cfg.Ctrl)
	setCheck(idShift, cfg.Shift)
	setCheck(idAlt, cfg.Alt)
	setCheck(idSuper, cfg.Super)
	key := -1
	for i, k := range keyChoices() {
		if k.gnome == cfg.Key {
			key = i
		}
	}
	sendMsg(f.ctl(idKey), cbSetCurSel, uintptr(key), 0)
	lay := 0
	for i, l := range layoutNames {
		if l.id == cfg.Layout {
			lay = i
		}
	}
	sendMsg(f.ctl(idLayout), cbSetCurSel, uintptr(lay), 0)
	for i, ms := range []int{cfg.WaitMs, cfg.DelayMs, cfg.HoldMs} {
		s := sliders[i]
		pos := int(math.Round(float64(ms) / s.step))
		sendMsg(f.ctl(s.id), tbmSetPos, 1, uintptr(max(s.min, min(s.max, pos))))
	}
	setCheck(idAbortC, cfg.AbortCtrlC)
	setCheck(idClear, cfg.ClearClipboard)
	setCheck(idEnter, cfg.PressEnter)
	setCheck(idDead, cfg.DeadKeySpace)
	setCheck(idNotify, cfg.Notifications)
	setCheck(idAuto, autostartEnabled())
	settingsWin.loading = false
	updateHint()
	updateSliderLabels()
	settingsWin.statusOK = ok
	setText(f.ctl(idStatus), status)

	wasVisible := windowVisible(f.hwnd)
	if !wasVisible {
		f.center(0)
	}
	f.present()
	if !wasVisible {
		procSetFocus.Call(f.ctl(idCtrl))
	}
}

func setCheck(id int, on bool) {
	v := uintptr(0)
	if on {
		v = 1
	}
	sendMsg(settingsWin.ctl(id), bmSetCheck, v, 0)
}

func checked(id int) bool { return sendMsg(settingsWin.ctl(id), bmGetCheck, 0, 0) == 1 }

// collectSettings liest das Fenster aus (wie fromUI in ui_linux.go).
func collectSettings() (nc Config, autostart bool) {
	f := &settingsWin.form
	nc = theDaemon.config()
	nc.Ctrl, nc.Shift, nc.Alt, nc.Super = checked(idCtrl), checked(idShift), checked(idAlt), checked(idSuper)
	nc.Key = ""
	if i := int(int32(sendMsg(f.ctl(idKey), cbGetCurSel, 0, 0))); i >= 0 && i < len(keyChoices()) {
		nc.Key = keyChoices()[i].gnome
	}
	if i := int(int32(sendMsg(f.ctl(idLayout), cbGetCurSel, 0, 0))); i >= 0 && i < len(layoutNames) {
		nc.Layout = layoutNames[i].id
	}
	vals := make([]int, len(sliders))
	for i, s := range sliders {
		vals[i] = int(math.Round(float64(sendMsg(f.ctl(s.id), tbmGetPos, 0, 0)) * s.step))
	}
	nc.WaitMs, nc.DelayMs, nc.HoldMs = vals[0], vals[1], vals[2]
	nc.AbortCtrlC = checked(idAbortC)
	nc.ClearClipboard = checked(idClear)
	nc.PressEnter = checked(idEnter)
	nc.DeadKeySpace = checked(idDead)
	nc.Notifications = checked(idNotify)
	return nc, checked(idAuto)
}

func updateHint() {
	if settingsWin.loading {
		return
	}
	nc, _ := collectSettings()
	setText(settingsWin.ctl(idHint), hotkeyHint(nc))
}

func updateSliderLabels() {
	f := &settingsWin.form
	for _, s := range sliders {
		v := float64(sendMsg(f.ctl(s.id), tbmGetPos, 0, 0)) * s.step
		if s.unit == "s" {
			v /= 1000
		}
		txt := strings.Replace(strconv.FormatFloat(v, 'f', s.digits, 64), ".", ",", 1) + " " + s.unit
		setText(f.ctl(s.valID), txt)
	}
}

func saveSettings() {
	nc, auto := collectSettings()
	if err := theDaemon.saveSettings(nc, auto); err != nil {
		uiMessage(true, "Nicht gespeichert", err.Error())
	}
}

func settingsProc(hwnd, m, wp, lp uintptr) uintptr {
	f := &settingsWin.form
	switch uint32(m) {
	case wmCommand:
		id, code := int(loword(wp)), hiword(wp)
		switch id {
		case idSave, idOK:
			if code == bnClicked {
				saveSettings()
			}
			return 0
		case idClose, idCancel:
			f.hide()
			return 0
		case idAboutLink:
			uiShowAbout()
			return 0
		case idCtrl, idShift, idAlt, idSuper:
			updateHint()
		case idKey:
			if code == cbnSelChange {
				updateHint()
			}
		}
	case wmHScroll:
		updateSliderLabels()
		return 0
	case wmNotify:
		if h := (*nmhdr)(ptr(lp)); h.IDFrom == idAboutLink && (h.Code == nmClick || h.Code == nmReturn) {
			uiShowAbout()
			return 0
		}
	case wmCtlColorStatic:
		fg := sysColor(colorWindowText)
		switch lp {
		case f.ctl(idStatus):
			fg = rgb(0xc0, 0x1c, 0x28)
			if settingsWin.statusOK {
				fg = rgb(0x26, 0xa2, 0x69)
			}
		default:
			if f.fontOf(lp) == fontSmall { // Hinweise gedämpft wie unter GNOME
				fg = sysColor(colorGrayText)
			}
		}
		return ctlColor(wp, fg)
	case wmClose:
		f.hide() // Programm läuft im Infobereich weiter
		return 0
	case dmGetDefID:
		return dcHasDefID<<16 | idSave
	case wmDpiChanged:
		f.dpiChanged(wp, lp)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, m, wp, lp)
	return r
}
