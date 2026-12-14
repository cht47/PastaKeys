# PastaKeys – Hinweise für die Weiterentwicklung

PastaKeys tippt die Zwischenablage als echte Tastendrücke (für Proxmox-noVNC/vCenter-
Konsolen). Eine Codebasis für zwei Plattformen:

- **Linux:** `/dev/uinput`, Go + cgo (GTK3, libayatana-appindicator3), GNOME unter
  Wayland/X11, verteilt als .deb für Ubuntu 24.04+/Debian 12+.
- **Windows 10 (1803+)/11:** `SendInput`, reines Go ohne cgo (Win32 über das Paket
  `syscall`), verteilt als einzelne .exe und Inno-Setup-Installer.

Benutzer-README: [README.md](README.md).

## Arbeitsweise

- **Sprache:** Oberfläche, Meldungen und Code-Kommentare auf Deutsch.
- **Keine fremden Go-Module.** `go.mod` hat bewusst keine `require`-Zeile. Nur
  Standardbibliothek und Systembibliotheken aus apt (unter Windows: nur Windows-DLLs).
  Neue Abhängigkeit nur nach Rückfrage. Auch kein `golang.org/x/sys` – Win32-Aufrufe
  gehen über `syscall.NewLazyDLL` (siehe `win32_windows.go`).
- **Go-Version:** `go.mod` sagt 1.22 (Ubuntu 24.04). Keine neueren Sprachmittel oder
  Bibliotheksfunktionen – `go vet` meldet sie.
- **Linux nicht kaputt machen:** Plattformcode gehört in `*_linux.*` bzw. `*_windows.*`.
  Nach Änderungen an gemeinsamen Dateien beide Seiten bauen und testen (unter Windows
  geht Linux über WSL, siehe Befehle).
- **Datenschutz:** Ins Log (und überhaupt auf Platte) kommt nichts vom getippten
  Text – weder Inhalt noch Länge noch Positionen einzelner Zeichen (es sind meist
  Passwörter). Meldungen, die so etwas anzeigen, über `notifyEx` mit eigener,
  neutraler Log-Zeile ausgeben. PastaKeys liest nie Tastatureingaben, es schreibt nur.
- **sudo** hat Claude nicht (Passwort nötig): sudo-Befehle dem Benutzer zum Ausführen
  geben.
