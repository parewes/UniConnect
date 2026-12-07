// Генератор конфига Xray из общего профиля.
import { appRules } from './apps.js';
import { isIpEntry } from './profile.js';
import { chainOf } from './cores.js';

export const TAGS = {
  tun: 'in-tun', socks: 'in-socks', http: 'in-http',
  proxy: 'proxy', direct: 'direct', block: 'block', dnsOut: 'dns-out', apiIn: 'api-in', probeIn: 'in-probe',
};

const defaults = (s = {}) => ({
  mode: s.mode ?? 'rules', // rules | global
  tun: { enabled: true, name: 'tun_uniconnect', mtu: 1500, ...(s.tun || {}) },
  systemProxy: { enabled: true, socksPort: 10808, httpPort: 10809, listen: '127.0.0.1', ...(s.systemProxy || {}) },
  sniffing: { enabled: true, routeOnly: true, quic: false, excludedDomains: [], ...(s.sniffing || {}) },
  ipType: s.ipType ?? 'auto', // auto | ipv4 | prefer4 | prefer6 | ipv6
  logLevel: s.logLevel ?? 'warning',
  accessLog: s.accessLog ?? false,
  bypassMesh: s.bypassMesh ?? true,
  forceDirect: { domains: [], ips: [], ...(s.forceDirect || {}) }, // всегда мимо VPN (для Zapret), выше правил профиля
  api: s.api?.port ? { port: s.api.port } : null, // локальный API статистики для встроенной панели
  accessLogFile: s.accessLogFile ?? null, // журнал соединений в файл (для вкладки «Соединения»)
  probe: s.probe?.port ? { port: s.probe.port } : null, // отдельный вход, который всегда идёт через VPN (проверка «жив ли туннель»)
});

function streamSettings(server) {
  const st = server.stream;
  if (!st) return undefined;
  const net = String(st.network || 'tcp').toLowerCase();
  const out = { network: net === 'splithttp' ? 'xhttp' : net === 'mkcp' ? 'kcp' : net, security: st.security };
  if (st.security === 'tls') {
    out.tlsSettings = {
      serverName: st.sni || server.address, fingerprint: st.fp || undefined,
      alpn: st.alpn ? st.alpn.split(',') : undefined, allowInsecure: st.allowInsecure || undefined,
    };
  } else if (st.security === 'reality') {
    out.realitySettings = {
      serverName: st.sni, fingerprint: st.fp || 'chrome', publicKey: st.reality?.pbk,
      shortId: st.reality?.sid, spiderX: st.reality?.spx || undefined,
    };
  }
  if (out.network === 'xhttp') out.xhttpSettings = { path: st.path || '/', host: st.host || undefined, mode: st.mode || 'auto', extra: st.extra || undefined }; // extra — из JSON-подписок
  if (out.network === 'ws') out.wsSettings = { path: st.path || '/', headers: st.host ? { Host: st.host } : undefined };
  if (out.network === 'grpc') out.grpcSettings = { serviceName: st.serviceName, authority: st.authority || undefined, multiMode: st.mode === 'multi' || undefined };
  if (out.network === 'httpupgrade') out.httpupgradeSettings = { path: st.path || '/', host: st.host || undefined };
  // RAW (бывший TCP) с маскировкой под HTTP-запрос
  if ((out.network === 'tcp' || out.network === 'raw') && st.headerType === 'http') {
    out.rawSettings = { header: { type: 'http', request: { path: (st.path || '/').split(','), headers: st.host ? { Host: st.host.split(',') } : undefined } } };
  }
  // mKCP: в новом Xray seed и маскировка заголовка задаются через finalmask (mkcp-legacy)
  if (out.network === 'kcp') {
    out.kcpSettings = {};
    const masks = [];
    if (st.headerType && st.headerType !== 'none') masks.push({ type: 'mkcp-legacy', settings: { header: st.headerType, value: st.headerType === 'dns' ? st.host || undefined : undefined } });
    masks.push({ type: 'mkcp-legacy', settings: st.seed ? { value: st.seed } : {} });
    out.finalmask = { udp: masks };
  }
  if (out.network === 'xdrive') out.xdriveSettings = st.extra ?? {};
  // из Xray-JSON подписки: исходные настройки транспорта поверх собранных (без sockopt — его ставит UniConnect)
  if (st.xray && typeof st.xray === 'object') {
    const { sockopt, ...orig } = st.xray;
    const merged = { ...out, ...orig, network: out.network };
    // отпечаток TLS выбирает UniConnect (под браузер по умолчанию), а не подписка
    for (const k of ['tlsSettings', 'realitySettings']) if (merged[k] && st.fp) merged[k] = { ...merged[k], fingerprint: st.fp };
    return merged;
  }
  return out;
}

