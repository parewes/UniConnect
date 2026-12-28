// Эталон для сверки Go с JS: node gen-fixtures.mjs > fixtures.json (запускать из корня репозитория UniConnect)
import { deflateSync } from 'node:zlib';
import { parseServerLink } from '../../../app/src/links.js';
import { parseSubscriptionText, parseUserInfo, decodeMaybeBase64 } from '../../../app/src/subscription.js';
import { parseWgConf, ipv4Complement, buildAwgConf } from '../../../app/src/awg.js';
import { parseOvpn, parseTelegramProxy, telegramLinkFor } from '../../../app/src/clash.js';
import { generateSingboxConfig } from '../../../app/src/singbox.js';
import { generateXrayConfig } from '../../../app/src/xray.js';
import { makePreset, presetInfo, normalizeProfile } from '../../../app/src/presets.js';
import { defaultProfile, importIncyRouting } from '../../../app/src/profile.js';
import { activeRuleSets, ruleSetCatalog, RULE_SET_GROUPS } from '../../../app/src/rulesets.js';
import { pickCore, whyNot, enginesFor, setUniAvailable } from '../../../app/src/cores.js';

const U = '11111111-2222-3333-4444-555555555555';
const b64 = (s) => Buffer.from(s).toString('base64');
const vm = (j) => 'vmess://' + b64(JSON.stringify(j));
const awgConf = `[Interface]\nPrivateKey = cHJpdmtleXByaXZrZXlwcml2a2V5cHJpdmtleXByaXY=\nAddress = 10.8.1.2/32, fd00::2/128\nDNS = 1.1.1.1\nJc = 4\nJmin = 40\nJmax = 70\nS1 = 15\nS2 = 32\nH1 = 1111\nH2 = 2222\nH3 = 3333\nH4 = 4444\nMTU = 1380\n\n[Peer]\nPublicKey = cHVia2V5cHVia2V5cHVia2V5cHVia2V5cHVia2V5cHU=\nPresharedKey = cHNrcHNrcHNrcHNrcHNrcHNrcHNrcHNrcHNrcHNrcHM=\nEndpoint = awg.example.com:51820\nAllowedIPs = 0.0.0.0/0, ::/0\nPersistentKeepalive = 20\n`;
const wgConf = `# Мой WARP\n[Interface]\nPrivateKey = a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2U=\nAddress = 172.16.0.2/32\n\n[Peer]\nPublicKey = cGVlcnBlZXJwZWVycGVlcnBlZXJwZWVycGVlcnBlZXI=\nEndpoint = [2606:4700:d0::a29f:c001]:2408\n`;
const amneziaKey = (() => {
  const inner = JSON.stringify({ config: awgConf.replace('DNS = 1.1.1.1', 'DNS = $PRIMARY_DNS') });
  const json = JSON.stringify({ containers: [{ awg: { last_config: inner } }], description: 'Amnezia сервер' });
  const z = deflateSync(Buffer.from(json));
  const len = Buffer.alloc(4); len.writeUInt32BE(json.length);
  return 'vpn://' + Buffer.concat([len, z]).toString('base64').replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
})();

