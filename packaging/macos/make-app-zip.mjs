import fs from 'node:fs';
import path from 'node:path';
import zlib from 'node:zlib';

const [archivePath, outputPath] = process.argv.slice(2);
if (!archivePath || !outputPath) {
  console.error('Usage: node make-app-zip.mjs <macos-arm64.tar.gz> <output.zip>');
  process.exit(2);
}

const launcher = `#!/bin/bash
set -e
APP_RESOURCES="$(cd "$(dirname "$0")/../Resources" && pwd)"
SUPPORT="$HOME/Library/Application Support/UniConnect"
if [[ ! -x "$SUPPORT/UniConnect/UniConnect" ]]; then
  mkdir -p "$SUPPORT"
  /usr/bin/tar -xzf "$APP_RESOURCES/UniConnect-2.0.0-macos-arm64.tar.gz" -C "$SUPPORT"
fi
exec "$SUPPORT/UniConnect/UniConnect" "$@"
`;
const plist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleDevelopmentRegion</key><string>ru</string>
  <key>CFBundleExecutable</key><string>UniConnect</string>
  <key>CFBundleIdentifier</key><string>app.uniconnect.desktop</string>
  <key>CFBundleName</key><string>UniConnect</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>2.0.0</string>
  <key>CFBundleVersion</key><string>2.0.0</string>
  <key>LSMinimumSystemVersion</key><string>11.0</string>
</dict></plist>
`;

const crcTable = new Uint32Array(256);
for (let n = 0; n < 256; n++) {
  let c = n;
  for (let k = 0; k < 8; k++) c = (c & 1) ? (0xedb88320 ^ (c >>> 1)) : (c >>> 1);
  crcTable[n] = c >>> 0;
}
function crc32(buf) {
  let c = 0xffffffff;
  for (const byte of buf) c = crcTable[(c ^ byte) & 0xff] ^ (c >>> 8);
  return (c ^ 0xffffffff) >>> 0;
}
function dosDateTime() {
  const d = new Date();
  return { date: ((d.getFullYear() - 1980) << 9) | ((d.getMonth() + 1) << 5) | d.getDate(), time: (d.getHours() << 11) | (d.getMinutes() << 5) | Math.floor(d.getSeconds() / 2) };
}

const payload = fs.readFileSync(archivePath);
const app = 'UniConnect.app/';
const entries = [
  { name: app, mode: 0o40755, data: Buffer.alloc(0) },
  { name: `${app}Contents/`, mode: 0o40755, data: Buffer.alloc(0) },
  { name: `${app}Contents/MacOS/`, mode: 0o40755, data: Buffer.alloc(0) },
  { name: `${app}Contents/Resources/`, mode: 0o40755, data: Buffer.alloc(0) },
  { name: `${app}Contents/Info.plist`, mode: 0o100644, data: Buffer.from(plist) },
  { name: `${app}Contents/MacOS/UniConnect`, mode: 0o100755, data: Buffer.from(launcher) },
  { name: `${app}Contents/Resources/UniConnect-2.0.0-macos-arm64.tar.gz`, mode: 0o100644, data: payload, store: true },
  { name: 'Открыть UniConnect.txt', mode: 0o100644, data: Buffer.from('Распакуйте ZIP на Mac и откройте UniConnect.app двойным щелчком. При первом запуске macOS может потребовать подтвердить открытие приложения. Интерфейс откроется в браузере.\n') },
];

let offset = 0;
const localParts = [];
const centralParts = [];
const stamp = dosDateTime();
for (const entry of entries) {
  const name = Buffer.from(entry.name, 'utf8');
  const raw = entry.data;
  const method = entry.store ? 0 : 8;
  const compressed = method === 0 ? raw : zlib.deflateRawSync(raw, { level: 9 });
  const checksum = crc32(raw);
  const local = Buffer.alloc(30 + name.length);
  local.writeUInt32LE(0x04034b50, 0);
  local.writeUInt16LE(20, 4);
  local.writeUInt16LE(0x0800, 6);
  local.writeUInt16LE(method, 8);
  local.writeUInt16LE(stamp.time, 10);
  local.writeUInt16LE(stamp.date, 12);
  local.writeUInt32LE(checksum, 14);
  local.writeUInt32LE(compressed.length, 18);
  local.writeUInt32LE(raw.length, 22);
  local.writeUInt16LE(name.length, 26);
  name.copy(local, 30);
  localParts.push(local, compressed);

  const central = Buffer.alloc(46 + name.length);
  central.writeUInt32LE(0x02014b50, 0);
  central.writeUInt16LE((3 << 8) | 20, 4);
  central.writeUInt16LE(20, 6);
  central.writeUInt16LE(0x0800, 8);
  central.writeUInt16LE(method, 10);
  central.writeUInt16LE(stamp.time, 12);
  central.writeUInt16LE(stamp.date, 14);
  central.writeUInt32LE(checksum, 16);
  central.writeUInt32LE(compressed.length, 20);
  central.writeUInt32LE(raw.length, 24);
  central.writeUInt16LE(name.length, 28);
  central.writeUInt32LE((entry.mode << 16) >>> 0, 38);
  central.writeUInt32LE(offset, 42);
  name.copy(central, 46);
  centralParts.push(central);
  offset += local.length + compressed.length;
}

const centralSize = centralParts.reduce((sum, part) => sum + part.length, 0);
const end = Buffer.alloc(22);
end.writeUInt32LE(0x06054b50, 0);
end.writeUInt16LE(entries.length, 8);
end.writeUInt16LE(entries.length, 10);
end.writeUInt32LE(centralSize, 12);
end.writeUInt32LE(offset, 16);
fs.mkdirSync(path.dirname(path.resolve(outputPath)), { recursive: true });
fs.writeFileSync(outputPath, Buffer.concat([...localParts, ...centralParts, end]));
console.log(`Created ${outputPath}`);
