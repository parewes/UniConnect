import test from 'node:test';
import assert from 'node:assert/strict';
import path from 'node:path';
import os from 'node:os';
import { promises as fs } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { EventEmitter } from 'node:events';
import {
  parseStrategyBat, tokenize, expandArgs, buildPlan, listStrategies, normalizeDomain, normalizeIp, validRange, normalizeZapret,
  activeApps, writeLists, loadBundleLists, ZapretManager, findBundleRoot, DEFAULT_ZAPRET, DUMMY_DOMAIN, DUMMY_IP, gameRanges, loadTargets,
} from '../src/zapret.js';

const here = path.dirname(fileURLToPath(import.meta.url));
const BUNDLE = path.resolve(here, 'fixtures', 'zapret'); // копия сборки 1.10.4: .bat и списки, двоичные файлы пустые
const tmp = () => fs.mkdtemp(path.join(os.tmpdir(), 'uni-zap-'));

test('tokenize: кавычки внутри аргумента и пробелы', () => {
  assert.deepEqual(tokenize('--a=1 --hostlist="C:\\my dir\\x.txt" --b'), ['--a=1', '--hostlist=C:\\my dir\\x.txt', '--b']);
  assert.deepEqual(tokenize('  --x=""  '), ['--x=']);
});

test('разбор всех general*.bat из сборки', async () => {
  const list = await listStrategies(BUNDLE);
  assert.ok(list.length >= 20, `найдено стратегий: ${list.length}`);
  assert.equal(list[0].id, 'general');
  const listsDir = path.join(os.tmpdir(), 'lists-x');
  for (const s of list) {
    const plan = await buildPlan({ bundleDir: BUNDLE, listsDir, cfg: DEFAULT_ZAPRET, strategyId: s.id });
    assert.ok(plan.args.length > 20, s.id);
    assert.ok(plan.args[0].startsWith('--wf-tcp='), `${s.id}: первый аргумент ${plan.args[0]}`);
    assert.ok(plan.args.filter((a) => a === '--new').length >= 5, `${s.id}: профили`);
    assert.ok(!plan.args.some((a) => /%[A-Za-z]/.test(a)), `${s.id}: остались переменные`);
    assert.ok(!plan.args.some((a) => a.includes('^')), `${s.id}: остались ^`);
    for (const a of plan.args.filter((x) => x.startsWith('--hostlist=') || x.startsWith('--ipset'))) {
      const file = a.split('=')[1];
      assert.equal(path.dirname(file), listsDir, `${s.id}: ${a}`);
    }
    assert.ok(plan.args.filter((x) => x.startsWith('--dpi-desync-fake-') && x.includes('=') && x.endsWith('.bin')).every((x) => x.includes(path.join(BUNDLE, 'bin'))));
  }
});

test('^! превращается в ! и игровой фильтр подставляется', async () => {
  const plan = await buildPlan({ bundleDir: BUNDLE, listsDir: '/l', cfg: { ...DEFAULT_ZAPRET, game: 'all', tcpRange: '2000-3000', udpRange: '1024-65535' }, strategyId: 'general (FAKE TLS AUTO)' });
  assert.ok(plan.args.includes('--dpi-desync-fake-tls=!'));
  assert.ok(plan.args[0].endsWith(',2000-3000'));
  assert.ok(plan.args[1].endsWith(',1024-65535'));
  assert.ok(plan.args.includes('--filter-tcp=2000-3000'));
  const off = await buildPlan({ bundleDir: BUNDLE, listsDir: '/l', cfg: DEFAULT_ZAPRET, strategyId: 'general' });
  assert.ok(off.args[0].endsWith(',12') && off.args.includes('--filter-udp=12'));
});

test('неизвестная стратегия и неизвестная переменная отклоняются', async () => {
  await assert.rejects(() => buildPlan({ bundleDir: BUNDLE, listsDir: '/l', cfg: DEFAULT_ZAPRET, strategyId: '../../etc/passwd' }), /не найдена/);
  assert.throws(() => expandArgs(['--x=%NOPE%'], {}), /NOPE/);
  assert.throws(() => parseStrategyBat('echo hi'), /winws/);
});