const links = [
  `vless://${U}@vless.example.com:443?type=tcp&security=reality&pbk=PBK&sid=ab12&sni=www.microsoft.com&fp=chrome&flow=xtls-rprx-vision#%F0%9F%87%AB%F0%9F%87%AE%20%D0%A5%D0%B5%D0%BB%D1%8C%D1%81%D0%B8%D0%BD%D0%BA%D0%B8`,
  `vless://${U}@1.2.3.4:443?type=xhttp&path=%2Fxh&mode=packet-up&security=reality&pbk=PBK&sid=ab&sni=a.com&fp=firefox&extra=%7B%22xPaddingBytes%22%3A%22100-1000%22%7D#xhttp`,
  `vless://${U}@x.example.com:443?type=xhttp&path=%2F&security=tls&sni=x.example.com&allowInsecure=1&alpn=h2,http%2F1.1#xtls`,
  `vless://${U}@[2001:db8::1]:443?type=ws&path=%2Fws&host=cdn.example.com&security=tls&sni=cdn.example.com#v6`,
  `vless://${U}@g.example.com:443?type=grpc&serviceName=gs&mode=multi&authority=g.example.com&security=tls&insecure=1#grpc`,
  `vless://${U}@h.example.com:80?type=httpupgrade&path=%2Fhu&host=h.example.com&security=none`,
  `vless://${U}@e.example.com:443?type=tcp&security=tls&encryption=mlkem768x25519plus.native.0rtt.AAAA&flow=xtls-rprx-vision-udp443#enc`,
  `vless://${U}@k.example.com:443?type=kcp&seed=sss&headerType=wechat-video#kcp`,
  `vless://${U}@t.example.com:80?type=tcp&headerType=http&path=%2Fa,%2Fb&host=a.com,b.com#rawhttp`,
  vm({ v: '2', ps: 'VMess WS', add: 'vm.example.com', port: '443', id: U, aid: 0, net: 'ws', path: '/vm', host: 'vm.example.com', tls: 'tls', sni: 'vm.example.com', allowInsecure: true, fp: 'chrome' }),
  vm({ v: '2', add: '5.6.7.8', port: 8080, id: U, net: 'tcp', scy: 'aes-128-gcm' }),
  vm({ v: '2', ps: 'vmess xhttp', add: 'vx.example.com', port: '443', id: U, net: 'xhttp', path: '/x', tls: 'tls' }),
  `trojan://p%40ss@tr.example.com:443?security=tls&sni=tr.example.com&allowInsecure=1#Trojan`,
  `trojan://pw@tw.example.com:443?type=ws&path=%2Ftw&security=tls#tw`,
  `trojan://pw@tg.example.com:443?type=grpc&serviceName=x&security=reality&pbk=P&sid=1&sni=a.com#tgrpc`,
  `ss://${b64('aes-256-gcm:pass')}@ss.example.com:8388#SS`,
  `ss://chacha20-ietf-poly1305:p%3Aw@ss2.example.com:8388#plain`,
  `ss://${b64('aes-256-gcm:pw')}@ss3.example.com:443?plugin=obfs-local%3Bobfs%3Dhttp%3Bobfs-host%3Dexample.com#obfs`,
  `ss://${b64('aes-256-gcm:pw')}@ss4.example.com:443?plugin=v2ray-plugin%3Btls%3Bhost%3Da.com#v2p`,
  `ss://${b64('aes-128-gcm:pw')}@ss5.example.com:443?plugin=shadow-tls%3Bhost%3Dwww.apple.com%3Bpassword%3Dstp%3Bversion%3D3#stls`,
  `ss://${b64('aes-128-gcm:pw')}@ss6.example.com:443?shadow-tls=${encodeURIComponent(b64(JSON.stringify({ password: 'x', host: 'h.com', version: 2 })))}#stls2`,
  `ss://${b64('aes-128-gcm:pw')}@ss7.example.com:443?plugin=kcptun%3Bmode%3Dfast#kcptun`,
  `ss://${encodeURIComponent('2022-blake3-aes-128-gcm')}:${encodeURIComponent('AAAAAAAAAAAAAAAAAAAAAA==')}@ss8.example.com:8388#ss2022`,
  `hysteria2://pass@hy.example.com:443?sni=hy.example.com&insecure=1&obfs=salamander&obfs-password=ob&alpn=h3#Hy2`,
  `hy2://user:pass@hy2.example.com:8443?mport=20000-30000#hop`,
  `tuic://${U}:pw@tuic.example.com:443?sni=tuic.example.com&allow_insecure=1&congestion_control=cubic&udp_relay_mode=quic&alpn=h3#TUIC`,
  `tuic://token123@tuic4.example.com:443?sni=a.com&alpn=h3#t4`,
  `wireguard://${encodeURIComponent('cHJpdg==')}@wg.example.com:51820?publickey=cHVi&address=10.0.0.2/32,fd00::2/128&reserved=1,2,3&mtu=1420#WG`,
  `wg://cHJpdg@162.159.192.1:2408?publicKey=cHVi#warp`,
  `socks://${b64('user:pass')}@so.example.com:1080#socks-b64`,
  `socks5://u:p@1.1.1.1:1080`,
  `hysteria://hy1.example.com:443?protocol=udp&auth=pw&peer=hy1.example.com&insecure=1&upmbps=50&downmbps=100&alpn=h3&obfsParam=xx#Hy1`,
  `hy://hy1b.example.com:443?auth=pw#hy1b`,
  `anytls://pw@at.example.com:443?sni=at.example.com&insecure=1&fp=safari#AnyTLS`,
  'ssr://' + b64(`1.2.3.4:8388:auth_aes128_md5:aes-256-cfb:tls1.2_ticket_auth:${b64('pw')}/?remarks=${b64('SSR сервер')}&protoparam=${b64('pp')}&obfsparam=${b64('op')}`),
  `ssh://user:pass@ssh.example.com:22?hostKey=ssh-ed25519%20AAAA#SSH`,
  `mieru://user:pass@mi.example.com:2999?protocol=TCP&multiplexing=MULTIPLEXING_HIGH#Mieru`,
  `mieru://user:pass@mi2.example.com?port-range=2000-2010#mrange`,
  `trusttunnel://user:pass@tt.example.com:443?sni=a.com&insecure=1#TT`,
  amneziaKey,
];
const bad = ['vless://', 'ftp://x.com', 'vmess://not-base64!!', 'ss://', 'tuic://', 'mieru://'];

