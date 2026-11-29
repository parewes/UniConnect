#!/usr/bin/env bash
# Сборка UniConnect.exe (лаунчер) и UniConnect-windows-setup.exe (установщик) из Linux или Windows с Go 1.22+.
#   cd installer && ./build.sh            → ../dist/UniConnect-windows-setup.exe
set -euo pipefail
cd "$(dirname "$0")"
ROOT=$(cd .. && pwd)
VER=$(node -p "require('$ROOT/app/package.json').version" 2>/dev/null || grep -m1 '"version"' "$ROOT/app/package.json" | sed 's/.*"\([0-9.]*\)".*/\1/')
ICO="$ROOT/app/assets/icon.ico"
export GOOS=windows GOARCH=amd64 CGO_ENABLED=0
mkdir -p "$ROOT/dist"

echo "== ресурсы (иконка, манифест, версия) $VER"
GOOS= GOARCH= go run ./tools/winres -ico "$ICO" -manifest launcher.manifest -desc "UniConnect" -file UniConnect -version "$VER" -o launcher/rsrc_windows_amd64.syso
GOOS= GOARCH= go run ./tools/winres -ico "$ICO" -manifest setup.manifest -desc "Установка UniConnect" -file UniConnect-windows-setup -version "$VER" -o setup/rsrc_windows_amd64.syso

echo "== лаунчер UniConnect.exe"
go build -trimpath -ldflags "-H windowsgui -s -w" -o "$ROOT/UniConnect.exe" ./launcher

echo "== содержимое установщика"
TMP=$(mktemp -d)
mkdir -p "$TMP/UniConnect"
( cd "$ROOT" && tar --exclude='./installer' --exclude='./dist' --exclude='./android' --exclude='./.git' --exclude='./config/*' --exclude='./runtime/*' \
    --exclude='./Собрать UniConnect.exe.bat' --exclude='./launcher/UniConnect.cs' --exclude='*/node_modules' -cf - . ) | tar -xf - -C "$TMP/UniConnect"
touch "$TMP/UniConnect/config/.keep" "$TMP/UniConnect/runtime/.keep"
rm -f setup/payload.zip
( cd "$TMP" && python3 - <<'PY'
import os, zipfile
with zipfile.ZipFile(os.path.join(os.environ.get('OUT', '.'), 'payload.zip'), 'w', zipfile.ZIP_DEFLATED, compresslevel=9) as z:
    for d, dirs, files in os.walk('UniConnect'):
        dirs.sort()
        for f in sorted(files):
            z.write(os.path.join(d, f))
PY
) 
mv "$TMP/payload.zip" setup/payload.zip
rm -rf "$TMP"

echo "== установщик"
go build -trimpath -ldflags "-H windowsgui -s -w -X main.version=$VER" -o "$ROOT/dist/UniConnect-windows-setup.exe" ./setup
ls -la "$ROOT/UniConnect.exe" "$ROOT/dist/UniConnect-windows-setup.exe"
