'use strict';
/* «Оформление»: готовые образы, цвета, анимации, значки, текст, свои картинки.
   Всё применяется сразу, без перезапуска: окно — живой предпросмотр. */

// какой готовый образ сейчас стоит (сравниваем главные признаки)
function currentStyle(t) {
  const m = motionCfg(t);
  return Object.entries(STYLES).find(([, st]) => st.v.preset === t.preset && (st.v.accent ?? null) === (t.accent ?? null) && st.v.bgAnim === m.bgAnim)?.[0] ?? null;
}
function applyStyle(id, setTheme) {
  const v = { ...STYLES[id].v };
  if (!v.font) v.font = 'system';
  setTheme(v, true);
  const r = document.querySelector(`.look-card[data-id="${id}"]`)?.getBoundingClientRect();
  if (r) setTimeout(() => connectFx(r.left + r.width / 2, r.top + r.height / 2, 'burst', [v.accent, '#ffffff']), 60);
}

function styleCards(t, setTheme) {
  const cur = currentStyle(t);
  return h('div', { class: 'look-grid' }, Object.entries(STYLES).map(([id, st]) => h('button', { class: 'look-card' + (cur === id ? ' on' : ''), 'data-id': id, onclick: () => applyStyle(id, setTheme) },
    h('div', { class: 'look-pv', style: stylePreview(id), 'data-bg': st.v.bgAnim },
      h('i', { class: 'lp-side' }), h('i', { class: 'lp-card' }), h('i', { class: 'lp-card b' }), h('i', { class: 'lp-btn', style: `background:${st.v.accent}` }),
      cur === id && h('span', { class: 'look-on' }, icon('check', 14))),
    h('div', { class: 'look-name' }, st.name), h('div', { class: 'look-desc' }, st.desc))));
}

// плитки выбора с значком: живой фон, характер движения, стиль значков
const Tiles = (opts, value, on, extra = () => null) => h('div', { class: 'tiles' }, opts.map(([v, label, ico]) =>
  h('button', { class: 'tile' + (v === value ? ' on' : ''), onclick: () => on(v) }, extra(v) ?? (ico && icon(ico, 20)), h('span', {}, label))));

const BG_ICON = { aurora: 'sparkles', net: 'chain', stars: 'star', waves: 'wave', bokeh: 'bubbles', grid: 'grid', rain: 'code', none: 'x' };
const FX_ICON = { burst: 'spark', confetti: 'sparkles', ring: 'wifi', none: 'x' };