test('нормализация доменов, адресов и портов', () => {
  assert.equal(normalizeDomain('https://Discord.com/app?x=1'), 'discord.com');
  assert.equal(normalizeDomain('*.youtube.com'), 'youtube.com');
  assert.equal(normalizeDomain('^dns.google'), '^dns.google');
  assert.equal(normalizeDomain('localhost'), '');
  assert.equal(normalizeDomain('bad domain'), '');
  assert.equal(normalizeIp('149.154.160.0/20'), '149.154.160.0/20');
  assert.equal(normalizeIp('1.2.3.4/40'), '');
  assert.equal(normalizeIp('2001:b28:f23d::/48'), '2001:b28:f23d::/48');
  assert.equal(normalizeIp('hello'), '');
  assert.equal(validRange('1024-65535'), '1024-65535');
  assert.equal(validRange('80, 443 ,5000-6000'), '80,443,5000-6000');
  assert.equal(validRange('70000'), null);
  assert.equal(validRange('900-100'), null);
  assert.equal(validRange('0'), null);
  assert.deepEqual(gameRanges({ game: 'udp', udpRange: '50000-50100' }), { tcp: '12', udp: '50000-50100', any: '50000-50100' });
});

test('normalizeZapret: мусор не ломает настройки', () => {
  const z = normalizeZapret({ scope: 'weird', game: 'x', tcpRange: 'abc', presets: { discord: 1, nope: true }, custom: [{ exe: 'C:\\Games\\Foo\\foo.exe', domains: 'a.example.com, b.example.com' }, { exe: '' }, { path: 'D:\\x\\Bar.exe', id: 'a b' }], domains: 'x.com\ny.org', ips: ['1.1.1.1', 'zzz'], learned: { discord: { '1.2.3.4': 5, 'bad': 1 } } });
  assert.equal(z.scope, 'apps'); assert.equal(z.game, 'off'); assert.equal(z.tcpRange, '1024-65535');
  assert.deepEqual(z.presets, { discord: true });
  assert.equal(z.custom.length, 2);
  assert.equal(z.custom[0].exe, 'foo.exe'); assert.deepEqual(z.custom[0].domains, ['a.example.com', 'b.example.com']);
  assert.equal(z.custom[1].exe, 'Bar.exe');
  assert.deepEqual(z.domains, ['x.com', 'y.org']); assert.deepEqual(z.ips, ['1.1.1.1']);
  assert.deepEqual(Object.keys(z.learned.discord), ['1.2.3.4']);
  assert.deepEqual(normalizeZapret(normalizeZapret(z)), z, 'идемпотентность');
});

test('списки: режим «только выбранные приложения»', async () => {
  const out = await tmp();
  const bl = await loadBundleLists(BUNDLE);
  assert.ok(bl.general.length > 40 && bl.google.length > 10);
  const cfg = normalizeZapret({ scope: 'apps', presets: { discord: true, youtube: false, telegram: true }, domains: ['mysite.example.com'], custom: [{ id: 'g1', exe: 'game.exe', domains: ['game.example.net'] }], learned: { g1: { '8.8.4.4': Date.now() } } });
  const apps = activeApps(cfg, bl);
  const res = await writeLists({ outDir: out, cfg, apps, bl });
  const read = async (f) => (await fs.readFile(path.join(out, f), 'utf8')).split('\n').filter((l) => l && !l.startsWith('#'));
  const general = await read('list-general.txt');
  assert.ok(general.includes('discord.com') && general.includes('telegram.org') && general.includes('game.example.net'));
  assert.ok(!general.includes('cloudflare-ech.com'), 'чужие записи из списка сборки не должны попадать');
  assert.ok(!general.includes('youtube.com'));
  assert.deepEqual(await read('list-google.txt'), [DUMMY_DOMAIN], 'список никогда не пустой');
  assert.deepEqual(await read('list-general-user.txt'), ['mysite.example.com']);
  const ips = await read('ipset-all.txt');
  assert.ok(ips.includes('149.154.160.0/20') && ips.includes('8.8.4.4'));
  assert.ok(!ips.includes(DUMMY_IP));
  assert.ok((await read('ipset-exclude.txt')).includes('10.0.0.0/8'));
  assert.ok(res.ips >= 9);
  const bare = normalizeZapret({ presets: {} });
  await writeLists({ outDir: out, cfg: bare, apps: activeApps(bare, bl), bl });
  assert.deepEqual(await read('ipset-all.txt'), [DUMMY_IP]);
  assert.deepEqual(await read('list-general.txt'), [DUMMY_DOMAIN]);
});

