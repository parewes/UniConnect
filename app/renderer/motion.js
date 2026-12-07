'use strict';
/* Движение и живой фон: общее для окна (app.js) и веб-панели (web.js).
   Всё настраивается в «Оформление → Анимации»: уровень, скорость, характер движения, переходы,
   живой фон, подсветка под курсором, наклон карточек, волна от нажатия, эффект при подключении. */

const MOTION_DEFAULTS = { anim: 'normal', animSpeed: 1, ease: 'spring', pageFx: 'rise', bgAnim: 'aurora', bgDensity: 1,
  spot: true, tilt: false, ripple: true, fx: 'burst', roll: true, iconStyle: 'duo', iconAnim: true, glass: false,
  // эффекты: сила свечения, размытие стекла, размер кнопки, блики, зерно, виньетка, светящиеся края карточек, хвост за курсором
  glow: 1, blur: 22, orbScale: 1, shine: false, grain: false, vignette: false, edges: false, trail: false, perf: '' };

// готовые наборы эффектов
const FX_PRESETS = [
  ['clean', 'Чисто', 'sparkles', { glow: 0.6, blur: 14, shine: false, grain: false, vignette: false, edges: false, trail: false, glass: false }],
  ['cinema', 'Кино', 'film', { glow: 1, blur: 22, shine: false, grain: true, vignette: true, edges: false, trail: false, glass: false }],
  ['neon', 'Неон', 'bolt', { glow: 1.8, blur: 22, shine: true, grain: false, vignette: true, edges: true, trail: true, glass: false }],
  ['glass', 'Стекло', 'layers', { glow: 1.1, blur: 32, shine: true, grain: false, vignette: false, edges: false, trail: false, glass: true }],
  ['space', 'Космос', 'star', { glow: 1.5, blur: 26, shine: true, grain: true, vignette: true, edges: true, trail: true, glass: true }],
];

// производительность компьютера → сколько эффектов можно себе позволить
const PERF_TIERS = [
  ['low', 'Слабый', 'Офисный ноутбук, старый ПК, работа от батареи', 'leaf',
    { anim: 'calm', animSpeed: 1.2, pageFx: 'fade', bgAnim: 'none', bgDensity: 0.4, spot: false, tilt: false, ripple: false, fx: 'none', roll: false, iconAnim: false, glass: false,
      glow: 0.5, blur: 0, shine: false, grain: false, vignette: false, edges: false, trail: false, powerAnim: 'none' },
    ['Без живого фона и размытия', 'Спокойные короткие анимации', 'Меньше нагрузка на процессор и батарею']],
  ['mid', 'Средний', 'Обычный ноутбук или ПК последних лет', 'gauge',
    { anim: 'normal', animSpeed: 1, pageFx: 'rise', bgAnim: 'aurora', bgDensity: 0.7, spot: true, tilt: false, ripple: true, fx: 'burst', roll: true, iconAnim: true, glass: false,
      glow: 1, blur: 18, shine: false, grain: false, vignette: false, edges: false, trail: false, powerAnim: 'orbit' },
    ['Живой фон «Сияние»', 'Плавные пружинные анимации', 'Подсветка под курсором и вспышка при подключении']],
  ['high', 'Мощный', 'Игровой ПК или свежий ноутбук с хорошей видеокартой', 'rocket',
    { anim: 'rich', animSpeed: 1, pageFx: 'blur', bgAnim: 'net', bgDensity: 1.2, spot: true, tilt: true, ripple: true, fx: 'confetti', roll: true, iconAnim: true, glass: true,
      glow: 1.5, blur: 28, shine: true, grain: false, vignette: true, edges: true, trail: true, powerAnim: 'aura' },
    ['Стекло, блики и светящиеся края', 'Созвездие на фоне и хвост за курсором', 'Максимум анимаций и эффектов']],
];

