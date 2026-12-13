package main

// Alles, was unter Linux mit dem System spricht: Zwischenablage, GNOME-Tasten-
// kombinationen (gsettings), Autostart, Benachrichtigungen für die Kommandozeile.

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

func runtimeDir() string {
	if d := os.Getenv("XDG_RUNTIME_DIR"); d != "" {
		return d
	}
	return os.TempDir()
}

// ---------------------------------------------------------------------------
// Zwischenablage
// ---------------------------------------------------------------------------

func run(name string, args ...string) ([]byte, error) {
	if _, err := exec.LookPath(name); err != nil {
		return nil, err
	}
	return exec.Command(name, args...).Output()
}

// sessionIsRemote wertet die Ausgabe von "loginctl show-session … -p Remote" aus.
func sessionIsRemote(out string) bool {
	for _, line := range strings.Split(out, "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok && k == "Remote" {
			return v == "yes"
		}
	}
	return false
}

// remoteSession meldet, ob PastaKeys in einer Remote-Sitzung läuft (Remote Desktop/
// RDP, SSH). Dort hilft /dev/uinput nicht: Die virtuelle Tastatur hängt am lokalen
// Bildschirm des Rechners, ihre Tastendrücke kämen also dort an (z.B. im
// Anmeldebildschirm) und nicht in der Remote-Sitzung. Im Zweifel: false.
func remoteSession() bool {
	id := os.Getenv("XDG_SESSION_ID")
	if id == "" {
		out, err := run("loginctl", "show-user", fmt.Sprint(os.Getuid()), "--property=Display", "--value")
		if err != nil {
			return false
		}
		id = strings.TrimSpace(string(out))
	}
	if id == "" {
		return false
	}
	out, err := run("loginctl", "show-session", id, "--property=Remote")
	return err == nil && sessionIsRemote(string(out))
}

func readClipboard() (string, error) {
	var cands [][]string
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		cands = append(cands, []string{"wl-paste", "--no-newline"})
	}
	cands = append(cands,
		[]string{"xclip", "-o", "-selection", "clipboard"},
		[]string{"xsel", "--clipboard", "--output"},
	)
	for _, c := range cands {
		out, err := run(c[0], c[1:]...)
		if err == nil {
			return string(out), nil
		}
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return "", nil // z.B. wl-paste: "Nothing is copied"
		}
	}
	return "", errors.New("weder wl-paste noch xclip/xsel gefunden (sudo apt install wl-clipboard)")
}

func clearClipboard() {
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		if _, err := run("wl-copy", "--clear"); err == nil {
			return
		}
	}
	if _, err := run("xsel", "--clipboard", "--clear"); err == nil {
		return
	}
	if _, err := exec.LookPath("xclip"); err == nil {
		cmd := exec.Command("xclip", "-selection", "clipboard", "-i")
		cmd.Stdin = strings.NewReader("")
		_ = cmd.Run()
	}
}

// notifySend: Fehlermeldung für die Kommandozeilen-Aufrufe, bevor bzw. ohne
// dass das Hauptprogramm läuft (das sendet seine Meldungen selbst, siehe ui_linux.c).
// Bewusst ohne desktop-entry-Hinweis: Mit App-Zuordnung verwirft GNOME die
// Meldung, sobald sich notify-send beendet.
func notifySend(msg string) {
	fmt.Fprintln(os.Stderr, "PastaKeys:", msg)
	if _, err := exec.LookPath("notify-send"); err == nil {
		_ = exec.Command("notify-send", "-a", "PastaKeys", "-i", "pastakeys", "PastaKeys", msg).Run()
	}
}

// ---------------------------------------------------------------------------
// GNOME-Tastenkombinationen
//
// Programme dürfen unter Wayland keine globalen Hotkeys abgreifen. Deshalb
// legt PastaKeys zwei "eigene Tastenkombinationen" in den GNOME-Einstellungen an:
//   pastakeys        – <Hotkey>  ->  pastakeys trigger
//   pastakeys-abort  – Strg+C    ->  pastakeys abort   (nur während des Tippens aktiv)
// ---------------------------------------------------------------------------

