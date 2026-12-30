'use strict';
/* Страница «Приложения»: программа — строка, внутри её продукты и процессы. Список один и для запущенных, и для закрытых программ.
   Он живой: обновляется раз в несколько секунд. Поэтому он не строится заново, а правится на месте: у каждой программы, продукта и
   процесса своя строка с постоянным ключом, меняется только то, что изменилось. Прокрутка, раскрытые строки, выделенный текст и фокус
   остаются на месте. */

const PROC_KIND = {
  system: ['Windows', 'Процессы самой Windows. Правило по их имени задело бы всю систему, поэтому маршрут для них не выбирается'],
  shared: ['общая оболочка', 'Под этим именем работают разные программы. Правило группы на неё не ставится: оно подействовало бы на все сразу'],
  anticheat: ['античит', 'Процесс античита. UniConnect не вмешивается ни в него, ни в игру: выбирается только маршрут'],
  own: ['UniConnect', 'Сам UniConnect'],
};
const PROC_EVERY = 4000;
const PROC_VIEWS = [['all', 'Все'], ['run', 'Запущенные'], ['net', 'С соединениями'], ['set', 'В наборах'], ['game', 'Игры'], ['back', 'Фоновые и Windows']];

const setText = (el, text) => { if (el.textContent !== text) el.textContent = text; };
const setClass = (el, name) => { if (el.className !== name) el.className = name; };
const setShown = (el, on) => { const v = on ? '' : 'none'; if (el.style.display !== v) el.style.display = v; };
const setAttr = (el, k, v) => { if (el.getAttribute(k) !== v) el.setAttribute(k, v); };
const plural3 = (n, one, few, many) => (n % 10 === 1 && n % 100 !== 11 ? one : n % 10 >= 2 && n % 10 <= 4 && (n % 100 < 12 || n % 100 > 14) ? few : many);

// Расставить элементы box в порядке list, не трогая те, что уже на месте.
function placeInOrder(box, list) {
  const want = new Set(list);
  for (const el of [...box.children]) if (!want.has(el)) el.remove();
  list.forEach((el, i) => { if (box.children[i] !== el) box.insertBefore(el, box.children[i] ?? null); });
}

const wayName = (to) => ({ vpn: 'через VPN', proxy: 'через VPN', direct: 'напрямую', block: 'без интернета' }[to] ?? 'через свой сервер');
// Куда идёт программа и почему: набор, своё правило, Zapret или общие правила.
const procRoute = (r) => {
  if (!r) return '';
  if (r.by === 'set') return `${wayName(r.to)} · набор «${r.set}»`;
  if (r.by === 'app') return `${r.to === 'proxy' ? 'через прокси' : wayName(r.to)} · своё правило`;
  if (r.by === 'zapret') return 'напрямую · Zapret';
  return r.to === 'direct' ? 'напрямую · по правилам' : 'по правилам';
};
const procWays = (c) => Object.entries(c ?? {}).sort(([a], [b]) => (a < b ? -1 : 1)).map(([way, n]) => `${way === 'direct' ? 'напрямую' : 'через ' + (PV.ops?.way?.(way) ?? way)}: ${n}`).join(', ');

const PV = { root: null, list: null, groups: [], rev: '', open: new Set(), rows: new Map(), icons: {}, q: '', view: 'all', busy: false, timer: 0, ops: null, failed: '', loaded: false };

/* procView — карточка. Всегда один и тот же элемент.
   ops: { control(g) → элемент выбора набора, sig(g) → от чего он зависит, way(выход) → название, add() } */