export function buildOutbound(server, tag, warnings) {
  switch (server.protocol) {
    case 'vless':
      return { tag, protocol: 'vless', streamSettings: streamSettings(server), settings: {
        vnext: [{ address: server.address, port: server.port, users: [{
          id: server.uuid, encryption: server.encryption || 'none', flow: server.flow || undefined }] }] } };
    case 'vmess':
      return { tag, protocol: 'vmess', streamSettings: streamSettings(server), settings: {
        vnext: [{ address: server.address, port: server.port, users: [{
          id: server.uuid, alterId: 0, security: server.security || 'auto' }] }] } };
    case 'trojan':
      return { tag, protocol: 'trojan', streamSettings: streamSettings(server), settings: {
        servers: [{ address: server.address, port: server.port, password: server.password }] } };
    case 'shadowsocks':
      return { tag, protocol: 'shadowsocks', settings: { servers: [{
        address: server.address, port: server.port, method: server.method, password: server.password }] } };
    case 'wireguard':
      return { tag, protocol: 'wireguard', settings: {
        secretKey: server.privateKey, address: server.localAddresses, mtu: server.mtu || 1280,
        reserved: server.reserved || undefined,
        peers: [{ publicKey: server.publicKey, endpoint: `${server.address.includes(':') ? `[${server.address}]` : server.address}:${server.port}`,
          allowedIPs: ['0.0.0.0/0', '::/0'], keepAlive: 25 }] } };
    default:
      warnings.push(`Сервер «${server.name}» (${server.protocol}) Xray не поддерживает, для него нужен sing-box.`);
      return null;
  }
}

// Автовыбор из JSON-подписки: узлы балансировщика как есть (Xray сам их запустит), теги с префиксом,
// чтобы не пересечься с нашими; сам балансировщик называется tag, правила на него переводятся в balancerTag.
export function buildGroup(grp, tag) {
  const pre = `${tag}-g-`;
  const map = (t) => (t == null ? t : pre + t);
  const outbounds = grp.outbounds.map((o) => {
    const c = JSON.parse(JSON.stringify(o));
    c.tag = map(o.tag);
    if (c.streamSettings?.sockopt?.dialerProxy) c.streamSettings.sockopt.dialerProxy = map(c.streamSettings.sockopt.dialerProxy);
    if (c.proxySettings?.tag) c.proxySettings.tag = map(c.proxySettings.tag);
    return c;
  });
  const selector = grp.balancer.selector.map(map);
  const strategy = grp.balancer.strategy ?? { type: 'leastPing' };
  const balancer = { tag, selector, strategy, ...(grp.balancer.fallbackTag && grp.outbounds.some((o) => o.tag === grp.balancer.fallbackTag) ? { fallbackTag: map(grp.balancer.fallbackTag) } : {}) };
  // пока замеры не пришли или все узлы упали, Xray отправил бы трафик в первый выход (бывает direct): запасной — первый узел группы
  if (!balancer.fallbackTag) {
    const first = outbounds.find((o) => selector.some((p) => p && String(o.tag ?? '').startsWith(p)));
    if (first) balancer.fallbackTag = first.tag;
  }
  const obs = grp.observatory ?? {};
  const probeUrl = obs.probeUrl || 'https://www.gstatic.com/generate_204';
  const probeInterval = obs.probeInterval || '1m';
  const watch = strategy.type === 'leastLoad'
    ? { burstObservatory: { subjectSelector: selector, pingConfig: { destination: probeUrl, interval: probeInterval, timeout: '5s', sampling: 2 } } }
    : { observatory: { subjectSelector: selector, probeUrl, probeInterval, enableConcurrency: true } };
  return { outbounds, balancer, watch };
}

