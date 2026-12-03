// AmneziaWG: разбор .conf, сборка конфига, запуск как туннельной службы Windows и «мост» для UDP через Xray.
// Ни Xray, ни sing-box AmneziaWG не умеют, поэтому нужен «AmneziaWG для Windows» (amneziawg.exe).
import { createHash } from 'node:crypto';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { promises as fs } from 'node:fs';
import path from 'node:path';
import { chainOf } from './cores.js';
import { buildChain } from './xray.js';

const run = promisify(execFile);
export const TUNNEL_NAME = 'uc-awg';
export const AWG_DOWNLOAD = 'https://github.com/amnezia-vpn/amneziawg-windows-client/releases';
export const AWG_INSTALL_URL = AWG_DOWNLOAD;
export const AWG_KEYS = ['Jc', 'Jmin', 'Jmax', 'S1', 'S2', 'S3', 'S4', 'H1', 'H2', 'H3', 'H4', 'I1', 'I2', 'I3', 'I4', 'I5'];

const splitList = (v) => String(v ?? '').split(',').map((x) => x.trim()).filter(Boolean);

// .conf → сервер. Есть параметры обфускации (Jc, S1, H1…) → протокол amneziawg, иначе обычный wireguard.
export function parseWgConf(text, nameHint = '') {
  const iface = {}; const peers = []; let cur = null; let title = nameHint;
  for (const raw of String(text).split(/\r?\n/)) {
    const line = raw.trim();
    if (!line) continue;
    if (line.startsWith('#') || line.startsWith(';')) { if (!title) title = line.replace(/^[#;]\s*/, '').slice(0, 60); continue; }
    const sec = line.match(/^\[(\w+)\]$/);
    if (sec) { const n = sec[1].toLowerCase(); cur = n === 'interface' ? iface : n === 'peer' ? (peers.push({}), peers[peers.length - 1]) : null; continue; }
    const i = line.indexOf('=');
    if (i < 0 || !cur) continue;
    cur[line.slice(0, i).trim().toLowerCase()] = line.slice(i + 1).trim();
  }
  const peer = peers[0];
  if (!iface.privatekey || !peer?.publickey || !peer?.endpoint) throw new Error('В конфиге должны быть PrivateKey, PublicKey пира и Endpoint.');
  const m = peer.endpoint.match(/^\[?([^\]]+?)\]?:(\d+)$/);
  if (!m) throw new Error(`Не понял Endpoint «${peer.endpoint}», нужен вид адрес:порт.`);
  const awg = {};
  for (const k of AWG_KEYS) if (iface[k.toLowerCase()] !== undefined) awg[k] = iface[k.toLowerCase()];
  const obfuscated = ['Jc', 'Jmin', 'Jmax', 'S1', 'S2', 'H1', 'H2', 'H3', 'H4'].some((k) => awg[k] !== undefined);
  return {
    id: (obfuscated ? 'awg' : 'wg') + createHash('sha1').update(String(text)).digest('hex').slice(0, 8),
    name: title || `${obfuscated ? 'AmneziaWG' : 'WireGuard'} ${m[1]}`,
    protocol: obfuscated ? 'amneziawg' : 'wireguard',
    address: m[1], port: Number(m[2]),
    privateKey: iface.privatekey, publicKey: peer.publickey, presharedKey: peer.presharedkey || '',
    localAddresses: splitList(iface.address), dns: splitList(iface.dns), mtu: Number(iface.mtu) || 1280,
    allowedIps: splitList(peer.allowedips).length ? splitList(peer.allowedips) : ['0.0.0.0/0', '::/0'],
    keepalive: Number(peer.persistentkeepalive) || 25, reserved: null, awg,
  };
}

const toInt = (ip) => ip.split('.').reduce((a, o) => a * 256 + Number(o), 0);
const toIp = (n) => [n >>> 24, (n >>> 16) & 255, (n >>> 8) & 255, n & 255].join('.');

// 0.0.0.0/0 без перечисленных адресов (нужно, чтобы связь с мостом шла мимо самого туннеля)
export function ipv4Complement(excludes) {
  let ranges = [[0, 0xFFFFFFFF]];
  for (const e of excludes) {
    const [ip, lenRaw] = String(e).split('/');
    if (!/^\d+\.\d+\.\d+\.\d+$/.test(ip)) continue;
    const size = 2 ** (32 - (lenRaw === undefined ? 32 : Number(lenRaw)));
    const lo = Math.floor(toInt(ip) / size) * size; const hi = lo + size - 1;
    ranges = ranges.flatMap(([a, b]) => (hi < a || lo > b ? [[a, b]] : [...(a < lo ? [[a, lo - 1]] : []), ...(hi < b ? [[hi + 1, b]] : [])]));
  }
  const out = [];
  for (let [a, b] of ranges) {
    while (a <= b) {
      let size = 1;
      while (size < 2 ** 32 && a % (size * 2) === 0 && size * 2 <= b - a + 1) size *= 2;
      out.push(`${toIp(a)}/${32 - Math.log2(size)}`);
      a += size;
    }
  }
  return out;
}

// Конфиг для amneziawg.exe. endpoint — подмена (локальный ретранслятор моста), allowedIps — свои AllowedIPs (без адресов моста).
export function buildAwgConf(server, { endpoint = null, allowedIps = null } = {}) {
  const lines = ['[Interface]', `PrivateKey = ${server.privateKey}`];
  if (server.localAddresses?.length) lines.push(`Address = ${server.localAddresses.join(', ')}`);
  lines.push(`DNS = ${(server.dns?.length ? server.dns : ['1.1.1.1', '1.0.0.1']).join(', ')}`);
  lines.push(`MTU = ${server.mtu || 1280}`);
  for (const k of AWG_KEYS) if (server.awg?.[k] !== undefined && server.awg[k] !== '') lines.push(`${k} = ${server.awg[k]}`);
  const allowed = allowedIps?.length ? allowedIps : (server.allowedIps ?? ['0.0.0.0/0', '::/0']);
  const host = endpoint ?? `${server.address.includes(':') ? `[${server.address}]` : server.address}:${server.port}`;
  lines.push('', '[Peer]', `PublicKey = ${server.publicKey}`);
  if (server.presharedKey) lines.push(`PresharedKey = ${server.presharedKey}`);
  lines.push(`AllowedIPs = ${allowed.join(', ')}`, `Endpoint = ${host}`, `PersistentKeepalive = ${server.keepalive || 25}`);
  return lines.join('\r\n') + '\r\n';
}

// Xray-ретранслятор: UDP-пакеты AmneziaWG уходят на сервер через мост, а не напрямую.
// → { config, bridgeHosts }: bridgeHosts — адреса мостов, их нужно исключить из AllowedIPs.
export function generateAwgRelayConfig(server, byId, relayPort) {
  const chain = chainOf(server, byId); // [сервер AWG, мост, мост…]
  if (chain.length < 2) throw new Error('У сервера AmneziaWG не выбран мост.');
  const warnings = [];
  const outbounds = buildChain(chain[1], 'proxy', byId, warnings);
  const bridgeHosts = [...new Set(chain.slice(1).map((x) => x.address))];
  return {
    warnings, bridgeHosts,
    config: {
      log: { loglevel: 'warning', access: 'none' },
      inbounds: [{ tag: 'in-awg', listen: '127.0.0.1', port: relayPort, protocol: 'dokodemo-door', settings: { address: server.address, port: server.port, network: 'udp' } }],
      outbounds: [...outbounds, { tag: 'direct', protocol: 'freedom' }],
      routing: { domainStrategy: 'AsIs', rules: [{ type: 'field', inboundTag: ['in-awg'], outboundTag: 'proxy' }] },
    },
  };
}

const exists = (p) => fs.access(p).then(() => true, () => false);

export class AwgManager {
  constructor({ dir, getPath = () => '' }) { this.dir = dir; this.getPath = getPath; this.confPath = path.join(dir, `${TUNNEL_NAME}.conf`); }

  async find() {
    if (process.platform !== 'win32') return null;
    const pf = process.env.ProgramFiles || 'C:\\Program Files';
    const pf86 = process.env['ProgramFiles(x86)'] || 'C:\\Program Files (x86)';
    for (const c of [this.getPath(), path.join(pf, 'AmneziaWG', 'amneziawg.exe'), path.join(pf86, 'AmneziaWG', 'amneziawg.exe'),
      path.join(this.dir, 'amneziawg', 'amneziawg.exe'), path.join(this.dir, 'amneziawg.exe')]) {
      if (c && await exists(c)) return c;
    }
    return null;
  }

  async running() {
    if (process.platform !== 'win32') return false;
    for (const svc of [`AmneziaWGTunnel$${TUNNEL_NAME}`, `WireGuardTunnel$${TUNNEL_NAME}`]) {
      try { const { stdout } = await run('sc', ['query', svc], { windowsHide: true }); if (/RUNNING/.test(stdout)) return true; } catch { /* службы нет */ }
    }
    return false;
  }

  async start(server, opts = {}) {
    if (process.platform !== 'win32') throw new Error('AmneziaWG запускается только в Windows.');
    const exe = await this.find();
    if (!exe) throw new Error(`Не найден AmneziaWG для Windows (amneziawg.exe). Установите его с ${AWG_INSTALL_URL} или укажите путь в Настройки → Сеть.`);
    await this.stop();
    await fs.mkdir(this.dir, { recursive: true });
    await fs.writeFile(this.confPath, buildAwgConf(server, opts));
    try { await run(exe, ['/installtunnelservice', this.confPath], { windowsHide: true, timeout: 20000 }); }
    catch (e) { throw new Error(`AmneziaWG не принял конфиг: ${String(e.stderr || e.message).trim().split('\n')[0]}. Нужны права администратора.`); }
    for (let i = 0; i < 25; i++) { if (await this.running()) return; await new Promise((r) => setTimeout(r, 400)); }
    throw new Error('Туннель AmneziaWG не запустился за 10 секунд. Проверьте ключи и Endpoint, а также журнал службы AmneziaWG.');
  }

  async stop() {
    const exe = await this.find();
    if (exe) await run(exe, ['/uninstalltunnelservice', TUNNEL_NAME], { windowsHide: true, timeout: 15000 }).catch(() => {});
    await fs.rm(this.confPath, { force: true }).catch(() => {});
  }
}
