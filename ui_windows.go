package main

// Oberfläche unter Windows: unsichtbares Hauptfenster (Nachrichten, Hotkeys),
// Symbol im Infobereich mit Menü, Benachrichtigungen, Meldungsfenster.
// Einstellungen: settings_windows.go, „Über“: about_windows.go.
//
// Wie bei GTK läuft alles im Hauptthread; aus Goroutinen nur über uiDo.

import (
	"bytes"
	"fmt"
	"image/png"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"pastakeys/internal/svgraster"
)

// Fenster, Hotkeys und Infobereich gehören zum Thread, der sie anlegt – das ist
// der Hauptthread, in dem main() läuft.
func init() { runtime.LockOSThread() }

const (
	wmUiDo = wmApp + 1 // wParam: Nummer der Funktion aus uiDo
	wmTray = wmApp + 2 // Ereignis am Symbol im Infobereich

	ninSelect    = 0x0400
	ninKeySelect = 0x0401

	nimAdd        = 0
	nimModify     = 1
	nimDelete     = 2
	nimSetVersion = 4

	nifMessage  = 0x01
	nifIcon     = 0x02
	nifTip      = 0x04
	nifInfo     = 0x10
	nifRealtime = 0x40
	nifShowTip  = 0x80

	niifUser             = 0x04
	niifNoSound          = 0x10
	niifLargeIcon        = 0x20
	niifRespectQuietTime = 0x80

	notifyIconVersion4 = 4
)

// Einträge im Menü des Infobereichs
const (
	idmType = 1 + iota
	idmAbort
	idmSettings
	idmLog
	idmAbout
	idmQuit
)

// notifyIconData entspricht NOTIFYICONDATAW (976 Byte auf 64 Bit, siehe Test).
type notifyIconData struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32 // Union mit uTimeout
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         struct {
		Data1        uint32
		Data2, Data3 uint16
		Data4        [8]byte
	}
	HBalloonIcon uintptr
}

var (
	uiThread         uint32
	mainHwnd         uintptr
	hInstance        uintptr
	wmTaskbarCreated uint32
	mainWndProcCB    = syscall.NewCallback(mainWndProc)

	uiMu   sync.Mutex
	uiNext uintptr
	uiFns  = map[uintptr]func(){}

	tray struct {
		added     bool
		state     state
		status    string
		typeLabel string
		icons     map[state]uintptr // nach Zustand, passend zu Taskleiste und Skalierung
		transient bool              // Countdown-Meldung ist offen
	}

	// App-Symbol für Fenster und Benachrichtigungen
	appIconSmall, appIconBig uintptr
)

// ---------------------------------------------------------------------------
// Hauptthread
// ---------------------------------------------------------------------------

// uiDo führt f im Hauptthread aus (darf von überall aufgerufen werden).
func uiDo(f func()) {
	uiMu.Lock()
	uiNext++
	id := uiNext
	uiFns[id] = f
	uiMu.Unlock()
	if r, _, _ := procPostMessageW.Call(mainHwnd, wmUiDo, id, 0); r == 0 {
		uiMu.Lock()
		delete(uiFns, id)
		uiMu.Unlock()
	}
}

func onUIThread() bool {
	r, _, _ := procGetCurrentThreadId.Call()
	return uint32(r) == uiThread
}

// uiCall führt f im Hauptthread aus und wartet auf das Ergebnis (Hotkeys müssen
// dort angemeldet werden, wo ihre Nachrichten ankommen).
func uiCall(f func() error) error {
	if onUIThread() {
		return f()
	}
	ch := make(chan error, 1)
	uiDo(func() { ch <- f() })
	return <-ch
}

