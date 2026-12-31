'use strict';
/* Живой фон: один canvas под интерфейсом, общий для окна и веб-панели. Чтобы красота почти ничего не стоила:
   — кадры идут по таймеру (20, 30 или 60 в секунду), а не с частотой монитора; окно без фокуса не рисует ничего;
   — свечение, пятна, буквы и неподвижные части нарисованы один раз (art), в кадре они только копируются;
   — мягкие фоны рисуются в уменьшенном размере и растягиваются;
   — если кадры выходят дороже положенного, частиц становится меньше само (BG.q). */

const BG_ANIMS = [['aurora', 'Сияние'], ['mesh', 'Перелив'], ['ribbons', 'Полярное сияние'], ['net', 'Созвездие'], ['flow', 'Потоки данных'], ['stars', 'Звёзды'], ['warp', 'Гиперпрыжок'],
  ['meteors', 'Звездопад'], ['waves', 'Волны'], ['bubbles', 'Пузыри'], ['bokeh', 'Боке'], ['flies', 'Светлячки'], ['snow', 'Снег'], ['drizzle', 'Дождь'], ['embers', 'Искры костра'], ['petals', 'Лепестки'],
  ['hex', 'Соты'], ['topo', 'Линии высот'], ['grid', 'Ретро-сетка'], ['rain', 'Код'], ['none', 'Без фона']];
const BG_SPEEDS = [['eco', '20 кадров'], ['normal', '30 кадров'], ['smooth', '60 кадров']], BG_FPS = { eco: 20, normal: 30, smooth: 60 };

const rnd = (a, b) => a + Math.random() * (b - a), many = (n, make) => Array.from({ length: n }, make), TAU = Math.PI * 2;
const rgba = (hex, a) => { const n = parseInt(hex.slice(1), 16); return `rgba(${n >> 16},${(n >> 8) & 255},${n & 255},${a})`; };
function cssColor(name, fb) {
  const v = getComputedStyle(document.documentElement).getPropertyValue(name).trim();
  return /^#[0-9a-f]{6}$/i.test(v) ? v : fb;
}

/* ---- нарисованное один раз ---- */
function art(B, key, w, h, paint) {
  let c = B.art.get(key);
  if (!c) { c = document.createElement('canvas'); c.width = Math.max(1, Math.ceil(w)); c.height = Math.max(1, Math.ceil(h)); paint(c.getContext('2d'), w, h); B.art.set(key, c); }
  return c;
}
// мягкое пятно: hard — доля плотной середины
const glowArt = (B, color, hard = 0) => art(B, `glow${color}${hard}`, 96, 96, (g) => {
  const r = g.createRadialGradient(48, 48, 0, 48, 48, 48);
  r.addColorStop(0, rgba(color, 1)); if (hard) r.addColorStop(hard, rgba(color, .95)); r.addColorStop(hard + (1 - hard) * .45, rgba(color, .32)); r.addColorStop(1, rgba(color, 0));
  g.fillStyle = r; g.fillRect(0, 0, 96, 96);
});
const spot = (g, img, x, y, r, a) => { g.globalAlpha = a > 1 ? 1 : a; g.drawImage(img, x - r, y - r, r * 2, r * 2); };
// линии одной яркости рисуются одним росчерком: lines[ступень] = [x1, y1, x2, y2, …]
function strokes(g, lines, alpha) {
  lines.forEach((L, k) => {
    if (!L.length) return;
    g.globalAlpha = alpha(k); g.beginPath();
    for (let i = 0; i < L.length; i += 4) { g.moveTo(L[i], L[i + 1]); g.lineTo(L[i + 2], L[i + 3]); }
    g.stroke();
  });
}
const GLYPHS = 'アイウエオカキクケコサシスセソタチツテトナニヌネノ0123456789ABCDEF<>/{}';

/* seed(B, n) → частицы, n(сколько) учитывает размер окна и плотность; draw(B, t, dt): t — секунды, dt — миллисекунды.
   scale — во сколько раз меньше рисовать, fps — потолок для медленных фонов, free — плотность ни на что не влияет. */
