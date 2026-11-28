// Оболочка Electron проверяется с подменой модуля electron (настоящий Electron тут не запустить).
import test from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtempSync, writeFileSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));

// Запускает electron-main.cjs с поддельным electron и возвращает журнал событий окна
function runShell({ port, argv = [], steps = null, settings = null }) {
  const dir = mkdtempSync(path.join(os.tmpdir(), 'uc-el-'));
  const harness = path.join(dir, 'harness.cjs');
  writeFileSync(harness, `
const Module = require('node:module'); const { EventEmitter } = require('node:events');
const path = require('node:path');
const log = [];
class Win extends EventEmitter {
  constructor(o){ super(); log.push(['win', o.title, o.minWidth, path.basename(o.icon)]); this.webContents = new EventEmitter(); this.webContents.setWindowOpenHandler = () => {}; }
  removeMenu(){} loadURL(u){ log.push(['load', u]); setTimeout(() => this.emit('ready-to-show'), 0); }
  show(){ this.vis = true; log.push(['show']); } showInactive(){ log.push(['showInactive']); } minimize(){ log.push(['minimize']); }
  hide(){ this.vis = false; log.push(['hide']); } focus(){} restore(){} setSkipTaskbar(){}
  isMinimized(){ return false; } isDestroyed(){ return false; } isVisible(){ return !!this.vis; } isFocused(){ return !!this.vis; }
  // крестик: как в Electron, событие close можно отменить
  tryClose(){ let prevented = false; this.emit('close', { preventDefault: () => { prevented = true; } }); log.push(['closed', !prevented]); if (!prevented) app.emit('window-all-closed'); }
}
let theWin = null; const OrigWin = Win;
const WinTracked = function (o) { theWin = new OrigWin(o); return theWin; };
class Tray extends EventEmitter {
  constructor(img){ super(); log.push(['tray', img.name]); globalThis.__tray = this; }
  setImage(img){ this.img = img.name; } setToolTip(t){ this.tip = t; } setContextMenu(m){ this.menu = m; }
  displayBalloon(o){ log.push(['balloon', o.title, o.content]); } destroy(){ log.push(['trayDestroy']); }
}
const nativeImage = { createFromPath: (p) => ({ name: path.basename(p) }) };
const flat = (items) => items.flatMap((i) => [i, ...(i.submenu ? flat(i.submenu) : [])]);
const clickItem = (label) => { const it = flat(globalThis.__tray.menu).find((i) => String(i.label).startsWith(label)); if (!it) throw new Error('нет пункта ' + label); it.click(); };
const app = Object.assign(new EventEmitter(), { setAppUserModelId: (id) => log.push(['aumid', id]), whenReady: async () => {}, requestSingleInstanceLock: () => true, quit(){}, exit(c){ log.push(['exit', c]); process.exit(c); } });
process.on('exit', () => console.log(JSON.stringify(log)));
const dialog = {
  showErrorBox: (t, m) => { console.log('ERR ' + m); process.exit(2); },
  showOpenDialog: async (...a) => { const o = a[a.length - 1]; log.push(['dialog', o.title, o.properties, o.filters?.[0]?.extensions[0] ?? null]); return { canceled: false, filePaths: ['C:\\\\Games\\\\a.exe', 'C:\\\\Games\\\\b.exe'] }; },
};
const fake = { app, BrowserWindow: WinTracked, Tray, nativeImage, Menu: { setApplicationMenu: (m) => log.push(['menu', m]), buildFromTemplate: (t) => t }, nativeTheme: {}, shell: {}, dialog };
const orig = Module._load; Module._load = function (req, ...r) { return req === 'electron' ? fake : orig.call(this, req, ...r); };
process.env.VPN_PORT = '${port}'; process.env.VPN_DATA_DIR = ${JSON.stringify(path.join(dir, 'cfg'))}; process.env.VPN_RUNTIME_DIR = ${JSON.stringify(path.join(dir, 'rt'))};
process.argv.push(...${JSON.stringify(argv)});
${settings ? `require('node:fs').mkdirSync(process.env.VPN_DATA_DIR, { recursive: true }); require('node:fs').writeFileSync(require('node:path').join(process.env.VPN_DATA_DIR, 'state.json'), JSON.stringify({ settings: ${JSON.stringify(settings)} }));` : ''}
require(${JSON.stringify(path.join(here, '..', 'electron-main.cjs'))});
${steps ?? `setTimeout(async () => { log.push(['picked', await globalThis.__uniconnect.pickFiles({ title: 'Выбор' })]); }, 1500);
setTimeout(() => app.emit('window-all-closed'), 2500);`}
`);
  const r = spawnSync(process.execPath, [harness], { encoding: 'utf8', timeout: 20000 });
  assert.equal(r.status, 0, r.stdout + r.stderr);
  return JSON.parse(r.stdout.split('\n').find((l) => l.startsWith('[[')));
}

