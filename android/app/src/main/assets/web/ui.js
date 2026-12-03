// Интерфейс UniConnect для Android: три вкладки (Подключение, Серверы, Настройки) и шторки с разделами настроек.
import { UC } from './bridge.js';
import {
  loadState, saveState, addFromText, refreshSub, removeSub, removeServer, pingServer, buildConfig,
  trafficLine, PRESETS, UDP_PROTOCOLS, ROUTE_GROUPS, RULE_KINDS, DNS_PRESETS,
} from './engine.js';

const S = loadState();
S.theme ??= 'green';
S.autoConnect ??= false;
S.autoUpdate ??= true;
S.updateOnOpen ??= true;
S.updateHours ??= 12;
S.sort ??= 'none';
S.userAgent ??= 'v2rayN/7.0';
S.collapsed ??= {};
S.routeSets ??= {}; S.routeRules ??= []; S.routeFinal ??= 'preset'; S.privateDirect ??= true; S.routeHideOff ??= false;
S.mode ??= 'rules'; S.mtu ??= 1500; S.logLevel ??= 'warning'; S.bypassMesh ??= true; S.sniffQuic ??= false;
const R = {
  tab: 'home', sheet: [], status: UC.status(), busy: false, pinging: false, refreshing: false,
  apps: null, appFilter: '', addText: '', logText: '', q: '', proto: 'all', confirm: null, menu: null,
};
const save = () => saveState(S);

/* ---------- мелочи ---------- */
function h(tag, attrs, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs ?? {})) {
    if (v == null || v === false) continue;
    if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else if (k === 'class') el.className = v;
    else if (k === 'html') el.innerHTML = v;
    else if (k === 'value') el.value = v;
    else if (k === 'checked') el.checked = !!v;
    else el.setAttribute(k, v === true ? '' : v);
  }
  for (const c of kids.flat(Infinity)) if (c != null && c !== false) el.append(c.nodeType ? c : String(c));
  return el;
}
let toastTimer;
function toast(text) {
  const t = document.getElementById('toast');
  t.textContent = text; t.classList.add('show');
  clearTimeout(toastTimer); toastTimer = setTimeout(() => t.classList.remove('show'), 2600);
}
const safe = (fn) => async (...a) => { try { await fn(...a); } catch (e) { toast(e.message || String(e)); } finally { draw(); } };
const plain = (s) => String(s ?? '').trim() || 'Без названия';
const svg = (d, extra = '') => `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ${extra}>${d}</svg>`;
const ICONS = {
  shield: svg('<path d="M12 3l7 3v6c0 4.2-2.9 7.6-7 9-4.1-1.4-7-4.8-7-9V6z"/>'),
  shieldOn: svg('<path d="M12 3l7 3v6c0 4.2-2.9 7.6-7 9-4.1-1.4-7-4.8-7-9V6z"/><path d="M8.8 12.2l2.4 2.4 4.2-4.6"/>'),
  link: svg('<circle cx="6" cy="6" r="2.2"/><circle cx="18" cy="6" r="2.2"/><circle cx="12" cy="18" r="2.2"/><path d="M7.7 7.6l3 8.3M16.3 7.6l-3 8.3"/>'),
  server: svg('<rect x="3" y="4" width="18" height="6.5" rx="2"/><rect x="3" y="13.5" width="18" height="6.5" rx="2"/><path d="M7 7.2h.01M7 16.8h.01"/>'),
  gear: svg('<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z"/>'),
  plus: svg('<path d="M12 5v14M5 12h14"/>'),
  refresh: svg('<path d="M20 11a8 8 0 1 0-2.3 5.7"/><path d="M20 4v7h-7"/>'),
  bolt: svg('<path d="M13 3L5 13.5h6L10 21l8-10.5h-6z"/>'),
  search: svg('<circle cx="11" cy="11" r="6.5"/><path d="M20 20l-4-4"/>'),
  down: svg('<path d="M6 9l6 6 6-6"/>'),
  up: svg('<path d="M6 15l6-6 6 6"/>'),
  right: svg('<path d="M9 6l6 6-6 6"/>'),
  close: svg('<path d="M6 6l12 12M18 6L6 18"/>'),
  dots: svg('<circle cx="5" cy="12" r="1.2"/><circle cx="12" cy="12" r="1.2"/><circle cx="19" cy="12" r="1.2"/>'),
  globe: svg('<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c3 3 3 15 0 18M12 3c-3 3-3 15 0 18"/>'),
  palette: svg('<path d="M12 3a9 9 0 1 0 0 18c1.4 0 2-1 1.5-2.2-.5-1.1.3-2.3 1.5-2.3H17a4 4 0 0 0 4-4C21 6.9 17 3 12 3z"/><circle cx="7.5" cy="11" r="1"/><circle cx="10.5" cy="7.5" r="1"/><circle cx="15" cy="8" r="1"/>'),
  wifi: svg('<path d="M2.5 9a14 14 0 0 1 19 0M5.8 12.6a9.3 9.3 0 0 1 12.4 0M9 16a4.5 4.5 0 0 1 6 0"/><path d="M12 19.5h.01"/>'),
  lock: svg('<rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>'),
  info: svg('<circle cx="12" cy="12" r="9"/><path d="M12 11v5M12 8h.01"/>'),
  doc: svg('<path d="M7 3h7l4 4v14H7z"/><path d="M14 3v4h4M10 12h5M10 16h5"/>'),
  trash: svg('<path d="M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3"/>'),
  copy: svg('<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2"/>'),
  apps: svg('<rect x="4" y="4" width="6.5" height="6.5" rx="1.5"/><rect x="13.5" y="4" width="6.5" height="6.5" rx="1.5"/><rect x="4" y="13.5" width="6.5" height="6.5" rx="1.5"/><rect x="13.5" y="13.5" width="6.5" height="6.5" rx="1.5"/>'),
  route: svg('<path d="M12 21v-7M12 14c0-3-5-3-5-7M12 14c0 -3 5-3 5-7"/><path d="M5 7l2-3 2 3M15 7l2-3 2 3" />'),
  clock: svg('<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>'),
  reset: svg('<path d="M4 12a8 8 0 1 0 2.3-5.7"/><path d="M4 4v5h5"/>'),
  user: svg('<circle cx="12" cy="8" r="3.5"/><path d="M5 20c0-3.6 3.1-6 7-6s7 2.4 7 6"/>'),
  qr: svg('<rect x="4" y="4" width="6" height="6" rx="1"/><rect x="14" y="4" width="6" height="6" rx="1"/><rect x="4" y="14" width="6" height="6" rx="1"/><path d="M14 14h2v2h-2zM18 14h2M14 18h2M18 18v2"/>'),
  clip: svg('<rect x="6" y="5" width="12" height="16" rx="2"/><path d="M9 5V4a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v1"/>'),
  sort: svg('<path d="M8 5v14M8 19l-3-3M8 19l3-3M16 19V5M16 5l-3 3M16 5l3 3"/>'),
  left: svg('<path d="M15 6l-6 6 6 6"/>'),
  shuffle: svg('<path d="M4 7h4l8 10h4M4 17h4l2-2.5M14 9.5L16 7h4M18 4l2 3-2 3M18 14l2 3-2 3"/>'),
  check: svg('<path d="M5 12.5l4.5 4.5L19 7.5"/>'),
};
const icon = (n, cls = '') => h('span', { class: 'ic ' + cls, html: ICONS[n] ?? '' });
const selected = () => S.servers.find((x) => x.id === S.selectedId) ?? null;

