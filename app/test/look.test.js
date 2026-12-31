// «Оформление»: списки, образы и фоны согласованы между собой, ни один фон не рисует мимо и не роняет кадр
import test from 'node:test';
import assert from 'node:assert/strict';
import vm from 'node:vm';
import { readFile, readdir } from 'node:fs/promises';

const R = new URL('../renderer/', import.meta.url), read = (f) => readFile(new URL(f, R), 'utf8');
// холст, который запоминает числа: NaN или бесконечность в координатах значит, что фон рисует мимо
function canvas() {
  const seen = { calls: 0, bad: [] };
  const note = (name) => (...a) => { seen.calls++; if (a.some((x) => typeof x === 'number' && !Number.isFinite(x))) seen.bad.push(name + '(' + a.filter((x) => typeof x === 'number') + ')'); return { addColorStop: note('addColorStop') }; };
  const g = new Proxy({ canvas: {} }, { get: (o, k) => (k in o ? o[k] : note(String(k))), set: (o, k, v) => { if (typeof v === 'number' && !Number.isFinite(v)) seen.bad.push(`${String(k)}=${v}`); o[k] = v; return true; } });
  return { seen, el: () => ({ getContext: () => g, dataset: {}, style: {} }) };
}
async function load(cv = canvas()) {
  const doc = { createElement: () => cv.el(), documentElement: { dataset: {}, style: { setProperty() {} } }, body: null, hidden: false, addEventListener() {}, getElementById: () => null, querySelector: () => null };
  const ctx = vm.createContext({ document: doc, navigator: {}, performance: { now: () => 0 }, getComputedStyle: () => ({ getPropertyValue: () => '' }), localStorage: { getItem: () => null, setItem() {} }, matchMedia: () => ({ matches: false }), CSS: { supports: () => true },
    setTimeout: () => 0, clearTimeout() {}, requestAnimationFrame: () => 0, cancelAnimationFrame() {}, console });
  const names = ['ICONS', 'HUE_OF', 'iconSvg', 'BACKDROPS', 'BG_ANIMS', 'STYLES', 'PRESETS', 'FX_PRESETS', 'PERF_TIERS', 'MOTION_DEFAULTS', 'CARD_STYLES', 'BTN_STYLES', 'NAV_STYLES', 'PAGE_FX', 'EASE_NAMES', 'ICON_STYLES', 'POWER_ANIMS', 'CONNECT_FX', 'TRAILS', 'FONTS', 'styleValues', 'currentStyle', 'palette', 'seedBg', 'paint'];
  vm.runInContext((await Promise.all(['icons.js', 'backdrop.js', 'fx.js', 'motion.js', 'theme.js'].map(read))).join('\n') + `\n;globalThis.__x = { ${names.join(', ')} };`, ctx);
  return { x: ctx.__x, cv };
}
const ids = (list) => [...list].map((v) => v[0]), plain = (v) => JSON.parse(JSON.stringify(v));

test('каждый фон рисует сто кадров подряд на окне любого размера', async () => {
  const { x, cv } = await load();
  assert.deepEqual(ids(x.BG_ANIMS).filter((k) => !['aurora', 'none'].includes(k)).sort(), Object.keys(x.BACKDROPS).sort(), 'у каждого фона из списка есть рисунок');
  for (const kind of Object.keys(x.BACKDROPS)) {
    for (const [w, h, bg] of [[1920, 1080, '#0f1014'], [360, 200, '#f0f1f4']]) {
      const B = { kind, g: cv.el().getContext(), w, h, scale: 1, items: [], mx: 40, my: 40, density: 1, q: 1, t: 0, art: new Map() };
      x.palette(B, '#5b8cff', '#8b5cf6', bg, '#ffffff'); x.seedBg(B);
      const before = cv.seen.calls;
      for (let i = 0; i < 100; i++) x.paint(B, i % 10 ? 33 : 80);
      assert.ok(cv.seen.calls - before > 200, `${kind}: кадр не пустой`);
      assert.deepEqual(cv.seen.bad.slice(0, 3), [], `${kind} ${w}×${h}`);
      assert.ok(B.art.size < 20, `${kind}: заготовки не копятся (${B.art.size})`);
    }
  }
});

