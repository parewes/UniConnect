'use strict';
/* =====================================================================
   Веб-панель UniConnect в браузере: живая скорость, маршруты трафика, программы, сайты,
   соединения, серверы, журнал — и полная настройка вида (как оформление в приложении).
   Данные — тот же API, что у окна (bridge.js). Оформление — theme.js.
   ===================================================================== */

const h = (tag, props = {}, ...kids) => {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(props ?? {})) {
    if (v === false || v == null) continue;
    if (k === 'class') el.className = v;
    else if (k === 'style' && typeof v === 'object') Object.assign(el.style, v);
    else if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else if (k === 'value') el.value = v;
    else if (k === 'checked' || k === 'disabled' || k === 'selected') el[k] = !!v;
    else el.setAttribute(k, v === true ? '' : v);
  }
  for (const kid of kids.flat(Infinity)) {
    if (kid == null || kid === false) continue;
    el.append(kid instanceof Node ? kid : document.createTextNode(String(kid)));
  }
  return el;
};
const call = async (method, ...args) => {
  const r = await window.api.call(method, ...args);
  if (r?.error) throw new Error(r.error);
  return r?.ok;
};
const toast = (text, err = false) => {
  const box = document.getElementById('toasts');
  while (box.children.length >= 3) box.children[0].remove();
  const t = h('div', { class: 'toast' + (err ? ' err' : '') }, text);
  box.append(t);
  setTimeout(() => t.remove(), err ? 6000 : 3000);
};
const safe = (fn) => async (...a) => { try { return await fn(...a); } catch (e) { toast(e.message, true); } };
const Switch = (checked, onChange) => h('label', { class: 'switch' },
  h('input', { type: 'checkbox', checked, onchange: (e) => onChange(e.target.checked) }), h('span'));
const Seg = (opts, value, onChange) => h('div', { class: 'seg' },
  opts.map(([v, label]) => h('button', { class: v === value ? 'on' : '', onclick: () => onChange(v) }, label)));
const Row = (title, ctrl) => h('div', { class: 'row' }, h('div', { class: 'title' }, title), ctrl);

const fmtBytes = (n) => {
  if (n == null || !isFinite(n)) return '—';
  const u = ['Б', 'КБ', 'МБ', 'ГБ', 'ТБ']; let i = 0;
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
  return `${n.toFixed(n < 10 && i ? 1 : 0)} ${u[i]}`;
};
const fmtSpeed = (bps) => {
  if (!bps) return look.units === 'bytes' ? '0 Б/с' : '0 бит/с';
  if (look.units === 'bytes') return fmtBytes(bps) + '/с';
  let v = bps * 8; const u = ['бит/с', 'Кбит/с', 'Мбит/с', 'Гбит/с']; let i = 0;
  while (v >= 1000 && i < u.length - 1) { v /= 1000; i++; }
  return `${v.toFixed(v < 10 && i ? 1 : 0)} ${u[i]}`;
};
const fmtTime = (ms) => {
  const s = Math.max(0, Math.floor(ms / 1000));
  return [Math.floor(s / 3600), Math.floor(s / 60) % 60, s % 60].map((x) => String(x).padStart(2, '0')).join(':');
};
const flagOf = (cc) => (/^[A-Z]{2}$/.test(cc ?? '') ? String.fromCodePoint(...[...cc].map((c) => 0x1f1e6 + c.charCodeAt(0) - 65)) : '🌍');
const plainName = (n) => String(n ?? '').trim();

/* ---------- вид панели: всё настраивается и хранится в settings.webLook ---------- */
const WIDGETS = {
  hero: 'Состояние и сервер', insights: 'Интересное', speed: 'Скорость', totals: 'Итоги сессии', routes: 'Куда идёт трафик',
  apps: 'Программы', sites: 'Сайты', conns: 'Соединения', servers: 'Серверы и пинг', zapret: 'Zapret', log: 'Журнал',
};
const LOOK_DEFAULTS = {
  follow: true, theme: null, title: 'UniConnect',
  order: Object.keys(WIDGETS), hidden: [], wide: ['hero', 'insights', 'speed', 'conns'],
  columns: 2, chart: 'area', chartWindow: 120, units: 'bits', refresh: 1000, clock: true, glow: true, compact: false,
  upColor: '#ffb547',
};
const THEME_DEFAULTS = { preset: 'dark', accent: '', radius: 14, fontScale: 1, density: 'normal', motion: true, cardAlpha: 92, font: 'system', bg: '', bgBlur: 0, bgDim: 45, ...MOTION_DEFAULTS };
// значок программы — тот же, что выбран в «Оформлении»
const webIcon = () => {
  const id = S?.settings?.appIcon, t = S?.settings?.theme ?? {};
  return id === 'custom' && t.iconImg ? t.iconImg : id && id !== 'classic' ? `icons/${id}.svg` : '/logo.png';
};
const W_ICONS = { hero: 'shield', insights: 'sparkles', speed: 'gauge', totals: 'chart', routes: 'routing', apps: 'apps', sites: 'globe', conns: 'chain', servers: 'servers', zapret: 'bolt', log: 'logs' };
// готовые образы — общие с приложением (STYLES в theme.js); к ним — вид графика и свечение для панели
const PANEL_EXTRA = { premium: { glow: true, chart: 'area', upColor: '#ffb547' }, glass: { glow: true, chart: 'area', upColor: '#e879f9' }, neon: { glow: true, chart: 'area', upColor: '#22d3ee' },
  space: { glow: true, chart: 'area', upColor: '#22d3ee' }, synth: { glow: true, chart: 'bars', upColor: '#ffc247' }, ocean: { glow: true, chart: 'area', upColor: '#7aa2ff' },
  hacker: { glow: true, chart: 'bars', upColor: '#ffc247' }, minimal: { glow: false, chart: 'line', upColor: '#ff7a59' } };