function motionCard(t, setTheme) {
  const m = motionCfg(t);
  const off = m.anim === 'off';
  const easeDemo = (k) => h('span', { class: 'ease-demo', style: `--demo:${easeOf(k)}` }, h('i'));
  const replay = () => { enter = true; draw(); };
  const sw = (title, sub, key) => Row(title, sub, Switch(!!m[key], (v) => setTheme({ [key]: v }, true)));
  return h('div', { class: 'card stack look-sec' + (off ? ' dim' : '') },
    h('div', { class: 'sec-head' }, h('span', { class: 'sec-ico' }, icon('wand', 20)), h('div', { class: 'grow' }, h('h2', {}, 'Анимации'), h('div', { class: 'sub' }, 'Сколько движения, с какой скоростью и каким характером'))),
    Row('Уровень', off ? 'Анимации выключены: всё появляется сразу' : m.anim === 'calm' ? 'Только плавные переходы, без постоянного движения' : m.anim === 'rich' ? 'Всё живое: свечение, подъём карточек, пульс' : 'Плавно и живо, но без лишнего',
      Seg(ANIM_LEVELS, m.anim, (v) => setTheme({ anim: v, motion: v !== 'off' }, true))),
    !off && h('div', { class: 'row' }, h('div', { style: 'width:170px' }, 'Скорость'),
      h('div', { class: 'grow' }, h('input', { type: 'range', min: 0.5, max: 2, step: 0.1, value: m.animSpeed, oninput: (e) => { setTheme({ animSpeed: Number(e.target.value) }); e.target.nextSibling.textContent = ` ${Number(e.target.value).toFixed(1)}×`; } }),
        h('span', { class: 'sub' }, ` ${Number(m.animSpeed).toFixed(1)}×`)), h('span', { class: 'sub', style: 'width:120px;text-align:right' }, m.animSpeed < 0.9 ? 'медленнее' : m.animSpeed > 1.1 ? 'быстрее' : 'обычная')),
    !off && h('div', { class: 'label' }, 'Характер движения'),
    !off && Tiles(EASE_NAMES, m.ease, (v) => setTheme({ ease: v }, true), easeDemo),
    !off && h('div', { class: 'flex' }, h('div', { class: 'label grow', style: 'margin:0' }, 'Переход между разделами'), h('button', { class: 'btn small', onclick: replay }, icon('play', 14), ' Показать')),
    !off && Tiles(PAGE_FX, m.pageFx, (v) => { setTheme({ pageFx: v }); setTimeout(replay, 30); }, (v) => h('span', { class: 'pfx-demo', 'data-fx': v }, h('i'), h('i'), h('i'))),
    !off && h('div', { class: 'flex' }, h('div', { class: 'label grow', style: 'margin:0' }, 'Кнопка подключения'),
      h('button', { class: 'btn small', title: 'Показать, как кнопка выглядит при подключении', onclick: () => pfxPreview() }, icon('play', 14), ' Показать')),
    !off && h('div', { class: 'pfx-tiles' }, Tiles(POWER_ANIMS, t.powerAnim || (t.powerWaves === false ? 'none' : 'orbit'), (v) => { setTheme({ powerAnim: v, powerWaves: v !== 'none' }, true); setTimeout(pfxPreview, 60); }, (v) => pfxMini(v))),
    !off && h('div', { class: 'flex' }, h('div', { class: 'label grow', style: 'margin:0' }, 'Эффект при подключении'),
      h('button', { class: 'btn small', onclick: (e) => { const r = e.currentTarget.getBoundingClientRect(); connectFx(r.left + r.width / 2, r.top + r.height / 2, m.fx === 'none' ? 'burst' : m.fx); } }, icon('spark', 14), ' Показать')),
    !off && Tiles(CONNECT_FX.map(([v, l]) => [v, l, FX_ICON[v]]), m.fx, (v) => { setTheme({ fx: v }, true); }),
    !off && sw('Подсветка под курсором', 'Карточки мягко светятся там, где мышь', 'spot'),
    !off && sw('Объёмный наклон', 'Плитки и кнопка подключения поворачиваются за курсором', 'tilt'),
    !off && sw('Волна от нажатия', 'Круги расходятся от места клика', 'ripple'),
    !off && sw('Живые цифры', 'Скорость и счётчики меняются с плавным сдвигом', 'roll'),
    !off && sw('Движение значков', 'Шестерёнка крутится, график рисуется, колокольчик звенит — при наведении', 'iconAnim'));
}

