'use strict';
/* Разовые эффекты: вспышка при подключении, след за курсором, фонарик, гирлянда. Общее для окна и веб-панели.
   Холсты живут, только пока на них что-то движется: полноэкранный холст — это десятки мегабайт видеопамяти. */

const CONNECT_FX = [['burst', 'Вспышка'], ['confetti', 'Конфетти'], ['fireworks', 'Салют'], ['ring', 'Ударная волна'], ['sweep', 'Волна света'], ['shield', 'Щит'], ['bolt', 'Молнии'], ['warp', 'Гиперпрыжок'], ['stars', 'Звёзды'], ['hearts', 'Сердца'], ['none', 'Без эффекта']];
const TRAILS = [['line', 'Лента'], ['comet', 'Комета'], ['sparks', 'Искры'], ['bubbles', 'Пузыри'], ['stars', 'Звёздочки']];

/* ---- холст эффектов ---- */
let FX = null, can2d = null;
const canDraw = () => (can2d ??= !!document.createElement('canvas').getContext?.('2d'));
const fxArt = new Map();
function fxSprite(kind, color) {
  const key = kind + color; let c = fxArt.get(key);
  if (c) return c;
  if (fxArt.size > 40) fxArt.clear();
  c = document.createElement('canvas'); c.width = c.height = 48; const g = c.getContext('2d'); g.translate(24, 24);
  if (kind === 'glow') { const r = g.createRadialGradient(0, 0, 0, 0, 0, 24); r.addColorStop(0, '#fff'); r.addColorStop(.18, rgba(color, 1)); r.addColorStop(.5, rgba(color, .28)); r.addColorStop(1, rgba(color, 0)); g.fillStyle = r; g.fillRect(-24, -24, 48, 48); }
  else if (kind === 'ring') { g.strokeStyle = color; g.lineWidth = 3; g.beginPath(); g.arc(0, 0, 19, 0, TAU); g.stroke(); g.fillStyle = rgba(color, .16); g.fill(); }
  else if (kind === 'star') { g.fillStyle = color; g.beginPath(); for (let i = 0; i < 8; i++) { const a = i * Math.PI / 4, r = i % 2 ? 6 : 22; g.lineTo(Math.cos(a) * r, Math.sin(a) * r); } g.fill(); }
  else if (kind === 'heart') { g.fillStyle = color; g.beginPath(); g.moveTo(0, 19); g.bezierCurveTo(-30, -2, -18, -24, 0, -9); g.bezierCurveTo(18, -24, 30, -2, 0, 19); g.fill(); }
  fxArt.set(key, c); return c;
}
function fxCanvas() {
  if (FX) return FX;
  const cv = document.createElement('canvas'), dpr = Math.min(1.5, devicePixelRatio || 1);
  cv.id = 'fxcanvas'; cv.width = innerWidth * dpr; cv.height = innerHeight * dpr; document.body.append(cv);
  FX = { cv, g: cv.getContext('2d'), dpr, parts: [], raf: 0, last: 0 };
  return FX;
}
/* частица: x, y, скорость vx, vy (точек за 1/60 с), life и max в миллисекундах, wait — пауза, img или c — чем рисовать, s — размер,
   grav, drag, rot, vr; draw(g, доля жизни) — свой рисунок; end() — когда погасла */
function fxAdd(list) { const F = fxCanvas(); F.parts.push(...list.map((p) => ({ vx: 0, vy: 0, life: 0, wait: 0, grav: .06, drag: .985, rot: 0, vr: 0, s: 4, ...p }))); if (!F.raf) { F.last = 0; F.raf = requestAnimationFrame(fxTick); } }
function fxTick(now) {
  const F = FX; if (!F) return;
  const { g } = F, dt = Math.min(50, now - (F.last || now - 16)) * RATE, k = dt / 16.7; F.last = now;
  g.setTransform(F.dpr, 0, 0, F.dpr, 0, 0); g.globalAlpha = 1; g.clearRect(0, 0, innerWidth, innerHeight);
  const done = [];
  F.parts = F.parts.filter((p) => {
    if (p.wait > 0) { p.wait -= dt; return true; }
    p.life += dt; if (p.life >= p.max) { if (p.end) done.push(p); return false; }
    const at = p.life / p.max, slow = p.drag ** k;
    p.x += p.vx * k; p.y += p.vy * k; p.vy += p.grav * k; p.vx *= slow; p.vy *= slow; p.rot += p.vr * k;
    g.globalAlpha = Math.max(0, 1 - at * at);
    if (p.draw) { p.draw(g, at); return true; }
    g.translate(p.x, p.y); if (p.rot) g.rotate(p.rot);
    if (p.img) { const s = p.s * (p.grow ? .5 + at * p.grow : 1); g.drawImage(p.img, -s, -s, s * 2, s * 2); } else { g.fillStyle = p.c; g.fillRect(-p.s / 2, -p.s / 4, p.s, p.s / 2); }
    g.setTransform(F.dpr, 0, 0, F.dpr, 0, 0);
    return true;
  });
  for (const p of done) p.end(p);
  if (F.parts.length) F.raf = requestAnimationFrame(fxTick); else { F.cv.remove(); FX = null; }
}
const PARTY = ['#ffc247', '#e879f9', '#22d3ee', '#ff5c6c'];
const fan = (n, x, y, make) => many(n, (_, i) => { const a = Math.random() * TAU, m = make(i, a); return { x, y, vx: Math.cos(a) * m.v, vy: Math.sin(a) * m.v + (m.up ?? 0), ...m }; });

