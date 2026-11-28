// Генератор конфига sing-box (формат 1.12+: типизированный DNS, endpoints, действия в правилах).
import path from 'node:path';
import { isIpEntry } from './profile.js';
import { chainOf, isXhttp } from './cores.js';
import { TAGS } from './xray.js';

const LEVELS = { debug: 'debug', info: 'info', warning: 'warn', error: 'error', none: 'panic' };
const isIp = (h) => /^[0-9.]+$/.test(h) || h.includes(':');
const bare = (h) => h.replace(/^\[|\]$/g, '');
const cidr = (e) => (e.includes('/') ? e : `${e}${e.includes(':') ? '/128' : '/32'}`);
const safeName = (t) => t.replace(/[<>:"/\\|?*]/g, '_');

// Откуда качать наборы правил (.srs). Первый, который ответит.
export const RULESET_URLS = (kind, name) => [
  `https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/sing/geo/${kind}/${name}.srs`,
  `https://cdn.jsdelivr.net/gh/MetaCubeX/meta-rules-dat@sing/geo/${kind}/${name}.srs`,
  `https://raw.githubusercontent.com/SagerNet/sing-${kind}/rule-set/${kind}-${name}.srs`,
];

function tlsFrom(server, st) {
  if (!st || st.security === 'none' || !st.security) return undefined;
  const tls = { enabled: true, server_name: st.sni || server.address };
  if (st.allowInsecure) tls.insecure = true;
  if (st.alpn) tls.alpn = st.alpn.split(',');
  if (st.fp || st.security === 'reality') tls.utls = { enabled: true, fingerprint: st.fp || 'chrome' };
  if (st.security === 'reality') tls.reality = { enabled: true, public_key: st.reality.pbk, short_id: st.reality.sid };
  return tls;
}

function transportFrom(st) {
  switch (st?.network) {
    case 'ws': return { type: 'ws', path: st.path || '/', headers: st.host ? { Host: st.host } : undefined };
    case 'grpc': return { type: 'grpc', service_name: st.serviceName };
    case 'httpupgrade': return { type: 'httpupgrade', path: st.path || '/', host: st.host || undefined };
    case 'h2': case 'http': return { type: 'http', path: st.path || '/', host: st.host ? st.host.split(',') : undefined };
    default: return undefined;
  }
}

// → { kind: 'outbound' | 'endpoint', obj } или null
export function buildSingboxNode(server, tag, warnings, detour) {
  const dial = { ...(detour ? { detour } : {}) };
  const base = { tag, server: server.address, server_port: server.port };
  switch (server.protocol) {
    case 'vless':
      if (isXhttp(server)) { warnings.push(`«${server.name}»: XHTTP в sing-box не работает, нужен Xray.`); return null; }
      return { kind: 'outbound', obj: { type: 'vless', ...base, uuid: server.uuid, flow: server.flow || undefined, packet_encoding: 'xudp',
        tls: tlsFrom(server, server.stream), transport: transportFrom(server.stream), ...dial } };
    case 'vmess':
      return { kind: 'outbound', obj: { type: 'vmess', ...base, uuid: server.uuid, security: server.security || 'auto', alter_id: 0,
        tls: tlsFrom(server, server.stream), transport: transportFrom(server.stream), ...dial } };
    case 'trojan':
      return { kind: 'outbound', obj: { type: 'trojan', ...base, password: server.password,
        tls: tlsFrom(server, server.stream) ?? { enabled: true, server_name: server.address }, transport: transportFrom(server.stream), ...dial } };
    case 'shadowsocks':
      return { kind: 'outbound', obj: { type: 'shadowsocks', ...base, method: server.method, password: server.password, ...dial } };
    case 'hysteria2':
      return { kind: 'outbound', obj: { type: 'hysteria2', ...base, password: server.password,
        obfs: server.obfs ? { type: server.obfs, password: server.obfsPassword } : undefined,
        tls: { enabled: true, server_name: server.sni || server.address, insecure: server.insecure || undefined,
          alpn: server.alpn ? server.alpn.split(',') : undefined }, ...dial } };
    case 'tuic':
      return { kind: 'outbound', obj: { type: 'tuic', ...base, uuid: server.uuid, password: server.password,
        congestion_control: server.congestion || 'bbr', udp_relay_mode: server.udpRelayMode || 'native',
        tls: { enabled: true, server_name: server.sni || server.address, insecure: server.insecure || undefined,
          alpn: (server.alpn || 'h3').split(',') }, ...dial } };
    case 'socks': // локальный Xray как «мост» для WireGuard: UDP идёт через SOCKS5
      return { kind: 'outbound', obj: { type: 'socks', ...base, version: '5', ...dial } };
    case 'wireguard':
      return { kind: 'endpoint', obj: {
        type: 'wireguard', tag, address: server.localAddresses, private_key: server.privateKey, mtu: server.mtu || 1280,
        peers: [{ address: bare(server.address), port: server.port, public_key: server.publicKey,
          allowed_ips: ['0.0.0.0/0', '::/0'], reserved: server.reserved || undefined, persistent_keepalive_interval: 25 }],
        ...(isIp(bare(server.address)) ? {} : { domain_resolver: 'dns-boot' }), ...dial } };
    default:
      warnings.push(`«${server.name}»: протокол ${server.protocol} в sing-box не поддерживается.`);
      return null;
  }
}

// Сервер + его мосты. Первый элемент — сам сервер (тег tag), дальше мосты tag-via1, tag-via2…
function buildChain(server, tag, byId, warnings) {
  const chain = chainOf(server, byId);
  const outbounds = []; const endpoints = [];
  chain.forEach((srv, i) => {
    const t = i === 0 ? tag : `${tag}-via${i}`;
    const next = i + 1 < chain.length ? `${tag}-via${i + 1}` : undefined;
    const node = buildSingboxNode(srv, t, warnings, next);
    if (!node) throw new Error(`«${srv.name}» не получится запустить в sing-box.`);
    (node.kind === 'endpoint' ? endpoints : outbounds).push(node.obj);
  });
  return { outbounds, endpoints };
}

function dnsServer(d, tag, detour, warnings) {
  const raw = String(d.address || '').trim();
  const dial = detour ? { detour } : {};
  const needResolver = (host) => (isIp(host) ? {} : { domain_resolver: 'dns-boot' });
  try {
    if (d.type === 'DoH') {
      const u = new URL(/^https?:\/\//i.test(raw) ? raw : `https://${raw}`);
      const host = bare(u.hostname);
      return { type: 'https', tag, server: host, server_port: u.port ? Number(u.port) : undefined, path: u.pathname || '/dns-query', ...needResolver(host), ...dial };
    }
    const clean = raw.replace(/^(tls|tcp|udp):\/\//i, '');
    const m = clean.match(/^\[?([^\]]+?)\]?(?::(\d+))?$/);
    const host = m ? m[1] : clean;
    const port = m?.[2] ? Number(m[2]) : undefined;
    const type = d.type === 'DoT' ? 'tls' : d.type === 'TCP' ? 'tcp' : 'udp';
    return { type, tag, server: host, server_port: port, ...needResolver(host), ...dial };
  } catch {
    warnings.push(`DNS «${raw}» не разобран, использован 1.1.1.1.`);
    return { type: 'udp', tag, server: '1.1.1.1', ...dial };
  }
}

export function generateSingboxConfig({ profile, servers, selectedServerId, apps = [], settings = {}, ruleSetDir = 'rulesets', availableRuleSets = null, bindAddress = null }) {
  const s = {
    mode: settings.mode ?? 'rules',
    tun: { enabled: true, name: 'tun_uniconnect', mtu: 1500, ...(settings.tun || {}) }, // свой адаптер, как tun_incy: виден в «Диспетчере задач»
    systemProxy: { enabled: true, socksPort: 10808, httpPort: 10809, listen: '127.0.0.1', ...(settings.systemProxy || {}) },
    sniffing: { quic: false, ...(settings.sniffing || {}) },
    ipType: settings.ipType ?? 'auto',
    logLevel: settings.logLevel ?? 'warning',
    bypassMesh: settings.bypassMesh ?? true,
    forceDirect: { domains: [], ips: [], ...(settings.forceDirect || {}) }, // мимо VPN (для Zapret)
    api: settings.api?.port ? { port: settings.api.port, secret: settings.api.secret ?? '', ui: settings.api.ui ?? null } : null, // clash_api для встроенной панели
    probe: settings.probe?.port ? { port: settings.probe.port } : null, // вход, который всегда идёт через VPN
    excludeAddresses: settings.excludeAddresses ?? [], // адреса, которые TUN не должен забирать (мост вспомогательного Xray)
  };
  const warnings = [];
  const byId = new Map(servers.map((x) => [x.id, x]));
  const selected = byId.get(selectedServerId);
  if (!selected) throw new Error('Выбранный сервер не найден');

  // --- наборы правил (замена geosite.dat / geoip.dat) ---
  const ruleSets = new Map();
  const useSet = (kind, rawName) => {
    const name = rawName.toLowerCase();
    const tag = `${kind}-${name}`;
    if (availableRuleSets && !availableRuleSets.has(tag)) { warnings.push(`Набор правил ${kind}:${name} недоступен, пропущен.`); return null; }
    if (!ruleSets.has(tag)) ruleSets.set(tag, { tag, kind, name, file: `${safeName(tag)}.srs` });
    return tag;
  };
  const classify = (entries) => {
    const dom = { domain: [], domain_suffix: [], domain_keyword: [], domain_regex: [] };
    const ip = []; const domSets = []; const ipSets = []; let ipPrivate = false;
    for (const raw of entries) {
      const e = String(raw).trim();
      if (!e) continue;
      let m;
      if ((m = e.match(/^geosite:(.+)$/i))) { const t = useSet('geosite', m[1]); if (t) domSets.push(t); }
      else if ((m = e.match(/^geoip:(.+)$/i))) {
        if (m[1].toLowerCase() === 'private') ipPrivate = true;
        else { const t = useSet('geoip', m[1]); if (t) ipSets.push(t); }
      } else if ((m = e.match(/^domain:(.+)$/i))) dom.domain_suffix.push(m[1]);
      else if ((m = e.match(/^full:(.+)$/i))) dom.domain.push(m[1]);
      else if ((m = e.match(/^regexp:(.+)$/i))) dom.domain_regex.push(m[1]);
      else if ((m = e.match(/^keyword:(.+)$/i))) dom.domain_keyword.push(m[1]);
      else if (isIpEntry(e)) ip.push(cidr(e));
      else dom.domain_keyword.push(e); // в Xray «голая» строка = подстрока домена
    }
    const clean = (o) => Object.fromEntries(Object.entries(o).filter(([, v]) => !(Array.isArray(v) && !v.length)));
    return { dom: clean(dom), ip, domSets, ipSets, ipPrivate };
  };
  const domainRules = (c, outbound) => {
    const r = [];
    if (Object.keys(c.dom).length) r.push({ ...c.dom, ...outbound });
    if (c.domSets.length) r.push({ rule_set: c.domSets, ...outbound });
    return r;
  };
  const ipRules = (c, outbound) => {
    const r = [];
    if (c.ip.length) r.push({ ip_cidr: c.ip, ...outbound });
    if (c.ipPrivate) r.push({ ip_is_private: true, ...outbound });
    if (c.ipSets.length) r.push({ rule_set: c.ipSets, ...outbound });
    return r;
  };

  // --- исходящие ---
  const outbounds = []; const endpoints = [];
  const addChain = (srv, tag) => {
    const c = buildChain(srv, tag, byId, warnings);
    outbounds.push(...c.outbounds); endpoints.push(...c.endpoints);
  };
  addChain(selected, TAGS.proxy);
  outbounds.push({ type: 'direct', tag: TAGS.direct });

  const bindingRules = [];
  for (const b of profile.serverBindings) {
    const srv = byId.get(b.server);
    if (!srv) { warnings.push(`Привязка: сервер ${b.server} не найден, правило пропущено.`); continue; }
    const tag = `srv-${srv.id}`;
    if (![...outbounds, ...endpoints].some((o) => o.tag === tag)) {
      try { addChain(srv, tag); } catch (e) { warnings.push(`Привязка «${srv.name}» пропущена: ${e.message}`); continue; }
    }
    bindingRules.push(...domainRules(classify(b.match), { outbound: tag }), ...ipRules(classify(b.match), { outbound: tag }));
  }

  // --- входящие ---
  const v4only = s.ipType === 'ipv4';
  const inbounds = [];
  if (s.tun.enabled) {
    const exclude = [...profile.excludedRoutes.filter(isIpEntry).map(cidr), ...s.excludeAddresses];
    inbounds.push({
      type: 'tun', tag: TAGS.tun, interface_name: s.tun.name, mtu: s.tun.mtu,
      address: v4only ? ['198.18.0.1/30'] : ['198.18.0.1/30', 'fdfe:dcba:9876::1/126'], // служебный диапазон 198.18.0.0/15, с домашними сетями не пересекается
      auto_route: true, strict_route: true, stack: 'mixed',
      route_exclude_address: exclude.length ? exclude : undefined,
    });
  }
  if (s.systemProxy.enabled) {
    inbounds.push(
      { type: 'socks', tag: TAGS.socks, listen: s.systemProxy.listen, listen_port: s.systemProxy.socksPort },
      { type: 'http', tag: TAGS.http, listen: s.systemProxy.listen, listen_port: s.systemProxy.httpPort },
    );
  }
  if (s.probe) inbounds.push({ type: 'http', tag: 'in-probe', listen: '127.0.0.1', listen_port: s.probe.port });
  if (!inbounds.length) throw new Error('Включите хотя бы один режим: TUN или системный прокси');

  // --- маршрутизация ---
  const rules = [
    { action: 'sniff', sniffer: ['dns', 'http', 'tls', ...(s.sniffing.quic ? ['quic'] : [])] },
    { protocol: 'dns', action: 'hijack-dns' },
    { ip_is_private: true, outbound: TAGS.direct },
  ];
  if (s.probe) rules.unshift({ inbound: ['in-probe'], outbound: TAGS.proxy });
  const excl = profile.excludedRoutes.filter(isIpEntry).map(cidr);
  if (excl.length) rules.push({ ip_cidr: excl, outbound: TAGS.direct });

  // приложения: приоритет выше правил профиля
  const tagOfApp = (a) => {
    if (!a.serverId || !['vpn', 'proxy'].includes(a.mode)) return TAGS.proxy;
    const srv = byId.get(a.serverId);
    if (!srv) { warnings.push(`${a.exe}: выбранный сервер не найден, использован общий.`); return TAGS.proxy; }
    if (srv.id === selected.id) return TAGS.proxy;
    const tag = `srv-${srv.id}`;
    if (![...outbounds, ...endpoints].some((o) => o.tag === tag)) {
      try { addChain(srv, tag); } catch (e) { warnings.push(`${a.exe}: сервер «${srv.name}» не запускается в sing-box (${e.message}), использован общий.`); return TAGS.proxy; }
    }
    return tag;
  };
  const by = { direct: [], vpn: new Map(), proxy: new Map() };
  const put = (m, tag, exe) => { if (!m.has(tag)) m.set(tag, []); m.get(tag).push(exe); };
  for (const a of apps) {
    if (a.mode === 'direct') by.direct.push(a.exe);
    else if (a.mode === 'vpn') put(by.vpn, tagOfApp(a), a.exe);
    else if (a.mode === 'proxy') put(by.proxy, tagOfApp(a), a.exe);
  }
  if (by.direct.length) rules.push({ process_name: by.direct, outbound: TAGS.direct });
  for (const [tag, exes] of by.vpn) rules.push({ process_name: exes, outbound: tag });
  const proxyAll = [];
  for (const [tag, exes] of by.proxy) { rules.push({ inbound: [TAGS.socks, TAGS.http], process_name: exes, outbound: tag }); proxyAll.push(...exes); }
  if (proxyAll.length) rules.push({ inbound: [TAGS.tun], process_name: proxyAll, outbound: TAGS.direct });
  // домены и адреса Zapret: мимо туннеля в любом режиме
  const forced = classify([...s.forceDirect.domains.map((d) => (/^(domain|full|regexp|keyword|geosite):/i.test(d) ? d : `domain:${d}`)), ...s.forceDirect.ips.filter(isIpEntry)]);
  rules.push(...domainRules(forced, { outbound: TAGS.direct }), ...ipRules(forced, { outbound: TAGS.direct }));
  if (s.bypassMesh) {
    rules.push({ ip_cidr: ['224.0.0.0/4', '255.255.255.255/32', 'ff00::/8', 'fe80::/10', '169.254.0.0/16', '100.64.0.0/10', 'fd7a:115c:a1e0::/48', '26.0.0.0/8', '25.0.0.0/8'], outbound: TAGS.direct });
    rules.push({ network: 'udp', port: [3478, 41641], outbound: TAGS.direct });
  }

  const groups = { block: { action: 'reject' }, direct: { outbound: TAGS.direct }, proxy: { outbound: TAGS.proxy } };
  const cls = {};
  for (const g of Object.keys(groups)) cls[g] = classify([...profile.rules[g].domains, ...profile.rules[g].ips]);

  if (s.mode === 'rules') {
    rules.push(...bindingRules.filter((r) => !r.ip_cidr && !r.ip_is_private && !(r.rule_set?.[0] ?? '').startsWith('geoip-')));
    for (const g of profile.routeOrder) if (groups[g]) rules.push(...domainRules(cls[g], groups[g]));
    const ipPart = profile.routeOrder.flatMap((g) => (groups[g] ? ipRules(cls[g], groups[g]) : []));
    const ipBindings = bindingRules.filter((r) => r.ip_cidr || r.ip_is_private || (r.rule_set?.[0] ?? '').startsWith('geoip-'));
    if (ipPart.length || ipBindings.length) {
      rules.push({ action: 'resolve', strategy: v4only ? 'ipv4_only' : undefined });
      rules.push(...ipBindings, ...ipPart);
    }
  }
  const finalTag = s.mode === 'global' || profile.globalProxy ? TAGS.proxy : TAGS.direct;

  // --- DNS ---
  const dnsServers = [
    dnsServer(profile.remoteDns, 'dns-remote', TAGS.proxy, warnings),
    dnsServer(profile.localDns, 'dns-local', undefined, warnings),
    { type: 'local', tag: 'dns-boot' },
  ];
  const dnsRules = [];
  const hostEntries = Object.entries(profile.dnsHosts ?? {});
  if (hostEntries.length) {
    dnsServers.push({ type: 'hosts', tag: 'dns-hosts', predefined: Object.fromEntries(hostEntries.map(([k, v]) => [k, Array.isArray(v) ? v : [v]])) });
    dnsRules.push({ domain: hostEntries.map(([k]) => k), server: 'dns-hosts' });
  }
  if (s.mode === 'rules') dnsRules.push(...domainRules(cls.direct, { server: 'dns-local' }));
  if (profile.fakeDns) warnings.push('FakeDNS в sing-box пока не поддерживается, он отключён. Для FakeDNS выберите ядро Xray.');

  const ruleSetDefs = [...ruleSets.values()].map((r) => ({ tag: r.tag, type: 'local', format: 'binary', path: path.join(ruleSetDir, r.file) }));
  const config = {
    log: { level: LEVELS[s.logLevel] ?? 'warn', timestamp: true }, // цвета убирает coremgr (поля disable_color у sing-box нет)
    dns: { servers: dnsServers, rules: dnsRules, final: 'dns-remote', strategy: v4only ? 'ipv4_only' : undefined },
    inbounds, outbounds, ...(endpoints.length ? { endpoints } : {}),
    route: { rules, rule_set: ruleSetDefs.length ? ruleSetDefs : undefined, final: finalTag, auto_detect_interface: true, default_domain_resolver: 'dns-boot', ...(s.api ? { find_process: true } : {}) },
    ...(s.api ? { experimental: { clash_api: { external_controller: `127.0.0.1:${s.api.port}`, secret: s.api.secret, ...(s.api.ui ? { external_ui: s.api.ui } : {}) } } } : {}),
  };

  if (bindAddress) for (const o of outbounds) if (o.server) o.inet4_bind_address = bindAddress;
  if (s.tun.enabled) warnings.push('TUN: нужны права администратора и wintun.dll рядом с ядром.');
  return {
    config: JSON.parse(JSON.stringify(config)),
    warnings,
    ruleSets: [...ruleSets.values()],
    meta: { tun: s.tun.enabled ? s.tun.name : null, socksPort: s.systemProxy.enabled ? s.systemProxy.socksPort : null, httpPort: s.systemProxy.enabled ? s.systemProxy.httpPort : null, apiPort: s.api ? s.api.port : null, probePort: s.probe ? s.probe.port : null },
  };
}