const FLAG = /^\s*([\u{1F1E6}-\u{1F1FF}]{2})\s*/u;
function flagOf(name) { const m = FLAG.exec(String(name ?? '')); return m ? m[1] : ''; }
const bare = (name) => plain(String(name ?? '').replace(FLAG, ''));
function flagBox(name) {
  const f = flagOf(name);
  return h('div', { class: 'flag' }, f ? h('span', { class: 'emoji' }, f) : icon('server'));
}

const PROTO_NAMES = { vless: 'VLESS', vmess: 'VMess', trojan: 'Trojan', shadowsocks: 'Shadowsocks', hysteria2: 'Hysteria2', hysteria: 'Hysteria', tuic: 'TUIC', wireguard: 'WireGuard', amneziawg: 'AmneziaWG', socks: 'SOCKS', http: 'HTTP' };
const protoName = (p) => PROTO_NAMES[p] ?? String(p ?? '').toUpperCase();
function techLine(x) {
  const net = x.stream?.network ? String(x.stream.network).toUpperCase() : (UDP_PROTOCOLS.has(x.protocol) ? 'UDP' : 'TCP');
  const sec = x.stream?.security;
  const secText = sec === 'reality' ? 'REALITY' : sec === 'tls' ? 'TLS' : x.protocol === 'hysteria2' || x.protocol === 'tuic' ? 'TLS' : x.protocol === 'amneziawg' || x.protocol === 'wireguard' ? 'AMNEZIA' : '';
  return [h('span', { class: 'p', 'data-p': x.protocol }, protoName(x.protocol)), ' · ', net, secText && [' · ', h('span', { class: 'sec', 'data-s': secText }, secText)]];
}

function msView(id, srv) {
  const v = S.pings[id];
  if (v == null) return h('span', { class: 'ms' });
  if (v < 0) return h('span', { class: 'ms bad' }, h('span', { class: 'bars' }, h('i'), h('i'), h('i'), h('i')), 'n/a');
  const q = v < 80 ? 4 : v < 150 ? 3 : v < 400 ? 2 : 1;
  return h('span', { class: 'ms ' + (v < 150 ? 'good' : v < 400 ? 'mid' : 'bad') },
    h('span', { class: `bars q${q}` }, h('i'), h('i'), h('i'), h('i')), `${v} мс`);
}

/* ---------- подключение ---------- */
async function connect() {
  if (R.busy) return;
  R.busy = true; draw();
  try {
    if (R.status.running) { UC.stop(); await new Promise((r) => setTimeout(r, 600)); R.status = UC.status(); return; }
    const { config, warnings, server } = await buildConfig(S, { onLog: (t) => toast(t) });
    await UC.start(config, { appsMode: S.appsMode, apps: S.apps, serverName: plain(server.name) });
    R.status = UC.status();
    const w = warnings.filter((x) => !/TUN: нужны права/.test(x));
    toast(w.length ? w[0] : `Подключено: ${bare(server.name)}`);
  } catch (e) {
    toast(e.message || String(e));
  } finally {
    R.busy = false; draw();
  }
}

async function pingAll(list = S.servers) {
  if (R.pinging) return;
  R.pinging = true; draw();
  try {
    const queue = list.filter((x) => !UDP_PROTOCOLS.has(x.protocol));
    for (const x of list) if (UDP_PROTOCOLS.has(x.protocol)) delete S.pings[x.id];
    const work = async () => { for (let x = queue.shift(); x; x = queue.shift()) { S.pings[x.id] = await pingServer(x); draw(); } };
    await Promise.all(Array.from({ length: 6 }, work));
    save();
  } finally { R.pinging = false; draw(); }
}

async function refreshAll(quiet = false) {
  if (R.refreshing || !S.subs.length) return;
  R.refreshing = true; draw();
  let ok = 0; let last = '';
  for (const sub of S.subs) { try { await refreshSub(S, sub.id); ok++; } catch (e) { last = e.message || String(e); } }
  save(); R.refreshing = false; draw();
  if (!quiet) toast(last && !ok ? last : `Обновлено подписок: ${ok}`);
}

async function pickServer(x) {
  const was = x.id !== S.selectedId && R.status.running;
  S.selectedId = x.id; save(); draw();
  if (was) { UC.stop(); await new Promise((r) => setTimeout(r, 600)); R.status = UC.status(); await connect(); }
}

/* ---------- строительные блоки ---------- */
const sheetOpen = (id, arg) => { R.sheet.push({ id, arg }); draw(); };
const sheetBack = () => { R.sheet.pop(); draw(); };
const sheetClose = () => { R.sheet = []; draw(); };

function ask(text, ok = 'Удалить') {
  return new Promise((resolve) => { R.confirm = { text, ok, done: (v) => { R.confirm = null; draw(); resolve(v); } }; draw(); });
}

function Switch(on, onChange) {
  return h('button', { class: 'switch' + (on ? ' on' : ''), role: 'switch', 'aria-checked': on ? 'true' : 'false', onclick: () => onChange(!on) }, h('i'));
}
function Row({ ic, tone, title, sub, value, chevron, onclick, right }) {
  return h('div', { class: 'row' + (onclick ? ' tap' : ''), onclick },
    ic && h('div', { class: 'ico ' + (tone ?? '') }, icon(ic)),
    h('div', { class: 'grow' }, h('div', { class: 'title' }, title), sub && h('div', { class: 'hint' }, sub)),
    value != null && h('div', { class: 'val' }, value),
    right,
    chevron && icon('right', 'chev'));
}
const Section = (label, ...kids) => [label && h('div', { class: 'sec-label' }, label), h('div', { class: 'group' }, kids)];
const Seg = (items, cur, set) => h('div', { class: 'seg' }, items.map(([id, label]) => h('button', { class: cur === id ? 'on' : '', onclick: () => set(id) }, label)));
const toggleRow = (ic, tone, title, sub, key, after) => Row({ ic, tone, title, sub, right: Switch(!!S[key], (v) => { S[key] = v; save(); after?.(v); draw(); }) });

function sortList(list) {
  if (S.sort === 'ping') return [...list].sort((a, b) => ((S.pings[a.id] ?? 1e9) < 0 ? 1e9 : (S.pings[a.id] ?? 1e9)) - ((S.pings[b.id] ?? 1e9) < 0 ? 1e9 : (S.pings[b.id] ?? 1e9)));
  if (S.sort === 'name') return [...list].sort((a, b) => bare(a.name).localeCompare(bare(b.name)));
  return list;
}
const filtered = (list) => {
  const q = R.q.trim().toLowerCase();
  return list.filter((x) => (R.proto === 'all' || x.protocol === R.proto) && (!q || String(x.name).toLowerCase().includes(q) || String(x.address).toLowerCase().includes(q)));
};

