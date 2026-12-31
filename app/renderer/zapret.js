'use strict';
/* =====================================================================
   Вкладка «Zapret»: обход блокировок Discord, YouTube и других сервисов.
   Обычно работает собственный модуль ядра (engine: own). Прежний движок,
   winws из внешней сборки, остаётся запасным, если эта сборка есть на ПК.
   Хелперы (h, call, toast, safe, Row, Seg, Switch, icon …) — из app.js.
   ===================================================================== */

let zapDraft = null; // черновик списков (домены / IP / исключения) до нажатия «Сохранить»
let zapCmd = null;   // показанная команда запуска
let zapBusy = '';    // 'pick' | 'update'
let zapLast = null;  // итог последнего автоподбора стратегии

// safe() объявлен в app.js, который грузится позже: обёртки создаём в момент вызова, а не при загрузке файла
const setZ = (patch) => safe((p) => call('setZapret', p))(patch);

const ZAP_SCOPE = [['apps', 'Только выбранное'], ['all', 'Все сервисы Zapret']];
const ZAP_IPSET = [['none', 'Не нужен'], ['loaded', 'Список адресов'], ['any', 'Любые адреса']];
const ZAP_GAME = [['off', 'Выкл'], ['tcp', 'TCP'], ['udp', 'UDP'], ['all', 'TCP и UDP']];

const zapOwn = (z) => z.engine === 'own';
function zapState(z) {
  const r = z.runtime;
  if (zapOwn(z)) {
    const names = zapServiceRows(z).map((r) => r.name);
    if (r.running) return ['on', names.length ? `Работает · ${names.join(', ')}` : 'Работает'];
    if (z.ownState?.asleep && z.enabled) return ['connecting', 'Включён · запустится, когда откроете выбранное приложение'];
    if (r.error) return ['error', 'Не запущен'];
    return z.enabled ? ['connecting', r.starting ? 'Запускается…' : 'Включается…'] : ['off', 'Выключен'];
  }
  if (r.testing) return ['connecting', 'Идёт подбор стратегии…'];
  if (r.starting) return ['connecting', 'Запускается…'];
  if (r.running) return ['on', `Работает · ${zapName(z, r.strategy ?? z.strategy)}${r.pid ? ` · PID ${r.pid}` : ''}`];
  if (z.enabled && z.watch) return ['connecting', 'Включён · запустится, когда откроете выбранное приложение'];
  if (r.error) return ['error', 'Не запущен'];
  return ['off', 'Выключен'];
}

function zapMaster(z) {
  const r = z.runtime, win = S.platform === 'win32';
  const [cls, text] = zapState(z);
  const banners = [];
  if (!win) banners.push(h('div', { class: 'banner warn' }, 'Zapret работает только в Windows (драйвер WinDivert). Здесь можно посмотреть и подготовить настройки.'));
  else if (!S.admin) banners.push(h('div', { class: 'banner warn' }, 'Нет прав администратора: драйвер WinDivert не загрузится. Закройте UniConnect и запустите его через UniConnect.exe или «Запустить.bat», они сами запросят права.'));
  if (!zapOwn(z) && !z.bundle?.dir) banners.push(h('div', { class: 'banner warn' }, h('div', { class: 'title' }, 'Сборка Zapret не найдена'),
    h('div', { class: 'sub' }, 'Положите папку zapret рядом с программой или скачайте свежую сборку: ниже, в блоке «Сборка Zapret».')));
  if (r.running && r.note) banners.push(h('div', { class: 'banner warn small' }, r.note));
  if (r.error) banners.push(h('div', { class: 'banner err' }, r.error,
    h('div', { class: 'flex', style: 'margin-top:8px' }, h('button', { class: 'btn small', onclick: () => { call('copy', r.error); toast('Скопировано'); } }, 'Копировать'))));
  if (zapOthers.length) banners.push(h('div', { class: 'banner warn zap-other' }, h('div', { class: 'grow' }, h('div', { class: 'title' }, `На компьютере работает другой обход: ${zapOthers.join(', ')}`), h('div', { class: 'sub' }, 'Два обхода мешают друг другу. UniConnect остановит его и выключит автозапуск, сами файлы останутся на месте.')),
    h('button', { class: 'btn small primary', onclick: safe(async () => { zapOthers = await call('zapretStopOthers') ?? []; toast(zapOthers.length ? 'Выключить не удалось: закройте его вручную' : 'Другой обход выключен', zapOthers.length > 0); draw(); }) }, 'Выключить его')));
  return [h('div', { class: 'card zap-master' },
    h('div', { class: 'row' },
      h('div', { class: 'zap-ico ' + cls }, icon('bolt', 26)),
      h('div', { class: 'grow' }, h('div', { class: 'title zap-title' }, 'Zapret'), h('div', { class: 'sub state-text ' + cls }, text)),
      Switch(z.enabled, safe(async (v) => { await call('zapretToggle', v); }))),
    h('div', { class: 'sub', style: 'margin-top:8px' }, 'Zapret обходит блокировки Discord, YouTube и других сервисов прямо на вашем компьютере, без VPN-сервера. Он работает вместе с VPN: выбранные приложения идут напрямую, а Zapret снимает блокировку на месте.'),
    zapOwn(z) && h('div', { class: 'sub', style: 'margin-top:6px' }, 'Способ обхода UniConnect подбирает сам: проверяет, что открывается, пробует приёмы по очереди, а если ни один не помог, составляет свои. Удачный запоминается для каждой сети. Правки применяются на ходу, VPN не прерывается.')),
  ...banners];
}

