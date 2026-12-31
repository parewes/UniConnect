'use strict';
/* Движение и вид: общее для окна (app.js) и веб-панели (web.js). Живой фон — в backdrop.js, вспышки и след за курсором — в fx.js.
   Всё настраивается в «Оформлении»: уровень, скорость, характер движения, переходы, эффекты, вид карточек, кнопок и значков. */

const MOTION_DEFAULTS = { anim: 'normal', animSpeed: 1, ease: 'spring', pageFx: 'rise', bgAnim: 'aurora', bgDensity: 1, bgFps: 'normal',
  spot: true, tilt: false, ripple: true, fx: 'burst', roll: true, iconStyle: 'duo', iconAnim: true, glass: false,
  // эффекты: сила свечения, размытие стекла, размер кнопки, блики, зерно, виньетка, светящиеся края карточек, хвост за курсором
  glow: 1, blur: 22, orbScale: 1, shine: false, grain: false, vignette: false, edges: false, trail: false, trailKind: 'line',
  scan: false, lamp: false, frame: false, garland: false, cardStyle: 'soft', btnStyle: 'glossy', navStyle: 'pill', perf: '' };

const CARD_STYLES = [['soft', 'Мягкие'], ['flat', 'Плоские'], ['outline', 'Контур'], ['raised', 'Объёмные'], ['neon', 'Неон'], ['grad', 'Градиент']];
const BTN_STYLES = [['glossy', 'Глянец'], ['flat', 'Плоские'], ['outline', 'Контур'], ['pill', 'Капсулы'], ['block', 'Клавиши'], ['neon', 'Неон']];
const NAV_STYLES = [['pill', 'Плашка'], ['bar', 'Полоска'], ['solid', 'Заливка'], ['glow', 'Свечение'], ['none', 'Только цвет']];

// готовые наборы эффектов
const FX_OFF = { glow: 1, blur: 22, shine: false, grain: false, vignette: false, edges: false, trail: false, glass: false, scan: false, lamp: false, frame: false, garland: false };
const FX_PRESETS = [
  ['clean', 'Чисто', 'sparkles', { ...FX_OFF, glow: 0.6, blur: 14 }],
  ['soft', 'Мягкий свет', 'lamp', { ...FX_OFF, lamp: true, vignette: true }],
  ['cinema', 'Кино', 'film', { ...FX_OFF, grain: true, vignette: true }],
  ['neon', 'Неон', 'bolt', { ...FX_OFF, glow: 1.8, shine: true, vignette: true, edges: true, trail: true, frame: true }],
  ['glass', 'Стекло', 'layers', { ...FX_OFF, glow: 1.1, blur: 32, shine: true, glass: true }],
  ['space', 'Космос', 'star', { ...FX_OFF, glow: 1.5, blur: 26, shine: true, grain: true, vignette: true, edges: true, trail: true, glass: true }],
  ['crt', 'Старый монитор', 'tv', { ...FX_OFF, glow: 1.4, scan: true, vignette: true, grain: true }],
  ['party', 'Праздник', 'tree', { ...FX_OFF, glow: 1.3, garland: true, shine: true, trail: true }],
];

// производительность компьютера → сколько эффектов можно себе позволить
const PERF_TIERS = [
  ['low', 'Слабый', 'Офисный ноутбук, старый ПК, работа от батареи', 'leaf',
    { ...FX_OFF, anim: 'calm', animSpeed: 1.2, pageFx: 'fade', bgAnim: 'none', bgDensity: 0.4, bgFps: 'eco', spot: false, tilt: false, ripple: false, fx: 'none', roll: false, iconAnim: false,
      glow: 0.5, blur: 0, powerAnim: 'none' },
    ['Без живого фона и размытия', 'Спокойные короткие анимации', 'Меньше нагрузка на процессор и батарею']],
  ['mid', 'Средний', 'Обычный ноутбук или ПК последних лет', 'gauge',
    { ...FX_OFF, anim: 'normal', animSpeed: 1, pageFx: 'rise', bgAnim: 'aurora', bgDensity: 0.7, bgFps: 'normal', spot: true, tilt: false, ripple: true, fx: 'burst', roll: true, iconAnim: true,
      blur: 18, powerAnim: 'orbit' },
    ['Живой фон «Сияние»', 'Плавные пружинные анимации', 'Подсветка под курсором и вспышка при подключении']],
  ['high', 'Мощный', 'Игровой ПК или свежий ноутбук с хорошей видеокартой', 'rocket',
    { ...FX_OFF, anim: 'rich', animSpeed: 1, pageFx: 'blur', bgAnim: 'net', bgDensity: 1.2, bgFps: 'normal', spot: true, tilt: true, ripple: true, fx: 'confetti', roll: true, iconAnim: true, glass: true,
      glow: 1.5, blur: 28, shine: true, vignette: true, edges: true, trail: true, powerAnim: 'aura' },
    ['Стекло, блики и светящиеся края', 'Созвездие на фоне и хвост за курсором', 'Максимум анимаций и эффектов']],
];

