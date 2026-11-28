// Локальный сервер UniConnect. Окно: под Electron (UniConnect.exe) своё, иначе Edge/Chrome в режиме приложения (--app).
import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import crypto from 'node:crypto';
import { spawn } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { Backend } from './src/backend.js';

const here = path.dirname(fileURLToPath(import.meta.url));
const rendererDir = path.join(here, 'renderer');
const iconPath = path.join(here, 'assets', 'icon.png');

const HOST = '127.0.0.1';
const PORT = Number(process.env.VPN_PORT) || 17890;
const GRACE_MS = Number(process.env.VPN_EXIT_GRACE_MS) || 5000;
const NO_WINDOW = process.argv.includes('--no-window') || process.argv.includes('--hidden');
const win32 = process.platform === 'win32';
const ELECTRON = process.env.UNICONNECT_SHELL === 'electron';

// Структура как у INCY: <папка программы>/app (код), config (настройки), runtime (ядра, гео-базы, wintun.dll)
const rootDir = process.env.VPN_ROOT || (path.basename(here) === 'app' ? path.dirname(here) : here);
const writable = (d) => { try { fs.mkdirSync(d, { recursive: true }); fs.accessSync(d, fs.constants.W_OK); return true; } catch { return false; } };
const fallbackDir = win32 ? path.join(process.env.APPDATA || os.homedir(), 'UniConnect') : path.join(os.homedir(), '.config', 'uniconnect');
const portable = writable(path.join(rootDir, 'config')) && writable(path.join(rootDir, 'runtime'));
const dataDir = process.env.VPN_DATA_DIR || (portable ? path.join(rootDir, 'config') : path.join(fallbackDir, 'config'));
const runtimeDir = process.env.VPN_RUNTIME_DIR || (portable ? path.join(rootDir, 'runtime') : path.join(fallbackDir, 'runtime'));
fs.mkdirSync(dataDir, { recursive: true });
const logFile = path.join(dataDir, 'server.log');
const logLine = (...a) => { try { fs.appendFileSync(logFile, `${new Date().toISOString()} ${a.map((x) => (x?.stack ?? x)).join(' ')}\n`); } catch { /* ignore */ } };
const token = crypto.randomBytes(16).toString('hex');
const URL_APP = `http://${HOST}:${PORT}/`;

const MIME = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript; charset=utf-8', '.css': 'text/css; charset=utf-8', '.png': 'image/png', '.svg': 'image/svg+xml', '.json': 'application/json' };

let backend = null;
let readyResolve;
const ready = new Promise((r) => { readyResolve = r; });

/* ---------- события для окна (SSE) ---------- */
const clients = new Set();
let hadClient = false;
let exitTimer = null;
const listeners = new Set(); // подписчики в этом же процессе (трей Electron)
const broadcast = (name, payload) => {
  const data = `data: ${JSON.stringify({ name, payload })}\n\n`;
  for (const c of clients) c.write(data);
  for (const f of listeners) { try { f(name, payload); } catch { /* ignore */ } }
};

