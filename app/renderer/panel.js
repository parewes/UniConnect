'use strict';
/* =====================================================================
   Встроенная панель управления (в духе zashboard / Karing), но прямо в окне
   приложения, а не во вкладке браузера: обзор с живым графиком скорости,
   серверы, соединения, правила, логи.
   Хелперы (h, call, toast, safe, Seg, Chip, Row, icon, availOf, pingCells,
   nameNodes, srvTags, fmtBytes, logCls …) — из app.js.
   ===================================================================== */

let pnTab = 'overview';
const PN = { series: [], conns: null, rules: null, rulesAt: 0, watchAt: 0, el: null, busy: false, had: false,
  sq: '', sFilter: 'all', sSort: 'ping', cq: '', cdir: 'all', lf: 'all', lq: '' };
const PN_TABS = [['overview', 'Обзор'], ['servers', 'Серверы'], ['quality', 'Качество'], ['conns', 'Соединения'], ['rules', 'Правила'], ['logs', 'Логи']];
const PN_MAX = 120; // сколько точек держим на графике (≈ 3 минуты)

const fmtSpeed = (n) => `${fmtBytes(n ?? 0)}/с`;
const pnMode = (st) => (st.engine === 'awg' ? 'AmneziaWG' : st.tun ? 'TUN (весь трафик)' : 'Системный прокси');

/* ---- живые данные ---- */
// событие «traffic» от сервера (раз в ~1,5 с, пока панель открыта)
function pnOnTraffic(t) {
  if (t && t.at) {
    PN.series.push({ d: t.downSpeed ?? 0, u: t.upSpeed ?? 0 });
    if (PN.series.length > PN_MAX) PN.series.shift();
  } else if (!t) PN.series = [];
  const had = PN.had; PN.had = !!t;
  if (typeof page !== 'undefined' && page === 'home' && typeof homeTraffic === 'function') { homeTraffic(); return; }
  if (typeof page === 'undefined' || page !== 'panel') return;
  if (had !== PN.had) render(); // появились или пропали данные: страница перестраивается
  else if (pnTab === 'overview') pnPaint();
}

const pnWatch = () => { PN.watchAt = Date.now(); call('panelWatch').catch(() => {}); };

async function pnPollConns() {
  if (PN.busy) return;
  PN.busy = true;
  try {
    PN.conns = await call('panelConnections');
    if (typeof page !== 'undefined' && page === 'panel') { if (pnTab === 'conns') pnPaintConns(); else if (pnTab === 'overview') pnPaintSplit(); }
  } catch { /* связь может пропасть на секунду: следующая попытка через 2 с */ } finally { PN.busy = false; }
}

async function pnLoadRules() {
  PN.rulesAt = Date.now();
  try { PN.rules = await call('panelRules'); render(); } catch (e) { toast(e.message, true); }
}

// пока страница открыта: держим сбор статистики включённым и обновляем список соединений
setInterval(() => {
  if (typeof page === 'undefined' || page !== 'panel' || !S || document.hidden) return;
  if (Date.now() - PN.watchAt > 8000) pnWatch();
  if (S.status.state === 'on' && (pnTab === 'conns' || (pnTab === 'overview' && S.traffic?.kind === 'singbox'))) pnPollConns();
}, 2000);

/* ---- график ---- */
function pnChartSvg() {
  const W = 600, H = 150, n = PN.series.length;
  const max = Math.max(2048, ...PN.series.map((p) => Math.max(p.d, p.u))) * 1.1;
  const step = W / (PN_MAX - 1);
  const x = (i) => W - (n - 1 - i) * step;
  const y = (v) => H - 3 - (v / max) * (H - 8);
  const line = (k) => PN.series.map((p, i) => `${i ? 'L' : 'M'}${x(i).toFixed(1)},${y(p[k]).toFixed(1)}`).join('');
  const area = n > 1 ? `${line('d')}L${W},${H}L${x(0).toFixed(1)},${H}Z` : '';
  const grid = [0.25, 0.5, 0.75].map((f) => `<line x1="0" x2="${W}" y1="${(H * f).toFixed(1)}" y2="${(H * f).toFixed(1)}"/>`).join('');
  return { max, svg: `<svg viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" class="pn-svg"><g class="pn-grid">${grid}</g><path class="pn-area" d="${area}"/><path class="pn-line d" d="${line('d')}"/><path class="pn-line u" d="${line('u')}"/></svg>` };
}