let look = { ...LOOK_DEFAULTS };
let saveTimer = 0;
function setLook(patch, now = false) {
  look = { ...look, ...patch };
  applyLook();
  draw();
  clearTimeout(saveTimer);
  saveTimer = setTimeout(() => call('setSettings', { webLook: look }).catch((e) => toast(e.message, true)), now ? 0 : 500);
}
const setTheme = (patch) => setLook({ follow: false, theme: { ...THEME_DEFAULTS, ...(look.theme ?? S?.settings?.theme ?? {}), ...patch } });
function applyLook() {
  const t = look.follow || !look.theme ? (S?.settings?.theme ?? THEME_DEFAULTS) : { ...THEME_DEFAULTS, ...look.theme };
  applyTheme({ ...THEME_DEFAULTS, ...t });
  document.title = `${look.title || 'UniConnect'} — веб-панель`;
}

/* ---------- данные ---------- */
let S = null, watch = null, conns = null, exit = null, exitKey = '';
let statusSig = ''; // одинаковые статусы не перерисовывают панель
const logs = [];
let series = [];            // {t, d, u}
let peak = { d: 0, u: 0 };
let settingsOpen = false, filter = '', connSort = 'speed';
let prevConn = new Map();   // id → {up, down} для скорости по соединению

window.api.onEvent((name, payload) => {
  if (name === 'state') {
    const first = !S;
    S = payload;
    statusSig = JSON.stringify(S.status ?? {});
    if (first) look = { ...LOOK_DEFAULTS, ...(S.settings.webLook ?? {}) };
    applyLook(); drawSoon();
  } else if (name === 'status' && S) {
    const sig = JSON.stringify(payload);
    if (sig === statusSig) return; // не перерисовываем одинаковое состояние
    statusSig = sig;
    S.status = payload;
    drawSoon();
  }
  else if (name === 'ping' && S) { (S.pings ??= {})[payload.id] = payload.ms; drawPart('servers'); }
  else if (name === 'log') { logs.push(payload); if (logs.length > 300) logs.shift(); drawPart('log'); }
  else if (name === 'offline') toast('Нет связи с приложением UniConnect. Оно закрыто?', true);
});
call('getLogs').then((l) => { logs.push(...(l ?? []).slice(-200)); drawPart('log'); }, () => {});
// первое состояние могло прийти по событиям раньше, чем подписались, — спрашиваем сами
call('getState').then((st) => { if (!S && st) { S = st; statusSig = JSON.stringify(S.status ?? {}); look = { ...LOOK_DEFAULTS, ...(S.settings.webLook ?? {}) }; applyLook(); draw(); } }, (e) => toast(e.message, true));

async function poll() {
  try {
    const t = await call('panelWatch');
    watch = t;
    if (t?.at) {
      series.push({ t: t.at, d: t.downSpeed ?? 0, u: t.upSpeed ?? 0 });
      peak = { d: Math.max(peak.d, t.downSpeed ?? 0), u: Math.max(peak.u, t.upSpeed ?? 0) };
    }
    const keep = Math.ceil(look.chartWindow * 1000 / look.refresh) + 2;
    if (series.length > keep) series = series.slice(-keep);
  } catch { watch = null; }
  drawPart('speed'); drawPart('totals'); drawPart('hero'); drawPart('insights');
  setTimeout(poll, look.refresh);
}
let connTick = 0;
async function pollConns() {
  const need = ['conns', 'apps', 'sites', 'routes', 'insights'].some((w) => !look.hidden.includes(w));
  if (need && S?.status?.state === 'on') {
    try {
      const c = await call('panelConnections');
      const now = Date.now(), next = new Map();
      for (const x of c?.list ?? []) {
        const p = prevConn.get(x.id);
        x.speed = p ? Math.max(0, (x.up + x.down - p.up - p.down) / ((now - p.at) / 1000)) : 0;
        next.set(x.id, { up: x.up, down: x.down, at: now });
      }
      prevConn = next;
      conns = c;
    } catch { conns = null; }
  } else conns = null;
  for (const w of ['conns', 'apps', 'sites', 'routes', 'insights']) drawPart(w);
  connTick++;
  setTimeout(pollConns, 2000);
}
function askExit() {
  const st = S?.status;
  const key = st?.state === 'on' ? `${st.since}|${S.selectedServerId}|${st.mainOff}` : '';
  if (!key || key === exitKey) return;
  exitKey = key; exit = null;
  call('exitInfo').then((r) => { exit = r; drawPart('hero'); }, () => {});
}

/* ---------- блоки ---------- */
const routeKind = (label) => (/напрямую|direct/i.test(label) ? 'direct' : /блок|block|reject/i.test(label) ? 'block' : 'vpn');
const COLORS = () => {
  const cs = getComputedStyle(document.documentElement);
  return { accent: cs.getPropertyValue('--accent').trim() || '#5b8cff', ok: cs.getPropertyValue('--ok').trim() || '#34d17a', bad: cs.getPropertyValue('--bad').trim() || '#ff5c6c', muted: cs.getPropertyValue('--muted').trim() || '#8a90a0', text: cs.getPropertyValue('--text').trim() || '#fff', border: cs.getPropertyValue('--border').trim() || '#333' };
};

