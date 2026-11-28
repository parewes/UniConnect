// JSON-подписки: панель отдаёт не ссылки, а готовые конфиги.
//  • Xray (v2rayN, Happ, INCY, Marzban «v2ray-json»): массив полных конфигов, имя сервера в «remarks»,
//    сервер — в outbounds (иногда несколько, с балансировщиком «АВТО»).
//  • sing-box: объект или массив с outbounds (type: vless, hysteria2, …).
// Из каждого конфига берём серверы, а правила маршрутизации — отдельно, чтобы их можно было включить профилем.
import { createHash } from 'node:crypto';

const hash = (s) => createHash('sha1').update(s).digest('hex').slice(0, 8);
const SERVICE = new Set(['freedom', 'blackhole', 'dns', 'loopback', 'direct', 'block', 'selector', 'urltest']);
const list = (v) => (Array.isArray(v) ? v : v == null || v === '' ? [] : [v]);
const csv = (v) => list(v).join(',');

/* ---------- Xray ---------- */
function xrayStream(ss = {}) {
  const net = { raw: 'tcp', splithttp: 'xhttp', h2: 'http' }[ss.network] ?? ss.network ?? 'tcp';
  const tls = ss.tlsSettings ?? {};
  const rl = ss.realitySettings ?? {};
  const x = ss.xhttpSettings ?? ss.splithttpSettings ?? {};
  const ws = ss.wsSettings ?? {};
  const hu = ss.httpupgradeSettings ?? {};
  const pick = { xhttp: x, ws, httpupgrade: hu }[net] ?? {};
  return {
    network: net,
    security: ss.security || 'none',
    sni: tls.serverName || rl.serverName || '',
    fp: tls.fingerprint || rl.fingerprint || '',
    alpn: csv(tls.alpn),
    allowInsecure: !!tls.allowInsecure,
    reality: { pbk: rl.publicKey || rl.password || '', sid: rl.shortId || '', spx: rl.spiderX || '' },
    path: pick.path || '',
    host: pick.host || pick.headers?.Host || pick.headers?.host || '',
    mode: x.mode || '',
    serviceName: ss.grpcSettings?.serviceName || '',
    authority: ss.grpcSettings?.authority || '',
    ...(net === 'xhttp' && x.extra ? { extra: x.extra } : {}),
    ...(net === 'xdrive' ? { extra: ss.xdriveSettings ?? {} } : {}),
    ...(['kcp', 'mkcp'].includes(net) ? { seed: (ss.kcpSettings ?? {}).seed || '', headerType: ss.kcpSettings?.header?.type || '' } : {}),
    ...(net === 'tcp' && (ss.rawSettings ?? ss.tcpSettings)?.header?.type === 'http' ? (() => {
      const r = (ss.rawSettings ?? ss.tcpSettings).header.request ?? {};
      return { headerType: 'http', path: csv(r.path), host: csv(r.headers?.Host ?? r.headers?.host) };
    })() : {}),
    // настройки из подписки целиком: Xray получит их без потерь (finalmask, sockopt и всё, чего нет в полях выше)
    xray: ss,
  };
}