function pnPaint() {
  const e = PN.el, t = S.traffic;
  if (!e?.down) return;
  e.down.textContent = fmtSpeed(t?.downSpeed);
  e.up.textContent = fmtSpeed(t?.upSpeed);
  e.downSub.textContent = `всего получено ${fmtBytes(t?.down ?? 0)}`;
  e.upSub.textContent = `всего отправлено ${fmtBytes(t?.up ?? 0)}`;
  e.conns.textContent = String(t?.conns ?? 0);
  e.connsSub.textContent = t?.memory ? `память ядра ${fmtBytes(t.memory)}` : t?.kind === 'xray' ? 'по журналу доступа' : '';
  const c = pnChartSvg();
  e.chart.innerHTML = c.svg;
  e.max.textContent = `пик ${fmtSpeed(c.max / 1.1)}`;
  pnPaintSplit();
}

function pnSplitRows() {
  const t = S.traffic;
  if (t && (t.via || t.direct)) return [{ name: 'Через VPN', ...(t.via ?? { up: 0, down: 0 }) }, { name: 'Напрямую', ...(t.direct ?? { up: 0, down: 0 }) }];
  return (PN.conns?.byOutbound ?? []).map(({ name, up, down, count }) => ({ name, up, down, count }));
}

function pnPaintSplit() {
  const box = PN.el?.split;
  if (!box) return;
  const rows = pnSplitRows();
  const total = Math.max(1, ...rows.map((r) => (r.up ?? 0) + (r.down ?? 0)));
  box.replaceChildren(...(rows.length ? rows.map((r) => h('div', { class: 'split' },
    h('div', { class: 'flex' }, h('div', { class: 'title grow ellipsis' }, r.name), h('div', { class: 'meta' }, `↓ ${fmtBytes(r.down)} · ↑ ${fmtBytes(r.up)}${r.count != null ? ` · ${r.count} соед.` : ''}`)),
    h('div', { class: 'bar' }, h('i', { style: `width:${Math.round((((r.up ?? 0) + (r.down ?? 0)) / total) * 100)}%` }))))
    : [h('div', { class: 'sub' }, 'Данные появятся, как только пойдёт трафик.')]));
}

/* ---- вкладка «Обзор» ---- */
function pnKv(rows) {
  return h('div', { class: 'kv' }, rows.filter(Boolean).map(([k, v]) => [h('div', { class: 'meta' }, k), h('div', { class: 'kvv' }, v)]));
}

