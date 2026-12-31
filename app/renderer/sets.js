'use strict';
/* Наборы — единственное место, где выбирается маршрут: свои и из каталога. Набор — это программы, сайты и адреса с одной целью: сервер или
   группа, «через VPN», «напрямую», «блокировать». Здесь же защита набора от утечек и ответ на вопрос «почему такой маршрут». */

const allSetItems = () => (S.serviceSetCatalog ?? []).flatMap((g) => g.items);
const setById = (id) => allSetItems().find((x) => x.id === id);
const isMine = (id) => String(id).startsWith('my-');
/* Набор «Мои программы …», в котором одни программы: его ведут кнопки в «Приложениях». На странице наборов он был бы повтором, поэтому там его нет.
   Сайты и имена файлов в «Приложениях» не видны: набор с ними остаётся на странице наборов. */
const fromApps = (id) => { const x = extrasOf(id); return isMine(id) && !!x.quick && !x.domains?.length && !x.apps?.length; };

/* ---- выбор набора у программы ---- */
const QUICK = [['direct', 'Напрямую'], ['proxy', 'Через VPN'], ['block', 'Без интернета']];
// Набор «Мои программы …» показывается своей целью: человек выбирал именно её
function appSetValue(g) {
  if (!g.set) return '';
  const to = S.settings.serviceSets?.[g.set];
  return S.settings.setExtras?.[g.set]?.quick && QUICK.some(([v]) => v === to) ? to : g.set;
}
/* Кнопки в строке программы — прежние: «По правилам», «VPN (TUN)», «Прокси», «Напрямую». За ними стоят наборы: «Напрямую» кладёт программу в
   «Мои программы напрямую», выбранный сервер — в набор этого сервера. «Прокси» и протокол набору не по силам, это правила по имени файла. */
