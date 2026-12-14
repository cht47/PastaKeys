<p align="center">
  <img src="docs/pastakeys.svg" width="128" alt="PastaKeys-Symbol: Tastatur mit Spaghetti">
</p>

<h1 align="center">PastaKeys</h1>

<p align="center">
  <b>Tippt die Zwischenablage als echte Tastatureingaben</b> – für Fernkonsolen wie
  Proxmox noVNC oder vCenter, in die man nicht einfügen kann.
</p>

<p align="center">
  <a href="https://le-forge.de/software/pastakeys/">Website</a> ·
  <a href="https://github.com/cht47/PastaKeys/releases/latest">Download</a>
</p>

---

Du hast ein langes Passwort in der Zwischenablage, aber die Web-Konsole einer VM
nimmt kein Einfügen an? PastaKeys tippt den Text für dich ab, Zeichen für Zeichen,
über eine virtuelle Tastatur. Für die Konsole sieht das aus, als würdest du selbst
tippen.

Läuft unter **GNOME** auf **Ubuntu** und **Debian** (Wayland und X11) sowie unter
**Windows 10/11**.

<p align="center">
  <img src="docs/einstellungen.png" width="440" alt="Einstellungsfenster">
  &nbsp;
  <img src="docs/ueber.png" width="400" alt="Über PastaKeys">
</p>

## Funktionen

- **Echte Tastendrücke** über `/dev/uinput` (Linux) bzw. `SendInput` mit Scancodes
  (Windows) – funktioniert überall, wo eine Tastatur funktioniert, auch unter Wayland.
- **Tastenkombination** (Standard: <kbd>Strg</kbd>+<kbd>Shift</kbd>+<kbd>V</kbd>)
  oder Klick im Tray-Menü.
- **Vorlaufzeit mit Countdown** – Zeit, um in die Konsole zu klicken.
  Das Tray-Symbol zeigt den Zustand: grau = bereit, orange = gleich geht's los,
  rot = tippt gerade.
