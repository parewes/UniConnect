// Несколько ядер: выбор ядра, мосты, WARP, конфиг sing-box.
import test from 'node:test';
import assert from 'node:assert/strict';
import { pickCore, chainOf, enginesFor } from '../src/cores.js';
import { generateSingboxConfig } from '../src/singbox.js';
import { generateXrayConfig } from '../src/xray.js';
import { defaultProfile, importIncyRouting } from '../src/profile.js';
import { parseServerLink } from '../src/links.js';
import { registerWarp, warpServerFrom, generateWgKeys } from '../src/warp.js';
import { readFile } from 'node:fs/promises';

const vless = (n, extra = '') => parseServerLink(`vless://00000000-0000-4000-8000-00000000000${n}@h${n}.example.com:443?security=reality&pbk=K&sid=ab&sni=x.com&type=tcp${extra}#V${n}`);
const xh = parseServerLink('vless://00000000-0000-4000-8000-000000000009@x.example.com:443?security=reality&pbk=K&sid=ab&sni=x.com&type=xhttp#XH');
const hy2 = parseServerLink('hysteria2://pass@hy.example.com:443?sni=hy.example.com&obfs=salamander&obfs-password=o#HY');
const tuic = parseServerLink('tuic://00000000-0000-4000-8000-0000000000aa:pw@t.example.com:443?sni=t.example.com&congestion_control=bbr#TU');
const warp = warpServerFrom({ id: 'd', token: 't', config: { client_id: 'AQID', peers: [{ public_key: 'PUB=' }], interface: { addresses: { v4: '172.16.0.2', v6: '2606:4700::1' } } } }, generateWgKeys(), '162.159.192.1:2408');
const map = (...l) => new Map(l.map((x) => [x.id, x]));
const settings = { mode: 'rules', tun: { enabled: true }, systemProxy: { enabled: true, socksPort: 10808, httpPort: 10809 } };

test('выбор ядра: Xray для xhttp, sing-box для hy2/tuic/WARP, в Авто берётся установленное', () => {
  const by = map(vless(1), xh, hy2, tuic, warp);
  assert.deepEqual(enginesFor(vless(1), by), ['xray', 'singbox']);
  assert.deepEqual(enginesFor(xh, by), ['xray']);
  assert.deepEqual(enginesFor(hy2, by), ['singbox']);
  assert.deepEqual(enginesFor(tuic, by), ['singbox']);
  assert.deepEqual(enginesFor(warp, by), ['xray', 'singbox']);
  assert.equal(pickCore(vless(1), by, 'auto', { xray: true, singbox: true }), 'xray');
  assert.equal(pickCore(vless(1), by, 'auto', { xray: false, singbox: true }), 'singbox');
  assert.equal(pickCore(hy2, by, 'auto', { xray: true, singbox: true }), 'singbox');
  assert.throws(() => pickCore(hy2, by, 'auto', { xray: true, singbox: false }), /нужно ядро sing-box/);
  assert.throws(() => pickCore(hy2, by, 'xray', { xray: true, singbox: true }), /не поддерживается в Xray/);
  assert.throws(() => pickCore(xh, by, 'singbox', { xray: true, singbox: true }), /XHTTP/);
});

test('мосты: цепочка, кольцо, WARP за мостом только в sing-box', () => {
  const a = vless(1), b = vless(2), c = vless(3);
  a.via = b.id; b.via = c.id;
  assert.deepEqual(chainOf(a, map(a, b, c)).map((x) => x.name), ['V1', 'V2', 'V3']);
  c.via = a.id;
  assert.throws(() => chainOf(a, map(a, b, c)), /кольцо/);
  delete c.via;
  const w = { ...warp, via: b.id };
  assert.deepEqual(enginesFor(w, map(w, b, c)), ['singbox']);
  const lost = { ...vless(4), via: 'nope' };
  assert.throws(() => chainOf(lost, map(lost)), /не найден/);
});

test('sing-box: конфиг для VLESS+Reality с мостом, TUN, прокси, DNS нового формата', () => {
  const a = vless(1), b = parseServerLink('trojan://pw@br.example.com:443?sni=br.example.com#BR');
  a.via = b.id;
  const { config, warnings } = generateSingboxConfig({ profile: defaultProfile(), servers: [a, b], selectedServerId: a.id, settings });
  const proxy = config.outbounds.find((o) => o.tag === 'proxy');
  assert.equal(proxy.type, 'vless');
  assert.equal(proxy.detour, 'proxy-via1', 'выходной сервер ходит через мост');
  assert.equal(proxy.tls.reality.public_key, 'K');
  assert.equal(config.outbounds.find((o) => o.tag === 'proxy-via1').type, 'trojan');
  assert.deepEqual(config.inbounds.map((i) => i.type), ['tun', 'socks', 'http']);
  assert.equal(config.route.rules[0].action, 'sniff');
  assert.deepEqual(config.route.rules[1], { protocol: 'dns', action: 'hijack-dns' });
  assert.equal(config.route.final, 'proxy');
  assert.ok(config.dns.servers.every((s) => s.type), 'у всех DNS-серверов есть type (формат 1.12+)');
  assert.equal(config.dns.servers.find((s) => s.tag === 'dns-remote').detour, 'proxy');
  assert.ok(!JSON.stringify(config).includes('undefined'));
  assert.ok(!warnings.some((w) => /wintun/i.test(w)), 'про wintun больше не предупреждаем: драйвер ставит установщик');
});