const BACKDROPS = {
  mesh: { scale: .125, fps: 20, free: true, draw(B, t) {
    const { g, w, h } = B, big = Math.max(w, h);
    [[B.accent, .16, .1, .23, .5], [B.accent2, .82, .2, .19, .56], [B.accent, .74, .95, .27, .5], [B.accent2, .2, .9, .21, .44], ['#22d3ee', .5, .45, .16, .3]].forEach(([c, x, y, sp, r], i) =>
      spot(g, glowArt(B, c), w * (x + .14 * Math.sin(t * sp + i * 1.7)), h * (y + .16 * Math.cos(t * sp * .8 + i)), big * r, (i === 4 ? .1 : .24) * B.k));
  } },
  ribbons: { scale: .25, fps: 24, free: true, draw(B, t) {
    const { g, w, h } = B, step = 8;
    [[B.accent, .1, .5, .30], [B.accent2, .2, .42, .24], ['#22d3ee', .04, .36, .15]].forEach(([c, top, tall, a], l) => {
      const strip = art(B, 'strip' + c, 1, 128, (q) => { const s = q.createLinearGradient(0, 0, 0, 128); s.addColorStop(0, rgba(c, 0)); s.addColorStop(.62, rgba(c, 1)); s.addColorStop(.78, rgba(c, .55)); s.addColorStop(1, rgba(c, 0)); q.fillStyle = s; q.fillRect(0, 0, 1, 128); });
      for (let x = 0; x < w; x += step) {
        const u = x / w * 6.3, y = h * (top + .1 * Math.sin(u * .9 + t * .22 + l * 2) + .05 * Math.sin(u * 2.3 - t * .35 + l)), v = .55 + .45 * Math.sin(u * 3.1 + t * .6 + l * 1.3) * Math.sin(u * 1.2 - t * .27);
        g.globalAlpha = a * v * B.k; g.drawImage(strip, x, y, step + 1, h * tall * (.7 + .3 * v));
      }
    });
  } },
  net: { seed: (B, n) => many(n(70), () => ({ x: rnd(0, B.w), y: rnd(0, B.h), vx: rnd(-.25, .25), vy: rnd(-.25, .25), r: rnd(1, 2.2) })), draw(B, t, dt) {
    const { g, items: P, w, h } = B, link = 150 * Math.sqrt(B.density), cut = link * link, lines = [[], [], [], [], []], near = [[], [], []];
    for (const p of P) { p.x += p.vx * dt * .06; p.y += p.vy * dt * .06; if (p.x < 0 || p.x > w) p.vx = Math.abs(p.vx) * (p.x < 0 ? 1 : -1); if (p.y < 0 || p.y > h) p.vy = Math.abs(p.vy) * (p.y < 0 ? 1 : -1); }
    P.sort((a, b) => a.x - b.x); // дальше по списку точки только правее: лишние пары не считаются
    for (let i = 0; i < P.length; i++) {
      const a = P[i];
      for (let j = i + 1; j < P.length && P[j].x - a.x < link; j++) {
        const dx = P[j].x - a.x, dy = P[j].y - a.y, d = dx * dx + dy * dy;
        if (d < cut) lines[Math.min(4, (1 - Math.sqrt(d) / link) * 5 | 0)].push(a.x, a.y, P[j].x, P[j].y);
      }
      if (B.mx >= 0) { const d = Math.hypot(a.x - B.mx, a.y - B.my) / (link * 1.3); if (d < 1) near[Math.min(2, (1 - d) * 3 | 0)].push(a.x, a.y, B.mx, B.my); }
    }
    g.lineWidth = 1; g.strokeStyle = B.accent;
    strokes(g, lines, (k) => (k + .5) / 5 * .28 * B.k); strokes(g, near, (k) => (k + .5) / 3 * .5 * B.k);
    g.globalAlpha = .7; g.fillStyle = B.accent; g.beginPath();
    for (const p of P) { g.moveTo(p.x + p.r, p.y); g.arc(p.x, p.y, p.r, 0, TAU); }
    g.fill();
  } },
  flow: { fps: 30, seed(B, n) { // дорожки идут по клеткам, как на плате; по ним бегут огоньки
    const c = 34; B.art.delete('board');
    return many(n(24), () => {
      const p = [[Math.round(rnd(-1, B.w / c)) * c, Math.round(rnd(0, B.h / c)) * c]]; let len = 0;
      for (let i = 0; i < 5; i++) {
        const [x, y] = p[i], turn = i % 2, d = Math.round(rnd(2, turn ? 4 : 8)) * c * (turn && Math.random() < .5 ? -1 : 1);
        p.push(turn ? [x + Math.abs(d), y + d] : [x + d, y]); len += turn ? Math.abs(d) * 1.414 : d;
      }
      return { p, len, at: rnd(0, len), v: rnd(.05, .13), hue: Math.random() < .35 };
    });
  }, draw(B, t, dt) {
    const { g, w, h, items } = B;
    g.globalAlpha = 1;
    g.drawImage(art(B, 'board', w, h, (q) => {
      q.strokeStyle = rgba(B.accent, .16 * B.k); q.fillStyle = rgba(B.accent, .3 * B.k); q.lineWidth = 1.2;
      for (const { p } of items) { q.beginPath(); p.forEach(([x, y], i) => (i ? q.lineTo(x, y) : q.moveTo(x, y))); q.stroke(); for (const [x, y] of [p[0], p.at(-1)]) { q.beginPath(); q.arc(x, y, 2.6, 0, TAU); q.fill(); } }
    }), 0, 0, w, h);
    const where = (p, s) => { for (let i = 1; i < p.length; i++) { const [ax, ay] = p[i - 1], [bx, by] = p[i], l = Math.hypot(bx - ax, by - ay); if (s <= l) return [ax + (bx - ax) * s / l, ay + (by - ay) * s / l]; s -= l; } return p.at(-1); };
    for (const x of items) {
      x.at += x.v * dt; if (x.at > x.len + 60) x.at = 0;
      const img = glowArt(B, x.hue ? B.accent2 : B.accent, .2);
      for (let i = 0; i < 5; i++) if (x.at - i * 9 > 0 && x.at - i * 9 < x.len) { const [px, py] = where(x.p, x.at - i * 9); spot(g, img, px, py, 6 - i, (.9 - i * .17) * B.k); }
    }
  } },
  stars: { seed: (B, n) => many(n(220), () => ({ x: rnd(-1, 1), y: rnd(-1, 1), z: rnd(.05, 1), tw: rnd(0, 6.28), tint: Math.random() < .18 })), draw(B, t, dt) {
    const { g, w, h } = B, cx = w / 2, cy = h / 2;
    for (const tint of [false, true]) {
      g.fillStyle = tint ? B.accent : B.ink;
      for (const s of B.items) {
        if (s.tint !== tint) continue;
        s.z -= .00018 * dt; if (s.z <= .03) { s.z = 1; s.x = rnd(-1, 1); s.y = rnd(-1, 1); }
        const x = cx + s.x / s.z * cx * .9, y = cy + s.y / s.z * cy * .9;
        if (x < 0 || x > w || y < 0 || y > h) { s.z = 1; continue; }
        const r = Math.max(.5, (1 - s.z) * 2.2); g.globalAlpha = Math.min(1, (1 - s.z) * 1.4) * (.6 + .4 * Math.sin(t * 2 + s.tw)) * .9;
        if (r < 1.3) g.fillRect(x - r, y - r, r * 2, r * 2); else { g.beginPath(); g.arc(x, y, r, 0, TAU); g.fill(); }
      }
    }
  } },
  warp: { fps: 60, seed: (B, n) => many(n(150), () => ({ a: rnd(0, TAU), d: Math.random() ** .5, v: rnd(.35, 1) })), draw(B, t, dt) {
    const { g, w, h } = B, cx = w / 2, cy = h / 2, R = Math.hypot(cx, cy), lines = [[], [], [], []];
    for (const s of B.items) {
      s.d += s.d * s.v * dt * .0011 + .00004 * dt; if (s.d > 1.05) { s.d = rnd(.03, .14); s.a = rnd(0, TAU); }
      const c = Math.cos(s.a), q = Math.sin(s.a), r = s.d * R, tail = r * (1 - .13 * s.v);
      lines[Math.min(3, s.d * 4 | 0)].push(cx + c * tail, cy + q * tail, cx + c * r, cy + q * r);
    }
    g.lineCap = 'round'; g.strokeStyle = B.light ? B.accent : '#dbe7ff';
    lines.forEach((L, k) => { g.lineWidth = .7 + k * .55; strokes(g, [L], () => (.12 + k * .16) * B.k); });
    spot(g, glowArt(B, B.accent), cx, cy, R * .5, .2 * B.k);
  } },
  meteors: { seed: () => many(3, (_, i) => ({ wait: rnd(200, 2600) + i * 900, x: 0, y: 0, life: 0, v: 1 })), draw(B, t, dt) {
    const { g, w, h } = B;
    const sky = (key, n, seedN) => art(B, key, w, h, (q) => { let s = seedN; const next = () => (s = (s * 16807) % 2147483647) / 2147483647; q.fillStyle = B.ink; for (let i = 0; i < n; i++) { const r = .4 + next() * 1.1; q.globalAlpha = .25 + next() * .7; q.beginPath(); q.arc(next() * w, next() * h, r, 0, TAU); q.fill(); } });
    const n = Math.round(w * h / 9000 * B.density);
    g.globalAlpha = .55 * B.k; g.drawImage(sky('sky1', n, 7), 0, 0, w, h);
    g.globalAlpha = (.35 + .25 * Math.sin(t * 1.3)) * B.k; g.drawImage(sky('sky2', n, 91), 0, 0, w, h);
    const tail = art(B, 'tail' + B.accent, 200, 4, (q) => { const s = q.createLinearGradient(0, 0, 200, 0); s.addColorStop(0, rgba(B.accent, 0)); s.addColorStop(.8, rgba(B.accent, .8)); s.addColorStop(1, B.light ? rgba(B.accent, 1) : '#fff'); q.fillStyle = s; q.beginPath(); q.moveTo(0, 2); q.lineTo(200, 0); q.lineTo(200, 4); q.fill(); });
    for (const m of B.items) {
      if (m.wait > 0) { m.wait -= dt; if (m.wait <= 0) { m.life = 0; m.x = rnd(.25, 1.1) * w; m.y = rnd(-.1, .4) * h; m.v = rnd(.5, .95); } continue; }
      m.life += dt * .0011; if (m.life > 1) { m.wait = rnd(900, 5200) / B.density; continue; }
      const d = m.life * m.v * w * .55;
      g.save(); g.translate(m.x - d * .86, m.y + d * .5); g.rotate(2.615); g.globalAlpha = Math.sin(m.life * Math.PI) * .95; g.drawImage(tail, -200, -1.5, 200, 3); g.restore();
    }
  } },
  waves: { scale: .5, free: true, draw(B, t) {
    const { g, w, h } = B;
    for (let l = 0; l < 4; l++) {
      const amp = 22 + l * 10, base = h * (.62 + l * .09), sp = .5 + l * .22, len = 380 + l * 120, c = l % 2 ? B.accent2 : B.accent;
      const key = 'wave' + l + c; let fill = B.art.get(key);
      if (!fill) { fill = g.createLinearGradient(0, base - amp, 0, h); fill.addColorStop(0, rgba(c, (.12 - l * .018) * B.k)); fill.addColorStop(1, rgba(c, 0)); B.art.set(key, fill); }
      g.fillStyle = fill; g.beginPath(); g.moveTo(0, h);
      for (let x = 0; x <= w + 24; x += 24) g.lineTo(x, base + Math.sin(x / len * 6.28 + t * sp + l) * amp + Math.sin(x / (len * .43) - t * sp * 1.3) * amp * .35);
      g.lineTo(w, h); g.closePath(); g.fill();
    }
  } },
  bubbles: { seed: (B, n) => many(n(26), () => ({ x: rnd(0, B.w), y: rnd(0, B.h), r: 5 + Math.random() ** 3 * 34, p: rnd(0, 6) })), draw(B, t, dt) {
    const { g, w, h } = B, img = art(B, 'bubble' + B.accent, 128, 128, (q) => {
      const s = q.createRadialGradient(64, 64, 20, 64, 64, 61); s.addColorStop(0, rgba(B.accent, 0)); s.addColorStop(.75, rgba(B.accent, .1)); s.addColorStop(1, rgba(B.accent, .5));
      q.fillStyle = s; q.beginPath(); q.arc(64, 64, 61, 0, TAU); q.fill(); q.strokeStyle = rgba(B.accent, .7); q.lineWidth = 2; q.stroke();
      q.strokeStyle = rgba('#ffffff', B.light ? .95 : .7); q.lineWidth = 6; q.lineCap = 'round'; q.beginPath(); q.arc(64, 64, 44, 3.5, 4.4); q.stroke();
    });
    for (const b of B.items) { b.y -= (.012 + b.r * .0009) * dt; if (b.y < -b.r) { b.y = h + b.r; b.x = rnd(0, w); } spot(g, img, b.x + Math.sin(t * .8 + b.p) * b.r * .5, b.y, b.r, .42 * B.k); }
  } },
  bokeh: { scale: .5, seed: (B, n) => many(n(26), () => ({ x: rnd(0, B.w), y: rnd(0, B.h), r: rnd(20, 95), vy: rnd(-.35, -.08), vx: rnd(-.12, .12), a: rnd(.06, .2), hue: Math.random() < .5 })), draw(B, t, dt) {
    for (const b of B.items) {
      b.y += b.vy * dt * .06; b.x += b.vx * dt * .06 + Math.sin(t + b.r) * .05;
      if (b.y < -b.r) { b.y = B.h + b.r; b.x = rnd(0, B.w); }
      spot(B.g, glowArt(B, b.hue ? B.accent : B.accent2, .35), b.x, b.y, b.r, b.a * B.k);
    }
  } },
  flies: { seed: (B, n) => many(n(30), () => ({ x: rnd(0, 1), y: rnd(.1, 1), a: rnd(0, 6), b: rnd(0, 6), v: rnd(.1, .3), r: rnd(6, 17), p: rnd(.5, 1.6) })), draw(B, t) {
    const { g, w, h } = B, img = glowArt(B, B.accent, .12);
    for (const f of B.items) {
      const on = Math.max(0, Math.sin(t * f.p + f.a * 3)); if (on < .03) continue;
      spot(g, img, (f.x + .05 * Math.sin(t * f.v + f.a) + .02 * Math.sin(t * f.v * 2.7)) * w, (f.y + .05 * Math.cos(t * f.v * .9 + f.b)) * h, f.r * (.7 + .3 * on), on * .85 * B.k);
    }
  } },
  snow: { seed: (B, n) => many(n(130), () => { const z = rnd(.25, 1); return { x: rnd(0, B.w), y: rnd(0, B.h), z, p: rnd(0, 6), s: rnd(.4, 1.2) }; }), draw(B, t, dt) {
    const { g, w, h } = B, img = glowArt(B, B.light ? '#7c93b8' : '#ffffff', .3), wind = Math.sin(t * .21) * .02;
    for (const f of B.items) {
      f.y += (.018 + f.z * .045) * dt; f.x += (Math.sin(t * f.s + f.p) * .012 + wind) * f.z * dt;
      if (f.y > h + 8) { f.y = -8; f.x = rnd(0, w); } if (f.x < -8) f.x = w + 8; else if (f.x > w + 8) f.x = -8;
      spot(g, img, f.x, f.y, 1.4 + f.z * 4, (.25 + f.z * .55) * B.k);
    }
  } },
  drizzle: { fps: 60, seed: (B, n) => many(n(110), () => ({ x: rnd(0, B.w * 1.2), y: rnd(-B.h, B.h), z: rnd(.3, 1) })), draw(B, t, dt) {
    const { g, w, h } = B, lines = [[], [], []];
    for (const d of B.items) {
      d.y += (.5 + d.z * .75) * dt; d.x -= (.1 + d.z * .15) * dt;
      if (d.y > h) { d.y = rnd(-120, 0); d.x = rnd(0, w * 1.2); }
      const l = 10 + d.z * 20; lines[Math.min(2, d.z * 3 | 0)].push(d.x, d.y, d.x + l * .2, d.y - l);
    }
    g.lineCap = 'round'; g.strokeStyle = B.light ? B.accent : '#b9d4ff';
    lines.forEach((L, k) => { g.lineWidth = .7 + k * .4; strokes(g, [L], () => (.1 + k * .1) * B.k); });
    for (const [c, x] of [[B.accent, .15], [B.accent2, .8], [B.accent2, .48]]) spot(g, glowArt(B, c), w * x, h * 1.02, w * .2, .16 * B.k); // огни города внизу
  } },
  embers: { seed: (B, n) => many(n(60), () => ({ x: rnd(0, B.w), y: rnd(0, B.h), v: rnd(.02, .08), r: rnd(1.6, 6), p: rnd(0, 6), hot: Math.random() < .4 })), draw(B, t, dt) {
    const { g, w, h } = B;
    g.globalAlpha = 1; g.drawImage(art(B, 'fire' + B.accent, 1, 128, (q) => { const s = q.createLinearGradient(0, 0, 0, 128); s.addColorStop(0, rgba(B.accent, 0)); s.addColorStop(1, rgba(B.accent, .3 * B.k)); q.fillStyle = s; q.fillRect(0, 0, 1, 128); }), 0, h * .62, w, h * .38);
    for (const e of B.items) {
      e.y -= e.v * dt; e.x += Math.sin(t * 1.4 + e.p) * .02 * dt; if (e.y < -10) { e.y = h + 10; e.x = rnd(0, w); }
      spot(g, glowArt(B, e.hot ? '#ffd27a' : B.accent, .25), e.x, e.y, e.r, Math.min(1, e.y / h + .15) * (.6 + .4 * Math.sin(t * 7 + e.p * 9)) * B.k);
    }
  } },
  petals: { seed: (B, n) => many(n(26), () => ({ x: rnd(0, B.w), y: rnd(0, B.h), s: rnd(7, 16), a: rnd(0, 6), v: rnd(.015, .04), p: rnd(0, 6), c: Math.random() < .35 })), draw(B, t, dt) {
    const { g, w, h } = B, leaf = (c) => art(B, 'petal' + c, 48, 48, (q) => { const s = q.createLinearGradient(0, 0, 48, 48); s.addColorStop(0, rgba(c, .95)); s.addColorStop(1, rgba(c, .45)); q.fillStyle = s; q.beginPath(); q.moveTo(24, 3); q.bezierCurveTo(42, 10, 44, 34, 24, 45); q.bezierCurveTo(4, 34, 6, 10, 24, 3); q.fill(); });
    for (const p of B.items) {
      p.y += p.v * dt; p.x += (Math.sin(t * .7 + p.p) * .02 + .012) * dt; if (p.y > h + 20) { p.y = -20; p.x = rnd(-.1, 1) * w; } if (p.x > w + 20) p.x = -20;
      g.save(); g.translate(p.x, p.y); g.rotate(p.a + t * .5); g.scale(1, .35 + .65 * Math.abs(Math.cos(t * .9 + p.p))); g.globalAlpha = .55 * B.k; g.drawImage(leaf(p.c ? B.accent2 : B.accent), -p.s, -p.s, p.s * 2, p.s * 2); g.restore();
    }
  } },
  hex: { fps: 24, seed(B, n) { const s = 30, out = []; for (let i = 0; i < n(16); i++) out.push({ c: Math.floor(rnd(0, B.w / (s * 1.732) + 1)), r: Math.floor(rnd(0, B.h / (s * 1.5) + 1)), at: rnd(0, 1), v: rnd(.00016, .0004), hue: Math.random() < .3 }); return out; }, draw(B, t, dt) {
    const { g, w, h } = B, s = 30, dx = s * 1.732, dy = s * 1.5, cell = (q, x, y, r) => { q.beginPath(); for (let i = 0; i < 6; i++) { const a = Math.PI / 3 * i + Math.PI / 6; q.lineTo(x + Math.cos(a) * r, y + Math.sin(a) * r); } q.closePath(); };
    g.globalAlpha = 1; g.drawImage(art(B, 'comb', w, h, (q) => { q.strokeStyle = rgba(B.accent, .13 * B.k); q.lineWidth = 1; for (let r = 0; r * dy < h + s; r++) for (let c = 0; c * dx < w + dx; c++) { cell(q, c * dx + (r % 2 ? dx / 2 : 0), r * dy, s); q.stroke(); } }), 0, 0, w, h);
    const lit = (c) => art(B, 'cell' + c, 64, 64, (q) => { cell(q, 32, 32, 28); q.fillStyle = rgba(c, .5); q.fill(); q.strokeStyle = c; q.lineWidth = 2; q.stroke(); });
    for (const x of B.items) {
      x.at += x.v * dt; if (x.at > 1) { x.at = 0; x.c = Math.floor(rnd(0, w / dx + 1)); x.r = Math.floor(rnd(0, h / dy + 1)); }
      spot(g, lit(x.hue ? B.accent2 : B.accent), x.c * dx + (x.r % 2 ? dx / 2 : 0), x.r * dy, s * 1.14, Math.sin(x.at * Math.PI) * .4 * B.k);
    }
  } },
  topo: { fps: 12, free: true, draw(B, t) { // линии уровня плавно текущего поля высот
    const { g, w, h } = B, s = 26, nx = Math.ceil(w / s) + 1, ny = Math.ceil(h / s) + 1, f = B.field?.length === nx * ny ? B.field : (B.field = new Float32Array(nx * ny)), z = t * .09;
    for (let j = 0, i = 0; j < ny; j++) for (let k = 0; k < nx; k++) { const x = k * s * .0042, y = j * s * .0042; f[i++] = Math.sin(x * 1.1 + z) + Math.sin(y * 1.7 - z * .8) + Math.sin((x + y) * .9 + z * .6) * .8 + Math.sin(Math.hypot(x - 3, y - 1.5) * 2.1 - z) * .7; }
    g.lineWidth = 1; g.strokeStyle = B.accent;
    for (let l = -5; l <= 5; l++) {
      const v = l * .46 + .02, L = [];
      for (let j = 0; j < ny - 1; j++) for (let k = 0; k < nx - 1; k++) {
        const i = j * nx + k, a = f[i], b = f[i + 1], c = f[i + nx + 1], d = f[i + nx], P = [];
        if ((a > v) !== (b > v)) P.push(k + (v - a) / (b - a), j); if ((b > v) !== (c > v)) P.push(k + 1, j + (v - b) / (c - b));
        if ((d > v) !== (c > v)) P.push(k + (v - d) / (c - d), j + 1); if ((a > v) !== (d > v)) P.push(k, j + (v - a) / (d - a));
        for (let q = 0; q + 3 < P.length; q += 4) L.push(P[q] * s, P[q + 1] * s, P[q + 2] * s, P[q + 3] * s);
      }
      strokes(g, [L], () => (l % 3 ? .15 : .32) * B.k);
    }
  } },
  grid: { free: true, draw(B, t) {
    const { g, w, h } = B, hor = h * .58, sp = (t * 40) % 40, key = 'horizon' + B.accent; let glow = B.art.get(key);
    if (!glow) { glow = g.createLinearGradient(0, hor - 140, 0, hor + 10); glow.addColorStop(0, rgba(B.accent, 0)); glow.addColorStop(1, rgba(B.accent, .16 * B.k)); B.art.set(key, glow); }
    g.fillStyle = glow; g.fillRect(0, hor - 140, w, 150);
    g.strokeStyle = rgba(B.accent, .26 * B.k); g.lineWidth = 1; g.beginPath();
    for (let i = -24; i <= 24; i++) { g.moveTo(w / 2 + i * 26, hor); g.lineTo(w / 2 + i * w * .16, h); }
    g.stroke();
    for (let i = 0; i < 26; i++) { const z = (i * 40 + 40 - sp) / 1040, y = hor + (h - hor) * z ** 2.2; g.globalAlpha = Math.min(1, z * 1.6); g.beginPath(); g.moveTo(0, y); g.lineTo(w, y); g.stroke(); } // поперечные линии уходят к горизонту
  } },
  // столбцы букв нарисованы заранее, трёх длин по четыре вида; в кадре копируется столбец целиком, а не каждая буква
  rain: { fps: 24, seed: (B) => many(Math.ceil(B.w / 18), (_, i) => ({ x: i * 18, y: rnd(-B.h * .3, B.h * 1.4), v: rnd(1.2, 3.4), size: Math.floor(rnd(0, 3)), n: Math.floor(rnd(0, 4)) })), draw(B, t, dt) {
    const { g, h } = B, lens = [8, 14, 22], strip = (size, n) => art(B, `code${size}${n}${B.accent}`, 18, lens[size] * 18, (q) => {
      q.font = '15px Consolas, monospace'; q.fillStyle = B.accent; q.textBaseline = 'top';
      for (let j = 0; j < lens[size]; j++) { q.globalAlpha = j === 0 ? .62 : (1 - j / lens[size]) * .26; q.fillText(GLYPHS[(n * 17 + size * 5 + j * 7) % GLYPHS.length], 0, (lens[size] - 1 - j) * 18 + 1); }
    });
    g.globalAlpha = Math.min(1, B.k);
    for (const c of B.items) {
      const tall = lens[c.size] * 18; c.y += c.v * dt * .06;
      if (c.y - tall > h) { c.y = rnd(-200, 0); c.v = rnd(1.2, 3.4); c.size = Math.floor(rnd(0, 3)); }
      if (c.y > 0) g.drawImage(strip(c.size, (c.n + Math.floor(t * 5 + c.x)) % 4), c.x, Math.round(c.y - tall));
    }
  } },
};

