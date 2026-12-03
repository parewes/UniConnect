'use strict';
/* =====================================================================
   Вкладка «Zapret»: обход блокировок Discord, YouTube и других сервисов
   (движок winws из сборки zapret-discord-youtube).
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

function zapState(z) {
  const r = z.runtime;
  if (r.testing) return ['connecting', 'Идёт подбор стратегии…'];
  if (r.starting) return ['connecting', 'Запускается…'];
  if (r.running) return ['on', `Работает · стратегия ${r.strategy ?? z.strategy}${r.pid ? ` · PID ${r.pid}` : ''}`];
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
  if (!z.bundle?.dir) banners.push(h('div', { class: 'banner warn' }, h('div', { class: 'title' }, 'Сборка Zapret не найдена'),
    h('div', { class: 'sub' }, 'Положите папку zapret рядом с программой или скачайте свежую сборку: ниже, в блоке «Сборка Zapret».')));
  if (r.error) banners.push(h('div', { class: 'banner err' }, r.error,
    h('div', { class: 'flex', style: 'margin-top:8px' }, h('button', { class: 'btn small', onclick: () => { call('copy', r.error); toast('Скопировано'); } }, 'Копировать'))));
  return [h('div', { class: 'card zap-master' },
    h('div', { class: 'row' },
      h('div', { class: 'zap-ico ' + cls }, icon('bolt', 26)),
      h('div', { class: 'grow' }, h('div', { class: 'title zap-title' }, 'Zapret'), h('div', { class: 'sub state-text ' + cls }, text)),
      Switch(z.enabled, safe(async (v) => { await call('zapretToggle', v); }))),
    h('div', { class: 'sub', style: 'margin-top:8px' }, 'Zapret обходит блокировки Discord, YouTube и других сервисов прямо на вашем компьютере, без VPN-сервера. Он работает вместе с VPN: выбранные приложения идут напрямую, а Zapret снимает блокировку на месте.')),
  ...banners];
}

const zapAutoPick = () => safe(zapAutoPickRun)();
async function zapAutoPickRun() {
  zapBusy = 'pick'; zapLast = null; draw();
  try {
    const r = await call('zapretAutoPick');
    zapLast = r;
    if (r.skipped) toast('Без Zapret выбранные приложения и так открываются, подбор не нужен');
    else if (r.cancelled) toast('Подбор отменён');
    else if (r.best && r.best.score === r.total) toast(`Выбрана «${r.best.id}»: открывается всё (${r.total} из ${r.total})${r.seconds ? ` за ${Math.round(r.seconds)} с` : ''}`);
    else if (r.best && r.best.score > Math.max(0, r.baseline)) toast(`Выбрана «${r.best.id}»: открывается ${r.best.score} из ${r.total}`);
    else toast('Ни одна стратегия не открыла выбранные приложения. Возможно, их блокируют по адресам: попробуйте «Список адресов»', true);
  } finally { zapBusy = ''; draw(); }
}

function zapStrategy(z) {
  const list = z.bundle?.strategies ?? [];
  const opts = list.some((s) => s.id === z.strategy) ? list : [{ id: z.strategy, label: z.strategy }, ...list];
  const t = z.runtime.testing;
  const pct = t ? Math.round(((t.i ?? 0) / Math.max(1, t.n)) * 100) : 0;
  const top = zapLast?.results?.filter((x) => x.score >= 0).sort((a, b) => b.score - a.score).slice(0, 3) ?? [];
  const forNet = z.netNow && z.nets?.[z.netNow.key];
  const now = z.runtime?.strategy || (z.auto && forNet?.strategy) || z.strategy;
  return h('div', { class: 'card stack' }, h('h2', {}, 'Стратегия обхода'),
    h('div', { class: 'sub' }, z.auto
      ? 'Авто: стратегия подбирается сама под выбранные ниже приложения. Проверяются только их адреса, сразу все, и результат запоминается для каждой сети (Wi-Fi, провайдер). В знакомой сети ничего не проверяется, после смены приложений или сети проверка занимает несколько секунд. Можно и с включённым VPN: выбранные приложения идут мимо него.'
      : 'Стратегия выбрана вручную. «Авто» подбирает её сам под выбранные приложения и запоминает для каждой сети.'),
    h('div', { class: 'flex' },
      h('select', { style: 'width:300px', disabled: !!t, onchange: (e) => setZ(e.target.value === 'auto' ? { auto: true } : { auto: false, strategy: e.target.value }) },
        h('option', { value: 'auto', selected: !!z.auto }, `Авто — под выбранные приложения${z.auto && now ? ` (${now})` : ''}`),
        opts.map((s) => h('option', { value: s.id, selected: !z.auto && s.id === z.strategy }, s.label ?? s.id))),
      t ? h('button', { class: 'btn danger', onclick: safe(() => call('zapretCancel')) }, 'Отмена')
        : h('button', { class: 'btn primary', disabled: zapBusy === 'pick' || !z.bundle?.dir, onclick: zapAutoPick }, 'Подобрать сейчас')),
    z.auto && !t && h('div', { class: 'sub' }, forNet ? `Для сети «${z.netNow.label}» подобрана «${forNet.strategy}» (${new Date(forNet.at).toLocaleDateString('ru-RU')}).` : 'Для этой сети стратегия ещё не подобрана: подберётся при включении Zapret.'),
    t && h('div', {},
      h('div', { class: 'sub' }, t.phase === 'baseline' ? 'Проверяю, открываются ли приложения без Zapret…' : t.phase === 'current' ? `Проверяю текущую стратегию «${t.name}» на выбранных приложениях…` : `Вариант ${t.i} из ${t.n}: ${t.name}${t.score != null ? ` · открывается ${t.score} из ${t.total}` : ''}`),
      h('div', { class: 'bar scan' }, h('i', { style: `width:${pct}%` }))),
    !t && zapLast && !zapLast.skipped && h('div', { class: 'flex' },
      h('span', { class: 'meta' }, `Без Zapret открывалось ${zapLast.baseline} из ${zapLast.total}. Лучшие:`),
      top.map((x) => h('span', { class: 'tag hi' }, `${x.id} · ${x.score}/${zapLast.total}`))));
}

function zapMode(z) {
  const inp = (key) => h('input', { type: 'text', style: 'width:130px', value: z[key], onchange: (e) => setZ({ [key]: e.target.value.trim() }) });
  return h('div', { class: 'card' }, h('h2', {}, 'Как применять'),
    Row('Что обходить', z.scope === 'apps' ? 'Только выбранные ниже сервисы и программы. Остальной интернет Zapret не трогает' : 'Все сервисы из списков сборки (Discord, YouTube, Cloudflare и др.) плюс ваши', Seg(ZAP_SCOPE, z.scope, (v) => setZ({ scope: v }))),
    Row('Список IP-адресов', '«Список адресов» нужен для голоса Discord и многих игр: подключается большой список IP из сборки. «Любые адреса» грузит сильнее, включайте только если не помогло', Seg(ZAP_IPSET, z.ipset, (v) => setZ({ ipset: v }))),
    Row('Игровой фильтр', 'Порты, на которых Zapret обрабатывает трафик игр. Если играть не нужно, оставьте «Выкл»', Seg(ZAP_GAME, z.game, (v) => setZ({ game: v }))),
    z.game !== 'off' && Row('Порты игр', 'Диапазоны через дефис или запятую, например 1024-65535', h('div', { class: 'flex' }, h('span', { class: 'meta' }, 'TCP'), inp('tcpRange'), h('span', { class: 'meta' }, 'UDP'), inp('udpRange'))),
    Row('Работать, только пока программа открыта', 'Zapret запускается вместе с выбранным приложением и выключается примерно через 25 секунд после его закрытия', Switch(z.watch, (v) => setZ({ watch: v }))),
    Row('Запоминать адреса программ', 'Пока программа работает, UniConnect запоминает её TCP-соединения и добавляет в список. Так обход работает и для игр, чьи серверы вы не знаете', Switch(z.learn, (v) => setZ({ learn: v }))),
    Row('Выбранное пускать мимо VPN', 'Когда VPN включён, выбранные программы и домены идут напрямую, а Zapret снимает блокировку. Выключите, чтобы они шли через VPN', Switch(z.bypassVpn, (v) => setZ({ bypassVpn: v }))));
}

function zapPresets(z) {
  return h('div', { class: 'card' }, h('h2', {}, 'Сервисы'),
    h('div', { class: 'sub', style: 'margin-bottom:6px' }, 'Готовые наборы адресов. У YouTube отдельной программы нет, он обходится по доменам: в браузере и в любых приложениях.'),
    (z.presetInfo ?? []).map((p) => Row(
      h('span', {}, p.name, ' ',
        p.exes[0] && h('span', { class: 'tag' }, p.exes[0]),
        h('span', { class: 'tag' }, `${p.domains} доменов${p.ips ? ` · ${p.ips} подсетей` : ''}`),
        z.learned?.[p.id] > 0 && h('span', { class: 'tag hi' }, `запомнено IP: ${z.learned[p.id]}`)),
      p.hint, Switch(!!z.presets?.[p.id], (v) => setZ({ presets: { [p.id]: v } })))));
}

/* ---- свои программы и игры (список как в INCY) ---- */
const zapEntry = (r) => ({ name: r.title ?? r.name ?? r.exe, exe: r.exe, path: r.path ?? '', domains: r.domains ?? [], enabled: true });
const zapKeep = (c) => ({ id: c.id, name: c.name, exe: c.exe, path: c.path, domains: c.domains, enabled: c.enabled !== false });

