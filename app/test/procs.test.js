// Живой список процессов (renderer/procs.js): обновление не пересоздаёт строк, не сбрасывает раскрытые группы и не переставляет
// то, что не менялось.
import test from 'node:test';
import assert from 'node:assert/strict';
import vm from 'node:vm';
import { readFile } from 'node:fs/promises';

class Node {
  constructor() { this.parentNode = null; this.childNodes = []; this.moves = 0; }
  get children() { return this.childNodes.filter((c) => c instanceof El); }
  insertBefore(c, at) { c.parentNode?.drop(c); const i = at ? this.childNodes.indexOf(at) : -1; this.childNodes.splice(i < 0 ? this.childNodes.length : i, 0, c); c.parentNode = this; c.moves++; return c; }
  append(...k) { for (const c of k) this.insertBefore(c instanceof Node ? c : new Text(String(c)), null); }
  drop(c) { this.childNodes = this.childNodes.filter((x) => x !== c); c.parentNode = null; }
  remove() { this.parentNode?.drop(this); }
}
class Text extends Node { constructor(t) { super(); this.t = t; } get textContent() { return this.t; } }
class El extends Node {
  constructor(tag) { super(); this.tag = tag; this.attrs = {}; this.style = {}; this.className = ''; this.on = {}; this.writes = 0; }
  replaceChildren(...k) { for (const c of [...this.childNodes]) this.drop(c); this.append(...k); }
  setAttribute(k, v) { this.attrs[k] = v; } getAttribute(k) { return this.attrs[k] ?? null; } removeAttribute(k) { delete this.attrs[k]; }
  addEventListener(t, f) { this.on[t] = f; }
  get textContent() { return this.childNodes.map((c) => c.textContent).join(''); }
  set textContent(v) { this.writes++; for (const c of [...this.childNodes]) this.drop(c); this.append(v); }
}
const all = (n, pred, out = []) => { if (n instanceof El && pred(n)) out.push(n); for (const c of n.childNodes) all(c, pred, out); return out; };

async function start(groups) {
  const app = await readFile(new URL('../renderer/app.js', import.meta.url), 'utf8');
  const h = app.slice(app.indexOf('const h = (tag'), app.indexOf('const call = async'));
  const data = { groups }, chosen = [];
  const ctx = vm.createContext({ Node, document: { createElement: (t) => new El(t), createTextNode: (t) => new Text(t), hidden: false }, page: 'apps', toast() {}, icon: () => new El('i'), exeKey: (x) => String(x).toLowerCase(), draw() {}, setTimeout: () => 0, clearTimeout() {},
    call: async (m, rev) => { if (m !== 'appGroups') return {}; const now = JSON.stringify(data.groups); return rev === now ? { rev: now } : { rev: now, list: structuredClone(data.groups) }; } });
  vm.runInContext(h + await readFile(new URL('../renderer/procs.js', import.meta.url), 'utf8') + '\n;this.PV = PV; this.ZV = ZV; this.setPage = (p) => { page = p; }; this.procView = procView; this.loadGroups = loadGroups; this.swapAround = swapAround; this.h = h;', ctx);
  const ops = { control: (g) => { const b = new El('seg'); b.pick = (to) => chosen.push([g.key, to]); return [b]; }, line: (g) => (g.set === 'vpn' ? new El('server') : null), body: () => new El('sets'), sig: (g) => String(g.set ?? ''), way: (w) => w, add() {} };
  const root = ctx.procView(ctx.PV, ops);
  await ctx.loadGroups(true);
  const group = (name) => all(root, (n) => /^pitem/.test(n.className)).find((n) => n.textContent.includes(name));
  return { ctx, data, root, group, chosen, ops, names: () => all(root, (n) => n.className === 'proc-name').map((n) => n.textContent) };
}
const proc = (pid, exe, more) => ({ pid, exe, path: `C:\\Apps\\${exe}`, depth: 0, kind: '', route: { by: 'rules', to: 'direct' }, ...more });
const P = (key, name, procs, more) => ({ key, name, main: procs[0]?.path ?? `C:\\Apps\\${name}.exe`, where: `C:\\Apps\\${name}`, procs, ...more });
const G = (key, name, products, more) => { const list = products[0]?.pid ? [P(key, name, products)] : products; const n = list.reduce((s, p) => s + p.procs.length, 0);
  return { key, name, kind: '', sure: true, count: n, products: list, routes: [{ by: 'rules', to: 'direct' }], proof: [], notes: [], ...more }; };
