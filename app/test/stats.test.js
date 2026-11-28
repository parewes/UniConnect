import test from 'node:test';
import assert from 'node:assert/strict';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import { promises as fs } from 'node:fs';
import { parseXrayStats, parseAccessLog, parseClash, outboundLabel, aggregate, StatsCollector, clashGet } from '../src/stats.js';
import { generateXrayConfig } from '../src/xray.js';
import { generateSingboxConfig } from '../src/singbox.js';
import { defaultProfile } from '../src/profile.js';

const servers = [{ id: 'a', name: 'A', protocol: 'vless', address: '1.2.3.4', port: 443, uuid: 'u', stream: { network: 'tcp', security: 'none' } }];

test('Xray: счётчики статистики → общий объём и разбивка VPN / напрямую', () => {
  const s = parseXrayStats({ stat: [
    { name: 'inbound>>>in-tun>>>traffic>>>uplink', value: '1000' }, { name: 'inbound>>>in-tun>>>traffic>>>downlink', value: '5000' },
    { name: 'inbound>>>in-socks>>>traffic>>>uplink', value: 10 }, { name: 'inbound>>>api-in>>>traffic>>>uplink', value: '999999' },
    { name: 'outbound>>>proxy>>>traffic>>>uplink', value: '700' }, { name: 'outbound>>>proxy>>>traffic>>>downlink', value: '4000' },
    { name: 'outbound>>>srv-x1>>>traffic>>>downlink', value: '100' },
    { name: 'outbound>>>direct>>>traffic>>>downlink', value: '900' }, { name: 'outbound>>>dns-out>>>traffic>>>uplink', value: '5' }, { name: 'мусор' },
  ] });
  assert.equal(s.up, 1010); assert.equal(s.down, 5000);
  assert.deepEqual(s.via, { up: 700, down: 4100 });
  assert.deepEqual(s.direct, { up: 0, down: 900 });
});

test('Xray: журнал доступа в старом и новом формате', () => {
  const rows = parseAccessLog([
    '2026/11/27 12:34:56.123456 from 127.0.0.1:55555 accepted tcp:www.google.com:443 [in-socks >> proxy]',
    '2026/11/27 12:34:57 127.0.0.1:55556 accepted udp:[2001:db8::1]:443 [in-tun -> direct] email: x',
    '2026/11/27 12:34:58 from tcp:10.0.0.2:50000 accepted tcp:1.1.1.1:53 [in-tun >> dns-out]',
    'мусор без структуры',
  ].join('\n'));
  assert.equal(rows.length, 3);
  assert.deepEqual(rows[0], { time: '12:34:56', source: '127.0.0.1:55555', network: 'tcp', host: 'www.google.com', port: 443, inbound: 'in-socks', outbound: 'proxy' });
  assert.equal(rows[1].host, '2001:db8::1'); assert.equal(rows[1].outbound, 'direct');
  assert.equal(rows[2].source, '10.0.0.2:50000');
});

test('sing-box: clash_api /connections и сводка по приложениям', () => {
  const c = parseClash({ uploadTotal: 100, downloadTotal: 900, memory: 1234, connections: [
    { id: '1', start: '2026-11-27T10:00:00Z', upload: 10, download: 50, chains: ['proxy'], rule: 'final', metadata: { network: 'tcp', type: 'tun', host: 'discord.com', destinationIP: '1.1.1.1', destinationPort: '443', process: 'Discord.exe' } },
    { id: '2', start: '2026-11-27T10:00:05Z', upload: 1, download: 2, chains: ['direct'], metadata: { network: 'udp', destinationIP: '9.9.9.9', destinationPort: 53, processPath: 'C:\\x\\chrome.exe' } },
    { id: '3', start: '2026-11-27T10:00:06Z', upload: 5, download: 5, chains: ['srv-abc12345'], metadata: { host: 'x.org', destinationPort: 80, process: 'Discord.exe' } },
  ] });
  assert.equal(c.up, 100); assert.equal(c.memory, 1234); assert.equal(c.list[0].port, 443); assert.equal(c.list[1].process, 'chrome.exe');
  const names = new Map([['abc12345', 'Финляндия']]);
  const agg = aggregate(c.list, names);
  assert.equal(agg.byProcess[0].name, 'Discord.exe'); assert.equal(agg.byProcess[0].count, 2);
  assert.deepEqual(agg.byProcess[0].outbounds.sort(), ['VPN', 'VPN · abc12345'.replace('abc12345', 'Финляндия')].sort());
  assert.equal(outboundLabel('direct'), 'Напрямую'); assert.equal(outboundLabel('srv-zzz'), 'VPN (другой сервер)'); assert.equal(outboundLabel(''), '—');
});

