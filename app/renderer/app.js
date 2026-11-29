'use strict';

/* ================= утилиты ================= */
const h = (tag, props = {}, ...kids) => {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(props ?? {})) {
    if (v === false || v == null) continue;
    if (k === 'class') el.className = v;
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
  if (offline) throw new Error(OFFLINE_TEXT);
  const r = await window.api.call(method, ...args);
  if (r?.error) throw new Error(r.error);
  return r?.ok;
};

const toast = (text, err = false) => {
  const box = document.getElementById('toasts');
  if ([...box.children].some((t) => t.textContent === text)) return; // одинаковые сообщения не копим
  while (box.children.length >= 3) box.children[0].remove();
  const t = h('div', { class: 'toast' + (err ? ' err' : '') }, text);
  box.append(t);
  setTimeout(() => t.remove(), err ? 7000 : 3500);
};
let offline = false; // потеряна связь с локальным сервером приложения
const OFFLINE_TEXT = 'Связь с приложением потеряна. Закройте это окно и снова запустите UniConnect.';
const safe = (fn) => async (...a) => { try { return await fn(...a); } catch (e) { toast(e.message, true); } };

const fmtBytes = (n) => {
  if (n == null) return '—';
  const u = ['Б', 'КБ', 'МБ', 'ГБ', 'ТБ']; let i = 0;
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
  return `${n.toFixed(n < 10 && i ? 1 : 0)} ${typeof tr === 'function' ? tr(u[i]) : u[i]}`;
};
const fmtTime = (ms) => {
  const s = Math.max(0, Math.floor(ms / 1000));
  return [Math.floor(s / 3600), Math.floor(s / 60) % 60, s % 60].map((x) => String(x).padStart(2, '0')).join(':');
};

const ago = (ts) => {
  if (!ts) return '';
  const m = Math.max(0, Math.floor((Date.now() - ts) / 60000));
  if (m < 60) return `${m} мин`;
  if (m < 1440) return `${Math.floor(m / 60)} ч`;
  return `${Math.floor(m / 1440)} д`;
};

/* ================= иконки ================= */
const ICONS = {
  shield: '<path d="M12 3l7 3v5c0 4.5-3 8.2-7 10-4-1.8-7-5.5-7-10V6l7-3z"/>',
  servers: '<rect x="3" y="4" width="18" height="7" rx="2"/><rect x="3" y="13" width="18" height="7" rx="2"/><path d="M7 7.5h.01M7 16.5h.01"/>',
  apps: '<rect x="4" y="4" width="7" height="7" rx="1.5"/><rect x="13" y="4" width="7" height="7" rx="1.5"/><rect x="4" y="13" width="7" height="7" rx="1.5"/><rect x="13" y="13" width="7" height="7" rx="1.5"/>',
  routing: '<path d="M5 7h11m0 0l-3-3m3 3l-3 3M19 17H8m0 0l3-3m-3 3l3 3"/>',
  logs: '<path d="M5 6h14M5 12h14M5 18h9"/>',
  gear: '<path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/>',
  refresh: '<path d="M21 12a9 9 0 1 1-3-6.7M21 4v5h-5"/>',
  gauge: '<path d="M12 14l4-4M3.5 17a9 9 0 1 1 17 0"/>',
  dots: '<circle cx="5" cy="12" r="1.3" fill="currentColor"/><circle cx="12" cy="12" r="1.3" fill="currentColor"/><circle cx="19" cy="12" r="1.3" fill="currentColor"/>',
  chevron: '<path d="M6 9l6 6 6-6"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  clip: '<rect x="8" y="3" width="8" height="4" rx="1"/><path d="M16 5h2a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2h2"/>',
  chain: '<path d="M10 13a5 5 0 0 0 7.07 0l3-3a5 5 0 0 0-7.07-7.07l-1.5 1.5M14 11a5 5 0 0 0-7.07 0l-3 3a5 5 0 0 0 7.07 7.07l1.5-1.5"/>',
  trash: '<path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13"/>',
  lock: '<rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>',
  bolt: '<path d="M13 2L4.5 13.5H11L10 22l9-11.5h-6.5L13 2z"/>',
  chart: '<path d="M4 20V5M4 20h16M8 15l3.5-4.5 3 2.5L19 7"/>',
  clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
  chip: '<rect x="6" y="6" width="12" height="12" rx="2"/><path d="M9 3v3M12 3v3M15 3v3M9 18v3M12 18v3M15 18v3M3 9h3M3 12h3M3 15h3M18 9h3M18 12h3M18 15h3"/>',
  folder: '<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7z"/>',
  palette: '<path d="M12 3a9 9 0 1 0 0 18c1.1 0 1.8-.8 1.8-1.8 0-.5-.2-.9-.5-1.2-.3-.3-.5-.7-.5-1.2 0-1 .8-1.8 1.8-1.8H17a4 4 0 0 0 4-4c0-4.4-4-8-9-8z"/><circle cx="7.5" cy="11.5" r="1.2" fill="currentColor"/><circle cx="10.5" cy="7.5" r="1.2" fill="currentColor"/><circle cx="15.5" cy="7.5" r="1.2" fill="currentColor"/>',
  wifi: '<path d="M2 9a15 15 0 0 1 20 0M5 12.5a10 10 0 0 1 14 0M8.5 16a5 5 0 0 1 7 0"/><circle cx="12" cy="19.5" r="1.2" fill="currentColor"/>',
  globe: '<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c2.5 2.6 3.8 5.6 3.8 9s-1.3 6.4-3.8 9c-2.5-2.6-3.8-5.6-3.8-9S9.5 5.6 12 3z"/>',
};
const icon = (name, size = 20) => {
  const el = h('span', { class: 'ico-svg' });
  el.innerHTML = `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">${ICONS[name] ?? ''}</svg>`;
  return el;
};

/* ================= темы ================= */
const PRESETS = {
  dark:     { name: 'Тёмная',       v: { bg: '#0f1014', panel: '#181a20', panel2: '#20232b', text: '#e8eaf0', muted: '#8a90a0', accent: '#5b8cff', border: '#2a2d36' } },
  amoled:   { name: 'AMOLED',       v: { bg: '#000000', panel: '#0b0b0d', panel2: '#141417', text: '#f2f2f5', muted: '#7d8190', accent: '#5b8cff', border: '#1c1c20' } },
  midnight: { name: 'Полночь',      v: { bg: '#0b1020', panel: '#121a33', panel2: '#1a2444', text: '#e6ecff', muted: '#8fa0c8', accent: '#7aa2ff', border: '#243059' } },
  forest:   { name: 'Лес',          v: { bg: '#0d1410', panel: '#131e18', panel2: '#1b2a21', text: '#e6f2ea', muted: '#8aa595', accent: '#34d17a', border: '#24372c' } },
  sunset:   { name: 'Закат',        v: { bg: '#150f1a', panel: '#1e1526', panel2: '#2a1d35', text: '#f5e9f7', muted: '#a58bb0', accent: '#ff7a59', border: '#3a2a47' } },
  light:    { name: 'Светлая',      v: { bg: '#f0f1f4', panel: '#ffffff', panel2: '#f4f5f8', text: '#1c1e24', muted: '#6a707e', accent: '#19b24b', border: '#dfe1e7' } },
  paper:    { name: 'Бумага',       v: { bg: '#eef2fb', panel: '#ffffff', panel2: '#f5f8ff', text: '#18203a', muted: '#66708c', accent: '#3b6cff', border: '#d9e0f2' } },
  system:   { name: 'Как в системе', v: null },
};
const ACCENTS = ['#5b8cff', '#8b5cf6', '#e879f9', '#ff5c6c', '#ff7a59', '#ffc247', '#34d17a', '#19b2a6'];
const contrast = (hex) => {
  const n = parseInt(hex.slice(1), 16), r = n >> 16, g = (n >> 8) & 255, b = n & 255;
  return (r * 299 + g * 587 + b * 114) / 1000 > 150 ? '#10131a' : '#ffffff';
};

function applyTheme(t) {
  const root = document.documentElement;
  let key = t.preset;
  if (key === 'system') key = matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark';
  const p = (PRESETS[key] ?? PRESETS.dark).v;
  for (const [k, v] of Object.entries(p)) root.style.setProperty(`--${k}`, v);
  const accent = t.accent || p.accent;
  root.style.setProperty('--accent', accent);
  root.style.setProperty('--accent-text', contrast(accent));
  root.style.setProperty('--radius', `${t.radius}px`);
  root.style.setProperty('--fs', `${Math.round(14 * t.fontScale * 10) / 10}px`);
  root.dataset.density = t.density;
  root.dataset.motion = t.motion ? 'on' : 'off';
  try { localStorage.setItem('theme', JSON.stringify(t)); } catch { /* ignore */ }
}
try { const c = localStorage.getItem('theme'); if (c) applyTheme(JSON.parse(c)); } catch { /* ignore */ }

/* ================= состояние ================= */
let S = null;            // состояние от бэкенда
let page = 'home';
let core = null;         // статус ядра
let progress = null;     // загрузка ядра
let logs = [];
let search = '';
let protoFilter = 'all';
let routeTab = 'direct';
let routeView = 'expert'; // «Наборы» (просто) или «Профиль и списки» (подробно)
let bindingsDraft = null;
let dirty = false;
let timerEl = null;
const collapsed = new Set();   // свёрнутые подписки
let openMenu = null;           // id подписки с открытым меню «…»

const typing = () => ['INPUT', 'TEXTAREA', 'SELECT'].includes(document.activeElement?.tagName);
let raf = 0;
const render = () => {
  if (typing()) { dirty = true; return; }
  cancelAnimationFrame(raf);
  raf = requestAnimationFrame(() => { dirty = false; draw(); });
};
document.addEventListener('focusout', () => setTimeout(() => { if (dirty && !typing()) render(); }, 80));

const patchSettings = safe((p) => call('setSettings', p));
let enter = false; // анимация появления только при смене страницы, а не при каждом обновлении данных
const go = (p) => { page = p; enter = true; draw(); };

/* ================= компоненты ================= */
// после щелчка снимаем фокус с переключателя: пока в нём фокус, перерисовка страницы откладывается (см. typing)
const Switch = (checked, onChange) => h('label', { class: 'switch' },
  h('input', { type: 'checkbox', checked, onchange: (e) => { onChange(e.target.checked); e.target.blur?.(); } }), h('span'));

const Seg = (opts, value, onChange) => h('div', { class: 'seg' },
  opts.map(([v, label, cls]) => h('button', { class: (v === value ? 'on ' : '') + (cls ?? ''), onclick: () => onChange(v) }, label)));

const Chip = (label, on, onClick) => h('button', { class: 'chip' + (on ? ' on' : ''), onclick: onClick }, label);

const Row = (title, desc, control) => h('div', { class: 'row' },
  h('div', { class: 'grow' }, h('div', { class: 'title' }, title), desc && h('div', { class: 'sub' }, desc)), control);

const pingEl = (ms) => {
  if (ms === undefined) return h('span', { class: 'ping na' }, '');
  if (ms === null) return h('span', { class: 'ping na' }, 'n/a');
  return h('span', { class: 'ping ' + (ms < 120 ? 'good' : ms < 300 ? 'mid' : 'bad') }, `${ms} мс`);
};
const flagCode = (c) => [...c].map((ch) => String.fromCharCode(ch.codePointAt(0) - 0x1F1E6 + 65)).join('');
// В Windows эмодзи-флаги показываются буквами («FI»), поэтому рисуем картинку флага (renderer/flags/xx.png);
// если картинки для кода нет — остаётся аккуратная плашка с кодом страны
const nameNodes = (name) => {
  const m = String(name).match(/^\s*([\u{1F1E6}-\u{1F1FF}]{2})\s*(.*)$/su);
  if (!m) return [String(name)];
  const code = flagCode(m[1]);
  const img = h('img', { class: 'flagimg', src: `flags/${code.toLowerCase()}.png`, alt: code, title: code, draggable: 'false' });
  img.onerror = () => img.replaceWith(h('span', { class: 'flag' }, code));
  return [img, m[2]];
};
const plainName = (n) => String(n).replace(/^([\u{1F1E6}-\u{1F1FF}]{2})\s*/u, (m, f) => `[${flagCode(f)}] `);
const ENGINE_LABEL = { xray: 'Xray', singbox: 'sing-box', awg: 'AmneziaWG', uni: 'UniConnect Core' };
const srvTags = (s) => [
  h('span', { class: 'tag hi' }, s.protocol.toUpperCase()),
  h('span', { class: 'tag' }, s.network.toUpperCase()),
  h('span', { class: 'tag' }, s.security.toUpperCase()),
  s.warp && h('span', { class: 'tag hi' }, 'WARP'),
  s.via && h('span', { class: 'tag' }, '⇄ мост'),
  s.engines?.length === 1 && h('span', { class: 'tag' }, ENGINE_LABEL[s.engines[0]]),
];

/* ================= боковая панель ================= */
const NAV = [['home', 'shield', 'Главная'], ['panel', 'chart', 'Панель: трафик и серверы'], ['servers', 'servers', 'Серверы'], ['apps', 'apps', 'Приложения'], ['zapret', 'bolt', 'Zapret'], ['routing', 'routing', 'Маршрутизация'], ['bridges', 'chain', 'Мосты и WARP'], ['logs', 'logs', 'Логи']];
/* ---- права для TUN на macOS / Linux ---- */
let tunGranting = false;
async function grantTunRun() {
  tunGranting = true; render();
  try { const r = await call('grantTun'); toast(r?.ready ? 'Права для TUN выданы' : 'Права выданы не полностью', !r?.ready); }
  finally { tunGranting = false; render(); }
}
const grantTun = () => safe(grantTunRun)();

/* ---- иконка приложения: окно, трей, кнопка подключения ---- */
const APP_ICONS = [['classic', 'Классика', '/icon.png'], ['aurora', 'Аврора', 'icons/aurora.svg'], ['neon', 'Неон', 'icons/neon.svg'],
  ['shield', 'Щит', 'icons/shield.svg'], ['orbit', 'Орбита', 'icons/orbit.svg'], ['prism', 'Призма', 'icons/prism.svg'],
  ['pulse', 'Пульс', 'icons/pulse.svg'], ['sunset', 'Закат', 'icons/sunset.svg'], ['key', 'Замок', 'icons/key.svg']];
const iconSrc = (id) => (APP_ICONS.find((x) => x[0] === id) ?? APP_ICONS[0])[2];
let iconSent = null;
function applyAppIcon() {
  const src = iconSrc(S?.settings?.appIcon);
  for (const img of document.querySelectorAll?.('img.appicon') ?? []) if (img.getAttribute('src') !== src) img.setAttribute('src', src);
  const fav = document.querySelector?.('link[rel=icon]');
  if (fav) fav.setAttribute('href', src);
  if (iconSent !== src && S?.shell === 'electron' && typeof Image !== 'undefined') { iconSent = src; sendIcons(src).catch(() => { iconSent = null; }); }
}
// окну и трею нужны PNG: рисуем выбранную иконку на canvas, для трея — с цветной точкой состояния
async function sendIcons(src) {
  const img = new Image();
  img.src = src;
  await img.decode();
  const png = (size, dot) => {
    const c = document.createElement('canvas');
    c.width = c.height = size;
    const g = c.getContext('2d');
    g.drawImage(img, 0, 0, size, size);
    if (dot) {
      const r = size * 0.24, x = size - r - 1;
      g.beginPath(); g.arc(x, x, r + size * 0.06, 0, 7); g.fillStyle = '#0b0c10'; g.fill();
      g.beginPath(); g.arc(x, x, r, 0, 7); g.fillStyle = dot; g.fill();
    }
    return c.toDataURL('image/png');
  };
  await call('setAppIcon', { win: png(256), tray: { off: png(32), on: png(32, '#2ecc71'), connecting: png(32, '#f39c12'), error: png(32, '#e74c3c') } });
}

function langIconRows(s) {
  const cur = s.appIcon ?? 'classic';
  return [
    Row('Язык', 'Язык интерфейса программы', h('select', { class: 'notr', style: 'width:200px', onchange: (e) => patchSettings({ lang: e.target.value }) },
      [['system', tr('Как в системе')], ...LANGS].map(([v, l]) => h('option', { value: v, selected: (s.lang ?? 'system') === v }, l)))),
    h('div', { class: 'row', style: 'align-items:flex-start' }, h('div', { class: 'grow' }, h('div', { class: 'title' }, 'Иконка приложения'),
      h('div', { class: 'sub' }, 'Значок окна, трея и кнопки подключения'),
      h('div', { class: 'iconpick' }, APP_ICONS.map(([id, name, src]) => h('button', { class: 'iconopt' + (cur === id ? ' on' : ''), title: name, onclick: () => patchSettings({ appIcon: id }) },
        h('img', { src, alt: '' }), h('span', {}, name)))))),
  ];
}

/* ---- веб-панель в браузере, как в Karing ---- */
let webOpening = false;
const IP_TYPE_INFO = {
  auto: 'IPv6 включается сам, если у провайдера он есть',
  ipv4: 'Только IPv4: надёжнее всего, если IPv6 у провайдера нет или работает плохо',
  prefer4: 'Оба протокола, но сначала IPv4',
  prefer6: 'Оба протокола, но сначала IPv6',
  ipv6: 'Сначала IPv6, если он есть у вас и у сервера; иначе IPv4',
};
// браузер по умолчанию для «Маскировки TLS» (узнаём один раз при открытии настроек)
let browserFp = null, browserFpAsked = false;
function askBrowserFp() {
  if (browserFpAsked) return;
  browserFpAsked = true;
  call('browserFingerprint').then((b) => { browserFp = b; render(); }, () => {});
}
const WEB_PANELS = [['zashboard', 'zashboard'], ['metacubexd', 'MetaCubeXD'], ['yacd', 'Yacd']];
async function openWebPanelRun(id) {
  if (S.status.state !== 'on') { toast('Сначала подключитесь: веб-панель показывает работу VPN, пока он включён', true); return; }
  webOpening = true; drawSide();
  toast('Открываю веб-панель в браузере…');
  try {
    const r = await call('webPanel', id);
    window.open(r.url, '_blank');
  } finally { webOpening = false; drawSide(); }
}
const openWebPanel = (id) => safe(openWebPanelRun)(typeof id === 'string' ? id : undefined);

function webPanelCard() {
  const s = S.settings;
  return h('div', { class: 'card' }, h('h2', {}, 'Веб-панель в браузере'),
    h('div', { class: 'sub', style: 'margin-bottom:6px' }, 'Как в Karing: открывает в браузере панель zashboard, MetaCubeXD или Yacd. Там видно трафик, соединения, правила и серверы ядра. Работает, пока VPN подключён через ядро sing-box. Файлы панели скачиваются один раз.'),
    Row('Какая панель', null, Seg(WEB_PANELS, s.webPanel ?? 'zashboard', (v) => patchSettings({ webPanel: v }))),
    h('div', { class: 'flex' },
      h('button', { class: 'btn primary', disabled: webOpening, onclick: () => openWebPanel() }, 'Открыть в браузере'),
      h('button', { class: 'btn', onclick: safe(async () => { toast('Скачиваю свежую версию панели…'); const r = await call('updateWebPanel'); toast(`Панель ${r.name} обновлена`); }) }, 'Обновить файлы панели')));
}