// подсказка по железу: ядра процессора и память (Chromium отдаёт округлённо)
function perfGuess() {
  const cores = navigator.hardwareConcurrency || 4, mem = navigator.deviceMemory || 8;
  const tier = cores <= 4 || mem <= 4 ? 'low' : cores <= 8 && mem <= 8 ? 'mid' : 'high';
  return { tier, cores, mem };
}

const ANIM_LEVELS = [['off', 'Выкл'], ['calm', 'Спокойно'], ['normal', 'Обычно'], ['rich', 'Максимум']];
const EASE_NAMES = [['spring', 'Пружина'], ['bouncy', 'Упругая'], ['elastic', 'Резинка'], ['smooth', 'Плавная'], ['snappy', 'Чёткая'], ['heavy', 'Тяжёлая']];
const PAGE_FX = [['rise', 'Всплытие'], ['fade', 'Растворение'], ['slide', 'Сдвиг'], ['zoom', 'Приближение'], ['drop', 'Падение'], ['stairs', 'Лесенка'], ['swing', 'Маятник'], ['flip', 'Переворот'],
  ['blur', 'Фокус'], ['curtain', 'Шторка'], ['iris', 'Диафрагма'], ['glitch', 'Помехи'], ['none', 'Без перехода']];
const POWER_ANIMS = [['orbit', 'Орбиты'], ['comet', 'Комета'], ['pulse', 'Сонар'], ['ripple', 'Круги на воде'], ['gate', 'Портал'], ['beat', 'Сердцебиение'], ['radar', 'Радар'], ['aura', 'Аура'], ['corona', 'Корона'],
  ['eclipse', 'Затмение'], ['blob', 'Капля'], ['spiro', 'Спирограф'], ['eq', 'Эквалайзер'], ['spark', 'Искры'], ['none', 'Без анимации']];
const ICON_STYLES = [['duo', 'Двухтонные'], ['shift', 'Со сдвигом'], ['solid', 'Залитые'], ['line', 'Контурные'], ['thin', 'Тонкие'], ['bold', 'Жирные'], ['sharp', 'Острые'], ['grad', 'Градиент'], ['color', 'Цветные'], ['tile', 'Плитки'], ['glow', 'Светящиеся']];

// пружина как в iOS: настоящая формула затухающих колебаний, разложенная в CSS linear()
function springEase(zeta) {
  const w = 4.6 / zeta, wd = w * Math.sqrt(1 - zeta * zeta), pts = [];
  for (let i = 0; i <= 40; i++) {
    const t = i / 40;
    const x = 1 - Math.exp(-zeta * w * t) * (Math.cos(wd * t) + (zeta * w / wd) * Math.sin(wd * t));
    pts.push(i === 40 ? '1' : x.toFixed(3));
  }
  return `linear(${pts.join(', ')})`;
}
let EASES = null;
const easeOf = (k) => {
  EASES ??= { spring: springEase(0.68), bouncy: springEase(0.48), elastic: springEase(0.32), smooth: 'cubic-bezier(.22, 1, .36, 1)', snappy: 'cubic-bezier(.3, .9, .15, 1)', heavy: 'cubic-bezier(.65, 0, .2, 1)' };
  try { if (!CSS.supports('transition-timing-function', EASES.spring)) { EASES.spring = 'cubic-bezier(.34, 1.4, .64, 1)'; EASES.bouncy = EASES.elastic = 'cubic-bezier(.34, 1.8, .64, 1)'; } } catch { /* старый движок */ }
  return EASES[k] ?? EASES.spring;
};

const motionCfg = (t = {}) => {
  const m = { ...MOTION_DEFAULTS };
  for (const k of Object.keys(MOTION_DEFAULTS)) if (t[k] !== undefined && t[k] !== null) m[k] = t[k];
  if (t.anim == null && t.motion === false) m.anim = 'off'; // старая настройка «Анимации: выкл»
  if (t.anim == null && typeof matchMedia !== 'undefined' && matchMedia('(prefers-reduced-motion: reduce)').matches) m.anim = 'calm';
  return m;
};

