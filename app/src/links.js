// Разбор ссылок серверов (vless, vmess, trojan, ss, hysteria2, tuic, wireguard) в общий формат.
import { createHash } from 'node:crypto';
import { parseClashLink, CLASH_LINK_SCHEMES } from './clash.js';
import { inflateSync } from 'node:zlib';
import { parseWgConf, AWG_KEYS } from './awg.js';

const shortId = (s) => createHash('sha1').update(s).digest('hex').slice(0, 8);
const nameOf = (u, fallback) => (u.hash ? decodeURIComponent(u.hash.slice(1)) : fallback);

// Плагины Shadowsocks (SIP002: plugin=имя;опция=значение;…) и ShadowTLS.
// ShadowTLS бывает и плагином (plugin=shadow-tls;host=…;password=…;version=3), и параметром shadow-tls=base64(JSON) как у Shadowrocket.
export function ssPlugin(q) {
  const out = {};
  const raw = q.get('plugin');
  if (raw) {
    const [name, ...rest] = decodeURIComponent(raw).split(';');
    const opts = Object.fromEntries(rest.filter(Boolean).map((kv) => { const i = kv.indexOf('='); return i < 0 ? [kv, 'true'] : [kv.slice(0, i), kv.slice(i + 1)]; }));
    const n = name.trim().toLowerCase();
    if (n === 'shadow-tls' || n === 'shadowtls') out.shadowTls = { password: opts.password || '', host: opts.host || opts.sni || '', version: Number(opts.version) || 3 };
    else out.plugin = { name: n === 'simple-obfs' ? 'obfs-local' : n, opts: rest.filter(Boolean).join(';') };
  }
  const st = q.get('shadow-tls');
  if (st) {
    try {
      const j = JSON.parse(Buffer.from(decodeURIComponent(st), 'base64').toString());
      out.shadowTls = { password: j.password || '', host: j.host || j.sni || '', version: Number(j.version) || 3 };
    } catch { /* не base64-JSON — пропускаем */ }
  }
  return out;
}

// extra=… в ссылках XHTTP/XDRIVE — JSON с дополнительными настройками транспорта
function parseExtra(v) {
  if (!v) return undefined;
  try { const j = JSON.parse(v); return j && typeof j === 'object' ? j : undefined; } catch { return undefined; }
}

function streamFrom(q) {
  return {
    network: q.get('type') || 'tcp',
    security: q.get('security') || 'none',
    sni: q.get('sni') || q.get('peer') || '',
    fp: q.get('fp') || '',
    alpn: q.get('alpn') || '',
    allowInsecure: q.get('allowInsecure') === '1' || q.get('insecure') === '1',
    reality: { pbk: q.get('pbk') || '', sid: q.get('sid') || '', spx: q.get('spx') || '' },
    path: q.get('path') || '',
    host: q.get('host') || '',
    mode: q.get('mode') || '',
    serviceName: q.get('serviceName') || '',
    authority: q.get('authority') || '',
    headerType: q.get('headerType') || '',
    seed: q.get('seed') || '',
    extra: parseExtra(q.get('extra')),
  };
}

// схемы, которые разбираются как обычный URL
const URL_SCHEMES = new Set(['ss', 'vless', 'trojan', 'hysteria2', 'hy2', 'tuic', 'wireguard', 'wg', 'awg', 'amneziawg', 'socks', 'socks5']);

