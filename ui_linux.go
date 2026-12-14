package main

// Go-Seite der GTK-Oberfläche (C-Teil: ui_linux.c). GTK ist nicht threadsicher:
// Die ui*-Funktionen hier dürfen nur im Hauptthread laufen – aus Goroutinen
// also immer über uiDo(func() { … }).

/*
#cgo pkg-config: gtk+-3.0 ayatana-appindicator3-0.1
#cgo CFLAGS: -Wno-deprecated-declarations
#include <stdlib.h>
#include "ui.h"
*/
import "C"

import (
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"unsafe"
)

// GTK muss im Hauptthread des Prozesses laufen; main() startet dort.
func init() { runtime.LockOSThread() }

var trayIcons = map[state]string{
	stIdle:      "pastakeys-idle",
	stCountdown: "pastakeys-countdown",
	stTyping:    "pastakeys-typing",
}

// ---------------------------------------------------------------------------
// Hauptthread
// ---------------------------------------------------------------------------

var (
	idleMu   sync.Mutex
	idleNext int64
	idleFns  = map[int64]func(){}
)

// uiDo führt f im GTK-Hauptthread aus (darf von überall aufgerufen werden).
func uiDo(f func()) {
	idleMu.Lock()
	idleNext++
	id := idleNext
	idleFns[id] = f
	idleMu.Unlock()
	C.ui_idle(C.long(id))
}

//export goIdle
func goIdle(id C.long) {
	idleMu.Lock()
	f := idleFns[int64(id)]
	delete(idleFns, int64(id))
	idleMu.Unlock()
	if f != nil {
		f()
	}
}

func uiRun()  { C.ui_run() }
func uiQuit() { C.ui_quit() }

// uiInit schreibt die Symbole nach $XDG_RUNTIME_DIR/pastakeys-icons und
// initialisiert GTK, Tray und Einstellungsfenster.
func uiInit(d *daemon) error {
	dir := filepath.Join(runtimeDir(), "pastakeys-icons")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	write := func(name string, png []byte) (string, error) {
		p := filepath.Join(dir, name+".svg")
		return p, os.WriteFile(p, png, 0600)
	}
	appIcon, err := write("pastakeys", appIconSVG())
	if err != nil {
		return err
	}
	for s, name := range trayIcons {
		if _, err := write(name, trayIconSVG(s)); err != nil {
			return err
		}
	}

	cDir, cApp := C.CString(dir), C.CString(appIcon)
	defer C.free(unsafe.Pointer(cDir))
	defer C.free(unsafe.Pointer(cApp))
	C.ui_init(cDir, cApp)

	cIcon, cLabel := C.CString(trayIcons[stIdle]), C.CString(typeLabel(d.config()))
	defer C.free(unsafe.Pointer(cIcon))
	defer C.free(unsafe.Pointer(cLabel))
	C.ui_tray_init(cIcon, cLabel)

	// Lizenzname sichtbar unter dem Copyright – der Lizenztext selbst steckt hinter dem Knopf „Lizenz“.
	about := cStrings([]string{version, appAuthor, appAssistant, appCopyright + "\nLizenz: " + appLicenseName, appWebsite, appComment, licenseTexts()})
	defer freeCStrings(about)
	C.ui_set_about(about[0], about[1], about[2], about[3], about[4], about[5], about[6])

	keys := cStrings(keyLabels())
	defer freeCStrings(keys)
	var layouts []string
	for _, l := range layoutNames {
		layouts = append(layouts, l.label)
	}
	lays := cStrings(layouts)
	defer freeCStrings(lays)
	C.ui_settings_init(&keys[0], C.int(len(keys)), &lays[0], C.int(len(lays)))
	return nil
}

func cStrings(l []string) []*C.char {
	out := make([]*C.char, len(l))
	for i, s := range l {
		out[i] = C.CString(s)
	}
	return out
}

func freeCStrings(l []*C.char) {
	for _, p := range l {
		C.free(unsafe.Pointer(p))
	}
}

func cBool(b bool) C.int {
	if b {
		return 1
	}
	return 0
}

// ---------------------------------------------------------------------------
// Tray
// ---------------------------------------------------------------------------

func uiTraySet(s state, text string) {
	cIcon, cText := C.CString(trayIcons[s]), C.CString(text)
	defer C.free(unsafe.Pointer(cIcon))
	defer C.free(unsafe.Pointer(cText))
	C.ui_tray_set(cIcon, cText, cBool(s == stIdle))
}

func uiTraySetTypeLabel(cfg Config) {
	c := C.CString(typeLabel(cfg))
	defer C.free(unsafe.Pointer(c))
	C.ui_tray_set_type_label(c)
}