test('sing-box: Hysteria2, TUIC и WARP как endpoint', () => {
  for (const srv of [hy2, tuic]) {
    const { config } = generateSingboxConfig({ profile: defaultProfile(), servers: [srv], selectedServerId: srv.id, settings });
    assert.equal(config.outbounds[0].type, srv.protocol);
  }
  const h = generateSingboxConfig({ profile: defaultProfile(), servers: [hy2], selectedServerId: hy2.id, settings }).config.outbounds[0];
  assert.deepEqual(h.obfs, { type: 'salamander', password: 'o' });
  const { config } = generateSingboxConfig({ profile: defaultProfile(), servers: [warp], selectedServerId: warp.id, settings });
  const ep = config.endpoints[0];
  assert.equal(ep.type, 'wireguard'); assert.equal(ep.tag, 'proxy');
  assert.deepEqual(ep.peers[0].reserved, [1, 2, 3]);
  assert.equal(ep.peers[0].address, '162.159.192.1');
  assert.ok(ep.address.includes('172.16.0.2/32'));
  assert.ok(!config.outbounds.some((o) => o.tag === 'proxy'), 'WARP не дублируется как outbound');
});

test('sing-box: профиль incy → наборы правил, resolve перед IP-правилами, недоступные наборы пропускаются', async () => {
  const profile = importIncyRouting(await readFile(new URL('../samples/rus-routing.txt', import.meta.url), 'utf8'));
  const a = vless(1);
  const g = generateSingboxConfig({ profile, servers: [a], selectedServerId: a.id, settings, ruleSetDir: '/rs' });
  assert.ok(g.ruleSets.length > 0, 'geosite/geoip превратились в наборы правил');
  const defs = g.config.route.rule_set;
  assert.ok(defs.every((d) => d.type === 'local' && d.format === 'binary' && d.path.startsWith('/rs')));
  const iResolve = g.config.route.rules.findIndex((r) => r.action === 'resolve');
  const iGeoip = g.config.route.rules.findIndex((r) => r.rule_set?.some((t) => t.startsWith('geoip-')));
  if (iGeoip >= 0) assert.ok(iResolve >= 0 && iResolve < iGeoip, 'resolve стоит до IP-правил');
  const none = generateSingboxConfig({ profile, servers: [a], selectedServerId: a.id, settings, availableRuleSets: new Set() });
  assert.equal(none.ruleSets.length, 0);
  assert.ok(none.warnings.some((w) => /недоступен/.test(w)));
  assert.ok(!JSON.stringify(none.config.route.rules).includes('rule_set'));
});

test('sing-box: приложения (имя процесса без учёта регистра) и режим «Глобально»', () => {
  const a = vless(1);
  const apps = [{ exe: 'a.exe', mode: 'direct' }, { exe: 'b.exe', mode: 'vpn' }, { exe: 'c.exe', mode: 'proxy' }];
  const { config } = generateSingboxConfig({ profile: defaultProfile(), servers: [a], selectedServerId: a.id, apps, settings: { ...settings, mode: 'global' } });
  const pr = config.route.rules.filter((r) => r.process_path_regex);
  assert.deepEqual(pr.map((r) => r.outbound), ['direct', 'proxy', 'proxy', 'direct']);
  assert.equal(config.route.final, 'proxy');
});

test('Xray: мост через dialerProxy и WARP как wireguard-outbound', () => {
  const a = vless(1), b = vless(2);
  a.via = b.id;
  const { config } = generateXrayConfig({ profile: defaultProfile(), servers: [a, b], selectedServerId: a.id, settings });
  assert.equal(config.outbounds[0].streamSettings.sockopt.dialerProxy, 'proxy-via1');
  assert.equal(config.outbounds[1].tag, 'proxy-via1');
  const w = generateXrayConfig({ profile: defaultProfile(), servers: [warp], selectedServerId: warp.id, settings }).config.outbounds[0];
  assert.equal(w.protocol, 'wireguard');
  assert.deepEqual(w.settings.reserved, [1, 2, 3]);
  assert.equal(w.settings.peers[0].endpoint, '162.159.192.1:2408');
  assert.throws(() => generateXrayConfig({ profile: defaultProfile(), servers: [hy2], selectedServerId: hy2.id, settings }), /не получится запустить в Xray/);
});

