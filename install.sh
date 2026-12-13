#!/usr/bin/env bash
# PastaKeys – Build & Einrichtung für Ubuntu (GNOME, Wayland oder X11)
#   ./install.sh
# Erneut ausführen = Update (baut neu und startet PastaKeys neu).
#
# Zum Entwickeln: baut aus dem Quellcode und installiert nach ~/.local.
# Für andere Rechner stattdessen ./build-deb.sh und das .deb-Paket verwenden.
set -euo pipefail
cd "$(dirname "$0")"

BIN="$HOME/.local/bin/pastakeys"

echo "==> Pakete"
# Bauen: gcc + GTK3/AppIndicator-Header. Laufzeit: wl-clipboard, notify-send,
# Tray-Erweiterung. Go-Module aus dem Netz braucht PastaKeys keine.
sudo apt-get install -y \
  gcc pkg-config libgtk-3-dev libayatana-appindicator3-dev \
  wl-clipboard libnotify-bin gnome-shell-extension-appindicator

# Go >= 1.22 nötig (Ubuntu 24.04: golang-go 1.22 passt, 22.04 ist zu alt -> snap)
need_go=1
if command -v go >/dev/null; then
  minor=$(go env GOVERSION | sed 's/^go//' | cut -d. -f2)
  if [[ "$minor" -ge 22 ]]; then need_go=0; fi
fi
if [[ $need_go == 1 ]]; then
  if LC_ALL=C apt-cache policy golang-go | grep -qE 'Candidate: 2:1\.(2[2-9]|[3-9][0-9])'; then
    sudo apt-get install -y golang-go
  else
    sudo snap install go --classic
    export PATH="/snap/bin:$PATH"
  fi
fi
go version

echo "==> Build"
mkdir -p "$(dirname "$BIN")"
go build -trimpath -ldflags="-s -w" -o "$BIN.new" .
if [[ -x "$BIN" ]]; then
  "$BIN" quit 2>/dev/null || true
  sleep 1
fi
mv "$BIN.new" "$BIN"

echo "==> /dev/uinput für den angemeldeten Desktop-Benutzer freigeben (uaccess)"
sudo tee /etc/udev/rules.d/60-pastakeys-uinput.rules >/dev/null <<'EOF'
KERNEL=="uinput", SUBSYSTEM=="misc", TAG+="uaccess"
EOF
echo uinput | sudo tee /etc/modules-load.d/pastakeys.conf >/dev/null
sudo modprobe uinput || true
sudo udevadm control --reload-rules
sudo udevadm trigger --action=change --subsystem-match=misc --sysname-match=uinput
sudo udevadm settle --timeout=5 || true

echo "==> Symbol, Startmenü-Eintrag und Autostart"
ICON_DIR="$HOME/.local/share/icons/hicolor/scalable/apps"
mkdir -p "$ICON_DIR" "$HOME/.local/share/applications" "$HOME/.config/autostart"
"$BIN" icon > "$ICON_DIR/pastakeys.svg"
cat > "$HOME/.local/share/applications/pastakeys.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=PastaKeys
Comment=Zwischenablage als Tastatureingabe tippen (Proxmox/vCenter-Konsole)
Exec='$BIN' settings
Icon=pastakeys
Terminal=false
Categories=Utility;
EOF
cat > "$HOME/.config/autostart/pastakeys.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=PastaKeys
Comment=Zwischenablage als Tastatureingabe tippen
Exec='$BIN' daemon
Icon=pastakeys
Terminal=false
X-GNOME-Autostart-enabled=true
EOF

echo "==> Starten"
# Eigener systemd-Scope "app-gnome-pastakeys-…": sonst rechnet GNOME PastaKeys
# dem Terminal zu, aus dem install.sh läuft (falscher Name bei Fenstern/Meldungen).
if command -v systemd-run >/dev/null; then
  setsid -f systemd-run --user --scope --quiet --unit="app-gnome-pastakeys-$$" \
    "$BIN" settings >/dev/null 2>&1
else
  setsid -f "$BIN" settings >/dev/null 2>&1
fi
sleep 2

if ! getfacl -p /dev/uinput 2>/dev/null | grep -q "user:$USER"; then
  echo
  echo "!! Zugriff auf /dev/uinput ist erst nach einmal Ab- und wieder Anmelden aktiv."
fi
echo "Fertig. Log: ~/.cache/pastakeys.log"
