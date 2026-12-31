'use strict';
/* «Оформление»: готовые образы, цвета, живой фон, движение, эффекты, значки, свои картинки — по вкладкам, строится только открытая.
   Всё применяется сразу, без перезапуска: окно — живой предпросмотр. */

let lookTab = 'looks';
const LOOK_TABS = [['looks', 'layers', 'Образы'], ['color', 'palette', 'Цвет и форма'], ['bg', 'wave', 'Живой фон'], ['move', 'wand', 'Движение'], ['fx', 'sparkles', 'Эффекты'], ['icons', 'star', 'Значки'], ['own', 'sliders', 'Своё и прочее']];
const lookGo = (id) => { lookTab = id; draw(); document.getElementById('main')?.scrollTo?.({ top: 0 }); };

const secHead = (ico, title, sub, ...more) => h('div', { class: 'sec-head' }, h('span', { class: 'sec-ico' }, icon(ico, 20)), h('div', { class: 'grow' }, h('h2', {}, title), h('div', { class: 'sub' }, sub)), ...more);
// плитки выбора: сверху образец (extra) или значок
const Tiles = (opts, value, on, extra = () => null) => h('div', { class: 'tiles' }, opts.map(([v, label, ico]) =>
  h('button', { class: 'tile' + (v === value ? ' on' : ''), onclick: () => on(v) }, extra(v) ?? (ico && icon(ico, 20)), h('span', {}, label))));
const labelled = (text, button) => h('div', { class: 'flex' }, h('div', { class: 'label grow', style: 'margin:0' }, text), button);

/* ---- образы ---- */
function applyStyle(id, setTheme) {
  setTheme(styleValues(id), true);
  const r = document.querySelector(`.look-card[data-id="${id}"]`)?.getBoundingClientRect(), v = STYLES[id].v;
  if (r) setTimeout(() => connectFx(r.left + r.width / 2, r.top + r.height / 2, MOTION.fx, [v.accent, v.accent2 || '#ffffff', '#ffffff']), 60);
}
// случайное сочетание: цвета берутся от готового образа, чтобы они подходили друг другу
function surprise(setTheme, t) {
  const any = (list) => { const x = list[Math.floor(Math.random() * list.length)]; return Array.isArray(x) ? x[0] : x; }, some = (list) => any(list.filter(([v]) => v !== 'none'));
  const weak = t.perf === 'low', v = { ...styleValues(any(Object.keys(STYLES))), bgAnim: weak ? 'none' : some(BG_ANIMS), iconStyle: any(ICON_STYLES), cardStyle: any(CARD_STYLES), btnStyle: any(BTN_STYLES), navStyle: some(NAV_STYLES),
    powerAnim: some(POWER_ANIMS), powerWaves: true, pageFx: some(PAGE_FX), ease: any(EASE_NAMES), fx: some(CONNECT_FX), radius: any([4, 8, 12, 16, 20, 24]), font: 'system' };
  setTheme(v, true);
  setTimeout(() => connectFx(innerWidth / 2, innerHeight * .4), 80);
}
const surpriseBtn = (setTheme, t) => h('button', { class: 'btn small', 'data-tour': 'surprise', title: 'Случайное сочетание темы, фона, значков и движения', onclick: () => surprise(setTheme, t) }, icon('dice', 14), ' Удивить меня');
function styleGrid(t, setTheme) {
  const cur = currentStyle(t);
  return h('div', { class: 'look-grid' }, Object.entries(STYLES).map(([id, st]) => h('button', { class: 'look-card' + (cur === id ? ' on' : ''), 'data-id': id, onclick: () => applyStyle(id, setTheme) },
    h('div', { class: 'look-pv', style: stylePreview(id) }, styleThumb(id),
      h('i', { class: 'lp-side' }), h('i', { class: 'lp-card' }), h('i', { class: 'lp-card b' }), h('i', { class: 'lp-btn', style: `background:${st.v.accent}` }),
      cur === id && h('span', { class: 'look-on' }, icon('check', 14))),
    h('div', { class: 'look-name' }, st.name), h('div', { class: 'look-desc' }, st.desc))));
}
function stylesCard(t, setTheme) {
  return h('div', { class: 'card stack look-sec look-hero' },
    secHead('layers', 'Готовые образы', 'Тема, цвет, живой фон, движение и значки — одним нажатием. Потом любую часть можно поменять',
      surpriseBtn(setTheme, t),
      h('button', { class: 'btn small', title: 'Вернуть образ «Премиум» и обычные настройки', onclick: () => setTheme({ ...styleValues('premium'), fontScale: 1, density: 'comfortable', ripple: true, roll: true, iconAnim: true }, true) }, icon('refresh', 14), ' Сбросить')),
    styleGrid(t, setTheme));
}