// Боковая панель: развёрнутая (значки + названия разделов, как в INCY) или свёрнутая (только значки). Выбор запоминается.
function sideOpen() {
  try { const v = localStorage.getItem('sideOpen'); return v == null ? true : v === '1'; } catch { return true; }
}
function toggleSide() {
  try { localStorage.setItem('sideOpen', sideOpen() ? '0' : '1'); } catch { /* ignore */ }
  drawSide();
}

function drawSide() {
  const st = S.status.state;
  const open = sideOpen();
  const label = (name) => open && h('span', { class: 'nav-label' }, name.split(':')[0]);
  const navBtn = ([id, ico, name]) => h('button', { class: 'nav' + (page === id || (id === 'servers' && page === 'pingset') || (id === 'settings' && String(page).startsWith('set-')) ? ' active' : ''), title: open && !name.includes(':') ? null : name, onclick: () => go(id) }, icon(ico, 22),
    label(name),
    id === 'home' && st !== 'off' && h('i', { class: 'badge ' + st }),
    id === 'zapret' && S.zapret?.runtime?.running && h('i', { class: 'badge on' }));
  const side = document.getElementById('side');
  side.className = open ? 'open' : '';
  side.replaceChildren(
    h('div', { class: 'side-head' },
      h('div', { class: 'logo' }, h('img', { class: 'appicon', src: iconSrc(S.settings.appIcon), alt: 'UniConnect' })),
      open && h('span', { class: 'side-title' }, 'UniConnect'),
      h('button', { class: 'side-toggle', title: open ? 'Свернуть панель' : 'Развернуть панель: названия разделов', onclick: toggleSide }, icon('chevron', 16))),
    ...NAV.filter(([id]) => id !== 'zapret' || !S.platform || S.platform === 'win32').map(navBtn), // Zapret (WinDivert) есть только в Windows
    h('button', { class: 'nav' + (webOpening ? ' busy' : ''), title: 'Веб-панель в браузере (zashboard и др.): трафик, соединения, правила', onclick: openWebPanel }, icon('globe', 22), label('Веб-панель')),
    h('div', { class: 'grow' }),
    navBtn(['settings', 'gear', 'Настройки']),
    h('div', { class: 'side-ver', title: 'Версия UniConnect' }, S.version ? `v${S.version}` : ''),
  );
}

/* ================= Главная ================= */
const addFromText = async (text) => {
  const t = text.trim();
  if (!t) { toast('Буфер обмена пуст', true); return; }
  if (/^https?:\/\/\S+$/i.test(t)) { await addSub(t); }
  else { const r = await call('addLinks', t); toast(r.kind ? `Добавлен конфиг ${r.kind === 'amneziawg' ? 'AmneziaWG' : 'WireGuard'}` : `Добавлено: ${r.added}${r.bad ? `, не распознано: ${r.bad}` : ''}`, !r.added && !r.kind); }
};
// подписка: если такая уже есть, она просто обновится, второй копии не будет
async function addSub(url) {
  const before = new Set(S.subscriptions.map((x) => x.id));
  const id = await call('addSubscription', url);
  toast(before.has(id) ? 'Эта подписка уже добавлена — обновил её' : 'Подписка добавлена');
}
const pasteAdd = safe(async () => addFromText(await navigator.clipboard.readText()));

const sigBars = (ms, dots = false) => {
  const lvl = ms == null ? 0 : ms < 80 ? 4 : ms < 150 ? 3 : ms < 300 ? 2 : 1;
  const cls = ms == null ? 'na' : ms < 150 ? 'good' : ms < 300 ? 'mid' : 'bad';
  return h('span', { class: 'sig ' + cls + (dots ? ' dots' : '') }, [1, 2, 3, 4].map((i) => h('i', { class: i <= lvl ? 'on' : '' })));
};

// Доступность сервера: самый свежий результат (ручная проверка или фоновая)
const availOf = (x) => {
  const p = S.pingAt?.[x.id] ?? 0, hl = S.health?.[x.id];
  if (!p && !hl) return { cls: 'unk', ms: undefined, text: 'ещё не проверялся' };
  const ms = p >= (hl?.at ?? 0) ? S.pings[x.id] : hl.ms;
  return ms == null ? { cls: 'down', ms: null, text: 'недоступен' } : { cls: 'up', ms, text: `${ms} мс` };
};
const msText = (a) => (a.ms === undefined ? '' : a.ms === null ? 'нет' : `${a.ms} мс`);
// как показывать пинг: цифры, шкала, оба, точки (настраивается в «Настройки пинга»)
const spinner = (cls = '') => h('i', { class: 'ring ' + cls, 'aria-label': 'проверяю' });
const pingCells = (a, id) => {
  if (id && S.pinging?.pending?.includes(id)) return [spinner()]; // как в INCY: на месте пинга крутится кружок, пока сервер проверяется
  if (a.ms === undefined) return [];
  const mode = S.settings.ping?.display ?? 'both';
  const num = h('span', { class: 'ms pop' + (a.ms === null ? ' bad' : '') }, msText(a));
  if (mode === 'numbers') return [num];
  if (mode === 'bars') return [sigBars(a.ms)];
  if (mode === 'dots') return [sigBars(a.ms, true)];
  return [sigBars(a.ms), num];
};

const runPing = safe(async (scope) => {
  if (S.pinging) { toast('Проверка уже идёт'); return; }
  const r = scope === 'all' ? await call('pingAll') : await call('pingSubscription', scope);
  toast(`Доступно ${r.ok} из ${r.total}`, r.ok === 0);
});
const LOCK_HINT = 'Серверы подписки не удаляются по одному. Можно удалить только подписку целиком.';

const plural = (n, one, few, many) => { const a = n % 10, b = n % 100; return a === 1 && b !== 11 ? one : a >= 2 && a <= 4 && (b < 12 || b > 14) ? few : many; };

function serverLine(x, i = 0) {
  const a = availOf(x);
  return h('div', { class: 'srv' + (x.id === S.selectedServerId ? ' sel' : '') + (x.supported ? '' : ' off'), style: `--i:${Math.min(i, 14)}`, onclick: safe(() => call('selectServer', x.id)) },
    h('i', { class: 'dot ' + a.cls, title: a.text }),
    h('div', { class: 'grow' },
      h('div', { class: 'title ellipsis' }, nameNodes(x.name)),
      h('div', { class: 'meta' },
        ...(x.group ? [
          h('span', { class: 'p-proto', title: 'Xray сам выбирает самый быстрый узел и переключается, если он отвалится' }, 'АВТО'), ' · ',
          h('span', { class: 'p-net' }, `${x.group.count} ${plural(x.group.count, 'узел', 'узла', 'узлов')}`), ' · ',
          h('span', { class: 'p-sec' }, x.group.protocols.map((p) => p.toUpperCase()).join('/')),
        ] : [
          h('span', { class: 'p-proto' }, x.protocol.toUpperCase()), ' · ',
          h('span', { class: 'p-net' }, x.network.toUpperCase()), ' · ',
          h('span', { class: 'p-sec' }, x.security.toUpperCase()),
        ]),
        x.warp && h('span', { class: 'p-sec' }, ' · WARP'),
        x.json && h('span', { class: 'p-json', title: 'Сервер из JSON-подписки' }, ' · JSON'),
        x.via && h('span', {}, ' · ⇄ мост'),
        x.engines?.length === 1 && h('span', { class: 'p-warn' }, ' · ' + ENGINE_LABEL[x.engines[0]]),
        !x.supported && h('span', { class: 'p-warn' }, ' · не поддерживается'))),
    ...pingCells(a, x.id),
    x.locked
      ? h('span', { class: 'ibtn locked', title: LOCK_HINT, onclick: (e) => { e.stopPropagation(); toast(LOCK_HINT); } }, icon('lock', 16))
      : h('button', { class: 'ibtn', title: 'Удалить сервер', onclick: (e) => { e.stopPropagation(); safe(() => call('removeServer', x.id))(); } }, icon('trash', 16)));
}

function subCard(sub, list) {
  const id = sub?.id ?? 'manual';
  const ui = sub?.userinfo;
  const used = ui ? (ui.upload ?? 0) + (ui.download ?? 0) : null;
  const closed = collapsed.has(id);
  const tool = (ico, title, fn, busy = false) => h('button', { class: 'ibtn round' + (busy ? ' busy' : ''), title, onclick: (e) => { e.stopPropagation(); fn(); } }, busy ? spinner('sm') : icon(ico, 16));
  return h('div', { class: 'subcard' },
    h('div', { class: 'subhead', onclick: () => { closed ? collapsed.delete(id) : collapsed.add(id); draw(); } },
      h('span', { class: 'chev' + (closed ? ' shut' : '') }, icon('chevron', 18)),
      h('div', { class: 'grow' }, h('div', { class: 'title ellipsis' }, sub ? sub.name : 'Добавлены вручную'),
        sub?.updatedAt && h('div', { class: 'meta' }, ago(sub.updatedAt))),
      h('span', { class: 'count' }, list.length),
      sub && tool('refresh', 'Обновить подписку', safe(async () => { const r = await call('refreshSubscription', sub.id); toast(`Обновлено: ${r.count} серверов`); })),
      tool('gauge', S.pinging ? `Проверяю ${S.pinging.done}/${S.pinging.total}` : 'Проверить всю подписку', () => runPing(id), !!S.pinging && (S.pinging.scope === id || S.pinging.scope === 'all')),
      sub && h('div', { class: 'menu-wrap' },
        tool('dots', 'Ещё', () => { openMenu = openMenu === id ? null : id; draw(); }),
        openMenu === id && h('div', { class: 'menu' },
          h('button', { onclick: safe(async () => { openMenu = null; if (confirm(`Удалить подписку «${sub.name}» целиком вместе со всеми её серверами?`)) await call('removeSubscription', sub.id); else draw(); }) }, 'Удалить подписку целиком')))),
    !closed && ui && h('div', { class: 'traffic' },
      h('div', { class: 'bar' }, h('i', { style: `width:${ui.total ? Math.min(100, (used / ui.total) * 100) : 0}%` })),
      h('div', { class: 'meta' }, `${ui.total ? '' : '∞ | '}${(used / 1024 ** 3).toFixed(2)} GB / ${ui.total ? (ui.total / 1024 ** 3).toFixed(0) + ' GB' : '∞'}` + (ui.expire ? ` · до ${new Date(ui.expire * 1000).toLocaleDateString('ru-RU')}` : ''))),
    !closed && h('div', { class: 'srvlist' }, list.map((x, i) => serverLine(x, i))));
}

/* ---- панели главной: доступность серверов, мосты, живой лог, диагностика ---- */
const logCls = (l) => (/error|fatal|fail|ошибк|не удалось|неожиданно|не принял|недоступ/i.test(l) ? 'l-err' : /warn|предупр|попытк|пробую|занят|отключ/i.test(l) ? 'l-warn' : /подключено|готово|доступно|успешно|started|ok\b/i.test(l) ? 'l-ok' : '');

function availPanel() {
  const rows = S.servers.map((x) => ({ x, a: availOf(x) }));
  const up = rows.filter((r) => r.a.cls === 'up').length, down = rows.filter((r) => r.a.cls === 'down').length;
  rows.sort((p, q) => ({ up: 0, unk: 1, down: 2 }[p.a.cls] - { up: 0, unk: 1, down: 2 }[q.a.cls]) || ((p.a.ms ?? 1e9) - (q.a.ms ?? 1e9)));
  const pg = S.pinging;
  return h('div', { class: 'panel' },
    h('div', { class: 'panel-head' },
      h('div', { class: 'grow' }, h('div', { class: 'title' }, 'Серверы сейчас'), h('div', { class: 'meta' }, S.servers.length ? `работают ${up} · не отвечают ${down} · не проверены ${rows.length - up - down}` : 'список пуст')),
      h('button', { class: 'btn small', disabled: !!pg || !S.servers.length, onclick: () => runPing('all') }, pg ? `${pg.done}/${pg.total}` : 'Проверить')),
    pg && h('div', { class: 'bar scan' }, h('i', { style: `width:${Math.round((pg.done / pg.total) * 100)}%` })),
    h('div', { class: 'avail' }, rows.slice(0, 10).map(({ x, a }) => h('div', { class: 'arow', onclick: safe(() => call('selectServer', x.id)) },
      h('i', { class: 'dot ' + a.cls }), h('span', { class: 'ellipsis grow' + (x.id === S.selectedServerId ? ' cur' : '') }, nameNodes(x.name)), ...pingCells(a, x.id)))),
    rows.length > 10 && h('div', { class: 'meta', style: 'padding:6px 4px 0' }, `ещё ${rows.length - 10} на вкладке «Серверы»`));
}

// Мосты прямо на главной: цепочки «вы → мост → выход», быстрый выбор и добавление
function bridgePanel() {
  const byId = new Map(S.servers.map((x) => [x.id, x]));
  const chains = S.servers.filter((x) => x.via && byId.has(x.via));
  const opts = (selected, empty) => [h('option', { value: '' }, empty), ...S.servers.map((x) => h('option', { value: x.id, selected: x.id === selected }, plainName(x.name)))];
  const row = (x) => {
    const bridge = byId.get(x.via); const a = availOf(bridge);
    return h('div', { class: 'brow2' },
      h('i', { class: 'dot ' + a.cls, title: 'Мост: ' + a.text }),
      h('div', { class: 'grow' }, h('div', { class: 'title ellipsis' }, nameNodes(x.name)), h('div', { class: 'meta ellipsis' }, `вы → ${plainName(bridge.name)} → ${plainName(x.name)}`)),
      x.id === S.selectedServerId ? h('span', { class: 'tag hi' }, 'выбран') : h('button', { class: 'btn small', onclick: safe(() => call('selectServer', x.id)) }, 'Выбрать'),
      h('button', { class: 'ibtn', title: 'Убрать мост', onclick: safe(() => call('setVia', x.id, null)) }, icon('trash', 16)));
  };
  return h('div', { class: 'panel' },
    h('div', { class: 'panel-head' }, h('div', { class: 'grow' }, h('div', { class: 'title' }, 'Мосты'), h('div', { class: 'meta' }, chains.length ? `цепочек: ${chains.length}` : 'трафик через промежуточный сервер')),
      h('button', { class: 'link', onclick: () => go('bridges') }, 'WARP и все мосты')),
    chains.slice(0, 4).map(row),
    chains.length > 4 && h('div', { class: 'meta' }, `ещё ${chains.length - 4} на вкладке «Мосты и WARP»`),
    h('div', { class: 'bform' },
      h('select', { onchange: (e) => { bridgeDraft.exit = e.target.value; } }, opts(bridgeDraft.exit, 'Выходной сервер…')),
      h('span', { class: 'meta' }, 'через'),
      h('select', { onchange: (e) => { bridgeDraft.via = e.target.value; } }, opts(bridgeDraft.via, 'Мост…')),
      h('button', { class: 'btn small primary', onclick: safe(async () => {
        if (!bridgeDraft.exit || !bridgeDraft.via) { toast('Выберите выходной сервер и мост', true); return; }
        await call('setVia', bridgeDraft.exit, bridgeDraft.via); bridgeDraft = { exit: '', via: '' }; toast('Мост добавлен');
      }) }, 'Добавить')));
}

function logPanel() {
  const last = logs.slice(-9);
  return h('div', { class: 'panel' },
    h('div', { class: 'panel-head' }, h('div', { class: 'grow' }, h('div', { class: 'title' }, 'Живой лог')),
      h('button', { class: 'link', onclick: () => go('logs') }, 'Все логи')),
    h('div', { class: 'minilog' }, last.length ? last.map((l) => h('div', { class: 'lline ' + logCls(l) }, l)) : h('div', { class: 'meta' }, 'Здесь появятся события подключения и проверок.')));
}

let diag = null; // null | 'run' | результаты
const runDiag = safe(async () => {
  diag = 'run'; render();
  try { diag = await call('diagnose'); } finally { if (diag === 'run') diag = null; render(); }
});
function diagCard() {
  if (!diag) return null;
  const mark = { ok: '✓', warn: '!', fail: '✕' };
  return h('div', { class: 'panel diag' },
    h('div', { class: 'panel-head' }, h('div', { class: 'grow title' }, 'Диагностика'),
      diag !== 'run' && h('button', { class: 'link', onclick: () => { call('copy', diag.map((r) => `${r.title}: ${r.level} — ${r.detail}`).join('\n')); toast('Результат скопирован'); } }, 'Копировать'),
      h('button', { class: 'link', onclick: () => { diag = null; render(); } }, 'Закрыть')),
    diag === 'run' ? h('div', { class: 'meta scanning' }, 'Проверяю ядра, порты, сервер и интернет…')
      : diag.map((r, i) => h('div', { class: 'drow ' + r.level, style: `--i:${i}` }, h('span', { class: 'dmark' }, mark[r.level]),
        h('div', { class: 'grow' }, h('div', { class: 'title' }, r.title), h('div', { class: 'meta' }, r.detail)))));
}

/* ---- главный экран: собирается один раз, дальше обновляются только изменившиеся части ----
   Раньше страница пересоздавалась на каждое событие (строка лога, пинг, смена статуса): анимации начинались заново,
   кнопка и орбиты дёргались. Теперь у кнопки подключения и орбит живые узлы, у остального есть «подпись» данных. */
let HM = null;
const AWG_URL = 'https://github.com/amnezia-vpn/amneziawg-windows-client/releases';
/* ---- быстрые действия главной: WARP, Zapret, автоподбор сервера ---- */
let warpToggling = false;
const toggleWarp = safe(async () => {
  if (warpToggling) return;
  const on = !S.warp?.on;
  warpToggling = true; if (HM) refreshHome();
  if (on && !S.warp?.configured) toast('Создаю WARP в Cloudflare, это займёт несколько секунд…');
  try { await call('setWarp', on); toast(on ? 'WARP включён' : 'WARP выключен'); } finally { warpToggling = false; render(); }
});
/* режим WARP одной кнопкой: Выкл / Поверх сервера / Только WARP */
const setWarpMode = safe(async (v) => {
  if (warpToggling) return;
  const w = S.warp ?? {};
  if (v === 'off' ? !w.on : w.on && w.mode === v) return;
  warpToggling = true; render();
  if (v !== 'off' && !w.configured) toast('Создаю WARP в Cloudflare, это займёт несколько секунд…');
  try {
    if (v === 'off') { await call('setWarp', false); toast('WARP выключен'); }
    else { await call('setWarp', true, v); toast(v === 'solo' ? 'Только WARP' : 'WARP поверх сервера'); }
  } finally { warpToggling = false; render(); }
});
const toggleZapretHome = safe(async () => { await call('zapretToggle', !S.zapret?.enabled); });
const autoNow = safe(async () => {
  toast('Ищу лучший сервер…');
  const id = await call('autoConnect', { mode: 'fastest' });
  const name = S.servers.find((x) => x.id === id)?.name;
  toast(name ? `Самый быстрый: ${plainName(name)}` : 'Подключено');
});