func uiInit(d *daemon) error {
	r, _, _ := procGetCurrentThreadId.Call()
	uiThread = uint32(r)
	// Scharf auf jedem Monitor (falls das Manifest es nicht schon festlegt).
	procSetProcessDpiAwarenessContext.Call(^uintptr(3))                                        // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2
	icc := initCommonControlsEx{Size: uint32(unsafe.Sizeof(initCommonControlsEx{})), ICC: 0x4} // ICC_BAR_CLASSES (Schieberegler)
	procInitCommonControlsEx.Call(uintptr(unsafe.Pointer(&icc)))
	icc.ICC = 0x8000 // ICC_LINK_CLASS (Links, nur mit Common Controls 6 aus dem Manifest)
	procInitCommonControlsEx.Call(uintptr(unsafe.Pointer(&icc)))
	hInstance, _, _ = procGetModuleHandleW.Call(0)

	if err := registerClass("PastaKeysMain", mainWndProcCB); err != nil {
		return err
	}
	h, _, err := procCreateWindowExW.Call(wsExToolWindow, uintptr(unsafe.Pointer(w16("PastaKeysMain"))),
		uintptr(unsafe.Pointer(w16("PastaKeys"))), wsOverlapped, 0, 0, 0, 0, 0, 0, hInstance, 0)
	if h == 0 {
		return fmt.Errorf("Hauptfenster: %v", err)
	}
	mainHwnd = h
	r, _, _ = procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(w16("TaskbarCreated"))))
	wmTaskbarCreated = uint32(r)
	// Auch als Administrator gestartet die Nachricht vom (normalen) Explorer annehmen.
	procChangeWindowMessageFilterEx.Call(mainHwnd, r, 1, 0) // MSGFLT_ALLOW

	makeAppIcons()
	tray.state, tray.status, tray.typeLabel = stIdle, "Bereit", typeLabel(d.config())
	trayAdd()
	return nil
}

func registerClass(name string, proc uintptr) error {
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	bg, _, _ := procGetSysColorBrush.Call(colorWindow)
	wc := wndClassEx{WndProc: proc, Instance: hInstance, Cursor: cursor, Background: bg, ClassName: w16(name)}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return fmt.Errorf("Fensterklasse %s: %v", name, err)
	}
	return nil
}

func uiRun() {
	var m msg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		// Tab, Enter und Esc in den Fenstern wie in einem Dialog
		if dialogMessage(settingsWin.hwnd, &m) || dialogMessage(aboutWin.hwnd, &m) || dialogMessage(licWin.hwnd, &m) {
			continue
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func dialogMessage(hwnd uintptr, m *msg) bool {
	if hwnd == 0 {
		return false
	}
	r, _, _ := procIsDialogMessageW.Call(hwnd, uintptr(unsafe.Pointer(m)))
	return r != 0
}

func uiQuit() {
	trayRemove()
	procPostQuitMessage.Call(0)
}

// ptr macht aus einer Adresse, die Windows in einer Nachricht mitschickt, einen Zeiger.
func ptr(u uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&u)) }

func mainWndProc(hwnd, m, wp, lp uintptr) uintptr {
	switch uint32(m) {
	case wmUiDo:
		uiMu.Lock()
		f := uiFns[wp]
		delete(uiFns, wp)
		uiMu.Unlock()
		if f != nil {
			f()
		}
		return 0
	case wmTray:
		switch uint32(loword(lp)) {
		case wmContextMenu, ninSelect, ninKeySelect:
			showTrayMenu()
		}
		return 0
	case wmHotkey:
		switch wp {
		case hkTrigger:
			theDaemon.toggle()
		case hkAbort:
			theDaemon.abort()
		}
		return 0
	case wmSettingChange:
		// Taskleiste hell/dunkel umgeschaltet -> Symbol für "bereit" anpassen
		if lp != 0 && fromW16((*uint16)(ptr(lp)), 64) == "ImmersiveColorSet" {
			resetTrayIcons()
			trayUpdate()
		}
	case wmQueryEndSession:
		return 1
	case wmEndSession: // Abmelden oder Update durch den Installer
		if wp != 0 {
			theDaemon.abort()
			uiQuit()
		}
		return 0
	}
	if wmTaskbarCreated != 0 && uint32(m) == wmTaskbarCreated { // Explorer neu gestartet
		tray.added = false
		resetTrayIcons()
		trayAdd()
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, m, wp, lp)
	return r
}

