// Логика UniConnect для Android: подписки, серверы, сборка конфига. Разбор ссылок и генератор конфига —
// те же модули, что в программе для ПК (lib/ копируется из app/src при сборке).
import { parseServerLink } from './lib/links.js';
import { parseSubscriptionText, parseUserInfo, decodeMaybeBase64, CLASH_UA } from './lib/subscription.js';
import { looksLikeClash, parseClashYaml } from './lib/clash.js';
import { generateSingboxConfig, RULESET_URLS } from './lib/singbox.js';
import { makePreset, presetInfo } from './lib/presets.js';
import { UC } from './bridge.js';

export const UDP_PROTOCOLS = new Set(['hysteria2', 'tuic', 'wireguard', 'amneziawg', 'hysteria', 'masque', 'shadowquic', 'openvpn']);
export const PRESETS = presetInfo();

const uid = () => Math.random().toString(36).slice(2, 10);
const subKey = (u) => String(u).trim().replace(/\/+$/, '').toLowerCase();

export function defaultState() {
  return {
    version: 1,
    subs: [], // { id, url, name, updatedAt, userinfo, announce }
    servers: [], // серверы, у подписочных есть subId
    selectedId: null,
    profileId: 'ru-direct',
    appsMode: 'all', // all — все приложения через VPN; only — только выбранные; except — все, кроме выбранных
    apps: [], // имена пакетов
    ipType: 'prefer4',
    hwid: null,
    pings: {}, // id → мс (или -1)
  };
}

export function loadState() {
  const s = { ...defaultState(), ...(UC.load() ?? {}) };
  s.pings = s.pings ?? {};
  return s;
}

export function saveState(s) { UC.save(s); }

function hwidHeaders(s) {
  s.hwid ??= (crypto.randomUUID?.() ?? uid() + uid()).toUpperCase();
  const v = UC.version();
  return { 'x-hwid': s.hwid, 'x-device-os': 'Android', 'x-ver-os': String(v.android ?? ''), 'x-device-model': String(v.model ?? 'Android') };
}

function titleFrom(h) {
  if (!h) return '';
  if (h.startsWith('base64:')) return Buffer.from(h.slice(7), 'base64').toString('utf8');
  try { return decodeURIComponent(h); } catch { return h; }
}
const header = (res, name) => {
  const h = res.headers ?? {};
  const k = Object.keys(h).find((x) => x.toLowerCase() === name);
  return k ? String(h[k]) : '';
};

// та же логика, что fetchSubscription на ПК, но запрос делает Kotlin (без ограничений CORS)
export async function fetchSubscription(url, headers) {
  const res = await UC.http(url, { 'User-Agent': 'v2rayN/7.0', ...headers });
  if (res.status < 200 || res.status >= 300) throw new Error(`Подписка вернула HTTP ${res.status}`);
  let parsed;
  try { parsed = parseSubscriptionText(res.text); } catch (e) { parsed = { servers: [], skipped: 0, error: e }; }
  const servers = [...parsed.servers];
  const keyOf = (x) => `${x.protocol}|${String(x.address).toLowerCase()}|${x.port}`;
  if (!looksLikeClash(decodeMaybeBase64(res.text))) {
    try {
      const r2 = await UC.http(url, { 'User-Agent': CLASH_UA, ...headers });
      const t2 = r2.status === 200 ? decodeMaybeBase64(r2.text) : '';
      if (looksLikeClash(t2)) {
        const have = new Set(servers.map(keyOf));
        for (const x of parseClashYaml(t2).servers) if (!have.has(keyOf(x))) { servers.push(x); have.add(keyOf(x)); }
      }
    } catch { /* необязательно */ }
  }
  if (!servers.length) throw parsed.error ?? new Error('В подписке не найдено ни одного сервера.');
  return {
    servers,
    title: titleFrom(header(res, 'profile-title')),
    userinfo: parseUserInfo(header(res, 'subscription-userinfo')),
    announce: titleFrom(header(res, 'announce')),
  };
}

export async function refreshSub(s, id) {
  const sub = s.subs.find((x) => x.id === id);
  if (!sub) throw new Error('Подписка не найдена');
  const res = await fetchSubscription(sub.url, hwidHeaders(s));
  const fresh = res.servers.map((x) => ({ ...x, subId: id }));
  const sel = s.servers.find((x) => x.id === s.selectedId);
  s.servers = [...s.servers.filter((x) => x.subId !== id), ...fresh];
  if (sel && !s.servers.some((x) => x.id === sel.id)) {
    const twin = fresh.find((x) => x.name === sel.name) ?? null;
    s.selectedId = twin?.id ?? null;
  }
  sub.name = sub.name || res.title || new URL(sub.url).hostname;
  sub.userinfo = res.userinfo;
  sub.announce = res.announce || '';
  sub.updatedAt = Date.now();
  s.selectedId ??= s.servers[0]?.id ?? null;
  return fresh.length;
}