function serverRow(x) {
  return h('div', { class: 'srv' + (x.id === S.selectedId ? ' sel' : ''), onclick: safe(() => pickServer(x)) },
    flagBox(x.name),
    h('div', { class: 'grow' }, h('div', { class: 'name' }, bare(x.name)), h('div', { class: 'tech' }, techLine(x))),
    msView(x.id, x),
    !x.subId && h('button', { class: 'mini danger', 'aria-label': 'Удалить', onclick: async (e) => { e.stopPropagation(); if (await ask(`Удалить «${bare(x.name)}»?`)) { removeServer(S, x.id); save(); draw(); } }, html: ICONS.trash }));
}

function subCard(sub, list) {
  const open = !S.collapsed[sub.id];
  const info = sub.userinfo;
  const used = info ? (info.upload ?? 0) + (info.download ?? 0) : 0;
  const pct = info?.total ? Math.min(100, (used / info.total) * 100) : 0;
  const days = info?.expire ? Math.ceil((info.expire * 1000 - Date.now()) / 86400000) : null;
  const when = sub.updatedAt ? new Date(sub.updatedAt).toLocaleString('ru-RU', { day: '2-digit', month: '2-digit', year: '2-digit', hour: '2-digit', minute: '2-digit' }) : '';
  const rows = filtered(sortList(list));
  return h('div', { class: 'subcard' },
    h('div', { class: 'subhead' },
      h('button', { class: 'fold', onclick: () => { S.collapsed[sub.id] = open; save(); draw(); }, html: open ? ICONS.down : ICONS.right }),
      h('div', { class: 'subname', onclick: () => { S.collapsed[sub.id] = open; save(); draw(); } }, plain(sub.name)),
      h('button', { class: 'round', 'aria-label': 'Обновить', onclick: safe(async () => { const n = await refreshSub(S, sub.id); save(); toast(`Обновлено: ${n} серверов`); }), html: ICONS.refresh }),
      h('button', { class: 'round', 'aria-label': 'Проверить', onclick: () => pingAll(list), html: ICONS.bolt }),
      h('button', { class: 'round', 'aria-label': 'Ещё', onclick: () => { R.menu = sub.id; draw(); }, html: ICONS.dots })),
    open && h('div', { class: 'subbody' },
      (info?.total || days != null) && h('div', { class: 'usage' },
        h('span', { class: 'hint' }, days != null ? (days > 0 ? `Осталось ${days} дн.` : 'Срок истёк') : '∞'),
        h('div', { class: 'bar' }, h('i', { style: `width:${pct || 100}%` })),
        h('span', { class: 'hint' }, trafficLine({ ...info, expire: 0 }) || '∞')),
      !info?.total && days == null && used > 0 && h('div', { class: 'usage' }, h('span', { class: 'hint' }, trafficLine(info))),
      sub.announce && h('div', { class: 'announce' }, sub.announce),
      h('div', { class: 'stamp' }, [when, `${list.length}`].filter(Boolean).join(' · ')),
      rows.length ? rows.map(serverRow) : h('div', { class: 'hint pad' }, 'Ничего не найдено')));
}

/* ---------- вкладки ---------- */
function tabHome() {
  const on = !!R.status.running;
  const srv = selected();
  const sub = srv?.subId ? S.subs.find((x) => x.id === srv.subId) : null;
  const list = sub ? S.servers.filter((x) => x.subId === sub.id) : [];
  const preset = PRESETS.find((p) => p.id === S.profileId)?.name ?? 'Стандартный';
  const appsText = S.appsMode === 'all' ? 'Все' : S.appsMode === 'only' ? `Только ${S.apps.length}` : `Кроме ${S.apps.length}`;
  const st = R.status;
  return [
    h('div', { class: 'top' }, h('div', { class: 'brand' }, 'UNICONNECT', h('small', {}, `v${UC.version().app || ''}`)),
      h('button', { class: 'round big', 'aria-label': 'Добавить', onclick: () => sheetOpen('add'), html: ICONS.plus })),
    h('div', { class: 'stats' },
      h('div', {}, h('small', {}, 'Маршруты'), h('b', {}, preset)),
      h('div', { class: 'center' }, h('small', {}, 'Время'), h('b', { id: 'uptime' }, uptime())),
      h('div', { onclick: () => { R.tab = 'apps'; draw(); } }, h('small', {}, 'Приложения'), h('b', {}, appsText))),
    h('div', { class: 'power-wrap' },
      h('div', { class: 'rings' + (on ? ' on' : '') + (R.busy ? ' busy' : '') }, h('i'), h('i'), h('i')),
      h('button', { class: 'power' + (on ? ' on' : '') + (R.busy ? ' busy' : ''), onclick: connect, 'aria-label': on ? 'Отключить' : 'Подключить', html: on ? ICONS.shieldOn : ICONS.shield })),
    h('div', { class: 'state' + (on ? ' on' : '') }, R.busy ? (on ? 'Отключаю…' : 'Подключаю…') : on ? 'Подключено' : 'Не подключено'),
    srv ? h('div', { class: 'picked', onclick: () => { R.tab = 'servers'; draw(); } }, flagOf(srv.name) && h('span', { class: 'emoji' }, flagOf(srv.name)), h('span', { class: 'accent' }, bare(srv.name)))
      : h('button', { class: 'cta', onclick: () => sheetOpen('add') }, 'Добавить сервер или подписку'),
    srv && h('div', { class: 'badge-row' }, h('span', { class: 'badge' }, techLine(srv))),
    st.error && !on && h('div', { class: 'err' }, st.error),
    h('div', { class: 'checkrow' },
      h('button', { class: 'link', disabled: !srv, onclick: safe(async () => { const ms = await pingServer(srv); S.pings[srv.id] = ms; save(); toast(ms < 0 ? 'Сервер не отвечает' : `Отклик сервера: ${ms} мс`); }) }, 'Проверить'),
      h('span', { class: 'hint' }, `Ядро ${UC.version().core || '—'}`)),
    srv && sub && [h('div', { class: 'sec-label' }, 'ТЕКУЩИЙ ПРОВАЙДЕР'), subCard(sub, list)],
    srv && !sub && [h('div', { class: 'sec-label' }, 'ТЕКУЩИЙ СЕРВЕР'), h('div', { class: 'subcard' }, h('div', { class: 'subbody' }, serverRow(srv)))],
    on && h('div', { class: 'hint center-text' }, 'Чтобы применить новые настройки, отключитесь и подключитесь снова.'),
  ];
}