// понятное имя стратегии; в скобках — файл сборки, чтобы можно было найти его в описаниях и на форумах
const zapName = (z, id) => {
  const s = (z.bundle?.strategies ?? []).find((x) => x.id === id);
  return s?.family ? `${s.label} (${String(id).replace(/^general\s*/i, '').replace(/[()]/g, '') || 'general'})` : String(id ?? '');
};
const zapAutoPick = () => safe(zapAutoPickRun)();
async function zapAutoPickRun() {
  zapBusy = 'pick'; zapLast = null; draw();
  try {
    const r = await call('zapretAutoPick');
    zapLast = r;
    if (r.skipped) toast('Без Zapret выбранные приложения и так открываются, подбор не нужен');
    else if (r.cancelled) toast('Подбор отменён');
    else if (r.best && r.best.score === r.total) toast(`Выбрана «${zapName(S.zapret, r.best.id)}»: открывается всё (${r.total} из ${r.total})${r.seconds ? ` за ${Math.round(r.seconds)} с` : ''}`);
    else if (r.best && r.best.score > Math.max(0, r.baseline)) toast(`Выбрана «${zapName(S.zapret, r.best.id)}»: открывается ${r.best.score} из ${r.total}`);
    else toast('Ни одна стратегия не открыла выбранные приложения. Возможно, их блокируют по адресам: попробуйте «Список адресов»', true);
  } finally { zapBusy = ''; draw(); }
}