test('списки: стандартные списки сборки и режимы ipset', async () => {
  const out = await tmp();
  const bl = await loadBundleLists(BUNDLE);
  const mk = (extra) => normalizeZapret({ scope: 'all', presets: { youtube: true }, ...extra });
  const read = async (f) => (await fs.readFile(path.join(out, f), 'utf8')).split('\n').filter((l) => l && !l.startsWith('#'));
  let cfg = mk({ ipset: 'none' });
  await writeLists({ outDir: out, cfg, apps: activeApps(cfg, bl), bl });
  assert.ok((await read('list-general.txt')).includes('^dns.google'));
  assert.ok((await read('list-general.txt')).includes('youtube.com'), 'домены YouTube добавлены и в general (QUIC)');
  assert.ok((await read('list-google.txt')).includes('googlevideo.com'));
  assert.deepEqual(await read('ipset-all.txt'), [DUMMY_IP]);
  cfg = mk({ ipset: 'any' });
  await writeLists({ outDir: out, cfg, apps: activeApps(cfg, bl), bl });
  assert.equal((await fs.readFile(path.join(out, 'ipset-all.txt'), 'utf8')).trim(), '', 'any = пустой файл');
  cfg = mk({ ipset: 'loaded' });
  await writeLists({ outDir: out, cfg, apps: activeApps(cfg, bl), bl });
  assert.ok((await read('ipset-all.txt')).length > 1000, 'loaded подхватывает ipset-all.txt.backup');
  // исключения не должны перекрывать то, что пользователь явно включил
  cfg = mk({ ipset: 'none', domains: ['twitch.tv'] });
  await writeLists({ outDir: out, cfg, apps: activeApps(cfg, bl), bl });
  assert.ok(!(await read('list-exclude.txt')).includes('twitch.tv'));
});

test('findBundleRoot: вложенная папка и отсутствие', async () => {
  const d = await tmp();
  assert.equal(await findBundleRoot(d), null);
  await fs.mkdir(path.join(d, 'inner', 'bin'), { recursive: true });
  await fs.writeFile(path.join(d, 'inner', 'bin', 'winws.exe'), '');
  assert.equal(await findBundleRoot(d), path.join(d, 'inner'));
  assert.equal(await findBundleRoot(BUNDLE), BUNDLE);
  assert.equal(await findBundleRoot(''), null);
  const t = await loadTargets(BUNDLE);
  assert.ok(t.length >= 8 && t.every((x) => x.url.startsWith('https://')));
});

/* ---------- менеджер с поддельным winws ---------- */
function fakeChild({ exitAfter = null, code = 1 } = {}) {
  const c = new EventEmitter();
  c.pid = 4242; c.stdout = new EventEmitter(); c.stderr = new EventEmitter();
  c.kill = () => { c.emit('exit', 0); };
  if (exitAfter != null) setTimeout(() => c.emit('exit', code), exitAfter);
  return c;
}

async function mkManager(over = {}) {
  const data = await tmp();
  const cfg = normalizeZapret({ enabled: true, strategy: 'general (ALT)', presets: { discord: true }, ...(over.cfg ?? {}) });
  const calls = { spawn: [], run: [], logs: [] };
  const m = new ZapretManager({
    dataDir: data, rootDir: path.resolve(BUNDLE, '..'), getCfg: () => cfg, saveCfg: async () => {}, log: (t) => calls.logs.push(t), platform: 'win32',
    spawnFn: (exe, args, opts) => { calls.spawn.push({ exe, args, opts }); over.onSpawn?.(args); return (over.child ?? fakeChild)(); },
    startWait: 80, settle: 5,
    runFn: async (cmd, args) => { calls.run.push([cmd, ...args]); return { err: null, stdout: '', stderr: '' }; },
    procs: over.procs ?? (async () => new Set()), remotes: over.remotes ?? (async () => ({})), probe: over.probe ?? (async () => true),
    ...(over.mgr ?? {}),
  });
  return { m, cfg, calls, data };
}

test('менеджер: запуск, остановка, списки генерируются в папке данных', async () => {
  const { m, calls, data } = await mkManager();
  await m.start();
  assert.equal(m.status.running, true);
  assert.equal(m.status.strategy, 'general (ALT)');
  assert.equal(calls.spawn.length, 1);
  const { exe, args, opts } = calls.spawn[0];
  assert.ok(exe.endsWith(path.join('bin', 'winws.exe')));
  assert.equal(opts.windowsHide, true);
  assert.ok(args.some((a) => a.startsWith('--hostlist=') && a.includes(path.join(data, 'zapret', 'lists'))));
  const gen = await fs.readFile(path.join(data, 'zapret', 'lists', 'list-general.txt'), 'utf8');
  assert.ok(gen.includes('discord.com'));
  assert.ok(m.status.lists.domains > 5);
  await m.stop();
  assert.equal(m.status.running, false);
  assert.ok(calls.run.some((c) => c[0] === 'taskkill' && c.includes('4242')));
  assert.ok(calls.run.some((c) => c[0] === 'sc' && c[1] === 'stop'));
  const cmd = await m.describe();
  assert.ok(cmd.includes('winws.exe') && cmd.includes('--new'));
});

