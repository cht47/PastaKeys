package main

import (
	"os"
	"path/filepath"
	"testing"
)

// Autostart mit und ohne systemweiten Eintrag (.deb) ein- und ausschalten.
func TestAutostart(t *testing.T) {
	for _, withSystem := range []bool{false, true} {
		dir := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
		systemAutostart = filepath.Join(dir, "xdg", "pastakeys.desktop")
		if withSystem {
			os.MkdirAll(filepath.Dir(systemAutostart), 0755)
			os.WriteFile(systemAutostart, []byte("[Desktop Entry]\n"), 0644)
		}
		if got := autostartEnabled(); got != withSystem {
			t.Errorf("system=%v: anfangs %v", withSystem, got)
		}
		for _, on := range []bool{false, true, false, true} {
			if err := setAutostart(on); err != nil {
				t.Fatal(err)
			}
			if got := autostartEnabled(); got != on {
				t.Errorf("system=%v: nach setAutostart(%v) ist es %v", withSystem, on, got)
			}
		}
		// Eingeschaltet mit systemweitem Eintrag: keine eigene Datei nötig.
		if withSystem && fileExists(autostartPath()) {
			t.Errorf("überflüssige Benutzerdatei %s", autostartPath())
		}
	}
}

func TestSessionIsRemote(t *testing.T) {
	for out, want := range map[string]bool{
		"Remote=yes\n":          true,
		"Remote=no\n":           false,
		"Seat=\nRemote=yes\n":   true,
		"RemoteHost=10.0.0.1\n": false,
		"":                      false,
	} {
		if got := sessionIsRemote(out); got != want {
			t.Errorf("sessionIsRemote(%q) = %v, erwartet %v", out, got, want)
		}
	}
}
