#!/usr/bin/env bash
# PastaKeys – baut ein .deb-Paket für Ubuntu und Debian (GNOME)
#
#   ./build-deb.sh [VERSION]    ohne Angabe gilt die Datei VERSION – für ein
#                               Update dort die Nummer erhöhen (z.B. 1.0.2)
#
# Ergebnis: dist/pastakeys_<VERSION>_<ARCH>.deb
# Installieren auf jedem Zielrechner (Ubuntu 22.04+ / Debian 12+), ohne Bauen:
#   sudo apt install ./pastakeys_<VERSION>_<ARCH>.deb
#
# Zum Bauen nötig (einmalig auf dem Build-Rechner):
#   sudo apt install golang-go gcc pkg-config libgtk-3-dev libayatana-appindicator3-dev
# Der Maintainer im Paket lässt sich mit MAINTAINER="Name <mail>" setzen.
set -euo pipefail
cd "$(dirname "$0")"

VERSION="${1:-$(tr -d '[:space:]' < VERSION)}"
MAINTAINER="${MAINTAINER:-PastaKeys <pastakeys@localhost>}"
ARCH="$(dpkg --print-architecture)"
OUT="dist/pastakeys_${VERSION}_${ARCH}.deb"

if [[ ! "$VERSION" =~ ^[0-9][A-Za-z0-9.+~-]*$ ]]; then
  echo "Ungültige Version: $VERSION" >&2
  exit 1
fi
[[ -f LICENSE ]] || { echo "LICENSE fehlt" >&2; exit 1; }
for c in go gcc pkg-config dpkg-deb; do
  command -v "$c" >/dev/null || { echo "Fehlt: $c" >&2; exit 1; }
done
pkg-config --exists gtk+-3.0 ayatana-appindicator3-0.1 || {
  echo "Build-Pakete fehlen: sudo apt install gcc pkg-config libgtk-3-dev libayatana-appindicator3-dev" >&2
  exit 1
}

echo "==> Tests"
go vet .
go test ./...

STAGE="$(mktemp -d)"
trap 'rm -rf "$STAGE"' EXIT
P="$STAGE/pastakeys"

echo "==> Build $VERSION ($ARCH)"
install -d "$P/usr/bin"
go build -trimpath -ldflags="-s -w -X main.version=$VERSION" -o "$P/usr/bin/pastakeys" .

echo "==> Paketinhalt"
install -d "$P/usr/share/icons/hicolor/scalable/apps" "$P/usr/share/applications" \
  "$P/etc/xdg/autostart" "$P/usr/lib/udev/rules.d" "$P/usr/lib/modules-load.d" \
  "$P/usr/share/doc/pastakeys" "$P/DEBIAN"

"$P/usr/bin/pastakeys" icon > "$P/usr/share/icons/hicolor/scalable/apps/pastakeys.svg"

cat > "$P/usr/share/applications/pastakeys.desktop" <<'EOF'
[Desktop Entry]
Type=Application
Name=PastaKeys
Comment=Zwischenablage als Tastatureingabe tippen (Proxmox/vCenter-Konsole)
Exec=/usr/bin/pastakeys settings
Icon=pastakeys
Terminal=false
Categories=Utility;
Keywords=Zwischenablage;Clipboard;Tippen;Type;noVNC;Proxmox;vCenter;Konsole;
EOF

cat > "$P/etc/xdg/autostart/pastakeys.desktop" <<'EOF'
[Desktop Entry]
Type=Application
Name=PastaKeys
Comment=Zwischenablage als Tastatureingabe tippen
Exec=/usr/bin/pastakeys daemon
Icon=pastakeys
Terminal=false
NoDisplay=true
X-GNOME-Autostart-enabled=true
EOF

