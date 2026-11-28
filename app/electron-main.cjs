// UniConnect: оболочка Electron. Окно приложения вместо Edge: своя иконка, заголовок и группа на панели задач.
// Запускается из runtime/electron/UniConnect.exe (см. launcher/electron-stub), код программы лежит в app/.
'use strict';
const { app, BrowserWindow, Menu, Tray, nativeImage, nativeTheme, shell, dialog } = require('electron');
const path = require('node:path');
const { pathToFileURL } = require('node:url');

const APP_DIR = __dirname;
const os = require('node:os');
process.env.VPN_ROOT = process.env.VPN_ROOT || path.dirname(APP_DIR); // config/ и runtime/ рядом с app/
// macOS и Linux: программа лежит внутри UniConnect.app или AppImage (только чтение или подпись пакета),
// поэтому настройки и ядра хранятся в папке пользователя
if (process.platform !== 'win32' && !process.env.VPN_DATA_DIR) {
  const base = process.platform === 'darwin'
    ? path.join(os.homedir(), 'Library', 'Application Support', 'UniConnect')
    : path.join(process.env.XDG_CONFIG_HOME || path.join(os.homedir(), '.config'), 'uniconnect');
  process.env.VPN_DATA_DIR = path.join(base, 'config');
  process.env.VPN_RUNTIME_DIR = path.join(base, 'runtime');
}
// Linux: песочница Chromium в AppImage требует setuid-помощника; окно показывает только локальную страницу программы
if (process.platform === 'linux') app.commandLine?.appendSwitch('no-sandbox');
process.env.UNICONNECT_SHELL = 'electron';
if (!process.argv.includes('--no-window')) process.argv.push('--no-window'); // сервер сам браузер не открывает
const MINIMIZED = process.argv.includes('--minimized'); // автозапуск вместе с Windows: окно сразу прячется в трей

app.setAppUserModelId('com.uniconnect.app');
nativeTheme.themeSource = 'dark';
// на macOS без меню не работают Cmd+C / Cmd+V / Cmd+Q, поэтому там стандартное меню, в остальных системах — без меню
Menu.setApplicationMenu(process.platform === 'darwin' ? Menu.buildFromTemplate([{ role: 'appMenu' }, { role: 'editMenu' }, { role: 'windowMenu' }]) : null);

let win = null;
let quitting = false;
let tray = null;
let hook = null;
let st = null; // последнее состояние программы (для меню трея и настроек «прятать в трей»)
let hintShown = false;

/* ---------- трей ---------- */
// меню трея: по-русски или по-английски (остальные языки интерфейса — тоже английский)
const TRAY_EN = {
  'Отключено': 'Disconnected', 'Подключаюсь…': 'Connecting…', 'Подключено': 'Connected', 'Ошибка подключения': 'Connection error',
  'Открыть UniConnect': 'Open UniConnect', 'Веб-панель в браузере': 'Web panel in browser', 'Отключить': 'Disconnect', 'Подключить': 'Connect',
  'Авто-выбор сервера': 'Auto server selection', 'Сервер': 'Server', 'Выход (VPN отключится)': 'Quit (VPN will disconnect)', 'Выход': 'Quit',
  'UniConnect работает в трее': 'UniConnect is running in the tray',
  'VPN остаётся включённым. Нажмите на значок, чтобы открыть окно.': 'The VPN stays on. Click the icon to open the window.',
  'Нажмите на значок, чтобы открыть окно. Выход — правой кнопкой мыши.': 'Click the icon to open the window. Right-click to quit.',
};
const T = (s) => (['ru', 'uk'].includes(st?.settings?.lang) || (st?.settings?.lang === 'system' && /^(ru|uk|be)/i.test(app.getLocale?.() ?? '')) ? s : TRAY_EN[s] ?? s);
const STATE_LABEL = { off: 'Отключено', connecting: 'Подключаюсь…', on: 'Подключено', error: 'Ошибка подключения' };
const TRAY_ICON = { off: 'tray', connecting: 'tray-wait', on: 'tray-on', error: 'tray-err' };
const flagless = (n) => String(n ?? '').replace(/[\u{1F1E6}-\u{1F1FF}]{2}\s*/gu, '').trim();
const icons = {};
let custom = null; // иконки, выбранные в настройках (PNG от интерфейса)
function trayIcon(state) {
  if (custom?.tray?.[state] || custom?.tray?.off) return custom.tray[state] ?? custom.tray.off;
  const name = TRAY_ICON[state] ?? 'tray';
  if (!icons[name]) icons[name] = nativeImage.createFromPath(path.join(APP_DIR, 'assets', `${name}.png`)); // @2x подхватывается сам
  return icons[name];
}