/* ---- собственный модуль: что настроено и работает ли ---- */
const ZAP_PART = { web: 'Сайт', quic: 'QUIC', voice: 'Голос' };
function zapPart(id, p) {
  const how = p.name ? `«${p.name}»` : '';
  switch (p.state) {
    case 'free': return ['ok', 'работает, обход не понадобился'];
    case 'found': return ['ok', p.of ? `настроено и работает · ${how}, открывается ${p.open} из ${p.of}` : `настроено и работает · ${how}`];
    case 'partial': return ['warn', `работает частично · ${how}, открывается ${p.open} из ${p.of}, без него ${p.before}`];
    case 'set': return ['ok', id === 'voice' ? `настроено · ${how}` : `настроено · ${how}, проверить нечем: у программы нет сайта`];
    case 'offline': return ['warn', 'нет интернета, подбор отложен'];
    case 'ready': return ['ok', 'настроено и работает'];
    case 'nothing': return ['bad', 'не работает: ни один приём не помог. Возможно, сервис закрыт по адресам: тогда нужен VPN'];
    default: return ['', ''];
  }
}
const zapOwnPick = (ids) => safe(async () => {
  zapBusy = 'pick:' + ids[0]; draw();
  try { for (const id of ids) await call('zapretOwnPick', id); toast('Подбор закончен'); } finally { zapBusy = ''; draw(); }
})();
// файлы одной программы (steam, steamwebhelper, steamservice) — одна строка, как в списке ниже
function zapServiceRows(z) {
  const rows = new Map();
  for (const s of z.ownState?.services ?? []) {
    const g = s.exe && PD.list.find((x) => !x.kind && x.sure && x.names?.includes(exeKey(s.exe))), key = g ? 'app:' + g.key : s.service;
    const r = rows.get(key) ?? { name: g?.name ?? s.name, ids: [], searching: false, treated: 0, lines: new Map() };
    r.ids.push(s.service); r.searching ||= !!s.searching; r.treated += s.treated ?? 0;
    for (const [id, p] of Object.entries(s.parts ?? {}).sort(([a], [b]) => Object.keys(ZAP_PART).indexOf(a) - Object.keys(ZAP_PART).indexOf(b))) {
      const [cls, text] = zapPart(id, p);
      if (!text) continue;
      const label = id === 'web' && s.exe ? 'Соединения' : ZAP_PART[id] ?? id, k = `${label}|${cls}|${text}`;
      const line = r.lines.get(k) ?? { cls, text: `${label}: ${text}`, p, who: [] };
      line.who.push(s.name); r.lines.set(k, line);
    }
    rows.set(key, r);
  }
  return [...rows.values()].map((r) => { const lines = [...r.lines.values()]; return { ...r, lines, bad: lines.some((x) => x.cls === 'bad'), ok: lines.length > 0 && lines.every((x) => x.cls === 'ok') }; });
}
const zapOpen = () => { try { return localStorage.getItem('zapStatusOpen') !== '0'; } catch { return true; } };
const zapFlip = () => { try { localStorage.setItem('zapStatusOpen', zapOpen() ? '0' : '1'); } catch { /* нет хранилища */ } draw(); };
function zapOwnServices(z) {
  const rows = z.enabled ? zapServiceRows(z) : [];
  if (!rows.length) return null;
  const busy = zapBusy.startsWith('pick') || rows.some((r) => r.searching), open = zapOpen(), good = rows.filter((r) => r.ok), rest = rows.filter((r) => !r.ok);
  const all = rows.length < 9 ? rows.map((r) => r.name).join(', ') : `${rows.length} ${plural(rows.length, 'сервис или программа', 'сервиса и программы', 'сервисов и программ')}`;
  const sum = rest.length ? `Работают ${good.length} из ${rows.length}. Посмотрите: ${rest.map((r) => r.name).join(', ')}` : `Всё работает: ${all}`;
  return h('div', { class: 'card stack zap-status' + (open ? '' : ' shut') },
    h('div', { class: 'flex zap-head' },
      h('button', { class: 'proc-caret', 'aria-expanded': String(open), title: open ? 'Свернуть' : 'Развернуть', onclick: zapFlip }, icon('chevron', 16)),
      h('div', { class: 'grow', onclick: zapFlip }, h('h2', { style: 'margin:0' }, 'Что настроено и работает'),
        h('div', { class: 'sub zap-part ' + (rows.some((r) => r.bad) ? 'bad' : rest.length ? 'warn' : 'ok') }, busy ? 'Идёт подбор…' : sum)),
      open && h('button', { class: 'btn small', disabled: busy, onclick: () => zapOwnPick(['']) }, 'Подобрать всё заново')),
    open && rows.map((r) => h('div', { class: 'row zap-own' },
      h('div', { class: 'grow' }, h('div', { class: 'title' }, r.name, ' ', r.searching && h('span', { class: 'tag run' }, 'идёт подбор…'), r.treated > 0 && h('span', { class: 'tag', title: 'Соединений, начало которых изменено' }, `соединений: ${r.treated}`)),
        r.lines.map((x) => h('div', { class: 'sub zap-part ' + x.cls }, r.lines.length > 1 && x.who.length < r.ids.length ? `${x.who.join(', ')} · ` : '', x.text,
          x.p.attempts > 1 && h('span', { class: 'meta' }, ` · попыток: ${x.p.attempts}, ${Math.max(1, Math.round(x.p.seconds ?? 0))} с`), x.p.new && h('span', { class: 'tag hi' }, 'приём составлен сейчас')))),
      h('button', { class: 'btn small', disabled: busy, title: 'Проверить этот сервис и подобрать способ заново', onclick: () => zapOwnPick(r.ids) }, 'Подобрать'))));
}
function zapOwnMade(z) {
  const list = z.ownState?.made ?? [];
  if (!list.length) return null;
  const change = (id, patch, note) => safe(async () => { await call('zapretOwnChange', id, patch); if (note) toast(note); })();
  return h('div', { class: 'card stack' }, h('h2', {}, 'Приёмы, которые составил UniConnect'),
    h('div', { class: 'sub' }, 'Они появляются, когда готовые приёмы не помогли, и пробуются первыми, если уже помогали. Каждый можно назвать по-своему, выключить или удалить.'),
    list.map((o) => h('div', { class: 'row' },
      h('div', { class: 'grow' },
        h('input', { type: 'text', class: 'zap-tag', maxlength: 60, value: o.tag ?? '', placeholder: o.name, title: 'Своё название', onchange: (e) => change(o.id, { tag: e.target.value }, 'Название сохранено') }),
        h('div', { class: 'meta' }, [o.name, `для «${o.forName}»`, ZAP_PART[o.part], o.made && new Date(o.made).toLocaleDateString('ru-RU')].filter(Boolean).join(' · '))),
      Switch(!o.off, (v) => change(o.id, { off: !v })),
      h('button', { class: 'ibtn', title: 'Удалить', onclick: safe(async () => {
        if (!await ask(`Удалить приём «${o.tag || o.name}»? Сервису подберётся другой.`)) return;
        await call('zapretOwnDrop', o.id); toast('Приём удалён');
      }) }, icon('trash', 16)))));
}
function zapOwnMode(z) {
  return h('div', { class: 'card' }, h('h2', {}, 'Как применять'),
    Row('Работать, только пока программа открыта', 'Zapret запускается вместе с выбранным приложением и выключается примерно через 25 секунд после его закрытия', Switch(z.watch, (v) => setZ({ watch: v }))),
    Row('Выбранное пускать мимо VPN', 'Когда VPN включён, выбранные программы и домены идут напрямую, а Zapret снимает блокировку. Выключите, чтобы они шли через VPN', Switch(z.bypassVpn, (v) => setZ({ bypassVpn: v }))));
}
// прежний движок предлагается, только если его сборка есть на компьютере
function zapEngine(z) {
  if (z.engine === undefined || zapOwn(z) && !z.bundle?.dir) return null;
  return h('div', { class: 'card' }, h('h2', {}, 'Движок'),
    Row('Чем обходить блокировки', zapOwn(z) ? 'Собственный модуль ядра UniConnect: сам подбирает и запоминает способ. Если он не справился, можно вернуться к прежнему движку' : 'Прежний движок: winws из отдельно скачанной сборки. UniConnect его больше не обновляет сам',
      Seg([['own', 'Собственный'], ['winws', 'Прежний (winws)']], z.engine, (v) => setZ({ engine: v }))));
}