- **Abbruch jederzeit** mit <kbd>Strg</kbd>+<kbd>C</kbd> oder per Tray-Menü.
- **Deutsches (QWERTZ) und US-Layout**, inklusive Umlauten, `@ € { } [ ] \ | ~` und
  Tottasten (^ ´ \`).
- Prüft **vor** dem Tippen, ob alle Zeichen tippbar sind – kein halb getipptes Passwort.
- Leert auf Wunsch die Zwischenablage danach, drückt optional am Ende Enter.
- Einstellbare Geschwindigkeit für langsame Konsolen.
- Kein Internet, keine Telemetrie, keine fremden Go-Module – nur Go-Standardbibliothek
  und Systembibliotheken (unter Linux GTK3 und AppIndicator, unter Windows nur Windows
  selbst).

## Installation unter Linux

Das fertige Paket (`pastakeys_<version>_amd64.deb`) braucht nichts zu bauen:

```bash
sudo apt install ./pastakeys_1.1.2_amd64.deb
```

apt holt alle Abhängigkeiten automatisch. Danach **Startmenü → PastaKeys** öffnen –
ab dem nächsten Anmelden startet PastaKeys automatisch.

> **Einmal ab- und wieder anmelden**, falls das Tippen nicht sofort geht: Dann ist die
> Freigabe für `/dev/uinput` aktiv. Unter Debian schaltet PastaKeys beim ersten Start
> die GNOME-Erweiterung für Tray-Symbole ein; das Symbol erscheint dort ebenfalls erst
> nach dem nächsten Anmelden.
>
> Meldet PastaKeys danach immer noch „/dev/uinput ist nicht beschreibbar“, zeigt
> `getfacl /dev/uinput`, ob die Freigabe da ist (dort muss eine Zeile `user:<name>:rw-`
> stehen). Die Freigabe gilt nur für die lokal am Rechner angemeldete Sitzung.

### Über Remote Desktop (RDP)

Ist man per GNOME Remote Desktop auf dem Rechner angemeldet (z.B. auf einem
Sprungserver), tippt PastaKeys nicht über `/dev/uinput` – diese Tastatur hinge am
lokalen Bildschirm des Rechners. Stattdessen gehen die Tastendrücke über die
GNOME-Fernsteuerung (RemoteDesktop-Portal) direkt in die eigene Sitzung. PastaKeys
erkennt das selbst; im Einstellungsfenster steht dann „Remote-Sitzung“.

Beim **ersten Tippen fragt GNOME einmal um Erlaubnis** („Fernsteuerung erlauben“).
Nach dem Bestätigen die Tastenkombination noch einmal drücken – beim ersten Mal wird
bewusst nichts getippt, weil der Dialog den Fokus hatte. Die Erlaubnis merkt sich
GNOME; während des Tippens zeigt die obere Leiste kurz das Fernsteuerungs-Symbol.

Getestet auf Debian 12 und 13 sowie Ubuntu 24.04 und 26.04 (amd64).

**Update:** neues Paket genauso mit `sudo apt install ./pastakeys_<neu>_amd64.deb`
installieren (das App Center kann lokale Pakete nicht aktualisieren), danach im Tray
**Beenden** und PastaKeys neu starten.

**Entfernen:** `sudo apt remove pastakeys` (mit `purge` statt `remove` auch der
Autostart-Eintrag). Deine Einstellungen liegen in `~/.config/pastakeys/`.

## Installation unter Windows

Windows 10 (ab Version 1803) oder 11, 64 Bit. Beide Varianten brauchen keine
Administratorrechte:

- **Installer** `PastaKeys-Setup-<version>.exe` – installiert nach
  `%LOCALAPPDATA%\Programs\PastaKeys`, legt den Startmenü-Eintrag und (abwählbar) den
  Autostart an. Ein Update installiert man genauso darüber; entfernen unter
  *Einstellungen → Apps*.
- **Einzelne Datei** `pastakeys_<version>_windows_amd64.exe` – ohne Installation
  starten, z.B. aus einem eigenen Ordner. Den Autostart schaltet man in den
  Einstellungen ein; er merkt sich, wo die Datei liegt.

> Die .exe ist nicht signiert. Beim ersten Start meldet Windows deshalb eventuell
> „Der Computer wurde durch Windows geschützt“ – dann **Weitere Informationen →
> Trotzdem ausführen**.

Das Symbol erscheint im Infobereich der Taskleiste. Windows 11 legt neue Symbole erst
hinter den Pfeil **˄** – von dort lässt es sich in die Taskleiste ziehen. Einstellungen
liegen in `%APPDATA%\pastakeys\`, das Log in `%LOCALAPPDATA%\PastaKeys\pastakeys.log`.

**Über Remote Desktop:** Läuft PastaKeys auf dem Sprungserver (also in der
RDP-Sitzung), tippt es direkt in diese Sitzung – anders als unter Linux ist dafür
nichts freizugeben. Läuft es lokal und das Ziel liegt in einem RDP-Fenster, reicht der
RDP-Client die Tasten weiter. Hat der Client im Vollbild die Tastatur ganz übernommen,
kommt der Hotkey unter Umständen nicht bei PastaKeys an; dann über das Tray-Menü
starten und während der Vorlaufzeit ins RDP-Fenster klicken.

## Bedienung

1. Text kopieren (z.B. das Passwort aus dem Passwortmanager).
2. In das Konsolenfenster klicken.
3. <kbd>Strg</kbd>+<kbd>Shift</kbd>+<kbd>V</kbd> drücken und **loslassen**.
4. Nach der Vorlaufzeit (Standard 3 s) tippt PastaKeys los.

Abbrechen: <kbd>Strg</kbd>+<kbd>C</kbd> (nur während PastaKeys tippt belegt), den
Hotkey erneut drücken oder im Tray-Menü „Tippen abbrechen“.

### Kommandozeile

Unter Windows heißt das Programm `pastakeys.exe`; die Tastenkombination braucht dort
keine Kommandozeile, die Befehle gehen aber genauso.

| Befehl | Wirkung |
|---|---|
| `pastakeys` | Einstellungen öffnen (startet PastaKeys bei Bedarf) |
| `pastakeys daemon` | nur im Hintergrund starten (Autostart) |
| `pastakeys trigger` | Tippen starten bzw. laufendes Tippen abbrechen |
| `pastakeys abort` | laufendes Tippen abbrechen |
| `pastakeys about` | „Über PastaKeys“ anzeigen |
| `pastakeys licenses` | Lizenztexte ausgeben (PastaKeys und Go) |
| `pastakeys quit` | beenden |
| `pastakeys version` | Version anzeigen |

## Tipps & Fehlerbehebung

**Falsche Zeichen kommen an** – Das eingestellte Tastaturlayout muss zu dem deines
Desktops passen (PastaKeys drückt Tasten, GNOME bzw. Windows macht daraus Zeichen). Bei Konsolen,
die Tastencodes statt Zeichen übertragen (z.B. VMware), muss zusätzlich das Layout in
der VM dazu passen.

**Zeichen gehen verloren** – „Pause je Zeichen“ und/oder „Haltezeit je Taste“ in den
Einstellungen erhöhen; manche Konsolen verschlucken zu schnelle Eingaben.

**Kein Tray-Symbol** – Unter GNOME braucht es die Erweiterung „AppIndicator“
(`gnome-shell-extension-appindicator`, wird mit dem Paket empfohlen und installiert).
Nach dem Einschalten einmal neu anmelden.

**Hotkey reagiert nicht (Linux)** – Die Tastenkombination steht in den GNOME-Einstellungen
unter *Tastatur → Tastenkombinationen → Eigene Tastenkombinationen* als
„PastaKeys – Zwischenablage tippen“. Ist sie dort doppelt belegt, in PastaKeys eine
andere wählen.

**Strg+Shift+V im Terminal** – Mit dem Standard-Hotkey fügt das Terminal mit
Strg+Shift+V nicht mehr ein (Rechtsklick → Einfügen geht weiter, unter Windows auch
Strg+V). Browser nutzen Strg+Shift+V für „als Text einfügen“. Wen das stört, wählt
z.B. <kbd>Strg</kbd>+<kbd>Super</kbd>+<kbd>V</kbd> (unter Windows
<kbd>Strg</kbd>+<kbd>Win</kbd>+<kbd>V</kbd>).

**Kein Countdown-Hinweis** – GNOME und Windows zeigen keine Benachrichtigungen,
solange ein Fenster im Vollbild ist oder „Nicht stören“ an ist.

**Windows: Es wird nichts getippt** – In Fenster von Programmen, die als Administrator
laufen (z.B. eine Admin-PowerShell), lässt Windows keine simulierten Tastendrücke zu.
PastaKeys erkennt das und meldet es; Abhilfe ist, PastaKeys ebenfalls als
Administrator zu starten. Bei gesperrtem Bildschirm oder offener
Benutzerkontensteuerung geht ebenfalls nichts.

**Windows: Zwischenablageverlauf** – „Zwischenablage leeren“ leert nur die aktuelle
Zwischenablage. Sind der Verlauf (<kbd>Win</kbd>+<kbd>V</kbd>) oder die
Synchronisierung eingeschaltet, steht das Passwort dort noch. Passwortmanager wie
KeePassXC schließen ihre Einträge davon meist selbst aus.

**Windows: Tastenkombination belegt** – Dann hat ein anderes Programm sie schon
angemeldet; in PastaKeys eine andere wählen. Windows-Taste + Buchstabe ist fast immer
von Windows selbst belegt.

**Log:** Tray-Menü → „Log öffnen“ (Linux: `~/.cache/pastakeys.log`, Windows:
`%LOCALAPPDATA%\PastaKeys\pastakeys.log`) – enthält nur Status und Fehler, nie den
getippten Text, seine Länge oder einzelne Zeichen. PastaKeys liest selbst keine
Tastatureingaben.

## Selbst bauen

Linux- und Windows-Version kommen aus demselben Quellcode. Go übersetzt anhand der
Dateiendung nur, was zum Ziel gehört (`*_linux.*` bzw. `*_windows.*`) – im .deb steckt
also kein Windows-Code und in der .exe kein GTK.

### Linux

Einmalig die Build-Pakete installieren (Go ≥ 1.22):

```bash
sudo apt install golang-go gcc pkg-config libgtk-3-dev libayatana-appindicator3-dev
```

Paket bauen – die Version steht in der Datei [`VERSION`](VERSION):

```bash
./build-deb.sh            # → dist/pastakeys_<VERSION>_amd64.deb
./test-deb.sh             # optional: Paket in Debian-/Ubuntu-Containern testen (podman)
```

Für ein Update die Nummer in `VERSION` erhöhen und neu bauen. Den Maintainer im Paket
setzt `MAINTAINER="Name <mail>" ./build-deb.sh`.

**Zum Entwickeln** baut `./install.sh` direkt aus dem Quellcode nach `~/.local/bin`
(nicht zusammen mit dem .deb-Paket auf demselben Rechner verwenden). Tests:

```bash
go vet ./... && go test ./...
```

### Windows

Nötig ist nur Go ≥ 1.22 – kein C-Compiler. Für den Installer zusätzlich
[Inno Setup 6](https://jrsoftware.org/isinfo.php) (`winget install JRSoftware.InnoSetup`);
ohne Inno Setup entsteht nur die .exe.

```powershell
.\build-win.ps1           # → dist\pastakeys_<VERSION>_windows_amd64.exe (+ dist\PastaKeys-Setup-<VERSION>.exe)
```

Will PowerShell das Skript nicht ausführen: `powershell -ExecutionPolicy Bypass -File .\build-win.ps1`.

Die .exe lässt sich auch unter Linux bauen (ohne Installer):

```bash
go run ./tools/winres -version "$(cat VERSION)" -o rsrc_windows_amd64.syso
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w -H windowsgui -X main.version=$(cat VERSION)" -o dist/pastakeys.exe .
rm rsrc_windows_amd64.syso
```

## Wie es funktioniert

- **Tippen:** PastaKeys legt über `/dev/uinput` eine virtuelle Tastatur im Kernel an.
  Eine udev-Regel gibt sie dem angemeldeten Benutzer frei (`uaccess`) – kein root nötig.
  In Remote-Sitzungen nimmt es stattdessen das RemoteDesktop-Portal
  (`org.freedesktop.portal.RemoteDesktop`, `NotifyKeyboardKeycode`) über D-Bus.
- **Hotkey:** Programme dürfen unter Wayland keine globalen Tastenkürzel abgreifen.
  PastaKeys legt deshalb eine eigene GNOME-Tastenkombination an, die
  `pastakeys trigger` aufruft; das spricht über einen Unix-Socket mit dem laufenden
  Programm.
- **Oberfläche:** GTK3 und libayatana-appindicator über cgo, Benachrichtigungen direkt
  über D-Bus.
- **Windows:** `SendInput` mit Scancodes – die Linux-Keycodes der Layouttabellen sind
  dieselben Nummern, die Tabellen gelten also unverändert. Der Hotkey kommt über
  `RegisterHotKey`, Tray, Fenster und Benachrichtigungen über die Win32-API – alles
  direkt aus Go (Paket `syscall`), ohne cgo. Die SVG-Symbole zeichnet ein kleiner
  eigener Renderer (`internal/svgraster`).

| Datei | Inhalt |
|---|---|
| `main.go` | Kommandozeile, Hintergrundprogramm, Tipp-Ablauf (alle Plattformen) |
| `platform.go` | Schnittstelle zwischen gemeinsamem und plattformeigenem Code |
| `layout.go` | Zeichen→Tasten-Tabellen und Tastendruck-Ablauf (alle Plattformen) |
| `config.go`, `settings.go`, `icons.go` | Einstellungen, gemeinsame Teile der Oberfläche, Symbole als SVG |
| `*_linux.go`, `ui_linux.c`, `portal_linux.c`, `*.h` | Linux: uinput, Portal, GNOME, GTK |
| `*_windows.go` | Windows: SendInput, Hotkeys, Zwischenablage, Autostart, Tray, Fenster |
| `internal/svgraster/`, `tools/winres/` | Symbole für Windows zeichnen; Ressourcen der .exe erzeugen |
| `build-deb.sh`, `test-deb.sh`, `install.sh` | Linux: Paket bauen, Paket testen, Entwickler-Installation |
| `build-win.ps1` | Windows: .exe und Installer bauen |

## Weiterentwickeln

[`CLAUDE.md`](CLAUDE.md) beschreibt Aufbau, Entscheidungen und bekannte Stolperfallen –
für Mitentwickler und für [Claude Code](https://claude.com/claude-code), das die Datei
beim Start im Projektordner automatisch liest.

## Lizenz

PastaKeys ist quelloffen unter der MIT-Lizenz mit Commons Clause (siehe
[`LICENSE`](LICENSE)).

- ✅ Kostenlos nutzen, ändern und weitergeben – privat und in Firmen
- ❌ Die Software verkaufen oder kostenpflichtige Dienste darauf aufbauen (z.B.
  Hosting, Anpassung, Support) ist nicht erlaubt

Das Programm enthält die Go-Laufzeit und -Standardbibliothek (BSD-3-Clause), siehe
[`THIRD_PARTY_LICENSES.md`](THIRD_PARTY_LICENSES.md). Alle Lizenztexte zeigt auch der
Über-Dialog oder `pastakeys licenses`.

## Mitmachen

Beiträge sind willkommen. Wer einen Beitrag einreicht, ist damit einverstanden, dass
der Autor ihn unter beliebigen Lizenzen verwenden darf, auch unter kommerziellen.

© 2026 Daniel Herbst · Programmiert mit [Claude Code](https://claude.com/claude-code).
