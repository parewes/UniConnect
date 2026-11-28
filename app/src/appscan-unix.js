// Установленные программы на macOS (*.app) и Linux (ярлыки .desktop, в том числе Flatpak и Snap).
// Для правил sing-box нужно имя исполняемого файла процесса (process_name).
import { promises as fs } from 'node:fs';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import os from 'node:os';
import path from 'node:path';

const run = promisify(execFile);

/* ---------- Linux: .desktop ---------- */
export function parseDesktop(text) {
  const out = {};
  let inMain = false;
  for (const raw of String(text).split('\n')) {
    const line = raw.trim();
    if (line.startsWith('[')) { inMain = line === '[Desktop Entry]'; continue; }
    if (!inMain || !line || line.startsWith('#')) continue;
    const i = line.indexOf('=');
    if (i < 0) continue;
    const k = line.slice(0, i).trim();
    if (!(k in out)) out[k] = line.slice(i + 1).trim();
  }
  return out;
}

// Exec=env FOO=1 /usr/bin/app --flag %U → «app»; flatpak run org.telegram.desktop → «telegram-desktop» не угадать, берём последний сегмент id
export function execName(exec) {
  const parts = String(exec ?? '').match(/"[^"]*"|\S+/g)?.map((p) => p.replace(/^"|"$/g, '')) ?? [];
  let i = 0;
  if (parts[i] === 'env') { i++; while (parts[i]?.includes('=')) i++; }
  const bin = parts[i];
  if (!bin) return null;
  const base = path.basename(bin);
  if (base === 'flatpak') {
    const id = parts.slice(i + 1).find((p) => !p.startsWith('-') && p !== 'run' && p.includes('.'));
    return id ? id.split('.').pop().toLowerCase() : null;
  }
  return base;
}

export function appFromDesktop(d, file) {
  if (d.Type && d.Type !== 'Application') return null;
  if (/^true$/i.test(d.NoDisplay ?? '') || /^true$/i.test(d.Hidden ?? '')) return null;
  const exe = execName(d.Exec);
  if (!exe || /^(sh|bash|xdg-open|gtk-launch)$/.test(exe)) return null;
  const game = /(^|;)Game(;|$)/.test(d.Categories ?? '');
  const source = file.includes('flatpak') ? 'Flatpak' : file.includes('snap') ? 'Snap' : 'Linux';
  return { name: d.Name || exe, exe, path: d.Exec, source, kind: game ? 'game' : 'app' };
}

export const LINUX_DIRS = (home = os.homedir()) => [
  '/usr/share/applications', '/usr/local/share/applications', path.join(home, '.local/share/applications'),
  '/var/lib/flatpak/exports/share/applications', path.join(home, '.local/share/flatpak/exports/share/applications'),
  '/var/lib/snapd/desktop/applications',
];

export async function scanLinux(dirs = LINUX_DIRS()) {
  const out = [];
  for (const dir of dirs) {
    let names = [];
    try { names = await fs.readdir(dir); } catch { continue; }
    for (const n of names.filter((x) => x.endsWith('.desktop'))) {
      try {
        const a = appFromDesktop(parseDesktop(await fs.readFile(path.join(dir, n), 'utf8')), path.join(dir, n));
        if (a) out.push(a);
      } catch { /* битый ярлык */ }
    }
  }
  return out;
}

/* ---------- macOS: *.app ---------- */
export const MAC_DIRS = (home = os.homedir()) => ['/Applications', '/Applications/Utilities', path.join(home, 'Applications'), '/System/Applications'];

async function plist(file) {
  const { stdout } = await run('plutil', ['-convert', 'json', '-o', '-', file], { maxBuffer: 4 * 1024 * 1024 });
  return JSON.parse(stdout);
}

export function appFromPlist(info, appPath) {
  const exe = info.CFBundleExecutable;
  if (!exe) return null;
  const name = info.CFBundleDisplayName || info.CFBundleName || path.basename(appPath, '.app');
  const game = /games/i.test(info.LSApplicationCategoryType ?? '');
  return { name, exe, path: appPath, source: 'macOS', kind: game ? 'game' : 'app' };
}

export async function macAppInfo(appPath) {
  try { return appFromPlist(await plist(path.join(appPath, 'Contents', 'Info.plist')), appPath); } catch { return null; }
}

export async function scanMac(dirs = MAC_DIRS()) {
  const apps = [];
  for (const dir of dirs) {
    let names = [];
    try { names = await fs.readdir(dir); } catch { continue; }
    apps.push(...names.filter((n) => n.endsWith('.app')).map((n) => path.join(dir, n)));
  }
  const out = [];
  for (let i = 0; i < apps.length; i += 8) { // plutil по 8 штук параллельно
    out.push(...(await Promise.all(apps.slice(i, i + 8).map(macAppInfo))).filter(Boolean));
  }
  return out;
}

// Файл из окна выбора: на macOS это может быть пакет .app
export async function unixFileToApp(p, platform = process.platform) {
  if (platform === 'darwin' && /\.app\/?$/.test(p)) return macAppInfo(p.replace(/\/$/, ''));
  return { name: path.basename(p), exe: path.basename(p), path: p, source: 'Файл', kind: 'app' };
}
