import test from 'node:test';
import assert from 'node:assert/strict';
import { generateSingboxConfig } from '../src/singbox.js';
import { defaultProfile } from '../src/profile.js';

const servers = [
  { id: 'a', name: 'Финляндия', protocol: 'shadowsocks', address: '1.1.1.1', port: 1, method: 'aes-128-gcm', password: 'x' },
  { id: 'b', name: 'Польша', protocol: 'shadowsocks', address: '2.2.2.2', port: 2, method: 'aes-128-gcm', password: 'y' },
  { id: 'c', name: 'Литва', protocol: 'shadowsocks', address: '3.3.3.3', port: 3, method: 'aes-128-gcm', password: 'z' },
];
const tunnels = [
  { id: 't1', label: 'Польша', serverId: 'b', name: 'uc_tunnel2', address: '198.18.1.1/30' },
  { id: 't2', label: 'Литва', serverId: 'c', name: 'uc_tunnel3', address: '198.18.2.1/30' },
];

test('дополнительные туннели: свой адаптер и свой сервер на каждый, маршрут по умолчанию не трогают', () => {
  const { config } = generateSingboxConfig({ servers, selectedServerId: 'a', settings: { tun: { enabled: true } }, profile: defaultProfile(), uni: true, tunnels });
  const tuns = config.inbounds.filter((x) => x.type === 'tun');
  assert.equal(tuns.length, 3, 'основной + два дополнительных');
  assert.deepEqual(tuns.slice(1).map((x) => [x.interface_name, x.address[0], x.auto_route]), [['uc_tunnel2', '198.18.1.1/30', false], ['uc_tunnel3', '198.18.2.1/30', false]]);
  const r = config.route.rules;
  const hij = r.findIndex((x) => x.action === 'hijack-dns');
  assert.deepEqual(r.slice(hij + 1, hij + 3).map((x) => [x.inbound[0], x.outbound]).sort(), [['tun-x1', 'srv-b'], ['tun-x2', 'srv-c']]);
  assert.ok(config.outbounds.some((o) => o.tag === 'srv-b') && config.outbounds.some((o) => o.tag === 'srv-c'));
});

test('без TUN дополнительных туннелей нет', () => {
  const { config } = generateSingboxConfig({ servers, selectedServerId: 'a', settings: { tun: { enabled: false } }, profile: defaultProfile(), uni: true, tunnels });
  assert.equal(config.inbounds.filter((x) => x.type === 'tun').length, 0);
});
