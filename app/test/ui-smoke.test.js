// Дымовой тест интерфейса: прогоняет renderer/*.js на «поддельном» DOM и реальном бэкенде,
// нажимает переключатели и кнопки и проверяет, что действия доходят до бэкенда.
import test from 'node:test';
import assert from 'node:assert/strict';
import vm from 'node:vm';
import { readFile, mkdtemp } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { Backend } from '../src/backend.js';

class Node {}
class Text extends Node { constructor(t) { super(); this.textContent = t; } }
class El extends Node {
  constructor(tag) { super(); this.tag = tag; this.tagName = tag.toUpperCase(); this.children = []; this.attrs = {}; this.style = { setProperty() {} }; this.dataset = {}; this.scrollTop = 0; this.className = ''; this._text = ''; this.handlers = {}; }
  append(...k) { for (const c of k) if (c instanceof El) c.parent = this; this.children.push(...k); }
  replaceChildren(...k) { for (const c of k) if (c instanceof El) c.parent = this; this.children = k; }
  setAttribute(k, v) { this.attrs[k] = v; }
  getAttribute(k) { return this.attrs[k] ?? null; }
  addEventListener(t, fn) { (this.handlers[t] ??= []).push(fn); }
  querySelectorAll() { return []; }
  querySelector() { return null; }
  removeEventListener() {}
  focus() {} blur() {}
  // для эффектов и анимаций нового оформления (motion.js, look.js)
  get classList() {
    const set = (on, c) => { const l = this.className.split(/\s+/).filter((x) => x && x !== c); if (on) l.push(c); this.className = l.join(' '); };
    return { add: (...c) => c.forEach((x) => set(true, x)), remove: (...c) => c.forEach((x) => set(false, x)), contains: (c) => this.className.split(/\s+/).includes(c),
      toggle: (c, f) => { const on = f ?? !this.className.split(/\s+/).includes(c); set(on, c); return on; } };
  }
  appendChild(c) { this.append(c); return c; }
  insertBefore(c) { this.append(c); return c; }
  closest() { return null; }
  contains() { return false; }
  getBoundingClientRect() { return { left: 0, top: 0, width: 100, height: 40, right: 100, bottom: 40 }; }
  animate() { return { finished: Promise.resolve(), cancel() {}, onfinish: null }; }
  getContext() { return null; }
  remove() { if (this.parent) this.parent.children = this.parent.children.filter((c) => c !== this); }
  set textContent(v) { this._text = v; this.children = []; }
  get textContent() { return this._text + this.children.map((c) => c.textContent ?? '').join(''); }
}

const fire = (el, type, extra = {}) => { for (const fn of el.handlers[type] ?? []) fn({ target: el, stopPropagation() {}, preventDefault() {}, key: '', ...extra }); };
const all = (n, pred, out = []) => { if (n instanceof El && pred(n)) out.push(n); for (const c of n.children ?? []) all(c, pred, out); return out; };
const hasCls = (n, c) => n.className.split(/\s+/).includes(c);
const tick = (ms = 40) => new Promise((r) => setTimeout(r, ms));
const checkbox = (root) => all(root, (n) => n.tag === 'input' && n.attrs.type === 'checkbox')[0];
const button = (root, text, exact = false) => all(root, (n) => n.tag === 'button' && (exact ? n.textContent.trim() === text : n.textContent.includes(text)))[0];

const SCRIPTS = ['icons.js', 'dialog.js', 'motion.js', 'theme.js', 'i18n-data.js', 'i18n.js', 'apppicker.js', 'zapret.js', 'unblock.js', 'panel.js', 'brands.js', 'look.js', 'onboard.js', 'procs.js', 'app.js']; // как в index.html

