// Zapret (winws + WinDivert) внутри UniConnect: готовые сборки Flowseal запускаются без консольных окон.
// Источник стратегий — ваши general*.bat: из них берётся строка запуска winws.exe, пути и списки подставляются
// нашими, а списки UniConnect генерирует сам (по выбранным приложениям, играм и своим доменам).
import path from 'node:path';
import net from 'node:net';
import https from 'node:https';
import { promises as fs } from 'node:fs';
import { spawn, execFile } from 'node:child_process';
import { runningExeSet, remotesByExe, exeName } from './procnet.js';

export const DUMMY_DOMAIN = 'domain.example.abc';
export const DUMMY_IP = '203.0.113.113/32';
const IDLE_MS = 25000; // сколько ждать после закрытия приложения, прежде чем остановить winws в режиме «по требованию»
const MAX_LEARNED = 300;
const uniq = (a) => [...new Set(a)];
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

/* ---------- готовые приложения ---------- */
// google: домены идут и в list-google (TCP 443 с особой стратегией), и в list-general (QUIC, HTTP)
// bundle: дополнительно берём из списка сборки подходящие записи, чтобы новые домены обновлялись вместе со сборкой
export const ZAPRET_PRESETS = [
  { id: 'discord', name: 'Discord', hint: 'Клиент и сайт, голосовые каналы и видео', exes: ['Discord.exe', 'DiscordPTB.exe', 'DiscordCanary.exe'],
    domains: ['discord.com', 'discord.gg', 'discord.media', 'discordapp.com', 'discordapp.net', 'discordcdn.com', 'discord.app', 'discord.co', 'discord.new', 'discord.gift', 'discord.gifts', 'discord.store', 'discord.status', 'discordstatus.com', 'discordsays.com', 'dis.gd'],
    bundle: /discord|^\^?dis\.gd$/i },
  { id: 'youtube', name: 'YouTube', hint: 'В браузере и приложениях (отдельной программы нет — работает по доменам)', exes: [], google: true,
    domains: ['youtube.com', 'youtu.be', 'ytimg.com', 'googlevideo.com', 'ggpht.com', 'youtube-nocookie.com', 'youtubei.googleapis.com', 'youtubekids.com'] },
  { id: 'telegram', name: 'Telegram', hint: 'Клиент и web.telegram.org; адреса серверов Telegram добавлены списком подсетей', exes: ['Telegram.exe', 'Kotatogram.exe', 'AyuGram.exe'],
    domains: ['telegram.org', 't.me', 'telegram.me', 'telegram.dog', 'telegra.ph', 'telesco.pe', 'tdesktop.com', 'cdn-telegram.org', 'tg.dev'],
    ips: ['91.108.4.0/22', '91.108.8.0/22', '91.108.12.0/22', '91.108.16.0/22', '91.108.20.0/22', '91.108.56.0/22', '149.154.160.0/20', '185.76.151.0/24'] },
  { id: 'roblox', name: 'Roblox', hint: 'Игра и сайт', exes: ['RobloxPlayerBeta.exe', 'RobloxPlayerLauncher.exe'], domains: ['roblox.com', 'rbxcdn.com', 'robloxlabs.com'] },
  { id: 'spotify', name: 'Spotify', hint: 'Приложение и веб-плеер', exes: ['Spotify.exe'], domains: ['spotify.com', 'scdn.co', 'spotifycdn.com', 'pscdn.co'] },
];

