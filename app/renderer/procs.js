'use strict';
/* Процессы на странице «Приложения»: приложение — строка со счётчиком, внутри — его процессы.
   Список живой: обновляется раз в несколько секунд. Поэтому он не строится заново, а правится на месте: у каждой группы и каждого
   процесса своя строка с постоянным ключом, меняется только то, что изменилось. Прокрутка, раскрытые группы, выделенный текст
   и фокус остаются на месте. */

const PROC_KIND = {
  system: ['Windows', 'Процессы самой Windows. Правило по их имени задело бы всю систему, поэтому режим для них не выбирается'],
  shared: ['общая оболочка', 'Под этим именем работают разные программы. Правило группы на неё не ставится: оно подействовало бы на все сразу'],
  anticheat: ['античит', 'Процесс античита: UniConnect его не меняет и правило группы на него не ставит'],
  own: ['UniConnect', 'Сам UniConnect'],
};
const PROC_EVERY = 4000;

const setText = (el, text) => { if (el.textContent !== text) el.textContent = text; };
const setClass = (el, name) => { if (el.className !== name) el.className = name; };
const plural3 = (n, one, few, many) => (n % 10 === 1 && n % 100 !== 11 ? one : n % 10 >= 2 && n % 10 <= 4 && (n % 100 < 12 || n % 100 > 14) ? few : many);

// Расставить элементы box в порядке list, не трогая те, что уже на месте.
function placeInOrder(box, list) {
  const want = new Set(list);
  for (const el of [...box.children]) if (!want.has(el)) el.remove();
  list.forEach((el, i) => { if (box.children[i] !== el) box.insertBefore(el, box.children[i] ?? null); });
}

const procRoute = (r) => {
  if (!r) return '';
  const to = { vpn: 'через VPN', proxy: 'через VPN', direct: 'напрямую', block: 'заблокировано' }[r.to] ?? (r.by === 'rules' ? 'по правилам' : 'через свой сервер');
  return r.by === 'app' ? `выбрано: ${r.to === 'proxy' ? 'через прокси' : to}` : r.by === 'set' ? `набор «${r.set}»: ${to}` : to;
};
const procWays = (c) => Object.entries(c ?? {}).sort(([a], [b]) => (a < b ? -1 : 1)).map(([way, n]) => `${way === 'direct' ? 'напрямую' : 'через ' + way}: ${n}`).join(', ');

const PV = { root: null, list: null, groups: [], open: new Set(), rows: new Map(), icons: {}, q: '', net: false, busy: false, timer: 0, ops: null, failed: '' };

// procView — карточка. ops: { mode(exes) → режим группы, setMode(name, exes, mode), seg(value, on, key) }. Всегда один и тот же элемент.
function procView(ops) {
  PV.ops = ops;
  if (!PV.root) {
    PV.button = h('button', { class: 'btn', onclick: () => loadGroups(true) }, 'Показать');
    PV.count = h('span', { class: 'meta' });
    PV.netChip = h('button', { class: 'chip', onclick: () => { PV.net = !PV.net; fillGroups(); } }, 'Только с соединениями');
    PV.tools = h('div', { class: 'flex', hidden: true },
      h('input', { type: 'text', placeholder: 'Поиск: имя, издатель, папка…', style: 'max-width:280px', oninput: (e) => { PV.q = e.target.value; fillGroups(); } }), PV.netChip, PV.count);
    PV.list = h('div', { class: 'procs' });
    PV.root = h('div', { class: 'card stack' },
      h('div', { class: 'flex', style: 'justify-content:space-between' }, h('div', { class: 'grow' }, h('h2', { style: 'margin:0' }, 'Процессы'),
        h('div', { class: 'sub' }, 'Что сейчас запущено, по приложениям. Нажмите на строку, чтобы увидеть файлы, номера процессов и их маршрут.')), PV.button), PV.tools, PV.list);
  }
  fillGroups();
  return PV.root;
}

// Страница «Приложения» ушла с экрана — список больше не обновляется.
const procsVisible = () => typeof page !== 'undefined' && page === 'apps' && !document.hidden;

async function loadGroups(byHand) {
  if (PV.busy) return;
  PV.busy = true; clearTimeout(PV.timer);
  if (byHand) setText(PV.button, 'Читаю…');
  try {
    PV.groups = (await call('appGroups')) ?? [];
    PV.loaded = true; PV.failed = '';
  } catch (e) {
    PV.failed = e.message;
    if (byHand) toast(e.message);
  } finally { PV.busy = false; }
  fillGroups();
  const fresh = [...new Set(PV.groups.flatMap((g) => g.procs.map((p) => p.path)).filter((p) => p && !(p in PV.icons)))].slice(0, 200);
  if (fresh.length) {
    for (const p of fresh) PV.icons[p] = '';
    Object.assign(PV.icons, await call('appIcons', fresh).catch(() => ({})));
    fillGroups();
  }
  if (procsVisible()) PV.timer = setTimeout(() => loadGroups(false), PROC_EVERY);
}

const procMatches = (g) => {
  const q = PV.q.trim().toLowerCase();
  const has = (...x) => x.some((v) => v?.toLowerCase().includes(q));
  return (!PV.net || g.procs.some((p) => p.conns)) && (!q || has(g.name) || g.procs.some((p) => has(p.exe, p.about, p.company, p.path, String(p.pid))));
};