const (
	mkSchema  = "org.gnome.settings-daemon.plugins.media-keys"
	kbBase    = "/org/gnome/settings-daemon/plugins/media-keys/custom-keybindings/"
	kbTrigger = "pastakeys"
	kbAbort   = "pastakeys-abort"
)

var gsMu sync.Mutex

func gsettings(args ...string) (string, error) {
	out, err := exec.Command("gsettings", args...).CombinedOutput()
	s := strings.TrimSpace(string(out))
	if err != nil {
		return s, fmt.Errorf("gsettings %s: %v %s", strings.Join(args, " "), err, s)
	}
	return s, nil
}

func parseStrv(s string) []string {
	s = strings.TrimSpace(strings.TrimPrefix(s, "@as"))
	s = strings.TrimSuffix(strings.TrimPrefix(s, "["), "]")
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.Trim(strings.TrimSpace(p), `'"`); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func formatStrv(l []string) string {
	if len(l) == 0 {
		return "@as []"
	}
	q := make([]string, len(l))
	for i, p := range l {
		q[i] = "'" + p + "'"
	}
	return "[" + strings.Join(q, ", ") + "]"
}

func setKeybinding(id, name, command, binding string) error {
	gsMu.Lock()
	defer gsMu.Unlock()
	path := kbBase + id + "/"
	cur, err := gsettings("get", mkSchema, "custom-keybindings")
	if err != nil {
		return err
	}
	list := parseStrv(cur)
	if !slices.Contains(list, path) {
		list = append(list, path)
		if _, err := gsettings("set", mkSchema, "custom-keybindings", formatStrv(list)); err != nil {
			return err
		}
	}
	rel := mkSchema + ".custom-keybinding:" + path
	for _, kv := range [][2]string{{"name", name}, {"command", command}, {"binding", binding}} {
		if _, err := gsettings("set", rel, kv[0], gvString(kv[1])); err != nil {
			return err
		}
	}
	return nil
}

func setTriggerBinding(binding string) error {
	return setKeybinding(kbTrigger, "PastaKeys – Zwischenablage tippen", "'"+selfPath()+"' trigger", binding)
}

func initAbortBinding() error {
	return setKeybinding(kbAbort, "PastaKeys – Tippen abbrechen", "'"+selfPath()+"' abort", "")
}

// setAbortBinding schaltet Strg+C nur um (Eintrag existiert bereits).
func setAbortBinding(binding string) error {
	gsMu.Lock()
	defer gsMu.Unlock()
	_, err := gsettings("set", mkSchema+".custom-keybinding:"+kbBase+kbAbort+"/", "binding", gvString(binding))
	return err
}

// gvString macht aus s ein GVariant-String-Literal. gsettings parst jeden Wert
// als GVariant – ein Befehl wie  '/pfad' trigger  wäre sonst ein Syntaxfehler.
func gvString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// ---------------------------------------------------------------------------
// Autostart
// ---------------------------------------------------------------------------

// Das .deb-Paket legt den Autostart systemweit an. Nach XDG-Standard hat eine
// gleichnamige Datei des Benutzers Vorrang – mit Hidden=true schaltet sie den
// systemweiten Eintrag für diesen Benutzer ab.
var systemAutostart = "/etc/xdg/autostart/pastakeys.desktop"

func autostartPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = filepath.Join(os.Getenv("HOME"), ".config")
	}
	return filepath.Join(dir, "autostart", "pastakeys.desktop")
}

func desktopDisabled(content []byte) bool {
	for _, l := range strings.Split(string(content), "\n") {
		switch strings.TrimSpace(l) {
		case "Hidden=true", "X-GNOME-Autostart-enabled=false":
			return true
		}
	}
	return false
}