async function boot() {
  const dir = await mkdtemp(path.join(os.tmpdir(), 'vpn-ui-'));
  const handlers = [];
  const b = new Backend({ dataDir: dir, emit: (n, p) => { for (const h of handlers) h(n, JSON.parse(JSON.stringify(p ?? null))); } });
  await b.init();
  await b.addLinks([
    'vless://00000000-0000-4000-8000-000000000001@a.example.com:443?type=xhttp&security=reality&pbk=K&sid=ab&sni=x.com#A',
    'hysteria2://pw@c.example.com:443#Hy',
  ].join('\n'));
  await b.importRouting(await readFile(new URL('../samples/rus-routing.txt', import.meta.url), 'utf8'));
  await b.setApps([{ exe: 'VALORANT.exe', mode: 'direct' }, { exe: 'Discord.exe', mode: 'vpn' }, { exe: 'Telegram.exe', mode: 'proxy' }]);
  b.state.subscriptions.push({ id: 's1', name: 'Подписка', url: 'https://x/y', updatedAt: Date.now(), userinfo: { upload: 1e9, download: 5e9, total: 0, expire: 0 } });
  b.state.servers[0].subId = 's1';

  const els = new Map();
  const doc = {
    createElement: (t) => new El(t), createTextNode: (t) => new Text(t),
    getElementById: (id) => { if (!els.has(id)) els.set(id, new El('div')); return els.get(id); },
    documentElement: new El('html'), body: new El('body'), hidden: false, activeElement: null, addEventListener() {},
    querySelector: () => null, querySelectorAll: () => [], removeEventListener() {}, fonts: { load: async () => [], ready: Promise.resolve() },
  };
  const calls = [];
  const saved = [];
  const mocks = {
    getLogs: () => ['line 1', 'line 2'],
    coreStatus: () => ({ xray: false, version: null, wintun: false, geo: false }),
    scanApps: () => [{ exe: 'chrome.exe', known: { label: 'Chrome', kind: 'browser' } }, { exe: 'cs2.exe', known: { label: 'Counter-Strike 2', kind: 'game' } }, { exe: 'svchost.exe', known: null }],
    scanInstalledApps: () => [
      { name: 'Counter-Strike 2', title: 'Counter-Strike 2', exe: 'cs2.exe', path: 'D:\\Steam\\steamapps\\common\\CS2\\game\\bin\\win64\\cs2.exe', source: 'Steam', kind: 'game' },
      { name: 'Telegram Desktop', title: 'Telegram Desktop', exe: 'Telegram.exe', path: 'C:\\Telegram\\Telegram.exe', source: 'Windows', kind: 'app' },
      // папки показываются только для установленного (Roblox — для проверки папок в Zapret)
      { name: 'Roblox', title: 'Roblox', exe: 'RobloxPlayerBeta.exe', path: 'C:\\Users\\user\\AppData\\Local\\Roblox\\Versions\\v1\\RobloxPlayerBeta.exe', source: 'Windows', kind: 'game' },
    ],
    pickFiles: () => [{ name: 'bar', exe: 'bar.exe', path: 'D:\\Games\\bar.exe', source: 'Файл', kind: 'app' }],
    setWarp: (on, mode) => { calls.push(['setWarp', on, mode]); }, // настоящий вызов ходит в Cloudflare
    autoConnect: () => { calls.push(['autoConnect']); return b.state.servers[0].id; },
    panelRules: () => b.panelRules(),
    panelWatch: () => null,
    saveTextFile: (o) => { saved.push(o); return { path: 'C:\\Users\\user\\Documents\\' + o.name }; },
    panelConnections: () => ({ kind: 'singbox', total: 2, byProcess: [{ name: 'chrome.exe', up: 10, down: 2048, count: 2, outbounds: ['VPN'] }], byOutbound: [{ name: 'VPN', up: 10, down: 2048, count: 2 }],
      list: [{ id: '1', start: Date.now(), network: 'tcp', host: 'example.com', ip: '1.1.1.1', port: 443, process: 'chrome.exe', inbound: 'tun', outbound: 'proxy', outboundLabel: 'VPN', up: 10, down: 2048 },
        { id: '2', start: Date.now(), network: 'udp', host: 'ya.ru', ip: '', port: 443, process: '', inbound: 'tun', outbound: 'direct', outboundLabel: 'Напрямую', up: 0, down: 0 }] }),
  };
  const direct = new Set(['getState', 'setSettings', 'setZapret', 'zapretToggle', 'setApps', 'selectServer', 'updateProfile', 'zapretCommand', 'applyProfilePreset', 'saveProfileAs', 'loadProfile', 'deleteProfile', 'exportSettings', 'importSettings']);
  const api = {
    call: async (m, ...a) => {
      try {
        if (m === 'copy') return { ok: true };
        calls.push([m, ...a]);
        if (m === 'getState') return { ok: b.publicState() };
        if (mocks[m]) return { ok: await mocks[m](...a) };
        if (direct.has(m)) return { ok: await b[m](...a) };
        return { ok: undefined };
      } catch (e) { return { error: e.message }; }
    },
    onEvent: (cb) => handlers.push(cb),
  };
  const ctx = vm.createContext({
    window: { api }, document: doc, Node, localStorage: { getItem: () => null, setItem() {} },
    matchMedia: () => ({ matches: false }), requestAnimationFrame: (f) => { f(); return 1; }, cancelAnimationFrame() {},
    navigator: { clipboard: { readText: async () => '' }, hardwareConcurrency: 8, deviceMemory: 8, language: 'ru' }, confirm: () => true,
    setTimeout, clearTimeout, setInterval: () => 0, clearInterval() {}, Date, console,
    // окно браузера: эффекты, анимации и оформление (motion.js, look.js, onboard.js) только подписываются на события
    addEventListener() {}, removeEventListener() {}, innerWidth: 1280, innerHeight: 800, devicePixelRatio: 1,
    performance: { now: () => Date.now() }, getComputedStyle: () => ({ getPropertyValue: () => '' }),
    ResizeObserver: class { observe() {} unobserve() {} disconnect() {} }, IntersectionObserver: class { observe() {} unobserve() {} disconnect() {} },
    location: { reload() {}, href: 'http://127.0.0.1/', search: '', hash: '' }, URL, URLSearchParams, CSS: { escape: String, supports: () => true }, Image: class {}, FontFace: class { load() { return Promise.resolve(this); } },
  });
  ctx.window = Object.assign(ctx, { api });
  const src = (await Promise.all(SCRIPTS.map((f) => readFile(new URL(`../renderer/${f}`, import.meta.url), 'utf8')))).join('\n')
    + '\n;ask = async () => true;' // окна подтверждения (dialog.js) в тесте сразу отвечают «да»
    + '\n;globalThis.__t = { PAGES, draw, applyTheme, PRESETS, setPage: (p) => { page = p; }, setTab: (v) => { pnTab = v; }, PN, CAT, PK, pnPaintConns, importAll, get S() { return S; } };';
  vm.runInContext(src, ctx);
  await tick(60); // дать отработать начальной загрузке
  return { b, ctx, t: ctx.__t, doc, handlers, calls, saved, main: doc.getElementById('main') };
}