const openai = (more) => G('family:openai', 'OpenAI', [P('chatgpt', 'ChatGPT', [proc(10, 'ChatGPT.exe', more)]), P('codex', 'Codex', [proc(11, 'codex.exe'), proc(12, 'node.exe', { guest: true, kind: 'shared', depth: 1, from: 'codex.exe' })])], { proof: ['подпись: OpenAI'] });

test('Обновление правит строки на месте', async () => {
  const x = await start([G('a', 'Alpha', [proc(1, 'a.exe')]), openai(), G('z', 'Zeta', [proc(9, 'z.exe')])]);
  assert.deepEqual(x.names(), ['OpenAI', 'Alpha', 'Zeta']);
  assert.match(x.group('OpenAI').textContent, /папка.*3 процесса.*ChatGPT, Codex/s);
  assert.match(x.group('Alpha').textContent, /запущено.*a\.exe — C:\\Apps\\a\.exe/s);
  all(x.group('OpenAI'), (n) => n.tag === 'button')[0].on.click();
  const row = x.group('OpenAI'), kids = all(row, (n) => n.className === 'proc-kid');
  assert.equal(kids.length, 3);
  assert.match(row.textContent, /Почему это одна программа: подпись: OpenAI/);
  assert.match(kids[1].textContent, /codex\.exe PID 11.*C:\\Apps\\codex\.exe.*напрямую · по правилам/s);
  assert.match(kids[2].textContent, /общая оболочка.*запущен программой codex\.exe, правило группы на него не действует/s);
  const was = { row: row.moves, kid: kids[1].moves, seg: all(row, (n) => n.tag === 'seg')[0] };

  // появились соединения, один процесс закрылся, один открылся, рядом возникла новая программа
  x.data.groups = [G('a', 'Alpha', [proc(1, 'a.exe')]), G('b', 'Beta', [proc(5, 'b.exe')]),
    G('family:openai', 'OpenAI', [P('chatgpt', 'ChatGPT', [proc(10, 'ChatGPT.exe', { conns: { direct: 2, 'Финляндия': 1 } })]), P('codex', 'Codex', [proc(11, 'codex.exe'), proc(13, 'codex.exe')])]), G('z', 'Zeta', [proc(9, 'z.exe')])];
  await x.ctx.loadGroups(false);
  assert.deepEqual(x.names(), ['OpenAI', 'Alpha', 'Beta', 'Zeta']);
  assert.equal(x.group('OpenAI'), row, 'строка та же самая');
  assert.equal(row.moves, was.row, 'и её не вынимали из списка');
  const now = all(row, (n) => n.className === 'proc-kid');
  assert.equal(now.length, 3, 'осталась раскрытой');
  assert.equal(now[1], kids[1]); assert.equal(now[1].moves, was.kid);
  assert.equal(all(row, (n) => n.tag === 'seg')[0], was.seg, 'выбор набора не пересоздан');
  assert.match(row.textContent, /Соединения сейчас: напрямую: 2, через Финляндия: 1/);
});

test('Без изменений в документ не пишется ничего', async () => {
  const x = await start([openai(), G('z', 'Zeta', [proc(9, 'z.exe')])]);
  const sum = () => all(x.root, () => true).reduce((n, e) => n + e.writes + e.moves, 0);
  const before = sum();
  await x.ctx.loadGroups(false); await x.ctx.loadGroups(false);
  assert.equal(sum(), before);
});

test('Закрытая программа остаётся в списке, раскрытая строка и порядок сохраняются', async () => {
  const x = await start([G('a', 'Alpha', [proc(1, 'a.exe')]), openai()]);
  all(x.group('OpenAI'), (n) => n.tag === 'button')[0].on.click();
  const row = x.group('OpenAI');
  x.data.groups = [G('a', 'Alpha', [proc(1, 'a.exe')]), G('family:openai', 'OpenAI', [P('chatgpt', 'ChatGPT', []), P('codex', 'Codex', [])])];
  await x.ctx.loadGroups(false);
  assert.equal(x.group('OpenAI'), row);
  assert.match(row.textContent, /ChatGPT[\s\S]*не запущена[\s\S]*Codex[\s\S]*не запущена/);
  assert.equal(all(row, (n) => n.tag === 'seg').length, 1, 'набор можно выбрать и у закрытой программы');
});

