package main

// Tastenkombinationen unter Windows: RegisterHotKey im Programm selbst (unter
// Linux legt GNOME sie an, siehe system_linux.go). Windows meldet den Tastendruck
// als WM_HOTKEY an das unsichtbare Hauptfenster (ui_windows.go).

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"syscall"
)

const superLabel = "Win"

const terminalPasteHint = "Hinweis: Strg+Shift+V („als Text einfügen“, z.B. im Browser oder Terminal) geht damit in anderen Programmen nicht mehr."

const (
	hkTrigger = 1 // gewählte Kombination -> Tippen starten/abbrechen
	hkAbort   = 2 // Strg+C während des Tippens -> abbrechen
)

// vkFor übersetzt den Tastennamen aus der Konfiguration (GNOME-Name) in einen
// Windows-Virtual-Key.
func vkFor(key string) (uint32, bool) {
	switch {
	case len(key) == 1 && key[0] >= 'a' && key[0] <= 'z':
		return uint32(key[0]-'a') + 'A', true
	case len(key) == 1 && key[0] >= '0' && key[0] <= '9':
		return uint32(key[0]), true
	case key == "Insert":
		return 0x2D, true // VK_INSERT
	case key == "Pause":
		return 0x13, true // VK_PAUSE
	case strings.HasPrefix(key, "F"):
		if n, err := strconv.Atoi(key[1:]); err == nil && n >= 1 && n <= 24 {
			return uint32(0x70 + n - 1), true // VK_F1 …
		}
	}
	return 0, false
}

func hotkeyMods(c Config) uint32 {
	m := uint32(modNoRepeat)
	if c.Ctrl {
		m |= modControl
	}
	if c.Shift {
		m |= modShift
	}
	if c.Alt {
		m |= modAlt
	}
	if c.Super {
		m |= modWin
	}
	return m
}

// registerHotkey (nur im UI-Thread): id neu belegen.
func registerHotkey(id int, mods, vk uint32, label string) error {
	procUnregisterHotKey.Call(mainHwnd, uintptr(id))
	if r, _, err := procRegisterHotKey.Call(mainHwnd, uintptr(id), uintptr(mods), uintptr(vk)); r == 0 {
		if errno, ok := err.(syscall.Errno); ok && errno == errorHotkeyAlreadyRegistered {
			return fmt.Errorf("%s ist schon von Windows oder einem anderen Programm belegt – bitte eine andere Kombination wählen", label)
		}
		return fmt.Errorf("RegisterHotKey %s: %v", label, err)
	}
	return nil
}

func setHotkey(c Config) error {
	vk, ok := vkFor(c.Key)
	if !ok {
		return fmt.Errorf("Taste %q gibt es unter Windows nicht", c.Key)
	}
	if mainHwnd == 0 {
		return errors.New("PastaKeys läuft nicht")
	}
	return uiCall(func() error { return registerHotkey(hkTrigger, hotkeyMods(c), vk, c.HotkeyLabel()) })
}

// initAbortHotkey: Unter Windows gibt es nichts vorzubereiten.
func initAbortHotkey() error { return nil }

// setAbortHotkey belegt Strg+C während des Tippens bzw. gibt es wieder frei.
func setAbortHotkey(on bool) error {
	if mainHwnd == 0 {
		return nil // Kommandozeile ohne laufendes Programm: nichts belegt
	}
	return uiCall(func() error {
		if !on {
			procUnregisterHotKey.Call(mainHwnd, hkAbort)
			return nil
		}
		return registerHotkey(hkAbort, modControl|modNoRepeat, 'C', "Strg+C")
	})
}

// reservedHotkey: Kombinationen, die Windows selbst braucht.
func reservedHotkey(c Config) error {
	noMods := !c.Ctrl && !c.Shift && !c.Alt && !c.Super
	if c.Super && !c.Ctrl && !c.Shift && !c.Alt && len(c.Key) == 1 {
		return fmt.Errorf("Win+%s ist unter Windows fast immer schon belegt (z.B. Win+V = Zwischenablageverlauf) – bitte Strg, Shift oder Alt dazunehmen", strings.ToUpper(c.Key))
	}
	if noMods && c.Key == "F12" {
		return errors.New("F12 allein ist unter Windows für Debugger reserviert – bitte eine Zusatztaste dazunehmen")
	}
	if c.Alt && !c.Ctrl && !c.Shift && !c.Super && c.Key == "F4" {
		return errors.New("Alt+F4 schließt unter Windows das aktive Fenster – bitte eine andere Kombination wählen")
	}
	return nil
}