function showWindow() {
  if (!win) return;
  if (win.isMinimized()) win.restore();
  win.setSkipTaskbar?.(false);
  win.show(); win.focus();
}

function hideToTray() {
  if (!win || !tray) return;
  win.hide();
  if (!hintShown && process.platform === 'win32') {
    hintShown = true;
    const on = st?.status?.state === 'on';
    try { tray.displayBalloon({ iconType: 'info', title: T('UniConnect работает в трее'), content: T(on ? 'VPN остаётся включённым. Нажмите на значок, чтобы открыть окно.' : 'Нажмите на значок, чтобы открыть окно. Выход — правой кнопкой мыши.') }); } catch { /* ignore */ }
  }
}

const act = (method, ...args) => () => {
  hook.call(method, ...args).catch((e) => {
    try { tray?.displayBalloon({ iconType: 'error', title: 'UniConnect', content: e.message }); } catch { /* ignore */ }
  });
};

function trayMenu() {
  const state = st?.status?.state ?? 'off';
  const on = state === 'on', busy = state === 'connecting';
  const servers = (st?.servers ?? []).filter((x) => x.supported !== false);
  const sel = servers.find((x) => x.id === st?.selectedServerId);
  const items = [
    { label: `UniConnect: ${T(STATE_LABEL[state] ?? state)}${sel ? ` · ${flagless(sel.name)}` : ''}`, enabled: false },
    { type: 'separator' },
    { label: T('Открыть UniConnect'), click: showWindow },
    { label: T('Веб-панель в браузере'), enabled: on, click: () => hook.call('webPanel').then((r) => shell.openExternal(r.url), (e) => { try { tray?.displayBalloon({ iconType: 'error', title: 'UniConnect', content: e.message }); } catch { /* ignore */ } }) },
    { label: T(on || busy ? 'Отключить' : 'Подключить'), click: act(on || busy ? 'disconnect' : 'connect') },
    { label: T('Авто-выбор сервера'), enabled: servers.length > 0, click: act('autoConnect') },
  ];
  if (servers.length) {
    items.push({ label: T('Сервер'), submenu: servers.slice(0, 40).map((x) => ({ label: flagless(x.name) || x.name, type: 'radio', checked: x.id === st?.selectedServerId, click: act('selectServer', x.id) })) });
  }
  items.push({ type: 'separator' },
    { label: 'WARP', type: 'checkbox', checked: !!st?.warp?.on, click: () => act('setWarp', !st?.warp?.on, st?.warp?.mode)() });
  if (process.platform === 'win32') items.push({ label: 'Zapret', type: 'checkbox', checked: !!st?.zapret?.enabled, click: () => act('zapretToggle', !st?.zapret?.enabled)() });
  items.push({ type: 'separator' }, { label: T(on ? 'Выход (VPN отключится)' : 'Выход'), click: () => finish(0) });
  return Menu.buildFromTemplate(items);
}

let trayTimer = null;
function refreshTray() {
  if (!tray) return;
  clearTimeout(trayTimer);
  trayTimer = setTimeout(() => {
    if (!tray) return;
    const state = st?.status?.state ?? 'off';
    const sel = (st?.servers ?? []).find((x) => x.id === st?.selectedServerId);
    tray.setImage(trayIcon(state));
    tray.setToolTip(`UniConnect — ${T(STATE_LABEL[state] ?? state)}${sel ? `\n${flagless(sel.name)}` : ''}`.slice(0, 127)); // Windows режет подсказку после 127 символов
    tray.setContextMenu(trayMenu());
  }, 120);
}

async function createTray() {
  try {
    st = await hook.call('getState');
    tray = new Tray(trayIcon(st?.status?.state));
    tray.on('click', () => { if (win?.isVisible() && !win.isMinimized() && win.isFocused()) hideToTray(); else showWindow(); });
    tray.on('double-click', showWindow);
    tray.on('balloon-click', showWindow);
    hook.onEvent((name, payload) => {
      if (name === 'state') st = payload;
      else if (name === 'status' && st) st = { ...st, status: payload };
      else return;
      refreshTray();
    });
    refreshTray();
  } catch (e) {
    tray = null; // без трея окно ведёт себя как раньше: крестик закрывает программу
    console.error('трей недоступен:', e);
  }
}