export function parseServerLink(link) {
  const raw = link.trim();
  const scheme = raw.split('://')[0].toLowerCase();
  const id = shortId(raw);
  // ключ AmneziaVPN: vpn://base64url( 4 байта длины + zlib(JSON) ), внутри — конфиг AmneziaWG/WireGuard
  if (scheme === 'vpn') return parseAmneziaKey(raw);
  // протоколы, которые есть только в mihomo (Hysteria v1, AnyTLS, SSR, SSH, Mieru, TrustTunnel): запускаются через UniConnect Core
  if (CLASH_LINK_SCHEMES.has(scheme)) {
    const s = parseClashLink(raw);
    if (!s) throw new Error(`Не получилось разобрать ссылку ${scheme}://`);
    return s;
  }

  if (scheme === 'vmess') {
    const j = JSON.parse(Buffer.from(raw.slice(8), 'base64').toString('utf8'));
    const q = new URLSearchParams({
      type: j.net || 'tcp', security: j.tls || 'none', sni: j.sni || j.host || '',
      path: j.path || '', host: j.host || '', alpn: j.alpn || '', fp: j.fp || '',
      ...(j.allowInsecure === true || j.allowInsecure === 1 || j.allowInsecure === '1' || j.allowInsecure === 'true' || j['skip-cert-verify'] === true ? { allowInsecure: '1' } : {}),
    });
    return { id, name: j.ps || j.add, protocol: 'vmess', address: j.add, port: Number(j.port),
      uuid: j.id, security: j.scy || 'auto', stream: streamFrom(q) };
  }

  if (!URL_SCHEMES.has(scheme)) throw new Error(`Неизвестная схема ссылки: ${scheme}`);

  const u = new URL(raw);
  const q = u.searchParams;
  // IPv6 в ссылке пишется в квадратных скобках, а ядру нужен голый адрес
  const host = u.hostname.replace(/^\[|\]$/g, '');
  const base = { id, name: nameOf(u, host), address: host, port: Number(u.port) };
  // без адреса или порта сервер всё равно не запустится: лучше отказать сразу
  if ((scheme !== 'socks' && scheme !== 'socks5') || u.port) {
    if (!host || !(Number(u.port) >= 1 && Number(u.port) <= 65535)) throw new Error('В ссылке нет адреса или порта');
  }

  switch (scheme) {
    case 'ss': {
      let method, password;
      if (u.password) {
        method = decodeURIComponent(u.username);
        password = decodeURIComponent(u.password);
      } else {
        const decoded = Buffer.from(decodeURIComponent(u.username), 'base64').toString();
        const i = decoded.indexOf(':');
        method = decoded.slice(0, i);
        password = decoded.slice(i + 1);
      }
      return { ...base, protocol: 'shadowsocks', method, password, ...ssPlugin(q) };
    }
    case 'vless':
      return { ...base, protocol: 'vless', uuid: decodeURIComponent(u.username),
        flow: q.get('flow') || '', encryption: q.get('encryption') && q.get('encryption') !== 'none' ? q.get('encryption') : undefined, stream: streamFrom(q) };
    case 'trojan':
      return { ...base, protocol: 'trojan', password: decodeURIComponent(u.username),
        stream: streamFrom(q) };
    case 'hysteria2':
    case 'hy2': {
      const hy = { ...base, protocol: 'hysteria2', password: decodeURIComponent(u.username + (u.password ? ':' + u.password : '')),
        sni: q.get('sni') || '', insecure: q.get('insecure') === '1' || q.get('allowInsecure') === '1',
        obfs: q.get('obfs') || '', obfsPassword: q.get('obfs-password') || '', alpn: q.get('alpn') || '' };
      // порты-«прыжки»: 20000-30000,40000
      const mport = q.get('mport');
      if (mport) hy.serverPorts = mport.split(',').map((x) => x.trim().replaceAll('-', ':')).filter(Boolean);
      if (q.get('pinSHA256')) hy.pinSha256 = q.get('pinSHA256');
      return hy;
    }
    case 'tuic':
      if (!u.password && !/^[0-9a-f-]{36}$/i.test(decodeURIComponent(u.username))) return parseClashLink(raw); // TUIC v4: только токен
      return { ...base, protocol: 'tuic', uuid: decodeURIComponent(u.username), password: decodeURIComponent(u.password),
        sni: q.get('sni') || '', insecure: q.get('allow_insecure') === '1' || q.get('allowInsecure') === '1' || q.get('insecure') === '1',
        congestion: q.get('congestion_control') || 'bbr', udpRelayMode: q.get('udp_relay_mode') || 'native',
        alpn: q.get('alpn') || 'h3' };
    case 'wireguard':
    case 'wg':
    case 'awg':
    case 'amneziawg': {
      const reserved = (q.get('reserved') || '').split(',').filter((x) => x.trim() !== '').map(Number).filter((n) => Number.isInteger(n));
      // AmneziaWG в ссылке: параметры обфускации Jc, Jmin… S1, S2, H1…H4, I1…I5 — в любом регистре
      const awg = {};
      for (const k of AWG_KEYS) for (const [key, v] of q) if (key.toLowerCase() === k.toLowerCase() && v !== '') awg[k] = v;
      const protocol = scheme === 'awg' || scheme === 'amneziawg' || Object.keys(awg).length ? 'amneziawg' : 'wireguard';
      const out = { ...base, protocol, privateKey: decodeURIComponent(u.username),
        publicKey: q.get('publickey') || q.get('publicKey') || q.get('public_key') || '',
        localAddresses: (q.get('address') || q.get('ip') || '172.16.0.2/32').split(',').map((x) => x.trim()),
        reserved: reserved.length === 3 ? reserved : null, mtu: Number(q.get('mtu')) || 1280 };
      if (protocol === 'amneziawg') {
        out.awg = awg;
        const psk = q.get('presharedkey') || q.get('presharedKey') || q.get('psk');
        if (psk) out.presharedKey = psk;
        out.allowedIps = ['0.0.0.0/0', '::/0'];
        out.keepalive = Number(q.get('keepalive')) || 25;
      }
      return out;
    }
    case 'socks':
    case 'socks5': {
      // socks://user:pass@host:port или socks://base64(user:pass)@host:port
      let user = decodeURIComponent(u.username), pass = decodeURIComponent(u.password);
      if (user && !pass) { try { const d = Buffer.from(user, 'base64').toString('utf8'); if (d.includes(':')) [user, pass] = [d.slice(0, d.indexOf(':')), d.slice(d.indexOf(':') + 1)]; } catch { /* не base64 */ } }
      return { ...base, protocol: 'socks', username: user || undefined, password: pass || undefined };
    }
    default:
      throw new Error(`Неизвестная схема ссылки: ${scheme}`);
  }
}

