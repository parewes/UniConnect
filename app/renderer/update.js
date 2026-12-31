'use strict';
/* Обновления: карточка в «Настройках», описание выпуска с GitHub и экран, который виден, пока новая версия скачивается и ставится. */

let updBusy = false;
let updNotes = true; // свёрнутое «Что нового» не должно раскрываться от каждой перерисовки

// строка описания: **жирное**, `код` и ссылки — элементами, а не текстом; чужая разметка в окно не попадает
function mdLine(text) {
  const out = [];
  for (const part of String(text).replace(/<[^>]+>/g, '').replace(/!\[[^\]]*\]\([^)]*\)/g, '').replace(/\[([^\]]+)\]\([^)]+\)/g, '$1').split(/(\*\*[^*]+\*\*|`[^`]+`)/)) {
    if (part.startsWith('**')) out.push(h('b', {}, part.slice(2, -2))); else if (part.startsWith('`')) out.push(h('code', {}, part.slice(1, -1))); else if (part) out.push(part);
  }
  return out;
}
// описание выпуска (markdown) → заголовки, пункты и абзацы; таблицы и картинки пропускаются
function mdNotes(text) {
  const out = [];
  for (const line of String(text ?? '').split('\n')) {
    const s = line.trim();
    if (!s || /^\|/.test(s) || /^-{3,}$/.test(s)) continue;
    const kids = mdLine(s.replace(/^#{1,6}\s*|^[-*•]\s+|^>\s*/, ''));
    if (!kids.length) continue;
    out.push(h('div', { class: /^#/.test(s) ? 'upd-h' : /^[-*•]\s/.test(s) ? 'upd-li' : 'upd-p' }, kids));
  }
  return out;
}

/* ---- экран установки ---- */
const UPD_STEPS = ['Скачиваю новую версию', 'Проверяю, что файл целый', 'Выключаю VPN и Zapret', 'Открываю установщик'];
let updScreen = null; // { root, stage }
function updShow() {
  if (updScreen) return;
  const u = S.update ?? {}, rows = UPD_STEPS.map((name) => h('div', { class: 'upd-step' }, h('i', {}, icon('check', 14)), name));
  const bar = h('i'), pct = h('b'), logo = h('div', { class: 'ob-logo' }, h('i', { class: 'ob-ring r1' }), h('i', { class: 'ob-ring r2' }), h('i', { class: 'ob-ring r3' }), h('img', { class: 'appicon', src: iconSrc(S.settings.appIcon), alt: '' }));
  const root = h('div', { class: 'upd-screen', role: 'dialog', 'aria-label': 'Обновление' }, h('div', { class: 'upd-in' }, logo, h('h1', {}, `Обновляюсь до ${u.latest ?? ''}`), h('div', { class: 'sub' }, 'Серверы, подписки и настройки останутся на месте. UniConnect закроется и откроется сам'),
    h('div', { class: 'upd-line' }, bar), h('div', { class: 'upd-steps' }, rows), pct));
  updScreen = { root, rows, bar, pct, stage: u.ready ? 1 : 0 };
  document.body.append(root); updPaint();
}
function updPaint() {
  const x = updScreen;
  if (!x) return;
  const u = S.update ?? {}, p = x.stage > 0 || u.ready ? 1 : u.progress ?? 0;
  if (u.ready && x.stage === 0) x.stage = 1;
  x.bar.style.transform = `scaleX(${p})`;
  x.pct.textContent = x.stage === 0 ? `${Math.round(p * 100)}%${u.size > 0 ? ` из ${(u.size / 2 ** 20).toFixed(0)} МБ` : ''}` : '';
  x.rows.forEach((r, i) => { r.className = 'upd-step' + (i < x.stage ? ' done' : i === x.stage ? ' now' : ''); });
}
function updHide() { const x = updScreen; updScreen = null; if (x) { x.root.classList.add('out'); setTimeout(() => x.root.remove(), 300); } }

const updInstall = () => safe(updInstallRun)();
async function updInstallRun() {
  if (S.status.state === 'on' && !(await ask('Обновление закроет программу и VPN на минуту, потом UniConnect откроется уже новой версией. Продолжить?', { ok: 'Обновить' }))) return;
  if (S.platform && S.platform !== 'win32') { await call('installUpdate'); toast('Открыл страницу выпуска'); return; }
  updShow();
  try {
    if (!S.update?.ready) await call('downloadUpdate');
    if (updScreen) { updScreen.stage = 2; updPaint(); }
    const r = await call('installUpdate');
    if (!r?.started) { updHide(); toast('Открыл страницу выпуска'); return; }
    if (updScreen) { updScreen.stage = 3; updPaint(); }
  } catch (e) { updHide(); throw e; }
}

/* ---- карточка в «Настройках» ---- */
function updateCard() {
  const u = S.update ?? {}, uc = { auto: true, autoInstall: false, ...(S.settings.updates ?? {}) }, win = !S.platform || S.platform === 'win32';
  const setU = (patch) => patchSettings({ updates: { ...uc, ...patch } });
  const run = (fn) => safe(async () => { updBusy = true; draw(); try { await fn(); } finally { updBusy = false; draw(); } });
  const pct = Math.round((u.progress ?? 0) * 100), when = u.checkedAt ? `проверено в ${new Date(u.checkedAt).toLocaleTimeString().slice(0, 5)}` : '', day = u.date ? new Date(u.date).toLocaleDateString('ru-RU') : '';
  const check = run(async () => { const r = await call('checkUpdate'); toast(r.available ? `Доступна версия ${r.latest}` : r.error ? `GitHub: ${r.error}` : r.none ? 'На GitHub пока нет выпусков' : 'Стоит последняя версия', !!r.error); });
  const now = u.available ? `У вас ${u.current}` : u.error ? `Не удалось проверить: ${u.error}` : u.none ? `UniConnect ${u.current} · на GitHub пока нет выпусков` : u.latest ? `UniConnect ${u.current} — последняя версия${when ? ` · ${when}` : ''}` : `UniConnect ${u.current ?? ''}`;
  return h('div', { class: 'card stack upd-card' + (u.available ? ' has' : '') },
    h('div', { class: 'sec-head' }, h('span', { class: 'sec-ico' }, icon(u.available ? 'download' : 'refresh', 20)), h('div', { class: 'grow' }, h('h2', {}, 'Обновления'), h('div', { class: 'sub' }, now)),
      h('button', { class: 'btn small', onclick: () => showWhatsNew(true) }, icon('sparkles', 14), ' Что нового'),
      h('button', { class: 'btn small', disabled: updBusy || u.busy, onclick: check }, icon('refresh', 14), ' Проверить')),
    u.available && h('div', { class: 'upd-box' },
      h('div', { class: 'upd-top' }, h('img', { class: 'appicon', src: iconSrc(S.settings.appIcon), alt: '' }),
        h('div', { class: 'grow' }, h('div', { class: 'upd-ver' }, `UniConnect ${u.latest}`), h('div', { class: 'sub' }, [day && `вышла ${day}`, u.size > 0 && `${(u.size / 2 ** 20).toFixed(1).replace('.', ',')} МБ`].filter(Boolean).join(' · '))),
        !u.busy && (win && !u.assetName ? h('span', { class: 'sub' }, 'В этом выпуске нет установщика для Windows') : h('button', { class: 'btn primary big', disabled: updBusy, onclick: updInstall }, icon('download', 17), win ? (u.ready ? ' Установить' : ' Обновить') : ' Открыть на GitHub'))),
      u.busy && h('div', { class: 'upd-prog' }, h('i', { style: `width:${pct}%` }), h('span', {}, `Скачиваю… ${pct}%`)),
      u.notes && h('details', { class: 'upd-more', open: updNotes, ontoggle: (e) => { updNotes = e.target.open; } }, h('summary', {}, 'Что изменилось', icon('chevron', 15)), h('div', { class: 'upd-notes' }, mdNotes(u.notes))),
      h('div', { class: 'flex' }, win && !u.busy && !u.ready && u.assetName && h('button', { class: 'btn small', disabled: updBusy, onclick: run(async () => { await call('downloadUpdate'); toast('Скачано. Нажмите «Установить», когда удобно'); }) }, 'Только скачать'),
        win && u.url && h('button', { class: 'btn small', onclick: () => openLink(u.url) }, 'Открыть на GitHub'))),
    Row('Проверять GitHub автоматически', 'При запуске и каждые 6 часов. Когда выйдет новая версия, придёт уведомление', Switch(uc.auto !== false, (v) => setU({ auto: v }))),
    win && Row('Устанавливать обновления автоматически', uc.autoInstall ? 'Новая версия скачается и установится автоматически, когда VPN выключен (или сразу после отключения). Серверы и настройки сохраняются' : 'Новая версия скачается и установится автоматически, без кнопки', Switch(!!uc.autoInstall, (v) => setU({ autoInstall: v, auto: v ? true : uc.auto }))),
    h('div', { class: 'flex' }, h('button', { class: 'btn small', onclick: () => openLink('https://github.com/parewes/UniConnect/releases') }, 'Все версии на GitHub')));
}
