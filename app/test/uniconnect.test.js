// Тесты UniConnect: защита подписок, пинг, LAN, откат при падении ядра, разбор ping.
import test from 'node:test';
import assert from 'node:assert/strict';
import http from 'node:http';
import net from 'node:net';
import { mkdtemp, writeFile, chmod, mkdir } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { Backend } from '../src/backend.js';
import { generateXrayConfig } from '../src/xray.js';
import { generateSingboxConfig } from '../src/singbox.js';
import { defaultProfile } from '../src/profile.js';
import { parseServerLink } from '../src/links.js';
import { requestViaProxy, parsePingOutput, freePort } from '../src/netutil.js';

const L = (n, host = 'a.example.com', port = 443) => `vless://00000000-0000-4000-8000-00000000000${n}@${host}:${port}?type=ws&security=tls#S${n}`;
const mk = async () => { const dir = await mkdtemp(path.join(os.tmpdir(), 'uc-')); const b = new Backend({ dataDir: dir, runtimeDir: path.join(dir, 'rt') }); await b.init(); return { b, dir }; };

test('серверы подписки нельзя удалять по одному, ручные можно', async () => {
  const { b } = await mk();
  await b.addLinks(L(1) + '\n' + L(2, 'b.example.com'));
  const [x, y] = b.state.servers;
  x.subId = 's1';
  b.state.subscriptions.push({ id: 's1', name: 'Sub', url: 'https://x', updatedAt: 0, userinfo: null });
  await assert.rejects(() => b.removeServer(x.id), /нельзя удалять по одному/);
  assert.equal(b.publicState().servers.find((s) => s.id === x.id).locked, true);
  await b.removeServer(y.id);
  assert.equal(b.state.servers.length, 1);
  await b.removeSubscription('s1');
  assert.equal(b.state.servers.length, 0, 'подписка удаляется целиком вместе с серверами');
  b.shutdown();
});

test('пинг: TCP до живого и мёртвого сервера, проверка идёт по подписке целиком', async () => {
  const { b } = await mk();
  const srv = net.createServer((s) => s.end()).listen(0, '127.0.0.1');
  await new Promise((r) => srv.once('listening', r));
  const dead = await freePort(30000);
  await b.addLinks(L(1, '127.0.0.1', srv.address().port) + '\n' + L(2, '127.0.0.1', dead));
  b.state.servers[0].subId = 's1'; b.state.servers[1].subId = 's2';
  const r = await b.pingServers('s1');
  assert.deepEqual(r, { total: 1, ok: 1 });
  assert.ok(b.pings[b.state.servers[0].id] >= 1);
  assert.equal(b.pings[b.state.servers[1].id], undefined, 'другая подписка не трогается');
  await b.pingServers('all');
  assert.equal(b.pings[b.state.servers[1].id], null);
  await assert.rejects(() => b.pingServers('nope'), /Нет серверов/);
  srv.close(); b.shutdown();
});

test('настройки пинга нормализуются, тестовый URL проверяется', async () => {
  const { b } = await mk();
  await b.setSettings({ ping: { method: 'bogus', timeout: 999999, attempts: 99, display: 'zzz' } });
  const p = b.state.settings.ping;
  assert.deepEqual([p.method, p.timeout, p.attempts, p.display], ['uni', 15000, 5, 'both']);
  await b.setSettings({ ping: { method: 'http' } }); // старое название → HEAD
  assert.equal(b.state.settings.ping.method, 'head');
  await b.addLinks(L(1));
  await assert.rejects(() => b.pingServers('all', { method: 'get', url: 'ftp://x' }), /http/);
  b.shutdown();
});

test('requestViaProxy: обычный HTTP-запрос через прокси', async () => {
  const proxy = http.createServer((req, res) => { res.writeHead(204); res.end(); }).listen(0, '127.0.0.1');
  await new Promise((r) => proxy.once('listening', r));
  const r = await requestViaProxy({ proxyPort: proxy.address().port, url: 'http://cp.cloudflare.com/generate_204' });
  assert.equal(r.status, 204);
  assert.ok(r.ms >= 0);
  proxy.close();
});

test('разбор ping: Windows (рус/англ) и Linux', () => {
  assert.equal(parsePingOutput('Reply from 1.1.1.1: bytes=32 time=12ms TTL=57'), 12);
  assert.equal(parsePingOutput('Ответ от 1.1.1.1: число байт=32 время<1мс TTL=57'), 1);
  assert.equal(parsePingOutput('64 bytes from x: icmp_seq=1 ttl=57 time=11.4 ms'), 11);
  assert.equal(parsePingOutput('Превышен интервал ожидания'), null);
});

test('LAN: прокси слушает 0.0.0.0, иначе только 127.0.0.1', () => {
  const srv = parseServerLink(L(1));
  const base = { profile: defaultProfile(), servers: [srv], selectedServerId: srv.id };
  for (const gen of [generateXrayConfig, generateSingboxConfig]) {
    const lan = gen({ ...base, settings: { tun: { enabled: false }, systemProxy: { enabled: true, listen: '0.0.0.0' } } }).config;
    const loc = gen({ ...base, settings: { tun: { enabled: false } } }).config;
    const listens = (c) => c.inbounds.map((i) => i.listen);
    assert.deepEqual(listens(lan), ['0.0.0.0', '0.0.0.0']);
    assert.deepEqual(listens(loc), ['127.0.0.1', '127.0.0.1']);
  }
});

