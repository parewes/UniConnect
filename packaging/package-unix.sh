#!/usr/bin/env bash
# Сборка UniConnect для macOS и Linux из готового Electron (без electron-builder).
#   ./packaging/package-unix.sh linux x64     → dist/uniconnect-linux-x64.deb, .AppImage, -portable.tar.gz
#   ./packaging/package-unix.sh linux arm64   → dist/uniconnect-linux-arm64.deb, -portable.tar.gz
#   ./packaging/package-unix.sh darwin arm64  → dist/uniconnect-macos-arm64.dmg (нужен macOS: codesign, hdiutil)
#   ./packaging/package-unix.sh darwin x64    → dist/uniconnect-macos-intel.dmg
set -euo pipefail
OS=${1:?linux или darwin}; ARCH=${2:?x64 или arm64}
ROOT=$(cd "$(dirname "$0")/.." && pwd)
ELECTRON=33.2.1
VER=$(grep -m1 '"version"' "$ROOT/app/package.json" | sed 's/.*"\([0-9.]*\)".*/\1/')
OUT="$ROOT/dist"; WORK=$(mktemp -d); mkdir -p "$OUT"
trap 'rm -rf "$WORK"' EXIT

fetch() { curl -fL --retry 3 -o "$2" "$1" || curl -fL --retry 3 -o "$2" "${1/github.com\/electron\/electron\/releases\/download\/v/npmmirror.com\/mirrors\/electron\/}"; }
ZIP="electron-v$ELECTRON-$OS-$ARCH.zip"
echo "== Electron $ELECTRON ($OS-$ARCH)"
if [ -n "${ELECTRON_ZIP:-}" ]; then cp "$ELECTRON_ZIP" "$WORK/$ZIP"; else fetch "https://github.com/electron/electron/releases/download/v$ELECTRON/$ZIP" "$WORK/$ZIP"; fi  # ELECTRON_ZIP — свой архив (проверка без сети)

# код программы: app/ (без тестов) + оболочка; config и runtime создаются в папке пользователя
copy_payload() {
  local res=$1
  mkdir -p "$res/app" "$res/uniconnect"
  cp -R "$ROOT/launcher/electron-stub/." "$res/app/"
  ( cd "$ROOT" && tar --exclude='app/test' --exclude='*/node_modules' -cf - app ) | tar -xf - -C "$res/uniconnect"
  rm -f "$res/default_app.asar"
}

if [ "$OS" = linux ]; then
  NAME="uniconnect-linux-$ARCH"
  DIR="$WORK/$NAME"; mkdir -p "$DIR"
  (cd "$DIR" && unzip -q "$WORK/$ZIP")
  mv "$DIR/electron" "$DIR/uniconnect"
  copy_payload "$DIR/resources"
  cp "$ROOT/packaging/icon-512.png" "$DIR/uniconnect.png"
  cat > "$DIR/uniconnect.desktop" <<DESK
[Desktop Entry]
Type=Application
Name=UniConnect
Comment=VPN client: Xray, sing-box, WARP
Exec=uniconnect %U
Icon=uniconnect
Categories=Network;
Terminal=false
StartupWMClass=UniConnect
DESK
  echo "== tar.gz"
  tar -C "$WORK" -czf "$OUT/$NAME-portable.tar.gz" "$NAME"
  echo "== deb"
  DEBARCH=$([ "$ARCH" = x64 ] && echo amd64 || echo arm64)
  PKG="$WORK/deb"; mkdir -p "$PKG/DEBIAN" "$PKG/opt" "$PKG/usr/bin" "$PKG/usr/share/applications" "$PKG/usr/share/icons/hicolor/512x512/apps"
  cp -R "$DIR" "$PKG/opt/UniConnect"
  ln -s /opt/UniConnect/uniconnect "$PKG/usr/bin/uniconnect"
  sed 's#^Exec=uniconnect#Exec=/opt/UniConnect/uniconnect#' "$DIR/uniconnect.desktop" > "$PKG/usr/share/applications/uniconnect.desktop"
  cp "$ROOT/packaging/icon-512.png" "$PKG/usr/share/icons/hicolor/512x512/apps/uniconnect.png"
  cat > "$PKG/DEBIAN/control" <<CTRL
