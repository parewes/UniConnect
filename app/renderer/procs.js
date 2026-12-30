'use strict';
/* Список программ компьютера для «Приложений» и Zapret. Программа — строка: в «Приложениях» в ней выбирается маршрут, в Zapret стоит ползунок;
   под стрелкой — продукты и процессы. Группы собирает сама программа (desktop/app/appgroups.go, appbrands.go). Список живой: обновляется раз в несколько секунд. Поэтому он не строится заново, а правится на месте: у каждой программы, продукта и
   процесса своя строка с постоянным ключом, меняется только то, что изменилось. Прокрутка, раскрытые строки, выделенный текст и фокус
   остаются на месте. */

const PROC_KIND = {
  system: ['Windows', 'Процессы самой Windows. Правило по их имени задело бы всю систему, поэтому маршрут для них не выбирается'],
  shared: ['общая оболочка', 'Под этим именем работают разные программы. Правило группы на неё не ставится: оно подействовало бы на все сразу'],
  anticheat: ['античит', 'Процесс античита. UniConnect не вмешивается ни в него, ни в игру: выбирается только маршрут'],
  own: ['UniConnect', 'Сам UniConnect'],
};
const PROC_EVERY = 4000;
const PROC_VIEWS = [ // «set» — то, что выбрал человек: у каждой страницы своё название
  ['all', 'Все'], ['game', 'Игры'], ['app', 'Приложения'], ['run', 'Запущенные'], ['manual', 'Вручную'], ['set', 'Настроенные'], ['back', 'Фоновые и Windows']];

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
  if (r.by === 'set') return fromApps(r.id) ? `${wayName(r.to)} · выбрано вами` : `${wayName(r.to)} · набор «${r.set}»`;
  if (r.by === 'app') return `${r.to === 'proxy' ? 'через прокси' : wayName(r.to)} · своё правило`;
  if (r.by === 'zapret') return 'напрямую · Zapret';
  return r.to === 'direct' ? 'напрямую · по правилам' : 'по правилам';
};
const procWays = (c) => Object.entries(c ?? {}).sort(([a], [b]) => (a < b ? -1 : 1)).map(([way, n]) => `${way === 'direct' ? 'напрямую' : 'через ' + (typeof outName === 'function' ? outName(way) : way)}: ${n}`).join(', ');

// Программы читаются один раз на обе страницы, а поиск, фильтр, порядок и раскрытые строки у каждой свои.
const PD = { list: [], rev: '', icons: {}, busy: false, timer: 0, failed: '', loaded: false, asked: false };
function newView(id) {
  const v = { id, root: null, list: null, groups: [], open: new Set(), rows: new Map(), q: '', view: 'all', ops: null, order: [], orderFor: null, kept: new Set() };
  for (const k of ['rev', 'icons', 'busy', 'failed', 'loaded', 'asked']) Object.defineProperty(v, k, { get: () => PD[k], set: (x) => { PD[k] = x; } });
  return v;
}
const PV = newView('apps'), ZV = newView('zapret');
const refold = (V) => { V.groups = (V.ops?.fold ?? foldStray)(PD.list); };
const picked = (V, g) => (V.ops?.chosen ?? isChosen)(g);

/* procView — карточка. Всегда один и тот же элемент.
   ops: { title, sub, picked — название фильтра, views — фильтры, none — что написать, пока ничего не выбрано;
   control(g) → то, чем управляют: кнопки маршрута или ползунок; line(g) → выбор сервера под названием или null; about(g) → слова во второй строке;
   body(g) → что показать под стрелкой; sig(g), bodySig(g) → от чего это зависит; chosen(g), fold(список) — если не как в «Приложениях»;
   forget(ключ) → убрать запись о программе, которой нет; add(), manual(текст), load(текст), save(), clear() } */