test('WARP: регистрация перебирает версии API и собирает сервер', async () => {
  const calls = [];
  const fake = async (url, opts) => {
    calls.push(url);
    if (calls.length === 1) return { ok: false, status: 403 };
    const body = JSON.parse(opts.body);
    assert.equal(Buffer.from(body.key, 'base64').length, 32, 'уходит только публичный ключ');
    return { ok: true, json: async () => ({ id: 'dev', token: 'tok', config: { client_id: 'AQID', peers: [{ public_key: 'PUB=' }], interface: { addresses: { v4: '172.16.0.2', v6: 'fd00::2' } } } }) };
  };
  const srv = await registerWarp('162.159.193.1:2408', fake);
  assert.equal(calls.length, 2);
  assert.equal(srv.protocol, 'wireguard'); assert.equal(srv.address, '162.159.193.1');
  assert.deepEqual(srv.reserved, [1, 2, 3]);
  assert.equal(Buffer.from(srv.privateKey, 'base64').length, 32);
  await assert.rejects(registerWarp('1.1.1.1:2408', async () => ({ ok: false, status: 500 })), /Не удалось зарегистрировать WARP/);
});

test('sing-box для веб-панели: «proxy» — группа со всеми серверами по именам, выбранный по умолчанию', () => {
  const a = vless(1), b = parseServerLink('trojan://pw@b.example.com:443?sni=b.example.com#🇫🇮 Финляндия');
  const xh = parseServerLink('vless://00000000-0000-4000-8000-000000000009@x.example.com:443?security=reality&pbk=K&sid=ab&sni=x.com&type=xhttp#XH');
  const { config } = generateSingboxConfig({ profile: defaultProfile(), servers: [a, b, xh], selectedServerId: a.id, settings: { ...settings, api: { port: 9090, secret: 's' } } });
  const sel = config.outbounds.find((o) => o.tag === 'proxy');
  assert.equal(sel.type, 'selector');
  assert.deepEqual(sel.outbounds, [a.name, '🇫🇮 Финляндия'], 'XHTTP sing-box не умеет — в группу не попадает');
  assert.equal(sel.default, a.name);
  assert.ok(config.outbounds.some((o) => o.tag === '🇫🇮 Финляндия' && o.type === 'trojan'));
  const plain = generateSingboxConfig({ profile: defaultProfile(), servers: [a, b], selectedServerId: a.id, settings }).config;
  assert.equal(plain.outbounds.find((o) => o.tag === 'proxy').type, 'vless', 'без панели — как раньше');
});

test('своё ядро UniConnect Core: выбирается первым, XHTTP и «авто» — встроенным Xray, остальное — как sing-box', async () => {
  const { pickCore, setUniAvailable, enginesFor } = await import('../src/cores.js');
  const xh = parseServerLink('vless://00000000-0000-4000-8000-000000000009@x.example.com:443?security=reality&pbk=K&sid=ab&sni=x.com&type=xhttp#XH');
  const hy = parseServerLink('hysteria2://pw@c.example.com:443?sni=c.example.com#Hy');
  const byId = new Map([xh, hy].map((x) => [x.id, x]));
  const all = { xray: true, singbox: true, uni: true };
  assert.equal(pickCore(xh, byId, 'auto', all), 'uni');
  assert.equal(pickCore(hy, byId, 'auto', all), 'uni');
  assert.equal(pickCore(xh, byId, 'auto', { xray: true, singbox: true }), 'xray', 'без своего ядра — как раньше');
  assert.equal(pickCore(xh, byId, 'xray', all), 'xray', 'явный выбор ядра уважается');
  setUniAvailable(false); assert.ok(!enginesFor(xh, byId).includes('uni'));
  setUniAvailable(true); assert.ok(enginesFor(xh, byId).includes('uni')); setUniAvailable(false);
  const { config } = generateSingboxConfig({ profile: defaultProfile(), servers: [xh, hy], selectedServerId: xh.id, settings: { ...settings, api: { port: 9090, secret: 's' } }, uni: true });
  const node = config.outbounds.find((o) => o.tag === xh.name);
  assert.equal(node.type, 'xray');
  assert.equal(node.outbounds[0].streamSettings.network, 'xhttp');
  assert.equal(config.outbounds.find((o) => o.tag === hy.name).type, 'hysteria2', 'Hysteria2 — сам sing-box');
  assert.deepEqual(config.outbounds.find((o) => o.tag === 'proxy').outbounds, [xh.name, hy.name], 'в панели видны оба');
  assert.deepEqual(config.dns.rules[0], { domain: ['x.example.com', 'c.example.com'], server: 'dns-local' }, 'адреса серверов — напрямую');
});