// Вставка: ссылка подписки, одна или несколько ссылок серверов, текст подписки (base64, Clash, JSON, WireGuard)
export async function addFromText(s, text) {
  const t = String(text ?? '').trim();
  if (!t) throw new Error('Пусто');
  if (/^https?:\/\//i.test(t) && !/\s/.test(t)) {
    const same = s.subs.find((x) => subKey(x.url) === subKey(t));
    if (same) { const n = await refreshSub(s, same.id); return { kind: 'sub', count: n, again: true }; }
    const sub = { id: uid(), url: t, name: '', updatedAt: 0, userinfo: null };
    s.subs.push(sub);
    try { const n = await refreshSub(s, sub.id); return { kind: 'sub', count: n }; } catch (e) { s.subs = s.subs.filter((x) => x.id !== sub.id); throw e; }
  }
  let servers = [];
  if (/^[a-z0-9]+:\/\//i.test(t) && !t.includes('\n')) servers = [parseServerLink(t)];
  else servers = parseSubscriptionText(t).servers;
  if (!servers.length) throw new Error('Не нашёл ни одного сервера');
  const have = new Set(s.servers.map((x) => x.id));
  let added = 0;
  for (const x of servers) {
    let id = x.id || uid();
    while (have.has(id)) id = `${id}-${uid().slice(0, 3)}`;
    have.add(id);
    s.servers.push({ ...x, id, subId: null });
    added++;
  }
  s.selectedId ??= s.servers[0]?.id ?? null;
  return { kind: 'links', count: added };
}

export function removeSub(s, id) {
  s.subs = s.subs.filter((x) => x.id !== id);
  s.servers = s.servers.filter((x) => x.subId !== id);
  if (!s.servers.some((x) => x.id === s.selectedId)) s.selectedId = s.servers[0]?.id ?? null;
}
export function removeServer(s, id) {
  s.servers = s.servers.filter((x) => x.id !== id);
  if (s.selectedId === id) s.selectedId = s.servers[0]?.id ?? null;
}

// --- проверка серверов: время TCP-подключения к серверу (для UDP-протоколов — только адрес) ---
export async function pingServer(srv) {
  if (!srv?.address) return -1;
  try {
    const r = await UC.ping(String(srv.address).replace(/^\[|\]$/g, ''), srv.port, 3000);
    return typeof r?.ms === 'number' ? r.ms : -1;
  } catch { return -1; }
}

// --- конфиг ядра под Android ---
export async function buildConfig(s, { onLog } = {}) {
  const server = s.servers.find((x) => x.id === s.selectedId);
  if (!server) throw new Error('Выберите сервер');
  let profile;
  try { profile = makePreset(s.profileId || 'ru-direct'); } catch { profile = makePreset('standard'); }
  const input = {
    profile, servers: s.servers, selectedServerId: server.id, apps: [], uni: true, serviceSets: [],
    ruleSetDir: 'rulesets',
    settings: {
      mode: 'rules', ipType: s.ipType || 'prefer4', logLevel: 'warning', bypassMesh: true, remoteDirect: false,
      tun: { enabled: true, name: 'tun0', mtu: 1500 },
      systemProxy: { enabled: false },
      sniffing: { enabled: true, routeOnly: true, quic: false },
    },
  };
  let gen = generateSingboxConfig(input);
  if (gen.ruleSets.length) {
    onLog?.(`Наборы правил: ${gen.ruleSets.length}…`);
    const list = gen.ruleSets.map((r) => ({ tag: r.tag, file: r.file, urls: RULESET_URLS(r.kind, r.name) }));
    const res = await UC.ensureRuleSets(list);
    const avail = new Set(res?.tags ?? []);
    if (avail.size < gen.ruleSets.length) gen = generateSingboxConfig({ ...input, availableRuleSets: avail });
  }
  return { config: androidize(gen.config, UC.systemDns()), warnings: gen.warnings, server };
}

// Отличия Android от ПК: TUN даёт VpnService, системного DNS-резолвера у Go нет, процессов (exe) нет
export function androidize(config, systemDns = []) {
  const c = JSON.parse(JSON.stringify(config));
  c.log = { level: c.log?.level ?? 'warn', timestamp: true, output: 'core.log' };
  for (const ib of c.inbounds ?? []) {
    if (ib.type === 'tun') {
      delete ib.interface_name;
      ib.stack = 'gvisor';
      ib.auto_route = true;
      delete ib.strict_route;
      delete ib.route_exclude_address;
    }
  }
  c.inbounds = (c.inbounds ?? []).filter((ib) => ib.type === 'tun');
  const boot = systemDns.find((x) => /^[0-9.]+$/.test(x)) ?? '77.88.8.8';
  c.dns.servers = (c.dns?.servers ?? []).map((x) => (x.type === 'local' ? { type: 'udp', tag: x.tag, server: boot } : x));
  const hasProcess = (r) => r && (r.process_name || r.process_path || r.process_path_regex || r.package_name);
  if (c.route) {
    c.route.rules = (c.route.rules ?? []).filter((r) => !hasProcess(r));
    c.route.auto_detect_interface = false;
    delete c.route.find_process;
    delete c.route.default_interface;
  }
  delete c.experimental;
  return c;
}

export function trafficLine(info) {
  if (!info) return '';
  const gb = (b) => `${(b / 1024 ** 3).toFixed(b > 10 * 1024 ** 3 ? 0 : 1)} ГБ`;
  const used = (info.upload ?? 0) + (info.download ?? 0);
  const parts = [];
  if (info.total) parts.push(`${gb(used)} из ${gb(info.total)}`); else if (used) parts.push(gb(used));
  if (info.expire) {
    const days = Math.ceil((info.expire * 1000 - Date.now()) / 86400000);
    parts.push(days > 0 ? `ещё ${days} дн.` : 'срок истёк');
  }
  return parts.join(' · ');
}
