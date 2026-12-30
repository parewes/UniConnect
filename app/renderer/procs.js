'use strict';
/* Страница «Приложения»: программа — строка, маршрут выбирается прямо в ней; под стрелкой её набор, продукты и процессы. Список один и для
   запущенных, и для закрытых программ. Он живой: обновляется раз в несколько секунд. Поэтому он не строится заново, а правится на месте: у каждой программы, продукта и
   процесса своя строка с постоянным ключом, меняется только то, что изменилось. Прокрутка, раскрытые строки, выделенный текст и фокус
   остаются на месте. */

const PROC_KIND = {
  system: ['Windows', 'Процессы самой Windows. Правило по их имени задело бы всю систему, поэтому маршрут для них не выбирается'],
  shared: ['общая оболочка', 'Под этим именем работают разные программы. Правило группы на неё не ставится: оно подействовало бы на все сразу'],
  anticheat: ['античит', 'Процесс античита. UniConnect не вмешивается ни в него, ни в игру: выбирается только маршрут'],
  own: ['UniConnect', 'Сам UniConnect'],
};
const PROC_EVERY = 4000;
const PROC_VIEWS = [['all', 'Все'], ['game', 'Игры'], ['app', 'Приложения'], ['run', 'Запущенные'], ['manual', 'Вручную'], ['set', 'Настроенные'], ['back', 'Фоновые и Windows']];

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

const PV = { root: null, list: null, groups: [], rev: '', open: new Set(), rows: new Map(), icons: {}, q: '', view: 'all', busy: false, timer: 0, ops: null, failed: '', loaded: false, order: [], orderFor: null, kept: new Set() };

/* procView — карточка. Всегда один и тот же элемент.
   ops: { control(g) → кнопки маршрута, line(g) → выбор сервера под названием или null, about(g) → чем эта строка настроена, sets(g) → выбор набора,
   sig(g) → от чего всё это зависит, way(выход) → название, add(), manual(текст), load(текст), save(), clear() } */
function procView(ops) {
  PV.ops = ops;
  if (!PV.root) {
    PV.button = h('button', { class: 'btn', title: 'Заново найти установленные программы и игры', onclick: async () => { PV.orderFor = null; await call('appRescan').catch(() => {}); await loadGroups(true); } });
    PV.buttonText = h('span', {}, 'Обновить'); PV.button.append(icon('refresh', 16), ' ', PV.buttonText);
    PV.count = h('div', { class: 'meta pinfo' });
    PV.search = h('input', { type: 'text', placeholder: 'Поиск по названию, файлу или пути…', oninput: (e) => { PV.q = e.target.value; fillGroups(); } });
    PV.chips = PROC_VIEWS.map(([id, name]) => { const el = h('button', { class: 'chip', onclick: () => { PV.view = id; fillGroups(); PV.list.scrollTop = 0; } }, name); el.view = id; el.label = name; return el; });
    PV.list = h('div', { class: 'plist procs' });
    PV.sep = h('div', { class: 'psep' }, 'Отдельные программы');
    PV.empty = h('div', { class: 'sub pempty' });
    const hand = h('input', { type: 'text', placeholder: 'game.exe или C:\\Games\\Game\\game.exe, можно несколько через запятую', onkeydown: (e) => { if (e.key === 'Enter') enterHand(); } });
    const enterHand = async () => { if (await PV.ops.manual(hand.value)) hand.value = ''; };
    const handRow = h('div', { class: 'flex pmanual hide' }, h('div', { class: 'grow' }, hand), h('button', { class: 'btn primary', onclick: enterHand }, 'Добавить'));
    const file = h('input', { type: 'file', accept: '.json,.txt,application/json,text/plain', style: 'display:none', onchange: async (e) => { const f = e.target.files?.[0]; if (!f) return; const text = await f.text(); e.target.value = ''; PV.ops.load(text); } });
    PV.root = h('div', { class: 'card picker' },
      h('div', { class: 'panel-head' }, h('div', { class: 'grow' }, h('div', { class: 'title' }, 'Программы и игры'),
        h('div', { class: 'sub' }, 'Установленные программы и игры, запущенные процессы. Режим выбирается в строке, стрелка показывает процессы и набор; «Настроенные» — только те, для которых режим задан.'))),
      h('div', { class: 'psearch' }, PV.search), h('div', { class: 'flex pchips' }, PV.chips),
      h('div', { class: 'flex ptools' },
        h('button', { class: 'btn primary', onclick: () => PV.ops.add() }, icon('plus', 16), ' Добавить файл…'),
        h('button', { class: 'btn', onclick: () => { const on = handRow.className.includes('hide'); handRow.className = 'flex pmanual' + (on ? '' : ' hide'); if (on) hand.focus?.(); } }, 'Вручную'),
        PV.button, h('div', { class: 'grow' }),
        h('button', { class: 'btn', onclick: () => file.click() }, 'Импорт'),
        h('button', { class: 'btn', onclick: () => PV.ops.save() }, 'Экспорт'),
        h('button', { class: 'btn danger', onclick: () => PV.ops.clear() }, 'Очистить'), file),
      handRow, PV.count, PV.empty, PV.list);
  }
  if (typeof enter !== 'undefined' && enter) PV.orderFor = null; // страницу открыли заново — порядок строк считается снова
  fillGroups();
  if (!PV.loaded && !PV.busy) setTimeout(() => loadGroups(true), 0); // открыли страницу — список читается сам
  return PV.root;
}