const xrayJson = JSON.stringify([
  { remarks: '🇩🇪 Германия', outbounds: [
    { tag: 'proxy', protocol: 'vless', settings: { vnext: [{ address: 'de.example.com', port: 443, users: [{ id: U, flow: 'xtls-rprx-vision', encryption: 'none' }] }] },
      streamSettings: { network: 'raw', security: 'reality', realitySettings: { serverName: 'a.com', publicKey: 'P', shortId: '1', fingerprint: 'chrome' } } },
    { tag: 'direct', protocol: 'freedom' }, { tag: 'block', protocol: 'blackhole' }],
    routing: { rules: [{ outboundTag: 'direct', domain: ['geosite:category-ru', 'domain:ru'] }, { outboundTag: 'block', domain: ['geosite:category-ads-all'] }, { outboundTag: 'direct', ip: ['geoip:ru', 'geoip:private'] }, { outboundTag: 'proxy', network: 'tcp,udp' }] } },
  { remarks: 'Авто XHTTP', outbounds: [
    { tag: 'n1', protocol: 'vless', settings: { address: 'n1.example.com', port: 443, id: U, encryption: 'none' }, streamSettings: { network: 'xhttp', xhttpSettings: { path: '/a', mode: 'auto', extra: { xmux: { maxConcurrency: '16-32' } } }, security: 'tls', tlsSettings: { serverName: 'n1.example.com', alpn: ['h2'] }, sockopt: { tcpFastOpen: true } } },
    { tag: 'n2', protocol: 'trojan', settings: { servers: [{ address: 'n2.example.com', port: 443, password: 'pw' }] }, streamSettings: { network: 'ws', security: 'tls', wsSettings: { path: '/w', headers: { Host: 'n2.example.com' } } } },
    { tag: 'hop', protocol: 'shadowsocks', settings: { servers: [{ address: 'hop.example.com', port: 8388, method: 'aes-128-gcm', password: 'p' }] } },
    { tag: 'n3', protocol: 'vless', settings: { vnext: [{ address: 'n3.example.com', port: 443, users: [{ id: U }] }] }, streamSettings: { network: 'grpc', grpcSettings: { serviceName: 'g' }, security: 'tls', sockopt: { dialerProxy: 'hop' } } },
    { tag: 'direct', protocol: 'freedom' }],
    routing: { balancers: [{ tag: 'bal', selector: ['n'], strategy: { type: 'leastLoad' }, fallbackTag: 'n1' }], rules: [{ balancerTag: 'bal', network: 'tcp,udp' }] },
    burstObservatory: { pingConfig: { destination: 'https://cp.cloudflare.com/', interval: '30s' } } },
  { remarks: 'Hysteria в Xray', outbounds: [{ tag: 'h', protocol: 'hysteria', settings: { address: 'hx.example.com', port: 443 }, streamSettings: { network: 'hysteria', security: 'tls', tlsSettings: { serverName: 'hx.example.com', allowInsecure: true }, hysteriaSettings: { auth: 'pw' } } }] },
  { remarks: 'WG в Xray', outbounds: [{ tag: 'wg', protocol: 'wireguard', settings: { secretKey: 'cHJpdg==', address: ['10.0.0.2/32'], peers: [{ endpoint: 'wgx.example.com:51820', publicKey: 'cHVi' }], reserved: [1, 2, 3], mtu: 1400 } }] },
  { remarks: 'kcp', outbounds: [{ tag: 'k', protocol: 'vmess', settings: { vnext: [{ address: 'kcp.example.com', port: 1000, users: [{ id: U, security: 'auto' }] }] }, streamSettings: { network: 'mkcp', kcpSettings: { seed: 's', header: { type: 'srtp' } } } }] },
  'мусор',
]);
const singboxJson = JSON.stringify({ outbounds: [
  { type: 'vless', tag: 'sb-vless', server: 'sb.example.com', server_port: 443, uuid: U, flow: 'xtls-rprx-vision', tls: { enabled: true, server_name: 'sb.example.com', utls: { enabled: true, fingerprint: 'chrome' }, reality: { enabled: true, public_key: 'P', short_id: '1' } } },
  { type: 'hysteria2', tag: 'sb-hy2', server: 'sbh.example.com', server_port: 443, password: 'pw', obfs: { type: 'salamander', password: 'o' }, tls: { enabled: true, server_name: 'sbh.example.com', insecure: true, alpn: ['h3'] } },
  { type: 'tuic', tag: 'sb-tuic', server: 'sbt.example.com', server_port: 443, uuid: U, password: 'pw', tls: { enabled: true, alpn: ['h3'] } },
  { type: 'shadowsocks', tag: 'sb-ss', method: 'aes-128-gcm', password: 'pw', detour: 'stl' },
  { type: 'shadowtls', tag: 'stl', server: 'stl.example.com', server_port: 443, version: 3, password: 'sp', tls: { enabled: true, server_name: 'www.apple.com', utls: { fingerprint: 'chrome' } } },
  { type: 'vmess', tag: 'sb-vmess', server: 'sbv.example.com', server_port: 80, uuid: U, transport: { type: 'ws', path: '/v', headers: { Host: 'h.com' } } },
  { type: 'direct', tag: 'direct' }, { type: 'selector', tag: 'select', outbounds: ['sb-vless'] }] });