function pnOverview() {
  const st = S.status, on = st.state === 'on';
  const server = S.servers.find((x) => x.id === S.selectedServerId);
  const e = (PN.el = {});
  const kids = [];
  if (!on) {
    kids.push(h('div', { class: 'card pn-empty' },
      h('div', { class: 'title' }, st.state === 'connecting' ? 'Подключаюсь…' : 'VPN выключен'),
      h('div', { class: 'sub' }, 'Подключитесь, чтобы увидеть скорость, объём трафика и открытые соединения.'),
      h('div', { class: 'flex', style: 'margin-top:10px' },
        h('button', { class: 'btn primary', disabled: st.state === 'connecting', onclick: safe(() => call('toggle')) }, 'Подключить'),
        h('button', { class: 'btn', onclick: () => { pnTab = 'servers'; draw(); } }, 'Выбрать сервер'))));
  } else {
    const stat = (key, label, sub) => {
      e[key] = h('div', { class: 'big' }, '—'); e[key + 'Sub'] = h('div', { class: 'meta' }, sub);
      return h('div', { class: 'stat' }, h('div', { class: 'meta' }, label), e[key], e[key + 'Sub']);
    };
    e.chart = h('div', { class: 'pn-chart' }); e.max = h('span', { class: 'meta' }, '');
    e.split = h('div', { class: 'stack' });
    kids.push(
      h('div', { class: 'pn-stats' }, stat('down', 'Загрузка', ''), stat('up', 'Отдача', ''), stat('conns', 'Соединения', '')),
      h('div', { class: 'panel' },
        h('div', { class: 'panel-head' }, h('div', { class: 'grow' }, h('div', { class: 'title' }, 'Трафик в реальном времени')),
          h('span', { class: 'legend d' }, 'загрузка'), h('span', { class: 'legend u' }, 'отдача'), e.max),
        e.chart),
      h('div', { class: 'panel' }, h('div', { class: 'panel-head' }, h('div', { class: 'grow' }, h('div', { class: 'title' }, 'Куда идёт трафик'))), e.split),
      S.traffic?.error && h('div', { class: 'banner warn small' }, `Статистика недоступна: ${S.traffic.error}`));
  }
  kids.push(h('div', { class: 'panel' }, h('div', { class: 'panel-head' }, h('div', { class: 'grow' }, h('div', { class: 'title' }, 'Состояние'))),
    pnKv([
      ['Подключение', on ? `Подключено · ${fmtTime(Date.now() - st.since)}` : STATE_TEXT[st.state] ?? st.state],
      ['Сервер', server ? nameNodes(server.name) : '—'],
      ['Режим', on ? pnMode(st) : (S.settings.tun ? 'TUN' : 'Системный прокси')],
      ['Ядро', on && st.engine ? (ENGINE_LABEL[st.engine] ?? st.engine) : '—'],
      ['WARP', S.warp?.on ? (S.warp.mode === 'solo' ? 'Включён · напрямую в Cloudflare' : 'Включён · поверх выбранного сервера') : 'Выключен'],
      ['Zapret', S.zapret?.runtime?.running ? `Работает · ${S.zapret.runtime.strategy ?? S.zapret.strategy}` : S.zapret?.enabled ? 'Включён, ожидает' : 'Выключен'],
      ['Автоподключение', S.settings.autoConnect ? ({ selected: 'к выбранным серверам', fastest: 'к самому быстрому', order: 'по порядку' }[S.settings.auto?.mode] ?? 'включено') : 'выключено'],
    ])));
  if (on) { pnPaint(); if (S.traffic?.kind === 'singbox' && !PN.conns) pnPollConns(); }
  return kids;
}

