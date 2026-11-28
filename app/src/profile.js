// Общий (не привязанный к ядру) формат профиля маршрутизации + импорт incy://routing/...

export const DNS_TYPES = ['DoH', 'DoT', 'DoU', 'TCP'];

export const GEO_IP_URL = 'https://raw.githubusercontent.com/runetfreedom/russia-v2ray-rules-dat/release/geoip.dat';
export const GEO_SITE_URL = 'https://raw.githubusercontent.com/runetfreedom/russia-v2ray-rules-dat/release/geosite.dat';
// Старые базы Loyalsoldier не знают ru-blocked: такие профили переводим на runetfreedom
export const OLD_GEO = /Loyalsoldier\/v2ray-rules-dat/;

export function defaultProfile() {
  return {
    name: 'Default',
    globalProxy: true, // что не попало ни в одно правило -> через VPN
    routeOrder: ['block', 'direct', 'proxy'],
    domainStrategy: 'AsIs', // AsIs | IPIfNonMatch | IPOnDemand
    fakeDns: false,
    remoteDns: { type: 'DoH', address: 'https://1.1.1.1/dns-query' },
    localDns: { type: 'DoU', address: '77.88.8.8' },
    dnsHosts: {},
    rules: {
      direct: { domains: [], ips: [] },
      proxy: { domains: [], ips: [] },
      block: { domains: [], ips: [] },
    },
    // Привязка серверов: [{ match: ['geosite:openai', 'domain:x.com'], server: '<server id>' }]
    serverBindings: [],
    // Эти адреса всегда идут мимо туннеля
    excludedRoutes: [
      '100.64.0.0/10', '172.16.0.0/12', '192.168.0.0/16', '224.0.0.0/4', '255.255.255.255',
    ],
    geo: {
      // runetfreedom: всё из v2fly/Loyalsoldier + списки блокировок в России (ru-blocked, ru-available-only-inside); те же имена, что и в наборах sing-box
      geoipUrl: GEO_IP_URL,
      geositeUrl: GEO_SITE_URL,
      updateIntervalHours: 12,
    },
  };
}

const toBool = (v) => v === true || String(v).toLowerCase() === 'true';

// geoip:RU -> geoip:ru, geosite:Category-Ads -> geosite:category-ads
export function normalizeEntry(raw) {
  const e = String(raw).trim();
  if (/^geo(ip|site):/i.test(e)) {
    const i = e.indexOf(':');
    return e.slice(0, i).toLowerCase() + ':' + e.slice(i + 1).toLowerCase();
  }
  return e;
}

export function isIpEntry(e) {
  return /^geoip:/i.test(e) || /^[0-9a-f:.]+(\/\d{1,3})?$/i.test(e);
}

function pickDns(type, addresses, fallbackDomain, fallbackIp) {
  const t = DNS_TYPES.includes(type) ? type : 'DoU';
  let address = addresses?.[t];
  if (!address) address = t === 'DoH' ? fallbackDomain : fallbackIp;
  return { type: t, address: String(address || '').trim() };
}

function decodeB64(str) {
  const s = str.trim().replace(/-/g, '+').replace(/_/g, '/');
  return Buffer.from(s + '='.repeat((4 - (s.length % 4)) % 4), 'base64').toString('utf8');
}

export function importIncyRouting(input) {
  let text = input.trim();
  const m = text.match(/^incy:\/\/routing\/(?:add|onadd)\/(.+)$/s);
  if (m) text = decodeB64(m[1]);
  else if (!text.startsWith('{')) text = decodeB64(text);
  const d = JSON.parse(text);

  const p = defaultProfile();
  p.name = d.Name || 'Imported';
  p.globalProxy = d.GlobalProxy === undefined ? true : toBool(d.GlobalProxy);
  p.routeOrder = String(d.RouteOrder || 'block-direct-proxy').split('-');
  p.domainStrategy = d.DomainStrategy || 'AsIs';
  p.fakeDns = toBool(d.FakeDNS);
  p.remoteDns = pickDns(d.RemoteDNSType, d.remoteDnsAddresses, d.RemoteDNSDomain, d.RemoteDNSIP);
  p.localDns = pickDns(d.DomesticDNSType, d.domesticDnsAddresses, d.DomesticDNSDomain, d.DomesticDNSIP);
  p.dnsHosts = d.DnsHosts || {};

  const sites = (a) => (a || []).map(normalizeEntry);
  p.rules.direct = { domains: sites(d.DirectSites), ips: sites(d.DirectIp) };
  p.rules.proxy = { domains: sites(d.ProxySites), ips: sites(d.ProxyIp) };
  p.rules.block = { domains: sites(d.BlockSites), ips: sites(d.BlockIp) };

  p.geo = {
    geoipUrl: d.Geoipurl || p.geo.geoipUrl,
    geositeUrl: d.Geositeurl || p.geo.geositeUrl,
    updateIntervalHours: d.geoUpdateIntervalHours || 12,
  };
  return p;
}