/* ---------- нормализация ввода ---------- */
export function normalizeDomain(s) {
  let v = String(s ?? '').trim().toLowerCase();
  if (!v || v.startsWith('#')) return '';
  v = v.replace(/^[a-z][a-z0-9+.-]*:\/\//, '').replace(/[/?#].*$/, '').replace(/:\d+$/, '').replace(/^\*\./, '').replace(/^\./, '');
  const exact = v.startsWith('^');
  if (exact) v = v.slice(1);
  if (!/^[a-z0-9_-]+(\.[a-z0-9_-]+)*$/.test(v) || (!exact && !v.includes('.'))) return '';
  return (exact ? '^' : '') + v;
}

export function normalizeIp(s) {
  const v = String(s ?? '').trim().toLowerCase();
  const m = v.match(/^([0-9a-f:.]+)(?:\/(\d{1,3}))?$/);
  if (!m) return '';
  const fam = net.isIP(m[1]);
  if (!fam) return '';
  if (m[2] != null && Number(m[2]) > (fam === 4 ? 32 : 128)) return '';
  return v;
}

// Как в service.bat: порты и диапазоны через запятую, каждое число 1–65535
export function validRange(v) {
  const s = String(v ?? '').replace(/\s+/g, '');
  if (!s) return null;
  for (const item of s.split(',')) {
    const m = item.match(/^([1-9]\d{0,4})(?:-([1-9]\d{0,4}))?$/);
    if (!m) return null;
    const a = Number(m[1]), b = m[2] ? Number(m[2]) : a;
    if (a > 65535 || b > 65535 || a > b) return null;
  }
  return s;
}

const asLines = (v) => (Array.isArray(v) ? v : String(v ?? '').split(/[\s,;]+/));

export const DEFAULT_ZAPRET = {
  enabled: false, // включать вместе с UniConnect
  strategy: 'general', // имя файла general*.bat без расширения
  scope: 'apps', // apps — только выбранные приложения и домены; all — стандартные списки сборки (плюс выбранное)
  ipset: 'none', // none | any | loaded — только для scope=all (как пункт «IPSet Filter» в service.bat)
  game: 'off', // off | tcp | udp | all — игровой фильтр сборки
  tcpRange: '1024-65535',
  udpRange: '1024-65535',
  watch: false, // работать только пока запущено выбранное приложение
  learn: true, // запоминать адреса, к которым подключаются выбранные приложения
  bypassVpn: true, // выбранные приложения и домены идут в обход VPN (иначе обход блокировок бессмысленен)
  presets: { discord: true },
  custom: [], // свои приложения: { id, name, exe, path, domains, enabled }
  domains: [], ips: [], exclude: [],
  dir: '', // своя папка со сборкой zapret (пусто — встроенная)
  learned: {}, // выученные адреса: { ключ приложения: { ip: время } }
};

export function normalizeZapret(raw = {}) {
  const d = DEFAULT_ZAPRET;
  const pick = (v, allowed, def) => (allowed.includes(v) ? v : def);
  const known = new Set(ZAPRET_PRESETS.map((p) => p.id));
  const presets = {};
  for (const [k, v] of Object.entries(raw.presets ?? d.presets)) if (known.has(k)) presets[k] = !!v;
  const seen = new Set();
  const custom = (Array.isArray(raw.custom) ? raw.custom : []).slice(0, 100).map((c) => {
    const exe = exeName(c?.exe || c?.path);
    if (!exe) return null;
    let id = typeof c.id === 'string' && /^[\w-]{1,40}$/.test(c.id) ? c.id : `c-${exe.toLowerCase().replace(/[^a-z0-9]+/g, '-').slice(0, 24)}`;
    while (seen.has(id)) id += 'x';
    seen.add(id);
    return { id, name: String(c.name || exe.replace(/\.exe$/i, '')).slice(0, 60), exe, path: typeof c.path === 'string' ? c.path.slice(0, 400) : '', domains: uniq(asLines(c.domains).map(normalizeDomain).filter(Boolean)), enabled: c.enabled !== false };
  }).filter(Boolean);
  const learned = {};
  for (const [k, m] of Object.entries(raw.learned ?? {})) {
    if (!m || typeof m !== 'object') continue;
    const items = Object.entries(m).filter(([ip]) => net.isIP(ip)).sort((a, b) => Number(b[1]) - Number(a[1])).slice(0, MAX_LEARNED);
    if (items.length) learned[k] = Object.fromEntries(items.map(([ip, t]) => [ip, Number(t) || 0]));
  }
  return {
    enabled: !!raw.enabled,
    strategy: typeof raw.strategy === 'string' && raw.strategy ? raw.strategy.slice(0, 80) : d.strategy,
    scope: pick(raw.scope, ['apps', 'all'], d.scope),
    ipset: pick(raw.ipset, ['none', 'any', 'loaded'], d.ipset),
    game: pick(raw.game, ['off', 'tcp', 'udp', 'all'], d.game),
    tcpRange: validRange(raw.tcpRange) ?? d.tcpRange,
    udpRange: validRange(raw.udpRange) ?? d.udpRange,
    watch: !!raw.watch, learn: raw.learn !== false, bypassVpn: raw.bypassVpn !== false,
    presets, custom,
    domains: uniq(asLines(raw.domains).map(normalizeDomain).filter(Boolean)),
    ips: uniq(asLines(raw.ips).map(normalizeIp).filter(Boolean)),
    exclude: uniq(asLines(raw.exclude).map(normalizeDomain).filter(Boolean)),
    dir: typeof raw.dir === 'string' ? raw.dir.trim().slice(0, 400) : '',
    learned,
  };
}

/* ---------- разбор .bat ---------- */
// cmd склеивает строки, оканчивающиеся на ^
export const joinContinuations = (text) => String(text).replace(/\r/g, '').replace(/\^[ \t]*\n/g, ' ');

export function tokenize(str) {
  const out = [];
  let cur = '', q = false, has = false;
  for (const ch of str) {
    if (ch === '"') { q = !q; has = true; continue; }
    if (!q && /\s/.test(ch)) { if (has || cur) out.push(cur); cur = ''; has = false; continue; }
    cur += ch; has = true;
  }
  if (has || cur) out.push(cur);
  return out;
}

// Аргументы winws.exe из строки «start … winws.exe … » (с подстановками вида %BIN% пока как есть)
export function parseStrategyBat(text) {
  for (const line of joinContinuations(text).split('\n')) {
    if (!/^\s*start\b/i.test(line)) continue;
    const m = line.match(/winws\.exe"?\s+(.*)$/i);
    if (m) return { args: tokenize(m[1]) };
  }
  throw new Error('В .bat не найдена строка запуска winws.exe');
}

export function expandArgs(tokens, vars) {
  return tokens.map((t) => {
    const out = t.replace(/\^(.)/g, '$1').replace(/%([A-Za-z_~0-9]+)%/g, (all, name) => (name in vars ? vars[name] : all));
    if (/%[A-Za-z_~0-9]+%/.test(out)) throw new Error(`Неизвестная переменная в .bat: ${out.match(/%[A-Za-z_~0-9]+%/)[0]}`);
    return out;
  });
}

export function gameRanges(cfg) {
  const tcp = cfg.game === 'tcp' || cfg.game === 'all' ? (validRange(cfg.tcpRange) ?? '1024-65535') : '12';
  const udp = cfg.game === 'udp' || cfg.game === 'all' ? (validRange(cfg.udpRange) ?? '1024-65535') : '12';
  return { tcp, udp, any: cfg.game === 'udp' ? udp : tcp };
}

export async function listStrategies(bundleDir) {
  let files = [];
  try { files = await fs.readdir(bundleDir); } catch { return []; }
  return files.filter((f) => /^general.*\.bat$/i.test(f)).map((f) => f.slice(0, -4))
    .sort((a, b) => a.localeCompare(b, 'en', { numeric: true }))
    .map((id) => ({ id, label: id === 'general' ? 'general (основная)' : id }));
}

export async function buildPlan({ bundleDir, listsDir, cfg, strategyId }) {
  const strategies = await listStrategies(bundleDir);
  if (!strategies.some((s) => s.id === strategyId)) throw new Error(`Стратегия «${strategyId}» не найдена`);
  const binDir = path.join(bundleDir, 'bin');
  const text = await fs.readFile(path.join(bundleDir, `${strategyId}.bat`), 'utf8');
  const g = gameRanges(cfg);
  const vars = { BIN: binDir + path.sep, LISTS: listsDir + path.sep, '~dp0': bundleDir + path.sep, GameFilterTCP: g.tcp, GameFilterUDP: g.udp, GameFilter: g.any };
  return { exe: path.join(binDir, 'winws.exe'), args: expandArgs(parseStrategyBat(text).args, vars), cwd: binDir };
}

/* ---------- сборка и списки ---------- */
async function isBundle(dir) { try { await fs.access(path.join(dir, 'bin', 'winws.exe')); return true; } catch { return false; } }

export async function findBundleRoot(dir) {
  if (!dir) return null;
  if (await isBundle(dir)) return dir;
  try { // внутри может лежать одна вложенная папка (так распаковывается архив релиза)
    for (const e of await fs.readdir(dir, { withFileTypes: true })) if (e.isDirectory() && await isBundle(path.join(dir, e.name))) return path.join(dir, e.name);
  } catch { /* нет такой папки */ }
  return null;
}

export async function bundleVersion(dir) {
  try { return (await fs.readFile(path.join(dir, 'service.bat'), 'utf8')).match(/LOCAL_VERSION=([\w.\-]+)/)?.[1] ?? null; } catch { return null; }
}

const parseList = (text) => uniq(String(text).replace(/\r/g, '').split('\n').map((l) => l.trim()).filter((l) => l && !l.startsWith('#') && !l.startsWith(';')));
const readLines = async (file) => { try { return parseList(await fs.readFile(file, 'utf8')); } catch { return []; } };

export async function loadBundleLists(dir) {
  const L = path.join(dir, 'lists');
  const ipsetAll = await readLines(path.join(L, 'ipset-all.txt'));
  const backup = await readLines(path.join(L, 'ipset-all.txt.backup'));
  const loaded = backup.length ? backup : ipsetAll.filter((x) => x !== DUMMY_IP);
  return {
    general: await readLines(path.join(L, 'list-general.txt')),
    google: await readLines(path.join(L, 'list-google.txt')),
    exclude: await readLines(path.join(L, 'list-exclude.txt')),
    ipsetExclude: await readLines(path.join(L, 'ipset-exclude.txt')),
    ipsetLoaded: loaded,
  };
}

// Включённые приложения: готовые и свои, с доменами, адресами и именами процессов
export function activeApps(cfg, bl = { general: [], google: [] }) {
  const out = [];
  for (const p of ZAPRET_PRESETS) {
    if (!cfg.presets?.[p.id]) continue;
    const domains = uniq([...p.domains, ...(p.bundle ? bl.general.filter((d) => p.bundle.test(d)) : []), ...(p.google ? bl.google : [])].map((d) => d.toLowerCase()));
    out.push({ key: p.id, name: p.name, exes: p.exes ?? [], domains, ips: p.ips ?? [], google: !!p.google, preset: true });
  }
  for (const c of cfg.custom ?? []) {
    if (c.enabled === false) continue;
    out.push({ key: c.id, name: c.name, exes: [c.exe], domains: c.domains ?? [], ips: [], google: false, preset: false });
  }
  return out;
}

const learnedIps = (cfg, key) => Object.keys(cfg.learned?.[key] ?? {});

export async function writeLists({ outDir, cfg, apps, bl }) {
  await fs.mkdir(outDir, { recursive: true });
  const appDomains = uniq(apps.filter((a) => !a.google).flatMap((a) => a.domains));
  const googleDomains = uniq(apps.filter((a) => a.google).flatMap((a) => a.domains));
  const appIps = uniq([...apps.flatMap((a) => [...a.ips, ...learnedIps(cfg, a.key)]), ...cfg.ips]);
  const include = new Set([...appDomains, ...googleDomains, ...cfg.domains].map((d) => d.replace(/^\^/, '')));
  const keepExclude = (list) => list.filter((d) => !include.has(d.replace(/^\^/, '')));
  let general, google, ipsetAll;
  const notes = [];
  if (cfg.scope === 'all') {
    general = uniq([...bl.general, ...appDomains, ...googleDomains]);
    google = uniq([...bl.google, ...googleDomains]);
    if (cfg.ipset === 'any') ipsetAll = [];
    else if (cfg.ipset === 'loaded') {
      if (bl.ipsetLoaded.length) ipsetAll = uniq([...bl.ipsetLoaded, ...appIps]);
      else { ipsetAll = appIps.length ? appIps : [DUMMY_IP]; notes.push('Полный список IP (ipset-all.txt.backup) не найден, использую только свои адреса.'); }
    } else ipsetAll = appIps.length ? appIps : [DUMMY_IP];
  } else {
    general = uniq([...appDomains, ...googleDomains]);
    google = googleDomains;
    ipsetAll = appIps.length ? appIps : [DUMMY_IP];
  }
  const write = async (name, lines, dummy, header) => {
    const body = lines.length || dummy === null ? lines : [dummy];
    const file = path.join(outDir, name);
    await fs.writeFile(`${file}.tmp`, (header ? `# ${header}\n` : '') + body.join('\n') + (body.length ? '\n' : ''));
    await fs.rename(`${file}.tmp`, file);
  };
  const head = 'Создано UniConnect, правки перезаписываются';
  await write('list-general.txt', general, DUMMY_DOMAIN, head);
  await write('list-general-user.txt', cfg.domains, DUMMY_DOMAIN, head);
  await write('list-google.txt', google, DUMMY_DOMAIN, head);
  await write('list-exclude.txt', keepExclude(bl.exclude), DUMMY_DOMAIN, head);
  await write('list-exclude-user.txt', keepExclude(cfg.exclude), DUMMY_DOMAIN, head);
  await write('ipset-all.txt', ipsetAll, ipsetAll.length ? DUMMY_IP : null, ipsetAll.length ? head : null);
  await write('ipset-exclude.txt', bl.ipsetExclude, DUMMY_IP, head);
  await write('ipset-exclude-user.txt', [], DUMMY_IP, head);
  return { domains: general.length + cfg.domains.length, google: google.length, ips: ipsetAll.length, notes };
}

/* ---------- проверка доступности (подбор стратегии) ---------- */
export async function loadTargets(dir) {
  let text = '';
  try { text = await fs.readFile(path.join(dir, 'utils', 'targets.txt'), 'utf8'); } catch { /* нет файла */ }
  const out = [];
  for (const line of text.split(/\r?\n/)) {
    const m = line.match(/^\s*(\w+)\s*=\s*"(https:\/\/[^"]+)"/);
    if (m) out.push({ name: m[1], url: m[2] });
  }
  if (out.length) return out.slice(0, 16);
  return ['https://discord.com', 'https://gateway.discord.gg', 'https://cdn.discordapp.com', 'https://www.youtube.com', 'https://i.ytimg.com', 'https://redirector.googlevideo.com'].map((url) => ({ name: new URL(url).hostname, url }));
}

export function probeUrl(url, timeout = 5000) {
  return new Promise((resolve) => {
    let done = false;
    const end = (v) => { if (!done) { done = true; resolve(v); } };
    try {
      const req = https.request(url, { method: 'HEAD', timeout, agent: false, headers: { 'User-Agent': 'Mozilla/5.0' } }, (res) => { res.resume(); end(true); });
      req.on('timeout', () => { req.destroy(); end(false); });
      req.on('error', () => end(false));
      req.end();
    } catch { end(false); }
  });
}

const run = (cmd, args, opts = {}) => new Promise((resolve) => execFile(cmd, args, { windowsHide: true, ...opts }, (err, stdout, stderr) => resolve({ err, stdout: String(stdout ?? ''), stderr: String(stderr ?? '') })));

/* ---------- управление winws ---------- */
export class ZapretManager {
  constructor({ dataDir, rootDir = null, getCfg, saveCfg = async () => {}, log = () => {}, onChange = () => {}, isAdmin = async () => true,
    platform = process.platform, spawnFn = spawn, runFn = run, procs = runningExeSet, remotes = remotesByExe, probe = probeUrl, startWait = 2200, settle = 1200 }) {
    Object.assign(this, { dataDir, rootDir, getCfg, saveCfg, log, onChange, isAdmin, platform, spawnFn, runFn, procs, remotes, probe, startWait, settle });
    this.child = null;
    this.stopping = false;
    this.tail = [];
    this.timer = null;
    this.idleSince = null;
    this.failedAt = 0;
    this.cancel = false;
    this.status = { running: false, starting: false, ready: false, pid: null, strategy: null, since: null, error: null, testing: null, lists: null };
  }

  get listsDir() { return path.join(this.dataDir, 'zapret', 'lists'); }

  setStatus(patch) { this.status = { ...this.status, ...patch }; this.onChange(); }

  async resolveBundle() {
    const cands = [this.getCfg().dir, path.join(this.dataDir, 'zapret-bundle'), this.rootDir && path.join(this.rootDir, 'zapret')].filter(Boolean);
    for (const c of cands) { const dir = await findBundleRoot(c); if (dir) return dir; }
    return null;
  }

  async info() {
    const dir = await this.resolveBundle();
    return { dir, version: dir ? await bundleVersion(dir) : null, strategies: dir ? await listStrategies(dir) : [] };
  }

  pushTail(chunk) {
    for (const raw of String(chunk).split(/\r?\n/)) {
      const line = raw.replace(/[\u0000-\u0008\u000b-\u001f]/g, '').trim();
      if (!line) continue;
      this.tail.push(line);
      if (this.tail.length > 120) this.tail.shift();
      if (/error|fail|cannot|denied|conflict|ошиб/i.test(line)) this.log(`[zapret] ${line}`);
    }
  }

  // Что именно будет запущено: для отладки и проверки против .bat
  async describe(strategyId = null) {
    const dir = await this.resolveBundle();
    if (!dir) throw new Error('Сборка zapret не найдена');
    const cfg = this.getCfg();
    const plan = await buildPlan({ bundleDir: dir, listsDir: this.listsDir, cfg, strategyId: strategyId ?? cfg.strategy });
    return [plan.exe, ...plan.args].map((a) => (/\s/.test(a) ? `"${a}"` : a)).join(' ');
  }

  async refreshLists(cfgOverride = null) {
    const dir = await this.resolveBundle();
    if (!dir) return null;
    const cfg = cfgOverride ?? this.getCfg();
    const bl = await loadBundleLists(dir);
    const res = await writeLists({ outDir: this.listsDir, cfg, apps: activeApps(cfg, bl), bl });
    for (const n of res.notes) this.log(`Zapret: ${n}`);
    this.status = { ...this.status, lists: { domains: res.domains, ips: res.ips } };
    return res;
  }

  // Что нужно пустить мимо VPN, чтобы Zapret вообще мог работать (иначе трафик уйдёт в туннель и обход блокировок не при чём)
  async directSet() {
    const cfg = this.getCfg();
    if (!cfg.bypassVpn || !(cfg.enabled || this.status.running)) return { exes: [], domains: [], ips: [] };
    const dir = await this.resolveBundle();
    const bl = dir ? await loadBundleLists(dir) : { general: [], google: [] };
    const apps = activeApps(cfg, bl);
    return {
      exes: uniq(apps.flatMap((a) => a.exes)),
      domains: uniq([...apps.flatMap((a) => a.domains), ...cfg.domains].map((d) => d.replace(/^\^/, ''))),
      ips: uniq([...apps.flatMap((a) => a.ips), ...cfg.ips]),
    };
  }

  async killStray() {
    if (this.platform !== 'win32') return;
    const set = await this.procs().catch(() => new Set());
    if (set.has('winws.exe')) {
      await this.runFn('taskkill', ['/IM', 'winws.exe', '/F']);
      this.log('Zapret: закрыт ранее запущенный winws.exe (два экземпляра конфликтуют).');
      await sleep(400);
    }
  }

  async start({ strategy = null, override = null } = {}) {
    if (this.child) await this.stop();
    this.setStatus({ starting: true, error: null, ready: false });
    try {
      if (this.platform !== 'win32') throw new Error('Zapret (winws + WinDivert) работает только в Windows.');
      if (!(await this.isAdmin())) throw new Error('Zapret нужны права администратора: запустите UniConnect.exe или «Запустить.bat».');
      const dir = await this.resolveBundle();
      if (!dir) throw new Error('Не найдена папка zapret (в ней должен быть bin\\winws.exe). Положите сборку в папку «zapret» рядом с UniConnect или укажите путь в настройках Zapret.');
      const cfg = { ...this.getCfg(), ...(override ?? {}) };
      const strategies = await listStrategies(dir);
      if (!strategies.length) throw new Error('В папке zapret нет файлов general*.bat.');
      const want = strategy ?? cfg.strategy;
      const st = strategies.find((s) => s.id === want) ?? strategies[0];
      if (st.id !== want) this.log(`Zapret: стратегия «${want}» не найдена в сборке, использую «${st.id}».`);
      await this.killStray();
      await this.refreshLists(cfg);
      const plan = await buildPlan({ bundleDir: dir, listsDir: this.listsDir, cfg, strategyId: st.id });
      try { await fs.access(plan.exe); } catch { throw new Error('Нет файла bin\\winws.exe. Антивирус мог его удалить: добавьте папку zapret в исключения и распакуйте сборку заново.'); }
      this.tail = [];
      this.stopping = false;
      const child = this.spawnFn(plan.exe, plan.args, { cwd: plan.cwd, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] });
      this.child = child;
      let exited = false;
      child.stdout?.on('data', (d) => this.pushTail(d));
      child.stderr?.on('data', (d) => this.pushTail(d));
      const early = new Promise((resolve) => {
        child.once('error', (e) => { exited = true; resolve(e.code === 'ENOENT' ? 'winws.exe не найден или заблокирован антивирусом.' : e.message); });
        child.once('exit', (code) => { exited = true; resolve(`winws.exe остановился сразу после запуска (код ${code}).`); });
      });
      child.on('exit', (code) => {
        if (this.child !== child) return;
        this.child = null;
        if (this.stopping) return;
        const tail = this.tail.slice(-4).join('\n');
        this.log(`Zapret: winws.exe остановился (код ${code}).${tail ? '\n' + tail : ''}`);
        this.failedAt = Date.now();
        this.setStatus({ running: false, starting: false, ready: false, pid: null, error: `winws.exe неожиданно остановился (код ${code}).${tail ? '\n' + tail : ''}` });
      });
      const r = await Promise.race([early, sleep(this.startWait).then(() => null)]);
      if (r || exited) {
        this.child = null;
        const tail = this.tail.slice(-6).join('\n');
        throw new Error(`${r ?? 'winws.exe не запустился.'}${tail ? `\n${tail}` : ''}\nЧастые причины: нет прав администратора, антивирус блокирует WinDivert64.sys, запущен другой обход (GoodbyeDPI, Killer Network Service).`);
      }
      this.log(`Zapret запущен: стратегия «${st.id}», ${cfg.scope === 'apps' ? 'только выбранные приложения' : 'стандартные списки'}${cfg.game !== 'off' ? `, игровой фильтр ${cfg.game.toUpperCase()}` : ''}.`);
      this.failedAt = 0;
      this.setStatus({ running: true, starting: false, ready: true, pid: child.pid ?? null, strategy: st.id, since: Date.now(), error: null });
      return { strategy: st.id };
    } catch (e) {
      this.setStatus({ running: false, starting: false, ready: false, pid: null, error: e.message });
      this.failedAt = Date.now();
      throw e;
    }
  }

  async stop() {
    const child = this.child;
    this.stopping = true;
    this.child = null;
    if (child) {
      try {
        if (this.platform === 'win32' && child.pid) await this.runFn('taskkill', ['/PID', String(child.pid), '/T', '/F']);
        else child.kill();
      } catch { /* уже закрыт */ }
      if (this.platform === 'win32') await this.runFn('sc', ['stop', 'WinDivert']); // отпускаем драйвер, если он больше никому не нужен
      this.log('Zapret остановлен.');
    }
    this.setStatus({ running: false, starting: false, ready: false, pid: null, since: null });
  }

  /* --- слежение за приложениями и обучение адресам --- */
  syncWatch() {
    clearInterval(this.timer);
    this.timer = null;
    const cfg = this.getCfg();
    if (!cfg.enabled) return Promise.resolve();
    if (this.platform !== 'win32') return this.status.error ? Promise.resolve() : this.start().catch(() => {}); // не Windows: просто показываем причину отказа
    this.timer = setInterval(() => this.tick().catch(() => {}), 5000);
    this.timer.unref?.();
    return this.tick().catch(() => {}); // первая проверка сразу: так включение показывает ошибку запуска, а не ждёт 5 секунд
  }

  async tick() {
    if (this.ticking || this.status.testing || this.status.starting) return;
    this.ticking = true;
    try {
      const cfg = this.getCfg();
      if (!cfg.enabled) return;
      const apps = activeApps(cfg);
      const exes = apps.flatMap((a) => a.exes);
      const lower = exes.map((e) => e.toLowerCase());
      const set = lower.length ? await this.procs() : new Set();
      const active = lower.some((e) => set.has(e));
      const onDemand = cfg.watch && apps.length > 0 && apps.every((a) => a.exes.length);
      if (onDemand) {
        if (active) {
          this.idleSince = null;
          if (!this.status.running && Date.now() - this.failedAt > 60000) { this.log('Zapret: запущено выбранное приложение, включаю обход.'); await this.start().catch(() => {}); }
        } else if (this.status.running) {
          this.idleSince ??= Date.now();
          if (Date.now() - this.idleSince > IDLE_MS) { this.log('Zapret: выбранные приложения закрыты, отключаю обход.'); this.idleSince = null; await this.stop(); }
        }
      } else if (!this.status.running && Date.now() - this.failedAt > 60000 && !this.status.error) {
        await this.start().catch(() => {});
      }
      if (cfg.learn && this.status.running && active) await this.learn(apps, set);
    } finally { this.ticking = false; }
  }

  async learn(apps, runningSet) {
    const cfg = this.getCfg();
    const wanted = apps.flatMap((a) => a.exes).filter((e) => runningSet.has(e.toLowerCase()));
    if (!wanted.length) return 0;
    const byExe = await this.remotes(wanted).catch(() => ({}));
    let added = 0;
    cfg.learned ??= {};
    for (const a of apps) {
      for (const e of a.exes) {
        const ips = byExe[e.toLowerCase()];
        if (!ips) continue;
        const bucket = (cfg.learned[a.key] ??= {});
        for (const ip of ips) { if (!(ip in bucket)) added++; bucket[ip] = Date.now(); }
        const keys = Object.keys(bucket);
        if (keys.length > MAX_LEARNED) for (const k of keys.sort((x, y) => bucket[x] - bucket[y]).slice(0, keys.length - MAX_LEARNED)) delete bucket[k];
      }
    }
    if (added) {
      await this.saveCfg();
      await this.refreshLists();
      this.log(`Zapret: запомнил ${added} новых адресов выбранных приложений.`);
      this.onChange();
    }
    return added;
  }

  /* --- подбор стратегии --- */
  async probeAll(targets) {
    let ok = 0, i = 0;
    const worker = async () => { while (i < targets.length) { const t = targets[i++]; if (await this.probe(t.url, 5000)) ok++; } };
    await Promise.all(Array.from({ length: 6 }, worker));
    return ok;
  }

  async autoPick(onProgress = () => {}) {
    if (this.status.testing) throw new Error('Подбор уже идёт.');
    const dir = await this.resolveBundle();
    if (!dir) throw new Error('Сборка zapret не найдена.');
    const list = await listStrategies(dir);
    if (!list.length) throw new Error('В сборке нет файлов general*.bat.');
    const targets = await loadTargets(dir);
    const wasRunning = !!this.child;
    if (wasRunning) await this.stop();
    this.cancel = false;
    const results = [];
    let baseline = 0;
    const progress = (extra) => { this.setStatus({ testing: { n: list.length, total: targets.length, ...extra } }); onProgress(this.status.testing); };
    try {
      progress({ i: 0, name: 'без Zapret', score: null, phase: 'baseline' });
      baseline = await this.probeAll(targets);
      if (baseline === targets.length) return { skipped: true, baseline, total: targets.length, results };
      for (const [i, st] of list.entries()) {
        if (this.cancel) break;
        progress({ i: i + 1, name: st.id, score: null, phase: 'test' });
        try { await this.start({ strategy: st.id, override: { scope: 'all', ipset: 'none', game: 'off' } }); }
        catch (e) { results.push({ id: st.id, score: -1, error: String(e.message).split('\n')[0] }); if (/администратор|только в Windows|Не найдена/.test(e.message)) throw e; continue; }
        await sleep(this.settle);
        const score = await this.probeAll(targets);
        results.push({ id: st.id, score });
        progress({ i: i + 1, name: st.id, score, phase: 'test' });
        await this.stop();
        if (score === targets.length) break;
      }
    } finally {
      if (this.child) await this.stop();
      this.setStatus({ testing: null });
    }
    const best = results.filter((r) => r.score >= 0).sort((a, b) => b.score - a.score)[0] ?? null;
    return { best, baseline, total: targets.length, results, cancelled: this.cancel };
  }

  async shutdown() {
    clearInterval(this.timer);
    this.timer = null;
    this.cancel = true;
    if (this.child) await this.stop();
  }
}

