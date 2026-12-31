'use strict';
/* Заголовок окна — часть страницы: кнопки «Свернуть», «Развернуть» и «Закрыть» справа вверху, а тащить окно можно за любое пустое место у
   верхнего края. Работает только в окне UniConnect: программа даёт странице ucWindow (desktop/cmd/uniconnect/frame_windows.go).
   В браузере и при обычном заголовке Windows здесь ничего не происходит. Вид кнопок — в looks.css. */
(() => {
  const send = window.ucWindow;
  if (typeof send !== 'function') return;
  const root = document.documentElement, ZONE = 46;
  const go = (what) => Promise.resolve(send(what)).catch(() => {});
  root.dataset.titlebar = 'own';

  const bar = document.createElement('div'); bar.id = 'winbar';
  for (const [what, title, path] of [['min', 'Свернуть', '<path d="M3 8h10"/>'], ['max', 'Развернуть', '<rect class="w-one" x="3.5" y="3.5" width="9" height="9" rx="1.6"/><path class="w-two" d="M6 5.5V4.6C6 3.7 6.7 3 7.6 3h3.8C12.3 3 13 3.7 13 4.6v3.8c0 .9-.7 1.6-1.6 1.6h-.9M4.6 6h3.8C9.3 6 10 6.7 10 7.6v3.8c0 .9-.7 1.6-1.6 1.6H4.6C3.7 13 3 12.3 3 11.4V7.6C3 6.7 3.7 6 4.6 6z"/>'], ['close', 'Закрыть', '<path d="M4 4l8 8M12 4l-8 8"/>']]) {
    const b = document.createElement('button');
    b.className = 'winbtn w-' + what; b.type = 'button'; b.tabIndex = -1; b.title = title; b.setAttribute('aria-label', title);
    b.innerHTML = `<svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.35" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${path}</svg>`;
    b.addEventListener('click', () => go(what));
    bar.append(b);
  }
  // верх окна теперь наш, поэтому и тянуть за него размер — наша забота; за бока и низ тянет сама Windows
  const edges = ['topleft', 'top', 'topright'].map((where) => { const e = document.createElement('i'); e.className = 'winedge e-' + where; e.addEventListener('mousedown', (ev) => { if (ev.button === 0) { ev.preventDefault(); go(where); } }); return e; });
  const put = () => { document.body.append(bar, ...edges); go('ready').then((v) => { if (v === 'max') root.dataset.max = 'on'; }); }; // дальше о разворачивании сообщает программа
  if (document.body) put(); else document.addEventListener('DOMContentLoaded', put);

  // пустое место: не кнопка, не поле и не то, что само просит щелчка или выделения
  const empty = (e) => e.clientY < ZONE && !e.target.closest?.('button, a, input, select, textarea, label, option, .winedge, [contenteditable]') && !['pointer', 'text', 'grab', 'help'].includes(getComputedStyle(e.target).cursor);
  let from = null;
  addEventListener('mousedown', (e) => { from = null; if (e.button === 0 && empty(e)) { from = { x: e.clientX, y: e.clientY }; e.preventDefault(); document.activeElement?.blur?.(); } });
  addEventListener('mousemove', (e) => { if (!from) return; if (!(e.buttons & 1)) { from = null; return; } if (Math.hypot(e.clientX - from.x, e.clientY - from.y) > 3) { from = null; go('drag'); } });
  addEventListener('mouseup', () => { from = null; });
  addEventListener('dblclick', (e) => { if (e.button === 0 && empty(e)) go('max'); });
  addEventListener('contextmenu', (e) => { if (empty(e)) { e.preventDefault(); go('menu'); } });
})();
