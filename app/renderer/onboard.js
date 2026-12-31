'use strict';
/* Первый запуск, «Что нового» после обновления и быстрый поиск (Ctrl+K). */

/* ================= мастер первого запуска ================= */
const OB_STEPS = ['Привет', 'Компьютер', 'Оформление', 'Страна', 'Правила', 'Серверы', 'Готово'];
const OB_FEATURES = [['layers', 'Любые протоколы', 'VLESS, Hysteria2, WireGuard, AmneziaWG и другие'], ['routing', 'Умные маршруты', 'Свои сайты напрямую, остальное через VPN'],
  ['bolt', 'Zapret без VPN', 'Обход блокировок прямо на компьютере'], ['palette', 'Ваш стиль', 'Образы, живой фон, анимации, значки']];
const WIZ_LABELS = { ads: ['Реклама и трекеры', 'блокировать'], youtube: ['YouTube', 'через VPN'], discord: ['Discord', 'через VPN'], telegram: ['Telegram', 'через VPN'],
  'ai-all': ['Нейросети', 'ChatGPT, Claude, Gemini…'], instagram: ['Instagram', 'через VPN'], 'ru-blocked': ['Заблокированное в России', 'через VPN'] };

/* ---- оформление: вкладки с настройками и живой образец рядом ---- */
const OB_LOOK = [['looks', 'layers', 'Образ', (c) => [h('div', { class: 'flex', style: 'justify-content:flex-end;margin-bottom:10px' }, surpriseBtn(c.setTheme, c.t)), styleGrid(c.t, c.setTheme)]],
  ['color', 'palette', 'Цвета', (c) => [colorsCard(c.t, c.setTheme, c.themeCard, c.accentNow)]], ['bg', 'wave', 'Живой фон', (c) => [backgroundCard(c.t, c.setTheme)]],
  ['icons', 'star', 'Значки', (c) => [iconsCard(c.t, c.setTheme)]], ['shape', 'card', 'Карточки и меню', (c) => [shapeCard(c.t, c.setTheme, c.range)]],
  ['fx', 'sparkles', 'Движение', (c) => [motionCard(c.t, c.setTheme), powerCard(c.t, c.setTheme), effectsCard(c.t, c.setTheme)]], ['app', 'image', 'Иконка', (c) => [appIconCard(c.s)]]];
const obTab = (id) => { wiz.look = id; draw(); document.querySelector('.ob-opts')?.scrollTo?.(0, 0); };
// маленькая копия окна из тех же деталей, что и настоящее: видно, как выбранное смотрится вместе
function obLive() {
  return h('div', { class: 'ob-live', 'aria-hidden': 'true', inert: true },
    h('div', { class: 'ol-side' }, ['shield', 'servers', 'apps', 'routing', 'gear'].map((n, i) => h('span', { class: 'nav' + (i ? '' : ' active') }, icon(n, 19)))),
    h('div', { class: 'ol-main' }, h('div', { class: 'ol-orb' }, h('div', { class: 'orb on' }, pfxLayers(3), h('span', { class: 'power on' + (themeImg('powerImg') ? ' custom' : '') }, h('img', { class: 'powerimg', src: powerSrc(), alt: '' })))),
      h('b', {}, 'Финляндия'), h('div', { class: 'card' }, Row('YouTube', 'Через VPN', Switch(true, () => {})), Row('Игра', 'Напрямую', Switch(false, () => {}))),
      h('div', { class: 'flex' }, h('span', { class: 'btn small primary' }, 'Кнопка'), h('span', { class: 'btn small' }, 'Другая'))));
}
// «Пропустить» возвращает вид, который был до этого шага
function obLookBack(t, setTheme) {
  const was = wiz.look0, now = JSON.stringify(t);
  if (was && now !== JSON.stringify(was)) setTheme({ ...Object.fromEntries(Object.keys(t).filter((k) => !(k in was)).map((k) => [k, null])), ...was }, true);
  if (wiz.icon0 !== (S.settings.appIcon ?? 'classic')) patchSettings({ appIcon: wiz.icon0 });
}

