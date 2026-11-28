import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { importIncyRouting } from '../src/profile.js';
import { parseServerLink } from '../src/links.js';
import { generateXrayConfig, TAGS } from '../src/xray.js';

// Фейковый сервер: настоящих ключей в тестах нет
const FAKE = 'vless://00000000-0000-4000-8000-000000000000@example.com:443?type=xhttp&security=reality&pbk=FAKEPUBKEY&sid=ab12&sni=www.example.com&fp=chrome&path=%2Fx&mode=auto#test';
const FAKE2 = 'trojan://secret@example.org:443?security=tls&sni=example.org#second';

const profile = importIncyRouting(readFileSync(new URL('../samples/rus-routing.txt', import.meta.url), 'utf8'));
const server = parseServerLink(FAKE);
const second = parseServerLink(FAKE2);

const apps = [
  { exe: 'VALORANT.exe', mode: 'direct' },
  { exe: 'Discord.exe', mode: 'vpn' },
  { exe: 'Telegram.exe', mode: 'proxy' },
  { exe: 'notepad.exe', mode: 'default' },
];

test('импорт профиля Incy: счётчики и порядок', () => {
  assert.equal(profile.name, 'Rus');
  assert.equal(profile.rules.direct.domains.length, 197);
  assert.equal(profile.rules.direct.ips.length, 24);
  assert.equal(profile.rules.block.domains.length, 87);
  assert.deepEqual(profile.routeOrder, ['block', 'direct', 'proxy']);
  assert.equal(profile.fakeDns, true);
  assert.equal(profile.remoteDns.type, 'DoU');
  assert.equal(profile.remoteDns.address, '77.88.8.8');
  assert.equal(profile.localDns.type, 'DoH');
  assert.ok(profile.rules.direct.ips.includes('geoip:ru'), 'geoip приведён к нижнему регистру');
});

test('сервер: vless + reality + xhttp', () => {
  const { config } = generateXrayConfig({ profile, servers: [server], selectedServerId: server.id, apps });
  const ob = config.outbounds[0];
  assert.equal(ob.tag, TAGS.proxy);
  assert.equal(ob.streamSettings.network, 'xhttp');
  assert.equal(ob.streamSettings.security, 'reality');
  assert.equal(ob.streamSettings.realitySettings.publicKey, 'FAKEPUBKEY');
});

test('порядок правил: DNS, исключения, приложения, блок, direct, финал', () => {
  const { config } = generateXrayConfig({ profile, servers: [server], selectedServerId: server.id, apps });
  const r = config.routing.rules;
  assert.equal(r[0].outboundTag, TAGS.dnsOut);
  const iApp = r.findIndex((x) => x.process?.includes('VALORANT.exe'));
  const iBlock = r.findIndex((x) => x.outboundTag === TAGS.block);
  const iDirect = r.findIndex((x) => x.domain?.includes('domain:ru'));
  assert.ok(iApp > 0 && iApp < iBlock && iBlock < iDirect, 'приложения раньше блока, блок раньше direct');
  assert.deepEqual(r.at(-1), { type: 'field', network: 'tcp,udp', outboundTag: TAGS.proxy });
});

test('три режима приложений', () => {
  const { config } = generateXrayConfig({ profile, servers: [server], selectedServerId: server.id, apps });
  const r = config.routing.rules;
  assert.equal(r.find((x) => x.process?.includes('VALORANT.exe')).outboundTag, TAGS.direct);
  assert.equal(r.find((x) => x.process?.includes('Discord.exe')).outboundTag, TAGS.proxy);
  const tg = r.filter((x) => x.process?.includes('Telegram.exe'));
  assert.equal(tg.length, 2);
  assert.deepEqual(tg[0].inboundTag, [TAGS.socks, TAGS.http]);
  assert.equal(tg[0].outboundTag, TAGS.proxy);
  assert.deepEqual(tg[1].inboundTag, [TAGS.tun]);
  assert.equal(tg[1].outboundTag, TAGS.direct);
  assert.ok(!r.some((x) => x.process?.includes('notepad.exe')), 'default не создаёт правил');
});

