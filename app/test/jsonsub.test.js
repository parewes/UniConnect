// JSON-подписки (конфиги Xray с «remarks», как у INCY/v2rayN/Happ) и sing-box
import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { mkdtemp } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { parseSubscriptionText } from '../src/subscription.js';
import { parseJsonSubscription } from '../src/jsonsub.js';
import { generateXrayConfig } from '../src/xray.js';
import { Backend } from '../src/backend.js';
import { defaultProfile } from '../src/profile.js';

const RAW = readFileSync(new URL('./fixtures/json-sub.json', import.meta.url), 'utf8');

test('JSON-подписка Xray: серверы с именами из remarks, «АВТО» с балансировщиком даёт 4 сервера', () => {
  const { servers, skipped, routing } = parseSubscriptionText(RAW);
  assert.equal(skipped, 0);
  assert.deepEqual(servers.map((x) => x.name), ['🇧🇪 Бельгия [FAST]', '🇦🇱 Албания', '🇵🇼 АВТО · 1', '🇵🇼 АВТО · 2', '🇵🇼 АВТО · 3', '🇵🇼 АВТО · 4']);
  const s = servers[0];
  assert.equal(s.protocol, 'vless');
  assert.equal(s.address, '203.0.113.1');
  assert.equal(s.port, 443);
  assert.equal(s.uuid, '11111111-2222-4333-8444-555555555555');
  assert.equal(s.json, true);
  assert.deepEqual({ ...s.stream, reality: undefined }, { network: 'xhttp', security: 'tls', sni: 'sni.example.com', fp: 'safari', alpn: 'h2', allowInsecure: false, reality: undefined, path: '', host: '', mode: 'auto', serviceName: '' });
  assert.equal(servers[1].port, 8443);
  assert.equal(new Set(servers.map((x) => x.id)).size, 6, 'id не повторяются');
  assert.deepEqual(parseSubscriptionText(RAW).servers.map((x) => x.id), servers.map((x) => x.id), 'id стабильны между обновлениями');
  // правила: российское напрямую, YouTube/Google через VPN, остальное через VPN
  assert.ok(routing.rules.direct.domains.includes('geosite:category-ru'));
  assert.ok(routing.rules.direct.ips.includes('geoip:ru'));
  assert.ok(routing.rules.proxy.domains.includes('geosite:youtube'));
  assert.equal(routing.globalProxy, true);
});

test('сервер из JSON собирается в рабочий конфиг Xray (XHTTP + TLS)', () => {
  const { servers } = parseJsonSubscription(RAW);
  const { config } = generateXrayConfig({ profile: defaultProfile(), servers, selectedServerId: servers[0].id, apps: [], settings: { socksPort: 10808, httpPort: 10809 } });
  const o = config.outbounds.find((x) => x.protocol === 'vless');
  assert.equal(o.streamSettings.network, 'xhttp');
  assert.equal(o.streamSettings.tlsSettings.serverName, 'sni.example.com');
  assert.deepEqual(o.streamSettings.tlsSettings.alpn, ['h2']);
  assert.equal(o.settings.vnext[0].users[0].id, '11111111-2222-4333-8444-555555555555');
});

test('JSON в base64, одиночный конфиг, REALITY, Hysteria2 в Xray и sing-box', () => {
  const one = JSON.parse(RAW)[0];
  assert.equal(parseSubscriptionText(Buffer.from(JSON.stringify([one])).toString('base64')).servers.length, 1, 'base64');
  assert.equal(parseSubscriptionText(JSON.stringify(one)).servers.length, 1, 'один объект');
  const reality = { remarks: 'R', outbounds: [{ protocol: 'vless', tag: 'proxy', settings: { address: 'r.example.com', port: 443, id: 'u', flow: 'xtls-rprx-vision' },
    streamSettings: { network: 'raw', security: 'reality', realitySettings: { serverName: 'www.microsoft.com', fingerprint: 'chrome', password: 'PBK', shortId: 'ab' } } }, { protocol: 'freedom', tag: 'direct' }] };
  const hy = { remarks: 'H', outbounds: [{ protocol: 'hysteria', tag: 'proxy', settings: { version: 2, address: 'h.example.com', port: 443 },
    streamSettings: { network: 'hysteria', security: 'tls', tlsSettings: { serverName: 'h.example.com', alpn: ['h3'] }, hysteriaSettings: { version: 2, auth: 'secret' } } }] };
  const { servers } = parseSubscriptionText(JSON.stringify([reality, hy]));
  assert.equal(servers[0].flow, 'xtls-rprx-vision');
  assert.deepEqual([servers[0].stream.network, servers[0].stream.security, servers[0].stream.reality.pbk, servers[0].stream.reality.sid], ['tcp', 'reality', 'PBK', 'ab']);
  assert.deepEqual([servers[1].protocol, servers[1].password, servers[1].sni, servers[1].alpn], ['hysteria2', 'secret', 'h.example.com', 'h3']);
  const sb = { outbounds: [{ type: 'hysteria2', tag: '🇫🇮 Хистерия', server: 'f.example.com', server_port: 443, password: 'p', tls: { enabled: true, server_name: 'f.example.com' } },
    { type: 'vless', tag: 'V', server: 'v.example.com', server_port: 443, uuid: 'u', tls: { enabled: true, server_name: 'v.example.com', reality: { enabled: true, public_key: 'K', short_id: '1' } } },
    { type: 'direct', tag: 'direct' }, { type: 'urltest', tag: 'auto', outbounds: ['V'] }] };
  const s2 = parseSubscriptionText(JSON.stringify(sb)).servers;
  assert.deepEqual(s2.map((x) => [x.name, x.protocol]), [['🇫🇮 Хистерия', 'hysteria2'], ['V', 'vless']]);
  assert.equal(s2[1].stream.security, 'reality');
  assert.throws(() => parseSubscriptionText('proxies:\n  - name: a'), /Clash/);
  assert.throws(() => parseSubscriptionText('{"oops":'), /повреждённый JSON/);
});

test('подписка с JSON: серверы добавляются, правила сохраняются профилем, но не включаются сами', async () => {
  const b = new Backend({ dataDir: await mkdtemp(path.join(os.tmpdir(), 'uc-js-')) });
  await b.init(); clearInterval(b.healthTimer);
  const orig = globalThis.fetch;
  globalThis.fetch = async () => new Response(RAW, { headers: { 'profile-title': 'example' } });
  try {
    await b.addSubscription('https://sub.example.com/x');
    const before = b.state.profile.name;
    assert.equal(b.state.servers.length, 6);
    assert.ok(b.publicState().servers.every((x) => x.json));
    assert.equal(b.state.profile.name, before, 'свой профиль пользователя не тронут');
    const p = b.state.profiles.find((x) => x.name === 'Подписка: example');
    assert.ok(p, 'профиль из подписки сохранён');
    assert.ok(p.profile.rules.direct.domains.includes('geosite:category-ru'));
    const sel = b.state.servers[3].id;
    b.state.selectedServerId = sel;
    await b.refreshSubscription(b.state.subscriptions[0].id);
    assert.equal(b.state.selectedServerId, sel, 'выбор сервера переживает обновление');
    assert.equal(b.state.profiles.filter((x) => x.name === 'Подписка: example').length, 1, 'профиль не дублируется');
  } finally { globalThis.fetch = orig; }
});