test('все страницы рисуются без ошибок, темы применяются', async () => {
  const { t, doc, handlers } = await boot();
  assert.ok(t.S, 'состояние загружено');
  for (const need of ['panel', 'zapret']) assert.ok(t.PAGES[need], `есть страница ${need}`);
  for (const p of Object.keys(t.PAGES)) {
    t.setPage(p);
    assert.doesNotThrow(() => t.draw(), `страница ${p}`);
    assert.ok(doc.getElementById('main').children.length > 0, `страница ${p} не пустая`);
  }
  for (const id of Object.keys(t.PRESETS)) {
    assert.doesNotThrow(() => t.applyTheme({ preset: id, accent: '#ff00aa', radius: 10, fontScale: 1.1, density: 'compact', motion: false }), `тема ${id}`);
  }
  // события
  for (const h of handlers) {
    h('status', { state: 'on', since: Date.now(), warnings: ['w'], tun: true });
    h('log', 'hello'); h('ping', { id: t.S.servers[0].id, ms: 42 }); h('progress', { text: 't', p: 0.5 });
  }
  t.setPage('home');
  assert.doesNotThrow(() => t.draw());
});

test('главная: чипы WARP и Zapret, кнопка автовыбора', async () => {
  const { t, main, calls } = await boot();
  t.setPage('home'); t.draw();
  const chip = (text) => all(main, (n) => hasCls(n, 'chip') && n.textContent.trim().startsWith(text))[0];
  assert.ok(chip('WARP') && chip('Zapret'), 'чипы на месте');
  fire(chip('WARP'), 'click');
  await tick();
  assert.ok(calls.some((c) => c[0] === 'setWarp' && c[1] === true), 'WARP включается через setWarp(true)');
  // «Авто-выбор» — переключатель, как TUN: ядро само держит самый быстрый сервер
  fire(button(main, 'Авто-выбор'), 'click');
  await tick();
  assert.ok(calls.some((c) => c[0] === 'setSettings' && c[1]?.autoPick === true), 'авто-выбор включается настройкой autoPick');
});

