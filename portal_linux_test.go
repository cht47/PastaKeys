package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestPortalKbd prüft die Portal-Tastatur gegen einen Nachbau des Portals
// (testdata/mock_portal.py). Braucht einen eigenen Sitzungsbus und python3-gi:
//
//	PASTAKEYS_PORTAL_TEST=1 dbus-run-session -- go test -run PortalKbd -v .
func TestPortalKbd(t *testing.T) {
	if os.Getenv("PASTAKEYS_PORTAL_TEST") == "" {
		t.Skip("PASTAKEYS_PORTAL_TEST nicht gesetzt")
	}
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	logPath := filepath.Join(dir, "portal.log")
	mock := exec.Command("python3", "testdata/mock_portal.py", logPath)
	mock.Stderr = os.Stderr
	if err := mock.Start(); err != nil {
		t.Fatal(err)
	}
	defer mock.Process.Kill()
	readLog := func() string { b, _ := os.ReadFile(logPath); return string(b) }
	for i := 0; !strings.Contains(readLog(), "ready"); i++ {
		if i > 100 {
			t.Fatal("Portal-Nachbau startet nicht")
		}
		time.Sleep(50 * time.Millisecond)
	}

	if err := os.MkdirAll(filepath.Dir(portalTokenPath()), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(portalTokenPath(), []byte("altes-token\n"), 0600); err != nil {
		t.Fatal(err)
	}

	kb, asked, err := newPortalVKbd()
	if err != nil {
		t.Fatal(err)
	}
	if asked {
		t.Error("asked = true, obwohl der Nachbau sofort antwortet")
	}
	kb.hold = time.Millisecond
	if err := kb.typeStroke(stroke{code: 30, shift: true}, false); err != nil { // "A"
		t.Fatal(err)
	}
	kb.Close()

	if tok, _ := os.ReadFile(portalTokenPath()); string(tok) != "neues-token\n" {
		t.Errorf("Token-Datei = %q", tok)
	}
	want := "ready\nselect types=1 persist=2 token=altes-token\nkey 42 1\nkey 30 1\nkey 30 0\nkey 42 0\nclose ok\n"
	if got := readLog(); got != want {
		t.Errorf("Protokoll:\n%s\nerwartet:\n%s", got, want)
	}
}