// подсказка по железу: ядра процессора и память (Chromium отдаёт округлённо)
function perfGuess() {
  const cores = navigator.hardwareConcurrency || 4, mem = navigator.deviceMemory || 8;
  const tier = cores <= 4 || mem <= 4 ? 'low' : cores <= 8 && mem <= 8 ? 'mid' : 'high';
  return { tier, cores, mem };
}

const ANIM_LEVELS = [['off', 'Выкл'], ['calm', 'Спокойно'], ['normal', 'Обычно'], ['rich', 'Максимум']];
const EASE_NAMES = [['spring', 'Пружина'], ['bouncy', 'Упругая'], ['smooth', 'Плавная'], ['snappy', 'Чёткая']];
const PAGE_FX = [['rise', 'Всплытие'], ['fade', 'Растворение'], ['slide', 'Сдвиг'], ['zoom', 'Приближение'], ['blur', 'Фокус'], ['flip', 'Переворот'], ['none', 'Без перехода']];
const BG_ANIMS = [['aurora', 'Сияние'], ['net', 'Созвездие'], ['stars', 'Звёзды'], ['waves', 'Волны'], ['bokeh', 'Боке'], ['grid', 'Ретро-сетка'], ['rain', 'Код'], ['none', 'Без фона']];
const CONNECT_FX = [['burst', 'Вспышка'], ['confetti', 'Конфетти'], ['ring', 'Ударная волна'], ['none', 'Без эффекта']];
const POWER_ANIMS = [['orbit', 'Орбиты', 'chain'], ['pulse', 'Сонар', 'wifi'], ['radar', 'Радар', 'gauge'], ['aura', 'Аура', 'sparkles'], ['spark', 'Искры', 'spark'],
  ['ripple', 'Круги на воде', 'wave'], ['none', 'Без анимации', 'x']];
const ICON_STYLES = [['duo', 'Двухтонные'], ['line', 'Контурные'], ['bold', 'Жирные'], ['glow', 'Светящиеся']];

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
  EASES ??= { spring: springEase(0.68), bouncy: springEase(0.48), smooth: 'cubic-bezier(.22, 1, .36, 1)', snappy: 'cubic-bezier(.3, .9, .15, 1)' };
  try { if (!CSS.supports('transition-timing-function', EASES.spring)) { EASES.spring = 'cubic-bezier(.34, 1.4, .64, 1)'; EASES.bouncy = 'cubic-bezier(.34, 1.8, .64, 1)'; } } catch { /* старый движок */ }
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
  if (RATE === 1) return;
  const t = e.target;
  if (!t?.getAnimations) return;
  for (const a of t.getAnimations({ subtree: true })) if (a.playbackRate !== RATE) a.playbackRate = RATE;
}
if (typeof document !== 'undefined') {
  document.addEventListener('animationstart', rateFix, true);
  document.addEventListener('transitionrun', rateFix, true);
}

let MOTION = { ...MOTION_DEFAULTS };
const motionOn = () => MOTION.anim !== 'off';
function applyMotion(t) {
  const m = motionCfg(t);
  MOTION = m;
  const root = document.documentElement;
  root.dataset.anim = m.anim;
  root.dataset.perf = t?.perf || ''; // профиль «Слабый / Средний / Мощный» — по нему perf.css убирает размытие и бесконечные украшения
  root.dataset.motion = m.anim === 'off' ? 'off' : 'on';
  root.dataset.pagefx = m.pageFx;
  root.dataset.spot = m.spot && m.anim !== 'off' ? 'on' : 'off';
  root.dataset.icons = m.iconStyle;
  root.dataset.iconanim = m.iconAnim && m.anim !== 'off' ? 'on' : 'off';
  root.dataset.glass = m.glass ? 'on' : 'off';
  const fxOn = m.anim !== 'off';
  root.style.setProperty('--fx-glow', String(Math.max(0, Math.min(2.5, Number(m.glow) || 0))));
  root.style.setProperty('--fx-blur', `${Math.max(0, Math.min(40, Number(m.blur) || 0))}px`);
  root.style.setProperty('--orb-scale', String(Math.max(0.75, Math.min(1.35, Number(m.orbScale) || 1))));
  root.dataset.shine = m.shine && fxOn ? 'on' : 'off';
  root.dataset.grain = m.grain ? 'on' : 'off';
  root.dataset.vignette = m.vignette ? 'on' : 'off';
  root.dataset.edges = m.edges && fxOn ? 'on' : 'off';
  setTrail(m.trail && fxOn);
  root.style.setProperty('--ease', easeOf(m.ease));
  root.style.setProperty('--icon-w', String((typeof ICON_W !== 'undefined' && ICON_W[m.iconStyle]) || 1.75));
  RATE = m.anim === 'off' ? 1 : Math.max(0.25, Math.min(3, Number(m.animSpeed) || 1));
  root.style.setProperty('--rate', String(RATE));
  setBackground(m.anim === 'off' ? (m.bgAnim === 'aurora' ? 'aurora' : 'none') : m.bgAnim, m);
  if (!m.spot) clearSpot();
}