/* ---------- API ---------- */
const API = {
  getState: () => backend.publicState(),
  getLogs: () => backend.getLogs(),
  toggle: () => backend.toggle(),
  connect: () => backend.connect(),
  disconnect: () => backend.disconnect(),
  addLinks: (t) => backend.addLinks(t),
  addSubscription: (url, name) => backend.addSubscription(url, name),
  refreshSubscription: (id) => backend.refreshSubscription(id),
  refreshAllSubscriptions: () => backend.refreshAllSubscriptions(),
  removeSubscription: (id) => backend.removeSubscription(id),
  removeServer: (id) => backend.removeServer(id),
  selectServer: (id) => backend.selectServer(id),
  pingAll: (o) => backend.pingServers('all', o),
  pingSubscription: (id, o) => backend.pingServers(id, o),
  diagnose: () => backend.diagnose(),
  setSettings: (p) => backend.setSettings(p),
  importRouting: (t) => backend.importRouting(t),
  updateProfile: (p) => backend.updateProfile(p),
  setApps: (a) => backend.setApps(a),
  scanApps: () => backend.scanApps(),
  coreStatus: () => backend.coreStatus(),
  installCore: (which) => backend.installCore(which),
  registerWarp: (endpoint) => backend.registerWarp(endpoint),
  updateWarp: (id, endpoint) => backend.updateWarp(id, endpoint),
  setVia: (id, via) => backend.setVia(id, via),
  updateGeo: () => backend.updateGeo(),
  checkConnection: () => backend.checkConnection(),
  // WARP и автоподключение
  setWarp: (on, mode) => backend.setWarp(on, mode),
  autoConnect: (o) => backend.queue(() => Promise.resolve()).then(() => backend.autoConnect(o ?? {})),
  // встроенная панель
  panelWatch: () => backend.panelWatch(),
  panelConnections: () => backend.panelConnections(),
  panelRules: () => backend.panelRules(),
  // Zapret
  setZapret: (p) => backend.setZapret(p),
  zapretToggle: (on) => backend.zapretToggle(on),
  zapretAutoPick: () => backend.zapretAutoPick(),
  zapretCancel: () => backend.zapretCancel(),
  zapretUpdate: () => backend.zapretUpdate(),
  zapretCommand: () => backend.zapretCommand(),
  // выбор программ и игр
  pickFiles: (o) => backend.pickFiles(o),
  appIcons: (paths) => backend.appIcons(paths),
  telegramLink: (kind) => backend.telegramLink(kind),
  exitInfo: () => backend.exitInfo(),
  telegramProxyLink: (id) => (backend.state.telegramProxies ?? []).find((x) => x.id === id)?.link ?? null,
  removeTelegramProxy: (id) => backend.removeTelegramProxy(id),
  browserFingerprint: () => backend.browserFingerprint(),
  applyProfilePreset: (id) => backend.applyProfilePreset(id),
  saveProfileAs: (name) => backend.saveProfileAs(name),
  loadProfile: (id) => backend.loadProfile(id),
  deleteProfile: (id) => backend.deleteProfile(id),
  exportSettings: (o) => backend.exportSettings(o),
  importSettings: (text, o) => backend.importSettings(text, o),
  saveTextFile: (o) => backend.saveTextFile(o),
  webPanel: (id) => backend.webPanel(id),
  grantTun: () => backend.grantTun(),
  killSwitchRelease: () => backend.killSwitchRelease(),
  resetAll: (o) => backend.resetAll(o),
  checkUpdate: () => backend.checkUpdate(),
  installUpdate: async () => { const r = await backend.installUpdate(); if (r.open) openExternal(r.open); return r; },
  openReleases: () => openExternal('https://github.com/parewes/UniConnect/releases/latest'),
  setAppIcon: (o) => backend.setAppIcon(o),
  updateWebPanel: (id) => backend.updateWebPanel(id),
  scanInstalledApps: (force) => backend.scanInstalledApps(force),
  openDataFolder: () => {
    const cmd = win32 ? 'explorer.exe' : process.platform === 'darwin' ? 'open' : 'xdg-open';
    spawn(cmd, [backend.dataDir], { detached: true, stdio: 'ignore' }).on('error', () => {}).unref();
  },
};