function procView(ops) {
  PV.ops = ops;
  if (!PV.root) {
    PV.button = h('button', { class: 'btn', title: 'Перечитать установленные программы', onclick: async () => { await call('appRescan').catch(() => {}); await loadGroups(true); } }, 'Обновить');
    PV.count = h('span', { class: 'meta' });
    PV.search = h('input', { type: 'text', class: 'grow', placeholder: 'Поиск: программа, файл, издатель, папка', oninput: (e) => { PV.q = e.target.value; fillGroups(); } });
    PV.chips = PROC_VIEWS.map(([id, name]) => { const el = h('button', { class: 'chip', onclick: () => { PV.view = id; fillGroups(); PV.list.scrollTop = 0; } }, name); el.view = id; return el; });
    PV.list = h('div', { class: 'procs' });
    PV.empty = h('div', { class: 'sub proc-empty' });
    PV.root = h('div', { class: 'card stack' },
      h('div', { class: 'flex' }, PV.search, h('button', { class: 'btn', onclick: () => PV.ops.add() }, 'Добавить файл…'), PV.button),
      h('div', { class: 'flex wrap' }, PV.chips, h('span', { class: 'grow' }), PV.count), PV.empty, PV.list);
  }
  fillGroups();
  if (!PV.loaded && !PV.busy) setTimeout(() => loadGroups(true), 0); // открыли страницу — список читается сам
  return PV.root;
}

// Страница «Приложения» ушла с экрана — список больше не обновляется.
const procsVisible = () => typeof page !== 'undefined' && page === 'apps' && !document.hidden;

async function loadGroups(byHand) {
  if (PV.busy) return;
  PV.busy = true; clearTimeout(PV.timer);
  if (byHand) { setText(PV.button, 'Читаю…'); if (!PV.loaded) setText(PV.empty, 'Ищу установленные и запущенные программы…'); }
  try {
    const r = (await call('appGroups', PV.rev)) ?? {};
    if (r.list) PV.groups = r.list; // без list — ничего не изменилось
    PV.rev = r.rev ?? '';
    PV.loaded = true; PV.failed = '';
  } catch (e) {
    PV.failed = e.message;
    if (byHand) toast(e.message, true);
  } finally { PV.busy = false; }
  fillGroups();
  await loadIcons();
  if (procsVisible()) PV.timer = setTimeout(() => loadGroups(false), PROC_EVERY);
}

const mainFile = (g) => g.products.find((p) => p.main && p.procs.length)?.main || g.products.find((p) => p.main)?.main || g.products.flatMap((p) => p.procs).find((p) => p.path)?.path || '';

// Значки — только для строк, которые видны: у закрытых программ их сотни.
async function loadIcons() {
  const fresh = [...new Set(PV.groups.filter(procMatches).flatMap((g) => [mainFile(g), ...(PV.open.has(g.key) ? g.products.map((p) => p.main) : [])]).filter((p) => p && !(p in PV.icons)))].slice(0, 200);
  if (!fresh.length) return;
  for (const p of fresh) PV.icons[p] = '';
  Object.assign(PV.icons, await call('appIcons', fresh).catch(() => ({})));
  fillGroups();
}

const inBack = (g) => g.kind === 'system' || g.kind === 'own' || g.service;
const hasNet = (g) => g.products.some((p) => p.procs.some((x) => x.conns));
const procMatches = (g) => {
  const q = PV.q.trim().toLowerCase();
  const has = (...x) => x.some((v) => v?.toLowerCase().includes(q));
  if (q) return has(g.name, ...g.products.flatMap((p) => [p.name, p.main, p.where])) || g.products.some((p) => p.procs.some((x) => has(x.exe, x.about, x.company, x.path, String(x.pid))));
  switch (PV.view) {
    case 'run': return g.count > 0 && !inBack(g);
    case 'net': return hasNet(g);
    case 'set': return !!g.set || g.routes.some((r) => r.by === 'set' || r.by === 'app');
    case 'game': return g.game;
    case 'back': return inBack(g);
  }
  return !inBack(g) && !g.quiet;
};
// Запущенные выше закрытых; внутри — по алфавиту, как прислала программа: порядок не прыгает от каждого соединения.
const procOrder = (list) => [...list.filter((g) => g.count > 0), ...list.filter((g) => !g.count)];

function fillGroups() {
  if (!PV.root) return;
  setText(PV.button, PV.busy ? 'Читаю…' : 'Обновить');
  for (const el of PV.chips) setClass(el, 'chip' + (PV.view === el.view && !PV.q.trim() ? ' on' : ''));
  const shown = procOrder(PV.groups.filter(procMatches));
  const run = shown.filter((g) => g.count > 0).length;
  setText(PV.count, PV.loaded ? `${shown.length} ${plural3(shown.length, 'программа', 'программы', 'программ')}, запущено ${run}` : '');
  if (PV.loaded) setText(PV.empty, PV.failed || (shown.length ? '' : 'Здесь пока пусто'));
  setShown(PV.empty, PV.empty.textContent !== '');
  const live = new Set(PV.groups.map((g) => g.key));
  for (const k of [...PV.rows.keys()]) if (!live.has(k)) PV.rows.delete(k);
  placeInOrder(PV.list, shown.map((g) => groupRow(g)));
}

