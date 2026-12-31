'use strict';
/* Обучение: показ прямо на программе (подсветка и карточка рядом), страница «Обучение», подсказки при первом открытии раздела и «?» в его
   заголовке. Что показывать — в lessons.js, вид — в learn.css. Пройденное и увиденное хранится в settings.learn. */

const learnNow = () => { const v = S?.settings?.learn ?? {}, list = (x) => (Array.isArray(x) ? x : []); return { tips: v.tips === true, seen: list(v.seen), done: list(v.done) }; };
const learnSave = (patch) => { S.settings.learn = { ...learnNow(), ...patch }; return patchSettings({ learn: S.settings.learn }); };
const hasZapret = () => !S.platform || S.platform === 'win32';
const lessonsNow = () => Object.entries(LESSONS).filter(([id, x]) => id !== 'quick' && (!x.win || hasZapret()));

/* ================= показ ================= */
let tour = null; // { id, steps, i, from, root, hole, card, k, since, timer }
const tourSteps = (id) => LESSONS[id].steps.filter((s) => (s.page !== 'zapret' || hasZapret()) && (!s.need || s.need()));
const LEARN_PREP = { routing: () => { routeView = 'sets'; }, 'set-look': () => { lookTab = 'looks'; } }; // нужная вкладка раздела