function appChoice(g) {
  const rs = g.routes ?? [];
  if (rs.length && rs.every((r) => r.by === 'app')) return { mode: rs.every((r) => r.to === rs[0].to) ? rs[0].to : 'mixed', server: rs[0].server ?? '', rule: true };
  if (g.mixed) return { mode: 'mixed', server: '' };
  if (!g.set) return { mode: 'default', server: '' };
  const to = S.settings.serviceSets?.[g.set] ?? '', named = !S.settings.setExtras?.[g.set]?.quick;
  return { mode: !to ? 'default' : to === 'direct' || to === 'block' ? to : 'vpn', server: ['', 'direct', 'block', 'proxy'].includes(to) ? '' : to, named };
}
const appTo = (mode, server) => ({ default: '', vpn: server || 'proxy', proxy: 'only-proxy' + (server ? ':' + server : '') }[mode] ?? mode);
const appMove = (g, to, said) => safe(async () => {
  PV.kept.add(g.key);
  await (g.stray ? call('appMove', g.keys ?? [g.key], to) : call('appAssign', g.key, to));
  toast(`${g.name}: ${said}`);
  await loadGroups(false);
})();
const appExes = (g) => [...new Set([...(g.exes ?? []), ...g.products.flatMap((p) => [...p.procs.filter((x) => !x.guest).map((x) => x.exe), p.main?.split(/[\\/]/).pop()])].filter(Boolean).map(exeKey))];
// программы, отмеченные во вкладке Zapret: пока режим не выбран, они идут мимо VPN и их обрабатывает Zapret
function zapExes() {
  const z = S.zapret?.enabled && S.zapret.bypassVpn ? S.zapret : null;
  return new Set([...(z?.custom ?? []).filter((c) => c.enabled !== false).map((c) => c.exe), ...(z?.presetInfo ?? []).filter((p) => z.presets?.[p.id]).flatMap((p) => p.exes)].map(exeKey));
}
function appZapTag(g, zap, free) {
  const exes = appExes(g);
  if (free && exes.some((e) => antiCheatOf(e))) return h('span', { class: 'tag hi', title: 'Идёт мимо VPN и мимо Zapret, чтобы античит не выкинул из матча. Общая настройка: «Игры с античитом напрямую». Чтобы пустить через VPN, выберите режим справа' }, 'Античит: напрямую');
  if (!exes.some((e) => zap.has(e) && !antiCheatOf(e))) return null;
  return h('span', { class: 'tag zap' + (free ? ' hi' : ''), title: free ? 'Отмечена во вкладке Zapret: идёт мимо VPN, обход блокировок делает Zapret. Чтобы пустить через VPN, выберите режим справа.'
    : 'Отмечена во вкладке Zapret, но здесь для неё задан свой режим — он важнее' }, 'Zapret');
}
function appControl(g, zap) {
  const c = appChoice(g);
  return [appZapTag(g, zap, c.mode === 'default'), c.mode === 'block' && h('span', { class: 'tag bad' }, 'без интернета'), g.set && routeOff('set:' + g.set) && h('button', { class: 'tag hi', title: 'Выбранный маршрут выключен, программа идёт по правилам. Нажмите, чтобы включить его снова', onclick: () => toggleRoute('set:' + g.set, true) }, 'выключено'),
    Seg(APP_MODES, c.mode, (m) => { if (m !== c.mode) appMove(g, appTo(m, m === 'proxy' || m === 'vpn' ? c.server : ''), APP_MODES.find((x) => x[0] === m)[1]); }, 'app:' + g.key)];
}
// под названием, пока программа идёт через VPN: через какой сервер. У именованного набора сервер один на всех, его меняют в наборе
function appServer(g) {
  const c = appChoice(g);
  if (!['vpn', 'proxy'].includes(c.mode) || c.named) return null;
  return h('select', { class: 'appsrv', title: 'Через какой сервер пускать эту программу', onchange: (e) => appMove(g, appTo(c.mode, e.target.value), e.target.selectedOptions?.[0]?.textContent ?? '') },
    h('option', { value: '' }, 'Сервер: как у основного'),
    h('optgroup', { label: 'По протоколу (берётся самый быстрый)' }, (S.protocols ?? []).map((p) => h('option', { value: 'proto:' + p, selected: c.server === 'proto:' + p }, p.toUpperCase()))),
    targetOptions(c.server, g.set ? 'set:' + g.set : 'app:' + (appExes(g)[0] ?? '')));
}
const appAbout = (g) => (g.kind ? '' : routeWords(g) || (appChoice(g).named ? `набор «${setById(g.set)?.name ?? 'свой'}» · ${setTargetName(S.settings.serviceSets?.[g.set] ?? '', 'set:' + g.set).toLowerCase()}` : ''));

// Список настроенных программ: файлом его переносят на другой компьютер
function appsFile() {
  return { app: 'UniConnect', kind: 'uniconnect-apps', apps: PV.groups.filter((g) => isChosen(g)).flatMap((g) => {
    const c = appChoice(g);
    return g.mixed || c.mode === 'mixed' ? [] : (g.keys ? g.products : [g]).map((x) => { const main = g.keys ? x.main : mainFile(g); return { name: x.name, exe: main?.split(/[\\/]/).pop() || (g.keys ? x.where : g.exes?.[0]) || '', path: main || undefined, mode: c.mode, server: c.server || undefined }; });
  }).filter((x) => x.exe && x.mode !== 'default') };
}
// Прежний формат (список с mode и server), новый и просто имена по строкам
function appsFrom(text) {
  let list; try { const j = JSON.parse(text); list = Array.isArray(j) ? j : j?.apps ?? j?.custom ?? j?.list ?? []; } catch { return new Map([['proxy', parseManual(text).map((x) => x.path || x.exe)]]); }
  const by = new Map();
  for (const x of list) {
    const item = typeof x === 'string' ? { exe: x } : x, file = item?.path || item?.exe;
    if (!file) continue;
    const server = item.server && (String(item.server).startsWith('proto:') || S.servers.some((s) => s.id === item.server)) ? item.server : ''; // сервера с другого компьютера здесь может не быть
    const to = ['direct', 'block'].includes(item.mode) ? item.mode : appTo(item.mode === 'proxy' ? 'proxy' : 'vpn', server);
    by.set(to, [...(by.get(to) ?? []), file]);
  }
  return by;
}