/* ---- живой фон ---- */
const BG = { kind: '', cv: null, g: null, raf: 0, items: [], w: 0, h: 0, dpr: 1, last: 0, t0: 0, accent: '#5b8cff', text: '#ffffff', mx: -1, my: -1, density: 1, still: false };
function cssColor(name, fb) {
  const v = getComputedStyle(document.documentElement).getPropertyValue(name).trim();
  return /^#[0-9a-f]{6}$/i.test(v) ? v : fb;
}
const rgba = (hex, a) => { const n = parseInt(hex.slice(1), 16); return `rgba(${n >> 16},${(n >> 8) & 255},${n & 255},${a})`; };
function bgColors() { BG.accent = cssColor('--accent', '#5b8cff'); BG.text = cssColor('--text', '#e8eaf0'); BG.light = (() => { const n = parseInt(cssColor('--bg', '#000000').slice(1), 16); return (0.299 * (n >> 16) + 0.587 * ((n >> 8) & 255) + 0.114 * (n & 255)) > 150; })(); }

function setBackground(kind, m = MOTION) {
  if (!document.body) { setTimeout(() => setBackground(kind, m), 30); return; }
  let blobs = document.getElementById('bg');
  if (!blobs) { blobs = document.createElement('div'); blobs.id = 'bg'; blobs.innerHTML = '<i></i><i></i><i></i>'; document.body.prepend(blobs); }
  blobs.style.display = kind === 'aurora' ? '' : 'none';
  bgColors();
  const dens = Number(m.bgDensity) || 1, still = m.anim === 'off';
  const canvasKind = ['net', 'stars', 'waves', 'bokeh', 'grid', 'rain'].includes(kind) ? kind : '';
  if (canvasKind === BG.kind && BG.cv) { // тот же фон: только цвета, а частицы не перескакивают
    if (dens !== BG.density) { BG.density = dens; seed(); }
    if (still !== BG.still) { BG.still = still; BG.last = 0; }
    return;
  }
  BG.density = dens; BG.still = still; BG.last = 0;
  BG.kind = canvasKind;
  cancelAnimationFrame(BG.raf);
  if (!canvasKind) { BG.cv?.remove(); BG.cv = null; return; }
  if (!BG.cv) {
    BG.cv = document.createElement('canvas');
    BG.cv.id = 'bgcanvas';
    BG.g = BG.cv.getContext('2d');
    document.body.prepend(BG.cv);
  }
  resizeBg(); seed();
  BG.t0 = performance.now();
  BG.raf = requestAnimationFrame(tickBg);
}
function resizeBg() {
  if (!BG.cv) return;
  BG.dpr = Math.min(2, window.devicePixelRatio || 1);
  BG.w = innerWidth; BG.h = innerHeight;
  BG.cv.width = Math.round(BG.w * BG.dpr); BG.cv.height = Math.round(BG.h * BG.dpr);
  BG.g.setTransform(BG.dpr, 0, 0, BG.dpr, 0, 0);
}
const rnd = (a, b) => a + Math.random() * (b - a);
function seed() {
  const area = (BG.w * BG.h) / (1280 * 800), d = BG.density;
  const n = (base) => Math.max(8, Math.round(base * area * d));
  BG.items = [];
  if (BG.kind === 'net') for (let i = 0; i < n(70); i++) BG.items.push({ x: rnd(0, BG.w), y: rnd(0, BG.h), vx: rnd(-.25, .25), vy: rnd(-.25, .25), r: rnd(1, 2.2) });
  if (BG.kind === 'stars') for (let i = 0; i < n(220); i++) BG.items.push({ x: rnd(-1, 1), y: rnd(-1, 1), z: rnd(.05, 1), tw: rnd(0, 6.28), tint: Math.random() < .18 });
  if (BG.kind === 'bokeh') for (let i = 0; i < n(26); i++) BG.items.push({ x: rnd(0, BG.w), y: rnd(0, BG.h), r: rnd(18, 90), vy: rnd(-.35, -.08), vx: rnd(-.12, .12), a: rnd(.04, .14), hue: Math.random() < .5 });
  if (BG.kind === 'rain') { const cols = Math.ceil(BG.w / 18); for (let i = 0; i < cols; i++) BG.items.push({ x: i * 18, y: rnd(-BG.h, 0), v: rnd(1.2, 3.4), len: Math.round(rnd(6, 22)) }); }
}
const GLYPHS = 'アイウエオカキクケコサシスセソタチツテトナニヌネノ0123456789ABCDEF<>/{}';
function tickBg(now) {
  if (!BG.cv) return;
  BG.raf = requestAnimationFrame(tickBg);
  if (document.hidden || document.documentElement.dataset.idle === 'on') return; // окно не видно или без фокуса — не рисуем
  // 30 кадров в секунду хватает фону; на слабом профиле и при экономии — 20, процессор и батарея отдыхают
  const lite = document.documentElement.dataset.perf === 'low' || document.documentElement.dataset.saver === 'on';
  if (now - BG.last < (lite ? 50 : 33) && !BG.still) return;
  if (BG.still && BG.last) return; // анимации выключены — рисуем один кадр
  const dt = Math.min(50, now - (BG.last || now)) * RATE;
  BG.last = now;
  const g = BG.g, W = BG.w, H = BG.h, t = (now - BG.t0) / 1000 * RATE;
  g.clearRect(0, 0, W, H);
  const acc = BG.accent, txt = BG.text, k = BG.light ? 1.6 : 1;
  if (BG.kind === 'net') {
    const P = BG.items, link = 150 * Math.sqrt(BG.density);
    for (const p of P) { p.x += p.vx * dt * .06; p.y += p.vy * dt * .06; if (p.x < 0 || p.x > W) p.vx *= -1; if (p.y < 0 || p.y > H) p.vy *= -1; }
    g.lineWidth = 1;
    for (let i = 0; i < P.length; i++) {
      for (let j = i + 1; j < P.length; j++) {
        const dx = P[i].x - P[j].x, dy = P[i].y - P[j].y, d = dx * dx + dy * dy;
        if (d < link * link) { g.strokeStyle = rgba(acc, (1 - Math.sqrt(d) / link) * .28 * k); g.beginPath(); g.moveTo(P[i].x, P[i].y); g.lineTo(P[j].x, P[j].y); g.stroke(); }
      }
      if (BG.mx >= 0) { const dx = P[i].x - BG.mx, dy = P[i].y - BG.my, d = Math.sqrt(dx * dx + dy * dy); if (d < link * 1.3) { g.strokeStyle = rgba(acc, (1 - d / (link * 1.3)) * .5 * k); g.beginPath(); g.moveTo(P[i].x, P[i].y); g.lineTo(BG.mx, BG.my); g.stroke(); } }
    }
    g.fillStyle = rgba(acc, .7);
    for (const p of P) { g.beginPath(); g.arc(p.x, p.y, p.r, 0, 6.29); g.fill(); }
  } else if (BG.kind === 'stars') {
    const cx = W / 2, cy = H / 2;
    for (const s of BG.items) {
      s.z -= .00018 * dt; if (s.z <= .03) { s.z = 1; s.x = rnd(-1, 1); s.y = rnd(-1, 1); }
      const x = cx + s.x / s.z * cx * .9, y = cy + s.y / s.z * cy * .9;
      if (x < 0 || x > W || y < 0 || y > H) { s.z = 1; continue; }
      const r = Math.max(.4, (1 - s.z) * 2.2), a = Math.min(1, (1 - s.z) * 1.4) * (.6 + .4 * Math.sin(t * 2 + s.tw));
      g.fillStyle = s.tint ? rgba(acc, a) : rgba(BG.light ? '#334155' : txt, a * .85);
      g.beginPath(); g.arc(x, y, r, 0, 6.29); g.fill();
    }
  } else if (BG.kind === 'waves') {
    for (let l = 0; l < 4; l++) {
      const amp = 22 + l * 10, base = H * (.62 + l * .09), sp = .5 + l * .22, len = 380 + l * 120;
      const grad = g.createLinearGradient(0, base - amp, 0, H);
      grad.addColorStop(0, rgba(acc, (.10 - l * .016) * k)); grad.addColorStop(1, rgba(acc, 0));
      g.fillStyle = grad; g.beginPath(); g.moveTo(0, H);
      for (let x = 0; x <= W + 20; x += 20) g.lineTo(x, base + Math.sin(x / len * 6.28 + t * sp + l) * amp + Math.sin(x / (len * .43) - t * sp * 1.3) * amp * .35);
      g.lineTo(W, H); g.closePath(); g.fill();
    }
  } else if (BG.kind === 'bokeh') {
    for (const b of BG.items) {
      b.y += b.vy * dt * .06; b.x += b.vx * dt * .06 + Math.sin(t + b.r) * .05;
      if (b.y < -b.r) { b.y = H + b.r; b.x = rnd(0, W); }
      const grad = g.createRadialGradient(b.x, b.y, 0, b.x, b.y, b.r);
      const col = b.hue ? acc : '#8b5cf6';
      grad.addColorStop(0, rgba(col, b.a * k)); grad.addColorStop(.7, rgba(col, b.a * .5 * k)); grad.addColorStop(1, rgba(col, 0));
      g.fillStyle = grad; g.beginPath(); g.arc(b.x, b.y, b.r, 0, 6.29); g.fill();
    }
  } else if (BG.kind === 'grid') {
    const hor = H * .58, sp = (t * 40) % 40;
    const glow = g.createLinearGradient(0, hor - 140, 0, hor + 10);
    glow.addColorStop(0, rgba(acc, 0)); glow.addColorStop(1, rgba(acc, .16 * k));
    g.fillStyle = glow; g.fillRect(0, hor - 140, W, 150);
    g.strokeStyle = rgba(acc, .26 * k); g.lineWidth = 1;
    for (let i = 0; i < 26; i++) { // поперечные линии уходят к горизонту
      const z = (i * 40 + 40 - sp) / 1040, y = hor + (H - hor) * Math.pow(z, 2.2);
      if (y <= hor) continue;
      g.globalAlpha = Math.min(1, z * 1.6); g.beginPath(); g.moveTo(0, y); g.lineTo(W, y); g.stroke();
    }
    g.globalAlpha = 1;
    for (let i = -24; i <= 24; i++) { const x0 = W / 2 + i * 26; g.beginPath(); g.moveTo(x0, hor); g.lineTo(W / 2 + i * W * .16, H); g.stroke(); }
  } else if (BG.kind === 'rain') {
    g.font = '15px Consolas, monospace';
    for (const c of BG.items) {
      c.y += c.v * dt * .06;
      if (c.y - c.len * 18 > H) { c.y = rnd(-200, 0); c.v = rnd(1.2, 3.4); }
      for (let j = 0; j < c.len; j++) {
        const y = c.y - j * 18;
        if (y < -18 || y > H) continue;
        g.fillStyle = rgba(acc, (j === 0 ? .55 : (1 - j / c.len) * .22) * k);
        g.fillText(GLYPHS[(Math.floor(t * 6 + c.x + j * 7)) % GLYPHS.length], c.x, y);
      }
    }
  }
}
if (typeof window !== 'undefined') {
  let rz = 0;
  addEventListener('resize', () => { clearTimeout(rz); rz = setTimeout(() => { resizeBg(); if (BG.kind) { seed(); BG.last = 0; } glide(); }, 120); });
  addEventListener('pointermove', (e) => { BG.mx = e.clientX; BG.my = e.clientY; spotMove(e); tiltMove(e); }, { passive: true });
  document.addEventListener('pointerleave', () => { BG.mx = -1; }, { passive: true });
}