// карточки «Ваш компьютер»: слабый / средний / мощный — сразу выставляют анимации и эффекты
function perfCards(t, onPick, big = false) {
  const g = perfGuess();
  const cur = t.perf || '';
  return h('div', { class: 'perf-grid' + (big ? ' big' : '') }, PERF_TIERS.map(([id, name, sub, ico, , bullets], i) =>
    h('button', { class: 'perf-card t-' + id + (cur === id ? ' on' : ''), style: `--i:${i}`, onclick: () => onPick(id) },
      g.tier === id && h('span', { class: 'perf-rec' }, icon('star', 12), ' Рекомендуем'),
      h('div', { class: 'perf-viz' }, h('i', { class: 'pv-orb' }), h('i', { class: 'pv-ring' }), h('b'), h('b'), h('b'), h('b'), h('b'), h('b')),
      h('div', { class: 'perf-head' }, h('span', { class: 'perf-ico' }, icon(ico, 20)), h('div', {}, h('div', { class: 'perf-name' }, name), h('div', { class: 'sub' }, sub))),
      h('div', { class: 'perf-bars' }, [0, 1, 2].map((k) => h('i', { class: k <= i ? 'on' : '' }))),
      h('ul', { class: 'perf-list' }, bullets.map((x) => h('li', {}, icon('check', 13), x))),
      cur === id && h('span', { class: 'perf-check' }, icon('check', 14)))));
}
function applyPerf(id, setTheme) {
  const tier = PERF_TIERS.find((x) => x[0] === id);
  if (tier) setTheme({ ...tier[4], perf: id, motion: tier[4].anim !== 'off', powerWaves: tier[4].powerAnim !== 'none' }, true);
}
function perfCard(t, setTheme) {
  const g = perfGuess();
  return h('div', { class: 'card stack look-sec' },
    h('div', { class: 'sec-head' }, h('span', { class: 'sec-ico' }, icon('gauge', 20)),
      h('div', { class: 'grow' }, h('h2', {}, 'Ваш компьютер'), h('div', { class: 'sub' }, `Сколько красоты потянет компьютер. У вас ${g.cores} ${plural(g.cores, 'поток', 'потока', 'потоков')} процессора${navigator.deviceMemory ? ` и около ${g.mem} ГБ памяти` : ''}. Выбор сразу настраивает анимации и эффекты — ниже всё можно поправить вручную`))),
    perfCards(t, (id) => { applyPerf(id, setTheme); toast(`Профиль «${PERF_TIERS.find((x) => x[0] === id)[1]}» применён`); }));
}

// эффекты: готовые наборы и ручная настройка
function effectsCard(t, setTheme) {
  const m = motionCfg(t);
  const slider = (label, key, min, max, step, fmt, hint) => h('div', { class: 'row' }, h('div', { style: 'width:170px' }, label, hint && h('div', { class: 'sub' }, hint)),
    h('div', { class: 'grow' }, h('input', { type: 'range', min, max, step, value: m[key], oninput: (e) => { setTheme({ [key]: Number(e.target.value) }); e.target.nextSibling.textContent = ' ' + fmt(Number(e.target.value)); } }),
      h('span', { class: 'sub' }, ' ' + fmt(Number(m[key])))));
  const sw = (title, sub, key) => Row(title, sub, Switch(!!m[key], (v) => setTheme({ [key]: v }, true)));
  const presetOn = (v) => Object.entries(v).every(([k, x]) => m[k] === x);
  return h('div', { class: 'card stack look-sec' },
    h('div', { class: 'sec-head' }, h('span', { class: 'sec-ico' }, icon('sparkles', 20)),
      h('div', { class: 'grow' }, h('h2', {}, 'Эффекты'), h('div', { class: 'sub' }, 'Свечение, стекло, блики, плёнка и свет по краям. Готовый набор в один клик или каждый эффект отдельно'))),
    h('div', { class: 'fx-presets' }, FX_PRESETS.map(([id, name, ico, v]) => h('button', { class: 'fx-preset p-' + id + (presetOn(v) ? ' on' : ''), onclick: () => setTheme({ ...v }, true) },
      h('span', { class: 'fx-swatch' }, icon(ico, 18)), h('span', {}, name)))),
    slider('Свечение', 'glow', 0, 2.5, 0.1, (v) => (v === 0 ? 'нет' : `${Math.round(v * 100)}%`), 'ореол кнопки и подсветка'),
    slider('Размытие стекла', 'blur', 0, 40, 1, (v) => (v === 0 ? 'нет' : `${v} px`), 'для эффекта «стекло»'),
    slider('Размер кнопки', 'orbScale', 0.8, 1.3, 0.05, (v) => `${Math.round(v * 100)}%`, 'кнопка подключения'),
    sw('Стекло', 'Карточки становятся полупрозрачными, сквозь них виден живой фон', 'glass'),
    sw('Блики', 'По кнопкам и плиткам пробегает свет при наведении', 'shine'),
    sw('Светящиеся края', 'По рамкам карточек медленно бежит свет цвета акцента', 'edges'),
    sw('Хвост за курсором', 'За мышью тянется светящийся след', 'trail'),
    sw('Зерно плёнки', 'Лёгкий шум, как у кино', 'grain'),
    sw('Виньетка', 'Края окна чуть темнее — взгляд в центре', 'vignette'));
}