function zapStrategy(z) {
  const list = z.bundle?.strategies ?? [];
  const missing = list.length > 0 && !list.some((s) => s.id === z.strategy);
  const opt = (s) => h('option', { value: s.id, selected: !z.auto && s.id === z.strategy, title: s.about }, zapName(z, s.id));
  const mains = list.filter((s) => s.main !== false), rest = list.filter((s) => s.main === false);
  const t = z.runtime.testing;
  const pct = t ? Math.round(((t.i ?? 0) / Math.max(1, t.n)) * 100) : 0;
  const top = zapLast?.results?.filter((x) => x.score >= 0).sort((a, b) => b.score - a.score).slice(0, 3) ?? [];
  const forNet = z.netNow && z.nets?.[z.netNow.key];
  const now = z.runtime?.strategy || (z.auto && forNet?.strategy) || z.strategy;
  const cur = list.find((s) => s.id === now);
  return h('div', { class: 'card stack' }, h('h2', {}, 'Стратегия обхода'),
    h('div', { class: 'sub' }, z.auto
      ? 'Авто: стратегия подбирается сама под выбранные ниже приложения. Проверяются только их адреса, сразу все, и результат запоминается для каждой сети (Wi-Fi, провайдер). В знакомой сети ничего не проверяется, после смены приложений или сети проверка занимает несколько секунд. Можно и с включённым VPN: выбранные приложения идут мимо него.'
      : 'Стратегия выбрана вручную. «Авто» подбирает её сам под выбранные приложения и запоминает для каждой сети.'),
    h('div', { class: 'flex' },
      h('select', { style: 'width:460px;max-width:100%', disabled: !!t, onchange: (e) => setZ(e.target.value === 'auto' ? { auto: true } : { auto: false, strategy: e.target.value }) },
        h('option', { value: 'auto', selected: !!z.auto }, `Авто — под выбранные приложения${z.auto && now ? `: ${zapName(z, now)}` : ''}`),
        missing && !z.auto && h('option', { value: z.strategy, selected: true }, `⚠ ${z.strategy} — нет в этой сборке`),
        h('optgroup', { label: 'Основные' }, mains.map(opt)),
        rest.length > 0 && h('optgroup', { label: 'Похожие варианты (их пробует «Авто»)' }, rest.map(opt))),
      t ? h('button', { class: 'btn danger', onclick: safe(() => call('zapretCancel')) }, 'Отмена')
        : h('button', { class: 'btn primary', disabled: zapBusy === 'pick' || !z.bundle?.dir, onclick: zapAutoPick }, 'Подобрать сейчас')),
    cur?.about && h('div', { class: 'sub' }, `Что делает: ${cur.about}. Подходит ли стратегия вашему провайдеру, покажет только проверка в вашей сети.`),
    z.auto && !t && h('div', { class: 'sub' }, forNet?.free ? `В сети «${z.netNow.label}» выбранные сервисы открывались и без Zapret, поэтому стратегия не проверялась.` : forNet ? `Для сети «${z.netNow.label}» подобрана «${zapName(z, forNet.strategy)}» (${new Date(forNet.at).toLocaleDateString('ru-RU')}).` : 'Для этой сети стратегия ещё не подобрана: подберётся при включении Zapret.'),
    t && h('div', {},
      h('div', { class: 'sub' }, t.phase === 'baseline' ? 'Проверяю, открываются ли приложения без Zapret…' : t.phase === 'current' ? `Проверяю текущую стратегию «${zapName(z, t.name)}» на выбранных приложениях…` : `Вариант ${t.i} из ${t.n}: ${zapName(z, t.name)}${t.score != null ? ` · открывается ${t.score} из ${t.total}` : ''}`),
      h('div', { class: 'bar scan' }, h('i', { style: `width:${pct}%` }))),
    !t && zapLast && !zapLast.skipped && h('div', { class: 'flex' },
      h('span', { class: 'meta' }, `Без Zapret открывалось ${zapLast.baseline} из ${zapLast.total}. Лучшие:`),
      top.map((x) => h('span', { class: 'tag hi' }, `${zapName(z, x.id)} · ${x.score}/${zapLast.total}`))));
}