// ---------------------------------------------------------------------------
// Symbole
// ---------------------------------------------------------------------------

// iconFromSVG zeichnet ein Symbol in der gewünschten Größe (Bildpunkte).
func iconFromSVG(svg []byte, size int) uintptr {
	img, err := svgraster.Render(svg, size)
	if err != nil {
		logf("Symbol: %v", err)
		return 0
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return 0
	}
	b := buf.Bytes()
	h, _, _ := procCreateIconFromResourceEx.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), 1, 0x00030000,
		uintptr(size), uintptr(size), 0)
	return h
}

func systemDpi() uint32 {
	if procGetDpiForSystem.Find() == nil {
		if r, _, _ := procGetDpiForSystem.Call(); r != 0 {
			return uint32(r)
		}
	}
	return 96
}

func sysMetric(index int, dpi uint32) int {
	if procGetSystemMetricsForDpi.Find() == nil {
		r, _, _ := procGetSystemMetricsForDpi.Call(uintptr(index), uintptr(dpi))
		return int(r)
	}
	r, _, _ := procGetSystemMetrics.Call(uintptr(index))
	return int(r)
}

func makeAppIcons() {
	dpi := systemDpi()
	appIconSmall = iconFromSVG(appIconSVG(), sysMetric(smCxSmIcon, dpi))
	appIconBig = iconFromSVG(appIconSVG(), sysMetric(smCxIcon, dpi))
}

// lightTaskbar: Ist die Taskleiste hell? Dann wäre die hellgraue Tastatur für
// "bereit" kaum zu sehen.
func lightTaskbar() bool {
	typ, b, ok := regGet(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, "SystemUsesLightTheme")
	return ok && typ == 4 && len(b) >= 4 && b[0] == 1 // REG_DWORD 1
}

func trayIcon(s state) uintptr {
	if tray.icons == nil {
		tray.icons = map[state]uintptr{}
	}
	if h, ok := tray.icons[s]; ok {
		return h
	}
	svg := trayIconSVG(s)
	if s == stIdle && lightTaskbar() {
		svg = iconFor(colApp, false) // dunkle Tastatur
	}
	h := iconFromSVG(svg, sysMetric(smCxSmIcon, systemDpi()))
	tray.icons[s] = h
	return h
}

func resetTrayIcons() {
	for _, h := range tray.icons {
		procDestroyIcon.Call(h)
	}
	tray.icons = nil
}

// ---------------------------------------------------------------------------
// Infobereich
// ---------------------------------------------------------------------------

func trayData() notifyIconData {
	var n notifyIconData
	n.CbSize = uint32(unsafe.Sizeof(n))
	n.HWnd = mainHwnd
	n.UID = 1
	return n
}

func trayTip() string { return "PastaKeys – " + tray.status }

func trayAdd() {
	n := trayData()
	n.UFlags = nifMessage | nifIcon | nifTip | nifShowTip
	n.UCallbackMessage = wmTray
	n.HIcon = trayIcon(tray.state)
	copyW16(n.SzTip[:], trayTip())
	if r, _, err := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&n))); r == 0 {
		// z.B. beim Anmelden, bevor die Taskleiste da ist – dann kommt TaskbarCreated.
		logf("Infobereich: Symbol noch nicht angelegt (%v)", err)
		return
	}
	n.UVersion = notifyIconVersion4
	procShellNotifyIconW.Call(nimSetVersion, uintptr(unsafe.Pointer(&n)))
	tray.added = true
}

func trayUpdate() {
	if !tray.added {
		return
	}
	n := trayData()
	n.UFlags = nifIcon | nifTip | nifShowTip
	n.HIcon = trayIcon(tray.state)
	copyW16(n.SzTip[:], trayTip())
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&n)))
}

func trayRemove() {
	if !tray.added {
		return
	}
	n := trayData()
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&n)))
	tray.added = false
}

func uiTraySet(s state, text string) {
	tray.state, tray.status = s, text
	trayUpdate()
}