test('конфиги: API статистики, журнал в файл и обход VPN для Zapret', () => {
  const prof = defaultProfile();
  const settings = { api: { port: 10085, secret: 's3' }, accessLogFile: '/tmp/a.log', forceDirect: { domains: ['discord.com', 'full:x.example'], ips: ['149.154.160.0/20'] }, tun: { enabled: false } };
  const x = generateXrayConfig({ profile: prof, servers, selectedServerId: 'a', settings });
  assert.equal(x.config.log.access, '/tmp/a.log');
  assert.deepEqual(x.config.api, { tag: 'api', services: ['StatsService'] });
  assert.ok(x.config.inbounds.some((i) => i.tag === 'api-in' && i.listen === '127.0.0.1' && i.port === 10085));
  assert.deepEqual(x.config.routing.rules[0], { type: 'field', inboundTag: ['api-in'], outboundTag: 'api' });
  const dom = x.config.routing.rules.find((r) => r.domain?.includes('domain:discord.com'));
  assert.ok(dom && dom.outboundTag === 'direct' && dom.domain.includes('full:x.example'));
  assert.ok(x.config.routing.rules.some((r) => r.ip?.includes('149.154.160.0/20') && r.outboundTag === 'direct'));
  assert.equal(x.meta.apiPort, 10085);
  const plain = generateXrayConfig({ profile: prof, servers, selectedServerId: 'a', settings: { tun: { enabled: false } } });
  assert.equal(plain.config.api, undefined); assert.equal(plain.config.log.access, 'none'); assert.equal(plain.meta.apiPort, null);

  const sb = generateSingboxConfig({ profile: prof, servers, selectedServerId: 'a', settings: { ...settings, excludeAddresses: ['5.6.7.8/32'] } });
  assert.deepEqual(sb.config.experimental, { clash_api: { external_controller: '127.0.0.1:10085', secret: 's3' } });
  assert.equal(sb.config.route.find_process, true);
  const fd = sb.config.route.rules.find((r) => r.domain_suffix?.includes('discord.com'));
  assert.ok(fd && fd.outbound === 'direct' && fd.domain?.includes('x.example'));
  assert.ok(sb.config.route.rules.some((r) => r.ip_cidr?.includes('149.154.160.0/20') && r.outbound === 'direct'));
  assert.equal(sb.meta.apiPort, 10085);
  const tun = generateSingboxConfig({ profile: prof, servers, selectedServerId: 'a', settings: { excludeAddresses: ['5.6.7.8/32'] } });
  assert.ok(tun.config.inbounds.find((i) => i.type === 'tun').route_exclude_address.includes('5.6.7.8/32'));
  assert.equal(generateSingboxConfig({ profile: prof, servers, selectedServerId: 'a', settings: {} }).config.experimental, undefined);
});

async function fakeClash(handler) {
  const srv = http.createServer(handler);
  await new Promise((r) => srv.listen(0, '127.0.0.1', r));
  return { srv, port: srv.address().port };
}

