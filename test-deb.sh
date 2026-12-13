#!/usr/bin/env bash
# PastaKeys – testet das .deb-Paket in frischen Containern (podman)
#
#   ./test-deb.sh [PAKET.deb] [IMAGE …]
#
# Ohne Angaben: das neueste Paket aus dist/ auf Debian 12/13 und Ubuntu 24.04/26.04.
# Pro System: apt-Installation inkl. Abhängigkeiten, alle Bibliotheksfunktionen
# auflösbar (LD_BIND_NOW), GUI-Start unter Xvfb ohne Absturz, saubere Deinstallation.
# Meldungen zu fehlendem gsettings-Schema, Tray und Benachrichtigungen sind im
# Container normal (dort läuft kein GNOME).
set -euo pipefail
cd "$(dirname "$0")"

DEB="${1:-$(ls -t dist/pastakeys_*.deb 2>/dev/null | head -1)}"
[[ -f "$DEB" ]] || { echo "Kein Paket gefunden – erst ./build-deb.sh" >&2; exit 1; }
shift || true
IMAGES=("$@")
[[ ${#IMAGES[@]} -gt 0 ]] || IMAGES=(debian:12 debian:13 ubuntu:24.04 ubuntu:26.04)
command -v podman >/dev/null || { echo "podman fehlt: sudo apt install podman" >&2; exit 1; }

WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
cp "$DEB" "$WORK/pastakeys.deb"
cat > "$WORK/inside.sh" <<'EOF'
#!/bin/sh
set -u
export DEBIAN_FRONTEND=noninteractive
. /etc/os-release; echo "##### $PRETTY_NAME"
apt-get update -qq >/dev/null 2>&1 || { echo "FAIL apt update"; exit 1; }
if apt-get install -y -qq --no-install-recommends /t/pastakeys.deb >/tmp/inst.log 2>&1; then
  echo "OK  installiert ($(pastakeys version))"
else
  echo "FAIL Installation"; tail -20 /tmp/inst.log; exit 1
fi
if LD_BIND_NOW=1 pastakeys version >/dev/null 2>&1; then echo "OK  alle Bibliotheksfunktionen auflösbar"
else echo "FAIL Bibliotheken:"; LD_BIND_NOW=1 pastakeys version; fi
apt-get install -y -qq --no-install-recommends xvfb xauth dbus dbus-x11 >/dev/null 2>&1
export HOME=/root XDG_RUNTIME_DIR=/tmp/rt; mkdir -p $XDG_RUNTIME_DIR; chmod 700 $XDG_RUNTIME_DIR
rc=$(dbus-run-session -- xvfb-run -a sh -c 'timeout 6 pastakeys settings >/dev/null 2>&1; echo $?' 2>/dev/null | tail -1)
if [ "$rc" = 124 ]; then echo "OK  GUI läuft (6 s ohne Absturz)"; else echo "FAIL GUI-Start, exit=$rc"; fi
echo "--- Log:"; sed 's/^/    /' /root/.cache/pastakeys.log 2>/dev/null | cut -c1-160 | head -12
if apt-get remove -y -qq pastakeys >/dev/null 2>&1 && ! test -e /usr/bin/pastakeys; then echo "OK  entfernt"
else echo "FAIL Deinstallation"; fi
EOF
chmod +x "$WORK/inside.sh"

echo "Paket: $DEB"
for img in "${IMAGES[@]}"; do
  podman run --rm -v "$WORK:/t:ro,Z" "docker.io/library/$img" /t/inside.sh 2>&1 \
    | grep -vE '^(Trying to pull|Getting image|Copying (blob|config)|Writing manifest)' \
    || echo "##### $img: Container-Fehler"
  echo
done