function appSetControl(g) {
  const cur = appSetValue(g), sets = S.settings.serviceSets ?? {};
  const name = (it) => `${it.name}${sets[it.id] ? ` — ${setTargetName(sets[it.id], 'set:' + it.id).toLowerCase()}` : ''}`;
  const mine = allSetItems().filter((x) => isMine(x.id) && !(S.settings.setExtras?.[x.id]?.quick && QUICK.some(([v]) => v === sets[x.id])));
  const near = allSetItems().filter((x) => !isMine(x.id) && (x.id === cur || x.id === g.family || sets[x.id]) && x.id !== 'ads');
  const auto = g.routes?.length === 1 && g.routes[0].by === 'set' && !g.set ? `По правилам (набор «${g.routes[0].set}»)` : 'По правилам';
  return h('select', { class: 'appset', title: 'В какой набор входит программа. Набор решает, через что она идёт', onchange: safe(async (e) => {
    const to = e.target.value;
    if (to === '+new') { if (g.stray) throw new Error('Сначала создайте набор на странице «Маршрутизация», потом выберите его здесь'); newSet = { name: g.name, target: 'proxy', app: g.key }; routeView = 'sets'; go('routing'); return; }
    PV.kept.add(g.key);
    await (g.stray ? call('appMove', g.keys ?? [g.key], to) : call('appAssign', g.key, to));
    const at = e.target.selectedOptions?.[0]?.textContent ?? '';
    toast(to ? `${g.name}: ${at}` : `${g.name}: по правилам`);
    loadGroups(false);
  }) },
  h('option', { value: '', selected: !cur }, auto),
  h('optgroup', { label: 'Просто' }, QUICK.map(([v, l]) => h('option', { value: v, selected: cur === v }, l))),
  mine.length > 0 && h('optgroup', { label: 'Мои наборы' }, mine.map((x) => h('option', { value: x.id, selected: cur === x.id }, name(x)))),
  near.length > 0 && h('optgroup', { label: 'Наборы каталога' }, near.map((x) => h('option', { value: x.id, selected: cur === x.id }, name(x)))),
  h('option', { value: '+new' }, 'Новый набор…'));
}
// общая часть (серверы, наборы, Zapret) считается один раз на перерисовку: строк больше сотни
const appSigEnv = (zap) => JSON.stringify([S.settings.serviceSets, S.settings.routesOff, S.protocols, S.zapret?.antiCheat?.direct, S.lostRoutes, [...zap], allSetItems().filter((x) => isMine(x.id)).map((x) => [x.id, x.name]), S.servers.map((x) => [x.id, x.name, x.supported])]);

// Список программ нужен и на странице наборов. Просим один раз: не вышло — не повторяем при каждой перерисовке.
function needGroups() {
  if (PD.loaded || PD.busy || PD.asked) return;
  PD.asked = true;
  loadGroups(false).then(draw);
}

/* ---- защита набора: без VPN он не выходит в интернет ---- */
const guardNow = () => S.settings.guard ?? { on: false, apps: [], sets: [], domains: [] };
const isGuarded = (id) => guardNow().on && guardNow().sets.includes(id);
const guardSet = (id, on) => safe(async () => {
  const g = guardNow(), sets = g.on ? g.sets : g.sets.filter((x) => x === id); // защита была выключена: включаем её только для этого набора
  await call('setSettings', { guard: { on: on || sets.some((x) => x !== id), sets: on ? [...new Set([...sets, id])] : sets.filter((x) => x !== id) } });
  toast(on ? `${setById(id)?.name ?? 'Набор'}: без VPN в интернет не выйдет` : `${setById(id)?.name ?? 'Набор'}: защита снята`);
})();
const shieldBtn = (it) => h('button', { class: 'ibtn shield' + (isGuarded(it.id) ? ' on' : ''), 'aria-pressed': String(isGuarded(it.id)), title: isGuarded(it.id)
  ? 'Защита включена: если VPN выключен или сервер недоступен, набор не пойдёт напрямую. Нажмите, чтобы снять'
  : 'Защитить от утечек: без VPN программы и сайты этого набора в интернет не выйдут, остальное работает как обычно', onclick: () => guardSet(it.id, !isGuarded(it.id)) }, icon('lock', 15));