/* ---- подсветка под курсором и наклон карточек ---- */
const SPOT_SEL = '.card, .panel, .stat, .set-tile, .subcard, .wiz-opt, .theme, .opt, .look-card, .kpi, .cbtn, .prof, .wp-card';
let spotEl = null;
function clearSpot() { if (spotEl) { spotEl.style.removeProperty('--mx'); spotEl.style.removeProperty('--my'); spotEl = null; } }
function spotMove(e) {
  if (MOTION.anim === 'off' || !MOTION.spot) return;
  const el = e.target?.closest?.(SPOT_SEL);
  if (el !== spotEl) clearSpot();
  if (!el) return;
  spotEl = el;
  const r = el.getBoundingClientRect();
  el.style.setProperty('--mx', `${e.clientX - r.left}px`);
  el.style.setProperty('--my', `${e.clientY - r.top}px`);
}
// наборы маршрутизации — это строки с тумблером и списком: наклонять их под курсором неудобно
const TILT_SEL = '.theme, .wiz-opt, .look-card, .kpi, .cbtn, .iconopt, .opt, .orb';
let tiltEl = null;
function tiltReset() { if (tiltEl) { tiltEl.style.transform = ''; tiltEl.classList.remove('tilting'); tiltEl = null; } }
function tiltMove(e) {
  if (MOTION.anim === 'off' || !MOTION.tilt) { if (tiltEl) tiltReset(); return; }
  const el = e.target?.closest?.(TILT_SEL);
  if (el !== tiltEl) tiltReset();
  if (!el) return;
  tiltEl = el; el.classList.add('tilting');
  const r = el.getBoundingClientRect(), px = (e.clientX - r.left) / r.width - .5, py = (e.clientY - r.top) / r.height - .5;
  const k = el.classList.contains('orb') ? 10 : 7;
  el.style.transform = `perspective(800px) rotateX(${(-py * k).toFixed(2)}deg) rotateY(${(px * k).toFixed(2)}deg) translateZ(0)`;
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

/* ---- эффект при подключении ---- */
let FX = null;
function fxCanvas() {
  if (FX) return FX;
  const cv = document.createElement('canvas');
  cv.id = 'fxcanvas';
  document.body.append(cv);
  FX = { cv, g: cv.getContext('2d'), parts: [], raf: 0 };
  return FX;
}
function connectFx(x, y, kind = MOTION.fx, colors) {
  if (MOTION.anim === 'off' || !kind || kind === 'none') return;
  colors ??= [cssColor('--ok', '#3ddc84'), cssColor('--accent', '#5b8cff'), '#ffffff'];
  if (kind === 'ring') {
    for (let i = 0; i < 3; i++) {
      const r = document.createElement('i');
      r.className = 'fx-ring';
      r.style.cssText = `left:${x}px;top:${y}px;animation-delay:${i * 140}ms;border-color:${colors[i % 2]}`;
      document.body.append(r); setTimeout(() => r.remove(), (1300 + i * 140) / RATE);
    }
    return;
  }
  const F = fxCanvas(), dpr = Math.min(2, devicePixelRatio || 1);
  F.cv.width = innerWidth * dpr; F.cv.height = innerHeight * dpr; F.g.setTransform(dpr, 0, 0, dpr, 0, 0);
  const n = kind === 'confetti' ? 150 : 70;
  const pal = kind === 'confetti' ? [...colors, '#ffc247', '#e879f9', '#22d3ee', '#ff5c6c'] : colors;
  for (let i = 0; i < n; i++) {
    const a = Math.random() * 6.283, sp = kind === 'confetti' ? rnd(4, 11) : rnd(2, 7.5);
    F.parts.push({ x, y, vx: Math.cos(a) * sp, vy: Math.sin(a) * sp - (kind === 'confetti' ? 5 : 1), life: 0, max: kind === 'confetti' ? rnd(70, 120) : rnd(35, 60),
      c: pal[i % pal.length], s: kind === 'confetti' ? rnd(5, 9) : rnd(1.5, 3.2), rot: rnd(0, 6), vr: rnd(-.3, .3), k: kind });
  }
  if (!F.raf) F.raf = requestAnimationFrame(fxTick);
}
function fxTick() {
  const F = FX, g = F.g;
  g.clearRect(0, 0, innerWidth, innerHeight);
  F.parts = F.parts.filter((p) => p.life < p.max);
  for (const p of F.parts) {
    p.life += RATE; p.x += p.vx * RATE; p.y += p.vy * RATE;
    p.vy += (p.k === 'confetti' ? .18 : .06) * RATE; p.vx *= .985; p.vy *= .985; p.rot += p.vr;
    const a = 1 - p.life / p.max;
    g.globalAlpha = Math.max(0, a);
    g.fillStyle = p.c;
    if (p.k === 'confetti') { g.save(); g.translate(p.x, p.y); g.rotate(p.rot); g.fillRect(-p.s / 2, -p.s / 4, p.s, p.s / 2); g.restore(); }
    else { g.shadowBlur = 12; g.shadowColor = p.c; g.beginPath(); g.arc(p.x, p.y, p.s * (0.6 + a * .6), 0, 6.29); g.fill(); g.shadowBlur = 0; }
  }
  g.globalAlpha = 1;
  F.raf = F.parts.length ? requestAnimationFrame(fxTick) : 0;
  if (!F.raf) g.clearRect(0, 0, innerWidth, innerHeight);
}


/* ---- хвост за курсором ---- */
let TRAIL = null;
function setTrail(on) {
  if (!on) { if (TRAIL) { cancelAnimationFrame(TRAIL.raf); TRAIL.cv.remove(); removeEventListener('pointermove', TRAIL.move); TRAIL = null; } return; }
  if (TRAIL || !document.body) { if (!document.body) setTimeout(() => setTrail(on), 50); return; }
  const cv = document.createElement('canvas');
  cv.id = 'trail';
  document.body.appendChild(cv);
  const g = cv.getContext('2d');
  const pts = [];
  const T = { cv, raf: 0, move: (e) => { pts.push({ x: e.clientX, y: e.clientY, t: performance.now() }); if (pts.length > 40) pts.shift(); if (!T.raf) T.raf = requestAnimationFrame(frame); } };
  const fit = () => { const d = devicePixelRatio || 1; cv.width = innerWidth * d; cv.height = innerHeight * d; g.setTransform(d, 0, 0, d, 0, 0); };
  fit();
  addEventListener('resize', fit);
  function frame(now) {
    T.raf = 0;
    g.clearRect(0, 0, innerWidth, innerHeight);
    while (pts.length && now - pts[0].t > 420) pts.shift();
    if (!pts.length) return;
    const acc = cssColor('--accent', '#5b8cff');
    for (let i = 1; i < pts.length; i++) {
      const a = 1 - (now - pts[i].t) / 420;
      g.strokeStyle = rgba(acc, Math.max(0, a) * 0.55);
      g.lineWidth = 1 + a * 5;
      g.lineCap = 'round';
      g.beginPath(); g.moveTo(pts[i - 1].x, pts[i - 1].y); g.lineTo(pts[i].x, pts[i].y); g.stroke();
    }
    T.raf = requestAnimationFrame(frame);
  }
  addEventListener('pointermove', T.move, { passive: true });
  TRAIL = T;
}
