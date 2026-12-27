#!/bin/sh
# Builds dist/micbogle.deb and dist/micbogle-linux.tar.gz.
# Usage: package.sh VERSION
set -eu
version=$1
cd "$(dirname "$0")/.."
dist=$PWD/../dist
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
mkdir -p "$dist" "$root/deb/DEBIAN" "$root/tar"
chmod 755 "$root/deb"

go build -trimpath -ldflags '-s -w' -o "$root/micbogle" .

install -Dm755 "$root/micbogle" "$root/deb/usr/bin/micbogle"
install -Dm644 linux/micbogle.desktop "$root/deb/usr/share/applications/micbogle.desktop"
install -Dm644 linux/micbogle.rules "$root/deb/usr/lib/udev/rules.d/60-micbogle.rules"
install -Dm644 linux/micbogle.png "$root/deb/usr/share/icons/hicolor/256x256/apps/micbogle.png"
cat > "$root/deb/DEBIAN/control" <<CONTROL
Package: micbogle
Version: $version
Architecture: $(dpkg --print-architecture)
Maintainer: dqfc <dqfc@users.noreply.github.com>
Depends: libc6 (>= 2.34), libpulse0, libx11-6, libxtst6, libgtk-3-0 | libgtk-3-0t64
Section: sound
Priority: optional
Homepage: https://github.com/dqfc/micbogle
Description: Use your phone as a microphone
 Receives the microphone of a phone running Micbogle and offers it to other
 programs as a microphone. The phone can also be a gamepad for mGBA.
CONTROL
# Applies the rule without a restart.
cat > "$root/deb/DEBIAN/postinst" <<'POSTINST'
#!/bin/sh
set -e
if [ "$1" = configure ] && command -v udevadm > /dev/null; then
    modprobe uinput 2> /dev/null || true
    udevadm control --reload 2> /dev/null || true
    udevadm trigger --subsystem-match=misc --sysname-match=uinput 2> /dev/null || true
fi
POSTINST
chmod 755 "$root/deb/DEBIAN/postinst"
dpkg-deb --root-owner-group --build "$root/deb" "$dist/micbogle.deb"

install -m755 "$root/micbogle" "$root/tar/micbogle"
tar -C "$root/tar" --owner=0 --group=0 -czf "$dist/micbogle-linux.tar.gz" micbogle