const clashYaml = `mixed-port: 7890
proxies:
  - name: "AWG Clash"
    type: wireguard
    server: awgc.example.com
    port: 51820
    ip: 10.0.0.2
    private-key: cHJpdg==
    public-key: cHVi
    udp: true
    amnezia-wg-option:
      jc: 4
      jmin: 40
      jmax: 70
      s1: 15
      s2: 32
      h1: 1
      h2: 2
      h3: 3
      h4: 4
  - name: Hy1
    type: hysteria
    server: hyc.example.com
    port: 443
    auth-str: pw
    up: 30
    down: "100"
  - { name: SS, type: ss, server: ssc.example.com, port: 8388, cipher: aes-128-gcm, password: pw }
  - { name: Vless reality, type: vless, server: vc.example.com, port: 443, uuid: ${U}, network: tcp, tls: true, reality-opts: { public-key: P, short-id: '1' }, client-fingerprint: chrome }
  - { name: Snell, type: snell, server: sn.example.com, port: 443, psk: x }
  - { name: Direct, type: direct }
  - { name: Bad, type: unknown, server: x }
  - { name: Dup, type: ss, server: ssc.example.com, port: 8388, cipher: aes-128-gcm, password: pw }
  - { name: Dup, type: ss, server: ssc.example.com, port: 8388, cipher: aes-128-gcm, password: pw }
proxy-groups: []
`;
const ovpn = `client\ndev tun\nproto tcp-client\nremote ovpn.example.com 1194\ncipher AES-256-GCM\ndata-ciphers AES-256-GCM:AES-128-GCM\nauth SHA256\nkey-direction 1\n<ca>\n-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----\n</ca>\n<tls-crypt>\nkey\n</tls-crypt>\n`;
const subs = {
  base64: b64(links.slice(0, 12).join('\n') + '\ntg://proxy?server=mt.example.com&port=443&secret=ee00\nгарбадж\n'),
  plain: links.join('\r\n'),
  xrayJson, singboxJson, clashYaml,
  wgMulti: '# Подписка WG\n' + awgConf + '\n' + wgConf,
  wgBracket: awgConf,
  jsonBad: '{ "outbounds": [',
};