# /dev/uinput für den angemeldeten Desktop-Benutzer freigeben (uaccess).
# Bewusst ohne OPTIONS+="static_node=uinput": seit systemd 258 (Ubuntu 26.04) setzt
# udev die ACL selbst, und zusammen mit static_node bleibt sie aus. Das Gerät gibt es
# trotzdem immer, weil modules-load.d das Modul beim Booten lädt. Die Nummer muss
# kleiner als 73 sein (73-seat-late.rules wertet das Tag aus).
cat > "$P/usr/lib/udev/rules.d/60-pastakeys-uinput.rules" <<'EOF'
KERNEL=="uinput", SUBSYSTEM=="misc", TAG+="uaccess"
EOF
echo uinput > "$P/usr/lib/modules-load.d/pastakeys.conf"

cat > "$P/usr/share/doc/pastakeys/README" <<'EOF'
PastaKeys tippt den Inhalt der Zwischenablage als echte Tastatureingaben,
z.B. Passwörter in die Proxmox-noVNC- oder vCenter-Konsole.

Bedienung: Tastenkombination (Standard Strg+Shift+V) oder Tray-Menü.
Einstellungen: Startmenü → PastaKeys, oder "pastakeys" im Terminal.
Log: Tray-Menü → „Log öffnen“ (~/.cache/pastakeys.log)
EOF

# Lizenz im maschinenlesbaren Debian-Format. MIT heißt dort "Expat"; mit der
# Commons Clause ist es keine Standardlizenz mehr – daher ein eigener Name und der
# vollständige Text aus LICENSE (Commons Clause + MIT). Das Programm enthält
# außerdem die Go-Laufzeit/-Standardbibliothek; deren BSD-Lizenz verlangt den
# Hinweis bei der Weitergabe. Den Text nehmen wir aus THIRD_PARTY_LICENSES.md
# (Ubuntus golang-Paket hat keine LICENSE im Go-Ordner).
GO_LICENSE="$(sed -n '/^## Go/,$p' THIRD_PARTY_LICENSES.md | sed -n '/^```$/,/^```$/p' | sed '1d;$d')"
grep -q 'The Go Authors' <<<"$GO_LICENSE" || { echo "Go-Lizenztext in THIRD_PARTY_LICENSES.md nicht gefunden" >&2; exit 1; }
{
  echo "Format: https://www.debian.org/doc/packaging-manuals/copyright-format/1.0/"
  echo "Upstream-Name: PastaKeys"
  echo "Source: https://github.com/cht47/PastaKeys"
  echo "Comment: /usr/bin/pastakeys enthält die Go-Laufzeit und -Standardbibliothek"
  echo " (einkompiliert, Copyright 2009 The Go Authors, BSD-3-clause)."
  echo
  echo "Files: *"
  echo "Copyright: 2026 Daniel Herbst"
  echo "License: Expat-with-Commons-Clause"
  sed -e 's/^$/./' -e 's/^/ /' LICENSE
  echo
  echo "Files: usr/bin/pastakeys"
  echo "Copyright: 2026 Daniel Herbst"
  echo "           2009 The Go Authors"
  echo "License: Expat-with-Commons-Clause and BSD-3-clause"
  echo
  echo "License: BSD-3-clause"
  sed -e 's/^$/./' -e 's/^/ /' <<<"$GO_LICENSE"
} > "$P/usr/share/doc/pastakeys/copyright"

echo /etc/xdg/autostart/pastakeys.desktop > "$P/DEBIAN/conffiles"

SIZE_KB="$(du -sk --exclude=DEBIAN "$P" | cut -f1)"
cat > "$P/DEBIAN/control" <<EOF
Package: pastakeys
Version: $VERSION
Architecture: $ARCH
Maintainer: $MAINTAINER
Installed-Size: $SIZE_KB
Depends: libc6 (>= 2.34),
 libglib2.0-0t64 (>= 2.40) | libglib2.0-0 (>= 2.40),
 libglib2.0-bin,
 libgtk-3-0t64 (>= 3.22) | libgtk-3-0 (>= 3.22),
 libpango-1.0-0,
 libayatana-appindicator3-1,
 librsvg2-common,
 wl-clipboard
