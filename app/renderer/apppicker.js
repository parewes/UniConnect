'use strict';
/* =====================================================================
   Каталог программ и игр и выбор «как в INCY».
   Один компонент на две вкладки («Zapret» и «Приложения»): установленные
   программы (реестр, меню «Пуск», Steam, Epic), запущенные процессы, поиск,
   фильтры, «Добавить файл…», «Вручную», обновление, импорт и экспорт,
   счётчик выбранного, очистка.
   Хелперы (h, call, toast, safe, Chip, Switch, render) берутся из app.js:
   они нужны только в момент отрисовки, когда app.js уже загружен.
   ===================================================================== */

const CAT = { installed: null, running: null, loading: false, error: '', at: 0 };
const PK = {}; // состояние каждого списка: поиск, фильтр, сколько строк показано, раскрытая строка

async function loadCatalog(force = false) {
  if (CAT.loading) return;
  CAT.loading = true; CAT.error = '';
  try {
    const [inst, run] = await Promise.all([
      call('scanInstalledApps', force).catch((e) => { CAT.error = e.message; return null; }),
      call('scanApps').catch(() => null),
    ]);
    CAT.installed = Array.isArray(inst) ? inst : (CAT.installed ?? []);
    CAT.running = Array.isArray(run) ? run : (CAT.running ?? []);
    CAT.at = Date.now();
  } finally { CAT.loading = false; render(); }
  loadIcons();
}

// настоящие иконки из exe (в окне UniConnect); без них остаются цветные буквы
async function loadIcons() {
  const paths = [...new Set([...(CAT.installed ?? []), ...(CAT.running ?? [])].map((x) => x?.path).filter(Boolean))]
    .filter((p) => !(p in (CAT.icons ?? {})));
  if (!paths.length) return;
  const got = await call('appIcons', paths).catch(() => null);
  if (!got || typeof got !== 'object') return;
  CAT.icons = { ...(CAT.icons ?? {}), ...Object.fromEntries(paths.map((p) => [p, got[p] ?? null])) };
  if (Object.keys(got).length) render();
}
// путь к exe по имени процесса: из установленных или запущенных программ
function pathOf(exe) {
  const k = exeKey(exe);
  return [...(CAT.installed ?? []), ...(CAT.running ?? [])].find((x) => exeKey(x?.exe) === k && x.path)?.path ?? '';
}
const iconOf = (path) => (path && CAT.icons?.[path]) || null;

const exeKey = (s) => String(s ?? '').toLowerCase();

// Античит ('service') или игра с ним ('game'): идут мимо VPN и Zapret. Сам античит Zapret не трогает и при выключенной настройке.
function antiCheatOf(exe, forZapret = false) {
  const a = S.zapret?.antiCheat, k = exeKey(exe), has = (list) => (list ?? []).some((x) => exeKey(x) === k);
  if (!forZapret && !a?.direct) return null; // маршрут игры выбирает человек; Zapret её пакеты не меняет в любом случае
  return has(a?.services) ? 'service' : has(a?.games) ? 'game' : null;
}

/* Папки: игра и всё, что ходит в сеть вместе с ней (лаунчер, античит, голос, помощники).
   Один переключатель — сразу для всех процессов, искать их по одному не нужно. */
