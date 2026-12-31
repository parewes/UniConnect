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
const plain = (x) => JSON.parse(JSON.stringify(x)); // объекты окна — из другого контекста
const tick = (ms = 40) => new Promise((r) => setTimeout(r, ms));
const checkbox = (root) => all(root, (n) => n.tag === 'input' && n.attrs.type === 'checkbox')[0];
const button = (root, text, exact = false) => all(root, (n) => n.tag === 'button' && (exact ? n.textContent.trim() === text : n.textContent.includes(text)))[0];

const SCRIPTS = ['titlebar.js', 'icons.js', 'dialog.js', 'backdrop.js', 'fx.js', 'motion.js', 'theme.js', 'i18n-data.js', 'i18n.js', 'apppicker.js', 'zapret.js', 'unblock.js', 'panel.js', 'brands.js', 'look.js', 'onboard.js', 'lessons.js', 'learn.js', 'news.js', 'update.js', 'procs.js', 'sets.js', 'app.js']; // как в index.html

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
      { name: 'Roblox', title: 'Roblox', exe: 'RobloxPlayerBeta.exe', path: 'C:\\Users\\user\\AppData\\Local\\Roblox\\Versions\\v1\\RobloxPlayerBeta.exe', source: 'Windows', kind: 'game' },
    ],
    appRescan: () => {},
    appGroups: (rev) => (rev === 'r1' ? { rev: 'r1' } : { rev: 'r1', list: [
      { key: 'family:openai', name: 'OpenAI', family: 'openai', kind: '', sure: true, count: 2, names: ['chatgpt.exe', 'codex.exe'], files: 2, proof: ['подпись: OpenAI'], routes: [{ by: 'rules', to: 'direct' }], notes: [], products: [
        { key: 'a', name: 'ChatGPT', main: 'C:\\A\\ChatGPT.exe', where: 'C:\\A', procs: [{ pid: 1, exe: 'ChatGPT.exe', path: 'C:\\A\\ChatGPT.exe', depth: 0, kind: '', route: { by: 'rules', to: 'direct' } }] },
        { key: 'b', name: 'Codex', main: 'C:\\B\\codex.exe', where: 'C:\\B', procs: [{ pid: 2, exe: 'codex.exe', path: 'C:\\B\\codex.exe', depth: 0, kind: '', route: { by: 'rules', to: 'direct' } }] }] },
      { key: 'dir:cs2', name: 'Counter-Strike 2', family: '', kind: '', sure: true, count: 0, game: true, names: ['cs2.exe'], files: 1, guards: ['FACEIT AC'], proof: [], routes: [{ by: 'rules', to: 'direct' }], notes: [], products: [{ key: 'dir:cs2', name: 'Counter-Strike 2', main: 'D:\\cs2.exe', where: 'D:\\', procs: [] }] },
      { key: 'system', name: 'Windows', family: '', kind: 'system', sure: true, count: 1, proof: [], routes: [], notes: [], products: [{ key: 'system', name: 'Windows', procs: [{ pid: 4, exe: 'svchost.exe', path: '', depth: 0, kind: 'system' }] }] }] }),
    // то, что делает программа (desktop/app/zapret_apps.go): строка отмечается всеми своими файлами
    zapretApps: async (keys, on) => { const exes = keys.map((k) => ({ 'dir:cs2': 'cs2.exe', 'family:openai': 'ChatGPT.exe' }[k] ?? k.replace('exe:', ''))), rest = b.state.zapret.custom.filter((c) => !exes.some((e) => e.toLowerCase() === c.exe.toLowerCase())); await b.setZapret({ custom: on ? [...rest, ...exes.map((exe) => ({ name: exe, exe }))] : rest }); },
    zapretFiles: async (files) => { await b.setZapret({ custom: [...b.state.zapret.custom, ...files.map((f) => ({ name: f.split('\\').pop(), exe: f.split('\\').pop(), path: f }))] }); return files.length; },
    appAssign: (key, to) => ({ set: to }), appFiles: (files) => files.length, setCreate: () => ({ id: 'my-1' }), setSetExtras: () => ({}), routeWhy: (q) => ({ host: q.host, route: 'Через VPN', why: 'Набор «Claude»: сайт из списка набора' }), geoList: () => [],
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
    window: { api }, document: doc, Node, localStorage: { m: {}, getItem(k) { return this.m[k] ?? null; }, setItem(k, v) { this.m[k] = String(v); }, removeItem(k) { delete this.m[k]; } },
    matchMedia: () => ({ matches: false }), requestAnimationFrame: (f) => { f(); return 1; }, cancelAnimationFrame() {},
    navigator: { clipboard: { readText: async () => '' }, hardwareConcurrency: 8, deviceMemory: 8, language: 'ru' }, confirm: () => true,
    setTimeout: (f, ms) => { const x = setTimeout(f, ms); x.unref(); return x; }, clearTimeout, clearInterval() {}, Date, console,
    setInterval: () => 0, // живой список программ не держит проверку открытой
    // окно браузера: эффекты, анимации и оформление (motion.js, look.js, onboard.js) только подписываются на события
    addEventListener() {}, removeEventListener() {}, innerWidth: 1280, innerHeight: 800, devicePixelRatio: 1,
    performance: { now: () => Date.now() }, getComputedStyle: () => ({ getPropertyValue: () => '' }),
    ResizeObserver: class { observe() {} unobserve() {} disconnect() {} }, IntersectionObserver: class { observe() {} unobserve() {} disconnect() {} },
    location: { reload() {}, href: 'http://127.0.0.1/', search: '', hash: '' }, URL, URLSearchParams, CSS: { escape: String, supports: () => true }, Image: class {}, FontFace: class { load() { return Promise.resolve(this); } },
  });
  ctx.window = Object.assign(ctx, { api });
  const src = (await Promise.all(SCRIPTS.map((f) => readFile(new URL(`../renderer/${f}`, import.meta.url), 'utf8')))).join('\n')
    + '\n;ask = async () => true;' // окна подтверждения (dialog.js) в тесте сразу отвечают «да»
    + '\n;globalThis.__t = { PAGES, draw, applyTheme, PRESETS, setPage: (p) => { page = p; }, setTab: (v) => { pnTab = v; }, setLookTab: (v) => { lookTab = v; }, STYLES, LOOK_TABS, styleValues, ICONS, LESSONS, LEARN_PAGE, LEARN_TIPS, tourSpot, tourSteps, WHATS_NEW, showWhatsNew, mdNotes, updShow, updPaint, go: (p) => go(p), PN, CAT, PD, ZV, pnPaintConns, importAll, appsFrom, appsFile, saveIcons, stubIcon: (fn) => { iconData = fn; }, get S() { return S; } };';
  vm.runInContext(src, ctx);
  await tick(60); // дать отработать начальной загрузке
  ctx.__t.mock = (name, fn) => { mocks[name] = fn; };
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

