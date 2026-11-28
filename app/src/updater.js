// Обновление UniConnect из GitHub: проверить последний релиз и поставить его одним нажатием.
// Windows: скачиваем uniconnect-windows-setup.exe и запускаем с /update — он сам закроет программу,
// обновит файлы (серверы и настройки остаются) и снова её откроет. macOS и Linux: открываем страницу релиза.
import { readFileSync } from 'node:fs';
import { spawn } from 'node:child_process';
import os from 'node:os';
import path from 'node:path';
import { download } from './coremgr.js';

export const UPDATE_REPO = 'parewes/UniConnect';
export const RELEASES_URL = `https://github.com/${UPDATE_REPO}/releases/latest`;

export const appVersion = () => {
  try { return JSON.parse(readFileSync(new URL('../package.json', import.meta.url), 'utf8')).version; } catch { return '0.0.0'; }
};

// '0.8.10' > '0.8.9'; 'v0.9.0' тоже понимает
export function newer(a, b) {
  const p = (v) => String(v ?? '').replace(/^v/i, '').split(/[.-]/).map((x) => parseInt(x, 10) || 0);
  const x = p(a), y = p(b);
  for (let i = 0; i < Math.max(x.length, y.length); i++) if ((x[i] ?? 0) !== (y[i] ?? 0)) return (x[i] ?? 0) > (y[i] ?? 0);
  return false;
}

export function assetFor(platform = process.platform, arch = process.arch) {
  if (platform === 'win32') return 'uniconnect-windows-setup.exe';
  if (platform === 'darwin') return arch === 'arm64' ? 'uniconnect-macos-arm64.dmg' : 'uniconnect-macos-intel.dmg';
  return arch === 'arm64' ? 'uniconnect-linux-arm64.deb' : 'uniconnect-linux-x64.deb';
}

export async function checkUpdate({ current = appVersion(), fetchFn = fetch, platform = process.platform, arch = process.arch } = {}) {
  const res = await fetchFn(`https://api.github.com/repos/${UPDATE_REPO}/releases/latest`, { headers: { 'User-Agent': 'UniConnect', Accept: 'application/vnd.github+json' } });
  if (!res.ok) throw new Error(`GitHub ответил ${res.status}`);
  const rel = await res.json();
  const latest = String(rel.tag_name ?? '').replace(/^v/i, '');
  const name = assetFor(platform, arch);
  const asset = (rel.assets ?? []).find((a) => a.name === name);
  return {
    current, latest, available: !!latest && newer(latest, current),
    notes: String(rel.body ?? '').slice(0, 4000), page: rel.html_url ?? RELEASES_URL, published: rel.published_at ?? null,
    asset: asset ? { name, url: asset.browser_download_url, size: asset.size } : null,
    checkedAt: Date.now(),
  };
}

// Windows: скачать установщик и запустить тихое обновление. Возвращает путь к установщику.
export async function installUpdate(info, { onProgress = () => {}, run = spawn } = {}) {
  if (!info?.asset?.url) throw new Error('В релизе нет файла для этой системы. Откройте страницу релиза и скачайте вручную.');
  const dest = path.join(os.tmpdir(), `uniconnect-update-${info.latest}-${info.asset.name}`);
  await download(info.asset.url, dest, (p) => onProgress(`Скачиваю UniConnect ${info.latest}…`, p));
  const p = run(dest, ['/update'], { detached: true, stdio: 'ignore', windowsHide: false });
  p.on?.('error', () => {});
  p.unref?.();
  return dest;
}