/* Программ с выбранным маршрутом, которых на компьютере нет, может быть много: двадцать пять клиентов удалённого доступа. Они собираются в
   папки-заготовки (apppicker.js), чтобы список не состоял из них. */
function foldStray(list) {
  const folders = typeof APP_FOLDERS === 'undefined' ? [] : APP_FOLDERS, by = new Map(), low = (x) => String(x).toLowerCase();
  const folderOf = (g) => folders.find((f) => (g.exes ?? []).some((e) => f.exes.some((x) => low(x) === low(e))));
  for (const g of list) if (g.stray) { const f = folderOf(g); if (f) by.set(f.id, [...(by.get(f.id) ?? []), g]); }
  const done = new Set();
  return list.flatMap((g) => {
    const f = g.stray && folderOf(g), all = f && by.get(f.id);
    if (!all || all.length < 2) return [g];
    if (done.has(f.id)) return [];
    done.add(f.id);
    const routes = new Map(all.flatMap((x) => x.routes).map((r) => [JSON.stringify(r), r]));
    return [{ ...g, key: 'folder:' + f.id, name: f.name, hint: f.hint, game: f.kind === 'game', keys: all.map((x) => x.key), exes: all.flatMap((x) => x.exes), products: all.flatMap((x) => x.products),
      routes: [...routes.values()], set: all.every((x) => x.set === g.set) ? g.set : undefined, mixed: !all.every((x) => x.set === g.set), guarded: all.every((x) => x.guarded) }];
  });
}
// «папка» — семья продуктов, игра со всеми помощниками или заготовка; остальное — отдельные программы
const isFolder = (g) => !g.kind && g.sure && !!(g.keys || g.family || g.game || g.products.length > 1);
// маршрут для программы выбрал человек
const isChosen = (g) => !!g.set || !!g.mixed || (g.routes ?? []).some((r) => r.by === 'app');

// Страница «Приложения» ушла с экрана — список больше не обновляется.
const procsVisible = () => typeof page !== 'undefined' && page === 'apps' && !document.hidden;

async function loadGroups(byHand) {
  if (PV.busy) return;
  PV.busy = true; clearTimeout(PV.timer);
  if (byHand) { setText(PV.buttonText, 'Читаю…'); if (!PV.loaded) setText(PV.empty, 'Ищу установленные и запущенные программы…'); }
  try {
    const r = (await call('appGroups', PV.rev)) ?? {};
    if (r.list) PV.groups = foldStray(r.list); // без list — ничего не изменилось
    PV.rev = r.rev ?? '';
    PV.loaded = true; PV.failed = '';
  } catch (e) {
    PV.failed = e.message;
    if (byHand) toast(e.message, true);
  } finally { PV.busy = false; }
  fillGroups();
  await loadProcIcons();
  if (procsVisible()) PV.timer = setTimeout(() => loadGroups(false), PROC_EVERY);
}

