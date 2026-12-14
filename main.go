// PastaKeys – tippt den Inhalt der Zwischenablage als echte Tastatureingaben,
// z.B. Passwörter in die Proxmox-noVNC- oder vCenter-Konsole.
//
// Läuft als Hintergrundprogramm mit Tray-Symbol (GNOME-Leiste bzw. Windows-
// Infobereich). Was je Betriebssystem verschieden ist, steht in den Dateien
// *_linux.* und *_windows.*; die Schnittstelle dazwischen beschreibt platform.go.
//
//	grau   = bereit
//	orange = Vorlauf (gleich geht's los)
//	rot    = tippt gerade
//
// Aufrufe:
//
//	pastakeys            Einstellungen öffnen (startet das Programm bei Bedarf)
//	pastakeys daemon     nur im Hintergrund starten (Autostart)
//	pastakeys trigger    Tippen starten bzw. laufendes Tippen abbrechen (Hotkey)
//	pastakeys abort      laufendes Tippen abbrechen (Strg+C während des Tippens)
//	pastakeys quit       Programm beenden
//	pastakeys about      „Über PastaKeys“ anzeigen
//	pastakeys licenses   Lizenztexte ausgeben (PastaKeys und Go)
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// version setzt build-deb.sh beim Bauen (-ldflags "-X main.version=…").
var version = "dev"

// Angaben für „Über PastaKeys“ (beide Systeme), auch für die Versionsangaben der
// Windows-.exe (tools/winres) und das Homepage-Feld im .deb. appWebsite leer = keine Website.
const (
	appAuthor    = "Daniel Herbst"
	appAssistant = "Claude Code (Anthropic)"
	appCopyright = "© 2026 Daniel Herbst"
	appWebsite   = "https://le-forge.de/software/pastakeys/"
	appComment   = "Tippt die Zwischenablage als echte Tastatureingaben – für Fernkonsolen wie Proxmox noVNC oder vCenter, in die man nicht einfügen kann."
	// Lizenz wie in der Datei LICENSE (MIT mit Commons Clause), kurz erklärt
	appLicenseName = "MIT mit Commons Clause"
	appLicense     = "PastaKeys steht unter der MIT-Lizenz mit Commons Clause (Datei LICENSE).\n\n" +
		"Erlaubt: kostenlos nutzen, ändern und weitergeben – privat und in Firmen.\n" +
		"Nicht erlaubt: die Software verkaufen oder kostenpflichtige Dienste anbieten, die im Wesentlichen auf ihr beruhen (z.B. Hosting, Anpassung, Support).\n\n" +
		"Die Software wird ohne jede Gewährleistung bereitgestellt."
)

// sockPath: Unix-Socket, über den "pastakeys trigger/quit/…" mit dem laufenden
// Programm spricht (Windows kann das seit Windows 10 1803 auch).
func sockPath() string { return filepath.Join(runtimeDir(), "pastakeys.sock") }