/* ---- «Ваш компьютер»: слабый / средний / мощный — сразу выставляют анимации и эффекты ---- */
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
    secHead('gauge', 'Ваш компьютер', `Сколько красоты потянет компьютер. У вас ${g.cores} ${plural(g.cores, 'поток', 'потока', 'потоков')} процессора${navigator.deviceMemory ? ` и около ${g.mem} ГБ памяти` : ''}. Выбор сразу настраивает анимации и эффекты, потом всё можно поправить вручную`),
    perfCards(t, (id) => { applyPerf(id, setTheme); toast(`Профиль «${PERF_TIERS.find((x) => x[0] === id)[1]}» применён`); }));
}

/* ---- цвет и форма ---- */
function colorsCard(t, setTheme, themeCard, accentNow) {
  const ids = (tone) => Object.keys(PRESETS).filter((id) => (tone === 'dark' ? toneOf(id) !== 'light' : toneOf(id) === 'light')), second = accentPair(t, PRESETS[t.preset]?.v ?? PRESETS.dark.v)[1];
  const swatches = (key, now, auto) => h('div', { class: 'swatches' }, ACCENTS.map((c) => h('div', { class: 'swatch' + (t[key] === c ? ' on' : ''), style: `background:${c}`, title: c, onclick: () => setTheme({ [key]: c }, true) })),
    h('input', { type: 'color', value: now, title: 'Любой цвет', oninput: (e) => setTheme({ [key]: e.target.value }) }),
    t[key] && h('button', { class: 'btn small', onclick: () => setTheme({ [key]: key === 'accent' ? null : '' }, true) }, auto));
  return h('div', { class: 'card stack look-sec' },
    secHead('palette', 'Тема и цвет', 'Основные цвета окна и акцент для кнопок, ползунков и подсветки'),
    h('div', { class: 'label' }, 'Тёмные'), h('div', { class: 'themes' }, ids('dark').map(themeCard)),
    h('div', { class: 'label' }, 'Светлые'), h('div', { class: 'themes' }, ids('light').map(themeCard)),
    h('div', { class: 'row' }, h('div', { style: 'width:170px' }, 'Основной цвет'), swatches('accent', accentNow, 'Как в теме')),
    h('div', { class: 'row' }, h('div', { style: 'width:170px' }, 'Второй цвет', h('div', { class: 'sub' }, 'переливы и фоны')), swatches('accent2', second, 'Подобрать самому')));
}
const demo = (kind) => (v) => h('span', { class: `demo demo-${kind}`, 'data-v': v });
function shapeCard(t, setTheme, range) {
  const m = motionCfg(t);
  return h('div', { class: 'card stack look-sec' },
    secHead('card', 'Карточки, кнопки и меню', 'Как они выглядят во всём окне'),
    h('div', { class: 'label' }, 'Карточки'), Tiles(CARD_STYLES, m.cardStyle, (v) => setTheme({ cardStyle: v }, true), demo('card')),
    h('div', { class: 'label' }, 'Кнопки'), Tiles(BTN_STYLES, m.btnStyle, (v) => setTheme({ btnStyle: v }, true), demo('btn')),
    h('div', { class: 'label' }, 'Выбранный раздел в меню'), Tiles(NAV_STYLES, m.navStyle, (v) => setTheme({ navStyle: v }, true), demo('nav')),
    range('Скругление углов', 'radius', 0, 28, 1, (v) => ` ${v} px`),
    range('Размер текста', 'fontScale', 0.85, 1.3, 0.05, (v) => ` ${Math.round(v * 100)}%`),
    Row('Плотность', null, Seg([['comfortable', 'Обычная'], ['compact', 'Компактная']], t.density, (v) => setTheme({ density: v }, true))));
}