func autostartEnabled() bool {
	if b, err := os.ReadFile(autostartPath()); err == nil {
		return !desktopDisabled(b)
	}
	return fileExists(systemAutostart)
}

func setAutostart(on bool) error {
	p := autostartPath()
	system := fileExists(systemAutostart)
	if on == system {
		// Der systemweite Eintrag (oder keiner) passt schon – Benutzerdatei weg.
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		return err
	}
	content := fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=PastaKeys
Comment=Zwischenablage als Tastatureingabe tippen
Exec='%s' daemon
Icon=pastakeys
Terminal=false
X-GNOME-Autostart-enabled=true
`, selfPath())
	if !on {
		content += "Hidden=true\n"
	}
	return os.WriteFile(p, []byte(content), 0644)
}

// ---------------------------------------------------------------------------
// Tray unter GNOME
//
// GNOME zeigt Tray-Symbole nur mit der AppIndicator-Erweiterung. Ubuntu hat sie
// eingeschaltet, Debian installiert sie, schaltet sie aber nicht ein.
// ---------------------------------------------------------------------------

var trayExtensions = []string{
	"ubuntu-appindicators@ubuntu.com",        // Ubuntu und Debian (Paket gnome-shell-extension-appindicator)
	"appindicatorsupport@rgcjonas.gmail.com", // von extensions.gnome.org
}

func extensionInstalled(uuid string) bool {
	dirs := []string{"/usr/share/gnome-shell/extensions", "/usr/local/share/gnome-shell/extensions"}
	if d, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(d, ".local/share/gnome-shell/extensions"))
	}
	for _, d := range dirs {
		if fileExists(filepath.Join(d, uuid, "metadata.json")) {
			return true
		}
	}
	return false
}

// enableExtension schaltet eine Erweiterung ein: sofort über gnome-extensions,
// sonst (z.B. erst nach dem Anmelden installiert) über die Einstellungen –
// dann greift es beim nächsten Anmelden.
func enableExtension(uuid string) error {
	if err := exec.Command("gnome-extensions", "enable", uuid).Run(); err == nil {
		return nil
	}
	cur, err := gsettings("get", "org.gnome.shell", "enabled-extensions")
	if err != nil {
		return err
	}
	list := parseStrv(cur)
	if !slices.Contains(list, uuid) {
		if _, err := gsettings("set", "org.gnome.shell", "enabled-extensions", formatStrv(append(list, uuid))); err != nil {
			return err
		}
	}
	if cur, err := gsettings("get", "org.gnome.shell", "disabled-extensions"); err == nil {
		if l := parseStrv(cur); slices.Contains(l, uuid) {
			l = slices.DeleteFunc(l, func(s string) bool { return s == uuid })
			_, _ = gsettings("set", "org.gnome.shell", "disabled-extensions", formatStrv(l))
		}
	}
	return nil
}

func (d *daemon) ensureTrayHost() {
	if trayHostPresent() {
		return
	}
	enabled := false
	for _, uuid := range trayExtensions {
		if !extensionInstalled(uuid) {
			continue
		}
		if err := enableExtension(uuid); err != nil {
			logf("Erweiterung %s: %v", uuid, err)
			continue
		}
		logf("Erweiterung %s eingeschaltet", uuid)
		enabled = true
		break
	}
	if !enabled {
		d.notify("Kein Tray-Symbol", "Dafür fehlt die GNOME-Erweiterung: sudo apt install gnome-shell-extension-appindicator – danach ab- und wieder anmelden.")
		return
	}
	time.Sleep(2 * time.Second)
	if !trayHostPresent() {
		d.notify("Tray-Symbol nach dem nächsten Anmelden",
			"Die GNOME-Erweiterung „AppIndicator“ wurde eingeschaltet. Bis dahin geht alles über die Tastenkombination und das Startmenü.")
	}
}