test('менеджер: падение сразу после старта даёт понятную ошибку', async () => {
  const { m } = await mkManager({ child: () => { const c = fakeChild({ exitAfter: 20, code: 3 }); setTimeout(() => c.stderr.emit('data', 'windivert: error opening filter\n'), 5); return c; } });
  await assert.rejects(() => m.start(), /код 3[\s\S]*windivert[\s\S]*антивирус/i);
  assert.equal(m.status.running, false);
  assert.match(m.status.error, /windivert/);
});

test('менеджер: чужой winws закрывается, не-Windows и без прав отказывают', async () => {
  const stray = await mkManager({ procs: async () => new Set(['winws.exe']) });
  await stray.m.start();
  assert.ok(stray.calls.run.some((c) => c[0] === 'taskkill' && c.includes('/IM')));
  await stray.m.stop();
  const lin = await mkManager({ mgr: { platform: 'linux' } });
  await assert.rejects(() => lin.m.start(), /только в Windows/);
  const noAdmin = await mkManager({ mgr: { isAdmin: async () => false } });
  await assert.rejects(() => noAdmin.m.start(), /администратор/);
  const missing = await mkManager();
  missing.cfg.dir = '/nonexistent';
  missing.m.rootDir = '/nonexistent';
  await assert.rejects(() => missing.m.start(), /Не найдена папка zapret/);
});

test('менеджер: «по требованию» стартует и останавливается по процессам, адреса запоминаются', async () => {
  let running = new Set();
  const { m, cfg, calls } = await mkManager({ cfg: { watch: true, learn: true }, procs: async () => running, remotes: async (exes) => (exes.map((e) => e.toLowerCase()).includes('discord.exe') ? { 'discord.exe': new Set(['162.159.130.234']) } : {}) });
  await m.tick();
  assert.equal(m.status.running, false, 'приложение не запущено — обход не нужен');
  running = new Set(['discord.exe']);
  await m.tick();
  assert.equal(m.status.running, true);
  await m.tick();
  assert.ok(cfg.learned.discord['162.159.130.234'], 'адрес выучен');
  const ips = await fs.readFile(path.join(m.listsDir, 'ipset-all.txt'), 'utf8');
  assert.ok(ips.includes('162.159.130.234'));
  running = new Set();
  await m.tick();
  assert.equal(m.status.running, true, 'сразу не останавливается');
  m.idleSince = Date.now() - 60000;
  await m.tick();
  assert.equal(m.status.running, false);
  assert.ok(calls.logs.some((l) => /отключаю обход/.test(l)));
  const d = await m.directSet();
  assert.ok(d.exes.includes('Discord.exe') && d.domains.includes('discord.com'));
});

test('directSet: пусто, если обход VPN выключен или Zapret не включён', async () => {
  const off = await mkManager({ cfg: { bypassVpn: false } });
  assert.deepEqual(await off.m.directSet(), { exes: [], domains: [], ips: [] });
  const idle = await mkManager({ cfg: { enabled: false } });
  assert.deepEqual((await idle.m.directSet()).exes, []);
});

test('подбор стратегии: выбирает лучшую и всегда останавливает winws', async () => {
  let current = null;
  const { m, calls } = await mkManager({
    onSpawn: (args) => { current = args.join(' '); },
    // «провайдер» пропускает только стратегии с поддельным TLS-приветствием и подменой SNI
    probe: async () => current !== null && current.includes('sni=www.google.com'),
  });
  const seen = [];
  const res = await m.autoPick((p) => seen.push(p.name));
  assert.equal(res.skipped, undefined);
  assert.equal(res.baseline, 0);
  assert.ok(res.best && res.best.score === res.total, JSON.stringify(res.best));
  assert.ok(res.results.length >= 2 && res.results.length <= 22);
  assert.equal(res.results.at(-1).id, res.best.id, 'останавливается на первой идеальной');
  assert.ok(res.results.slice(0, -1).every((r) => r.score === 0));
  assert.equal(m.child, null);
  assert.equal(m.status.testing, null);
  assert.ok(seen[0] === 'без Zapret' && seen.length > 2);
  assert.equal(calls.spawn.length, res.results.length);
});

test('подбор стратегии: ошибка прав прерывает перебор', async () => {
  const { m, calls } = await mkManager({ mgr: { isAdmin: async () => false }, probe: async () => false });
  await assert.rejects(() => m.autoPick(), /администратор/);
  assert.equal(calls.spawn.length, 0);
  assert.equal(m.status.testing, null);
});

test('подбор стратегии: если без Zapret всё доступно — ничего не запускает', async () => {
  const { m, calls } = await mkManager({ probe: async () => true });
  const res = await m.autoPick();
  assert.equal(res.skipped, true);
  assert.equal(calls.spawn.length, 0);
});