test('electron-main: поднимает сервер, открывает окно UniConnect и корректно завершает работу', () => {
  const log = runShell({ port: 17931 });
  assert.deepEqual(log.find((x) => x[0] === 'load'), ['load', 'http://127.0.0.1:17931/']);
  assert.deepEqual(log.find((x) => x[0] === 'win'), ['win', 'UniConnect', 940, process.platform === 'win32' ? 'icon.ico' : 'icon.png']);
  assert.ok(log.some((x) => x[0] === 'aumid' && x[1] === 'com.uniconnect.app'));
  assert.ok(log.some((x) => x[0] === 'show'), 'окно показано');
  assert.ok(!log.some((x) => x[0] === 'minimize'), 'обычный запуск не сворачивает окно');
  // закрытие окна остановило сервер (а с ним ядро и системный прокси) и завершило процесс с кодом 0
});

test('electron-main: «Добавить файл…» открывает системное окно выбора и возвращает пути', () => {
  const log = runShell({ port: 17932 });
  assert.deepEqual(log.find((x) => x[0] === 'dialog'), ['dialog', 'Выбор', ['openFile', 'multiSelections'], { win32: 'exe', darwin: 'app' }[process.platform] ?? null]);
  assert.deepEqual(log.find((x) => x[0] === 'picked')[1], ['C:\\Games\\a.exe', 'C:\\Games\\b.exe']);
});

test('electron-main: --minimized (автозапуск с Windows) сразу уходит в трей', () => {
  const log = runShell({ port: 17933, argv: ['--minimized'] });
  const names = log.map((x) => x[0]);
  assert.ok(names.includes('tray'), 'значок в трее есть');
  assert.ok(!names.includes('show') && !names.includes('minimize'), 'окно не показывается и не висит на панели задач: программа ждёт в трее');
});

test('трей: крестик прячет окно в трей, VPN не выключается; «Выход» в меню закрывает программу', () => {
  const log = runShell({ port: 17934, steps: `
setTimeout(() => {
  log.push(['tip', globalThis.__tray.tip, globalThis.__tray.img]);
  log.push(['items', flat(globalThis.__tray.menu).map((i) => i.label).filter(Boolean)]);
  theWin.tryClose();                           // крестик
  globalThis.__tray.emit('click');             // щелчок по значку возвращает окно
  log.push(['visible', theWin.isVisible()]);
  theWin.tryClose();                           // второй раз подсказка уже не показывается
}, 1200);
setTimeout(() => clickItem('Quit'), 1800);` });
  const tip = log.find((x) => x[0] === 'tip');
  assert.match(tip[1], /^UniConnect — Disconnected/, 'по умолчанию английский');
  assert.equal(tip[2], 'tray.png');
  const items = log.find((x) => x[0] === 'items')[1];
  for (const l of ['Open UniConnect', 'Connect', 'Auto server selection', 'WARP', 'Quit']) assert.ok(items.some((x) => x.startsWith(l)), l);
  const closes = log.filter((x) => x[0] === 'closed');
  assert.deepEqual(closes.map((x) => x[1]), [false, false], 'крестик не закрывает программу');
  assert.ok(log.some((x) => x[0] === 'hide'), 'окно спрятано');
  assert.deepEqual(log.find((x) => x[0] === 'visible'), ['visible', true], 'щелчок по значку показывает окно');
  assert.equal(log.filter((x) => x[0] === 'balloon').length, process.platform === 'win32' ? 1 : 0, 'подсказка про трей — один раз');
  assert.equal(log.at(-1)[0], 'trayDestroy', '«Выход» убирает значок и завершает программу (код 0 проверен в runShell)');
});

test('трей: меню и значок следят за состоянием; без «прятать в трей» крестик закрывает программу', () => {
  const log = runShell({ port: 17935, settings: { trayOnClose: false, lang: 'ru' }, steps: `
setTimeout(async () => {
  await globalThis.__uniconnect.call('addLinks', 'trojan://pw@pl.example.com:443#🇵🇱 Польша');
  await new Promise((r) => setTimeout(r, 300));
  log.push(['srv', globalThis.__tray.tip, flat(globalThis.__tray.menu).filter((i) => i.type === 'radio').map((i) => [i.label, i.checked])]);
  await globalThis.__uniconnect.call('setSettings', { trayOnMinimize: true });
  await new Promise((r) => setTimeout(r, 300));
  theWin.emit('minimize', {});                 // «свернуть» тоже уходит в трей
  log.push(['afterMin', theWin.isVisible()]);
  theWin.tryClose();                           // trayOnClose выключен: обычное закрытие
}, 1200);` });
  const srv = log.find((x) => x[0] === 'srv');
  assert.match(srv[1], /^UniConnect — Отключено\nПольша/, 'по-русски, если выбран русский; сервер без флага');
  assert.deepEqual(srv[2], [['Польша', true]], 'выбор сервера в меню трея');
  assert.deepEqual(log.find((x) => x[0] === 'afterMin'), ['afterMin', false]);
  assert.deepEqual(log.find((x) => x[0] === 'closed'), ['closed', true]);
  assert.equal(log.at(-1)[0], 'trayDestroy', 'программа завершилась');
});