const APP_FOLDERS = [
  { id: 'valorant', name: 'Valorant + Riot Client', kind: 'game', hint: 'Игра, Riot Client, античит Vanguard; голосовой чат Vivox идёт из самой игры',
    exes: ['VALORANT.exe', 'VALORANT-Win64-Shipping.exe', 'Live.exe', 'RiotClientServices.exe', 'Riot Client.exe', 'RiotClientUx.exe', 'RiotClientUxRender.exe', 'RiotClientCrashHandler.exe', 'vgc.exe', 'vgtray.exe'] },
  { id: 'lol', name: 'League of Legends', kind: 'game', hint: 'Клиент, игра и Riot Client',
    exes: ['LeagueClient.exe', 'LeagueClientUx.exe', 'LeagueClientUxRender.exe', 'League of Legends.exe', 'RiotClientServices.exe', 'RiotClientUx.exe', 'RiotClientCrashHandler.exe'] },
  { id: 'cs2', name: 'Counter-Strike 2', kind: 'game', hint: 'Игра и старый CS:GO', exes: ['cs2.exe', 'csgo.exe'] },
  { id: 'faceit', name: 'FACEIT', kind: 'game', hint: 'Клиент FACEIT и античит', exes: ['FACEIT.exe', 'faceitclient.exe', 'FaceitService.exe'] },
  { id: 'roblox', name: 'Roblox', kind: 'game', hint: 'Игра, лаунчер, Roblox Studio и обработчик сбоев (голос и чат идут из самой игры)',
    exes: ['RobloxPlayerBeta.exe', 'RobloxPlayerLauncher.exe', 'RobloxPlayerInstaller.exe', 'RobloxStudioBeta.exe', 'RobloxStudioLauncherBeta.exe', 'RobloxStudioInstaller.exe', 'RobloxCrashHandler.exe'] },
  { id: 'fortnite', name: 'Fortnite', kind: 'game', hint: 'Игра и лаунчер',
    exes: ['FortniteLauncher.exe', 'FortniteClient-Win64-Shipping.exe', 'FortniteClient-Win64-Shipping_EAC_EOS.exe', 'FortniteClient-Win64-Shipping_BE.exe'] },
  { id: 'tarkov', name: 'Escape from Tarkov', kind: 'game', hint: 'Игра и лаунчер BSG', exes: ['BsgLauncher.exe', 'EscapeFromTarkov.exe'] },
  { id: 'steam', name: 'Steam', kind: 'game', hint: 'Клиент, встроенный браузер и служба', exes: ['steam.exe', 'steamwebhelper.exe', 'steamservice.exe'] },
  { id: 'epic', name: 'Epic Games', kind: 'game', hint: 'Лаунчер и онлайн-сервисы Epic', exes: ['EpicGamesLauncher.exe', 'EpicWebHelper.exe', 'EpicOnlineServicesHost.exe'] },
  { id: 'battlenet', name: 'Battle.net', kind: 'game', hint: 'Клиент Blizzard и агент обновлений', exes: ['Battle.net.exe', 'Agent.exe', 'BlizzardError.exe'] },
  { id: 'discord', name: 'Discord', kind: 'app', hint: 'Discord, PTB, Canary и помощники (голос и стримы идут из них же)',
    exes: ['Discord.exe', 'DiscordPTB.exe', 'DiscordCanary.exe', 'DiscordDevelopment.exe', 'Discord Helper.exe', 'DiscordHookHelper.exe', 'DiscordHookHelper64.exe'] },
  { id: 'telegram', name: 'Telegram', kind: 'app', hint: 'Telegram Desktop и популярные клиенты', exes: ['Telegram.exe', 'AyuGram.exe', 'Kotatogram.exe', '64Gram.exe'] },
  { id: 'remote', name: 'Удалённый доступ', kind: 'app', hint: 'SSH, RDP, AnyDesk, TeamViewer, RustDesk, Parsec, Radmin, Sunshine/Moonlight. Лучше «Напрямую»: без лагов и с доступом к домашней сети',
    exes: ['mstsc.exe', 'ssh.exe', 'putty.exe', 'kitty.exe', 'WinSCP.exe', 'MobaXterm.exe', 'Termius.exe', 'AnyDesk.exe', 'TeamViewer.exe', 'TeamViewer_Service.exe', 'rustdesk.exe', 'parsecd.exe', 'pservice.exe', 'Radmin.exe', 'RServer3.exe', 'sunshine.exe', 'Moonlight.exe', 'vncviewer.exe', 'tvnviewer.exe', 'msrdc.exe', 'RDCMan.exe', 'Royal TS.exe', 'mRemoteNG.exe', 'chrome_remote_desktop_host.exe', 'remoting_host.exe'] },
  { id: 'spotify', name: 'Spotify', kind: 'app', hint: 'Приложение Spotify', exes: ['Spotify.exe', 'SpotifyWebHelper.exe'] },
];
// Состояние папки по выбранным: все процессы с одним значением → оно, иначе null (смешано)
function folderState(f, sel, valueOf) {
  const vals = f.exes.map((e) => valueOf(sel.get(exeKey(e))));
  return vals.every((v) => v === vals[0]) ? vals[0] : null;
}