/* ---- скорость всех анимаций: playbackRate у каждой CSS-анимации и перехода ---- */
let RATE = 1;
function rateFix(e) {
  if (RATE === 1 || !e.target?.getAnimations) return;
  for (const a of e.target.getAnimations(e.pseudoElement ? { subtree: true } : undefined)) if (a.playbackRate !== RATE) a.playbackRate = RATE;
}
if (typeof document !== 'undefined') {
  document.addEventListener('animationstart', rateFix, true);
  document.addEventListener('transitionrun', rateFix, true);
}

let MOTION = { ...MOTION_DEFAULTS };
const motionOn = () => MOTION.anim !== 'off';
function applyMotion(t) {
  const m = motionCfg(t), root = document.documentElement, moving = m.anim !== 'off', flag = (k, on) => { root.dataset[k] = on ? 'on' : 'off'; };
  MOTION = m;
  Object.assign(root.dataset, { anim: m.anim, perf: t?.perf || '', // профиль «Слабый / Средний / Мощный»: по нему perf.css убирает размытие и бесконечные украшения
    motion: moving ? 'on' : 'off', pagefx: m.pageFx, icons: m.iconStyle, card: m.cardStyle, btn: m.btnStyle, nav: m.navStyle });
  flag('spot', m.spot && moving); flag('iconanim', m.iconAnim && moving); flag('glass', m.glass); flag('shine', m.shine && moving); flag('edges', m.edges);
  flag('grain', m.grain); flag('vignette', m.vignette); flag('scan', m.scan); flag('frame', m.frame); flag('garland', m.garland);
  root.style.setProperty('--fx-glow', String(Math.max(0, Math.min(2.5, Number(m.glow) || 0))));
  root.style.setProperty('--fx-blur', `${Math.max(0, Math.min(40, Number(m.blur) || 0))}px`);
  root.style.setProperty('--orb-scale', String(Math.max(0.75, Math.min(1.35, Number(m.orbScale) || 1))));
  setTrail(m.trail && moving ? m.trailKind : ''); setLamp(m.lamp); setGarland(m.garland);
  root.style.setProperty('--ease', easeOf(m.ease));
  root.style.setProperty('--icon-w', String((typeof ICON_W !== 'undefined' && ICON_W[m.iconStyle]) || 1.75));
  RATE = moving ? Math.max(0.25, Math.min(3, Number(m.animSpeed) || 1)) : 1;
  root.style.setProperty('--rate', String(RATE));
  setBackground(m.bgAnim, m); // без анимаций фон остаётся, но неподвижным
  if (!m.spot) clearSpot();
}

/* ---- мышь: подсветка под курсором, наклон, фонарик. Событий бывает тысяча в секунду, поэтому считаем раз в кадр ---- */
const SPOT_SEL = '.card, .panel, .stat, .set-tile, .subcard, .wiz-opt, .theme, .opt, .look-card, .kpi, .cbtn, .prof, .wp-card';
// наборы маршрутизации — это строки с тумблером и списком: наклонять их под курсором неудобно
const TILT_SEL = '.theme, .wiz-opt, .look-card, .kpi, .cbtn, .iconopt, .opt, .orb';
let spotEl = null, tiltEl = null, pointer = null;
function clearSpot() { if (spotEl) { spotEl.style.removeProperty('--mx'); spotEl.style.removeProperty('--my'); spotEl = null; } }
function tiltReset() { if (tiltEl) { tiltEl.style.transform = ''; tiltEl.classList.remove('tilting'); tiltEl = null; } }
function pointerFrame() {
  const e = pointer; pointer = null;
  if (!e) return;
  BG.mx = e.x; BG.my = e.y;
  const lamp = MOTION.lamp && document.getElementById('lamp'); if (lamp) lamp.style.transform = `translate(${e.x}px, ${e.y}px)`;
  if (MOTION.anim === 'off') { tiltReset(); return; }
  const card = MOTION.spot ? e.target?.closest?.(SPOT_SEL) : null, lean = MOTION.tilt ? e.target?.closest?.(TILT_SEL) : null;
  if (card !== spotEl) clearSpot();
  if (lean !== tiltEl) tiltReset();
  const a = card?.getBoundingClientRect(), b = lean?.getBoundingClientRect(); // сначала прочитать всё, потом менять: иначе страница пересчитывается дважды
  if (a) { spotEl = card; card.style.setProperty('--mx', `${Math.round(e.x - a.left)}px`); card.style.setProperty('--my', `${Math.round(e.y - a.top)}px`); }
  if (b) {
    tiltEl = lean; lean.classList.add('tilting');
    const px = (e.x - b.left) / b.width - .5, py = (e.y - b.top) / b.height - .5, k = lean.classList.contains('orb') ? 10 : 7;
    lean.style.transform = `perspective(800px) rotateX(${(-py * k).toFixed(2)}deg) rotateY(${(px * k).toFixed(2)}deg) translateZ(0)`;
  }
}
if (typeof window !== 'undefined') {
  let rz = 0;
  addEventListener('resize', () => { clearTimeout(rz); rz = setTimeout(() => { resizeBg(); bgWake(); glide(); }, 120); });
  addEventListener('pointermove', (e) => { if (!pointer) requestAnimationFrame(pointerFrame); pointer = { x: e.clientX, y: e.clientY, target: e.target }; }, { passive: true });
  document.addEventListener('pointerleave', () => { BG.mx = -1; }, { passive: true });
}