function xrayServer(o) {
  const s = o.settings ?? {};
  const v = s.vnext?.[0] ?? s.servers?.[0] ?? s; // старый формат vnext/servers и новый «плоский»
  const user = v.users?.[0] ?? v;
  const base = { address: v.address, port: Number(v.port) };
  switch (o.protocol) {
    case 'vless':
      return { ...base, protocol: 'vless', uuid: user.id, flow: user.flow || '', encryption: user.encryption && user.encryption !== 'none' ? user.encryption : undefined, stream: xrayStream(o.streamSettings) };
    case 'vmess':
      return { ...base, protocol: 'vmess', uuid: user.id, security: user.security || 'auto', stream: xrayStream(o.streamSettings) };
    case 'trojan':
      return { ...base, protocol: 'trojan', password: v.password ?? user.password, stream: xrayStream(o.streamSettings) };
    case 'shadowsocks':
      return { ...base, protocol: 'shadowsocks', method: v.method, password: v.password };
    case 'hysteria':
    case 'hysteria2': {
      const ss = o.streamSettings ?? {};
      const hy = ss.hysteriaSettings ?? {};
      const tls = ss.tlsSettings ?? {};
      return { ...base, protocol: 'hysteria2', password: hy.auth ?? hy.password ?? s.password ?? '', sni: tls.serverName || '',
        insecure: !!tls.allowInsecure, alpn: csv(tls.alpn), obfs: hy.obfs?.type ?? '', obfsPassword: hy.obfs?.password ?? '' };
    }
    case 'wireguard': {
      const p = s.peers?.[0] ?? {};
      const [host, port] = String(p.endpoint ?? '').split(/:(?=\d+$)/);
      return { address: host, port: Number(port), protocol: 'wireguard', privateKey: s.secretKey, publicKey: p.publicKey,
        localAddresses: list(s.address).length ? list(s.address) : ['172.16.0.2/32'],
        reserved: Array.isArray(s.reserved) && s.reserved.length === 3 ? s.reserved : null, mtu: Number(s.mtu) || 1280 };
    }
    default:
      return null;
  }
}

/* ---------- sing-box ---------- */
function sbStream(o) {
  const t = o.transport ?? {};
  const tls = o.tls ?? {};
  const net = { http: 'http', ws: 'ws', grpc: 'grpc', httpupgrade: 'httpupgrade' }[t.type] ?? 'tcp';
  return {
    network: net,
    security: tls.reality?.enabled ? 'reality' : tls.enabled ? 'tls' : 'none',
    sni: tls.server_name || '',
    fp: tls.utls?.fingerprint || '',
    alpn: csv(tls.alpn),
    allowInsecure: !!tls.insecure,
    reality: { pbk: tls.reality?.public_key || '', sid: tls.reality?.short_id || '', spx: '' },
    path: t.path || '',
    host: t.headers?.Host || list(t.host)[0] || '',
    mode: '',
    serviceName: t.service_name || '',
  };
}

function sbServer(o) {
  const base = { address: o.server, port: Number(o.server_port) };
  const tls = o.tls ?? {};
  switch (o.type) {
    case 'vless': return { ...base, protocol: 'vless', uuid: o.uuid, flow: o.flow || '', stream: sbStream(o) };
    case 'vmess': return { ...base, protocol: 'vmess', uuid: o.uuid, security: o.security || 'auto', stream: sbStream(o) };
    case 'trojan': return { ...base, protocol: 'trojan', password: o.password, stream: sbStream(o) };
    case 'shadowsocks': return { ...base, protocol: 'shadowsocks', method: o.method, password: o.password,
      ...(o.plugin ? { plugin: { name: o.plugin, opts: o.plugin_opts || '' } } : {}), ...(o._shadowTls ? { shadowTls: o._shadowTls } : {}) };
    case 'hysteria2':
      return { ...base, protocol: 'hysteria2', password: o.password ?? '', sni: tls.server_name || '', insecure: !!tls.insecure,
        alpn: csv(tls.alpn), obfs: o.obfs?.type ?? '', obfsPassword: o.obfs?.password ?? '' };
    case 'tuic':
      return { ...base, protocol: 'tuic', uuid: o.uuid, password: o.password ?? '', sni: tls.server_name || '', insecure: !!tls.insecure,
        congestion: o.congestion_control || 'bbr', udpRelayMode: o.udp_relay_mode || 'native', alpn: csv(tls.alpn) || 'h3' };
    default: return null;
  }
}