function wHero() {
  askExit();
  const st = S.status ?? {};
  const routesOnly = st.state === 'on' && st.mainOff;
  const srv = S.servers.find((x) => x.id === S.selectedServerId);
  const state = routesOnly ? 'routes' : st.state;
  const text = { on: 'VPN включён', off: 'VPN выключен', connecting: 'Подключаюсь…', error: 'Ошибка подключения', routes: `VPN выключен · маршруты работают (${st.routes ?? 0})` }[state] ?? '—';
  return [h('div', { class: 'wp-hero' },
    h('i', { class: 'dot ' + state }),
    h('div', { style: 'flex:1;min-width:220px' },
      h('div', { class: 'big' }, text),
      h('div', { class: 'muted' }, srv ? `${plainName(srv.name)} · ${String(srv.protocol ?? '').toUpperCase()}` : 'Сервер не выбран',
        st.state === 'on' && !routesOnly ? ` · ${fmtTime(Date.now() - st.since)}` : '')),
    exit && !routesOnly && h('div', { class: 'kpi', style: 'min-width:200px' }, h('div', { class: 'l' }, 'IP в интернете через VPN'),
      h('div', { class: 'mid' }, `${flagOf(exit.country)} ${exit.ip ?? '—'}`), h('div', { class: 'muted', style: 'font-size:.85em' }, exit.country ?? '')),
    h('div', { class: 'flex', style: 'gap:8px' },
      h('button', { class: 'btn primary', onclick: safe(() => call('toggle')) }, st.state === 'on' && !routesOnly ? 'Выключить VPN' : 'Включить VPN'),
      st.state === 'on' && h('button', { class: 'btn', onclick: safe(() => call('disconnect')) }, 'Выключить всё')))];
}

function chartCanvas() {
  const cv = h('canvas', { class: 'chart' });
  requestAnimationFrame(() => paintChart(cv));
  return cv;
}
function paintChart(cv) {
  const dpr = window.devicePixelRatio || 1, W = cv.clientWidth, H = cv.clientHeight;
  if (!W || !H) return;
  cv.width = W * dpr; cv.height = H * dpr;
  const g = cv.getContext('2d'); g.scale(dpr, dpr);
  const c = COLORS(), n = Math.ceil(look.chartWindow * 1000 / look.refresh);
  const pts = series.slice(-n);
  const max = Math.max(4096, ...pts.map((p) => Math.max(p.d, p.u))) * 1.15;
  g.strokeStyle = c.border; g.globalAlpha = .5; g.lineWidth = 1;
  for (let i = 1; i < 4; i++) { const y = Math.round(H * i / 4) + .5; g.beginPath(); g.moveTo(0, y); g.lineTo(W, y); g.stroke(); }
  g.globalAlpha = 1;
  g.fillStyle = c.muted; g.font = '11px system-ui'; g.fillText(fmtSpeed(max / 1.15), 6, 14);
  const x = (i) => W - (pts.length - 1 - i) * (W / Math.max(1, n - 1));
  const y = (v) => H - (v / max) * (H - 18);
  const draw1 = (key, color) => {
    if (!pts.length) return;
    if (look.chart === 'bars') {
      const bw = Math.max(1, W / n * .42);
      g.fillStyle = color;
      pts.forEach((p, i) => { const off = key === 'd' ? -bw : 0; g.fillRect(x(i) + off, y(p[key]), bw, H - y(p[key])); });
      return;
    }
    g.beginPath();
    pts.forEach((p, i) => (i ? g.lineTo(x(i), y(p[key])) : g.moveTo(x(i), y(p[key]))));
    g.strokeStyle = color; g.lineWidth = 2;
    if (look.glow) { g.shadowColor = color; g.shadowBlur = 12; }
    g.stroke(); g.shadowBlur = 0;
    if (look.chart === 'area') {
      g.lineTo(x(pts.length - 1), H); g.lineTo(x(0), H); g.closePath();
      const gr = g.createLinearGradient(0, 0, 0, H);
      gr.addColorStop(0, color + '55'); gr.addColorStop(1, color + '00');
      g.fillStyle = gr; g.fill();
    }
  };
  draw1('d', c.accent.startsWith('#') ? c.accent : '#5b8cff');
  draw1('u', look.upColor || '#ffb547');
}

function wSpeed() {
  const t = watch;
  return [h('div', { class: 'kpis', style: 'margin-bottom:10px' },
    h('div', { class: 'kpi' }, h('div', { class: 'l' }, '↓ Загрузка'), h('div', { class: 'big down' }, fmtSpeed(t?.downSpeed))),
    h('div', { class: 'kpi' }, h('div', { class: 'l' }, '↑ Отдача'), h('div', { class: 'big', style: { color: look.upColor } }, fmtSpeed(t?.upSpeed))),
    h('div', { class: 'kpi' }, h('div', { class: 'l' }, 'Пик ↓ / ↑'), h('div', { class: 'mid' }, `${fmtSpeed(peak.d)} / ${fmtSpeed(peak.u)}`))),
  chartCanvas(),
  h('div', { class: 'legend', style: 'margin-top:6px' }, h('span', {}, h('i', { style: { background: 'var(--accent)' } }), 'загрузка'), h('span', {}, h('i', { style: { background: look.upColor } }), 'отдача'),
    h('span', {}, `за ${look.chartWindow >= 60 ? look.chartWindow / 60 + ' мин' : look.chartWindow + ' с'}`))];
}