const mainFile = (g) => g.products.find((p) => p.main && p.procs.length)?.main || g.products.find((p) => p.main)?.main || g.products.flatMap((p) => p.procs).find((p) => p.path)?.path || '';

// Значки — только для строк, которые видны: у закрытых программ их сотни.
async function loadProcIcons() {
  const fresh = [...new Set(PV.groups.filter(procMatches).flatMap((g) => [mainFile(g), ...(PV.open.has(g.key) ? g.products.map((p) => p.main) : [])]).filter((p) => p && !(p in PV.icons)))].slice(0, 200);
  if (!fresh.length) return;
  for (const p of fresh) PV.icons[p] = '';
  Object.assign(PV.icons, await call('appIcons', fresh).catch(() => ({})));
  fillGroups();
}

const inBack = (g) => g.kind === 'system' || g.kind === 'own' || g.service;
const procMatches = (g) => {
  const q = PV.q.trim().toLowerCase();
  const has = (...x) => x.some((v) => v?.toLowerCase().includes(q));
  if (q) return has(g.name, ...(g.exes ?? []), ...g.products.flatMap((p) => [p.name, p.main, p.where])) || g.products.some((p) => p.procs.some((x) => has(x.exe, x.about, x.company, x.path, String(x.pid))));
  switch (PV.view) {
    case 'run': return g.count > 0 && !inBack(g);
    case 'manual': return !!g.manual;
    case 'set': return isChosen(g);
    case 'game': return !inBack(g) && g.game;
    case 'app': return !inBack(g) && !g.quiet && !g.game;
    case 'back': return inBack(g);
  }
  return (!inBack(g) && !g.quiet) || isChosen(g);
};
/* Настроенные выше, затем запущенные, внутри — по алфавиту. Порядок считается один раз на вид: пока фильтр и поиск те же, строка не переезжает
   из-под курсора ни от запуска программы, ни от выбора маршрута; новая встаёт на своё место по алфавиту. */
function procOrder(list) {
  const rank = (g) => (isChosen(g) ? 0 : g.count > 0 ? 1 : 2);
  const want = [...list].sort((a, b) => rank(a) - rank(b) || a.name.localeCompare(b.name, 'ru') || (a.key < b.key ? -1 : 1));
  const have = new Set(PV.order);
  let prev = null;
  for (const g of want) {
    if (!have.has(g.key)) { PV.order.splice(prev === null ? 0 : PV.order.indexOf(prev) + 1, 0, g.key); have.add(g.key); }
    prev = g.key;
  }
  const at = new Map(PV.order.map((k, i) => [k, i]));
  return want.sort((a, b) => at.get(a.key) - at.get(b.key));
}

function fillGroups() {
  if (!PV.root) return;
  setText(PV.buttonText, PV.busy ? 'Читаю…' : 'Обновить');
  const q = PV.q.trim(), chosen = PV.groups.filter(isChosen).length;
  for (const el of PV.chips) { setClass(el, 'chip' + (PV.view === el.view && !q ? ' on' : '')); setText(el, el.view === 'set' ? `${el.label} · ${chosen}` : el.label); }
  const view = `${PV.view}|${q}`;
  if (PV.orderFor !== view) { PV.orderFor = view; PV.order = []; PV.kept = new Set(); }
  // строка, по которой щёлкнули, не исчезает из-под курсора, даже если больше не подходит под фильтр
  const shown = procOrder(PV.groups.filter((g) => PV.kept.has(g.key) || procMatches(g)));
  setText(PV.count, PV.loaded ? `Найдено: ${shown.length} · Настроенные: ${chosen}` : '');
  if (PV.loaded) setText(PV.empty, PV.failed || (shown.length ? '' : q ? 'Ничего не найдено. Программу можно добавить вручную или файлом.' : PV.view === 'set' ? 'Пока ничего не настроено: выберите режим в строке программы.'
    : PV.view === 'manual' ? 'Здесь будут программы, добавленные вручную или файлом: кнопки «Вручную» и «Добавить файл…» выше.' : 'Здесь пока пусто'));
  setShown(PV.empty, PV.empty.textContent !== '');
  const live = new Set(PV.groups.map((g) => g.key));
  for (const k of [...PV.rows.keys()]) if (!live.has(k)) PV.rows.delete(k);
  PV.moved = false;
  const folders = shown.filter(isFolder), single = shown.filter((g) => !isFolder(g));
  placeInOrder(PV.list, [...folders.map(groupRow), ...(folders.length && single.length ? [PV.sep] : []), ...single.map(groupRow)]);
  if (PV.moved && typeof glide === 'function') glide(PV.list); // появились новые кнопки — бегунки под выбранными
}

