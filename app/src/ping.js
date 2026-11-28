// Проверка серверов. Способы: UniConnect Ping, TCP, ICMP, HTTP GET, HTTP HEAD (как в настройках пинга INCY).
import net from 'node:net';
import { execFile } from 'node:child_process';
import { parsePingOutput } from './netutil.js';

export const PING_METHODS = ['uni', 'tcp', 'icmp', 'get', 'head'];
export const PING_DISPLAY = ['numbers', 'bars', 'both', 'dots'];
export const PING_PRESETS = [
  { id: 'google', label: 'Google 204', url: 'http://www.gstatic.com/generate_204' },
  { id: 'cloudflare', label: 'Cloudflare', url: 'http://cp.cloudflare.com/generate_204' },
  { id: 'apple', label: 'Apple', url: 'http://captive.apple.com/hotspot-detect.html' },
];
export const DEFAULT_PING = { method: 'uni', display: 'both', url: 'http://cp.cloudflare.com/generate_204', timeout: 3000, attempts: 1 };

export function normalizePing(p = {}) {
  const m = { ...DEFAULT_PING, ...p };
  if (m.method === 'http') m.method = 'head'; // старое название
  if (!PING_METHODS.includes(m.method)) m.method = 'uni';
  if (!PING_DISPLAY.includes(m.display)) m.display = 'both';
  m.timeout = Math.min(15000, Math.max(1000, Number(m.timeout) || 3000));
  m.attempts = Math.min(5, Math.max(1, Math.round(Number(m.attempts) || 1)));
  const legacy = PING_PRESETS.find((t) => t.id === p.target)?.url;
  m.url = String(p.url ?? legacy ?? p.customUrl ?? DEFAULT_PING.url).trim() || DEFAULT_PING.url;
  delete m.target; delete m.customUrl;
  return m;
}

export function targetUrl(p) {
  if (!/^https?:\/\/\S+$/i.test(p.url)) throw new Error('Тестовый URL должен начинаться с http:// или https://');
  return p.url;
}

// TCP-пинг до сервера. localAddress привязывает сокет к физическому адаптеру: так ответ даёт настоящий сервер, а не локальный TUN.
export function tcpPing(host, port, timeout = 3000, localAddress = null) {
  return new Promise((resolve) => {
    const t0 = Date.now();
    const s = net.connect({ host, port, ...(localAddress ? { localAddress } : {}) });
    const done = (v) => { s.destroy(); resolve(v); };
    s.setTimeout(timeout, () => done(null));
    s.once('connect', () => done(Math.max(1, Date.now() - t0)));
    s.once('error', () => done(null));
  });
}

export function icmpPing(host, timeout = 3000, localAddress = null) {
  const win = process.platform === 'win32';
  const args = win ? ['-n', '1', '-w', String(timeout), ...(localAddress ? ['-S', localAddress] : []), host]
    : ['-c', '1', '-W', String(Math.ceil(timeout / 1000)), ...(localAddress ? ['-I', localAddress] : []), host];
  return new Promise((resolve) => {
    execFile('ping', args, { encoding: 'latin1', timeout: timeout + 2000, windowsHide: true }, (err, stdout) => resolve(parsePingOutput(stdout)));
  });
}

// лучший (минимальный) из нескольких замеров
export async function best(fn, attempts) {
  let min = null;
  for (let i = 0; i < attempts; i++) {
    const v = await fn();
    if (v != null && (min == null || v < min)) min = v;
  }
  return min;
}