const sec = (name, sig, build) => {
  if (!HM.el[name] || HM.sig[name] === sig) return; // в компактном виде части панелей нет
  HM.sig[name] = sig;
  HM.el[name].replaceChildren(...[build()].flat(Infinity).filter(Boolean));
};
const setCls = (el, c) => { if (el.className !== c) el.className = c; };
const STATE_TEXT = { off: 'Нажмите, чтобы подключиться', connecting: 'Подключаюсь…', on: 'Подключено', error: 'Не удалось подключиться' };

/* ===== Вид главной: раскладка и блоки (хранится только в этом окне) ===== */
const HOME_BLOCKS = { stats: 'Сводка (доступно, отклик, режим)', ip: 'Мой IP и сервер', avail: 'Серверы сейчас', bridges: 'Мосты', log: 'Живой лог' };
// флаг страны из кода (PL → 🇵🇱)
const flagOf = (cc) => (/^[A-Z]{2}$/.test(cc ?? '') ? String.fromCodePoint(...[...cc].map((c) => 0x1f1e6 + c.charCodeAt(0) - 65)) : '🌍');
let exitIp = null, exitAsked = '';
function ipPanel() {
  const st = S.status;
  const key = st.state === 'on' ? `${st.since}|${S.selectedServerId}` : '';
  if (key && exitAsked !== key) { exitAsked = key; exitIp = null; call('exitInfo').then((r) => { exitIp = r; if (HM) { HM.sig.ip = null; refreshHome(); } }, () => {}); }
  const srv = S.servers.find((x) => x.id === S.selectedServerId);
  return h('div', { class: 'panel' },
    h('div', { class: 'panel-head' }, h('div', { class: 'grow' }, h('div', { class: 'title' }, 'Мой IP'), h('div', { class: 'meta' }, st.state === 'on' ? 'так вас видят сайты через VPN' : 'подключитесь, чтобы узнать'))),
    st.state === 'on' && h('div', { class: 'ipline' }, exitIp ? [h('span', { class: 'ipflag' }, flagOf(exitIp.country)), h('b', {}, exitIp.ip), h('span', { class: 'meta' }, ` ${exitIp.country}`)] : h('span', { class: 'meta' }, 'узнаю…')),
    srv && h('div', { class: 'meta', style: 'margin-top:6px' }, `Сервер: ${plainName(srv.name)} · ${String(srv.protocol).toUpperCase()}${srv.endpoint ? ` · ${srv.endpoint}` : ''}`));
}
// последний замер «Проверить соединение»: остаётся на главной, пока подключены к тому же серверу
let lastCheck = null; // { ms, at, id, since, err }
const checkNow = safe(async () => {
  if (S.status.state !== 'on') { toast('Сначала подключитесь', true); return; }
  const mark = { id: S.selectedServerId, since: S.status.since };
  if (lastCheck?.busy && lastCheck.id === mark.id && lastCheck.since === mark.since) return;
  lastCheck = { ...mark, busy: true }; refreshHome();
  // ответ может потеряться (переподключение, смена правил): больше 12 секунд не ждём, иначе «проверяю…» висит вечно
  const timeout = new Promise((_, rej) => setTimeout(() => rej(new Error('нет ответа')), 12000));
  try { lastCheck = { ...mark, ms: await Promise.race([call('checkConnection'), timeout]), at: Date.now() }; }
  catch (e) { lastCheck = { ...mark, err: e.message, at: Date.now() }; }
  if (HM) refreshHome();
});
function paintPing() {
  if (!HM?.ping) return;
  const st = S.status;
  // после подключения пинг замеряется сам, кнопку нажимать не нужно
  if (st.state === 'on' && st.since && !(lastCheck && lastCheck.since === st.since && lastCheck.id === S.selectedServerId)) {
    lastCheck = { id: S.selectedServerId, since: st.since, busy: true };
    setTimeout(() => { lastCheck = null; checkNow(); }, 1500);
  }
  const c = lastCheck && st.state === 'on' && lastCheck.id === S.selectedServerId && lastCheck.since === st.since ? lastCheck : null;
  const cls = !c ? '' : c.busy ? 'busy' : c.err ? 'bad' : c.ms < 150 ? 'ok' : c.ms < 400 ? 'mid' : 'bad';
  const text = !c ? '' : c.busy ? 'проверяю…' : c.err ? 'нет ответа' : `${c.ms} мс`;
  setCls(HM.ping, 'pingline ' + cls);
  if (HM.ping.dataset.t !== text) {
    HM.ping.dataset.t = text;
    HM.ping.replaceChildren(...(text ? [icon('bolt', 14), ' ' + text] : []));
    HM.ping.title = c?.at ? `Пинг через VPN, замер в ${new Date(c.at).toLocaleTimeString()}` : '';
  }
}
function homeLayout() {
  let v = {};
  try { v = JSON.parse(localStorage.getItem('homeLayout') || '{}'); } catch { /* ignore */ }
  const order = [...new Set([...(v.order ?? []).filter((k) => HOME_BLOCKS[k]), ...Object.keys(HOME_BLOCKS)])];
  return { mode: ['split', 'one', 'compact'].includes(v.mode) ? v.mode : 'split', order, hidden: (v.hidden ?? []).filter((k) => HOME_BLOCKS[k]) };
}
function setHomeLayout(patch) {
  try { localStorage.setItem('homeLayout', JSON.stringify({ ...homeLayout(), ...patch })); } catch { /* ignore */ }
  redrawHome();
}
// главная обычно обновляется по кусочкам; при смене раскладки её надо построить заново
function redrawHome() { HM = null; draw(); }

function pageHome() {
  HM = { el: {}, sig: {} };
  const box = (name, cls = '') => (HM.el[name] = h('div', { class: cls }));
  timerEl = HM.timer = h('div', { class: 'timer' }, '00:00:00');
  // как в INCY: ↑ отдача · время · ↓ загрузка, под скоростью — сколько всего передано за подключение
  const spd = (dir, arrow) => {
    const val = h('b', {}, '0 Б/с'), total = h('small', {}, '');
    HM[dir] = { val, total };
    return h('div', { class: 'spd ' + dir, title: dir === 'up' ? 'Отдача' : 'Загрузка' }, h('span', { class: 'arr' }, arrow), h('div', { class: 'spdv' }, val, total));
  };
  HM.speedRow = h('div', { class: 'speedrow' }, spd('up', '↑'), h('div', { class: 'spd mid' }, icon('clock', 18), HM.timer), spd('down', '↓'));
  HM.mem = h('div', { class: 'memline' });
  HM.ping = h('div', { class: 'pingline' });
  HM.power = h('button', { class: 'power off', onclick: safe(() => call('toggle')) }, h('img', { class: 'appicon', src: iconSrc(S.settings.appIcon), alt: '' }));
  HM.orb = h('div', { class: 'orb off' },
    h('i', { class: 'wave' }), h('i', { class: 'wave w2' }), h('i', { class: 'wave w3' }),
    h('i', { class: 'orbit o1' }, h('b')), h('i', { class: 'orbit o2' }, h('b')), h('i', { class: 'orbit o3' }, h('b')), HM.power);
  HM.stateEl = h('div', { class: 'sub state-text off' });
  const hero = h('div', { class: 'hero' }, HM.speedRow, HM.orb, box('srv', 'srvname ellipsis'), HM.stateEl, h('div', { class: 'flex center hero-meta' }, HM.ping, HM.mem),
    h('div', { class: 'flex center' },
      h('button', { class: 'link', onclick: checkNow }, 'Проверить соединение'),
      h('button', { class: 'link', title: 'Подключиться к лучшему серверу по настройкам автоподключения', onclick: autoNow }, 'Авто-выбор сервера'),
      h('button', { class: 'link', onclick: () => runDiag() }, 'Диагностика')));
  const L = homeLayout();
  const actions = h('div', { class: 'actions' },
    h('button', { class: 'btn big', onclick: () => go('servers') }, icon('plus', 18), ' Добавить'),
    h('button', { class: 'btn big', onclick: pasteAdd }, icon('clip', 18), ' Вставить'),
    h('button', { class: 'btn big sq', title: 'Все серверы', onclick: () => go('servers') }, icon('servers', 18)));
  const side = L.order.filter((k) => !L.hidden.includes(k));
  const sideBox = (k) => box(k, k === 'stats' ? 'stats home-sec' : 'home-sec');
  const top = [box('offline'), box('modes', 'modes')];
  const below = [box('diag'), box('banners')];
  let root;
  if (L.mode === 'compact') {
    // как компактный вид INCY: весь экран под подписку, включение — полоской снизу
    HM.bar = h('button', { class: 'cbar-power off', title: 'Подключить / отключить', onclick: safe(() => call('toggle')) }, h('i'));
    HM.barState = h('div', { class: 'sub' });
    root = h('div', { class: 'home-compact' },
      h('div', { class: 'home-main' }, ...top, actions, ...below, box('sub')),
      h('div', { class: 'cbar' }, HM.bar, h('div', { class: 'grow ellipsis' }, box('srv', 'srvname ellipsis'), HM.barState), HM.speedRow));
  } else if (L.mode === 'one') {
    // одна колонка: кнопка по центру, сводка под ней, ниже подписка и остальные блоки
    const rest = side.filter((k) => k !== 'stats');
    // кнопка по центру, под ней сводка; ниже две колонки: слева подписка, справа «Серверы сейчас», мосты и лог
    root = h('div', { class: 'home-one' }, ...top, hero, side.includes('stats') && sideBox('stats'), ...below,
      h('div', { class: 'home-cols' }, h('div', { class: 'home-col' }, actions, box('sub')), rest.length > 0 && h('div', { class: 'home-col' }, ...rest.map(sideBox))));
  } else {
    root = h('div', { class: 'home-grid' },
      h('div', { class: 'home-main' }, ...top, hero, ...below, actions, box('sub')),
      h('div', { class: 'home-side' }, ...side.map((k) => box(k, k === 'stats' ? 'stats' : ''))));
  }
  refreshHome();
  return [root];
}

// скорость и объём на главной: те же данные, что у панели (событие «traffic»)
function homeTraffic() {
  if (!HM?.up) return;
  const on = S.status.state === 'on';
  const t = on ? S.traffic : null;
  const put = (el, v) => { if (el.textContent !== v) el.textContent = v; };
  put(HM.up.val, fmtSpeed(t?.upSpeed ?? 0));
  put(HM.down.val, fmtSpeed(t?.downSpeed ?? 0));
  put(HM.up.total, t?.up != null ? `${tr('всего')} ${fmtBytes(t.up)}` : '');
  put(HM.down.total, t?.down != null ? `${tr('всего')} ${fmtBytes(t.down)}` : '');
  setCls(HM.speedRow, 'speedrow' + (on ? ' on' : ''));
  // память ядра: «12.0 МБ · Норма»
  const m = t?.memory;
  if (!m) { put(HM.mem, ''); return; }
  const [lvl, word] = m < 150 * 2 ** 20 ? ['ok', 'Норма'] : m < 400 * 2 ** 20 ? ['mid', 'Много'] : ['bad', 'Очень много'];
  setCls(HM.mem, 'memline ' + lvl);
  HM.mem.replaceChildren(icon('chip', 15), ` ${(m / 2 ** 20).toFixed(1)} ${tr('МБ')} · ${tr(word)}`);
  HM.mem.title = tr('Память, которую занимает ядро VPN');
}

function refreshHome() {
  const st = S.status, s = S.settings;
  const server = S.servers.find((x) => x.id === S.selectedServerId);
  const win = S.platform === 'win32';

  setCls(HM.orb, 'orb ' + st.state); setCls(HM.power, 'power ' + st.state);
  if (HM.bar) {
    setCls(HM.bar, 'cbar-power ' + st.state);
    if (HM.barState.textContent !== STATE_TEXT[st.state]) HM.barState.textContent = STATE_TEXT[st.state];
  }
  HM.power.title = STATE_TEXT[st.state];
  setCls(HM.stateEl, 'sub state-text ' + st.state);
  if (HM.stateEl.textContent !== STATE_TEXT[st.state]) HM.stateEl.textContent = STATE_TEXT[st.state];
  HM.timer.textContent = st.state === 'on' ? fmtTime(Date.now() - st.since) : '00:00:00';
  homeTraffic();
  paintPing();
  sec('srv', server?.name ?? '', () => (server ? nameNodes(server.name) : h('span', { class: 'muted' }, 'Сервер не выбран')));

  sec('offline', String(offline), () => offline && h('div', { class: 'banner err' }, OFFLINE_TEXT));
  sec('modes', JSON.stringify([s.tun, s.systemProxy, s.lan, s.mode, S.warp?.on, warpToggling, S.zapret?.enabled, S.zapret?.runtime?.running]), () => [
    Chip('TUN', s.tun, () => patchSettings({ tun: !s.tun })),
    Chip('Системный прокси', s.systemProxy, () => patchSettings({ systemProxy: !s.systemProxy })),
    Chip('LAN', s.lan, () => patchSettings({ lan: !s.lan })),
    Chip(warpToggling ? 'WARP…' : 'WARP', !!S.warp?.on, toggleWarp),
    Chip('Zapret', !!S.zapret?.enabled, toggleZapretHome),
    Seg([['rules', 'Правила'], ['global', 'Глобально']], s.mode, (v) => patchSettings({ mode: v }))]);

  sec('diag', diag === 'run' ? 'run' : JSON.stringify(diag), diagCard);

  // уведомления стоят ПОД кнопкой: так при подключении кнопка не прыгает вниз-вверх
  sec('banners', JSON.stringify([S.killSwitch?.active, S.killSwitch?.reason, core && [core.xray, core.singbox, core.awg], progress?.text, S.admin, S.tunReady, tunGranting, win && s.tun, st.state === 'error' ? st.error : '', st.warnings, server && [server.id, server.engines, server.hybrid], S.warp?.on && S.warp.mode, S.update?.available && S.update.latest]), () => {
    const kids = [];
    if (S.update?.available) kids.push(h('div', { class: 'banner' }, h('div', { class: 'title' }, `Доступна новая версия UniConnect ${S.update.latest}`),
      h('div', { class: 'flex', style: 'margin-top:8px' },
        h('button', { class: 'btn primary small', onclick: safe(async () => { const r = await call('installUpdate'); toast(r?.started ? 'Обновляю… UniConnect перезапустится сам' : 'Открыл страницу релиза'); }) }, 'Обновить'),
        h('button', { class: 'btn small', onclick: () => { page = 'settings'; enter = true; draw(); } }, 'Подробнее'))));
    if (S.killSwitch?.active) kids.push(h('div', { class: 'banner bad' },
      h('div', { class: 'title' }, 'Интернет заблокирован аварийным отключением'),
      h('div', { class: 'sub' }, `VPN отключился сам${S.killSwitch.reason ? ` (${S.killSwitch.reason})` : ''}, поэтому весь трафик мимо VPN заблокирован. Блокировка снимется сама, как только VPN подключится.`),
      h('div', { class: 'flex', style: 'margin-top:10px' },
        h('button', { class: 'btn primary', onclick: safe(() => call('connect')) }, 'Подключить снова'),
        h('button', { class: 'btn', onclick: safe(async () => { await call('killSwitchRelease'); toast('Интернет разблокирован'); }) }, 'Вернуть интернет без VPN'))));
    if (S.warp?.on) kids.push(h('div', { class: 'banner info small' }, S.warp.mode === 'solo'
      ? 'WARP включён: трафик идёт напрямую в Cloudflare WARP, без вашего сервера.'
      : `WARP включён: трафик идёт через ваш сервер и дальше через Cloudflare WARP${server?.hybrid ? ' (гибридный режим: Xray + sing-box)' : ''}.`));
    const have = (e) => (e === 'xray' ? core?.xray : e === 'awg' ? core?.awg : e === 'uni' ? core?.uni : core?.singbox);
    const coreBanner = (title, text, which) => h('div', { class: 'banner warn' }, h('div', { class: 'title' }, title), h('div', { class: 'sub' }, text),
      h('div', { class: 'flex', style: 'margin-top:10px' }, h('button', { class: 'btn primary', disabled: !!progress, onclick: safe(() => installCore(which)) }, progress ? progress.text : 'Скачать')));
    if (st.state === 'error') {
      kids.push(h('div', { class: 'banner err' }, st.error, h('div', { class: 'flex', style: 'margin-top:8px' },
        h('button', { class: 'btn small', onclick: () => { call('copy', st.error); toast('Скопировано'); } }, 'Копировать'),
        h('button', { class: 'btn small', onclick: () => runDiag() }, 'Диагностика'),
        h('button', { class: 'btn small', onclick: () => go('logs') }, 'Открыть логи'))));
    }
    if (core && !core.uni && !core.xray && !core.singbox) kids.push(coreBanner('Ядра не установлены', 'Один раз скачайте ядра Xray и sing-box (с официальных сайтов), wintun.dll и гео-базы.', 'all'));
    else if (core && server?.engines?.length && !server.engines.some(have)) {
      if (server.engines[0] === 'awg') {
        kids.push(h('div', { class: 'banner warn' }, h('div', { class: 'title' }, 'Для этого сервера нужен AmneziaWG for Windows'),
          h('div', { class: 'sub' }, 'Установите его и перезапустите UniConnect. Если он стоит не в стандартной папке, укажите путь к amneziawg.exe в Настройки → Ядра.'),
          h('div', { class: 'flex', style: 'margin-top:10px' }, h('button', { class: 'btn primary', onclick: () => window.open(AWG_URL) }, 'Открыть страницу загрузки'))));
      } else kids.push(coreBanner(`Для этого сервера нужно ядро ${ENGINE_LABEL[server.engines[0]]}`, 'Скачайте его, это займёт около минуты.', server.engines[0]));
    }
    if (win && s.tun && !S.admin) kids.push(h('div', { class: 'banner warn' }, 'Нет прав администратора: TUN работать не будет, останется системный прокси. Запускайте через UniConnect.exe.'));
    // macOS / Linux: права для TUN выдаются ядрам один раз (окно пароля системы)
    if (!win && S.platform && s.tun && !S.tunReady && (core?.xray || core?.singbox)) kids.push(h('div', { class: 'banner warn' },
      h('div', { class: 'title' }, 'Режиму TUN нужны права'),
      h('div', { class: 'sub' }, S.platform === 'darwin'
        ? 'Чтобы весь трафик шёл через VPN, ядрам нужно один раз разрешить создавать сетевой адаптер. macOS спросит пароль администратора. Пока работает системный прокси.'
        : 'Чтобы весь трафик шёл через VPN, ядрам нужно один раз разрешить создавать сетевой адаптер (cap_net_admin). Система спросит пароль. Пока работает системный прокси.'),
      h('div', { class: 'flex', style: 'margin-top:10px' }, h('button', { class: 'btn primary', disabled: tunGranting, onclick: grantTun }, tunGranting ? 'Жду пароль…' : 'Разрешить TUN'))));
    for (const w of st.warnings ?? []) kids.push(h('div', { class: 'banner warn small' }, w));
    return kids;
  });

  const groups = [...S.subscriptions.map((sub) => ({ sub, list: S.servers.filter((x) => x.subId === sub.id) })), { sub: null, list: S.servers.filter((x) => !x.subId) }].filter((g) => g.list.length);
  const cur = groups.find((g) => g.list.some((x) => x.id === S.selectedServerId)) ?? groups[0];
  sec('sub', JSON.stringify([cur?.sub?.id, cur?.sub?.updatedAt, cur?.sub?.userinfo, cur?.list.map((x) => { const a = availOf(x); return [x.id, x.name, x.locked, x.supported, x.via, a.cls, a.ms]; }), S.selectedServerId, [...collapsed], openMenu, S.pinging && [S.pinging.scope, S.pinging.pending], groups.length, s.ping?.display]), () => cur
    ? [h('div', { class: 'label' }, 'ТЕКУЩАЯ ПОДПИСКА'), subCard(cur.sub, cur.list), groups.length > 1 && h('div', { class: 'sub', style: 'text-align:center;margin-top:10px' }, `Ещё подписок: ${groups.length - 1}, на вкладке «Серверы»`)]
    : h('div', { class: 'sub', style: 'text-align:center;margin-top:18px' }, 'Серверов пока нет. Нажмите «Вставить», скопировав ссылку подписки, ссылки vless:// или конфиг WireGuard / AmneziaWG'));

  const cur2 = server ? availOf(server) : null;
  const upN = S.servers.filter((x) => availOf(x).cls === 'up').length;
  const realMs = lastCheck && st.state === 'on' && lastCheck.id === S.selectedServerId && lastCheck.since === st.since && lastCheck.ms != null ? lastCheck.ms : null;
  sec('stats', JSON.stringify([realMs, upN, S.servers.length, cur2?.ms, st.state, st.tun, st.engine, s.lan, S.lanAddresses?.[0]]), () => [
    h('div', { class: 'stat' }, h('div', { class: 'meta' }, 'Доступно'), h('div', { class: 'big' }, `${upN}`, h('small', {}, ` / ${S.servers.length}`))),
    h('div', { class: 'stat', title: realMs != null ? 'Пинг через VPN (последняя проверка соединения)' : 'Пинг до сервера' }, h('div', { class: 'meta' }, realMs != null ? 'Пинг через VPN' : 'Отклик'), h('div', { class: 'big' }, realMs ?? (cur2 && cur2.ms != null ? `${cur2.ms}` : '—'), h('small', {}, ' мс'))),
    h('div', { class: 'stat' }, h('div', { class: 'meta' }, 'Режим'), h('div', { class: 'big sm' }, st.state === 'on' ? (st.engine === 'awg' ? 'AWG' : st.tun ? 'TUN' : 'Прокси') : '—'), s.lan && S.lanAddresses?.[0] && h('div', { class: 'meta' }, `LAN ${S.lanAddresses[0]}`))]);

  sec('ip', JSON.stringify([st.state, st.since, S.selectedServerId, exitIp]), ipPanel);
  sec('avail', JSON.stringify([S.servers.map((x) => { const a = availOf(x); return [x.id, x.name, a.cls, a.ms]; }), S.selectedServerId, S.pinging, s.ping?.display]), availPanel);
  const brSig = [S.servers.map((x) => [x.id, x.name, x.via, availOf(x).cls, availOf(x).ms]), bridgeDraft, S.selectedServerId];
  sec('bridges', JSON.stringify(brSig), bridgePanel);
  sec('log', `${logs.length}|${logs[logs.length - 1] ?? ''}`, logPanel);
}