function procView(V, ops) {
  V.ops = ops; refold(V);
  if (!V.root) {
    V.button = h('button', { class: 'btn', title: 'Заново найти установленные программы и игры', onclick: async () => { V.orderFor = null; PD.rev = ''; await call('appRescan').catch(() => {}); await loadGroups(true); } });
    V.buttonText = h('span', {}, 'Обновить'); V.button.append(icon('refresh', 16), ' ', V.buttonText);
    V.count = h('div', { class: 'meta pinfo' });
    V.search = h('input', { type: 'text', placeholder: 'Поиск по названию, файлу или пути…', oninput: (e) => { V.q = e.target.value; fillGroups(V); loadProcIcons(V); } });
    V.chips = PROC_VIEWS.filter(([id]) => !ops.views || ops.views.includes(id)).map(([id, name]) => { const label = id === 'set' ? ops.picked ?? name : name, el = h('button', { class: 'chip', onclick: () => { V.view = id; fillGroups(V); V.list.scrollTop = 0; loadProcIcons(V); } }, label); el.view = id; el.label = label; return el; });
    V.list = h('div', { class: 'plist procs ' + V.id });
    V.sep = h('div', { class: 'psep' }, 'Отдельные программы');
    V.empty = h('div', { class: 'sub pempty' });
    const hand = h('input', { type: 'text', placeholder: 'game.exe или C:\\Games\\Game\\game.exe, можно несколько через запятую', onkeydown: (e) => { if (e.key === 'Enter') enterHand(); } });
    const enterHand = async () => { if (await V.ops.manual(hand.value)) hand.value = ''; };
    const handRow = h('div', { class: 'flex pmanual hide' }, h('div', { class: 'grow' }, hand), h('button', { class: 'btn primary', onclick: enterHand }, 'Добавить'));
    const file = h('input', { type: 'file', accept: '.json,.txt,application/json,text/plain', style: 'display:none', onchange: async (e) => { const f = e.target.files?.[0]; if (!f) return; const text = await f.text(); e.target.value = ''; V.ops.load(text); } });
    V.root = h('div', { class: 'card picker' },
      h('div', { class: 'panel-head' }, h('div', { class: 'grow' }, h('div', { class: 'title' }, ops.title ?? 'Программы и игры'),
        h('div', { class: 'sub' }, ops.sub ?? ''))),
      h('div', { class: 'psearch' }, V.search), h('div', { class: 'flex pchips' }, V.chips),
      h('div', { class: 'flex ptools' },
        h('button', { class: 'btn primary', onclick: () => V.ops.add() }, icon('plus', 16), ' Добавить файл…'),
        h('button', { class: 'btn', onclick: () => { const on = handRow.className.includes('hide'); handRow.className = 'flex pmanual' + (on ? '' : ' hide'); if (on) hand.focus?.(); } }, 'Вручную'),
        V.button, h('div', { class: 'grow' }),
        h('button', { class: 'btn', onclick: () => file.click() }, 'Импорт'),
        h('button', { class: 'btn', onclick: () => V.ops.save() }, 'Экспорт'),
        h('button', { class: 'btn danger', onclick: () => V.ops.clear() }, 'Очистить'), file),
      handRow, V.count, V.empty, V.list);
  }
  if (typeof enter !== 'undefined' && enter) V.orderFor = null; // страницу открыли заново — порядок строк считается снова
  fillGroups(V);
  if (!V.loaded && !V.busy) setTimeout(() => loadGroups(true), 0); // открыли страницу — список читается сам
  return V.root;
}

/* Правила остались и для программ, которых на компьютере нет: двадцать пять клиентов удалённого доступа из прежней версии. Они собираются в одну
   строку в конце списка: правило можно изменить всем сразу или убрать по одному. */
function foldStray(list) {
  const lost = list.filter((g) => g.stray && !g.here);
  if (lost.length < 2) return list;
  const routes = new Map(lost.flatMap((x) => x.routes ?? []).map((r) => [JSON.stringify(r), r])), same = lost.every((x) => x.set === lost[0].set);
  return [...list.filter((g) => !lost.includes(g)), { ...lost[0], key: 'absent', name: 'Нет на этом компьютере', absent: true, manual: lost.some((x) => x.manual), game: false, hint: lost.map((x) => x.name).join(', '),
    keys: lost.map((x) => x.key), exes: lost.flatMap((x) => x.exes ?? []), names: lost.flatMap((x) => x.names ?? []), products: lost.flatMap((x) => x.products),
    routes: [...routes.values()], set: same ? lost[0].set : undefined, mixed: !same || routes.size > 1, guarded: lost.every((x) => x.guarded) }];
}
// «папка» — то, что собралось из нескольких частей: программы одного издателя, игра с античитом, программа из нескольких файлов
const isFolder = (g) => !g.kind && g.sure && !!(g.keys || g.products.length > 1 || g.files > 1);
// маршрут для программы выбрал человек
const isChosen = (g) => !!g.set || !!g.mixed || (g.routes ?? []).some((r) => r.by === 'app');

// Страница со списком ушла с экрана — он больше не обновляется.
const viewNow = () => (typeof page === 'undefined' ? null : { apps: PV, zapret: ZV }[page] ?? null);
const procsVisible = () => !!viewNow() && !document.hidden;