// sendCmd schickt einen Befehl an das laufende Programm.
func sendCmd(cmd string) error {
	c, err := net.DialTimeout("unix", sockPath(), 500*time.Millisecond)
	if err != nil {
		return err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := fmt.Fprintln(c, cmd); err != nil {
		return err
	}
	resp, err := bufio.NewReader(c).ReadString('\n')
	if err != nil {
		return err
	}
	if strings.TrimSpace(resp) != "ok" {
		return errors.New(strings.TrimSpace(resp))
	}
	return nil
}

func usage() {
	fmt.Fprint(os.Stderr, `PastaKeys `+version+` – Zwischenablage als Tastatureingabe tippen

  pastakeys            Einstellungen öffnen (startet das Programm bei Bedarf)
  pastakeys daemon     nur im Hintergrund starten (Tray-Symbol)
  pastakeys trigger    Tippen starten / laufendes Tippen abbrechen
  pastakeys abort      laufendes Tippen abbrechen
  pastakeys quit       Programm beenden
  pastakeys about      „Über PastaKeys“ anzeigen
  pastakeys licenses   Lizenztexte ausgeben (PastaKeys und Go)
  pastakeys version    Version anzeigen
`)
}

func main() {
	cmd := "settings"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	switch cmd {
	case "settings":
		allowForeground()
		if sendCmd("settings") == nil {
			return
		}
		runDaemon(true)
	case "daemon":
		if sendCmd("ping") == nil {
			return
		}
		runDaemon(false)
	case "trigger", "toggle":
		if sendCmd("toggle") == nil {
			return
		}
		// Programm läuft nicht -> im Hintergrund starten und erneut versuchen.
		if err := spawnDaemon(); err != nil {
			notifySend("PastaKeys konnte nicht gestartet werden: " + err.Error())
			os.Exit(1)
		}
		for i := 0; i < 50; i++ {
			time.Sleep(100 * time.Millisecond)
			if sendCmd("toggle") == nil {
				return
			}
		}
		notifySend("PastaKeys reagiert nicht")
		os.Exit(1)
	case "abort":
		if sendCmd("abort") != nil {
			// Programm läuft nicht (mehr) -> Strg+C wieder freigeben.
			_ = setAbortHotkey(false)
		}
	case "quit":
		_ = sendCmd("quit")
	case "icon": // für install.sh/build-win.ps1: App-Symbol als SVG ausgeben
		prepareConsole()
		os.Stdout.Write(appIconSVG())
	case "about":
		allowForeground()
		if sendCmd("about") != nil {
			prepareConsole()
			fmt.Fprintln(os.Stderr, "PastaKeys läuft nicht")
			os.Exit(1)
		}
	case "licenses", "--licenses":
		prepareConsole()
		fmt.Print(licenseTexts())
	case "version", "--version":
		prepareConsole()
		fmt.Println(version)
	case "-h", "--help", "help":
		prepareConsole()
		usage()
	default:
		prepareConsole()
		usage()
		os.Exit(2)
	}
}

// ---------------------------------------------------------------------------
// Daemon
// ---------------------------------------------------------------------------

type state int

const (
	stIdle state = iota
	stCountdown
	stTyping
)

var errAborted = errors.New("abgebrochen")

// errPortalAsked (nur Linux, portal_linux.go): GNOME hat gerade um Erlaubnis
// gefragt. Getippt wird dann nicht – der Dialog hatte den Fokus, der Text könnte
// im falschen Fenster landen.
var errPortalAsked = errors.New("Freigabe erteilt – bitte die Tastenkombination noch einmal drücken")

// untypableError: Text enthält Zeichen, die im Layout nicht tippbar sind. Die
// Meldung nennt Anzahl und Positionen – sie wird angezeigt, aber nicht geloggt.
type untypableError struct{ msg string }

func (e *untypableError) Error() string { return e.msg }

// theDaemon ist das laufende Programm (für die Callbacks aus der GTK-Oberfläche).
var theDaemon *daemon

type daemon struct {
	mu     sync.Mutex
	cfg    Config
	cancel context.CancelFunc // != nil, solange getippt wird
	kb     *vkbd
}

func (d *daemon) config() Config {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.cfg
}

func listenSocket() (net.Listener, error) {
	p := sockPath()
	if ln, err := net.Listen("unix", p); err == nil {
		os.Chmod(p, 0600)
		return ln, nil
	}
	if c, err := net.DialTimeout("unix", p, 300*time.Millisecond); err == nil {
		c.Close()
		return nil, errors.New("PastaKeys läuft bereits")
	}
	os.Remove(p) // verwaiste Socket-Datei
	ln, err := net.Listen("unix", p)
	if err == nil {
		os.Chmod(p, 0600)
	}
	return ln, err
}

// openLog zeigt das Log im Standardprogramm für Textdateien.
func (d *daemon) openLog() {
	p := logPath()
	if p == "" {
		d.notify("Log", "Kein Cache-Verzeichnis gefunden.")
		return
	}
	if err := openWithDefaultApp(p); err != nil {
		d.notify("Log lässt sich nicht öffnen", err.Error()+" – Datei: "+p)
	}
}

func setupLog() {
	p := logPath()
	if p == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(p), 0700) // bei frischen Konten gibt es ~/.cache evtl. noch nicht
	if f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600); err == nil {
		os.Stderr = f
		redirectStderr(f) // auch Ausgaben außerhalb von Go (GTK/C, Abstürze) ins Log
	}
}

func logf(format string, a ...any) {
	fmt.Fprintf(os.Stderr, time.Now().Format("15:04:05 ")+format+"\n", a...)
}

