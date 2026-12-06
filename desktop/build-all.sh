#!/usr/bin/env bash
# Сборка UniConnect (Go) для всех систем: Windows, Linux, macOS — x64 и ARM64.
#   cd desktop && ./build-all.sh                  # всё
#   TARGETS="windows/amd64 linux/arm64" ./build-all.sh
# Результат — dist/release/UniConnect-<версия>-<система>-<архитектура>.zip (Windows) или .tar.gz (Linux, macOS).
# CORE_SRC — исходники uniconnect-core (по умолчанию ../../uniconnect-core), CORE_VER — версия ядра в «О программе».
# Zapret (winws2 + WinDivert) входит только в сборку windows/amd64: драйвер WinDivert есть только для x64.
set -euo pipefail
cd "$(dirname "$0")"
HERE=$(pwd)
ROOT=$(cd .. && pwd)
CORE_SRC=${CORE_SRC:-$ROOT/../uniconnect-core}
VER=$(grep -o 'Version = "[^"]*"' app/backend.go | cut -d'"' -f2)
TARGETS=${TARGETS:-"windows/amd64 windows/arm64 linux/amd64 linux/arm64 darwin/amd64 darwin/arm64"}
OUT=$HERE/dist/release
GOAPP=cmd/uniconnect
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
mkdir -p "$OUT"

echo "== окно: файлы интерфейса из app/renderer"
find "$GOAPP/web" -mindepth 1 ! -name .keep -exec rm -rf {} + 2>/dev/null || true
cp -r "$ROOT/app/renderer/." "$GOAPP/web/"
mkdir -p "$GOAPP/web/assets" && cp "$ROOT/app/assets/"* "$GOAPP/web/assets/"

echo "== ресурсы Windows (значок, права администратора, версия) $VER"
for a in amd64 arm64; do
  (cd "$ROOT/installer" && go run ./tools/winres -arch "$a" -ico "$ROOT/app/assets/icon.ico" -manifest "$HERE/$GOAPP/uniconnect.manifest" \
    -desc UniConnect -file UniConnect -version "$VER" -o "$HERE/$GOAPP/rsrc_windows_$a.syso")
done

TAGS=$(cat "$CORE_SRC/BUILD_TAGS")
LDF=$(cat "$CORE_SRC/BUILD_LDFLAGS")
[ -n "${CORE_VER:-}" ] && LDF=$(sed "s/CoreVersion=[^ ]*/CoreVersion=$CORE_VER/" "$CORE_SRC/BUILD_LDFLAGS")

for t in $TARGETS; do
  os=${t%/*}; arch=${t#*/}
  name=$os-$arch; [ "$os" = darwin ] && name=macos-$arch
  [ "$arch" = amd64 ] && name=${name/amd64/x64}
  ext=""; ldx="-s -w"; ctags="$TAGS"
  [ "$os" = windows ] && ext=".exe" && ldx="-s -w -H windowsgui"
  echo "== $t"
  D="$WORK/$t/UniConnect"; mkdir -p "$D/bin" "$D/config" "$D/runtime"
  touch "$D/config/.keep" "$D/runtime/.keep"
  ( cd "$HERE" && GOOS=$os GOARCH=$arch CGO_ENABLED=0 go build -trimpath -ldflags "$ldx" -o "$D/UniConnect$ext" ./$GOAPP )
  (
    cd "$CORE_SRC"
    if [ "$os" = windows ]; then
      # NaiveProxy: libcronet вшит сжатым и распаковывается при первом использовании
      [ -f "unicore/libcronet_${os}_${arch}.dll.gz" ] || go run ./internal/gencronet -goos "$os" -goarch "$arch" -out "unicore/libcronet_${os}_${arch}.dll.gz" || true
      [ -f "unicore/libcronet_${os}_${arch}.dll.gz" ] && ctags="$TAGS,with_naive_outbound,with_purego"
    fi
    GOOS=$os GOARCH=$arch CGO_ENABLED=0 go build -trimpath -tags "$ctags" -ldflags "$LDF" -o "$D/bin/uniconnect-core$ext" .
  )
  cp "$ROOT/desktop/dist/UniConnect/README.txt" "$D/README.txt" 2>/dev/null || cp "$ROOT/README.md" "$D/README.txt"
  # (папка zapret2-v1.0.8 в репозитории — исходники и документация, в сборку не нужны)
  if [ "$t" = windows/amd64 ]; then mkdir -p "$D/zapret" && (cd "$ROOT/zapret" && tar --exclude='./zapret2-v1.0.8' -cf - .) | tar -xf - -C "$D/zapret"; fi
  # наборы правил маршрутизации, чтобы режим «Правила» работал сразу, без скачивания
  RS=${RULESETS_DIR:-$ROOT/desktop/rulesets}
  if [ -d "$RS" ]; then mkdir -p "$D/runtime/rulesets" && cp "$RS"/* "$D/runtime/rulesets/"; fi
  base="UniConnect-$VER-$name"
  if [ "$os" = windows ]; then
    ( cd "$WORK/$t" && rm -f "$OUT/$base.zip" && zip -qr "$OUT/$base.zip" UniConnect )
  else
    chmod +x "$D/UniConnect" "$D/bin/uniconnect-core"
    ( cd "$ROOT/installer" && go run ./tools/mktar -dir "$WORK/$t" -o "$OUT/$base.tar.gz" )
  fi
done

echo "== установщики Windows (setup.exe): x64 и ARM64"
# для установщика нужен payload.zip: тот же состав, что в zip выше
for a in amd64 arm64; do
  case " $TARGETS " in *" windows/$a "*) ;; *) continue ;; esac
  ( cd "$WORK/windows/$a" && python3 -c "
import os, zipfile
with zipfile.ZipFile('$WORK/payload.zip', 'w', zipfile.ZIP_DEFLATED, compresslevel=9) as z:
    for d, dirs, files in os.walk('UniConnect'):
        dirs.sort()
        for f in sorted(files): z.write(os.path.join(d, f))
" )
  cp "$WORK/payload.zip" "$ROOT/installer/setup/payload.zip"
  # x64 держит прежнее имя: так его находит автообновление уже установленных версий; ARM64 — отдельный файл
  setup=uniconnect-windows-setup.exe; [ "$a" = arm64 ] && setup=uniconnect-windows-arm64-setup.exe
  # без этих ресурсов установщик запускается без прав администратора и не может закрыть работающий UniConnect
  ( cd "$ROOT/installer" && go run ./tools/winres -arch "$a" -ico "$ROOT/app/assets/icon.ico" -manifest setup.manifest -desc "UniConnect Setup" -file uniconnect-windows-setup -version "$VER" -o "setup/rsrc_windows_$a.syso" )
  ( cd "$ROOT/installer" && GOOS=windows GOARCH=$a CGO_ENABLED=0 go build -trimpath -ldflags "-H windowsgui -s -w -X main.version=$VER" -o "$OUT/$setup" ./setup )
done
rm -f "$ROOT/installer/setup/payload.zip"

( cd "$OUT" && : > SHA256SUMS && for f in uniconnect-windows-setup.exe uniconnect-windows-arm64-setup.exe *.zip *.tar.gz; do [ -f "$f" ] && sha256sum "$f" >> SHA256SUMS; done; cat SHA256SUMS )
echo "Готово: $OUT"