test('Zapret: сервисы, свои программы, файл и вручную доходят до бэкенда', async () => {
  const { t, b, main, calls } = await boot();
  t.setPage('zapret'); t.draw();
  assert.match(main.textContent, /Стратегия обхода/);
  assert.match(main.textContent, /Свои программы и игры/);

  // сервис Telegram
  const row = all(main, (n) => hasCls(n, 'row') && n.textContent.includes('Telegram'))[0];
  const sw = checkbox(row);
  sw.checked = true; fire(sw, 'change');
  await tick();
  assert.equal(b.state.zapret.presets.telegram, true);

  // игра вручную
  const input = all(main, (n) => n.tag === 'input' && n.attrs.placeholder?.startsWith('game.exe'))[0];
  assert.ok(input, 'поле «вручную» есть');
  input.value = 'C:\\Games\\Foo\\foo.exe';
  const add = all(main, (n) => hasCls(n, 'pmanual'))[0];
  fire(button(add, 'Добавить', true), 'click');
  await tick();
  // на медленной машине (GitHub Actions) новое состояние доходит до UI не сразу
  for (let i = 0; i < 100 && !t.S.zapret.custom.some((c) => c.exe === 'foo.exe'); i++) await tick();
  assert.ok(b.state.zapret.custom.some((c) => c.exe === 'foo.exe'), 'foo.exe добавлена');
  assert.match(t.S.zapret.custom.map((c) => c.exe).join(), /foo\.exe/, 'UI получил новое состояние');

  // файл через системный диалог
  fire(button(main, 'Добавить файл'), 'click');
  await tick();
  for (let i = 0; i < 100 && !t.S.zapret.custom.some((c) => c.exe === 'bar.exe'); i++) await tick();
  assert.ok(calls.some((c) => c[0] === 'pickFiles'));
  assert.ok(b.state.zapret.custom.some((c) => c.exe === 'bar.exe'), 'bar.exe добавлена из диалога');

  // установленная игра из каталога включается переключателем
  const cs = all(main, (n) => hasCls(n, 'pitem') && !hasCls(n, 'pfolder') && n.textContent.includes('Counter-Strike 2'))[0];
  assert.ok(cs, 'установленная игра видна в списке');
  const csw = all(cs, (n) => n.tag === 'input' && n.attrs.type === 'checkbox').pop();
  csw.checked = true; fire(csw, 'change');
  await tick();
  for (let i = 0; i < 100 && !t.S.zapret.custom.some((c) => c.exe === 'cs2.exe'); i++) await tick();
  assert.ok(b.state.zapret.custom.some((c) => c.exe === 'cs2.exe'));

  // во вкладке «Приложения» программа из Zapret помечена меткой
  t.setPage('apps'); t.draw(); await tick();
  const csApp = () => all(main, (n) => hasCls(n, 'pitem') && !hasCls(n, 'pfolder') && n.textContent.includes('Counter-Strike 2'))[0];
  Object.assign(t.S.zapret, { enabled: true, bypassVpn: true }); // метка есть, только пока Zapret включён
  t.draw();
  assert.ok(csApp() && all(csApp(), (n) => hasCls(n, 'zap')).length === 1, 'метка Zapret у CS2 в «Приложениях»');

  // игра с античитом: Zapret её пакеты не меняет никогда, а «напрямую» она идёт, только если это включено в настройках
  t.S.zapret.antiCheat = { on: true, direct: true, services: ['csgo.exe'], games: ['cs2.exe'] };
  t.draw();
  assert.match(csApp().textContent, /Античит: напрямую/);
  assert.equal(all(csApp(), (n) => hasCls(n, 'zap')).length, 0);
  t.setPage('zapret'); t.draw();
  const folder = () => all(main, (n) => hasCls(n, 'pfolder') && n.textContent.includes('Counter-Strike 2'))[0];
  assert.match(folder().textContent, /Игра с античитом: Zapret её пакеты не меняет/);
  t.S.zapret.antiCheat.direct = false; // маршрут игры выбирает человек
  t.draw();
  assert.match(folder().textContent, /Игра с античитом: Zapret её пакеты не меняет/);
  t.setPage('apps'); t.draw();
  assert.doesNotMatch(csApp().textContent, /Античит/);
  delete t.S.zapret.antiCheat;
  t.setPage('zapret'); t.draw(); await tick();

  // счётчик и фильтр «Выбрано»
  const sel = all(main, (n) => hasCls(n, 'chip') && n.textContent.startsWith('Выбрано'))[0];
  assert.match(sel.textContent, /3/);

  // выключение удаляет из списка
  const foo = all(main, (n) => hasCls(n, 'pitem') && n.textContent.includes('foo.exe'))[0];
  const fsw = all(foo, (n) => n.tag === 'input' && n.attrs.type === 'checkbox').pop();
  fsw.checked = false; fire(fsw, 'change');
  await tick();
  assert.ok(!b.state.zapret.custom.some((c) => c.exe === 'foo.exe'));

  // очистка
  fire(button(main, 'Очистить'), 'click');
  await tick();
  assert.equal(b.state.zapret.custom.length, 0);
});

test('Zapret: главный переключатель показывает ошибку, а не зависает (вне Windows)', async () => {
  const { t, b, main } = await boot();
  t.setPage('zapret'); t.draw();
  const master = all(main, (n) => hasCls(n, 'zap-master'))[0];
  const sw = checkbox(master);
  sw.checked = true; fire(sw, 'change');
  await tick();
  // выключатель возвращается после записи настроек на диск — на загруженной машине это дольше одного тика
  for (let i = 0; i < 100 && b.state.zapret.enabled; i++) await tick();
  assert.equal(b.state.zapret.enabled, false, 'включение не удалось, выключатель вернулся');
});

