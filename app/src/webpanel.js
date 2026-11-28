// Веб-панель в браузере (как в Karing): zashboard, MetaCubeXD или Yacd поверх clash_api ядра sing-box.
// Файлы панели лежат в runtime/ui/<id>, sing-box раздаёт всю папку runtime/ui по адресу http://127.0.0.1:<порт>/ui/.
import { promises as fs } from 'node:fs';
import path from 'node:path';

export const WEB_PANELS = {
  zashboard: { name: 'zashboard', url: 'https://github.com/Zephyruso/zashboard/releases/latest/download/dist.zip', hash: true },
  metacubexd: { name: 'MetaCubeXD', url: 'https://github.com/MetaCubeX/metacubexd/archive/refs/heads/gh-pages.zip', hash: true },
  yacd: { name: 'Yacd', url: 'https://github.com/MetaCubeX/Yacd-meta/archive/refs/heads/gh-pages.zip', hash: false },
};
export const API_PORT = 9090; // постоянный порт: открытая вкладка панели переживает переподключение

const exists = (p) => fs.access(p).then(() => true, () => false);

// Заглушка в корне папки: если папка пустая, sing-box попытается сам скачать свою панель
const PLACEHOLDER = '<!doctype html><meta charset="utf-8"><title>UniConnect</title><body style="font:16px system-ui;background:#0f1014;color:#e8eaf0;padding:40px">Откройте веб-панель из UniConnect: Настройки → Веб-панель или кнопка слева.</body>';

export async function ensureUiRoot(uiDir) {
  await fs.mkdir(uiDir, { recursive: true });
  const idx = path.join(uiDir, 'index.html');
  if (!(await exists(idx))) await fs.writeFile(idx, PLACEHOLDER);
  return uiDir;
}

// Ищем папку, где лежит index.html (архивы gh-pages распаковываются в подпапку вида metacubexd-gh-pages)
export async function findIndexDir(dir, depth = 3) {
  if (await exists(path.join(dir, 'index.html'))) return dir;
  if (depth <= 0) return null;
  for (const e of await fs.readdir(dir, { withFileTypes: true }).catch(() => [])) {
    if (!e.isDirectory()) continue;
    const r = await findIndexDir(path.join(dir, e.name), depth - 1);
    if (r) return r;
  }
  return null;
}

export async function installPanel({ uiDir, id, download, unzip, force = false, log = () => {} }) {
  const p = WEB_PANELS[id];
  if (!p) throw new Error('Неизвестная веб-панель');
  await ensureUiRoot(uiDir);
  const dest = path.join(uiDir, id);
  if (!force && (await exists(path.join(dest, 'index.html')))) return dest;
  const tmp = path.join(uiDir, `.${id}-tmp`);
  const zip = path.join(uiDir, `.${id}.zip`);
  await fs.rm(tmp, { recursive: true, force: true });
  log(`Веб-панель: скачиваю ${p.name}…`);
  try {
    await download(p.url, zip);
    await unzip(zip, tmp);
    const src = await findIndexDir(tmp);
    if (!src) throw new Error('в архиве нет index.html');
    await fs.rm(dest, { recursive: true, force: true });
    await fs.rename(src, dest);
  } catch (e) {
    throw new Error(`Не удалось скачать веб-панель ${p.name}: ${e.message}. Проверьте интернет и попробуйте ещё раз.`);
  } finally {
    await fs.rm(tmp, { recursive: true, force: true }).catch(() => {});
    await fs.rm(zip, { force: true }).catch(() => {});
  }
  log(`Веб-панель ${p.name} готова.`);
  return dest;
}

// Адрес с уже заполненными адресом, портом и паролем API: панель подключается сама
export function panelUrl({ id, port, secret }) {
  const q = new URLSearchParams({ hostname: '127.0.0.1', port: String(port), secret: secret ?? '' }).toString();
  const base = `http://127.0.0.1:${port}/ui/${id}/`;
  return WEB_PANELS[id]?.hash ? `${base}#/setup?${q}` : `${base}?${q}`;
}