//export goMenu
func goMenu(which C.int) {
	d := theDaemon
	switch which {
	case C.UI_MENU_TYPE:
		d.start()
	case C.UI_MENU_ABORT:
		d.abort()
	case C.UI_MENU_SETTINGS:
		d.showSettings()
	case C.UI_MENU_LOG:
		go d.openLog()
	case C.UI_MENU_QUIT:
		uiQuit()
	}
}

// ---------------------------------------------------------------------------
// Einstellungsfenster
// ---------------------------------------------------------------------------

func toUI(cfg Config) C.ui_settings {
	s := C.ui_settings{
		ctrl: cBool(cfg.Ctrl), shift: cBool(cfg.Shift), alt: cBool(cfg.Alt), super_: cBool(cfg.Super),
		key: -1, layout: 0,
		wait_s:   C.double(float64(cfg.WaitMs) / 1000),
		delay_ms: C.double(cfg.DelayMs),
		hold_ms:  C.double(cfg.HoldMs),

		abort_ctrl_c: cBool(cfg.AbortCtrlC), clear_clipboard: cBool(cfg.ClearClipboard),
		press_enter: cBool(cfg.PressEnter), dead_key_space: cBool(cfg.DeadKeySpace),
		notifications: cBool(cfg.Notifications), autostart: cBool(autostartEnabled()),
	}
	for i, k := range keyChoices() {
		if k.gnome == cfg.Key {
			s.key = C.int(i)
		}
	}
	for i, l := range layoutNames {
		if l.id == cfg.Layout {
			s.layout = C.int(i)
		}
	}
	return s
}

func fromUI(base Config, s *C.ui_settings) (nc Config, autostart bool) {
	nc = base
	nc.Ctrl, nc.Shift, nc.Alt, nc.Super = s.ctrl != 0, s.shift != 0, s.alt != 0, s.super_ != 0
	nc.Key = ""
	if keys := keyChoices(); s.key >= 0 && int(s.key) < len(keys) {
		nc.Key = keys[s.key].gnome
	}
	if s.layout >= 0 && int(s.layout) < len(layoutNames) {
		nc.Layout = layoutNames[s.layout].id
	}
	nc.WaitMs = int(math.Round(float64(s.wait_s) * 1000))
	nc.DelayMs = int(math.Round(float64(s.delay_ms)))
	nc.HoldMs = int(math.Round(float64(s.hold_ms)))
	nc.AbortCtrlC = s.abort_ctrl_c != 0
	nc.ClearClipboard = s.clear_clipboard != 0
	nc.PressEnter = s.press_enter != 0
	nc.DeadKeySpace = s.dead_key_space != 0
	nc.Notifications = s.notifications != 0
	return nc, s.autostart != 0
}

func uiSettingsShow(cfg Config, status string, ok bool) {
	s := toUI(cfg)
	c := C.CString(status)
	defer C.free(unsafe.Pointer(c))
	C.ui_settings_show(&s, c, cBool(ok))
}

func uiMessage(isError bool, title, text string) {
	ct, cx := C.CString(title), C.CString(text)
	defer C.free(unsafe.Pointer(ct))
	defer C.free(unsafe.Pointer(cx))
	C.ui_message(cBool(isError), ct, cx)
}

func uiNotify(summary, body string, transient bool) {
	cs, cb := C.CString(summary), C.CString(body)
	defer C.free(unsafe.Pointer(cs))
	defer C.free(unsafe.Pointer(cb))
	C.ui_notify(cs, cb, cBool(transient))
}

func uiShowAbout() { C.ui_show_about() }

func uiNotifyCloseTransient() { C.ui_notify_close_transient() }

// trayHostPresent darf aus jeder Goroutine aufgerufen werden.
func trayHostPresent() bool { return C.ui_tray_host_present() != 0 }

// goSettingsChanged liefert den Hinweistext unter der Tastenauswahl.
// Der Aufrufer (C) gibt den String mit free() frei.
//
//export goSettingsChanged
func goSettingsChanged(s *C.ui_settings) *C.char {
	nc, _ := fromUI(theDaemon.config(), s)
	return C.CString(hotkeyHint(nc))
}

// goSave prüft die Eingaben sofort (Fehlertext zurück, free() durch C) und
// übernimmt sie dann im Hintergrund (saveSettings).
//
//export goSave
func goSave(s *C.ui_settings) *C.char {
	d := theDaemon
	nc, auto := fromUI(d.config(), s)
	if err := d.saveSettings(nc, auto); err != nil {
		return C.CString(err.Error())
	}
	return nil
}