function learnStart(id) {
  const steps = LESSONS[id] ? tourSteps(id) : [];
  if (!steps.length || page === 'welcome') return;
  if (tour) tourStop();
  palClose(); document.querySelector('.sheet-wrap')?.remove();
  tipNow = '';
  const hole = h('i', { class: 'tour-hole' }), card = h('section', { class: 'tour-card' });
  const root = h('div', { id: 'tour', role: 'dialog', 'aria-modal': 'true', 'aria-label': LESSONS[id].title, onclick: (e) => { if (e.target === hole) tourGo(1); } }, hole, card);
  tour = { id, steps, i: 0, from: id === 'quick' ? 'home' : page, root, hole, card, timer: setInterval(tourPlace, 130) };
  document.body.append(root);
  document.getElementById('app').inert = true; // пока идёт показ, случайно ничего не нажать
  addEventListener('keydown', tourKey, true); addEventListener('resize', tourPlace);
  tourShow();
}
function tourGo(d) {
  if (!tour || tour.i + d < 0) return;
  if (tour.i + d >= tour.steps.length) { tourStop(true); return; }
  tour.i += d; tourShow();
}
function tourShow() {
  const t = tour, s = t.steps[t.i], n = t.steps.length, last = t.i === n - 1;
  LEARN_PREP[s.page]?.();
  t.k = -1; t.since = Date.now(); t.scrolled = null;
  go(s.page);
  const next = h('button', { class: 'btn primary', onclick: () => tourGo(1) }, last ? 'Готово' : 'Дальше', icon(last ? 'check' : 'arrow', 16));
  t.card.className = 'tour-card'; void t.card.offsetWidth; // карточка нового шага появляется заново
  t.card.className = 'tour-card in';
  t.card.replaceChildren(
    h('div', { class: 'tour-top' }, h('span', { class: 'sec-ico' }, icon(LESSONS[t.id].ico, 18)), h('div', { class: 'grow meta' }, n > 1 ? `${t.i + 1} из ${n}` : LESSONS[t.id].title),
      h('button', { class: 'ibtn', title: 'Закрыть обучение (Esc)', 'aria-label': 'Закрыть обучение', onclick: () => tourStop() }, icon('x', 16))),
    h('h2', { 'aria-live': 'polite' }, s.title), h('p', {}, s.text),
    ...(s.tip ? [h('div', { class: 'tour-tip' }, icon('bulb', 17), h('span', {}, s.tip))] : []),
    h('div', { class: 'tour-bar' }, h('i', { style: `transform:scaleX(${(t.i + 1) / n})` })),
    h('div', { class: 'flex tour-foot' }, t.i ? h('button', { class: 'btn ghost', onclick: () => tourGo(-1) }, icon('chevron', 15), ' Назад') : h('button', { class: 'btn ghost', onclick: () => tourStop() }, 'Пропустить'),
      h('div', { class: 'grow' }), next));
  next.focus({ preventScroll: true });
  tourPlace();
}
// страница перерисовывается на каждое событие, поэтому цель каждый раз ищется заново; найденный селектор уже не меняется
function tourFind(t) {
  const s = t.steps[t.i], seen = (el) => { const r = el.getBoundingClientRect(); return r.width > 1 && r.height > 1; };
  const only = t.k >= 0 ? [t.k] : Date.now() - t.since < (s.wait ?? 700) ? [0] : s.at.keys();
  for (const k of only) { const el = [...document.querySelectorAll(s.at[k])].find(seen); if (el) { t.k = k; return el; } }
  t.k = -1;
  return null;
}
function tourPlace() {
  const t = tour;
  if (!t) return;
  const el = tourFind(t), W = innerWidth, H = innerHeight, main = document.getElementById('main'), w = t.card.offsetWidth, tall = t.card.offsetHeight;
  if (!el) { // цели нет: карточка посередине, без подсветки
    t.hole.className = 'tour-hole none';
    tourMove(t.card, (W - w) / 2, (H - tall) / 2);
    return;
  }
  if (t.scrolled !== t.i && main.contains(el)) {
    t.scrolled = t.i;
    const r = el.getBoundingClientRect(), top = r.height > H * .55 ? r.top - 70 : r.top - Math.max(70, (H - r.height - tall) / 2 - 10);
    if (r.top < 60 || r.bottom + tall + 40 > H) main.scrollBy(0, top);
  }
  const r = el.getBoundingClientRect(), pad = 8, x = Math.max(6, r.left - pad), y = Math.max(6, r.top - pad);
  const box = { x, y, w: Math.min(W - 6, r.right + pad) - x, h: Math.min(H - 6, r.bottom + pad) - y };
  let at = tourSpot(box, w, tall, W, H);
  if (!at) { box.h = Math.max(110, H - y - tall - 30); at = tourSpot(box, w, tall, W, H) ?? { x: W - w - 24, y: H - tall - 24 }; } // длинный список: подсвечен его верх, карточка под ним
  t.hole.className = 'tour-hole';
  t.hole.style.width = box.w + 'px'; t.hole.style.height = box.h + 'px';
  t.hole.style.borderRadius = el.classList.contains('orb') ? '50%' : `${Math.min(26, pad + (parseFloat(getComputedStyle(el).borderTopLeftRadius) || 8))}px`;
  tourMove(t.hole, box.x, box.y);
  tourMove(t.card, at.x, at.y);
}
const tourMove = (el, x, y) => { const v = `translate(${Math.round(x)}px, ${Math.round(y)}px)`; if (el.style.transform !== v) el.style.transform = v; };
// где встать карточке: рядом с меню — справа от него, иначе под целью, над ней, сбоку; null — рядом места нет
function tourSpot(r, w, tall, W, H, gap = 16, edge = 14) {
  const fit = (v, max) => Math.max(edge, Math.min(v, max)), cx = fit(r.x + r.w / 2 - w / 2, W - w - edge), cy = fit(r.y + r.h / 2 - tall / 2, H - tall - edge);
  const right = r.x + r.w + gap + w <= W - edge && { x: r.x + r.w + gap, y: cy }, left = r.x - gap - w >= edge && { x: r.x - gap - w, y: cy };
  const below = r.y + r.h + gap + tall <= H - edge && { x: cx, y: r.y + r.h + gap }, above = r.y - gap - tall >= edge && { x: cx, y: r.y - gap - tall };
  return (r.x + r.w < W * .3 && right) || below || above || right || left || null;
}
function tourKey(e) {
  if (!tour) return;
  const step = { Escape: 0, ArrowRight: 1, ArrowLeft: -1 }[e.key];
  if (step === undefined && (e.key === 'Tab' || (['Enter', ' '].includes(e.key) && tour.card.contains(document.activeElement)))) return; // кнопки карточки работают как обычно
  e.preventDefault(); e.stopPropagation();
  if (step === 0) tourStop(); else if (step || e.key === 'Enter') tourGo(step || 1);
}
function tourStop(done = false) {
  const t = tour;
  if (!t) return;
  tour = null; clearInterval(t.timer);
  removeEventListener('keydown', tourKey, true); removeEventListener('resize', tourPlace);
  document.getElementById('app').inert = false;
  t.root.classList.add('out'); setTimeout(() => t.root.remove(), 260);
  const v = learnNow(), pages = t.steps.slice(0, t.i + 1).map((s) => s.page);
  learnSave({ seen: [...new Set([...v.seen, ...pages])], done: done ? [...new Set([...v.done, t.id])] : v.done });
  go(t.from);
  if (!done) return;
  if (t.id === 'quick') { connectFx(innerWidth / 2, innerHeight * .4, 'confetti'); toast('Готово! Теперь вы знаете главное'); } else toast('Готово, урок пройден');
}