export function parseAmneziaKey(raw) {
  const b = Buffer.from(raw.slice(6).trim().replace(/-/g, '+').replace(/_/g, '/'), 'base64');
  let json;
  try { json = JSON.parse(inflateSync(b.subarray(4)).toString('utf8')); } catch {
    try { json = JSON.parse(inflateSync(b).toString('utf8')); } catch { throw new Error('Ключ vpn:// не разобран'); }
  }
  return amneziaFrom(json);
}

// подписка, которая отдаёт сам JSON AmneziaVPN (как внутри vpn://, но без сжатия)
export const parseAmneziaJson = (text) => amneziaFrom(JSON.parse(text));

function amneziaFrom(json) {
  // ищем конфиг с [Interface] где угодно внутри (containers[].awg.last_config — строка с JSON, а в нём config)
  const found = [];
  const walk = (v) => {
    if (typeof v === 'string') {
      if (/^\s*\{/.test(v)) { try { walk(JSON.parse(v)); return; } catch { /* не JSON */ } }
      if (/\[Interface\]/i.test(v)) found.push(v);
    } else if (v && typeof v === 'object') Object.values(v).forEach(walk);
  };
  walk(json);
  if (!found.length) throw new Error('В ключе vpn:// нет конфига AmneziaWG/WireGuard (протоколы OpenVPN/Cloak из Amnezia пока не поддерживаются)');
  // в шаблоне Amnezia бывают подстановки $PRIMARY_DNS и т.п. — убираем строки с ними
  const conf = found[0].split(/\r?\n/).filter((l) => !/\$[A-Z_]+/.test(l)).join('\n');
  const srv = parseWgConf(conf, json.description || json.name || '');
  return srv;
}