/* ---------- правила маршрутизации из конфига Xray → профиль UniConnect ---------- */
export function xrayRouting(cfg) {
  const r = cfg?.routing;
  if (!Array.isArray(r?.rules)) return null;
  const proxyTags = new Set((cfg.outbounds ?? []).filter((o) => !SERVICE.has(o.protocol)).map((o) => o.tag));
  const blockTags = new Set((cfg.outbounds ?? []).filter((o) => o.protocol === 'blackhole').map((o) => o.tag));
  const directTags = new Set((cfg.outbounds ?? []).filter((o) => o.protocol === 'freedom').map((o) => o.tag));
  const out = { direct: { domains: [], ips: [] }, proxy: { domains: [], ips: [] }, block: { domains: [], ips: [] } };
  let catchAll = null;
  for (const rule of r.rules) {
    const to = rule.balancerTag || proxyTags.has(rule.outboundTag) ? 'proxy' : blockTags.has(rule.outboundTag) ? 'block' : directTags.has(rule.outboundTag) ? 'direct' : null;
    if (!to) continue;
    const doms = list(rule.domain), ips = list(rule.ip);
    if (!doms.length && !ips.length) {
      if (!rule.protocol && !rule.port && !rule.inboundTag && !rule.source && catchAll == null) catchAll = to; // «всё остальное»
      continue;
    }
    out[to].domains.push(...doms);
    out[to].ips.push(...ips);
  }
  for (const g of Object.values(out)) { g.domains = [...new Set(g.domains)]; g.ips = [...new Set(g.ips)]; }
  // по умолчанию Xray отправляет неподошедшее в первый outbound — обычно это сервер
  const first = cfg.outbounds?.[0];
  const globalProxy = catchAll ? catchAll === 'proxy' : !first || !SERVICE.has(first.protocol);
  return { rules: out, globalProxy };
}

/* ---------- автовыбор: конфиг Xray с балансировщиком → один сервер «авто», как в INCY ---------- */
// Из конфига берём только то, что нужно для автовыбора: серверы, балансировщик и наблюдатель (пинг узлов).
// Входящие, DNS и правила остаются нашими (TUN, прокси, профиль маршрутизации).
export function xrayGroup(cfg) {
  const bals = Array.isArray(cfg?.routing?.balancers) ? cfg.routing.balancers.filter((b) => b?.tag && Array.isArray(b.selector) && b.selector.length) : [];
  if (!bals.length) return null;
  const rules = Array.isArray(cfg.routing.rules) ? cfg.routing.rules : [];
  // основной балансировщик — тот, куда уходит «всё остальное»; иначе первый
  const catchAll = [...rules].reverse().find((r) => r.balancerTag && !list(r.domain).length && !list(r.ip).length);
  const bal = bals.find((b) => b.tag === catchAll?.balancerTag) ?? bals[0];
  const outs = (cfg.outbounds ?? []).filter((o) => o?.tag && !SERVICE.has(o.protocol));
  const members = outs.filter((o) => bal.selector.some((p) => String(o.tag).startsWith(p)));
  if (members.length < 2) return null;
  // мосты участников (dialerProxy / proxySettings) тоже нужны
  const need = new Set(members.map((o) => o.tag));
  for (let grew = true; grew;) {
    grew = false;
    for (const o of outs) {
      const via = o.streamSettings?.sockopt?.dialerProxy ?? o.proxySettings?.tag;
      if (need.has(o.tag) && via && !need.has(via) && outs.some((x) => x.tag === via)) { need.add(via); grew = true; }
    }
  }
  const obs = cfg.observatory ?? cfg.burstObservatory ?? null;
  return {
    outbounds: outs.filter((o) => need.has(o.tag)),
    balancer: { selector: bal.selector, strategy: bal.strategy ?? { type: 'leastPing' }, fallbackTag: bal.fallbackTag },
    observatory: { probeUrl: obs?.probeURL ?? obs?.probeUrl ?? obs?.pingConfig?.destination ?? 'https://www.gstatic.com/generate_204', probeInterval: obs?.probeInterval ?? obs?.pingConfig?.interval ?? '1m' },
    members: members.map((o) => o.tag),
  };
}