test('Приложения: каталог установленных, режим в строке, добавление файла', async () => {
  const { t, b, main } = await boot();
  t.setPage('apps'); t.draw();
  await tick();
  assert.match(main.textContent, /Counter-Strike 2/);
  const cs = all(main, (n) => hasCls(n, 'pitem') && !hasCls(n, 'pfolder') && n.textContent.includes('Counter-Strike 2'))[0];
  fire(button(cs, 'Напрямую', true), 'click');
  await tick();
  assert.ok(b.state.apps.some((a) => a.exe === 'cs2.exe' && a.mode === 'direct'));
  fire(button(main, 'Добавить файл'), 'click');
  await tick();
  assert.ok(b.state.apps.some((a) => a.exe === 'bar.exe' && a.mode === 'vpn'));
  // фильтр «Игры» оставляет только игры
  fire(all(main, (n) => hasCls(n, 'chip') && n.textContent === 'Игры')[0], 'click');
  const list = all(main, (n) => hasCls(n, 'plist'))[0];
  assert.match(list.textContent, /Counter-Strike 2/);
  assert.doesNotMatch(list.textContent, /Telegram Desktop/);
});

test('Панель: обзор принимает трафик, вкладки рисуются', async () => {
  const { t, main, handlers, b } = await boot();
  t.setPage('panel');
  for (const h of handlers) h('status', { state: 'on', since: Date.now(), tun: true, engine: 'singbox' });
  assert.match(main.textContent, /Трафик в реальном времени/);
  for (const h of handlers) h('traffic', { at: Date.now(), kind: 'singbox', up: 1000, down: 500000, upSpeed: 2048, downSpeed: 10240, conns: 3, memory: 4e6, via: null, direct: null });
  assert.ok(t.PN.series.length >= 1, 'точка попала на график');
  assert.match(main.textContent, /10 (KB|КБ)\/с/, 'скорость показана на странице');
  for (const tab of ['overview', 'servers', 'conns', 'rules', 'logs']) {
    t.setTab(tab);
    assert.doesNotThrow(() => t.draw(), `вкладка ${tab}`);
    await tick(60);
    assert.ok(main.textContent.length > 20, `вкладка ${tab} не пустая`);
  }
  t.setTab('conns'); t.draw(); await tick(60);
  assert.match(main.textContent, /example\.com/, 'соединения показаны');
  assert.match(main.textContent, /chrome\.exe/, 'и программы тоже');
  assert.match(main.textContent, /Всего: 2/);
  // опрос принёс новые данные: счётчик обновляется на месте, а не залипает до перерисовки страницы
  t.PN.conns = { ...t.PN.conns, total: 7 }; t.pnPaintConns();
  assert.match(main.textContent, /Всего: 7/, 'счётчик соединений обновляется');
  t.setTab('rules'); t.draw(); await tick(60);
  assert.match(main.textContent, /Профиль/);
  // отключение: данные пропадают
  for (const h of handlers) h('traffic', null);
  assert.equal(t.PN.series.length, 0);
  assert.ok(b);
});

test('Качество серверов: вкладка панели, рейтинг в списке, очистка истории', async () => {
  const { t, main, calls } = await boot();
  t.setPage('panel'); t.setTab('quality'); t.draw();
  assert.match(main.textContent, /Истории пока нет/);
  const [a, hy] = t.S.servers.map((x) => x.id);
  const q = (ms, loss, score) => ({ n: 50, ms, loss, jitter: 4, score });
  t.S.quality = { [a]: { score: 31, hour: null, day: q(640, 22, 31), week: q(600, 20, 35) }, [hy]: { score: 97, hour: q(60, 0, 99), day: q(70, 0, 97), week: q(75, 0.5, 96) } };
  t.draw();
  const rows = all(main, (n) => hasCls(n, 'cq') && !hasCls(n, 'th'));
  assert.equal(rows.length, 2);
  assert.match(rows[0].textContent, /Hy.*97 · отлично.*60 мс, потери 0%/); // лучший сверху
  assert.match(rows[1].textContent, /31 · плохо.*нет проверок.*640 мс, потери 22%/);
  fire(button(main, 'Очистить историю'), 'click');
  await tick();
  assert.ok(calls.some((c) => c[0] === 'qualityClear'));
  t.setPage('servers'); t.draw();
  assert.match(main.textContent, /★ 97/);
});