/* ---- волна от нажатия ---- */
if (typeof document !== 'undefined') document.addEventListener('pointerdown', (e) => {
  if (MOTION.anim === 'off' || !MOTION.ripple) return;
  const t = e.target?.closest?.('.btn, .chip, .nav, .seg button, .opt, .wiz-opt, .cbtn, .theme, .look-card, .iconopt, .setlink, .pal-item');
  if (!t || t.disabled) return;
  const r = t.getBoundingClientRect(), d = Math.max(r.width, r.height) * 2.2;
  const rip = document.createElement('span');
  rip.className = 'ripple';
  rip.style.cssText = `width:${d}px;height:${d}px;left:${e.clientX - r.left - d / 2}px;top:${e.clientY - r.top - d / 2}px`;
  t.append(rip); setTimeout(() => rip.remove(), 700 / RATE);
});

/* ---- скользящие индикаторы: ползунок в переключателях и выделение в меню ---- */
const GLIDE = new Map();
function placeGlide(box, key, x, y, w, hh) {
  const prev = GLIDE.get(key);
  GLIDE.set(key, { x, y, w, h: hh });
  const set = (p) => { box.style.setProperty('--gx', `${p.x}px`); box.style.setProperty('--gy', `${p.y}px`); box.style.setProperty('--gw', `${p.w}px`); box.style.setProperty('--gh', `${p.h}px`); };
  if (prev && MOTION.anim !== 'off' && (prev.x !== x || prev.y !== y || prev.w !== w)) {
    box.classList.add('glide-still'); set(prev);
    void box.offsetWidth;
    box.classList.remove('glide-still');
  }
  set({ x, y, w, h: hh });
}
function glide(root = document) {
  for (const seg of root.querySelectorAll?.('.seg') ?? []) {
    const on = seg.querySelector(':scope > button.on');
    if (!on || !on.offsetWidth) { seg.classList.remove('glide'); continue; }
    const key = 'seg:' + (seg.dataset.key || [...seg.children].map((b) => b.textContent).join('|'));
    seg.classList.add('glide');
    seg.dataset.tone = on.classList.contains('direct') ? 'direct' : on.classList.contains('proxy') ? 'proxy' : '';
    placeGlide(seg, key, on.offsetLeft, on.offsetTop, on.offsetWidth, on.offsetHeight);
  }
  for (const r of root.querySelectorAll?.('input[type=range]') ?? []) rangeFill(r);
  const side = document.getElementById('side');
  const act = side?.querySelector('.nav.active');
  // меню разворачивается с анимацией ширины: выделение догоняет, когда ширина устоялась
  if (side && !side.dataset.ro && typeof ResizeObserver !== 'undefined') { side.dataset.ro = '1'; new ResizeObserver(() => glide(side)).observe(side); }
  if (side && act && act.offsetHeight) {
    let pill = side.querySelector(':scope > .pill');
    if (!pill) { pill = document.createElement('i'); pill.className = 'pill'; side.prepend(pill); }
    side.classList.add('glide');
    placeGlide(side, 'side:' + side.className.includes('open'), act.offsetLeft, act.offsetTop, act.offsetWidth, act.offsetHeight);
  } else side?.classList.remove('glide');
}

// ползунок: закрашенная часть дорожки
function rangeFill(r) {
  const min = Number(r.min || 0), max = Number(r.max || 100), v = Number(r.value);
  r.style.setProperty('--fill', `${max > min ? ((v - min) / (max - min)) * 100 : 0}%`);
}
if (typeof document !== 'undefined') document.addEventListener('input', (e) => { if (e.target?.type === 'range') rangeFill(e.target); }, true);

/* ---- живые цифры: новое значение мягко въезжает ---- */
function rollText(el, text) {
  if (!el || el.textContent === text) return;
  el.textContent = text;
  if (MOTION.anim === 'off' || !MOTION.roll) return;
  el.classList.remove('roll'); void el.offsetWidth; el.classList.add('roll');
}
