import test from 'node:test';
import assert from 'node:assert/strict';
import { parseServerLink } from '../src/links.js';
import { parseJsonSubscription } from '../src/jsonsub.js';
import { generateSingboxConfig } from '../src/singbox.js';
import { defaultProfile } from '../src/profile.js';
import { whyNot } from '../src/cores.js';

const b64 = (s) => Buffer.from(s).toString('base64');
const cfgFor = (s) => generateSingboxConfig({ servers: [{ ...s, id: 'a' }], selectedServerId: 'a', settings: {}, profile: defaultProfile(), uni: true }).config;

test('Shadowsocks + ShadowTLS из ссылки: ss с detour на shadowtls', () => {
  const s = parseServerLink(`ss://${b64('aes-128-gcm:pw')}@h.example:443?plugin=${encodeURIComponent('shadow-tls;host=www.microsoft.com;password=st;version=3')}#x`);
  assert.deepEqual(s.shadowTls, { password: 'st', host: 'www.microsoft.com', version: 3 });
  const c = cfgFor(s);
  const ss = c.outbounds.find((o) => o.type === 'shadowsocks'), st = c.outbounds.find((o) => o.type === 'shadowtls');
  assert.equal(ss.detour, st.tag);
  assert.equal(ss.server, undefined, 'адрес сервера у shadowtls, а не у ss');
  assert.equal(st.server, 'h.example'); assert.equal(st.tls.server_name, 'www.microsoft.com');
  assert.ok(whyNot('xray', s), 'Xray ShadowTLS не умеет');
});

test('ShadowTLS из sing-box подписки склеивается в один сервер', () => {
  const r = parseJsonSubscription(JSON.stringify({ outbounds: [
    { type: 'shadowsocks', tag: 'Мой SS', method: '2022-blake3-aes-128-gcm', password: 'pw', detour: 'stls' },
    { type: 'shadowtls', tag: 'stls', server: '1.2.3.4', server_port: 443, version: 3, password: 'st', tls: { enabled: true, server_name: 'www.apple.com' } },
    { type: 'direct', tag: 'direct' }] }));
  assert.equal(r.servers.length, 1);
  assert.equal(r.servers[0].address, '1.2.3.4');
  assert.deepEqual(r.servers[0].shadowTls, { password: 'st', host: 'www.apple.com', version: 3, fp: '' });
});

test('плагин obfs-local (simple-obfs) передаётся в sing-box', () => {
  const s = parseServerLink(`ss://${b64('aes-128-gcm:pw')}@h.example:8388?plugin=${encodeURIComponent('simple-obfs;obfs=http;obfs-host=bing.com')}#o`);
  const ss = cfgFor(s).outbounds.find((o) => o.type === 'shadowsocks');
  assert.equal(ss.plugin, 'obfs-local'); assert.equal(ss.plugin_opts, 'obfs=http;obfs-host=bing.com');
});
