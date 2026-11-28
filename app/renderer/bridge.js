'use strict';
// Мост между интерфейсом и сервером (заменяет preload из Electron): window.api.call / window.api.onEvent
(() => {
  const token = document.querySelector('meta[name="token"]')?.content ?? '';
  const listeners = new Set();
  let lost = false;

  const connect = () => {
    const es = new EventSource('/events?t=' + encodeURIComponent(token));
    es.onmessage = (m) => {
      let msg; try { msg = JSON.parse(m.data); } catch { return; }
      for (const cb of listeners) cb(msg.name, msg.payload);
    };
    // при обрыве EventSource переподключается сам, а сервер при подключении снова шлёт состояние
    es.onerror = () => { if (!lost) { lost = true; setTimeout(() => { if (lost) for (const cb of listeners) cb('offline'); }, 4000); } };
    es.onopen = () => { if (lost) { lost = false; for (const cb of listeners) cb('online'); } };
  };
  connect();

  const copy = async (text) => {
    try { await navigator.clipboard.writeText(String(text)); }
    catch {
      const ta = document.createElement('textarea');
      ta.value = String(text); document.body.append(ta); ta.select();
      document.execCommand('copy'); ta.remove();
    }
    return { ok: true };
  };

  window.api = {
    call: async (method, ...args) => {
      if (method === 'copy') return copy(args[0]);
      try {
        const r = await fetch('/api', {
          method: 'POST',
          headers: { 'content-type': 'application/json', 'x-token': token },
          body: JSON.stringify({ method, args }),
        });
        return await r.json();
      } catch (e) {
        return { error: 'Нет связи с приложением: ' + e.message };
      }
    },
    onEvent: (cb) => { listeners.add(cb); return () => listeners.delete(cb); },
  };
})();