test('падение ядра с TUN: откат на системный прокси, подключение остаётся', { skip: process.platform === 'win32' }, async () => {
  const { b, dir } = await mk();
  const rt = path.join(dir, 'rt'); await mkdir(rt, { recursive: true });
  // «ядро»: version/-test отвечают, run с tun-входом сразу падает с кодом -1 (255), без tun живёт
  await writeFile(path.join(rt, 'xray'), `#!/usr/bin/env node
const fs = require('fs'); const a = process.argv.slice(2);
if (a[0] === 'version') { console.log('Xray 99.0.0 (fake)'); process.exit(0); }
if (a.includes('-test')) process.exit(0);
const cfg = JSON.parse(fs.readFileSync(a[a.indexOf('-c') + 1], 'utf8'));
if (cfg.inbounds.some((i) => i.protocol === 'tun')) { console.error('failed to start tun'); process.exit(255); }
setInterval(() => {}, 1000);
`);
  await chmod(path.join(rt, 'xray'), 0o755);
  await writeFile(path.join(rt, 'wintun.dll'), '');
  await b.addLinks(L(1));
  b.admin = true; b.state.settings.tun = true;
  // имитируем права администратора, чтобы лестница попыток начиналась с TUN
  const sys = await import('../src/sysproxy.js'); void sys;
  b.core.status = (orig => async function () { return { ...(await orig.call(this)), wintun: true }; })(b.core.status);
  const origAdmin = Object.getOwnPropertyDescriptor(process, 'getuid');
  process.getuid = () => 0;
  try {
    await b.connect();
  } finally { if (origAdmin) Object.defineProperty(process, 'getuid', origAdmin); }
  assert.equal(b.status.state, 'on');
  assert.equal(b.status.tun, false, 'TUN отключён после падения');
  assert.equal(b.tunBroken, true);
  assert.ok(b.logs.some((l) => /TUN не запустился/.test(l)));
  await b.disconnect();
  assert.equal(b.status.state, 'off', 'обычная остановка не считается падением');
  b.shutdown();
});

test('AmneziaWG: разбор конфига, вычитание моста из AllowedIPs, конфиг ретранслятора', async () => {
  const { parseWgConf, buildAwgConf, ipv4Complement, generateAwgRelayConfig } = await import('../src/awg.js');
  const conf = '# мой awg\n[Interface]\nPrivateKey = AAAA=\nAddress = 10.8.0.2/32\nJc = 4\nJmin = 40\nJmax = 70\nS1 = 0\nS2 = 0\nH1 = 1\nH2 = 2\nH3 = 3\nH4 = 4\n[Peer]\nPublicKey = BBBB=\nEndpoint = awg.example.com:51820\nAllowedIPs = 0.0.0.0/0\n';
  const s = parseWgConf(conf);
  assert.equal(s.protocol, 'amneziawg'); assert.equal(s.name, 'мой awg'); assert.equal(s.awg.Jmax, '70'); assert.equal(s.port, 51820);
  assert.equal(parseWgConf(conf.replace(/^(Jc|Jmin|Jmax|S1|S2|H1|H2|H3|H4).*\n/gm, '')).protocol, 'wireguard');
  assert.throws(() => parseWgConf('[Interface]\nAddress=1.1.1.1'), /PrivateKey/);
  // 0.0.0.0/0 без одного адреса: ни один блок его не покрывает, остальное адресное пространство покрыто
  const parts = ipv4Complement(['203.0.113.7']);
  const cov = (ip) => parts.some((c) => { const [n, l] = c.split('/'); const f = (x) => x.split('.').reduce((a, v) => a * 256 + +v, 0); const size = 2 ** (32 - +l); return Math.floor(f(ip) / size) === Math.floor(f(n) / size); });
  assert.equal(cov('203.0.113.7'), false); assert.equal(cov('203.0.113.8'), true); assert.equal(cov('8.8.8.8'), true);
  const out = buildAwgConf(s, { endpoint: '127.0.0.1:20000', allowedIps: parts });
  assert.match(out, /Jc = 4/); assert.match(out, /Endpoint = 127\.0\.0\.1:20000/);
  // ретранслятор: UDP до сервера AWG через мост
  const bridge = parseServerLink(L(5, 'bridge.example.com'));
  s.via = bridge.id;
  const relay = generateAwgRelayConfig(s, new Map([[s.id, s], [bridge.id, bridge]]), 20001);
  const dk = relay.config.inbounds[0];
  assert.deepEqual([dk.protocol, dk.port, dk.settings.address, dk.settings.network], ['dokodemo-door', 20001, 'awg.example.com', 'udp']);
  assert.equal(relay.config.routing.rules[0].outboundTag, 'proxy');
  assert.deepEqual(relay.bridgeHosts, ['bridge.example.com']);
});