/* ---- живой фон ---- */
// сколько фон стоит на самом деле: по времени, которое окно тратит на его кадр
function bgLoad() {
  if (!BG.cv) return MOTION.bgAnim === 'none' ? 'Фон выключен и ничего не тратит' : 'Этот фон двигает видеокарта, процессор он почти не занимает';
  if (BG.still) return 'Анимации выключены: фон нарисован один раз и стоит';
  const fps = bgRate(), pct = BG.cost * fps / 10;
  return `Кадр рисуется за ${BG.cost < .1 ? 'меньше чем 0,1' : BG.cost.toFixed(1).replace('.', ',')} мс, ${fps} раз в секунду: это ${pct < 1 ? 'меньше 1' : Math.round(pct)}% одного ядра процессора${BG.q < 1 ? '. Частиц стало меньше, чтобы окно не тормозило' : ''}`;
}
function backgroundCard(t, setTheme) {
  const m = motionCfg(t), kind = BACKDROPS[m.bgAnim], line = h('span', {}, bgLoad());
  const timer = setInterval(() => { if (!line.isConnected) clearInterval(timer); else line.textContent = bgLoad(); }, 1500);
  return h('div', { class: 'card stack look-sec' },
    secHead('wave', 'Живой фон', 'Что движется за интерфейсом. Наведите на плитку — она оживёт. Работает и вместе со своей картинкой'),
    h('div', { class: 'bg-tiles' }, BG_ANIMS.map(([v, label]) => h('button', { class: 'bg-tile' + (v === m.bgAnim ? ' on' : ''), 'data-id': v, onclick: () => setTheme({ bgAnim: v }, true) }, h('div', {}, bgThumb(v)), h('span', {}, label)))),
    h('div', { class: 'load-line' }, icon('gauge', 18), line),
    kind && Row('Плавность', 'Окно без фокуса и свёрнутое окно фон не рисуют совсем', Seg(BG_SPEEDS, m.bgFps, (v) => setTheme({ bgFps: v }, true))),
    kind && !kind.free && h('div', { class: 'row' }, h('div', { style: 'width:170px' }, 'Плотность'),
      h('div', { class: 'grow' }, h('input', { type: 'range', min: 0.4, max: 2, step: 0.1, value: m.bgDensity, oninput: (e) => { setTheme({ bgDensity: Number(e.target.value) }); e.target.nextSibling.textContent = ` ${Math.round(e.target.value * 100)}%`; } }),
        h('span', { class: 'sub' }, ` ${Math.round(m.bgDensity * 100)}%`))));
}

/* ---- движение ---- */
function motionCard(t, setTheme) {
  const m = motionCfg(t);
  const off = m.anim === 'off';
  const easeDemo = (k) => h('span', { class: 'ease-demo', style: `--demo:${easeOf(k)}` }, h('i'));
  const replay = () => { enter = true; draw(); };
  return h('div', { class: 'card stack look-sec' + (off ? ' dim' : '') },
    secHead('wand', 'Анимации', 'Сколько движения, с какой скоростью и каким характером'),
    Row('Уровень', off ? 'Анимации выключены: всё появляется сразу' : m.anim === 'calm' ? 'Только плавные переходы, без постоянного движения' : m.anim === 'rich' ? 'Всё живое: свечение, пульс, мигающие точки' : 'Плавно и живо, но без лишнего',
      Seg(ANIM_LEVELS, m.anim, (v) => setTheme({ anim: v, motion: v !== 'off' }, true))),
    !off && h('div', { class: 'row' }, h('div', { style: 'width:170px' }, 'Скорость'),
      h('div', { class: 'grow' }, h('input', { type: 'range', min: 0.5, max: 2, step: 0.1, value: m.animSpeed, oninput: (e) => { setTheme({ animSpeed: Number(e.target.value) }); e.target.nextSibling.textContent = ` ${Number(e.target.value).toFixed(1)}×`; } }),
        h('span', { class: 'sub' }, ` ${Number(m.animSpeed).toFixed(1)}×`)), h('span', { class: 'sub', style: 'width:120px;text-align:right' }, m.animSpeed < 0.9 ? 'медленнее' : m.animSpeed > 1.1 ? 'быстрее' : 'обычная')),
    !off && h('div', { class: 'label' }, 'Характер движения'),
    !off && Tiles(EASE_NAMES, m.ease, (v) => setTheme({ ease: v }, true), easeDemo),
    !off && labelled('Переход между разделами', h('button', { class: 'btn small', onclick: replay }, icon('play', 14), ' Показать')),
    !off && Tiles(PAGE_FX, m.pageFx, (v) => { setTheme({ pageFx: v }); setTimeout(replay, 30); }, (v) => h('span', { class: 'pfx-demo', 'data-fx': v }, h('i'), h('i'), h('i'))));
}
function powerCard(t, setTheme) {
  const m = motionCfg(t), FX_ICON = { burst: 'spark', confetti: 'dice', fireworks: 'sparkles', ring: 'wifi', sweep: 'sun', shield: 'shield', bolt: 'bolt', warp: 'rocket', stars: 'star', hearts: 'heart', none: 'x' };
  if (m.anim === 'off') return null;
  return h('div', { class: 'card stack look-sec' },
    secHead('power', 'Кнопка подключения', 'Что происходит вокруг неё и что вспыхивает, когда VPN включился', h('button', { class: 'btn small', title: 'Показать, как кнопка выглядит при подключении', onclick: () => pfxPreview() }, icon('play', 14), ' Показать')),
    h('div', { class: 'pfx-tiles' }, Tiles(POWER_ANIMS, t.powerAnim || (t.powerWaves === false ? 'none' : 'orbit'), (v) => { setTheme({ powerAnim: v, powerWaves: v !== 'none' }, true); if (v !== 'none') setTimeout(pfxPreview, 60); }, (v) => pfxMini(v))),
    h('div', { class: 'label' }, 'Вспышка при подключении'),
    Tiles(CONNECT_FX.map(([v, l]) => [v, l, FX_ICON[v]]), m.fx, (v) => { setTheme({ fx: v }, true); setTimeout(() => connectFx(innerWidth / 2, innerHeight * .45, v), 60); }));
}
function touchCard(t, setTheme) {
  if (motionCfg(t).anim === 'off') return null;
  return h('div', { class: 'card stack look-sec' }, secHead('cursor', 'Отклик на мышь', 'Что происходит под курсором и при нажатии'), fxTiles(t, setTheme, [
    ['spot', 'sun', 'Подсветка под курсором', 'Карточки мягко светятся там, где мышь'], ['tilt', 'layers', 'Объёмный наклон', 'Плитки и кнопка подключения поворачиваются за курсором'], ['ripple', 'wifi', 'Волна от нажатия', 'Круги расходятся от места клика'],
    ['roll', 'chart', 'Живые цифры', 'Скорость и счётчики меняются с плавным сдвигом'], ['iconAnim', 'star', 'Движение значков', 'Шестерёнка крутится, столбики растут, колокольчик звенит'], ['trail', 'wand', 'След за курсором', 'За мышью тянется светящийся след']]),
    motionCfg(t).trail && Row('Каким он будет', null, Seg(TRAILS, motionCfg(t).trailKind, (v) => setTheme({ trailKind: v }, true))));
}