// ссылка в браузере по умолчанию (только https)
function openExternal(url) {
  if (!/^https:\/\//.test(url)) return;
  const [cmd, args] = win32 ? ['explorer.exe', [url]] : process.platform === 'darwin' ? ['open', [url]] : ['xdg-open', [url]];
  spawn(cmd, args, { detached: true, stdio: 'ignore' }).on('error', () => {}).unref();
}

/* ---------- HTTP ---------- */
const send = (res, code, body, type = 'text/plain; charset=utf-8') => {
  res.writeHead(code, { 'content-type': type, 'cache-control': 'no-store', 'x-content-type-options': 'nosniff' });
  res.end(body);
};

const readBody = (req, limit = 5 * 1024 * 1024) => new Promise((resolve, reject) => {
  let size = 0; const chunks = [];
  req.on('data', (c) => { size += c.length; if (size > limit) { reject(new Error('Слишком большой запрос')); req.destroy(); } else chunks.push(c); });
  req.on('end', () => resolve(Buffer.concat(chunks).toString('utf8')));
  req.on('error', reject);
});

const server = http.createServer(async (req, res) => {
  try {
    // защита от DNS-rebinding и чужих сайтов: принимаем только свой адрес
    const host = req.headers.host || '';
    if (host !== `${HOST}:${PORT}` && host !== `localhost:${PORT}`) return send(res, 403, 'forbidden');
    const url = new URL(req.url, `http://${host}`);

    if (req.method === 'GET' && url.pathname === '/ping') return send(res, 200, 'vpn-client');

    if (req.method === 'GET' && url.pathname === '/events') {
      if (url.searchParams.get('t') !== token) return send(res, 403, 'forbidden');
      await ready;
      res.writeHead(200, { 'content-type': 'text/event-stream', 'cache-control': 'no-cache', connection: 'keep-alive' });
      res.write('retry: 1500\n\n');
      clients.add(res);
      hadClient = true;
      clearTimeout(exitTimer);
      res.write(`data: ${JSON.stringify({ name: 'state', payload: backend.publicState() })}\n\n`);
      const beat = setInterval(() => res.write(': ping\n\n'), 15000);
      req.on('close', () => {
        clearInterval(beat);
        clients.delete(res);
        // под Electron жизнью приложения управляет само окно, не обрыв потока событий
        if (!clients.size && hadClient && !ELECTRON) { clearTimeout(exitTimer); exitTimer = setTimeout(() => quit(0), GRACE_MS); }
      });
      return undefined;
    }

    if (req.method === 'POST' && url.pathname === '/api') {
      const origin = req.headers.origin;
      if ((origin && origin !== `http://${host}`) || req.headers['x-token'] !== token) return send(res, 403, 'forbidden');
      await ready;
      let out;
      try {
        const { method, args } = JSON.parse(await readBody(req));
        const fn = API[method];
        out = fn ? { ok: await fn(...(Array.isArray(args) ? args : [])) } : { error: `Неизвестный метод: ${method}` };
      } catch (e) { out = { error: e.message }; logLine('api', e.message); }
      return send(res, 200, JSON.stringify(out ?? { ok: null }), 'application/json; charset=utf-8');
    }

    if (req.method === 'GET') {
      if (url.pathname === '/icon.png') return send(res, 200, fs.readFileSync(iconPath), 'image/png');
      if (url.pathname === '/logo.png') return send(res, 200, fs.readFileSync(path.join(here, 'assets', 'logo.png')), 'image/png');
      if (url.pathname === '/favicon.ico') return send(res, 200, fs.readFileSync(iconPath), 'image/png');
      const rel = url.pathname === '/' ? 'index.html' : decodeURIComponent(url.pathname.slice(1));
      const file = path.normalize(path.join(rendererDir, rel));
      if (!file.startsWith(rendererDir + path.sep) || !fs.existsSync(file) || !fs.statSync(file).isFile()) return send(res, 404, 'not found');
      let body = fs.readFileSync(file);
      if (rel === 'index.html') body = Buffer.from(body.toString('utf8').replaceAll('__TOKEN__', token));
      return send(res, 200, body, MIME[path.extname(file)] ?? 'application/octet-stream');
    }
    return send(res, 405, 'method not allowed');
  } catch (e) {
    return send(res, 500, String(e?.message ?? e));
  }
});

/* ---------- окно ---------- */
function browserCandidates() {
  if (process.platform === 'darwin') {
    return [['Chrome', '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'], ['Edge', '/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge'], ['Chromium', '/Applications/Chromium.app/Contents/MacOS/Chromium']]
      .filter(([, exe]) => fs.existsSync(exe)).map(([name, exe]) => ({ name, exe }));
  }
  if (!win32) return ['microsoft-edge', 'google-chrome', 'chromium', 'chromium-browser'].map((n) => ({ name: n, exe: n }));
  const bases = [process.env['ProgramFiles(x86)'], process.env.ProgramFiles, process.env.LOCALAPPDATA].filter(Boolean);
  const rels = [['Edge', ['Microsoft', 'Edge', 'Application', 'msedge.exe']], ['Chrome', ['Google', 'Chrome', 'Application', 'chrome.exe']]];
  const out = [];
  for (const [name, rel] of rels) for (const b of bases) {
    const exe = path.join(b, ...rel);
    if (fs.existsSync(exe)) { out.push({ name, exe }); break; }
  }
  return out;
}

function openWindow(attempt = 0) {
  const list = browserCandidates();
  if (attempt >= list.length) {
    // запасной вариант: браузер по умолчанию
    console.log(`Не нашёл Edge/Chrome. Открываю в браузере по умолчанию: ${URL_APP}`);
    const cmd = win32 ? ['cmd', ['/c', 'start', '', URL_APP]] : process.platform === 'darwin' ? ['open', [URL_APP]] : ['xdg-open', [URL_APP]];
    spawn(cmd[0], cmd[1], { detached: true, stdio: 'ignore' }).on('error', () => {}).unref();
    return;
  }
  const { name, exe } = list[attempt];
  const profile = path.join(dataDir, 'browser-' + name.toLowerCase());
  const child = spawn(exe, [`--app=${URL_APP}`, `--user-data-dir=${profile}`, '--no-first-run', '--no-default-browser-check', '--window-size=1000,720'],
    { detached: true, stdio: 'ignore' });
  child.on('error', () => openWindow(attempt + 1));
  child.unref();
  // если окно так и не подключилось, пробуем следующий браузер
  setTimeout(() => { if (!hadClient && !quitting) openWindow(attempt + 1); }, 10000).unref();
}

/* ---------- завершение ---------- */
let quitting = false;
async function quit(code = 0) {
  if (quitting) return;
  quitting = true;
  try { await Promise.race([backend?.shutdown(), new Promise((r) => setTimeout(r, 8000))]); } catch { /* ignore */ }
  process.exit(code);
}
for (const sig of ['SIGINT', 'SIGTERM', 'SIGHUP', 'SIGBREAK']) process.on(sig, () => quit(0));
// ошибка в одной операции не должна ронять всё приложение и сбрасывать VPN: пишем в server.log и работаем дальше
process.on('uncaughtException', (e) => { console.error(e); logLine('uncaughtException', e); });
process.on('unhandledRejection', (e) => { console.error(e); logLine('unhandledRejection', e); });

// для оболочки Electron: адрес, готовность и корректное завершение (останавливает ядро, снимает системный прокси)
globalThis.__uniconnect = {
  url: URL_APP, ready, quit,
  // трей: те же методы, что у окна, и подписка на события состояния
  call: async (method, ...args) => { if (!API[method]) throw new Error(`нет метода ${method}`); return API[method](...args); },
  onEvent: (f) => { listeners.add(f); return () => listeners.delete(f); },
};

/* ---------- старт ---------- */
server.on('error', async (e) => {
  if (e.code !== 'EADDRINUSE') { console.error(e); process.exit(1); }
  // уже запущена другая копия: просто открываем её окно
  try {
    const r = await fetch(`http://${HOST}:${PORT}/ping`, { signal: AbortSignal.timeout(2000) });
    if ((await r.text()) === 'vpn-client') {
      console.log('Приложение уже запущено, открываю окно.');
      if (!NO_WINDOW) openWindow();
      setTimeout(() => process.exit(0), 1500);
      return;
    }
  } catch { /* ignore */ }
  console.error(`Порт ${PORT} занят другой программой. Задайте другой: set VPN_PORT=17891`);
  process.exit(1);
});

server.listen(PORT, HOST, async () => {
  backend = new Backend({ dataDir, runtimeDir, rootDir, emit: broadcast });
  await backend.init();
  readyResolve();
  console.log(`UniConnect запущен: ${URL_APP}`);
  console.log(`Настройки: ${dataDir}\nЯдра: ${runtimeDir}`);
  console.log('Закройте окно приложения, чтобы выйти (VPN и системный прокси отключатся сами).');
  if (!NO_WINDOW) openWindow();
  const s = backend.state;
  backend.autoStart().catch(() => {});
});