function connectFx(x, y, kind = MOTION.fx, colors) {
  if (MOTION.anim === 'off' || !kind || kind === 'none') return;
  const hex = (c, fb) => (/^#[0-9a-f]{6}$/i.test(c ?? '') ? c : fb);
  colors = (colors ?? [cssColor('--ok', '#3ddc84'), cssColor('--accent', '#5b8cff'), '#ffffff']).map((c) => hex(c, '#5b8cff'));
  const pop = (cls, css, ms, html = '') => { const e = document.createElement('i'); e.className = cls; e.style.cssText = `left:${x}px;top:${y}px;color:${colors[0]};${css}`; e.innerHTML = html; document.body.append(e); setTimeout(() => e.remove(), ms / RATE); };
  if (kind === 'ring') { for (let i = 0; i < 3; i++) pop('fx-ring', `animation-delay:${i * 140}ms;border-color:${colors[i % 2]}`, 1300 + i * 140); return; }
  if (kind === 'sweep') { pop('fx-sweep', '', 1500); pop('fx-sweep two', `color:${colors[1]};animation-delay:.16s`, 1700); return; }
  if (!canDraw()) return;
  if (kind === 'shield') { pop('fx-shield', '', 1700, iconSvg('shield', 150)); fxAdd(fan(26, x, y, (i) => ({ v: rnd(2.5, 6), wait: 520, max: rnd(500, 900), s: rnd(5, 9), img: fxSprite('glow', colors[i % 2]) }))); return; }
  if (kind === 'fireworks') {
    many(5, (_, n) => fxAdd([{ x: innerWidth * (.18 + n * .16), y: innerHeight, vy: -rnd(13, 16.5), vx: rnd(-1.2, 1.2), grav: .17, drag: 1, wait: n * 210, max: rnd(760, 980), s: 5, img: fxSprite('glow', '#ffe6a8'),
      end: (p) => { const c = [...PARTY, ...colors][n % 7]; fxAdd(fan(46, p.x, p.y, () => ({ v: rnd(2.4, 5.2), grav: .055, drag: .972, max: rnd(800, 1300), s: rnd(5, 9), img: fxSprite('glow', c) }))); } }]));
    return;
  }
  if (kind === 'warp') {
    fxAdd(many(90, (_, i) => { const a = Math.random() * TAU, v = rnd(5, 15), c = Math.cos(a), s = Math.sin(a), from = rnd(30, 90), col = i % 3 ? '#ffffff' : colors[1];
      return { x, y, wait: rnd(0, 260), max: rnd(420, 700), draw: (g, at) => { const d = from + v * at * at * 95, l = 14 + at * 130; g.strokeStyle = col; g.lineWidth = 1 + at * 1.8; g.beginPath(); g.moveTo(x + c * d, y + s * d); g.lineTo(x + c * (d + l), y + s * (d + l)); g.stroke(); } }; }));
    return;
  }
  if (kind === 'bolt') {
    fxAdd(many(7, (_, n) => { const a = n / 7 * TAU + rnd(-.3, .3), len = rnd(170, 330), pts = [[0, 0]], c = Math.cos(a), s = Math.sin(a); for (let d = 24; d < len; d += rnd(16, 32)) { const o = rnd(-17, 17); pts.push([c * d - s * o, s * d + c * o]); }
      return { x, y, wait: n % 3 * 90, max: 460, draw: (g, at) => { if (at > .3 && at < .42) return; g.lineJoin = 'round'; for (const [w, col, al] of [[7, colors[1], .25], [2, '#ffffff', 1]]) { g.globalAlpha = (1 - at) * al; g.strokeStyle = col; g.lineWidth = w; g.beginPath(); for (const [px, py] of pts) g.lineTo(x + px, y + py); g.stroke(); } } }; }));
    fxAdd(fan(24, x, y, () => ({ v: rnd(2, 6), max: rnd(300, 620), s: rnd(4, 8), img: fxSprite('glow', colors[1]) }))); return;
  }
  if (kind === 'stars' || kind === 'hearts') {
    const pal = kind === 'hearts' ? ['#ff5c8a', '#ff8fb1', colors[1]] : ['#ffd76a', '#ffffff', colors[1]];
    fxAdd(fan(34, x, y, (i) => ({ v: rnd(2, 7), up: -3.4, grav: kind === 'hearts' ? -.012 : .12, drag: .98, max: rnd(900, 1500), s: rnd(6, 15), vr: kind === 'hearts' ? 0 : rnd(-.09, .09), rot: rnd(-.3, .3), img: fxSprite(kind === 'hearts' ? 'heart' : 'star', pal[i % 3]) }))); return;
  }
  if (kind === 'confetti') { const pal = [...colors, ...PARTY]; fxAdd(fan(130, x, y, (i) => ({ v: rnd(4, 11), up: -5, grav: .18, max: rnd(1150, 2000), s: rnd(6, 10), rot: rnd(0, 6), vr: rnd(-.3, .3), c: pal[i % pal.length] }))); return; }
  fxAdd(fan(64, x, y, (i) => ({ v: rnd(2, 7.5), up: -1, max: rnd(580, 1000), s: rnd(5, 11), img: fxSprite('glow', colors[i % colors.length]) })));
}

/* ---- след за курсором ---- */
let TRAIL = null;
function setTrail(kind) {
  if (TRAIL?.kind === kind) return;
  if (TRAIL) { cancelAnimationFrame(TRAIL.raf); TRAIL.cv?.remove(); removeEventListener('pointermove', TRAIL.move); TRAIL = null; }
  if (!kind) return;
  if (!document.body) { setTimeout(() => setTrail(kind), 50); return; }
  const pts = [], T = TRAIL = { kind, cv: null, raf: 0, move: null }, dpr = Math.min(1.5, devicePixelRatio || 1), LIFE = kind === 'line' ? 420 : 700;
  let g = null, col = '#5b8cff', lx = 0, ly = 0;
  T.move = (e) => {
    const far = Math.hypot(e.clientX - lx, e.clientY - ly);
    if (kind !== 'line' && kind !== 'comet' && far < 14) return; // редкие частицы: не на каждое движение
    lx = e.clientX; ly = e.clientY;
    pts.push({ x: lx, y: ly, t: performance.now(), vx: rnd(-.5, .5), vy: kind === 'bubbles' ? rnd(-.9, -.3) : rnd(-.4, .7), s: rnd(4, 11), r: rnd(0, 6) }); if (pts.length > 40) pts.shift();
    if (T.raf) return;
    if (!T.cv) { T.cv = document.createElement('canvas'); T.cv.id = 'trail'; T.cv.width = innerWidth * dpr; T.cv.height = innerHeight * dpr; document.body.append(T.cv); g = T.cv.getContext('2d'); g.setTransform(dpr, 0, 0, dpr, 0, 0); }
    col = cssColor('--accent', '#5b8cff'); T.raf = requestAnimationFrame(frame);
  };
  function frame(now) {
    T.raf = 0; g.globalAlpha = 1; g.clearRect(0, 0, innerWidth, innerHeight);
    while (pts.length && now - pts[0].t > LIFE) pts.shift();
    if (!pts.length) { T.cv.remove(); T.cv = null; return; }
    if (kind === 'line') {
      g.strokeStyle = col; g.lineCap = 'round';
      for (let i = 1; i < pts.length; i++) { const a = 1 - (now - pts[i].t) / LIFE; g.globalAlpha = Math.max(0, a) * .55; g.lineWidth = 1 + a * 5; g.beginPath(); g.moveTo(pts[i - 1].x, pts[i - 1].y); g.lineTo(pts[i].x, pts[i].y); g.stroke(); }
    } else for (const p of pts) {
      const a = 1 - (now - p.t) / LIFE; if (a <= 0) continue;
      g.globalAlpha = a * (kind === 'comet' ? .5 : .85);
      if (kind === 'comet') { const s = 4 + a * 15; g.drawImage(fxSprite('glow', col), p.x - s, p.y - s, s * 2, s * 2); continue; }
      p.x += p.vx; p.y += p.vy; const s = p.s * (kind === 'bubbles' ? 1.25 - a * .5 : a);
      if (kind === 'stars') { g.save(); g.translate(p.x, p.y); g.rotate(p.r + a * 2); g.drawImage(fxSprite('star', col), -s, -s, s * 2, s * 2); g.restore(); } else g.drawImage(fxSprite(kind === 'bubbles' ? 'ring' : 'glow', col), p.x - s, p.y - s, s * 2, s * 2);
    }
    T.raf = requestAnimationFrame(frame);
  }
  addEventListener('pointermove', T.move, { passive: true });
}

/* ---- фонарик и гирлянда: обычные элементы, двигает и зажигает их видеокарта ---- */
function setLamp(on) {
  let el = document.getElementById('lamp');
  if (!on || !document.body) { el?.remove(); return; }
  if (!el) { el = document.createElement('div'); el.id = 'lamp'; document.body.prepend(el); }
}
function setGarland(on) {
  let el = document.getElementById('garland');
  if (!on || !document.body) { el?.remove(); return; }
  if (el) return;
  el = document.createElement('div'); el.id = 'garland'; el.setAttribute('aria-hidden', 'true');
  el.innerHTML = Array.from({ length: 9 }, (_, i) => `<span><b class="g${i % 4}"></b><b class="g${(i + 1) % 4}"></b><b class="g${(i + 2) % 4}"></b></span>`).join('');
  document.body.append(el);
}