async function installCore(which = 'all') {
  progress = { text: 'Начинаю…', p: 0 }; render();
  try { core = await call('installCore', which); toast('Готово'); } finally { progress = null; render(); }
}

/* ================= Проверка серверов: настройки (отдельная страница) ================= */
const PING_METHOD_INFO = {
  uni: 'Быстрый TCP до сервера. Работает честно и при включённом TUN: замер идёт мимо туннеля, а не до локального адаптера.',
  tcp: 'Обычное TCP-соединение с сервером. При включённом TUN может показывать 1–2 мс: отвечает сам TUN, а не сервер.',
  icmp: 'Системный ping до адреса сервера. Многие серверы ICMP не отвечают, это не значит, что они не работают.',
  get: 'Реальный отклик: временное ядро поднимает туннель через сервер и делает GET-запрос на тестовый URL. Дольше, но самый честный.',
  head: 'То же, что GET, но запрашиваются только заголовки: быстрее и без загрузки страницы.',
};
const PING_PRESETS = [['http://www.gstatic.com/generate_204', 'Google 204'], ['http://cp.cloudflare.com/generate_204', 'Cloudflare'], ['http://captive.apple.com/hotspot-detect.html', 'Apple']];
const OPT_SECTION = (title, ...kids) => [h('div', { class: 'label' }, title), h('div', { class: 'optbox' }, kids)];
const OptGrid = (opts, value, on) => h('div', { class: 'optgrid' }, opts.map(([v, l]) => h('button', { class: 'opt' + (v === value ? ' on' : ''), onclick: () => on(v) }, l)));

function pageSettingsPing() {
  const p = S.settings.ping;
  const set = (patch) => patchSettings({ ping: patch });
  const stepper = (label, desc, val, text, dec, inc) => h('div', { class: 'row' }, h('div', { class: 'grow' }, h('div', { class: 'title' }, label), h('div', { class: 'sub' }, desc)),
    h('div', { class: 'stepper' }, h('button', { class: 'ibtn', onclick: dec }, '−'), h('span', { class: 'sval' }, text), h('button', { class: 'ibtn', onclick: inc }, '+')));
  const http = p.method === 'get' || p.method === 'head';
  const urlInput = h('input', { type: 'text', value: p.url, placeholder: 'https://cp.cloudflare.com/', onchange: (e) => set({ url: e.target.value.trim() }) });
  const sample = { ms: 86 };
  return [
    h('div', { class: 'backhead' }, h('button', { class: 'ibtn round', title: 'Назад', onclick: () => go('servers') }, icon('chevron', 18)), h('h1', {}, 'Настройки пинга')),
    OPT_SECTION('ПРОТОКОЛ',
      OptGrid([['uni', 'UniConnect Ping'], ['tcp', 'TCP'], ['icmp', 'ICMP'], ['get', 'HTTP GET'], ['head', 'HTTP HEAD']], p.method, (v) => set({ method: v })),
      h('div', { class: 'sub optinfo' }, PING_METHOD_INFO[p.method])),
    OPT_SECTION('ОТОБРАЖЕНИЕ ПИНГА',
      OptGrid([['numbers', 'Цифры'], ['bars', 'Шкала'], ['both', 'Оба'], ['dots', 'Точки']], p.display, (v) => set({ display: v })),
      h('div', { class: 'preview' }, h('span', { class: 'meta' }, 'Так это выглядит в списке: '), ...pingCells(sample))),
    OPT_SECTION('ТЕСТОВЫЙ URL', urlInput,
      h('div', { class: 'meta', style: 'margin:10px 0 4px' }, http ? 'Пресеты' : 'Пресеты (используются только для HTTP GET и HEAD)'),
      PING_PRESETS.map(([u, l]) => h('button', { class: 'preset' + (p.url === u ? ' on' : ''), onclick: () => set({ url: u }) }, h('span', { class: 'grow' }, l), p.url === u && h('span', {}, '✓')))),
    OPT_SECTION('ТАЙМ-АУТ',
      stepper('Тайм-аут пинга', 'Максимальное время ожидания ответа', p.timeout, `${p.timeout / 1000}s`, () => set({ timeout: Math.max(1000, p.timeout - 1000) }), () => set({ timeout: Math.min(15000, p.timeout + 1000) })),
      stepper('Замеров на сервер', 'Берётся лучший результат', p.attempts, String(p.attempts), () => set({ attempts: Math.max(1, p.attempts - 1) }), () => set({ attempts: Math.min(5, p.attempts + 1) }))),
    h('div', { class: 'flex', style: 'margin-top:18px' }, h('button', { class: 'btn primary', disabled: !!S.pinging, onclick: () => runPing('all') }, S.pinging ? `Проверяю ${S.pinging.done}/${S.pinging.total}` : 'Проверить все серверы сейчас')),
  ];
}
// краткая карточка со ссылкой на страницу настроек пинга
function pingSettings() {
  const p = S.settings.ping;
  const names = { uni: 'UniConnect Ping', tcp: 'TCP', icmp: 'ICMP', get: 'HTTP GET', head: 'HTTP HEAD' };
  return h('div', { class: 'card flex' },
    h('div', { class: 'grow' }, h('div', { class: 'title' }, 'Как проверять серверы'), h('div', { class: 'sub' }, `${names[p.method]} · тайм-аут ${p.timeout / 1000} с · замеров ${p.attempts}` + (p.method === 'get' || p.method === 'head' ? ` · ${p.url}` : ''))),
    h('button', { class: 'btn', onclick: () => go('pingset') }, 'Настройки пинга'));
}

/* ================= Серверы ================= */
function pageServers() {
  const addBox = h('textarea', { placeholder: 'Ссылка подписки (https://…), ссылки vless:// vmess:// trojan:// ss:// по одной на строку или целый конфиг WireGuard / AmneziaWG ([Interface] …)', rows: 2 });
  const add = safe(async () => {
    const t = addBox.value.trim();
    if (!t) return;
    if (/^https?:\/\/\S+$/i.test(t)) { await addSub(t); }
    else { const r = await call('addLinks', t); toast(r.kind ? `Добавлен конфиг ${r.kind === 'amneziawg' ? 'AmneziaWG' : 'WireGuard'}` : `Добавлено: ${r.added}${r.bad ? `, не распознано: ${r.bad}` : ''}`, !r.added && !r.kind); }
    addBox.value = '';
  });
  const paste = safe(async () => { addBox.value = await navigator.clipboard.readText(); });

  const protos = ['all', ...new Set(S.servers.map((x) => x.protocol))];
  const q = search.toLowerCase();
  const match = (x) => (protoFilter === 'all' || x.protocol === protoFilter) && (!q || x.name.toLowerCase().includes(q));

  const srvRow = (x, i) => {
    const a = availOf(x);
    return h('div', { class: 'srv' + (x.id === S.selectedServerId ? ' sel' : '') + (x.supported ? '' : ' off'), style: `--i:${Math.min(i, 14)}`, onclick: safe(() => call('selectServer', x.id)) },
      h('i', { class: 'dot ' + a.cls, title: a.text }),
      h('div', { class: 'grow' }, h('div', { class: 'title ellipsis' }, nameNodes(x.name)),
        h('div', { class: 'flex', style: 'margin-top:4px' }, srvTags(x), !x.supported && h('span', { class: 'tag' }, 'не поддерживается'))),
      ...pingCells(a, x.id),
      x.locked
        ? h('span', { class: 'ibtn locked', title: LOCK_HINT, onclick: (e) => { e.stopPropagation(); toast(LOCK_HINT); } }, icon('lock', 16))
        : h('button', { class: 'btn small danger', title: 'Удалить', onclick: (e) => { e.stopPropagation(); safe(() => call('removeServer', x.id))(); } }, '✕'));
  };

  const groups = [...S.subscriptions.map((sub) => ({ sub, list: S.servers.filter((x) => x.subId === sub.id) })), { sub: null, list: S.servers.filter((x) => !x.subId) }];
  const groupEls = groups.map(({ sub, list }) => {
    const shown = list.filter(match);
    if (!list.length) return null;
    const ui = sub?.userinfo;
    const used = ui ? (ui.upload ?? 0) + (ui.download ?? 0) : null;
    const gid = sub?.id ?? 'manual';
    const up = list.filter((x) => availOf(x).cls === 'up').length;
    return h('div', { class: 'card' },
      h('div', { class: 'flex' },
        h('div', { class: 'grow' }, h('div', { class: 'title' }, sub ? sub.name : 'Добавлены вручную'),
          h('div', { class: 'sub' }, `${list.length} серверов · работают ${up}` + (sub?.updatedAt ? ` · обновлено ${new Date(sub.updatedAt).toLocaleString('ru-RU')}` : ''))),
        h('button', { class: 'btn small', disabled: !!S.pinging, onclick: () => runPing(gid) }, S.pinging?.scope === gid ? `${S.pinging.done}/${S.pinging.total}` : 'Проверить всех'),
        sub && h('button', { class: 'btn small', onclick: safe(async () => { const r = await call('refreshSubscription', sub.id); toast(`Обновлено: ${r.count} серверов`); }) }, 'Обновить'),
        sub && h('button', { class: 'btn small danger', onclick: safe(async () => { if (confirm(`Удалить подписку «${sub.name}» целиком вместе со всеми её серверами?`)) await call('removeSubscription', sub.id); }) }, 'Удалить подписку')),
      S.pinging?.scope === gid && h('div', { class: 'bar scan' }, h('i', { style: `width:${Math.round((S.pinging.done / S.pinging.total) * 100)}%` })),
      ui && h('div', {},
        h('div', { class: 'bar' }, h('i', { style: `width:${ui.total ? Math.min(100, (used / ui.total) * 100) : 0}%` })),
        h('div', { class: 'sub' }, `${fmtBytes(used)} / ${ui.total ? fmtBytes(ui.total) : '∞'}` + (ui.expire ? ` · до ${new Date(ui.expire * 1000).toLocaleDateString('ru-RU')}` : ' · без срока'))),
      sub && h('div', { class: 'sub lockline' }, icon('lock', 14), ' Серверы подписки нельзя удалять по одному, только подписку целиком.'),
      shown.map(srvRow), !shown.length && h('div', { class: 'sub' }, 'Нет серверов по фильтру'));
  });

  return [h('h1', {}, 'Серверы'),
    h('div', { class: 'card stack' }, addBox,
      h('div', { class: 'flex' },
        h('button', { class: 'btn primary', onclick: add }, 'Добавить'),
        h('button', { class: 'btn', onclick: paste }, 'Вставить из буфера'),
        h('div', { class: 'grow' }),
        h('button', { class: 'btn', disabled: !!S.pinging, onclick: () => runPing('all') }, S.pinging ? `Проверяю ${S.pinging.done}/${S.pinging.total}` : 'Проверить все'),
        h('button', { class: 'btn', onclick: safe(async () => { const r = await call('refreshAllSubscriptions'); toast(r.some((x) => x.error) ? r.find((x) => x.error).error : 'Подписки обновлены', r.some((x) => x.error)); }) }, 'Обновить подписки'))),
    pingSettings(),
    h('div', { class: 'flex', style: 'margin-bottom:14px' },
      h('input', { type: 'text', placeholder: 'Поиск серверов…', value: search, oninput: (e) => { search = e.target.value; clearTimeout(pageServers.t); pageServers.t = setTimeout(draw, 250); }, style: 'max-width:280px' }),
      protos.map((p) => Chip(p === 'all' ? 'Все' : p.toUpperCase(), protoFilter === p, () => { protoFilter = p; draw(); }))),
    groupEls, !S.servers.length && h('div', { class: 'sub' }, 'Пока пусто. Вставьте ссылку подписки или ссылки серверов выше.')];
}

/* ================= Приложения ================= */
const APP_MODES = [['default', 'По правилам'], ['vpn', 'VPN (TUN)'], ['proxy', 'Прокси', 'proxy'], ['direct', 'Напрямую', 'direct']];
function pageApps() {
  const saved = new Map(S.apps.map((a) => [exeKey(a.exe), a]));
  const setApp = safe(async (exe, patch) => {
    const cur = S.apps.find((a) => exeKey(a.exe) === exeKey(exe)) ?? { exe, mode: 'default' };
    const merged = { ...cur, ...patch };
    const next = S.apps.filter((a) => exeKey(a.exe) !== exeKey(exe)).map(({ exe, mode, server }) => ({ exe, mode, server }));
    if (merged.mode !== 'default') next.push({ exe, mode: merged.mode, server: merged.mode === 'direct' ? undefined : merged.server || undefined });
    await call('setApps', next);
  });
  const setMode = (exe, mode) => setApp(exe, { mode });
  const serverPick = (r) => {
    const cur = saved.get(exeKey(r.exe));
    if (!cur || !['vpn', 'proxy'].includes(cur.mode)) return null;
    return h('select', { class: 'appsrv', title: 'Через какой сервер пускать эту программу', onchange: (e) => setApp(r.exe, { server: e.target.value }) },
      h('option', { value: '' }, 'Сервер: как у основного'),
      h('optgroup', { label: 'По протоколу (берётся самый быстрый)' }, (S.protocols ?? []).map((p) => h('option', { value: 'proto:' + p, selected: cur.server === 'proto:' + p }, p.toUpperCase()))),
      h('optgroup', { label: 'Конкретный сервер' }, S.servers.map((x) => h('option', { value: x.id, selected: cur.server === x.id }, plainName(x.name)))));
  };
  // свой сервер для всей папки (Valorant + Riot, Discord…): ставится всем её процессам
  const serverOptions = (cur) => [
    h('option', { value: '' }, 'Сервер: как у основного'),
    h('optgroup', { label: 'По протоколу (берётся самый быстрый)' }, (S.protocols ?? []).map((p) => h('option', { value: 'proto:' + p, selected: cur === 'proto:' + p }, p.toUpperCase()))),
    h('optgroup', { label: 'Конкретный сервер' }, S.servers.map((x) => h('option', { value: x.id, selected: cur === x.id }, plainName(x.name))))];
  const folderServerPick = (f, sel) => {
    const mode = folderState(f, sel, (x) => x?.mode ?? 'default');
    if (!['vpn', 'proxy'].includes(mode)) return null;
    const cur = folderState(f, sel, (x) => x?.server ?? '');
    return h('select', { class: 'appsrv', title: 'Через какой сервер пускать всю папку', onchange: safe(async (e) => {
      const keys = new Set(f.exes.map(exeKey));
      const next = S.apps.map(({ exe, mode: m, server }) => (keys.has(exeKey(exe)) ? { exe, mode: m, server: e.target.value || undefined } : { exe, mode: m, server }));
      await call('setApps', next);
      toast(e.target.value ? `${f.name}: свой сервер` : `${f.name}: сервер как у основного`);
    }) }, serverOptions(typeof cur === 'string' ? cur : ''));
  };
  const setFolderMode = safe(async (f, mode) => {
    const keys = new Set(f.exes.map(exeKey));
    const next = S.apps.filter((a) => !keys.has(exeKey(a.exe))).map(({ exe, mode, server }) => ({ exe, mode, server }));
    if (mode !== 'default') for (const exe of f.exes) next.push({ exe, mode });
    await call('setApps', next);
    toast(mode === 'default' ? `${f.name}: по правилам` : `${f.name}: ${APP_MODES.find((m) => m[0] === mode)[1]} для ${f.exes.length} процессов`);
  });
  // программа отмечена во вкладке Zapret: пока режим не задан, она идёт мимо VPN и её обрабатывает Zapret
  const zapSet = new Set((S.zapret?.custom ?? []).map((c) => exeKey(c.exe)));
  const zapTag = (exes, sel) => {
    const n = exes.filter((e) => zapSet.has(exeKey(e))).length;
    if (!n) return null;
    const own = sel && sel !== true ? sel.mode && sel.mode !== 'default' : !!sel;
    return h('span', { class: 'tag zap' + (own ? '' : ' hi'), title: own
      ? 'Отмечена во вкладке Zapret, но здесь для неё задан свой режим — он важнее'
      : 'Отмечена во вкладке Zapret: идёт мимо VPN, обход блокировок делает Zapret. Чтобы пустить через VPN, выберите режим справа.' },
    exes.length > 1 && n < exes.length ? `Zapret ${n}/${exes.length}` : 'Zapret');
  };
  // добавленные файлы и вручную введённые программы по умолчанию идут через VPN; режим меняется в строке
  const addApps = async (rows) => {
    const next = S.apps.map(({ exe, mode, server }) => ({ exe, mode, server }));
    const have = new Set(next.map((a) => exeKey(a.exe)));
    for (const r of rows) if (!have.has(exeKey(r.exe))) { have.add(exeKey(r.exe)); next.push({ exe: r.exe, mode: 'vpn' }); }
    await call('setApps', next);
  };

  return [h('h1', {}, 'Приложения'),
    h('div', { class: 'banner warn' }, h('div', { class: 'title' }, 'Как это работает'),
      h('div', { class: 'sub' }, 'Для каждой программы или игры можно выбрать, как она ходит в сеть. VPN (TUN): весь трафик, включая UDP, идёт через VPN. Прокси: только через системный прокси, всё остальное идёт напрямую. Напрямую: мимо VPN полностью. По правилам: решает профиль маршрутизации. Игры автоматически не трогаются, режим выбираете вы. Для «VPN» и «Прокси» можно выбрать отдельный сервер или протокол: например, игру пустить через WireGuard, а браузер через VLESS. Обход блокировок Discord и YouTube без VPN настраивается на вкладке Zapret.')),
    appPicker({
      id: 'apps', title: 'Программы и игры',
      subtitle: 'Установленные программы и игры, запущенные процессы. Режим выбирается в строке; «Настроенные» показывает только те, для которых он задан.',
      selectedLabel: 'Настроенные', fileTitle: 'Выберите программу или игру', fileName: 'uniconnect-apps.json',
      selected: () => new Map(S.apps.map((a) => [exeKey(a.exe), a])),
      onAdd: addApps,
      onClear: () => call('setApps', []),
      exportData: () => S.apps.map(({ exe, mode, server }) => ({ exe, mode, server })),
      control: (r, sel) => h('div', { class: 'flex appctl' }, zapTag([r.exe], sel), serverPick(r), Seg(APP_MODES, sel?.mode ?? 'default', (m) => setMode(r.exe, m))),
      folderControl: (f, sel) => h('div', { class: 'flex appctl' }, zapTag(f.exes, folderState(f, sel, (x) => x?.mode ?? 'default') === 'default' ? null : true), folderServerPick(f, sel), Seg(APP_MODES, folderState(f, sel, (x) => x?.mode ?? 'default'), (m) => setFolderMode(f, m))),
    })];
}

