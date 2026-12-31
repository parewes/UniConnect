'use strict';
/* «Что нового» после обновления: главное карточками, остальное по вкладкам — что добавилось, что стало лучше, что исправлено и чего пока нет. */

const WHATS_NEW = {
  id: '2.1.0',
  title: 'UniConnect 2.1',
  sub: 'Своё ядро, новое оформление и обучение',
  main: [
    ['palette', 'Оформление под себя', '25 образов, 20 живых фонов, значки и эффекты', 'Настроить вид', () => go('set-look')],
    ['help', 'Обучение за минуту', 'Программа подсветит главные кнопки и объяснит каждую', 'Показать', () => { learnSave({ tips: true }); learnStart('quick'); }],
    ['chip', 'Собственное ядро', 'Три варианта вместо sing-box, Xray и mihomo', 'Выбрать ядро', () => { goTo = 'core'; go('set-conn'); }],
  ],
  tabs: [
    ['Новое', [
      ['bolt', 'Новый Zapret', 'Свой модуль вместо winws и файлов BAT: сам подбирает способ для каждого сервиса и запоминает его для каждой сети.', 'win'],
      ['routing', 'Свои наборы', 'Программы, сайты и адреса с одной целью. «Куда пойдёт сайт» покажет маршрут и правило, которое его выбрало.'],
      ['apps', 'Программы собираются сами', 'Группы по издателю и папке установки, античит стоит вместе со своей игрой. У каждой строки видно, что внутри.', 'win'],
      ['wand', 'Умное переключение', 'Программа помнит, как работали серверы, и уходит с плохого, не трогая открытые соединения.'],
      ['shield', 'Рабочие VPN', 'OpenVPN, OpenConnect (Cisco AnyConnect), IKEv2 и L2TP — в ядре Core Full, без чужих программ.'],
      ['send', 'Telegram без прокси', 'Включите сервис Telegram в Zapret и просто откройте программу: UniConnect ведёт его через WebSocket.', 'win'],
      ['frame', 'Окно без полосы Windows', 'Кнопки окна стали частью программы, а меню у часов — в цветах вашей темы.', 'win'],
    ]],
    ['Лучше', [
      ['shield', 'Правки без обрыва VPN', 'Zapret, приложения и маршруты меняются на ходу, настоящий IP при этом не показывается.'],
      ['lock', 'Защита при сбое ядра', 'Пока VPN включён, мимо него выйти некуда: внезапное падение ядра не выдаст настоящий адрес.', 'win'],
      ['chip', 'Меньше весит', 'Файл ядра — 19–25 МБ вместо 109.'],
      ['gauge', 'Легче для компьютера', 'Окно тратит в 2–6 раз меньше процессора, без фокуса фон не рисуется совсем.'],
      ['globe', 'Наборы полнее', 'Добавлены сотни доменов и адресов, голос ChatGPT в браузере идёт тем же путём, что и сам ChatGPT.'],
      ['servers', 'Честная задержка', 'Отдельно до сервера, до сайта через него и рукопожатие, с разбросом между попытками.'],
    ]],
    ['Исправлено', [
      ['wifi', 'Прокси Windows не остаётся включённым', 'После сбоя или выключения компьютера настройки возвращаются сами.', 'win'],
      ['refresh', 'Подписки', 'Оборванный ответ не стирает серверы, а если сайт подписки закрыт, она скачивается через VPN.'],
      ['download', 'Резервная копия', 'Файл настроек снова загружается обратно, в том числе сохранённый прошлыми версиями.'],
      ['lock', 'Аварийное отключение', 'Больше не подвешивает программу при сбое ядра.', 'win'],
      ['servers', 'Выбор сервера', 'Сервер пропал из подписки — ваш выбор сохранится и вернётся вместе с ним.'],
    ]],
    ['Пока нет', [
      ['wifi', 'Телефоны', 'Для Android пока версия 1.0, для iPhone версии нет.'],
      ['bolt', 'Zapret вне Windows x64', 'Драйвер, который меняет пакеты, есть только для Windows на обычных процессорах.'],
      ['chain', 'Редкие протоколы', 'MASQUE, ShadowQUIC и kcptun в новое ядро не перенесены: такой сервер покажет причину.'],
      ['globe', 'Обучение на других языках', 'Уроки и мастер первого запуска пока только на русском.'],
    ]],
  ],
};
let newsTab = 0;
const newsItems = (list) => list.filter(([, , , only]) => only !== 'win' || !S.platform || S.platform === 'win32');