async function loadGroups(byHand) {
  if (PD.busy) return;
  PD.busy = true; clearTimeout(PD.timer);
  const V = viewNow();
  if (byHand && V?.root) { setText(V.buttonText, 'Читаю…'); if (!PD.loaded) setText(V.empty, 'Ищу установленные и запущенные программы…'); }
  try {
    const r = (await call('appGroups', PD.rev)) ?? {};
    if (r.list) { PD.list = r.list; refold(PV); refold(ZV); } // без list — ничего не изменилось
    PD.rev = r.rev ?? '';
    const first = !PD.loaded;
    PD.loaded = true; PD.failed = '';
    if (first && typeof page !== 'undefined' && page === 'zapret') draw(); // «Что настроено» называет программы так же, как список
  } catch (e) {
    PD.failed = e.message;
    if (byHand) toast(e.message, true);
  } finally { PD.busy = false; }
  if (viewNow()) { fillGroups(viewNow()); await loadProcIcons(viewNow()); }
  if (procsVisible()) PD.timer = setTimeout(() => loadGroups(false), PROC_EVERY);
}

const mainFile = (g) => g.products.find((p) => p.main && p.procs.length)?.main || g.products.find((p) => p.main)?.main || g.products.flatMap((p) => p.procs).find((p) => p.path)?.path || '';

// Значки — только для строк, которые видны: у закрытых программ их сотни.
async function loadProcIcons(V) {
  const fresh = [...new Set(V.groups.filter((g) => procMatches(V, g)).flatMap((g) => [mainFile(g), ...(V.open.has(g.key) ? g.products.map((p) => p.main) : [])]).filter((p) => p && !(p in V.icons)))].slice(0, 200);
  if (!fresh.length) return;
  for (const p of fresh) V.icons[p] = '';
  Object.assign(V.icons, await call('appIcons', fresh).catch(() => ({})));
  fillGroups(V);
}

const inBack = (g) => g.kind === 'system' || g.kind === 'own' || g.service;
const procMatches = (V, g) => {
  const q = V.q.trim().toLowerCase();
  const has = (...x) => x.some((v) => v?.toLowerCase().includes(q));
  if (q) return has(g.name, ...(g.exes ?? []), ...g.products.flatMap((p) => [p.name, p.main, p.where])) || g.products.some((p) => p.procs.some((x) => has(x.exe, x.about, x.company, x.path, String(x.pid))));
  switch (V.view) {
    case 'run': return g.count > 0 && !inBack(g);
    case 'manual': return !!g.manual;
    case 'set': return picked(V, g);
    case 'game': return !inBack(g) && g.game;
    case 'app': return !inBack(g) && !g.quiet && !g.game;
    case 'back': return inBack(g);
  }
  return (!inBack(g) && !g.quiet) || picked(V, g);
};
/* Настроенные выше, затем запущенные, внутри — по алфавиту. Порядок считается один раз на вид: пока фильтр и поиск те же, строка не переезжает
   из-под курсора ни от запуска программы, ни от выбора маршрута; новая встаёт на своё место по алфавиту. */
function procOrder(V, list) {
  const rank = (g) => (g.absent ? 3 : picked(V, g) ? 0 : g.count > 0 ? 1 : 2);
  const want = [...list].sort((a, b) => rank(a) - rank(b) || a.name.localeCompare(b.name, 'ru') || (a.key < b.key ? -1 : 1));
  const have = new Set(V.order);
  let prev = null;
  for (const g of want) {
    if (!have.has(g.key)) { V.order.splice(prev === null ? 0 : V.order.indexOf(prev) + 1, 0, g.key); have.add(g.key); }
    prev = g.key;
  }
  const at = new Map(V.order.map((k, i) => [k, i]));
  return want.sort((a, b) => at.get(a.key) - at.get(b.key));
}