// значок программы, а пока его нет — буква на своём цвете; у папки ещё и маленький значок папки
function procAvatar(r, g) {
  const src = PV.icons[mainFile(g)] ?? '', folder = isFolder(g), sig = `${src}|${folder}|${g.name}`;
  if (r.avatarSig === sig) return;
  r.avatarSig = sig;
  let hue = 7; for (const c of g.name) hue = (hue * 31 + c.codePointAt(0)) >>> 0;
  setClass(r.avatar, 'avatar' + (folder ? ' folder-av' : '') + (src ? ' img' : ''));
  r.avatar.style.background = src ? '' : `hsl(${hue % 360} 52% 40%)`;
  r.avatar.replaceChildren(src ? h('img', { src, alt: '' }) : [...g.name.trim()][0]?.toUpperCase() ?? '?', ...(folder ? [h('span', { class: 'av-badge' }, icon('folder', 11))] : []));
}

function procIcon(slot, path) {
  const src = PV.icons[path] ?? '';
  if (slot.src === src) return;
  slot.src = src;
  slot.el.replaceChildren(src ? h('img', { src, width: slot.size, height: slot.size, alt: '' }) : h('i', { class: 'proc-ico' }));
}

// вторая строка: что это и чем занято. Маршрут виден по кнопкам, поэтому словами — только то, чего по ним не понять
function procLine(g) {
  if (!g.sure) return g.why;
  const names = g.products.map((p) => p.name), main = mainFile(g), exe = main.split(/[\\/]/).pop() || (g.exes ?? [])[0] || g.products.flatMap((p) => p.procs)[0]?.exe || '';
  const what = g.hint ?? (g.products.length > 1 ? names.join(', ') : main && main !== exe ? `${exe} — ${main}` : exe);
  if (g.kind) return what;
  const routes = [...new Set((g.routes ?? []).map(procRoute).filter(Boolean))];
  const way = routes.length > 1 ? `маршруты разные: ${routes.join('; ')}` : !isChosen(g) && g.routes?.[0]?.by === 'set' ? routes[0] : PV.ops.about?.(g) ?? '';
  return [way, g.stray && !g.keys ? `среди установленных не найдена · ${what}` : what].filter(Boolean).join(' · ');
}

