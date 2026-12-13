package main

// Windows-Seite der Plattform-Schnittstelle (siehe platform.go). Tippen:
// input_windows.go, Zwischenablage: clipboard_windows.go, Hotkeys:
// hotkey_windows.go, Autostart: autostart_windows.go, Oberfläche: ui_windows.go,
// settings_windows.go, about_windows.go.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

// runtimeDir: %LOCALAPPDATA%\PastaKeys – Socket und Log, nur für den Benutzer lesbar.
func runtimeDir() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	dir = filepath.Join(dir, "PastaKeys")
	_ = os.MkdirAll(dir, 0700)
	return dir
}

func logPath() string { return filepath.Join(runtimeDir(), "pastakeys.log") }

// redirectStderr: auch Absturzmeldungen der Go-Laufzeit landen im Log.
func redirectStderr(f *os.File) {
	const stdErrorHandle = ^uintptr(11) // STD_ERROR_HANDLE = (DWORD)-12
	procSetStdHandle.Call(stdErrorHandle, f.Fd())
}

func spawnDaemon() error {
	cmd := exec.Command(selfPath(), "daemon")
	const detachedProcess, newProcessGroup = 0x00000008, 0x00000200
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: detachedProcess | newProcessGroup, HideWindow: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// allowForeground: Windows lässt nur das Programm, mit dem der Benutzer gerade
// arbeitet, ein Fenster nach vorne holen. Das ist hier der Kommandozeilen-Aufruf
// (z.B. aus dem Startmenü) – er gibt das Recht an das laufende Hauptprogramm weiter.
func allowForeground() {
	const asfwAny = ^uintptr(0) // ASFW_ANY = (DWORD)-1
	procAllowSetForegroundWindow.Call(asfwAny)
}

// prepareConsole: Die .exe ist ein Windows-Programm ohne Konsolenfenster (damit
// beim Start kein schwarzes Fenster aufblitzt). Für "pastakeys version" u.ä.
// schreibt sie deshalb ins Konsolenfenster, aus dem sie gestartet wurde.
func prepareConsole() {
	if os.Stdout != nil {
		if t, err := syscall.GetFileType(syscall.Handle(os.Stdout.Fd())); err == nil && t != 0 {
			return // Ausgabe ist umgeleitet (Pipe/Datei) oder schon eine Konsole
		}
	}
	const attachParentProcess = ^uintptr(0) // (DWORD)-1
	if r, _, _ := procAttachConsole.Call(attachParentProcess); r == 0 {
		return
	}
	if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout, os.Stderr = f, f
		fmt.Fprintln(f) // die Eingabeaufforderung steht schon da – neue Zeile
	}
}

// openWithDefaultApp öffnet eine Datei im zugeordneten Programm (ShellExecute
// braucht COM im aufrufenden Thread).
func openWithDefaultApp(p string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const coinitApartmentThreaded, coinitDisableOLE1DDE = 0x2, 0x4
	if hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded|coinitDisableOLE1DDE); int32(hr) >= 0 {
		defer procCoUninitialize.Call()
	}
	r, _, _ := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(w16("open"))), uintptr(unsafe.Pointer(w16(p))), 0, 0, swShowNormal)
	if r > 32 {
		return nil
	}
	// Ohne Zuordnung für .log: Editor nehmen.
	if err := exec.Command("notepad.exe", p).Start(); err != nil {
		return fmt.Errorf("ShellExecute %d, Editor: %v", r, err)
	}
	return nil
}

// notifySend: Fehlermeldung, wenn das Hauptprogramm nicht läuft bzw. nicht startet.
func notifySend(msg string) {
	fmt.Fprintln(os.Stderr, "PastaKeys:", msg)
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(w16(msg))), uintptr(unsafe.Pointer(w16("PastaKeys"))),
		mbOK|mbIconError|mbSetFg|mbTopmost)
}

// statusText ist die Zeile unten im Einstellungsfenster.
func (d *daemon) statusText() (string, bool) {
	if r, _, _ := procGetSystemMetrics.Call(smRemoteSession); r != 0 {
		return "Remote-Sitzung (RDP): Getippt wird direkt in diese Sitzung.", true
	}
	return "Virtuelle Tastatur (Windows SendInput) ist verfügbar.", true
}

// ensureTrayHost: Windows hat immer einen Infobereich.
func (d *daemon) ensureTrayHost() {}
