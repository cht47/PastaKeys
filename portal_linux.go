package main

// Go-Seite der Portal-Tastatur (C-Teil: portal_linux.c). Zweiter Tippweg für
// Remote-Sitzungen: Tastendrücke gehen über das RemoteDesktop-Portal direkt in
// die eigene GNOME-Sitzung statt über /dev/uinput an den lokalen Bildschirm.

/*
#include <stdlib.h>
#include "portal.h"
*/
import "C"

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"
)

type portalKbd struct{ p *C.portal_kbd }

// portalTokenPath: Hier liegt das Token, mit dem GNOME die einmal erteilte
// Erlaubnis wiedererkennt (kein Geheimnis des Benutzers, aber nur für ihn lesbar).
func portalTokenPath() string {
	return filepath.Join(filepath.Dir(configPath()), "portal-token")
}

func cErr(e *C.char) error {
	if e == nil {
		return errors.New("unbekannter Fehler")
	}
	defer C.free(unsafe.Pointer(e))
	return errors.New(C.GoString(e))
}

// openPortalKbd öffnet eine Portal-Sitzung. asked meldet, ob GNOME dabei den
// Benutzer gefragt hat (Start hat spürbar gedauert).
func openPortalKbd() (k *portalKbd, asked bool, err error) {
	old, _ := os.ReadFile(portalTokenPath())
	cOld := C.CString(strings.TrimSpace(string(old)))
	defer C.free(unsafe.Pointer(cOld))

	var cNew, cErrMsg *C.char
	var ms C.int
	p := C.portal_open(cOld, &cNew, &ms, &cErrMsg)
	if cNew != nil {
		// Das Token gilt nur einmal – jedes Mal das neue ablegen.
		tok := C.GoString(cNew)
		C.free(unsafe.Pointer(cNew))
		path := portalTokenPath()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err == nil {
			if err := os.WriteFile(path, []byte(tok+"\n"), 0600); err != nil {
				logf("Portal-Token: %v", err)
			}
		}
	}
	if p == nil {
		return nil, false, cErr(cErrMsg)
	}
	return &portalKbd{p}, time.Duration(ms)*time.Millisecond > 1500*time.Millisecond, nil
}

func (k *portalKbd) key(code uint16, down bool) error {
	var cErrMsg *C.char
	pressed := C.int(0)
	if down {
		pressed = 1
	}
	if C.portal_key(k.p, C.int(code), pressed, &cErrMsg) != 0 {
		return cErr(cErrMsg)
	}
	return nil
}

func (k *portalKbd) close() {
	if k.p != nil {
		C.portal_close(k.p)
		k.p = nil
	}
}