function zapMode(z) {
  const inp = (key) => h('input', { type: 'text', style: 'width:130px', value: z[key], onchange: (e) => setZ({ [key]: e.target.value.trim() }) });
  return h('div', { class: 'card' }, h('h2', {}, 'Как применять'),
    Row('Что обходить', z.scope === 'apps' ? 'Только выбранные ниже сервисы и программы. Остальной интернет Zapret не трогает' : 'Все сервисы из списков сборки (Discord, YouTube, Cloudflare и др.) плюс ваши', Seg(ZAP_SCOPE, z.scope, (v) => setZ({ scope: v }))),
    Row('Список IP-адресов', '«Список адресов» нужен для голоса Discord и многих игр: подключается большой список IP из сборки. «Любые адреса» грузит сильнее, включайте только если не помогло', Seg(ZAP_IPSET, z.ipset, (v) => setZ({ ipset: v }))),
    Row('Игровой фильтр', 'Порты, на которых Zapret обрабатывает трафик игр. Если играть не нужно, оставьте «Выкл»', Seg(ZAP_GAME, z.game, (v) => setZ({ game: v }))),
    z.game !== 'off' && Row('Порты игр', 'Диапазоны через дефис или запятую, например 1024-65535', h('div', { class: 'flex' }, h('span', { class: 'meta' }, 'TCP'), inp('tcpRange'), h('span', { class: 'meta' }, 'UDP'), inp('udpRange'))),
    Row('Работать, только пока программа открыта', 'Zapret запускается вместе с выбранным приложением и выключается примерно через 25 секунд после его закрытия', Switch(z.watch, (v) => setZ({ watch: v }))),
    Row('Запоминать адреса программ', 'Пока программа работает, UniConnect запоминает адреса её серверов и добавляет в список. Так обход работает и для игр, чьи серверы вы не знаете. Адреса UDP (голос, игры) видны только при включённом VPN', Switch(z.learn, (v) => setZ({ learn: v }))),
    Row('Выбранное пускать мимо VPN', 'Когда VPN включён, выбранные программы и домены идут напрямую, а Zapret снимает блокировку. Выключите, чтобы они шли через VPN', Switch(z.bypassVpn, (v) => setZ({ bypassVpn: v }))));
}

// У программы сервиса на странице «Приложения» выбран свой путь через VPN: он важнее, и Zapret саму программу не получает
function zapTaken(z, p) {
  if (!z.presets?.[p.id] || !z.bypassVpn) return null;
  const mine = new Set(p.exes.map(exeKey));
  const busy = S.apps.filter((a) => mine.has(exeKey(a.exe)) && ['vpn', 'proxy'].includes(a.mode));
  if (!busy.length) return null;
  return h('div', { class: 'zap-taken' },
    h('span', {}, `Программа ${busy[0].exe} идёт через VPN: так выбрано в «Приложениях». Обход действует только на сайт.`),
    h('button', { class: 'link', title: 'Убрать режим программы в «Приложениях», чтобы её обрабатывал Zapret', onclick: safe(async () => {
      const drop = new Set(busy.map((a) => exeKey(a.exe)));
      await call('setApps', S.apps.filter((a) => !drop.has(exeKey(a.exe))).map(keepApp));
      toast(`${p.name}: программу теперь обрабатывает Zapret`);
    }) }, 'Отдать Zapret'));
}

/* ---- Telegram: соединение через WebSocket, без прокси в самом Telegram ---- */
const ZAP_TG_VIA = { ws: 'WebSocket, напрямую к серверам Telegram', cf: 'WebSocket, запасной путь (Cloudflare)', vpn: 'VPN: WebSocket сейчас не отвечает', tcp: 'обычное прямое соединение' };
function zapTgState(z) {
  const t = z.tgState ?? {};
  if (!z.tgws) return ['off', 'Выключено: Telegram идёт напрямую, как обычная программа'];
  if (!z.enabled) return ['off', 'Начнёт работать, когда включите Zapret'];
  if (!z.bypassVpn) return ['off', 'Не используется: выше выключено «Выбранное пускать мимо VPN»'];
  if (!t.wanted) return ['off', 'Не используется: в «Приложениях» для Telegram выбран путь через VPN'];
  if (!t.servers) return ['error', 'Добавьте любой сервер или подписку: без них ядро UniConnect не запускается. Сам VPN включать не обязательно'];
  if (!t.tun) return ['error', 'Нужен режим TUN: включите его на главной. Без него Telegram идёт мимо UniConnect'];
  if (!t.core) return ['error', 'UniConnect отключён. Нажмите кнопку на главной: потом VPN можно выключить, Telegram продолжит работать'];
  if (!t.ready) return ['connecting', 'Включается…'];
  if (t.via?.length) return ['on', [`Работает · ${t.via.map((x) => ZAP_TG_VIA[x]).join(' + ')}`, t.error && h('div', { class: 'meta' }, `Последняя неудача: ${t.error}`)]];
  if (t.error) return ['error', `Telegram пока не отвечает (${t.error}). Попытки продолжаются`];
  return ['connecting', 'Готово. Откройте Telegram: в его настройках прокси должно быть «Отключить прокси»'];
}
function zapTelegram(z) {
  if (!z.presets?.telegram || z.tgws === undefined) return null; // undefined — старая версия программы без этого пути
  const [cls, text] = zapTgState(z);
  return h('div', { class: 'zap-sub' },
    Row('Telegram без прокси', ['Адреса Telegram часто закрыты целиком, поэтому UniConnect сам ведёт его через WebSocket, как web.telegram.org. В Telegram ничего настраивать не нужно. Звонки идут отдельно, через WebSocket они не проходят.',
      h('div', { class: 'state-text ' + cls }, text)], Switch(!!z.tgws, (v) => setZ({ tgws: v }))),
    z.tgws && Row('Запасной путь Telegram', 'Если прямой WebSocket тоже закрыт, соединение идёт через Cloudflare, на домены проекта TG WS Proxy. Переписку шифрует сам Telegram, посредник её не видит, но ваш IP ему виден', Switch(!!z.tgwsCf, (v) => setZ({ tgwsCf: v }))));
}

