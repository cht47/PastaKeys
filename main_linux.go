package main

// Linux-Seite der Plattform-Schnittstelle (siehe platform.go). Die eigentliche
// Arbeit steckt in system_linux.go (gsettings, Zwischenablage, Autostart),
// typer_linux.go (uinput), portal_linux.* und ui_linux.* (GTK).

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// superLabel: so heißt die Windows-/Super-Taste in Texten.
const superLabel = "Super"

// terminalPasteHint erscheint unter der Tastenauswahl, wenn Strg+Shift+V gewählt ist.
const terminalPasteHint = "Hinweis: Im Terminal ist Strg+Shift+V damit nicht mehr „Einfügen“ – dort geht Rechtsklick → Einfügen."

func spawnDaemon() error {
	cmd := exec.Command(selfPath(), "daemon")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if devnull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0); err == nil {
		cmd.Stdin, cmd.Stdout, cmd.Stderr = devnull, devnull, devnull
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// logPath: ~/.cache/pastakeys.log ("" ohne Cache-Verzeichnis).
func logPath() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "pastakeys.log")
}

// redirectStderr: auch Ausgaben von GTK/C landen im Log.
func redirectStderr(f *os.File) { _ = syscall.Dup3(int(f.Fd()), 2, 0) }

// openWithDefaultApp öffnet eine Datei im Standardprogramm ("gio open" gehört zu
// libglib2.0-bin, das wegen gsettings ohnehin installiert ist).
func openWithDefaultApp(p string) error {
	out, err := exec.Command("gio", "open", p).CombinedOutput()
	if err == nil {
		return nil
	}
	if msg := strings.TrimSpace(string(out)); msg != "" {
		return errors.New(msg)
	}
	return err
}

// allowForeground: Unter GNOME holt sich das Fenster den Fokus selbst (present() in ui_linux.c).
func allowForeground() {}

// prepareConsole: Unter Linux hat die Kommandozeile immer ein Terminal.
func prepareConsole() {}

// statusText ist die Zeile unten im Einstellungsfenster: Kann getippt werden?
func (d *daemon) statusText() (string, bool) {
	if remoteSession() {
		return "Remote-Sitzung: Getippt wird über die GNOME-Fernsteuerung (Portal). Beim ersten Tippen fragt GNOME einmal um Erlaubnis.", true
	}
	if err := checkUinput(); err != nil {
		logf("/dev/uinput: %v", err)
		return "Problem: /dev/uinput ist nicht beschreibbar – bitte einmal ab- und wieder anmelden. Hilft das nicht, fehlt die Freigabe (udev-Regel); Näheres in der README.", false
	}
	return "Virtuelle Tastatur (/dev/uinput) ist verfügbar.", true
}

// keyboard liefert die virtuelle Tastatur; done gibt sie nach dem Tippen frei.
// Lokal: uinput-Gerät, das bis zum Beenden bestehen bleibt (fresh = eben angelegt).
// Remote-Sitzung: Portal-Sitzung nur für diesen einen Tippvorgang – solange sie
// offen ist, zeigt GNOME sein Fernsteuerungs-Symbol.
func (d *daemon) keyboard() (kb *vkbd, fresh bool, done func(), err error) {
	if remoteSession() {
		// Sichtbar machen, dass etwas passiert: Der Portal-Aufruf kann dauern,
		// wenn GNOME erst um Erlaubnis fragt.
		logf("Remote-Sitzung: tippe über das RemoteDesktop-Portal")
		d.setState(stCountdown, "Warte auf GNOME-Freigabe …")
		kb, asked, err := newPortalVKbd()
		if err != nil {
			logf("Portal: %v", err)
			return nil, false, nil, err
		}
		if asked {
			kb.Close()
			return nil, false, nil, errPortalAsked
		}
		return kb, false, kb.Close, nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.kb != nil {
		return d.kb, false, func() {}, nil
	}
	if d.kb, err = newVKbd(); err != nil {
		return nil, false, nil, err
	}
	return d.kb, true, func() {}, nil
}

// checkTarget: Unter Linux nimmt jedes Fenster die Tasten der virtuellen Tastatur an.
func checkTarget() error { return nil }

// ---------------------------------------------------------------------------
// Tastenkombinationen über GNOME (system_linux.go)
// ---------------------------------------------------------------------------

func setHotkey(c Config) error { return setTriggerBinding(c.GnomeBinding()) }

func initAbortHotkey() error { return initAbortBinding() }

// setAbortHotkey belegt Strg+C während des Tippens mit "pastakeys abort" bzw. gibt es frei.
func setAbortHotkey(on bool) error {
	if on {
		return setAbortBinding("<Control>c")
	}
	return setAbortBinding("")
}

// reservedHotkey: Kombinationen, die GNOME selbst braucht.
func reservedHotkey(c Config) error {
	if c.Super && !c.Ctrl && !c.Shift && !c.Alt && (c.Key == "v" || c.Key == "m") {
		return fmt.Errorf("Super+%s öffnet in GNOME die Benachrichtigungsliste – bitte eine andere Kombination wählen", strings.ToUpper(c.Key))
	}
	return nil
}