test('импорт конфига .conf через addLinks и защита сервера AWG от чужих ядер', async () => {
  const { b } = await mk();
  const r = await b.addLinks('[Interface]\nPrivateKey = A=\nAddress = 10.0.0.2/32\nJc = 3\n[Peer]\nPublicKey = B=\nEndpoint = 1.2.3.4:51820\n');
  assert.equal(r.kind, 'amneziawg');
  const srv = b.publicState().servers[0];
  assert.deepEqual(srv.engines, ['awg']);
  assert.equal(srv.udp, true);
  b.shutdown();
});

test('обновление подписки сохраняет мосты и привязки приложений', async () => {
  const { b } = await mk();
  const text = [L(1, 'a.example.com'), L(2, 'b.example.com')].join('\n');
  const web = http.createServer((q, r) => { r.end(text); }).listen(0, '127.0.0.1');
  await new Promise((r) => web.once('listening', r));
  await b.addSubscription(`http://127.0.0.1:${web.address().port}/sub`, 'S');
  const [x, y] = b.state.servers;
  await b.setVia(x.id, y.id);
  await b.setApps([{ exe: 'a.exe', mode: 'vpn', server: x.id }]);
  await b.refreshSubscription(b.state.subscriptions[0].id);
  const nx = b.state.servers.find((s) => s.id === x.id);
  assert.equal(nx.via, y.id, 'мост пережил обновление');
  assert.equal(b.state.apps[0].server, x.id);
  // сервер пропал из подписки → мост на него убирается, а не ломает подключение
  const web2 = text.split('\n')[0];
  web.removeAllListeners('request'); web.on('request', (q, r) => r.end(web2));
  await b.refreshSubscription(b.state.subscriptions[0].id);
  assert.equal(b.state.servers.find((s) => s.id === x.id).via, undefined);
  web.close(); b.shutdown();
});

test('генератор Xray: DNS серверов мимо VPN, без access-лога, Tailscale напрямую, свой сервер для приложения', () => {
  const a = parseServerLink(L(1, 'main.example.com')); const c = parseServerLink(L(2, 'second.example.com'));
  const out = generateXrayConfig({ profile: defaultProfile(), servers: [a, c], selectedServerId: a.id,
    apps: [{ exe: 'game.exe', mode: 'vpn', serverId: c.id }], settings: { tun: { enabled: false } }, resolved: { 'main.example.com': ['1.2.3.4'] } }).config;
  assert.equal(out.log.access, 'none');
  assert.deepEqual(out.dns.hosts['main.example.com'], ['1.2.3.4']);
  const boot = out.dns.servers.find((d) => d.domains?.includes('full:main.example.com'));
  assert.ok(boot && boot.skipFallback, 'адрес сервера резолвится локальным DNS');
  assert.ok(out.routing.rules.some((r) => r.ip?.includes('100.64.0.0/10') && r.outboundTag === 'direct'), 'Tailscale мимо VPN');
  const appRule = out.routing.rules.find((r) => r.process?.includes('game.exe'));
  assert.equal(appRule.outboundTag, `srv-${c.id}`);
  assert.ok(out.outbounds.some((o) => o.tag === `srv-${c.id}`));
  assert.ok(out.outbounds.find((o) => o.tag === 'direct').streamSettings.sockopt.domainStrategy, 'domainStrategy в sockopt');
  const bound = generateXrayConfig({ profile: defaultProfile(), servers: [a], selectedServerId: a.id, settings: { tun: { enabled: false } }, bindAddress: '192.168.1.5' }).config;
  assert.equal(bound.outbounds.find((o) => o.tag === 'proxy').sendThrough, '192.168.1.5');
});

test('генератор sing-box: свой сервер для приложения', () => {
  const a = parseServerLink(L(1, 'main.example.com')); const c = parseServerLink(L(2, 'second.example.com'));
  const out = generateSingboxConfig({ profile: defaultProfile(), servers: [a, c], selectedServerId: a.id,
    apps: [{ exe: 'game.exe', mode: 'vpn', serverId: c.id }], settings: { tun: { enabled: false } } }).config;
  const rule = out.route.rules.find((r) => r.process_path_regex?.[0].includes('game\\.exe'));
  assert.equal(rule.outbound, `srv-${c.id}`);
  assert.ok(out.outbounds.some((o) => o.tag === `srv-${c.id}`));
});

test('TCP-пинг с привязкой к локальному адресу и разбор физических адаптеров', async () => {
  const { tcpPing } = await import('../src/ping.js');
  const srv = net.createServer((s) => s.end()).listen(0, '127.0.0.1');
  await new Promise((r) => srv.once('listening', r));
  assert.ok(await tcpPing('127.0.0.1', srv.address().port, 2000, '127.0.0.1') >= 1);
  srv.close();
  const { physicalInterfaces } = await import('../src/netutil.js');
  assert.ok(Array.isArray(physicalInterfaces()));
});
