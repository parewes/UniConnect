// Сетевые помощники: свободные порты, запрос через локальный HTTP-прокси (CONNECT), разбор вывода ping.
import net from 'node:net';
import tls from 'node:tls';
import os from 'node:os';

import dns from 'node:dns';

export async function resolveV4(host, timeout = 2500) {
  if (/^[0-9.]+$/.test(host)) return [host];
  try {
    const r = await Promise.race([dns.promises.lookup(host, { all: true, family: 4 }), new Promise((_, rej) => setTimeout(() => rej(new Error('dns timeout')), timeout))]);
    return r.map((x) => x.address);
  } catch { return []; }
}

export function isPortFree(port, host = '127.0.0.1') {
  return new Promise((resolve) => {
    const s = net.createServer();
    s.once('error', () => resolve(false));
    s.listen(port, host, () => s.close(() => resolve(true)));
  });
}

// Первый свободный порт начиная с start (если занят — берём следующий)
export async function freePort(start, taken = new Set()) {
  for (let p = start; p < start + 200; p++) {
    if (taken.has(p)) continue;
    if (await isPortFree(p)) return p;
  }
  throw new Error(`Не нашёл свободный порт рядом с ${start}`);
}

// Ждём, пока порт начнёт принимать соединения (ядро поднялось)
export async function waitPort(port, ms = 4000, host = '127.0.0.1') {
  const t0 = Date.now();
  while (Date.now() - t0 < ms) {
    const ok = await new Promise((resolve) => {
      const s = net.connect({ host, port });
      s.once('connect', () => { s.destroy(); resolve(true); });
      s.once('error', () => resolve(false));
    });
    if (ok) return true;
    await new Promise((r) => setTimeout(r, 120));
  }
  return false;
}

// Виртуальные адаптеры, которые не считаем «настоящей» сетью (наш TUN, Tailscale, Radmin, VPN, виртуалки)
const VIRTUAL = /uniconnect|tun_|xray|wintun|sing-?box|\btun\b|\btap\b|tailscale|radmin|hamachi|zerotier|wireguard|amnezia|vpn|vethernet|vmware|virtualbox|hyper-v|loopback|pseudo|bluetooth|npcap|docker|wsl/i;
export const isPrivateIp = (ip) => /^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.|127\.|169\.254\.)/.test(ip);

// Настоящие сетевые адаптеры компьютера: сначала домашняя сеть (192.168.x), потом остальные
export function physicalInterfaces() {
  const out = [];
  for (const [name, list] of Object.entries(os.networkInterfaces())) {
    if (VIRTUAL.test(name)) continue;
    for (const i of list ?? []) {
      if (i.family !== 'IPv4' || i.internal || i.address.startsWith('169.254.')) continue;
      out.push({ name, address: i.address, rank: i.address.startsWith('192.168.') ? 3 : isPrivateIp(i.address) ? 2 : 1 });
    }
  }
  return out.sort((a, b) => b.rank - a.rank);
}
export const physicalAddress = () => physicalInterfaces()[0]?.address ?? null;
export const lanAddresses = () => physicalInterfaces().map((i) => i.address);

// Минимальный HTTP(S)-запрос через локальный HTTP-прокси.
// Возвращает { status, headers, body, ms } (ms — до первого ответа, без учёта скачивания тела).
export function requestViaProxy({ proxyPort, url, method = 'GET', headers = {}, body = null, timeout = 8000 }) {
  const u = new URL(url);
  const https = u.protocol === 'https:';
  const port = Number(u.port) || (https ? 443 : 80);
  const payload = body == null ? null : Buffer.from(body);
  return new Promise((resolve, reject) => {
    const t0 = Date.now();
    let done = false;
    const sock = net.connect({ host: '127.0.0.1', port: proxyPort });
    const finish = (err, val) => { if (done) return; done = true; clearTimeout(timer); sock.destroy(); err ? reject(err) : resolve(val); };
    const timer = setTimeout(() => finish(new Error('таймаут')), timeout);
    sock.once('error', (e) => finish(e));

    const sendRequest = (stream, target) => {
      const lines = [`${method} ${target} HTTP/1.1`, `Host: ${u.host}`, 'Connection: close',
        ...(Object.keys(headers).some((k) => k.toLowerCase() === 'user-agent') ? [] : ['User-Agent: UniConnect']),
        ...Object.entries(headers).map(([k, v]) => `${k}: ${v}`)];
      if (payload) lines.push(`Content-Length: ${payload.length}`);
      stream.write(lines.join('\r\n') + '\r\n\r\n');
      if (payload) stream.write(payload);
      let buf = Buffer.alloc(0), first = 0;
      stream.on('data', (c) => { if (!first) first = Date.now() - t0; buf = Buffer.concat([buf, c]); });
      stream.once('error', (e) => finish(e));
      stream.once('end', () => {
        const sep = buf.indexOf('\r\n\r\n');
        if (sep < 0) return finish(new Error('пустой ответ'));
        const head = buf.subarray(0, sep).toString('latin1').split('\r\n');
        const status = Number(head[0].split(' ')[1]);
        const hs = Object.fromEntries(head.slice(1).map((l) => { const i = l.indexOf(':'); return [l.slice(0, i).toLowerCase(), l.slice(i + 1).trim()]; }));
        let data = buf.subarray(sep + 4);
        if (hs['transfer-encoding'] === 'chunked') {
          const parts = []; let rest = data;
          while (rest.length) {
            const nl = rest.indexOf('\r\n'); if (nl < 0) break;
            const size = parseInt(rest.subarray(0, nl).toString(), 16); if (!size) break;
            parts.push(rest.subarray(nl + 2, nl + 2 + size)); rest = rest.subarray(nl + 2 + size + 2);
          }
          data = Buffer.concat(parts);
        }
        finish(null, { status, headers: hs, body: data.toString('utf8'), ms: first });
      });
    };

    if (!https) {
      sock.once('connect', () => sendRequest(sock, url));
      return;
    }
    sock.once('connect', () => sock.write(`CONNECT ${u.hostname}:${port} HTTP/1.1\r\nHost: ${u.hostname}:${port}\r\n\r\n`));
    let head = '';
    const onData = (c) => {
      head += c.toString('latin1');
      if (!head.includes('\r\n\r\n')) return;
      sock.off('data', onData);
      if (!/^HTTP\/1\.[01] 200/.test(head)) return finish(new Error('прокси отказал: ' + head.split('\r\n')[0]));
      const t = tls.connect({ socket: sock, servername: u.hostname });
      t.once('secureConnect', () => sendRequest(t, u.pathname + u.search));
      t.once('error', (e) => finish(e));
    };
    sock.on('data', onData);
  });
}

// Разбор вывода системной команды ping (Windows, в том числе русской локали, и Linux)
export function parsePingOutput(text) {
  const t = String(text);
  // сначала явное «time=», затем запасной разбор для русской Windows (кодировка cp866 портит слово «время»)
  const m = t.match(/time[=<]\s*(\d+(?:[.,]\d+)?)/i) || t.match(/[=<]\s*(\d+(?:[.,]\d+)?)\s*[^\s=<]*\s+TTL=/i);
  return m ? Math.max(1, Math.round(Number(m[1].replace(',', '.')))) : null;
}