/* ================= Маршрутизация ================= */
const ORDERS = ['block-direct-proxy', 'block-proxy-direct', 'direct-block-proxy', 'direct-proxy-block', 'proxy-block-direct', 'proxy-direct-block'];
const ORDER_NAMES = { block: 'Блок', direct: 'Напрямую', proxy: 'Прокси' };
const DNS_TYPES = [['DoH', 'DoH (HTTPS)'], ['DoT', 'DoT (TLS)'], ['DoU', 'DoU (UDP)'], ['TCP', 'TCP']];

/* ---- профили маршрутизации: готовые и свои ---- */
let profName = '';
function profilesCard() {
  const p = S.profile;
  const presets = S.profilePresets ?? [], mine = S.profiles ?? [];
  const apply = (fn, label) => safe(async () => {
    if (!confirm(`Заменить текущие правила маршрутизации профилем «${label}»?\nЧтобы не потерять свои правила, сначала сохраните текущий профиль.`)) return;
    const r = await fn(); bindingsDraft = null; toast(`Профиль «${r?.name ?? label}» включён`);
  });
  const nameInput = h('input', { type: 'text', placeholder: 'Название, например «Дом» или «Игры»', style: 'max-width:280px', value: profName || (mine.some((x) => x.name === p.name) ? p.name : ''), oninput: (e) => { profName = e.target.value; } });
  const save = safe(async () => {
    const r = await call('saveProfileAs', nameInput.value);
    profName = ''; toast(r.replaced ? 'Профиль обновлён' : 'Профиль сохранён');
  });
  return h('div', { class: 'card stack' }, h('h2', {}, 'Профили'),
    h('div', { class: 'sub' }, `Сейчас: ${p.name}. Готовый профиль заменяет правила «напрямую / через VPN / блок»; привязки серверов к доменам сохраняются. Свои настройки можно сохранить под именем и переключаться между ними.`),
    h('div', { class: 'profgrid' }, presets.map((x) => h('div', { class: 'prof' + (x.name === p.name ? ' on' : '') },
      h('div', { class: 'title' }, x.name), h('div', { class: 'meta grow' }, x.hint),
      h('button', { class: 'btn small' + (x.name === p.name ? '' : ' primary'), onclick: apply(() => call('applyProfilePreset', x.id), x.name) }, x.name === p.name ? 'Включён' : 'Применить')))),
    h('div', { class: 'title', style: 'margin-top:6px' }, 'Мои профили'),
    mine.length ? h('div', { class: 'stack' }, mine.map((x) => h('div', { class: 'row' },
      h('div', { class: 'grow' }, h('div', { class: 'title' }, x.name, x.name === p.name && h('span', { class: 'tag hi', style: 'margin-left:8px' }, 'текущий')),
        h('div', { class: 'meta' }, `сохранён ${new Date(x.savedAt).toLocaleString('ru-RU')}`)),
      h('button', { class: 'btn small primary', onclick: apply(() => call('loadProfile', x.id), x.name) }, 'Включить'),
      h('button', { class: 'btn small danger', onclick: safe(async () => { if (confirm(`Удалить профиль «${x.name}»?`)) { await call('deleteProfile', x.id); toast('Профиль удалён'); } }) }, 'Удалить'))))
      : h('div', { class: 'sub' }, 'Пока нет. Настройте правила ниже и сохраните их под своим именем.'),
    h('div', { class: 'flex' }, nameInput, h('button', { class: 'btn', onclick: save }, 'Сохранить текущий')));
}

/* ---- «Наборы»: сервисы по категориям, у каждого — куда слать ---- */
const SET_TARGETS = [['', 'Как в профиле'], ['direct', 'Напрямую'], ['proxy', 'Через VPN'], ['block', 'Блокировать']];
function serviceSetsView() {
  const chosen = S.settings.serviceSets ?? {};
  const setOne = safe(async (id, target) => {
    const next = { ...chosen };
    if (target) next[id] = target; else delete next[id];
    await patchSettings({ serviceSets: next });
  });
  const targetName = (t) => SET_TARGETS.find((x) => x[0] === t)?.[1] ?? plainName(S.servers.find((x) => x.id === t)?.name ?? 'сервер');
  const tile = (it) => {
    const cur = chosen[it.id] ?? '';
    const sel = h('select', { class: 'set-pick', onchange: (e) => setOne(it.id, e.target.value) },
      SET_TARGETS.map(([v, l]) => h('option', { value: v, selected: cur === v }, l)),
      S.servers.length && h('optgroup', { label: 'Через конкретный сервер' }, S.servers.map((x) => h('option', { value: x.id, selected: cur === x.id }, plainName(x.name)))));
    return h('div', { class: 'set-tile' + (cur ? ' on t-' + (['direct', 'proxy', 'block'].includes(cur) ? cur : 'server') : '') },
      h('div', { class: 'set-ico' }, it.icon), h('div', { class: 'grow' }, h('div', { class: 'title ellipsis' }, it.name), h('div', { class: 'meta' }, cur ? targetName(cur) : 'решает профиль')), sel);
  };
  const n = Object.keys(chosen).length;
  return [
    h('div', { class: 'banner info small' }, 'Выберите для сервиса, куда отправлять его трафик: напрямую, через VPN, через конкретный сервер (например, Claude через Польшу) или блокировать. Наборы важнее профиля, но правила программ на вкладке «Приложения» ещё важнее. Игры отдельно настраиваются там же папками.'),
    h('div', { class: 'flex', style: 'margin:10px 0' }, h('div', { class: 'grow meta' }, n ? `Включено наборов: ${n}` : 'Пока ничего не выбрано — всё решает профиль'),
      n > 0 && h('button', { class: 'btn small', onclick: safe(async () => { await patchSettings({ serviceSets: {} }); toast('Наборы сброшены'); }) }, 'Сбросить все')),
    ...(S.serviceSetCatalog ?? []).map((g) => h('div', { class: 'card' }, h('h2', {}, `${g.icon} ${g.name}`), h('div', { class: 'set-grid' }, g.items.map(tile)))),
  ];
}

function pageRouting() {
  const p = S.profile;
  const importBox = h('textarea', { placeholder: 'incy://routing/add/… или incy://routing/onadd/…', rows: 2 });
  const lists = {};
  const bind = bindingsDraft ?? (bindingsDraft = p.serverBindings.map((b) => ({ match: b.match.join(', '), server: b.server })));
  const dns = (key, title) => {
    const type = h('select', { onchange: safe((e) => call('updateProfile', { [key]: { type: e.target.value } })) }, DNS_TYPES.map(([v, l]) => h('option', { value: v, selected: p[key].type === v }, l)));
    const addr = h('input', { type: 'text', value: p[key].address, onchange: safe((e) => call('updateProfile', { [key]: { address: e.target.value.trim() } })) });
    return h('div', { class: 'row' }, h('div', { style: 'width:150px' }, h('div', { class: 'title' }, title)), h('div', { style: 'width:170px' }, type), h('div', { class: 'grow' }, addr));
  };
  const listBox = (group) => {
    const g = p.rules[group];
    lists[group] = { d: h('textarea', { rows: 8 }, g.domains.join('\n')), i: h('textarea', { rows: 5 }, g.ips.join('\n')) };
    return h('div', { style: routeTab === group ? '' : 'display:none' },
      h('div', { class: 'sub' }, 'Домены: domain:example.com, full:a.b.com, geosite:ru, regexp:…'), lists[group].d,
      h('div', { class: 'sub', style: 'margin-top:8px' }, 'IP: 1.2.3.0/24, geoip:ru'), lists[group].i);
  };
  const excl = h('textarea', { rows: 4 }, p.excludedRoutes.join('\n'));
  const saveLists = safe(async () => {
    const split = (t) => t.value.split(/\r?\n/).map((x) => x.trim()).filter(Boolean);
    const rules = {};
    for (const g of ['direct', 'proxy', 'block']) rules[g] = { domains: split(lists[g].d), ips: split(lists[g].i) };
    await call('updateProfile', { rules, excludedRoutes: split(excl) });
    toast('Списки сохранены');
  });
  const saveBind = safe(async () => {
    await call('updateProfile', { serverBindings: bind.map((b) => ({ match: b.match.split(/[,\n]/).map((x) => x.trim()).filter(Boolean), server: b.server })) });
    bindingsDraft = null; toast('Привязки сохранены');
  });

  const views = h('div', { class: 'seg route-views', style: 'margin:0 0 14px' },
    [['expert', '⚙️ Профили и списки'], ['sets', '🧩 Наборы']].map(([v, l]) => h('button', { class: routeView === v ? 'on' : '', onclick: () => { routeView = v; draw(); } }, l)));
  if (routeView === 'sets') return [h('h1', {}, 'Маршрутизация'), views, ...serviceSetsView()];
  return [h('h1', {}, 'Маршрутизация'), views,
    profilesCard(),
    h('div', { class: 'card stack' }, h('h2', {}, `Профиль: ${p.name}`), importBox,
      h('div', { class: 'flex' }, h('button', { class: 'btn primary', onclick: safe(async () => { const r = await call('importRouting', importBox.value); bindingsDraft = null; toast(`Импортирован профиль «${r.name}»`); }) }, 'Импортировать'))),
    h('div', { class: 'card' }, h('h2', {}, 'Основное'),
      Row('Всё остальное через VPN', 'Что не попало ни в одно правило', Switch(p.globalProxy, safe((v) => call('updateProfile', { globalProxy: v })))),
      Row('FakeDNS', 'Подмена адресов для маршрутизации по доменам. Выключает «снифинг только для маршрутов»', Switch(p.fakeDns, safe((v) => call('updateProfile', { fakeDns: v })))),
      Row('Порядок правил', null, h('select', { style: 'width:260px', onchange: safe((e) => call('updateProfile', { routeOrder: e.target.value.split('-') })) },
        ORDERS.map((o) => h('option', { value: o, selected: o === p.routeOrder.join('-') }, o.split('-').map((x) => ORDER_NAMES[x]).join(' → '))))),
      Row('Стратегия домена', null, h('select', { style: 'width:260px', onchange: safe((e) => call('updateProfile', { domainStrategy: e.target.value })) },
        ['AsIs', 'IPIfNonMatch', 'IPOnDemand'].map((o) => h('option', { value: o, selected: o === p.domainStrategy }, o))))),
    h('div', { class: 'card' }, h('h2', {}, 'DNS'), dns('remoteDns', 'Удалённый DNS'), dns('localDns', 'Локальный DNS'),
      h('div', { class: 'sub' }, 'DoT в ядре Xray не поддерживается, вместо него используется DNS по TCP.')),
    h('div', { class: 'card stack' }, h('h2', {}, 'Списки'),
      h('div', { class: 'flex' }, ['direct', 'proxy', 'block'].map((g) => Chip(`${ORDER_NAMES[g]} (${p.rules[g].domains.length + p.rules[g].ips.length})`, routeTab === g, () => { routeTab = g; draw(); }))),
      ['direct', 'proxy', 'block'].map(listBox),
      h('div', { class: 'sub' }, 'Исключённые маршруты (всегда мимо туннеля)'), excl,
      h('div', { class: 'flex' }, h('button', { class: 'btn primary', onclick: saveLists }, 'Сохранить списки'))),
    h('div', { class: 'card stack' }, h('h2', {}, 'Сервер на домены'),
      h('div', { class: 'sub' }, 'Например: geosite:openai, domain:example.com → выбранный сервер.'),
      bind.map((b, i) => h('div', { class: 'flex' },
        h('input', { type: 'text', value: b.match, placeholder: 'geosite:openai, domain:site.com', class: 'grow', oninput: (e) => { b.match = e.target.value; } }),
        h('select', { style: 'width:240px', onchange: (e) => { b.server = e.target.value; } },
          h('option', { value: '' }, 'Выберите сервер…'), S.servers.filter((x) => x.supported).map((x) => h('option', { value: x.id, selected: x.id === b.server }, x.name))),
        h('button', { class: 'btn small danger', onclick: () => { bind.splice(i, 1); draw(); } }, '✕'))),
      h('div', { class: 'flex' }, h('button', { class: 'btn', onclick: () => { bind.push({ match: '', server: '' }); draw(); } }, 'Добавить правило'),
        h('button', { class: 'btn primary', onclick: saveBind }, 'Сохранить')))];
}