Package: uniconnect
Version: $VER
Architecture: $DEBARCH
Maintainer: UniConnect contributors
Section: net
Priority: optional
Depends: libgtk-3-0 | libgtk-3-0t64, libnss3, libasound2 | libasound2t64, libxss1, libgbm1
Recommends: libcap2-bin, policykit-1 | pkexec
Description: UniConnect VPN client
 Xray and sing-box cores, TUN mode, Cloudflare WARP, traffic panel.
CTRL
  chmod -R u+rwX,go+rX "$PKG/opt"
  dpkg-deb --root-owner-group --build "$PKG" "$OUT/$NAME.deb" >/dev/null
  if [ "$ARCH" = x64 ] && [ -z "${SKIP_APPIMAGE:-}" ]; then
    echo "== AppImage"
    APPDIR="$WORK/UniConnect.AppDir"; cp -R "$DIR" "$APPDIR"
    cat > "$APPDIR/AppRun" <<'RUN'
#!/bin/sh
HERE="$(dirname "$(readlink -f "$0")")"
exec "$HERE/uniconnect" "$@"
RUN
    chmod +x "$APPDIR/AppRun"
    fetch "https://github.com/AppImage/appimagetool/releases/download/continuous/appimagetool-x86_64.AppImage" "$WORK/appimagetool"
    chmod +x "$WORK/appimagetool"
    ARCH=x86_64 "$WORK/appimagetool" --appimage-extract-and-run "$APPDIR" "$OUT/$NAME.AppImage"
  fi
elif [ "$OS" = darwin ]; then
  NAME="uniconnect-macos-$([ "$ARCH" = arm64 ] && echo arm64 || echo intel)"
  (cd "$WORK" && ditto -x -k "$WORK/$ZIP" "$WORK/el")
  APP="$WORK/dmg/UniConnect.app"; mkdir -p "$WORK/dmg"
  mv "$WORK/el/Electron.app" "$APP"
  RES="$APP/Contents/Resources"
  copy_payload "$RES"
  # значок .icns из PNG
  ICONSET="$WORK/icon.iconset"; mkdir -p "$ICONSET"
  for s in 16 32 128 256 512; do
    sips -z $s $s "$ROOT/packaging/icon-512.png" --out "$ICONSET/icon_${s}x${s}.png" >/dev/null
    d=$((s * 2)); [ $d -le 512 ] && sips -z $d $d "$ROOT/packaging/icon-512.png" --out "$ICONSET/icon_${s}x${s}@2x.png" >/dev/null
  done
  iconutil -c icns "$ICONSET" -o "$RES/uniconnect.icns"
  PL="$APP/Contents/Info.plist"
  /usr/libexec/PlistBuddy -c "Set :CFBundleName UniConnect" "$PL"
  /usr/libexec/PlistBuddy -c "Set :CFBundleDisplayName UniConnect" "$PL" 2>/dev/null || /usr/libexec/PlistBuddy -c "Add :CFBundleDisplayName string UniConnect" "$PL"
  /usr/libexec/PlistBuddy -c "Set :CFBundleIdentifier com.uniconnect.app" "$PL"
  /usr/libexec/PlistBuddy -c "Set :CFBundleIconFile uniconnect.icns" "$PL"
  /usr/libexec/PlistBuddy -c "Set :CFBundleShortVersionString $VER" "$PL"
  /usr/libexec/PlistBuddy -c "Set :CFBundleVersion $VER" "$PL"
  # без платной подписи Apple: подпись «ad-hoc», иначе на Apple Silicon изменённый пакет не запустится
  codesign --force --deep --sign - "$APP"
  ln -s /Applications "$WORK/dmg/Applications"
  echo "== dmg"
  hdiutil create -volname UniConnect -srcfolder "$WORK/dmg" -ov -format UDZO "$OUT/$NAME.dmg"
else
  echo "Неизвестная система: $OS" >&2; exit 1
fi
ls -la "$OUT"