function tabServers() {
  const protos = ['all', ...new Set(S.servers.map((x) => x.protocol))];
  const manual = S.servers.filter((x) => !x.subId);
  const allClosed = S.subs.every((s) => S.collapsed[s.id]);
  const search = h('input', { type: 'search', placeholder: 'Поиск серверов…', value: R.q, oninput: (e) => { R.q = e.target.value; drawSoon(); } });
  return [
    h('div', { class: 'top' },
      h('div', {}, h('h1', {}, 'Сервера'), h('div', { class: 'hint' }, `Серверов: ${S.servers.length} · подписок: ${S.subs.length}`)),
      h('div', { class: 'tools' },
        h('button', { class: 'round big', 'aria-label': 'Сортировка', onclick: () => { S.sort = S.sort === 'none' ? 'ping' : S.sort === 'ping' ? 'name' : 'none'; save(); toast(S.sort === 'ping' ? 'По пингу' : S.sort === 'name' ? 'По имени' : 'Без сортировки'); draw(); }, html: ICONS.sort }),
        h('button', { class: 'round big' + (R.refreshing ? ' spin' : ''), 'aria-label': 'Обновить всё', onclick: () => refreshAll(), html: ICONS.refresh }),
        h('button', { class: 'round big' + (R.pinging ? ' spin' : ''), 'aria-label': 'Проверить всё', onclick: () => pingAll(), html: ICONS.bolt }),
        h('button', { class: 'round big accent', 'aria-label': 'Добавить', onclick: () => sheetOpen('add'), html: ICONS.plus }))),
    h('div', { class: 'search' }, icon('search'), search),
    protos.length > 2 && h('div', { class: 'chips' }, protos.map((p) => h('button', { class: R.proto === p ? 'on' : '', onclick: () => { R.proto = p; draw(); } }, p === 'all' ? 'Все' : protoName(p)))),
    S.subs.length > 0 && h('button', { class: 'collapse', onclick: () => { for (const s of S.subs) S.collapsed[s.id] = !allClosed; save(); draw(); } }, icon(allClosed ? 'down' : 'up'), allClosed ? 'Развернуть все' : 'Свернуть все'),
    !S.servers.length && h('div', { class: 'empty' }, icon('server'), h('div', {}, 'Серверов пока нет'), h('div', { class: 'hint' }, 'Добавьте ссылку подписки или ключ сервера'), h('button', { class: 'cta', onclick: () => sheetOpen('add') }, 'Добавить')),
    S.subs.map((sub) => subCard(sub, S.servers.filter((x) => x.subId === sub.id))),
    manual.length > 0 && h('div', { class: 'subcard' }, h('div', { class: 'subhead' }, h('div', { class: 'subname static' }, 'Свои серверы')), h('div', { class: 'subbody' }, filtered(sortList(manual)).map(serverRow))),
  ];
}

function tabApps() {
  const n = S.apps.length;
  return [
    h('div', { class: 'top' }, h('div', {}, h('h1', {}, 'Приложения'), h('div', { class: 'hint' }, S.appsMode === 'all' ? 'Все приложения идут через VPN' : `Выбрано приложений: ${n}`))),
    sheetApps(),
  ];
}

function tabSettings() {
  const v = UC.version();
  const preset = PRESETS.find((p) => p.id === S.profileId)?.name ?? 'Стандартный';
  const nRoute = Object.keys(S.routeSets).length + S.routeRules.filter((r) => !r.off).length;
  const dnsText = S.dnsRemote || S.dnsLocal ? 'Свой' : 'Профиль';
  return [
    h('div', { class: 'top' }, h('h1', {}, 'Настройки')),
    Section(null, Row({ ic: 'palette', tone: 'lime', title: 'Оформление', value: THEMES[S.theme]?.name, chevron: true, onclick: () => sheetOpen('look') })),
    Section('МАРШРУТИЗАЦИЯ',
      Row({ ic: 'route', tone: 'green', title: 'Правила перенаправления', sub: 'Сервисы, личные правила, GeoSite / GeoIP', value: nRoute ? `${nRoute} акт.` : preset, chevron: true, onclick: () => sheetOpen('routing') }),
      Row({ ic: 'globe', tone: 'lime', title: 'DNS', value: dnsText, chevron: true, onclick: () => sheetOpen('dns') })),
    Section('СОЕДИНЕНИЕ',
      Row({ ic: 'wifi', tone: 'lime', title: 'Соединение', sub: 'Автоподключение, аварийное отключение', chevron: true, onclick: () => sheetOpen('conn') }),
      Row({ ic: 'lock', tone: 'green', title: 'Туннель', sub: 'Режим, тип IP, MTU, журнал', value: S.mode === 'global' ? 'Весь трафик' : 'По правилам', chevron: true, onclick: () => sheetOpen('tunnel') })),
    Section('ПРОВАЙДЕРЫ', Row({ ic: 'refresh', tone: 'green', title: 'Настройки провайдеров', sub: 'Обновление, User-Agent, сортировка', value: S.autoUpdate ? `${S.updateHours} ч` : 'Выкл.', chevron: true, onclick: () => sheetOpen('subs') })),
    Section('ДАННЫЕ', Row({ ic: 'copy', tone: 'amber', title: 'Резервная копия', sub: 'Перенести настройки на другое устройство', chevron: true, onclick: () => sheetOpen('backup') })),
    Section('ПРИЛОЖЕНИЕ',
      Row({ ic: 'info', tone: 'lime', title: 'Версия', sub: 'Android', value: h('span', { class: 'mono lime' }, v.app || '—') }),
      Row({ ic: 'info', tone: 'lime', title: 'О приложении', value: 'UniConnect', chevron: true, onclick: () => sheetOpen('about') }),
      Row({ ic: 'doc', tone: 'green', title: 'Журнал ядра', value: '', chevron: true, onclick: () => { R.logText = UC.log() || 'Журнал пуст.'; sheetOpen('log'); } })),
    h('button', { class: 'danger-btn', onclick: async () => { if (await ask('Сбросить все серверы, подписки и настройки?', 'Сбросить')) { UC.save({}); location.reload(); } } }, 'Сбросить настройки'),
  ];
}

/* ---------- шторки ---------- */
const THEMES = {
  green: { name: 'Зелёная', c: '#b6dc4a' }, purple: { name: 'Фиолетовая', c: '#a78bfa' },
  blue: { name: 'Синяя', c: '#5ab0ff' }, orange: { name: 'Оранжевая', c: '#ffb35a' },
};
const SHEETS = {
  add: { title: 'Добавить', sub: 'Подписка или ключи серверов', ic: 'plus', body: sheetAdd },
  look: { title: 'Оформление', sub: 'Цвет интерфейса', ic: 'palette', body: sheetLook },
  conn: { title: 'Соединение', sub: 'Автоподключение', ic: 'wifi', body: sheetConn },
  tunnel: { title: 'Туннель', sub: 'Режим, MTU, журнал', ic: 'lock', body: sheetTunnel },
  subs: { title: 'Провайдеры', sub: 'Настройки обновления', ic: 'refresh', body: sheetSubs },
  routing: { title: 'Маршрутизация', sub: 'Правила перенаправления', ic: 'route', body: sheetRouting },
  rule: { title: 'Правило', sub: 'Домены, IP или гео-списки', ic: 'route', body: sheetRule },
  pick: { title: 'Куда отправить', sub: 'Действие для трафика', ic: 'shuffle', body: sheetPick },
  preset: { title: 'Базовый профиль', sub: 'Что идёт напрямую, а что через VPN', ic: 'lock', body: sheetPreset },
  dns: { title: 'DNS', sub: 'Удалённый и локальный', ic: 'globe', body: sheetDns },
  backup: { title: 'Резервная копия', sub: 'Перенос настроек', ic: 'copy', body: sheetBackup },
  about: { title: 'О приложении', sub: 'UniConnect', ic: 'info', body: sheetAbout },
  log: { title: 'Журнал ядра', sub: 'Для поиска ошибок', ic: 'doc', body: sheetLog },
};