// маленькая живая кнопка в плитке: та же анимация, что на главной
function pfxMini(v) {
  return h('span', { class: 'pfx-mini orb on', 'data-pfx': v }, h('i', { class: 'wave' }), h('i', { class: 'wave w2' }), h('i', { class: 'orbit o1' }, h('b')),
    h('i', { class: 'pfx' }, h('b'), h('b'), h('b'), h('b'), h('b'), h('b'), h('b'), h('b')), h('span', { class: 'power on' }));
}
// большой показ поверх окна на 3 секунды
function pfxPreview() {
  document.querySelector('.pfx-show')?.remove();
  const src = typeof iconSrc === 'function' ? iconSrc(S.settings.appIcon) : '/icon.png';
  const el = h('div', { class: 'pfx-show', onclick: () => el.remove() }, h('div', { class: 'orb on' },
    h('i', { class: 'wave' }), h('i', { class: 'wave w2' }), h('i', { class: 'wave w3' }),
    h('i', { class: 'orbit o1' }, h('b')), h('i', { class: 'orbit o2' }, h('b')), h('i', { class: 'orbit o3' }, h('b')),
    h('i', { class: 'pfx' }, h('b'), h('b'), h('b'), h('b'), h('b'), h('b'), h('b'), h('b')),
    h('button', { class: 'power on' }, h('img', { class: 'powerimg', src, alt: '' }))));
  document.body.append(el);
  setTimeout(() => { el.classList.add('out'); setTimeout(() => el.remove(), 400); }, 3200);
}

function backgroundCard(t, setTheme) {
  const m = motionCfg(t);
  const canvas = !['aurora', 'none'].includes(m.bgAnim);
  return h('div', { class: 'card stack look-sec' },
    h('div', { class: 'sec-head' }, h('span', { class: 'sec-ico' }, icon('sparkles', 20)), h('div', { class: 'grow' }, h('h2', {}, 'Живой фон'), h('div', { class: 'sub' }, 'Что движется за интерфейсом. Работает и вместе со своей картинкой'))),
    Tiles(BG_ANIMS.map(([v, l]) => [v, l, BG_ICON[v]]), m.bgAnim, (v) => setTheme({ bgAnim: v }, true)),
    canvas && h('div', { class: 'row' }, h('div', { style: 'width:170px' }, 'Плотность'),
      h('div', { class: 'grow' }, h('input', { type: 'range', min: 0.4, max: 2, step: 0.1, value: m.bgDensity, oninput: (e) => { setTheme({ bgDensity: Number(e.target.value) }); e.target.nextSibling.textContent = ` ${Math.round(e.target.value * 100)}%`; } }),
        h('span', { class: 'sub' }, ` ${Math.round(m.bgDensity * 100)}%`))),
    Row('Матовое стекло', 'Карточки становятся полупрозрачными и размывают фон за собой', Switch(!!m.glass, (v) => setTheme({ glass: v }, true))));
}

function iconsCard(t, setTheme) {
  const m = motionCfg(t);
  const sample = ['shield', 'servers', 'routing', 'bolt', 'gear', 'palette'];
  const VAR = { duo: '--ic-fill:.22;--icon-w:1.75;--ic-glow:none', line: '--ic-fill:0;--icon-w:1.7;--ic-glow:none', bold: '--ic-fill:.34;--icon-w:2.25;--ic-glow:none',
    glow: '--ic-fill:.24;--icon-w:1.85;--ic-glow:drop-shadow(0 0 5px color-mix(in srgb, currentColor 55%, transparent))' };
  return h('div', { class: 'card stack look-sec' },
    h('div', { class: 'sec-head' }, h('span', { class: 'sec-ico' }, icon('star', 20)), h('div', { class: 'grow' }, h('h2', {}, 'Значки'), h('div', { class: 'sub' }, 'Стиль значков в меню, на кнопках и в списках'))),
    h('div', { class: 'icon-styles' }, ICON_STYLES.map(([v, l]) => h('button', { class: 'icon-style' + (m.iconStyle === v ? ' on' : ''), style: VAR[v], onclick: () => setTheme({ iconStyle: v }, true) },
      h('div', { class: 'is-row' }, sample.map((n) => icon(n, 22))), h('span', {}, l)))));
}