/* ---- эффекты ---- */
const fxTiles = (t, setTheme, list) => { const m = motionCfg(t); return h('div', { class: 'fx-tiles' }, list.map(([key, ico, title, sub]) => h('div', { class: 'fx-tile' + (m[key] ? ' on' : ''), onclick: (e) => { if (!e.target.closest?.('.switch')) setTheme({ [key]: !m[key] }, true); } },
  icon(ico, 20), h('div', { class: 'grow' }, title, h('div', { class: 'sub' }, sub)), Switch(!!m[key], (v) => setTheme({ [key]: v }, true))))); };
function effectsCard(t, setTheme) {
  const m = motionCfg(t);
  const slider = (label, key, min, max, step, fmt, hint) => h('div', { class: 'row' }, h('div', { style: 'width:170px' }, label, hint && h('div', { class: 'sub' }, hint)),
    h('div', { class: 'grow' }, h('input', { type: 'range', min, max, step, value: m[key], oninput: (e) => { setTheme({ [key]: Number(e.target.value) }); e.target.nextSibling.textContent = ' ' + fmt(Number(e.target.value)); } }),
      h('span', { class: 'sub' }, ' ' + fmt(Number(m[key])))));
  const presetOn = (v) => Object.entries(v).every(([k, x]) => m[k] === x);
  return h('div', { class: 'card stack look-sec' },
    secHead('sparkles', 'Эффекты', 'Готовый набор в один клик или каждый эффект отдельно'),
    h('div', { class: 'fx-presets' }, FX_PRESETS.map(([id, name, ico, v]) => h('button', { class: 'fx-preset p-' + id + (presetOn(v) ? ' on' : ''), onclick: () => setTheme({ ...v }, true) },
      h('span', { class: 'fx-swatch' }, icon(ico, 18)), h('span', {}, name)))),
    slider('Свечение', 'glow', 0, 2.5, 0.1, (v) => (v === 0 ? 'нет' : `${Math.round(v * 100)}%`), 'ореол кнопки и подсветка'),
    slider('Размер кнопки', 'orbScale', 0.8, 1.3, 0.05, (v) => `${Math.round(v * 100)}%`, 'кнопка подключения'),
    fxTiles(t, setTheme, [
      ['glass', 'layers', 'Матовое стекло', 'Карточки размывают фон за собой. Самый тяжёлый эффект'], ['edges', 'frame', 'Светящиеся края', 'По рамкам карточек переливается свет'], ['shine', 'sparkles', 'Блики', 'По кнопкам и плиткам пробегает свет при наведении'],
      ['lamp', 'lamp', 'Фонарик', 'Большое мягкое пятно света идёт за мышью'], ['frame', 'card', 'Свет по краю окна', 'Окно изнутри подсвечено цветами темы'], ['garland', 'tree', 'Гирлянда', 'Разноцветные лампочки по верхнему краю'],
      ['scan', 'tv', 'Строчки монитора', 'Как на старом экране, буквы чуть светятся'], ['grain', 'film', 'Зерно плёнки', 'Лёгкий шум, как у кино'], ['vignette', 'eye', 'Виньетка', 'Края окна чуть темнее, взгляд в центре']]),
    m.glass && slider('Размытие стекла', 'blur', 0, 40, 1, (v) => (v === 0 ? 'нет' : `${v} px`), 'меньше — легче для видеокарты'));
}