function wTotals() {
  const t = watch;
  const st = S.status ?? {};
  const secs = st.state === 'on' ? (Date.now() - st.since) / 1000 : 0;
  const avg = secs > 0 && t ? ((t.down ?? 0) + (t.up ?? 0)) / secs : 0;
  return [h('div', { class: 'kpis' },
    h('div', { class: 'kpi' }, h('div', { class: 'l' }, 'Скачано'), h('div', { class: 'mid down' }, fmtBytes(t?.down))),
    h('div', { class: 'kpi' }, h('div', { class: 'l' }, 'Отправлено'), h('div', { class: 'mid', style: { color: look.upColor } }, fmtBytes(t?.up))),
    h('div', { class: 'kpi' }, h('div', { class: 'l' }, 'Соединений'), h('div', { class: 'mid' }, t?.conns ?? '—')),
    h('div', { class: 'kpi' }, h('div', { class: 'l' }, 'Средняя скорость'), h('div', { class: 'mid' }, fmtSpeed(avg))),
    h('div', { class: 'kpi' }, h('div', { class: 'l' }, 'Память ядра'), h('div', { class: 'mid' }, t?.memory ? fmtBytes(t.memory) : '—')),
    h('div', { class: 'kpi' }, h('div', { class: 'l' }, 'Время в сети'), h('div', { class: 'mid' }, st.state === 'on' ? fmtTime(secs * 1000) : '—')))];
}