// Склеивает установленные, запущенные и уже выбранные программы в один список (ключ — имя exe)
function catalogRows(selected) {
  const rows = new Map();
  const get = (exe) => {
    const k = exeKey(exe);
    if (!rows.has(k)) rows.set(k, { exe, title: exe, path: '', source: '', kind: 'app', running: false, known: null, listed: false });
    return rows.get(k);
  };
  for (const a of CAT.installed ?? []) {
    if (!a?.exe) continue;
    const r = get(a.exe);
    r.cat = true;
    r.listed = true; r.title = a.title || a.name || r.title; r.path ||= a.path || ''; r.source = a.source || r.source;
    if (a.kind === 'game') r.kind = 'game';
  }
  for (const p of CAT.running ?? []) {
    if (!p?.exe) continue;
    const r = get(p.exe);
    r.cat = true;
    r.running = true; r.known ||= p.known ?? null;
    if (p.known) { r.listed = true; if (p.known.kind === 'game') r.kind = 'game'; }
  }
  for (const e of selected.values()) { // выбранное показываем всегда, даже если его нет в каталоге
    if (!e?.exe) continue;
    const r = get(e.exe);
    r.listed = true; r.path = e.path || r.path; // путь, указанный человеком, важнее найденного
    if (!r.cat || /вручную|файл/i.test(e.source ?? '')) r.manual = true; // добавлено руками: файлом или по имени
    if (e.name && r.title === r.exe) r.title = e.name;
    if (e.known && !r.known) r.known = e.known;
  }
  return rows;
}

// папка-заготовка показывается, только если программа или игра есть на компьютере (или уже выбрана)
function folderInstalled(f) {
  const have = new Set([...(CAT.installed ?? []), ...(CAT.running ?? [])].map((x) => exeKey(x?.exe)).filter(Boolean));
  if (f.exes.some((e) => have.has(exeKey(e)))) return true;
  const word = f.name.split(/[\s+/]/)[0].toLowerCase();
  return word.length >= 4 && (CAT.installed ?? []).some((x) => String(x?.title || x?.name || '').toLowerCase().startsWith(word));
}

const hueOf = (s) => { let x = 7; for (const c of String(s)) x = (x * 31 + c.codePointAt(0)) >>> 0; return x % 360; };
const avatar = (title, path = '') => {
  const img = iconOf(path);
  return img ? h('div', { class: 'avatar img' }, h('img', { src: img, alt: '' }))
    : h('div', { class: 'avatar', style: `background:hsl(${hueOf(title)} 52% 40%)` }, [...String(title).trim()][0]?.toUpperCase() ?? '?');
};
// аватарка папки: иконка главной программы (первой найденной на компьютере) с маленьким значком папки
const folderAvatar = (f, onclick) => {
  // иконка: по exe из папки, а если не нашлась — по названию программы («Telegram Desktop» → папка «Telegram»)
  const word = f.name.split(/[\s+/]/)[0].toLowerCase();
  const byTitle = [...(CAT.installed ?? [])].filter((x) => x?.path && String(x.title || x.name || '').toLowerCase().startsWith(word)).map((x) => x.path);
  const img = iconOf([...f.exes.map(pathOf), ...byTitle].find((p) => iconOf(p)));
  return h('div', { class: 'avatar folder-av' + (img ? ' img' : ''), style: img ? null : `background:hsl(${hueOf(f.name)} 52% 40%)`, title: 'Папка: нажмите, чтобы увидеть процессы', onclick },
    img ? h('img', { src: img, alt: '' }) : [...f.name][0].toUpperCase(),
    h('span', { class: 'av-badge' }, icon('folder', 11)));
};

// Ввод вручную: «game.exe», «C:\Games\x\game.exe», несколько строк или через запятую
function parseManual(text) {
  return String(text ?? '').split(/[\r\n,;]+/).map((t) => t.trim().replace(/^"+|"+$/g, '')).filter(Boolean).map((t) => {
    let exe = t.split(/[\\/]/).pop();
    if (!/\.[a-z0-9]{1,5}$/i.test(exe)) exe += '.exe';
    return { name: exe.replace(/\.[^.]+$/, ''), exe, path: /[\\/]/.test(t) ? t : '', source: 'Вручную', kind: 'app' };
  }).filter((r) => r.exe.length > 4);
}

