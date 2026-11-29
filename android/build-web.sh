#!/usr/bin/env bash
# Копирует общие модули UniConnect (разбор ссылок и подписок, генератор конфига sing-box)
# из app/src в ресурсы Android-приложения. Запускается перед сборкой APK (локально и в GitHub Actions).
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
src="$here/../app/src"
dst="$here/app/src/main/assets/web/lib"
rm -rf "$dst"
mkdir -p "$dst/vendor"
for f in links.js clash.js subscription.js jsonsub.js awg.js singbox.js xray.js cores.js profile.js presets.js apps.js rulesets.js; do
  cp "$src/$f" "$dst/$f"
done
cp "$src/vendor/yaml.mjs" "$dst/vendor/yaml.mjs"
echo "web/lib: $(ls "$dst" | wc -l) файлов"