const zapToggle = async (r, on) => {
  const cur = S.zapret.custom.map(zapKeep).filter((c) => exeKey(c.exe) !== exeKey(r.exe));
  await call('setZapret', { custom: on ? [...cur, zapEntry(r)] : cur });
};
const zapAdd = async (rows) => {
  const cur = S.zapret.custom.map(zapKeep);
  const have = new Set(cur.map((c) => exeKey(c.exe)));
  const fresh = [];
  for (const r of rows) { const k = exeKey(r.exe); if (k && !have.has(k)) { have.add(k); fresh.push(zapEntry(r)); } }
  await call('setZapret', { custom: [...cur, ...fresh] });
};

// папка: включить — добавить все её процессы, выключить — убрать
const zapFolder = async (f, on) => {
  const keys = new Set(f.exes.map(exeKey));
  const cur = S.zapret.custom.map(zapKeep).filter((c) => !keys.has(exeKey(c.exe)));
  await call('setZapret', { custom: on ? [...cur, ...f.exes.map((exe) => zapEntry({ exe, title: exe.replace(/\.exe$/i, '') }))] : cur });
  toast(on ? `${f.name}: обход включён для ${f.exes.length} процессов` : `${f.name}: обход выключен`);
};

function zapPicker(z) {
  return appPicker({
    id: 'zapret', title: 'Свои программы и игры',
    subtitle: 'Отметьте программы и игры, которым нужен обход. Zapret действует по их адресам (домены, подсети и адреса, которые он запомнит сам), а при включённом VPN они идут напрямую.',
    selectedLabel: 'Выбрано', fileTitle: 'Выберите программу или игру для Zapret', fileName: 'zapret-apps.json',
    selected: () => new Map(S.zapret.custom.map((c) => [exeKey(c.exe), c])),
    onToggle: zapToggle, onAdd: zapAdd, onFolder: zapFolder,
    onClear: () => call('setZapret', { custom: [] }),
    exportData: () => S.zapret.custom.map(({ name, exe, path, domains }) => ({ name, exe, path, domains })),
    emptyHint: 'Список пуст. Нажмите «Обновить», чтобы найти установленные игры и программы, или добавьте файл.',
    control: (r, sel, ctx) => h('div', { class: 'flex pctl' },
      sel && z.learned?.[sel.id] > 0 && h('span', { class: 'tag hi', title: 'Адреса, которые Zapret запомнил у этой программы' }, `IP: ${z.learned[sel.id]}`),
      sel && h('button', { class: 'ibtn', title: 'Домены этой программы', onclick: () => ctx.toggleOpen(exeKey(r.exe)) }, icon('gear', 16)),
      Switch(!!sel, safe(async (on) => { await zapToggle(r, on); }))),
    detail: (r, sel) => {
      const area = h('textarea', { rows: 3, placeholder: 'game-api.example.com\ncdn.example.com' }, (sel.domains ?? []).join('\n'));
      return h('div', { class: 'stack' },
        h('div', { class: 'sub' }, 'Если знаете домены серверов программы, впишите их по одному в строке. Остальные адреса Zapret запомнит сам, пока программа запущена (если включено «Запоминать адреса»).'),
        area,
        h('div', { class: 'flex' }, h('button', { class: 'btn small primary', onclick: safe(async () => {
          const domains = area.value.split(/[\r\n,; ]+/).map((x) => x.trim()).filter(Boolean);
          await call('setZapret', { custom: S.zapret.custom.map((c) => zapKeep(c.id === sel.id ? { ...c, domains } : c)) });
          toast('Сохранено');
        }) }, 'Сохранить'), h('span', { class: 'meta' }, `Запомнено адресов: ${z.learned?.[sel.id] ?? 0}`)));
    },
  });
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

function pageZapret() {
  const z = S.zapret;
  if (!z) return [h('h1', {}, 'Zapret'), h('div', { class: 'sub' }, 'Загрузка…')];
  return [h('h1', {}, 'Zapret'), ...zapMaster(z), zapStrategy(z), zapMode(z), zapPresets(z), zapPicker(z), zapLists(z), zapBundle(z), zapLog(z)];
}