// Импорт: JSON-массив, объект с полем apps/custom/list либо просто список имён по строкам
function parseImport(text) {
  const t = String(text ?? '').trim();
  if (!t) return [];
  try {
    const j = JSON.parse(t);
    const arr = Array.isArray(j) ? j : (j?.apps ?? j?.custom ?? j?.list ?? []);
    return arr.flatMap((x) => {
      if (typeof x === 'string') return parseManual(x);
      const base = parseManual(x?.path || x?.exe || '')[0];
      if (!base) return [];
      return [{ ...base, name: x.name || base.name, path: x.path || base.path, domains: Array.isArray(x.domains) ? x.domains : undefined, source: 'Импорт' }];
    });
  } catch { return parseManual(t); }
}

function downloadText(name, text) {
  const a = h('a', { href: URL.createObjectURL(new Blob([text], { type: 'application/json' })), download: name });
  document.body.append(a); a.click(); a.remove();
}

/* o = {
     id, title, subtitle, selectedLabel,
     selected: () => Map(exeKey → { exe, name?, path?, known? }),
     control: (row, sel, ctx) => node           // правая часть строки (по умолчанию переключатель)
     detail:  (row, sel, ctx) => node | null    // раскрывающаяся часть под строкой
     onToggle: (row, on) => Promise,            // для переключателя по умолчанию
     onAdd: (rows) => Promise, onClear: () => Promise,
     exportData: () => any, fileName, fileTitle, emptyHint
   } */