const obGo = (step) => { wiz.dir = step > wiz.step ? 1 : -1; wiz.step = step; draw(); };
function obFlag(cc) {
  if (cc === 'other') return h('span', { class: 'ob-flag none' }, icon('globe', 22));
  return h('img', { class: 'ob-flag', src: `flags/${String(cc).toLowerCase()}.png`, alt: '', onerror: (e) => { e.target.replaceWith(h('span', { class: 'ob-flag none' }, icon('globe', 22))); } });
}
function obLogo() {
  return h('div', { class: 'ob-logo' }, h('i', { class: 'ob-ring r1' }), h('i', { class: 'ob-ring r2' }), h('i', { class: 'ob-ring r3' }),
    h('img', { class: 'appicon', src: iconSrc(S.settings.appIcon), alt: '' }));
}
function pageWelcome() {
  wiz ??= { step: 0, dir: 1, country: S.settings.country || 'ru', sets: new Set(['ads', 'youtube', 'discord', 'telegram', 'ai-all']) };
  const ctx = settingsCtx(), { t, setTheme } = ctx;
  const finish = safe(async (e) => {
    const c = wizCountries().find((x) => x[0] === wiz.country) ?? wizCountries().at(-1);
    await call('applyProfilePreset', c[3]).catch(() => {});
    const sets = {};
    for (const [id, tt] of WIZ_SETS) if (wiz.sets.has(id)) sets[id] = tt;
    await patchSettings({ serviceSets: sets, onboarded: true, country: wiz.country, seenNew: WHATS_NEW.id, learn: { tips: true, seen: [], done: [] } });
    const r = e?.currentTarget?.getBoundingClientRect?.();
    connectFx(r ? r.left + r.width / 2 : innerWidth / 2, r ? r.top : innerHeight / 2, 'confetti');
    obGo(6);
  });
  const leave = (show) => {
    learnSave({ tips: wiz.tips !== false });
    wiz = null; page = 'home'; enter = true; draw();
    if (show) setTimeout(() => learnStart('quick'), 700);
    else toast(S.servers.length ? 'Готово! Нажмите большую кнопку, чтобы подключиться' : 'Готово! Добавьте серверы кнопкой «Вставить» и подключайтесь');
  };
  const nav = (next, label = 'Дальше') => h('div', { class: 'ob-nav' },
    wiz.step > 0 ? h('button', { class: 'btn ghost', onclick: () => obGo(wiz.step - 1) }, icon('chevron', 16), ' Назад') : h('span'),
    h('button', { class: 'btn primary big ob-next', onclick: next }, label, icon('arrow', 18)));
  let body;
  if (wiz.step === 0) {
    body = [obLogo(),
      h('h1', { class: 'ob-title' }, 'UniConnect'),
      h('div', { class: 'ob-lead' }, 'Все ваши VPN-серверы, умная маршрутизация и ваш собственный стиль — в одном окне'),
      h('div', { class: 'ob-feats' }, OB_FEATURES.map(([ico, title, text], i) => h('div', { class: 'ob-feat', style: `--i:${i}` }, h('span', { class: 'ob-feat-ico' }, icon(ico, 22)),
        h('div', {}, h('div', { class: 'title' }, title), h('div', { class: 'sub' }, text))))),
      h('div', { class: 'ob-nav center' }, h('button', { class: 'btn primary big ob-next', onclick: () => obGo(1) }, 'Начать', icon('arrow', 18))),
      h('div', { class: 'ob-legal' }, 'Нажимая «Начать», вы соглашаетесь: программа для личного некоммерческого использования. UniConnect не продаёт серверы и не собирает ваши данные — всё хранится только на этом компьютере.')];
  } else if (wiz.step === 1) {
    const g = perfGuess();
    if (!t.perf) applyPerf(g.tier, setTheme); // сразу рекомендованный — дальше можно передумать
    body = [h('div', { class: 'ob-kicker' }, icon('gauge', 16), 'Шаг 1 из 5'), h('h2', { class: 'ob-h' }, 'Какой у вас компьютер?'),
      h('div', { class: 'ob-sub' }, `Подберу анимации и эффекты под его силы: на слабом всё будет лёгким и быстрым, на мощном — максимум красоты. Похоже, у вас ${g.cores} ${plural(g.cores, 'поток', 'потока', 'потоков')} процессора${navigator.deviceMemory ? ` и ${g.mem} ГБ памяти` : ''}.`),
      perfCards(t, (id) => applyPerf(id, setTheme), true),
      nav(() => obGo(2))];
  } else if (wiz.step === 2) {
    wiz.look0 ??= { ...t }; wiz.icon0 ??= S.settings.appIcon ?? 'classic';
    const tab = OB_LOOK.find(([id]) => id === wiz.look) ?? OB_LOOK[0];
    body = [h('div', { class: 'ob-kicker' }, icon('palette', 16), 'Шаг 2 из 5'), h('h2', { class: 'ob-h' }, 'Сделайте программу своей'),
      h('div', { class: 'ob-sub' }, 'Возьмите готовый образ или соберите вид сами по вкладкам. Всё меняется сразу, а потом настраивается в «Оформлении».'),
      h('div', { class: 'ob-tabs' }, OB_LOOK.map(([id, ico, name]) => h('button', { class: 'look-tab' + (tab[0] === id ? ' on' : ''), onclick: () => obTab(id) }, icon(ico, 16), name))),
      h('div', { class: 'ob-studio' }, h('div', { class: 'ob-opts' }, tab[3](ctx)), obLive()),
      h('div', { class: 'ob-nav' }, h('button', { class: 'btn ghost', onclick: () => obGo(1) }, icon('chevron', 16), ' Назад'),
        h('div', { class: 'flex' }, h('button', { class: 'btn', title: 'Оставить обычный вид и идти дальше', onclick: () => { obLookBack(t, setTheme); obGo(3); } }, 'Пропустить'),
          h('button', { class: 'btn primary big ob-next', onclick: () => obGo(3) }, 'Дальше', icon('arrow', 18))))];
  } else if (wiz.step === 3) {
    body = [h('div', { class: 'ob-kicker' }, icon('map', 16), 'Шаг 3 из 5'), h('h2', { class: 'ob-h' }, 'Где вы сейчас?'),
      h('div', { class: 'ob-sub' }, 'Сайты вашей страны (банки, госуслуги, магазины) пойдут напрямую — быстро и без лишних проверок. Остальное — через VPN.'),
      h('div', { class: 'ob-countries' }, wizCountries().map(([id, , name], i) => h('button', { class: 'ob-country' + (wiz.country === id ? ' on' : ''), style: `--i:${i}`, onclick: () => { wiz.country = id; draw(); } },
        obFlag(id), h('span', { class: 'grow' }, name), wiz.country === id && h('span', { class: 'ob-check' }, icon('check', 14))))),
      nav(() => obGo(4))];
  } else if (wiz.step === 4) {
    const list = WIZ_SETS.filter(([id]) => id !== 'ru-blocked' || wiz.country === 'ru');
    body = [h('div', { class: 'ob-kicker' }, icon('routing', 16), 'Шаг 4 из 5'), h('h2', { class: 'ob-h' }, 'Что пускать через VPN?'),
      h('div', { class: 'ob-sub' }, 'Готовые наборы сайтов и программ. Потом их можно поменять: Маршрутизация → «Наборы».'),
      h('div', { class: 'ob-sets' }, list.map(([id], i) => {
        const [name, hint] = WIZ_LABELS[id] ?? [id, ''];
        const on = wiz.sets.has(id);
        return h('button', { class: 'ob-set' + (on ? ' on' : ''), style: `--i:${i}`, onclick: () => { on ? wiz.sets.delete(id) : wiz.sets.add(id); draw(); } },
          setIcon({ id, name }), h('div', { class: 'grow' }, h('div', { class: 'title' }, name), h('div', { class: 'sub' }, hint)),
          h('span', { class: 'ob-tick' }, on && icon('check', 14)));
      })),
      nav(() => obGo(5))];
  } else if (wiz.step === 5) {
    const box = h('textarea', { rows: 4, placeholder: 'Ссылка подписки (https://…), ключ vless://, hysteria2://, ss://, vpn://… или конфиг WireGuard / AmneziaWG' });
    body = [h('div', { class: 'ob-kicker' }, icon('servers', 16), 'Шаг 5 из 5'), h('h2', { class: 'ob-h' }, 'Добавьте подписку или ключ'),
      h('div', { class: 'ob-sub' }, 'Вставьте то, что дал ваш VPN-провайдер. Можно пропустить и добавить позже кнопкой «Вставить» на главной.'),
      h('div', { class: 'ob-paste' }, box, h('button', { class: 'btn', onclick: safe(async () => { box.value = await clipText(); box.focus(); }) }, icon('clip', 16), ' Вставить из буфера')),
      h('div', { class: 'ob-nav' }, h('button', { class: 'btn ghost', onclick: () => obGo(4) }, icon('chevron', 16), ' Назад'),
        h('div', { class: 'flex' }, h('button', { class: 'btn', onclick: finish }, 'Пропустить'),
          h('button', { class: 'btn primary big ob-next', onclick: safe(async (e) => { const el = e.currentTarget; if (box.value.trim()) await addFromText(box.value); await finish({ currentTarget: el }); }) }, 'Готово', icon('rocket', 18))))];
  } else {
    body = [obLogo(), h('h2', { class: 'ob-h' }, 'Всё настроено'),
      h('div', { class: 'ob-sub' }, 'Показать, где что находится? Подсвечу главные кнопки прямо в программе и коротко объясню каждую.'),
      h('div', { class: 'ob-end' },
        h('button', { class: 'ob-pick main', onclick: () => leave(true) }, icon('play', 26), h('div', { class: 'title' }, 'Показать за минуту'), h('div', { class: 'sub' }, 'Кнопка VPN, серверы, программы, сайты и Zapret. Закрыть можно на любом шаге')),
        h('button', { class: 'ob-pick', onclick: () => leave(false) }, icon('arrow', 26), h('div', { class: 'title' }, 'Разберусь сам'), h('div', { class: 'sub' }, 'Обучение останется внизу меню слева, вернуться можно в любой день'))),
      h('div', { class: 'ob-hints' }, h('div', { class: 'card' }, Row('Подсказки в разделах', 'Каждый раздел один раз коротко расскажет о себе', Switch(wiz.tips !== false, (v) => { wiz.tips = v; }))))];
  }
  const dots = h('div', { class: 'ob-dots' }, OB_STEPS.map((name, i) => h('button', { class: 'ob-dot' + (i === wiz.step ? ' on' : i < wiz.step ? ' done' : ''), title: name, onclick: () => i < wiz.step && obGo(i) }, h('i'))));
  return [h('div', { class: 'ob' }, dots, h('div', { class: 'ob-stage s' + wiz.step + (wiz.dir < 0 ? ' back' : ''), key: wiz.step }, body))];
}

