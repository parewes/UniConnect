#!/usr/bin/env bash
# Установщик версии на Go: uniconnect-windows-setup.exe ставит её поверх прежней (Electron) — как кнопка «Обновить»:
# закрывает программу, заменяет файлы, config и runtime не трогает.
#   cd installer && ./build-go.sh        (CORE_SRC — исходники uniconnect-core, по умолчанию ../../uniconnect-core;
#                                         CORE_VER — версия ядра в «О программе», по умолчанию из BUILD_LDFLAGS)
set -euo pipefail
cd "$(dirname "$0")"
ROOT=$(cd .. && pwd)
CORE_SRC=${CORE_SRC:-$ROOT/../uniconnect-core}
VER=$(grep -o 'Version = "[^"]*"' "$ROOT/desktop/app/backend.go" | cut -d'"' -f2)
ICO="$ROOT/app/assets/icon.ico"
GOAPP="$ROOT/desktop/cmd/uniconnect"
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

echo "== окно: файлы интерфейса из app/renderer"
find "$GOAPP/web" -mindepth 1 ! -name .keep -exec rm -rf {} + 2>/dev/null || true
cp -r "$ROOT/app/renderer/." "$GOAPP/web/" && mkdir -p "$GOAPP/web/assets" && cp "$ROOT/app/assets/"* "$GOAPP/web/assets/"

echo "== ресурсы (значок, права администратора, версия) $VER"
go run ./tools/winres -ico "$ICO" -manifest "$GOAPP/uniconnect.manifest" -desc "UniConnect" -file UniConnect -version "$VER" -o "$GOAPP/rsrc_windows_amd64.syso"

echo "== UniConnect.exe и ядро"
mkdir -p "$TMP/UniConnect/bin" "$TMP/UniConnect/config" "$TMP/UniConnect/runtime"
( cd "$ROOT/desktop" && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o "$TMP/UniConnect/UniConnect.exe" ./cmd/uniconnect )
# ядро: как в release.yml ядра — для Windows с NaiveProxy (libcronet.dll вшит сжатым и распаковывается при первом naive)
(
  cd "$CORE_SRC"
  [ -f unicore/libcronet_windows_amd64.dll.gz ] || go run ./internal/gencronet -goos windows -goarch amd64 -out unicore/libcronet_windows_amd64.dll.gz
  LDF="$(cat BUILD_LDFLAGS)"
  [ -n "${CORE_VER:-}" ] && LDF="$(sed "s/CoreVersion=[^ ]*/CoreVersion=$CORE_VER/" BUILD_LDFLAGS)"
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -tags "$(cat BUILD_TAGS),with_naive_outbound,with_purego" -ldflags "$LDF" -o "$TMP/UniConnect/bin/uniconnect-core.exe" .
)
touch "$TMP/UniConnect/config/.keep" "$TMP/UniConnect/runtime/.keep"
cp -r "$ROOT/zapret" "$TMP/UniConnect/zapret"   # сборка Zapret (winws + WinDivert), как в прежней версии

echo "== установщик"
cp setup/payload.zip "$TMP/payload.electron.zip" 2>/dev/null || true
( cd "$TMP" && python3 -c "
import os, zipfile
with zipfile.ZipFile('payload.zip', 'w', zipfile.ZIP_DEFLATED, compresslevel=9) as z:
    for d, dirs, files in os.walk('UniConnect'):
        dirs.sort()
        for f in sorted(files): z.write(os.path.join(d, f))
" )
cp "$TMP/payload.zip" setup/payload.zip
mkdir -p "$ROOT/dist"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-H windowsgui -s -w -X main.version=$VER" -o "$ROOT/dist/uniconnect-windows-setup.exe" ./setup
[ -f "$TMP/payload.electron.zip" ] && cp "$TMP/payload.electron.zip" setup/payload.zip   # установщик Electron-версии собирается как прежде
ls -la "$ROOT/dist/uniconnect-windows-setup.exe"
