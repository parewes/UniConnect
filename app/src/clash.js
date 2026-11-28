// Clash / mihomo: подписки в YAML, ссылки на протоколы, которые есть только в mihomo,
// и запуск таких серверов внутри UniConnect Core (outbound "clash" = прокси mihomo как есть).
import { createHash } from 'node:crypto';
import { parse as parseYaml } from './vendor/yaml.mjs';

const hash = (s) => createHash('sha1').update(String(s)).digest('hex').slice(0, 8);

// тип mihomo → наше название протокола (для значков и фильтров)
const PROTO = { ss: 'shadowsocks', ssr: 'ssr', socks5: 'socks', http: 'http', vmess: 'vmess', vless: 'vless', trojan: 'trojan',
  snell: 'snell', hysteria: 'hysteria', hysteria2: 'hysteria2', wireguard: 'wireguard', tuic: 'tuic', ssh: 'ssh', mieru: 'mieru',
  anytls: 'anytls', sudoku: 'sudoku', masque: 'masque', trusttunnel: 'trusttunnel', openvpn: 'openvpn', shadowquic: 'shadowquic',
  'gost-relay': 'gost', tailscale: 'tailscale', zerotier: 'zerotier', easytier: 'easytier' };
const SERVICE = new Set(['direct', 'dns', 'reject', 'rematch', 'pass', 'compatible']);
export const UDP_CLASH = new Set(['hysteria', 'hysteria2', 'tuic', 'wireguard', 'amneziawg', 'masque', 'shadowquic', 'openvpn']);

export const looksLikeClash = (t) => /^(proxies|proxy-groups|proxy-providers|mixed-port|port|socks-port|rules):/m.test(String(t));

// один прокси Clash → сервер UniConnect (запускается через mihomo как есть)
export function fromClashProxy(p) {
  if (!p || typeof p !== 'object' || !p.type || SERVICE.has(String(p.type).toLowerCase())) return null;
  const type = String(p.type).toLowerCase();
  if (!PROTO[type] || !p.server && !['tailscale', 'zerotier', 'easytier'].includes(type)) return null;
  const awg = type === 'wireguard' && !!p['amnezia-wg-option'];
  const tls = p.tls || p['reality-opts'] || ['trojan', 'hysteria', 'hysteria2', 'tuic', 'anytls', 'trusttunnel'].includes(type);
  const { name, ...proxy } = p;
  // скорость в Hysteria: число из YAML mihomo читает как «3E+01» — отдаём строкой «30 Mbps»
  for (const k of ['up', 'down']) if (typeof proxy[k] === 'number') proxy[k] = `${proxy[k]} Mbps`;
  for (const k of ['up', 'down']) if (typeof proxy[k] === 'string' && /^\d+(\.\d+)?$/.test(proxy[k].trim())) proxy[k] = `${proxy[k].trim()} Mbps`;
  return {
    id: 'clash' + hash(`${type}|${p.server}|${p.port}|${p.uuid ?? p.password ?? p['private-key'] ?? ''}|${name ?? ''}`),
    name: String(name || `${type} ${p.server}`),
    protocol: awg ? 'amneziawg' : PROTO[type],
    address: String(p.server ?? ''), port: Number(p.port) || 0,
    // для значков в списке: транспорт и защита
    stream: { network: String(p.network ?? (UDP_CLASH.has(type) ? 'udp' : 'tcp')), security: p['reality-opts'] ? 'reality' : tls ? 'tls' : 'none', fp: p['client-fingerprint'] || '' },
    clash: proxy,
  };
}

// YAML-подписка Clash/mihomo → { servers, skipped }
export function parseClashYaml(text) {
  let doc;
  try { doc = parseYaml(String(text)); } catch (e) { throw new Error(`Не получилось прочитать YAML Clash: ${e.message}`); }
  const list = Array.isArray(doc?.proxies) ? doc.proxies : [];
  const servers = []; let skipped = 0;
  const seen = new Set();
  for (const p of list) {
    const s = fromClashProxy(p);
    if (!s) { skipped++; continue; }
    while (seen.has(s.id)) s.id = 'clash' + hash(s.id + seen.size);
    seen.add(s.id);
    servers.push(s);
  }
  return { servers, skipped };
}

// Сервер UniConnect → прокси mihomo (или null, если сервер запускается sing-box/Xray)
export function clashProxyOf(server) {
  if (server?.clash) {
    const out = { ...server.clash };
    if (server.stream?.fp && out['client-fingerprint'] !== undefined) out['client-fingerprint'] = server.stream.fp; // маскировка TLS под браузер
    return out;
  }
  if (server?.protocol === 'amneziawg') return awgToClash(server);
  return null;
}

