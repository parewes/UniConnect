import test from 'node:test';
import assert from 'node:assert/strict';
import { parseSubscriptionText } from '../src/subscription.js';
import { parseServerLink } from '../src/links.js';
import { parseWgConf } from '../src/awg.js';
import { awgToClash, parseOvpn, parseTelegramProxy, telegramLinkFor } from '../src/clash.js';
import { generateSingboxConfig } from '../src/singbox.js';
import { defaultProfile } from '../src/profile.js';
import { whyNot, pickCore } from '../src/cores.js';

const cfgFor = (s) => generateSingboxConfig({ servers: [{ ...s, id: 'a' }], selectedServerId: 'a', settings: {}, profile: defaultProfile(), uni: true }).config;
const YAML = `
mixed-port: 7890
proxies:
  - name: "🇱🇹 AWG"
    type: wireguard
    server: lt1.example.net
    port: 35383
    ip: 10.8.0.2
    private-key: aaa
    public-key: bbb
    udp: true
    amnezia-wg-option: {jc: 4, jmin: 40, jmax: 70, s1: 0, s2: 0, h1: 1, h2: 2, h3: 3, h4: 4}
  - {name: HY1, type: hysteria, server: h.example, port: 443, auth-str: x, up: 30, down: 100}
  - {name: SSR, type: ssr, server: s.example, port: 8388, cipher: aes-256-cfb, password: p, protocol: origin, obfs: plain}
  - {name: Snell, type: snell, server: n.example, port: 443, psk: k, version: 4}
  - {name: DIRECT, type: direct}
proxy-groups:
  - {name: PROXY, type: select, proxies: [HY1]}
`;

test('Clash YAML: все типы mihomo, AmneziaWG узнаётся, служебные пропускаются', () => {
  const { servers } = parseSubscriptionText(YAML);
  assert.deepEqual(servers.map((x) => [x.name, x.protocol]), [['🇱🇹 AWG', 'amneziawg'], ['HY1', 'hysteria'], ['SSR', 'ssr'], ['Snell', 'snell']]);
  const awg = servers[0];
  assert.equal(whyNot('uni', awg, new Map()), null, 'AmneziaWG идёт через своё ядро');
  assert.ok(whyNot('singbox', awg, new Map()));
  assert.equal(pickCore(awg, new Map(), 'auto', { uni: true }), 'uni');
  const ob = cfgFor(awg).outbounds.find((o) => o.type === 'clash');
  assert.equal(ob.proxy.type, 'wireguard'); assert.equal(ob.proxy['amnezia-wg-option'].jc, 4); assert.equal(ob.proxy.name, ob.tag);
});

test('AmneziaWG из .conf → mihomo: ключи, адреса и параметры Jc/S1/H1', () => {
  const s = parseWgConf(`[Interface]\nPrivateKey = PRIV\nAddress = 10.8.0.5/32, fd00::5/128\nJc = 5\nJmin = 50\nJmax = 1000\nS1 = 10\nS2 = 20\nH1 = 111\nH2 = 222\nH3 = 333\nH4 = 444\n[Peer]\nPublicKey = PUB\nPresharedKey = PSK\nEndpoint = vpn.example:51820\nAllowedIPs = 0.0.0.0/0`);
  const c = awgToClash(s);
  assert.equal(c.ip, '10.8.0.5'); assert.equal(c.ipv6, 'fd00::5'); assert.equal(c['pre-shared-key'], 'PSK');
  assert.deepEqual(c['amnezia-wg-option'], { jc: 5, jmin: 50, jmax: 1000, s1: 10, s2: 20, h1: '111', h2: '222', h3: '333', h4: '444' });
});