test('сборщик sing-box: скорость по разнице счётчиков, авто-остановка без heartbeat', async () => {
  let n = 0;
  const { srv, port } = await fakeClash((req, res) => {
    assert.equal(req.headers.authorization, 'Bearer sec');
    n++;
    res.setHeader('content-type', 'application/json');
    res.end(JSON.stringify({ uploadTotal: 1000 * n, downloadTotal: 5000 * n, memory: 1, connections: [{ id: 'c1', start: new Date().toISOString(), upload: 1, download: 2, chains: ['proxy'], metadata: { host: 'a.com', destinationPort: 443, network: 'tcp', process: 'x.exe' } }] }));
  });
  const events = [];
  const col = new StatsCollector({ getInfo: () => ({ kind: 'singbox', apiPort: port, secret: 'sec', servers: new Map() }), emit: (n2, p) => events.push([n2, p]), interval: 50, ttl: 400 });
  try {
    col.watch();
    await new Promise((r) => setTimeout(r, 200));
    const speeds = events.filter(([, p]) => p && p.upSpeed > 0);
    assert.ok(speeds.length >= 1, JSON.stringify(events.slice(0, 3)));
    assert.ok(speeds[0][1].downSpeed > speeds[0][1].upSpeed);
    const c = col.connections();
    assert.equal(c.kind, 'singbox'); assert.equal(c.list[0].host, 'a.com'); assert.equal(c.byProcess[0].name, 'x.exe');
    await new Promise((r) => setTimeout(r, 500));
    assert.equal(col.timer, null, 'без heartbeat опрос остановился');
    assert.equal(col.connections().list.length, 0, 'устаревшие данные сброшены');
  } finally { srv.close(); }
  await assert.rejects(() => clashGet({ port, secret: '' }, '/connections', 300));
});

test('сборщик Xray: счётчики через statsquery и хвост журнала доступа', async () => {
  const dir = await fs.mkdtemp(path.join(os.tmpdir(), 'uni-st-'));
  const file = path.join(dir, 'access.log');
  await fs.writeFile(file, '2026/11/27 10:00:00 from 127.0.0.1:1 accepted tcp:a.com:443 [in-socks >> proxy]\n2026/11/27 10:00:01 from 127.0.0.1:2 accepted tcp:b.com:443 [in-socks >> direct]\nнедописанная стро');
  let q = 0;
  const xray = async () => { q++; return { stat: [{ name: 'inbound>>>in-socks>>>traffic>>>uplink', value: String(100 * q) }, { name: 'inbound>>>in-socks>>>traffic>>>downlink', value: String(1000 * q) }] }; };
  const col = new StatsCollector({ getInfo: () => ({ kind: 'xray', apiPort: 1, bin: 'xray', accessFile: file, servers: new Map() }), xray, interval: 1000, ttl: 5000 });
  col.until = Date.now() + 5000;
  await col.tick();
  await new Promise((r) => setTimeout(r, 30));
  const t = await col.tick();
  assert.equal(t.kind, 'xray'); assert.equal(t.up, 200); assert.ok(t.downSpeed > 0);
  let c = col.connections();
  assert.equal(c.total, 2); assert.equal(c.list[0].host, 'b.com'); assert.equal(c.list[0].outboundLabel, 'Напрямую');
  await fs.appendFile(file, 'ть\n2026/11/27 10:00:02 from 127.0.0.1:3 accepted udp:c.com:443 [in-tun >> proxy]\n');
  await col.tick();
  c = col.connections();
  assert.equal(c.total, 3, 'недописанная строка досчиталась, повторов нет');
  await fs.writeFile(file, '');
  await col.tick();
  assert.equal(col.connections().total, 3);
  const off = new StatsCollector({ getInfo: () => null, ttl: 1000 });
  off.until = Date.now() + 1000;
  assert.equal(await off.tick(), null);
  assert.equal(off.connections().kind, null);
});

test('проверочный вход всегда ведёт в туннель (не зависит от правил)', () => {
  const prof = defaultProfile();
  const settings = { probe: { port: 20555 }, tun: { enabled: false } };
  const x = generateXrayConfig({ profile: prof, servers, selectedServerId: 'a', settings });
  assert.ok(x.config.inbounds.some((i) => i.tag === 'in-probe' && i.protocol === 'http' && i.port === 20555 && i.listen === '127.0.0.1'));
  assert.deepEqual(x.config.routing.rules[0], { type: 'field', inboundTag: ['in-probe'], outboundTag: 'proxy' });
  assert.equal(x.meta.probePort, 20555);
  const sb = generateSingboxConfig({ profile: prof, servers, selectedServerId: 'a', settings });
  assert.ok(sb.config.inbounds.some((i) => i.tag === 'in-probe' && i.type === 'http' && i.listen_port === 20555));
  assert.deepEqual(sb.config.route.rules[0], { inbound: ['in-probe'], outbound: 'proxy' });
  assert.equal(sb.meta.probePort, 20555);
});
