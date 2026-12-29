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

// Всплывающие сообщения: показывать, свёрнутыми в одну строку, только ошибки или никакие (Настройки → Уведомления).
// Скрытое сообщение не пропадает: оно остаётся в журнале.
const TOAST_MODES = [['all', 'Показывать'], ['mini', 'Свёрнутые'], ['errors', 'Только ошибки'], ['off', 'Не показывать']];
const toast = (text, err = false) => {
  const mode = S?.settings?.toasts ?? 'all';
  if (mode === 'off' || (mode === 'errors' && !err)) { logs.push(`[${new Date().toLocaleTimeString('ru-RU')}] ${err ? 'Ошибка' : 'Сообщение'}: ${text}`); scheduleLog(); return; }
  const box = document.getElementById('toasts');
  if ([...box.children].some((t) => t.dataset.text === text)) return; // одинаковые сообщения не копим
  while (box.children.length >= 3) box.children[0].remove();
  const ok = !err && /готово|сохранен|скопирован|добавлен|подключено|включ|обновлен|загружен/i.test(text);
  const dur = err ? 7000 : 3800;
  const close = () => { t.classList.add('out'); setTimeout(() => t.remove(), 350); };
  const t = h('div', { class: 'toast' + (err ? ' err' : ok ? ' ok' : '') + (mode === 'mini' ? ' mini' : ''), style: `--dur:${dur}ms`, 'data-text': text },
    h('span', { class: 't-ico' }, icon(err ? 'info' : ok ? 'check' : 'sparkles', 15)), h('div', { class: 'grow t-text' }, text),
    h('button', { class: 't-x', title: 'Закрыть', onclick: (e) => { e.stopPropagation(); close(); } }, '×'));
  let timer = setTimeout(close, dur);
  t.onmouseenter = () => { clearTimeout(timer); t.classList.add('hold'); }; // пока читают — не исчезает
  t.onmouseleave = () => { t.classList.remove('hold'); clearTimeout(timer); timer = setTimeout(close, 1800); };
  t.onclick = () => { if (t.classList.contains('mini')) t.classList.remove('mini'); else close(); };
  box.append(t);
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

/* значки — в icons.js (общие с веб-панелью) */

/* темы — в theme.js (общие с веб-панелью) */

/* ================= состояние ================= */
let S = null;            // состояние от бэкенда
let statusSig = '';      // подпись последнего статуса: одинаковые события не перерисовывают главную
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
// свёрнутые подписки: запоминаются между запусками, чтобы не листать длинные списки серверов
const collapsed = new Set((() => { try { return JSON.parse(localStorage.getItem('ucCollapsedSubs') || '[]'); } catch { return []; } })());
const saveCollapsed = () => { try { localStorage.setItem('ucCollapsedSubs', JSON.stringify([...collapsed])); } catch { /* ignore */ } };
const toggleCollapsed = (id) => { collapsed.has(id) ? collapsed.delete(id) : collapsed.add(id); saveCollapsed(); };
let openMenu = null;          // id подписки с открытым меню «…»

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
const go = (p) => { enter = p !== page; page = p; draw(); }; // щелчок по уже открытому разделу его не перестраивает заново

/* ================= компоненты ================= */
// после щелчка снимаем фокус с переключателя: пока в нём фокус, перерисовка страницы откладывается (см. typing)
const Switch = (checked, onChange) => h('label', { class: 'switch' },
  h('input', { type: 'checkbox', checked, onchange: (e) => { onChange(e.target.checked); e.target.blur?.(); } }), h('span'));

// key — чей это переключатель: без него все переключатели с одинаковыми подписями делили один бегунок, и он летал между строками
const Seg = (opts, value, onChange, key) => h('div', { class: 'seg', 'data-key': key },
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
const plainName = (n) => String(n ?? '').trim(); // флаги остаются эмодзи: их рисует шрифт флагов
const ENGINE_LABEL = { xray: 'Xray', singbox: 'sing-box', awg: 'AmneziaWG', uni: 'UniConnect Core' };
const srvTags = (s) => (s.autoGroup ? [h('span', { class: 'tag hi' }, 'АВТО'), h('span', { class: 'tag' }, `${s.autoGroup.members.length} ${plural(s.autoGroup.members.length, 'сервер', 'сервера', 'серверов')}`)] : [
  h('span', { class: 'tag hi' }, s.protocol.toUpperCase()),
  h('span', { class: 'tag' }, s.network.toUpperCase()),
  h('span', { class: 'tag' }, s.security.toUpperCase()),
  s.warp && h('span', { class: 'tag hi' }, 'WARP'),
  s.via && h('span', { class: 'tag' }, '⇄ мост'),
  s.engines?.length === 1 && h('span', { class: 'tag' }, ENGINE_LABEL[s.engines[0]]),
]);

/* ---- качество серверов: рейтинг по истории настоящих проверок через сервер ---- */
const qGrade = (n) => (n < 0 ? ['', 'мало данных'] : n >= 85 ? ['ok', 'отлично'] : n >= 65 ? ['ok', 'хорошо'] : n >= 40 ? ['', 'средне'] : ['bad', 'плохо']);
const qText = (q) => (!q ? 'нет проверок' : q.loss >= 100 ? 'не отвечал' : `${q.ms} мс, потери ${q.loss}%`);
function qualityTag(x) {
  const q = S.quality?.[x.id];
  if (!q || q.score < 0) return null;
  const [cls, word] = qGrade(q.score);
  return h('span', { class: 'tag' + (cls ? ' ' + cls : ''), title: `Рейтинг ${q.score} из 100, ${word}. За сутки: ${qText(q.day)}. За неделю: ${qText(q.week)}` }, `★ ${q.score}`);
}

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
const APP_ICONS = [['classic', 'Классика', '/icon.png'], ['aurora', 'Аврора', 'icons/aurora.svg'], ['glass', 'Стекло', 'icons/glass.svg'], ['neon', 'Неон', 'icons/neon.svg'],
  ['mono', 'Графит', 'icons/mono.svg'], ['nova', 'Нова', 'icons/nova.svg'], ['shield', 'Щит', 'icons/shield.svg'], ['orbit', 'Орбита', 'icons/orbit.svg'],
  ['prism', 'Призма', 'icons/prism.svg'], ['pulse', 'Пульс', 'icons/pulse.svg'], ['sunset', 'Закат', 'icons/sunset.svg'], ['wave', 'Волна', 'icons/wave.svg'], ['key', 'Замок', 'icons/key.svg']];
const themeImg = (k) => S?.settings?.theme?.[k] || '';
const iconSrc = (id) => (id === 'custom' && themeImg('iconImg')) || (APP_ICONS.find((x) => x[0] === id) ?? APP_ICONS[0])[2];
// кнопка подключения: своя картинка или GIF, иначе значок приложения
const powerSrc = () => themeImg('powerImg') || iconSrc(S?.settings?.appIcon);
let iconSent = null;
function applyAppIcon() {
  const src = iconSrc(S?.settings?.appIcon);
  for (const img of document.querySelectorAll?.('img.appicon') ?? []) if (img.getAttribute('src') !== src) img.setAttribute('src', src);
  const ps = powerSrc();
  for (const img of document.querySelectorAll?.('img.powerimg') ?? []) {
    if (img.getAttribute('src') !== ps) img.setAttribute('src', ps);
    img.parentElement?.classList.toggle('custom', !!themeImg('powerImg'));
  }
  const fav = document.querySelector?.('link[rel=icon]');
  if (fav) fav.setAttribute('href', src);
  try { localStorage.setItem('appIconSrc', src === '/icon.png' ? '/logo.png' : src); } catch { /* нет хранилища */ }
  const key = `${src}|${themeImg('trayImg')}`;
  if (iconSent !== key && (S?.shell === 'electron' || S?.shell === 'go') && typeof Image !== 'undefined') { iconSent = key; sendIcons(src, themeImg('trayImg')).catch(() => { iconSent = null; }); }
}
// окну и трею нужны PNG: рисуем выбранную иконку на canvas, для трея — с цветной точкой состояния
async function sendIcons(src, traySrc) {
  const load = async (u) => { const im = new Image(); im.src = u; await im.decode(); return im; };
  const appImg = await load(src);
  const trayImg = traySrc ? await load(traySrc).catch(() => appImg) : appImg;
  const png = (size, dot, img = appImg) => {
    const c = document.createElement('canvas');
    c.width = c.height = size;
    const g = c.getContext('2d');
    // картинка не квадратная — вписываем по центру, как обложку
    const k = Math.max(size / img.naturalWidth, size / img.naturalHeight), w = img.naturalWidth * k, hh = img.naturalHeight * k;
    g.imageSmoothingQuality = 'high';
    g.drawImage(img, (size - w) / 2, (size - hh) / 2, w, hh);
    if (dot) {
      const r = size * 0.24, x = size - r - 1;
      g.beginPath(); g.arc(x, x, r + size * 0.06, 0, 7); g.fillStyle = '#0b0c10'; g.fill();
      g.beginPath(); g.arc(x, x, r, 0, 7); g.fillStyle = dot; g.fill();
    }
    return c.toDataURL('image/png');
  };
  const winSizes = Object.fromEntries([16, 24, 32, 48, 64, 256].map((n) => [n, png(n)]));
  await call('setAppIcon', { win: winSizes[256], winSizes,
    tray: { off: png(32, null, trayImg), on: png(32, '#2ecc71', trayImg), connecting: png(32, '#f39c12', trayImg), error: png(32, '#e74c3c', trayImg) } });
}

// своя картинка: файл → config/assets (в настройках остаётся только ссылка)
function pickImage(kind, onDone, accept = 'image/png,image/jpeg,image/gif,image/webp') {
  const inp = h('input', { type: 'file', accept, style: 'display:none' });
  inp.onchange = safe(async () => {
    const f = inp.files?.[0];
    inp.remove();
    if (!f) return;
    if (f.size > 20 * 1024 * 1024) throw new Error('Картинка больше 20 МБ');
    const data = await new Promise((res, rej) => { const r = new FileReader(); r.onload = () => res(r.result); r.onerror = () => rej(new Error('Не удалось прочитать файл')); r.readAsDataURL(f); });
    const r = await call('saveAsset', kind, data, f.name);
    onDone(r.url, f.name);
    toast('Картинка сохранена');
  });
  document.body.append(inp);
  inp.click();
}

// «Свои картинки и фон»: кнопка подключения, трей, фон (можно GIF), карточки, шрифт
function customLookCard() {
  const { t, setTheme, range } = settingsCtx();
  t.bgDim ??= 45; t.bgBlur ??= 0; t.cardAlpha ??= 92;
  const img = (u) => u && h('img', { class: 'lookprev', src: u, alt: '' });
  const pickBtn = (kind, key, label) => h('button', { class: 'btn small', onclick: () => pickImage(kind, (url) => setTheme({ [key]: url }, true)) }, label);
  const clearBtn = (key, kind) => t[key] && h('button', { class: 'btn small', onclick: () => { call('removeAsset', kind).catch(() => {}); setTheme({ [key]: '' }, true); } }, 'Убрать');
  return h('div', { class: 'card stack' }, h('h2', {}, 'Свои картинки и фон'),
    h('div', { class: 'sub', style: 'margin-bottom:4px' }, 'PNG, JPG, GIF или WebP до 20 МБ. GIF на фоне и на кнопке подключения анимируются.'),
    Row('Фон приложения', t.bg ? 'Картинка под всем интерфейсом' : 'Своя картинка или GIF вместо однотонного фона',
      h('div', { class: 'flex' }, img(t.bg), pickBtn('bg', 'bg', t.bg ? 'Заменить…' : 'Выбрать…'), clearBtn('bg', 'bg'))),
    t.bg && range('Затемнение фона', 'bgDim', 0, 90, 5, (v) => ` ${v}%`),
    t.bg && range('Размытие фона', 'bgBlur', 0, 30, 1, (v) => ` ${v} px`),
    range('Непрозрачность карточек', 'cardAlpha', 40, 100, 2, (v) => ` ${v}%`),
    Row('Кнопка подключения', t.powerImg ? 'Своя картинка вместо значка' : 'Значок приложения или своя картинка, GIF тоже можно',
      h('div', { class: 'flex' }, img(t.powerImg), pickBtn('power', 'powerImg', t.powerImg ? 'Заменить…' : 'Выбрать…'), clearBtn('powerImg', 'power'))),
    Row('Форма кнопки', null, Seg([['circle', 'Круг'], ['squircle', 'Капля'], ['square', 'Квадрат'], ['bare', 'Без рамки']], t.powerShape || 'circle', (v) => setTheme({ powerShape: v }, true))),
    Row('Анимация вокруг кнопки', 'Выбирается в «Анимации → Кнопка подключения»', h('button', { class: 'btn small', onclick: () => document.querySelector('.pfx-tiles')?.scrollIntoView({ behavior: 'smooth', block: 'center' }) }, 'Выбрать')),
    Row('Значок в трее', t.trayImg ? 'Своя картинка (с цветной точкой состояния)' : 'Как значок приложения',
      h('div', { class: 'flex' }, img(t.trayImg), pickBtn('tray', 'trayImg', t.trayImg ? 'Заменить…' : 'Своя картинка…'), clearBtn('trayImg', 'tray'))),
    Row('Шрифт', 'Для всего интерфейса: меню, кнопки, списки', h('select', { style: 'width:220px', onchange: (e) => setTheme({ font: e.target.value }, true) },
      Object.entries(FONTS).map(([v, [l]]) => h('option', { value: v, selected: (t.font || 'system') === v }, l)),
      t.fontUrl && h('option', { value: 'custom', selected: t.font === 'custom' }, `Свой: ${t.fontName || 'шрифт'}`))),
    Row('Свой шрифт', t.fontUrl ? `Загружен: ${t.fontName}` : 'Файл .ttf, .otf, .woff или .woff2 — например, скачанный с Google Fonts',
      h('div', { class: 'flex' },
        h('button', { class: 'btn small', onclick: () => pickImage('font', (url, name) => setTheme({ fontUrl: url, fontName: String(name).replace(/\.[^.]+$/, ''), font: 'custom' }, true), '.ttf,.otf,.woff,.woff2') }, t.fontUrl ? 'Заменить…' : 'Добавить шрифт…'),
        t.fontUrl && h('button', { class: 'btn small', onclick: () => { call('removeAsset', 'font').catch(() => {}); setTheme({ fontUrl: '', fontName: '', font: t.font === 'custom' ? 'system' : t.font }, true); } }, 'Убрать'))));
}

function langIconRows(s) {
  const cur = s.appIcon ?? 'classic';
  return [
    Row('Режим интерфейса', simpleUI() ? 'Простой: выбрал страну — подключился; лишние разделы скрыты' : 'Расширенный: все разделы, правила, мосты, логи', uiModeSeg()),
    Row('Язык', 'Язык интерфейса программы', h('select', { class: 'notr', style: 'width:200px', onchange: (e) => patchSettings({ lang: e.target.value }) },
      [['system', tr('Как в системе')], ...LANGS].map(([v, l]) => h('option', { value: v, selected: (s.lang ?? 'system') === v }, l)))),
    h('div', { class: 'row', style: 'align-items:flex-start' }, h('div', { class: 'grow' }, h('div', { class: 'title' }, 'Иконка приложения'),
      h('div', { class: 'sub' }, 'Значок окна, трея и кнопки подключения'),
      h('div', { class: 'iconpick' }, APP_ICONS.map(([id, name, src]) => h('button', { class: 'iconopt' + (cur === id ? ' on' : ''), title: name, onclick: () => patchSettings({ appIcon: id }) },
        h('img', { src, alt: '' }), h('span', {}, name))),
        // своя картинка: значок окна, панели задач, ярлыков и трея
        s.theme?.iconImg && h('button', { class: 'iconopt' + (cur === 'custom' ? ' on' : ''), title: 'Своя картинка', onclick: () => patchSettings({ appIcon: 'custom' }) },
          h('img', { src: s.theme.iconImg, alt: '' }), h('span', {}, 'Своя')),
        h('button', { class: 'iconopt add', title: 'Своя картинка (PNG, JPG, GIF): значок окна, ярлыков, трея и кнопки подключения',
          onclick: () => pickImage('icon', (url) => { s.theme.iconImg = url; patchSettings({ theme: { ...s.theme }, appIcon: 'custom' }); }) },
          h('i', { class: 'iconadd' }, '+'), h('span', {}, 'Своя…'))))),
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
const WEB_PANELS = [['uniconnect', 'UniConnect'], ['zashboard', 'zashboard'], ['metacubexd', 'MetaCubeXD'], ['yacd', 'Yacd']];
// ссылку — в обычном браузере (из окна на Go window.open открыл бы ещё одно окно WebView)
const TG_CHANNEL = 'https://t.me/uniconnect_app'; // канал проекта
const openLink = (url) => (S?.shell === 'go' ? call('openExternal', url) : Promise.resolve(window.open(url, '_blank')));
async function openWebPanelRun(id) {
  id = id ?? S.settings.webPanel ?? 'uniconnect';
  const name = WEB_PANELS.find((x) => x[0] === id)?.[1] ?? id;
  if (id !== 'uniconnect' && S.status.state !== 'on') { toast(`Сначала подключитесь: панель ${name} показывает работу ядра, пока оно запущено. Своя панель UniConnect работает всегда`, true); return; }
  webOpening = true; drawSide();
  if (id !== 'uniconnect') toast('Готовлю веб-панель…');
  try {
    const r = await call('webPanel', id);
    await openLink(r.builtin ? location.origin + r.path : r.url);
    toast(`Открываю ${r.name} в браузере`);
  } finally { webOpening = false; drawSide(); }
}
const openWebPanel = (id) => safe(openWebPanelRun)(typeof id === 'string' ? id : undefined);

function webPanelCard() {
  const s = S.settings;
  const builtin = (s.webPanel ?? 'uniconnect') === 'uniconnect';
  return h('div', { class: 'card' }, h('h2', {}, 'Веб-панель в браузере'),
    h('div', { class: 'sub', style: 'margin-bottom:6px' }, builtin
      ? 'Своя панель UniConnect: живая скорость, куда идёт трафик (VPN, напрямую, маршруты), программы и сайты, соединения с кнопкой «закрыть», серверы с пингом, Zapret, журнал. Вид настраивается полностью: стили, тема, фон и GIF, шрифт, блоки и их порядок — кнопка «Вид панели» в самой панели. Работает и без подключения.'
      : 'Сторонняя панель поверх ядра: трафик, соединения, правила и серверы. Открывается, пока ядро запущено; файлы панели скачиваются с GitHub при первом открытии.'),
    Row('Какая панель', null, Seg(WEB_PANELS, s.webPanel ?? 'zashboard', (v) => patchSettings({ webPanel: v }))),
    h('div', { class: 'flex' },
      h('button', { class: 'btn primary', disabled: webOpening, onclick: () => openWebPanel() }, 'Открыть в браузере'),
      !builtin && h('button', { class: 'btn', onclick: safe(async () => { toast('Скачиваю свежую версию панели…'); const r = await call('updateWebPanel'); toast(`Панель ${r.name} обновлена`); }) }, 'Обновить файлы панели')));
}

// Боковая панель: развёрнутая (значки + названия разделов, как в INCY) или свёрнутая (только значки). Выбор запоминается.
function sideOpen() {
  try { const v = localStorage.getItem('sideOpen'); return v == null ? true : v === '1'; } catch { return true; }
}
function toggleSide() {
  try { localStorage.setItem('sideOpen', sideOpen() ? '0' : '1'); } catch { /* ignore */ }
  drawSide();
}

/* ---- простой и расширенный режимы ---- */
const simpleUI = () => S?.settings?.uiMode === 'simple';
const SIMPLE_NAV = ['home', 'servers', 'apps', 'zapret', 'routing'];
const setUiMode = (v) => { patchSettings({ uiMode: v }); toast(v === 'simple' ? 'Простой режим: выберите страну и подключайтесь' : 'Расширенный режим: все разделы и настройки'); };
const uiModeSeg = () => Seg([['simple', 'Простой'], ['advanced', 'Расширенный']], simpleUI() ? 'simple' : 'advanced', setUiMode);

// страны — по флагу в начале названия сервера (как пишут в подписках)
const countryName = (cc) => { if (!cc) return 'Без страны'; try { return new Intl.DisplayNames(['ru'], { type: 'region' }).of(cc) ?? cc; } catch { return cc; } };
function countryGroups() {
  const map = new Map();
  for (const x of S.servers) {
    if (!x.supported || x.warp) continue;
    const m = String(x.name).match(/^\s*([\u{1F1E6}-\u{1F1FF}]{2})/u);
    const cc = m ? flagCode(m[1]) : '';
    if (!map.has(cc)) map.set(cc, { cc, list: [] });
    map.get(cc).list.push(x);
  }
  return [...map.values()].sort((a, b) => (a.cc ? 0 : 1) - (b.cc ? 0 : 1) || countryName(a.cc).localeCompare(countryName(b.cc), 'ru'));
}
const score = (x) => { const a = availOf(x); return a.cls === 'up' ? a.ms : a.cls === 'unk' ? 1e6 : 1e9; };
const bestIn = (list) => [...list].sort((a, b) => score(a) - score(b))[0];
async function pickCountry(g) {
  const b = bestIn(g.list);
  if (!b) return;
  if (b.id !== S.selectedServerId) await call('selectServer', b.id);
  if (!['on', 'connecting'].includes(S.status.state)) await call('connect');
  toast(`${countryName(g.cc)}: ${plainName(b.name)}`);
}
// папка программ → значок сервиса (для игр и клиентов из «Приложений»)
const FOLDER_BRAND = { valorant: 'riot', lol: 'riot', cs2: 'steam', roblox: 'roblox', fortnite: 'epic', steam: 'steam', epic: 'epic', battlenet: 'blizzard', discord: 'discord', telegram: 'telegram', spotify: 'spotify', faceit: 'faceit' };
let catalogAsked = false;
function appRouteIcon(exe, brand, name) {
  if (brand && typeof BRANDS !== 'undefined' && BRANDS[brand]) return setIcon({ id: brand, name });
  const path = typeof pathOf === 'function' ? pathOf(exe) : '';
  const src = typeof iconOf === 'function' ? iconOf(path) : null; // настоящий значок из exe
  if (src) return h('div', { class: 'set-ico' }, h('img', { class: 'exeico', src, alt: '' }));
  return h('div', { class: 'set-ico letter' }, String(name).charAt(0).toUpperCase());
}
const appTarget = (a) => (a.server ? (String(a.server).startsWith('proto:') ? a.server.slice(6).toUpperCase() : setTargetName(a.server, 'app:' + a.exe.toLowerCase())) : setTargetName('proxy'));
function routeItems() {
  const cat = Object.fromEntries((S.serviceSetCatalog ?? []).flatMap((g) => g.items.map((i) => [i.id, i])));
  const out = [];
  for (const [id, t] of Object.entries(S.settings.serviceSets ?? {})) {
    if (!t || t === 'direct' || t === 'block' || !cat[id]) continue;
    out.push({ keys: ['set:' + id], name: cat[id].name, target: setTargetName(t, 'set:' + id), ico: setIcon(cat[id]) });
  }
  const vpnApps = (S.apps ?? []).filter((a) => a.mode === 'proxy' || a.mode === 'vpn');
  if (vpnApps.length && typeof loadCatalog === 'function' && !catalogAsked && !CAT.installed) { catalogAsked = true; loadCatalog(); } // значки exe
  const folders = typeof APP_FOLDERS !== 'undefined' ? APP_FOLDERS : [];
  const used = new Set();
  for (const f of folders) { // игра со всеми своими процессами — одной строкой
    const mine = vpnApps.filter((a) => f.exes.some((e) => e.toLowerCase() === a.exe.toLowerCase()));
    if (!mine.length) continue;
    mine.forEach((a) => used.add(a.exe.toLowerCase()));
    out.push({ keys: mine.map((a) => 'app:' + a.exe.toLowerCase()), name: f.name, target: appTarget(mine[0]) + (mine.length > 1 ? ` · ${mine.length} ${plural(mine.length, 'процесс', 'процесса', 'процессов')}` : ''),
      ico: appRouteIcon(mine[0].exe, FOLDER_BRAND[f.id], f.name) });
  }
  for (const a of vpnApps) {
    if (used.has(a.exe.toLowerCase())) continue;
    const name = a.known?.label || String(a.exe).replace(/\.exe$/i, '');
    out.push({ keys: ['app:' + a.exe.toLowerCase()], name, target: appTarget(a), ico: appRouteIcon(a.exe, null, name) });
  }
  return out;
}
function routesCard() {
  const items = routeItems();
  if (!items.length) return null;
  const st = S.status.state, mainOff = !!S.status.mainOff && st === 'on';
  const active = items.filter((x) => !routeOff(x.keys)).length;
  const btns = st === 'on'
    ? (mainOff ? [h('button', { class: 'btn small primary', onclick: safe(() => call('setMain', true)) }, 'Включить VPN'), h('button', { class: 'btn small', onclick: safe(() => call('disconnect')) }, 'Выключить всё')]
      : [h('button', { class: 'btn small', onclick: safe(() => call('setMain', false)) }, 'Выключить VPN, оставить маршруты'), h('button', { class: 'btn small', onclick: safe(() => call('disconnect')) }, 'Выключить всё')])
    : st === 'off' || st === 'error' ? [active > 0 && h('button', { class: 'btn small primary', onclick: safe(() => call('setMain', false)) }, 'Включить маршруты')] : [];
  const groups = S.servers.filter((x) => x.autoGroup), plain = S.servers.filter((x) => !x.autoGroup && x.supported !== false);
  const chan = h('label', { class: 'svc-chan', title: 'Через какой сервер идут сервисы из маршрутов. Не зависит от основного подключения: смена сервера на главной сервисы не трогает' },
    icon('routing', 15), h('span', { class: 'svc-l' }, 'Канал сервисов'),
    h('select', { onchange: (e) => patchSettings({ svc: { server: e.target.value } }) },
      h('option', { value: 'main', selected: svcId() === 'main' }, 'Как основное подключение'),
      groups.length && h('optgroup', { label: 'Свои группы «Авто»' }, groups.map((x) => h('option', { value: x.id, selected: x.id === svcId() }, '⚡ ' + plainName(x.name)))),
      h('optgroup', { label: 'Серверы' }, plain.map((x) => h('option', { value: x.id, selected: x.id === svcId() }, plainName(x.name))))));
  return h('div', { class: 'card routes' },
    h('div', { class: 'flex', style: 'justify-content:space-between;gap:10px;flex-wrap:wrap' }, h('h2', { style: 'margin:0' }, 'Маршруты'), h('div', { class: 'flex', style: 'gap:12px' }, chan, h('button', { class: 'link', onclick: () => { routeView = 'sets'; go('routing'); } }, 'Настроить'))),
    h('div', { class: 'sub', style: 'margin:2px 0 8px' }, `VPN: ${st === 'on' && !mainOff ? 'вкл' : 'выкл'} · Маршруты: ${st === 'on' ? `${active} ${plural(active, 'работает', 'работают', 'работают')}` : 'выключены'}. Сервисы со своим VPN работают и когда VPN выключен кнопкой.`),
    items.map((x) => h('div', { class: 'rrow' + (routeOff(x.keys) ? ' paused' : '') }, x.ico,
      h('div', { class: 'grow ellipsis' }, h('div', { class: 'title ellipsis' }, x.name), h('div', { class: 'meta' }, x.target)),
      Switch(!routeOff(x.keys), (v) => toggleRoute(x.keys, v)))),
    btns.some(Boolean) && h('div', { class: 'flex', style: 'margin-top:8px' }, btns));
}

function countriesCard() {
  const groups = countryGroups();
  const cur = S.servers.find((x) => x.id === S.selectedServerId);
  const curCc = cur && String(cur.name).match(/^\s*([\u{1F1E6}-\u{1F1FF}]{2})/u);
  const curCode = curCc ? flagCode(curCc[1]) : '';
  if (!groups.length) return null;
  return h('div', { class: 'card countries' },
    h('div', { class: 'flex', style: 'justify-content:space-between' }, h('h2', { style: 'margin:0' }, 'Страна'), h('button', { class: 'link', onclick: () => setUiMode('advanced') }, 'Расширенный режим')),
    h('div', { class: 'sub', style: 'margin:2px 0 10px' }, 'Нажмите страну — подключусь к самому быстрому серверу в ней'),
    h('div', { class: 'cgrid' }, groups.map((g) => {
      const b = bestIn(g.list), a = availOf(b);
      const flag = g.cc ? h('img', { class: 'cflag', src: `flags/${g.cc.toLowerCase()}.png`, alt: g.cc }) : h('span', { class: 'cflag none' }, '🌐');
      return h('button', { class: 'cbtn' + (cur && g.list.some((x) => x.id === cur.id) && curCode === g.cc ? ' on' : ''), onclick: safe(() => pickCountry(g)) },
        flag, h('div', { class: 'grow ellipsis' }, h('div', { class: 'cname' }, countryName(g.cc)), h('div', { class: 'sub' }, `${g.list.length} ${plural(g.list.length, 'сервер', 'сервера', 'серверов')}`)),
        h('span', { class: 'ping ' + (a.cls === 'up' ? (a.ms < 120 ? 'good' : a.ms < 300 ? 'mid' : 'bad') : 'na') }, a.cls === 'up' ? `${a.ms} мс` : a.cls === 'down' ? 'n/a' : ''));
    })));
}

function drawSide() {
  const st = S.status.state;
  const open = sideOpen();
  const label = (name) => open && h('span', { class: 'nav-label' }, name.split(':')[0]);
  const navBtn = ([id, ico, name]) => h('button', { class: 'nav' + (page === id || (id === 'servers' && page === 'pingset') || (id === 'settings' && String(page).startsWith('set-')) ? ' active' : ''), title: open && !name.includes(':') ? null : name, onclick: () => go(id) }, icon(ico, 22),
    label(name),
    id === 'home' && st !== 'off' && h('i', { class: 'badge ' + (st === 'on' && S.status.mainOff ? 'routes' : st), title: st === 'on' && S.status.mainOff ? 'VPN выключен, маршруты сервисов работают' : null }),
    id === 'zapret' && S.zapret?.runtime?.running && h('i', { class: 'badge on' }));
  const side = document.getElementById('side');
  side.className = open ? 'open' : '';
  side.replaceChildren(
    h('div', { class: 'side-head' },
      h('div', { class: 'logo' }, h('img', { class: 'appicon', src: iconSrc(S.settings.appIcon), alt: 'UniConnect' })),
      open && h('span', { class: 'side-title' }, 'UniConnect'),
      h('button', { class: 'side-toggle', title: open ? 'Свернуть панель' : 'Развернуть панель: названия разделов', onclick: toggleSide }, icon('chevron', 16))),
    h('button', { class: 'nav search', title: 'Быстрый поиск: разделы, серверы, действия (Ctrl+K)', onclick: () => palOpen() }, icon('search', 22), label('Поиск'), open && h('span', { class: 'kbd' }, 'Ctrl K')),
    // Zapret (WinDivert) есть только в Windows
    ...NAV.filter(([id]) => id !== 'logs' && (!simpleUI() || SIMPLE_NAV.includes(id)) && (id !== 'zapret' || !S.platform || S.platform === 'win32')).map(navBtn),
    h('div', { class: 'grow' }),
    // служебное — вниз, над «Настройками»; в простом режиме его не видно
    ...(simpleUI() ? [] : [h('button', { class: 'nav' + (webOpening ? ' busy' : ''), title: 'Веб-панель в браузере (zashboard и др.): трафик, соединения, правила', onclick: openWebPanel }, icon('globe', 22), label('Веб-панель')),
      navBtn(['logs', 'logs', 'Логи'])]),
    navBtn(['settings', 'gear', 'Настройки']),
    h('button', { class: 'nav tg', title: 'Канал проекта в Telegram: новости и обновления', onclick: () => openLink(TG_CHANNEL) }, icon('send', 20), label('Канал')),
    h('div', { class: 'side-ver', title: 'Версия UniConnect' }, S.version ? `v${S.version}` : ''),
  );
  glide(side);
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
// буфер обмена читает сама программа: в окне WebView2 иначе всплывает запрос «Сайт хочет просматривать буфер обмена»
async function clipText() {
  if (S?.shell === 'go') { try { const t = await call('clipboardText'); if (typeof t === 'string') return t; } catch { /* ниже — как в браузере */ } }
  return navigator.clipboard.readText();
}
const pasteAdd = safe(async () => addFromText(await clipText()));

const sigBars = (ms, dots = false) => {
  const lvl = ms == null ? 0 : ms < 80 ? 4 : ms < 150 ? 3 : ms < 300 ? 2 : 1;
  const cls = ms == null ? 'na' : ms < 150 ? 'good' : ms < 300 ? 'mid' : 'bad';
  return h('span', { class: 'sig ' + cls + (dots ? ' dots' : '') }, [1, 2, 3, 4].map((i) => h('i', { class: i <= lvl ? 'on' : '' })));
};

// Доступность сервера: самый свежий результат (ручная проверка или фоновая)
const availOf = (x) => {
  if (x.autoGroup) return groupAvail(x);
  const p = S.pingAt?.[x.id] ?? 0, hl = S.health?.[x.id];
  if (!p && !hl) return { cls: 'unk', ms: undefined, text: 'ещё не проверялся' };
  const manual = p >= (hl?.at ?? 0);
  const ms = manual ? S.pings[x.id] : hl.ms;
  const how = manual ? S.pingHow?.[x.id] : null; // чем измерено: без этого цифры разных способов не сравнить
  const by = how ? how.method : 'фоновая проверка';
  return ms == null ? { cls: 'down', ms: null, text: `${by}: нет ответа${how ? ` за ${how.timeout / 1000} с` : ''}` } : { cls: 'up', ms, text: `${by}: ${ms} мс` };
};
// у группы «Авто» нет своего отклика: показываем лучший из измеренных участников и прямо это пишем
function groupAvail(g) {
  const list = g.autoGroup.members.map((id) => S.servers.find((s) => s.id === id)).filter((s) => s && !s.autoGroup).map((s) => ({ s, a: availOf(s) }));
  const up = list.filter((r) => r.a.cls === 'up').sort((p, q) => p.a.ms - q.a.ms);
  if (up.length) return { cls: 'up', ms: up[0].a.ms, group: true, text: `Самый быстрый участник: ${plainName(up[0].s.name)}, ${up[0].a.ms} мс. Отвечают ${up.length} из ${list.length}` };
  if (list.length && list.every((r) => r.a.cls === 'down')) return { cls: 'down', ms: null, group: true, text: 'Ни один сервер группы не отвечает' };
  return { cls: 'unk', ms: undefined, group: true, text: 'Серверы группы ещё не проверялись' };
}
const msText = (a) => (a.ms === undefined ? '' : a.ms === null ? 'нет' : `${a.group ? 'от ' : ''}${a.ms} мс`);
// как показывать пинг: цифры, шкала, оба, точки (настраивается в «Настройки пинга»)
const spinner = (cls = '') => h('i', { class: 'ring ' + cls, 'aria-label': 'проверяю' });
// ячейка пинга одной ширины: кружок, цифры и пустое место занимают одинаково, и строка не прыгает
const pingCells = (a, id) => [h('span', { class: 'pingbox', 'data-ping': id, title: a.text }, pingParts(a, id))];
const pingParts = (a, id) => {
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
  if (r.cancelled) { toast(`Проверка остановлена: проверено ${r.done} из ${r.total}`); return; }
  const one = scope.startsWith?.('id:') && S.servers.find((x) => x.id === scope.slice(3));
  if (one && !one.autoGroup) { const id = one.id, ms = S.pings?.[id]; toast(r.ok ? `${S.pingHow?.[id]?.method ?? 'Отклик'}: ${ms} мс` : 'Сервер не отвечает', !r.ok); return; }
  toast(`Доступно ${r.ok} из ${r.total}`, r.ok === 0);
});
const stopPing = safe(() => call('pingCancel'));
// кнопка проверки: пока проверка идёт, она же её останавливает и показывает ход
const pingRunText = () => (S.pinging ? `Остановить · ${S.pinging.done}/${S.pinging.total}` : '');
const pingBtn = (scope, label, cls = 'btn') => {
  const p = S.pinging, mine = !!p && (scope === 'all' || p.scope === scope);
  return h('button', { class: cls + ' pingbtn', 'data-prun': mine, disabled: !!p && !mine, title: mine ? 'Остановить проверку: уже полученные значения останутся' : null, onclick: () => (S.pinging ? stopPing() : runPing(scope)) }, mine ? pingRunText() : label);
};
const pingPct = () => (S.pinging ? Math.round((S.pinging.done / Math.max(1, S.pinging.total)) * 100) : 0);
// Результат проверки меняет только свою строку: перерисовывать всю страницу на каждый сервер — это мерцание и сбитая прокрутка
function patchPing(id) {
  for (const s of S.servers) {
    if (s.id !== id && !s.autoGroup?.members.includes(id)) continue;
    const a = availOf(s), key = CSS.escape(s.id);
    for (const el of document.querySelectorAll(`[data-ping="${key}"]`)) { el.title = a.text; el.replaceChildren(...pingParts(a, s.id)); }
    for (const el of document.querySelectorAll(`[data-dot="${key}"]`)) { setCls(el, 'dot ' + a.cls); el.title = a.text; }
  }
}
function patchPingRun() {
  for (const el of document.querySelectorAll('[data-prun]')) el.textContent = pingRunText();
  for (const el of document.querySelectorAll('[data-prunbar]')) el.style.width = pingPct() + '%';
}

/* ---- подписки: обновление видно у самой подписки, список серверов при этом не трогается ---- */
const subBusy = new Set();
const refreshSubs = safe(async (subs) => {
  const todo = subs.filter((x) => !subBusy.has(x.id));
  if (!todo.length) return;
  todo.forEach((x) => subBusy.add(x.id)); render();
  let ok = 0, last = null, fail = null;
  for (const x of todo) {
    try { last = await call('refreshSubscription', x.id); ok++; } catch (e) { fail = `${x.name}: ${e.message}`; }
    subBusy.delete(x.id); render();
  }
  if (fail) toast(`${fail}. Прежние серверы остались`, true);
  else toast(todo.length > 1 ? 'Подписки обновлены' : `Обновлено: ${last.count} ${plural(last.count, 'сервер', 'сервера', 'серверов')}${last.kept ? `, из них ${last.kept} оставлены из прежнего списка` : ''}`);
});
const subError = (sub) => sub?.error && h('div', { class: 'sub sub-err', title: sub.error.text }, `Не обновилась ${new Date(sub.error.at).toLocaleString('ru-RU')}: ${sub.error.text}. Работает прежний список`);
// К какой подписке относится сервер, добавленный в программе: группа «Авто» из её серверов или WARP за её сервером
// стоят рядом с ней (сверху), а не теряются в «Добавлены вручную»
function subOf(x, depth = 0) {
  if (x.subId) return S.subscriptions.some((s) => s.id === x.subId) ? x.subId : '';
  if (depth > 5) return '';
  const by = (id) => { const y = S.servers.find((s) => s.id === id); return y ? subOf(y, depth + 1) : ''; };
  if (x.autoGroup) { const ids = new Set(x.autoGroup.members.map(by)); return ids.size === 1 ? [...ids][0] : ''; }
  return x.via ? by(x.via) : '';
}
function serverGroups() {
  const at = new Map(S.servers.map((x) => [x.id, subOf(x)]));
  return [...S.subscriptions.map((sub) => ({ sub, list: [...S.servers.filter((x) => !x.subId && at.get(x.id) === sub.id), ...S.servers.filter((x) => x.subId === sub.id)] })),
    { sub: null, list: S.servers.filter((x) => !at.get(x.id)) }];
}
// точечная проверка одного сервера: настоящий запрос через него, а не просто «порт открыт»
const pingOneBtn = (x) => h('button', { class: 'ibtn', title: x.autoGroup ? 'Проверить каждый сервер этой группы' : 'Проверить отклик этого сервера', disabled: !!S.pinging, onclick: (e) => { e.stopPropagation(); runPing('id:' + x.id); } }, icon('gauge', 16));
const realServers = (list = S.servers) => list.filter((x) => !x.autoGroup); // группа «Авто» — не отдельный сервер, в счётчики не входит
const LOCK_HINT = 'Серверы подписки не удаляются по одному. Можно удалить только подписку целиком.';

const plural = (n, one, few, many) => { const a = n % 10, b = n % 100; return a === 1 && b !== 11 ? one : a >= 2 && a <= 4 && (b < 12 || b > 14) ? few : many; };

function serverLine(x, i = 0) {
  const a = availOf(x);
  return h('div', { class: 'srv' + (x.id === S.selectedServerId ? ' sel' : '') + (x.supported ? '' : ' off'), style: `--i:${Math.min(i, 14)}`, onclick: safe(() => call('selectServer', x.id)) },
    h('i', { class: 'dot ' + a.cls, 'data-dot': x.id, title: a.text }),
    h('div', { class: 'grow' },
      h('div', { class: 'title ellipsis' }, nameNodes(x.name)),
      h('div', { class: 'meta' },
        ...(x.autoGroup ? [
          h('span', { class: 'p-proto', title: 'Ваша группа: работает самый быстрый сервер, при сбое подключение переходит на другой' }, 'АВТО'), ' · ',
          h('span', { class: 'p-net' }, `${x.autoGroup.members.length} ${plural(x.autoGroup.members.length, 'сервер', 'сервера', 'серверов')}`), ' · ',
          h('span', { class: 'p-sec' }, 'СВОЯ ГРУППА'),
        ] : x.group ? [
          h('span', { class: 'p-proto', title: 'Ядро само выбирает самый быстрый узел и переключается, если он отвалится' }, 'АВТО'), ' · ',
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
    pingOneBtn(x),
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
    h('div', { class: 'subhead', onclick: () => { toggleCollapsed(id); draw(); } },
      h('span', { class: 'chev' + (closed ? ' shut' : '') }, icon('chevron', 18)),
      h('div', { class: 'grow' }, h('div', { class: 'title ellipsis' }, sub ? sub.name : 'Добавлены вручную'),
        sub?.updatedAt > 0 && h('div', { class: 'meta' }, ago(sub.updatedAt)), subError(sub)),
      h('span', { class: 'count' }, sub ? list.filter((x) => x.subId === sub.id).length : realServers(list).length),
      sub && tool('refresh', 'Обновить подписку', () => refreshSubs([sub]), subBusy.has(sub.id)),
      tool('gauge', S.pinging ? 'Остановить проверку' : 'Проверить всю подписку', () => (S.pinging ? stopPing() : runPing(id)), !!S.pinging && (S.pinging.scope === id || S.pinging.scope === 'all')),
      sub && h('div', { class: 'menu-wrap' },
        tool('dots', 'Ещё', () => { openMenu = openMenu === id ? null : id; draw(); }),
        openMenu === id && h('div', { class: 'menu' },
          h('button', { onclick: safe(async () => { openMenu = null; if (await ask(`Удалить подписку «${sub.name}» целиком вместе со всеми её серверами?`)) await call('removeSubscription', sub.id); else draw(); }) }, 'Удалить подписку целиком')))),
    !closed && ui && h('div', { class: 'traffic' },
      h('div', { class: 'bar' }, h('i', { style: `width:${ui.total ? Math.min(100, (used / ui.total) * 100) : 0}%` })),
      h('div', { class: 'meta' }, `${ui.total ? '' : '∞ | '}${(used / 1024 ** 3).toFixed(2)} GB / ${ui.total ? (ui.total / 1024 ** 3).toFixed(0) + ' GB' : '∞'}` + (ui.expire ? ` · до ${new Date(ui.expire * 1000).toLocaleDateString('ru-RU')}` : ''))),
    !closed && h('div', { class: 'srvlist' }, list.map((x, i) => serverLine(x, i))));
}

/* ---- панели главной: доступность серверов, мосты, живой лог, диагностика ---- */
const logCls = (l) => (/error|fatal|fail|ошибк|не удалось|неожиданно|не принял|недоступ/i.test(l) ? 'l-err' : /warn|предупр|попытк|пробую|занят|отключ/i.test(l) ? 'l-warn' : /подключено|готово|доступно|успешно|started|ok\b/i.test(l) ? 'l-ok' : '');

let availOrder = []; // порядок строк «Серверы сейчас»: пока идёт проверка, они не переставляются
function availPanel() {
  const rows = S.servers.map((x) => ({ x, a: availOf(x) }));
  const up = rows.filter((r) => !r.a.group && r.a.cls === 'up').length, down = rows.filter((r) => !r.a.group && r.a.cls === 'down').length;
  const at = new Map(availOrder.map((id, i) => [id, i]));
  if (S.pinging && at.size) rows.sort((p, q) => (at.get(p.x.id) ?? 1e9) - (at.get(q.x.id) ?? 1e9));
  else rows.sort((p, q) => ({ up: 0, unk: 1, down: 2 }[p.a.cls] - { up: 0, unk: 1, down: 2 }[q.a.cls]) || ((p.a.ms ?? 1e9) - (q.a.ms ?? 1e9)));
  availOrder = rows.map((r) => r.x.id);
  const pg = S.pinging;
  // автоподключение прямо здесь: звёздочка — сервер в списке автоподключения
  const au = S.settings.auto ?? { mode: 'selected', ids: [], failover: false };
  const pool = S.servers.filter((x) => x.supported !== false && !x.autoGroup);
  const allIds = pool.filter((x) => !x.warp).map((x) => x.id);
  const known = new Set(pool.map((x) => x.id));
  const eff = au.ids.length ? au.ids.filter((id) => known.has(id)) : allIds;
  const effSet = new Set(eff);
  const star = (id) => {
    const on = effSet.has(id);
    return h('button', { class: 'ibtn astar' + (on ? ' on' : ''), title: on ? 'В автоподключении — нажмите, чтобы убрать' : 'Добавить в автоподключение', onclick: safe(async (e) => {
      e.stopPropagation();
      const cur = new Set(eff);
      if (on) cur.delete(id); else cur.add(id);
      if (!cur.size) { toast('Оставьте хотя бы один сервер для автоподключения', true); return; }
      const same = cur.size === allIds.length && allIds.every((i) => cur.has(i));
      await call('setSettings', { auto: { ids: same ? [] : [...eff.filter((i) => cur.has(i)), ...[...cur].filter((i) => !eff.includes(i))] } });
    }) }, icon('star', 16));
  };
  if (!S.servers.length) {
    return h('div', { class: 'panel' },
      h('div', { class: 'panel-head' }, h('div', { class: 'grow' }, h('div', { class: 'title' }, 'Серверы и автоподключение'), h('div', { class: 'meta' }, 'серверов пока нет'))),
      h('div', { class: 'avail-empty' }, icon('servers', 30), h('div', {}, 'Вставьте подписку или ключ — здесь появятся серверы с пингом. Звёздочкой отмечаются те, к которым UniConnect подключается сам.'),
        h('button', { class: 'btn primary small', onclick: pasteAdd }, icon('clip', 14), ' Вставить из буфера')));
  }
  return h('div', { class: 'panel' },
    h('div', { class: 'panel-head' },
      h('div', { class: 'grow' }, h('div', { class: 'title' }, 'Серверы и автоподключение'), h('div', { class: 'meta' }, `работают ${up} · не отвечают ${down} · в автоподключении ${eff.length} из ${allIds.length}`)),
      pingBtn('all', 'Проверить', 'btn small')),
    h('div', { class: 'flex auto-row' },
      h('span', { class: 'meta' }, 'Автоподключение:'), Seg(AUTO_MODES, au.mode, (v) => call('setSettings', { auto: { mode: v } })),
      h('span', { class: 'grow' }), h('label', { class: 'flex auto-start', title: 'Подключаться при запуске программы' }, h('span', { class: 'meta' }, 'при запуске'), Switch(!!S.settings.autoConnect, (v) => patchSettings({ autoConnect: v })))),
    pg && h('div', { class: 'bar scan' }, h('i', { 'data-prunbar': true, style: `width:${pingPct()}%` })),
    h('div', { class: 'avail' }, rows.slice(0, 12).map(({ x, a }) => h('div', { class: 'arow', onclick: safe(() => call('selectServer', x.id)) },
      h('i', { class: 'dot ' + a.cls, 'data-dot': x.id, title: a.text }), h('span', { class: 'ellipsis grow' + (x.id === S.selectedServerId ? ' cur' : '') }, nameNodes(x.name)), ...pingCells(a, x.id), !x.warp && star(x.id)))),
    rows.length > 12 && h('button', { class: 'link', style: 'margin-top:6px', onclick: () => go('servers') }, `ещё ${rows.length - 12} — на вкладке «Серверы»`));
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
  const el = HM.el[name];
  if (!el || HM.sig[name] === sig) return; // в компактном виде части панелей нет
  const again = name in HM.sig;
  HM.sig[name] = sig;
  const scroll = scrollOf(el);
  el.replaceChildren(...[build()].flat(Infinity).filter(Boolean));
  if (!again) return;
  restoreScroll(el, scroll);
  settle(el);
};
const setCls = (el, c) => { if (el.className !== c) el.className = c; };
const STATE_TEXT = { off: 'Нажмите, чтобы подключиться', connecting: 'Подключаюсь…', on: 'Подключено', error: 'Не удалось подключиться' };

/* ===== Вид главной: раскладка и блоки (хранится только в этом окне) ===== */
const HOME_BLOCKS = { stats: 'Сводка (доступно, отклик, режим)', ip: 'IP подключения (под названием сервера)', avail: 'Серверы и автоподключение', bridges: 'Мосты', log: 'Живой лог' };
// флаг страны из кода (PL → 🇵🇱)
const flagOf = (cc) => (/^[A-Z]{2}$/.test(cc ?? '') ? String.fromCodePoint(...[...cc].map((c) => 0x1f1e6 + c.charCodeAt(0) - 65)) : '🌍');
let exitIp = null, exitAsked = '';
function askExitIp() {
  const st = S.status;
  // адрес меняют не только сервер, но и мост, WARP и участник группы «Авто»: старый IP после переключения не показываем
  const srv = S.servers.find((x) => x.id === S.selectedServerId);
  const key = st.state === 'on' && !st.mainOff ? [st.since, S.selectedServerId, srv?.via, S.warp?.on && S.warp.mode, (srv?.autoGroup || S.settings.autoPick) && S.traffic?.autoNow].join('|') : '';
  if (!key || exitAsked === key) return;
  exitAsked = key; exitIp = null;
  // ответ мог прийти, когда уже выбран другой сервер: чужой адрес не показываем
  const done = (r) => { if (exitAsked !== key) return; exitIp = r || false; if (HM) { HM.sig.ip = null; refreshHome(); } };
  call('exitInfo', key).then(done, () => done(false));
}
// «[EU] мобильный» → «🇪🇺 мобильный»: код страны в скобках становится флагом
const prettyName = (n) => plainName(String(n ?? '').replace(/^\s*[\[(]([A-Za-z]{2})[\])]\s*/, (m, cc) => flagOf(cc.toUpperCase()) + ' '));
// IP подключения — под названием активного подключения. Строка занимает своё место всегда, поэтому экран не прыгает.
function ipLine() {
  askExitIp();
  const st = S.status;
  if (st.state !== 'on' || st.mainOff) return h('span', { class: 'ip-line' }, ' ');
  if (exitIp) return h('span', { class: 'ip-line on', title: 'Так вас видят сайты через VPN' }, h('span', {}, flagOf(exitIp.country)), h('b', {}, exitIp.ip));
  if (exitIp === false) return h('button', { class: 'link ip-line', title: 'Нажмите, чтобы спросить ещё раз', onclick: () => { exitAsked = ''; HM.sig.ip = null; refreshHome(); } }, 'IP узнать не удалось · повторить');
  return h('span', { class: 'ip-line' }, 'узнаю IP…');
}

// Честное состояние защиты: зелёное — только когда туннель забирает весь трафик и сервер ответил на проверку
function protection() {
  const st = S.status;
  if (S.killSwitch?.active) return ['unk', 'Интернет заблокирован', 'Сработало аварийное отключение: мимо VPN ничего не уходит, пока он не подключится снова'];
  if (st.state === 'connecting') return ['unk', 'Защита: неизвестно', 'Подключение ещё не закончено'];
  if (st.state !== 'on') return ['off', 'Не защищено', 'VPN выключен: сайты видят ваш настоящий адрес'];
  if (st.mainOff) return ['off', 'Не защищено', 'VPN выключен кнопкой: через него идут только сервисы и программы из маршрутов'];
  const c = lastCheck && lastCheck.id === S.selectedServerId && lastCheck.since === st.since ? lastCheck : null;
  if (c?.err) return ['unk', 'Защита: неизвестно', 'Подключение включено, но сервер не ответил на проверку'];
  if (!st.tun) return st.sysProxy
    ? ['part', 'Защищено частично', 'Без TUN через VPN идут только программы, которые используют прокси Windows (в основном браузеры). Игры, голос, WebRTC и DNS остальных программ идут напрямую']
    : ['off', 'Не защищено', 'Включён только локальный прокси: через VPN идут лишь программы, которые вы сами на него настроили'];
  if (c?.ms == null) return ['unk', 'Защита: проверяю', 'Жду ответа сервера'];
  const rules = S.settings.mode !== 'global';
  if (rules && !S.profile?.globalProxy) return ['part', 'Защищено частично', 'По профилю через VPN идёт только выбранное правилами, всё остальное — напрямую, с вашим настоящим адресом'];
  const all = ['xray', 'awg'].includes(st.engine) ? 'Трафик проходит через туннель' : 'Весь трафик проходит через адаптер UniConnect, включая DNS, WebRTC и IPv6';
  return ['on', rules ? 'Защищено по правилам' : 'Защищено', `${all}. Напрямую идёт только то, что разрешают ваши правила и настройки. Сервер ответил в ${new Date(c.at).toLocaleTimeString('ru-RU')}`];
}
const protChip = () => { const [cls, text, hint] = protection(); return h('span', { class: 'prot ' + cls, title: hint }, h('i'), text); };

// Путь подключения: через что проходит трафик от компьютера до сайта
function pathCard() {
  const st = S.status, x = S.servers.find((s) => s.id === S.selectedServerId);
  const on = st.state === 'on' && !st.mainOff, w = S.warp ?? {};
  const via = x?.via && S.servers.find((s) => s.id === x.via);
  const now = x?.autoGroup && on && S.traffic?.autoNow ? S.traffic.autoNow : '';
  const nodes = w.on && w.mode === 'solo' ? ['Cloudflare WARP'] : [via && plainName(via.name), x ? plainName(x.name) + (now ? ` → ${plainName(now)}` : '') : 'сервер не выбран', w.on && 'Cloudflare WARP'].filter(Boolean);
  const how = !on ? 'VPN выключен: трафик идёт напрямую. Так он пойдёт после включения' : st.tun ? 'Весь трафик через TUN' : st.sysProxy ? 'Через прокси Windows' : 'Через локальный прокси';
  return h('div', { class: 'card pathcard' + (on ? ' on' : '') },
    h('div', { class: 'flex', style: 'justify-content:space-between;gap:10px' }, h('h2', { style: 'margin:0' }, 'Путь подключения'),
      h('button', { class: 'link', onclick: () => { routeView = 'sets'; go('routing'); } }, 'Маршруты')),
    h('div', { class: 'pathline' }, ['Компьютер', ...nodes, 'Интернет'].flatMap((n, i) => [i > 0 && h('i', {}, '→'), h('span', { class: i > 0 && i <= nodes.length ? 'mid' : '' }, n)])),
    h('div', { class: 'meta' }, `${how} · ${S.settings.mode === 'global' ? 'режим «Глобально»' : `профиль «${S.profile?.name ?? ''}»`}`));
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
// по умолчанию (и один раз при переходе на 2.0): одна колонка, только сводка и «Мой IP»
const HOME_DEFAULT = { mode: 'one', order: ['stats', 'ip', 'avail', 'bridges', 'log'], hidden: ['avail', 'bridges', 'log'] };
function homeLayout() {
  let v = {};
  try {
    if (localStorage.getItem('homeLayoutV') !== '2') { localStorage.setItem('homeLayout', JSON.stringify(HOME_DEFAULT)); localStorage.setItem('homeLayoutV', '2'); }
    v = JSON.parse(localStorage.getItem('homeLayout') || 'null') ?? HOME_DEFAULT;
  } catch { v = HOME_DEFAULT; }
  const order = [...new Set([...(v.order ?? []).filter((k) => HOME_BLOCKS[k]), ...Object.keys(HOME_BLOCKS)])];
  return { mode: ['split', 'one', 'compact'].includes(v.mode) ? v.mode : 'one', order, hidden: (v.hidden ?? []).filter((k) => HOME_BLOCKS[k]) };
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
  HM.auto = h('div', { class: 'autoline' });
  HM.power = h('button', { class: 'power off' + (themeImg('powerImg') ? ' custom' : ''), onclick: safe(() => call('toggle')) }, h('img', { class: 'powerimg', src: powerSrc(), alt: '' }));
  HM.orb = h('div', { class: 'orb off' },
    h('i', { class: 'wave' }), h('i', { class: 'wave w2' }), h('i', { class: 'wave w3' }),
    h('i', { class: 'orbit o1' }, h('b')), h('i', { class: 'orbit o2' }, h('b')), h('i', { class: 'orbit o3' }, h('b')),
    h('i', { class: 'pfx' }, h('b'), h('b'), h('b'), h('b'), h('b'), h('b'), h('b'), h('b')), HM.power);
  HM.stateEl = h('div', { class: 'sub state-text off' });
  const L = homeLayout();
  const showIp = !L.hidden.includes('ip');
  const hero = h('div', { class: 'hero' }, HM.speedRow, HM.orb, box('srv', 'srvname ellipsis'), showIp && box('ip', 'ip-under'), HM.stateEl, h('div', { class: 'flex center hero-meta' }, box('prot'), HM.ping, HM.mem, HM.auto),
    h('div', { class: 'flex center hero-acts' },
      h('button', { class: 'hbtn', onclick: checkNow }, icon('gauge', 16), 'Проверить соединение'),
      HM.pick = h('button', { class: 'hbtn toggle' + (S.settings.autoPick ? ' on' : ''), title: 'Авто-выбор: работает лучший сервер из списка автоподключения, с упавшего UniConnect уходит сам. Включается и выключается мгновенно, как TUN',
        onclick: safe(async () => { const v = !S.settings.autoPick; await patchSettings({ autoPick: v }); toast(v ? 'Авто-выбор включён: работает лучший сервер из списка' : 'Авто-выбор выключен: снова выбранный сервер'); }) }, h('i', { class: 'tdot' }), icon('wand', 16), 'Авто-выбор'),
      h('button', { class: 'hbtn', onclick: () => runDiag() }, icon('info', 16), 'Диагностика')));
  const actions = h('div', { class: 'actions' },
    h('button', { class: 'btn big', onclick: () => go('servers') }, icon('plus', 18), ' Добавить'),
    h('button', { class: 'btn big', onclick: pasteAdd }, icon('clip', 18), ' Вставить'),
    h('button', { class: 'btn big sq', title: 'Все серверы', onclick: () => go('servers') }, icon('servers', 18)));
  // в простом режиме справа только сводка: страну выбирают карточкой под кнопкой
  const side = L.order.filter((k) => !L.hidden.includes(k) && k !== 'ip' && !(simpleUI() && ['avail', 'bridges', 'log'].includes(k)));
  const sideBox = (k) => box(k, k === 'stats' ? 'stats home-sec' : 'home-sec');
  const top = [box('offline'), box('modes', 'modes')];
  const below = [box('banners'), simpleUI() && box('countries'), box('routes'), box('diag')];
  let root;
  if (L.mode === 'compact') {
    // как компактный вид INCY: весь экран под подписку, включение — полоской снизу
    HM.bar = h('button', { class: 'cbar-power off', title: 'Подключить / отключить', onclick: safe(() => call('toggle')) }, h('i'));
    HM.barState = h('div', { class: 'sub' });
    root = h('div', { class: 'home-compact' },
      h('div', { class: 'home-main' }, ...top, box('path'), ...below, actions, box('sub')),
      h('div', { class: 'cbar' }, HM.bar, h('div', { class: 'grow ellipsis' }, box('srv', 'srvname ellipsis'), h('div', { class: 'flex cbar-meta' }, HM.barState, showIp && box('ip', 'ip-under'))), box('prot'), HM.speedRow));
  } else if (L.mode === 'one') {
    // одна колонка: кнопка по центру, сводка под ней, ниже подписка и остальные блоки
    const rest = side.filter((k) => k !== 'stats');
    // кнопка по центру, под ней сводка; ниже две колонки: слева подписка, справа «Серверы сейчас», мосты и лог
    root = h('div', { class: 'home-one' }, ...top, hero, side.includes('stats') && sideBox('stats'), ...below,
      h('div', { class: 'home-cols' + (rest.length ? '' : ' solo') }, h('div', { class: 'home-col' }, actions, box('sub')), rest.length > 0 && h('div', { class: 'home-col' }, ...rest.map(sideBox))));
  } else {
    // две колонки: слева включение, предупреждения и маршруты, справа сводка, подписка и остальные панели
    const rest = side.filter((k) => k !== 'stats');
    root = h('div', { class: 'home-grid' },
      h('div', { class: 'home-main' }, ...top, hero, ...below),
      h('div', { class: 'home-side' }, side.includes('stats') && box('stats', 'stats'), actions, box('sub'), ...rest.map(sideBox)));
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
  rollText(HM.up.val, fmtSpeed(t?.upSpeed ?? 0));
  rollText(HM.down.val, fmtSpeed(t?.downSpeed ?? 0));
  put(HM.up.total, t?.up != null ? `${tr('всего')} ${fmtBytes(t.up)}` : '');
  put(HM.down.total, t?.down != null ? `${tr('всего')} ${fmtBytes(t.down)}` : '');
  setCls(HM.speedRow, 'speedrow' + (on ? ' on' : ''));
  if (HM.pick) HM.pick.classList.toggle('on', !!S.settings.autoPick);
  if (HM.auto) { // автовыбор: переключатель «Авто» и какой сервер/протокол работает сейчас
    const st = S.status;
    const sel = S.servers.find((x) => x.id === S.selectedServerId);
    const pick = on ? !!st.autoPick : !!S.settings.autoPick;
    const now = t?.autoNow ? S.servers.find((x) => x.name === t.autoNow) : null;
    const grp = !!sel?.autoGroup && !pick, can = !pick && (grp || (sel?.siblings ?? 0) > 0), autoOn = grp || !!S.settings.autoProto;
    const names = (st.autoNames ?? []).map((n) => String(n).toUpperCase());
    let nowTxt = '';
    if (on && st.together && names.length) nowTxt = `вместе: ${[...new Set(names)].join(' + ')}`;
    else if (now) nowTxt = grp || pick ? plainName(now.name) : String(now.protocol).toUpperCase();
    const sig = [can, autoOn, grp, pick, nowTxt].join('|');
    if (HM.auto.dataset.sig !== sig) {
      HM.auto.dataset.sig = sig;
      HM.auto.replaceChildren(...(can ? [
        h('button', { class: 'auto-chip' + (autoOn ? ' on' : ''), disabled: grp,
          title: grp ? 'Выбрана ваша группа «Авто»: подключение само держит её серверы'
            : autoOn ? 'Автовыбор протокола включён: протоколы этого сервера работают вместе (или по очереди — Настройки → Соединение). Нажмите, чтобы выключить'
              : `На этом сервере ещё ${sel.siblings} ${plural(sel.siblings, 'протокол', 'протокола', 'протоколов')}. Нажмите, чтобы они работали вместе и подменяли друг друга при сбое`,
          onclick: safe(async () => { await patchSettings({ autoProto: !S.settings.autoProto }); toast(S.settings.autoProto ? 'Автовыбор протокола включён' : 'Автовыбор протокола выключен'); }) },
        h('i', { class: 'auto-dot' }), icon('wand', 13), autoOn ? 'Авто вкл' : 'Авто выкл'),
      ] : []), ...(nowTxt ? [h('span', { class: 'auto-now', title: 'Что работает сейчас' }, `сейчас: ${nowTxt}`)] : []));
    }
  }

  // память ядра: «12.0 МБ · Норма»
  const m = t?.memory;
  if (!m) { put(HM.mem, ''); return; }
  const [lvl, word] = m < 150 * 2 ** 20 ? ['ok', 'Норма'] : m < 400 * 2 ** 20 ? ['mid', 'Много'] : ['bad', 'Очень много'];
  setCls(HM.mem, 'memline ' + lvl);
  HM.mem.replaceChildren(icon('chip', 15), ` ${(m / 2 ** 20).toFixed(1)} ${tr('МБ')} · ${tr(word)}`);
  HM.mem.title = tr('Память, которую занимает ядро VPN');
}

let warnOpen = false; const warnHidden = new Set();
function refreshHome() {
  if (!HM) return; // главная сейчас не открыта
  if (!!HM.el.countries !== simpleUI()) { redrawHome(); return; } // режим поменяли — главную строим заново
  const st = S.status, s = S.settings;
  const server = S.servers.find((x) => x.id === S.selectedServerId);
  const win = S.platform === 'win32';

  const routesOnly = st.state === 'on' && !!st.mainOff;
  const look = routesOnly ? 'off' : st.state;
  setCls(HM.orb, 'orb ' + look); setCls(HM.power, 'power ' + look + (themeImg('powerImg') ? ' custom' : ''));
  if (HM.bar) {
    setCls(HM.bar, 'cbar-power ' + look);
  }
  const stText = routesOnly ? (st.routes ? `VPN выключен · сервисы со своим VPN работают (${st.routes})` : 'VPN выключен · включится мгновенно')
    : st.applying ? 'Подключено · готовлю изменения…' : st.swap ? 'Применяю изменения…' : STATE_TEXT[st.state];
  if (HM.barState && HM.barState.textContent !== stText) HM.barState.textContent = stText;
  HM.power.title = routesOnly ? 'Нажмите, чтобы включить VPN' : STATE_TEXT[st.state];
  setCls(HM.stateEl, 'sub state-text ' + look + (routesOnly ? ' routes' : ''));
  if (HM.stateEl.textContent !== stText) HM.stateEl.textContent = stText;
  HM.timer.textContent = (st.state === 'on' || st.swap) && st.since && !routesOnly ? fmtTime(Date.now() - st.since) : '00:00:00';
  homeTraffic();
  paintPing();
  sec('prot', protection().join('|'), protChip);
  sec('path', JSON.stringify([st.state, st.mainOff, st.tun, st.sysProxy, S.selectedServerId, server?.name, server?.via, S.warp?.on, S.warp?.mode, s.mode, S.profile?.name, simpleUI(), server?.autoGroup && S.traffic?.autoNow]), pathCard);
  sec('srv', server?.name ?? '', () => (server ? nameNodes(server.name) : h('span', { class: 'muted' }, 'Сервер не выбран')));

  sec('offline', String(offline), () => offline && h('div', { class: 'banner err' }, OFFLINE_TEXT));
  sec('routes', JSON.stringify([st.state, st.mainOff, S.settings.serviceSets, S.settings.routesOff, (S.apps ?? []).map((a) => [a.exe, a.mode, a.server]), S.servers.length, S.lostRoutes, svcId(), typeof CAT !== 'undefined' ? Object.keys(CAT.icons ?? {}).length : 0]), routesCard);
  sec('countries', JSON.stringify([S.servers.map((x) => { const a = availOf(x); return [x.id, x.name, a.cls, a.ms, x.supported]; }), S.selectedServerId]), countriesCard);
  sec('modes', JSON.stringify([simpleUI(), s.tun, s.systemProxy, s.lan, s.mode, S.warp?.on, warpToggling, S.zapret?.enabled, S.zapret?.runtime?.running]), () => simpleUI() ? [] : [
    Chip('TUN', s.tun, () => patchSettings({ tun: !s.tun })),
    Chip('Системный прокси', s.systemProxy, () => patchSettings({ systemProxy: !s.systemProxy })),
    Chip('LAN', s.lan, () => patchSettings({ lan: !s.lan })),
    Chip(warpToggling ? 'WARP…' : 'WARP', !!S.warp?.on, toggleWarp),
    Chip('Zapret', !!S.zapret?.enabled, toggleZapretHome),
    Seg([['rules', 'Правила'], ['global', 'Глобально']], s.mode, (v) => patchSettings({ mode: v }))]);

  sec('diag', diag === 'run' ? 'run' : JSON.stringify(diag), diagCard);

  // уведомления стоят ПОД кнопкой: так при подключении кнопка не прыгает вниз-вверх
  sec('banners', JSON.stringify([S.killSwitch?.active, S.killSwitch?.reason, core && [core.xray, core.singbox, core.awg], progress?.text, S.admin, S.tunReady, tunGranting, win && s.tun, st.state === 'error' ? st.error : '', st.warnings, st.notApplied, S.lostRoutes, server && [server.id, server.engines, server.hybrid], S.warp?.on && S.warp.mode, S.update?.available && [S.update.latest, S.update.busy, S.update.ready, Math.round((S.update.progress ?? 0) * 20)], S.guardFw && st.state]), () => {
    const kids = [];
    const u = S.update ?? {};
    let dismissed = ''; try { dismissed = localStorage.getItem('updDismiss') ?? ''; } catch { /* ignore */ }
    if (u.available && dismissed !== u.latest) kids.push(h('div', { class: 'banner upd-banner' },
      h('span', { class: 'sec-ico' }, icon('download', 20)),
      h('div', { class: 'grow' }, h('div', { class: 'title' }, `Вышел UniConnect ${u.latest}`),
        h('div', { class: 'sub' }, u.busy ? `Скачиваю… ${Math.round((u.progress ?? 0) * 100)}%` : u.ready ? 'Обновление скачано и готово к установке. Серверы и настройки сохранятся' : 'Новая версия на GitHub. Обновление займёт минуту, серверы и настройки сохранятся')),
      !u.busy && h('button', { class: 'btn primary small', onclick: safe(async () => {
        if (S.status.state === 'on' && !(await ask('Обновление закроет программу и VPN на минуту, потом UniConnect откроется уже новой версией. Продолжить?', { ok: 'Обновить' }))) return;
        const r = await call('installUpdate'); toast(r?.started ? 'Устанавливаю… UniConnect перезапустится сам' : 'Открыл страницу выпуска');
      }) }, u.ready ? 'Установить' : 'Обновить'),
      h('button', { class: 'btn small', onclick: () => { page = 'settings'; enter = true; draw(); } }, 'Что нового'),
      h('button', { class: 'chip-x', title: 'Скрыть до следующей версии', onclick: () => { try { localStorage.setItem('updDismiss', u.latest); } catch { /* ignore */ } HM.sig.banners = null; refreshHome(); } }, '×')));
    if (S.guardFw && st.state !== 'connecting') kids.push(h('div', { class: 'banner warn' },
      h('span', { class: 'sec-ico' }, icon('lock', 20)),
      h('div', { class: 'grow' }, h('div', { class: 'title' }, 'Защита от утечек включена'),
        h('div', { class: 'sub' }, st.state === 'on' ? 'TUN выключен, поэтому программы из списка могут работать только через системный прокси. Напрямую их не пускает брандмауэр Windows.'
          : `Программы из списка (${(S.settings.guard?.apps ?? []).length}) не выходят в интернет без VPN. Подключитесь — и они заработают.`)),
      h('button', { class: 'btn small', onclick: safe(async () => { await call('guardRelease'); toast('Программы пущены без VPN до следующего отключения'); }) }, 'Пустить без VPN')));
    if (S.killSwitch?.active) kids.push(h('div', { class: 'banner bad' },
      h('div', { class: 'title' }, 'Интернет заблокирован аварийным отключением'),
      h('div', { class: 'sub' }, `VPN отключился сам${S.killSwitch.reason ? ` (${S.killSwitch.reason})` : ''}, поэтому весь трафик мимо VPN заблокирован. Блокировка снимется сама, как только VPN подключится.`),
      h('div', { class: 'flex', style: 'margin-top:10px' },
        h('button', { class: 'btn primary', onclick: safe(() => call('connect')) }, 'Подключить снова'),
        h('button', { class: 'btn', onclick: safe(async () => { await call('killSwitchRelease'); toast('Интернет разблокирован'); }) }, 'Вернуть интернет без VPN'))));
    if (S.warp?.on) kids.push(h('div', { class: 'banner info small' }, S.warp.mode === 'solo'
      ? 'WARP включён: трафик идёт напрямую в Cloudflare WARP, без вашего сервера.'
      : `WARP включён: трафик идёт через ваш сервер и дальше через Cloudflare WARP.`));
    const have = (e) => (e === 'xray' ? core?.xray : e === 'awg' ? core?.awg : e === 'uni' ? core?.uni : core?.singbox);
    const coreBanner = (title, text, which) => h('div', { class: 'banner warn' }, h('div', { class: 'title' }, title), h('div', { class: 'sub' }, text),
      h('div', { class: 'flex', style: 'margin-top:10px' }, h('button', { class: 'btn primary', disabled: !!progress, onclick: safe(() => installCore(which)) }, progress ? progress.text : 'Скачать')));
    if (st.state === 'error') {
      kids.push(h('div', { class: 'banner err' }, st.error, h('div', { class: 'flex', style: 'margin-top:8px' },
        h('button', { class: 'btn small', onclick: () => { call('copy', st.error); toast('Скопировано'); } }, 'Копировать'),
        h('button', { class: 'btn small', onclick: () => runDiag() }, 'Диагностика'),
        h('button', { class: 'btn small', onclick: () => go('logs') }, 'Открыть логи'))));
    }
    if (st.notApplied) kids.push(h('div', { class: 'banner warn' },
      h('div', { class: 'title' }, 'Изменения не применены'),
      h('div', { class: 'sub' }, `${String(st.notApplied).replace(/\.?$/, '.')} Продолжает работать прежнее подключение.`),
      h('div', { class: 'flex', style: 'margin-top:8px' }, h('button', { class: 'btn small primary', onclick: safe(() => call('connect')) }, 'Повторить'), h('button', { class: 'btn small', onclick: () => go('logs') }, 'Открыть логи'))));
    const lost = Object.keys(S.lostRoutes ?? {});
    if (lost.length) kids.push(h('div', { class: 'banner warn' },
      h('div', { class: 'title' }, `Нет выбранного сервера: ${lost.map(lostRouteName).join(', ')}`),
      h('div', { class: 'sub' }, 'Сервер пропал из подписки или удалён. Ваш выбор сохранён: если сервер вернётся, он подхватится сам. Пока эти маршруты идут через общий VPN.'),
      h('div', { class: 'flex', style: 'margin-top:8px' }, h('button', { class: 'btn small primary', onclick: () => { const k = lost[0]; if (k.startsWith('app:')) go('apps'); else { routeView = k.startsWith('bind:') ? 'expert' : 'sets'; go('routing'); } } }, 'Выбрать другой сервер'),
        S.subscriptions.length > 0 && h('button', { class: 'btn small', onclick: () => refreshSubs(S.subscriptions) }, 'Обновить подписки'))));
    if (core && !core.uni && !core.xray && !core.singbox) kids.push(h('div', { class: 'banner warn' }, h('div', { class: 'title' }, 'Ядра нет рядом с программой'), h('div', { class: 'sub' }, 'Файл ядра UniConnect не найден: его мог удалить антивирус. Установите UniConnect поверх ещё раз, серверы и настройки сохранятся.')));
    else if (core && server?.engines?.length && !server.engines.some(have)) {
      if (server.engines[0] === 'awg') {
        kids.push(h('div', { class: 'banner warn' }, h('div', { class: 'title' }, 'Для этого сервера нужен AmneziaWG for Windows'),
          h('div', { class: 'sub' }, 'Установите его и перезапустите UniConnect. Если он стоит не в стандартной папке, укажите путь к amneziawg.exe в Настройки → Ядра.'),
          h('div', { class: 'flex', style: 'margin-top:10px' }, h('button', { class: 'btn primary', onclick: () => openLink(AWG_URL) }, 'Открыть страницу загрузки'))));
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
    // предупреждения свёрнуты в одну строку, чтобы не занимать экран; закрытое не возвращается до следующего подключения
    const warns = (st.warnings ?? []).filter((x) => !/^Ядро:/.test(x) && !(lost.length && /Выбор сохранён/.test(x)) && !warnHidden.has(`${st.since}|${x}`));
    const again = () => { HM.sig.banners = null; refreshHome(); };
    if (warns.length) kids.push(h('div', { class: 'banner warn small warnbox' },
      h('button', { class: 'warnhead', onclick: () => { warnOpen = !warnOpen; again(); } },
        h('span', { class: 'grow ellipsis' }, warnOpen || warns.length > 1 ? `Предупреждения: ${warns.length}` : warns[0]), h('span', { class: 'setarrow ' + (warnOpen ? 'up' : 'down') }, icon('chevron', 14))),
      h('button', { class: 'chip-x', title: 'Скрыть до следующего подключения', onclick: () => { warns.forEach((x) => warnHidden.add(`${st.since}|${x}`)); again(); } }, '×'),
      warnOpen && h('div', { class: 'warnlist' }, warns.map((w) => h('div', {}, w)))));
    return kids;
  });

  const groups = serverGroups().filter((g) => g.list.length);
  const cur = groups.find((g) => g.list.some((x) => x.id === S.selectedServerId)) ?? groups[0];
  sec('sub', JSON.stringify([cur?.sub?.id, cur?.sub?.updatedAt, cur?.sub?.error, cur?.sub && subBusy.has(cur.sub.id), cur?.sub?.userinfo, cur?.list.map((x) => { const a = availOf(x); return [x.id, x.name, x.locked, x.supported, x.via, a.cls, a.ms]; }), S.selectedServerId, [...collapsed], openMenu, S.pinging && S.pinging.scope, groups.length, s.ping?.display]), () => cur
    ? [h('div', { class: 'label' }, 'ТЕКУЩАЯ ПОДПИСКА'), subCard(cur.sub, cur.list), groups.length > 1 && h('div', { class: 'sub', style: 'text-align:center;margin-top:10px' }, `Ещё подписок: ${groups.length - 1}, на вкладке «Серверы»`)]
    : h('div', { class: 'sub', style: 'text-align:center;margin-top:18px' }, 'Серверов пока нет. Нажмите «Вставить», скопировав ссылку подписки, ссылки vless:// или конфиг WireGuard / AmneziaWG'));

  const cur2 = server ? availOf(server) : null;
  const all = realServers(), upN = all.filter((x) => availOf(x).cls === 'up').length;
  const realMs = lastCheck && st.state === 'on' && lastCheck.id === S.selectedServerId && lastCheck.since === st.since && lastCheck.ms != null ? lastCheck.ms : null;
  sec('stats', JSON.stringify([realMs, upN, all.length, cur2?.ms, cur2?.text, st.state, st.tun, st.engine, s.lan, S.lanAddresses?.[0]]), () => [
    h('div', { class: 'stat' }, h('div', { class: 'meta' }, 'Доступно'), h('div', { class: 'big' }, `${upN}`, h('small', {}, ` / ${all.length}`))),
    h('div', { class: 'stat', title: realMs != null ? 'Пинг через VPN (последняя проверка соединения)' : cur2?.text ?? 'Пинг до сервера' }, h('div', { class: 'meta' }, realMs != null ? 'Пинг через VPN' : cur2?.group ? 'Лучший в группе' : 'Отклик'), h('div', { class: 'big' }, realMs ?? (cur2 && cur2.ms != null ? `${cur2.ms}` : '—'), h('small', {}, ' мс'))),
    h('div', { class: 'stat' }, h('div', { class: 'meta' }, 'Режим'), h('div', { class: 'big sm' }, st.state === 'on' ? (st.engine === 'awg' ? 'AWG' : st.tun ? 'TUN' : 'Прокси') : '—'), s.lan && S.lanAddresses?.[0] && h('div', { class: 'meta' }, `LAN ${S.lanAddresses[0]}`))]);

  sec('ip', JSON.stringify([st.state, st.since, st.mainOff, S.selectedServerId, exitIp]), ipLine);
  sec('avail', JSON.stringify([S.servers.map((x) => { const a = availOf(x); return [x.id, x.name, a.cls, a.ms]; }), S.selectedServerId, S.pinging?.scope, s.ping?.display]), availPanel);
  const brSig = [S.servers.map((x) => [x.id, x.name, x.via, availOf(x).cls, availOf(x).ms]), bridgeDraft, S.selectedServerId];
  sec('bridges', JSON.stringify(brSig), bridgePanel);
  sec('log', `${logs.length}|${logs[logs.length - 1] ?? ''}`, logPanel);
}

async function installCore(which = 'all') {
  progress = { text: 'Начинаю…', p: 0 }; render();
  try { core = await call('installCore', which); toast('Готово'); } finally { progress = null; render(); }
}

/* ================= Ядро: три профиля одного UniConnect Core ================= */
let coreList = null, coreAsked = false, coreBusy = '', coreOpen = '';
const mbText = (n) => `${(n / 1048576).toFixed(n < 10485760 ? 1 : 0).replace('.', ',')} МБ`;
async function loadCores() {
  coreAsked = true;
  try { coreList = (await call('coreProfiles')) ?? { single: true, list: [] }; } catch (e) { coreList = { single: true, list: [], error: e.message }; }
  draw();
}
async function chooseCore(x) {
  const lost = x.missing ?? [];
  const on = S.status?.state === 'on';
  const text = [`Перейти на ${x.name}?`, on ? 'VPN перезапустится: соединения через него откроются заново. Прямой выход на эти секунды закрыт.' : '',
    lost.length ? `С этим ядром не заработают серверы: ${lost.slice(0, 5).map((s) => s.name).join(', ')}${lost.length > 5 ? ` и ещё ${lost.length - 5}` : ''}. Они останутся в списке.` : ''].filter(Boolean).join('\n\n');
  if ((on || lost.length) && !(await ask(text))) return;
  coreBusy = x.id; draw();
  try { coreList = await call('setCoreProfile', x.id); core = await call('coreStatus'); toast(`Работает ${x.name}`); } finally { coreBusy = ''; draw(); }
}
function coreCard() {
  if (!coreAsked) loadCores();
  const c = coreList;
  const head = h('h2', {}, 'Ядро');
  if (!c) return h('div', { class: 'card' }, head, h('div', { class: 'sub' }, 'Читаю сведения о ядрах…'));
  if (c.single) return h('div', { class: 'card' }, head, Row('UniConnect Core', c.version ? `Версия ${c.version}` : 'Файл ядра не найден. Переустановите программу.', null));
  return h('div', { class: 'card' }, head,
    h('div', { class: 'sub', style: 'margin-bottom:8px' }, `UniConnect Core ${c.version} · ${c.arch}. Собственное ядро UniConnect в трёх сборках. Подписки, маршруты и настройки при переходе не меняются.`),
    h('div', { class: 'corelist' }, c.list.map((x) => {
      const open = coreOpen === x.id;
      return h('div', { class: 'corerow' + (x.current ? ' on' : '') },
        h('div', { class: 'flex' },
          h('div', { class: 'grow' }, h('div', { class: 'title' }, x.name, x.current && h('span', { class: 'tag hi', style: 'margin-left:8px' }, 'Работает')),
            h('div', { class: 'sub' }, x.about),
            x.here && h('div', { class: 'meta', style: 'margin-top:4px' }, `Занимает ${mbText(x.size)}` + (x.packed ? ` · при скачивании ${mbText(x.packed)}` : '')),
            !x.here && h('div', { class: 'meta', style: 'margin-top:4px' }, 'Этой сборки рядом с программой нет'),
            x.error && h('div', { class: 'meta', style: 'margin-top:4px;color:var(--err)' }, x.error),
            x.missing?.length > 0 && h('div', { class: 'meta', style: 'margin-top:4px;color:var(--warn)', title: x.missing.map((s) => `${s.name}: ${s.why}`).join('\n') }, `Не заработают серверы: ${x.missing.length}`)),
          x.protocols?.length > 0 && h('button', { class: 'btn small', onclick: () => { coreOpen = open ? '' : x.id; draw(); } }, open ? 'Скрыть' : 'Что умеет'),
          !x.current && x.here && !x.error && h('button', { class: 'btn small primary', disabled: !!coreBusy, onclick: safe(() => chooseCore(x)) }, coreBusy === x.id ? 'Перехожу…' : 'Выбрать')),
        open && h('div', { class: 'coremore' },
          h('div', { class: 'meta' }, 'Протоколы'), h('div', { class: 'flex wrap' }, x.protocols.map((p) => h('span', { class: 'tag' }, p))),
          h('div', { class: 'meta', style: 'margin-top:8px' }, 'Транспорты'), h('div', { class: 'flex wrap' }, x.features.map((p) => h('span', { class: 'tag' }, p))),
          x.missing?.length > 0 && [h('div', { class: 'meta', style: 'margin-top:8px' }, 'Ваши серверы, которые с этим ядром не заработают'), x.missing.map((s) => h('div', { class: 'sub' }, `${s.name}: ${s.why}`))]));
    })));
}

/* ================= Подробный замер: каждая цифра говорит, что она значит ================= */
let measured = null, measuring = '', measureSite = '';
const timeText = (x) => `${x.median < 10 ? x.median.toFixed(1).replace('.', ',') : Math.round(x.median)} мс`;
const spreadText = (x) => (x.count > 1 ? `от ${Math.round(x.best)} до ${Math.round(x.worst)}, разброс ${Math.round(x.spread)}` : 'один замер');
async function runMeasure(id) {
  measuring = id; measured = null; draw();
  try { measured = { id, ...(await call('measure', id, measureSite)) }; } finally { measuring = ''; draw(); }
}
function measureCard() {
  const on = S.status?.state === 'on';
  const list = [['direct', 'Напрямую, без VPN'], ...S.servers.filter((x) => x.supported).map((x) => [x.id, x.name])];
  const chosen = measureCard.id ?? S.selectedServerId ?? 'direct';
  const m = measured;
  const line = (title, about, v, note) => h('div', { class: 'row' }, h('div', { class: 'grow' }, h('div', { class: 'title' }, title), h('div', { class: 'sub' }, about)),
    h('div', { style: 'text-align:right' }, h('div', { class: 'title' }, v ? timeText(v) : '—'), h('div', { class: 'meta' }, v ? spreadText(v) : note ?? 'не измерено')));
  return OPT_SECTION('ПОДРОБНЫЙ ЗАМЕР',
    h('div', { class: 'sub', style: 'margin-bottom:8px' }, 'Одно число «пинг» мало о чём говорит: путь до сервера, до сайта через него и рукопожатие — разные вещи. Здесь они по отдельности. Идёт через работающее ядро, другие соединения не трогает. Задержка внутри игры может отличаться: у игры свои серверы.'),
    h('div', { class: 'flex' },
      h('select', { style: 'max-width:260px', onchange: (e) => { measureCard.id = e.target.value; } }, list.map(([v, l]) => h('option', { value: v, selected: v === chosen }, l))),
      h('input', { type: 'text', class: 'grow', placeholder: 'Сайт: www.gstatic.com (если пусто)', value: measureSite, oninput: (e) => { measureSite = e.target.value.trim(); } }),
      h('button', { class: 'btn primary', disabled: !on || !!measuring, title: on ? '' : 'Сначала подключитесь', onclick: safe(() => runMeasure(measureCard.id ?? chosen)) }, measuring ? 'Измеряю…' : 'Измерить')),
    m && h('div', { style: 'margin-top:10px' },
      line('До VPN-сервера', m.server ? `TCP-соединение с ${m.server}, мимо VPN` : 'Путь идёт без сервера', m.server_connect, m.server_note && /UDP/.test(m.server_note) ? 'сервер работает по UDP: соединения нет' : undefined),
      line('Путь до сайта', 'Пока через выбранный путь не открылось соединение с сайтом', m.open),
      line('Рукопожатие TLS', 'Шифрование с самим сайтом', m.tls, /^http:/.test(m.link) ? 'сайт без шифрования' : undefined),
      line('Ответ сайта', 'Запрос и ответ по уже открытому соединению: это и есть задержка до сервиса', m.answer),
      line('Всё вместе', 'От нуля до первого ответа', m.total),
      h('div', { class: 'meta', style: 'margin-top:8px' }, `${m.link} · путь: ${m.way}${m.leaf !== m.way ? ` → ${m.leaf}` : ''} · попыток ${m.attempts}, без ответа ${m.failures} · ${new Date(m.at).toLocaleTimeString()}`),
      m.error && h('div', { class: 'meta', style: 'color:var(--warn)' }, `Последняя ошибка: ${m.error}`)));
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
      h('div', { class: 'sub optinfo' }, PING_METHOD_INFO[p.method]),
      h('div', { class: 'row' }, h('div', { class: 'grow' }, h('div', { class: 'title' }, 'Точная проверка'),
        h('div', { class: 'sub' }, p.exact ? 'Пинг меряется настоящим запросом через каждый сервер. Если порт отвечает, а провайдер режет само соединение, сервер честно покажется недоступным. Этим же способом выбирается сервер для автоподключения' : 'Включите, если сервер «пингуется», но не работает: обычный пинг проверяет только порт')),
        Switch(!!p.exact, (v) => set({ exact: v })))),
    OPT_SECTION('ОТОБРАЖЕНИЕ ПИНГА',
      OptGrid([['numbers', 'Цифры'], ['bars', 'Шкала'], ['both', 'Оба'], ['dots', 'Точки']], p.display, (v) => set({ display: v })),
      h('div', { class: 'preview' }, h('span', { class: 'meta' }, 'Так это выглядит в списке: '), ...pingCells(sample))),
    OPT_SECTION('ТЕСТОВЫЙ URL', urlInput,
      h('div', { class: 'meta', style: 'margin:10px 0 4px' }, http ? 'Пресеты' : 'Пресеты (для HTTP GET, HEAD и точной проверки)'),
      PING_PRESETS.map(([u, l]) => h('button', { class: 'preset' + (p.url === u ? ' on' : ''), onclick: () => set({ url: u }) }, h('span', { class: 'grow' }, l), p.url === u && h('span', {}, '✓')))),
    OPT_SECTION('ТАЙМ-АУТ',
      stepper('Тайм-аут пинга', 'Максимальное время ожидания ответа', p.timeout, `${p.timeout / 1000}s`, () => set({ timeout: Math.max(1000, p.timeout - 1000) }), () => set({ timeout: Math.min(15000, p.timeout + 1000) })),
      stepper('Замеров на сервер', 'Берётся лучший результат', p.attempts, String(p.attempts), () => set({ attempts: Math.max(1, p.attempts - 1) }), () => set({ attempts: Math.min(5, p.attempts + 1) }))),
    h('div', { class: 'flex', style: 'margin-top:18px' }, pingBtn('all', 'Проверить все серверы сейчас', 'btn primary')),
    pingResults(),
    measureCard(),
  ];
}
// результаты по каждому серверу отдельно: значение, способ и исход. Группы «Авто» сюда не входят: у них нет своего отклика
function pingResults() {
  const rows = S.servers.filter((x) => !x.autoGroup && (S.pingAt?.[x.id] || S.pinging?.pending?.includes(x.id)));
  if (!rows.length) return h('div', { class: 'sub', style: 'margin-top:12px' }, 'Здесь появится отклик каждого сервера в миллисекундах.');
  return OPT_SECTION('РЕЗУЛЬТАТЫ', S.pinging && h('div', { class: 'bar scan' }, h('i', { 'data-prunbar': true, style: `width:${pingPct()}%` })),
    h('div', { class: 'srvlist' }, rows.map((x) => {
      const a = availOf(x);
      return h('div', { class: 'arow' }, h('i', { class: 'dot ' + a.cls, 'data-dot': x.id, title: a.text }),
        h('span', { class: 'ellipsis grow' }, nameNodes(x.name)), h('span', { class: 'meta' }, S.pingHow?.[x.id]?.method ?? ''), ...pingCells(a, x.id));
    })));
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
  const paste = safe(async () => { addBox.value = await clipText(); });

  const protos = ['all', ...new Set(S.servers.map((x) => x.protocol))];
  const q = search.toLowerCase();
  const match = (x) => (protoFilter === 'all' || x.protocol === protoFilter) && (!q || x.name.toLowerCase().includes(q));

  const srvRow = (x, i) => {
    const a = availOf(x);
    return h('div', { class: 'srv' + (x.id === S.selectedServerId ? ' sel' : '') + (x.supported ? '' : ' off'), style: `--i:${Math.min(i, 14)}`, onclick: safe(() => call('selectServer', x.id)) },
      h('i', { class: 'dot ' + a.cls, 'data-dot': x.id, title: a.text }),
      h('div', { class: 'grow' }, h('div', { class: 'title ellipsis' }, nameNodes(x.name)),
        h('div', { class: 'flex', style: 'margin-top:4px' }, srvTags(x), qualityTag(x), !x.supported && h('span', { class: 'tag' }, 'не поддерживается'))),
      ...pingCells(a, x.id),
      pingOneBtn(x),
      x.supported && x.ubTcp && h('button', { class: 'ibtn ub' + (S.unblock?.[x.id]?.on ? ' on' : ''), title: S.unblock?.[x.id]?.on ? 'Разблокировка включена' : 'Разблокировать сервер', onclick: (e) => { e.stopPropagation(); openUnblock(x.id); } }, icon('unlock', 16)),
      x.locked
        ? h('span', { class: 'ibtn locked', title: LOCK_HINT, onclick: (e) => { e.stopPropagation(); toast(LOCK_HINT); } }, icon('lock', 16))
        : h('button', { class: 'btn small danger', title: 'Удалить', onclick: (e) => { e.stopPropagation(); safe(() => call('removeServer', x.id))(); } }, '✕'));
  };

  const groups = serverGroups();
  const groupEls = groups.map(({ sub, list }) => {
    const shown = list.filter(match);
    if (!list.length) return null;
    const ui = sub?.userinfo;
    const used = ui ? (ui.upload ?? 0) + (ui.download ?? 0) : null;
    const gid = sub?.id ?? 'manual';
    const own = sub ? list.filter((x) => x.subId === gid) : realServers(list); // свои группы и мосты рядом с подпиской в её счёт не идут
    const up = own.filter((x) => availOf(x).cls === 'up').length;
    const shut = collapsed.has(gid) && !q && protoFilter === 'all'; // при поиске и фильтре подписка раскрыта, чтобы результат был виден
    return h('div', { class: 'card' },
      h('div', { class: 'flex' },
        h('button', { class: 'ibtn round', title: shut ? 'Показать серверы подписки' : 'Скрыть серверы подписки', onclick: () => { toggleCollapsed(gid); draw(); } },
          h('span', { class: 'chev' + (shut ? ' shut' : '') }, icon('chevron', 18))),
        h('div', { class: 'grow', style: 'cursor:pointer', onclick: () => { toggleCollapsed(gid); draw(); } }, h('div', { class: 'title' }, sub ? sub.name : 'Добавлены вручную'),
          h('div', { class: 'sub' }, `${own.length} ${plural(own.length, 'сервер', 'сервера', 'серверов')} · работают ${up}` + (sub?.updatedAt ? ` · обновлено ${new Date(sub.updatedAt).toLocaleString('ru-RU')}` : '')), subError(sub)),
        pingBtn(gid, 'Проверить всех', 'btn small'),
        sub && h('button', { class: 'btn small subbtn', disabled: subBusy.has(sub.id), onclick: () => refreshSubs([sub]) }, subBusy.has(sub.id) ? [spinner('sm'), ' Обновляю'] : 'Обновить'),
        sub && h('button', { class: 'btn small danger', onclick: safe(async () => { if (await ask(`Удалить подписку «${sub.name}» целиком вместе со всеми её серверами?`)) await call('removeSubscription', sub.id); }) }, 'Удалить подписку')),
      // полоса проверки занимает своё место всегда: появляясь, она сдвигала весь список вниз
      h('div', { class: 'bar scan' + (S.pinging?.scope === gid ? '' : ' idle') }, h('i', { 'data-prunbar': S.pinging?.scope === gid, style: `width:${S.pinging?.scope === gid ? pingPct() : 0}%` })),
      ui && h('div', {},
        h('div', { class: 'bar' }, h('i', { style: `width:${ui.total ? Math.min(100, (used / ui.total) * 100) : 0}%` })),
        h('div', { class: 'sub' }, `${fmtBytes(used)} / ${ui.total ? fmtBytes(ui.total) : '∞'}` + (ui.expire ? ` · до ${new Date(ui.expire * 1000).toLocaleDateString('ru-RU')}` : ' · без срока'))),
      !shut && sub && h('div', { class: 'sub lockline' }, icon('lock', 14), ' Серверы подписки нельзя удалять по одному, только подписку целиком.'),
      !shut && shown.map(srvRow), !shut && !shown.length && h('div', { class: 'sub' }, 'Нет серверов по фильтру'));
  });
  const allIds = groups.filter((g) => g.list.length).map((g) => g.sub?.id ?? 'manual');
  const allShut = allIds.length > 0 && allIds.every((id) => collapsed.has(id));

  return [h('h1', {}, 'Серверы'),
    h('div', { class: 'card stack' }, addBox,
      h('div', { class: 'flex' },
        h('button', { class: 'btn primary', onclick: add }, 'Добавить'),
        h('button', { class: 'btn', onclick: paste }, 'Вставить из буфера'),
        h('div', { class: 'grow' }),
        h('button', { class: 'btn', title: 'Если провайдер блокирует сервер', onclick: () => openUnblock() }, icon('unlock', 16), ' Разблокировать'),
        pingBtn('all', 'Проверить все'),
        S.subscriptions.length > 0 && h('button', { class: 'btn', disabled: subBusy.size > 0, onclick: () => refreshSubs(S.subscriptions) }, subBusy.size ? 'Обновляю подписки…' : 'Обновить подписки'))),
    pingSettings(),
    h('div', { class: 'flex', style: 'margin-bottom:14px' },
      h('input', { type: 'text', placeholder: 'Поиск серверов…', value: search, oninput: (e) => { search = e.target.value; clearTimeout(pageServers.t); pageServers.t = setTimeout(draw, 250); }, style: 'max-width:280px' }),
      protos.map((p) => Chip(p === 'all' ? 'Все' : p.toUpperCase(), protoFilter === p, () => { protoFilter = p; draw(); })),
      allIds.length > 1 && h('div', { class: 'grow' }),
      allIds.length > 1 && h('button', { class: 'btn small', title: 'Свернуть или развернуть все подписки сразу', onclick: () => { if (allShut) allIds.forEach((id) => collapsed.delete(id)); else allIds.forEach((id) => collapsed.add(id)); saveCollapsed(); draw(); } }, allShut ? 'Развернуть все подписки' : 'Свернуть все подписки')),
    groupEls, !S.servers.length && h('div', { class: 'sub' }, 'Пока пусто. Вставьте ссылку подписки или ссылки серверов выше.')];
}

/* ================= Приложения ================= */
const APP_MODES = [['default', 'По правилам'], ['vpn', 'VPN (TUN)'], ['proxy', 'Прокси', 'proxy'], ['direct', 'Напрямую', 'direct']];
const keepApp = ({ exe, mode, server, path }) => ({ exe, mode, server, path });
function pageApps() {
  const saved = new Map(S.apps.map((a) => [exeKey(a.exe), a]));
  const setApp = safe(async (exe, patch) => {
    const cur = S.apps.find((a) => exeKey(a.exe) === exeKey(exe)) ?? { exe, mode: 'default' };
    const merged = { ...cur, ...patch };
    const next = S.apps.filter((a) => exeKey(a.exe) !== exeKey(exe)).map(keepApp);
    if (merged.mode !== 'default') next.push({ exe, path: merged.path, mode: merged.mode, server: merged.mode === 'direct' ? undefined : merged.server || undefined });
    await call('setApps', next);
  });
  // автопоиск нашёл не тот файл (запускалка вместо самой игры): человек показывает нужный, и выбор остаётся за ним
  const fixPath = (r) => {
    const cur = saved.get(exeKey(r.exe));
    return cur && h('button', { class: 'link', title: `Правило действует на все процессы с именем ${r.exe}. Если программа найдена неверно, укажите её файл сами`, onclick: safe(async () => {
      const got = (await call('pickFiles', { title: `Какой файл запускает «${r.title ?? r.exe}»`, multi: false }))?.[0];
      if (!got) return;
      const keys = new Set([exeKey(r.exe), exeKey(got.exe)]);
      await call('setApps', [...S.apps.filter((a) => !keys.has(exeKey(a.exe))).map(keepApp), { ...keepApp(cur), exe: got.exe, path: got.path }]);
      toast(`Правило теперь для ${got.exe}`);
    }) }, 'Другой файл…');
  };
  const setMode = (exe, mode) => setApp(exe, { mode });
  const serverPick = (r) => {
    const cur = saved.get(exeKey(r.exe));
    if (!cur || !['vpn', 'proxy'].includes(cur.mode)) return null;
    return h('select', { class: 'appsrv', title: 'Через какой сервер пускать эту программу', onchange: (e) => setApp(r.exe, { server: e.target.value }) }, serverOptions(cur.server ?? '', 'app:' + String(cur.exe).toLowerCase()));
  };
  // свой сервер для всей папки (Valorant + Riot, Discord…): ставится всем её процессам
  const serverOptions = (cur, key) => [
    h('option', { value: '' }, 'Сервер: как у основного'),
    h('optgroup', { label: 'По протоколу (берётся самый быстрый)' }, (S.protocols ?? []).map((p) => h('option', { value: 'proto:' + p, selected: cur === 'proto:' + p }, p.toUpperCase()))),
    targetOptions(cur, key)];
  const folderServerPick = (f, sel) => {
    const mode = folderState(f, sel, (x) => x?.mode ?? 'default');
    if (!['vpn', 'proxy'].includes(mode)) return null;
    const cur = folderState(f, sel, (x) => x?.server ?? '');
    return h('select', { class: 'appsrv', title: 'Через какой сервер пускать всю папку', onchange: safe(async (e) => {
      const keys = new Set(f.exes.map(exeKey));
      const next = S.apps.map((a) => (keys.has(exeKey(a.exe)) ? { ...keepApp(a), server: e.target.value || undefined } : keepApp(a)));
      await call('setApps', next);
      toast(e.target.value ? `${f.name}: свой сервер` : `${f.name}: сервер как у основного`);
    }) }, serverOptions(typeof cur === 'string' ? cur : '', 'app:' + f.exes[0].toLowerCase()));
  };
  const setFolderMode = safe(async (f, mode) => {
    const keys = new Set(f.exes.map(exeKey));
    const next = S.apps.filter((a) => !keys.has(exeKey(a.exe))).map(keepApp);
    // свой сервер и путь процессов папки при смене режима не теряются
    if (mode !== 'default') for (const exe of f.exes) { const was = saved.get(exeKey(exe)); next.push({ exe, mode, path: was?.path, server: mode === 'direct' ? undefined : was?.server }); }
    await call('setApps', next);
    toast(mode === 'default' ? `${f.name}: по правилам` : `${f.name}: ${APP_MODES.find((m) => m[0] === mode)[1]} для ${f.exes.length} процессов`);
  });
  // программа отмечена во вкладке Zapret: пока режим не задан, она идёт мимо VPN и её обрабатывает Zapret
  const zap = S.zapret?.enabled && S.zapret.bypassVpn ? S.zapret : null;
  const zapSet = new Set([...(zap?.custom ?? []).filter((c) => c.enabled !== false).map((c) => c.exe),
    ...(zap?.presetInfo ?? []).filter((p) => zap.presets?.[p.id]).flatMap((p) => p.exes)].map(exeKey));
  const zapTag = (exes, sel) => {
    // игра с античитом: пока режим не выбран, она идёт напрямую, и Zapret её не трогает, даже если она отмечена в нём
    const free = !sel || sel !== true && (!sel.mode || sel.mode === 'default');
    if (free && exes.some((e) => antiCheatOf(e))) return h('span', { class: 'tag hi', title: 'Идёт мимо VPN и мимо Zapret, чтобы античит не выкинул из матча. Общая настройка: «Игры с античитом напрямую». Чтобы пустить через VPN, выберите режим справа' }, 'Античит: напрямую');
    const n = exes.filter((e) => zapSet.has(exeKey(e)) && !antiCheatOf(e)).length;
    if (!n) return null;
    const own = sel && sel !== true ? sel.mode && sel.mode !== 'default' : !!sel;
    return h('span', { class: 'tag zap' + (own ? '' : ' hi'), title: own
      ? 'Отмечена во вкладке Zapret, но здесь для неё задан свой режим — он важнее'
      : 'Отмечена во вкладке Zapret: идёт мимо VPN, обход блокировок делает Zapret. Чтобы пустить через VPN, выберите режим справа.' },
    exes.length > 1 && n < exes.length ? `Zapret ${n}/${exes.length}` : 'Zapret');
  };
  // добавленные файлы и вручную введённые программы по умолчанию идут через VPN; режим меняется в строке
  const addApps = async (rows) => {
    const next = S.apps.map(keepApp);
    const have = new Set(next.map((a) => exeKey(a.exe)));
    for (const r of rows) if (!have.has(exeKey(r.exe))) { have.add(exeKey(r.exe)); next.push({ exe: r.exe, mode: 'vpn', path: r.path || undefined }); }
    await call('setApps', next);
  };

  return [h('h1', {}, 'Приложения'),
    h('div', { class: 'banner warn' }, h('div', { class: 'title' }, 'Как это работает'),
      h('div', { class: 'sub' }, 'Для каждой программы или игры можно выбрать, как она ходит в сеть. VPN (TUN): весь трафик, включая UDP, идёт через VPN. Прокси: только через системный прокси, всё остальное идёт напрямую. Напрямую: мимо VPN полностью. По правилам: решает профиль маршрутизации. Игры автоматически не трогаются, режим выбираете вы. Для «VPN» и «Прокси» можно выбрать отдельный сервер или протокол: например, игру пустить через WireGuard, а браузер через VLESS. Обход блокировок Discord и YouTube без VPN настраивается на вкладке Zapret.'),
      S.settings.antiCheatDirect !== false && h('div', { class: 'sub', style: 'margin-top:6px' }, 'Исключение: игры с античитом (Valorant, Fortnite, FACEIT и другие) идут напрямую, пока для них не выбран другой режим. Это меняется в настройках: «Игры с античитом напрямую».')),
    appPicker({
      id: 'apps', title: 'Программы и игры',
      subtitle: 'Установленные программы и игры, запущенные процессы. Режим выбирается в строке; «Настроенные» показывает только те, для которых он задан.',
      selectedLabel: 'Настроенные', fileTitle: 'Выберите программу или игру', fileName: 'uniconnect-apps.json',
      selected: () => new Map(S.apps.map((a) => [exeKey(a.exe), a])),
      onAdd: addApps,
      onClear: () => call('setApps', []),
      exportData: () => S.apps.map(keepApp),
      control: (r, sel) => h('div', { class: 'flex appctl' }, zapTag([r.exe], sel), Seg(APP_MODES, sel?.mode ?? 'default', (m) => setMode(r.exe, m), 'app:' + exeKey(r.exe))),
      folderControl: (f, sel) => h('div', { class: 'flex appctl' }, zapTag(f.exes, folderState(f, sel, (x) => x?.mode ?? 'default') === 'default' ? null : true), Seg(APP_MODES, folderState(f, sel, (x) => x?.mode ?? 'default'), (m) => setFolderMode(f, m), 'folder:' + f.id)),
      // выбор сервера — во второй строке под названием: рядом с режимами он выталкивал название из строки
      extra: (r) => { const kids = [serverPick(r), fixPath(r)].filter(Boolean); return kids.length ? h('div', { class: 'flex appextra' }, kids) : null; },
      folderExtra: (f, sel) => folderServerPick(f, sel),
    }),
    !simpleUI() && processCard(setMode)];
}

/* ---- запущенные процессы: кто кого запустил, чей файл и куда идут соединения ---- */
let procs = null, procQ = '', procNet = false, procBusy = false;
const PROC_KIND = {
  system: ['Windows', 'Процесс самой Windows. Правило по его имени задело бы всю систему, поэтому режим для него не выбирается'],
  shared: ['общая оболочка', 'Под этим именем работают разные программы: правило подействует на все сразу. Лучше выбрать саму программу или её папку'],
  anticheat: ['античит', 'Процесс античита: UniConnect его не трогает'],
  own: ['UniConnect', 'Сам UniConnect'],
};
const loadProcs = safe(async () => {
  procBusy = true; draw();
  try { procs = await call('processes'); } finally { procBusy = false; draw(); }
  const paths = [...new Set(procs.map((p) => p.path).filter(Boolean))].filter((p) => !(p in procIcons)).slice(0, 200);
  if (paths.length) { Object.assign(procIcons, await call('appIcons', paths).catch(() => ({}))); if (page === 'apps') draw(); }
});
const procIcons = {};
function processCard(setMode) {
  const saved = new Map(S.apps.map((a) => [exeKey(a.exe), a]));
  const q = procQ.toLowerCase();
  const rows = (procs ?? []).filter((p) => (!procNet || p.conns) && (!q || [p.exe, p.about, p.company, p.path].some((x) => x?.toLowerCase().includes(q))));
  const ways = (c) => Object.entries(c).map(([way, n]) => `${way === 'direct' ? 'напрямую' : 'через ' + way}: ${n}`).join(', ');
  return h('div', { class: 'card stack' },
    h('div', { class: 'flex', style: 'justify-content:space-between' }, h('div', { class: 'grow' }, h('h2', { style: 'margin:0' }, 'Процессы'), h('div', { class: 'sub' }, 'Всё, что сейчас запущено: кто кого запустил, чей это файл и куда идут его соединения.')),
      h('button', { class: 'btn', disabled: procBusy, onclick: loadProcs }, procBusy ? 'Читаю…' : procs ? 'Обновить' : 'Показать')),
    procs && h('div', { class: 'flex' },
      h('input', { type: 'text', placeholder: 'Поиск: имя, издатель, папка…', value: procQ, style: 'max-width:280px', oninput: (e) => { procQ = e.target.value; clearTimeout(processCard.t); processCard.t = setTimeout(draw, 250); } }),
      Chip('Только с соединениями', procNet, () => { procNet = !procNet; draw(); }), h('span', { class: 'meta' }, `${rows.length} из ${procs.length}`)),
    procs && h('div', { class: 'procs' }, rows.slice(0, 400).map((p) => {
      const kind = PROC_KIND[p.kind], img = procIcons[p.path];
      return h('div', { class: 'row proc', style: `padding-left:${q || procNet ? 0 : Math.min(p.depth, 6) * 18}px`, title: p.path || '' },
        img ? h('img', { src: img, width: 20, height: 20, alt: '' }) : h('i', { class: 'proc-ico' }),
        h('div', { class: 'grow' }, h('div', { class: 'ellipsis' }, p.exe, ' ', h('span', { class: 'meta' }, `PID ${p.pid}`), ' ', kind && h('span', { class: 'tag', title: kind[1] }, kind[0])),
          h('div', { class: 'meta ellipsis' }, [p.about !== p.exe && p.about, p.company, p.parent && `запустил ${p.parent}`, p.conns && ways(p.conns)].filter(Boolean).join(' · '))),
        ['system', 'anticheat', 'own'].includes(p.kind) ? null : Seg(APP_MODES, saved.get(exeKey(p.exe))?.mode ?? 'default', (m) => setMode(p.exe, m), 'proc:' + p.pid));
    }), rows.length > 400 && h('div', { class: 'meta' }, `Показаны первые 400 из ${rows.length}: уточните поиск`)));
}

/* ================= Маршрутизация ================= */
const ORDERS = ['block-direct-proxy', 'block-proxy-direct', 'direct-block-proxy', 'direct-proxy-block', 'proxy-block-direct', 'proxy-direct-block'];
const ORDER_NAMES = { block: 'Блок', direct: 'Напрямую', proxy: 'Прокси' };
const DNS_TYPES = [['DoH', 'DoH (HTTPS)'], ['DoT', 'DoT (TLS)'], ['DoU', 'DoU (UDP)'], ['TCP', 'TCP']];
// популярные DNS: [id, название, тип, адрес]
const DNS_PRESETS = {
  remoteDns: [['cf-doh', 'Cloudflare 1.1.1.1 (DoH)', 'DoH', 'https://1.1.1.1/dns-query'], ['google-doh', 'Google 8.8.8.8 (DoH)', 'DoH', 'https://8.8.8.8/dns-query'],
    ['quad9-doh', 'Quad9 9.9.9.9 (DoH)', 'DoH', 'https://9.9.9.9/dns-query'], ['adguard-doh', 'AdGuard — без рекламы (DoH)', 'DoH', 'https://94.140.14.14/dns-query'],
    ['cf-dot', 'Cloudflare 1.1.1.1 (DoT)', 'DoT', '1.1.1.1'], ['google-dot', 'Google 8.8.8.8 (DoT)', 'DoT', '8.8.8.8']],
  localDns: [['yandex', 'Яндекс 77.88.8.8', 'DoU', '77.88.8.8'], ['cf', 'Cloudflare 1.1.1.1', 'DoU', '1.1.1.1'], ['google', 'Google 8.8.8.8', 'DoU', '8.8.8.8'],
    ['quad9', 'Quad9 9.9.9.9', 'DoU', '9.9.9.9'], ['adguard', 'AdGuard 94.140.14.14 — без рекламы', 'DoU', '94.140.14.14'], ['system', 'Как в Windows (от провайдера)', 'DoU', 'system']],
};
const dnsCustom = {};

/* ---- профили маршрутизации: готовые и свои ---- */
let profName = '';
function profilesCard() {
  const p = S.profile;
  const presets = S.profilePresets ?? [], mine = S.profiles ?? [];
  const apply = (fn, label) => safe(async () => {
    if (!await ask(`Заменить текущие правила маршрутизации профилем «${label}»?\nЧтобы не потерять свои правила, сначала сохраните текущий профиль.`)) return;
    const r = await fn(); bindingsDraft = null; toast(`Профиль «${r?.name ?? label}» включён`);
  });
  const nameInput = h('input', { type: 'text', placeholder: 'Название, например «Дом» или «Игры»', style: 'max-width:280px', value: profName || (mine.some((x) => x.name === p.name) ? p.name : ''), oninput: (e) => { profName = e.target.value; } });
  const save = safe(async () => {
    const r = await call('saveProfileAs', nameInput.value);
    profName = ''; toast(r.replaced ? 'Профиль обновлён' : 'Профиль сохранён');
  });
  const countries = presets.filter((x) => x.country);
  const curCountry = countries.find((x) => x.name === p.name);
  // плитки под страну: у России — «Только заблокированное» и «Россия + без рекламы», у Польши — «Польша + без рекламы» и т. д.
  const cc = curCountry?.country ?? (S.settings.country || 'ru');
  const general = presets.filter((x) => !x.country && (!x.for || x.for === cc));
  const selCountry = curCountry ?? countries.find((x) => x.country === cc); // «Польша + без рекламы» — всё равно Польша в списке
  return h('div', { class: 'card stack' }, h('h2', {}, 'Профили'),
    Row('Страна, где вы сейчас', curCountry ? curCountry.hint : 'Свой профиль для каждой страны: её сайты и IP идут напрямую, остальное через VPN. Россия — с российскими гео-базами, Польша — польские сайты и т. д.',
      h('select', { style: 'width:220px', onchange: (e) => { const x = countries.find((c) => c.id === e.target.value); if (x) Promise.resolve(apply(async () => { const r = await call('applyProfilePreset', x.id); await patchSettings({ country: x.country }); return r; }, x.name)()).finally(draw); else draw(); } },
        h('option', { value: '', selected: !selCountry }, selCountry ? '' : 'Выберите страну'),
        countries.map((x) => h('option', { value: x.id, selected: x === selCountry }, `${x.flag} ${x.countryName}`)))),
    h('div', { class: 'sub' }, `Сейчас: ${p.name}. Готовый профиль заменяет правила «напрямую / через VPN / блок»; привязки серверов к доменам сохраняются. Свои настройки можно сохранить под именем и переключаться между ними.`),
    h('div', { class: 'profgrid' }, general.map((x) => h('div', { class: 'prof' + (x.name === p.name ? ' on' : '') },
      h('div', { class: 'title' }, x.name), h('div', { class: 'meta grow' }, x.hint),
      h('button', { class: 'btn small' + (x.name === p.name ? '' : ' primary'), onclick: apply(() => call('applyProfilePreset', x.id), x.name) }, x.name === p.name ? 'Включён' : 'Применить')))),
    h('div', { class: 'title', style: 'margin-top:6px' }, 'Мои профили'),
    mine.length ? h('div', { class: 'stack' }, mine.map((x) => h('div', { class: 'row' },
      h('div', { class: 'grow' }, h('div', { class: 'title' }, x.name, x.name === p.name && h('span', { class: 'tag hi', style: 'margin-left:8px' }, 'текущий')),
        h('div', { class: 'meta' }, `сохранён ${new Date(x.savedAt).toLocaleString('ru-RU')}`)),
      h('button', { class: 'btn small primary', onclick: apply(() => call('loadProfile', x.id), x.name) }, 'Включить'),
      h('button', { class: 'btn small danger', onclick: safe(async () => { if (await ask(`Удалить профиль «${x.name}»?`)) { await call('deleteProfile', x.id); toast('Профиль удалён'); } }) }, 'Удалить'))))
      : h('div', { class: 'sub' }, 'Пока нет. Настройте правила ниже и сохраните их под своим именем.'),
    h('div', { class: 'flex' }, nameInput, h('button', { class: 'btn', onclick: save }, 'Сохранить текущий')));
}

/* ---- «Наборы»: сервисы по категориям, у каждого — куда слать ---- */
const SET_TARGETS = [['', 'Как в профиле'], ['direct', 'Напрямую'], ['proxy', 'Через VPN'], ['block', 'Блокировать']];
const SET_FLAGS = { ru: 'ru', pl: 'pl', ua: 'ua', by: 'by', kz: 'kz', de: 'de', us: 'us' };
const SET_GLYPH = { // свои простые значки там, где фирменного нет
  'ai-all': '<path d="M12 3l1.9 5.1L19 10l-5.1 1.9L12 17l-1.9-5.1L5 10l5.1-1.9z"/><path d="M18.5 15.5l.7 1.8 1.8.7-1.8.7-.7 1.8-.7-1.8-1.8-.7 1.8-.7z"/>',
  ads: '<path d="M12 3l7 3v6c0 4.4-3 7.7-7 9-4-1.3-7-4.6-7-9V6z"/><path d="M8.5 8.5l7 7"/>',
  'ru-blocked': '<circle cx="12" cy="12" r="8.5"/><path d="M6 6l12 12"/>',
};
const lum = (hex) => { const n = parseInt(hex, 16); return (0.299 * (n >> 16) + 0.587 * ((n >> 8) & 255) + 0.114 * (n & 255)) / 255; };
function setIcon(it) {
  const b = typeof BRANDS !== 'undefined' && BRANDS[it.id];
  if (b) {
    const el = h('div', { class: 'set-ico brand', title: b.title, style: `color:${lum(b.hex) < 0.22 ? 'var(--text)' : '#' + b.hex}` });
    el.innerHTML = `<svg viewBox="0 0 24 24" width="22" height="22" fill="currentColor" aria-hidden="true"><path d="${b.d}"/></svg>`;
    return el;
  }
  if (SET_FLAGS[it.id]) return h('div', { class: 'set-ico' }, h('img', { class: 'cflag', src: `flags/${SET_FLAGS[it.id]}.png`, alt: '' }));
  if (SET_GLYPH[it.id]) {
    const el = h('div', { class: 'set-ico glyph' });
    el.innerHTML = `<svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round" stroke-linecap="round">${SET_GLYPH[it.id]}</svg>`;
    return el;
  }
  return h('div', { class: 'set-ico letter' }, String(it.name).trim().charAt(0).toUpperCase()); // нет логотипа — буква
}
// куда идёт набор или программа: «Через VPN», «Напрямую» или имя сервера
// канал сервисов: маршруты «через VPN» идут не за основным сервером, а через свой (сервер или группа «Авто»)
const svcId = () => S.settings.svc?.server ?? '';
const svcName = () => {
  const id = svcId();
  if (id === 'main' || !id) return 'как основное';
  const x = S.servers.find((y) => y.id === id);
  return x ? plainName(x.name) : 'как основное';
};
// key — чей это маршрут («set:youtube»): если выбранного сервера сейчас нет, по нему известно, какой именно пропал
const setTargetName = (t, key) => (t === 'proxy' ? (svcId() && svcId() !== 'main' ? `Через «${svcName()}»` : 'Через VPN')
  : SET_TARGETS.find((x) => x[0] === t)?.[1] ?? (S.servers.some((x) => x.id === t) ? plainName(S.servers.find((x) => x.id === t).name) : `⚠ «${plainName(S.lostRoutes?.[key] ?? 'сервер')}» нет, пока общий VPN`));
const lostRouteName = (key) => {
  const [kind, id] = [key.slice(0, key.indexOf(':')), key.slice(key.indexOf(':') + 1)];
  if (kind === 'set') return (S.serviceSetCatalog ?? []).flatMap((g) => g.items).find((i) => i.id === id)?.name ?? id;
  if (kind === 'bind') return S.profile?.serverBindings?.[id]?.match?.[0] ?? 'свои домены';
  return (S.apps ?? []).find((a) => a.exe.toLowerCase() === id)?.exe ?? id;
};
// серверы и группы для выбора цели; пропавший сервер остаётся в списке, чтобы было видно, что выбрано
function targetOptions(cur, key) {
  const opt = (x) => h('option', { value: x.id, selected: x.id === cur }, plainName(x.name));
  const groups = S.servers.filter((x) => x.autoGroup), plain = S.servers.filter((x) => !x.autoGroup && (x.supported !== false || x.id === cur));
  const action = !cur || SET_TARGETS.some(([v]) => v === cur) || String(cur).startsWith('proto:');
  return [!action && !S.servers.some((x) => x.id === cur) && h('option', { value: cur, selected: true }, `⚠ ${plainName(S.lostRoutes?.[key] ?? 'сервер')} — сейчас нет в списке`),
    groups.length > 0 && h('optgroup', { label: 'Свои группы «Авто»' }, groups.map(opt)),
    plain.length > 0 && h('optgroup', { label: 'Через конкретный сервер' }, plain.map(opt))];
}
const routeOff = (key) => [key].flat().every((k) => (S.settings.routesOff ?? []).includes(k));
const toggleRoute = safe(async (keys, on) => {
  const off = new Set(S.settings.routesOff ?? []);
  for (const k of [keys].flat()) { if (on) off.delete(k); else off.add(k); }
  await patchSettings({ routesOff: [...off] });
});

// что покрывает набор: сайты (geosite и домены) и программы на ПК
const setCover = (it) => (it.apps?.length ? 'сайты + программа' : 'сайты');
function setCoverHint(it) {
  const geo = (it.geo ?? []).map((g) => g.slice(8));
  const sites = `Сайты: ${geo.length ? 'geosite ' + geo.join(', ') + ' и ' : ''}${Math.max(0, (it.count ?? 0) - geo.length)} доменов/адресов`;
  return it.apps?.length ? `${sites}\nПрограммы на ПК: ${it.apps.join(', ')}` : sites;
}

/* ---- свои домены, шаблоны CDN и программы набора ---- */
let setEdit = null; // { id, domains, apps } — черновик до «Сохранить»
const extrasOf = (id) => S.settings.setExtras?.[id] ?? {};
const extrasCount = (id) => (extrasOf(id).domains?.length ?? 0) + (extrasOf(id).apps?.length ?? 0);
const openSetEdit = (id) => { setEdit = setEdit?.id === id ? null : { id, domains: (extrasOf(id).domains ?? []).join('\n'), apps: (extrasOf(id).apps ?? []).join('\n') }; draw(); };
function setEditor(it, active) {
  const split = (t) => t.split(/\r?\n/).map((x) => x.trim()).filter(Boolean);
  const save = safe(async () => {
    await call('setSetExtras', it.id, { domains: split(setEdit.domains), apps: split(setEdit.apps) });
    setEdit = null; toast(`${it.name}: сохранено`); draw();
  });
  return h('div', { class: 'set-edit stack' },
    h('div', { class: 'title' }, `Добавить в набор «${it.name}»`),
    h('div', { class: 'sub' }, 'Домены и CDN, по одному на строку. example.com — сайт со всеми поддоменами; img*.example.com — узлы CDN по шаблону; example.{com,ru,kz} — один сервис в нескольких зонах; full:api.example.com — только этот адрес; 203.0.113.0/24 — подсеть. Целую зону (.com, .ru) и общую CDN (cloudfront.net) добавить нельзя: через них ходят чужие сайты.'),
    h('textarea', { rows: 5, placeholder: 'cdn.example.com', value: setEdit.domains, oninput: (e) => { setEdit.domains = e.target.value; } }),
    h('div', { class: 'sub' }, 'Программы набора: имя файла, по одному на строку.'),
    h('textarea', { rows: 2, placeholder: 'player.exe', value: setEdit.apps, oninput: (e) => { setEdit.apps = e.target.value; } }),
    !active && h('div', { class: 'sub' }, 'Набор сейчас выключен: добавленное заработает, когда вы его включите.'),
    h('div', { class: 'flex' }, h('button', { class: 'btn small primary', onclick: save }, 'Сохранить'), h('button', { class: 'btn small', onclick: () => { setEdit = null; draw(); } }, 'Отмена')));
}
const setEditBtn = (it) => h('button', { class: 'set-more', title: 'Свои домены, CDN и программы этого набора', onclick: () => openSetEdit(it.id) }, extrasCount(it.id) ? `своих: ${extrasCount(it.id)}` : '+ свои домены');

function serviceSetsView() {
  const chosen = S.settings.serviceSets ?? {};
  // выбрали, куда слать набор, — он сразу включён (одним изменением, чтобы не переподключаться дважды)
  const setOne = safe(async (id, target) => {
    const next = { ...chosen };
    if (target) next[id] = target; else delete next[id];
    await patchSettings({ serviceSets: next, routesOff: (S.settings.routesOff ?? []).filter((k) => k !== 'set:' + id) });
  });
  // тумблер = «набор работает», для любого направления. Включили набор без выбора: реклама блокируется,
  // сайты страны идут напрямую, остальное через VPN
  const flip = (id, on) => (on && !chosen[id] ? setOne(id, id === 'ads' ? 'block' : SET_FLAGS[id] ? 'direct' : 'proxy') : toggleRoute('set:' + id, on));
  const targetName = setTargetName;
  const tile = (it, g) => {
    const cur = chosen[it.id] ?? '';
    // «Все нейросети» включён — отдельные нейросети без своего выбора идут вместе с ним, и это видно на плитке
    const parent = !cur && g?.items.find((x) => x.id !== it.id && x.id.endsWith('-all') && chosen[x.id]);
    if (parent) {
      const pt = chosen[parent.id], pPaused = routeOff('set:' + parent.id);
      const on = !pPaused;
      return h('div', { title: `Работает вместе с «${parent.name}». Выберите свой вариант, чтобы ${it.name} шёл иначе.`, class: 'set-tile inherited' + (on ? ' on t-' + (['direct', 'proxy', 'block'].includes(pt) ? pt : 'server') : ' paused') },
        setIcon(it), h('div', { class: 'grow' }, h('div', { class: 'title ellipsis', title: it.name }, it.name),
          h('div', { class: 'meta ellipsis' }, `${targetName(pt, 'set:' + parent.id)}${pPaused ? ' · выключен' : ''} · от «${parent.name}»`)),
        h('span', { title: 'Свой маршрут: этот сервис пойдёт отдельно от общего набора' }, Switch(on, safe(async (v) => { if (!v) await setOne(it.id, 'direct'); else await toggleRoute('set:' + parent.id, true); }))),
        h('select', { class: 'set-pick', onchange: (e) => setOne(it.id, e.target.value) },
          h('option', { value: '', selected: true }, `Как «${parent.name}»`),
          SET_TARGETS.filter(([v]) => v).map(([v, l]) => h('option', { value: v }, l)), targetOptions('')));
    }
    // фильтру рекламы сервер VPN не нужен: он либо блокирует, либо пропускает
    const filter = g?.id === 'safety';
    const sel = h('select', { class: 'set-pick', onchange: (e) => setOne(it.id, e.target.value) },
      SET_TARGETS.filter(([v]) => !filter || v !== 'proxy').map(([v, l]) => h('option', { value: v, selected: cur === v }, l)), !filter && targetOptions(cur, 'set:' + it.id));
    const paused = !!cur && routeOff('set:' + it.id);
    const works = !!cur && !paused;
    return h('div', { title: setCoverHint(it), class: 'set-tile' + (cur ? ' on t-' + (['direct', 'proxy', 'block'].includes(cur) ? cur : 'server') : '') + (paused ? ' paused' : '') },
      setIcon(it), h('div', { class: 'grow' }, h('div', { class: 'title ellipsis', title: it.name }, it.name), h('div', { class: 'meta ellipsis' + (S.lostRoutes?.['set:' + it.id] ? ' lost' : '') }, (cur ? targetName(cur, 'set:' + it.id) + (paused ? ' · выключен' : '') : 'решает профиль') + ' · ' + setCover(it)), setEditBtn(it)),
      // выключенный набор помнит, куда его слали
      h('span', { title: works ? 'Набор работает. Выключите — сервис пойдёт как в профиле' : paused ? 'Набор выключен: сервис идёт как в профиле' : it.id === 'ads' ? 'Включить блокировку' : 'Включить набор' },
        Switch(works, (v) => flip(it.id, v))), sel);
  };
  const total = Object.keys(chosen).length;
  const n = Object.keys(chosen).filter((id) => !routeOff('set:' + id)).length;
  return [
    h('div', { class: 'banner info small' },'Каждый набор — это и сайты сервиса (geosite и домены, работает в любом браузере), и его программа на ПК, если она есть (весь её трафик, даже голос и игры). Выберите, куда отправлять трафик: напрямую, через VPN, через конкретный сервер (например, Claude через Польшу) или блокировать. Порядок такой: программы из «Приложений» → свои домены и адреса → сервисы, выбранные в Zapret → наборы → правила профиля и провайдеров → всё остальное. DNS каждого набора идёт тем же путём, что и сам набор.'),
    h('div', { class: 'flex', style: 'margin:10px 0' }, h('div', { class: 'grow meta' }, n ? `Включено наборов: ${n}` : 'Пока ничего не выбрано — всё решает профиль'),
      total > 0 && h('button', { class: 'btn small', onclick: safe(async () => { await patchSettings({ serviceSets: {} }); toast('Наборы сброшены'); }) }, 'Сбросить все')),
    ...(S.serviceSetCatalog ?? []).map((g) => h('div', { class: 'card' }, h('h2', {}, g.name),
      g.id === 'safety' && h('div', { class: 'sub', style: 'margin-bottom:8px' }, 'Блокируются рекламные и следящие домены: баннеры, счётчики, реклама в приложениях. Реклама внутри самих роликов (YouTube, Twitch) идёт с тех же адресов, что и видео, поэтому так не отделяется.'),
      h('div', { class: 'set-grid' }, g.items.flatMap((it) => [tile(it, g), setEdit?.id === it.id && setEditor(it, !!chosen[it.id])])))),
  ];
}

// подсказки при вводе правил: geosite:… / geoip:… (что реально есть в базах)
const GEO_EXTRA = ['google', 'youtube', 'telegram', 'discord', 'instagram', 'facebook', 'twitter', 'tiktok', 'netflix', 'spotify', 'twitch', 'reddit', 'github', 'microsoft', 'apple',
  'amazon', 'steam', 'epicgames', 'roblox', 'openai', 'anthropic', 'category-ads-all', 'category-ru', 'ru-blocked', 'ru-available-only-inside', 'yandex', 'vk', 'mailru', 'cloudflare', 'whatsapp', 'category-ai-!cn'];
const GEOIP_LIST = ['ru', 'private', 'telegram', 'cloudflare', 'google', 'facebook', 'netflix', 'twitter'];
let geoSites = null;
function geositeList() {
  if (geoSites) return geoSites;
  const fromCat = (S.serviceSetCatalog ?? []).flatMap((g) => g.items.flatMap((i) => (i.match ?? []).filter((m) => /^geosite:/i.test(m)).map((m) => m.slice(8).toLowerCase())));
  return (geoSites = [...new Set([...fromCat, ...GEO_EXTRA])].sort());
}
function withSuggest(input, onPick) {
  const box = h('div', { class: 'sug' });
  const wrap = h('div', { class: 'sugwrap grow' }, input, box);
  const token = () => { const v = input.value, c = input.selectionStart ?? v.length; const start = Math.max(v.lastIndexOf(',', c - 1), v.lastIndexOf('\n', c - 1)) + 1; return { start, end: c, text: v.slice(start, c).trim() }; };
  const show = () => {
    const t = token().text.toLowerCase();
    let opts = [];
    const m = t.match(/^(geosite|geoip):(.*)$/);
    if (m) opts = (m[1] === 'geosite' ? geositeList() : GEOIP_LIST).filter((x) => x.includes(m[2])).slice(0, 14).map((x) => `${m[1]}:${x}`);
    else if (t.length >= 1) opts = ['geosite:', 'geoip:', 'domain:', 'full:'].filter((x) => x.startsWith(t) && x !== t);
    box.replaceChildren(...opts.map((o) => h('button', { type: 'button', onmousedown: (e) => { e.preventDefault(); pick(o); } }, o)));
    box.classList.toggle('open', opts.length > 0);
  };
  const pick = (o) => {
    const { start, end } = token();
    const v = input.value, lead = v.slice(0, start), tail = v.slice(end);
    const done = !o.endsWith(':');
    input.value = `${lead}${lead && !/\s$/.test(lead) ? ' ' : ''}${o}${done && !tail.trim() ? ', ' : ''}${tail}`;
    onPick(input.value);
    input.focus();
    show();
  };
  input.addEventListener('input', show);
  input.addEventListener('focus', show);
  input.addEventListener('keydown', (e) => { if (e.key === 'Enter' && box.classList.contains('open')) { e.preventDefault(); box.firstChild?.dispatchEvent(new MouseEvent('mousedown')); } if (e.key === 'Escape') box.classList.remove('open'); });
  input.addEventListener('blur', () => setTimeout(() => box.classList.remove('open'), 120));
  return wrap;
}

// «Сайты моей страны — напрямую»: сайты и IP своей страны мимо VPN раньше остальных правил
let homeCountries = null;
function homeCountryRow(p) {
  if (!homeCountries) {
    homeCountries = [];
    call('homeCountries').then((r) => { homeCountries = r || []; draw(); }, () => {});
  }
  const cur = p.home?.cc || '';
  const c = homeCountries.find((x) => x.cc === cur);
  return Row('Сайты моей страны — напрямую', c
    ? `${c.flag} ${[...c.domains, ...c.ips].join(', ')} — мимо VPN раньше остальных правил: открываются быстро и даже когда сервер не отвечает`
    : 'Банки, госуслуги и любые сайты страны, где вы сейчас, — мимо VPN: открываются быстро и даже когда сервер не отвечает',
  h('select', { style: 'width:200px', onchange: safe(async (e) => {
    const r = await call('setHomeCountry', e.target.value);
    const n = homeCountries.find((x) => x.cc === e.target.value);
    toast(n ? `${n.flag} ${n.name}: сайты напрямую${r?.dns ? ', локальный DNS — Cloudflare' : ''}` : 'Выключено');
  }) }, h('option', { value: '', selected: !cur }, 'Не выбрано'), homeCountries.map((x) => h('option', { value: x.cc, selected: x.cc === cur }, `${x.flag} ${x.name}`))));
}

// Правила провайдеров: ссылка happ://routing/…, адрес с правилами или вставленный текст — слоем поверх профиля
let provDraft = { source: '', action: 'proxy', name: '' };
let provOpen = null; // чей список правил раскрыт: { id, rules }
const PROV_KIND = { url: 'по ссылке, обновляется сама', link: 'ссылка routing', text: 'вставлено вручную', sub: 'пришло с подпиской' };
function providerRulesView() {
  const list = S.providerRules ?? [];
  const add = safe(async () => {
    if (!provDraft.source.trim()) { toast('Вставьте ссылку или правила', true); return; }
    const r = await call('providerRulesAdd', provDraft);
    provDraft = { source: '', action: provDraft.action, name: '' };
    toast(`Добавлено: «${r.name}» — ${r.counts.direct + r.counts.proxy + r.counts.block} правил`);
  });
  const ta = h('textarea', { rows: 5, placeholder: 'Ссылка на правила (https://…), ссылка happ://routing/add/…, JSON Xray или sing-box, правила Clash (DOMAIN-SUFFIX,site.com,PROXY) или просто список доменов и подсетей — по одному на строку',
    value: provDraft.source, oninput: (e) => { provDraft.source = e.target.value; } });
  const paste = safe(async () => { const t = await clipText(); if (t) { provDraft.source = t; ta.value = t; } });
  const when = (ms) => (ms ? new Date(ms).toLocaleString().slice(0, 17) : '');
  const showRules = safe(async (id) => {
    if (provOpen?.id === id) { provOpen = null; draw(); return; }
    const rules = await call('providerRulesGet', id);
    provOpen = { id, rules };
    draw();
  });
  const openRules = () => h('div', { class: 'prov-view' },
    [['proxy', 'Через VPN'], ['direct', 'Напрямую'], ['block', 'Блокируется']].map(([g, title]) => {
      const list = provOpen.rules?.[g] ?? [];
      return list.length > 0 && h('div', { class: 'prov-group' }, h('div', { class: 'sub' }, `${title} · ${list.length}`),
        h('pre', { class: 'log' }, list.slice(0, 3000).join('\n') + (list.length > 3000 ? `\n… и ещё ${list.length - 3000}` : '')));
    }));
  const row = (x) => [h('div', { class: 'prov-row' + (x.enabled ? ' on' : '') },
    h('div', { class: 'grow' },
      h('div', { class: 'title' }, x.name, h('span', { class: 'tag', style: 'margin-left:8px' }, PROV_KIND[x.kind] ?? '')),
      h('div', { class: 'prov-counts' },
        x.counts.proxy > 0 && h('span', { class: 'pc proxy' }, `через VPN ${x.counts.proxy}`),
        x.counts.direct > 0 && h('span', { class: 'pc direct' }, `напрямую ${x.counts.direct}`),
        x.counts.block > 0 && h('span', { class: 'pc block' }, `блок ${x.counts.block}`),
        x.updatedAt && h('span', { class: 'sub' }, `· обновлено ${when(x.updatedAt)}`)),
      x.error && h('div', { class: 'sub', style: 'color:var(--bad)' }, x.error)),
    h('button', { class: 'btn small', title: 'Посмотреть, что внутри набора', onclick: () => showRules(x.id) }, icon('logs', 14), provOpen?.id === x.id ? ' Скрыть' : ' Смотреть'),
    x.url && h('button',{ class: 'btn small', title: 'Скачать заново', onclick: safe(async () => { const n = await call('providerRulesRefresh', x.id); toast(n ? 'Правила обновились' : 'Изменений нет'); }) }, icon('refresh', 14)),
    h('button', { class: 'btn small danger', title: 'Удалить', onclick: safe(async () => { if (await ask(`Удалить правила «${x.name}»?`)) await call('providerRulesRemove', x.id); }) }, icon('trash', 14)),
    Switch(!!x.enabled, safe((v) => call('providerRulesSet', x.id, { enabled: v })))), provOpen?.id === x.id && openRules()];
  return [
    h('div', { class: 'card stack' },
      h('div', { class: 'sec-head' }, h('span', { class: 'sec-ico' }, icon('layers', 20)),
        h('div', { class: 'grow' }, h('h2', {}, 'Правила провайдеров'),
          h('div', { class: 'sub' }, 'Многие провайдеры и панели публикуют свои правила: что пускать напрямую, что через VPN, что блокировать. Добавьте их сюда — они не заменят ваш профиль, а лягут поверх него. Каждый набор включается отдельно, правила по ссылке обновляются сами раз в 12 часов'))),
      ta,
      h('div', { class: 'flex', style: 'flex-wrap:wrap;gap:10px' },
        h('input', { type: 'text', style: 'width:200px', placeholder: 'Название (необязательно)', value: provDraft.name, oninput: (e) => { provDraft.name = e.target.value; } }),
        h('span', { class: 'sub' }, 'Записи без указания пускать:'),
        Seg([['proxy', 'Через VPN'], ['direct', 'Напрямую'], ['block', 'Блок']], provDraft.action, (v) => { provDraft.action = v; draw(); }),
        h('div', { class: 'flex', style: 'margin-left:auto;gap:8px' },
          h('button', { class: 'btn', onclick: paste }, icon('clip', 15), ' Вставить'),
          h('button', { class: 'btn primary', onclick: add }, icon('plus', 15), ' Добавить')))),
    h('div', { class: 'card stack' }, h('h2', {}, list.length ? `Наборы правил · ${list.length}` : 'Наборов пока нет'),
      list.length ? list.map(row) : h('div', { class: 'sub' }, 'Когда подписка пришлёт свои правила (заголовок routing или ссылка happ://routing), они появятся здесь выключенными — включите, если доверяете провайдеру.'),
      list.length > 0 && h('div', { class: 'sub' }, 'Правила применяются в порядке вашего профиля (его можно поменять в «Профили и списки → Порядок правил»). Ваши собственные списки работают вместе с этими, повторы убираются.')),
  ];
}

function pageRouting() {
  const p = S.profile;
  const importBox = h('textarea', { placeholder: 'incy://routing/add/… или incy://routing/onadd/…', rows: 2 });
  const lists = {};
  const bind = bindingsDraft ?? (bindingsDraft = p.serverBindings.map((b) => ({ match: b.match.join(', '), server: b.server })));
  const dns = (key, title, hint) => {
    const list = DNS_PRESETS[key];
    const cur = p[key];
    const preset = list.find(([, , t, a]) => t === cur.type && a === cur.address);
    const custom = !preset || dnsCustom[key];
    const pick = h('select', { style: 'width:100%', onchange: safe(async (e) => {
      const v = e.target.value;
      if (v === 'custom') { dnsCustom[key] = true; draw(); return; }
      const [, , type, address] = list.find((x) => x[0] === v);
      dnsCustom[key] = false;
      await call('updateProfile', { [key]: { type, address } });
      toast(`${title}: ${list.find((x) => x[0] === v)[1]}`);
    }) }, list.map(([id, name]) => h('option', { value: id, selected: !custom && preset?.[0] === id }, name)), h('option', { value: 'custom', selected: custom }, 'Свой DNS…'));
    const type = h('select', { onchange: safe((e) => call('updateProfile', { [key]: { type: e.target.value } })) }, DNS_TYPES.map(([v, l]) => h('option', { value: v, selected: cur.type === v }, l)));
    const addr = h('input', { type: 'text', value: cur.address, placeholder: 'https://… или IP', onchange: safe((e) => call('updateProfile', { [key]: { address: e.target.value.trim() } })) });
    return [Row(title, hint, h('div', { style: 'width:300px' }, pick)),
      custom && h('div', { class: 'row dns-custom' }, h('div', { style: 'width:150px' }, h('div', { class: 'sub' }, 'Свой DNS')), h('div', { style: 'width:150px' }, type), h('div', { class: 'grow' }, addr))];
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
    if (bind.some((b) => b.match.trim() && !b.server)) { toast('Выберите, куда пускать каждый список доменов', true); return; }
    await call('updateProfile', { serverBindings: bind.map((b) => ({ match: b.match.split(/[,\n]/).map((x) => x.trim()).filter(Boolean), server: b.server })) });
    bindingsDraft = null; toast('Привязки сохранены');
  });

  const views = h('div', { class: 'seg route-views', style: 'margin:0 0 14px' },
    [['expert', 'gear', 'Профили и списки'], ['sets', 'apps', 'Наборы'], ['providers', 'layers', 'Правила провайдеров']].map(([v, ic, l]) => h('button', { class: routeView === v ? 'on' : '', onclick: () => { routeView = v; draw(); } }, icon(ic, 16), ' ' + l)));
  if (routeView === 'sets') return [h('h1', {}, 'Маршрутизация'), views, ...serviceSetsView()];
  if (routeView === 'providers') return [h('h1', {}, 'Маршрутизация'), views, ...providerRulesView()];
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
    h('div', { class: 'card' }, h('h2', {}, 'DNS'),
      dns('remoteDns', 'Удалённый DNS', 'Для сайтов через VPN: запросы идут через сервер и шифруются'),
      dns('localDns', 'Локальный DNS', 'Для сайтов напрямую. Если сайты открываются долго — выберите другой'),
      Row('Адреса сайтов ищет VPN-сервер', 'Remote DNS: через VPN серверу передаётся имя сайта, и адрес он находит сам, у себя. Если сервер не ответит, сайт не откроется: напрямую имя не спрашивается. Прямых сайтов это не касается. WireGuard и WARP имён не передают, для них адрес ищет «Удалённый DNS» через туннель', Switch(!!S.settings.remoteDns, (v) => patchSettings({ remoteDns: v })))),
    h('div', { class: 'card stack' }, h('h2', {}, 'Списки'),
      h('div', { class: 'flex' }, ['direct', 'proxy', 'block'].map((g) => Chip(`${ORDER_NAMES[g]} (${p.rules[g].domains.length + p.rules[g].ips.length})`, routeTab === g, () => { routeTab = g; draw(); }))),
      ['direct', 'proxy', 'block'].map(listBox),
      h('div', { class: 'sub' }, 'Исключённые маршруты (всегда мимо туннеля)'), excl,
      h('div', { class: 'flex' }, h('button', { class: 'btn primary', onclick: saveLists }, 'Сохранить списки'))),
    h('div', { class: 'card stack' }, h('h2', {}, 'Свои домены и адреса'),
      h('div', { class: 'sub' }, 'Куда пускать конкретные сайты и подсети: через сервер или группу, через VPN, напрямую или блокировать. Например: geosite:openai, example.com, 203.0.113.0/24. Важнее наборов и профиля, уступает только программам из «Приложений».'),
      bind.map((b, i) => h('div', { class: 'flex' },
        withSuggest(h('input', { type: 'text', value: b.match, placeholder: 'geosite:openai, domain:site.com', oninput: (e) => { b.match = e.target.value; } }), (v) => { b.match = v; }),
        h('select', { style: 'width:240px', onchange: (e) => { b.server = e.target.value; } },
          h('option', { value: '' }, 'Куда пускать…'), SET_TARGETS.filter(([v]) => v).map(([v, l]) => h('option', { value: v, selected: v === b.server }, l)), targetOptions(b.server, 'bind:' + i)),
        h('button', { class: 'btn small danger', onclick: () => { bind.splice(i, 1); draw(); } }, '✕'))),
      h('div', { class: 'flex' }, h('button', { class: 'btn', onclick: () => { bind.push({ match: '', server: '' }); draw(); } }, 'Добавить правило'),
        h('button', { class: 'btn primary', onclick: saveBind }, 'Сохранить')))];
}

/* ================= Логи ================= */
let logFilter = 'all', logQuery = '', hideAccess = true;
// Откуда строка журнала: ядро или сам UniConnect (и чем он занят)
const LOG_SRC = [['all', 'Все'], ['conn', 'Подключение'], ['core', 'Ядро'], ['zapret', 'Zapret'], ['warp', 'WARP'], ['subs', 'Подписки и серверы'], ['app', 'UniConnect']];
function logSrc(l) {
  if (/^(\d{4}-\d\d-\d\d \d\d:\d\d:\d\d )?(DEBUG|INFO|WARN|ERROR|FATAL) /.test(l)) return 'core';
  if (/zapret|winws/i.test(l)) return 'zapret';
  if (/WARP|Cloudflare/.test(l)) return 'warp';
  if (/подписк|Подписк|сервер(ы|ов)? добав|Пинг|пинг/.test(l)) return 'subs';
  if (/Подключ|Переподключ|Применяю изменения|Изменения применены|Прямой выход|Ядро|Отключ|TUN|прокси|Попытка|восстановить|Диагностика|Гео-баз|набор правил/i.test(l)) return 'conn';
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
    h('button', { class: 'btn', title: 'Ссылки, пароли, ключи и адреса ваших серверов в файл не попадут', onclick: safe(async () => {
      const text = await call('logReport'), name = `uniconnect-log-${new Date().toISOString().slice(0, 10)}.txt`;
      const r = await call('saveTextFile', { title: 'Журнал UniConnect', name, text });
      if (r?.canceled) return;
      if (!r?.path) downloadText(name, text);
      toast('Журнал сохранён без секретов');
    }) }, 'Сохранить для разработчика'),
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
  const s = S.settings, a = s.auto ?? { mode: 'selected', ids: [], failover: false };
  const pool = S.servers.filter((x) => x.supported && !x.autoGroup);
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
    S.platform === 'win32' && S.shell !== 'electron' && Row('Запускать VPN при загрузке Windows, до входа в систему', 'Служба стартует вместе с Windows, раньше вашего входа в учётную запись: VPN и защита от утечек работают с самого начала, без окна. Когда вы войдёте и откроете UniConnect, он сам заберёт управление (подключение на пару секунд поднимается заново). Включает автоподключение; нужны права администратора',
      Switch(!!s.bootStart, safe(async (v) => {
        try { await call('setSettings', { bootStart: v }); toast(v ? 'VPN будет запускаться при загрузке Windows' : 'Запуск до входа в систему выключен'); } catch (e) { draw(); throw e; }
      }))),
    Row('Переключаться при сбое', 'Если сервер перестал отвечать, UniConnect сам подключится к следующему. Проверка идёт примерно раз в 25 секунд', Switch(a.failover, (v) => setAuto({ failover: v }))),
    Row('Умное переключение', s.smartSwitch !== false
      ? '«Авто-выбор» и ваши группы «Авто» помнят, как серверы работали раньше. Случайная задержка сервер не меняет; если он стал хуже надолго, новые соединения пойдут через другой, а открытые не оборвутся. Во время игры меняется только сервер, который перестал отвечать'
      : 'Сейчас сервер выбирает ядро по последнему замеру: при переходе все соединения обрываются',
      Switch(s.smartSwitch !== false, (v) => patchSettings({ smartSwitch: v }))),
    Row('Какой сервер выбирать', AUTO_HINT[a.mode], Seg(AUTO_MODES, a.mode, (v) => setAuto({ mode: v }))),
    h('div', { class: 'flex' },
      h('input', { type: 'text', placeholder: 'Поиск среди серверов…', style: 'max-width:240px', value: autoQ, oninput: (e) => { autoQ = e.target.value; clearTimeout(autoCard.t); autoCard.t = setTimeout(draw, 250); } }),
      h('span', { class: 'meta' }, `Отмечено: ${eff.length} из ${pool.length}${a.ids.length ? '' : ' (все обычные)'}`),
      h('div', { class: 'grow' }),
      h('button', { class: 'btn small', onclick: () => setAuto({ ids: [] }) }, 'Все'),
      h('button', { class: 'btn small', disabled: !S.selectedServerId, onclick: () => setAuto({ ids: [S.selectedServerId] }) }, 'Только текущий'),
      S.servers.length > 0 && pingBtn('all', 'Проверить отклик', 'btn small'),
      h('button', { class: 'btn small primary', disabled: !pool.length, onclick: autoNow }, 'Подключить сейчас')),
    h('div', { class: 'autolist' }, rows.map((x) => {
      const on = effSet.has(x.id), av = availOf(x), i = eff.indexOf(x.id);
      return h('div', { class: 'arow2' + (on ? ' on' : '') },
        Switch(on, (v) => toggle(x.id, v)),
        h('i', { class: 'dot ' + av.cls, title: av.text }),
        h('div', { class: 'grow ellipsis' }, nameNodes(x.name), x.warp && h('span', { class: 'tag hi', style: 'margin-left:6px' }, 'WARP'), x.id === S.selectedServerId && h('span', { class: 'tag', style: 'margin-left:6px' }, 'выбран')),
        qualityTag(x), ...pingCells(av, x.id),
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
  if (!await ask('Загрузить настройки из файла? Текущие настройки, профиль маршрутизации, правила программ и Zapret будут заменены. Серверы и подписки из файла только добавляются.')) return;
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
      h('button', { class: 'btn', onclick: safe(async () => { let t = ''; try { t = await clipText(); } catch { throw new Error('Нет доступа к буферу обмена'); } await importAll(t); }) }, 'Вставить из буфера'),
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
      Row('Прятать окно, когда запущена игра', 'Когда запускается игра (полноэкранное приложение или известная игра), окно UniConnect закрывается в трей и не нагружает видеокарту и память, а проверки серверов в фоне ставятся на паузу. VPN и маршруты работают как обычно',
        Switch(s.gameMode !== false, (v) => patchSettings({ gameMode: v }))),
      Row('Сворачивать в трей', 'Кнопка «свернуть» убирает окно с панели задач в трей', Switch(!!s.trayOnMinimize, (v) => patchSettings({ trayOnMinimize: v })))),
    updateCard(),
    h('div', { class: 'card' }, h('h2', {}, 'Уведомления'),
      Row('Всплывающие сообщения', { all: 'Показываются в углу и сами исчезают; наведите мышь, чтобы успеть прочитать', mini: 'Одна строка в углу; нажмите, чтобы раскрыть', errors: 'Видны только ошибки, остальное пишется в «Логи»', off: 'Ничего не всплывает, все сообщения пишутся в «Логи»' }[s.toasts ?? 'all'],
        Seg(TOAST_MODES, s.toasts ?? 'all', (v) => patchSettings({ toasts: v })))),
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

/* «Оформление» — в look.js */

// Защита от утечек: выбранные программы, наборы и сайты не идут напрямую
let guardDomainsDraft = null;
// какие наборы предлагаются кнопками: нейросети целиком и эти сервисы
const GUARD_SETS = ['roblox', 'tiktok', 'signal', 'google', 'github', 'apple'];
// защита важнее, чем «Напрямую» и Zapret: если программа отмечена и там и там, об этом сказано в карточке
function guardClash(g) {
  const cat = (S.serviceSetCatalog ?? []).flatMap((x) => x.items);
  const mine = new Set([...g.apps.map((a) => a.exe), ...cat.filter((i) => g.sets.includes(i.id)).flatMap((i) => i.apps ?? [])].map(exeKey));
  const z = S.zapret?.enabled && S.zapret.bypassVpn ? S.zapret : null;
  const zap = [...(z?.presetInfo ?? []).filter((p) => z.presets?.[p.id] && (g.sets.includes(p.id) || p.exes.some((e) => mine.has(exeKey(e))))),
    ...(z?.custom ?? []).filter((c) => c.enabled !== false && mine.has(exeKey(c.exe)))].map((x) => x.name);
  const direct = S.apps.filter((a) => a.mode === 'direct' && mine.has(exeKey(a.exe))).map((a) => a.exe);
  return [zap.length > 0 && `Zapret не действует, пока включена защита: ${[...new Set(zap)].join(', ')}`,
    direct.length > 0 && `Режим «Напрямую» не действует, пока включена защита: ${direct.join(', ')}`].filter(Boolean);
}
function guardCard() {
  const g = S.settings.guard ?? { on: false, apps: [], sets: [], domains: [] };
  const set = safe((patch) => call('setSettings', { guard: patch }));
  // включённый раньше набор остаётся виден, иначе его нечем было бы выключить
  const items = (S.serviceSetCatalog ?? []).flatMap((x) => x.items.filter((i) => x.id === 'ai' || GUARD_SETS.includes(i.id) || g.sets.includes(i.id)));
  const st = S.status.state, win = S.platform === 'win32';
  const notes = !g.on ? [] : [
    !g.apps.length && !g.sets.length && !g.domains.length && 'Защита включена, но ничего не выбрано: добавьте программу, набор или сайт.',
    win && !S.admin && g.apps.length > 0 && 'Нет прав администратора: брандмауэр Windows не изменить, программы не закрыты.',
    (g.sets.length > 0 || g.domains.length > 0) && ['off', 'error'].includes(st) && 'Ядро сейчас не запущено: наборы и сайты не закрыты. Подключите VPN.',
    ...guardClash(g)].filter(Boolean);
  const addApps = safe(async () => {
    const rows = await call('pickFiles', { title: 'Какие программы не пускать без VPN', multi: true });
    if (!rows?.length) return;
    const have = new Set(g.apps.map((a) => a.exe.toLowerCase()));
    await set({ apps: [...g.apps, ...rows.filter((r) => !have.has(r.exe.toLowerCase())).map((r) => ({ exe: r.exe, path: r.path, name: r.name || r.exe }))] });
  });
  const domText = guardDomainsDraft ?? g.domains.join('\n');
  return h('div', { class: 'card stack guard-card' + (g.on ? ' on' : '') },
    h('div', { class: 'sec-head' }, h('span', { class: 'sec-ico' }, icon('lock', 20)),
      h('div', { class: 'grow' }, h('h2', {}, 'Защита от утечек'), h('div', { class: 'sub' }, 'Выбранное никогда не идёт напрямую. VPN включён — идёт через него, выключен или отвалился — просто не работает и не светит ваш настоящий адрес')),
      Switch(!!g.on, (v) => set({ on: v }))),
    notes.map((n) => h('div', { class: 'banner warn small' }, n)),
    S.guardFw && h('div', { class: 'banner warn' }, h('div', { class: 'grow' }, st === 'on' ? 'TUN выключен, поэтому программы из списка могут работать только через системный прокси. Напрямую их не пускает брандмауэр Windows.' : 'Сейчас VPN не подключён, поэтому программы из списка заблокированы брандмауэром Windows.'),
      h('button', { class: 'btn small', onclick: safe(async () => { await call('guardRelease'); toast('Программы пущены без VPN до следующего отключения'); }) }, 'Пустить без VPN')),
    h('div', { class: 'label' }, 'Программы'),
    h('div', { class: 'guard-list' },
      g.apps.map((a) => h('span', { class: 'chip on', title: a.path || a.exe }, a.name || a.exe, h('button', { class: 'chip-x', title: 'Убрать', onclick: () => set({ apps: g.apps.filter((x) => x.exe !== a.exe) }) }, '×'))),
      h('button', { class: 'chip', onclick: addApps }, icon('plus', 14), ' Добавить программу…')),
    h('div', { class: 'sub' }, 'Пока VPN не подключён, программы закрывает брандмауэр Windows, даже если UniConnect закрыт. При подключении с TUN блокировка снимается сама.'),
    h('div', { class: 'label' }, 'Наборы (сайты и программы сервиса)'),
    h('div', { class: 'guard-list' }, items.map((it) => {
      const on = g.sets.includes(it.id);
      return h('button', { class: 'chip' + (on ? ' on' : ''), onclick: () => set({ sets: on ? g.sets.filter((x) => x !== it.id) : [...g.sets, it.id] }) }, it.name);
    })),
    h('div', { class: 'label' }, 'Сайты и домены'),
    h('textarea', { rows: 3, placeholder: 'По одному на строку: example.com, geosite:telegram…', value: domText,
      oninput: (e) => { guardDomainsDraft = e.target.value; },
      onchange: safe(async (e) => { // ошибка в строке: текст остаётся, чтобы его можно было поправить
        await call('setSettings', { guard: { domains: e.target.value.split(/[\s,;]+(?![^{}]*\})/).filter(Boolean) } });
        guardDomainsDraft = null;
      }) }),
    h('div', { class: 'sub' }, 'Наборы и сайты закрывает ядро UniConnect: и когда VPN выключен кнопкой, и когда сервер отвалился. После «Выключить всё» и при закрытом UniConnect они не закрыты, поэтому важную программу сервиса добавьте ещё и в «Программы».'));
}

function pageSettingsConn() {
  const { s, cs } = settingsCtx();
  return [BACK('Соединение'),
    autoCard(),
    guardCard(),
    h('div', { class: 'card' }, h('h2', {}, 'Подключение'),
      Row('Точная проверка пинга', 'Пинг — настоящим запросом через сервер, а не только «стук» в порт. Бывает, что порт отвечает, а провайдер режет само соединение: такой сервер покажется недоступным. Медленнее обычного',
        Switch(!!S.settings.ping?.exact, (v) => patchSettings({ ping: { exact: v } }))),
      Row('Автовыбор протокола', 'Если на сервере несколько протоколов (например, VLESS и Hysteria2 на одном адресе), они подключаются вместе. Включается и выключается без переподключения',
        Switch(!!s.autoProto, (v) => patchSettings({ autoProto: v }))),
      s.autoProto && Row('Как работают протоколы', (s.autoProtoMode ?? 'together') === 'together'
        ? 'Все вместе: соединения раскладываются по всем протоколам сервера, а если один отвалится — его нагрузка сразу уходит на остальные'
        : 'По очереди: работает самый быстрый, остальные ждут и подменяют его при сбое',
        Seg([['together', 'Все вместе'], ['one', 'По очереди']], s.autoProtoMode ?? 'together', (v) => patchSettings({ autoProtoMode: v }))),
      Row('Разблокировать сервер', 'Если провайдер блокирует сервер по первым пакетам: начало соединения режется как в Zapret. Может помочь, сервер менять не нужно',
        h('button', { class: 'btn small', onclick: () => openUnblock() }, 'Открыть')),
      Row('Постоянный туннель', 'Туннель поднимается вместе с программой и больше не пересоздаётся: кнопка VPN, смена сервера, «Авто-выбор» и канал сервисов переключаются за доли секунды, без переподключения — трафик сервисов ни на миг не уходит напрямую с вашего IP. Пока VPN выключен, остальной трафик идёт напрямую через адаптер UniConnect',
        Switch(!!s.warmCore, (v) => patchSettings({ warmCore: v }))),
      Row('Маршруты без основного', 'Кнопка на главной выключает только основное подключение: сервисы и программы со своим VPN (наборы и «Приложения») продолжают работать, остальное идёт напрямую. Второе нажатие выключает всё',
        Switch(s.routesKeep !== false, (v) => patchSettings({ routesKeep: v }))),
      S.killSwitch?.supported !== false && Row('Закрывать прямой выход заранее', s.sealed !== false
        ? 'Пока VPN включён, выйти в интернет прямо через сетевую карту программы не могут. Если ядро внезапно упадёт, ничего не уйдёт напрямую, пока оно поднимается. Домашняя и исключённые сети работают как обычно. Выключайте, только если сетевая карта нужна другой программе, например второму VPN'
        : 'Если ядро внезапно упадёт, отдельные соединения успеют за доли секунды уйти мимо VPN', Switch(s.sealed !== false, (v) => patchSettings({ sealed: v }))),
      S.killSwitch?.supported !== false && Row('Аварийное отключение', s.killSwitch
        ? 'Если VPN отключится сам (упало ядро, не удалось переподключиться), интернет блокируется через брандмауэр Windows, пока VPN не подключится снова. Кнопка «Отключить» и выход из программы блокировку снимают'
        : 'Блокировать трафик, если VPN отключился не по вашей команде: ничего не уйдёт мимо VPN', Switch(!!s.killSwitch, (v) => patchSettings({ killSwitch: v }))),
      S.killSwitch?.supported !== false && Row('Снять блокировку', 'Если после сбоя или аварийного закрытия программы интернет так и не вернулся, эта кнопка удалит правила брандмауэра UniConnect',
        h('button', { class: 'btn small', onclick: safe(async () => { await call('killSwitchRelease'); toast('Блокировка снята, интернет возвращён'); }) }, 'Снять')),
      Row('Отклонять QUIC для точной маршрутизации', 'В режиме правил UDP 443 (QUIC) не показывает домен, поэтому YouTube и сайты из списков уходили то через VPN, то напрямую. Браузер сразу переходит на обычный HTTPS, и правила работают чётко. Игры и голос не затрагивает', Switch(s.blockQuic !== false, (v) => patchSettings({ blockQuic: v }))),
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
      Row('Лаунчеры игр напрямую', 'Epic Games, Steam, Battle.net, EA, Ubisoft, GOG, Riot и их сайты загрузки идут мимо VPN: игры качаются на полной скорости провайдера и с ближайшего к вам сервера. Отдельный лаунчер можно пустить через VPN на вкладке «Приложения»', Switch(s.launcherDirect !== false, (v) => patchSettings({ launcherDirect: v }))),
      Row('Игры с античитом напрямую', 'Valorant и другие игры Riot, Fortnite, Apex, Rust, Rainbow Six, Tarkov, PUBG, DayZ, FACEIT и CS2 идут мимо VPN и мимо Zapret: античит может выкинуть из матча, если его соединения меняют или задерживают. Если провайдер блокирует саму игру, выключите. Отдельную игру можно пустить через VPN на вкладке «Приложения»', Switch(s.antiCheatDirect !== false, (v) => patchSettings({ antiCheatDirect: v }))),
      Row('Удалённый доступ напрямую', 'SSH (22), RDP (3389), VNC (5900), AnyDesk, TeamViewer, RustDesk, Parsec, Sunshine идут мимо VPN: без лагов и задержек. Отдельную программу можно пустить через VPN на вкладке «Приложения»', Switch(s.remoteDirect !== false, (v) => patchSettings({ remoteDirect: v }))),
      Row('Не трогать Tailscale, Radmin и рассылки', 'Трафик Tailscale, Radmin VPN, Hamachi и мультикаст всегда идёт мимо VPN, чтобы они не ломались', Switch(s.bypassMesh, (v) => patchSettings({ bypassMesh: v }))),
      Row('Фоновая проверка серверов', 'Раз в пару минут проверяет, какие серверы живы (TCP), чтобы это было видно на главной', Switch(s.autoHealth, (v) => patchSettings({ autoHealth: v })))),
    pingSettings(),
    coreCard(),
    h('div', { class: 'card' }, h('h2', {}, 'Базы правил'),
      Row('Гео-базы и наборы правил', `${cs ? (cs.geo ? 'установлены' : 'не найдены') : '…'}${S.geoUpdatedAt ? ` · обновлены ${new Date(S.geoUpdatedAt).toLocaleDateString()}` : ''}`,
        h('button', { class: 'btn small', disabled: !!progress, onclick: safe(async () => { core = await call('updateGeo'); toast('Гео-базы обновлены'); }) }, 'Обновить сейчас')),
      Row('Обновлять гео-базы', 'Списки доменов и IP (заблокированное, реклама, страны) меняются. Новые базы применяются при следующем подключении',
        Seg([[0, 'Не обновлять'], [1, 'Каждый день'], [7, 'Раз в неделю'], [30, 'Раз в месяц']], Number(S.settings.geoUpdateDays ?? 7), (v) => patchSettings({ geoUpdateDays: v }))),
      progress && h('div', {}, h('div', { class: 'sub' }, progress.text), h('div', { class: 'bar' }, h('i', { style: `width:${Math.round((progress.p || 0) * 100)}%` }))),
      h('div', { class: 'flex', style: 'margin-top:10px' },
        h('button', { class: 'btn', onclick: safe(() => call('openDataFolder')) }, 'Открыть папку данных'))),
    webPanelCard(),
  ];
}

/* ---- Главный экран: раскладка и блоки (только здесь, на главной ничего не сдвинуть случайно) ---- */
function homeLayoutCard() {
  const L = homeLayout();
  const move = (i, d) => { const o = [...L.order]; [o[i], o[i + d]] = [o[i + d], o[i]]; setHomeLayout({ order: o }); };
  return h('div', { class: 'card' }, h('h2', {}, 'Главный экран'),
    Row('Раскладка', L.mode === 'compact' ? 'Компактная: подписка на весь экран, включение полоской снизу' : L.mode === 'one' ? 'Одна колонка: большая кнопка по центру, всё ниже' : 'Две колонки: кнопка и маршруты слева, подписка и панели справа',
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
// страны мастера — из профилей стран: у каждой свой профиль с её сайтами
const wizCountries = () => [...(S.profilePresets ?? []).filter((x) => x.country).map((x) => [x.country, x.flag, x.countryName, x.id]), ['other', '🌍', 'Другая страна', 'standard']];
const WIZ_SETS = [['ads', 'block', 'Блокировать рекламу и трекеры'], ['youtube', 'proxy', 'YouTube через VPN'], ['discord', 'proxy', 'Discord через VPN'], ['telegram', 'proxy', 'Telegram через VPN'],
  ['ai-all', 'proxy', 'Все нейросети (ChatGPT, Claude, Gemini…) через VPN'], ['instagram', 'proxy', 'Instagram через VPN'], ['ru-blocked', 'proxy', 'Заблокированное в России — через VPN']];
let wiz = null; // { step, country, sets: Set }
/* мастер первого запуска, «Что нового» и быстрый поиск — в onboard.js */

/* ---- Несколько туннелей: отдельный адаптер на каждый сервер ---- */
// User-Agent для подписок: панели (Remnawave, Marzban, 3x-ui) по нему выбирают формат ответа. UniConnect понимает любой.
const UA_PRESETS = [
  ['auto', 'Авто — сам подберёт формат с наибольшим числом серверов'],
  ['v2rayN/7.0', 'v2rayN — ссылки (самый совместимый)'],
  ['Happ/3.0', 'Happ — JSON Xray (балансировщики, XHTTP)'],
  ['clash.meta', 'Clash Meta / mihomo — YAML (AmneziaWG и др.)'],
  ['sing-box/1.12', 'sing-box — JSON'],
  ['Hiddify/2.5', 'Hiddify'],
  ['v2rayNG/1.10', 'v2rayNG'],
  ['Streisand', 'Streisand'],
];
function uaRow(s) {
  const cur = s.userAgent || (S.shell === 'go' ? 'auto' : 'v2rayN/7.0');
  const known = UA_PRESETS.some(([v]) => v === cur);
  return Row('User-Agent для подписок', cur === 'auto' ? 'Авто: подписка запрашивается сразу как v2rayN, Happ и Clash, списки объединяются без повторов (AmneziaWG и редкие протоколы не теряются)' : 'Панель подписки отдаёт формат под «приложение» из этого поля. UniConnect понимает все форматы, а формат Clash дополнительно запрашивает сам. Если панель отдаёт не все серверы — выберите «Авто»',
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
  const open = safe(async (kind) => { const link = await call('telegramLink', kind); await openLink(link); toast('Открываю Telegram: подтвердите добавление прокси'); });
  const list = S.telegramProxies ?? [];
  return h('div', { class: 'card' }, h('h2', {}, 'Telegram'),
    h('div', { class: 'sub', style: 'margin-bottom:8px' }, 'Telegram умеет свои прокси: SOCKS5, HTTP и MTProto. Кнопка добавит в Telegram прокси UniConnect, и он пойдёт через ваш VPN-сервер даже без TUN. Пока UniConnect подключён.'),
    h('div', { class: 'flex' },
      h('button', { class: 'btn primary', onclick: () => open('socks') }, 'Добавить в Telegram (SOCKS5)'),
      h('button', { class: 'btn', onclick: () => open('http') }, 'HTTP-прокси')),
    list.length > 0 && h('div', { class: 'label', style: 'margin-top:12px' }, 'MTPROTO И ДРУГИЕ ПРОКСИ ИЗ ПОДПИСОК'),
    list.map((x) => h('div', { class: 'row' },
      h('div', { class: 'grow' }, h('div', { class: 'title' }, `${x.type.toUpperCase()} ${x.server}:${x.port}`), h('div', { class: 'meta' }, x.subId ? 'из подписки' : 'добавлен вручную')),
      h('button', { class: 'btn small', onclick: safe(async () => { await openLink(await call('telegramProxyLink', x.id)); }) }, 'Открыть в Telegram'),
      !x.subId && h('button', { class: 'ibtn', title: 'Удалить', onclick: safe(() => call('removeTelegramProxy', x.id)) }, icon('trash', 16)))));
}

/* ---- О программе ---- */
function aboutCard() {
  const cs = core;
  const plat = { win32: 'Windows', darwin: 'macOS', linux: 'Linux' }[S.platform] ?? S.platform ?? '—';
  return h('div', { class: 'card' }, h('h2', {}, 'О программе'),
    Row('UniConnect', `Версия ${S.version ?? '—'} · ${plat}`, null),
    Row('Ядро', !cs ? 'проверяю…' : !cs.uni ? 'не установлено' : cs.uniVersion ? `UniConnect Core ${String(cs.uniVersion).split('\n')[0]}` : 'UniConnect Core (версию узнать не удалось)', null),
    Row('Канал в Telegram', 'Новости проекта, обновления и помощь — @uniconnect_app', h('button', { class: 'btn small primary', onclick: () => openLink(TG_CHANNEL) }, icon('send', 14), ' Открыть канал')),
    Row('Исходный код', 'Открытый проект на GitHub', h('button', { class: 'btn small', onclick: () => openLink('https://github.com/parewes/UniConnect') }, 'GitHub')),
    Row('Лицензии', 'Программа — MIT, ядро — GPL-3.0. Тексты и список чужих библиотек лежат в папке licenses', h('button', { class: 'btn small', onclick: safe(() => call('openLicenses')) }, 'Открыть')),
    Row('Связаться и подписаться на разработчика', 'Новости, вопросы и обратная связь', h('button', { class: 'btn small', onclick: () => openLink('https://github.com/parewes/UniConnect/issues') }, 'Написать')),
    h('div', { class: 'sub', style: 'margin-top:8px' }, 'Программа для личного некоммерческого использования. UniConnect не продаёт серверы и не собирает ваши данные: всё хранится только на этом компьютере.'));
}

let updBusy = false;
let updNotes = true; // свёрнутое «Что нового» не должно раскрываться от каждой перерисовки
// описание выпуска с GitHub (markdown) → простой текст: без звёздочек, решёток и обратных кавычек
const mdPlain = (t) => String(t ?? '').split('\n').filter((l) => !/^\s*\|?\s*:?-{3,}/.test(l))
  .map((l) => l.replace(/^#{1,6}\s*/, '').replace(/\*\*|__|`/g, '').replace(/^\s*[-*]\s+/, '• ').replace(/\[([^\]]+)\]\([^)]+\)/g, '$1').replace(/^\s*\|(.*)\|\s*$/, (m, x) => x.split('|').map((c) => c.trim()).join('  ·  ')))
  .join('\n').replace(/\n{3,}/g, '\n\n').trim();
function updateCard() {
  const u = S.update ?? {};
  const uc = { auto: true, autoInstall: false, ...(S.settings.updates ?? {}) };
  const setU = (patch) => patchSettings({ updates: { ...uc, ...patch } });
  const run = (fn) => safe(async () => { updBusy = true; draw(); try { await fn(); } finally { updBusy = false; draw(); } });
  const pct = Math.round((u.progress ?? 0) * 100);
  const when = u.checkedAt ? `проверено в ${new Date(u.checkedAt).toLocaleTimeString().slice(0, 5)}` : '';
  const install = run(async () => {
    if (S.status.state === 'on' && !(await ask('Обновление закроет программу и VPN на минуту, потом UniConnect откроется уже новой версией. Продолжить?', { ok: 'Обновить' }))) return;
    const r = await call('installUpdate'); toast(r?.started ? 'Устанавливаю… UniConnect перезапустится сам' : 'Открыл страницу выпуска');
  });
  return h('div', { class: 'card stack upd-card' + (u.available ? ' has' : '') },
    h('div', { class: 'sec-head' }, h('span', { class: 'sec-ico' }, icon(u.available ? 'download' : 'refresh', 20)),
      h('div', { class: 'grow' }, h('h2', {}, 'Обновления'),
        h('div', { class: 'sub' }, u.available ? `Вышла версия ${u.latest} · у вас ${u.current}` : u.error ? `Не удалось проверить: ${u.error}` : u.none ? `UniConnect ${u.current} · на GitHub пока нет выпусков` : u.latest ? `UniConnect ${u.current} — последняя версия${when ? ` · ${when}` : ''}` : `UniConnect ${u.current ?? ''}`)),
      h('button', { class: 'btn small', disabled: updBusy || u.busy, onclick: run(async () => { const r = await call('checkUpdate'); toast(r.available ? `Доступна версия ${r.latest}` : r.error ? `GitHub: ${r.error}` : r.none ? 'На GitHub пока нет выпусков' : 'Стоит последняя версия', !!r.error); }) }, icon('refresh', 14), ' Проверить')),
    u.available && h('div', { class: 'upd-box' },
      h('div', { class: 'upd-ver' }, h('b', {}, `UniConnect ${u.latest}`), u.title && u.title !== u.latest && u.title !== `v${u.latest}` && h('span', { class: 'sub' }, ` · ${u.title}`)),
      u.busy ? h('div', { class: 'upd-prog' }, h('i', { style: `width:${pct}%` }), h('span', {}, `Скачиваю… ${pct}%`))
        : h('div', { class: 'flex', style: 'flex-wrap:wrap' },
          S.platform === 'win32' && !u.assetName ? h('span', { class: 'sub' }, 'В этом выпуске нет установщика для Windows')
            : h('button', { class: 'btn primary', disabled: updBusy, onclick: install }, icon('download', 16), u.ready ? ' Установить' : ' Скачать и установить'),
          !u.ready && u.assetName && h('button', { class: 'btn', disabled: updBusy, onclick: run(async () => { await call('downloadUpdate'); toast('Скачано. Нажмите «Установить», когда удобно'); }) }, 'Только скачать'),
          u.url && h('button', { class: 'btn small', onclick: () => openLink(u.url) }, 'Открыть на GitHub'),
          u.size > 0 && h('span', { class: 'sub' }, `${(u.size / 2 ** 20).toFixed(1)} МБ`)),
      u.notes && h('details', { open: updNotes, ontoggle: (e) => { updNotes = e.target.open; } }, h('summary', { class: 'sub' }, 'Что нового'), h('pre', { class: 'log upd-notes' }, mdPlain(u.notes)))),
    Row('Проверять GitHub автоматически', 'При запуске и каждые 6 часов. Когда выйдет новая версия, придёт уведомление', Switch(uc.auto !== false, (v) => setU({ auto: v }))),
    Row('Устанавливать обновления автоматически', uc.autoInstall ? 'Новая версия скачается и установится автоматически, когда VPN выключен (или сразу после отключения). Серверы и настройки сохраняются' : 'Новая версия скачается и установится автоматически, без кнопки', Switch(!!uc.autoInstall, (v) => setU({ autoInstall: v, auto: v ? true : uc.auto }))),
    h('div', { class: 'flex' }, h('button', { class: 'btn small', onclick: () => openLink('https://github.com/parewes/UniConnect/releases') }, 'Все версии на GitHub')));
}
const s0 = () => S.settings;

let resetDownloads = false;
let resetting = false;
function resetCard() {
  return h('div', { class: 'card stack danger-zone' }, h('h2', {}, 'Сброс приложения'),
    h('div', { class: 'sub' }, 'Возвращает UniConnect к состоянию сразу после установки: VPN отключится, удалятся все серверы, подписки, WARP, профили маршрутизации, правила программ, настройки Zapret и оформления. Системный прокси, аварийная блокировка и автозапуск будут сняты. Перед сбросом можно сохранить резервную копию (карточка выше).'),
    Row('Удалить и прежнюю сборку Zapret', resetDownloads ? 'Скачанная раньше сборка winws удалится. Собственный модуль работает без неё' : 'Скачанная раньше сборка winws останется на диске', Switch(resetDownloads, (v) => { resetDownloads = v; draw(); })),
    h('div', { class: 'flex' },
      h('button', { class: 'btn danger', disabled: resetting, onclick: safe(async () => {
        if (!await ask('Сбросить UniConnect полностью?\nВсе серверы, подписки, WARP и настройки будут удалены. Отменить это нельзя.')) return;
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
    Row('Включить WARP', w.configured ? 'Переключатель на главной делает то же самое. Изменение применяется сразу, VPN при этом продолжает работать' : 'WARP ещё не создан. При включении UniConnect сам зарегистрирует его в Cloudflare, это займёт несколько секунд',
      Switch(!!w.on, () => toggleWarp())),
    Row('Режим', !w.on ? 'Выключен: трафик идёт только через ваш сервер, без Cloudflare WARP'
      : w.mode === 'solo' ? 'Только WARP: трафик идёт прямо в Cloudflare, без вашего сервера'
      : 'Поверх сервера: вы → ваш сервер → Cloudflare WARP → интернет. Сайты видят адрес Cloudflare, а ваш сервер скрыт от них',
      Seg([['off', 'Выкл'], ['chain', 'Поверх сервера'], ['solo', 'Только WARP']], w.on ? w.mode : 'off', (v) => setWarpMode(v))),
    w.on && w.mode === 'chain' && !server && h('div', { class: 'banner warn small' }, 'Выберите обычный сервер на главной: WARP пойдёт поверх него. Пока сервера нет, WARP не подключится.'));
}

let warpEndpoint = '162.159.192.1:2408';
let warpBusy = false;
let bridgeDraft = { exit: '', via: '' };
// Своя группа «Авто»: выбранные серверы, подключение само держит самый быстрый и переходит на другой при сбое
let agDraft = null;
const AG_TOL = [[50, 'Всегда самый быстрый', 'Переходит, когда другой сервер стабильно быстрее хоть на 60 мс'],
  [150, 'Сбалансированно', 'Переходит, если другой стабильно быстрее на 150 мс или текущий перестал отвечать'],
  [500, 'Держаться за текущий', 'Переходит на другой почти только при сбое: меньше переподключений в играх и звонках']];
function autoGroupCard() {
  const groups = S.servers.filter((x) => x.autoGroup);
  const byId = new Map(S.servers.map((x) => [x.id, x]));
  const pool = S.servers.filter((x) => !x.autoGroup && x.supported);
  const edit = (g) => { agDraft = g ? { id: g.id, name: g.name, members: [...g.autoGroup.members], tolerance: g.autoGroup.tolerance ?? 150, mode: g.autoGroup.mode ?? 'fast', q: '' } : { id: '', name: '', members: [], tolerance: 150, mode: 'balance', q: '' }; draw(); };
  const save = safe(async () => {
    const id = await call('saveAutoGroup', { id: agDraft.id, name: agDraft.name, members: agDraft.members, tolerance: agDraft.tolerance, mode: agDraft.mode });
    const fresh = !agDraft.id;
    agDraft = null;
    if (fresh && await ask('Группа создана. Выбрать её для подключения?', { ok: 'Выбрать', cancel: 'Позже' })) await call('selectServer', id);
    toast('Группа сохранена'); draw();
  });
  const row = (g) => h('div', { class: 'brow' },
    h('div', { class: 'grow' },
      h('div', { class: 'title' }, icon('wand', 16), ' ', nameNodes(g.name), g.id === S.selectedServerId && h('span', { class: 'tag hi', style: 'margin-left:8px' }, 'выбрана')),
      h('div', { class: 'meta' }, (g.autoGroup.mode === 'balance' ? 'вместе · ' : 'самый быстрый · ') + g.autoGroup.members.map((id) => plainName(byId.get(id)?.name ?? 'нет в списке')).join(' · '))),
    h('button', { class: 'btn small primary', onclick: safe(async () => { await call('selectServer', g.id); toast('Группа выбрана. Нажмите кнопку подключения на главной'); }) }, 'Выбрать'),
    h('button', { class: 'btn small', onclick: () => edit(g) }, 'Изменить'),
    h('button', { class: 'btn small danger', title: 'Удалить', onclick: safe(async () => { if (await ask(`Удалить группу «${plainName(g.name)}»? Серверы останутся.`)) await call('removeServer', g.id); }) }, '✕'));
  let builder = null;
  if (agDraft) {
    const d = agDraft;
    const q = d.q.trim().toLowerCase();
    const shown = pool.filter((x) => !q || x.name.toLowerCase().includes(q) || x.protocol.includes(q));
    const list = h('div', { class: 'ag-list' }, shown.map((x) => {
      const on = d.members.includes(x.id);
      const ms = S.pings?.[x.id];
      return h('label', { class: 'ag-item' + (on ? ' on' : '') },
        h('input', { type: 'checkbox', checked: on, onchange: (e) => { d.members = e.target.checked ? [...d.members, x.id] : d.members.filter((y) => y !== x.id); draw(); } }),
        h('span', { class: 'grow ellipsis' }, nameNodes(x.name)),
        h('span', { class: 'p-proto' }, x.group ? 'АВТО' : x.protocol.toUpperCase()),
        h('span', { class: 'ag-ms ' + (ms == null ? '' : ms > 0 ? 'ok' : 'bad') }, ms == null ? '' : ms > 0 ? `${ms} мс` : '✕'));
    }));
    builder = h('div', { class: 'ag-builder' },
      h('div', { class: 'flex', style: 'flex-wrap:wrap' },
        h('input', { type: 'text', style: 'width:240px', placeholder: 'Название, например «Европа авто»', value: d.name, oninput: (e) => { d.name = e.target.value; } }),
        h('input', { type: 'text', style: 'width:200px', placeholder: 'Поиск сервера…', value: d.q, oninput: (e) => { d.q = e.target.value; draw(); } }),
        h('span', { class: 'sub' }, `выбрано: ${d.members.length}`)),
      list,
      h('div', { class: 'label' }, 'Как работать'),
      OptGrid([['balance', 'Все вместе'], ['fast', 'Самый быстрый']], d.mode, (v) => { d.mode = v; draw(); }),
      h('div', { class: 'sub' }, d.mode === 'balance'
        ? 'Все серверы работают одновременно: сайты раскладываются между ними, а если один отвалится, его нагрузка сразу уходит на остальные'
        : 'Работает один, самый быстрый; при сбое подключение переходит на следующий'),
      d.mode === 'fast' && h('div', { class: 'label' }, 'Когда переключаться'),
      d.mode === 'fast' && OptGrid(AG_TOL.map(([v, t]) => [v, t]), d.tolerance, (v) => { d.tolerance = v; draw(); }),
      d.mode === 'fast' && h('div', { class: 'sub' }, (AG_TOL.find(([v]) => v === d.tolerance) ?? AG_TOL[1])[2]),
      h('div', { class: 'flex', style: 'margin-top:12px' },
        h('button', { class: 'btn primary', disabled: d.members.length < 2, onclick: save }, d.id ? 'Сохранить группу' : 'Создать группу'),
        h('button', { class: 'btn', onclick: () => { agDraft = null; draw(); } }, 'Отмена'),
        d.members.length < 2 && h('span', { class: 'sub' }, 'Отметьте хотя бы два сервера')));
  }
  return h('div', { class: 'card stack' },
    h('div', { class: 'sec-head' }, h('span', { class: 'sec-ico' }, icon('wand', 20)),
      h('div', { class: 'grow' }, h('h2', {}, 'Свой протокол «Авто»'), h('div', { class: 'sub' }, 'Соберите группу из любых серверов и протоколов: они работают вместе (или держится самый быстрый), а упавший сразу подменяется другими. Группа появится в списке серверов и в «Канале сервисов» маршрутов')),
      !agDraft && h('button', { class: 'btn primary small', onclick: () => edit(null) }, icon('plus', 15), ' Новая группа')),
    ...groups.map(row),
    !groups.length && !agDraft && h('div', { class: 'sub' }, 'Групп пока нет.'),
    builder);
}

function pageBridges() {
  const byId = new Map(S.servers.map((x) => [x.id, x]));
  const nm = (id) => byId.get(id)?.name ?? '—';
  const serverOptions = (selected, skip, empty) => [
    h('option', { value: '' }, empty),
    ...S.servers.filter((x) => x.id !== skip && !x.autoGroup).map((x) => h('option', { value: x.id, selected: x.id === selected }, x.name)),
  ];
  const warps = S.servers.filter((x) => x.warp);
  const chains = S.servers.filter((x) => x.via);

  const register = safe(async () => {
    warpBusy = true; draw();
    try { await call('registerWarp', warpEndpoint); toast('WARP создан и добавлен в список серверов'); } finally { warpBusy = false; draw(); }
  });

  const warpCard = h('div', { class: 'card' }, h('h2', {}, 'Cloudflare WARP'),
    h('div', { class: 'sub', style: 'margin-bottom:10px' }, 'Бесплатный WireGuard-туннель Cloudflare. Ключи создаются на вашем компьютере, в Cloudflare уходит только публичный ключ.'),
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

  return [h('h1', {}, 'Мосты и WARP'), warpModeCard(), autoGroupCard(), warpCard, bridgeCard];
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
// волна от нажатия — в motion.js

/* ================= отрисовка ================= */
const PAGES = { welcome: pageWelcome, home: pageHome, panel: pagePanel, pingset: pageSettingsPing, servers: pageServers, apps: pageApps, zapret: pageZapret, routing: pageRouting, unblock: pageUnblock, bridges: pageBridges, logs: pageLogs, settings: pageSettings, 'set-look': pageSettingsLook, 'set-conn': pageSettingsConn };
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
const scrollOf = (box) => [...(box.querySelectorAll?.(SCROLL_BOXES) ?? [])].map((el) => el.scrollTop);
const restoreScroll = (box, saved) => { if (saved.length) [...(box.querySelectorAll?.(SCROLL_BOXES) ?? [])].forEach((el, i) => { if (saved[i]) el.scrollTop = saved[i]; }); };
// Блок перестраивается на каждое событие (пинг, ход загрузки обновления), и это не должно быть видно: у новых
// элементов разовые анимации появления сразу доводятся до конца, бесконечные продолжаются с той же точки,
// а переходы на мгновение выключены — иначе подсветка под курсором каждый раз «въезжала» заново.
function settle(box) {
  box.classList?.add('repaint');
  for (const a of box.getAnimations?.({ subtree: true }) ?? []) {
    if (!a.animationName) continue;
    if (a.effect?.getComputedTiming?.().iterations === Infinity) a.startTime = 0; else a.finish();
  }
  clearTimeout(box.repaintTimer);
  box.repaintTimer = setTimeout(() => box.classList?.remove('repaint'), 150);
}
function draw() {
  if (!S) return;
  dirty = false;
  if (page !== 'home') HM = null;
  // главная уже построена: обновляем только изменившееся, без пересоздания кнопки и орбит
  if (page === 'home' && HM && !enter) { refreshHome(); drawSide(); return; }
  document.body.classList.toggle('onboarding', page === 'welcome');
  const main = document.getElementById('main');
  const top = main.scrollTop;
  const focus = enter ? null : rememberFocus();
  // прокрутка внутренних списков (серверы, программы, правила): после щелчка по переключателю список не прыгает наверх
  const inner = enter ? [] : scrollOf(main);
  const repaint = !enter;
  // «Главная» открывается без анимации появления: из-за неё она мерцала при переходах, а блоки, обновляющиеся на ходу, проигрывали её заново
  main.replaceChildren(h('div', { class: 'page ' + page + (enter && page !== 'home' ? ' enter' : '') }, page !== 'home' && offline && h('div', { class: 'banner err' }, OFFLINE_TEXT), PAGES[page]()));
  main.scrollTop = enter ? 0 : top;
  restoreScroll(main, inner);
  enter = false;
  drawSide();
  glide(main);
  if (repaint) settle(main);
  restoreFocus(focus, main);
  hideSplash();
}

document.addEventListener('click', (e) => { if (openMenu && !e.target.closest?.('.menu-wrap')) { openMenu = null; draw(); } });

setInterval(() => {
  if (timerEl && S?.status.state === 'on' && !S.status.mainOff) timerEl.textContent = fmtTime(Date.now() - S.status.since);
  // главная тоже показывает скорость: держим сбор статистики включённым, пока она открыта
  if (typeof page !== 'undefined' && page === 'home' && S?.status.state === 'on' && Date.now() - PN.watchAt > 8000) pnWatch();
}, 1000);

// эффект при подключении: вспышка от кнопки (или от значка «Главная», если открыт другой раздел)
let lastLook = null;
function stateFx(st) {
  const look = st.state === 'on' && st.mainOff ? 'routes' : st.state;
  const prev = lastLook; lastLook = look;
  if (!prev || prev === look || look !== 'on') return;
  requestAnimationFrame(() => {
    const el = (page === 'home' && document.querySelector('.orb .power')) || document.querySelector('#side .nav');
    if (!el) return;
    const r = el.getBoundingClientRect();
    connectFx(r.left + r.width / 2, r.top + r.height / 2);
  });
}

window.api.onEvent((name, payload) => {
  if (name === 'offline') { offline = true; if (S) render(); return; }
  if (name === 'online') { offline = false; return; }
  if (name === 'state') { S = payload; statusSig = JSON.stringify(S.status ?? {}); if (setLang(S.settings.lang)) { location.reload(); return; } applyTheme(S.settings.theme); applyAppIcon(); stateFx(S.status); render(); }
  else if (name === 'status') {
    if (S) {
      const sig = JSON.stringify(payload);
      if (sig === statusSig) return; // то же состояние пришло повторно — не мигаем
      statusSig = sig;
      S.status = payload;
      stateFx(payload);
      render();
    }
  }
  else if (name === 'update') { if (S) { const was = S.update?.available; S.update = payload; if (page === 'settings' || page === 'home' || (payload?.available && !was)) render(); } }
  else if (name === 'ping') {
    if (S) {
      S.pings[payload.id] = payload.ms; (S.pingAt ??= {})[payload.id] = payload.at ?? Date.now(); (S.pingHow ??= {})[payload.id] = payload.how;
      if (S.pinging?.pending) S.pinging.pending = S.pinging.pending.filter((id) => id !== payload.id);
      patchPing(payload.id);
    }
  }
  else if (name === 'notice') {
    toast(`${payload.title}: ${payload.text}`);
    try { if (document.hidden && typeof Notification !== 'undefined') new Notification(payload.title, { body: payload.text }); } catch { /* уведомления недоступны */ }
  }
  else if (name === 'pingState') { // начало и конец проверки меняют кнопки, а ход — только цифры и полосу
    if (S) { const was = S.pinging; S.pinging = payload; if (was && payload && was.scope === payload.scope) patchPingRun(); else render(); }
  }
  else if (name === 'health') { if (S) { S.health = payload; if (page === 'home' || page === 'servers') render(); } }
  else if (name === 'quality') { if (S) { S.quality = payload; if (page === 'servers' || page === 'panel' && pnTab === 'quality') render(); } }
  else if (name === 'progress') { progress = payload; if (page === 'home' || page === 'settings') render(); }
  else if (name === 'traffic') { if (S) { S.traffic = payload; pnOnTraffic(payload); } }
  else if (name === 'log') { logs.push(payload); if (logs.length > 1000) logs.shift(); scheduleLog(); }
});

(async () => {
  try {
    S = await call('getState');
    statusSig = JSON.stringify(S.status ?? {});
    setLang(S.settings.lang);
    if (!S.settings.onboarded && !S.servers.length && !S.subscriptions.length) page = 'welcome'; // первый запуск: мастер настройки
    logs = await call('getLogs');
    applyTheme(S.settings.theme);
    draw();
    applyAppIcon();
    core = await call('coreStatus');
    draw();
    setTimeout(() => { if (page !== 'welcome') showWhatsNew(); }, 1600);
  } catch (e) {
    document.getElementById('main').textContent = `Ошибка запуска: ${e.message}`;
  }
})();
