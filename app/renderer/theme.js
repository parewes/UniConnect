'use strict';
/* Оформление: общее для окна (app.js) и веб-панели в браузере (web.js) */

/* ================= темы ================= */
const PRESETS = {
  dark:     { name: 'Тёмная',       v: { bg: '#0f1014', panel: '#181a20', panel2: '#20232b', text: '#e8eaf0', muted: '#8a90a0', accent: '#5b8cff', border: '#2a2d36' } },
  amoled:   { name: 'AMOLED',       v: { bg: '#000000', panel: '#0b0b0d', panel2: '#141417', text: '#f2f2f5', muted: '#7d8190', accent: '#5b8cff', border: '#1c1c20' } },
  midnight: { name: 'Полночь',      v: { bg: '#0b1020', panel: '#121a33', panel2: '#1a2444', text: '#e6ecff', muted: '#8fa0c8', accent: '#7aa2ff', border: '#243059' } },
  forest:   { name: 'Лес',          v: { bg: '#0d1410', panel: '#131e18', panel2: '#1b2a21', text: '#e6f2ea', muted: '#8aa595', accent: '#34d17a', border: '#24372c' } },
  sunset:   { name: 'Закат',        v: { bg: '#150f1a', panel: '#1e1526', panel2: '#2a1d35', text: '#f5e9f7', muted: '#a58bb0', accent: '#ff7a59', border: '#3a2a47' } },
  light:    { name: 'Светлая',      v: { bg: '#f0f1f4', panel: '#ffffff', panel2: '#f4f5f8', text: '#1c1e24', muted: '#6a707e', accent: '#19b24b', border: '#dfe1e7' } },
  paper:    { name: 'Бумага',       v: { bg: '#eef2fb', panel: '#ffffff', panel2: '#f5f8ff', text: '#18203a', muted: '#66708c', accent: '#3b6cff', border: '#d9e0f2' } },
  graphite: { name: 'Графит',       v: { bg: '#0c0d10', panel: '#15171c', panel2: '#1d2027', text: '#eceef3', muted: '#8b919e', accent: '#7c8cff', border: '#262a33' } },
  nebula:   { name: 'Туманность',   v: { bg: '#0d0a1a', panel: '#161129', panel2: '#201838', text: '#efeaff', muted: '#9d93c2', accent: '#a78bfa', border: '#2d2450' } },
  ocean:    { name: 'Океан',        v: { bg: '#06131a', panel: '#0c1f29', panel2: '#122a37', text: '#e2f4f8', muted: '#86a9b5', accent: '#2dd4bf', border: '#1a3a48' } },
  rose:     { name: 'Роза',         v: { bg: '#170b12', panel: '#21111b', panel2: '#2c1724', text: '#fbe9f1', muted: '#b48ea0', accent: '#fb7185', border: '#3d2131' } },
  steel:    { name: 'Сталь',        v: { bg: '#0f1318', panel: '#171d25', panel2: '#202833', text: '#e6edf5', muted: '#8c9bae', accent: '#7dd3fc', border: '#2a3543' } },
  north:    { name: 'Север',        v: { bg: '#0a1220', panel: '#111c2e', panel2: '#19283f', text: '#e3eefb', muted: '#87a0bf', accent: '#5eead4', border: '#22354f' } },
  cyber:    { name: 'Кибер',        v: { bg: '#0a0a12', panel: '#12121e', panel2: '#1b1b2c', text: '#f4f4e8', muted: '#9292a8', accent: '#facc15', border: '#2c2c44' } },
  grape:    { name: 'Виноград',     v: { bg: '#120b1e', panel: '#1b122c', panel2: '#271a3e', text: '#f0e8fb', muted: '#a08bbd', accent: '#c084fc', border: '#372557' } },
  ember:    { name: 'Угли',         v: { bg: '#130b08', panel: '#1d120e', panel2: '#2a1a14', text: '#fbece5', muted: '#b08f83', accent: '#ff7043', border: '#3d261d' } },
  gold:     { name: 'Золото',       v: { bg: '#0d0b07', panel: '#17140d', panel2: '#221d13', text: '#f7f0df', muted: '#a89b7d', accent: '#e6b450', border: '#352d1d' } },
  cherry:   { name: 'Вишня',        v: { bg: '#16080c', panel: '#211015', panel2: '#2e1820', text: '#fde8ec', muted: '#b88a95', accent: '#f43f5e', border: '#40212b' } },
  moss:     { name: 'Мох',          v: { bg: '#0f120b', panel: '#181c12', panel2: '#22281a', text: '#eef2e2', muted: '#98a285', accent: '#a3c76d', border: '#313a25' } },
  coffee:   { name: 'Кофе',         v: { bg: '#14100d', panel: '#1e1814', panel2: '#2a221c', text: '#f5ece3', muted: '#ab9a8a', accent: '#f0a868', border: '#3a3027' } },
  terminal: { name: 'Терминал',     v: { bg: '#050a06', panel: '#0a120c', panel2: '#101b13', text: '#d6f5dc', muted: '#79a183', accent: '#4ade80', border: '#1a2c1f' } },
  pine:     { name: 'Ёлка',         v: { bg: '#08130f', panel: '#0f1e18', panel2: '#172b23', text: '#eaf6ef', muted: '#8bab9c', accent: '#f0525f', border: '#234035' } },
  mint:     { name: 'Мята',         v: { bg: '#e9f5f0', panel: '#ffffff', panel2: '#f1faf6', text: '#12312a', muted: '#4b6f65', accent: '#0d9b76', border: '#cfe6dd' } },
  sakura:   { name: 'Сакура',       v: { bg: '#fbeef3', panel: '#ffffff', panel2: '#fff6f9', text: '#3a1a28', muted: '#8a6474', accent: '#d6417f', border: '#f1d7e1' } },
  sand:     { name: 'Песок',        v: { bg: '#f6f0e6', panel: '#fffdf8', panel2: '#fbf5ea', text: '#33291b', muted: '#7d6c55', accent: '#c2701c', border: '#e7dcc8' } },
  ice:      { name: 'Лёд',          v: { bg: '#e6f1fa', panel: '#ffffff', panel2: '#f2f8fd', text: '#10283c', muted: '#4c667b', accent: '#0b7fc4', border: '#cfe0ee' } },
  lilac:    { name: 'Сирень',       v: { bg: '#f2eefb', panel: '#ffffff', panel2: '#f8f5fe', text: '#251a3d', muted: '#71648c', accent: '#7c4de0', border: '#e0d8f3' } },
  system:   { name: 'Как в системе', v: null },
};
const ACCENTS = ['#5b8cff', '#7c8cff', '#8b5cf6', '#a78bfa', '#c084fc', '#e879f9', '#f43f8e', '#fb7185', '#ef4444', '#ff7a59', '#f59e0b', '#ffc247', '#a3e635', '#34d17a', '#2dd4bf', '#22d3ee', '#38bdf8', '#94a3b8'];
const toneOf = (id) => (PRESETS[id]?.v ? (lumOf(PRESETS[id].v.bg) > 0.5 ? 'light' : 'dark') : 'auto');
const mixHex = (a, b, k) => '#' + [16, 8, 0].map((s) => Math.round(((parseInt(a.slice(1), 16) >> s) & 255) * k + ((parseInt(b.slice(1), 16) >> s) & 255) * (1 - k)).toString(16).padStart(2, '0')).join('');
// второй цвет: для переливов на кнопках, рамках и в фонах. Не выбран — берётся сосед основного
const accentPair = (t, p) => { const a = t.accent || p.accent; return [a, /^#[0-9a-f]{6}$/i.test(t.accent2 ?? '') ? t.accent2 : /^#[0-9a-f]{6}$/i.test(a) ? mixHex(a, '#8b5cf6', .4) : '#8b5cf6']; };
const lumOf = (hex) => { const n = parseInt(String(hex).slice(1), 16); return (0.299 * (n >> 16) + 0.587 * ((n >> 8) & 255) + 0.114 * (n & 255)) / 255; };
/* Готовые образы: тема, цвет, фон, движение и значки одним нажатием. STYLE_BASE — то, от чего образ отталкивается: иначе от прежнего оставались бы
   строчки монитора или гирлянда */
const STYLE_BASE = { ...FX_OFF, accent2: '', bgDensity: 1, bgFps: 'normal', animSpeed: 1, ease: 'spring', pageFx: 'rise', iconStyle: 'duo', spot: true, tilt: false, anim: 'normal', radius: 16, font: 'system',
  cardStyle: 'soft', btnStyle: 'glossy', navStyle: 'pill', powerAnim: 'orbit', powerWaves: true, trailKind: 'line', fx: 'burst', motion: true };
const styleValues = (id) => ({ ...STYLE_BASE, ...STYLES[id].v, motion: true });
const STYLES = {
  premium: { name: 'Премиум', desc: 'Графит, сияние, пружины', v: { preset: 'graphite', accent: '#7c8cff', bgAnim: 'aurora' } },
  glass:   { name: 'Стекло', desc: 'Полупрозрачные карточки и боке', v: { preset: 'midnight', accent: '#7aa2ff', bgAnim: 'bokeh', ease: 'smooth', pageFx: 'zoom', glass: true, radius: 20, powerAnim: 'ripple', fx: 'ring' } },
  polar:   { name: 'Полярная ночь', desc: 'Северное сияние во всё небо', v: { preset: 'north', accent: '#5eead4', accent2: '#818cf8', bgAnim: 'ribbons', ease: 'smooth', cardStyle: 'grad', powerAnim: 'eclipse', radius: 18, fx: 'sweep' } },
  neon:    { name: 'Неон', desc: 'Созвездие, свечение, наклон', v: { preset: 'amoled', accent: '#e879f9', accent2: '#22d3ee', bgAnim: 'net', ease: 'bouncy', pageFx: 'blur', iconStyle: 'glow', cardStyle: 'neon', btnStyle: 'neon', navStyle: 'glow', tilt: true, anim: 'rich', radius: 14, powerAnim: 'aura' } },
  cyber:   { name: 'Киберпанк', desc: 'Жёлтый, острый, с помехами', v: { preset: 'cyber', accent: '#facc15', accent2: '#22d3ee', bgAnim: 'flow', ease: 'snappy', pageFx: 'glitch', iconStyle: 'sharp', cardStyle: 'outline', btnStyle: 'block', navStyle: 'bar', radius: 4, font: 'bahn', powerAnim: 'radar', fx: 'bolt' } },
  space:   { name: 'Космос', desc: 'Полёт сквозь звёзды', v: { preset: 'nebula', accent: '#a78bfa', bgAnim: 'stars', pageFx: 'zoom', iconStyle: 'glow', glass: true, tilt: true, anim: 'rich', radius: 18, powerAnim: 'spark', fx: 'confetti' } },
  hyper:   { name: 'Гиперпрыжок', desc: 'Звёзды уходят в полосы', v: { preset: 'nebula', accent: '#60a5fa', accent2: '#a78bfa', bgAnim: 'warp', pageFx: 'iris', iconStyle: 'grad', navStyle: 'bar', anim: 'rich', radius: 14, powerAnim: 'gate', fx: 'warp' } },
  meteor:  { name: 'Звездопад', desc: 'Тихое небо и редкие метеоры', v: { preset: 'graphite', accent: '#93c5fd', bgAnim: 'meteors', ease: 'smooth', pageFx: 'fade', iconStyle: 'thin', cardStyle: 'flat', radius: 18, powerAnim: 'comet', fx: 'stars' } },
  synth:   { name: 'Ретро-волна', desc: 'Неоновая сетка 80-х', v: { preset: 'sunset', accent: '#ff7a59', accent2: '#e879f9', bgAnim: 'grid', ease: 'bouncy', pageFx: 'slide', iconStyle: 'bold', tilt: true, anim: 'rich', radius: 12, powerAnim: 'corona', fx: 'confetti' } },
  city:    { name: 'Ночной город', desc: 'Дождь и огни вывесок', v: { preset: 'midnight', accent: '#38bdf8', accent2: '#f472b6', bgAnim: 'drizzle', pageFx: 'curtain', iconStyle: 'grad', cardStyle: 'neon', btnStyle: 'outline', radius: 10, vignette: true, powerAnim: 'eq', fx: 'sweep' } },
  ocean:   { name: 'Океан', desc: 'Спокойные волны', v: { preset: 'ocean', accent: '#2dd4bf', bgAnim: 'waves', ease: 'smooth', pageFx: 'fade', glass: true, radius: 18, powerAnim: 'ripple', fx: 'ring' } },
  lagoon:  { name: 'Лагуна', desc: 'Пузыри и круглые кнопки', v: { preset: 'ocean', accent: '#38bdf8', accent2: '#2dd4bf', bgAnim: 'bubbles', ease: 'bouncy', pageFx: 'zoom', iconStyle: 'solid', cardStyle: 'raised', btnStyle: 'pill', radius: 24, powerAnim: 'blob', trailKind: 'bubbles', trail: true, fx: 'sweep' } },
  frost:   { name: 'Зима', desc: 'Снег и холодная сталь', v: { preset: 'steel', accent: '#7dd3fc', accent2: '#c4b5fd', bgAnim: 'snow', ease: 'smooth', pageFx: 'drop', iconStyle: 'thin', cardStyle: 'grad', radius: 18, powerAnim: 'spiro', fx: 'stars' } },
  holiday: { name: 'Новый год', desc: 'Гирлянда, снег и салют', v: { preset: 'pine', accent: '#f0525f', accent2: '#facc15', bgAnim: 'snow', ease: 'bouncy', pageFx: 'swing', iconStyle: 'color', cardStyle: 'raised', garland: true, radius: 18, powerAnim: 'beat', trailKind: 'stars', trail: true, fx: 'fireworks' } },
  fire:    { name: 'Угли', desc: 'Искры костра в темноте', v: { preset: 'ember', accent: '#ff7043', accent2: '#ffc247', bgAnim: 'embers', ease: 'heavy', pageFx: 'rise', iconStyle: 'solid', vignette: true, radius: 14, powerAnim: 'corona', fx: 'burst' } },
  lux:     { name: 'Золото', desc: 'Чёрный, золото, тонкие линии', v: { preset: 'gold', accent: '#e6b450', accent2: '#fff1c9', bgAnim: 'mesh', ease: 'heavy', pageFx: 'curtain', iconStyle: 'thin', cardStyle: 'grad', navStyle: 'bar', radius: 12, font: 'georgia', powerAnim: 'eclipse', fx: 'stars' } },
  night:   { name: 'Летняя ночь', desc: 'Светлячки над лесом', v: { preset: 'forest', accent: '#d9e76c', accent2: '#34d17a', bgAnim: 'flies', ease: 'smooth', pageFx: 'fade', iconStyle: 'shift', cardStyle: 'flat', radius: 18, powerAnim: 'spark', fx: 'stars' } },
  trail:   { name: 'Экспедиция', desc: 'Карта высот и контуры', v: { preset: 'moss', accent: '#a3c76d', accent2: '#f0a868', bgAnim: 'topo', ease: 'snappy', pageFx: 'stairs', iconStyle: 'line', cardStyle: 'outline', btnStyle: 'flat', navStyle: 'bar', radius: 8, powerAnim: 'radar', fx: 'ring' } },
  hive:    { name: 'Улей', desc: 'Соты вспыхивают одна за другой', v: { preset: 'coffee', accent: '#f5b83d', accent2: '#f0a868', bgAnim: 'hex', pageFx: 'drop', iconStyle: 'shift', cardStyle: 'raised', btnStyle: 'block', radius: 10, powerAnim: 'spiro', fx: 'shield' } },
  hacker:  { name: 'Хакер', desc: 'Падающий код и моноширинный шрифт', v: { preset: 'amoled', accent: '#34d17a', bgAnim: 'rain', ease: 'snappy', pageFx: 'fade', iconStyle: 'line', spot: false, radius: 6, font: 'mono', powerAnim: 'radar', fx: 'bolt' } },
  crt:     { name: 'Старый монитор', desc: 'Зелёный люминофор и строчки', v: { preset: 'terminal', accent: '#4ade80', accent2: '#a3e635', bgAnim: 'none', ease: 'snappy', pageFx: 'glitch', iconStyle: 'sharp', cardStyle: 'outline', btnStyle: 'outline', navStyle: 'solid', scan: true, vignette: true, spot: false, radius: 2, font: 'mono', powerAnim: 'eq', fx: 'bolt' } },
  sakura:  { name: 'Сакура', desc: 'Светлая, розовая, с лепестками', v: { preset: 'sakura', accent: '#d6417f', accent2: '#f0a6c4', bgAnim: 'petals', ease: 'smooth', pageFx: 'swing', btnStyle: 'pill', radius: 22, powerAnim: 'blob', trailKind: 'sparks', fx: 'hearts' } },
  candy:   { name: 'Карамель', desc: 'Сирень, перелив и цветные плитки', v: { preset: 'lilac', accent: '#7c4de0', accent2: '#f43f8e', bgAnim: 'mesh', ease: 'elastic', pageFx: 'zoom', iconStyle: 'tile', cardStyle: 'raised', btnStyle: 'pill', radius: 24, powerAnim: 'blob', fx: 'confetti' } },
  breeze:  { name: 'Бриз', desc: 'Светлая мята и волны', v: { preset: 'mint', accent: '#0d9b76', accent2: '#0b7fc4', bgAnim: 'waves', ease: 'smooth', pageFx: 'slide', iconStyle: 'shift', cardStyle: 'flat', btnStyle: 'flat', radius: 16, powerAnim: 'ripple', fx: 'ring' } },
  minimal: { name: 'Минимал', desc: 'Светлая, тихая, без лишнего', v: { preset: 'paper', accent: '#3b6cff', bgAnim: 'none', ease: 'smooth', pageFx: 'fade', iconStyle: 'line', cardStyle: 'flat', btnStyle: 'flat', spot: false, anim: 'calm', radius: 12, powerAnim: 'none', powerWaves: false, fx: 'none' } },
};
// миниатюра образа: цвета темы, поверх — кадр его живого фона (bgThumb)
function stylePreview(id) {
  const st = STYLES[id], p = PRESETS[st.v.preset]?.v ?? PRESETS.dark.v, [a, b] = accentPair(st.v, p);
  return `--a:${a};--b:${b};background: radial-gradient(120% 90% at 85% 0%, ${a}44, transparent 55%), radial-gradient(90% 80% at 0% 100%, ${b}2e, transparent 60%), linear-gradient(160deg, ${p.panel2}, ${p.bg});`;
}
const styleThumb = (id) => { const st = STYLES[id], p = PRESETS[st.v.preset]?.v ?? PRESETS.dark.v, [accent, accent2] = accentPair(st.v, p); return bgThumb(st.v.bgAnim, { accent, accent2, bg: p.bg, text: p.text }); };
// какой образ стоит сейчас: сравниваем главные признаки
const currentStyle = (t) => Object.entries(STYLES).find(([, st]) => st.v.preset === t.preset && (st.v.accent ?? null) === (t.accent || null) && st.v.bgAnim === motionCfg(t).bgAnim)?.[0] ?? null;
const contrast = (hex) => {
  const n = parseInt(hex.slice(1), 16), r = n >> 16, g = (n >> 8) & 255, b = n & 255;
  return (r * 299 + g * 587 + b * 114) / 1000 > 150 ? '#10131a' : '#ffffff';
};

const FONTS = { system: ['Системный', '"Segoe UI", system-ui, -apple-system, sans-serif'], variable: ['Segoe UI Variable', '"Segoe UI Variable Text", "Segoe UI", system-ui, sans-serif'],
  bahn: ['Bahnschrift', 'Bahnschrift, "Segoe UI", sans-serif'], trebuchet: ['Trebuchet', '"Trebuchet MS", "Segoe UI", sans-serif'],
  georgia: ['Georgia', 'Georgia, "Times New Roman", serif'], mono: ['Моноширинный', '"Cascadia Code", Consolas, monospace'], comic: ['Comic Sans', '"Comic Sans MS", "Segoe UI", sans-serif'] };
// свой шрифт пользователя: @font-face на файл из config/assets
function applyCustomFont(t) {
  if (!document.head) return;
  let el = document.getElementById('ucfont');
  if (!t.fontUrl) { el?.remove(); return; }
  if (!el) { el = document.createElement('style'); el.id = 'ucfont'; document.head.append(el); }
  const css = `@font-face { font-family: "UCCustom"; src: url("${String(t.fontUrl).replace(/"/g, '%22')}"); font-display: swap; }`;
  if (el.textContent !== css) el.textContent = css;
}
// фон приложения: своя картинка или GIF под всем интерфейсом, с затемнением и размытием
function applyBg(t) {
  const root = document.documentElement;
  let el = document.getElementById('bgfx');
  if (!t.bg) { el?.remove(); delete root.dataset.bg; return; }
  if (!document.body) return;
  if (!el) { el = document.createElement('div'); el.id = 'bgfx'; document.body.prepend(el); }
  const u = `url("${String(t.bg).replace(/"/g, '%22')}")`;
  if (el.style.backgroundImage !== u) el.style.backgroundImage = u;
  root.style.setProperty('--bg-blur', `${t.bgBlur ?? 0}px`);
  root.style.setProperty('--bg-dim', String((t.bgDim ?? 45) / 100));
  root.dataset.bg = 'on';
}

let titleSent = '';
// цвет заголовка окна и цвета для меню в трее (desktop/traymenu): меню рисуется и тогда, когда окна нет
function sendTitleBar(bg, text, menu) {
  let shell = '';
  try { shell = S?.shell ?? ''; } catch { return; } // тема применяется и до первого состояния
  if (shell !== 'go' || !/^#[0-9a-f]{6}$/i.test(bg ?? '')) return;
  const key = bg + text + JSON.stringify(menu);
  if (key === titleSent) return;
  titleSent = key;
  const n = parseInt(bg.slice(1), 16), l = (0.299 * (n >> 16) + 0.587 * ((n >> 8) & 255) + 0.114 * (n & 255)) / 255;
  call('setTitleBar', { bg, text, dark: l < 0.5, menu }).catch(() => { titleSent = ''; });
}

function applyTheme(t) {
  const root = document.documentElement;
  let key = t.preset;
  if (key === 'system') key = matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark';
  const p = (PRESETS[key] ?? PRESETS.dark).v;
  for (const [k, v] of Object.entries(p)) root.style.setProperty(`--${k}`, v);
  const [accent, accent2] = accentPair(t, p);
  root.style.setProperty('--accent', accent); root.style.setProperty('--accent2', accent2);
  root.style.setProperty('--accent-text', contrast(accent));
  root.style.setProperty('--radius', `${t.radius}px`);
  root.style.setProperty('--fs', `${Math.round(14 * t.fontScale * 10) / 10}px`);
  root.dataset.density = t.density;
  root.dataset.tone = lumOf(p.bg) > 0.5 ? 'light' : 'dark';
  root.dataset.pfx = t.powerAnim || (t.powerWaves === false ? 'none' : 'orbit'); // анимация вокруг кнопки подключения
  root.style.setProperty('--card-mix', `${t.cardAlpha ?? 92}%`);
  applyCustomFont(t);
  // первым — шрифт флагов: в Windows эмодзи-флаги иначе видны буквами (PL, FI)
  root.style.setProperty('--font', '"Twemoji Country Flags", ' + (t.font === 'custom' && t.fontUrl ? `"UCCustom", ${FONTS.system[1]}` : FONTS[t.font]?.[1] ?? FONTS.system[1]));
  root.dataset.power = t.powerShape || 'circle';
  root.dataset.waves = t.powerWaves === false ? 'off' : 'on';
  applyBg(t);
  if (typeof applyMotion === 'function') applyMotion(t);
  sendTitleBar(p.panel, p.text, { panel: p.panel, panel2: p.panel2, text: p.text, muted: p.muted, border: p.border, accent, accent2, ok: cssColor('--ok', '#34d399'), warn: cssColor('--warn', '#fbbf24'), bad: cssColor('--bad', '#fb7185'), radius: Number(t.radius) || 0, font: t.font || 'system' });
  try { localStorage.setItem('theme', JSON.stringify(t)); } catch { /* ignore */ }
}
try { const c = localStorage.getItem('theme'); if (c) applyTheme(JSON.parse(c)); } catch { /* ignore */ }
// заставка сразу с выбранным значком (до ответа программы)
try { const ic = localStorage.getItem('appIconSrc'); if (ic) document.querySelector('#splash img')?.setAttribute('src', ic); } catch { /* нет хранилища */ }