function createWindow(url) {
  win = new BrowserWindow({
    width: 1180, height: 800, minWidth: 940, minHeight: 640,
    show: false, backgroundColor: '#0b0c10', title: 'UniConnect', autoHideMenuBar: true,
    icon: path.join(APP_DIR, 'assets', process.platform === 'win32' ? 'icon.ico' : 'icon.png'),
    webPreferences: { contextIsolation: true, sandbox: true, spellcheck: false, backgroundThrottling: false },
  });
  win.removeMenu();
  win.on('page-title-updated', (e) => e.preventDefault()); // всегда «UniConnect»
  win.once('ready-to-show', () => {
    if (!MINIMIZED) win.show();
    else if (!tray) { win.showInactive(); win.minimize(); } // трея нет: хотя бы свёрнуто на панель задач
    // с треем окно просто не показывается, программа ждёт в трее
  });
  // крестик: прячем в трей, VPN продолжает работать (выключается в Настройки → Окно и трей)
  win.on('close', (e) => {
    if (quitting || !tray || st?.settings?.trayOnClose === false) return;
    e.preventDefault();
    hideToTray();
  });
  win.on('minimize', (e) => {
    if (!tray || !st?.settings?.trayOnMinimize) return;
    e.preventDefault?.();
    hideToTray();
  });
  win.webContents.setWindowOpenHandler(({ url: u }) => { shell.openExternal(u); return { action: 'deny' }; });
  win.webContents.on('will-navigate', (e, u) => { if (!u.startsWith(url)) { e.preventDefault(); shell.openExternal(u); } });
  win.on('closed', () => { win = null; });
  win.loadURL(url);
}

async function finish(code = 0) {
  if (quitting) return;
  quitting = true;
  try { tray?.destroy(); } catch { /* ignore */ }
  tray = null;
  try { await globalThis.__uniconnect?.quit(code); } catch { /* ignore */ }
  app.exit(code);
}

async function start() {
  app.on('second-instance', showWindow); // повторный запуск (ярлык, UniConnect.exe) достаёт окно из трея
  await app.whenReady();
  try {
    await import(pathToFileURL(path.join(APP_DIR, 'server.js')).href);
    hook = globalThis.__uniconnect;
    await Promise.race([hook.ready, new Promise((_, rej) => setTimeout(() => rej(new Error('сервер не запустился за 20 секунд')), 20000))]);
    // выбор файлов родным окном Windows (для «Добавить файл…» в списках программ и игр)
    hook.pickFiles = async (opts = {}) => {
      const o = {
        title: String(opts.title ?? 'Выберите файл'),
        properties: ['openFile', ...(opts.multi === false ? [] : ['multiSelections'])],
        // Windows: .exe; macOS: пакеты .app; Linux: любой исполняемый файл
        filters: process.platform === 'win32' ? [{ name: 'Программы', extensions: ['exe'] }, { name: 'Все файлы', extensions: ['*'] }]
          : process.platform === 'darwin' ? [{ name: 'Программы', extensions: ['app'] }, { name: 'Все файлы', extensions: ['*'] }] : [],
      };
      const r = win && !win.isDestroyed?.() ? await dialog.showOpenDialog(win, o) : await dialog.showOpenDialog(o);
      return r.canceled ? [] : r.filePaths;
    };
    // иконка программы из её exe (аватарки в списках программ и папках)
    hook.fileIcon = async (file) => {
      try {
        const img = await app.getFileIcon(String(file), { size: 'normal' });
        return img && !img.isEmpty() ? img.toDataURL() : null;
      } catch { return null; }
    };
    // своя иконка окна и трея (Настройки → Оформление → Иконка приложения)
    hook.setIcons = ({ win: w, tray: t } = {}) => {
      const img = (d) => (typeof d === 'string' && d.startsWith('data:image/png') ? nativeImage.createFromDataURL(d) : null);
      custom = { win: img(w), tray: Object.fromEntries(Object.entries(t ?? {}).map(([k, v]) => [k, img(v)]).filter(([, v]) => v)) };
      if (custom.win && win && !win.isDestroyed?.()) win.setIcon(custom.win);
      refreshTray();
      if (custom.win && process.platform === 'win32') updateShortcutIcons(custom.win).catch(() => {});
    };
    // сохранение файла родным окном Windows (экспорт настроек)
    hook.saveFile = async ({ name, text, title } = {}) => {
      let dir = '';
      try { dir = app.getPath('documents'); } catch { /* ignore */ }
      const o = { title: title ?? 'Сохранить файл', defaultPath: path.join(dir, name ?? 'uniconnect.json'), filters: [{ name: 'Настройки UniConnect', extensions: ['json'] }, { name: 'Все файлы', extensions: ['*'] }] };
      const r = win && !win.isDestroyed?.() ? await dialog.showSaveDialog(win, o) : await dialog.showSaveDialog(o);
      if (r.canceled || !r.filePath) return { canceled: true };
      await require('node:fs').promises.writeFile(r.filePath, text ?? '', 'utf8');
      return { path: r.filePath };
    };
    await createTray();
    createWindow(hook.url);
  } catch (e) {
    dialog.showErrorBox('UniConnect', `Не получилось запуститься: ${e.message}\nПодробности: config\\server.log`);
    app.exit(1);
    return;
  }
  // окно действительно закрыто (трей выключен или «Выход») → корректно останавливаем ядро и системный прокси
  app.on('window-all-closed', () => finish(0));
  app.on('activate', showWindow); // macOS: щелчок по значку в Dock возвращает окно
  app.on('before-quit', (e) => { if (!quitting) { e.preventDefault(); finish(0); } });
}