function appPicker(o) {
  const st = (PK[o.id] ??= { q: '', f: 'all', limit: 60, manual: false, open: '' });
  if (typeof enter !== 'undefined' && enter) st.orderFor = null; // открыли вкладку заново — порядок строк пересчитывается
  if (CAT.installed === null && !CAT.loading) loadCatalog(false);

  const chipsBox = h('div', { class: 'flex pchips' });
  const info = h('div', { class: 'meta pinfo' });
  const listBox = h('div', { class: 'plist' });
  const ctx = { st, rebuild: () => rebuild(), toggleOpen: (k) => { st.open = st.open === k ? '' : k; rebuild(); } };
  const FILTERS = [['all', 'Все'], ['game', 'Игры'], ['app', 'Приложения'], ['running', 'Запущенные'], ['manual', 'Вручную'], ['sel', o.selectedLabel ?? 'Выбранные']];

  const folderNode = (f, sel) => {
    const key = 'folder:' + f.id;
    const on = f.exes.filter((e) => sel.has(exeKey(e))).length;
    const control = o.folderControl ? o.folderControl(f, sel, ctx)
      : Switch(folderState(f, sel, (x) => !!x) === true, safe(async (v) => { await o.onFolder(f, v); }));
    const open = st.open === key;
    const extra = o.folderExtra?.(f, sel, ctx);
    return h('div', { class: 'pitem pfolder' + (on ? ' on' : '') },
      h('div', { class: 'prow' },
        folderAvatar(f, () => ctx.toggleOpen(key)),
        h('div', { class: 'grow', style: 'cursor:pointer', onclick: () => ctx.toggleOpen(key) },
          h('div', { class: 'title ellipsis' }, f.name, ' ',
            h('span', { class: 'tag folder' }, 'папка'),
            f.kind === 'game' && h('span', { class: 'tag game' }, 'игра'),
            h('span', { class: 'tag' }, on ? `выбрано ${on} из ${f.exes.length}` : `${f.exes.length} процессов`)),
          extra ? h('div', { class: 'meta pextra', onclick: (e) => e.stopPropagation() }, extra)
            : h('div', { class: 'meta ellipsis', title: f.exes.join(', ') }, f.hint)),
        control),
      open && h('div', { class: 'pdetail' }, h('div', { class: 'chips-wrap' }, f.exes.map((e) => h('span', { class: 'tag' + (sel.has(exeKey(e)) ? ' hi' : '') }, e)))));
  };

  const rowNode = (r, sel) => {
    const key = exeKey(r.exe);
    const control = o.control ? o.control(r, sel, ctx)
      : Switch(!!sel, safe(async (on) => { await o.onToggle(r, on); }));
    const detail = st.open === key ? o.detail?.(r, sel, ctx) : null;
    const extra = o.extra?.(r, sel, ctx);
    return h('div', { class: 'pitem' + (sel ? ' on' : ''), onclick: () => st.kept?.set(key, r) },
      h('div', { class: 'prow' },
        avatar(r.title, r.path),
        h('div', { class: 'grow' },
          h('div', { class: 'title ellipsis' }, r.title, ' ',
            r.kind === 'game' && h('span', { class: 'tag game' }, 'игра'),
            r.known && h('span', { class: 'tag ' + (r.known.kind ?? '') }, r.known.label),
            r.source && h('span', { class: 'tag' }, r.source),
            r.running && h('span', { class: 'tag run' }, 'запущено')),
          extra ? h('div', { class: 'meta pextra' }, extra)
            : h('div', { class: 'meta ellipsis', title: r.path || r.exe }, r.path ? `${r.exe} — ${r.path}` : r.exe)),
        control),
      detail && h('div', { class: 'pdetail' }, detail));
  };

  function rebuild() {
    const sel = o.selected();
    const rows = catalogRows(sel);
    const q = st.q.trim().toLowerCase();
    let list = [...rows.values()].filter((r) => {
      const isSel = sel.has(exeKey(r.exe));
      if (st.f === 'sel') return isSel;
      if (st.f === 'running') return r.running;
      if (st.f === 'manual') return !!r.manual;
      if (!r.listed && !q && !isSel) return false; // «Все»: служебные процессы без поиска не показываем
      if (st.f === 'game') return r.kind === 'game';
      if (st.f === 'app') return r.kind !== 'game';
      return true;
    });
    if (q) list = list.filter((r) => [r.title, r.exe, r.path, r.source, r.known?.label].some((x) => String(x ?? '').toLowerCase().includes(q)));
    list.sort((a, b) => (sel.has(exeKey(b.exe)) - sel.has(exeKey(a.exe))) || (b.running - a.running) || a.title.localeCompare(b.title, 'ru'));
    // пока вкладка, фильтр и поиск те же, строки стоят на местах: настроенная программа не переезжает наверх из-под курсора
    const view = `${st.f}|${q}|${CAT.at}`;
    if (st.orderFor !== view) { st.orderFor = view; st.order = new Map(); st.kept = new Map(); }
    // программы нет в каталоге и её вернули «по правилам»: строка, по которой щёлкнули, не исчезает из-под курсора
    for (const [k, r] of st.kept) if (st.order.has(k) && !list.some((x) => exeKey(x.exe) === k)) list.push(r);
    for (const r of list) if (!st.order.has(exeKey(r.exe))) st.order.set(exeKey(r.exe), st.order.size);
    list.sort((a, b) => st.order.get(exeKey(a.exe)) - st.order.get(exeKey(b.exe)));

    // папки — сверху; в «Выбранных» только те, где что-то выбрано
    const folders = (o.onFolder || o.folderControl) && st.f !== 'running' && st.f !== 'manual' ? APP_FOLDERS.filter((f) => {
      const picked = f.exes.some((e) => sel.has(exeKey(e)));
      if (!picked && !folderInstalled(f)) return false; // игры и программы, которых нет на компьютере, не предлагаем
      if (st.f === 'game' && f.kind !== 'game') return false;
      if (st.f === 'app' && f.kind === 'game') return false;
      if (st.f === 'sel' && !f.exes.some((e) => sel.has(exeKey(e)))) return false;
      return !q || [f.name, f.hint, ...f.exes].some((x) => x.toLowerCase().includes(q));
    }) : [];
    chipsBox.replaceChildren(...FILTERS.map(([v, l]) => Chip(v === 'sel' ? `${l} · ${sel.size}` : l, st.f === v, () => { st.f = v; st.limit = 60; rebuild(); })));
    const shown = list.slice(0, st.limit);
    const emptyText = CAT.loading && CAT.installed === null ? 'Ищу установленные программы и игры…'
      : st.f === 'sel' ? 'Пока ничего не выбрано. Включите переключатель у нужной программы или добавьте файл.'
      : st.f === 'manual' ? 'Здесь будут программы, добавленные вручную или файлом: кнопки «Вручную» и «Добавить файл…» выше.'
      : q ? 'Ничего не найдено. Программу можно добавить вручную или файлом.'
      : (o.emptyHint ?? 'Список пуст. Нажмите «Обновить» или добавьте файл.');
    listBox.replaceChildren(...[
      ...folders.map((f) => folderNode(f, sel)),
      folders.length && shown.length && h('div', { class: 'psep' }, 'Отдельные программы'),
      ...shown.map((r) => rowNode(r, sel.get(exeKey(r.exe)))),
      list.length > shown.length && h('button', { class: 'btn small more', onclick: () => { st.limit += 100; rebuild(); } }, `Показать ещё (${list.length - shown.length})`),
      !list.length && !folders.length && h('div', { class: 'sub pempty' }, emptyText),
    ].filter(Boolean));
    if (typeof glide === 'function') glide(listBox); // поиск и фильтр строят список заново — бегунки ставим на место
    info.textContent = [`Найдено: ${list.length}`,`${o.selectedLabel ?? 'Выбрано'}: ${sel.size}`, CAT.loading ? 'обновляю список…' : '', CAT.error ? `ошибка: ${CAT.error}` : ''].filter(Boolean).join(' · ');
  }

  const search = h('input', { type: 'text', placeholder: 'Поиск по названию, файлу или пути…', value: st.q, oninput: (e) => { st.q = e.target.value; st.limit = 60; rebuild(); } });

  const addFiles = safe(async () => {
    const rows = await call('pickFiles', { title: o.fileTitle ?? 'Выберите программу или игру', multi: true });
    if (!rows?.length) return;
    await o.onAdd(rows);
    toast(rows.length === 1 ? `Добавлено: ${rows[0].exe}` : `Добавлено файлов: ${rows.length}`);
  });

  const manualInput = h('input', { type: 'text', placeholder: 'game.exe или C:\\Games\\Game\\game.exe, можно несколько через запятую' });
  const addManual = safe(async () => {
    const rows = parseManual(manualInput.value);
    if (!rows.length) { toast('Введите имя программы, например game.exe', true); return; }
    await o.onAdd(rows);
    manualInput.value = '';
    toast(rows.length === 1 ? `Добавлено: ${rows[0].exe}` : `Добавлено: ${rows.length}`);
  });
  manualInput.addEventListener('keydown', (e) => { if (e.key === 'Enter') addManual(); });
  const manualRow = h('div', { class: 'flex pmanual' + (st.manual ? '' : ' hide') }, h('div', { class: 'grow' }, manualInput), h('button', { class: 'btn primary', onclick: addManual }, 'Добавить'));

  const exportJson = safe(async () => {
    const text = JSON.stringify(o.exportData(), null, 2);
    await call('copy', text).catch(() => {});
    try { downloadText(o.fileName ?? 'uniconnect-apps.json', text); toast('Список сохранён в файл и скопирован в буфер обмена'); }
    catch { toast('Список скопирован в буфер обмена'); }
  });
  const fileInput = h('input', { type: 'file', accept: '.json,.txt,application/json,text/plain', style: 'display:none', onchange: safe(async (e) => {
    const f = e.target.files?.[0];
    if (!f) return;
    const text = await f.text(); e.target.value = '';
    const rows = parseImport(text);
    if (!rows.length) { toast('В файле не нашлось ни одной программы', true); return; }
    await o.onAdd(rows);
    toast(`Импортировано: ${rows.length}`);
  }) });

  const tools = h('div', { class: 'flex ptools' },
    h('button', { class: 'btn primary', onclick: addFiles }, icon('plus', 16), ' Добавить файл…'),
    h('button', { class: 'btn', onclick: () => { st.manual = !st.manual; manualRow.className = 'flex pmanual' + (st.manual ? '' : ' hide'); if (st.manual) manualInput.focus?.(); } }, 'Вручную'),
    h('button', { class: 'btn', title: 'Заново найти установленные программы и игры', onclick: () => { loadCatalog(true); rebuild(); } }, icon('refresh', 16), ' Обновить'),
    h('div', { class: 'grow' }),
    h('button', { class: 'btn', onclick: () => fileInput.click() }, 'Импорт'),
    h('button', { class: 'btn', onclick: exportJson }, 'Экспорт'),
    h('button', { class: 'btn danger', onclick: safe(async () => { if (o.selected().size && await ask('Очистить список выбранного?')) { st.kept = new Map(); await o.onClear(); toast('Список очищен'); } }) }, 'Очистить'),
    fileInput);

  rebuild();
  return h('div', { class: 'card picker' },
    h('div', { class: 'panel-head' }, h('div', { class: 'grow' }, h('div', { class: 'title' }, o.title), o.subtitle && h('div', { class: 'sub' }, o.subtitle))),
    h('div', { class: 'psearch' }, search), chipsBox, tools, manualRow, info, listBox);
}
