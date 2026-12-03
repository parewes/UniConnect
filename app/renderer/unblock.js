'use strict';
/* =====================================================================
   «Разблокировать сервер»: если провайдер блокирует сервер по первым пакетам,
   ядро режет и подготавливает начало соединения до него (как Zapret). Сервер не меняется.
   Хелперы (h, call, toast, safe, Row, Seg, Switch, icon …) — из app.js.
   ===================================================================== */

let ubSel = null;    // какой сервер открыт на странице
let ubInfo = null;   // профили ядра и текущая сеть
let ubResult = {};   // последний итог проверки по серверу
let ubInfoAt = 0;

const UB_SPLIT = [['sni', 'Посередине имени'], ['labels', 'Каждую часть имени'], ['first', 'После 1-го байта'], ['chunks', 'Кусками'], ['none', 'Не резать']];

function openUnblock(id) { ubSel = id || S.selectedServerId; go('unblock'); }

function ubRun(id, pick) {
  return safe(async () => {
    toast(pick ? 'Подбираю профиль: проверяю сервер без дробления и с каждым профилем…' : 'Проверяю обход…');
    const r = await call('unblockTest', id, { pick });
    ubResult[id] = r;
    if (!r.blocked && pick) toast('Сервер отвечает и без дробления: в этой сети он не заблокирован');
    else if (r.best) toast(pick ? `Подобрано: ${ubName(r.best)}` : `Лучше всего: ${ubName(r.best)}`);
    else toast('Ни один профиль не помог: возможно, сервер заблокирован по адресу', true);
    ubInfoAt = 0;
    draw();
  })();
}

function ubName(id) {
  if (id === 'off') return 'Без дробления';
  return ubInfo?.presets?.find((p) => p.id === id)?.label || id;
}

function ubResultCard(id) {
  const r = ubResult[id];
  if (!r) return null;
  const cell = (ok, text) => h('span', { class: 'ubres ' + (ok ? 'good' : 'bad') }, text);
  return h('div', { class: 'card' },
    h('h2', {}, 'Итог проверки'),
    h('div', { class: 'sub', style: 'margin-bottom:8px' }, r.blocked
      ? (r.best ? 'Без дробления сервер не отвечает, с дроблением отвечает. Лучший профиль отмечен.' : 'Не помог ни один профиль. Возможно, сервер заблокирован по адресу: тогда поможет только другой адрес или порт.')
      : 'Сервер отвечает и без дробления: в этой сети разблокировка не нужна.'),
    h('div', { class: 'ubtable' }, r.rows.map((x) => h('div', { class: 'ubrow' + (x.profile === r.best ? ' best' : '') },
      h('span', { class: 'grow' }, ubName(x.profile), x.profile === r.best && h('span', { class: 'tag' }, 'лучший')),
      x.ok ? cell(true, `${x.ms} мс`) : cell(false, x.error || 'не прошло'),
      x.ok && (x.big ? cell(true, `крупный ответ ✓ ${(x.kbps / 1000).toFixed(1)} Мбит/с`) : cell(false, `крупный ответ ✗ ${x.kb} КБ`))))),
    h('div', { class: 'label', style: 'margin-top:12px' }, 'Отчёт для разработчика'),
    h('div', { class: 'sub' }, 'В отчёте нет адреса сервера, ключей, подписки и названия вашей сети.'),
    h('textarea', { readonly: true, rows: 6, class: 'mono', value: r.report }),
    h('div', { class: 'flex' }, h('button', { class: 'btn small', onclick: safe(async () => { await navigator.clipboard.writeText(r.report); toast('Отчёт скопирован'); }) }, 'Копировать')));
}

