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

test('JSON-подписка Xray: серверы с именами из remarks, «АВТО» с балансировщиком — один сервер, как в INCY', () => {
  const { servers, skipped, routing } = parseSubscriptionText(RAW);
  assert.equal(skipped, 0);
  assert.deepEqual(servers.map((x) => x.name), ['🇧🇪 Бельгия [FAST]', '🇦🇱 Албания', '🇵🇼 АВТО']);
  const s = servers[0];
  assert.equal(s.protocol, 'vless');
  assert.equal(s.address, '203.0.113.1');
  assert.equal(s.port, 443);
  assert.equal(s.uuid, '11111111-2222-4333-8444-555555555555');
  assert.equal(s.json, true);
  assert.equal(s.stream.xray.network, 'xhttp', 'исходные streamSettings сохраняются для Xray');
  assert.deepEqual({ ...s.stream, reality: undefined, xray: undefined, authority: undefined }, { authority: undefined, xray: undefined, network: 'xhttp', security: 'tls', sni: 'sni.example.com', fp: 'safari', alpn: 'h2', allowInsecure: false, reality: undefined, path: '', host: '', mode: 'auto', serviceName: '' });
  assert.equal(servers[1].port, 8443);
  assert.equal(new Set(servers.map((x) => x.id)).size, 3, 'id не повторяются');
  assert.deepEqual({ count: servers[2].group.count, strategy: servers[2].group.strategy }, { count: 4, strategy: 'leastLoad' });
  assert.deepEqual(parseSubscriptionText(RAW).servers.map((x) => x.id), servers.map((x) => x.id), 'id стабильны между обновлениями');
  // правила: российское напрямую, YouTube/Google через VPN, остальное через VPN
  assert.ok(routing.rules.direct.domains.includes('geosite:category-ru'));
  assert.ok(routing.rules.direct.ips.includes('geoip:ru'));
  assert.ok(routing.rules.proxy.domains.includes('geosite:youtube'));
  assert.equal(routing.globalProxy, true);
});

test('«АВТО» запускается балансировщиком Xray: все узлы, наблюдатель, правила через balancerTag, без выхода «напрямую» при отказе', () => {
  const { servers } = parseJsonSubscription(RAW);
  const auto = servers.find((x) => x.group);
  const { config, warnings } = generateXrayConfig({ profile: defaultProfile(), servers, selectedServerId: auto.id, apps: [], settings: { socksPort: 10808, httpPort: 10809, tun: { enabled: true, name: 'tun_uniconnect2' } } });
  const nodes = config.outbounds.filter((o) => o.tag.startsWith('proxy-g-'));
  assert.deepEqual(nodes.map((o) => o.tag), ['proxy-g-proxy', 'proxy-g-proxy-2', 'proxy-g-proxy-3', 'proxy-g-proxy-4']);
  assert.ok(!config.outbounds.some((o) => o.tag === 'proxy'), 'отдельного «proxy» нет: им стал балансировщик');
  // fallbackTag — первый узел группы: при отказе всех трафик остаётся в VPN, а не уходит напрямую
  assert.deepEqual(config.routing.balancers, [{ tag: 'proxy', selector: ['proxy-g-proxy'], fallbackTag: 'proxy-g-proxy', strategy: { settings: { maxRTT: '1s', baselines: ['1s'], expected: 2, tolerance: 0.01 }, type: 'leastLoad' } }]);
  assert.deepEqual(config.burstObservatory.subjectSelector, ['proxy-g-proxy']);
  assert.ok(!config.routing.rules.some((r) => r.outboundTag === 'proxy'), 'на балансировщик правила ссылаются balancerTag');
  assert.ok(config.routing.rules.some((r) => r.balancerTag === 'proxy' && r.network === 'tcp,udp'), '«всё остальное» — в автовыбор');
  assert.equal(config.inbounds.find((i) => i.protocol === 'tun').settings?.name ?? config.inbounds.find((i) => i.protocol === 'tun').name, 'tun_uniconnect2');
  assert.ok(warnings.some((w) => w.startsWith('Автовыбор')));
  // leastPing → обычный observatory
  const lp = structuredClone(auto); lp.group.xray.balancer.strategy = { type: 'leastPing' };
  const c2 = generateXrayConfig({ profile: defaultProfile(), servers: [lp], selectedServerId: lp.id, apps: [], settings: {} }).config;
  assert.deepEqual(c2.observatory.subjectSelector, ['proxy-g-proxy']);
  assert.equal(c2.burstObservatory, undefined);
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
  assert.deepEqual(parseSubscriptionText('proxies:\n  - name: a').servers, [], 'Clash без серверов: пустой список, без падения');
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
    assert.equal(b.state.servers.length, 3);
    assert.equal(b.publicState().servers[2].group.count, 4, 'автовыбор виден в списке');
    assert.ok(b.publicState().servers.every((x) => x.json));
    assert.equal(b.state.profile.name, before, 'свой профиль пользователя не тронут');
    const p = b.state.profiles.find((x) => x.name === 'Подписка: example');
    assert.ok(p, 'профиль из подписки сохранён');
    assert.ok(p.profile.rules.direct.domains.includes('geosite:category-ru'));
    const sel = b.state.servers[2].id;
    b.state.selectedServerId = sel;
    await b.refreshSubscription(b.state.subscriptions[0].id);
    assert.equal(b.state.selectedServerId, sel, 'выбор сервера переживает обновление');
    assert.equal(b.state.profiles.filter((x) => x.name === 'Подписка: example').length, 1, 'профиль не дублируется');
  } finally { globalThis.fetch = orig; }
});