// маленькая живая кнопка в плитке: та же анимация, что на главной
const pfxLayers = (n) => [h('i', { class: 'wave' }), h('i', { class: 'wave w2' }), n > 2 && h('i', { class: 'wave w3' }), h('i', { class: 'orbit o1' }, h('b')), n > 2 && h('i', { class: 'orbit o2' }, h('b')), n > 2 && h('i', { class: 'orbit o3' }, h('b')),
  h('i', { class: 'pfx' }, h('b'), h('b'), h('b'), h('b'), h('b'), h('b'), h('b'), h('b'))];
const pfxMini = (v) => h('span', { class: 'pfx-mini orb on', 'data-pfx': v }, pfxLayers(2), h('span', { class: 'power on' }));
// большой показ поверх окна на 3 секунды
function pfxPreview() {
  document.querySelector('.pfx-show')?.remove();
  const el = h('div', { class: 'pfx-show', onclick: () => el.remove() }, h('div', { class: 'orb on' }, pfxLayers(3), h('button', { class: 'power on' }, h('img', { class: 'powerimg', src: powerSrc(), alt: '' }))));
  document.body.append(el);
  setTimeout(() => { el.classList.add('out'); setTimeout(() => el.remove(), 400); }, 3200);
}

/* ---- значки ---- */
function iconsCard(t, setTheme) {
  const m = motionCfg(t);
  return h('div', { class: 'card stack look-sec' },
    secHead('star', 'Значки', 'Стиль значков в меню, на кнопках и в списках'),
    h('div', { class: 'icon-styles' }, ICON_STYLES.map(([v, l]) => h('button', { class: 'icon-style' + (m.iconStyle === v ? ' on' : ''), 'data-v': v, onclick: () => setTheme({ iconStyle: v }, true) },
      h('div', { class: 'is-row' }, ['shield', 'chart', 'routing', 'bolt', 'gear', 'globe'].map((n) => icon(n, 22))), h('span', {}, l)))),
    h('div', { class: 'label' }, 'Все значки'), h('div', { class: 'icon-wall' }, Object.keys(ICONS).filter((n) => !['dots', 'chevron', 'x'].includes(n)).map((n) => h('button', { 'aria-hidden': 'true', tabindex: '-1' }, icon(n, 21)))));
}

function pageSettingsLook() {
  const { s, t, setTheme, range, themeCard, accentNow } = settingsCtx();
  const pages = {
    looks: () => [stylesCard(t, setTheme), perfCard(t, setTheme)],
    color: () => [colorsCard(t, setTheme, themeCard, accentNow), shapeCard(t, setTheme, range)],
    bg: () => [backgroundCard(t, setTheme)],
    move: () => [motionCard(t, setTheme), powerCard(t, setTheme), touchCard(t, setTheme)],
    fx: () => [effectsCard(t, setTheme)],
    icons: () => [iconsCard(t, setTheme), appIconCard(s)],
    own: () => [customLookCard(), h('div', { class: 'card stack' }, h('h2', {}, 'Язык и режим'), ...langRows(s)), homeLayoutCard()],
  };
  return [BACK('Оформление'),
    h('div', { class: 'look-tabs' }, LOOK_TABS.map(([id, ico, name]) => h('button', { class: 'look-tab' + (lookTab === id ? ' on' : ''), onclick: () => lookGo(id) }, icon(ico, 17), name))),
    ...(pages[lookTab] ?? pages.looks)()];
}