/* ---- холст под окном ---- */
const BG = { kind: '', cv: null, g: null, raf: 0, timer: 0, items: [], w: 0, h: 0, last: 0, t: 0, mx: -1, my: -1, density: 1, q: 1, still: false, cost: 0, over: 0, fps: 'normal', art: new Map() };
function palette(B, accent = cssColor('--accent', '#5b8cff'), accent2 = cssColor('--accent2', '#8b5cf6'), base = cssColor('--bg', '#000000'), text = cssColor('--text', '#e8eaf0')) {
  const n = parseInt(base.slice(1), 16), light = (0.299 * (n >> 16) + 0.587 * ((n >> 8) & 255) + 0.114 * (n & 255)) > 150;
  if (B.accent !== accent || B.accent2 !== accent2 || B.light !== light) B.art.clear();
  Object.assign(B, { accent, accent2, light, ink: light ? '#334155' : text, k: light ? 1.6 : 1 });
}
function seedBg(B) {
  const area = (B.w * B.h) / (1280 * 800);
  B.items = BACKDROPS[B.kind]?.seed?.(B, (base) => Math.max(6, Math.round(base * area * B.density * B.q))) ?? [];
}
function setBackground(kind, m = MOTION) {
  if (!document.body) { setTimeout(() => setBackground(kind, m), 30); return; }
  let blobs = document.getElementById('bg');
  if (!blobs) { blobs = document.createElement('div'); blobs.id = 'bg'; blobs.innerHTML = '<i></i><i></i><i></i>'; document.body.prepend(blobs); }
  blobs.style.display = kind === 'aurora' ? '' : 'none';
  palette(BG);
  const density = Number(m.bgDensity) || 1, still = m.anim === 'off', next = BACKDROPS[kind] ? kind : '';
  BG.fps = BG_FPS[m.bgFps] ? m.bgFps : 'normal';
  if (next === BG.kind && BG.cv) { // тот же фон: меняются цвета и плотность, частицы не перескакивают
    if (density !== BG.density) { BG.density = density; BG.q = 1; BG.art.clear(); seedBg(BG); }
    BG.still = still; BG.last = 0; bgWake(); return;
  }
  stopBg(); Object.assign(BG, { density, still, last: 0, kind: next, q: 1, cost: 0, over: 0, t: rnd(0, 40) }); BG.art.clear();
  if (!next) { BG.cv?.remove(); BG.cv = null; return; }
  if (!BG.cv) {
    const cv = document.createElement('canvas'); BG.g = cv.getContext('2d'); if (!BG.g) return; // холста нет — останется просто цвет окна
    cv.id = 'bgcanvas'; document.body.prepend(cv); BG.cv = cv;
  }
  resizeBg(); bgWake();
}
function resizeBg() {
  if (!BG.cv) return;
  const k = BACKDROPS[BG.kind].scale ?? Math.min(1.5, window.devicePixelRatio || 1); // мельче полутора точек глаз не заметит, а рисовать вдвое больше
  BG.w = innerWidth; BG.h = innerHeight; BG.scale = k; BG.art.clear();
  BG.cv.width = Math.max(1, Math.round(BG.w * k)); BG.cv.height = Math.max(1, Math.round(BG.h * k));
  BG.last = 0; seedBg(BG);
}
function paint(B, dt) {
  B.g.setTransform(B.scale, 0, 0, B.scale, 0, 0); B.g.globalAlpha = 1;
  B.g.clearRect(0, 0, B.w, B.h); B.t += dt / 1000;
  BACKDROPS[B.kind].draw(B, B.t, dt);
}
const bgAsleep = () => document.hidden || document.documentElement.dataset.idle === 'on';
const stopBg = () => { clearTimeout(BG.timer); cancelAnimationFrame(BG.raf); BG.timer = BG.raf = 0; };
// сколько кадров в секунду рисуется на самом деле: по выбору, потолку фона и экономии
function bgRate() {
  const d = document.documentElement.dataset, lite = d.perf === 'low' || d.saver === 'on';
  return Math.min(BG_FPS[BG.fps], lite ? 15 : 60, BG.fps === 'smooth' ? 60 : MOTION.glass ? 20 : BACKDROPS[BG.kind]?.fps ?? 60); // сквозь стекло частые кадры не видны, а каждый заставляет размывать фон заново
}
// запустить рисование, если есть что рисовать и окно на виду; зовут при смене фона и когда окно снова в фокусе (perf.js)
function bgWake() {
  if (!BG.cv || BG.timer || BG.raf || BG.still && BG.last || bgAsleep() && BG.last) return;
  BG.raf = requestAnimationFrame(tickBg);
}
function tickBg(now) {
  BG.raf = 0; if (!BG.cv) return;
  const gap = 1000 / bgRate(), a = performance.now();
  paint(BG, BG.last ? Math.min(80, now - BG.last) * RATE : 0); BG.last = now;
  const took = performance.now() - a; BG.cost = BG.cost ? BG.cost * .95 + took * .05 : took;
  if (BG.cost > gap * .22 && BG.q > .4 && ++BG.over > 45) { BG.over = 0; BG.q *= .75; BG.cost *= .75; seedBg(BG); } // слишком дорого — частиц меньше
  if (BG.still || bgAsleep()) return;
  if (gap < 20) BG.raf = requestAnimationFrame(tickBg);
  else BG.timer = setTimeout(() => { BG.timer = 0; if (!bgAsleep()) BG.raf = requestAnimationFrame(tickBg); }, Math.max(1, gap - took - 6));
}