function zapPresets(z) {
  return h('div', { class: 'card', 'data-tour': 'zap-services' }, h('h2', {}, 'Сервисы'),
    h('div', { class: 'sub', style: 'margin-bottom:6px' }, 'Сервис берётся целиком: программа со всеми её процессами, сайт в браузере и адреса серверов. У YouTube отдельной программы нет, он обходится по доменам: в браузере и в любых приложениях.'),
    (z.presetInfo ?? []).filter((p) => !p.hidden).flatMap((p) => [Row(
      h('span', {}, p.name, ' ',
        p.exes[0] && h('span', { class: 'tag' + (z.presets?.[p.id] ? ' hi' : ''), title: p.exes.join(', ') }, p.exes[0] + (p.exes.length > 1 ? ` +${p.exes.length - 1}` : '')),
        p.live && h('span', { class: 'tag run' }, 'запущено'),
        h('span', { class: 'tag' }, `${p.domains} ${plural(p.domains, 'домен', 'домена', 'доменов')}${p.ips ? ` · ${p.ips} ${plural(p.ips, 'подсеть', 'подсети', 'подсетей')}` : ''}`),
        z.learned?.[p.id] > 0 && h('span', { class: 'tag hi' }, `запомнено IP: ${z.learned[p.id]}`)),
      [p.hint, zapTaken(z, p)], Switch(!!z.presets?.[p.id], (v) => setZ({ presets: { [p.id]: v } }))),
    p.id === 'telegram' && zapTelegram(z)]));
}

/* ---- программы и игры: тот же список, что в «Приложениях», только с ползунком ---- */
const zapKeep = (c) => ({ id: c.id, name: c.name, exe: c.exe, path: c.path, domains: c.domains, enabled: c.enabled !== false, group: c.group, manual: c.manual });
const zapMine = (g) => S.zapret.custom.filter((c) => c.enabled !== false && g.names?.includes(exeKey(c.exe)));
// у Roblox есть свои сайты и подсеть: они включаются вместе с программой
const zapPreset = (g) => (S.zapret.presetInfo ?? []).find((p) => p.hidden && p.exes.some((e) => g.names?.includes(exeKey(e))));
const zapOnFor = (g) => zapMine(g).length > 0 || !!S.zapret.presets?.[zapPreset(g)?.id];
const zapPast = (g) => (g.names ?? []).some((e) => antiCheatOf(e, true));
const zapViaVpn = (g) => S.zapret.bypassVpn && (g.routes ?? []).some((r) => ['set', 'app'].includes(r.by) && !['direct', 'block'].includes(r.to));
const zapMain = (g) => { const m = zapMine(g), main = exeKey(mainFile(g).split(/[\\/]/).pop()); return m.find((c) => exeKey(c.exe) === main) ?? m[0]; };

// отмеченное, чего в списке программ нет, тоже видно: иначе его было бы не выключить
function zapFold(list) {
  const own = list.filter((g) => !g.kind && g.sure && !g.stray), known = new Set(own.flatMap((g) => g.names ?? []));
  const lost = (S.zapret?.custom ?? []).filter((c) => !known.has(exeKey(c.exe))).map((c) => {
    const key = 'exe:' + exeKey(c.exe), here = list.find((g) => g.key === key && g.here);
    return here ?? { key, name: c.name, kind: '', sure: true, stray: true, count: 0, exes: [c.exe], names: [exeKey(c.exe)], routes: [], notes: [], proof: [], products: [{ key, name: c.name, main: c.path ?? '', where: c.path || c.exe, procs: [] }] };
  });
  return foldStray([...own, ...lost]).map((g) => ({ ...g, notes: [], manual: !!g.stray || zapMine(g).some((c) => c.manual) }));
}
const zapFlipApp = (g, on) => safe(async () => {
  ZV.kept.add(g.key);
  await call('zapretApps', g.keys ?? [g.key], on);
  toast(!on ? `${g.name}: обход выключен` : zapPast(g) && !g.absent ? `${g.name}: игра с античитом, Zapret её не трогает` : `${g.name}: обход включён`);
})();
function zapControl(g) {
  const on = zapOnFor(g), ips = zapMine(g).reduce((n, c) => n + (S.zapret.learned?.[c.id] ?? 0), 0);
  return [on && zapViaVpn(g) && h('span', { class: 'tag', title: 'В «Приложениях» или в наборе для неё выбран VPN: этот выбор важнее, и Zapret её не получает' }, 'идёт через VPN'),
    on && zapPast(g) && !g.absent && h('span', { class: 'tag', title: 'Zapret не меняет соединения этой программы: иначе античит может выкинуть из матча' }, 'Мимо Zapret'),
    on && ips > 0 && h('span', { class: 'tag hi', title: 'Адреса, которые Zapret запомнил у этой программы' }, `IP: ${ips}`),
    Switch(on, (v) => zapFlipApp(g, v))];
}
// под стрелкой: домены серверов программы, если человек их знает
function zapBody(g) {
  if (g.absent) return h('span', { class: 'meta' }, 'Отмечены раньше, но среди программ этого компьютера их нет. Если они появятся, обход для них уже включён.');
  const main = zapMain(g);
  if (!main) return h('span', { class: 'meta' }, 'Включите ползунок, чтобы Zapret обходил блокировку для всех процессов этой строки.');
  const area = h('textarea', { rows: 2, placeholder: 'game-api.example.com\ncdn.example.com' }, zapMine(g).flatMap((c) => c.domains ?? []).join('\n'));
  return h('div', { class: 'stack grow' }, h('div', { class: 'sub' }, 'Домены серверов программы, по одному в строке, если вы их знаете. Остальные адреса Zapret запомнит сам, пока программа запущена.'), area,
    h('div', { class: 'flex' }, h('button', { class: 'btn small', onclick: safe(async () => {
      const mine = new Set(zapMine(g).map((c) => c.id)), domains = area.value.split(/[\r\n,; ]+/).map((x) => x.trim()).filter(Boolean);
      await call('setZapret', { custom: S.zapret.custom.map((c) => zapKeep(!mine.has(c.id) ? c : { ...c, domains: c.id === zapMain(g).id ? domains : [] })) });
      toast('Сохранено');
    }) }, 'Сохранить домены')));
}