function fillGroups(V) {
  if (!V.root) return;
  setText(V.buttonText, V.busy ? 'Читаю…' : 'Обновить');
  const q = V.q.trim(), chosen = V.groups.filter((g) => picked(V, g)).length;
  for (const el of V.chips) { setClass(el, 'chip' + (V.view === el.view && !q ? ' on' : '')); setText(el, el.view === 'set' ? `${el.label} · ${chosen}` : el.label); }
  const view = `${V.view}|${q}`;
  if (V.orderFor !== view) { V.orderFor = view; V.order = []; V.kept = new Set(); }
  // строка, по которой щёлкнули, не исчезает из-под курсора, даже если больше не подходит под фильтр
  const shown = procOrder(V, V.groups.filter((g) => V.kept.has(g.key) || procMatches(V, g)));
  setText(V.count, V.loaded ? `Найдено: ${shown.length} · ${V.ops.picked ?? 'Настроенные'}: ${chosen}` : '');
  if (V.loaded) setText(V.empty, V.failed || (shown.length ? '' : q ? 'Ничего не найдено. Программу можно добавить вручную или файлом.' : V.view === 'set' ? V.ops.none ?? 'Пока ничего не настроено: выберите режим в строке программы.'
    : V.view === 'manual' ? 'Здесь будут программы, добавленные вручную или файлом: кнопки «Вручную» и «Добавить файл…» выше.' : 'Здесь пока пусто'));
  setShown(V.empty, V.empty.textContent !== '');
  const live = new Set(V.groups.map((g) => g.key));
  for (const k of [...V.rows.keys()]) if (!live.has(k)) V.rows.delete(k);
  V.moved = false;
  const row = (g) => groupRow(V, g), folders = shown.filter((g) => isFolder(g) && !g.absent), single = shown.filter((g) => !isFolder(g));
  placeInOrder(V.list, [...folders.map(row), ...(folders.length && single.length ? [V.sep] : []), ...single.map(row), ...shown.filter((g) => g.absent).map(row)]);
  if (V.moved && typeof glide === 'function') glide(V.list); // появились новые кнопки — бегунки под выбранными
}

// значок программы, а пока его нет — буква на своём цвете; у папки ещё и маленький значок папки
function procAvatar(r, g) {
  const src = PD.icons[mainFile(g)] ?? '', folder = isFolder(g), sig = `${src}|${folder}|${g.name}`;
  if (r.avatarSig === sig) return;
  r.avatarSig = sig;
  let hue = 7; for (const c of g.name) hue = (hue * 31 + c.codePointAt(0)) >>> 0;
  setClass(r.avatar, 'avatar' + (folder ? ' folder-av' : '') + (src ? ' img' : ''));
  r.avatar.style.background = src ? '' : `hsl(${hue % 360} 52% 40%)`;
  r.avatar.replaceChildren(src ? h('img', { src, alt: '' }) : [...g.name.trim()][0]?.toUpperCase() ?? '?', ...(folder ? [h('span', { class: 'av-badge' }, icon('folder', 11))] : []));
}

function procIcon(slot, path) {
  const src = PD.icons[path] ?? '';
  if (slot.src === src) return;
  slot.src = src;
  slot.el.replaceChildren(src ? h('img', { src, width: slot.size, height: slot.size, alt: '' }) : h('i', { class: 'proc-ico' }));
}

// вторая строка: что это и чем занято. Маршрут виден по кнопкам, поэтому словами — только то, чего по ним не понять
function procLine(V, g) {
  if (!g.sure) return g.why;
  const names = [...new Map(g.products.map((p) => [p.name.toLowerCase(), p.name])).values()], main = mainFile(g), exe = main.split(/[\\/]/).pop() || (g.exes ?? [])[0] || g.products.flatMap((p) => p.procs)[0]?.exe || '';
  const what = g.hint ?? (names.length > 1 ? names.join(', ') : main && main !== exe ? `${exe} — ${main}` : exe);
  if (g.kind) return what;
  return [V.ops.about?.(g) ?? '', g.stray && !g.keys && !g.here ? `среди установленных не найдена · ${what}` : what].filter(Boolean).join(' · ');
}

// маршрут словами, когда по кнопкам его не понять: он разный или его задал набор каталога
function routeWords(g) {
  const routes = [...new Set((g.routes ?? []).map(procRoute).filter(Boolean))];
  return routes.length > 1 ? `маршруты разные: ${routes.join('; ')}` : !isChosen(g) && g.routes?.[0]?.by === 'set' ? routes[0] : '';
}

