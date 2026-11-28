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
}

const exeKey = (s) => String(s ?? '').toLowerCase();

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
    r.listed = true; r.title = a.title || a.name || r.title; r.path ||= a.path || ''; r.source = a.source || r.source;
    if (a.kind === 'game') r.kind = 'game';
  }
  for (const p of CAT.running ?? []) {
    if (!p?.exe) continue;
    const r = get(p.exe);
    r.running = true; r.known ||= p.known ?? null;
    if (p.known) { r.listed = true; if (p.known.kind === 'game') r.kind = 'game'; }
  }
  for (const e of selected.values()) { // выбранное показываем всегда, даже если его нет в каталоге
    if (!e?.exe) continue;
    const r = get(e.exe);
    r.listed = true; r.path ||= e.path || '';
    if (e.name && r.title === r.exe) r.title = e.name;
    if (e.known && !r.known) r.known = e.known;
  }
  return rows;
}

const hueOf = (s) => { let x = 7; for (const c of String(s)) x = (x * 31 + c.codePointAt(0)) >>> 0; return x % 360; };
const avatar = (title) => h('div', { class: 'avatar', style: `background:hsl(${hueOf(title)} 52% 40%)` }, [...String(title).trim()][0]?.toUpperCase() ?? '?');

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
  if (CAT.installed === null && !CAT.loading) loadCatalog(false);

  const chipsBox = h('div', { class: 'flex pchips' });
  const info = h('div', { class: 'meta pinfo' });
  const listBox = h('div', { class: 'plist' });
  const ctx = { st, rebuild: () => rebuild(), toggleOpen: (k) => { st.open = st.open === k ? '' : k; rebuild(); } };
  const FILTERS = [['all', 'Все'], ['game', 'Игры'], ['app', 'Приложения'], ['running', 'Запущенные'], ['sel', o.selectedLabel ?? 'Выбранные']];

  const rowNode = (r, sel) => {
    const key = exeKey(r.exe);
    const control = o.control ? o.control(r, sel, ctx)
      : Switch(!!sel, safe(async (on) => { await o.onToggle(r, on); }));
    const detail = st.open === key ? o.detail?.(r, sel, ctx) : null;
    return h('div', { class: 'pitem' + (sel ? ' on' : '') },
      h('div', { class: 'prow' },
        avatar(r.title),
        h('div', { class: 'grow' },
          h('div', { class: 'title ellipsis' }, r.title, ' ',
            r.kind === 'game' && h('span', { class: 'tag game' }, 'игра'),
            r.known && h('span', { class: 'tag ' + (r.known.kind ?? '') }, r.known.label),
            r.source && h('span', { class: 'tag' }, r.source),
            r.running && h('span', { class: 'tag run' }, 'запущено')),
          h('div', { class: 'meta ellipsis', title: r.path || r.exe }, r.path ? `${r.exe} — ${r.path}` : r.exe)),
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
      if (!r.listed && !q && !isSel) return false; // «Все»: служебные процессы без поиска не показываем
      if (st.f === 'game') return r.kind === 'game';
      if (st.f === 'app') return r.kind !== 'game';
      return true;
    });
    if (q) list = list.filter((r) => [r.title, r.exe, r.path, r.source, r.known?.label].some((x) => String(x ?? '').toLowerCase().includes(q)));
    list.sort((a, b) => (sel.has(exeKey(b.exe)) - sel.has(exeKey(a.exe))) || (b.running - a.running) || a.title.localeCompare(b.title, 'ru'));

    chipsBox.replaceChildren(...FILTERS.map(([v, l]) => Chip(v === 'sel' ? `${l} · ${sel.size}` : l, st.f === v, () => { st.f = v; st.limit = 60; rebuild(); })));
    const shown = list.slice(0, st.limit);
    const emptyText = CAT.loading && CAT.installed === null ? 'Ищу установленные программы и игры…'
      : st.f === 'sel' ? 'Пока ничего не выбрано. Включите переключатель у нужной программы или добавьте файл.'
      : q ? 'Ничего не найдено. Программу можно добавить вручную или файлом.'
      : (o.emptyHint ?? 'Список пуст. Нажмите «Обновить» или добавьте файл.');
    listBox.replaceChildren(...[
      ...shown.map((r) => rowNode(r, sel.get(exeKey(r.exe)))),
      list.length > shown.length && h('button', { class: 'btn small more', onclick: () => { st.limit += 100; rebuild(); } }, `Показать ещё (${list.length - shown.length})`),
      !list.length && h('div', { class: 'sub pempty' }, emptyText),
    ].filter(Boolean));
    info.textContent = [`Найдено: ${list.length}`, `${o.selectedLabel ?? 'Выбрано'}: ${sel.size}`, CAT.loading ? 'обновляю список…' : '', CAT.error ? `ошибка: ${CAT.error}` : ''].filter(Boolean).join(' · ');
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
    h('button', { class: 'btn danger', onclick: safe(async () => { if (o.selected().size && confirm('Очистить список выбранного?')) { await o.onClear(); toast('Список очищен'); } }) }, 'Очистить'),
    fileInput);

  rebuild();
  return h('div', { class: 'card picker' },
    h('div', { class: 'panel-head' }, h('div', { class: 'grow' }, h('div', { class: 'title' }, o.title), o.subtitle && h('div', { class: 'sub' }, o.subtitle))),
    h('div', { class: 'psearch' }, search), chipsBox, tools, manualRow, info, listBox);
}