/* ================= Логи ================= */
let logFilter = 'all', logQuery = '', hideAccess = true;
// Откуда строка журнала: ядро Xray, ядро sing-box или сам UniConnect (и чем он занят)
const LOG_SRC = [['all', 'Все'], ['conn', 'Подключение'], ['xray', 'Xray'], ['singbox', 'sing-box'], ['zapret', 'Zapret'], ['warp', 'WARP'], ['subs', 'Подписки и серверы'], ['app', 'UniConnect']];
function logSrc(l) {
  if (/^\+\d{4} \d{4}-\d\d-\d\d|^(FATAL|ERROR|WARN|INFO|DEBUG)\[|sing-box/.test(l) && !/^\[\d\d:\d\d:\d\d\]/.test(l)) return 'singbox';
  if (/^\d{4}\/\d\d\/\d\d |^Xray \d|^A unified platform|^Failed to start|app\/proxyman/.test(l)) return 'xray';
  if (/zapret|winws/i.test(l)) return 'zapret';
  if (/WARP|Cloudflare/.test(l)) return 'warp';
  if (/подписк|Подписк|сервер(ы|ов)? добав|Пинг|пинг/.test(l)) return 'subs';
  if (/Подключ|Переподключ|Ядро|Отключ|TUN|прокси|Попытка|восстановить|Диагностика|Гео-баз|набор правил/i.test(l)) return 'conn';
  return 'app';
}
let logSrcF = 'all';
function pageLogs() {
  const q = logQuery.toLowerCase();
  const base = logs.filter((l) => !(hideAccess && /\baccepted\b/.test(l))).filter((l) => (logFilter === 'all' || (logFilter === 'err' && logCls(l) === 'l-err') || (logFilter === 'warn' && ['l-err', 'l-warn'].includes(logCls(l)))) && (!q || l.toLowerCase().includes(q)));
  const counts = {}; for (const l of base) { const k = logSrc(l); counts[k] = (counts[k] ?? 0) + 1; }
  const shown = logSrcF === 'all' ? base : base.filter((l) => logSrc(l) === logSrcF);
  const label = Object.fromEntries(LOG_SRC);
  const pre = h('pre', { class: 'log', id: 'logbox' }, shown.length ? shown.map((l) => { const k = logSrc(l); return h('div', { class: 'lline ' + logCls(l) }, h('span', { class: 'lsrc src-' + k }, label[k]), l); }) : 'Логи появятся после подключения.');
  const srcChips = h('div', { class: 'flex', style: 'margin-bottom:10px' }, LOG_SRC.filter(([k]) => k === 'all' || counts[k]).map(([k, t]) => Chip(k === 'all' ? `${t} · ${base.length}` : `${t} · ${counts[k]}`, logSrcF === k, () => { logSrcF = k; draw(); })));
  setTimeout(() => { pre.scrollTop = pre.scrollHeight; }, 0);
  return [h('h1', {}, 'Логи'), h('div', { class: 'flex', style: 'margin-bottom:12px' },
    Seg([['all', 'Все'], ['warn', 'Важные'], ['err', 'Ошибки']], logFilter, (v) => { logFilter = v; draw(); }),
    h('input', { type: 'text', placeholder: 'Поиск по логам…', value: logQuery, style: 'max-width:220px', oninput: (e) => { logQuery = e.target.value; clearTimeout(pageLogs.t); pageLogs.t = setTimeout(draw, 250); } }),
    Chip('Без лога соединений', hideAccess, () => { hideAccess = !hideAccess; draw(); }),
    h('button', { class: 'btn', onclick: () => { call('copy', (logSrcF === 'all' ? logs : logs.filter((l) => logSrc(l) === logSrcF)).join('\n')); toast('Логи скопированы'); } }, 'Копировать'),
    h('button', { class: 'btn', onclick: () => { logs = []; draw(); } }, 'Очистить'),
    h('span', { class: 'sub' }, 'Если что-то не работает, скопируйте логи и покажите их разработчику.')), srcChips, pre];
}

/* ================= Автоподключение ================= */
let autoQ = '';
const AUTO_MODES = [['selected', 'Мой сервер'], ['fastest', 'Самый быстрый'], ['order', 'По порядку']];
const AUTO_HINT = {
  selected: 'Сначала выбранный на главной сервер. Если он не отвечает, берётся лучший из отмеченных ниже.',
  fastest: 'Каждый раз выбирается самый быстрый из отмеченных серверов.',
  order: 'Серверы пробуются по очереди, сверху вниз, пока один не подключится. Порядок меняется стрелками.',
};
function autoCard() {
  const s = S.settings, a = s.auto ?? { mode: 'selected', ids: [], failover: true };
  const pool = S.servers.filter((x) => x.supported);
  const allIds = pool.filter((x) => !x.warp).map((x) => x.id);
  const known = new Set(pool.map((x) => x.id));
  const eff = a.ids.length ? a.ids.filter((id) => known.has(id)) : allIds; // пустой список = все обычные серверы
  const effSet = new Set(eff);
  const setAuto = safe((patch) => call('setSettings', { auto: patch }));
  const toggle = (id, on) => {
    const cur = new Set(eff);
    if (on) cur.add(id); else cur.delete(id);
    if (!cur.size) { toast('Оставьте хотя бы один сервер', true); draw(); return; }
    const same = cur.size === allIds.length && allIds.every((i) => cur.has(i));
    return setAuto({ ids: same ? [] : [...eff.filter((i) => cur.has(i)), ...[...cur].filter((i) => !eff.includes(i))] });
  };
  const move = (id, d) => {
    const ids = [...eff], i = ids.indexOf(id), j = i + d;
    if (i < 0 || j < 0 || j >= ids.length) return;
    [ids[i], ids[j]] = [ids[j], ids[i]];
    setAuto({ ids });
  };
  const q = autoQ.trim().toLowerCase();
  const byId = new Map(pool.map((x) => [x.id, x]));
  const ordered = a.mode === 'order' ? [...eff.map((id) => byId.get(id)), ...pool.filter((x) => !effSet.has(x.id))] : pool;
  const rows = ordered.filter((x) => !q || x.name.toLowerCase().includes(q));
  return h('div', { class: 'card stack' }, h('h2', {}, 'Автоподключение'),
    Row('Подключаться при запуске приложения', 'UniConnect сам подключится по правилам ниже, как только откроется', Switch(s.autoConnect, (v) => patchSettings({ autoConnect: v }))),
    Row(S.platform === 'win32' ? 'Запускать вместе с Windows' : 'Запускать вместе с системой', S.platform !== 'win32' ? 'При входе в систему UniConnect запускается сразу в трей' : S.shell === 'electron' ? 'При входе в систему UniConnect запускается сразу в трей, с правами администратора и без окна UAC (через планировщик заданий)' : 'Программа стартует свёрнутой при входе в систему, с правами администратора и без окна UAC (через планировщик заданий)',
      Switch(!!s.autostart, safe(async (v) => {
        try { await call('setSettings', { autostart: v }); toast(v ? 'Автозапуск включён' : 'Автозапуск выключен'); } catch (e) { draw(); throw e; }
      }))),
    Row('Переключаться при сбое', 'Если сервер перестал отвечать, UniConnect сам подключится к следующему. Проверка идёт примерно раз в 25 секунд', Switch(a.failover, (v) => setAuto({ failover: v }))),
    Row('Какой сервер выбирать', AUTO_HINT[a.mode], Seg(AUTO_MODES, a.mode, (v) => setAuto({ mode: v }))),
    h('div', { class: 'flex' },
      h('input', { type: 'text', placeholder: 'Поиск среди серверов…', style: 'max-width:240px', value: autoQ, oninput: (e) => { autoQ = e.target.value; clearTimeout(autoCard.t); autoCard.t = setTimeout(draw, 250); } }),
      h('span', { class: 'meta' }, `Отмечено: ${eff.length} из ${pool.length}${a.ids.length ? '' : ' (все обычные)'}`),
      h('div', { class: 'grow' }),
      h('button', { class: 'btn small', onclick: () => setAuto({ ids: [] }) }, 'Все'),
      h('button', { class: 'btn small', disabled: !S.selectedServerId, onclick: () => setAuto({ ids: [S.selectedServerId] }) }, 'Только текущий'),
      h('button', { class: 'btn small', disabled: !!S.pinging || !S.servers.length, onclick: () => runPing('all') }, S.pinging ? `${S.pinging.done}/${S.pinging.total}` : 'Проверить отклик'),
      h('button', { class: 'btn small primary', disabled: !pool.length, onclick: autoNow }, 'Подключить сейчас')),
    h('div', { class: 'autolist' }, rows.map((x) => {
      const on = effSet.has(x.id), av = availOf(x), i = eff.indexOf(x.id);
      return h('div', { class: 'arow2' + (on ? ' on' : '') },
        Switch(on, (v) => toggle(x.id, v)),
        h('i', { class: 'dot ' + av.cls, title: av.text }),
        h('div', { class: 'grow ellipsis' }, nameNodes(x.name), x.warp && h('span', { class: 'tag hi', style: 'margin-left:6px' }, 'WARP'), x.id === S.selectedServerId && h('span', { class: 'tag', style: 'margin-left:6px' }, 'выбран')),
        ...pingCells(av, x.id),
        a.mode === 'order' && on && h('div', { class: 'flex tight' },
          h('button', { class: 'ibtn', title: 'Выше', disabled: i <= 0, onclick: () => move(x.id, -1) }, '↑'),
          h('button', { class: 'ibtn', title: 'Ниже', disabled: i < 0 || i >= eff.length - 1, onclick: () => move(x.id, 1) }, '↓')));
    }), !rows.length && h('div', { class: 'sub pempty' }, pool.length ? 'Ничего не найдено' : 'Серверов пока нет')));
}

/* ================= Настройки ================= */
let themeTimer = 0;
/* ---- резервная копия всех настроек ---- */
let backupServers = false;
const backupName = () => `UniConnect-настройки-${new Date().toISOString().slice(0, 10)}.json`;
async function exportAll() {
  const text = JSON.stringify(await call('exportSettings', { withServers: backupServers }), null, 2);
  const r = await call('saveTextFile', { name: backupName(), text, title: 'Сохранить настройки UniConnect' });
  if (r?.canceled) return;
  if (r?.path) toast(`Настройки сохранены: ${r.path}`);
  else { downloadText(backupName(), text); toast('Файл с настройками скачан'); }
}
async function importAll(text) {
  if (!text?.trim()) throw new Error('Файл пустой');
  if (!confirm('Загрузить настройки из файла? Текущие настройки, профиль маршрутизации, правила программ и Zapret будут заменены. Серверы и подписки из файла только добавляются.')) return;
  const r = await call('importSettings', text, { servers: true });
  toast(r.done.length ? `Загружено: ${r.done.join(', ')}` : 'В файле нет настроек');
}
function backupCard() {
  const file = h('input', { type: 'file', accept: '.json,application/json', class: 'hide', onchange: (e) => {
    const f = e.target.files?.[0]; e.target.value = '';
    if (!f) return;
    const rd = new FileReader();
    rd.onload = () => safe(importAll)(String(rd.result));
    rd.onerror = () => toast('Не удалось прочитать файл', true);
    rd.readAsText(f);
  } });
  return h('div', { class: 'card stack' }, h('h2', {}, 'Резервная копия настроек'),
    h('div', { class: 'sub' }, 'Все ваши настройки в одном файле: оформление, подключение, автоподключение, профиль маршрутизации и свои профили, правила для программ и игр, Zapret. Подойдёт для переноса на другой компьютер или чтобы вернуть всё как было.'),
    Row('Вместе с серверами и подписками', backupServers ? 'В файл попадут ссылки на серверы и ключи (и WARP). Не отправляйте такой файл другим людям' : 'Только настройки, без серверов и ключей: файлом можно поделиться',
      Switch(backupServers, (v) => { backupServers = v; draw(); })),
    h('div', { class: 'flex' },
      h('button', { class: 'btn primary', onclick: safe(exportAll) }, 'Экспорт в файл'),
      h('button', { class: 'btn', onclick: safe(async () => { await call('copy', JSON.stringify(await call('exportSettings', { withServers: backupServers }), null, 2)); toast('Настройки скопированы в буфер обмена'); }) }, 'Копировать'),
      h('div', { class: 'grow' }),
      h('button', { class: 'btn', onclick: () => file.click() }, 'Импорт из файла'),
      h('button', { class: 'btn', onclick: safe(async () => { let t = ''; try { t = await navigator.clipboard.readText(); } catch { throw new Error('Нет доступа к буферу обмена'); } await importAll(t); }) }, 'Вставить из буфера'),
      file));
}

function settingsCtx() {
  const s = S.settings, t = s.theme;
  askBrowserFp();
  const setTheme = (patch, instant = false) => {
    Object.assign(t, patch); applyTheme(t);
    clearTimeout(themeTimer);
    themeTimer = setTimeout(() => patchSettings({ theme: { ...t } }), instant ? 0 : 350);
    if (instant) draw();
  };
  const range = (label, key, min, max, step, fmt) => h('div', { class: 'row' }, h('div', { style: 'width:170px' }, label),
    h('div', { class: 'grow' }, h('input', { type: 'range', min, max, step, value: t[key], oninput: (e) => { setTheme({ [key]: Number(e.target.value) }); e.target.nextSibling.textContent = fmt(t[key]); } }), h('span', { class: 'sub' }, fmt(t[key]))));

  const themeCards = Object.entries(PRESETS).map(([id, p]) => {
    const v = p.v ?? { ...PRESETS.dark.v, panel: '#ffffff', panel2: '#20232b' };
    return h('div', { class: 'theme' + (t.preset === id ? ' on' : ''), onclick: () => setTheme({ preset: id, accent: null }, true) },
      h('div', { class: 'pv' }, h('i', { style: `background:${v.bg}` }), h('i', { style: `background:${v.panel}` }), h('i', { style: `background:${v.panel2}` }), h('i', { style: `background:${v.accent}` })), p.name);
  });

  const accentNow = t.accent || (PRESETS[t.preset]?.v?.accent ?? '#5b8cff');
  const cs = core;
  return { s, t, setTheme, range, themeCards, accentNow, cs };
}

const BACK = (title) => h('div', { class: 'backhead' }, h('button', { class: 'ibtn round back', title: 'Назад', onclick: () => go('settings') }, icon('chevron', 18)), h('h1', {}, title));
// строка-раздел как в INCY: значок, название, что внутри, стрелка
const SECTION = (label, ico, title, sub, target) => [h('div', { class: 'label setsec' }, label),
  h('button', { class: 'card setlink', onclick: () => go(target) }, h('span', { class: 'setico' }, icon(ico, 20)),
    h('div', { class: 'grow' }, h('div', { class: 'title' }, title), h('div', { class: 'sub' }, sub)), h('span', { class: 'setarrow' }, icon('chevron', 16)))];

function pageSettings() {
  const { s, t } = settingsCtx();
  const themeName = PRESETS[t.preset]?.name ?? 'Тёмная';
  const L = homeLayout();
  const modeName = { one: 'одна колонка', split: 'две колонки', compact: 'компактная' }[L.mode] ?? '';
  return [h('h1', {}, 'Настройки'),
    S.shell === 'electron' && h('div', { class: 'card' }, h('h2', {}, 'Окно и трей'),
      Row('Крестик прячет в трей', s.trayOnClose !== false ? 'Окно закрывается, а UniConnect и VPN продолжают работать: значок у часов. Выйти — правой кнопкой по значку → «Выход»' : 'Крестик полностью закрывает программу и отключает VPN',
        Switch(s.trayOnClose !== false, (v) => patchSettings({ trayOnClose: v }))),
      Row('Сворачивать в трей', 'Кнопка «свернуть» убирает окно с панели задач в трей', Switch(!!s.trayOnMinimize, (v) => patchSettings({ trayOnMinimize: v })))),
    updateCard(),
    ...SECTION('ОФОРМЛЕНИЕ', 'palette', 'Оформление', `${themeName} · язык, иконка, цвета · главный экран: ${modeName}`, 'set-look'),
    ...SECTION('СОЕДИНЕНИЕ', 'wifi', 'Соединение', 'Автоподключение, аварийное отключение, сеть и LAN, проверка серверов, ядра, веб-панель', 'set-conn'),
    h('div', { class: 'label setsec' }, 'ПРОГРАММА'),
    subsCard(),
    backupCard(),
    h('div', { class: 'card flex' }, h('div', { class: 'grow' }, h('div', { class: 'title' }, 'Первоначальная настройка'), h('div', { class: 'sub' }, 'Мастер: страна, шаблоны правил, ключ или подписка')),
      h('button', { class: 'btn', onclick: () => { wiz = null; go('welcome'); } }, 'Пройти заново')),
    aboutCard(),
    resetCard()];
}

function pageSettingsLook() {
  const { s, t, setTheme, range, themeCards, accentNow } = settingsCtx();
  return [BACK('Оформление'),
    h('div', { class: 'card stack' }, h('h2', {}, 'Оформление'), ...langIconRows(s), h('div', { class: 'themes' }, themeCards),
      h('div', { class: 'row' }, h('div', { style: 'width:170px' }, 'Акцентный цвет'),
        h('div', { class: 'swatches' }, ACCENTS.map((c) => h('div', { class: 'swatch' + (t.accent === c ? ' on' : ''), style: `background:${c}`, onclick: () => setTheme({ accent: c }, true) })),
          h('input', { type: 'color', value: accentNow, oninput: (e) => setTheme({ accent: e.target.value }) }),
          t.accent && h('button', { class: 'btn small', onclick: () => setTheme({ accent: null }, true) }, 'Сбросить'))),
      range('Скругление углов', 'radius', 0, 28, 1, (v) => ` ${v} px`),
      range('Размер текста', 'fontScale', 0.85, 1.3, 0.05, (v) => ` ${Math.round(v * 100)}%`),
      Row('Плотность', null, Seg([['comfortable', 'Обычная'], ['compact', 'Компактная']], t.density, (v) => setTheme({ density: v }, true))),
      Row('Анимации', null, Switch(t.motion, (v) => setTheme({ motion: v }, true)))),
    homeLayoutCard(),
  ];
}

function pageSettingsConn() {
  const { s, cs } = settingsCtx();
  return [BACK('Соединение'),
    autoCard(),
    h('div', { class: 'card' }, h('h2', {}, 'Подключение'),
      S.killSwitch?.supported !== false && Row('Аварийное отключение', s.killSwitch
        ? 'Если VPN отключится сам (упало ядро, не удалось переподключиться), интернет блокируется через брандмауэр Windows, пока VPN не подключится снова. Кнопка «Отключить» и выход из программы блокировку снимают'
        : 'Блокировать трафик, если VPN отключился не по вашей команде: ничего не уйдёт мимо VPN', Switch(!!s.killSwitch, (v) => patchSettings({ killSwitch: v }))),
      S.killSwitch?.supported !== false && Row('Снять блокировку', 'Если после сбоя или аварийного закрытия программы интернет так и не вернулся, эта кнопка удалит правила брандмауэра UniConnect',
        h('button', { class: 'btn small', onclick: safe(async () => { await call('killSwitchRelease'); toast('Блокировка снята, интернет возвращён'); }) }, 'Снять')),
      Row('Определять QUIC при снифинге', 'Включите, если нужна маршрутизация по доменам для QUIC. Для игр и голоса лучше выключить', Switch(s.sniffQuic, (v) => patchSettings({ sniffQuic: v }))),
      Row('Тип IP', IP_TYPE_INFO[s.ipType ?? 'auto'], h('select', { style: 'width:200px', onchange: (e) => patchSettings({ ipType: e.target.value }) }, [['auto', 'Авто'], ['ipv4', 'IPv4'], ['ipv6', 'IPv6']].map(([v, l]) => h('option', { value: v, selected: (s.ipType ?? 'auto') === v }, l)))),
      Row('Маскировка TLS', (s.tlsFingerprint ?? 'auto') === 'auto' ? `Соединение с сервером выглядит как ваш браузер по умолчанию${browserFp ? `: ${browserFp.name} → отпечаток ${browserFp.fp}` : ''}. Так незаметнее для блокировок` : (s.tlsFingerprint === 'server' ? 'Отпечаток как указан в подписке' : 'Один и тот же отпечаток для всех серверов'),
        h('select', { style: 'width:200px', onchange: (e) => patchSettings({ tlsFingerprint: e.target.value }) }, [['auto', 'Как мой браузер'], ['server', 'Как в подписке'], ['chrome', 'Chrome'], ['firefox', 'Firefox'], ['edge', 'Edge'], ['safari', 'Safari'], ['ios', 'iOS'], ['android', 'Android'], ['randomized', 'Случайный']].map(([v, l]) => h('option', { value: v, selected: (s.tlsFingerprint ?? 'auto') === v }, l)))),
      Row('Уровень логов ядра', null, h('select', { style: 'width:160px', onchange: (e) => patchSettings({ logLevel: e.target.value }) }, ['debug', 'info', 'warning', 'error', 'none'].map((v) => h('option', { value: v, selected: s.logLevel === v }, v)))),
      uaRow(s)),
    h('div', { class: 'card' }, h('h2', {}, 'Сеть и LAN'),
      Row('Доступ из локальной сети (LAN)', s.lan ? `Другие устройства могут использовать прокси: ${(S.lanAddresses ?? []).map((a) => a + ':' + (S.ports?.http ?? s.httpPort)).join(', ') || 'IP компьютера'}. Разрешите порты в брандмауэре Windows.` : 'Раздавать VPN телефону, ТВ и другим устройствам в вашей сети через прокси', Switch(s.lan, (v) => patchSettings({ lan: v }))),
      Row('Порт SOCKS', 'Если занят другой программой, UniConnect сам выберет соседний', h('input', { type: 'text', style: 'width:100px', value: String(s.socksPort), onchange: (e) => patchSettings({ socksPort: Number(e.target.value) || 10808 }) })),
      Row('Порт HTTP', null, h('input', { type: 'text', style: 'width:100px', value: String(s.httpPort), onchange: (e) => patchSettings({ httpPort: Number(e.target.value) || 10809 }) })),
      Row('Только локальный прокси', 'Без TUN и без системного прокси Windows: работают только порты SOCKS и HTTP на этом компьютере. Программы (Telegram, браузер с расширением) настраиваются на них сами', Switch(!s.tun && !s.systemProxy, (v) => patchSettings(v ? { tun: false, systemProxy: false } : { tun: true, systemProxy: true }))),
      Row('Удалённый доступ напрямую', 'SSH (22), RDP (3389), VNC (5900), AnyDesk, TeamViewer, RustDesk, Parsec, Sunshine идут мимо VPN: без лагов и задержек. Отдельную программу можно пустить через VPN на вкладке «Приложения»', Switch(s.remoteDirect !== false, (v) => patchSettings({ remoteDirect: v }))),
      Row('Не трогать Tailscale, Radmin и рассылки', 'Трафик Tailscale, Radmin VPN, Hamachi и мультикаст всегда идёт мимо VPN, чтобы они не ломались', Switch(s.bypassMesh, (v) => patchSettings({ bypassMesh: v }))),
      Row('Путь к amneziawg.exe', core?.awg ? 'AmneziaWG for Windows найден' : 'Нужен только для серверов AmneziaWG. Оставьте пустым, если установлен по умолчанию', h('input', { type: 'text', style: 'width:260px', placeholder: 'C:\\Program Files\\AmneziaWG\\amneziawg.exe', value: s.awgPath ?? '', onchange: (e) => patchSettings({ awgPath: e.target.value.trim() }) })),
      Row('Фоновая проверка серверов', 'Раз в пару минут проверяет, какие серверы живы (TCP), чтобы это было видно на главной', Switch(s.autoHealth, (v) => patchSettings({ autoHealth: v })))),
    pingSettings(),
    h('div', { class: 'card' }, h('h2', {}, 'Ядра'),
      !(cs?.uni && ['auto', 'uni', '', undefined].includes(s.core)) && Row('Кто держит TUN', (s.tunEngine ?? 'singbox') === 'singbox' ? 'sing-box: надёжнее для игр и голоса (UDP). Серверы, которые умеет только Xray (XHTTP, «авто»), работают за ним локальным мостом' : 'Xray: TUN прямо в Xray. Попробуйте, если с sing-box что-то не работает',
        Seg([['singbox', 'sing-box'], ['xray', 'Xray']], s.tunEngine ?? 'singbox', (v) => patchSettings({ tunEngine: v }))),
      cs?.uni && Row('UniConnect Core', `Своё ядро: sing-box + Xray + mihomo (Clash) в одном процессе — TUN, XHTTP, «авто» и остальное работают вместе, без мостов. ${String(cs.uniVersion ?? '').split('\n')[0]}`, null),
      Row('Какое ядро использовать', cs?.uni ? 'Авто: всё через своё ядро UniConnect Core. Отдельные Xray и sing-box — запасной вариант' : 'Авто: Xray, а для Hysteria2, TUIC и WARP за мостом включается sing-box', h('select', { style: 'width:200px', onchange: (e) => patchSettings({ core: e.target.value }) },
        [['auto', 'Авто'], ...(cs?.uni ? [['uni', 'UniConnect Core']] : []), ['xray', 'Только Xray'], ['singbox', 'Только sing-box']].map(([v, l]) => h('option', { value: v, selected: (s.core ?? 'auto') === v }, l)))),
      Row('Xray', cs ? (cs.xray ? cs.version : 'не установлен') : '…', h('button', { class: 'btn small', disabled: !!progress, onclick: safe(() => installCore('xray')) }, cs?.xray ? 'Обновить' : 'Скачать')),
      Row('sing-box', cs ? (cs.singbox ? cs.singboxVersion : 'не установлен') : '…', h('button', { class: 'btn small', disabled: !!progress, onclick: safe(() => installCore('singbox')) }, cs?.singbox ? 'Обновить' : 'Скачать')),
      S.platform === 'win32' && Row('wintun.dll (для TUN)', cs ? (cs.uni ? 'встроен в UniConnect Core' : cs.wintun ? 'установлен' : 'не найден') : '…', null),
      Row('Гео-базы и наборы правил', `${cs ? (cs.geo ? 'установлены' : 'не найдены') : '…'}${S.geoUpdatedAt ? ` · обновлены ${new Date(S.geoUpdatedAt).toLocaleDateString()}` : ''}`,
        h('button', { class: 'btn small', disabled: !!progress, onclick: safe(async () => { core = await call('updateGeo'); toast('Гео-базы обновлены'); }) }, 'Обновить сейчас')),
      Row('Обновлять гео-базы', 'Списки доменов и IP (заблокированное, реклама, страны) меняются. Новые базы применяются при следующем подключении',
        Seg([[0, 'Не обновлять'], [1, 'Каждый день'], [7, 'Раз в неделю'], [30, 'Раз в месяц']], Number(S.settings.geoUpdateDays ?? 7), (v) => patchSettings({ geoUpdateDays: v }))),
      progress && h('div', {}, h('div', { class: 'sub' }, progress.text), h('div', { class: 'bar' }, h('i', { style: `width:${Math.round((progress.p || 0) * 100)}%` }))),
      h('div', { class: 'flex', style: 'margin-top:10px' },
        h('button', { class: 'btn primary', disabled: !!progress, onclick: safe(() => installCore('all')) }, 'Скачать / обновить всё'),
        h('button', { class: 'btn', disabled: !!progress, onclick: safe(async () => { progress = { text: 'Начинаю…', p: 0 }; draw(); try { core = await call('updateGeo'); toast('Гео-базы обновлены'); } finally { progress = null; draw(); } }) }, 'Обновить гео-базы'),
        h('button', { class: 'btn', onclick: safe(() => call('openDataFolder')) }, 'Открыть папку данных'))),
    webPanelCard(),
  ];
}

/* ---- Главный экран: раскладка и блоки (только здесь, на главной ничего не сдвинуть случайно) ---- */
function homeLayoutCard() {
  const L = homeLayout();
  const move = (i, d) => { const o = [...L.order]; [o[i], o[i + d]] = [o[i + d], o[i]]; setHomeLayout({ order: o }); };
  return h('div', { class: 'card' }, h('h2', {}, 'Главный экран'),
    Row('Раскладка', L.mode === 'compact' ? 'Компактная: подписка на весь экран, включение полоской снизу' : L.mode === 'one' ? 'Одна колонка: большая кнопка по центру, всё ниже' : 'Две колонки: кнопка слева, сводка и панели справа',
      Seg([['one', 'Одна колонка'], ['split', 'Две колонки'], ['compact', 'Компактная']], L.mode, (v) => { setHomeLayout({ mode: v }); toast('Вид главной изменён'); })),
    L.mode !== 'compact' && h('div', { class: 'sub', style: 'margin:6px 0' }, 'Блоки главной: перетаскивайте мышкой за ⠿, чтобы поменять порядок, переключателем — показывать или нет'),
    L.mode !== 'compact' && L.order.map((k, i) => h('div', { class: 'row drag-row', draggable: 'true',
      ondragstart: (e) => { e.dataTransfer?.setData('text/plain', k); e.currentTarget.classList.add('dragging'); },
      ondragend: (e) => e.currentTarget.classList.remove('dragging'),
      ondragover: (e) => { e.preventDefault(); e.currentTarget.classList.add('drop'); },
      ondragleave: (e) => e.currentTarget.classList.remove('drop'),
      ondrop: (e) => { e.preventDefault(); const from = e.dataTransfer?.getData('text/plain'); if (!from || from === k) return; const o = L.order.filter((x) => x !== from); o.splice(o.indexOf(k), 0, from); setHomeLayout({ order: o }); } },
      h('span', { class: 'drag-handle', title: 'Перетащите, чтобы поменять порядок' }, '⠿'),
      h('div', { class: 'grow' }, HOME_BLOCKS[k]),
      h('button', { class: 'ibtn', title: 'Выше', disabled: i === 0, onclick: () => move(i, -1) }, '↑'),
      h('button', { class: 'ibtn', title: 'Ниже', disabled: i === L.order.length - 1, onclick: () => move(i, 1) }, '↓'),
      Switch(!L.hidden.includes(k), (on) => setHomeLayout({ hidden: on ? L.hidden.filter((x) => x !== k) : [...L.hidden, k] })))),
    h('div', { class: 'flex', style: 'margin-top:8px' }, h('button', { class: 'btn small', onclick: () => { try { localStorage.removeItem('homeLayout'); } catch { /* ignore */ } toast('Главный экран: как было'); draw(); } }, 'Сбросить')));
}

/* ================= Мастер первого запуска ================= */
const WIZ_COUNTRIES = [['ru', '🇷🇺', 'Россия', 'ru-direct'], ['pl', '🇵🇱', 'Польша', 'pl-direct'], ['ua', '🇺🇦', 'Украина', 'standard'], ['by', '🇧🇾', 'Беларусь', 'standard'], ['kz', '🇰🇿', 'Казахстан', 'standard'], ['other', '🌍', 'Другая страна', 'standard']];
const WIZ_SETS = [['ads', 'block', 'Блокировать рекламу и трекеры'], ['youtube', 'proxy', 'YouTube через VPN'], ['discord', 'proxy', 'Discord через VPN'], ['telegram', 'proxy', 'Telegram через VPN'],
  ['ai-all', 'proxy', 'Все нейросети (ChatGPT, Claude, Gemini…) через VPN'], ['instagram', 'proxy', 'Instagram через VPN'], ['ru-blocked', 'proxy', 'Заблокированное в России — через VPN']];
let wiz = null; // { step, country, sets: Set }
function pageWelcome() {
  wiz ??= { step: 0, country: 'ru', sets: new Set(['ads', 'youtube', 'discord', 'telegram', 'ai-all']) };
  const steps = ['Соглашение', 'Страна', 'Правила', 'Подключение'];
  const head = h('div', { class: 'wiz-steps' }, steps.map((t, i) => h('span', { class: 'wiz-step' + (i === wiz.step ? ' on' : i < wiz.step ? ' done' : '') }, `${i + 1}. ${t}`)));
  const next = () => { wiz.step++; draw(); };
  const back = wiz.step > 0 && h('button', { class: 'btn', onclick: () => { wiz.step--; draw(); } }, 'Назад');
  const finish = safe(async () => {
    const c = WIZ_COUNTRIES.find((x) => x[0] === wiz.country);
    await call('applyProfilePreset', c[3]).catch(() => {});
    const sets = {};
    for (const [id, t] of WIZ_SETS) if (wiz.sets.has(id)) sets[id] = t;
    if (wiz.country === 'ru' && wiz.sets.has('ru-blocked')) sets['ru-blocked'] = 'proxy';
    await patchSettings({ serviceSets: sets, onboarded: true, country: wiz.country });
    wiz = null; page = 'home'; enter = true; draw();
    toast('Готово! Нажмите кнопку подключения');
  });
  let body;
  if (wiz.step === 0) body = [h('h2', {}, 'Добро пожаловать в UniConnect'),
    h('div', { class: 'sub' }, 'UniConnect — программа для подключения к вашим VPN-серверам: подписки, ключи и конфиги любых популярных протоколов в одном окне.'),
    h('div', { class: 'banner info small', style: 'margin-top:12px' }, 'Программа предназначена для личного некоммерческого использования. UniConnect не продаёт серверы и не собирает ваши данные: всё хранится только на этом компьютере. Вы сами отвечаете за то, как используете программу и серверы.'),
    h('div', { class: 'flex wiz-nav' }, h('button', { class: 'btn', onclick: () => { try { window.close(); } catch { /* ignore */ } } }, 'Закрыть'), h('button', { class: 'btn primary', onclick: next }, 'Согласен'))];
  else if (wiz.step === 1) body = [h('h2', {}, 'Где вы сейчас находитесь?'),
    h('div', { class: 'sub' }, 'От этого зависит, какие сайты пойдут напрямую (например, банки и госуслуги своей страны), а какие — через VPN.'),
    h('div', { class: 'wiz-grid' }, WIZ_COUNTRIES.map(([id, flag, name]) => h('button', { class: 'wiz-opt' + (wiz.country === id ? ' on' : ''), onclick: () => { wiz.country = id; draw(); } }, h('span', { class: 'wiz-flag' }, flag), name))),
    h('div', { class: 'flex wiz-nav' }, back, h('button', { class: 'btn primary', onclick: next }, 'Дальше'))];
  else if (wiz.step === 2) body = [h('h2', {}, 'Что пускать через VPN?'),
    h('div', { class: 'sub' }, 'Готовые шаблоны правил. Потом всё можно поменять: Маршрутизация → «Наборы».'),
    WIZ_SETS.filter(([id]) => id !== 'ru-blocked' || wiz.country === 'ru').map(([id, , label]) => Row(label, null, Switch(wiz.sets.has(id), (v) => { v ? wiz.sets.add(id) : wiz.sets.delete(id); }))),
    h('div', { class: 'flex wiz-nav' }, back, h('button', { class: 'btn primary', onclick: next }, 'Дальше'))];
  else {
    const box = h('textarea', { rows: 3, placeholder: 'Ссылка подписки (https://…), ключ vless://, hysteria2://, ss://, vpn://… или конфиг WireGuard / AmneziaWG' });
    body = [h('h2', {}, 'Добавьте подписку или ключ'),
      h('div', { class: 'sub' }, 'Вставьте то, что дал ваш VPN-провайдер. Можно пропустить и добавить позже кнопкой «Вставить» на главной.'), box,
      h('div', { class: 'flex wiz-nav' }, back,
        h('button', { class: 'btn', onclick: finish }, 'Пропустить'),
        h('button', { class: 'btn primary', onclick: safe(async () => { if (box.value.trim()) await addFromText(box.value); await finish(); }) }, 'Добавить и начать'))];
  }
  return [h('div', { class: 'wizard' }, head, h('div', { class: 'card wiz-card' }, body))];
}

/* ---- Несколько туннелей: отдельный адаптер на каждый сервер ---- */
// User-Agent для подписок: панели (Remnawave, Marzban, 3x-ui) по нему выбирают формат ответа. UniConnect понимает любой.
const UA_PRESETS = [
  ['v2rayN/7.0', 'v2rayN — ссылки (самый совместимый)'],
  ['Happ/3.0', 'Happ — JSON Xray (балансировщики, XHTTP)'],
  ['clash.meta', 'Clash Meta / mihomo — YAML (AmneziaWG и др.)'],
  ['sing-box/1.12', 'sing-box — JSON'],
  ['Hiddify/2.5', 'Hiddify'],
  ['v2rayNG/1.10', 'v2rayNG'],
  ['Streisand', 'Streisand'],
];
function uaRow(s) {
  const cur = s.userAgent || 'v2rayN/7.0';
  const known = UA_PRESETS.some(([v]) => v === cur);
  return Row('User-Agent для подписок', 'Панель подписки отдаёт формат под «приложение» из этого поля. UniConnect понимает все форматы, а формат Clash дополнительно запрашивает сам, чтобы не потерять AmneziaWG и редкие протоколы. Меняйте, только если панель отдаёт не все серверы',
    h('div', { class: 'flex' },
      h('select', { style: 'width:280px', onchange: (e) => { if (e.target.value !== 'custom') patchSettings({ userAgent: e.target.value }); else { uaCustom = true; draw(); } } },
        UA_PRESETS.map(([v, l]) => h('option', { value: v, selected: v === cur && !uaCustom }, l)),
        h('option', { value: 'custom', selected: !known || uaCustom }, 'Свой…')),
      (!known || uaCustom) && h('input', { type: 'text', style: 'width:180px', value: cur, placeholder: 'Например, Happ/3.0', onchange: (e) => { uaCustom = false; patchSettings({ userAgent: e.target.value.trim() || 'v2rayN/7.0' }); } })));
}
let uaCustom = false;

// подписки: карточка сворачивается, развёрнутость запоминается
function subsOpen() { try { return localStorage.getItem('subsCardOpen') === '1'; } catch { return false; } }
function toggleSubs() { try { localStorage.setItem('subsCardOpen', subsOpen() ? '0' : '1'); } catch { /* ignore */ } draw(); }

function subsCard() {
  const c = { autoUpdate: true, intervalMin: 120, onStart: true, pingOnStart: false, notify: false, expiryNotify: true, expiryDays: 3, ...(S.settings.subs ?? {}) };
  const set = (patch) => patchSettings({ subs: patch });
  const open = subsOpen();
  const brief = c.autoUpdate ? `автообновление каждые ${c.intervalMin >= 60 ? c.intervalMin / 60 + ' ч' : c.intervalMin + ' мин'}` : 'без автообновления';
  if (!open) {
    return h('button', { class: 'card setlink', onclick: toggleSubs }, h('span', { class: 'setico' }, icon('refresh', 20)),
      h('div', { class: 'grow' }, h('div', { class: 'title' }, 'Подписки'), h('div', { class: 'sub' }, `${brief}, уведомления, HWID`)), h('span', { class: 'setarrow down' }, icon('chevron', 16)));
  }
  return h('div', { class: 'card' }, h('button', { class: 'cardhead', onclick: toggleSubs }, h('h2', { style: 'margin:0' }, 'Подписки'), h('span', { class: 'grow' }), h('span', { class: 'setarrow up' }, icon('chevron', 16))),
    Row('Автообновление', 'Провайдеры добавляют и меняют серверы — подписка обновится сама', Switch(c.autoUpdate, (v) => set({ autoUpdate: v }))),
    c.autoUpdate && Row('Как часто', null, Seg([[30, '30 мин'], [60, '1 ч'], [120, '2 ч'], [360, '6 ч'], [720, '12 ч'], [1440, '24 ч']], c.intervalMin, (v) => set({ intervalMin: v }))),
    Row('Уведомлять об обновлении', 'Сообщение после каждого автообновления', Switch(c.notify, (v) => set({ notify: v }))),
    Row('Обновлять при запуске', null, Switch(c.onStart, (v) => set({ onStart: v }))),
    Row('Пинг при запуске', 'Проверить все серверы сразу после запуска', Switch(c.pingOnStart, (v) => set({ pingOnStart: v }))),
    Row('Уведомлять об окончании подписки', null, Switch(c.expiryNotify, (v) => set({ expiryNotify: v }))),
    c.expiryNotify && Row('За сколько дней', null, Seg([[1, '1'], [3, '3'], [5, '5'], [7, '7']], c.expiryDays, (v) => set({ expiryDays: v }))),
    Row('Отправлять HWID', S.hwid ? `ID устройства для панелей с лимитом устройств: ${S.hwid}` : 'ID устройства в запросах подписки: нужен панелям с лимитом устройств', h('div', { class: 'flex' },
      S.hwid && h('button', { class: 'btn small', onclick: () => { call('copy', S.hwid); toast('HWID скопирован'); } }, 'Копировать'),
      Switch(S.settings.sendHwid !== false, (v) => patchSettings({ sendHwid: v })))));
}

/* ---- Telegram: прокси UniConnect в один клик и MTProto из подписок ---- */
function telegramCard() {
  const open = safe(async (kind) => { const link = await call('telegramLink', kind); window.open(link); toast('Открываю Telegram: подтвердите добавление прокси'); });
  const list = S.telegramProxies ?? [];
  return h('div', { class: 'card' }, h('h2', {}, 'Telegram'),
    h('div', { class: 'sub', style: 'margin-bottom:8px' }, 'Telegram умеет свои прокси: SOCKS5, HTTP и MTProto. Кнопка добавит в Telegram прокси UniConnect, и он пойдёт через ваш VPN-сервер даже без TUN. Пока UniConnect подключён.'),
    h('div', { class: 'flex' },
      h('button', { class: 'btn primary', onclick: () => open('socks') }, 'Добавить в Telegram (SOCKS5)'),
      h('button', { class: 'btn', onclick: () => open('http') }, 'HTTP-прокси')),
    list.length > 0 && h('div', { class: 'label', style: 'margin-top:12px' }, 'MTPROTO И ДРУГИЕ ПРОКСИ ИЗ ПОДПИСОК'),
    list.map((x) => h('div', { class: 'row' },
      h('div', { class: 'grow' }, h('div', { class: 'title' }, `${x.type.toUpperCase()} ${x.server}:${x.port}`), h('div', { class: 'meta' }, x.subId ? 'из подписки' : 'добавлен вручную')),
      h('button', { class: 'btn small', onclick: safe(async () => { window.open(await call('telegramProxyLink', x.id)); }) }, 'Открыть в Telegram'),
      !x.subId && h('button', { class: 'ibtn', title: 'Удалить', onclick: safe(() => call('removeTelegramProxy', x.id)) }, icon('trash', 16)))));
}

/* ---- О программе ---- */
function aboutCard() {
  const cs = core;
  const plat = { win32: 'Windows', darwin: 'macOS', linux: 'Linux' }[S.platform] ?? S.platform ?? '—';
  return h('div', { class: 'card' }, h('h2', {}, 'О программе'),
    Row('UniConnect', `Версия ${S.version ?? '—'} · ${plat}`, null),
    cs?.uni && Row('Ядро', String(cs.uniVersion ?? '').split('\n')[0], null),
    Row('Исходный код', 'Открытый проект на GitHub', h('button', { class: 'btn small', onclick: () => window.open('https://github.com/parewes/UniConnect') }, 'GitHub')),
    Row('Связаться и подписаться на разработчика', 'Новости, вопросы и обратная связь', h('button', { class: 'btn small', onclick: () => window.open('https://github.com/parewes/UniConnect/issues') }, 'Написать')),
    h('div', { class: 'sub', style: 'margin-top:8px' }, 'Программа для личного некоммерческого использования. UniConnect не продаёт серверы и не собирает ваши данные: всё хранится только на этом компьютере.'));
}

let updBusy = false;
function updateCard() {
  const u = S.update ?? {};
  const run = (fn) => safe(async () => { updBusy = true; draw(); try { await fn(); } finally { updBusy = false; draw(); } });
  return h('div', { class: 'card stack' }, h('h2', {}, 'Обновления'),
    Row(`UniConnect ${u.current ?? ''}`,
      u.error ? `Не удалось проверить: ${u.error}`
        : u.available ? `Доступна версия ${u.latest}. ${S.platform === 'win32' ? 'Нажмите «Обновить»: программа скачает установщик, обновится и откроется снова. Серверы и настройки сохранятся.' : 'Откроется страница релиза: скачайте файл для своей системы.'}`
        : u.latest ? 'Стоит последняя версия' : 'Новая версия проверяется на GitHub при каждом запуске',
      h('div', { class: 'flex' },
        h('button', { class: 'btn', disabled: updBusy, onclick: run(async () => { const r = await call('checkUpdate'); toast(r.available ? `Доступна версия ${r.latest}` : 'Стоит последняя версия'); }) }, 'Проверить'),
        u.available && h('button', { class: 'btn primary', disabled: updBusy, onclick: run(async () => { const r = await call('installUpdate'); toast(r?.started ? 'Обновляю… UniConnect перезапустится сам' : 'Открыл страницу релиза'); }) }, `Обновить до ${u.latest}`))),
    u.available && u.notes && h('details', {}, h('summary', { class: 'sub' }, 'Что нового'), h('pre', { class: 'log', style: 'height:auto;max-height:240px' }, u.notes)),
    Row('Проверять обновления при запуске', null, Switch(s0().checkUpdates !== false, (v) => patchSettings({ checkUpdates: v }))),
    h('div', { class: 'flex' }, h('button', { class: 'btn small', onclick: safe(() => call('openReleases')) }, 'Все версии на GitHub')));
}
const s0 = () => S.settings;

let resetDownloads = false;
let resetting = false;
function resetCard() {
  return h('div', { class: 'card stack danger-zone' }, h('h2', {}, 'Сброс приложения'),
    h('div', { class: 'sub' }, 'Возвращает UniConnect к состоянию сразу после установки: VPN отключится, удалятся все серверы, подписки, WARP, профили маршрутизации, правила программ, настройки Zapret и оформления. Системный прокси, аварийная блокировка и автозапуск будут сняты. Перед сбросом можно сохранить резервную копию (карточка выше).'),
    Row('Удалить и скачанные ядра', resetDownloads ? 'Xray, sing-box, гео-базы и сборка Zapret тоже удалятся, потом их нужно будет скачать заново' : 'Ядра и гео-базы останутся, заново скачивать не придётся', Switch(resetDownloads, (v) => { resetDownloads = v; draw(); })),
    h('div', { class: 'flex' },
      h('button', { class: 'btn danger', disabled: resetting, onclick: safe(async () => {
        if (!confirm('Сбросить UniConnect полностью?\nВсе серверы, подписки, WARP и настройки будут удалены. Отменить это нельзя.')) return;
        resetting = true; draw();
        try { await call('resetAll', { withDownloads: resetDownloads }); resetDownloads = false; toast('UniConnect сброшен'); setTimeout(() => globalThis.location?.reload(), 600); }
        finally { resetting = false; draw(); }
      }) }, resetting ? 'Сбрасываю…' : 'Сбросить всё')));
}

/* ================= Мосты и WARP ================= */
function warpModeCard() {
  const w = S.warp ?? { on: false, mode: 'chain', configured: false };
  const server = S.servers.find((x) => x.id === S.selectedServerId && !x.warp);
  return h('div', { class: 'card' }, h('h2', {}, 'WARP: включение и режим'),
    Row('Включить WARP', w.configured ? 'Переключатель на главной делает то же самое. Изменение применяется сразу, VPN переподключится сам' : 'WARP ещё не создан. При включении UniConnect сам зарегистрирует его в Cloudflare, это займёт несколько секунд',
      Switch(!!w.on, () => toggleWarp())),
    Row('Режим', !w.on ? 'Выключен: трафик идёт только через ваш сервер, без Cloudflare WARP'
      : w.mode === 'solo' ? 'Только WARP: трафик идёт прямо в Cloudflare, без вашего сервера'
      : 'Поверх сервера: вы → ваш сервер → Cloudflare WARP → интернет. Сайты видят адрес Cloudflare, а ваш сервер скрыт от них',
      Seg([['off', 'Выкл'], ['chain', 'Поверх сервера'], ['solo', 'Только WARP']], w.on ? w.mode : 'off', (v) => setWarpMode(v))),
    w.on && w.mode === 'chain' && !server && h('div', { class: 'banner warn small' }, 'Выберите обычный сервер на главной: WARP пойдёт поверх него. Пока сервера нет, WARP не подключится.'),
    server?.hybrid && h('div', { class: 'sub' }, 'Выбранный сервер работает по XHTTP, а WARP умеет только sing-box, поэтому UniConnect запускает оба ядра цепочкой (Xray → sing-box). Нужны оба ядра, они скачиваются на главной.'));
}

let warpEndpoint = '162.159.192.1:2408';
let warpBusy = false;
let bridgeDraft = { exit: '', via: '' };
function pageBridges() {
  const byId = new Map(S.servers.map((x) => [x.id, x]));
  const nm = (id) => byId.get(id)?.name ?? '—';
  const serverOptions = (selected, skip, empty) => [
    h('option', { value: '' }, empty),
    ...S.servers.filter((x) => x.id !== skip).map((x) => h('option', { value: x.id, selected: x.id === selected }, x.name.replace(/^[\u{1F1E6}-\u{1F1FF}]{2}\s*/u, (m) => flagCode(m.trim()) + ' '))),
  ];
  const warps = S.servers.filter((x) => x.warp);
  const chains = S.servers.filter((x) => x.via);

  const register = safe(async () => {
    warpBusy = true; draw();
    try { await call('registerWarp', warpEndpoint); toast('WARP создан и добавлен в список серверов'); } finally { warpBusy = false; draw(); }
  });

  const warpCard = h('div', { class: 'card' }, h('h2', {}, 'Cloudflare WARP'),
    h('div', { class: 'sub', style: 'margin-bottom:10px' }, 'Бесплатный WireGuard-туннель Cloudflare. Ключи создаются на вашем компьютере, в Cloudflare уходит только публичный ключ. Работает в обоих ядрах; WARP через мост — только в sing-box.'),
    ...warps.map((w) => {
      let ep = w.endpoint;
      return h('div', { class: 'brow' },
        h('div', { class: 'grow' }, h('div', { class: 'title' }, nameNodes(w.name), w.id === S.selectedServerId && h('span', { class: 'tag hi', style: 'margin-left:8px' }, 'выбран')),
          h('div', { class: 'flex', style: 'margin-top:8px' },
            h('input', { type: 'text', style: 'width:200px', value: ep, oninput: (e) => { ep = e.target.value; }, title: 'Адрес и порт WARP-сервера' }),
            h('button', { class: 'btn small', onclick: safe(async () => { await call('updateWarp', w.id, ep); toast('Адрес сохранён'); }) }, 'Сохранить адрес'),
            h('select', { style: 'width:230px', title: 'Пустить WARP через другой сервер', onchange: safe((e) => call('setVia', w.id, e.target.value || null)) },
              serverOptions(w.via, w.id, 'Напрямую (без моста)')))),
        h('button', { class: 'btn small primary', onclick: safe(async () => { await call('selectServer', w.id); toast('WARP выбран. Нажмите кнопку подключения на главной'); }) }, 'Выбрать'),
        h('button', { class: 'btn small danger', title: 'Удалить', onclick: safe(() => call('removeServer', w.id)) }, '✕'));
    }),
    h('div', { class: 'flex', style: 'margin-top:12px' },
      h('input', { type: 'text', style: 'width:200px', value: warpEndpoint, oninput: (e) => { warpEndpoint = e.target.value; }, title: 'Адрес WARP-сервера, например 162.159.192.1:2408' }),
      h('button', { class: 'btn primary', disabled: warpBusy, onclick: register }, warpBusy ? 'Регистрирую…' : warps.length ? 'Создать ещё один WARP' : 'Создать WARP')));

  const bridgeCard = h('div', { class: 'card' }, h('h2', {}, 'Мосты'),
    h('div', { class: 'sub', style: 'margin-bottom:10px' }, 'Мост — промежуточный сервер: трафик идёт на мост, а он пересылает его на выходной сервер. Цепочка: вы → мост → выходной сервер. Подойдёт, чтобы скрыть выходной сервер от провайдера или пройти через «белый» узел.'),
    ...chains.map((x) => h('div', { class: 'brow' },
      h('div', { class: 'grow' }, h('div', { class: 'title' }, nameNodes(x.name)), h('div', { class: 'meta' }, `вы → ${chainNames(x, byId).map(plainName).join(' → ')}`)),
      h('button', { class: 'btn small danger', onclick: safe(() => call('setVia', x.id, null)) }, 'Убрать'))),
    !chains.length && h('div', { class: 'sub' }, 'Мостов пока нет.'),
    h('div', { class: 'flex', style: 'margin-top:12px; flex-wrap:wrap' },
      h('select', { style: 'width:240px', onchange: (e) => { bridgeDraft.exit = e.target.value; } }, serverOptions(bridgeDraft.exit, null, 'Выходной сервер…')),
      h('span', { class: 'sub' }, 'через'),
      h('select', { style: 'width:240px', onchange: (e) => { bridgeDraft.via = e.target.value; } }, serverOptions(bridgeDraft.via, null, 'Мост…')),
      h('button', { class: 'btn primary', onclick: safe(async () => {
        if (!bridgeDraft.exit || !bridgeDraft.via) { toast('Выберите выходной сервер и мост', true); return; }
        await call('setVia', bridgeDraft.exit, bridgeDraft.via); bridgeDraft = { exit: '', via: '' }; toast('Мост добавлен'); draw();
      }) }, 'Добавить мост')));

  return [h('h1', {}, 'Мосты и WARP'), warpModeCard(), warpCard, bridgeCard];
}
function chainNames(x, byId) {
  const out = []; const seen = new Set([x.id]); let cur = x;
  while (cur?.via && !seen.has(cur.via)) { cur = byId.get(cur.via); if (!cur) break; seen.add(cur.id); out.push(cur.name); }
  return [...out.reverse(), x.name];
}

let logTimer = 0;
// строки лога приходят пачками: перерисовываем не чаще раза в 0,4 с
const scheduleLog = () => { if (logTimer) return; logTimer = setTimeout(() => { logTimer = 0; if (page === 'logs' || page === 'home') render(); }, 400); };

/* ================= заставка и эффекты ================= */
let splashGone = false;
const splashStart = Date.now();
function hideSplash() {
  if (splashGone) return; splashGone = true;
  const sp = document.getElementById('splash');
  // заставка живёт не меньше секунды, чтобы анимация логотипа успела отыграть
  setTimeout(() => { if (sp) { sp.className = 'gone'; setTimeout(() => sp.remove(), 700); } }, Math.max(0, 1100 - (Date.now() - splashStart)));
}
// волна от нажатия на кнопки
document.addEventListener('pointerdown', (e) => {
  const t = e.target?.closest?.('.btn, .chip, .nav, .seg button');
  if (!t || t.disabled) return;
  const r = t.getBoundingClientRect(), d = Math.max(r.width, r.height) * 2;
  const rip = h('span', { class: 'ripple', style: `width:${d}px;height:${d}px;left:${e.clientX - r.left - d / 2}px;top:${e.clientY - r.top - d / 2}px` });
  t.append(rip); setTimeout(() => rip.remove(), 600);
});

/* ================= отрисовка ================= */
const PAGES = { welcome: pageWelcome, home: pageHome, panel: pagePanel, pingset: pageSettingsPing, servers: pageServers, apps: pageApps, zapret: pageZapret, routing: pageRouting, bridges: pageBridges, logs: pageLogs, settings: pageSettings, 'set-look': pageSettingsLook, 'set-conn': pageSettingsConn };
// Страница перестраивается целиком, поэтому поле ввода, в котором печатали, возвращаем в фокус с тем же положением курсора
function rememberFocus() {
  const a = document.activeElement;
  if (!a || !['INPUT', 'TEXTAREA'].includes(a.tagName) || a.type === 'checkbox' || a.type === 'file') return null;
  return { ph: a.getAttribute?.('placeholder') ?? '', tag: a.tagName, start: a.selectionStart, end: a.selectionEnd };
}
function restoreFocus(f, main) {
  if (!f?.ph || !main.querySelectorAll) return;
  const el = [...main.querySelectorAll(f.tag.toLowerCase())].find((x) => x.getAttribute('placeholder') === f.ph);
  if (!el) return;
  el.focus();
  if (f.start != null) { try { el.setSelectionRange(f.start, f.end); } catch { /* поле без выделения */ } }
}
const SCROLL_BOXES = '.plist, .autolist, .chips-wrap, .ptable, pre.log, .srvlist';
function draw() {
  if (!S) return;
  dirty = false;
  if (page !== 'home') HM = null;
  // главная уже построена: обновляем только изменившееся, без пересоздания кнопки и орбит
  if (page === 'home' && HM && !enter) { refreshHome(); drawSide(); return; }
  const main = document.getElementById('main');
  const top = main.scrollTop;
  const focus = enter ? null : rememberFocus();
  // прокрутка внутренних списков (серверы, программы, правила): после щелчка по переключателю список не прыгает наверх
  const inner = enter ? [] : [...(main.querySelectorAll?.(SCROLL_BOXES) ?? [])].map((el) => el.scrollTop);
  main.replaceChildren(h('div', { class: 'page ' + page + (enter ? ' enter' : '') }, page !== 'home' && offline && h('div', { class: 'banner err' }, OFFLINE_TEXT), PAGES[page]()));
  main.scrollTop = enter ? 0 : top;
  if (inner.length) [...(main.querySelectorAll?.(SCROLL_BOXES) ?? [])].forEach((el, i) => { if (inner[i]) el.scrollTop = inner[i]; });
  enter = false;
  drawSide();
  restoreFocus(focus, main);
  hideSplash();
}

document.addEventListener('click', (e) => { if (openMenu && !e.target.closest?.('.menu-wrap')) { openMenu = null; draw(); } });

setInterval(() => {
  if (timerEl && S?.status.state === 'on') timerEl.textContent = fmtTime(Date.now() - S.status.since);
  // главная тоже показывает скорость: держим сбор статистики включённым, пока она открыта
  if (typeof page !== 'undefined' && page === 'home' && S?.status.state === 'on' && Date.now() - PN.watchAt > 8000) pnWatch();
}, 1000);

window.api.onEvent((name, payload) => {
  if (name === 'offline') { offline = true; if (S) render(); return; }
  if (name === 'online') { offline = false; return; }
  if (name === 'state') { S = payload; if (setLang(S.settings.lang)) { location.reload(); return; } applyTheme(S.settings.theme); applyAppIcon(); render(); }
  else if (name === 'status') { if (S) { S.status = payload; render(); } }
  else if (name === 'ping') { if (S) { S.pings[payload.id] = payload.ms; (S.pingAt ??= {})[payload.id] = payload.at ?? Date.now(); if (page === 'servers' || page === 'home') render(); } }
  else if (name === 'notice') {
    toast(`${payload.title}: ${payload.text}`);
    try { if (document.hidden && typeof Notification !== 'undefined') new Notification(payload.title, { body: payload.text }); } catch { /* уведомления недоступны */ }
  }
  else if (name === 'pingState') { if (S) { S.pinging = payload; render(); } }
  else if (name === 'health') { if (S) { S.health = payload; if (page === 'home' || page === 'servers') render(); } }
  else if (name === 'progress') { progress = payload; if (page === 'home' || page === 'settings') render(); }
  else if (name === 'traffic') { if (S) { S.traffic = payload; pnOnTraffic(payload); } }
  else if (name === 'log') { logs.push(payload); if (logs.length > 1000) logs.shift(); scheduleLog(); }
});

(async () => {
  try {
    S = await call('getState');
    setLang(S.settings.lang);
    if (!S.settings.onboarded && !S.servers.length && !S.subscriptions.length) page = 'welcome'; // первый запуск: мастер настройки
    logs = await call('getLogs');
    applyTheme(S.settings.theme);
    draw();
    applyAppIcon();
    core = await call('coreStatus');
    draw();
  } catch (e) {
    document.getElementById('main').textContent = `Ошибка запуска: ${e.message}`;
  }
})();