// AmneziaWG из .conf → WireGuard mihomo с amnezia-wg-option (работает на всех системах, без amneziawg.exe)
export function awgToClash(s) {
  const v4 = (s.localAddresses ?? []).find((a) => !a.includes(':'));
  const v6 = (s.localAddresses ?? []).find((a) => a.includes(':'));
  const opt = {};
  for (const [k, v] of Object.entries(s.awg ?? {})) {
    const key = k.toLowerCase();
    opt[key] = /^(jc|jmin|jmax|s1|s2|s3|s4)$/.test(key) ? Number(v) : String(v);
  }
  return {
    type: 'wireguard', server: s.address, port: s.port, ip: v4 ? v4.replace(/\/\d+$/, '') : undefined, ipv6: v6 ? v6.replace(/\/\d+$/, '') : undefined,
    'private-key': s.privateKey, 'public-key': s.publicKey, ...(s.presharedKey ? { 'pre-shared-key': s.presharedKey } : {}),
    'allowed-ips': s.allowedIps?.length ? s.allowedIps : ['0.0.0.0/0', '::/0'], mtu: s.mtu || 1280, udp: true,
    'persistent-keepalive': s.keepalive || 25, ...(s.reserved ? { reserved: s.reserved } : {}),
    ...(Object.keys(opt).length ? { 'amnezia-wg-option': opt } : {}),
  };
}

const b64 = (s) => Buffer.from(String(s).replace(/-/g, '+').replace(/_/g, '/'), 'base64').toString('utf8');
const qs = (u) => Object.fromEntries(u.searchParams);
const nameOf = (u, fb) => (u.hash ? decodeURIComponent(u.hash.slice(1)) : fb);
const truthy = (v) => v === '1' || v === 'true';