function showWhatsNew(force = false) {
  if (document.querySelector('.sheet-wrap')) return;
  if (!force && (S.settings.seenNew === WHATS_NEW.id || !S.settings.onboarded)) return;
  newsTab = 0;
  const close = () => {
    removeEventListener('keydown', onKey); wrap.classList.add('out');
    setTimeout(() => wrap.remove(), 380);
    if (S.settings.seenNew !== WHATS_NEW.id) { S.settings.seenNew = WHATS_NEW.id; patchSettings({ seenNew: WHATS_NEW.id }); }
  };
  const list = h('div', { class: 'news-list' }), tabs = h('div', { class: 'news-tabs', role: 'tablist' });
  const paint = () => {
    tabs.replaceChildren(...WHATS_NEW.tabs.map(([name, items], i) => h('button', { class: 'look-tab' + (i === newsTab ? ' on' : ''), role: 'tab', 'aria-selected': String(i === newsTab), onclick: () => { newsTab = i; paint(); } }, name, h('span', { class: 'news-n' }, newsItems(items).length))));
    list.className = 'news-list t' + newsTab;
    list.replaceChildren(...newsItems(WHATS_NEW.tabs[newsTab][1]).map(([ico, title, text], i) => h('div', { class: 'sheet-item', style: `--i:${i}` }, h('span', { class: 'sec-ico' }, icon(ico, 19)), h('div', {}, h('div', { class: 'title' }, title), h('div', { class: 'sub' }, text)))));
  };
  paint();
  const wrap = h('div', { class: 'sheet-wrap', onclick: (e) => { if (e.target === wrap) close(); } },
    h('div', { class: 'sheet news', role: 'dialog', 'aria-label': 'Что нового' }, h('div', { class: 'sheet-glow' }),
      h('div', { class: 'sheet-head' }, h('span', { class: 'sheet-badge' }, icon('sparkles', 26)),
        h('div', { class: 'grow' }, h('div', { class: 'label', style: 'margin:0 0 4px' }, `Обновление · v${S.version ?? ''}`), h('h1', { style: 'margin:0' }, WHATS_NEW.title), h('div', { class: 'sub' }, WHATS_NEW.sub)),
        h('button', { class: 'ibtn', title: 'Закрыть', 'aria-label': 'Закрыть', onclick: close }, icon('x', 18))),
      h('div', { class: 'news-main' }, WHATS_NEW.main.map(([ico, title, text, label, run], i) => h('button', { class: 'news-card c' + i, style: `--i:${i}`, onclick: () => { close(); run(); } },
        h('span', { class: 'news-ico' }, icon(ico, 24)), h('div', { class: 'title' }, title), h('div', { class: 'sub' }, text), h('span', { class: 'news-go' }, label, icon('arrow', 14))))),
      tabs, list,
      h('div', { class: 'flex sheet-foot' }, h('div', { class: 'grow sub' }, 'Открыть ещё раз: Ctrl+K → «Что нового»'),
        h('button', { class: 'btn primary big', onclick: (e) => { const r = e.currentTarget.getBoundingClientRect(); connectFx(r.left + r.width / 2, r.top, 'confetti'); close(); } }, 'Отлично', icon('arrow', 18)))));
  const onKey = (e) => { if (e.key === 'Escape') close(); };
  document.body.append(wrap); addEventListener('keydown', onKey);
}
