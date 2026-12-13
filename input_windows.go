package main

// Virtuelle Tastatur unter Windows: SendInput mit echten Scancodes. Damit sieht
// das Ziel (Browser mit noVNC/vCenter, RDP-Client) dieselben physischen Tasten
// wie unter Linux über uinput, und die Layouttabellen aus layout.go gelten 1:1.
// In einer RDP-Sitzung landen die Tasten direkt in dieser Sitzung – anders als
// unter Linux ist dafür kein zweiter Weg nötig.

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"
	"unsafe"
)

type keybdInput struct {
	Vk        uint16
	Scan      uint16
	Flags     uint32
	Time      uint32
	ExtraInfo uintptr
}

// input entspricht INPUT (type + Union). Die Union ist so groß wie MOUSEINPUT,
// also 8 Byte mehr als KEYBDINPUT – auf 64 Bit sind es insgesamt 40 Byte.
type input struct {
	Type uint32
	Ki   keybdInput
	_    [8]byte
}

const (
	inputKeyboard        = 1
	keyeventfExtendedKey = 0x0001
	keyeventfKeyUp       = 0x0002
	keyeventfScanCode    = 0x0008
)

// vkbd ist unter Windows zustandslos – SendInput braucht kein Gerät.
type vkbd struct{ hold time.Duration }

// scanCode übersetzt Linux-Keycodes in PC-Scancodes (Set 1). Bis 88 sind die
// Nummern gleich; die rechte Alt-Taste (AltGr) ist 0x38 mit Präfix E0.
func scanCode(code uint16) (scan uint16, extended, ok bool) {
	switch {
	case code >= 1 && code <= 88:
		return code, false, true
	case code == keyRightAlt:
		return 0x38, true, true
	}
	return 0, false, false
}

func (k *vkbd) emit(typ, code uint16, val int32) error {
	if typ != evKey {
		return nil // SYN_REPORT gibt es nur bei uinput
	}
	scan, ext, ok := scanCode(code)
	if !ok {
		return fmt.Errorf("Taste %d gibt es unter Windows nicht", code)
	}
	flags := uint32(keyeventfScanCode)
	if ext {
		flags |= keyeventfExtendedKey
	}
	if val == 0 {
		flags |= keyeventfKeyUp
	}
	in := input{Type: inputKeyboard, Ki: keybdInput{Scan: scan, Flags: flags}}
	n, _, err := procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	if n != 1 {
		return fmt.Errorf("Windows nimmt keine Tastendrücke an (%v) – z.B. bei gesperrtem Bildschirm oder offener Benutzerkontensteuerung", err)
	}
	return nil
}

func (k *vkbd) syn() error { return nil }

func (k *vkbd) Close() {}

func (d *daemon) keyboard() (kb *vkbd, fresh bool, done func(), err error) {
	return &vkbd{hold: 15 * time.Millisecond}, false, func() {}, nil
}

// ---------------------------------------------------------------------------
// Fenster mit Administratorrechten
//
// Windows lässt simulierte Tastendrücke nicht in Programme mit höherer
// Integritätsstufe (UIPI) – SendInput meldet dabei aber keinen Fehler, es
// passiert einfach nichts. Darum vorher nachsehen.
// ---------------------------------------------------------------------------

var errElevatedTarget = errors.New("Das Fenster im Vordergrund läuft mit Administratorrechten – dort lässt Windows keine simulierten Tastendrücke zu. Abhilfe: PastaKeys ebenfalls als Administrator starten.")

const (
	processQueryLimitedInformation = 0x1000
	tokenIntegrityLevel            = 25
)

// integrityLevel liefert die Integritätsstufe eines Prozesses (0x2000 = normal,
// 0x3000 = Administrator).
func integrityLevel(proc syscall.Handle) (uint32, error) {
	var tok syscall.Token
	if err := syscall.OpenProcessToken(proc, syscall.TOKEN_QUERY, &tok); err != nil {
		return 0, err
	}
	defer tok.Close()
	var n uint32
	_ = syscall.GetTokenInformation(tok, tokenIntegrityLevel, nil, 0, &n)
	if n < uint32(unsafe.Sizeof(uintptr(0))) {
		return 0, errors.New("TokenIntegrityLevel: keine Daten")
	}
	buf := make([]byte, n)
	if err := syscall.GetTokenInformation(tok, tokenIntegrityLevel, &buf[0], n, &n); err != nil {
		return 0, err
	}
	// TOKEN_MANDATORY_LABEL beginnt mit dem Zeiger auf die SID (in buf). Die SID:
	// Revision (1 Byte), Anzahl Unterautoritäten (1), Autorität (6), dann die
	// Unterautoritäten als uint32 – die letzte ist die Stufe.
	sid := *(*unsafe.Pointer)(unsafe.Pointer(&buf[0]))
	count := int(*(*uint8)(unsafe.Add(sid, 1)))
	if count == 0 {
		return 0, errors.New("TokenIntegrityLevel: leere SID")
	}
	return *(*uint32)(unsafe.Add(sid, 8+4*(count-1))), nil
}

func checkTarget() error {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return nil
	}
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 || int(pid) == os.Getpid() {
		return nil
	}
	self, _ := syscall.GetCurrentProcess()
	own, err := integrityLevel(self)
	if err != nil {
		return nil // im Zweifel tippen
	}
	h, err := syscall.OpenProcess(processQueryLimitedInformation, false, pid)
	if err != nil {
		return nil
	}
	defer syscall.CloseHandle(h)
	target, err := integrityLevel(h)
	if err != nil {
		logf("Zielfenster nicht prüfbar: %v", err)
		return nil
	}
	if target > own {
		logf("Zielfenster hat höhere Integritätsstufe (%#x > %#x)", target, own)
		return errElevatedTarget
	}
	return nil
}