function sheetAdd() {
  const area = h('textarea', { placeholder: 'Ссылка подписки (https://…) или ключи серверов: vless://, vmess://, trojan://, ss://, hysteria2://, tuic://, wireguard://, vpn:// (Amnezia)…', oninput: (e) => { R.addText = e.target.value; } }, R.addText);
  const add = safe(async (text) => {
    const r = await addFromText(S, text);
    save(); R.addText = '';
    toast(r.kind === 'sub' ? (r.again ? `Подписка уже была, обновил: ${r.count} серверов` : `Подписка добавлена: ${r.count} серверов`) : `Добавлено серверов: ${r.count}`);
    R.sheet = []; R.tab = 'servers';
  });
  return [
    h('div', { class: 'card pad' }, area),
    h('div', { class: 'actions' },
      h('button', { class: 'cta', onclick: () => add(area.value) }, 'Добавить'),
      h('button', { class: 'ghost', onclick: () => { const t = UC.clipboard(); if (!t) { toast('Буфер обмена пуст'); return; } add(t); } }, icon('clip'), 'Из буфера обмена'),
      h('button', { class: 'ghost', onclick: safe(async () => { const r = await UC.qrFromImage(); if (r?.text) await add(r.text); }) }, icon('qr'), 'QR-код из картинки')),
    h('div', { class: 'hint pad' }, 'Подписки поддерживаются в любом формате: ссылки, base64, Clash/mihomo, JSON Xray и sing-box, конфиги WireGuard/AmneziaWG. Одна и та же подписка второй раз не добавляется.'),
  ];
}
function sheetLook() {
  return Section(null, Object.entries(THEMES).map(([id, t]) => Row({
    title: t.name, onclick: () => { S.theme = id; save(); draw(); },
    right: h('span', { class: 'swatch', style: `background:${t.c}` }, S.theme === id && icon('check')),
  })));
}
function sheetConn() {
  return [
    Section('Соединение',
      toggleRow('bolt', 'lime', 'Автоподключение', 'Подключаться при запуске приложения', 'autoConnect'),
      Row({ ic: 'info', tone: 'amber', title: 'Аварийное отключение', sub: 'Чтобы интернет не работал без VPN: Настройки Android → Сеть → VPN → UniConnect → «Всегда включённый VPN» и «Блокировать соединения без VPN».' })),
  ];
}
const TARGET_BASE = [['block', 'Блокировать', 'Соединение отклоняется'], ['direct', 'Напрямую', 'Мимо VPN'], ['proxy', 'Текущий сервер', 'Через выбранный сервер'], ['auto', 'Автовыбор', 'Сервер с лучшим пингом']];
function targetName(t) {
  if (!t) return 'Как в профиле';
  const b = TARGET_BASE.find((x) => x[0] === t); if (b) return b[1];
  const sv = S.servers.find((x) => x.id === t); return sv ? bare(sv.name) : 'Сервер удалён';
}
const targetTone = (t) => (!t ? 'none' : ['block', 'direct', 'proxy', 'auto'].includes(t) ? t : 'server');
const TargetTag = (t) => h('span', { class: 'ttag t-' + targetTone(t) }, targetName(t));
function pickTarget(title, cur, set, withDefault = true) { R.pickArg = { title, cur, set, withDefault }; sheetOpen('pick'); }
function sheetPick() {
  const p = R.pickArg; if (!p) return null;
  const opt = (v, name, sub) => h('div', { class: 'row tap', onclick: () => { p.set(v); save(); sheetBack(); } },
    h('div', { class: 'grow' }, h('div', { class: 'title' }, name), sub && h('div', { class: 'hint' }, sub)),
    (p.cur || '') === v && icon('check', 'okc'));
  return [
    h('div', { class: 'hint pad' }, p.title),
    Section(null, p.withDefault && opt('', 'Как в профиле', 'Решает базовый профиль'), TARGET_BASE.map(([v, n, d]) => opt(v, n, d))),
    S.servers.length > 0 && Section('ЧЕРЕЗ КОНКРЕТНЫЙ СЕРВЕР', S.servers.map((x) => opt(x.id, bare(x.name), protoName(x.protocol)))),
  ];
}
function sheetPreset() {
  return Section(null, PRESETS.map((p) => h('div', { class: 'preset' + (p.id === S.profileId ? ' on' : ''), onclick: () => { S.profileId = p.id; save(); draw(); } },
    h('div', { class: 'title' }, p.name), h('div', { class: 'hint' }, p.hint))));
}
function ruleSummary(r) { const v = String(r.value ?? '').split(/[\s,;]+/).filter(Boolean); return v.length ? v.slice(0, 2).join(', ') + (v.length > 2 ? ` и ещё ${v.length - 2}` : '') : 'пусто'; }
function sheetRouting() {
  const preset = PRESETS.find((p) => p.id === S.profileId)?.name ?? 'Стандартный';
  const nSets = Object.keys(S.routeSets).length;
  const hide = S.routeHideOff;
  const setRow = (it) => {
    const cur = S.routeSets[it.id] ?? '';
    return h('div', { class: 'row tap svc', onclick: () => pickTarget(it.name, cur, (v) => { if (v) S.routeSets[it.id] = v; else delete S.routeSets[it.id]; }) },
      h('div', { class: 'svc-ico' }, it.icon), h('div', { class: 'grow' }, h('div', { class: 'title' }, it.name)), TargetTag(cur));
  };
  return [
    h('div', { class: 'hint pad' }, 'Как в Karing: для каждого сервиса выберите, куда слать его трафик — напрямую, через VPN, через конкретный сервер или блокировать. Личные правила важнее сервисов, сервисы важнее базового профиля.'),
    Section('ОСНОВА',
      Row({ ic: 'lock', tone: 'green', title: 'Базовый профиль', value: preset, chevron: true, onclick: () => sheetOpen('preset') }),
      h('div', { class: 'pad' }, h('div', { class: 'hint' }, 'Всё остальное (финальное правило)'), Seg([['preset', 'Как в профиле'], ['proxy', 'Через VPN'], ['direct', 'Напрямую']], S.routeFinal, (id) => { S.routeFinal = id; save(); draw(); })),
      Row({ ic: 'wifi', tone: 'lime', title: 'Частные сети напрямую', sub: 'Домашний роутер, принтер, 192.168.x.x', right: Switch(S.privateDirect, (v) => { S.privateDirect = v; save(); draw(); }) })),
    h('div', { class: 'sec-row' }, h('div', { class: 'sec-label' }, 'ЛИЧНЫЕ ПРАВИЛА'),
      h('button', { class: 'link', onclick: () => { R.draft = { id: Math.random().toString(36).slice(2, 8), name: '', kind: 'domain', value: '', target: 'proxy', off: false, isNew: true }; sheetOpen('rule'); } }, '+ Добавить')),
    S.routeRules.length ? Section(null, S.routeRules.map((r) => h('div', { class: 'row tap' + (r.off ? ' dim' : ''), onclick: () => { R.draft = { ...r }; sheetOpen('rule'); } },
      h('div', { class: 'grow' }, h('div', { class: 'title' }, r.name || ruleSummary(r)), h('div', { class: 'hint' }, `${RULE_KINDS.find((k) => k[0] === r.kind)?.[1] ?? ''}: ${ruleSummary(r)}`)),
      TargetTag(r.target), Switch(!r.off, (v) => { r.off = !v; save(); draw(); }))))
      : h('div', { class: 'hint pad' }, 'Нет правил. Добавьте домен, IP-подсеть или гео-список (GeoSite / GeoIP) и выберите действие.'),
    h('div', { class: 'sec-row' }, h('div', { class: 'sec-label' }, 'СЕРВИСЫ'),
      h('div', { class: 'inl' }, h('span', { class: 'hint' }, 'Скрыть неактивные'), Switch(hide, (v) => { S.routeHideOff = v; save(); draw(); }))),
    ...ROUTE_GROUPS.map((g) => {
      const items = g.items.filter((it) => !hide || S.routeSets[it.id]);
      return items.length ? [h('div', { class: 'sec-label' }, `${g.icon} ${g.name}`), h('div', { class: 'group' }, items.map(setRow))] : null;
    }),
    hide && !nSets && h('div', { class: 'hint pad' }, 'Пока ничего не выбрано.'),
    (nSets > 0 || S.routeRules.length > 0) && h('button', { class: 'danger-btn', onclick: async () => { if (await ask('Сбросить все правила и сервисы?', 'Сбросить')) { S.routeSets = {}; S.routeRules = []; S.routeFinal = 'preset'; save(); draw(); } } }, 'Сбросить маршрутизацию'),
    h('div', { class: 'hint pad' }, 'Применяется при следующем подключении. GeoSite/GeoIP-списки скачиваются при подключении.'),
  ];
}
function sheetRule() {
  const d = R.draft; if (!d) return null;
  const kind = RULE_KINDS.find((k) => k[0] === d.kind) ?? RULE_KINDS[0];
  const done = () => {
    if (!String(d.value).trim()) { toast('Укажите, что именно перенаправлять'); return; }
    const { isNew, ...rule } = d;
    const i = S.routeRules.findIndex((x) => x.id === rule.id);
    if (i >= 0) S.routeRules[i] = rule; else S.routeRules.push(rule);
    save(); R.draft = null; sheetBack();
  };
  return [
    h('div', { class: 'card pad' }, h('input', { type: 'text', placeholder: 'Название (необязательно)', value: d.name, oninput: (e) => { d.name = e.target.value; } })),
    Section('ТИП', h('div', { class: 'pad' }, h('div', { class: 'chips wrap' }, RULE_KINDS.map(([id, label]) => h('button', { class: d.kind === id ? 'on' : '', onclick: () => { d.kind = id; draw(); } }, label))))),
    h('div', { class: 'card pad' }, h('textarea', { placeholder: `Например: ${kind[2]}`, oninput: (e) => { d.value = e.target.value; } }, d.value),
      h('div', { class: 'hint' }, 'Можно несколько — через пробел, запятую или с новой строки. Совпадение по любому из них (ИЛИ).')),
    Section('ДЕЙСТВИЕ', Row({ title: 'Куда отправить', value: TargetTag(d.target), chevron: true, onclick: () => pickTarget('Для этого правила', d.target, (v) => { d.target = v || 'proxy'; }, false) })),
    h('div', { class: 'actions' }, h('button', { class: 'cta', onclick: done }, 'Сохранить'),
      !d.isNew && h('button', { class: 'ghost danger', onclick: () => { S.routeRules = S.routeRules.filter((x) => x.id !== d.id); save(); R.draft = null; sheetBack(); } }, icon('trash'), 'Удалить правило')),
  ];
}
function sheetDns() {
  const one = (key, def, title) => {
    const cur = S[key] ?? { type: def[0][0], address: def[0][1] };
    return [
      Section(title, def.map(([type, address, name]) => Row({ title: name, sub: address, onclick: () => { S[key] = { type, address }; save(); draw(); },
        right: cur.address === address ? icon('check', 'okc') : null })),
      h('div', { class: 'pad' }, h('div', { class: 'hint' }, 'Свой адрес'),
        h('input', { type: 'text', class: 'mono', placeholder: key === 'dnsRemote' ? 'https://…/dns-query' : '8.8.8.8', value: def.some((x) => x[1] === cur.address) ? '' : cur.address,
          onchange: (e) => { const a = e.target.value.trim(); if (a) { S[key] = { type: key === 'dnsRemote' ? 'DoH' : 'DoU', address: a }; save(); draw(); } } }))),
    ];
  };
  return [
    h('div', { class: 'hint pad' }, 'Удалённый DNS отвечает за зарубежные сайты (идёт через VPN), локальный — за сайты, которые открываются напрямую. По умолчанию их выбирает профиль.'),
    ...one('dnsRemote', DNS_PRESETS.remote, 'УДАЛЁННЫЙ DNS'), ...one('dnsLocal', DNS_PRESETS.local, 'ЛОКАЛЬНЫЙ DNS'),
    (S.dnsRemote || S.dnsLocal) && h('button', { class: 'ghost wide', onclick: () => { delete S.dnsRemote; delete S.dnsLocal; save(); draw(); } }, icon('reset'), 'Вернуть DNS профиля'),
  ];
}
function sheetTunnel() {
  return [
    Section('РЕЖИМ', h('div', { class: 'pad' }, Seg([['rules', 'По правилам'], ['global', 'Весь трафик через VPN']], S.mode, (id) => { S.mode = id; save(); draw(); }),
      h('div', { class: 'hint' }, S.mode === 'global' ? 'Правила маршрутизации не применяются — всё идёт через сервер.' : 'Трафик делится по правилам маршрутизации.'))),
    Section('ТИП IP', h('div', { class: 'pad' }, Seg([['prefer4', 'Сначала IPv4'], ['ipv4', 'Только IPv4'], ['prefer6', 'Сначала IPv6']], S.ipType, (id) => { S.ipType = id; save(); draw(); }))),
    Section('ТУННЕЛЬ',
      h('div', { class: 'pad' }, h('div', { class: 'hint' }, 'MTU'), Seg([[1280, '1280'], [1400, '1400'], [1500, '1500']], S.mtu, (id) => { S.mtu = id; save(); draw(); }),
        h('div', { class: 'hint' }, 'Если сайты зависают на мобильной сети — попробуйте 1280.')),
      toggleRow('wifi', 'lime', 'Локальные сети напрямую', 'Мультикаст, Tailscale, VPN-сети соседей', 'bypassMesh'),
      toggleRow('bolt', 'green', 'Определять QUIC', 'Точнее маршрутизация HTTP/3, чуть больше нагрузка', 'sniffQuic')),
    Section('ЖУРНАЛ', h('div', { class: 'pad' }, Seg([['error', 'Ошибки'], ['warning', 'Важное'], ['info', 'Подробно'], ['debug', 'Отладка']], S.logLevel, (id) => { S.logLevel = id; save(); draw(); }))),
    h('div', { class: 'hint pad' }, 'Изменения применяются при следующем подключении.'),
  ];
}
const BACKUP_KEYS = ['theme', 'autoConnect', 'autoUpdate', 'updateOnOpen', 'updateHours', 'sort', 'userAgent', 'profileId', 'appsMode', 'apps', 'ipType', 'routeSets', 'routeRules', 'routeFinal', 'privateDirect', 'routeHideOff', 'mode', 'mtu', 'logLevel', 'bypassMesh', 'sniffQuic', 'dnsRemote', 'dnsLocal'];
function sheetBackup() {
  return [
    h('div', { class: 'hint pad' }, 'Копия содержит только настройки (маршрутизация, DNS, приложения). Серверы и подписки не включаются — в них ваши личные ключи.'),
    h('div', { class: 'actions' },
      h('button', { class: 'cta', onclick: () => { const o = { kind: 'uniconnect-android-settings', v: 1 }; for (const k of BACKUP_KEYS) if (S[k] !== undefined) o[k] = S[k]; UC.copy(JSON.stringify(o)); toast('Настройки скопированы в буфер'); } }, icon('copy'), 'Скопировать настройки'),
      h('button', { class: 'ghost', onclick: () => {
        try {
          const o = JSON.parse(UC.clipboard() || '{}');
          if (o.kind !== 'uniconnect-android-settings') throw new Error('В буфере нет копии настроек');
          for (const k of BACKUP_KEYS) if (o[k] !== undefined) S[k] = o[k];
          save(); toast('Настройки восстановлены'); draw();
        } catch (e) { toast(e.message || 'Не удалось прочитать буфер'); }
      } }, icon('clip'), 'Вставить из буфера')),
  ];
}
function sheetSubs() {
  const UAS = [['v2rayN/7.0', 'v2rayN'], ['clash-verge/v2.0', 'Clash Verge'], ['Happ/3.0', 'Happ'], ['sing-box', 'sing-box'], ['Hiddify/2.0', 'Hiddify']];
  const HOURS = [1, 3, 6, 12, 24];
  return [
    Section('Обновление',
      toggleRow('refresh', 'green', 'Авто обновления', 'Обновлять провайдеры автоматически', 'autoUpdate'),
      S.autoUpdate && h('div', { class: 'pad' }, h('div', { class: 'hint' }, 'Интервал'), Seg(HOURS.map((x) => [x, `${x} ч`]), S.updateHours, (x) => { S.updateHours = x; save(); draw(); })),
      toggleRow('bolt', 'green', 'Обновить при открытии', 'Обновлять провайдеры при запуске', 'updateOnOpen')),
    Section('Сеть', h('div', { class: 'pad' },
      h('div', { class: 'hint' }, 'User-Agent при загрузке подписки'),
      h('div', { class: 'chips wrap' }, UAS.map(([ua, label]) => h('button', { class: S.userAgent === ua ? 'on' : '', onclick: () => { S.userAgent = ua; save(); draw(); } }, label))),
      h('input', { type: 'text', class: 'mono', value: S.userAgent, onchange: (e) => { S.userAgent = e.target.value.trim() || 'v2rayN/7.0'; save(); draw(); } }),
      h('div', { class: 'hint' }, 'Некоторые провайдеры отдают разный набор серверов в зависимости от User-Agent. Если в подписке мало серверов, попробуйте другой.'))),
    Section('Список серверов', h('div', { class: 'pad' }, Seg([['none', 'Нет'], ['ping', 'По пингу'], ['name', 'По имени']], S.sort, (id) => { S.sort = id; save(); draw(); }))),
  ];
}
function sheetApps() {
  if (!R.apps) {
    UC.apps().then((list) => { R.apps = list ?? []; draw(); }).catch((e) => { R.apps = []; toast(e.message); draw(); });
  }
  const chosen = new Set(S.apps);
  const q = R.appFilter.toLowerCase();
  const list = (R.apps ?? []).filter((a) => !q || a.label.toLowerCase().includes(q) || a.pkg.toLowerCase().includes(q))
    .sort((a, b) => (chosen.has(b.pkg) - chosen.has(a.pkg)) || a.label.localeCompare(b.label));
  return [
    h('div', { class: 'pad' }, Seg([['all', 'Все через VPN'], ['only', 'Только выбранные'], ['except', 'Все, кроме выбранных']], S.appsMode, (id) => { S.appsMode = id; save(); draw(); })),
    h('div', { class: 'hint pad' }, S.appsMode === 'all' ? 'Через VPN идут все приложения. Российские сайты при этом идут напрямую по правилам маршрутизации.'
      : S.appsMode === 'only' ? 'Через VPN идут только отмеченные приложения, остальные — напрямую.' : 'Отмеченные приложения идут напрямую, остальные — через VPN.'),
    S.appsMode !== 'all' && h('div', { class: 'search' }, icon('search'), h('input', { type: 'search', placeholder: 'Поиск приложения', value: R.appFilter, oninput: (e) => { R.appFilter = e.target.value; drawSoon(); } })),
    S.appsMode !== 'all' && h('div', { class: 'group' }, !R.apps ? h('div', { class: 'hint pad' }, h('span', { class: 'spinner' }), ' Загружаю список…')
      : list.map((a) => h('label', { class: 'row app' },
        h('input', { type: 'checkbox', checked: chosen.has(a.pkg), onchange: (e) => { S.apps = e.target.checked ? [...new Set([...S.apps, a.pkg])] : S.apps.filter((p) => p !== a.pkg); save(); } }),
        h('div', { class: 'avatar' }, (a.label || '?').trim().charAt(0).toUpperCase()),
        h('div', { class: 'grow' }, h('div', { class: 'title' }, a.label), h('div', { class: 'hint' }, a.pkg))))),
  ];
}
function sheetAbout() {
  const v = UC.version();
  const hw = S.hwid ?? '—';
  return [
    Section('ИНФОРМАЦИЯ',
      Row({ title: 'Версия приложения', value: v.app || '—' }),
      Row({ title: 'Ядро UniConnect Core', value: v.core || '—' })),
    Section('УСТРОЙСТВО',
      Row({ title: 'Версия Android', value: v.android || '—' }),
      Row({ title: 'Модель', value: v.model || '—' }),
      Row({ title: 'HWID', value: h('span', { class: 'mono small' }, hw), onclick: () => { UC.copy(hw); toast('Скопировано'); }, right: icon('copy', 'chev') })),
    h('div', { class: 'hint pad center-text' }, 'Это приложение — только инструмент для прокси. Мы не собираем личные данные и не предоставляем услуги прокси.'),
    h('div', { class: 'hint pad center-text' }, 'github.com/parewes/UniConnect'),
  ];
}
function sheetLog() {
  return [
    h('div', { class: 'actions row2' },
      h('button', { class: 'ghost', onclick: () => { R.logText = UC.log() || 'Журнал пуст.'; draw(); } }, icon('refresh'), 'Обновить'),
      h('button', { class: 'ghost', onclick: () => { UC.copy(R.logText); toast('Скопировано'); } }, icon('copy'), 'Копировать')),
    h('div', { class: 'log' }, R.logText),
  ];
}

