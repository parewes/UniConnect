#!/usr/bin/env bash
# Комплект для Windows x64: папка программы с тремя ядрами, архив с ней, установщик, манифест и контрольные суммы.
#   cd installer && ./build-go.sh
#   CORE_SRC — исходники uniconnect-core (по умолчанию ../../uniconnect-core)
#   PROGRAM  — уже собранная и проверенная папка UniConnect: тогда упаковывается она, байт в байт
#   OUT      — куда положить (по умолчанию ../dist)
# Установщик ставит программу поверх прежней, как кнопка «Обновить»: config и runtime не трогает.
set -euo pipefail
cd "$(dirname "$0")"
ROOT=$(cd .. && pwd)
CORE_SRC=${CORE_SRC:-$ROOT/../uniconnect-core}
OUT=${OUT:-$ROOT/dist}
VER=$(grep -o 'Version = "[^"]*"' "$ROOT/desktop/app/backend.go" | head -n 1 | cut -d'"' -f2)
GOAPP="$ROOT/desktop/cmd/uniconnect"
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
P="$TMP/UniConnect"
mkdir -p "$OUT"
OUT=$(cd "$OUT" && pwd)

if [ -n "${PROGRAM:-}" ]; then
  echo "== готовая программа: $PROGRAM"
  cp -r "$PROGRAM" "$P"
else
  echo "== окно: файлы интерфейса из app/renderer"
  find "$GOAPP/web" -mindepth 1 ! -name .keep -exec rm -rf {} + 2>/dev/null || true
  cp -r "$ROOT/app/renderer/." "$GOAPP/web/" && mkdir -p "$GOAPP/web/assets" && cp "$ROOT/app/assets/"* "$GOAPP/web/assets/"
  echo "== ресурсы (значок, права администратора, версия) $VER"
  go run ./tools/winres -arch amd64 -ico "$ROOT/app/assets/icon.ico" -manifest "$GOAPP/uniconnect.manifest" -desc UniConnect -file UniConnect -version "$VER" -o "$GOAPP/rsrc_windows_amd64.syso"
  echo "== UniConnect.exe"
  mkdir -p "$P/bin" "$TMP/cores"
  (cd "$ROOT/desktop" && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o "$P/UniConnect.exe" ./cmd/uniconnect)
  echo "== три ядра и драйвер WinDivert"
  (cd "$CORE_SRC" && bash scripts/build.sh "$TMP/cores" windows/amd64)
  (cd "$ROOT/desktop" && go run ./tools/corepack -from "$TMP/cores" -to "$P/bin" -os windows -arch amd64 && go run ./tools/driverpack -to "$P/bin/windivert")
  echo "== лицензии"
  (cd "$ROOT/desktop" && go run ./tools/licpack -core "$CORE_SRC" -to "$P/licenses")
fi
for f in GPL-3.0 NOTICE-core libraries README; do # ядро под GPL-3.0: без её текста и ссылки на исходный код раздавать его нельзя
  [ -s "$P/licenses/$f.txt" ] || { echo "нет licenses/$f.txt" >&2; exit 1; }
done
mkdir -p "$P/config" "$P/runtime"
touch "$P/config/.keep" "$P/runtime/.keep"
cp "$ROOT/LICENSE" "$P/LICENSE"

echo "== архив"
python3 - "$TMP" "$OUT" "$VER" <<'EOF'
import hashlib, json, os, sys, zipfile
tmp, out, ver = sys.argv[1:4]
root = os.path.join(tmp, "UniConnect")
files = []
for d, dirs, names in os.walk(root):
    dirs.sort()
    files += [os.path.join(d, n) for n in sorted(names)]
def pack(name):
    with zipfile.ZipFile(name, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as z:
        for f in files: # без времени файлов: из одинаковых файлов — одинаковый архив
            i = zipfile.ZipInfo(os.path.relpath(f, tmp).replace(os.sep, "/"), (2026, 1, 1, 0, 0, 0))
            i.compress_type, i.external_attr = zipfile.ZIP_DEFLATED, 0o644 << 16
            with open(f, "rb") as r: z.writestr(i, r.read(), compresslevel=9)
pack(os.path.join(tmp, "payload.zip"))
pack(os.path.join(out, f"UniConnect-{ver}-updated-windows-x64.zip"))
listed = []
for f in files:
    with open(f, "rb") as r: b = r.read()
    listed.append({"path": os.path.relpath(f, root).replace(os.sep, "/"), "size": len(b), "sha256": hashlib.sha256(b).hexdigest()})
about = {}
try:
    with open(os.path.join(root, "build.json"), encoding="utf-8") as r: about = json.load(r)
except OSError: pass
with open(os.path.join(out, "manifest.json"), "w", encoding="utf-8", newline="\n") as w:
    json.dump({"name": "UniConnect", "version": ver, "platform": "windows-x64", **about, "files": listed}, w, ensure_ascii=False, indent=2)
    w.write("\n")
EOF

echo "== установщик"
[ ! -f setup/payload.zip ] || cp setup/payload.zip "$TMP/payload.before.zip"
cp "$TMP/payload.zip" setup/payload.zip
go run ./tools/winres -arch amd64 -ico "$ROOT/app/assets/icon.ico" -manifest setup.manifest -desc "UniConnect Setup" -file uniconnect-windows-setup -version "$VER" -o setup/rsrc_windows_amd64.syso
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-H windowsgui -s -w -X main.version=$VER" -o "$OUT/uniconnect-windows-setup.exe" ./setup
rm -f setup/payload.zip
[ ! -f "$TMP/payload.before.zip" ] || cp "$TMP/payload.before.zip" setup/payload.zip
(cd "$OUT" && sha256sum "UniConnect-$VER-updated-windows-x64.zip" uniconnect-windows-setup.exe manifest.json > SHA256SUMS && ls -l && cat SHA256SUMS)