/* ---- вкладка «Серверы» ---- */
function pnServers() {
  const q = PN.sq.trim().toLowerCase();
  const rows = S.servers.map((x) => ({ x, a: availOf(x) }))
    .filter(({ x, a }) => (PN.sFilter === 'all' || (PN.sFilter === 'up' ? a.cls === 'up' : a.cls === 'down')) && (!q || `${x.name} ${x.protocol} ${x.network} ${x.address ?? ''}`.toLowerCase().includes(q)));
  if (PN.sSort === 'ping') rows.sort((p, r) => ({ up: 0, unk: 1, down: 2 }[p.a.cls] - { up: 0, unk: 1, down: 2 }[r.a.cls]) || ((p.a.ms ?? 1e9) - (r.a.ms ?? 1e9)));
  else if (PN.sSort === 'name') rows.sort((p, r) => plainName(p.x.name).localeCompare(plainName(r.x.name), 'ru'));
  const all = realServers(), up = all.filter((x) => availOf(x).cls === 'up').length;
  const pg = S.pinging, on = S.status.state === 'on';
  const body = h('div', { class: 'ptable' },
    h('div', { class: 'tr th' }, h('div', {}, ''), h('div', {}, 'Сервер'), h('div', {}, 'Тип'), h('div', {}, 'Отклик'), h('div', {}, '')),
    rows.map(({ x, a }, i) => h('div', { class: 'tr' + (x.id === S.selectedServerId ? ' sel' : '') + (x.supported ? '' : ' off'), style: `--i:${Math.min(i, 14)}`, onclick: safe(() => call('selectServer', x.id)) },
      h('div', {}, h('i', { class: 'dot ' + a.cls, 'data-dot': x.id, title: a.text })),
      h('div', { class: 'ellipsis' }, nameNodes(x.name), x.id === S.selectedServerId && h('span', { class: 'tag hi', style: 'margin-left:8px' }, on ? 'используется' : 'выбран'), x.hybrid && h('span', { class: 'tag', style: 'margin-left:6px' }, 'гибрид')),
      h('div', { class: 'flex tags' }, srvTags(x).filter(Boolean).slice(0, 3)),
      h('div', { class: 'flex' }, ...pingCells(a, x.id)),
      h('div', { class: 'flex end' }, x.supported && h('button', { class: 'btn small' + (x.id === S.selectedServerId && on ? '' : ' primary'), disabled: x.id === S.selectedServerId && on,
        onclick: (ev) => { ev.stopPropagation(); safe(async () => { await call('selectServer', x.id); if (!on) await call('connect'); })(); } }, x.id === S.selectedServerId && on ? 'Подключён' : on ? 'Переключить' : 'Подключить')))),
    !rows.length && h('div', { class: 'sub pempty' }, S.servers.length ? 'Ничего не найдено' : 'Серверов пока нет. Добавьте подписку или ссылку на вкладке «Серверы» слева.'));
  return [h('div', { class: 'flex pn-bar' },
    h('input', { type: 'text', placeholder: 'Поиск сервера…', style: 'max-width:240px', value: PN.sq, oninput: (e) => { PN.sq = e.target.value; clearTimeout(PN.st); PN.st = setTimeout(draw, 250); } }),
    Seg([['all', 'Все'], ['up', 'Работают'], ['down', 'Не отвечают']], PN.sFilter, (v) => { PN.sFilter = v; draw(); }),
    Seg([['ping', 'По отклику'], ['name', 'По имени'], ['orig', 'Как в списке']], PN.sSort, (v) => { PN.sSort = v; draw(); }),
    h('div', { class: 'grow' }),
    h('span', { class: 'meta' }, `Работают: ${up} из ${all.length}`),
    S.servers.length > 0 && pingBtn('all', 'Проверить все'),
    h('button', { class: 'btn', title: 'Подключиться к лучшему серверу по настройкам автоподключения', onclick: safe(async () => { await call('autoConnect'); }) }, 'Авто')),
  pg && h('div', { class: 'bar scan' }, h('i', { 'data-prunbar': true, style: `width:${pingPct()}%` })),
  body];
}