test('Настройки: автоподключение выбирает серверы и режим', async () => {
  const { t, b, main } = await boot();
  t.setPage('set-conn'); t.draw();
  assert.match(main.textContent, /Автоподключение/);
  const rows = all(main, (n) => hasCls(n, 'arow2'));
  assert.equal(rows.length, 2, 'оба сервера в списке');
  const first = checkbox(rows[0]);
  first.checked = false; fire(first, 'change');
  await tick();
  assert.equal(b.state.settings.auto.ids.length, 1, 'остался один отмеченный сервер');
  fire(all(main, (n) => hasCls(n, 'seg'))[0] && button(main, 'По порядку', true), 'click');
  await tick();
  assert.equal(b.state.settings.auto.mode, 'order');
  fire(button(main, 'Все', true), 'click');
  await tick();
  assert.deepEqual(b.state.settings.auto.ids, [], 'пустой список означает «все»');
  // «Подключаться при запуске» переключается
  const row = all(main, (n) => hasCls(n, 'row') && n.textContent.includes('Подключаться при запуске'))[0];
  const sw = checkbox(row);
  sw.checked = true; fire(sw, 'change');
  await tick();
  assert.equal(b.state.settings.autoConnect, true);
});

test('Мосты и WARP: переключатель и режим WARP', async () => {
  const { t, main, calls } = await boot();
  t.setPage('bridges'); t.draw();
  assert.match(main.textContent, /WARP: включение и режим/);
  fire(button(main, 'Только WARP', true), 'click');
  await tick();
  assert.ok(calls.some((c) => c[0] === 'setWarp' && c[2] === 'solo'));
});

test('папки: Valorant со всем Riot и Vanguard одним щелчком — в «Приложениях» и в Zapret', async () => {
  const { t, b, main } = await boot();
  t.setPage('apps'); t.draw();
  const folder = () => all(main, (n) => hasCls(n, 'pfolder') && n.textContent.includes('Valorant + Riot Client'))[0];
  assert.ok(folder(), 'папка Valorant есть');
  fire(button(folder(), 'Напрямую', true), 'click'); await tick(80);
  const modes = new Map(b.state.apps.map((a) => [a.exe, a.mode]));
  for (const exe of ['VALORANT.exe', 'VALORANT-Win64-Shipping.exe', 'RiotClientServices.exe', 'vgc.exe']) assert.equal(modes.get(exe), 'direct', exe);
  t.draw();
  assert.ok(hasCls(button(folder(), 'Напрямую', true), 'on'), 'режим папки виден');
  fire(button(folder(), 'По правилам', true), 'click'); await tick(80);
  assert.ok(!b.state.apps.some((a) => a.exe === 'vgc.exe'), 'и снимается одним щелчком');
  t.setPage('zapret'); t.draw();
  const rf = all(main, (n) => hasCls(n, 'pfolder') && n.textContent.includes('Roblox'))[0];
  const box = checkbox(rf); box.checked = true; fire(box, 'change'); await tick(80);
  const ex = b.state.zapret.custom.map((c) => c.exe);
  for (const exe of ['RobloxPlayerBeta.exe', 'RobloxStudioBeta.exe', 'RobloxCrashHandler.exe']) assert.ok(ex.includes(exe), exe);
});

test('WARP: при выключенном WARP режим «Выкл», им же WARP и выключается', async () => {
  const { t, main, calls, b } = await boot();
  t.setPage('bridges'); t.draw();
  const seg = () => all(main, (n) => n.tag === 'button' && hasCls(n, 'on') && ['Выкл', 'Поверх сервера', 'Только WARP'].includes(n.textContent.trim()))[0]?.textContent.trim();
  assert.equal(seg(), 'Выкл', 'WARP выключен — «Поверх сервера» не подсвечивается');
  assert.match(main.textContent, /Выключен: трафик идёт только через ваш сервер/);
  fire(button(main, 'Выкл', true), 'click'); await tick();
  assert.ok(!calls.some((c) => c[0] === 'setWarp'), 'уже выключен — ничего не дёргаем');
  b.state.servers.push({ id: 'w', name: 'WARP', protocol: 'wireguard', warp: true, address: '162.159.192.1', port: 2408 });
  b.state.settings.warp = { on: true, mode: 'chain' };
  t.S.warp = b.publicState().warp; t.draw();
  assert.equal(seg(), 'Поверх сервера');
  fire(button(main, 'Выкл', true), 'click'); await tick();
  assert.ok(calls.some((c) => c[0] === 'setWarp' && c[1] === false), '«Выкл» выключает WARP');
});