function donut(parts) {
  const total = parts.reduce((a, p) => a + p.v, 0) || 1, R = 60, C = 2 * Math.PI * R;
  let off = 0;
  const ns = 'http://www.w3.org/2000/svg';
  const svg = document.createElementNS(ns, 'svg'); svg.setAttribute('viewBox', '0 0 150 150'); svg.setAttribute('class', 'donut');
  const bg = document.createElementNS(ns, 'circle');
  Object.entries({ cx: 75, cy: 75, r: R, fill: 'none', stroke: 'var(--panel2)', 'stroke-width': 18 }).forEach(([k, v]) => bg.setAttribute(k, v));
  svg.append(bg);
  for (const p of parts) {
    const len = C * p.v / total;
    const c = document.createElementNS(ns, 'circle');
    Object.entries({ cx: 75, cy: 75, r: R, fill: 'none', stroke: p.color, 'stroke-width': 18, 'stroke-dasharray': `${len} ${C - len}`, 'stroke-dashoffset': -off, transform: 'rotate(-90 75 75)' }).forEach(([k, v]) => c.setAttribute(k, v));
    svg.append(c); off += len;
  }
  const t = document.createElementNS(ns, 'text');
  Object.entries({ x: 75, y: 80, 'text-anchor': 'middle' }).forEach(([k, v]) => t.setAttribute(k, v));
  t.textContent = fmtBytes(parts.reduce((a, p) => a + p.v, 0));
  svg.append(t);
  return svg;
}
const PALETTE = ['var(--accent)', '#ffb547', '#e879f9', '#22d3ee', '#ff7a59', '#8b5cf6', '#19b2a6'];
function wRoutes() {
  if (S.status?.state !== 'on') return h('div', { class: 'muted' }, 'Появится после подключения.');
  const list = (conns?.byOutbound ?? []).filter((x) => x.up + x.down > 0);
  if (!list.length) return h('div', { class: 'muted' }, 'Пока нет трафика.');
  const parts = list.slice(0, 7).map((x, i) => ({ name: x.name, v: x.up + x.down, n: x.count, color: routeKind(x.name) === 'direct' ? '#9aa4b8' : routeKind(x.name) === 'block' ? 'var(--bad)' : PALETTE[i % PALETTE.length] }));
  return h('div', { class: 'donut-wrap' }, donut(parts),
    h('div', { class: 'wbars', style: 'flex:1;min-width:180px' }, parts.map((p) => h('div', { class: 'wbar' },
      h('span', { class: 'name' }, h('i', { style: { display: 'inline-block', width: '10px', height: '10px', borderRadius: '3px', marginRight: '8px', background: p.color } }), p.name),
      h('span', { class: 'val' }, `${fmtBytes(p.v)} · ${p.n} соед.`)))));
}
function barList(items, fmt) {
  if (!items.length) return h('div', { class: 'muted' }, S.status?.state === 'on' ? 'Пока нет трафика.' : 'Появится после подключения.');
  const max = Math.max(...items.map((x) => x.v)) || 1;
  return h('div', { class: 'wbars' }, items.map((x) => h('div', { class: 'wbar', title: x.title ?? x.name },
    h('span', { class: 'name' }, x.name), h('span', { class: 'val' }, fmt(x)),
    h('div', { class: 'track' }, h('i', { style: { width: `${Math.max(2, (x.v / max) * 100)}%` } })))));
}
function wApps() {
  const items = (conns?.byProcess ?? []).filter((x) => x.name !== '—' || x.up + x.down > 0).slice(0, look.compact ? 6 : 10)
    .map((x) => ({ name: x.name === '—' ? 'Без программы (система, LAN)' : x.name.replace(/\.exe$/i, ''), v: x.up + x.down, n: x.count, outs: x.outbounds ?? [] }));
  return barList(items, (x) => `${fmtBytes(x.v)} · ${x.outs.slice(0, 2).join(', ')}`);
}
function wSites() {
  const by = new Map();
  for (const c of conns?.list ?? []) {
    const host = String(c.host || c.ip || '?').replace(/^www\./, '');
    const a = by.get(host) ?? { name: host, v: 0, n: 0, route: c.outboundLabel };
    a.v += (c.up ?? 0) + (c.down ?? 0); a.n++;
    by.set(host, a);
  }
  const items = [...by.values()].sort((a, b) => b.v - a.v).slice(0, look.compact ? 6 : 10);
  return barList(items, (x) => `${fmtBytes(x.v)} · ${x.route ?? ''}`);
}
function wConns() {
  if (S.status?.state !== 'on') return h('div', { class: 'muted' }, 'Появится после подключения.');
  let list = [...(conns?.list ?? [])];
  const f = filter.trim().toLowerCase();
  if (f) list = list.filter((c) => [c.host, c.ip, c.process, c.outboundLabel, c.rule].some((v) => String(v ?? '').toLowerCase().includes(f)));
  list.sort(connSort === 'speed' ? (a, b) => b.speed - a.speed : connSort === 'total' ? (a, b) => (b.up + b.down) - (a.up + a.down) : (a, b) => b.start - a.start);
  const input = h('input', { type: 'text', placeholder: 'Поиск: сайт, программа, маршрут…', value: filter, style: 'max-width:280px', oninput: (e) => { filter = e.target.value; drawPart('conns', true); } });
  return [h('div', { class: 'flex', style: 'gap:8px;margin-bottom:8px;flex-wrap:wrap' }, input,
    Seg([['speed', 'По скорости'], ['total', 'По объёму'], ['new', 'Новые']], connSort, (v) => { connSort = v; drawPart('conns', true); }),
    h('div', { class: 'grow' }),
    h('button', { class: 'btn small danger', onclick: safe(async () => { if (await ask('Закрыть все соединения? Программы переподключатся сами.')) { await call('closeConnection', ''); toast('Соединения закрыты'); } }) }, 'Закрыть все')),
  h('div', { class: 'cwrap' }, h('table', { class: 'ctable' },
    h('thead', {}, h('tr', {}, ['Сайт', 'Программа', 'Маршрут', 'Скорость', 'Всего', ''].map((x) => h('th', {}, x)))),
    h('tbody', {}, list.slice(0, 200).map((c) => h('tr', {},
      h('td', { title: `${c.host}:${c.port} (${c.network})` }, c.host || c.ip),
      h('td', {}, (c.process || '—').replace(/\.exe$/i, '')),
      h('td', {}, h('span', { class: 'route ' + routeKind(c.outboundLabel ?? '') }, c.outboundLabel ?? '—')),
      h('td', {}, c.speed > 0 ? fmtSpeed(c.speed) : ''),
      h('td', {}, fmtBytes((c.up ?? 0) + (c.down ?? 0))),
      h('td', {}, h('button', { class: 'x', title: 'Закрыть соединение', onclick: safe(async () => { await call('closeConnection', c.id); toast('Соединение закрыто'); }) }, '✕')))))))];
}
function wServers() {
  const pings = S.pings ?? {};
  const list = S.servers.filter((x) => x.supported !== false).slice(0, look.compact ? 10 : 30);
  const cls = (ms) => (ms == null ? '' : ms < 0 ? 'bad' : ms < 150 ? 'good' : ms < 400 ? 'mid' : 'bad');
  return [h('div', { class: 'flex', style: 'gap:8px;margin-bottom:6px' },
    h('button', { class: 'btn small', disabled: !!S.pinging, onclick: safe(() => call('pingAll')) }, S.pinging ? 'Проверяю…' : 'Проверить пинг'),
    h('span', { class: 'muted', style: 'font-size:.85em' }, `${S.servers.length} серверов`)),
  list.map((x) => h('div', { class: 'srv' + (x.id === S.selectedServerId ? ' cur' : '') },
    h('span', { class: 'name', title: x.name }, plainName(x.name)),
    h('span', { class: 'tag' }, String(x.protocol ?? '').toUpperCase()),
    h('span', { class: 'ping ' + cls(pings[x.id]) }, pings[x.id] == null ? '' : pings[x.id] < 0 ? 'n/a' : `${pings[x.id]} мс`),
    x.id !== S.selectedServerId && h('button', { class: 'btn small mini', onclick: safe(async () => { await call('selectServer', x.id); toast('Сервер выбран'); }) }, 'Выбрать')))];
}
function wZapret() {
  const z = S.zapret ?? {};
  if (S.platform && S.platform !== 'win32') return h('div', { class: 'muted' }, 'Zapret работает только в Windows.');
  const apps = Object.entries(z.presets ?? {}).filter(([, v]) => v).map(([k]) => z.presetInfo?.find?.((p) => p.id === k)?.name ?? k);
  return [h('div', { class: 'flex', style: 'gap:10px;align-items:center' },
    h('div', { class: 'grow' }, h('div', { class: 'mid' }, z.enabled ? (z.runtime?.running ? 'Работает' : 'Включён, ждёт') : 'Выключен'),
      h('div', { class: 'muted' }, [z.runtime?.strategy && `стратегия «${z.runtime.strategy}»`, apps.length && `приложения: ${apps.join(', ')}`].filter(Boolean).join(' · ') || 'Обход блокировок Discord, YouTube и других без VPN')),
    Switch(!!z.enabled, safe((v) => call('zapretToggle', v))))];
}
function wLog() {
  const box = h('div', { class: 'wlog' }, logs.slice(-120).map((l) => h('div', { class: /ошибк|не удалось|error|fail/i.test(l) ? 'err' : '' }, l)));
  requestAnimationFrame(() => { box.scrollTop = box.scrollHeight; });
  return box;
}
function wInsights() {
  const list = conns?.list ?? [];
  const by = (k) => { const m = new Map(); for (const c of list) { const key = c[k] || '—'; m.set(key, (m.get(key) ?? 0) + (c.up ?? 0) + (c.down ?? 0)); } return [...m.entries()].sort((a, b) => b[1] - a[1]); };
  const out = conns?.byOutbound ?? [];
  const total = out.reduce((a, x) => a + x.up + x.down, 0);
  const direct = out.filter((x) => routeKind(x.name) === 'direct').reduce((a, x) => a + x.up + x.down, 0);
  const topApp = (conns?.byProcess ?? []).find((x) => x.name !== '—');
  const topSite = by('host')[0];
  const hosts = new Set(list.map((c) => c.host)).size;
  const cards = [
    ['Самая «тяжёлая» программа', topApp ? `${topApp.name.replace(/\.exe$/i, '')} · ${fmtBytes(topApp.up + topApp.down)}` : '—'],
    ['Самый активный сайт', topSite ? `${topSite[0]} · ${fmtBytes(topSite[1])}` : '—'],
    ['Мимо VPN (напрямую)', total ? `${Math.round(direct / total * 100)}% трафика · ${fmtBytes(direct)}` : '—'],
    ['Разных сайтов сейчас', hosts ? String(hosts) : '—'],
    ['Пик загрузки за сессию', fmtSpeed(peak.d)],
    ['Серверов в списке', `${S.servers.length}${S.selectedServerId ? '' : ' · не выбран'}`],
  ];
  return h('div', { class: 'insights' }, cards.map(([l, v]) => h('div', { class: 'insight' }, h('div', { class: 'l' }, l), h('div', { class: 'v', title: v }, v))));
}