/* ---- вкладка «Качество»: история проверок каждого сервера ---- */
function pnQuality() {
  const rows = S.servers.filter((x) => S.quality?.[x.id]).map((x) => ({ x, q: S.quality[x.id] }))
    .sort((p, r) => r.q.score - p.q.score || (p.q.day?.ms ?? 1e9) - (r.q.day?.ms ?? 1e9));
  const cell = (q) => h('div', {}, h('div', {}, qText(q)), q && h('div', { class: 'meta' }, q.loss >= 100 ? `проверок: ${q.n}` : `скачки ${q.jitter} мс · проверок: ${q.n}`));
  return [h('div', { class: 'flex pn-bar' },
    h('div', { class: 'grow sub' }, 'Как серверы работали в этой сети: настоящие запросы через них, пока VPN подключён. Больше всего на рейтинг влияют потери, потом задержка и её скачки. По этой истории выбирает «Авто-выбор».'),
    rows.length > 0 && h('button', { class: 'btn small', onclick: safe(async () => { if (await ask('Очистить историю качества серверов?')) { await call('qualityClear'); toast('История очищена'); } }) }, 'Очистить историю')),
  h('div', { class: 'ptable' },
    rows.length > 0 && h('div', { class: 'tr th cq' }, h('div', {}, 'Сервер'), h('div', {}, 'Рейтинг'), h('div', {}, 'Час'), h('div', {}, 'Сутки'), h('div', {}, 'Неделя')),
    rows.map(({ x, q }) => {
      const [cls, word] = qGrade(q.score);
      return h('div', { class: 'tr cq' + (x.id === S.selectedServerId ? ' sel' : '') },
        h('div', { class: 'ellipsis' }, nameNodes(x.name)),
        h('div', {}, h('span', { class: 'tag' + (cls ? ' ' + cls : '') }, q.score < 0 ? word : `${q.score} · ${word}`)),
        cell(q.hour), cell(q.day), cell(q.week));
    }),
    !rows.length && h('div', { class: 'sub pempty' }, 'Истории пока нет. Подключитесь к VPN: UniConnect сам проверяет серверы раз в пару минут.'))];
}

/* ---- вкладка «Соединения» ---- */
function pnPaintConns() {
  const box = PN.el?.connBox;
  if (!box) return;
  const c = PN.conns;
  if (PN.el.total) PN.el.total.textContent = c ? `Всего: ${c.total ?? c.list.length}` : '';
  if (!c) { box.replaceChildren(h('div', { class: 'sub' }, S.status.state === 'on' ? 'Загружаю…' : 'Подключитесь к VPN, чтобы увидеть соединения.')); return; }
  const q = PN.cq.trim().toLowerCase();
  const isDirect = (x) => x.outbound === 'direct' || x.outbound === 'tg-ws'; // tg-ws — Telegram через WebSocket, тоже мимо VPN
  const isVpn = (x) => !isDirect(x) && x.outbound !== 'block';
  const list = c.list.filter((x) => (PN.cdir === 'all' || (PN.cdir === 'vpn' ? isVpn(x) : PN.cdir === 'direct' ? isDirect(x) : x.outbound === PN.cdir))
    && (!q || [x.host, x.ip, x.process, x.outboundLabel, x.network].some((s) => String(s ?? '').toLowerCase().includes(q))));
  const when = (x) => x.time ?? (x.start ? new Date(x.start).toLocaleTimeString('ru-RU') : '');
  const num = (n) => (n ? fmtBytes(n) : '—');
  const kids = [];
  if (c.kind === 'xray') kids.push(h('div', { class: 'banner warn small' }, 'Ядро Xray не сообщает, какая программа открыла соединение, и сколько оно передало. Чтобы видеть программы и объём по каждому соединению, выберите ядро sing-box в Настройки → Ядра.'));
  if (c.byProcess?.length) kids.push(h('div', { class: 'panel' }, h('div', { class: 'panel-head' }, h('div', { class: 'title grow' }, 'По программам')),
    h('div', { class: 'ptable compact' }, c.byProcess.slice(0, 12).map((p) => h('div', { class: 'tr c3' },
      h('div', { class: 'ellipsis title' }, p.name), h('div', { class: 'meta' }, `${p.count} соед. · ${p.outbounds.join(', ')}`), h('div', { class: 'meta end' }, `↓ ${fmtBytes(p.down)} · ↑ ${fmtBytes(p.up)}`))))));
  kids.push(h('div', { class: 'ptable' },
    h('div', { class: 'tr th c6' }, h('div', {}, 'Время'), h('div', {}, 'Адрес'), h('div', {}, 'Программа'), h('div', {}, 'Выход'), h('div', {}, '↓'), h('div', {}, '↑')),
    list.slice(0, 150).map((x) => h('div', { class: 'tr c6' },
      h('div', { class: 'meta' }, when(x)),
      h('div', { class: 'ellipsis', title: `${x.host}:${x.port}` }, `${x.host || x.ip}:${x.port}`, h('span', { class: 'tag', style: 'margin-left:6px' }, String(x.network).toUpperCase())),
      h('div', { class: 'ellipsis' }, x.process || '—'),
      h('div', { class: 'ellipsis' }, h('span', { class: 'tag ' + (isVpn(x) ? 'hi' : '') }, x.outboundLabel || x.outbound || '—')),
      h('div', { class: 'meta' }, num(x.down)), h('div', { class: 'meta' }, num(x.up)))),
    !list.length && h('div', { class: 'sub pempty' }, 'Соединений нет или они не подходят под фильтр')));
  box.replaceChildren(...kids);
}

