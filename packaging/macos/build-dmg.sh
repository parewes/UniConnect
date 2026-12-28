#!/usr/bin/env bash
# Package the existing Apple Silicon release archive as a drag-and-drop macOS app.
set -euo pipefail

if [[ $# -ne 2 ]]; then
  echo "Usage: $0 <UniConnect-2.1.0-macos-arm64.tar.gz> <output-directory>" >&2
  exit 2
fi

ARCHIVE=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
OUT=$(mkdir -p "$2" && cd "$2" && pwd)
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

mkdir -p "$TMP/unpack" "$TMP/stage" "$OUT"
tar -xzf "$ARCHIVE" -C "$TMP/unpack"
SRC="$TMP/unpack/UniConnect"
[[ -x "$SRC/UniConnect" && -x "$SRC/bin/uniconnect-core" ]] || {
  echo "The archive does not contain the UniConnect app and core binaries." >&2
  exit 1
}

APP="$TMP/stage/UniConnect.app"
CONTENTS="$APP/Contents"
RES="$CONTENTS/Resources"
mkdir -p "$CONTENTS/MacOS" "$RES/bin" "$RES/runtime"
cp "$SRC/UniConnect" "$RES/UniConnect"
cp "$SRC/bin/uniconnect-core" "$RES/bin/uniconnect-core"
cp "$SRC/README.txt" "$RES/README.txt"
cp -R "$SRC/runtime/." "$RES/runtime/"
chmod 755 "$RES/UniConnect" "$RES/bin/uniconnect-core"

# Launch Services starts this executable without opening Terminal. The app itself
# serves the UI locally and opens it in the user's default browser.
cat > "$CONTENTS/MacOS/UniConnect" <<'LAUNCHER'
#!/bin/bash
HERE="$(cd "$(dirname "$0")/../Resources" && pwd)"
exec "$HERE/UniConnect" "$@"
LAUNCHER
chmod 755 "$CONTENTS/MacOS/UniConnect"

cat > "$CONTENTS/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleDevelopmentRegion</key><string>ru</string>
  <key>CFBundleExecutable</key><string>UniConnect</string>
  <key>CFBundleIdentifier</key><string>app.uniconnect.desktop</string>
  <key>CFBundleIconFile</key><string>UniConnect</string>
  <key>CFBundleName</key><string>UniConnect</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>2.1.0</string>
  <key>CFBundleVersion</key><string>2.1.0</string>
  <key>LSMinimumSystemVersion</key><string>11.0</string>
  <key>NSHighResolutionCapable</key><true/>
</dict></plist>
PLIST

ICONSET="$TMP/UniConnect.iconset"
mkdir -p "$ICONSET"
ICON="$ROOT/app/assets/icon.png"
for spec in '16 16x16' '32 16x16@2x' '32 32x32' '64 32x32@2x' '128 128x128' '256 128x128@2x' '256 256x256' '512 256x256@2x' '512 512x512' '1024 512x512@2x'; do
  size=${spec%% *}; name=${spec#* }
  sips -s format png -z "$size" "$size" "$ICON" --out "$ICONSET/icon_$name.png" >/dev/null
done
iconutil -c icns "$ICONSET" -o "$RES/UniConnect.icns"

DMG_ROOT="$TMP/stage"
ln -s /Applications "$DMG_ROOT/Applications"
DMG="$OUT/UniConnect-2.1.0-macos-arm64.dmg"
rm -f "$DMG"
hdiutil create -quiet -volname "UniConnect 2.1.0" -srcfolder "$DMG_ROOT" -ov -format UDZO "$DMG"
shasum -a 256 "$DMG" > "$DMG.sha256"
echo "Created $DMG"
