package main

// Zwischenablage unter Windows (Win32, Format CF_UNICODETEXT).

import (
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

// openClipboard: Andere Programme halten die Zwischenablage manchmal kurz offen.
// OpenClipboard gilt für den aufrufenden Thread – der Aufrufer muss ihn sperren.
func openClipboard() error {
	var err error
	for i := 0; i < 20; i++ {
		var r uintptr
		if r, _, err = procOpenClipboard.Call(0); r != 0 {
			return nil
		}
		time.Sleep(25 * time.Millisecond)
	}
	return fmt.Errorf("Zwischenablage ist von einem anderen Programm belegt (%v)", err)
}

func readClipboard() (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := openClipboard(); err != nil {
		return "", err
	}
	defer procCloseClipboard.Call()
	h, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return "", nil // kein Text in der Zwischenablage
	}
	p, _, err := procGlobalLock.Call(h)
	if p == 0 {
		return "", fmt.Errorf("GlobalLock: %v", err)
	}
	defer procGlobalUnlock.Call(h)
	size, _, _ := procGlobalSize.Call(h)
	if size < 2 {
		return "", nil
	}
	// Speicher gehört Windows, nicht Go – der Umweg über *unsafe.Pointer ist hier richtig.
	u := unsafe.Slice((*uint16)(*(*unsafe.Pointer)(unsafe.Pointer(&p))), size/2)
	for i, c := range u {
		if c == 0 {
			u = u[:i]
			break
		}
	}
	return syscall.UTF16ToString(u), nil
}

// clearClipboard leert die aktuelle Zwischenablage. Den Verlauf (Win+V) erreicht
// das nicht – darauf weist die README hin.
func clearClipboard() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := openClipboard(); err != nil {
		logf("Zwischenablage leeren: %v", err)
		return
	}
	procEmptyClipboard.Call()
	procCloseClipboard.Call()
}
