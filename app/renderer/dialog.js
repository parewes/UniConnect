'use strict';
/* Свои окна подтверждения вместо системных confirm(): по центру, в стиле программы, Enter — да, Esc — нет. */
function ask(text, opts = {}) {
  return new Promise((resolve) => {
    const [title, ...rest] = String(text).split('\n');
    const danger = opts.danger ?? /удалить|сбросить|очистить|заменить|закрыть все/i.test(title);
    const wrap = document.createElement('div');
    wrap.className = 'dlg-wrap';
    const box = document.createElement('div');
    box.className = 'dlg' + (danger ? ' danger' : '');
    box.setAttribute('role', 'dialog');
    box.setAttribute('aria-modal', 'true');
    const badge = document.createElement('span');
    badge.className = 'dlg-ico';
    badge.innerHTML = iconSvg(opts.icon ?? (danger ? 'trash' : 'info'), 26);
    const t = document.createElement('div');
    t.className = 'dlg-title'; t.textContent = title;
    const body = document.createElement('div');
    body.className = 'dlg-text'; body.textContent = rest.join('\n').trim();
    const row = document.createElement('div');
    row.className = 'dlg-btns';
    const no = document.createElement('button');
    no.className = 'btn'; no.textContent = opts.cancel ?? 'Отмена';
    const yes = document.createElement('button');
    yes.className = 'btn primary' + (danger ? ' dlg-danger' : ''); yes.textContent = opts.ok ?? (danger ? (title.match(/^(Удалить|Сбросить|Очистить|Заменить|Закрыть)/i)?.[1] ?? 'Да') : 'Да');
    row.append(no, yes);
    box.append(badge, t, ...(body.textContent ? [body] : []), row);
    wrap.append(box);
    let done = false;
    const close = (v) => {
      if (done) return;
      done = true;
      removeEventListener('keydown', onKey, true);
      wrap.classList.add('out');
      setTimeout(() => wrap.remove(), 260);
      resolve(v);
    };
    const onKey = (e) => {
      if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); close(false); }
      else if (e.key === 'Enter') { e.preventDefault(); e.stopPropagation(); close(true); }
    };
    no.onclick = () => close(false);
    yes.onclick = () => close(true);
    wrap.onclick = (e) => { if (e.target === wrap) close(false); };
    addEventListener('keydown', onKey, true);
    document.body.append(wrap);
    yes.focus();
  });
}