test('Неподтверждённая программа и заметки видны, набора для неё нет', async () => {
  const x = await start([G('maybe:claude', 'claude.exe', [proc(3, 'claude.exe')], { sure: false, why: 'Назван как «Anthropic», но файл не подписан издателем' }),
    G('family:riot', 'Riot Games', [proc(4, 'VALORANT.exe'), proc(5, 'vgc.exe', { kind: 'anticheat' })], { notes: ['Игра с античитом идёт не напрямую.'], game: true })]);
  assert.match(x.group('claude.exe').textContent, /не подтверждено.*не подписан издателем/s);
  assert.equal(all(x.group('claude.exe'), (n) => n.tag === 'seg').length, 0);
  const warn = all(x.group('Riot'), (n) => n.textContent === 'важно')[0];
  assert.match(warn.attrs.title, /идёт не напрямую/);
  all(x.group('Riot'), (n) => n.tag === 'button')[0].on.click();
  assert.match(x.group('Riot').textContent, /идёт не напрямую/, 'под стрелкой сказано целиком');
  all(x.group('Riot'), (n) => n.tag === 'seg')[0].pick('direct');
  assert.deepEqual(JSON.parse(JSON.stringify(x.chosen)), [['family:riot', 'direct']]);
});

test('Поиск и фильтры прячут строки, но не забывают их', async () => {
  const x = await start([openai(), G('z', 'Zeta', [proc(9, 'z.exe', { conns: { direct: 1 } })]), G('system', 'Windows', [proc(20, 'svchost.exe', { kind: 'system' })], { kind: 'system' }), G('q', 'Погода', [P('q', 'Погода', [])], { quiet: true })]);
  assert.deepEqual(x.names(), ['OpenAI', 'Zeta'], 'процессы Windows и встроенные программы не мешают');
  const row = x.group('Zeta'), input = all(x.root, (n) => n.tag === 'input')[0], chip = (name) => all(x.root, (n) => n.className.startsWith('chip') && n.textContent === name)[0];
  input.on.input({ target: { value: 'codex' } });
  assert.deepEqual(x.names(), ['OpenAI']);
  input.on.input({ target: { value: 'погода' } });
  assert.deepEqual(x.names(), ['Погода'], 'поиском находится всё');
  input.on.input({ target: { value: '' } });
  assert.equal(x.group('Zeta'), row);
  chip('Запущенные').on.click();
  assert.deepEqual(x.names(), ['OpenAI', 'Zeta']);
  chip('Фоновые и Windows').on.click();
  assert.deepEqual(x.names(), ['Windows']);
});

test('Папки выше отдельных программ, настроенные выше остальных; строка не переезжает из-под курсора', async () => {
  const x = await start([G('a', 'Alpha', [proc(1, 'a.exe')]), G('b', 'Beta', [P('b', 'Beta', [])]), G('c', 'Cs2', [proc(4, 'cs2.exe')], { game: true, files: 2 }), openai(), G('z', 'Zeta', [P('z', 'Zeta', [])], { set: 'direct' })]);
  assert.deepEqual(x.names(), ['Cs2', 'OpenAI', 'Zeta', 'Alpha', 'Beta']);
  assert.match(x.root.textContent, /OpenAI[\s\S]*Отдельные программы[\s\S]*Zeta/);
  assert.match(x.root.textContent, /Найдено: 5 · Настроенные: 1/);
  const row = x.group('Zeta'), at = row.moves;
  assert.ok(row.className.includes(' on'), 'настроенная обведена');
  // программу вернули «по правилам», другая запустилась: порядок прежний
  x.data.groups = [G('a', 'Alpha', [proc(1, 'a.exe')]), G('b', 'Beta', [proc(8, 'b.exe')]), G('c', 'Cs2', [proc(4, 'cs2.exe')], { game: true, files: 2 }), openai(), G('z', 'Zeta', [P('z', 'Zeta', [])])];
  await x.ctx.loadGroups(false);
  assert.deepEqual(x.names(), ['Cs2', 'OpenAI', 'Zeta', 'Alpha', 'Beta']);
  assert.equal(row.moves, at);
  // фильтр сменили — порядок считается заново
  all(x.root, (n) => n.className.startsWith('chip') && n.textContent === 'Приложения')[0].on.click();
  assert.deepEqual(x.names(), ['OpenAI', 'Alpha', 'Beta', 'Zeta']);
});

