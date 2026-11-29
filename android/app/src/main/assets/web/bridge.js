// Мост к Kotlin (window.UCAndroid). Долгие операции (сеть, пинг, VPN) отвечают через window.__uc.cb(id, result).
const pending = new Map();
let seq = 0;
window.__uc = {
  cb(id, result) {
    const p = pending.get(id);
    if (!p) return;
    pending.delete(id);
    let r = result;
    if (typeof r === 'string') { try { r = JSON.parse(r); } catch { /* текст */ } }
    if (r && r.error) p.reject(new Error(r.error)); else p.resolve(r);
  },
};

export const native = () => window.UCAndroid;

function call(method, ...args) {
  const b = native();
  if (!b || typeof b[method] !== 'function') return Promise.reject(new Error(`Нет функции ${method}`));
  const id = `c${++seq}`;
  return new Promise((resolve, reject) => {
    pending.set(id, { resolve, reject });
    try { b[method](id, ...args); } catch (e) { pending.delete(id); reject(e); }
  });
}
const sync = (method, ...args) => {
  const b = native();
  return b && typeof b[method] === 'function' ? b[method](...args) : null;
};
const json = (s, def) => { try { return s ? JSON.parse(s) : def; } catch { return def; } };

export const UC = {
  load: () => json(sync('load'), null),
  save: (state) => sync('save', JSON.stringify(state)),
  http: (url, headers = {}) => call('http', url, JSON.stringify(headers)), // → { status, text, headers }
  ping: (host, port, timeoutMs = 3000) => call('ping', host, Number(port) || 443, timeoutMs), // → { ms }
  ensureRuleSets: (list) => call('ensureRuleSets', JSON.stringify(list)), // → { tags: [] }
  start: (config, opts) => call('start', JSON.stringify(config), JSON.stringify(opts)), // → { ok }
  stop: () => sync('stop'),
  status: () => json(sync('status'), { running: false }),
  log: () => sync('log') ?? '',
  apps: () => call('apps'), // → [{ pkg, label }]
  clipboard: () => sync('clipboard') ?? '',
  copy: (text) => sync('copy', String(text)),
  qrFromImage: () => call('qrFromImage'), // → { text }
  systemDns: () => json(sync('systemDns'), []),
  version: () => json(sync('version'), {}),
  toast: (text) => sync('toast', String(text)),
};