function pageUnblock() {
  if (!ubInfo || Date.now() - ubInfoAt > 60000) {
    ubInfoAt = Date.now();
    call('unblockInfo').then((r) => { ubInfo = r; draw(); }, () => {});
  }
  const back = h('div', { class: 'backhead' }, h('button', { class: 'ibtn round back', title: 'Назад', onclick: () => go('servers') }, icon('chevron', 18)), h('h1', {}, 'Разблокировать сервер'));
  const list = (S.servers || []).filter((x) => x.supported);
  const sel = list.find((x) => x.id === (ubSel ?? S.selectedServerId)) || list[0];
  if (!sel) return [back, h('div', { class: 'card' }, 'Сначала добавьте сервер на вкладке «Серверы».')];
  ubSel = sel.id;
  const cfg = S.unblock?.[sel.id] || { on: false, profile: 'auto', manual: { split: 'sni', records: true, segments: true, size: '20-60', delay: '5-15', until: 'all', packets: 1 }, nets: {} };
  const m = cfg.manual || {};
  const set = (patch) => safe(() => call('setUnblock', sel.id, patch))();
  const setM = (patch) => set({ manual: patch });
  const net = ubInfo?.net;
  const curNet = net && cfg.nets?.[net.key];
  const busy = S.ubBusy;
  const tcp = sel.ubTcp !== false;
  const presets = ubInfo?.presets || [];
  const preset = presets.find((p) => p.id === cfg.profile);
  const nowText = !cfg.on ? 'Выключено: соединение с сервером идёт как обычно.'
    : cfg.profile === 'manual' ? 'Включено: ваши параметры.'
      : cfg.profile !== 'auto' ? `Включено: «${ubName(cfg.profile)}».`
        : curNet ? (curNet.profile === 'off' ? `Для сети «${net.label}» дробление не нужно (сервер и так отвечает).` : `Для сети «${net.label}»: «${ubName(curNet.profile)}» (подобран ${new Date(curNet.at).toLocaleDateString('ru-RU')}).`)
          : `Для сети «${net?.label ?? '…'}» профиль ещё не подобран — пока «${ubName('sni-rec')}». Нажмите «Подобрать».`;
  const nets = Object.entries(cfg.nets || {});
  return [back,
    h('div', { class: 'card stack' },
      h('div', { class: 'flex' },
        h('select', { onchange: (e) => { ubSel = e.target.value; draw(); }, style: 'max-width:360px' },
          list.map((x) => h('option', { value: x.id, selected: x.id === sel.id }, plainName(x.name)))),
        srvTags(sel))),
    h('div', { class: 'card' },
      Row('Разблокировать сервер', 'Если провайдер блокирует сервер по первым пакетам (DPI, ТСПУ), UniConnect нарежет начало соединения до него так, как это делает Zapret. Сервер и панель менять не нужно. Может помочь, но не обязательно: у разных провайдеров по-разному.',
        Switch(!!cfg.on, (v) => set({ on: v }))),
      !tcp && h('div', { class: 'banner warn' }, 'Этот сервер работает по UDP (Hysteria2, TUIC, WireGuard): дробление TCP ему не поможет. Для UDP будет отдельная настройка.'),
      h('div', { class: 'sub', style: 'margin:4px 0 10px' }, nowText),
      h('div', { class: 'flex' },
        h('button', { class: 'btn primary', disabled: !!busy || !tcp, onclick: () => ubRun(sel.id, true) }, busy?.serverId === sel.id ? 'Проверяю…' : 'Подобрать'),
        h('button', { class: 'btn', disabled: !!busy || !tcp, onclick: () => ubRun(sel.id, false) }, 'Проверить обход')),
      h('div', { class: 'sub', style: 'margin-top:8px' }, '«Подобрать» проверяет сервер без дробления и с каждым профилем, запоминает лучший для этой сети и включает разблокировку. Если подключение включено, на 10–30 секунд оно выключится и включится обратно.')),
    !simpleUI() && h('div', { class: 'card' },
      h('h2', {}, 'Профиль'),
      Row('Как резать', preset?.desc || (cfg.profile === 'auto' ? 'Для каждой сети (Wi-Fi, провайдер) свой профиль: подбирается кнопкой «Подобрать» и запоминается.' : 'Свои параметры ниже.'),
        h('select', { onchange: (e) => set({ profile: e.target.value }), style: 'width:230px;flex:none' },
          h('option', { value: 'auto', selected: cfg.profile === 'auto' }, 'Авто (по сети)'),
          presets.map((p) => h('option', { value: p.id, selected: cfg.profile === p.id }, p.label)),
          h('option', { value: 'manual', selected: cfg.profile === 'manual' }, 'Вручную'))),
      cfg.profile === 'manual' && [
        Row('Где резать', 'Имя сайта (SNI) в приветствии TLS — то, что ищет DPI', Seg(UB_SPLIT, m.split, (v) => setM({ split: v }))),
        Row('Делить запись TLS', 'Приветствие уходит несколькими записями TLS: помогает против DPI, который собирает пакеты', Switch(m.records !== false, (v) => setM({ records: v }))),
        Row('Отдельными пакетами', 'Каждая часть уходит своим пакетом TCP', Switch(m.segments !== false, (v) => setM({ segments: v }))),
        m.split === 'chunks' && Row('Размер кусков, байт', 'Например 20-60', h('input', { type: 'text', value: m.size, style: 'max-width:110px', onchange: (e) => setM({ size: e.target.value }) })),
        m.split === 'chunks' && Row('Только до конца имени', 'Резать кусками только начало, дальше одним пакетом — быстрее', Switch(m.until === 'sni', (v) => setM({ until: v ? 'sni' : 'all' }))),
        Row('Пауза между пакетами, мс', 'Например 5-15', h('input', { type: 'text', value: m.delay, style: 'max-width:110px', onchange: (e) => setM({ delay: e.target.value }) })),
        Row('Сколько первых отправок', 'Обычно хватает одной — приветствия TLS', h('input', { type: 'number', min: 1, max: 8, value: m.packets, style: 'max-width:80px', onchange: (e) => setM({ packets: +e.target.value }) }))],
      nets.length > 0 && h('div', { class: 'label', style: 'margin-top:12px' }, 'Подобрано для сетей'),
      nets.map(([k, n]) => h('div', { class: 'row' },
        h('div', { class: 'grow' }, h('div', { class: 'title' }, n.label || 'сеть', k === net?.key && h('span', { class: 'tag' }, 'сейчас')),
          h('div', { class: 'sub' }, `${ubName(n.profile)} · ${n.at ? new Date(n.at).toLocaleDateString('ru-RU') : ''}`)),
        h('button', { class: 'btn small', title: 'Забыть', onclick: () => set({ forgetNet: k }) }, '✕')))),
    ubResultCard(sel.id)];
}