func uiTraySetTypeLabel(cfg Config) { tray.typeLabel = typeLabel(cfg) }

func showTrayMenu() {
	m, _, _ := procCreatePopupMenu.Call()
	if m == 0 {
		return
	}
	defer procDestroyMenu.Call(m)
	idle := tray.state == stIdle
	add := func(flags, id uintptr, text string) {
		procAppendMenuW.Call(m, flags, id, uintptr(unsafe.Pointer(w16(text))))
	}
	grayIf := func(b bool) uintptr {
		if b {
			return mfGrayed
		}
		return mfString
	}
	add(mfGrayed, 0, tray.status)
	procAppendMenuW.Call(m, mfSeparator, 0, 0)
	add(grayIf(!idle), idmType, tray.typeLabel)
	add(grayIf(idle), idmAbort, "Tippen abbrechen")
	procAppendMenuW.Call(m, mfSeparator, 0, 0)
	add(mfString, idmSettings, "Einstellungen …")
	add(mfString, idmLog, "Log öffnen")
	add(mfString, idmAbout, "Über PastaKeys")
	add(mfString, idmQuit, "Beenden")

	var p point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	// Ohne Vordergrund schließt sich das Menü nicht, wenn man daneben klickt.
	procSetForegroundWindow.Call(mainHwnd)
	cmd, _, _ := procTrackPopupMenu.Call(m, tpmReturnCmd|tpmNoNotify|tpmRightButton|tpmBottomAlign,
		uintptr(p.X), uintptr(p.Y), 0, mainHwnd, 0)
	procPostMessageW.Call(mainHwnd, wmNull, 0, 0)

	d := theDaemon
	switch cmd {
	case idmType:
		d.start()
	case idmAbort:
		d.abort()
	case idmSettings:
		d.showSettings()
	case idmLog:
		go d.openLog()
	case idmAbout:
		uiShowAbout()
	case idmQuit:
		uiQuit()
	}
}

// ---------------------------------------------------------------------------
// Benachrichtigungen (Windows zeigt sie als Mitteilung unten rechts)
// ---------------------------------------------------------------------------

// uiNotify: Eine neue Meldung ersetzt eine noch offene Countdown-Meldung.
func uiNotify(summary, body string, transient bool) {
	if !tray.added {
		return
	}
	n := trayData()
	n.UFlags = nifInfo
	if transient {
		n.UFlags |= nifRealtime // nicht nachreichen, wenn sie gerade nicht gezeigt werden kann
	}
	if body == "" {
		body = " " // leerer Text würde die Meldung schließen
	}
	copyW16(n.SzInfoTitle[:], summary)
	copyW16(n.SzInfo[:], body)
	n.DwInfoFlags = niifRespectQuietTime
	if appIconBig != 0 {
		n.DwInfoFlags |= niifUser | niifLargeIcon
		n.HBalloonIcon = appIconBig
	}
	if transient {
		n.DwInfoFlags |= niifNoSound
	}
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&n)))
	tray.transient = transient
}

func uiNotifyCloseTransient() {
	if !tray.transient || !tray.added {
		return
	}
	n := trayData()
	n.UFlags = nifInfo // leerer Text = Meldung schließen
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&n)))
	tray.transient = false
}

// uiMessage zeigt ein Meldungsfenster (über dem Einstellungsfenster, wenn offen).
func uiMessage(isError bool, title, text string) {
	owner := uintptr(0)
	if settingsWin.hwnd != 0 && windowVisible(settingsWin.hwnd) {
		owner = settingsWin.hwnd
	}
	flags := uintptr(mbOK | mbIconInfo)
	if isError {
		flags = mbOK | mbIconError
	}
	if owner == 0 {
		flags |= mbSetFg | mbTopmost
	}
	procMessageBoxW.Call(owner, uintptr(unsafe.Pointer(w16(text))), uintptr(unsafe.Pointer(w16("PastaKeys – "+title))), flags)
}

func windowVisible(hwnd uintptr) bool {
	r, _, _ := procIsWindowVisible.Call(hwnd)
	return r != 0
}
