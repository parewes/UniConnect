'use strict';
/* Экономия ресурсов: ноутбук на батарее, окно без фокуса, слабая видеокарта.
   Ничего не меняет в сохранённых настройках оформления: только ставит признаки на <html>, а перф-стили
   (perf.css) делают остальное. Профиль «Слабый / Средний / Мощный» выбирает пользователь, а эти признаки
   включаются сами и выключаются сами, когда причина пропала. */
(() => {
  const root = document.documentElement;
  const set = (k, v) => { if (root.dataset[k] !== v) root.dataset[k] = v; };

  // 1. окно не в фокусе или свёрнуто — анимации стоят, фон не рисуется
  const idle = () => { set('idle', document.hidden || !document.hasFocus() ? 'on' : 'off'); if (typeof bgWake === 'function') bgWake(); if (typeof applyAppIcon === 'function' && S?.settings) applyAppIcon(); }; // фон сам засыпает, будить его надо
  document.addEventListener('visibilitychange', idle);
  addEventListener('blur', idle);
  addEventListener('focus', idle);
  idle();

  // 2. ноутбук на батарее (меньше 50 % и не заряжается) — экономия, как только поставят на зарядку — всё возвращается
  let onBattery = false, slow = false;
  const saver = () => set('saver', onBattery || slow ? 'on' : 'off');
  try {
    navigator.getBattery?.().then((b) => {
      const upd = () => { onBattery = !b.charging && b.level < 0.5 && b.dischargingTime !== Infinity; saver(); };
      b.addEventListener('chargingchange', upd);
      b.addEventListener('levelchange', upd);
      upd();
    }).catch(() => {});
  } catch { /* Battery API нет — не страшно */ }

  // 3. слабая видеокарта: если окно в фокусе рисует меньше ~30 кадров в секунду, включаем экономию само.
  // Меряем дважды через несколько секунд после запуска; в профиле «Слабый» экономия уже включена и так.
  let tries = 0;
  const measure = () => {
    if (root.dataset.perf === 'low' || root.dataset.saver === 'on' || root.dataset.idle === 'on' || tries >= 2) return;
    tries++;
    let n = 0, t0 = 0, raf = 0;
    const tick = (t) => {
      if (!t0) t0 = t;
      n++;
      if (t - t0 < 2500 && !document.hidden) { raf = requestAnimationFrame(tick); return; }
      const fps = (n * 1000) / (t - t0);
      if (!document.hidden && document.hasFocus() && fps < 28) { slow = true; saver(); }
      else setTimeout(measure, 20000);
    };
    raf = requestAnimationFrame(tick);
    setTimeout(() => { if (!t0) cancelAnimationFrame(raf); }, 4000);
  };
  setTimeout(measure, 8000);
})();
