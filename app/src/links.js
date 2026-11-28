// Разбор ссылок серверов (vless, vmess, trojan, ss, hysteria2, tuic, wireguard) в общий формат.
import { createHash } from 'node:crypto';

const shortId = (s) => createHash('sha1').update(s).digest('hex').slice(0, 8);
const nameOf = (u, fallback) => (u.hash ? decodeURIComponent(u.hash.slice(1)) : fallback);

function streamFrom(q) {
  return {
    network: q.get('type') || 'tcp',
    security: q.get('security') || 'none',
    sni: q.get('sni') || q.get('peer') || '',
    fp: q.get('fp') || '',
    alpn: q.get('alpn') || '',
    allowInsecure: q.get('allowInsecure') === '1',
    reality: { pbk: q.get('pbk') || '', sid: q.get('sid') || '', spx: q.get('spx') || '' },
    path: q.get('path') || '',
    host: q.get('host') || '',
    mode: q.get('mode') || '',
    serviceName: q.get('serviceName') || '',
  };
}

export function parseServerLink(link) {
  const raw = link.trim();
  const scheme = raw.split('://')[0].toLowerCase();
  const id = shortId(raw);

  if (scheme === 'vmess') {
    const j = JSON.parse(Buffer.from(raw.slice(8), 'base64').toString('utf8'));
    const q = new URLSearchParams({
      type: j.net || 'tcp', security: j.tls || 'none', sni: j.sni || j.host || '',
      path: j.path || '', host: j.host || '',
    });
    return { id, name: j.ps || j.add, protocol: 'vmess', address: j.add, port: Number(j.port),
      uuid: j.id, security: j.scy || 'auto', stream: streamFrom(q) };
  }

  const u = new URL(raw);
  const q = u.searchParams;
  const base = { id, name: nameOf(u, u.hostname), address: u.hostname, port: Number(u.port) };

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
      return { ...base, protocol: 'shadowsocks', method, password };
    }
    case 'vless':
      return { ...base, protocol: 'vless', uuid: decodeURIComponent(u.username),
        flow: q.get('flow') || '', stream: streamFrom(q) };
    case 'trojan':
      return { ...base, protocol: 'trojan', password: decodeURIComponent(u.username),
        stream: streamFrom(q) };
    case 'hysteria2':
    case 'hy2':
      return { ...base, protocol: 'hysteria2', password: decodeURIComponent(u.username + (u.password ? ':' + u.password : '')),
        sni: q.get('sni') || '', insecure: q.get('insecure') === '1' || q.get('allowInsecure') === '1',
        obfs: q.get('obfs') || '', obfsPassword: q.get('obfs-password') || '', alpn: q.get('alpn') || '' };
    case 'tuic':
      return { ...base, protocol: 'tuic', uuid: decodeURIComponent(u.username), password: decodeURIComponent(u.password),
        sni: q.get('sni') || '', insecure: q.get('allow_insecure') === '1' || q.get('allowInsecure') === '1' || q.get('insecure') === '1',
        congestion: q.get('congestion_control') || 'bbr', udpRelayMode: q.get('udp_relay_mode') || 'native',
        alpn: q.get('alpn') || 'h3' };
    case 'wireguard':
    case 'wg': {
      const reserved = (q.get('reserved') || '').split(',').map(Number).filter((n) => Number.isInteger(n));
      return { ...base, protocol: 'wireguard', privateKey: decodeURIComponent(u.username),
        publicKey: q.get('publickey') || q.get('publicKey') || '',
        localAddresses: (q.get('address') || '172.16.0.2/32').split(',').map((x) => x.trim()),
        reserved: reserved.length === 3 ? reserved : null, mtu: Number(q.get('mtu')) || 1280 };
    }
    default:
      throw new Error(`Неизвестная схема ссылки: ${scheme}`);
  }
}