test('Настройки: «Сброс приложения» — последняя карточка, вызывает resetAll', async () => {
  const { t, main, calls } = await boot();
  t.setPage('settings'); t.draw();
  const cards = all(main, (n) => hasCls(n, 'card') && n.children?.[0]?.tag === 'h2');
  assert.equal(cards.at(-1).children[0].textContent, 'Сброс приложения', 'в самом низу');
  const row = all(main, (n) => n.textContent?.startsWith?.('Удалить и прежнюю сборку Zapret') && hasCls(n, 'row'))[0];
  const box = checkbox(row); box.checked = true; fire(box, 'change');
  fire(button(main, 'Сбросить всё', true), 'click'); await tick();
  assert.equal(JSON.stringify(calls.find((c) => c[0] === 'resetAll')), JSON.stringify(['resetAll', { withDownloads: true }]));
});

test('Настройки: «Окно и трей» видно только в своём окне и меняет настройки', async () => {
  const { t, main, b } = await boot();
  t.setPage('settings'); t.draw();
  assert.doesNotMatch(main.textContent, /Окно и трей/, 'в браузере трея нет');
  t.S.shell = 'electron'; t.draw();
  assert.match(main.textContent, /Окно и трей/);
  assert.match(main.textContent, /Крестик прячет в трей/);
  const row = all(main, (n) => n.textContent?.startsWith?.('Сворачивать в трей') && hasCls(n, 'row'))[0] ?? null;
  assert.ok(row, 'строка «Сворачивать в трей»');
  const box = checkbox(row);
  box.checked = true; fire(box, 'change');
  await tick(80);
  assert.equal(b.state.settings.trayOnMinimize, true);
  assert.equal(b.state.settings.trayOnClose, true, 'по умолчанию крестик прячет в трей');
});

test('Маршрутизация: готовые профили применяются, свой профиль сохраняется', async () => {
  const { t, main, b } = await boot();
  t.setPage('routing'); t.draw();
  assert.match(main.textContent, /Профили/);
  for (const n of ['Стандартный', 'Только заблокированное', 'Игры напрямую', 'Без рекламы']) assert.ok(main.textContent.includes(n), n);
  // профили стран — в выборе «Страна, где вы сейчас»
  for (const n of ['Россия', 'Польша']) assert.ok(all(main, (x) => x.tag === 'option' && x.textContent.includes(n)).length, n);
  const card = all(main, (n) => hasCls(n, 'prof') && n.textContent.startsWith('Игры напрямую'))[0];
  fire(button(card, 'Применить'), 'click'); await tick(80);
  assert.equal(b.state.profile.name, 'Игры напрямую');
  assert.match(main.textContent, /Включён/);
  const input = all(main, (n) => n.tag === 'input' && /Название/.test(n.attrs.placeholder ?? n.placeholder ?? ''))[0];
  input.value = 'Мой'; fire(input, 'input');
  fire(button(main, 'Сохранить текущий'), 'click'); await tick(80);
  assert.equal(b.state.profiles[0].name, 'Мой');
  assert.match(main.textContent, /Мои профили[\s\S]*Мой/);
});

test('Настройки: экспорт всех настроек в файл и импорт обратно', async () => {
  const { t, main, b, saved } = await boot();
  t.setPage('settings'); t.draw();
  assert.match(main.textContent, /Резервная копия настроек/);
  fire(button(main, 'Экспорт в файл'), 'click'); await tick(80);
  assert.equal(saved.length, 1);
  assert.match(saved[0].name, /^UniConnect-настройки-\d{4}-\d\d-\d\d\.json$/);
  const data = JSON.parse(saved[0].text);
  assert.equal(data.kind, 'uniconnect-settings');
  assert.equal(data.servers, undefined, 'по умолчанию без серверов');
  // меняем настройку, затем возвращаем из файла через окно выбора файла
  await b.setSettings({ tun: !data.settings.tun });
  const file = all(main, (n) => n.tag === 'input' && (n.attrs.type ?? n.type) === 'file')[0];
  assert.ok(file, 'поле выбора файла');
  await t.importAll(saved[0].text); await tick(80);
  assert.equal(b.state.settings.tun, data.settings.tun, 'настройка вернулась из файла');
});

