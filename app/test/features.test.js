// Новое: WARP-кнопка и связка Xray+sing-box, автоподключение, Zapret в бэкенде, данные панели.
import test from 'node:test';
import assert from 'node:assert/strict';
import { mkdtemp, readFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { Backend, normalizeAuto, normalizeWarp } from '../src/backend.js';
import { hybridPlan, enginesFor } from '../src/cores.js';
import { parseServerLink } from '../src/links.js';
import { warpServerFrom, generateWgKeys } from '../src/warp.js';
import { generateSingboxConfig } from '../src/singbox.js';
import { defaultProfile } from '../src/profile.js';

const XH = 'vless://00000000-0000-4000-8000-000000000009@x.example.com:443?security=reality&pbk=K&sid=ab&sni=x.com&type=xhttp#XH-Bridge';
const TCP = 'vless://00000000-0000-4000-8000-000000000001@t.example.com:443?security=reality&pbk=K&sid=ab&sni=x.com&type=tcp#TCP-1';
const TCP2 = 'trojan://pw@b.example.com:443?security=tls&sni=b.example.com#Trojan-2';
const HY = 'hysteria2://pw@c.example.com:443?sni=c.example.com#Hy2';
const mkWarp = () => warpServerFrom({ id: 'd', token: 't', config: { client_id: 'AQID', peers: [{ public_key: 'PUB=' }], interface: { addresses: { v4: '172.16.0.2', v6: '2606:4700::1' } } } }, generateWgKeys(), '162.159.192.1:2408');

async function fresh(links = [XH, TCP, TCP2, HY]) {
  const dir = await mkdtemp(path.join(os.tmpdir(), 'vpn-feat-'));
  const b = new Backend({ dataDir: dir, emit: () => {} });
  await b.init();
  if (links.length) await b.addLinks(links.join('\n'));
  return { b, dir };
}
const idOf = (b, name) => b.state.servers.find((s) => s.name === name).id;

test('нормализация автоподключения и WARP', () => {
  assert.deepEqual(normalizeAuto({ mode: 'weird', ids: ['a', 'a', 5], failover: false }), { mode: 'selected', ids: ['a'], failover: false });
  assert.deepEqual(normalizeAuto(undefined), { mode: 'selected', ids: [], failover: false });
  assert.deepEqual(normalizeWarp({ on: 1, mode: 'solo' }), { on: true, mode: 'solo' });
  assert.deepEqual(normalizeWarp({ mode: 'x' }), { on: false, mode: 'chain' });
});

test('WARP за мостом на XHTTP: связка Xray + sing-box; за обычным мостом — только sing-box', async () => {
  const { b } = await fresh();
  const warp = mkWarp();
  const xh = b.state.servers.find((s) => s.name === 'XH-Bridge');
  const tcp = b.state.servers.find((s) => s.name === 'TCP-1');
  const byId = (list) => new Map(list.map((x) => [x.id, x]));
  const viaXh = { ...warp, via: xh.id };
  const plan = hybridPlan(viaXh, byId([viaXh, xh]));
  assert.equal(plan.exit.id, warp.id); assert.equal(plan.bridge.id, xh.id);
  assert.deepEqual(enginesFor(viaXh, byId([viaXh, xh])), [], 'ни одно ядро в одиночку не справится');
  const viaTcp = { ...warp, via: tcp.id };
  assert.equal(hybridPlan(viaTcp, byId([viaTcp, tcp])), null);
  assert.deepEqual(enginesFor(viaTcp, byId([viaTcp, tcp])), ['singbox']);
  assert.equal(hybridPlan(warp, byId([warp])), null, 'без моста связка не нужна');
  // публичное состояние помечает такой сервер как поддерживаемый «связкой»
  b.state.servers.push(warp);
  b.state.servers.find((s) => s.id === warp.id).via = xh.id;
  const pub = b.publicState().servers.find((s) => s.id === warp.id);
  assert.equal(pub.supported, true); assert.equal(pub.hybrid, true);
});

test('связка: sing-box получает SOCKS-«мост» на локальный Xray, WireGuard идёт через него, адрес моста исключён из TUN', async () => {
  const { b } = await fresh();
  const warp = mkWarp();
  const xh = b.state.servers.find((s) => s.name === 'XH-Bridge');
  b.state.servers.push({ ...warp, via: xh.id });
  b.state.selectedServerId = warp.id;
  const written = {};
  b.core.test = async () => {};
  b.core.start = async () => {};
  b.core.ensureRuleSets = async (rs) => new Set(rs.map((r) => r.tag));
  b.startAuxBridge = async (bridge) => { written.bridge = bridge.name; return { port: 23456, ips: ['5.6.7.8', '2001:db8::1'] }; };
  const server = b.state.servers.find((s) => s.id === warp.id);
  const hybrid = hybridPlan(server, new Map(b.state.servers.map((x) => [x.id, x])));
  const res = await b._startCore({ kind: 'singbox', tun: true, hybrid }, server, { singboxVersion: '1.12.0' }, b.state.servers);
  assert.equal(written.bridge, 'XH-Bridge');
  const cfg = JSON.parse(await readFile(path.join(b.core.dir, 'config-singbox.json'), 'utf8'));
  const hop = cfg.outbounds.find((o) => o.type === 'socks');
  assert.equal(hop.server, '127.0.0.1'); assert.equal(hop.server_port, 23456); assert.equal(hop.version, '5');
  const wg = cfg.endpoints.find((e) => e.type === 'wireguard');
  assert.equal(wg.detour, hop.tag, 'WireGuard отправляет пакеты через SOCKS-мост');
  const tun = cfg.inbounds.find((i) => i.type === 'tun');
  assert.ok(tun.route_exclude_address.includes('5.6.7.8/32') && tun.route_exclude_address.includes('2001:db8::1/128'));
  assert.equal(cfg.experimental.clash_api.external_controller, `127.0.0.1:${res.meta.apiPort}`);
  assert.ok(cfg.inbounds.some((i) => i.tag === 'in-probe'));
  assert.equal(res.secret.length, 24);
});

test('effective(): WARP выключен / поверх выбранного / только WARP / не настроен', async () => {
  const { b } = await fresh();
  const tcp = b.state.servers.find((s) => s.name === 'TCP-1');
  b.state.selectedServerId = tcp.id;
  assert.equal(b.effective().server.id, tcp.id);
  b.state.settings.warp = { on: true, mode: 'chain' };
  assert.throws(() => b.effective(), /WARP включён, но не настроен/);
  const warp = mkWarp();
  b.state.servers.push(warp);
  const chain = b.effective();
  assert.equal(chain.server.id, warp.id); assert.equal(chain.server.via, tcp.id); assert.match(chain.note, /через сервер «TCP-1»/);
  assert.equal(b.state.servers.find((s) => s.id === warp.id).via, undefined, 'сохранённые серверы не изменяются');
  b.state.settings.warp.mode = 'solo';
  const solo = b.effective();
  assert.equal(solo.server.id, warp.id); assert.equal(solo.server.via, undefined);
  b.state.selectedServerId = warp.id;
  b.state.settings.warp.mode = 'chain';
  assert.equal(b.effective().server.id, warp.id, 'если выбран сам WARP — ничего не оборачиваем');
});

test('setWarp: сам регистрирует WARP при первом включении и сохраняет режим', async () => {
  const { b } = await fresh();
  let calls = 0;
  b.registerWarp = async (ep) => { calls++; assert.match(ep, /:\d+$/); b.state.servers.push(mkWarp()); };
  const r = await b.setWarp(true);
  assert.deepEqual(r, { on: true, mode: 'chain' }); assert.equal(calls, 1);
  assert.equal(b.publicState().warp.configured, true); assert.equal(b.publicState().warp.on, true);
  await b.setWarp(undefined, 'solo');
  assert.equal(b.state.settings.warp.mode, 'solo'); assert.equal(calls, 1, 'повторно не регистрируем');
  await b.setWarp(false);
  assert.equal(b.state.settings.warp.on, false);
  const { b: b2 } = await fresh([TCP]);
  b2.registerWarp = async () => { throw new Error('Cloudflare недоступен'); };
  await assert.rejects(() => b2.setWarp(true), /Cloudflare недоступен/);
  assert.equal(b2.state.settings.warp.on, false, 'при ошибке переключатель не включается');
});

test('автоподключение: кандидаты по режимам, список серверов, WARP по умолчанию не берётся', async () => {
  const { b } = await fresh();
  b.state.servers.push(mkWarp());
  const ids = (n) => n.map((x) => idOf(b, x));
  const ping = { 'TCP-1': 80, 'Trojan-2': 20, 'XH-Bridge': null, Hy2: 120 }; // UDP-серверы теперь тоже измеряются (через временное ядро)
  b.pingOne = async (s) => ping[s.name] ?? null;
  b.state.settings.auto = normalizeAuto({ mode: 'fastest' });
  let list = await b.autoCandidates();
  assert.deepEqual(list.slice(0, 2), ids(['Trojan-2', 'TCP-1']), 'быстрые первыми');
  assert.equal(list.at(-1), idOf(b, 'XH-Bridge'), 'не ответившие — в конце');
  assert.ok(list.includes(idOf(b, 'Hy2')) && !list.some((id) => b.state.servers.find((s) => s.id === id).warp), 'UDP-серверы участвуют, WARP — нет');
  b.state.settings.auto = normalizeAuto({ mode: 'order', ids: ids(['TCP-1', 'Hy2', 'Trojan-2']) });
  assert.deepEqual(await b.autoCandidates(), ids(['TCP-1', 'Hy2', 'Trojan-2']), 'по порядку списка, лишние серверы не берутся');
  b.state.settings.auto = normalizeAuto({ mode: 'selected' });
  b.state.selectedServerId = idOf(b, 'TCP-1');
  assert.equal((await b.autoCandidates())[0], idOf(b, 'TCP-1'), 'выбранный — первым');
  b.state.selectedServerId = idOf(b, 'XH-Bridge');
  assert.notEqual((await b.autoCandidates())[0], idOf(b, 'XH-Bridge'), 'выбранный, но мёртвый — не первым');
  b.autoBad.set(idOf(b, 'Trojan-2'), Date.now());
  b.state.settings.auto = normalizeAuto({ mode: 'fastest' });
  list = await b.autoCandidates();
  assert.equal(list.at(-1), idOf(b, 'Trojan-2'), 'недавно упавший — в последнюю очередь');
  assert.deepEqual(await b.autoCandidates({ exclude: [idOf(b, 'TCP-1')] }), list.filter((x) => x !== idOf(b, 'TCP-1')));
});

test('автоподключение: при сбое переходит к следующему серверу, без failover пробует один', async () => {
  const { b } = await fresh();
  b.pingOne = async (s) => ({ 'TCP-1': 10, 'Trojan-2': 30, 'XH-Bridge': 50, Hy2: null }[s.name] ?? null);
  b.state.settings.auto = normalizeAuto({ mode: 'fastest', failover: true });
  const tried = [];
  b.connect = async () => { const n = b.state.servers.find((s) => s.id === b.state.selectedServerId).name; tried.push(n); if (n !== 'XH-Bridge') throw new Error(`${n} недоступен`); };
  const id = await b.autoConnect();
  assert.deepEqual(tried, ['TCP-1', 'Trojan-2', 'XH-Bridge']);
  assert.equal(id, idOf(b, 'XH-Bridge')); assert.equal(b.state.selectedServerId, id);
  assert.ok(b.autoBad.has(idOf(b, 'TCP-1')) && !b.autoBad.has(id));
  b.autoBad.clear(); tried.length = 0;
  b.state.settings.auto = normalizeAuto({ mode: 'fastest', failover: false });
  await assert.rejects(() => b.autoConnect(), /TCP-1 недоступен/);
  assert.deepEqual(tried, ['TCP-1']);
  b.state.settings.auto = normalizeAuto({ mode: 'order', ids: ['нет-такого'] });
  await assert.rejects(() => b.autoConnect(), /нет подходящих серверов/);
});

test('автозапуск и автоподключение: настройки сохраняются, автозапуск из исходников честно отказывает', async () => {
  const { b, dir } = await fresh();
  await b.setSettings({ autoConnect: true, auto: { mode: 'order', ids: [idOf(b, 'TCP-1')], failover: false } });
  const st = b.publicState().settings;
  assert.equal(st.autoConnect, true); assert.deepEqual(st.auto, { mode: 'order', ids: [idOf(b, 'TCP-1')], failover: false });
  if (process.platform !== 'win32') {
    await assert.rejects(() => b.setSettings({ autostart: true }), /установленной программе/, 'из исходников автозапуск не включается');
    assert.equal(b.state.settings.autostart, false);
  }
  const b2 = new Backend({ dataDir: dir, emit: () => {} });
  await b2.init();
  assert.deepEqual(b2.state.settings.auto.ids, [idOf(b, 'TCP-1')], 'после перезапуска список серверов на месте');
});

test('Zapret в бэкенде: настройки нормализуются, публичное состояние без выученных адресов, ошибка запуска возвращает выключатель', async () => {
  const { b } = await fresh([]);
  await b.setZapret({ presets: { telegram: true }, custom: [{ exe: 'C:\\Games\\Foo\\foo.exe', domains: ['foo.example.com'] }], domains: 'a.example.com', game: 'tcp', learned: { evil: { '1.1.1.1': 1 } } });
  const z = b.state.zapret;
  assert.deepEqual(z.presets, { discord: true, telegram: true });
  assert.equal(z.custom[0].exe, 'foo.exe'); assert.equal(z.game, 'tcp'); assert.deepEqual(z.domains, ['a.example.com']);
  assert.deepEqual(z.learned, {}, 'выученные адреса нельзя подменить снаружи');
  z.learned = { discord: { '162.159.130.234': 1, '162.159.130.235': 2 } };
  const pub = b.publicState().zapret;
  assert.deepEqual(pub.learned, { discord: 2 });
  assert.ok(pub.runtime && Array.isArray(pub.runtime.tail) && Array.isArray(pub.presetInfo) && pub.presetInfo.length >= 5 && pub.presets.discord === true && pub.bundle);
  assert.ok(!JSON.stringify(pub).includes('162.159.130'));
  if (process.platform !== 'win32') {
    await assert.rejects(() => b.zapretToggle(true), /только в Windows/);
    assert.equal(b.state.zapret.enabled, false, 'после неудачного запуска выключатель возвращается');
    assert.match(b.publicState().zapret.runtime.error, /только в Windows/);
  }
  await assert.rejects(() => b.zapretAutoPick(), /только в Windows|администратор|Сборка/);
});

test('Zapret: приложения идут мимо VPN, но не перекрывают выбор пользователя', async () => {
  const { b } = await fresh([]);
  b.zd = { exes: ['Discord.exe', 'foo.exe'], domains: ['discord.com'], ips: [] };
  const out = b.withZapretApps([{ exe: 'discord.exe', mode: 'vpn' }, { exe: 'chrome.exe', mode: 'proxy' }]);
  assert.deepEqual(out.map((a) => [a.exe, a.mode]), [['discord.exe', 'vpn'], ['chrome.exe', 'proxy'], ['foo.exe', 'direct']]);
});

test('данные панели: правила, серверы по названиям', async () => {
  const { b } = await fresh();
  await b.setApps([{ exe: 'game.exe', mode: 'vpn', server: idOf(b, 'TCP-1') }, { exe: 'x.exe', mode: 'direct' }]);
  await b.updateProfile({ rules: { direct: { domains: ['full:a.ru'], ips: [] } }, serverBindings: [{ match: ['domain:b.com'], server: idOf(b, 'Trojan-2') }] });
  let r = b.panelRules();
  assert.equal(r.final, 'proxy', 'в профиле по умолчанию всё остальное идёт через VPN');
  await b.updateProfile({ globalProxy: false });
  r = b.panelRules();
  assert.equal(r.final, 'direct');
  assert.equal(r.groups.direct.domainsTotal, 1);
  assert.deepEqual(r.apps.map((a) => [a.exe, a.mode, a.server]), [['game.exe', 'vpn', 'TCP-1'], ['x.exe', 'direct', null]]);
  assert.deepEqual(r.bindings[0], { match: ['domain:b.com'], server: 'Trojan-2' });
  assert.equal(b.panelConnections().kind, null, 'без подключения соединений нет');
  b.stats.stop();
});

test('sing-box: SOCKS-узел как звено цепочки не ломает обычные конфиги', () => {
  const warp = mkWarp();
  const hop = { id: 'hybrid-hop', name: 'hop', protocol: 'socks', address: '127.0.0.1', port: 1080 };
  const r = generateSingboxConfig({ profile: defaultProfile(), servers: [{ ...warp, via: 'hybrid-hop' }, hop], selectedServerId: warp.id, settings: { tun: { enabled: false } } });
  assert.equal(r.config.outbounds.find((o) => o.type === 'socks').server_port, 1080);
  assert.equal(r.config.endpoints[0].detour, r.config.outbounds.find((o) => o.type === 'socks').tag);
});

test('полный сброс: серверы, подписки и настройки удалены, журнал и пароль API на месте', async () => {
  const { b, dir } = await fresh();
  const { writeFile, readdir, mkdir } = await import('node:fs/promises');
  await writeFile(path.join(dir, 'server.log'), 'log');
  await mkdir(path.join(dir, 'browser-chrome'), { recursive: true });
  await b.setSettings({ autoConnect: true, theme: { preset: 'light' } });
  b.state.settings.warp = { on: true, mode: 'solo' };
  const secret = b.state.apiSecret;
  assert.ok(b.state.servers.length > 0);
  assert.equal(await b.resetAll(), true);
  assert.equal(b.state.servers.length, 0);
  assert.equal(b.state.subscriptions.length, 0);
  assert.equal(b.state.settings.autoConnect, false);
  assert.equal(b.state.settings.theme.preset, 'dark');
  assert.deepEqual(b.state.settings.warp, { on: false, mode: 'chain' });
  assert.equal(b.state.apiSecret, secret, 'окно и веб-панель не теряют доступ');
  assert.deepEqual((await readdir(dir)).sort(), ['server.log', 'state.json']);
  const b2 = new Backend({ dataDir: dir, emit: () => {} }); await b2.init();
  assert.equal(b2.state.servers.length, 0, 'после перезапуска тоже пусто');
});

test('диагностика: проверка WARP только когда WARP включён', async () => {
  const { b } = await fresh([TCP]);
  assert.ok(!(await b.diagnose()).some((r) => r.id === 'warp'));
});

test('TUN: адаптер от прошлого запуска ещё «занят» — повтор с другим именем, TUN не отключается', async () => {
  const { b } = await fresh([TCP]);
  clearInterval(b.healthTimer);
  b.state.selectedServerId = idOf(b, 'TCP-1');
  b.state.settings.tun = true; b.state.settings.systemProxy = false;
  b.core.status = async () => ({ xray: true, singbox: true, wintun: true, geo: true });
  b.awg.find = async () => null;
  b.canTun = async () => true;
  const tries = [];
  b._startCore = async (step) => {
    tries.push([step.tun, b.tunSlot]);
    if (step.tun && b.tunSlot === 0) throw new Error('Xray сразу завершился (код 1).\nFATAL configure tun interface: (create adapter: Cannot create a file when that file already exists. | open existing adapter: Element not found.)');
    return { kind: step.kind, tun: step.tun, warnings: [], meta: {}, secret: 's' };
  };
  b.startWatchdog = () => {};
  await b._connect();
  assert.deepEqual(tries, [[true, 0], [true, 1]], 'вторая попытка — тоже TUN, но с адаптером tun_uniconnect2');
  assert.equal(b.status.tun, true);
  assert.equal(b.tunBroken, false, 'TUN не отключён до перезапуска программы');
  await b.queue(() => b._disconnect());
});

test('TUN держит sing-box, а сервер на Xray работает за ним мостом; при отказе — TUN в самом Xray', async () => {
  const { b } = await fresh([XH]);
  clearInterval(b.healthTimer);
  b.state.selectedServerId = idOf(b, 'XH-Bridge');
  b.state.settings.tun = true; b.state.settings.systemProxy = true;
  b.core.status = async () => ({ xray: true, singbox: true, wintun: true, geo: true });
  b.awg.find = async () => null;
  b.canTun = async () => true;
  b.startWatchdog = () => {};
  const steps = [];
  b._startCore = async (step) => { steps.push({ kind: step.kind, tun: step.tun, front: !!step.front }); return { kind: step.kind, tun: step.tun, warnings: [], meta: {}, secret: 's', front: step.front }; };
  await b._connect();
  assert.deepEqual(steps, [{ kind: 'singbox', tun: true, front: true }]);
  await b.queue(() => b._disconnect());
  steps.length = 0;
  b._startCore = async (step) => { steps.push({ kind: step.kind, tun: step.tun, front: !!step.front }); if (step.front) throw new Error('sing-box: что-то сломалось'); return { kind: step.kind, tun: step.tun, warnings: [], meta: {}, secret: 's' }; };
  await b._connect();
  assert.deepEqual(steps, [{ kind: 'singbox', tun: true, front: true }, { kind: 'xray', tun: true, front: false }], 'запасной вариант — TUN в Xray');
  await b.queue(() => b._disconnect());
  steps.length = 0;
  b.state.settings.tunEngine = 'xray';
  b._startCore = async (step) => { steps.push({ kind: step.kind, tun: step.tun, front: !!step.front }); return { kind: step.kind, tun: step.tun, warnings: [], meta: {}, secret: 's' }; };
  await b._connect();
  assert.deepEqual(steps, [{ kind: 'xray', tun: true, front: false }], 'по выбору пользователя TUN держит Xray');
  await b.queue(() => b._disconnect());
});

test('одну подписку дважды не добавить: старые повторы убираются при запуске', async () => {
  const { subKey, Backend } = await import('../src/backend.js');
  assert.equal(subKey('https://Sub.Example.com/abc/?b=2&a=1#x'), subKey('https://sub.example.com/abc?a=1&b=2'));
  assert.notEqual(subKey('https://sub.example.com/abc'), subKey('https://sub.example.com/abd'));
  const b = Object.create(Backend.prototype);
  b.log = () => {};
  b.state = { subscriptions: [{ id: 's1', url: 'https://x.io/sub' }, { id: 's2', url: 'https://x.io/sub/' }],
    servers: [{ id: 'a', subId: 's1', protocol: 'vless', address: 'h', port: 1, name: 'n' }, { id: 'b', subId: 's2', protocol: 'vless', address: 'h', port: 1, name: 'n' }], selectedServerId: 'b' };
  assert.equal(b.dropDuplicateSubs(), 1);
  assert.deepEqual(b.state.subscriptions.map((x) => x.id), ['s1']);
  assert.deepEqual(b.state.servers.map((x) => x.id), ['a']);
  assert.equal(b.state.selectedServerId, 'a');
});