test('образы, профили и наборы эффектов ссылаются только на то, что есть', async () => {
  const { x } = await load();
  const known = { bgAnim: ids(x.BG_ANIMS), cardStyle: ids(x.CARD_STYLES), btnStyle: ids(x.BTN_STYLES), navStyle: ids(x.NAV_STYLES), pageFx: ids(x.PAGE_FX), ease: ids(x.EASE_NAMES), iconStyle: ids(x.ICON_STYLES),
    powerAnim: ids(x.POWER_ANIMS), fx: ids(x.CONNECT_FX), trailKind: ids(x.TRAILS), preset: Object.keys(x.PRESETS), font: Object.keys(x.FONTS) };
  const check = (v, who) => { for (const [k, list] of Object.entries(known)) if (v[k] !== undefined) assert.ok(list.includes(v[k]), `${who}: ${k} = ${v[k]}`); };
  const free = new Set([...Object.keys(x.MOTION_DEFAULTS), 'preset', 'accent', 'accent2', 'radius', 'font', 'powerAnim', 'powerWaves', 'motion']);
  for (const id of Object.keys(x.STYLES)) {
    const v = x.styleValues(id); check(v, id);
    assert.deepEqual(Object.keys(v).filter((k) => !free.has(k)), [], `${id}: лишние поля`);
    assert.equal(x.currentStyle(v), id, `${id}: после выбора отмечен именно он`);
  }
  // образ начинает с чистого листа: от прежнего не остаётся ни строчек монитора, ни гирлянды
  const now = { ...x.styleValues('crt'), ...x.styleValues('premium') };
  assert.deepEqual([now.scan, now.vignette, now.font, now.cardStyle], [false, false, 'system', 'soft']);
  for (const p of x.FX_PRESETS) assert.deepEqual(Object.keys(p[3]).filter((k) => !(k in x.MOTION_DEFAULTS)), [], p[0]);
  for (const p of x.PERF_TIERS) check(p[4], p[0]);
});

test('значки: каждый вызванный есть в наборе, иконки программы лежат на месте', async () => {
  const { x } = await load(), files = (await readdir(R)).filter((f) => f.endsWith('.js')), all = (await Promise.all(files.map(read))).join('\n');
  const used = new Set([...all.matchAll(/\bicon(?:Svg)?\('(\w+)'/g)].map((m) => m[1]));
  assert.deepEqual([...used].filter((n) => !x.ICONS[n]), []);
  for (const n of Object.keys(x.ICONS)) {
    const s = x.iconSvg(n);
    assert.doesNotMatch(s, /undefined|NaN/, n);
    assert.equal((s.match(/<g/g) ?? []).length, (s.match(/<\/g>/g) ?? []).length, n);
  }
  const app = await read('app.js'), listed = [...app.matchAll(/'icons\/([\w-]+)\.svg'/g)].map((m) => m[1]), there = (await readdir(new URL('icons/', R))).map((f) => f.replace('.svg', ''));
  assert.deepEqual([...listed].sort(), there.sort());
  for (const n of listed.filter((f) => f.startsWith('live-'))) assert.match(await read(`icons/${n}.svg`), /#still:target/, `${n}: анимацию можно остановить`);
});

test('постоянные анимации меняют только положение и прозрачность: страница из-за них не перерисовывается', async () => {
  const css = (await Promise.all(['style.css', 'premium.css', 'looks.css', 'learn.css', 'news.css'].map(read))).join('\n').replace(/\/\*[\s\S]*?\*\//g, '');
  const frames = Object.fromEntries([...css.matchAll(/@keyframes ([\w-]+) \{((?:[^{}]|\{[^{}]*\})*)\}/g)].map((m) => [m[1], m[2]]));
  const endless = new Set([...css.matchAll(/animation: ([^;}]+)/g)].flatMap((m) => m[1].split(/,(?![^(]*\))/)).filter((a) => a.includes('infinite')).map((a) => a.trim().split(' ')[0]));
  assert.ok(endless.size > 10, plain([...endless]).join());
  const brief = ['pulse', 'shimmer', 'navbusy']; // работают, только пока что-то подключается или проверяется
  for (const name of endless) if (!brief.includes(name) && frames[name]) assert.doesNotMatch(frames[name], /box-shadow|filter|background|width:|height:|--[\w-]+:/, `@keyframes ${name}`);
});