function renderSheet() {
  const top = R.sheet[R.sheet.length - 1];
  const def = top && SHEETS[top.id];
  if (!def) return null;
  return h('div', { class: 'overlay', onclick: (e) => { if (e.target.classList.contains('overlay')) sheetClose(); } },
    h('div', { class: 'sheet' },
      h('div', { class: 'grab' }),
      h('div', { class: 'sheet-head' },
        R.sheet.length > 1 ? h('button', { class: 'round big', 'aria-label': 'Назад', onclick: sheetBack, html: ICONS.left }) : h('div', { class: 'big-ico' }, icon(def.ic)),
        h('div', { class: 'grow' }, h('div', { class: 'sheet-title' }, def.title), h('div', { class: 'hint' }, def.sub)),
        h('button', { class: 'round big', 'aria-label': 'Закрыть', onclick: sheetClose, html: ICONS.close })),
      h('div', { class: 'sheet-body' }, def.body())));
}
function renderMenu() {
  const sub = S.subs.find((x) => x.id === R.menu);
  if (!sub) return null;
  const list = S.servers.filter((x) => x.subId === sub.id);
  const act = (fn) => () => { R.menu = null; draw(); fn(); };
  return h('div', { class: 'overlay center', onclick: (e) => { if (e.target.classList.contains('overlay')) { R.menu = null; draw(); } } },
    h('div', { class: 'dialog' },
      h('div', { class: 'dlg-title' }, plain(sub.name)),
      h('button', { class: 'dlg-item', onclick: act(safe(async () => { const n = await refreshSub(S, sub.id); save(); toast(`Обновлено: ${n} серверов`); })) }, icon('refresh'), 'Обновить'),
      h('button', { class: 'dlg-item', onclick: act(() => pingAll(list)) }, icon('bolt'), 'Проверить серверы'),
      h('button', { class: 'dlg-item', onclick: act(() => { UC.copy(sub.url); toast('Ссылка скопирована'); }) }, icon('copy'), 'Скопировать ссылку'),
      h('button', { class: 'dlg-item danger', onclick: act(async () => { if (await ask(`Удалить подписку «${plain(sub.name)}» со всеми серверами?`)) { removeSub(S, sub.id); save(); draw(); } }) }, icon('trash'), 'Удалить')));
}
function renderConfirm() {
  const c = R.confirm;
  if (!c) return null;
  return h('div', { class: 'overlay center' },
    h('div', { class: 'dialog' }, h('div', { class: 'dlg-text' }, c.text),
      h('div', { class: 'dlg-btns' }, h('button', { class: 'ghost', onclick: () => c.done(false) }, 'Отмена'), h('button', { class: 'cta danger', onclick: () => c.done(true) }, c.ok))));
}