/* ================= «Что нового» после обновления ================= */
const WHATS_NEW = {
  id: '2.1.0',
  title: 'UniConnect 2.1',
  items: [
    ['palette', 'Оформление под себя', 'Готовые образы, живой фон, значки, эффекты и свои иконки. Меню у часов и кнопки окна — в цветах темы.'],
    ['help', 'Обучение и подсказки', 'Показ главных кнопок за минуту, уроки по темам и ответы на частые вопросы. Кнопка внизу меню слева.'],
    ['shield', 'Правки без обрыва VPN', 'Zapret, приложения и маршруты меняются на ходу: VPN при этом продолжает работать, и настоящий IP не показывается.'],
    ['routing', 'Наборы полнее', 'В наборы сервисов добавлены сотни доменов, адреса и программы. Google, Microsoft, Apple и страны работают сразу, без скачивания списков.'],
    ['globe', 'Голос ChatGPT в браузере', 'Голосовой режим идёт тем же путём, что и сам ChatGPT. Список его адресов программа обновляет сама.'],
    ['lock', 'Защита от утечек', 'Выбранные программы, сервисы и сайты не выйдут в интернет мимо VPN. Настройки → Соединение.'],
    ['bolt', 'Zapret берёт и программу', 'Выбранный сервис обходится целиком: сайт, адреса серверов и сама программа со всеми процессами.'],
    ['send', 'Telegram без прокси', 'Включите в Zapret сервис Telegram и просто откройте программу. Прокси в самом Telegram не нужен: UniConnect ведёт его через WebSocket.'],
    ['servers', 'Выбор сервера не теряется', 'Сервер пропал из подписки — маршрут временно идёт через общий VPN, а ваш выбор вернётся вместе с сервером.'],
    ['sliders', 'Простой режим', 'В меню простого режима появилась «Маршрутизация».'],
  ],
};
function showWhatsNew(force = false) {
  if (document.querySelector('.sheet-wrap')) return;
  if (!force && (S.settings.seenNew === WHATS_NEW.id || !S.settings.onboarded)) return;
  const close = () => {
    wrap.classList.add('out');
    setTimeout(() => wrap.remove(), 380);
    if (S.settings.seenNew !== WHATS_NEW.id) { S.settings.seenNew = WHATS_NEW.id; patchSettings({ seenNew: WHATS_NEW.id }); }
  };
  const wrap = h('div', { class: 'sheet-wrap', onclick: (e) => { if (e.target === wrap) close(); } },
    h('div', { class: 'sheet' },
      h('div', { class: 'sheet-glow' }),
      h('div', { class: 'sheet-head' }, h('span', { class: 'sheet-badge' }, icon('sparkles', 26)),
        h('div', {}, h('div', { class: 'label', style: 'margin:0 0 4px' }, `Обновление · v${S.version ?? ''}`), h('h1', { style: 'margin:0' }, WHATS_NEW.title))),
      h('div', { class: 'sheet-list' }, WHATS_NEW.items.map(([ico, title, text], i) => h('div', { class: 'sheet-item', style: `--i:${i}` },
        h('span', { class: 'sec-ico' }, icon(ico, 20)), h('div', {}, h('div', { class: 'title' }, title), h('div', { class: 'sub' }, text))))),
      h('div', { class: 'flex sheet-foot' },
        h('button', { class: 'btn', onclick: () => { close(); go('set-look'); } }, icon('palette', 16), ' Настроить вид'),
        h('button', { class: 'btn', onclick: () => { close(); go('learn'); } }, icon('help', 16), ' Обучение'),
        h('div', { class: 'grow' }),
        h('button', { class: 'btn primary big', onclick: (e) => { const r = e.currentTarget.getBoundingClientRect(); connectFx(r.left + r.width / 2, r.top, 'confetti'); close(); } }, 'Отлично', icon('arrow', 18)))));
  document.body.append(wrap);
  const onKey = (e) => { if (e.key === 'Escape') { close(); removeEventListener('keydown', onKey); } };
  addEventListener('keydown', onKey);
}