function zapPicker(z) {
  const added = async (files) => { const n = await call('zapretFiles', files); PD.rev = ''; await loadGroups(false); return n; };
  const add = safe(async () => {
    const files = await call('pickFiles', { title: 'Выберите программу или игру для Zapret', multi: true });
    if (!files?.length) return;
    await added(files.map((f) => f.path || f.exe));
    toast(files.length === 1 ? `Добавлено: ${files[0].exe ?? files[0].name}` : `Добавлено файлов: ${files.length}`);
  });
  const manual = safe(async (text) => {
    const rows = parseManual(text);
    if (!rows.length) throw new Error('Введите имя программы, например game.exe');
    await added(rows.map((r) => r.path || r.exe));
    toast(rows.length === 1 ? `Добавлено: ${rows[0].exe}` : `Добавлено: ${rows.length}`);
    return true;
  });
  const load = safe(async (text) => {
    const rows = parseImport(text);
    if (!rows.length) throw new Error('В файле не нашлось ни одной программы');
    await added(rows.map((r) => r.path || r.exe));
    const domains = new Map(rows.filter((r) => r.domains?.length).map((r) => [exeKey(r.exe), r.domains]));
    if (domains.size) await call('setZapret', { custom: (await call('getState')).zapret.custom.map((c) => zapKeep({ ...c, domains: domains.get(exeKey(c.exe)) ?? c.domains })) });
    toast(`Импортировано: ${rows.length}`);
  });
  const save = safe(async () => {
    const text = JSON.stringify(S.zapret.custom.map(({ name, exe, path, domains }) => ({ name, exe, path, domains })), null, 2), name = 'zapret-apps.json';
    const r = await call('saveTextFile', { name, text, title: 'Сохранить список программ' });
    if (r?.canceled) return;
    if (r?.path) toast(`Список сохранён: ${r.path}`); else { downloadText(name, text); toast('Файл со списком скачан'); }
  });
  const clear = safe(async () => {
    if (!ZV.groups.some(zapOnFor) || !await ask('Выключить обход для всех программ и игр из списка?')) return;
    await call('setZapret', { custom: [], presets: Object.fromEntries((z.presetInfo ?? []).filter((p) => p.hidden).map((p) => [p.id, false])) }); toast('Список очищен');
  });
  return procView(ZV, { add, manual, load, save, clear, title: 'Свои программы и игры', picked: 'Выбрано', none: 'Пока ничего не выбрано. Включите ползунок у нужной программы или добавьте файл.', views: ['all', 'game', 'app', 'run', 'manual', 'set'], caret: 'Процессы и домены',
    sub: 'Те же группы, что в «Приложениях»: они собраны сами из программ на этом компьютере. Ползунок включает обход для всей группы. Zapret действует по адресам программы (домены, подсети и адреса, которые он запомнит сам), а при включённом VPN она идёт напрямую.',
    fold: zapFold, chosen: zapOnFor, control: zapControl, line: () => null, body: zapBody, about: (g) => (zapPast(g) && !g.absent ? 'Игра с античитом: Zapret её пакеты не меняет' : ''),
    forget: (key, name) => safe(async () => { await call('zapretApps', [key], false); toast(`${name}: обход выключен`); })(),
    sig: (g) => JSON.stringify([zapOnFor(g), zapPast(g), zapViaVpn(g), g.keys, zapMine(g).map((c) => [c.id, S.zapret.learned?.[c.id] ?? 0])]),
    bodySig: (g) => JSON.stringify([zapOnFor(g), zapMine(g).map((c) => [c.id, c.domains])]) });
}