/* ---------- каркас ---------- */
const TABS = [['home', 'Подключение', 'link'], ['servers', 'Серверы', 'server'], ['apps', 'Приложения', 'apps'], ['settings', 'Настройки', 'gear']];
const BODY = { home: tabHome, servers: tabServers, apps: tabApps, settings: tabSettings };

function uptime() {
  const st = R.status;
  if (!st.running || !st.since) return '00:00:00';
  const s = Math.max(0, Math.floor((Date.now() - st.since) / 1000));
  const p = (n) => String(n).padStart(2, '0');
  return `${p(Math.floor(s / 3600))}:${p(Math.floor((s % 3600) / 60))}:${p(s % 60)}`;
}

function draw() {
  document.documentElement.dataset.theme = S.theme;
  const app = document.getElementById('app');
  const active = document.activeElement;
  const focus = active && (active.tagName === 'INPUT' || active.tagName === 'TEXTAREA') ? { ph: active.placeholder, pos: active.selectionStart } : null;
  const scroll = app.scrollTop;
  if (draw.tab !== R.tab) { draw.tab = R.tab; app.classList.add('enter'); setTimeout(() => app.classList.remove('enter'), 600); }
  app.replaceChildren(...[(BODY[R.tab] ?? tabHome)()].flat(Infinity).filter(Boolean));
  app.scrollTop = scroll;
  const layer = document.getElementById('layer');
  const sheetScroll = layer.querySelector('.sheet-body')?.scrollTop ?? 0;
  layer.replaceChildren(...[renderSheet(), renderMenu(), renderConfirm()].filter(Boolean));
  const sb = layer.querySelector('.sheet-body'); if (sb) sb.scrollTop = sheetScroll;
  if (focus) {
    const el = [...document.querySelectorAll('input, textarea')].find((x) => x.placeholder === focus.ph);
    if (el) { el.focus(); try { el.setSelectionRange(focus.pos, focus.pos); } catch { /* */ } }
  }
  document.getElementById('nav').replaceChildren(...TABS.map(([id, label, ic]) =>
    h('button', { class: R.tab === id ? 'on' : '', onclick: () => { R.tab = id; R.sheet = []; draw(); } }, icon(ic), h('span', {}, label))));
}
let drawTimer;
function drawSoon() { clearTimeout(drawTimer); drawTimer = setTimeout(draw, 120); }

