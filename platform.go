package main

// Plattform-Schnittstelle
//
// main.go, config.go, layout.go, settings.go und icons.go gelten für alle
// Betriebssysteme. Alles andere liefert jede Plattform in eigenen Dateien
// (*_linux.go/.c bzw. *_windows.go – Go übersetzt nur die passenden):
//
//	runtimeDir() string                    Ordner für den Socket (pastakeys.sock)
//	logPath() string                       Logdatei ("" = keine)
//	redirectStderr(f *os.File)             auch Ausgaben außerhalb von Go ins Log
//	spawnDaemon() error                    Hauptprogramm im Hintergrund starten
//	allowForeground()                      dem Hauptprogramm erlauben, ein Fenster nach vorne zu holen
//	prepareConsole()                       Textausgabe der Kommandozeile möglich machen
//	openWithDefaultApp(p string) error     Datei im Standardprogramm öffnen
//	notifySend(msg string)                 Fehlermeldung, wenn das Hauptprogramm nicht läuft
//	readClipboard() (string, error), clearClipboard()
//	setAutostart(on bool) error, autostartEnabled() bool
//
//	setHotkey(c Config) error              Tastenkombination fürs Tippen setzen
//	initAbortHotkey() error                Abbruch-Kombination vorbereiten (beim Start)
//	setAbortHotkey(on bool) error          Strg+C = Abbruch ein/aus (nur während des Tippens)
//	reservedHotkey(c Config) error         vom Betriebssystem belegte Kombinationen
//	superLabel, terminalPasteHint          Texte
//
//	type vkbd struct{ hold time.Duration; … } mit
//	  emit(typ, code uint16, val int32) error, syn() error, Close()
//	(d *daemon) keyboard() (kb *vkbd, fresh bool, done func(), err error)
//	checkTarget() error                    nimmt das Fenster vorne die Tasten an?
//	(d *daemon) statusText() (string, bool)  Statuszeile im Einstellungsfenster
//	(d *daemon) ensureTrayHost()           sorgt beim Start dafür, dass das Tray-Symbol sichtbar ist
//
//	Oberfläche (nur im UI-Hauptthread, aus Goroutinen über uiDo):
//	uiInit(d) error, uiRun(), uiQuit(), uiDo(func()),
//	uiTraySet(s state, text string), uiTraySetTypeLabel(cfg),
//	uiSettingsShow(cfg, status string, ok bool), uiMessage(isError bool, title, text string),
//	uiNotify(summary, body string, transient bool), uiNotifyCloseTransient(), uiShowAbout()

import (
	"os"
	"path/filepath"
)

func selfPath() string {
	p, err := os.Executable()
	if err != nil {
		return "pastakeys"
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