/* ---- живая миниатюра фона: один кадр, под курсором двигается ---- */
function bgThumb(kind, colors = {}) {
  const cv = document.createElement('canvas'); cv.className = 'bg-thumb'; cv.dataset.bg = kind;
  if (!BACKDROPS[kind] || !cv.getContext) return cv;
  const B = { kind, cv, items: [], mx: -1, my: -1, density: 1.2, q: { stars: 6, flies: 5, petals: 4, embers: 4, meteors: 1 }[kind] ?? 2.4, art: new Map(), t: 11, ready: false }; // частиц гуще: места мало
  let timer = 0;
  const frame = (dt) => {
    if (!B.ready) {
      const r = cv.getBoundingClientRect(); if (!r.width || !(B.g = cv.getContext('2d'))) return;
      B.w = r.width * 2.6; B.h = r.height * 2.6; B.scale = 1 / 1.6; cv.width = B.w / 1.6; cv.height = B.h / 1.6;
      palette(B, colors.accent, colors.accent2, colors.bg, colors.text); B.k *= 1.5; seedBg(B); if (kind === 'meteors') Object.assign(B.items[0], { wait: 0, life: .45, x: B.w * .8, y: B.h * .1, v: .8 }); B.ready = true;
    }
    paint(B, dt);
  };
  const stop = () => { clearInterval(timer); timer = 0; };
  const box = () => cv.closest?.('button') ?? cv;
  requestAnimationFrame(() => {
    frame(0); const el = box();
    el.addEventListener?.('pointerenter', () => { if (!timer && MOTION.anim !== 'off') timer = setInterval(() => (cv.isConnected ? frame(40) : stop()), 40); });
    el.addEventListener?.('pointerleave', stop);
  });
  return cv;
}