/* ---- новый набор ---- */
let newSet = null; // { name, target, app }
function newSetCard() {
  if (!newSet) return null;
  const make = safe(async () => {
    const { app } = newSet;
    const r = await call('setCreate', { name: newSet.name, target: newSet.target });
    if (app) await call('appAssign', app, r.id);
    newSet = null; setEdit = draftOf(r.id); toast('Набор создан'); draw();
  });
  return h('div', { class: 'card stack' }, h('h2', {}, 'Новый набор'),
    h('div', { class: 'flex wrap' },
      h('input', { type: 'text', class: 'grow', placeholder: 'Название набора', value: newSet.name, oninput: (e) => { newSet.name = e.target.value; } }),
      h('select', { onchange: (e) => { newSet.target = e.target.value; } }, SET_TARGETS.filter(([v]) => v).map(([v, l]) => h('option', { value: v, selected: newSet.target === v }, l)), targetOptions(newSet.target)),
      h('button', { class: 'btn primary', onclick: make }, 'Создать'), h('button', { class: 'btn', onclick: () => { newSet = null; draw(); } }, 'Отмена')),
    h('div', { class: 'sub' }, newSet.app ? 'Программа попадёт в набор вместе со всеми своими процессами. Сайты и другие программы можно добавить следом.' : 'Программы и сайты добавляются следом.'));
}