/* ---------- разбор ---------- */
export function looksLikeJson(text) {
  const t = String(text).trim();
  return t.startsWith('{') || t.startsWith('[');
}

export function parseJsonSubscription(text) {
  let data;
  try { data = JSON.parse(String(text).trim().replace(/^﻿/, '')); } catch (e) {
    throw new Error(`Подписка отдаёт повреждённый JSON: ${e.message}`);
  }
  const configs = Array.isArray(data) ? data : Array.isArray(data?.configs) ? data.configs : [data];
  const servers = [];
  let skipped = 0, routing = null;
  const seen = new Set();
  configs.forEach((cfg, ci) => {
    if (!cfg || typeof cfg !== 'object') { skipped++; return; }
    const outs = Array.isArray(cfg.outbounds) ? cfg.outbounds : [cfg];
    const sb = outs.some((o) => o?.type && !o.protocol);
    const proxies = outs.filter((o) => o && !SERVICE.has(sb ? o.type : o.protocol));
    const title = String(cfg.remarks ?? cfg.name ?? '').trim();
    const group = sb ? null : xrayGroup(cfg);
    if (group) {
      // один сервер «авто»: для пинга и значков берём первый узел, а запускается весь балансировщик в Xray
      let first = null;
      for (const o of group.outbounds) { try { first = xrayServer(o); } catch { first = null; } if (first?.address && first.port) break; }
      if (first?.address && first.port) {
        const protocols = [...new Set(group.outbounds.filter((o) => group.members.includes(o.tag)).map((o) => (o.protocol === 'hysteria' ? 'hysteria2' : o.protocol)))];
        let id = hash(`jsongroup|${title}|${group.members.join(',')}|${first.address}`);
        while (seen.has(id)) id = hash(id + ci);
        seen.add(id);
        servers.push({ id, name: title || 'Авто', ...first, json: true, group: { count: group.members.length, protocols, strategy: group.balancer.strategy?.type ?? 'leastPing', xray: group } });
        if (!routing) routing = xrayRouting(cfg);
        return;
      }
    }
    let n = 0;
    if (sb) {
      // Shadowsocks поверх ShadowTLS: в sing-box это два outbound'а (ss с detour на shadowtls) — склеиваем в один сервер
      const byTag = new Map(outs.filter((o) => o?.tag).map((o) => [o.tag, o]));
      const used = new Set();
      for (const o of proxies) {
        const d = o.type === 'shadowsocks' && o.detour ? byTag.get(o.detour) : null;
        if (d?.type !== 'shadowtls') continue;
        used.add(d.tag);
        Object.assign(o, { server: d.server, server_port: d.server_port, detour: undefined,
          _shadowTls: { password: d.password || '', host: d.tls?.server_name || '', version: d.version || 3, fp: d.tls?.utls?.fingerprint || '' } });
      }
      for (let i = proxies.length - 1; i >= 0; i--) if (used.has(proxies[i].tag) || proxies[i].type === 'shadowtls') proxies.splice(i, 1);
    }
    for (const o of proxies) {
      let s = null;
      try { s = sb ? sbServer(o) : xrayServer(o); } catch { s = null; }
      if (!s || !s.address || !s.port) { skipped++; continue; }
      n++;
      const label = sb ? o.tag || title || s.address : title || o.tag || s.address;
      const name = !sb && proxies.length > 1 ? `${label} · ${n}` : label;
      // id стабилен между обновлениями подписки: тот же сервер — тот же id (выбор и мосты не слетают)
      let id = hash(`json|${s.protocol}|${s.address}|${s.port}|${s.uuid ?? s.password ?? ''}|${name}`);
      while (seen.has(id)) id = hash(id + ci);
      seen.add(id);
      servers.push({ id, name, ...s, json: true });
    }
    if (!routing && !sb) routing = xrayRouting(cfg);
  });
  return { servers, skipped, routing };
}