const BUILD = { hero: wHero, insights: wInsights, speed: wSpeed, totals: wTotals, routes: wRoutes, apps: wApps, sites: wSites, conns: wConns, servers: wServers, zapret: wZapret, log: wLog };
const META = { conns: () => (conns ? `${conns.total} активных` : ''), apps: () => 'по объёму за время соединений', sites: () => 'по объёму' };
const parts = {}; // id → body element
function drawPart(id, force = false) {
  const el = parts[id];
  if (!el || !S || look.hidden.includes(id)) return;
  if (!force && id === 'conns' && document.activeElement?.closest?.('.card[data-w="conns"]') && document.activeElement.tagName === 'INPUT') return; // не мешаем вводу
  const kids = [BUILD[id]()].flat(Infinity).filter(Boolean);
  const old = [...el.querySelectorAll('.big, .mid')].map((x) => x.textContent);
  el.replaceChildren(...kids);
  if (MOTION.roll && motionOn()) el.querySelectorAll('.big, .mid').forEach((x, i) => { if (old[i] !== undefined && old[i] !== x.textContent) x.classList.add('roll'); });
  const m = el.parentElement?.querySelector('.w-head .meta');
  if (m && META[id]) m.textContent = META[id]();
}

/* ---------- страница ---------- */
let drawRaf = 0;
// несколько событий подряд (включение VPN, смена статуса) собираем в одну перерисовку
function drawSoon() {
  if (drawRaf) return;
  drawRaf = requestAnimationFrame(() => { drawRaf = 0; draw(); });
}
function draw() {
  const app = document.getElementById('app');
  if (!S) { app.replaceChildren(h('div', { class: 'wp' }, h('div', { class: 'muted' }, 'Подключаюсь к UniConnect…'))); return; }
  const wp = h('div', { class: 'wp', 'data-glow': look.glow ? 'on' : 'off', 'data-compact': look.compact ? 'on' : 'off' });
  const clock = look.clock && h('div', { class: 'wp-clock' });
  if (clock) { const tick = () => { clock.textContent = new Date().toLocaleTimeString('ru-RU'); }; tick(); }
  const ico = webIcon();
  document.querySelector('link[rel=icon]')?.setAttribute('href', ico);
  wp.append(h('div', { class: 'wp-top' }, h('img', { src: ico, alt: '' }),
    h('div', { class: 'grow' }, h('h1', {}, look.title || 'UniConnect'), h('div', { class: 'sub' }, 'Веб-панель · обновляется сама')),
    clock,
    h('button', { class: 'btn', onclick: () => { settingsOpen = true; drawerAnim = true; draw(); } }, icon('palette', 18), ' Вид панели')));
  const grid = h('div', { class: 'wp-grid', style: { '--cols': String(look.columns) } });
  let n = 0;
  for (const id of look.order) {
    if (!BUILD[id] || look.hidden.includes(id)) continue;
    const body = h('div');
    parts[id] = body;
    grid.append(h('div', { class: 'card' + (look.wide.includes(id) ? ' wide' : ''), 'data-w': id, style: `--i:${n++}` },
      h('div', { class: 'w-head' }, h('span', { class: 'wp-ico' }, icon(W_ICONS[id] ?? 'dots', 18)), h('h2', {}, WIDGETS[id]), h('span', { class: 'meta' })), body));
  }
  if (wpEnter) { wp.classList.add('enter'); wpEnter = false; }
  wp.append(grid);
  const scroll = document.querySelector('.drawer')?.scrollTop ?? 0;
  app.replaceChildren(wp);
  if (settingsOpen) {
    const d = drawer();
    const bg = h('div', { class: 'drawer-bg', onclick: () => { settingsOpen = false; draw(); } });
    if (drawerAnim) { d.classList.add('anim'); bg.classList.add('anim'); drawerAnim = false; }
    app.append(bg, d);
    d.scrollTop = scroll;
  }
  for (const id of look.order) drawPart(id, true);
  glide(app);
}
let drawerAnim = false;
let wpEnter = true; // блоки «въезжают» при открытии панели и по кнопке «Показать»
setInterval(() => { const c = document.querySelector('.wp-clock'); if (c) c.textContent = new Date().toLocaleTimeString('ru-RU'); }, 1000);
window.addEventListener('resize', () => drawPart('speed'));

