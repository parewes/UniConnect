#!/usr/bin/env bash
# Сборка UniConnect для всех систем: Windows, Linux, macOS — x64 и ARM64, с тремя профилями собственного ядра в каждой.
#   cd desktop && ./build-all.sh                              # всё
#   TARGETS="windows/amd64 linux/arm64" ./build-all.sh
# Результат — dist/release: архивы UniConnect-<версия>-<система>-<архитектура> (.zip, .tar.gz), установщики Windows и пакеты .deb.
# CORE_SRC — исходники uniconnect-core (по умолчанию ../../uniconnect-core).
# Образы DMG делаются из архивов macOS на самой macOS: packaging/macos/build-dmg.sh.
set -euo pipefail
cd "$(dirname "$0")"
HERE=$(pwd)
ROOT=$(cd .. && pwd)
CORE_SRC=$(cd "${CORE_SRC:-$ROOT/../uniconnect-core}" && pwd)
VER=$(sed -n 's/^const Version = "\([^"]*\)".*/\1/p' app/backend.go | head -n 1)
TARGETS=${TARGETS:-"windows/amd64 windows/arm64 linux/amd64 linux/arm64 darwin/amd64 darwin/arm64"}
OUT=$HERE/dist/release
GOAPP=cmd/uniconnect
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
mkdir -p "$OUT" "$WORK/cores"

echo "== окно: файлы интерфейса из app/renderer"
find "$GOAPP/web" -mindepth 1 ! -name .keep -exec rm -rf {} + 2> /dev/null || true
cp -r "$ROOT/app/renderer/." "$GOAPP/web/"
mkdir -p "$GOAPP/web/assets" && cp "$ROOT/app/assets/"* "$GOAPP/web/assets/"

echo "== ресурсы Windows (значок, права администратора, версия) $VER"
for a in amd64 arm64; do
  (cd "$ROOT/installer" && go run ./tools/winres -arch "$a" -ico "$ROOT/app/assets/icon.ico" -manifest "$HERE/$GOAPP/uniconnect.manifest" \
    -desc UniConnect -file UniConnect -version "$VER" -o "$HERE/$GOAPP/rsrc_windows_$a.syso")
done

echo "== ядра"
# shellcheck disable=SC2086
(cd "$CORE_SRC" && bash scripts/build.sh "$WORK/cores" $TARGETS)

for t in $TARGETS; do
  os=${t%/*} arch=${t#*/}
  short=$arch; [ "$arch" = amd64 ] && short=x64
  name=$os-$short; [ "$os" = darwin ] && name=macos-$short
  ext="" flags="-s -w"
  [ "$os" = windows ] && ext=.exe && flags="-s -w -H windowsgui"
  echo "== $t"
  D="$WORK/$t/UniConnect"
  mkdir -p "$D/bin" "$D/config" "$D/runtime"
  touch "$D/config/.keep" "$D/runtime/.keep"
  GOOS=$os GOARCH=$arch CGO_ENABLED=0 go build -trimpath -ldflags "$flags" -o "$D/UniConnect$ext" "./$GOAPP"
  go run ./tools/corepack -from "$WORK/cores" -to "$D/bin" -os "$os" -arch "$arch"
  # драйвер WinDivert есть только для Windows x64: Zapret работает там
  [ "$t" != windows/amd64 ] || go run ./tools/driverpack -to "$D/bin/windivert"
  go run ./tools/licpack -core "$CORE_SRC" -to "$D/licenses" -targets "$t"
  for f in GPL-3.0 NOTICE-core libraries README; do # ядро под GPL-3.0: без её текста и ссылки на исходный код раздавать его нельзя
    [ -s "$D/licenses/$f.txt" ] || { echo "нет licenses/$f.txt" >&2; exit 1; }
  done
  cp "$ROOT/LICENSE" "$D/LICENSE"
  printf '{\n  "desktop_commit": "%s",\n  "core_commit": "%s",\n  "go": "%s"\n}\n' "$(git -C "$ROOT" rev-parse HEAD)" "$(git -C "$CORE_SRC" rev-parse HEAD)" "$(go env GOVERSION)" > "$D/build.json"
  base="UniConnect-$VER-$name"
  case $os in
    windows)
      python3 - "$WORK/$t" "$OUT/$base.zip" "$WORK/payload.zip" <<'PY'
import os, sys, zipfile
root, *names = sys.argv[1:]
files = sorted(os.path.join(d, f) for d, _, fs in os.walk(os.path.join(root, "UniConnect")) for f in fs)
for name in names:
    with zipfile.ZipFile(name, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as z:
        for f in files:  # без времени файлов: из одинаковых файлов — одинаковый архив
            i = zipfile.ZipInfo(os.path.relpath(f, root).replace(os.sep, "/"), (2026, 1, 1, 0, 0, 0))
            i.compress_type, i.external_attr = zipfile.ZIP_DEFLATED, 0o644 << 16
            with open(f, "rb") as r: z.writestr(i, r.read(), compresslevel=9)
PY
      cp "$WORK/payload.zip" "$ROOT/installer/setup/payload.zip"
      # x64 держит прежнее имя: так его находит автообновление уже установленных версий; ARM64 — отдельный файл
      setup=uniconnect-windows-setup.exe; [ "$arch" = arm64 ] && setup=uniconnect-windows-arm64-setup.exe
      (cd "$ROOT/installer" && go run ./tools/winres -arch "$arch" -ico "$ROOT/app/assets/icon.ico" -manifest setup.manifest -desc "UniConnect Setup" -file uniconnect-windows-setup -version "$VER" -o "setup/rsrc_windows_$arch.syso" &&
        GOOS=windows GOARCH=$arch CGO_ENABLED=0 go build -trimpath -ldflags "-H windowsgui -s -w -X main.version=$VER" -o "$OUT/$setup" ./setup)
      rm -f "$ROOT/installer/setup/payload.zip"
      ;;
    *)
      chmod +x "$D/UniConnect" "$D"/bin/uniconnect-core-*
      (cd "$ROOT/installer" && go run ./tools/mktar -dir "$WORK/$t" -o "$OUT/$base.tar.gz")
      [ "$os" != linux ] || bash "$ROOT/packaging/linux/make-deb.sh" "$D" "$arch" "$VER" "$OUT/uniconnect-$VER-linux-$short.deb"
      ;;
  esac
done
cp "$WORK"/cores/uniconnect-core-* "$WORK/cores/SHA256SUMS" "$(mkdir -p "$HERE/dist/cores" && echo "$HERE/dist/cores")/"
ls -l "$OUT"