test('вид главной настраивается только в Настройках: раскладка и блоки', async () => {
  const { t, ctx, main } = await boot();
  const mem = {};
  ctx.localStorage = { getItem: (k) => mem[k] ?? null, setItem: (k, v) => { mem[k] = String(v); }, removeItem: (k) => { delete mem[k]; } };
  t.setPage('home'); t.draw();
  assert.ok(all(main, (n) => hasCls(n, 'home-one')).length, 'по умолчанию — одна колонка, кнопка по центру');
  assert.equal(all(main, (n) => n.tag === 'button' && /Вид главной/.test(n.attrs?.title ?? '')).length, 0, 'на главной кнопки правки нет');
  t.setPage('set-look'); t.draw();
  fire(button(main, 'Две колонки'), 'click'); await tick();
  assert.equal(JSON.parse(mem.homeLayout).mode, 'split');
  t.draw();
  const card = all(main, (n) => hasCls(n, 'card') && n.textContent.startsWith('Главный экран'))[0];
  const inputs = all(card, (n) => n.tag === 'input');
  const last = inputs[inputs.length - 1]; last.checked = true; // последний блок — лог, по умолчанию скрыт
  fire(last, 'change'); await tick();
  assert.ok(!JSON.parse(mem.homeLayout).hidden.includes('log'), 'лог включается переключателем');
  t.setPage('home'); t.draw();
  assert.ok(all(main, (n) => hasCls(n, 'home-grid')).length, 'главная — две колонки');
});

test('проверка пинга: кружок у ещё не проверенных серверов, как в INCY', async () => {
  const { t, main, handlers } = await boot();
  t.setPage('servers'); t.draw(); // на главной по умолчанию списка серверов нет — он на странице «Серверы»
  const ids = t.S.servers.map((x) => x.id);
  for (const h of handlers) h('pingState', { scope: 'all', done: 1, total: ids.length, pending: ids.slice(1) });
  await tick(); t.draw();
  const rings = all(main, (n) => hasCls(n, 'ring'));
  assert.ok(rings.length >= ids.length - 1, `кружков: ${rings.length}`);
  for (const h of handlers) h('pingState', null);
  await tick(); t.draw();
  assert.equal(all(main, (n) => hasCls(n, 'ring')).length, 0, 'после проверки кружков нет');
});

test('папка в «Приложениях»: после «VPN (TUN)» появляется выбор сервера для всей папки', async () => {
  const { b, t, main } = await boot();
  t.setPage('apps'); t.draw(); await tick();
  const folderRow = () => all(main, (n) => hasCls(n, 'pfolder') && n.textContent.includes('Discord'))[0];
  fire(all(folderRow(), (n) => n.tag === 'button' && n.textContent.trim() === 'VPN (TUN)')[0], 'click');
  await tick(80); t.draw(); await tick();
  const sel = all(folderRow(), (n) => n.tag === 'select' && hasCls(n, 'appsrv'))[0];
  assert.ok(sel, 'есть выбор сервера у папки');
  sel.value = b.state.servers[0].id;
  fire(sel, 'change');
  await tick(80);
  const discord = b.state.apps.filter((a) => /discord/i.test(a.exe));
  assert.ok(discord.length > 1 && discord.every((a) => a.mode === 'vpn' && a.server === b.state.servers[0].id), 'всем процессам папки задан сервер');
});

test('маршрутизация → «Наборы»: Claude через конкретный сервер одним выбором', async () => {
  const { b, t, main } = await boot();
  t.setPage('routing'); t.draw(); await tick();
  fire(button(main, 'Наборы'), 'click'); await tick();
  const tile = all(main, (n) => hasCls(n, 'set-tile') && n.textContent.includes('Claude'))[0];
  assert.ok(tile, 'есть карточка Claude');
  const sel = all(tile, (n) => n.tag === 'select')[0];
  sel.value = b.state.servers[0].id;
  fire(sel, 'change');
  await tick(80);
  assert.equal(b.state.settings.serviceSets.claude, b.state.servers[0].id);
  fire(button(main, 'Профили и списки'), 'click'); await tick();
  assert.ok(main.textContent.includes('Профили'), 'переключение вкладок работает');
});

test('мастер первого запуска: компьютер → стиль → страна → наборы → готово, правила и профиль применяются', async () => {
  const { b, t, main } = await boot();
  t.setPage('welcome'); t.draw();
  fire(button(main, 'Начать'), 'click'); await tick();
  fire(button(main, 'Дальше'), 'click'); await tick(); // компьютер: рекомендованный профиль уже выбран
  fire(button(main, 'Дальше'), 'click'); await tick(); // стиль
  fire(all(main, (n) => hasCls(n, 'ob-country') && n.textContent.includes('Польша'))[0], 'click'); await tick();
  fire(button(main, 'Дальше'), 'click'); await tick(); // страна
  fire(button(main, 'Дальше'), 'click'); await tick(); // наборы: по умолчанию реклама, видео, мессенджеры, нейросети
  fire(button(main, 'Пропустить'), 'click'); await tick(150);
  assert.equal(b.state.settings.onboarded, true);
  assert.equal(b.state.settings.country, 'pl');
  assert.equal(b.state.settings.serviceSets.ads, 'block');
  assert.equal(b.state.settings.serviceSets['ai-all'], 'proxy');
});