if (!app.requestSingleInstanceLock()) app.quit();
else start();


// Ярлыки UniConnect на рабочем столе и в меню «Пуск» получают выбранную в «Оформлении» иконку.
// ICO собираем сами: внутри PNG 256, 48, 32 и 16 пикселей (Windows Vista+ понимает PNG внутри ICO).
let shortcutIconDone = '';
async function updateShortcutIcons(img) {
  const fs = require('node:fs'); const crypto = require('node:crypto');
  const sizes = [256, 48, 32, 16].map((n) => (n === 256 ? img : img.resize({ width: n, height: n, quality: 'best' })).toPNG());
  const head = Buffer.alloc(6); head.writeUInt16LE(0, 0); head.writeUInt16LE(1, 2); head.writeUInt16LE(sizes.length, 4);
  const dir = Buffer.alloc(16 * sizes.length);
  let offset = 6 + dir.length;
  sizes.forEach((png, i) => {
    const n = [256, 48, 32, 16][i];
    dir.writeUInt8(n === 256 ? 0 : n, i * 16); dir.writeUInt8(n === 256 ? 0 : n, i * 16 + 1);
    dir.writeUInt16LE(1, i * 16 + 4); dir.writeUInt16LE(32, i * 16 + 6);
    dir.writeUInt32LE(png.length, i * 16 + 8); dir.writeUInt32LE(offset, i * 16 + 12);
    offset += png.length;
  });
  const ico = Buffer.concat([head, dir, ...sizes]);
  const hash = crypto.createHash('sha1').update(ico).digest('hex').slice(0, 8);
  if (hash === shortcutIconDone) return;
  shortcutIconDone = hash;
  const icoDir = path.join(app.getPath('userData'), 'icons');
  fs.mkdirSync(icoDir, { recursive: true });
  for (const f of fs.readdirSync(icoDir)) if (/^app-.*\.ico$/.test(f)) { try { fs.rmSync(path.join(icoDir, f)); } catch { /* занят */ } }
  const icoPath = path.join(icoDir, `app-${hash}.ico`); // новое имя файла — иначе Проводник покажет старую иконку из кэша
  fs.writeFileSync(icoPath, ico);
  const ps = `
$ico = '${icoPath.replace(/'/g, "''")}'
$sh = New-Object -ComObject WScript.Shell
$dirs = @([Environment]::GetFolderPath('Desktop'), [Environment]::GetFolderPath('CommonDesktopDirectory'), [Environment]::GetFolderPath('Programs'), [Environment]::GetFolderPath('CommonPrograms'))
foreach ($d in $dirs) {
  if (-not $d -or -not (Test-Path $d)) { continue }
  Get-ChildItem -Path $d -Recurse -Filter *.lnk -ErrorAction SilentlyContinue | ForEach-Object {
    try { $l = $sh.CreateShortcut($_.FullName); if ($l.TargetPath -like '*UniConnect.exe') { $l.IconLocation = "$ico,0"; $l.Save() } } catch {}
  }
}
ie4uinit.exe -show 2>$null
`;
  await new Promise((resolve) => require('node:child_process').execFile('powershell.exe', ['-NoProfile', '-NonInteractive', '-ExecutionPolicy', 'Bypass', '-Command', ps], { windowsHide: true, timeout: 30000 }, () => resolve()));
}