/* ================= быстрый поиск: Ctrl+K ================= */
const PAL = { open: false, q: '', sel: 0, items: [] };
function palCommands() {
  const s = S.settings, st = S.status.state;
  const nav = [['home', 'shield', 'Главная'], ['panel', 'chart', 'Панель: трафик и соединения'], ['servers', 'servers', 'Серверы'], ['apps', 'apps', 'Приложения'], ['zapret', 'bolt', 'Zapret'],
    ['routing', 'routing', 'Маршрутизация'], ['bridges', 'bridge', 'Мосты и WARP'], ['logs', 'logs', 'Логи'], ['settings', 'gear', 'Настройки'], ['set-look', 'palette', 'Оформление'], ['set-conn', 'wifi', 'Соединение']]
    .filter(([id]) => id !== 'zapret' || !S.platform || S.platform === 'win32')
    .map(([id, ico, name], i) => ({ g: 'Разделы', ico, title: name, hint: i < 9 ? `Ctrl ${i + 1}` : '', run: () => go(id) }));
  const acts = [
    { g: 'Действия', ico: 'power', title: st === 'on' ? 'Отключить VPN' : 'Подключить VPN', kw: 'включить выключить toggle', run: () => call('toggle') },
    { g: 'Действия', ico: 'gauge', title: 'Проверить соединение', run: checkNow },
    { g: 'Действия', ico: 'wand', title: 'Авто-выбор сервера', kw: 'лучший быстрый', run: autoNow },
    { g: 'Действия', ico: 'refresh', title: 'Проверить все серверы', kw: 'пинг', run: () => runPing('all') },
    { g: 'Действия', ico: 'info', title: 'Диагностика', run: () => { go('home'); runDiag(); } },
    { g: 'Действия', ico: 'clip', title: 'Вставить серверы из буфера', kw: 'подписка ключ добавить', run: pasteAdd },
    { g: 'Действия', ico: 'globe', title: 'Открыть веб-панель', kw: 'браузер', run: () => openWebPanel() },
    { g: 'Действия', ico: 'sparkles', title: 'Что нового', kw: 'обновление', run: () => showWhatsNew(true) },
    { g: 'Действия', ico: 'help', title: 'Обучение', kw: 'помощь справка вопросы как пользоваться', run: () => go('learn') },
  ];
  const lessons = [['quick', LESSONS.quick], ...lessonsNow()].map(([id, x]) => ({ g: 'Уроки', ico: x.ico, title: x.title, kw: `как урок обучение ${x.kw ?? ''}`, hint: x.sub, run: () => learnStart(id) }));
  const tog = (title, on, run, ico = 'sliders') => ({ g: 'Переключатели', ico, title: `${title}: ${on ? 'выключить' : 'включить'}`, run });
  const toggles = [tog('TUN', s.tun, () => patchSettings({ tun: !s.tun })), tog('Системный прокси', s.systemProxy, () => patchSettings({ systemProxy: !s.systemProxy })),
    tog('LAN', s.lan, () => patchSettings({ lan: !s.lan })), tog('Zapret', !!S.zapret?.enabled, toggleZapretHome, 'bolt'),
    { g: 'Переключатели', ico: 'routing', title: s.mode === 'global' ? 'Режим: по правилам' : 'Режим: всё через VPN (глобально)', run: () => patchSettings({ mode: s.mode === 'global' ? 'rules' : 'global' }) }];
  const servers = S.servers.slice(0, 200).map((x) => ({ g: 'Серверы', ico: 'servers', title: plainName(x.name), hint: x.id === S.selectedServerId ? 'выбран' : String(x.protocol ?? '').toUpperCase(),
    run: async () => { await call('selectServer', x.id); if (S.status.state !== 'on') await call('connect'); } }));
  const t = s.theme;
  const looks = Object.entries(STYLES).map(([id, st2]) => ({ g: 'Образы', ico: 'layers', title: `Образ: ${st2.name}`, hint: st2.desc, run: () => { Object.assign(t, styleValues(id)); applyTheme(t); patchSettings({ theme: { ...t } }); draw(); } }));
  const bgs = BG_ANIMS.map(([v, l]) => ({ g: 'Живой фон', ico: 'sparkles', title: `Фон: ${l}`, run: () => { t.bgAnim = v; applyTheme(t); patchSettings({ theme: { ...t } }); } }));
  const levels = ANIM_LEVELS.map(([v, l]) => ({ g: 'Анимации', ico: 'wand', title: `Анимации: ${l}`, run: () => { t.anim = v; t.motion = v !== 'off'; applyTheme(t); patchSettings({ theme: { ...t } }); } }));
  const themes = Object.entries(PRESETS).map(([id, p]) => ({ g: 'Темы', ico: 'palette', title: `Тема: ${p.name}`, run: () => { t.preset = id; t.accent = null; applyTheme(t); patchSettings({ theme: { ...t } }); } }));
  return [...nav, ...acts, ...lessons, ...toggles, ...servers, ...looks, ...bgs, ...levels, ...themes];
}
const norm = (x) => String(x ?? '').toLowerCase().replace(/ё/g, 'е');
function palFilter() {
  const q = norm(PAL.q).trim();
  const all = palCommands();
  if (!q) return all.filter((c) => ['Разделы', 'Действия'].includes(c.g));
  const words = q.split(/\s+/);
  return all.map((c) => {
    const hay = norm(`${c.title} ${c.g} ${c.kw ?? ''} ${c.hint ?? ''}`);
    if (!words.every((w) => hay.includes(w))) return null;
    const ti = norm(c.title);
    return { c, score: ti.startsWith(q) ? 0 : ti.split(/[\s:]+/).some((w) => w.startsWith(words[0])) ? 1 : 2 };
  }).filter(Boolean).sort((a, b) => a.score - b.score).map((x) => x.c).slice(0, 60);
}
function palRun(c) {
  palClose();
  if (c) Promise.resolve().then(() => c.run()).catch((e) => toast(e.message, true));
}
function palClose() {
  const w = document.querySelector('.pal-wrap');
  PAL.open = false;
  if (w) { w.classList.add('out'); setTimeout(() => w.remove(), 260); }
}
function palDraw() {
  const list = document.querySelector('.pal-list');
  if (!list) return;
  PAL.items = palFilter();
  PAL.sel = Math.min(PAL.sel, Math.max(0, PAL.items.length - 1));
  let g = '';
  const kids = [];
  PAL.items.forEach((c, i) => {
    if (c.g !== g) { g = c.g; kids.push(h('div', { class: 'pal-group' }, g)); }
    kids.push(h('button', { class: 'pal-item' + (i === PAL.sel ? ' on' : ''), 'data-i': i, onmousemove: () => { if (PAL.sel !== i) { PAL.sel = i; palMark(); } }, onclick: () => palRun(c) },
      h('span', { class: 'pal-ico' }, icon(c.ico, 18)), h('span', { class: 'grow ellipsis' }, c.title), c.hint && h('span', { class: 'pal-hint' }, c.hint)));
  });
  if (!PAL.items.length) kids.push(h('div', { class: 'pal-empty' }, icon('search', 28), h('div', {}, 'Ничего не нашлось')));
  list.replaceChildren(...kids);
}
function palMark() {
  for (const el of document.querySelectorAll('.pal-item')) el.classList.toggle('on', Number(el.dataset.i) === PAL.sel);
  document.querySelector('.pal-item.on')?.scrollIntoView({ block: 'nearest' });
}
function palOpen() {
  if (!S || PAL.open || page === 'welcome') return;
  PAL.open = true; PAL.q = ''; PAL.sel = 0;
  const inp = h('input', { type: 'text', class: 'pal-input', placeholder: 'Раздел, сервер, действие или образ…', oninput: (e) => { PAL.q = e.target.value; PAL.sel = 0; palDraw(); } });
  inp.addEventListener('keydown', (e) => {
    if (e.key === 'ArrowDown') { e.preventDefault(); PAL.sel = Math.min(PAL.items.length - 1, PAL.sel + 1); palMark(); }
    else if (e.key === 'ArrowUp') { e.preventDefault(); PAL.sel = Math.max(0, PAL.sel - 1); palMark(); }
    else if (e.key === 'Enter') { e.preventDefault(); palRun(PAL.items[PAL.sel]); }
    else if (e.key === 'Escape') { e.preventDefault(); palClose(); }
  });
  const wrap = h('div', { class: 'pal-wrap', onclick: (e) => { if (e.target === wrap) palClose(); } },
    h('div', { class: 'pal' }, h('div', { class: 'pal-top' }, icon('search', 20), inp, h('span', { class: 'kbd' }, 'Esc')), h('div', { class: 'pal-list' }),
      h('div', { class: 'pal-foot' }, h('span', { class: 'kbd' }, '↑'), h('span', { class: 'kbd' }, '↓'), ' выбрать', h('span', { class: 'kbd' }, 'Enter'), ' выполнить', h('div', { class: 'grow' }), h('span', { class: 'kbd' }, 'Ctrl K'), ' в любом месте')));
  document.body.append(wrap);
  palDraw();
  inp.focus();
}
addEventListener('keydown', (e) => {
  if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && (e.key === 'k' || e.key === 'K' || e.code === 'KeyK')) { e.preventDefault(); PAL.open ? palClose() : palOpen(); return; }
  if ((e.ctrlKey || e.metaKey) && /^Digit[1-9]$/.test(e.code) && S && page !== 'welcome') {
    const ids = ['home', 'panel', 'servers', 'apps', 'zapret', 'routing', 'bridges', 'logs', 'settings'].filter((id) => id !== 'zapret' || !S.platform || S.platform === 'win32');
    const id = ids[Number(e.code.slice(5)) - 1];
    if (id) { e.preventDefault(); go(id); }
  }
});