- Release-Version steht in `VERSION`; Autor/Copyright/Website in `main.go`
  (`appAuthor`, `appCopyright`, `appWebsite` = https://le-forge.de/software/pastakeys/).
  `tools/winres` liest Autor und Copyright dort für die Versionsangaben der .exe aus,
  `build-deb.sh` die Website fürs `Homepage`-Feld im .deb.
- **Website:** Die Produktseite pflegt eine eigene Sitzung im Ordner
  `D:\Entwicklung\Claude\SoftwareWebsite` – bei neuen Versionen oder Funktionen dort
  Bescheid geben (Links, Plattformen, Lizenz, Screenshots).
- **Lizenz:** MIT mit Commons Clause (wie die anderen Projekte des Autors, z.B.
  ChronoShift) – kein reines MIT. Kurztext für die Über-Dialoge: `appLicense`,
  `appLicenseName` in `main.go`. Im .deb steht der volle Text unter
  `License: Expat-with-Commons-Clause` (nicht `Expat`).
- **Go-Lizenz (BSD-3-Clause):** Jede Go-Binary enthält Laufzeit und Standardbibliothek;
  deren Hinweis muss bei der Weitergabe dabei sein. `LICENSE` und
  `THIRD_PARTY_LICENSES.md` sind per `go:embed` im Programm (`licenses.go`): Linux
  Knopf „Lizenz“ im Über-Dialog, Windows Link „Lizenztexte“ → `licenses_windows.go`,
  beide `pastakeys licenses`. Im .deb steht die Go-Lizenz in der Copyright-Datei.
  Kommt je eine fremde Bibliothek dazu: in `THIRD_PARTY_LICENSES.md` ergänzen.
- **GitHub:** https://github.com/cht47/PastaKeys (öffentlich). Das Repo benutzt
  SHA-256 als Objektformat – ein lokaler Klon muss das auch (`git clone` übernimmt es
  von selbst; ein neues `git init` bräuchte `--object-format=sha256`).

## Befehle

```bash
go vet ./... && go test ./...      # Tests (u.a. komplette DE/US-Layouttabellen, Autostart, Symbole)
./build-deb.sh                     # Linux: dist/pastakeys_<VERSION>_amd64.deb (führt Tests aus)
./test-deb.sh                      # Paket in Debian 12/13, Ubuntu 24.04/26.04 testen (podman)
./install.sh                       # Entwickler-Installation nach ~/.local (braucht sudo)
```

```powershell
.\build-win.ps1                    # Windows: dist\pastakeys_<VERSION>_windows_amd64.exe (+ Installer mit Inno Setup 6)
```

Unter Windows den Linux-Build prüfen: Im WSL-Ubuntu sind Go, gcc und die GTK-Pakete
installiert. Projekt dorthin kopieren (nicht direkt in `/mnt/d` bauen – `dist/` würde
überschrieben), z.B. `git ls-files -co --exclude-standard -z | tar --null -T - -c |
tar -x -C ~/pk` und dort `./build-deb.sh`. Aus Git Bash `MSYS_NO_PATHCONV=1` vor
`wsl.exe` setzen, sonst werden `/mnt/…`-Pfade verbogen.

Neue Version im laufenden Desktop ausprobieren, ohne zu installieren (Linux):

```bash
go build -o /tmp/pk . && pastakeys quit; \
setsid -f systemd-run --user --scope --quiet --unit=app-gnome-pastakeys-$$ /tmp/pk daemon
```

Danach unbedingt wieder die installierte Version starten (`/tmp/pk quit`, dann
`/usr/bin/pastakeys daemon` genauso) – sonst zeigt die GNOME-Tastenkombination auf
`/tmp/pk`. Fenster lassen sich mit `xwininfo -root -tree` finden und per Python-GI
(`GDK_BACKEND=x11`, `GdkX11.X11Window.foreign_new_for_display` +
`Gdk.pixbuf_get_from_window`) als PNG abfotografieren; das Fenster muss dabei sichtbar
(gemappt) sein, sonst ist das Bild schwarz.

Windows: Testinstanz mit eigenem Konfig-/Log-Ordner starten, damit nichts Echtes
überschrieben wird (`$env:APPDATA`, `$env:LOCALAPPDATA` auf einen Testordner setzen,
dann `pastakeys.exe settings`). Fenster per PowerShell (`FindWindow` + `PrintWindow`)
abfotografieren; Klassen `PastaKeysSettings`, `PastaKeysAbout`, `PastaKeysMain`
(unsichtbar), Tray-Menü `#32768`. In PowerShell beim `FindWindow`-Titel
`[NullString]::Value` übergeben – `$null` wird zu `""` und findet nichts. Danach
`pastakeys.exe quit`. Wer das Tippen testet, sichert vorher die Zwischenablage des
Benutzers **vollständig** (auch Bilder) – die Option „Zwischenablage leeren“ löscht sie.

## Aufbau

Gemeinsam (alle Plattformen):

| Datei | Inhalt |
|---|---|
| `main.go` | CLI (`settings`, `daemon`, `trigger`, `abort`, `about`, `licenses`, `quit`, `version`, `icon`), Daemon, Unix-Socket `pastakeys.sock`, Tipp-Ablauf `job()` |
| `platform.go` | **Plattform-Schnittstelle:** Liste der Funktionen, die jede Plattform liefern muss; `selfPath`, `fileExists` |
| `layout.go` | Layouttabellen `buildLayout("de"/"us")`, `toStrokes`, Tastendruck-Ablauf `tap`/`typeStroke` über `emit`/`syn` |
| `config.go` | `config.json` im Benutzer-Konfigordner, Hotkey-Prüfung `validate()` (plattformeigenes über `reservedHotkey`) |
| `settings.go` | Layoutnamen, Hotkey-Hinweis, `saveSettings` (prüfen, im Hintergrund übernehmen, Meldung) |
| `icons.go` | SVG-Symbole (App + drei Tray-Zustände) |
| `licenses.go` | Lizenztexte (`LICENSE`, `THIRD_PARTY_LICENSES.md`) per `go:embed` |
| `internal/svgraster/` | Kleiner SVG-Renderer (nur das, was `icons.go` braucht) – für Windows |
| `tools/winres/` | Erzeugt `rsrc_windows_amd64.syso` (Symbol, Manifest, Versionsangaben) und `.ico` |

Linux:

| Datei | Inhalt |
|---|---|
| `main_linux.go` | Plattform-Schnittstelle: Hotkey-Wrapper, `keyboard()` (uinput oder Portal), Statuszeile |
| `typer_linux.go` | uinput-Gerät (ioctls von Hand), `emit`/`syn` |
| `portal_linux.c` / `portal.h` / `portal_linux.go` | Tastatur über das RemoteDesktop-Portal für Remote-Sitzungen; Test gegen `testdata/mock_portal.py`: `PASTAKEYS_PORTAL_TEST=1 dbus-run-session -- go test -run PortalKbd -v .` |
| `system_linux.go` | Zwischenablage (`wl-paste`/xclip), GNOME-Tastenkombinationen per `gsettings`, Autostart, Einschalten der AppIndicator-Erweiterung |
| `ui_linux.c` / `ui.h` | GTK3: Tray-Menü, Einstellungsfenster, Über-Dialog, Benachrichtigungen (GDBus) |
| `ui_linux.go` | cgo-Brücke; `//export`-Callbacks `goIdle`, `goMenu`, `goSettingsChanged`, `goSave` |

Windows:

| Datei | Inhalt |
|---|---|
| `win32_windows.go` | DLL-Funktionen, Konstanten, Strukturen, UTF-16-Helfer |
| `main_windows.go` | Plattform-Schnittstelle: Ordner, Log, Prozessstart, Konsole, Statuszeile |
| `input_windows.go` | `SendInput` mit Scancodes; `checkTarget()` (Fenster mit Adminrechten) |
| `hotkey_windows.go` | `RegisterHotKey` (Hotkey + Strg+C während des Tippens), Tastennamen → VK, reservierte Kombinationen |
| `clipboard_windows.go`, `autostart_windows.go` | Zwischenablage; Autostart über `HKCU\…\Run` (+ `StartupApproved`) |
| `ui_windows.go` | Hauptthread, `uiDo`/`uiCall`, unsichtbares Hauptfenster, Infobereich, Menü, Benachrichtigungen |
| `form_windows.go`, `settings_windows.go`, `about_windows.go`, `licenses_windows.go` | Fenster mit fest platzierten Win32-Bedienelementen |
| `build-win.ps1` | Tests, Ressourcen, Build, .exe nach `dist`, Installer (Inno-Setup-Skript steht inline) |

- **Threads:** UI läuft im Hauptthread (`runtime.LockOSThread` in `init` von
  `ui_linux.go` bzw. `ui_windows.go`). Aus Goroutinen UI nur über `uiDo(func(){…})`
  anfassen (Linux → `g_idle_add`, Windows → `PostMessage`). Unter Windows müssen auch
  Hotkeys im Hauptthread an- und abgemeldet werden (`uiCall` wartet aufs Ergebnis).
- **cgo-Regel (Linux):** Dateien mit `//export` dürfen in der Präambel nur
  Deklarationen haben – deshalb steckt der C-Code in `ui_linux.c`, nicht in
  `ui_linux.go`. C-Dateien brauchen die Endung `_linux.c`, sonst bricht der
  Windows-Build ohne cgo ab.
- **GNOME-Tastenkombinationen:** Pfade `…/custom-keybindings/pastakeys/` (Hotkey →
  `pastakeys trigger`) und `…/pastakeys-abort/` (Strg+C → `pastakeys abort`, nur
  während des Tippens belegt). Befehl enthält immer den absoluten Pfad (`selfPath()`).
- **Log:** Linux `~/.cache/pastakeys.log` (auch C/GTK-Ausgaben, fd 2 umgeleitet);
  Windows `%LOCALAPPDATA%\PastaKeys\pastakeys.log` (dort liegt auch der Socket).

## Stolperfallen (alle schon einmal passiert)

- **`gsettings set` parst Werte als GVariant.** Strings immer über `gvString()` quoten,
  sonst scheitert z.B. `'/pfad' trigger`.
- **Benachrichtigungen nie über `notify-send` aus dem Daemon.** GNOME verwirft eine
  Meldung, die einer App zugeordnet ist, sobald der Absender vom D-Bus verschwindet –
  `notify-send` beendet sich sofort, die Meldung ist nach Millisekunden weg. Der Daemon
  sendet selbst über GDBus (`ui_notify`). `notifySend` nur für CLI-Fehler, ohne
  `desktop-entry`-Hinweis.
- **udev-Regel ohne `OPTIONS+="static_node=uinput"`.** Seit systemd 258 (Ubuntu 26.04)
  setzt udev die `uaccess`-ACL selbst (nicht mehr logind); mit `static_node` blieb
  `/dev/uinput` dort trotz Neustart gesperrt. Regeldatei-Nummer muss < 73 sein.
  Prüfen: `getfacl /dev/uinput`, `udevadm info /dev/uinput` (Tag `uaccess`).
- **Remote-Sitzungen (GNOME Remote Desktop/RDP, `loginctl`: `Remote=yes`, kein Seat):**
  `uaccess` gibt `/dev/uinput` nur der an `seat0` aktiven Sitzung – trotz richtigem
  Tag bleibt es gesperrt. Und selbst mit Zugriff kämen die Tastendrücke am lokalen
  Bildschirm an, nicht in der Remote-Sitzung. `remoteSession()` erkennt das; getippt
  wird dann über das RemoteDesktop-Portal (`portal_linux.c`). Das ist der Hauptanwendungsfall
  (Sprungserver per RDP) – nie wieder nur uinput voraussetzen. (Unter Windows landet
  `SendInput` von selbst in der eigenen RDP-Sitzung.)
- **Portal:** Antworten kommen als Signal `Response` auf einem Request-Objekt, daher
  in `portal_linux.c` ein eigener `GMainContext` pro Aufruf (nicht der GTK-Thread). Mutters
  eigene D-Bus-Schnittstelle direkt geht nicht (nur der Ersteller einer Sitzung darf
  sie benutzen, das ist das Portal). Die erste Freigabe zeigt einen Dialog; danach
  wird nicht getippt (`errPortalAsked`), weil der Fokus weg war. Die Portal-Sitzung
  bleibt nur während des Tippens offen (sonst dauerhaft Fernsteuerungs-Symbol).
- **`range` über einen String liefert Byte-Positionen.** In Layouttabellen mit Zeichen
  wie `§` immer `[]rune(…)` – sonst verrutscht die ganze Reihe (`/` wurde `(`).
- **Fensterposition unter Wayland** bestimmt GNOME (oben links). Darum läuft GTK über
  XWayland (`gdk_set_allowed_backends("x11,*")`) und zentriert selbst auf dem
  primären Monitor (`center_on_primary`).
- **Fokus:** Fenster mit `present()` (X-Server-Zeitstempel) nach vorne holen, sonst
  zeigt GNOME „… ist bereit“ statt des Fensters. Unter Windows gibt der
  Kommandozeilen-Aufruf das Vordergrund-Recht per `AllowSetForegroundWindow` weiter
  (`allowForeground()`), sonst blinkt nur die Taskleiste.
- **App-Zuordnung:** GNOME ordnet Prozesse über den systemd-Scope einer App zu. Aus
  einem Terminal/Claude gestartet, gehört PastaKeys sonst zu dieser App – daher Start
  über `systemd-run --user --scope --unit=app-gnome-pastakeys-…`.
- **Lange Hinweistexte** verbreitern das Fenster, wenn das Label keine
  `max_width_chars` hat.
- **DEBIAN/control nur ASCII** – das Ubuntu App Center zeigt Umlaute dort als `?`.
  `build-deb.sh` bricht sonst ab.
- **Abhängigkeiten im .deb** brauchen Alternativen für die `t64`-Umbenennung
  (`libgtk-3-0t64 | libgtk-3-0` usw.), sonst ist das Paket auf Debian 12 nicht
  installierbar. glibc-Bedarf liegt bei 2.34.
- Das App Center zeigt bei .deb-Paketen immer „Lizenz: unknown“ (PackageKit liest sie
  nicht aus) – kein Fehler im Paket.
- Debian installiert die Tray-Erweiterung (UUID ebenfalls
  `ubuntu-appindicators@ubuntu.com`), schaltet sie aber nicht ein –
  `ensureTrayHost()` macht das beim Start.

### Windows

- **Strukturen müssen byte-genau passen** (`NOTIFYICONDATAW` = 976, `INPUT` = 40 Byte
  auf 64 Bit). `main_windows_test.go` prüft die Größen – bei neuen Strukturen dort
  ergänzen.
- **Zeiger nur direkt im `Call(…)`** in `uintptr` umwandeln. Adressen, die Windows in
  Nachrichten schickt, über `ptr()` (sonst meckert `go vet`).
- **`SendInput` in Fenster mit Adminrechten** schlägt still fehl (UIPI) – deshalb
  `checkTarget()` nach dem Countdown.
- **`OpenClipboard` gilt pro Thread** – in Goroutinen `runtime.LockOSThread()`.
- **comctl32 nur über den Namen laden** (nicht mit Pfad), sonst gibt es statt Version 6
  die alte Optik. Version 6 kommt über das Manifest in der `.syso`. Ohne `.syso`
  (einfaches `go build`) laufen die Fenster mit alter Optik, der Link im
  Einstellungsfenster wird zum Knopf. `build-win.ps1` löscht die `.syso` nach dem
  Build, damit keine veraltete Version liegen bleibt.
- **Infobereich:** Mit `NOTIFYICON_VERSION_4` das Menü nur auf `NIN_SELECT`,
  `NIN_KEYSELECT` und `WM_CONTEXTMENU` öffnen (`WM_LBUTTONUP` käme zusätzlich → Menü
  zweimal). Nach einem Explorer-Neustart kommt `TaskbarCreated` → Symbol neu anlegen.
  Vor `TrackPopupMenu` `SetForegroundWindow`, danach `WM_NULL` posten.
- **Helle Taskleiste:** Das hellgraue „bereit“-Symbol wäre unsichtbar – dann die dunkle
  App-Tastatur (`lightTaskbar()`, aktualisiert bei `WM_SETTINGCHANGE`
  „ImmersiveColorSet“).
- **`build-win.ps1` muss UTF-8 **mit BOM** bleiben** – Windows PowerShell 5.1 liest
  Skripte ohne BOM als ANSI, die Umlaute (auch im Inno-Setup-Skript) gingen kaputt.
  Das `.iss` wird ebenfalls mit BOM geschrieben.
- **`go run ./tools/winres`** ruft `go run . icon` für das Betriebssystem auf, auf dem
  gebaut wird (GOOS/GOARCH entfernt) – unter Linux braucht das die GTK-Build-Pakete.
- Tests und Programme, die aus der Claude-Desktop-App gestartet werden, schreiben
  `%APPDATA%`/`%LOCALAPPDATA%` und `HKCU` in eine eigene Kopie – Autostart und echten
  Einsatz deshalb vom Benutzer prüfen lassen.

## Ideen / offene Punkte

- libayatana-appindicator3 meldet sich als „deprecated“; Nachfolger ist
  libayatana-appindicator-glib (erst in neueren Distributionen).
- Nach einem Paket-Update startet die laufende Instanz nicht von selbst neu
  (`/proc/self/exe` zeigt dann „(deleted)“ – ließe sich im Leerlauf erkennen).
- Die Meldung von `postinst` sagt nach „entfernen + neu installieren“ fälschlich
  „aktualisiert“ (dpkg übergibt wegen der verbliebenen Conffiles eine alte Version).
- Remote-Sitzungen unter xrdp/X11 (kein GNOME-Portal) sind nicht abgedeckt.
- Nur Layouts `de` und `us`; Hotkey unter Linux nur unter GNOME (andere Desktops:
  Tray-Menü geht).
- Windows: Installer (Inno-Setup-Skript in `build-win.ps1`) noch nicht gebaut/getestet,
  solange Inno Setup nicht installiert ist. Keine Code-Signatur (SmartScreen-Warnung).
  Kein Dunkelmodus für die Fenster. Nur amd64 gebaut (`tools/winres` kann auch arm64).