test('ссылки протоколов mihomo и SOCKS с логином', () => {
  assert.equal(parseServerLink('hysteria://h.example:443?auth=x&peer=sni.example&upmbps=20&downmbps=80#H').protocol, 'hysteria');
  assert.equal(parseServerLink('anytls://pass@a.example:443?sni=a.example#A').clash.password, 'pass');
  const ssr = Buffer.from(`s.example:8388:origin:aes-256-cfb:plain:${Buffer.from('pw').toString('base64')}/?remarks=${Buffer.from('Мой SSR').toString('base64')}`).toString('base64');
  const r = parseServerLink('ssr://' + ssr);
  assert.equal(r.name, 'Мой SSR'); assert.equal(r.clash.password, 'pw');
  assert.equal(parseServerLink('tuic://TOKEN@t.example:443?sni=t.example#v4').clash.token, 'TOKEN', 'TUIC v4');
  const so = parseServerLink('socks://dXNlcjpwYXNz@1.2.3.4:1080#S');
  assert.deepEqual([so.username, so.password], ['user', 'pass']);
  assert.equal(cfgFor(so).outbounds.find((o) => o.type === 'socks').username, 'user');
});

test('OpenVPN из .ovpn и прокси Telegram', () => {
  const o = parseOvpn('client\ndev tun\nproto udp\nremote vpn.example 1194\ncipher AES-256-GCM\n<ca>\nCERT\n</ca>');
  assert.equal(o.protocol, 'openvpn'); assert.equal(o.clash.ca, 'CERT'); assert.equal(o.port, 1194);
  const tg = parseTelegramProxy('https://t.me/proxy?server=1.2.3.4&port=443&secret=ee00');
  assert.equal(tg.type, 'mtproto'); assert.equal(tg.link, 'tg://proxy?server=1.2.3.4&port=443&secret=ee00');
  assert.equal(telegramLinkFor({ port: 10808 }), 'tg://socks?server=127.0.0.1&port=10808');
  const sub = parseSubscriptionText('tg://proxy?server=1.2.3.4&port=443&secret=ee00\nvless://11111111-2222-3333-4444-555555555555@a:1?type=tcp#v');
  assert.equal(sub.servers.length, 1); assert.equal(sub.telegram.length, 1);
});

test('подписка с конфигами AmneziaWG: несколько [Interface] подряд', () => {
  const one = (n) => `# AWG ${n}\n[Interface]\nPrivateKey = K${n}\nAddress = 10.8.0.${n}/32\nJc = 4\nJmin = 40\nJmax = 70\nS1 = 1\nS2 = 2\nH1 = 1\nH2 = 2\nH3 = 3\nH4 = 4\n[Peer]\nPublicKey = P\nEndpoint = vpn${n}.example:5182${n}\nAllowedIPs = 0.0.0.0/0\n`;
  const { servers } = parseSubscriptionText(one(1) + '\n' + one(2));
  assert.deepEqual(servers.map((x) => [x.protocol, x.address]), [['amneziawg', 'vpn1.example'], ['amneziawg', 'vpn2.example']]);
});

test('ключ AmneziaVPN vpn:// → сервер AmneziaWG', async () => {
  const { deflateSync } = await import('node:zlib');
  const conf = '[Interface]\nPrivateKey = K\nAddress = 10.8.0.9/32\nDNS = $PRIMARY_DNS\nJc = 3\nJmin = 10\nJmax = 50\nS1 = 1\nS2 = 2\nH1 = 5\nH2 = 6\nH3 = 7\nH4 = 8\n[Peer]\nPublicKey = P\nEndpoint = 5.6.7.8:3000\nAllowedIPs = 0.0.0.0/0';
  const json = JSON.stringify({ description: 'Мой Amnezia', containers: [{ container: 'amnezia-awg', awg: { last_config: JSON.stringify({ config: conf }) } }] });
  const z = deflateSync(Buffer.from(json));
  const head = Buffer.alloc(4); head.writeUInt32BE(json.length);
  const link = 'vpn://' + Buffer.concat([head, z]).toString('base64').replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
  const s = parseServerLink(link);
  assert.equal(s.protocol, 'amneziawg'); assert.equal(s.address, '5.6.7.8'); assert.equal(s.name, 'Мой Amnezia'); assert.equal(s.awg.Jc, '3');
});