/* ================= подсказки в разделах ================= */
let tipNow = ''; // раздел, в котором сейчас показана подсказка
const tipDone = () => { const id = tipNow; tipNow = ''; if (id) learnSave({ seen: [...new Set([...learnNow().seen, id])] }); };
// зовётся из go(): подсказка видна, пока человек не нажал «Понятно» или не ушёл из раздела
function learnVisit(p) {
  if (tour || p === tipNow) return;
  tipDone();
  const v = learnNow();
  if (v.tips && LEARN_TIPS[p] && !v.seen.includes(p)) tipNow = p;
}
// зовётся при построении раздела: «?» рядом с названием и подсказка под ним
function learnDress(p, kids) {
  const id = LEARN_PAGE[p], tip = tipNow === p;
  if (!Array.isArray(kids) || (!id && !tip)) return kids;
  const [head, ...rest] = kids;
  if (id) head.append(h('button', { class: 'learn-q', title: 'Как этим пользоваться', 'aria-label': 'Как этим пользоваться', onclick: () => learnStart(id) }, icon('help', 19)));
  return [head, tip && h('div', { class: 'learn-tip' }, h('span', { class: 'sec-ico' }, icon('bulb', 19)), h('div', { class: 'grow' }, LEARN_TIPS[p]),
    id && h('button', { class: 'btn small', onclick: () => { tipDone(); learnStart(id); } }, 'Показать'),
    h('button', { class: 'btn small primary', onclick: () => { tipDone(); draw(); } }, 'Понятно')), ...rest];
}

/* ================= страница «Обучение» ================= */
const faqOpen = new Set(); // раскрытые вопросы: страница перерисовывается, а они остаются открытыми
function pageLearn() {
  const v = learnNow(), quick = LESSONS.quick, list = lessonsNow(), known = list.filter(([id]) => v.done.includes(id)).length;
  return [h('h1', {}, 'Обучение'),
    h('div', { class: 'card learn-hero' }, h('span', { class: 'learn-badge' }, icon(quick.ico, 28)),
      h('div', { class: 'grow' }, h('h2', { style: 'margin:0' }, quick.title), h('div', { class: 'sub' }, quick.sub)),
      h('button', { class: 'btn primary big', onclick: () => learnStart('quick') }, icon('play', 16), v.done.includes('quick') ? ' Пройти ещё раз' : ' Начать')),
    h('div', { class: 'label' }, known ? `Уроки · пройдено ${known} из ${list.length}` : 'Уроки'),
    h('div', { class: 'learn-grid' }, list.map(([id, x], i) => h('button', { class: 'learn-card' + (v.done.includes(id) ? ' done' : ''), style: `--i:${i}`, onclick: () => learnStart(id) },
      h('span', { class: 'sec-ico' }, icon(x.ico, 20)), h('div', { class: 'grow' }, h('div', { class: 'title' }, x.title), h('div', { class: 'sub' }, x.sub)),
      v.done.includes(id) ? h('span', { class: 'learn-ok', title: 'Пройдено' }, icon('check', 14)) : h('span', { class: 'setarrow' }, icon('chevron', 16))))),
    h('div', { class: 'label' }, 'Частые вопросы'),
    h('div', { class: 'card learn-faq' }, LEARN_FAQ.map(([q, a, label, run], i) => h('details', { open: faqOpen.has(i), ontoggle: (e) => { faqOpen[e.currentTarget.open ? 'add' : 'delete'](i); } },
      h('summary', {}, h('span', { class: 'grow' }, q), icon('chevron', 16)), h('div', { class: 'learn-a' }, h('p', {}, a), label && h('button', { class: 'btn small', onclick: run }, label))))),
    h('div', { class: 'card' },
      Row('Подсказки в разделах', v.tips ? 'Появляются, когда вы впервые открываете раздел' : 'Выключены. Включите, и каждый раздел один раз коротко расскажет о себе', Switch(v.tips, (on) => { learnSave({ tips: on, ...(on ? { seen: [] } : {}) }); draw(); })),
      Row('Первоначальная настройка', 'Оформление, страна, наборы сайтов и подписка — с самого начала', h('button', { class: 'btn small', onclick: () => { wiz = null; go('welcome'); } }, 'Пройти заново')))];
}