function colorsCard(t, setTheme, themeCards, accentNow) {
  return h('div', { class: 'card stack look-sec' },
    h('div', { class: 'sec-head' }, h('span', { class: 'sec-ico' }, icon('palette', 20)), h('div', { class: 'grow' }, h('h2', {}, 'Тема и цвет'), h('div', { class: 'sub' }, 'Основные цвета окна и акцент для кнопок, ползунков и подсветки'))),
    h('div', { class: 'themes' }, themeCards),
    h('div', { class: 'row' }, h('div', { style: 'width:170px' }, 'Акцентный цвет'),
      h('div', { class: 'swatches' }, ACCENTS.map((c) => h('div', { class: 'swatch' + (t.accent === c ? ' on' : ''), style: `background:${c}`, title: c, onclick: () => setTheme({ accent: c }, true) })),
        h('input', { type: 'color', value: accentNow, title: 'Любой цвет', oninput: (e) => setTheme({ accent: e.target.value }) }),
        t.accent && h('button', { class: 'btn small', onclick: () => setTheme({ accent: null }, true) }, 'Как в теме'))));
}

function shapeCard(t, setTheme, range) {
  return h('div', { class: 'card stack look-sec' },
    h('div', { class: 'sec-head' }, h('span', { class: 'sec-ico' }, icon('type', 20)), h('div', { class: 'grow' }, h('h2', {}, 'Текст и форма'), h('div', { class: 'sub' }, 'Скругление, размер, плотность и шрифт'))),
    range('Скругление углов', 'radius', 0, 28, 1, (v) => ` ${v} px`),
    range('Размер текста', 'fontScale', 0.85, 1.3, 0.05, (v) => ` ${Math.round(v * 100)}%`),
    Row('Плотность', null, Seg([['comfortable', 'Обычная'], ['compact', 'Компактная']], t.density, (v) => setTheme({ density: v }, true))));
}

function pageSettingsLook() {
  const { s, t, setTheme, range, themeCards, accentNow } = settingsCtx();
  const reset = () => setTheme({ ...STYLES.premium.v, font: 'system', fontScale: 1, density: 'comfortable', animSpeed: 1, bgDensity: 1, ripple: true, roll: true, iconAnim: true, motion: true }, true);
  return [BACK('Оформление'),
    h('div', { class: 'card stack look-sec look-hero' },
      h('div', { class: 'sec-head' }, h('span', { class: 'sec-ico' }, icon('layers', 20)), h('div', { class: 'grow' }, h('h2', {}, 'Готовые образы'), h('div', { class: 'sub' }, 'Тема, цвет, живой фон, движение и значки — одним нажатием. Потом любую часть можно поменять ниже')),
        h('button', { class: 'btn small', title: 'Вернуть образ «Премиум» и обычные настройки', onclick: reset }, icon('refresh', 14), ' Сбросить')),
      styleCards(t, setTheme)),
    perfCard(t, setTheme),
    colorsCard(t, setTheme, themeCards, accentNow),
    backgroundCard(t, setTheme),
    motionCard(t, setTheme),
    effectsCard(t, setTheme),
    iconsCard(t, setTheme),
    shapeCard(t, setTheme, range),
    h('div', { class: 'card stack' }, h('h2', {}, 'Язык, режим и иконка'), ...langIconRows(s)),
    customLookCard(),
    homeLayoutCard(),
  ];
}