function groupRow(V, g) {
  let r = V.rows.get(g.key);
  if (!r) {
    r = { products: new Map() };
    const toggle = () => { if (!V.open.delete(g.key)) V.open.add(g.key); fillGroups(V); loadProcIcons(V); };
    r.caret = h('button', { class: 'proc-caret', 'aria-expanded': 'false', title: V.ops.caret ?? 'Процессы и набор', onclick: toggle }, icon('chevron', 16));
    r.avatar = h('div', { class: 'avatar', onclick: toggle });
    r.name = h('span', { class: 'proc-name' });
    r.folder = h('span', { class: 'tag folder' }, 'папка');
    r.game = h('span', { class: 'tag game' }, 'игра');
    r.count = h('span', { class: 'tag' });
    r.guard = h('span', { class: 'tag guard' });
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
      h('div', { class: 'grow' }, h('div', { class: 'title ellipsis', onclick: toggle }, r.name, ' ', r.folder, ' ', r.game, ' ', r.guard, ' ', r.count, ' ', r.kind, ' ', r.shield, ' ', r.warn), r.meta, r.pick), r.control), r.body);
    V.rows.set(g.key, r);
  }
  const open = V.open.has(g.key), folder = isFolder(g), can = !g.kind && g.sure;
  setClass(r.el, 'pitem' + (folder ? ' pfolder' : '') + (picked(V, g) ? ' on' : '') + (open ? ' open' : ''));
  setAttr(r.caret, 'aria-expanded', String(open));
  procAvatar(r, g);
  setText(r.name, g.name);
  setShown(r.folder, folder); setShown(r.game, !!g.game);
  const n = g.count, many = `${n} ${plural3(n, 'процесс', 'процесса', 'процессов')}`;
  const guards = g.kind ? '' : (g.guards ?? []).join(', ');
  setText(r.guard, guards && `античит: ${guards}`); setShown(r.guard, !!guards);
  if (guards) setAttr(r.guard, 'title', 'Античит относится к этой игре: маршрут у них один. UniConnect не вмешивается ни в него, ни в игру');
  setText(r.count, g.keys ? `${g.keys.length} ${plural3(g.keys.length, 'программа', 'программы', 'программ')}` : !n ? '' : folder || g.kind ? many : 'запущено'); setShown(r.count, r.count.textContent !== '');
  setClass(r.count, 'tag' + (n && !folder && !g.kind ? ' run' : '')); setAttr(r.count, 'title', n ? `Сейчас работает: ${many}` : '');
  const mark = g.kind ? PROC_KIND[g.kind]?.[0] ?? '' : g.sure ? '' : 'не подтверждено';
  setText(r.kind, mark); setShown(r.kind, !!mark && mark !== g.name);
  setShown(r.shield, !!g.guarded);
  const notes = (g.notes ?? []).join(' ');
  setShown(r.warn, !!notes); setAttr(r.warn, 'title', notes);
  // кнопки пересоздаются, только когда что-то изменилось: иначе список серверов закрывался бы под рукой
  const sig = can ? V.ops.sig(g) : '';
  if (r.sig !== sig) {
    r.sig = sig; V.moved = true;
    const line = can ? V.ops.line(g) : null;
    r.control.replaceChildren(...(can ? [V.ops.control(g)].flat().filter(Boolean) : []));
    r.pick.replaceChildren(...(line ? [line] : []));
    r.hasLine = !!line;
  }
  setShown(r.pick, r.hasLine); setShown(r.meta, !r.hasLine);
  if (!r.hasLine) { setText(r.meta, procLine(V, g)); setClass(r.meta, 'meta ellipsis' + (g.sure ? '' : ' lost')); setAttr(r.meta, 'title', r.meta.textContent); }
  setShown(r.body, open);
  if (open) {
    const bodySig = can ? V.ops.bodySig?.(g) ?? sig : '';
    if (can && r.setsSig !== bodySig) { r.setsSig = bodySig; r.sets.replaceChildren(...[V.ops.body(g)].flat().filter(Boolean)); }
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
    placeInOrder(r.kids, g.products.map((p) => productRow(r.products, p, g.products.length > 1, g.absent && V.ops.forget)));
  }
  return r.el;
}

// продукт внутри семейства: ChatGPT и Codex, Discord и Discord PTB
function productRow(rows, p, titled, forget) {
  let r = rows.get(p.key);
  if (!r) {
    r = { procs: new Map(), icon: { el: h('span', { class: 'proc-slot small' }), src: null, size: 16 }, name: h('b', {}), info: h('span', { class: 'meta' }), where: h('div', { class: 'meta ellipsis proc-path' }), kids: h('div', { class: 'proc-tree' }) };
    r.guard = h('span', { class: 'tag guard' }, 'античит');
    r.head = h('div', { class: 'proc-product' }, r.icon.el, h('div', { class: 'grow' }, h('div', { class: 'ellipsis' }, r.name, ' ', r.guard, ' ', r.info), r.where),
      forget && h('button', { class: 'ibtn', title: 'Убрать это правило', onclick: () => forget(p.key, p.name) }, '×'));
    r.el = h('div', {}, r.head, r.kids);
    rows.set(p.key, r);
  }
  const n = p.procs.length;
  setShown(r.head, titled || !n);
  setText(r.name, p.name); setShown(r.guard, !!p.guard);
  setText(r.info, forget ? '' : n ? `${n} ${plural3(n, 'процесс', 'процесса', 'процессов')}` : 'не запущена');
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