/* ---------- обновление сборки с GitHub ---------- */
export async function updateBundle({ dataDir, download, unzip, log = () => {}, fetchJson = null }) {
  const getJson = fetchJson ?? (async (url) => {
    const r = await fetch(url, { headers: { 'User-Agent': 'UniConnect', Accept: 'application/vnd.github+json' }, signal: AbortSignal.timeout(20000) });
    if (!r.ok) throw new Error(`GitHub ответил ${r.status}`);
    return r.json();
  });
  const rel = await getJson('https://api.github.com/repos/Flowseal/zapret-discord-youtube/releases/latest');
  const asset = (rel.assets ?? []).find((a) => /\.zip$/i.test(a.name));
  if (!asset) throw new Error('В последнем релизе нет zip-архива.');
  const work = path.join(dataDir, 'zapret-update');
  await fs.rm(work, { recursive: true, force: true });
  await fs.mkdir(work, { recursive: true });
  const zip = path.join(work, 'bundle.zip');
  log(`Zapret: скачиваю ${rel.tag_name ?? asset.name}…`);
  await download(asset.browser_download_url, zip);
  const out = path.join(work, 'x');
  await unzip(zip, out);
  const root = await findBundleRoot(out);
  if (!root) throw new Error('В архиве нет bin\\winws.exe: формат сборки изменился.');
  const target = path.join(dataDir, 'zapret-bundle');
  await fs.rm(target, { recursive: true, force: true });
  await fs.rename(root, target);
  await fs.rm(work, { recursive: true, force: true });
  return { version: (await bundleVersion(target)) ?? rel.tag_name ?? null, dir: target };
}