// Сервер + его мосты: tag, tag-via1, … Каждый звено ходит через следующее (dialerProxy).
export function buildChain(server, tag, byId, warnings) {
  const chain = chainOf(server, byId);
  const out = [];
  chain.forEach((srv, i) => {
    const ob = buildOutbound(srv, i === 0 ? tag : `${tag}-via${i}`, warnings);
    if (!ob) throw new Error(`«${srv.name}» не получится запустить в Xray.`);
    if (i + 1 < chain.length) {
      ob.streamSettings = { ...(ob.streamSettings ?? { network: 'tcp' }), sockopt: { dialerProxy: `${tag}-via${i + 1}` } };
    }
    out.push(ob);
  });
  return out;
}

function dnsAddress(d, local, warnings) {
  const a = d.address;
  if (d.type === 'DoH') return local ? a.replace(/^https:\/\//, 'https+local://') : a;
  if (d.type === 'TCP') return `${local ? 'tcp+local' : 'tcp'}://${a}`;
  if (d.type === 'DoT') {
    warnings.push(`DoT (${a}) в Xray напрямую не поддерживается, использован DNS по TCP.`);
    return `${local ? 'tcp+local' : 'tcp'}://${a}`;
  }
  return a; // DoU: обычный UDP, маршрут решают правила
}

function ruleFor(entries, outboundTag) {
  const domain = entries.filter((e) => !isIpEntry(e));
  const ip = entries.filter(isIpEntry);
  const out = [];
  if (domain.length) out.push({ type: 'field', domain, outboundTag });
  if (ip.length) out.push({ type: 'field', ip, outboundTag });
  return out;
}

// Что никогда не должно идти через туннель: рассылки, Tailscale/Radmin/Hamachi, служебные адреса
export const MESH_DIRECT_IPS = ['224.0.0.0/4', '255.255.255.255/32', 'ff00::/8', 'fe80::/10', '169.254.0.0/16',
  '100.64.0.0/10', 'fd7a:115c:a1e0::/48', '26.0.0.0/8', '25.0.0.0/8'];

const isIpHost = (h) => /^[0-9.]+$/.test(h) || String(h).includes(':');
export function hostsOf(outbounds) {
  const set = new Set();
  for (const o of outbounds) {
    if (typeof o.settings?.address === 'string') set.add(o.settings.address); // новый «плоский» формат Xray
    for (const v of o.settings?.vnext ?? []) set.add(v.address);
    for (const v of o.settings?.servers ?? []) set.add(v.address);
    for (const p of o.settings?.peers ?? []) set.add(String(p.endpoint).replace(/:\d+$/, '').replace(/^\[|\]$/g, ''));
  }
  return [...set].filter((h) => h && !isIpHost(h));
}

export function generateXrayConfig({ profile, servers, selectedServerId, apps = [], settings = {}, resolved = {}, bindAddress = null }) {
  const s = defaults(settings);
  const warnings = [];
  const byId = new Map(servers.map((x) => [x.id, x]));

  const selected = byId.get(selectedServerId);
  if (!selected) throw new Error('Выбранный сервер не найден');
  const group = selected.group?.xray ? buildGroup(selected.group.xray, TAGS.proxy) : null;
  if (group) warnings.push(`Автовыбор: ${group.balancer.selector.length > 1 ? 'узлы' : 'узел'} из подписки, Xray сам держит соединение через самый быстрый (${group.balancer.strategy.type}).`);
  const outbounds = [
    ...(group ? group.outbounds : buildChain(selected, TAGS.proxy, byId, warnings)),
    { tag: TAGS.direct, protocol: 'freedom', streamSettings: { sockopt: { domainStrategy: 'UseIP' } } },
    { tag: TAGS.block, protocol: 'blackhole' },
    { tag: TAGS.dnsOut, protocol: 'dns' },
  ];

  // --- привязка серверов к доменам ---
  const bindingRules = [];
  for (const b of profile.serverBindings) {
    const srv = byId.get(b.server);
    if (!srv) { warnings.push(`Привязка: сервер ${b.server} не найден, правило пропущено.`); continue; }
    const tag = `srv-${srv.id}`;
    if (!outbounds.some((o) => o.tag === tag)) {
      try { outbounds.push(...buildChain(srv, tag, byId, warnings)); } catch (e) { warnings.push(`Привязка «${srv.name}» пропущена: ${e.message}`); continue; }
    }
    bindingRules.push(...ruleFor(b.match.map((m) => m.trim()), tag));
  }

  // --- серверы для отдельных приложений ---
  const appTag = new Map();
  for (const a of apps) {
    if (!a.serverId || !['vpn', 'proxy'].includes(a.mode)) continue;
    const srv = byId.get(a.serverId);
    if (!srv) { warnings.push(`${a.exe}: выбранный сервер не найден, использован общий.`); continue; }
    const tag = srv.id === selected.id ? TAGS.proxy : `srv-${srv.id}`;
    if (!outbounds.some((o) => o.tag === tag)) {
      try { outbounds.push(...buildChain(srv, tag, byId, warnings)); } catch (e) { warnings.push(`${a.exe}: сервер «${srv.name}» не запускается в Xray (${e.message}), использован общий.`); continue; }
    }
    appTag.set(a.exe, tag);
  }

  // --- входящие ---
  const fakeDns = profile.fakeDns;
  const routeOnly = fakeDns ? false : s.sniffing.routeOnly;
  if (fakeDns && s.sniffing.routeOnly) {
    warnings.push('FakeDNS включён: «снифинг только для маршрутов» отключён, иначе адрес назначения останется фейковым.');
  }
  const sniffing = s.sniffing.enabled ? {
    enabled: true,
    destOverride: ['http', 'tls', ...(s.sniffing.quic ? ['quic'] : []), ...(fakeDns ? ['fakedns'] : [])],
    routeOnly,
    domainsExcluded: s.sniffing.excludedDomains.length ? s.sniffing.excludedDomains : undefined,
  } : undefined;

  const inbounds = [];
  if (s.tun.enabled) {
    const v4only = s.ipType === 'ipv4';
    inbounds.push({
      tag: TAGS.tun, port: 0, protocol: 'tun', sniffing,
      settings: {
        name: s.tun.name, mtu: s.tun.mtu,
        gateway: v4only ? ['172.19.0.1/30'] : ['172.19.0.1/30', 'fc00::1/64'], // не 10.0.0.0/16: такие адреса бывают у домашних роутеров (198.18.x занят FakeDNS Xray)
        dns: ['1.1.1.1', '8.8.8.8'],
        autoSystemRoutingTable: v4only ? ['0.0.0.0/0'] : ['0.0.0.0/0', '::/0'],
        autoOutboundsInterface: 'auto',
      },
    });
  }
  if (s.systemProxy.enabled) {
    inbounds.push(
      { tag: TAGS.socks, listen: s.systemProxy.listen, port: s.systemProxy.socksPort, protocol: 'socks', settings: { udp: true }, sniffing },
      { tag: TAGS.http, listen: s.systemProxy.listen, port: s.systemProxy.httpPort, protocol: 'http', sniffing },
    );
  }
  if (!inbounds.length) throw new Error('Включите хотя бы один режим: TUN или системный прокси');
  if (s.probe) inbounds.push({ tag: TAGS.probeIn, listen: '127.0.0.1', port: s.probe.port, protocol: 'http' });
  if (s.api) inbounds.push({ tag: TAGS.apiIn, listen: '127.0.0.1', port: s.api.port, protocol: 'dokodemo-door', settings: { address: '127.0.0.1' } });

  // --- правила маршрутизации ---
  const rules = [];
  if (s.api) rules.push({ type: 'field', inboundTag: [TAGS.apiIn], outboundTag: 'api' });
  if (s.probe) rules.push({ type: 'field', inboundTag: [TAGS.probeIn], outboundTag: TAGS.proxy });
  if (s.tun.enabled) rules.push({ type: 'field', inboundTag: [TAGS.tun], port: '53', network: 'udp', outboundTag: TAGS.dnsOut });
  if (profile.excludedRoutes.length) rules.push({ type: 'field', ip: profile.excludedRoutes, outboundTag: TAGS.direct });
  if (s.bypassMesh) {
    rules.push({ type: 'field', ip: MESH_DIRECT_IPS, outboundTag: TAGS.direct });
    rules.push({ type: 'field', network: 'udp', port: '41641', outboundTag: TAGS.direct }); // Tailscale. STUN (3478) — нет: голос в играх (Roblox, Discord) узнаёт через него адрес и рвётся, если STUN идёт мимо VPN, а звук через VPN
  }

  // 1) выбор пользователя по приложениям, приоритет выше всех правил
  rules.push(...appRules(apps, TAGS, (a) => appTag.get(a.exe) ?? TAGS.proxy));

  // 1а) домены и адреса, которые обрабатывает Zapret: мимо туннеля в любом режиме
  const forced = [...s.forceDirect.domains.map((d) => (/^(domain|full|regexp|keyword|geosite):/i.test(d) ? d : `domain:${d}`)), ...s.forceDirect.ips];
  if (forced.length) rules.push(...ruleFor(forced, TAGS.direct));

  // 2) правила профиля (только в режиме «Правила»)
  if (s.mode === 'rules') {
    const groups = { block: TAGS.block, direct: TAGS.direct, proxy: TAGS.proxy };
    let bindingsDone = false;
    for (const g of profile.routeOrder) {
      if (!groups[g]) continue;
      if (g !== 'block' && !bindingsDone) { rules.push(...bindingRules); bindingsDone = true; }
      const r = profile.rules[g];
      rules.push(...ruleFor([...r.domains, ...r.ips], groups[g]));
    }
    if (!bindingsDone) rules.push(...bindingRules);
  }

  // 3) всё остальное
  const finalTag = s.mode === 'global' || profile.globalProxy ? TAGS.proxy : TAGS.direct;
  rules.push({ type: 'field', network: 'tcp,udp', outboundTag: finalTag });

  // --- DNS ---
  // принудительно «напрямую» — тоже местный DNS: CDN отдаст ближайший к вам узел
  const directDomains = [...profile.rules.direct.domains, ...forced].filter((e) => !isIpEntry(e));
  const dnsServers = [];
  // Адреса самих серверов нельзя искать через VPN: иначе курица и яйцо (DNS ждёт туннель, туннель ждёт DNS)
  const serverHosts = hostsOf(outbounds);
  if (serverHosts.length) dnsServers.push({ address: dnsAddress(profile.localDns, true, warnings), domains: serverHosts.map((h) => `full:${h}`), skipFallback: true });
  if (s.bypassMesh) dnsServers.push({ address: '100.100.100.100', domains: ['domain:ts.net'], skipFallback: true });
  if (directDomains.length) {
    dnsServers.push({ address: dnsAddress(profile.localDns, true, warnings), domains: directDomains, skipFallback: true });
  }
  if (fakeDns) dnsServers.push('fakedns');
  dnsServers.push(dnsAddress(profile.remoteDns, false, warnings));

  const config = {
    log: { loglevel: s.logLevel, ...(s.accessLogFile ? { access: s.accessLogFile } : s.accessLog ? {} : { access: 'none' }) },
    ...(s.api ? {
      api: { tag: 'api', services: ['StatsService'] }, stats: {},
      policy: { system: { statsInboundUplink: true, statsInboundDownlink: true, statsOutboundUplink: true, statsOutboundDownlink: true } },
    } : {}),
    dns: { hosts: { ...(profile.dnsHosts ?? {}), ...Object.fromEntries(serverHosts.filter((h) => resolved[h]?.length).map((h) => [h, resolved[h]])) }, servers: dnsServers, queryStrategy: { ipv4: 'UseIPv4' }[s.ipType] ?? 'UseIP' },
    ...(fakeDns ? { fakedns: [{ ipPool: '198.18.0.0/15', poolSize: 65535 }, { ipPool: 'fc00::/18', poolSize: 65535 }] } : {}),
    inbounds,
    outbounds,
    routing: { domainStrategy: profile.domainStrategy, rules },
  };
  if (group) {
    // в Xray на балансировщик ссылаются balancerTag, а не outboundTag
    for (const r of rules) if (r.outboundTag === TAGS.proxy) { delete r.outboundTag; r.balancerTag = TAGS.proxy; }
    config.routing.balancers = [group.balancer];
    Object.assign(config, group.watch);
  }

  if (apps.some((a) => a.mode !== 'default')) warnings.push('Правила по процессам: проверьте на вашей версии Xray на Windows, в некоторых релизах сопоставление ломалось при включённом снифинге.');

  // для проверки серверов: исходящие привязываются к физическому адаптеру, чтобы не попасть в чужой TUN
  if (bindAddress) for (const o of outbounds) if (!['freedom', 'blackhole', 'dns'].includes(o.protocol)) o.sendThrough = bindAddress;

  return {
    config: JSON.parse(JSON.stringify(config)), // убирает undefined
    warnings,
    meta: { tun: s.tun.enabled ? s.tun.name : null, socksPort: s.systemProxy.enabled ? s.systemProxy.socksPort : null, httpPort: s.systemProxy.enabled ? s.systemProxy.httpPort : null, apiPort: s.api ? s.api.port : null, probePort: s.probe ? s.probe.port : null },
  };
}