// ссылки на протоколы mihomo: hysteria://, anytls://, ssr://, tuic:// (v4), ssh://, mieru://, trusttunnel://
export function parseClashLink(raw) {
  const scheme = raw.slice(0, raw.indexOf('://')).toLowerCase();
  if (scheme === 'ssr') {
    // ssr://base64(host:port:protocol:method:obfs:base64(pass)/?obfsparam=…&protoparam=…&remarks=…)
    const d = b64(raw.slice(6));
    const [main, query = ''] = d.split('/?');
    const parts = main.split(':');
    const pass = b64(parts.pop()); const obfs = parts.pop(); const method = parts.pop(); const protocol = parts.pop(); const port = Number(parts.pop()); const host = parts.join(':');
    const q = Object.fromEntries(new URLSearchParams(query));
    const dq = (k) => (q[k] ? b64(q[k]) : undefined);
    return fromClashProxy({ name: dq('remarks') || `SSR ${host}`, type: 'ssr', server: host, port, cipher: method, password: pass, protocol, obfs,
      ...(dq('protoparam') ? { 'protocol-param': dq('protoparam') } : {}), ...(dq('obfsparam') ? { 'obfs-param': dq('obfsparam') } : {}), udp: true });
  }
  const u = new URL(raw.replace(/^hy:\/\//i, 'hysteria://'));
  const q = qs(u);
  const host = u.hostname.replace(/^\[|\]$/g, ''); const port = Number(u.port);
  const user = decodeURIComponent(u.username); const pass = decodeURIComponent(u.password);
  switch (scheme) {
    case 'hysteria': case 'hy':
      return fromClashProxy({ name: nameOf(u, `Hysteria ${host}`), type: 'hysteria', server: host, port, 'auth-str': q.auth || user || undefined,
        protocol: q.protocol || 'udp', up: q.upmbps || q.up || '50', down: q.downmbps || q.down || '100', sni: q.peer || q.sni || undefined,
        'skip-cert-verify': truthy(q.insecure), alpn: q.alpn ? q.alpn.split(',') : undefined, obfs: q.obfsParam || q.obfs || undefined, udp: true });
    case 'anytls':
      return fromClashProxy({ name: nameOf(u, `AnyTLS ${host}`), type: 'anytls', server: host, port, password: user || q.password,
        sni: q.sni || q.peer || undefined, 'skip-cert-verify': truthy(q.insecure) || truthy(q.allowInsecure), 'client-fingerprint': q.fp || 'chrome', alpn: q.alpn ? q.alpn.split(',') : undefined, udp: true });
    case 'tuic': // tuic v4: только токен, без uuid/пароля
      return fromClashProxy({ name: nameOf(u, `TUIC ${host}`), type: 'tuic', server: host, port, token: user, sni: q.sni || undefined,
        'skip-cert-verify': truthy(q.allow_insecure) || truthy(q.insecure), alpn: (q.alpn || 'h3').split(','), 'congestion-controller': q.congestion_control || 'bbr', 'udp-relay-mode': q.udp_relay_mode || 'native', udp: true });
    case 'ssh':
      return fromClashProxy({ name: nameOf(u, `SSH ${host}`), type: 'ssh', server: host, port: port || 22, username: user, password: pass || undefined,
        'private-key': q.key || q.privateKey || undefined, 'host-key': q.hostKey ? [q.hostKey] : undefined });
    case 'mieru': case 'mierus':
      return fromClashProxy({ name: nameOf(u, `Mieru ${host}`), type: 'mieru', server: host, ...(q['port-range'] ? { 'port-range': q['port-range'] } : { port }),
        transport: (q.protocol || q.transport || 'TCP').toUpperCase(), username: user, password: pass, multiplexing: q.multiplexing || undefined });
    case 'trusttunnel': case 'tt':
      return fromClashProxy({ name: nameOf(u, `TrustTunnel ${host}`), type: 'trusttunnel', server: host, port, username: user, password: pass,
        sni: q.sni || undefined, 'skip-cert-verify': truthy(q.insecure), udp: true });
    default: return null;
  }
}
export const CLASH_LINK_SCHEMES = new Set(['hysteria', 'hy', 'anytls', 'ssr', 'ssh', 'mieru', 'mierus', 'trusttunnel', 'tt']);

// Файл OpenVPN (.ovpn) → сервер mihomo
export function parseOvpn(text, nameHint = '') {
  const t = String(text);
  const inline = (tag) => t.match(new RegExp(`<${tag}>\\s*([\\s\\S]*?)\\s*</${tag}>`, 'i'))?.[1];
  const opt = (k) => t.match(new RegExp(`^\\s*${k}\\s+(.+)$`, 'mi'))?.[1].trim();
  const remote = opt('remote')?.split(/\s+/);
  if (!remote?.[0] || !inline('ca')) throw new Error('В файле OpenVPN нужны строка remote и сертификат <ca>.');
  const proto = (remote[2] || opt('proto') || 'udp').toLowerCase().replace(/-client$/, '');
  return fromClashProxy({
    name: nameHint || `OpenVPN ${remote[0]}`, type: 'openvpn', server: remote[0], port: Number(remote[1] || opt('port') || 1194),
    proto: proto.startsWith('tcp') ? 'tcp' : 'udp', dev: opt('dev') || 'tun', cipher: opt('cipher'),
    'data-ciphers': opt('data-ciphers')?.split(':'), auth: opt('auth'), 'comp-lzo': opt('comp-lzo'),
    ca: inline('ca'), cert: inline('cert'), key: inline('key'), 'tls-auth': inline('tls-auth'), 'tls-crypt': inline('tls-crypt'), 'tls-crypt-v2': inline('tls-crypt-v2'),
    'key-direction': opt('key-direction'), udp: true,
  });
}
export const looksLikeOvpn = (t) => /^\s*remote\s+\S+/m.test(t) && /<ca>/i.test(t);

// Прокси для Telegram: tg://proxy?server=…&port=…&secret=… (MTProto), tg://socks, t.me/proxy — открываются в самом Telegram
export function parseTelegramProxy(raw) {
  const m = String(raw).trim().match(/^(?:tg:\/\/(proxy|socks|http)|https?:\/\/t\.me\/(proxy|socks))\?(.+)$/i);
  if (!m) return null;
  const kind = (m[1] || m[2]).toLowerCase();
  const q = Object.fromEntries(new URLSearchParams(m[3]));
  if (!q.server || !q.port) return null;
  const type = kind === 'proxy' ? 'mtproto' : kind;
  return { id: 'tg' + hash(`${type}|${q.server}|${q.port}|${q.secret ?? q.user ?? ''}`), type, server: q.server, port: Number(q.port), secret: q.secret, user: q.user, pass: q.pass,
    link: `tg://${kind === 'proxy' ? 'proxy' : kind}?${m[3]}` };
}

// ссылка, по которой Telegram сам добавит прокси UniConnect
export function telegramLinkFor({ kind = 'socks', host = '127.0.0.1', port, user, pass }) {
  const q = new URLSearchParams({ server: host, port: String(port), ...(user ? { user } : {}), ...(pass ? { pass } : {}) });
  return `tg://${kind}?${q}`;
}