function procIcon(slot, path) {
  const src = PV.icons[path] ?? '';
  if (slot.src === src) return;
  slot.src = src;
  slot.el.replaceChildren(src ? h('img', { src, width: slot.size, height: slot.size, alt: '' }) : h('i', { class: 'proc-ico' }));
}

function groupRow(g) {
  let r = PV.rows.get(g.key);
  if (!r) {
    r = { products: new Map(), icon: { el: h('span', { class: 'proc-slot' }), src: null, size: 24 } };
    r.caret = h('span', { class: 'proc-caret' }, '▸');
    r.name = h('span', { class: 'proc-name' });
    r.count = h('span', { class: 'tag' });
    r.kind = h('span', { class: 'tag hi' });
    r.shield = h('span', { class: 'tag hi', title: 'Набор под защитой: без VPN эта программа в интернет не выйдет' }, 'защищена');
    r.meta = h('div', { class: 'meta ellipsis' });
    r.note = h('div', { class: 'proc-note' });
    r.proof = h('div', { class: 'meta proc-proof' });
    r.control = h('div', { class: 'proc-control' });
    r.head = h('button', { class: 'proc-head grow', 'aria-expanded': 'false', onclick: () => { if (!PV.open.delete(g.key)) PV.open.add(g.key); fillGroups(); loadIcons(); } },
      r.caret, r.icon.el, h('span', { class: 'grow' }, h('span', { class: 'ellipsis' }, r.name, ' ', r.count, ' ', r.kind, ' ', r.shield), r.meta));
    r.kids = h('div', { class: 'proc-kids' });
    r.body = h('div', { class: 'proc-body' }, r.proof, r.kids);
    r.el = h('div', { class: 'proc-group' }, h('div', { class: 'row proc' }, r.head, r.control), r.note, r.body);
    PV.rows.set(g.key, r);
  }
  const open = PV.open.has(g.key);
  setText(r.caret, open ? '▾' : '▸');
  setAttr(r.head, 'aria-expanded', String(open));
  setText(r.name, g.name);
  setText(r.count, g.count ? `${g.count} ${plural3(g.count, 'процесс', 'процесса', 'процессов')}` : 'не запущена');
  setClass(r.el, 'proc-group' + (g.count ? '' : ' closed'));
  const mark = g.kind ? PROC_KIND[g.kind]?.[0] ?? '' : g.sure ? '' : 'не подтверждено';
  setText(r.kind, mark); setShown(r.kind, !!mark && mark !== g.name);
  setShown(r.shield, !!g.guarded);
  procIcon(r.icon, mainFile(g));
  const total = {};
  // соединения ядро считает по файлу: несколько процессов одного файла — одна цифра
  for (const p of new Map(g.products.flatMap((x) => x.procs).filter((x) => x.conns).map((x) => [(x.path || x.exe).toLowerCase(), x])).values()) for (const [w, k] of Object.entries(p.conns)) total[w] = (total[w] ?? 0) + k;
  const routes = [...new Set((g.routes ?? []).map(procRoute).filter(Boolean))];
  setText(r.meta, g.kind ? procWays(total) : [routes.length > 1 ? `маршруты разные: ${routes.join('; ')}` : routes[0], procWays(total) && `соединения: ${procWays(total)}`].filter(Boolean).join(' · '));
  setAttr(r.meta, 'title', r.meta.textContent);
  setText(r.note, [g.why, ...(g.notes ?? [])].filter(Boolean).join(' '));
  setShown(r.note, r.note.textContent !== '');
  // выбор набора пересоздаётся, только когда изменился: иначе он терял бы фокус и закрывался под рукой
  const can = !g.kind && g.sure, sig = can ? PV.ops.sig(g) : '';
  if (r.sig !== sig) {
    r.sig = sig;
    r.control.replaceChildren(...(can ? [PV.ops.control(g)] : []));
  }
  setShown(r.body, open);
  if (open) {
    setText(r.proof, g.proof?.length ? `Почему это одна программа: ${g.proof.join('; ')}` : '');
    setShown(r.proof, r.proof.textContent !== '');
    const keys = new Set(g.products.map((p) => p.key));
    for (const k of [...r.products.keys()]) if (!keys.has(k)) r.products.delete(k);
    placeInOrder(r.kids, g.products.map((p) => productRow(r.products, p, g.products.length > 1)));
  }
  return r.el;
}