func runDaemon(showSettings bool) {
	setupLog()
	ln, err := listenSocket()
	if err != nil {
		notifySend(err.Error())
		os.Exit(1)
	}

	d := &daemon{cfg: loadConfig()}
	theDaemon = d
	if err := uiInit(d); err != nil {
		notifySend("Oberfläche: " + err.Error())
		os.Exit(1)
	}

	go d.serve(ln)
	go func() {
		cfg := d.config()
		if err := setHotkey(cfg); err != nil {
			logf("Hotkey: %v", err)
			d.notify("Tastenkombination nicht gesetzt", err.Error())
		}
		if err := initAbortHotkey(); err != nil {
			logf("Abbruch-Hotkey: %v", err)
		}
		d.ensureTrayHost()
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sig
		uiDo(uiQuit)
	}()

	if showSettings {
		d.showSettings()
	}
	uiRun() // läuft bis "Beenden", "pastakeys quit" oder SIGTERM

	d.abort()
	_ = setAbortHotkey(false)
	ln.Close()
	os.Remove(sockPath())
	d.mu.Lock()
	if d.kb != nil {
		d.kb.Close()
	}
	d.mu.Unlock()
}

// showSettings öffnet das Einstellungsfenster (nur im UI-Hauptthread aufrufen).
func (d *daemon) showSettings() {
	status, ok := d.statusText()
	uiSettingsShow(d.config(), status, ok)
}

func (d *daemon) setState(s state, text string) {
	uiDo(func() { uiTraySet(s, text) })
}

// notify zeigt eine Meldung (summary = fette Überschrift, body = Text) und
// schreibt sie ins Log.
func (d *daemon) notify(summary, body string) { d.notifyEx(summary, body, summary+": "+body, false) }

// notifyEx: logLine ist das, was ins Log kommt. Meldungen zum getippten Text
// zeigen auf dem Bildschirm Zeichenzahl oder Positionen – ins Log gehört davon
// nichts, sonst stünde dort z.B. die Länge eines Passworts.
func (d *daemon) notifyEx(summary, body, logLine string, transient bool) {
	logf("%s", logLine)
	uiDo(func() { uiNotify(summary, body, transient) })
}

func (d *daemon) applyConfig(nc Config, autostart bool) (err error) {
	defer func() {
		if err != nil {
			logf("Speichern: %v", err)
		}
	}()
	// Erst den Hotkey setzen: schlägt das fehl, bleibt die alte Konfiguration
	// gespeichert und passt weiter zu dem, was GNOME/Windows tatsächlich kennt.
	if err := setHotkey(nc); err != nil {
		_ = setHotkey(d.config())
		return fmt.Errorf("Tastenkombination setzen: %w", err)
	}
	if err := nc.save(); err != nil {
		return fmt.Errorf("Konfiguration speichern: %w", err)
	}
	if err := setAutostart(autostart); err != nil {
		return fmt.Errorf("Autostart: %w", err)
	}
	d.mu.Lock()
	d.cfg = nc
	d.mu.Unlock()
	uiDo(func() { uiTraySetTypeLabel(nc) })
	return nil
}

// serve nimmt Befehle von "pastakeys trigger/abort/…" entgegen.
func (d *daemon) serve(ln net.Listener) {
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go func(c net.Conn) {
			defer c.Close()
			c.SetDeadline(time.Now().Add(2 * time.Second))
			line, _ := bufio.NewReader(c).ReadString('\n')
			switch strings.TrimSpace(line) {
			case "toggle":
				d.toggle()
			case "type":
				d.start()
			case "abort":
				d.abort()
			case "settings":
				uiDo(d.showSettings)
			case "about":
				uiDo(uiShowAbout)
			case "quit":
				uiDo(uiQuit)
			case "ping":
			default:
				fmt.Fprintln(c, "unbekannter Befehl")
				return
			}
			fmt.Fprintln(c, "ok")
		}(c)
	}
}

func (d *daemon) toggle() {
	d.mu.Lock()
	busy := d.cancel != nil
	d.mu.Unlock()
	if busy {
		d.abort()
	} else {
		d.start()
	}
}

func (d *daemon) abort() {
	d.mu.Lock()
	if d.cancel != nil {
		d.cancel()
	}
	d.mu.Unlock()
}