/* ---- свои домены, адреса и исключения ---- */
function zapLists(z) {
  zapDraft ??= { domains: z.domains.join('\n'), ips: z.ips.join('\n'), exclude: z.exclude.join('\n') };
  const area = (key, hint, rows) => [h('div', { class: 'sub' }, hint), h('textarea', { rows, oninput: (e) => { zapDraft[key] = e.target.value; } }, zapDraft[key])];
  return h('div', { class: 'card stack' }, h('h2', {}, 'Свои домены и адреса'),
    ...area('domains', 'Домены, которые нужно обходить, по одному в строке: example.com', 4),
    ...area('ips', 'IP-адреса и подсети: 203.0.113.0/24', 3),
    ...area('exclude', 'Исключения: домены, которые Zapret трогать не должен', 3),
    h('div', { class: 'flex' }, h('button', { class: 'btn primary', onclick: safe(async () => {
      await call('setZapret', { domains: zapDraft.domains, ips: zapDraft.ips, exclude: zapDraft.exclude });
      zapDraft = null; toast('Списки Zapret сохранены');
    }) }, 'Сохранить списки')));
}

/* ---- сборка, команда, журнал ---- */
function zapBundle(z) {
  const b = z.bundle ?? {};
  const update = safe(async () => {
    zapBusy = 'update'; draw();
    try { const r = await call('zapretUpdate'); toast(r?.version ? `Сборка обновлена: ${r.version}` : 'Сборка обновлена'); } finally { zapBusy = ''; draw(); }
  });
  const showCmd = safe(async () => { zapCmd = await call('zapretCommand'); draw(); });
  return h('div', { class: 'card' }, h('h2', {}, 'Сборка Zapret'),
    Row('Папка со сборкой', b.dir ? `${b.dir}${b.version ? ` · версия ${b.version}` : ''}` : 'Не найдена. Оставьте поле пустым, чтобы искать автоматически (папка zapret рядом с программой)',
      h('input', { type: 'text', style: 'width:300px', placeholder: 'Авто', value: z.dir ?? '', onchange: (e) => setZ({ dir: e.target.value.trim() }) })),
    Row('Обновить сборку', 'Скачивает свежий релиз zapret-discord-youtube с GitHub в папку данных. Ваши настройки не меняются', h('button', { class: 'btn', disabled: zapBusy === 'update', onclick: update }, zapBusy === 'update' ? 'Скачиваю…' : 'Скачать / обновить')),
    Row('Команда запуска', 'Как UniConnect запускает winws.exe для выбранной стратегии. Пригодится для ручной проверки', h('button', { class: 'btn', onclick: showCmd }, 'Показать')),
    zapCmd && h('div', { class: 'stack', style: 'margin-top:8px' }, h('pre', { class: 'log zlog' }, zapCmd),
      h('div', { class: 'flex' }, h('button', { class: 'btn small', onclick: () => { call('copy', zapCmd); toast('Команда скопирована'); } }, 'Копировать'), h('button', { class: 'btn small', onclick: () => { zapCmd = null; draw(); } }, 'Скрыть'))),
    Row('Папка данных', 'Здесь лежат списки, которые UniConnect собирает для Zapret', h('button', { class: 'btn', onclick: safe(() => call('openDataFolder')) }, 'Открыть')));
}

function zapLog(z) {
  const tail = z.runtime.tail ?? [];
  if (!tail.length) return null;
  const pre = h('pre', { class: 'log zlog' }, tail.map((l) => h('div', { class: 'lline ' + logCls(l) }, l)));
  setTimeout(() => { pre.scrollTop = pre.scrollHeight; }, 0);
  return h('div', { class: 'card stack' }, h('h2', {}, 'Журнал Zapret'), pre);
}

// чужой обход ищется, когда страницу открыли: просмотр всех служб Windows при каждой перерисовке был бы лишним
let zapOthers = [], zapLooked = 0;
function zapLook() {
  if (Date.now() - zapLooked < 15000 || S.platform && S.platform !== 'win32') return;
  zapLooked = Date.now();
  call('zapretOthers').then((list) => { const was = zapOthers.join(); zapOthers = Array.isArray(list) ? list : []; if (page === 'zapret' && was !== zapOthers.join()) draw(); }, () => {});
}
function pageZapret() {
  zapLook();
  const z = S.zapret;
  if (!z) return [h('h1', {}, 'Zapret'), h('div', { class: 'sub' }, 'Загрузка…')];
  if (zapOwn(z)) return [h('h1', {}, 'Zapret'), ...zapMaster(z), zapOwnServices(z), zapPresets(z), zapPicker(z), zapOwnMade(z), zapOwnMode(z), zapLists(z), zapEngine(z), zapLog(z)];
  return [h('h1', {}, 'Zapret'), ...zapMaster(z), zapEngine(z), zapStrategy(z), zapMode(z), zapPresets(z), zapPicker(z), zapLists(z), zapBundle(z), zapLog(z)];
}