/* ---- состав набора ---- */
const draftOf = (id) => ({ id, name: extrasOf(id).name ?? '', domains: (extrasOf(id).domains ?? []).join('\n'), apps: (extrasOf(id).apps ?? []).join('\n') });
function memberRow(id, m) {
  const where = [...(m.roots ?? []), ...(m.store ?? []), ...(m.files ?? [])].join(', ') || (m.exes ?? []).join(', ');
  return h('div', { class: 'member' }, h('div', { class: 'grow' }, h('div', {}, m.name), h('div', { class: 'meta ellipsis', title: where }, where)),
    h('button', { class: 'ibtn', title: 'Убрать из набора', onclick: safe(async () => {
      await call('setSetExtras', id, { members: (extrasOf(id).members ?? []).filter((x) => x.key !== m.key) }); PV.rev = '';
    }) }, '×'));
}
function setEditor(it, active) {
  const split = (t) => t.split(/\r?\n/).map((x) => x.trim()).filter(Boolean);
  const mine = isMine(it.id), members = extrasOf(it.id).members ?? [];
  const save = safe(async () => {
    await call('setSetExtras', it.id, { domains: split(setEdit.domains), apps: split(setEdit.apps), ...(mine ? { name: setEdit.name } : {}) });
    toast(`${mine ? setEdit.name : it.name}: сохранено`); setEdit = null; draw();
  });
  needGroups(); // чтобы было из чего выбрать
  const free = PV.groups.filter((g) => !g.kind && g.sure && !g.stray && g.set !== it.id && !g.quiet);
  return h('div', { class: 'set-edit stack' },
    mine ? h('input', { type: 'text', placeholder: 'Название набора', value: setEdit.name, oninput: (e) => { setEdit.name = e.target.value; } }) : h('div', { class: 'title' }, `Состав набора «${it.name}»`),
    h('div', { class: 'label' }, 'Программы'),
    !mine && it.apps?.length > 0 && h('div', { class: 'sub' }, `Из каталога: ${it.apps.join(', ')}`),
    members.length > 0 && h('div', {}, members.map((m) => memberRow(it.id, m))),
    h('div', { class: 'flex wrap' },
      h('select', { class: 'grow', onchange: safe(async (e) => { if (!e.target.value) return; await call('appAssign', e.target.value, it.id); PV.rev = ''; await loadGroups(false); draw(); }) },
        h('option', { value: '' }, PV.loaded ? 'Добавить программу…' : 'Ищу программы…'), free.map((g) => h('option', { value: g.key }, g.name))),
      h('button', { class: 'btn small', onclick: safe(async () => {
        const files = await call('pickFiles', { title: 'Какие программы добавить в набор', multi: true });
        if (files?.length) { await call('appFiles', files.map((f) => f.path), it.id); PV.rev = ''; }
      }) }, 'Файл…')),
    h('div', { class: 'sub' }, 'Программа добавляется целиком: со своей папкой, помощниками и будущими версиями.'),
    h('div', { class: 'label' }, 'Сайты и адреса'),
    h('textarea', { rows: 5, placeholder: 'example.com\n203.0.113.0/24', value: setEdit.domains, oninput: (e) => { setEdit.domains = e.target.value; } }),
    h('div', { class: 'sub' }, 'По одному на строку. example.com — сайт со всеми поддоменами; full:api.example.com — только этот адрес; img*.example.com — шаблон; geosite:telegram — готовый список; 203.0.113.0/24 — подсеть. Целую зону (.com, .ru) и общую CDN добавить нельзя: через них ходят чужие сайты.'),
    !active && h('div', { class: 'sub' }, 'Набор сейчас выключен: добавленное заработает, когда вы его включите.'),
    h('div', { class: 'flex wrap' }, h('button', { class: 'btn small primary', onclick: save }, 'Сохранить'), h('button', { class: 'btn small', onclick: () => { setEdit = null; draw(); } }, 'Закрыть'),
      h('span', { class: 'grow' }), mine && h('button', { class: 'btn small danger', onclick: safe(async () => {
        if (await ask(`Удалить набор «${it.name}»? Его программы и сайты пойдут по общим правилам.`)) { await call('setRemove', it.id); setEdit = null; PV.rev = ''; toast('Набор удалён'); }
      }) }, 'Удалить набор')));
}

/* ---- почему такой маршрут ---- */
let whyDraft = { host: '', app: '' }, whyAnswer = null;
function whyCard() {
  const ask1 = safe(async () => {
    whyAnswer = null;
    whyAnswer = await call('routeWhy', { host: whyDraft.host, app: whyDraft.app }); draw();
  });
  const files = PV.groups.filter((g) => !g.kind && !g.stray).flatMap((g) => g.products.filter((p) => p.main).map((p) => [p.main, p.name]));
  needGroups();
  return h('div', { class: 'card stack', 'data-tour': 'why' }, h('h2', {}, 'Куда пойдёт сайт'),
    h('div', { class: 'flex wrap' },
      h('input', { type: 'text', class: 'grow', placeholder: 'Сайт или адрес, например claude.ai', value: whyDraft.host, oninput: (e) => { whyDraft.host = e.target.value; }, onkeydown: (e) => { if (e.key === 'Enter') ask1(); } }),
      h('select', { style: 'max-width:240px', onchange: (e) => { whyDraft.app = e.target.value; } }, h('option', { value: '' }, 'Из любой программы'), files.map(([v, l]) => h('option', { value: v, selected: whyDraft.app === v }, l))),
      h('button', { class: 'btn', onclick: ask1 }, 'Проверить')),
    whyAnswer && h('div', { class: 'why' }, h('div', { class: 'title' }, `${whyAnswer.host || 'Программа'}: ${whyAnswer.route.toLowerCase()}`), h('div', { class: 'sub' }, whyAnswer.why)));
}