test('Оформление: каждая вкладка рисуется, образ ставится целиком, вид карточек сохраняется', async () => {
  const { b, t, main } = await boot(), theme = () => b.state.settings.theme;
  for (const [id] of t.LOOK_TABS) { t.setLookTab(id); t.setPage('set-look'); assert.doesNotThrow(() => t.draw(), id); assert.ok(all(main, (n) => hasCls(n, 'card')).length > 0, `${id}: есть что настроить`); }
  t.setLookTab('looks'); t.draw();
  assert.equal(all(main, (n) => hasCls(n, 'look-card')).length, Object.keys(t.STYLES).length);
  const card = (name) => all(main, (n) => hasCls(n, 'look-card') && n.textContent.includes(name))[0];
  fire(card('Старый монитор'), 'click'); await tick(80);
  assert.deepEqual([theme().preset, theme().scan, theme().font, theme().cardStyle], ['terminal', true, 'mono', 'outline']);
  t.draw(); fire(card('Премиум'), 'click'); await tick(80);
  assert.deepEqual([theme().preset, theme().scan, theme().font, theme().cardStyle], ['graphite', false, 'system', 'soft'], 'от прежнего образа ничего не осталось');
  t.setLookTab('color'); t.draw();
  fire(all(main, (n) => hasCls(n, 'tile') && n.textContent.includes('Градиент'))[0], 'click'); await tick(80);
  assert.equal(theme().cardStyle, 'grad');
  t.setLookTab('looks'); t.draw(); fire(button(main, 'Удивить меня'), 'click'); await tick(80);
  assert.notEqual(theme().bgAnim, 'none', 'случайное сочетание — с живым фоном');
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
  t.setPage('zapret'); t.draw(); await tick(80);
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
  const cs = all(main, (n) => hasCls(n, 'pitem') && n.textContent.includes('Counter-Strike 2'))[0];
  assert.ok(cs, 'установленная игра видна в списке');
  assert.match(cs.textContent, /античит: FACEIT AC/);
  assert.equal(all(cs, (n) => hasCls(n, 'proc-caret')).length, 1, 'стрелка есть и здесь');
  assert.equal(all(cs, (n) => n.tag === 'button' && n.textContent === 'VPN (TUN)').length, 0, 'вместо кнопок маршрута — ползунок');
  const csw = all(cs, (n) => n.tag === 'input' && n.attrs.type === 'checkbox').pop();
  csw.checked = true; fire(csw, 'change');
  await tick();
  for (let i = 0; i < 100 && !t.S.zapret.custom.some((c) => c.exe === 'cs2.exe'); i++) await tick();
  assert.ok(b.state.zapret.custom.some((c) => c.exe === 'cs2.exe'));

  // игра с античитом: Zapret её пакеты не меняет никогда
  t.S.zapret.antiCheat = { on: true, direct: false, services: ['csgo.exe'], games: ['cs2.exe'] };
  t.setPage('zapret'); t.draw();
  const game = () => all(main, (n) => hasCls(n, 'pitem') && n.textContent.includes('Counter-Strike 2'))[0];
  assert.match(game().textContent, /Игра с античитом: Zapret её пакеты не меняет/);
  assert.match(game().textContent, /Мимо Zapret/);
  delete t.S.zapret.antiCheat;
  t.setPage('zapret'); t.draw(); await tick();

  // счётчик и фильтр «Выбрано»
  const sel = all(main, (n) => hasCls(n, 'chip') && n.textContent.startsWith('Выбрано'))[0];
  assert.match(sel.textContent, /2/, 'игра и строка с тем, чего на компьютере нет');

  // foo.exe и bar.exe среди программ нет: они в одной строке, и убрать можно каждую отдельно
  const lost = () => all(main, (n) => hasCls(n, 'pitem') && n.textContent.includes('Нет на этом компьютере'))[0];
  assert.match(lost().textContent, /2 программы/);
  fire(all(lost(), (n) => hasCls(n, 'proc-caret'))[0], 'click'); await tick();
  fire(all(lost(), (n) => hasCls(n, 'ibtn'))[0], 'click'); await tick(80);
  assert.ok(!b.state.zapret.custom.some((c) => c.exe === 'foo.exe') && b.state.zapret.custom.some((c) => c.exe === 'bar.exe'));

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

test('Приложения: маршрут кнопками в строке, набор под стрелкой, файл, вручную, импорт и экспорт', async () => {
  const { t, calls, main } = await boot();
  t.setPage('apps'); t.draw(); await tick(80);
  const row = (name) => all(main, (n) => hasCls(n, 'pitem') && n.textContent.includes(name))[0];
  assert.ok(row('OpenAI') && row('Counter-Strike 2'), 'список прочитан сам, без кнопки');
  assert.equal(row('svchost.exe'), undefined, 'процессы Windows не мешают');
  const last = (m) => plain(calls.filter((c) => c[0] === m).at(-1));
  for (const name of ['По правилам', 'VPN (TUN)', 'Прокси', 'Напрямую']) assert.ok(button(row('OpenAI'), name), name);
  fire(button(row('OpenAI'), 'Напрямую'), 'click'); await tick();
  assert.deepEqual(last('appAssign'), ['appAssign', 'family:openai', 'direct']);
  fire(button(row('OpenAI'), 'Прокси'), 'click'); await tick();
  assert.deepEqual(last('appAssign'), ['appAssign', 'family:openai', 'only-proxy']);
  const was = calls.length;
  fire(button(row('Counter-Strike 2'), 'По правилам'), 'click'); await tick();
  assert.equal(calls.slice(was).filter((c) => c[0] === 'appAssign').length, 0, 'уже выбранное ничего не меняет');
  fire(all(row('OpenAI'), (n) => hasCls(n, 'proc-caret'))[0], 'click'); await tick();
  const pick = all(row('OpenAI'), (n) => hasCls(n, 'appset'))[0];
  pick.value = 'claude'; fire(pick, 'change'); await tick();
  assert.deepEqual(last('appAssign'), ['appAssign', 'family:openai', 'claude'], 'набор выбирается под стрелкой');
  fire(button(main, 'Добавить файл'), 'click'); await tick(80);
  assert.deepEqual(last('appFiles'), ['appFiles', ['D:\\Games\\bar.exe'], 'proxy']);
  const hand = all(main, (n) => n.tag === 'input' && /game\.exe или/.test(n.attrs.placeholder ?? ''))[0];
  hand.value = 'foo, C:\\G\\x.exe'; fire(hand, 'keydown', { key: 'Enter' }); await tick(80);
  assert.deepEqual(last('appFiles'), ['appFiles', ['foo.exe', 'C:\\G\\x.exe'], 'proxy']);
  // прежний файл со списком и просто имена
  const by = t.appsFrom(JSON.stringify([{ exe: 'a.exe', mode: 'direct' }, { exe: 'b.exe', mode: 'vpn', server: 'proto:hy2' }, { exe: 'c.exe', mode: 'vpn', server: 'чужой' }, { exe: 'd.exe', mode: 'proxy' }]));
  assert.deepEqual(plain([...by]), [['direct', ['a.exe']], ['proto:hy2', ['b.exe']], ['proxy', ['c.exe']], ['only-proxy', ['d.exe']]]);
  assert.deepEqual(plain([...t.appsFrom('one\ntwo.exe')]), [['proxy', ['one.exe', 'two.exe']]]);
  fire(button(main, 'Очистить'), 'click'); await tick();
  assert.equal(calls.some((c) => c[0] === 'appClear'), false, 'настроенных нет — очищать нечего');
});

test('Приложения: сервер под названием, папка отсутствующих программ меняется целиком', async () => {
  const { b, t, calls, main } = await boot();
  const sid = b.state.servers[0].id, route = { by: 'set', to: sid, set: 'Мои программы: A', id: 'my-1' };
  const G = (key, name, more) => ({ key, name, family: '', kind: '', sure: true, count: 0, proof: [], notes: [], routes: [{ by: 'rules', to: 'rules' }], products: [{ key, name, main: 'C:\\' + name + '.exe', where: 'C:\\', procs: [] }], ...more });
  const stray = (exe) => G('exe:' + exe, exe, { stray: true, manual: true, exes: [exe], set: 'my-2', routes: [{ by: 'set', to: 'direct', set: 'Мои программы напрямую', id: 'my-2' }] });
  t.mock('appGroups', () => ({ rev: String(calls.length), list: [G('dir:tool', 'Tool', { set: 'my-1', routes: [route] }), G('dir:old', 'Old', { routes: [{ by: 'app', to: 'proxy', server: '' }] }), stray('putty.exe'), stray('ssh.exe')] }));
  await b.setSettings({ setExtras: { 'my-1': { name: 'Мои программы: A', quick: true, members: [] }, 'my-2': { name: 'Мои программы напрямую', quick: true, members: [] } }, serviceSets: { 'my-1': sid, 'my-2': 'direct' } }); await tick();
  t.setPage('apps'); t.draw(); await tick(80);
  const row = (name) => all(main, (n) => hasCls(n, 'pitem') && n.textContent.includes(name))[0], on = (name) => all(row(name), (n) => n.tag === 'button' && hasCls(n, 'on'))[0]?.textContent;
  assert.deepEqual([on('Tool'), on('Old'), on('Нет на этом компьютере')], ['VPN (TUN)', 'Прокси', 'Напрямую']);
  const last = (m) => plain(calls.filter((c) => c[0] === m).at(-1));
  const pick = all(row('Tool'), (n) => hasCls(n, 'appsrv'))[0];
  pick.value = ''; fire(pick, 'change'); await tick(80);
  assert.deepEqual(last('appAssign'), ['appAssign', 'dir:tool', 'proxy'], 'сервер как у основного');
  fire(button(row('Нет на этом компьютере'), 'По правилам'), 'click'); await tick(80);
  assert.deepEqual(last('appMove'), ['appMove', ['exe:putty.exe', 'exe:ssh.exe'], '']);
  assert.deepEqual(plain(t.appsFile().apps), [{ name: 'Tool', exe: 'Tool.exe', path: 'C:\\Tool.exe', mode: 'vpn', server: sid }, { name: 'Old', exe: 'Old.exe', path: 'C:\\Old.exe', mode: 'proxy' },
    { name: 'putty.exe', exe: 'putty.exe.exe', path: 'C:\\putty.exe.exe', mode: 'direct' }, { name: 'ssh.exe', exe: 'ssh.exe.exe', path: 'C:\\ssh.exe.exe', mode: 'direct' }]);
  fire(button(main, 'Очистить'), 'click'); await tick(80);
  assert.deepEqual(last('appClear'), ['appClear']);
});

test('Наборы: свой набор создаётся, защита включается щитом, маршрут объясняется', async () => {
  const { t, b, calls, main } = await boot();
  t.setPage('routing'); t.draw(); await tick();
  fire(button(main, 'Создать набор'), 'click'); await tick();
  const name = all(main, (n) => n.tag === 'input' && n.attrs.placeholder === 'Название набора')[0];
  name.value = 'Работа'; fire(name, 'input');
  fire(button(main, 'Создать', true), 'click'); await tick(80);
  assert.deepEqual(plain(calls.filter((c) => c[0] === 'setCreate').at(-1)), ['setCreate', { name: 'Работа', target: 'proxy' }]);
  const tile = all(main, (n) => hasCls(n, 'set-tile') && n.textContent.includes('Claude'))[0];
  fire(all(tile, (n) => hasCls(n, 'shield'))[0], 'click'); await tick(80);
  assert.deepEqual(plain(calls.filter((c) => c[0] === 'setSettings').at(-1)[1]), { guard: { on: true, sets: ['claude'] } });
  const host = all(main, (n) => n.tag === 'input' && /claude\.ai/.test(n.attrs.placeholder ?? ''))[0];
  host.value = 'claude.ai'; fire(host, 'input');
  fire(button(main, 'Проверить', true), 'click'); await tick(80);
  assert.match(main.textContent, /claude\.ai: через vpn[\s\S]*Набор «Claude»/);
  assert.ok(b);
});

test('Наборы: выбранное кнопками в «Приложениях» здесь не повторяется и не сбрасывается', async () => {
  const { t, b, calls, main } = await boot();
  const state = b.publicState.bind(b), extras = { 'my-1': { name: 'Мои программы напрямую', quick: true, members: [{ key: 'exe:a.exe', name: 'a', exes: ['a.exe'] }] } };
  b.publicState = () => { const s = state(); return { ...s, serviceSetCatalog: [{ id: 'mine', name: 'Мои наборы', items: Object.entries(s.settings.setExtras).filter(([id]) => id.startsWith('my-')).map(([id, x]) => ({ id, name: x.name, icon: '', apps: [], count: 0, geo: [] })) }, ...s.serviceSetCatalog] }; };
  await b.setSettings({ setExtras: extras, serviceSets: { 'my-1': 'direct', claude: 'proxy' } }); await tick();
  t.setPage('routing'); t.draw(); await tick();
  assert.doesNotMatch(main.textContent, /Мои наборы|Мои программы/);
  assert.match(main.textContent, /Включено наборов: 1/);
  fire(button(main, 'Сбросить все'), 'click'); await tick(80);
  assert.deepEqual(plain(calls.filter((c) => c[0] === 'setSettings').at(-1)[1]), { serviceSets: { 'my-1': 'direct' } }, 'маршруты программ остались');
  assert.match(main.textContent, /Пока ничего не выбрано/);
  assert.equal(button(main, 'Сбросить все'), undefined, 'сбрасывать больше нечего');
  // свой набор и набор с сайтами видны: больше их показать негде
  await b.setSettings({ setExtras: { ...extras, 'my-2': { name: 'Работа', members: [] }, 'my-3': { name: 'Мои программы через VPN', quick: true, domains: ['example.com'], members: [] } } }); await tick(); t.draw();
  assert.match(main.textContent, /Мои наборы/);
  assert.deepEqual(all(main, (n) => hasCls(n, 'mine')).map((n) => /Работа|через VPN|напрямую/.exec(n.textContent)[0]), ['Работа', 'через VPN']);
});

test('Приложения: выключенный маршрут включается прямо в строке', async () => {
  const { b, t, main } = await boot();
  t.mock('appGroups', () => ({ rev: 'x', list: [{ key: 'dir:tool', name: 'Tool', family: '', kind: '', sure: true, count: 0, proof: [], notes: [], set: 'my-1', routes: [{ by: 'rules', to: 'rules' }], products: [{ key: 'dir:tool', name: 'Tool', main: 'C:\\Tool.exe', where: 'C:\\', procs: [] }] }] }));
  await b.setSettings({ setExtras: { 'my-1': { name: 'Мои программы через VPN', quick: true, members: [] } }, serviceSets: { 'my-1': 'proxy' }, routesOff: ['set:my-1'] }); await tick();
  t.setPage('apps'); t.draw(); await tick(80);
  fire(button(main, 'выключено'), 'click'); await tick(80);
  assert.deepEqual(plain(b.state.settings.routesOff), []);
  assert.equal(button(main, 'выключено'), undefined);
});

test('Оформление: своих иконок несколько, каждую можно выбрать и удалить', async () => {
  const { b, t, main, calls } = await boot();
  t.stubIcon(async (f) => { if (f.name.endsWith('.txt')) throw new Error(`«${f.name}» не подходит`); return 'data:image/png;base64,' + f.name; });
  const saved = []; // файл сохраняет сервер: здесь важно, что окно сделает со ссылкой
  t.mock('saveAsset', (kind, data, name) => { saved.push([kind, name]); return { url: `/user-assets/icon-${name}.png` }; });
  await b.setSettings({ appIcon: 'custom', theme: { iconImg: '/user-assets/icon-old.png' } }); await tick();
  await assert.rejects(t.saveIcons([{ name: 'cat.ico' }, { name: 'note.txt' }, { name: 'dog.svg' }]), /note\.txt/, 'о неподходящем файле сказано, остальные добавлены');
  await tick();
  assert.deepEqual(saved, [['icon', 'cat.ico'], ['icon', 'dog.svg']]);
  assert.deepEqual(plain(b.state.settings.ownIcons).map((x) => x.name), ['Своя', 'cat', 'dog'], 'прежняя своя иконка осталась в списке');
  assert.deepEqual([b.state.settings.appIcon, b.state.settings.theme.iconImg, b.state.settings.theme.preset], ['custom', '/user-assets/icon-cat.ico.png', 'dark']);
  t.setPage('set-look'); t.setLookTab('icons'); t.draw();
  const tiles = () => all(main, (n) => hasCls(n, 'iconown'));
  assert.equal(tiles().length, 3);
  assert.ok(button(main, 'Добавить…'));
  fire(all(tiles()[2], (n) => hasCls(n, 'iconopt'))[0], 'click'); await tick();
  assert.equal(b.state.settings.theme.iconImg, '/user-assets/icon-dog.svg.png');
  t.draw();
  fire(all(tiles()[2], (n) => hasCls(n, 'iconx'))[0], 'click'); await tick();
  assert.deepEqual([b.state.settings.appIcon, b.state.settings.theme.iconImg, b.state.settings.ownIcons.length], ['classic', '', 2], 'удалена выбранная — вернулась «Классика»');
  assert.deepEqual(plain(calls.filter((c) => c[0] === 'removeAsset').at(-1)), ['removeAsset', 'icon', '/user-assets/icon-dog.svg.png']);
});

test('О программе: строка «Ядро» открывает «Соединение» на выборе ядра', async () => {
  const { t, main } = await boot();
  t.setPage('settings'); t.draw(); await tick();
  fire(all(main, (n) => hasCls(n, 'rowlink'))[0], 'click'); await tick(80);
  assert.match(main.textContent, /Соединение[\s\S]*Защита от утечек[\s\S]*Ядро/);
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

test('Zapret: что настроено и работает — по программам, карточка сворачивается; Roblox в «Сервисах» нет, он в списке программ', async () => {
  const { t, main, calls } = await boot();
  const z = t.S.zapret, ready = { web: { state: 'ready' } };
  Object.assign(z, { engine: 'own', enabled: true, bypassVpn: true, presets: { roblox: true }, custom: [{ id: 'a', name: 'ChatGPT', exe: 'ChatGPT.exe' }, { id: 'b', name: 'codex', exe: 'codex.exe' }],
    presetInfo: [{ id: 'youtube', name: 'YouTube', hint: '', exes: [], domains: 8, ips: 0 }, { id: 'roblox', name: 'Roblox', hint: 'Игра и сайт', exes: ['RobloxPlayerBeta.exe'], domains: 4, ips: 1, hidden: true }],
    ownState: { services: [{ service: 'youtube', name: 'YouTube', parts: { web: { state: 'free' } } }, { service: 'app-a', name: 'ChatGPT', exe: 'ChatGPT.exe', parts: ready }, { service: 'app-b', name: 'codex', exe: 'codex.exe', parts: ready }], made: [] } });
  t.mock('appGroups', () => ({ rev: 'z', list: [{ key: 'family:openai', name: 'OpenAI', kind: '', sure: true, count: 0, names: ['chatgpt.exe', 'codex.exe'], routes: [], notes: [], products: [{ key: 'a', name: 'ChatGPT', main: '', procs: [] }] },
    { key: 'dir:roblox', name: 'Roblox', kind: '', sure: true, count: 0, game: true, names: ['robloxplayerbeta.exe'], routes: [], notes: [], products: [{ key: 'dir:roblox', name: 'Roblox', main: '', procs: [] }] }] }));
  t.PD.loaded = false; t.PD.rev = '';
  t.setPage('zapret'); t.draw(); await tick(80);
  const card = () => all(main, (n) => hasCls(n, 'zap-status'))[0], rows = () => all(card(), (n) => hasCls(n, 'zap-own'));
  assert.match(card().textContent, /Что настроено и работает.*Всё работает: YouTube, OpenAI/s);
  assert.equal(rows().length, 2, 'два файла OpenAI — одна строка');
  assert.match(rows()[1].textContent, /OpenAI Соединения: настроено и работает/);
  fire(button(rows()[1], 'Подобрать'), 'click'); await tick(80);
  assert.deepEqual(plain(calls.filter((c) => c[0] === 'zapretOwnPick')), [['zapretOwnPick', 'app-a'], ['zapretOwnPick', 'app-b']]);
  fire(all(card(), (n) => hasCls(n, 'proc-caret'))[0], 'click'); await tick();
  assert.equal(rows().length, 0, 'свёрнута');
  assert.match(card().textContent, /Всё работает/, 'и всё равно видно, что работает');
  const services = all(main, (n) => hasCls(n, 'card') && n.textContent.startsWith('Сервисы'))[0];
  assert.doesNotMatch(services.textContent, /Roblox/);
  const row = all(main, (n) => hasCls(n, 'pitem') && n.textContent.includes('Roblox'))[0];
  assert.equal(checkbox(row).checked ?? checkbox(row).attrs.checked, true, 'ползунок показывает включённый сервис Roblox');
  z.ownState.services[2].parts = { web: { state: 'nothing' } };
  t.draw();
  assert.match(card().textContent, /Работают 1 из 2. Посмотрите: OpenAI/);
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
  fire(button(main, 'Профили и DNS'), 'click'); await tick();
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
  t.setPage('set-look'); t.setLookTab('own'); t.draw();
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
  fire(button(main, 'Профили и DNS'), 'click'); await tick();
  assert.match(main.textContent, /Мои профили[\s\S]*Профили провайдеров/, 'профили провайдеров — сразу под своими');
  assert.doesNotMatch(main.textContent, /Правила провайдеров/);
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
  assert.match(main.textContent, /Показать за минуту[\s\S]*Разберусь сам/, 'в конце предлагают показать программу');
  fire(button(main, 'Разберусь сам'), 'click'); await tick(150);
  assert.equal(b.state.settings.learn.tips, true, 'подсказки включены, пока их не выключили');
  assert.equal(b.state.settings.country, 'pl');
  assert.equal(b.state.settings.serviceSets.ads, 'block');
  assert.equal(b.state.settings.serviceSets['ai-all'], 'proxy');
});

test('мастер: «Пропустить» на оформлении возвращает прежний вид', async () => {
  const { b, t, main } = await boot(), was = plain(b.state.settings.theme);
  t.setPage('welcome'); t.draw(); fire(button(main, 'Начать'), 'click'); await tick(80); fire(button(main, 'Дальше'), 'click'); await tick(80);
  const perf = plain(b.state.settings.theme); // вид, подобранный под компьютер на прошлом шаге
  fire(all(main, (n) => hasCls(n, 'look-card') && n.textContent.includes('Старый монитор'))[0], 'click'); await tick(80);
  assert.equal(b.state.settings.theme.preset, 'terminal');
  fire(button(main, 'Пропустить'), 'click'); await tick(80);
  for (const [k, v] of Object.entries(perf)) assert.deepEqual(plain(b.state.settings.theme[k]), v, k);
  assert.equal(b.state.settings.theme.preset, was.preset);
  assert.equal(b.state.settings.theme.iconStyle ?? null, null, 'лишнего от образа не осталось');
  assert.match(main.textContent, /Где вы сейчас/);
});

test('обучение: всё, что подсвечивают уроки, есть на страницах; подсказка видна один раз', async () => {
  const { b, t, main, doc } = await boot(), side = doc.getElementById('side');
  for (const [id, x] of Object.entries(t.LESSONS)) {
    assert.ok(t.ICONS[x.ico] && x.title && x.sub && x.steps.length, id);
    for (const s of t.tourSteps(id)) {
      assert.ok(t.PAGES[s.page] && s.title && s.text, `${id}: ${s.title}`);
      t.setPage(s.page); t.draw(); await tick(s.page === 'apps' || s.page === 'zapret' ? 80 : 5);
      const want = s.at[0].split(' ').pop(), hit = (n) => (want.startsWith('[data-tour=') ? n.attrs['data-tour'] === want.slice(11, -1) : hasCls(n, want.slice(1)));
      if (want[0] !== '#') assert.ok(all(main, hit).length + all(side, hit).length, `${id}, «${s.title}»: на странице ${s.page} нет ${s.at[0]}`);
    }
  }
  for (const [p, id] of Object.entries(t.LEARN_PAGE)) { assert.ok(t.LESSONS[id], id); t.setPage(p); t.draw(); assert.equal(all(main, (n) => hasCls(n, 'learn-q')).length, 1, `«?» на странице ${p}`); }
  for (const p of Object.keys(t.LEARN_TIPS)) assert.ok(t.PAGES[p], p);
  t.setPage('learn'); t.draw();
  assert.equal(all(main, (n) => hasCls(n, 'learn-card')).length, Object.values(t.LESSONS).filter((x) => !x.win || t.S.platform === 'win32').length - 1); // урок про Zapret есть только в Windows
  // подсказка: только если включена, один раз на раздел
  const tip = () => all(main, (n) => hasCls(n, 'learn-tip')).length;
  t.go('routing'); assert.equal(tip(), 0, 'у тех, кто давно пользуется, подсказок нет');
  t.go('learn');
  const sw = checkbox(all(main, (n) => hasCls(n, 'row') && n.textContent.includes('Подсказки в разделах'))[0]); sw.checked = true; fire(sw, 'change'); await tick(80);
  t.go('routing'); assert.equal(tip(), 1); t.draw(); assert.equal(tip(), 1, 'перерисовка её не убирает');
  t.go('home'); t.go('routing'); await tick(60); assert.equal(tip(), 0);
  assert.ok(b.state.settings.learn.seen.includes('routing'));
});

test('обучение: карточка встаёт рядом с целью и не закрывает её', async () => {
  const { t } = await boot(), W = 1000, H = 720, w = 352, h = 240, free = (r, c) => c.x + w <= r.x || c.x >= r.x + r.w || c.y + h <= r.y || c.y >= r.y + r.h;
  for (const r of [{ x: 440, y: 60, w: 320, h: 320 }, { x: 10, y: 60, w: 190, h: 40 }, { x: 860, y: 10, w: 120, h: 40 }, { x: 300, y: 600, w: 300, h: 60 }, { x: 600, y: 100, w: 380, h: 560 }]) {
    const c = t.tourSpot(r, w, h, W, H);
    assert.ok(c && free(r, c) && c.x >= 0 && c.y >= 0 && c.x + w <= W && c.y + h <= H, JSON.stringify([r, c]));
  }
  assert.equal(t.tourSpot({ x: 10, y: 10, w: 980, h: 700 }, w, h, W, H), null, 'места рядом нет — цель подсвечивается не целиком');
});

test('«Что нового»: карточки и вкладки рисуются, после закрытия само больше не открывается', async () => {
  const { b, t, doc } = await boot(), sheet = () => all(doc.body, (n) => hasCls(n, 'news'))[0];
  for (const [ico] of [...t.WHATS_NEW.main, ...t.WHATS_NEW.tabs.flatMap(([, items]) => items)]) assert.ok(t.ICONS[ico], `значок ${ico}`);
  t.S.settings.onboarded = true; t.S.settings.seenNew = '2.0.0'; t.showWhatsNew();
  assert.equal(all(sheet(), (n) => hasCls(n, 'news-card')).length, 3);
  for (const [name] of t.WHATS_NEW.tabs) { fire(button(sheet(), name), 'click'); assert.ok(all(sheet(), (n) => hasCls(n, 'sheet-item')).length > 2, name); }
  fire(button(sheet(), 'Отлично'), 'click', { currentTarget: button(sheet(), 'Отлично') }); await tick(500);
  assert.equal(b.state.settings.seenNew, t.WHATS_NEW.id);
  doc.body.children = []; t.showWhatsNew(); assert.equal(sheet(), undefined);
});

test('обновление: описание выпуска — пункты без чужой разметки, экран показывает ход', async () => {
  const { t, main, doc } = await boot();
  t.S.platform = 'win32';
  t.S.update = { current: '2.1.0', latest: '2.2.0', available: true, assetName: 'uniconnect-windows-setup.exe', size: 9e7, url: 'https://github.com/x', date: '2027-01-02T00:00:00Z', notes: '## Новое\n\n- **Быстрее** в `2` раза\n- [ссылка](https://x) <img src=x onerror=alert(1)>\n\n| a | b |\n|---|---|\n\nАбзац' };
  t.setPage('settings'); t.draw();
  const box = all(main, (n) => hasCls(n, 'upd-notes'))[0];
  assert.deepEqual(box.children.map((x) => [x.className, x.textContent.trim()]), [['upd-h', 'Новое'], ['upd-li', 'Быстрее в 2 раза'], ['upd-li', 'ссылка'], ['upd-p', 'Абзац']]);
  assert.ok(button(main, 'Обновить'));
  t.S.update = { ...t.S.update, busy: true, progress: .4 }; t.updShow();
  const screen = all(doc.body, (n) => hasCls(n, 'upd-screen'))[0];
  assert.match(screen.textContent, /Обновляюсь до 2\.2\.0[\s\S]*40%/);
  t.S.update = { ...t.S.update, busy: false, ready: true }; t.updPaint();
  assert.equal(all(screen, (n) => hasCls(n, 'done')).length, 1);
});