function pnConns() {
  const on = S.status.state === 'on';
  PN.el = { connBox: h('div', { class: 'stack' }), total: h('span', { class: 'meta' }, '') };
  if (on && !PN.conns) pnPollConns();
  pnPaintConns();
  return [h('div', { class: 'flex pn-bar' },
    h('input', { type: 'text', placeholder: 'Поиск: адрес, программа, выход…', style: 'max-width:300px', value: PN.cq, oninput: (e) => { PN.cq = e.target.value; pnPaintConns(); } }),
    Seg([['all', 'Все'], ['vpn', 'Через VPN'], ['direct', 'Напрямую']], PN.cdir, (v) => { PN.cdir = v; draw(); }),
    h('div', { class: 'grow' }),
    PN.el.total,
    h('button', { class: 'btn', onclick: () => { pnWatch(); pnPollConns(); } }, 'Обновить')),
  PN.el.connBox];
}

/* ---- вкладка «Правила» ---- */
function pnRules() {
  const r = PN.rules;
  if (!r || Date.now() - PN.rulesAt > 5000) { if (Date.now() - PN.rulesAt > 1500) pnLoadRules(); }
  if (!r) return [h('div', { class: 'sub' }, 'Загружаю правила…')];
  const MODE = { vpn: 'VPN (TUN)', proxy: 'Прокси', direct: 'Напрямую' };
  const group = (key, title, cls) => {
    const g = r.groups[key], items = [...g.domains, ...g.ips];
    return h('div', { class: 'panel' },
      h('div', { class: 'panel-head' }, h('div', { class: 'grow' }, h('div', { class: 'title' }, title), h('div', { class: 'meta' }, `доменов: ${g.domainsTotal} · адресов: ${g.ipsTotal}`)), h('span', { class: 'tag ' + cls }, key === 'direct' ? 'мимо VPN' : key === 'proxy' ? 'через VPN' : 'блок')),
      items.length ? h('div', { class: 'chips-wrap' }, items.slice(0, 120).map((t) => h('span', { class: 'tag' }, t)), items.length > 120 && h('span', { class: 'meta' }, `…и ещё ${g.domainsTotal + g.ipsTotal - 120}`))
        : h('div', { class: 'sub' }, 'Пусто'));
  };
  return [h('div', { class: 'flex pn-bar' }, h('div', { class: 'grow' }), h('button', { class: 'btn', onclick: () => pnLoadRules() }, 'Обновить'), h('button', { class: 'btn', onclick: () => go('routing') }, 'Изменить правила')),
    h('div', { class: 'panel' }, h('div', { class: 'panel-head' }, h('div', { class: 'title grow' }, 'Профиль')),
      pnKv([['Профиль', r.name], ['Режим', r.mode === 'global' ? 'Глобально: всё через VPN' : 'По правилам'], ['Всё остальное', r.final === 'proxy' ? 'через VPN' : 'напрямую'], ['Порядок проверки', (r.order ?? []).map((x) => ({ block: 'Блок', direct: 'Напрямую', proxy: 'VPN' }[x] ?? x)).join(' → ')]])),
    group('direct', 'Напрямую', 'ok'), group('proxy', 'Через VPN', 'hi'), group('block', 'Блокировать', 'bad'),
    r.apps.length > 0 && h('div', { class: 'panel' }, h('div', { class: 'panel-head' }, h('div', { class: 'title grow' }, 'Правила для программ')),
      h('div', { class: 'ptable compact' }, r.apps.map((a) => h('div', { class: 'tr c3' }, h('div', { class: 'title ellipsis' }, a.exe), h('div', { class: 'meta' }, a.server ?? 'как у основного'), h('div', { class: 'end' }, h('span', { class: 'tag hi' }, MODE[a.mode] ?? a.mode)))))),
    r.zapretDirect && (r.zapretDirect.exes.length || r.zapretDirect.domainsTotal || r.zapretDirect.ips.length) > 0 && h('div', { class: 'panel' },
      h('div', { class: 'panel-head' }, h('div', { class: 'grow' }, h('div', { class: 'title' }, 'Идёт напрямую из-за Zapret'), h('div', { class: 'meta' }, 'Эти программы и адреса обходят VPN, потому что их обрабатывает Zapret'))),
      h('div', { class: 'chips-wrap' }, [...r.zapretDirect.exes, ...r.zapretDirect.domains.slice(0, 80), ...r.zapretDirect.ips.slice(0, 40)].map((t) => h('span', { class: 'tag' }, t)))),
    r.bindings.length > 0 && h('div', { class: 'panel' }, h('div', { class: 'panel-head' }, h('div', { class: 'title grow' }, 'Сервер на домены')),
      h('div', { class: 'ptable compact' }, r.bindings.map((b) => h('div', { class: 'tr c2' }, h('div', { class: 'ellipsis' }, b.match.join(', ')), h('div', { class: 'meta end' }, b.server)))))];
}

