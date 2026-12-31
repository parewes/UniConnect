#!/usr/bin/env bash
# UniConnect.app и образ DMG из готового архива macOS (desktop/build-all.sh). Нужен macOS: swiftc, iconutil, codesign, hdiutil.
#   packaging/macos/build-dmg.sh UniConnect-2.1.0-macos-arm64.tar.gz <куда положить>
set -euo pipefail
[ $# -eq 2 ] || { echo "Usage: $0 <UniConnect-VERSION-macos-ARCH.tar.gz> <output-directory>" >&2; exit 2; }
ARCHIVE=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
mkdir -p "$2"
OUT=$(cd "$2" && pwd)
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
name=$(basename "$ARCHIVE" .tar.gz)
arch=${name##*-}
rest=${name%-macos-*}
VER=${rest#UniConnect-}
target=arm64; [ "$arch" = x64 ] && target=x86_64
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
mkdir -p "$TMP/unpack" "$TMP/stage"
tar -xzf "$ARCHIVE" -C "$TMP/unpack"
SRC="$TMP/unpack/UniConnect"
[ -x "$SRC/UniConnect" ] && [ -f "$SRC/bin/cores.json" ] || { echo "The archive does not contain UniConnect and its cores." >&2; exit 1; }

APP="$TMP/stage/UniConnect.app"
RES="$APP/Contents/Resources"
mkdir -p "$APP/Contents/MacOS" "$RES"
cp -R "$SRC/UniConnect" "$SRC/bin" "$SRC/licenses" "$SRC/LICENSE" "$RES/"
chmod 755 "$RES/UniConnect" "$RES"/bin/uniconnect-core-*
swiftc -O -target "$target-apple-macos12" -framework Cocoa -framework WebKit "$ROOT/packaging/macos/App.swift" -o "$APP/Contents/MacOS/UniConnect"

cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleDevelopmentRegion</key><string>ru</string>
  <key>CFBundleExecutable</key><string>UniConnect</string>
  <key>CFBundleIdentifier</key><string>app.uniconnect.desktop</string>
  <key>CFBundleIconFile</key><string>UniConnect</string>
  <key>CFBundleName</key><string>UniConnect</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>$VER</string>
  <key>CFBundleVersion</key><string>$VER</string>
  <key>LSMinimumSystemVersion</key><string>12.0</string>
  <key>NSHighResolutionCapable</key><true/>
  <key>NSAppTransportSecurity</key><dict><key>NSAllowsLocalNetworking</key><true/></dict>
</dict></plist>
PLIST

ICONSET="$TMP/UniConnect.iconset"
mkdir -p "$ICONSET"
for spec in '16 16x16' '32 16x16@2x' '32 32x32' '64 32x32@2x' '128 128x128' '256 128x128@2x' '256 256x256' '512 256x256@2x' '512 512x512' '1024 512x512@2x'; do
  sips -s format png -z "${spec%% *}" "${spec%% *}" "$ROOT/packaging/icon-512.png" --out "$ICONSET/icon_${spec#* }.png" > /dev/null
done
iconutil -c icns "$ICONSET" -o "$RES/UniConnect.icns"
# Подписи Apple нет, поэтому подпись «на месте»: без неё Apple Silicon программу не запустит
for f in "$RES"/bin/uniconnect-core-* "$RES/UniConnect"; do codesign --force -s - "$f"; done
codesign --force -s - "$APP"
codesign --verify --strict "$APP"

# после подписи файлы ядер другие: их суммы в cores.json — тоже
python3 - "$RES/bin" <<'PY'
import hashlib, json, os, sys
d = sys.argv[1]; f = os.path.join(d, "cores.json"); m = json.load(open(f))
for c in m["cores"]:
    b = open(os.path.join(d, c["file"]), "rb").read(); c["sha256"], c["size"] = hashlib.sha256(b).hexdigest(), len(b)
json.dump(m, open(f, "w"), indent=2)
PY
codesign --force -s - "$APP"
ln -s /Applications "$TMP/stage/Applications"
DMG="$OUT/$name.dmg"
rm -f "$DMG"
hdiutil create -quiet -volname "UniConnect $VER" -srcfolder "$TMP/stage" -ov -format UDZO "$DMG"
echo "Created $DMG"
