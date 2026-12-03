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
  system:   { name: 'Как в системе', v: null },
};
const ACCENTS = ['#5b8cff', '#7c8cff', '#8b5cf6', '#a78bfa', '#e879f9', '#fb7185', '#ff7a59', '#ffc247', '#34d17a', '#2dd4bf', '#22d3ee', '#94a3b8'];
const lumOf = (hex) => { const n = parseInt(String(hex).slice(1), 16); return (0.299 * (n >> 16) + 0.587 * ((n >> 8) & 255) + 0.114 * (n & 255)) / 255; };
/* Готовые образы: тема, цвет, фон, движение и значки одним нажатием */
const STYLES = {
  premium: { name: 'Премиум', desc: 'Графит, сияние, пружины', v: { preset: 'graphite', accent: '#7c8cff', bgAnim: 'aurora', ease: 'spring', pageFx: 'rise', iconStyle: 'duo', glass: false, spot: true, tilt: false, anim: 'normal', radius: 16, fx: 'burst' } },
  glass:   { name: 'Стекло', desc: 'Полупрозрачные карточки и боке', v: { preset: 'midnight', accent: '#7aa2ff', bgAnim: 'bokeh', ease: 'smooth', pageFx: 'zoom', iconStyle: 'duo', glass: true, spot: true, tilt: false, anim: 'normal', radius: 20, fx: 'ring' } },
  neon:    { name: 'Неон', desc: 'Созвездие, свечение, наклон', v: { preset: 'amoled', accent: '#e879f9', bgAnim: 'net', ease: 'bouncy', pageFx: 'blur', iconStyle: 'glow', glass: false, spot: true, tilt: true, anim: 'rich', radius: 14, fx: 'burst' } },
  space:   { name: 'Космос', desc: 'Полёт сквозь звёзды', v: { preset: 'nebula', accent: '#a78bfa', bgAnim: 'stars', ease: 'spring', pageFx: 'zoom', iconStyle: 'glow', glass: true, spot: true, tilt: true, anim: 'rich', radius: 18, fx: 'confetti' } },
  synth:   { name: 'Ретро-волна', desc: 'Неоновая сетка 80-х', v: { preset: 'sunset', accent: '#ff7a59', bgAnim: 'grid', ease: 'bouncy', pageFx: 'slide', iconStyle: 'bold', glass: false, spot: true, tilt: true, anim: 'rich', radius: 12, fx: 'confetti' } },
  ocean:   { name: 'Океан', desc: 'Спокойные волны', v: { preset: 'ocean', accent: '#2dd4bf', bgAnim: 'waves', ease: 'smooth', pageFx: 'fade', iconStyle: 'duo', glass: true, spot: true, tilt: false, anim: 'normal', radius: 18, fx: 'ring' } },
  hacker:  { name: 'Хакер', desc: 'Падающий код и моноширинный шрифт', v: { preset: 'amoled', accent: '#34d17a', bgAnim: 'rain', ease: 'snappy', pageFx: 'fade', iconStyle: 'line', glass: false, spot: false, tilt: false, anim: 'normal', radius: 6, font: 'mono', fx: 'burst' } },
  minimal: { name: 'Минимал', desc: 'Светлая, тихая, без лишнего', v: { preset: 'paper', accent: '#3b6cff', bgAnim: 'none', ease: 'smooth', pageFx: 'fade', iconStyle: 'line', glass: false, spot: false, tilt: false, anim: 'calm', radius: 12, fx: 'none' } },
};
// миниатюра образа: цвета темы и намёк на живой фон
function stylePreview(id) {
  const st = STYLES[id], p = PRESETS[st.v.preset]?.v ?? PRESETS.dark.v, a = st.v.accent || p.accent;
  return `background: radial-gradient(120% 90% at 85% 0%, ${a}55, transparent 55%), radial-gradient(90% 80% at 0% 100%, ${a}33, transparent 60%), linear-gradient(160deg, ${p.panel2}, ${p.bg});`;
}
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
function sendTitleBar(bg, text) {
  let shell = '';
  try { shell = S?.shell ?? ''; } catch { return; } // тема применяется и до первого состояния
  if (shell !== 'go' || !/^#[0-9a-f]{6}$/i.test(bg ?? '')) return;
  const key = bg + text;
  if (key === titleSent) return;
  titleSent = key;
  const n = parseInt(bg.slice(1), 16), l = (0.299 * (n >> 16) + 0.587 * ((n >> 8) & 255) + 0.114 * (n & 255)) / 255;
  call('setTitleBar', { bg, text, dark: l < 0.5 }).catch(() => { titleSent = ''; });
}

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
  sendTitleBar(p.panel, p.text);
  try { localStorage.setItem('theme', JSON.stringify(t)); } catch { /* ignore */ }
}
try { const c = localStorage.getItem('theme'); if (c) applyTheme(JSON.parse(c)); } catch { /* ignore */ }
// заставка сразу с выбранным значком (до ответа программы)
try { const ic = localStorage.getItem('appIconSrc'); if (ic) document.querySelector('#splash img')?.setAttribute('src', ic); } catch { /* нет хранилища */ }