function fillGroups() {
  if (!PV.root) return;
  setText(PV.button, PV.busy ? 'Читаю…' : PV.loaded ? 'Обновить' : 'Показать');
  if (PV.loaded) PV.tools.removeAttribute?.('hidden');
  setClass(PV.netChip, 'chip' + (PV.net ? ' on' : ''));
  const shown = PV.groups.filter(procMatches);
  setText(PV.count, PV.loaded ? `${shown.length} из ${PV.groups.length}` : '');
  const live = new Set(PV.groups.map((g) => g.key));
  for (const k of [...PV.rows.keys()]) if (!live.has(k)) PV.rows.delete(k);
  placeInOrder(PV.list, shown.map((g) => groupRow(g)));
}

function procIcon(slot, path) {
  const src = PV.icons[path] ?? '';
  if (slot.src === src) return;
  slot.src = src;
  slot.el.replaceChildren(src ? h('img', { src, width: 20, height: 20, alt: '' }) : h('i', { class: 'proc-ico' }));
}

function groupRow(g) {
  let r = PV.rows.get(g.key);
  if (!r) {
    r = { procs: new Map(), icon: { el: h('span', { class: 'proc-slot' }), src: null } };
    r.caret = h('span', { class: 'proc-caret' }, '▸');
    r.name = h('span', { class: 'proc-name' });
    r.count = h('span', { class: 'tag' });
    r.kind = h('span', { class: 'tag hi' });
    r.meta = h('div', { class: 'meta ellipsis' });
    r.note = h('div', { class: 'proc-note' });
    r.control = h('div', { class: 'proc-control' });
    r.head = h('button', { class: 'proc-head grow', 'aria-expanded': 'false', onclick: () => { if (!PV.open.delete(g.key)) PV.open.add(g.key); fillGroups(); } },
      r.caret, r.icon.el, h('span', { class: 'grow' }, h('span', { class: 'ellipsis' }, r.name, ' ', r.count, ' ', r.kind), r.meta));
    r.kids = h('div', { class: 'proc-kids' });
    r.el = h('div', { class: 'proc-group' }, h('div', { class: 'row proc' }, r.head, r.control), r.note, r.kids);
    PV.rows.set(g.key, r);
  }
  const open = PV.open.has(g.key), n = g.procs.length;
  setText(r.caret, open ? '▾' : '▸');
  if (r.head.getAttribute('aria-expanded') !== String(open)) r.head.setAttribute('aria-expanded', String(open));
  setText(r.name, g.name);
  setText(r.count, `${n} ${plural3(n, 'процесс', 'процесса', 'процессов')}`);
  const mark = g.kind ? PROC_KIND[g.kind]?.[0] ?? '' : g.sure ? '' : 'не подтверждено';
  setText(r.kind, mark); r.kind.style.display = mark ? '' : 'none';
  const main = g.procs.find((p) => !p.guest) ?? g.procs[0];
  procIcon(r.icon, main?.path);
  const total = {};
  for (const p of new Map(g.procs.filter((x) => x.conns).map((x) => [x.exe.toLowerCase(), x])).values()) for (const [w, k] of Object.entries(p.conns)) total[w] = (total[w] ?? 0) + k;
  const routes = [...new Set(g.procs.filter((p) => !p.guest && p.kind !== 'anticheat').map((p) => procRoute(p.route)).filter(Boolean))];
  setText(r.meta, [routes.length > 1 ? 'маршруты разные' : routes[0], procWays(total) && `соединения: ${procWays(total)}`].filter(Boolean).join(' · '));
  setText(r.note, [g.why, ...(g.notes ?? [])].filter(Boolean).join(' '));
  r.note.style.display = r.note.textContent ? '' : 'none';
  // переключатель режима пересоздаётся, только когда режим изменился: иначе он терял бы фокус
  const mode = g.exes?.length ? PV.ops.mode(g.exes) : null, sig = JSON.stringify([mode, g.exes]);
  if (r.sig !== sig) {
    r.sig = sig;
    r.control.replaceChildren(...(g.exes?.length ? [PV.ops.seg(mode, (m) => PV.ops.setMode(g.name, g.exes, m), 'group:' + g.key)] : []));
  }
  r.kids.style.display = open ? '' : 'none';
  if (open) {
    const pids = new Set(g.procs.map((p) => p.pid));
    for (const pid of [...r.procs.keys()]) if (!pids.has(pid)) r.procs.delete(pid);
    placeInOrder(r.kids, g.procs.map((p) => procRow(r.procs, p)));
  }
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
  setText(r.kind, kind?.[0] ?? ''); r.kind.style.display = kind ? '' : 'none';
  if (kind && r.kind.getAttribute('title') !== kind[1]) r.kind.setAttribute('title', kind[1]);
  setText(r.path, p.path || 'Windows не показывает путь к этому файлу');
  if (r.path.getAttribute('title') !== p.path) r.path.setAttribute('title', p.path || '');
  setText(r.way, [p.guest ? 'правило группы не действует' : procRoute(p.route), procWays(p.conns) && `сейчас ${procWays(p.conns)}`, p.company].filter(Boolean).join(' · '));
  const pad = `${Math.min(p.depth, 6) * 16}px`;
  if (r.el.style.paddingLeft !== pad) r.el.style.paddingLeft = pad;
  return r.el;
}

// Страница перерисовывается целиком, а карточка процессов остаётся в документе: соседей меняем вокруг неё. Вынуть её и вставить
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