func (d *daemon) start() {
	d.mu.Lock()
	if d.cancel != nil {
		d.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	cfg := d.cfg
	d.mu.Unlock()

	go func() {
		logf("Tippen angefordert")
		typed, total, err := d.job(ctx, cfg)
		d.mu.Lock()
		d.cancel = nil
		d.mu.Unlock()
		cancel()
		d.setState(stIdle, "Bereit")
		switch {
		case errors.Is(err, errAborted):
			d.notifyEx("Abgebrochen", fmt.Sprintf("%d von %d Zeichen getippt", typed, total), "Abgebrochen", false)
		case errors.As(err, new(*untypableError)):
			d.notifyEx("Nicht getippt", err.Error(), "Nicht getippt: Zeichen im gewählten Layout nicht tippbar", false)
		case errors.Is(err, errPortalAsked):
			d.notify("Freigabe erteilt", "Bitte die Tastenkombination noch einmal drücken.")
		case err != nil:
			d.notify("Nicht getippt", err.Error())
		default:
			logf("fertig")
		}
	}()
}

func sleepCtx(ctx context.Context, dur time.Duration) bool {
	t := time.NewTimer(dur)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func (d *daemon) job(ctx context.Context, cfg Config) (typed, total int, err error) {
	layout, err := buildLayout(cfg.Layout)
	if err != nil {
		return 0, 0, err
	}
	text, err := readClipboard()
	if err != nil {
		return 0, 0, fmt.Errorf("Zwischenablage nicht lesbar: %w", err)
	}
	text = strings.TrimRight(strings.ReplaceAll(text, "\r\n", "\n"), "\r\n")
	if text == "" {
		return 0, 0, errors.New("Zwischenablage ist leer")
	}
	strokes, bad := toStrokes(text, layout)
	total = len(strokes)
	if len(bad) > 0 {
		pos := make([]string, len(bad))
		for i, p := range bad {
			pos[i] = fmt.Sprint(p)
		}
		return 0, total, &untypableError{fmt.Sprintf("%d Zeichen sind im Layout %q nicht tippbar (Position %s)",
			len(bad), cfg.Layout, strings.Join(pos, ", "))}
	}

	kb, fresh, done, err := d.keyboard()
	if err != nil {
		return 0, total, err
	}
	defer done()
	kb.hold = time.Duration(cfg.HoldMs) * time.Millisecond

	if cfg.AbortCtrlC {
		if err := setAbortHotkey(true); err != nil {
			logf("Strg+C-Abbruch: %v", err)
		}
		defer setAbortHotkey(false)
	}

	wait := time.Duration(cfg.WaitMs) * time.Millisecond
	if fresh && wait < 500*time.Millisecond {
		wait = 500 * time.Millisecond // neues Gerät braucht einen Moment
	}
	if cfg.Notifications {
		hint := ""
		if cfg.AbortCtrlC {
			hint = " – Abbruch mit Strg+C"
		}
		secs := strings.Replace(strconv.FormatFloat(wait.Seconds(), 'f', -1, 64), ".", ",", 1)
		title := "Eingabe beginnt in " + secs + " s"
		d.notifyEx(title, fmt.Sprintf("%d Zeichen%s", total, hint), title, true)
	}

	// Vorlauf mit Countdown im Tray-Menü
	end := time.Now().Add(wait)
	for left := time.Until(end); left > 0; left = time.Until(end) {
		d.setState(stCountdown, fmt.Sprintf("Start in %.1f s …", left.Seconds()))
		if !sleepCtx(ctx, min(left, 500*time.Millisecond)) {
			return 0, total, errAborted
		}
	}

	// Kann das Fenster, das jetzt vorne ist, überhaupt Tasten bekommen?
	if err := checkTarget(); err != nil {
		return 0, total, err
	}

	uiDo(uiNotifyCloseTransient) // Countdown-Meldung weg, sobald getippt wird
	d.setState(stTyping, fmt.Sprintf("Tippe %d Zeichen …", total))
	defer kb.releaseMods()
	for _, s := range strokes {
		if ctx.Err() != nil {
			return typed, total, errAborted
		}
		if err := kb.typeStroke(s, cfg.DeadKeySpace); err != nil {
			return typed, total, fmt.Errorf("Fehler beim Tippen: %w", err)
		}
		typed++
		if !sleepCtx(ctx, time.Duration(cfg.DelayMs)*time.Millisecond) {
			return typed, total, errAborted
		}
	}
	if cfg.PressEnter {
		kb.tap(keyEnter, nil)
	}
	time.Sleep(100 * time.Millisecond)
	if cfg.ClearClipboard {
		clearClipboard()
	}
	return typed, total, nil
}
