package main

// Autostart unter Windows: Eintrag "PastaKeys" unter
// HKCU\Software\Microsoft\Windows\CurrentVersion\Run. Der Installer legt ihn an
// (abwählbar), die Einstellungen schalten ihn um. Im Task-Manager lässt sich der
// Autostart ebenfalls abschalten; das steht dann unter …\StartupApproved\Run.

import (
	"errors"
	"syscall"
	"unsafe"
)

var (
	runKeyPath      = `Software\Microsoft\Windows\CurrentVersion\Run`
	approvedKeyPath = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
)

const runValueName = "PastaKeys"

const (
	regSZ        = 1
	regBinary    = 3
	keySetValue  = 0x0002
	keyQueryVal  = 0x0001
	keyWow64_64  = 0x0100
	errNotFound  = syscall.ERROR_FILE_NOT_FOUND
	maxRegString = 4096
)

func regOpen(path string, access uint32) (syscall.Handle, error) {
	var k syscall.Handle
	err := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, w16(path), 0, access|keyWow64_64, &k)
	return k, err
}

// regGet liest einen Wert; ok = vorhanden.
func regGet(path, name string) (typ uint32, data []byte, ok bool) {
	k, err := regOpen(path, keyQueryVal)
	if err != nil {
		return 0, nil, false
	}
	defer syscall.RegCloseKey(k)
	buf := make([]byte, maxRegString)
	n := uint32(len(buf))
	if err := syscall.RegQueryValueEx(k, w16(name), nil, &typ, &buf[0], &n); err != nil {
		return 0, nil, false
	}
	return typ, buf[:n], true
}

func regGetString(path, name string) (string, bool) {
	typ, b, ok := regGet(path, name)
	if !ok || typ != regSZ || len(b) < 2 {
		return "", false
	}
	u := unsafe.Slice((*uint16)(unsafe.Pointer(&b[0])), len(b)/2)
	return syscall.UTF16ToString(u), true
}

func regSetString(path, name, value string) error {
	var k syscall.Handle
	if r, _, _ := procRegCreateKeyExW.Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(w16(path))),
		0, 0, 0, keySetValue|keyWow64_64, 0, uintptr(unsafe.Pointer(&k)), 0); r != 0 {
		return syscall.Errno(r)
	}
	defer syscall.RegCloseKey(k)
	u, _ := syscall.UTF16FromString(value)
	if r, _, _ := procRegSetValueExW.Call(uintptr(k), uintptr(unsafe.Pointer(w16(name))), 0, regSZ,
		uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)*2)); r != 0 {
		return syscall.Errno(r)
	}
	return nil
}

// regDelete löscht einen Wert; fehlt er (oder der Schlüssel), ist das kein Fehler.
func regDelete(path, name string) error {
	k, err := regOpen(path, keySetValue)
	if errors.Is(err, errNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	defer syscall.RegCloseKey(k)
	if r, _, _ := procRegDeleteValueW.Call(uintptr(k), uintptr(unsafe.Pointer(w16(name)))); r != 0 && syscall.Errno(r) != errNotFound {
		return syscall.Errno(r)
	}
	return nil
}

func autostartEnabled() bool {
	if v, ok := regGetString(runKeyPath, runValueName); !ok || v == "" {
		return false
	}
	// Im Task-Manager abgeschaltet: erstes Byte ungerade (02 = an, 03 = aus).
	if typ, b, ok := regGet(approvedKeyPath, runValueName); ok && typ == regBinary && len(b) > 0 && b[0]&1 == 1 {
		return false
	}
	return true
}

func setAutostart(on bool) error {
	if !on {
		_ = regDelete(approvedKeyPath, runValueName)
		return regDelete(runKeyPath, runValueName)
	}
	if err := regSetString(runKeyPath, runValueName, `"`+selfPath()+`" daemon`); err != nil {
		return err
	}
	// Eine Sperre aus dem Task-Manager aufheben, sonst bliebe der Haken wirkungslos.
	return regDelete(approvedKeyPath, runValueName)
}