const out = { links: [], subs: {}, misc: {}, gen: [] };
const tryRun = (f) => { try { return { ok: f() }; } catch (e) { return { err: e.message }; } };
for (const l of [...links, ...bad]) out.links.push({ input: l, res: tryRun(() => parseServerLink(l)) });
for (const [k, v] of Object.entries(subs)) out.subs[k] = { input: v, res: tryRun(() => parseSubscriptionText(v)) };
out.misc.wgConf = tryRun(() => parseWgConf(wgConf));
out.misc.ovpn = tryRun(() => parseOvpn(ovpn, ''));
out.misc.userinfo = parseUserInfo('upload=1; download=2048; total=1e9; expire=1735689600; junk=x');
out.misc.decode = decodeMaybeBase64(b64('vless://a@b:1'));
out.misc.complement = ipv4Complement(['1.2.3.4/32', '10.0.0.0/8', '192.168.1.1']);
out.misc.awgConf = buildAwgConf(parseWgConf(awgConf), {});
out.misc.awgConfRelay = buildAwgConf(parseWgConf(awgConf), { endpoint: '127.0.0.1:5555', allowedIps: ['0.0.0.0/1'] });
out.misc.tg = ['tg://proxy?server=a.com&port=443&secret=dd11', 'https://t.me/socks?server=1.2.3.4&port=1080&user=u&pass=p', 'tg://http?server=x&port=1'].map(parseTelegramProxy);
out.misc.tgLink = telegramLinkFor({ kind: 'http', port: 10809, user: 'a b', pass: 'p&q' });
out.misc.presets = presetInfo();
out.misc.presetProfiles = presetInfo().map((p) => makePreset(p.id));
out.misc.normalized = normalizeProfile({ name: 'Мой', routeOrder: ['proxy', 'block', 'direct'], rules: { direct: { domains: ['geosite:Category-RU', 'domain:x.com', 'domain:x.com', ''], ips: ['GEOIP:RU'] } }, serverBindings: [{ match: ['geosite:openai'], server: 'abc' }, { match: [], server: 'x' }], domainStrategy: 'bad', localDns: { address: '8.8.8.8' } });
out.misc.incy = importIncyRouting('incy://routing/add/' + Buffer.from(JSON.stringify({ Name: 'INCY', GlobalProxy: 'false', RouteOrder: 'direct-proxy-block', DirectSites: ['geosite:RU'], ProxyIp: ['GEOIP:US'], RemoteDNSType: 'DoH', remoteDnsAddresses: { DoH: 'https://8.8.8.8/dns-query' }, DomesticDNSType: 'DoU', DomesticDNSIP: '77.88.8.8', DnsHosts: { 'a.com': '1.1.1.1' } })).toString('base64'));
out.misc.catalog = ruleSetCatalog();

// --- генераторы ---
const parsed = [];
for (const l of links) { try { parsed.push(parseServerLink(l)); } catch { /* */ } }
for (const k of ['xrayJson', 'singboxJson', 'clashYaml', 'wgMulti']) parsed.push(...parseSubscriptionText(subs[k]).servers);
parsed.push(parseOvpn(ovpn, 'OpenVPN'));
// уникальные id (в приложении они уникальны)
const seen = new Set(); const servers = parsed.filter((s) => !seen.has(s.id) && seen.add(s.id));
// мосты
const bridge = servers.find((s) => s.protocol === 'vless' && s.stream?.network === 'ws');
const wgS = servers.find((s) => s.protocol === 'wireguard' && s.reserved);
servers.push({ ...wgS, id: 'warp-via', name: 'WARP через мост', via: bridge.id });
servers.push({ ...servers.find((s) => s.protocol === 'trojan'), id: 'tr-via2', name: 'двойной мост', via: 'warp-via' });
servers.push({ ...servers.find((s) => s.protocol === 'vless'), id: 'ring', name: 'кольцо', via: 'ring' });
const byId = new Map(servers.map((s) => [s.id, s]));
setUniAvailable(true);
out.cores = servers.map((s) => ({ id: s.id, why: ['xray', 'singbox', 'uni', 'awg'].map((c) => tryRun(() => whyNot(c, s, byId))), eng: tryRun(() => enginesFor(s, byId)),
  pick: ['auto', 'xray', 'singbox'].map((p) => tryRun(() => pickCore(s, byId, p, { xray: true, singbox: true, uni: false }))) }));

