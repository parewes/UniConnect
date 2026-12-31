#!/usr/bin/env bash
# Пакет .deb из готовой папки программы: ставится в /opt/UniConnect, появляется в меню приложений, туннель работает без sudo.
#   packaging/linux/make-deb.sh <папка UniConnect> <amd64|arm64> <версия> <куда положить>
set -euo pipefail
SRC=$1 ARCH=$2 VER=$3 OUT=$4
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
P=$(mktemp -d)
trap 'rm -rf "$P"' EXIT
mkdir -p "$P/DEBIAN" "$P/opt" "$P/usr/bin" "$P/usr/share/applications" "$P/usr/share/icons/hicolor/512x512/apps" "$P/usr/share/polkit-1/rules.d" "$P/usr/share/doc/uniconnect"
cp -r "$SRC" "$P/opt/UniConnect"
rm -rf "$P/opt/UniConnect/config" "$P/opt/UniConnect/runtime"/.keep
chmod -R u+rwX,go+rX "$P/opt"
chmod 755 "$P/opt/UniConnect/UniConnect" "$P/opt/UniConnect"/bin/uniconnect-core-*
ln -s /opt/UniConnect/UniConnect "$P/usr/bin/uniconnect"
cp "$ROOT/packaging/icon-512.png" "$P/usr/share/icons/hicolor/512x512/apps/uniconnect.png"
cp "$SRC/LICENSE" "$P/usr/share/doc/uniconnect/copyright"
cat > "$P/usr/share/applications/uniconnect.desktop" <<'DESK'
[Desktop Entry]
Type=Application
Name=UniConnect
Comment=VPN client: VLESS, Hysteria2, WireGuard, AmneziaWG and more
Comment[ru]=VPN-клиент: VLESS, Hysteria2, WireGuard, AmneziaWG и другие
Exec=uniconnect
Icon=uniconnect
Categories=Network;
Terminal=false
DESK
# systemd-resolved спрашивает имена через каждую сетевую карту отдельно. Чтобы они шли через туннель, программе нужно сказать ему об
# этом, а без этого правила система спрашивала бы пароль при каждом подключении. Разрешено только тому, кто сидит за компьютером.
cat > "$P/usr/share/polkit-1/rules.d/49-uniconnect.rules" <<'RULE'
polkit.addRule(function (action, subject) {
  if (/^org\.freedesktop\.resolve1\.(set-dns-servers|set-domains|set-default-route|revert)$/.test(action.id) && subject.local && subject.active && (subject.isInGroup("sudo") || subject.isInGroup("wheel"))) return polkit.Result.YES;
});
RULE
cat > "$P/DEBIAN/control" <<CTRL
Package: uniconnect
Version: $VER
Architecture: $ARCH
Maintainer: UniConnect <parewes@users.noreply.github.com>
Section: net
Priority: optional
Installed-Size: $(du -sk "$P/opt" | cut -f1)
Depends: libcap2-bin
Recommends: xdg-utils, pkexec | policykit-1
Homepage: https://github.com/parewes/UniConnect
Description: UniConnect VPN client
 Subscriptions and keys of any kind, a tunnel for the whole computer, routes for sites and apps, Cloudflare WARP.
CTRL
cat > "$P/DEBIAN/postinst" <<'POST'
#!/bin/sh
set -e
for f in /opt/UniConnect/bin/uniconnect-core-*; do setcap cap_net_admin,cap_net_bind_service,cap_net_raw+ep "$f" || true; done
command -v update-desktop-database > /dev/null 2>&1 && update-desktop-database -q || true
POST
cat > "$P/DEBIAN/prerm" <<'PRE'
#!/bin/sh
pkill -x UniConnect 2> /dev/null || true
exit 0
PRE
chmod 755 "$P/DEBIAN/postinst" "$P/DEBIAN/prerm"
dpkg-deb --root-owner-group -Zxz --build "$P" "$OUT" > /dev/null
