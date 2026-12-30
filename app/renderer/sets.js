'use strict';
/* Наборы — единственное место, где выбирается маршрут: свои и из каталога. Набор — это программы, сайты и адреса с одной целью: сервер или
   группа, «через VPN», «напрямую», «блокировать». Здесь же защита набора от утечек и ответ на вопрос «почему такой маршрут». */

const allSetItems = () => (S.serviceSetCatalog ?? []).flatMap((g) => g.items);
const setById = (id) => allSetItems().find((x) => x.id === id);
const isMine = (id) => String(id).startsWith('my-');

/* ---- выбор набора у программы ---- */
const QUICK = [['direct', 'Напрямую'], ['proxy', 'Через VPN'], ['block', 'Без интернета']];
// Набор «Мои программы …» показывается своей целью: человек выбирал именно её
function appSetValue(g) {
  if (!g.set) return '';
  const to = S.settings.serviceSets?.[g.set];
  return S.settings.setExtras?.[g.set]?.quick && QUICK.some(([v]) => v === to) ? to : g.set;
}
function appSetControl(g) {
  const cur = appSetValue(g), sets = S.settings.serviceSets ?? {};
  const name = (it) => `${it.name}${sets[it.id] ? ` — ${setTargetName(sets[it.id], 'set:' + it.id).toLowerCase()}` : ''}`;
  const mine = allSetItems().filter((x) => isMine(x.id) && !(S.settings.setExtras?.[x.id]?.quick && QUICK.some(([v]) => v === sets[x.id])));
  const near = allSetItems().filter((x) => !isMine(x.id) && (x.id === cur || x.id === g.family || sets[x.id]) && x.id !== 'ads');
  const auto = g.routes?.length === 1 && g.routes[0].by === 'set' && !g.set ? `По правилам (набор «${g.routes[0].set}»)` : 'По правилам';
  return h('select', { class: 'appset', title: 'В какой набор входит программа. Набор решает, через что она идёт', onchange: safe(async (e) => {
    const to = e.target.value;
    if (to === '+new') { newSet = { name: g.name, target: 'proxy', app: g.key }; routeView = 'sets'; go('routing'); return; }
    await call('appAssign', g.key, to);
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
const appSetSig = (g) => JSON.stringify([g.set, g.family, g.routes, S.settings.serviceSets, allSetItems().filter((x) => isMine(x.id)).map((x) => [x.id, x.name]), S.servers.length]);

// Список программ нужен и на странице наборов. Просим один раз: не вышло — не повторяем при каждой перерисовке.
function needGroups() {
  if (PV.loaded || PV.busy || PV.asked) return;
  PV.asked = true;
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
  const free = PV.groups.filter((g) => !g.kind && g.sure && g.set !== it.id && !g.quiet);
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
  const files = PV.groups.filter((g) => !g.kind).flatMap((g) => g.products.filter((p) => p.main).map((p) => [p.main, p.name]));
  needGroups();
  return h('div', { class: 'card stack' }, h('h2', {}, 'Куда пойдёт сайт'),
    h('div', { class: 'flex wrap' },
      h('input', { type: 'text', class: 'grow', placeholder: 'Сайт или адрес, например claude.ai', value: whyDraft.host, oninput: (e) => { whyDraft.host = e.target.value; }, onkeydown: (e) => { if (e.key === 'Enter') ask1(); } }),
      h('select', { style: 'max-width:240px', onchange: (e) => { whyDraft.app = e.target.value; } }, h('option', { value: '' }, 'Из любой программы'), files.map(([v, l]) => h('option', { value: v, selected: whyDraft.app === v }, l))),
      h('button', { class: 'btn', onclick: ask1 }, 'Проверить')),
    whyAnswer && h('div', { class: 'why' }, h('div', { class: 'title' }, `${whyAnswer.host || 'Программа'}: ${whyAnswer.route.toLowerCase()}`), h('div', { class: 'sub' }, whyAnswer.why)));
}