const presetIds = presetInfo().map((p) => p.id);
const serviceSets = { 'openai': 'proxy', 'claude': servers[1].id, 'ru': 'direct', 'ads': 'block', 'roblox': 'missing-server', 'telegram': servers[2].id };
// в Go наборы идут в порядке каталога — здесь передаём их в том же порядке
const order = RULE_SET_GROUPS.flatMap((g) => g.items.map((x) => x.id));
const ss = Object.fromEntries(order.filter((id) => serviceSets[id]).map((id) => [id, serviceSets[id]]));
const apps = [{ exe: 'Discord.exe', mode: 'vpn', serverId: servers[3].id }, { exe: 'chrome.exe', mode: 'proxy' }, { exe: 'steam.exe', mode: 'direct' }, { exe: 'x.exe', mode: 'vpn', serverId: 'nope' }, { exe: 'y.exe', mode: 'default' }];
const variants = [
  { name: 'base', settings: {} },
  { name: 'global-proxyonly', settings: { mode: 'global', tun: { enabled: false } } },
  { name: 'v4-api-probe', settings: { ipType: 'ipv4', api: { port: 9090, secret: 's', ui: 'ui' }, probe: { port: 10900 }, logLevel: 'debug', sniffing: { quic: true } } },
  { name: 'zapret-remote', settings: { forceDirect: { domains: ['youtube.com', 'full:x.com'], ips: ['1.2.3.4', '5.6.7.0/24'] }, remoteDirect: true, bypassMesh: false, ipType: 'prefer6', excludeAddresses: ['9.9.9.9/32'] } },
  { name: 'none', settings: { tun: { enabled: false }, systemProxy: { enabled: false } } },
];
const profileFor = (pid, extra) => ({ ...makePreset(pid), ...extra });
let n = 0;
for (const s of servers) {
  for (const v of variants) {
    for (const pid of (v.name === 'base' ? presetIds : ['ru-direct'])) {
      n++;
      const rich = n % 3 === 0;
      const profile = profileFor(pid, rich ? { dnsHosts: { 'a.example': '1.1.1.1', 'b.example': ['2.2.2.2', '3.3.3.3'] }, serverBindings: [{ match: ['geosite:netflix', 'domain:x.com', '8.8.8.0/24'], server: servers[4].id }, { match: ['domain:y.com'], server: 'gone' }], fakeDns: n % 2 === 0, remoteDns: { type: ['DoH', 'DoT', 'TCP', 'DoU'][n % 4], address: ['https://dns.google/dns-query', '1.1.1.1:853', '[2606:4700::1111]', 'system'][n % 4] }, localDns: { type: 'DoU', address: n % 5 === 0 ? 'system' : '77.88.8.8:53' } } : {});
      const input = { profile, servers, selectedServerId: s.id, apps: rich ? apps : [], settings: v.settings, ruleSetDir: 'rulesets', uni: n % 2 === 0,
        serviceSets: rich ? activeRuleSets(ss) : [], availableRuleSets: n % 7 === 0 ? new Set(['geosite-category-ru', 'geoip-ru']) : null,
        bindAddress: n % 11 === 0 ? '192.168.1.5' : null, resolved: { 'vless.example.com': ['9.9.9.9'] } };
      const sb = tryRun(() => generateSingboxConfig(input));
      const xr = tryRun(() => generateXrayConfig(input));
      out.gen.push({ input: { ...input, availableRuleSets: input.availableRuleSets ? [...input.availableRuleSets] : null }, singbox: sb, xray: xr });
    }
  }
}
process.stdout.write(JSON.stringify(out));