test('TUN + системный прокси одновременно', () => {
  const { config, meta } = generateXrayConfig({ profile, servers: [server], selectedServerId: server.id });
  assert.deepEqual(config.inbounds.map((i) => i.protocol), ['tun', 'socks', 'http']);
  assert.equal(meta.httpPort, 10809);
});

test('режимы по отдельности', () => {
  const only = (settings) => generateXrayConfig({ profile, servers: [server], selectedServerId: server.id, settings }).config.inbounds.map((i) => i.tag);
  assert.deepEqual(only({ systemProxy: { enabled: false } }), [TAGS.tun]);
  assert.deepEqual(only({ tun: { enabled: false } }), [TAGS.socks, TAGS.http]);
  assert.throws(() => only({ tun: { enabled: false }, systemProxy: { enabled: false } }));
});

test('FakeDNS: сервер в dns, destOverride, routeOnly выключен + предупреждение', () => {
  const { config, warnings } = generateXrayConfig({ profile, servers: [server], selectedServerId: server.id });
  assert.ok(config.fakedns.length >= 1);
  assert.ok(config.dns.servers.includes('fakedns'));
  const sn = config.inbounds[0].sniffing;
  assert.ok(sn.destOverride.includes('fakedns'));
  assert.equal(sn.routeOnly, false);
  assert.ok(warnings.some((w) => w.includes('FakeDNS')));
});

test('без FakeDNS снифинг только для маршрутов (по умолчанию)', () => {
  const p = { ...profile, fakeDns: false };
  const { config } = generateXrayConfig({ profile: p, servers: [server], selectedServerId: server.id });
  assert.equal(config.fakedns, undefined);
  assert.equal(config.inbounds[0].sniffing.routeOnly, true);
});

test('глобальный режим: без правил профиля, но приложения сохраняются', () => {
  const { config } = generateXrayConfig({ profile, servers: [server], selectedServerId: server.id, apps, settings: { mode: 'global' } });
  const r = config.routing.rules;
  assert.ok(!r.some((x) => x.outboundTag === TAGS.block));
  assert.ok(r.some((x) => x.process?.includes('VALORANT.exe')));
  assert.equal(r.at(-1).outboundTag, TAGS.proxy);
});

test('привязка сервера к geosite/домену', () => {
  const p = { ...profile, serverBindings: [{ match: ['geosite:openai', 'domain:example.com'], server: second.id }] };
  const { config } = generateXrayConfig({ profile: p, servers: [server, second], selectedServerId: server.id });
  assert.ok(config.outbounds.some((o) => o.tag === `srv-${second.id}` && o.protocol === 'trojan'));
  const r = config.routing.rules;
  const iBind = r.findIndex((x) => x.outboundTag === `srv-${second.id}`);
  const iDirect = r.findIndex((x) => x.domain?.includes('domain:ru'));
  assert.ok(iBind > -1 && iBind < iDirect, 'привязка раньше direct');
});

test('hysteria2 даёт предупреждение, а не ломает привязки', () => {
  const hy = parseServerLink('hysteria2://pass@example.net:443?sni=example.net#hy');
  const p = { ...profile, serverBindings: [{ match: ['domain:a.com'], server: hy.id }] };
  const { warnings } = generateXrayConfig({ profile: p, servers: [server, hy], selectedServerId: server.id });
  assert.ok(warnings.some((w) => w.includes('hysteria2')));
});

test('конфиг сериализуется в валидный JSON без undefined', () => {
  const { config } = generateXrayConfig({ profile, servers: [server], selectedServerId: server.id, apps });
  assert.doesNotThrow(() => JSON.parse(JSON.stringify(config)));
  assert.ok(!JSON.stringify(config).includes('undefined'));
});