test('Стрелка есть у каждой строки: под ней набор и процессы, а сервер виден сразу', async () => {
  const x = await start([G('a', 'Alpha', [proc(1, 'a.exe')], { set: 'vpn' }), G('b', 'Beta', [P('b', 'Beta', [])]), openai()]);
  for (const name of ['Alpha', 'Beta', 'OpenAI']) assert.equal(all(x.group(name), (n) => n.className === 'proc-caret').length, 1, name);
  assert.equal(all(x.group('Alpha'), (n) => n.tag === 'server').length, 1);
  assert.equal(all(x.root, (n) => n.tag === 'sets').length, 0, 'выбор набора строится, только когда строку раскрыли');
  all(x.group('Alpha'), (n) => n.className === 'proc-caret')[0].on.click();
  assert.equal(all(x.group('Alpha'), (n) => n.tag === 'sets').length, 1);
  assert.match(x.group('Alpha').textContent, /a\.exe PID 1/);
});

test('Программы, которых нет на компьютере, собраны в одну строку в конце', async () => {
  const stray = (exe, set) => ({ ...G('exe:' + exe, exe.replace('.exe', ''), [P('exe:' + exe, exe, [], { main: '', where: exe })]), stray: true, manual: true, exes: [exe], set });
  const x = await start([stray('putty.exe', 'direct'), { ...stray('mstsc.exe', 'direct'), here: true }, stray('game.exe', 'direct'), G('a', 'Alpha', [proc(1, 'a.exe')])]);
  assert.deepEqual(x.names(), ['mstsc', 'Alpha', 'Нет на этом компьютере'], 'часть Windows — обычная строка');
  assert.match(x.group('Нет на').textContent, /2 программы.*putty, game/s);
  assert.deepEqual(JSON.parse(JSON.stringify(x.ctx.PV.groups.at(-1).keys)), ['exe:putty.exe', 'exe:game.exe']);
  x.data.groups = [stray('game.exe', 'direct')];
  await x.ctx.loadGroups(false);
  assert.match(x.group('game').textContent, /среди установленных не найдена · game\.exe/, 'одна — без папки');
  x.data.groups = [stray('putty.exe', 'direct'), stray('ssh.exe', 'vpn')];
  await x.ctx.loadGroups(false);
  assert.equal(x.ctx.PV.groups[0].mixed, true, 'маршруты разные');
});

test('Две страницы читают один список, а поиск, выбор и порядок у каждой свои', async () => {
  const x = await start([openai({}), G('z', 'Zeta', [proc(9, 'z.exe')], { guards: ['Vanguard'], files: 2 })]);
  const zap = x.ctx.procView(x.ctx.ZV, { ...x.ops, picked: 'Выбрано', views: ['all', 'set'], chosen: (g) => g.key === 'z', fold: (l) => l.filter((g) => !g.kind), title: 'Свои программы', body: () => new El('domains') });
  const names = () => all(zap, (n) => n.className === 'proc-name').map((n) => n.textContent);
  assert.deepEqual(names(), ['Zeta', 'OpenAI'], 'выбранное для Zapret выше');
  assert.deepEqual(x.names(), ['OpenAI', 'Zeta'], 'а в «Приложениях» порядок прежний');
  assert.match(zap.textContent, /Свои программы[\s\S]*Выбрано · 1[\s\S]*Найдено: 2 · Выбрано: 1[\s\S]*Zeta[\s\S]*античит: Vanguard/);
  assert.doesNotMatch(zap.textContent, /Фоновые и Windows/);
  all(zap, (n) => n.tag === 'input')[0].on.input({ target: { value: 'codex' } });
  assert.deepEqual(names(), ['OpenAI']); assert.deepEqual(x.names(), ['OpenAI', 'Zeta']);
  // обновление идёт той странице, что открыта
  x.ctx.setPage('zapret');
  x.data.groups = [openai({}), G('n', 'Codex helper', [proc(5, 'n.exe')])];
  await x.ctx.loadGroups(false);
  assert.deepEqual(names(), ['OpenAI', 'Codex helper']);
});

test('Перерисовка страницы не вынимает список из документа', async () => {
  const x = await start([openai()]);
  const { h, swapAround } = x.ctx, box = h('div', {}, h('h1', {}, 'старый'), x.root, h('p', {}, 'старый'));
  const moves = x.root.moves;
  assert.equal(swapAround(box, [h('h1', {}, 'новый'), false, [x.root], h('p', {}, 'новый')], x.root), true);
  assert.equal(x.root.moves, moves);
  assert.deepEqual(box.childNodes.map((c) => (c === x.root ? 'список' : c.textContent)), ['новый', 'список', 'новый']);
  assert.equal(swapAround(box, [h('h1', {}, 'без списка')], x.root), false);
  assert.equal(swapAround(undefined, [x.root], x.root), false);
});