// продукт внутри семейства: ChatGPT и Codex, Discord и Discord PTB
function productRow(rows, p, titled) {
  let r = rows.get(p.key);
  if (!r) {
    r = { procs: new Map(), icon: { el: h('span', { class: 'proc-slot small' }), src: null, size: 16 }, name: h('b', {}), info: h('span', { class: 'meta' }), where: h('div', { class: 'meta ellipsis proc-path' }), kids: h('div', { class: 'proc-tree' }) };
    r.head = h('div', { class: 'proc-product' }, r.icon.el, h('div', { class: 'grow' }, h('div', { class: 'ellipsis' }, r.name, ' ', r.info), r.where));
    r.el = h('div', {}, r.head, r.kids);
    rows.set(p.key, r);
  }
  const n = p.procs.length;
  setShown(r.head, titled || !n);
  setText(r.name, p.name);
  setText(r.info, n ? `${n} ${plural3(n, 'процесс', 'процесса', 'процессов')}` : 'не запущена');
  setText(r.where, p.where ?? ''); setAttr(r.where, 'title', p.where ?? '');
  procIcon(r.icon, p.main);
  const pids = new Set(p.procs.map((x) => x.pid));
  for (const pid of [...r.procs.keys()]) if (!pids.has(pid)) r.procs.delete(pid);
  placeInOrder(r.kids, p.procs.map((x) => procRow(r.procs, x)));
  return r.el;
}

function procRow(rows, p) {
  let r = rows.get(p.pid);
  if (!r) {
    r = { exe: h('span', {}), pid: h('span', { class: 'meta' }), kind: h('span', { class: 'tag' }), path: h('div', { class: 'meta ellipsis proc-path' }), way: h('div', { class: 'meta ellipsis' }) };
    r.el = h('div', { class: 'proc-kid' }, h('div', { class: 'ellipsis' }, r.exe, ' ', r.pid, ' ', r.kind), r.path, r.way);
    rows.set(p.pid, r);
  }
  setText(r.exe, p.exe);
  setText(r.pid, `PID ${p.pid}`);
  const kind = PROC_KIND[p.kind];
  setText(r.kind, kind?.[0] ?? ''); setShown(r.kind, !!kind && p.kind !== 'system');
  if (kind) setAttr(r.kind, 'title', kind[1]);
  setText(r.path, p.path || 'Windows не показывает путь к этому файлу');
  setAttr(r.path, 'title', p.path || '');
  setText(r.way, [p.guest ? `запущен программой ${p.from || 'этой группы'}, правило группы на него не действует` : procRoute(p.route), procWays(p.conns) && `сейчас ${procWays(p.conns)}`, p.company].filter(Boolean).join(' · '));
  const pad = `${Math.min(p.depth, 6) * 16}px`;
  if (r.el.style.paddingLeft !== pad) r.el.style.paddingLeft = pad;
  return r.el;
}

// Страница перерисовывается целиком, а карточка программ остаётся в документе: соседей меняем вокруг неё. Вынуть её и вставить
// обратно нельзя: браузер сбросил бы прокрутку и выделение.
function swapAround(box, kids, keep) {
  const flat = kids.flat(Infinity).filter((k) => k != null && k !== false).map((k) => (k instanceof Node ? k : document.createTextNode(String(k))));
  if (!box || !keep || keep.parentNode !== box || !flat.includes(keep)) return false;
  for (const el of [...box.childNodes]) if (el !== keep) el.remove();
  let after = false;
  for (const el of flat) {
    if (el === keep) after = true;
    else if (after) box.append(el);
    else box.insertBefore(el, keep);
  }
  return true;
}