/* ---------- настройки вида ---------- */
function pickFile(kind, accept, onDone) {
  const inp = h('input', { type: 'file', accept, style: 'display:none' });
  inp.onchange = safe(async () => {
    const f = inp.files?.[0]; inp.remove();
    if (!f) return;
    if (f.size > 20 * 1024 * 1024) throw new Error('Файл больше 20 МБ');
    const data = await new Promise((res, rej) => { const r = new FileReader(); r.onload = () => res(r.result); r.onerror = () => rej(new Error('Не удалось прочитать файл')); r.readAsDataURL(f); });
    const r = await call('saveAsset', kind, data, f.name);
    onDone(r.url);
  });
  document.body.append(inp); inp.click();
}
function drawer() {
  const t = { ...THEME_DEFAULTS, ...(look.follow ? (S.settings.theme ?? {}) : (look.theme ?? S.settings.theme ?? {})) };
  const m = motionCfg(t);
  const range = (val, min, max, step, onInput) => h('input', { type: 'range', min, max, step, value: val, style: 'max-width:180px', onchange: (e) => onInput(+e.target.value) });
  const move = (id, d) => { const o = [...look.order]; const i = o.indexOf(id), j = i + d; if (j < 0 || j >= o.length) return; [o[i], o[j]] = [o[j], o[i]]; setLook({ order: o }); };
  const toggleIn = (key, id, on) => setLook({ [key]: on ? [...new Set([...look[key], id])] : look[key].filter((x) => x !== id) });
  const presets = typeof PRESETS === 'object' ? Object.entries(PRESETS).filter(([, p]) => p.v) : [];
  const sel = (opts, val, on, w = 180) => h('select', { style: `width:${w}px`, onchange: (e) => on(e.target.value) }, opts.map(([v, l]) => h('option', { value: v, selected: String(val) === String(v) }, l)));
  const sw = (title, key) => Row(title, Switch(!!m[key], (v) => setTheme({ [key]: v })));
  const curStyle = look.follow ? null : currentStyle(t);
  const sec = (ico, title) => h('h3', {}, h('span', { class: 'wp-ico' }, icon(ico, 16)), title);
  const off = m.anim === 'off';
  return h('div', { class: 'drawer' },
    h('div', { class: 'flex' }, h('span', { class: 'wp-ico big' }, icon('palette', 20)), h('h2', { class: 'grow', style: 'margin:0' }, 'Вид панели'), h('button', { class: 'btn small primary', onclick: () => { settingsOpen = false; draw(); } }, 'Готово')),
    sec('layers', 'Готовые образы'),
    h('div', { class: 'wlooks' },
      h('button', { class: 'look-card' + (look.follow ? ' on' : ''), onclick: () => setLook({ follow: true, theme: null }) },
        h('div', { class: 'look-pv', style: 'background:linear-gradient(160deg,var(--panel2),var(--bg))' }, h('i', { class: 'lp-side' }), h('i', { class: 'lp-card' }), h('i', { class: 'lp-btn', style: 'background:var(--accent)' })),
        h('div', { class: 'look-name' }, 'Как в приложении')),
      Object.entries(STYLES).map(([id, st]) => h('button', { class: 'look-card' + (curStyle === id ? ' on' : ''), onclick: (e) => {
        const r = e.currentTarget.getBoundingClientRect();
        setLook({ ...(PANEL_EXTRA[id] ?? {}), follow: false, theme: { ...THEME_DEFAULTS, ...styleValues(id) } });
        setTimeout(() => connectFx(r.left + r.width / 2, r.top + r.height / 2, 'burst', [STYLES[id].v.accent, '#ffffff']), 60);
      } }, h('div', { class: 'look-pv', style: stylePreview(id) }, styleThumb(id), h('i', { class: 'lp-side' }), h('i', { class: 'lp-card' }), h('i', { class: 'lp-btn', style: `background:${st.v.accent}` })),
        h('div', { class: 'look-name' }, st.name)))),
    sec('palette', 'Тема и цвет'),
    Row('Как в приложении', Switch(look.follow, (v) => setLook({ follow: v, theme: v ? null : { ...THEME_DEFAULTS, ...(S.settings.theme ?? {}) } }))),
    !look.follow && [
      Row('Тема', sel(presets.map(([k, p]) => [k, p.name]), t.preset, (v) => setTheme({ preset: v, accent: '' }))),
      Row('Акцент', h('div', { class: 'swatches' }, (typeof ACCENTS === 'object' ? ACCENTS : []).map((c) => h('span', { class: 'swatch' + (t.accent === c ? ' on' : ''), style: { background: c }, onclick: () => setTheme({ accent: c }) })),
        h('input', { type: 'color', value: /^#[0-9a-f]{6}$/i.test(t.accent) ? t.accent : '#5b8cff', onchange: (e) => setTheme({ accent: e.target.value }) }))),
    ],
    sec('sparkles', 'Живой фон'),
    Row('Что движется', sel(BG_ANIMS, m.bgAnim, (v) => setTheme({ bgAnim: v }))),
    BACKDROPS[m.bgAnim] && !BACKDROPS[m.bgAnim].free && Row(`Плотность: ${Math.round(m.bgDensity * 100)}%`, range(m.bgDensity, .4, 2, .1, (v) => setTheme({ bgDensity: v }))),
    Row('Фон: картинка или GIF', h('div', { class: 'flex', style: 'gap:6px' },
      h('button', { class: 'btn small', onclick: () => pickFile('webbg', 'image/png,image/jpeg,image/gif,image/webp', (u) => setTheme({ bg: u })) }, icon('image', 14), t.bg ? ' Заменить' : ' Выбрать'),
      t.bg && h('button', { class: 'btn small', onclick: () => setTheme({ bg: '' }) }, 'Убрать'))),
    t.bg && Row(`Размытие фона: ${t.bgBlur}px`, range(t.bgBlur, 0, 30, 1, (v) => setTheme({ bgBlur: v }))),
    t.bg && Row(`Затемнение фона: ${t.bgDim}%`, range(t.bgDim, 0, 90, 5, (v) => setTheme({ bgDim: v }))),
    sw('Матовое стекло', 'glass'),
    sec('wand', 'Анимации'),
    Row('Уровень', Seg(ANIM_LEVELS, m.anim, (v) => setTheme({ anim: v, motion: v !== 'off' }))),
    !off && [
      Row(`Скорость: ${Number(m.animSpeed).toFixed(1)}×`, range(m.animSpeed, .5, 2, .1, (v) => setTheme({ animSpeed: v }))),
      Row('Характер', sel(EASE_NAMES, m.ease, (v) => setTheme({ ease: v }))),
      Row('Появление блоков', h('div', { class: 'flex', style: 'gap:6px' }, sel(PAGE_FX, m.pageFx, (v) => { wpEnter = true; setTheme({ pageFx: v }); }, 150),
        h('button', { class: 'btn small', title: 'Показать ещё раз', onclick: () => { wpEnter = true; draw(); } }, icon('play', 14)))),
      sw('Подсветка под курсором', 'spot'),
      sw('Объёмный наклон', 'tilt'),
      sw('Волна от нажатия', 'ripple'),
      sw('Живые цифры', 'roll'),
      sw('Движение значков', 'iconAnim'),
      Row('Свечение графика и карточек', Switch(look.glow, (v) => setLook({ glow: v }))),
    ],
    sec('star', 'Значки'),
    Row('Стиль', sel(ICON_STYLES, m.iconStyle, (v) => setTheme({ iconStyle: v }))),
    Row('Карточки', sel(CARD_STYLES, m.cardStyle, (v) => setTheme({ cardStyle: v }))),
    Row('Кнопки', sel(BTN_STYLES, m.btnStyle, (v) => setTheme({ btnStyle: v }))),
    sec('type', 'Текст и форма'),
    Row(`Прозрачность карточек: ${100 - t.cardAlpha}%`, range(t.cardAlpha, 40, 100, 2, (v) => setTheme({ cardAlpha: v }))),
    Row(`Скругление: ${t.radius}px`, range(t.radius, 0, 28, 1, (v) => setTheme({ radius: v }))),
    Row(`Размер текста: ${Math.round(t.fontScale * 100)}%`, range(t.fontScale, .8, 1.4, .05, (v) => setTheme({ fontScale: v }))),
    Row('Шрифт', h('div', { class: 'flex', style: 'gap:6px' },
      sel([...Object.entries(typeof FONTS === 'object' ? FONTS : {}).map(([k, f]) => [k, f[0]]), ...(t.fontUrl ? [['custom', 'Свой шрифт']] : [])], t.font, (v) => setTheme({ font: v }), 150),
      h('button', { class: 'btn small', title: 'Загрузить свой шрифт (.ttf, .otf, .woff, .woff2)', onclick: () => pickFile('webfont', '.ttf,.otf,.woff,.woff2', (u) => setTheme({ font: 'custom', fontUrl: u })) }, icon('upload', 14)))),
    Row('Плотность', Seg([['compact', 'Плотно'], ['normal', 'Обычно'], ['comfy', 'Свободно']], t.density, (v) => setTheme({ density: v }))),
    sec('chart', 'Панель и график'),
    Row('Название', h('input', { type: 'text', value: look.title, style: 'max-width:180px', onchange: (e) => setLook({ title: e.target.value.slice(0, 40) }) })),
    Row('Колонки', Seg([[1, '1'], [2, '2'], [3, '3']], look.columns, (v) => setLook({ columns: v }))),
    Row('График', Seg([['area', 'Заливка'], ['line', 'Линия'], ['bars', 'Столбики']], look.chart, (v) => setLook({ chart: v }))),
    Row('Окно графика', Seg([[60, '1 мин'], [120, '2 мин'], [300, '5 мин']], look.chartWindow, (v) => setLook({ chartWindow: v }))),
    Row('Цвет отдачи', h('input', { type: 'color', value: look.upColor, onchange: (e) => setLook({ upColor: e.target.value }) })),
    Row('Скорость в', Seg([['bits', 'Мбит/с'], ['bytes', 'МБ/с']], look.units, (v) => setLook({ units: v }))),
    Row('Обновлять', Seg([[500, '0,5 с'], [1000, '1 с'], [2000, '2 с']], look.refresh, (v) => setLook({ refresh: v }))),
    Row('Часы', Switch(look.clock, (v) => setLook({ clock: v }))),
    Row('Компактно', Switch(look.compact, (v) => setLook({ compact: v }))),
    sec('apps', 'Блоки'),
    h('div', { class: 'wlist' }, look.order.filter((id) => WIDGETS[id]).map((id, i) => h('div', { class: 'row' },
      h('span', { class: 'wp-ico' }, icon(W_ICONS[id] ?? 'dots', 16)),
      h('div', { class: 'title' }, WIDGETS[id]),
      h('button', { class: 'btn small mini', title: 'Выше', disabled: i === 0, onclick: () => move(id, -1) }, '↑'),
      h('button', { class: 'btn small mini', title: 'Ниже', disabled: i === look.order.length - 1, onclick: () => move(id, 1) }, '↓'),
      h('button', { class: 'btn small mini' + (look.wide.includes(id) ? ' primary' : ''), title: 'Во всю ширину', onclick: () => toggleIn('wide', id, !look.wide.includes(id)) }, '⇔'),
      Switch(!look.hidden.includes(id), (v) => toggleIn('hidden', id, !v))))),
    h('div', { class: 'flex', style: 'margin-top:16px' },
      h('button', { class: 'btn danger', onclick: async () => { if (await ask('Вернуть вид панели по умолчанию?', { danger: true, ok: 'Сбросить' })) setLook({ ...LOOK_DEFAULTS }, true); } }, icon('refresh', 14), ' Сбросить вид')));
}

// новые блоки из обновлений появляются у тех, у кого вид уже сохранён
function migrateLook() { for (const id of Object.keys(WIDGETS)) if (!look.order.includes(id)) look.order.push(id); }
const started = setInterval(() => { if (S) { clearInterval(started); migrateLook(); draw(); poll(); pollConns(); } }, 100);
draw();