// состояние VPN меняется и снаружи (уведомление, системные настройки) — опрашиваем
setInterval(() => {
  const st = UC.status();
  if (st.running !== R.status.running || st.error !== R.status.error || st.since !== R.status.since) { R.status = st; if (!R.busy) draw(); }
  const el = document.getElementById('uptime'); if (el) el.textContent = uptime();
}, 1000);

// Android: кнопка «Назад» закрывает шторку (Kotlin вызывает window.ucBack(); true — обработано)
window.ucBack = () => { if (R.confirm) { R.confirm.done(false); return true; } if (R.menu) { R.menu = null; draw(); return true; } if (R.sheet.length) { sheetBack(); return true; } if (R.tab !== 'home') { R.tab = 'home'; draw(); return true; } return false; };

window.UCApp = { S, R, draw }; // для отладки
draw();

async function autoUpdate() {
  if (!S.subs.length) return;
  const old = (sub) => Date.now() - (sub.updatedAt || 0) > S.updateHours * 3600e3;
  const force = autoUpdate.first && S.updateOnOpen;
  autoUpdate.first = false;
  if (!force && !(S.autoUpdate && S.subs.some(old))) return;
  for (const sub of S.subs) { if (force || old(sub)) { try { await refreshSub(S, sub.id); } catch { /* в фоне */ } } }
  save(); draw();
}
autoUpdate.first = true;
autoUpdate();
setInterval(autoUpdate, 30 * 60e3);
if (S.autoConnect && selected() && !R.status.running) setTimeout(connect, 800);