Recommends: gnome-shell-extension-appindicator, libnotify-bin, xdg-desktop-portal-gnome
Section: utils
Priority: optional
Description: Zwischenablage als Tastatureingabe tippen
 Tippt den Inhalt der Zwischenablage als echte Tastatureingaben, per
 virtueller Tastatur (/dev/uinput). Ideal bei Fernkonsolen wie Proxmox
 noVNC oder vCenter, in denen Copy & Paste nicht geht.
 .
 Arbeitet unter GNOME mit Wayland und X11. Start per Tastenkombination
 oder Tray-Symbol.
EOF

# Website (appWebsite in main.go) als Homepage – das App Center zeigt sie als Link.
HOMEPAGE="$(sed -n 's/^[[:space:]]*appWebsite[[:space:]]*=[[:space:]]*"\(.*\)"[[:space:]]*$/\1/p' main.go)"
if [[ -n "$HOMEPAGE" ]]; then
  sed -i "/^Maintainer:/a Homepage: $HOMEPAGE" "$P/DEBIAN/control"
fi

# Nur ASCII in den Paketdaten: das Ubuntu App Center zeigt Umlaute dort als "?".
if LC_ALL=C grep -n '[^ -~]' "$P/DEBIAN/control"; then
  echo "DEBIAN/control enthält Zeichen außerhalb von ASCII (siehe oben)" >&2
  exit 1
fi

cat > "$P/DEBIAN/postinst" <<'EOF'
#!/bin/sh
set -e
if [ "$1" = configure ]; then
  modprobe uinput 2>/dev/null || true
  if command -v udevadm >/dev/null 2>&1; then
    udevadm control --reload-rules 2>/dev/null || true
    udevadm trigger --action=change --subsystem-match=misc --sysname-match=uinput 2>/dev/null || true
    udevadm settle --timeout=5 2>/dev/null || true
  fi
  if [ -z "$2" ]; then
    echo "PastaKeys ist installiert: Startmenü → PastaKeys. Ab dem nächsten Anmelden"
    echo "startet es automatisch. Falls das Tippen nicht geht: einmal ab- und wieder anmelden."
  else
    echo "PastaKeys aktualisiert – laufende Instanzen nutzen die neue Version nach"
    echo "Tray → Beenden und erneutem Start (oder beim nächsten Anmelden)."
  fi
fi
EOF

cat > "$P/DEBIAN/prerm" <<'EOF'
#!/bin/sh
set -e
# Beim Entfernen laufende Instanzen sauber beenden (nicht beim Update).
if [ "$1" = remove ]; then
  pkill -TERM -x pastakeys 2>/dev/null || true
fi
EOF

cat > "$P/DEBIAN/postrm" <<'EOF'
#!/bin/sh
set -e
if [ "$1" = remove ] || [ "$1" = purge ]; then
  if command -v udevadm >/dev/null 2>&1; then
    udevadm control --reload-rules 2>/dev/null || true
    # Freigabe von /dev/uinput gleich wieder zurücknehmen
    udevadm trigger --action=change --subsystem-match=misc --sysname-match=uinput 2>/dev/null || true
  fi
fi
EOF

chmod 0755 "$P/DEBIAN/postinst" "$P/DEBIAN/prerm" "$P/DEBIAN/postrm" "$P/usr/bin/pastakeys"
find "$P" -type d -exec chmod 0755 {} +
find "$P" -type f ! -path "$P/DEBIAN/p*" ! -path "$P/usr/bin/*" -exec chmod 0644 {} +

mkdir -p dist
dpkg-deb -Zxz --root-owner-group --build "$P" "$OUT" >/dev/null
echo "==> Fertig: $OUT ($(du -h "$OUT" | cut -f1))"
