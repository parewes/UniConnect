#!/bin/sh
# Сборка UniConnect (Go) для Windows: окно из app/renderer, ядро из uniconnect-core. Результат — dist/UniConnect-<версия>-windows-x64.zip
# CORE_SRC — папка исходников uniconnect-core (по умолчанию ../../uniconnect-core).
set -e
cd "$(dirname "$0")"
HERE=$(pwd)
CORE_SRC=${CORE_SRC:-$HERE/../../uniconnect-core}
VER=$(grep -o 'Version = "[^"]*"' app/backend.go | cut -d'"' -f2)
WEB=cmd/uniconnect/web
find "$WEB" -mindepth 1 ! -name .keep -exec rm -rf {} + 2>/dev/null || true
cp -r ../app/renderer/. "$WEB/"
mkdir -p "$WEB/assets" && cp ../app/assets/* "$WEB/assets/"
go run github.com/akavel/rsrc@v0.10.2 -arch amd64 -manifest cmd/uniconnect/uniconnect.manifest -ico ../app/assets/icon.ico -o cmd/uniconnect/rsrc_windows_amd64.syso
OUT=dist/UniConnect
rm -rf "$OUT" && mkdir -p "$OUT"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o "$OUT/UniConnect.exe" ./cmd/uniconnect
( cd "$CORE_SRC" && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -tags "$(cat BUILD_TAGS 2>/dev/null)" -ldflags "-s -w $(cat BUILD_LDFLAGS 2>/dev/null)" -o "$HERE/$OUT/uniconnect-core.exe" ./cmd/uniconnect-core )
( cd dist && rm -f "UniConnect-$VER-windows-x64.zip" && zip -qr "UniConnect-$VER-windows-x64.zip" UniConnect )
echo "dist/UniConnect-$VER-windows-x64.zip"