/* ---- вкладка «Логи» ---- */
function pnLogs() {
  const q = PN.lq.toLowerCase();
  const shown = logs.filter((l) => !(hideAccess && /\baccepted\b/.test(l))).filter((l) => (PN.lf === 'all' || (PN.lf === 'err' && logCls(l) === 'l-err') || (PN.lf === 'warn' && ['l-err', 'l-warn'].includes(logCls(l)))) && (!q || l.toLowerCase().includes(q))).slice(-400);
  const pre = h('pre', { class: 'log', style: 'height:55vh' }, shown.length ? shown.map((l) => h('div', { class: 'lline ' + logCls(l) }, l)) : 'Логи появятся после подключения.');
  setTimeout(() => { pre.scrollTop = pre.scrollHeight; }, 0);
  return [h('div', { class: 'flex pn-bar' },
    Seg([['all', 'Все'], ['warn', 'Важные'], ['err', 'Ошибки']], PN.lf, (v) => { PN.lf = v; draw(); }),
    h('input', { type: 'text', placeholder: 'Поиск по логам…', style: 'max-width:240px', value: PN.lq, oninput: (e) => { PN.lq = e.target.value; clearTimeout(PN.lt); PN.lt = setTimeout(draw, 250); } }),
    h('div', { class: 'grow' }),
    h('button', { class: 'btn', onclick: () => { call('copy', logs.join('\n')); toast('Логи скопированы'); } }, 'Копировать')), pre];
}

/* ---- страница ---- */
function pagePanel() {
  PN.el = null;
  if (Date.now() - PN.watchAt > 8000) pnWatch();
  const body = { overview: pnOverview, servers: pnServers, quality: pnQuality, conns: pnConns, rules: pnRules, logs: pnLogs }[pnTab] ?? pnOverview;
  return [h('div', { class: 'flex pn-head' }, h('h1', { style: 'margin:0' }, 'Панель'), h('div', { class: 'grow' }),
    h('button', { class: 'btn small', title: 'zashboard и другие панели в браузере', onclick: () => openWebPanel() }, icon('globe', 16), ' Веб-панель'),
    Seg(PN_TABS, pnTab, (v) => { pnTab = v; PN.el = null; draw(); })), body()];
}