function groupRow(g) {
  let r = PV.rows.get(g.key);
  if (!r) {
    r = { products: new Map() };
    const toggle = () => { if (!PV.open.delete(g.key)) PV.open.add(g.key); fillGroups(); loadProcIcons(); };
    r.caret = h('button', { class: 'proc-caret', 'aria-expanded': 'false', title: 'Процессы и набор', onclick: toggle }, icon('chevron', 16));
    r.avatar = h('div', { class: 'avatar', onclick: toggle });
    r.name = h('span', { class: 'proc-name' });
    r.folder = h('span', { class: 'tag folder' }, 'папка');
    r.game = h('span', { class: 'tag game' }, 'игра');
    r.count = h('span', { class: 'tag' });
    r.kind = h('span', { class: 'tag hi' });
    r.warn = h('span', { class: 'tag game' }, 'важно');
    r.shield = h('span', { class: 'tag hi', title: 'Набор под защитой: без VPN эта программа в интернет не выйдет' }, 'защищена');
    r.meta = h('div', { class: 'meta ellipsis' });
    r.pick = h('div', { class: 'meta pextra' });
    r.control = h('div', { class: 'flex appctl' });
    r.sets = h('div', { class: 'flex proc-set' });
    r.note = h('div', { class: 'proc-note' });
    r.now = h('div', { class: 'meta' });
    r.proof = h('div', { class: 'meta proc-proof' });
    r.kids = h('div', { class: 'proc-kids' });
    r.body = h('div', { class: 'proc-body' }, r.sets, r.note, r.now, r.proof, r.kids);
    r.el = h('div', { class: 'pitem' }, h('div', { class: 'prow' }, r.caret, r.avatar,
      h('div', { class: 'grow' }, h('div', { class: 'title ellipsis', onclick: toggle }, r.name, ' ', r.folder, ' ', r.game, ' ', r.count, ' ', r.kind, ' ', r.shield, ' ', r.warn), r.meta, r.pick), r.control), r.body);
    PV.rows.set(g.key, r);
  }
  const open = PV.open.has(g.key), folder = isFolder(g), can = !g.kind && g.sure;
  setClass(r.el, 'pitem' + (folder ? ' pfolder' : '') + (isChosen(g) ? ' on' : '') + (open ? ' open' : ''));
  setAttr(r.caret, 'aria-expanded', String(open));
  procAvatar(r, g);
  setText(r.name, g.name);
  setShown(r.folder, folder); setShown(r.game, !!g.game);
  const n = g.count, many = `${n} ${plural3(n, 'процесс', 'процесса', 'процессов')}`;
  setText(r.count, g.keys ? `выбрано: ${g.keys.length}` : !n ? '' : folder || g.kind ? many : 'запущено'); setShown(r.count, r.count.textContent !== '');
  setClass(r.count, 'tag' + (n && !folder && !g.kind ? ' run' : '')); setAttr(r.count, 'title', n ? `Сейчас работает: ${many}` : '');
  const mark = g.kind ? PROC_KIND[g.kind]?.[0] ?? '' : g.sure ? '' : 'не подтверждено';
  setText(r.kind, mark); setShown(r.kind, !!mark && mark !== g.name);
  setShown(r.shield, !!g.guarded);
  const notes = (g.notes ?? []).join(' ');
  setShown(r.warn, !!notes); setAttr(r.warn, 'title', notes);
  // кнопки пересоздаются, только когда что-то изменилось: иначе список серверов закрывался бы под рукой
  const sig = can ? PV.ops.sig(g) : '';
  if (r.sig !== sig) {
    r.sig = sig; r.setsSig = null; PV.moved = true;
    const line = can ? PV.ops.line(g) : null;
    r.control.replaceChildren(...(can ? [PV.ops.control(g)].flat().filter(Boolean) : []));
    r.pick.replaceChildren(...(line ? [line] : []));
    r.hasLine = !!line;
  }
  setShown(r.pick, r.hasLine); setShown(r.meta, !r.hasLine);
  if (!r.hasLine) { setText(r.meta, procLine(g)); setClass(r.meta, 'meta ellipsis' + (g.sure ? '' : ' lost')); setAttr(r.meta, 'title', r.meta.textContent); }
  setShown(r.body, open);
  if (open) {
    if (can && r.setsSig !== sig) { r.setsSig = sig; r.sets.replaceChildren(h('span', { class: 'meta' }, 'Набор'), PV.ops.sets(g)); }
    setShown(r.sets, can);
    setText(r.note, notes); setShown(r.note, notes !== '');
    const total = {};
    // соединения ядро считает по файлу: несколько процессов одного файла — одна цифра
    for (const p of new Map(g.products.flatMap((x) => x.procs).filter((x) => x.conns).map((x) => [(x.path || x.exe).toLowerCase(), x])).values()) for (const [w, k] of Object.entries(p.conns)) total[w] = (total[w] ?? 0) + k;
    setText(r.now, procWays(total) ? `Соединения сейчас: ${procWays(total)}` : ''); setShown(r.now, r.now.textContent !== '');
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
