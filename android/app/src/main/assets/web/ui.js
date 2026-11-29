// Интерфейс UniConnect для Android (Quest, телефоны): главная, серверы, добавление, настройки.
import { UC } from './bridge.js';
import {
  loadState, saveState, addFromText, refreshSub, removeSub, removeServer, pingServer, buildConfig,
  trafficLine, PRESETS, UDP_PROTOCOLS,
} from './engine.js';

const S = loadState();
const R = { page: 'home', status: UC.status(), busy: false, pinging: false, apps: null, appFilter: '', addText: '', logText: '' };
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
const ICONS = {
  power: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M12 3v8"/><path d="M6.3 6.8a8 8 0 1 0 11.4 0"/></svg>',
  home: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M3 11l9-7 9 7v9a1 1 0 0 1-1 1h-5v-6H9v6H4a1 1 0 0 1-1-1z"/></svg>',
  list: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="4" width="18" height="6" rx="2"/><rect x="3" y="14" width="18" height="6" rx="2"/></svg>',
  plus: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M12 5v14M5 12h14"/></svg>',
  gear: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z"/></svg>',
};
const icon = (n) => h('span', { html: ICONS[n] });
const selected = () => S.servers.find((x) => x.id === S.selectedId) ?? null;

function msView(id, srv) {
  const v = S.pings[id];
  if (v == null) return h('span', { class: 'ms' }, srv && UDP_PROTOCOLS.has(srv.protocol) ? 'UDP' : '');
  if (v < 0) return h('span', { class: 'ms bad' }, 'нет');
  return h('span', { class: 'ms ' + (v < 150 ? 'good' : v < 400 ? 'mid' : 'bad') }, `${v} мс`);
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
    toast(w.length ? w[0] : `Подключено: ${plain(server.name)}`);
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

/* ---------- страницы ---------- */
function pageHome() {
  const st = R.status;
  const on = !!st.running;
  const srv = selected();
  const sub = srv?.subId ? S.subs.find((x) => x.id === srv.subId) : null;
  return [
    h('div', { class: 'card hero' },
      h('button', { class: 'power' + (on ? ' on' : '') + (R.busy ? ' busy' : ''), onclick: connect, 'aria-label': on ? 'Отключить' : 'Подключить', html: ICONS.power }),
      h('div', { class: 'state' + (on ? ' on' : '') }, R.busy ? (on ? 'Отключаю…' : 'Подключаю…') : on ? 'Подключено' : 'Не подключено'),
      st.error && !on && h('div', { class: 'sub', style: 'color:var(--bad);margin-top:6px;text-align:center' }, st.error),
      on && st.since && h('div', { class: 'sub' }, `с ${new Date(st.since).toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' })}`),
      h('div', { class: 'picked' },
        srv ? h('div', { class: 'server sel', onclick: () => { R.page = 'servers'; draw(); } },
          h('div', { class: 'grow' }, h('div', { class: 'name' }, plain(srv.name)), h('div', { class: 'sub' }, `${srv.protocol.toUpperCase()}${sub ? ' · ' + plain(sub.name) : ''}`)),
          msView(srv.id, srv))
          : h('button', { class: 'btn primary', style: 'width:100%', onclick: () => { R.page = 'add'; draw(); } }, 'Добавить сервер или подписку'))),
    h('div', { class: 'card' },
      h('div', { class: 'row' },
        h('div', { class: 'grow' }, h('div', {}, 'Маршрутизация'), h('div', { class: 'sub' }, PRESETS.find((p) => p.id === S.profileId)?.name ?? 'Стандартный')),
        h('button', { class: 'btn small', onclick: () => { R.page = 'settings'; draw(); } }, 'Изменить')),
      h('div', { class: 'row', style: 'margin-top:10px' },
        h('div', { class: 'grow' }, h('div', {}, 'Приложения'), h('div', { class: 'sub' }, S.appsMode === 'all' ? 'все через VPN' : S.appsMode === 'only' ? `только выбранные (${S.apps.length})` : `все, кроме выбранных (${S.apps.length})`)),
        h('button', { class: 'btn small', onclick: () => { R.page = 'apps'; draw(); } }, 'Выбрать'))),
    on && h('div', { class: 'sub', style: 'text-align:center' }, 'Чтобы применить новые настройки, отключитесь и подключитесь снова.'),
  ];
}

function serverRow(x) {
  return h('div', { class: 'server' + (x.id === S.selectedId ? ' sel' : ''), onclick: safe(async () => {
    const was = x.id !== S.selectedId && R.status.running;
    S.selectedId = x.id; save();
    if (was) { UC.stop(); await new Promise((r) => setTimeout(r, 600)); R.status = UC.status(); await connect(); }
  }) },
  h('div', { class: 'grow' }, h('div', { class: 'name' }, plain(x.name)), h('div', { class: 'sub' }, `${x.protocol.toUpperCase()} · ${x.address}:${x.port}`)),
  msView(x.id, x),
  !x.subId && h('button', { class: 'btn small danger', onclick: (e) => { e.stopPropagation(); if (confirm(`Удалить «${plain(x.name)}»?`)) { removeServer(S, x.id); save(); draw(); } } }, '✕'));
}

function pageServers() {
  const manual = S.servers.filter((x) => !x.subId);
  return [
    h('div', { class: 'row' }, h('h1', { class: 'grow' }, 'Серверы'),
      h('button', { class: 'btn small', disabled: R.pinging || !S.servers.length, onclick: () => pingAll() }, R.pinging ? h('span', { class: 'spin' }) : 'Проверить'),
      h('button', { class: 'btn small primary', onclick: () => { R.page = 'add'; draw(); } }, '+ Добавить')),
    !S.servers.length && h('div', { class: 'card sub' }, 'Серверов пока нет. Добавьте ссылку подписки или ключ сервера.'),
    S.subs.map((sub) => {
      const list = S.servers.filter((x) => x.subId === sub.id);
      return h('div', { class: 'card' },
        h('div', { class: 'group-title' },
          h('div', { class: 'grow' }, h('h2', { style: 'margin:0' }, plain(sub.name)),
            h('div', { class: 'sub' }, [trafficLine(sub.userinfo), sub.updatedAt ? `обновлена ${new Date(sub.updatedAt).toLocaleString('ru-RU', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' })}` : ''].filter(Boolean).join(' · '))),
          h('button', { class: 'btn small', onclick: safe(async () => { const n = await refreshSub(S, sub.id); save(); toast(`Обновлено: ${n} серверов`); }) }, 'Обновить'),
          h('button', { class: 'btn small danger', onclick: () => { if (confirm(`Удалить подписку «${plain(sub.name)}» со всеми серверами?`)) { removeSub(S, sub.id); save(); draw(); } } }, 'Удалить')),
        sub.announce && h('div', { class: 'sub', style: 'margin-bottom:6px' }, sub.announce),
        list.map(serverRow));
    }),
    manual.length > 0 && h('div', { class: 'card' }, h('h2', {}, 'Свои серверы'), manual.map(serverRow)),
  ];
}

function pageAdd() {
  const area = h('textarea', { placeholder: 'Ссылка подписки (https://…) или ключи серверов: vless://, vmess://, trojan://, ss://, hysteria2://, tuic://, wireguard://, vpn:// (Amnezia)…', oninput: (e) => { R.addText = e.target.value; } }, R.addText);
  const add = safe(async (text) => {
    const r = await addFromText(S, text);
    save(); R.addText = '';
    toast(r.kind === 'sub' ? (r.again ? `Подписка уже была, обновил: ${r.count} серверов` : `Подписка добавлена: ${r.count} серверов`) : `Добавлено серверов: ${r.count}`);
    R.page = 'servers';
  });
  return [
    h('h1', {}, 'Добавить'),
    h('div', { class: 'card stack' },
      area,
      h('div', { class: 'btns' },
        h('button', { class: 'btn primary', onclick: () => add(area.value) }, 'Добавить'),
        h('button', { class: 'btn', onclick: () => { const t = UC.clipboard(); if (!t) { toast('Буфер обмена пуст'); return; } add(t); } }, 'Из буфера обмена'),
        h('button', { class: 'btn', onclick: safe(async () => { const r = await UC.qrFromImage(); if (r?.text) await add(r.text); }) }, 'QR-код из картинки')),
      h('div', { class: 'sub' }, 'Подписки поддерживаются в любом формате: ссылки, base64, Clash/mihomo, JSON Xray и sing-box, конфиги WireGuard/AmneziaWG. Одна и та же подписка второй раз не добавляется.')),
  ];
}

function pageSettings() {
  const v = UC.version();
  return [
    h('h1', {}, 'Настройки'),
    h('div', { class: 'card stack' }, h('h2', {}, 'Маршрутизация'),
      PRESETS.map((p) => h('div', { class: 'preset' + (p.id === S.profileId ? ' on' : ''), onclick: () => { S.profileId = p.id; save(); draw(); } },
        h('div', { class: 'title' }, p.name), h('div', { class: 'sub' }, p.hint)))),
    h('div', { class: 'card stack' }, h('h2', {}, 'Тип IP'),
      h('div', { class: 'seg' }, [['prefer4', 'Сначала IPv4'], ['ipv4', 'Только IPv4'], ['prefer6', 'Сначала IPv6']].map(([id, label]) =>
        h('button', { class: S.ipType === id ? 'on' : '', onclick: () => { S.ipType = id; save(); draw(); } }, label)))),
    h('div', { class: 'card stack' }, h('div', { class: 'row' }, h('h2', { class: 'grow', style: 'margin:0' }, 'Журнал'),
      h('button', { class: 'btn small', onclick: () => { R.logText = UC.log() || 'Журнал пуст.'; draw(); } }, 'Показать'),
      R.logText && h('button', { class: 'btn small', onclick: () => { UC.copy(R.logText); toast('Скопировано'); } }, 'Копировать')),
      R.logText && h('div', { class: 'log' }, R.logText)),
    h('div', { class: 'card sub' },
      h('div', {}, `UniConnect ${v.app ?? ''} для Android`),
      h('div', {}, `Ядро UniConnect Core: ${v.core ?? '—'}`),
      h('div', {}, 'github.com/parewes/UniConnect')),
  ];
}

function pageApps() {
  if (!R.apps) {
    UC.apps().then((list) => { R.apps = list ?? []; draw(); }).catch((e) => { R.apps = []; toast(e.message); draw(); });
  }
  const chosen = new Set(S.apps);
  const q = R.appFilter.toLowerCase();
  const list = (R.apps ?? []).filter((a) => !q || a.label.toLowerCase().includes(q) || a.pkg.toLowerCase().includes(q))
    .sort((a, b) => (chosen.has(b.pkg) - chosen.has(a.pkg)) || a.label.localeCompare(b.label));
  const search = h('input', { type: 'text', placeholder: 'Поиск приложения', value: R.appFilter, oninput: (e) => { R.appFilter = e.target.value; drawSoon(); } });
  return [
    h('h1', {}, 'Приложения'),
    h('div', { class: 'card stack' },
      h('div', { class: 'seg' }, [['all', 'Все через VPN'], ['only', 'Только выбранные'], ['except', 'Все, кроме выбранных']].map(([id, label]) =>
        h('button', { class: S.appsMode === id ? 'on' : '', onclick: () => { S.appsMode = id; save(); draw(); } }, label))),
      h('div', { class: 'sub' }, S.appsMode === 'all' ? 'Через VPN идут все приложения. Российские сайты при этом идут напрямую по правилам маршрутизации.'
        : S.appsMode === 'only' ? 'Через VPN идут только отмеченные приложения, остальные — напрямую.' : 'Отмеченные приложения идут напрямую, остальные — через VPN.'),
      S.appsMode !== 'all' && search),
    S.appsMode !== 'all' && h('div', { class: 'card' },
      !R.apps ? h('div', { class: 'sub' }, h('span', { class: 'spin' }), ' Загружаю список…')
        : list.map((a) => h('label', { class: 'app' },
          h('input', { type: 'checkbox', checked: chosen.has(a.pkg), onchange: (e) => {
            S.apps = e.target.checked ? [...new Set([...S.apps, a.pkg])] : S.apps.filter((p) => p !== a.pkg); save();
          } }),
          h('div', { class: 'grow' }, h('div', {}, a.label), h('div', { class: 'sub' }, a.pkg))))),
  ];
}

const PAGES = { home: pageHome, servers: pageServers, add: pageAdd, settings: pageSettings, apps: pageApps };
const NAV = [['home', 'Главная', 'home'], ['servers', 'Серверы', 'list'], ['add', 'Добавить', 'plus'], ['settings', 'Настройки', 'gear']];

function draw() {
  const app = document.getElementById('app');
  const focus = document.activeElement?.tagName === 'INPUT' ? { ph: document.activeElement.placeholder, pos: document.activeElement.selectionStart } : null;
  app.replaceChildren(...[(PAGES[R.page] ?? pageHome)()].flat(Infinity).filter(Boolean));
  if (focus) { const el = [...app.querySelectorAll('input')].find((x) => x.placeholder === focus.ph); if (el) { el.focus(); try { el.setSelectionRange(focus.pos, focus.pos); } catch { /* */ } } }
  document.getElementById('nav').replaceChildren(...NAV.map(([id, label, ic]) =>
    h('button', { class: R.page === id || (id === 'settings' && R.page === 'apps') ? 'on' : '', onclick: () => { R.page = id; draw(); } }, icon(ic), label)));
}
let drawTimer;
function drawSoon() { clearTimeout(drawTimer); drawTimer = setTimeout(draw, 120); }

// состояние VPN меняется и снаружи (уведомление, системные настройки) — опрашиваем
setInterval(() => {
  const st = UC.status();
  if (st.running !== R.status.running || st.error !== R.status.error) { R.status = st; if (!R.busy) draw(); }
}, 1500);

window.UCApp = { S, R, draw }; // для отладки
draw();
if (S.subs.length && S.subs.some((x) => Date.now() - (x.updatedAt || 0) > 12 * 3600e3)) {
  // подписки старше 12 часов обновляем при запуске
  (async () => { for (const sub of S.subs) { try { await refreshSub(S, sub.id); } catch { /* в фоне */ } } save(); draw(); })();
}
