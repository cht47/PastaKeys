package main

// Virtuelle Tastatur über /dev/uinput (Linux). Die Zeichen->Tasten-Tabellen und
// der Ablauf eines Tastendrucks stehen in layout.go und gelten für alle Plattformen.
// uinput arbeitet auf Kernel-Ebene und funktioniert daher unter Wayland wie X11.

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"syscall"
	"time"
	"unsafe"
)

const (
	uiDevCreate  = 0x5501     // _IO('U', 1)
	uiDevDestroy = 0x5502     // _IO('U', 2)
	uiDevSetup   = 0x405c5503 // _IOW('U', 3, struct uinput_setup) – 92 Byte
	uiSetEvBit   = 0x40045564 // _IOW('U', 100, int)
	uiSetKeyBit  = 0x40045565 // _IOW('U', 101, int)

	busVirtual = 0x06
)

type inputID struct{ Bustype, Vendor, Product, Version uint16 }

type uinputSetup struct {
	ID           inputID
	Name         [80]byte
	FFEffectsMax uint32
}

// struct input_event auf 64-Bit-Systemen: timeval (16 Byte) + type + code + value
type inputEvent struct {
	Sec, Usec int64
	Type      uint16
	Code      uint16
	Value     int32
}

// vkbd ist die virtuelle Tastatur: entweder ein uinput-Gerät (f) oder, in
// Remote-Sitzungen, eine Sitzung des RemoteDesktop-Portals (portal).
type vkbd struct {
	f      *os.File
	portal *portalKbd
	hold   time.Duration
}

func ioctl(fd, req, arg uintptr) error {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, req, arg); e != 0 {
		return e
	}
	return nil
}

func checkUinput() error {
	f, err := os.OpenFile("/dev/uinput", os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	return f.Close()
}

func newVKbd() (*vkbd, error) {
	f, err := os.OpenFile("/dev/uinput", os.O_WRONLY, 0)
	if err != nil {
		return nil, fmt.Errorf("/dev/uinput nicht beschreibbar (%v) – einmal ab- und wieder anmelden; sonst fehlt die Freigabe (udev-Regel)", err)
	}
	fd := f.Fd()
	fail := func(what string, err error) (*vkbd, error) {
		f.Close()
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	if err := ioctl(fd, uiSetEvBit, evKey); err != nil {
		return fail("UI_SET_EVBIT", err)
	}
	for k := 1; k < 256; k++ {
		if err := ioctl(fd, uiSetKeyBit, uintptr(k)); err != nil {
			return fail("UI_SET_KEYBIT", err)
		}
	}
	setup := uinputSetup{ID: inputID{Bustype: busVirtual, Vendor: 0x1d6b, Product: 0x0c11, Version: 1}}
	copy(setup.Name[:], "PastaKeys virtual keyboard")
	if err := ioctl(fd, uiDevSetup, uintptr(unsafe.Pointer(&setup))); err != nil {
		return fail("UI_DEV_SETUP", err)
	}
	if err := ioctl(fd, uiDevCreate, 0); err != nil {
		return fail("UI_DEV_CREATE", err)
	}
	return &vkbd{f: f, hold: 15 * time.Millisecond}, nil
}

// newPortalVKbd öffnet die Tastatur über das RemoteDesktop-Portal. asked: GNOME
// hat dabei den Benutzer um Erlaubnis gefragt.
func newPortalVKbd() (kb *vkbd, asked bool, err error) {
	p, asked, err := openPortalKbd()
	if err != nil {
		return nil, false, fmt.Errorf("Tippen über das GNOME-Portal nicht möglich: %w", err)
	}
	return &vkbd{portal: p, hold: 15 * time.Millisecond}, asked, nil
}

func (k *vkbd) Close() {
	if k.portal != nil {
		k.portal.close()
		return
	}
	_ = ioctl(k.f.Fd(), uiDevDestroy, 0)
	k.f.Close()
}

func (k *vkbd) emit(typ, code uint16, val int32) error {
	if k.portal != nil {
		if typ != evKey {
			return nil // SYN_REPORT gibt es nur bei uinput
		}
		return k.portal.key(code, val != 0)
	}
	now := time.Now()
	ev := inputEvent{Sec: now.Unix(), Usec: int64(now.Nanosecond() / 1000), Type: typ, Code: code, Value: val}
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, ev)
	_, err := k.f.Write(buf.Bytes())
	return err
}

func (k *vkbd) syn() error { return k.emit(evSyn, synReport, 0) }
