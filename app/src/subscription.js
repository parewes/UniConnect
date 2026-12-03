// Загрузка и разбор подписок с панелей (3x-ui, Marzban, Remnawave и т.п.)
import { parseServerLink, parseAmneziaJson } from './links.js';
import { looksLikeJson, parseJsonSubscription } from './jsonsub.js';
import { looksLikeClash, parseClashYaml, parseTelegramProxy } from './clash.js';
import { parseWgConf } from './awg.js';

export function decodeMaybeBase64(text) {
  const t = text.trim();
  if (/^[a-z0-9]+:\/\//i.test(t)) return t;
  try {
    const d = Buffer.from(t.replace(/-/g, '+').replace(/_/g, '/'), 'base64').toString('utf8');
    if (/[a-z0-9]+:\/\//i.test(d) || looksLikeJson(d)) return d;
  } catch { /* не base64 */ }
  return t;
}

export function parseSubscriptionText(text) {
  const t = decodeMaybeBase64(text.replace(/^\uFEFF/, '').trim()); // файл .conf из Windows бывает с BOM
  // «[Interface]» тоже начинается с «[», поэтому конфиги WireGuard проверяем раньше JSON
  if (looksLikeJson(t) && !/^\s*\[Interface\]/i.test(t)) {
    // JSON AmneziaVPN (containers → awg → last_config с [Interface]) — один сервер AmneziaWG
    if (t.includes('"containers"') && t.includes('[Interface]')) { try { return { servers: [parseAmneziaJson(t)], skipped: 0 }; } catch { /* обычный JSON */ } }
    return parseJsonSubscription(t); // конфиги Xray или sing-box
  }
  if (looksLikeClash(t)) return parseClashYaml(t); // Clash / mihomo: все протоколы mihomo, включая AmneziaWG
  const servers = [], telegram = [];
  let skipped = 0;
  // конфиги WireGuard / AmneziaWG ([Interface] … [Peer] …) могут идти вперемешку со ссылками:
  // блок конфига тянется до следующего [Interface] или до первой строки-ссылки
  let block = null;
  const flush = () => {
    if (!block) return;
    try { servers.push(parseWgConf(block.join('\n'))); } catch { skipped++; }
    block = null;
  };
  for (const line of t.split(/\r?\n/)) {
    const l = line.trim();
    if (/^\s*\[Interface\]/i.test(l)) { flush(); block = [l]; continue; }
    if (block && !/^[a-z0-9]+:\/\//i.test(l)) { block.push(l); continue; }
    flush();
    if (!l) continue;
    const tg = parseTelegramProxy(l);
    if (tg) { telegram.push(tg); continue; }
    if (!/^[a-z0-9]+:\/\//i.test(l)) { skipped++; continue; }
    try { servers.push(parseServerLink(l)); } catch { skipped++; }
  }
  flush();
  return { servers, skipped, telegram };
}

// 'upload=1; download=2; total=3; expire=4'
export function parseUserInfo(header) {
  if (!header) return null;
  const out = {};
  for (const part of header.split(';')) {
    const [k, v] = part.split('=').map((x) => x.trim());
    if (k && v !== undefined && !Number.isNaN(Number(v))) out[k] = Number(v);
  }
  return Object.keys(out).length ? out : null;
}

function titleFrom(h) {
  if (!h) return '';
  if (h.startsWith('base64:')) return Buffer.from(h.slice(7), 'base64').toString('utf8');
  try { return decodeURIComponent(h); } catch { return h; }
}

const keyOf = (x) => `${x.protocol}|${String(x.address).toLowerCase()}|${x.port}`;
export const CLASH_UA = 'clash.meta/v1.19.34 mihomo/1.19.34';

// headers — дополнительные заголовки (HWID устройства для панелей с ограничением числа устройств)
export async function fetchSubscription(url, userAgent = 'v2rayN/7.0', headers = {}) {
  const get = (ua) => fetch(url, { headers: { 'User-Agent': ua, ...headers }, signal: AbortSignal.timeout(20000) });
  const res = await get(userAgent);
  if (!res.ok) throw new Error(`Подписка вернула HTTP ${res.status}`);
  const text = await res.text();
  let parsed;
  try { parsed = parseSubscriptionText(text); } catch (e) { parsed = { servers: [], skipped: 0, error: e }; }
  const servers = [...parsed.servers];
  // Панель отдала ссылки или JSON — спросим ещё формат Clash: только в нём бывают AmneziaWG, WireGuard, Hysteria v1, SSR и другие.
  // Из него берём лишь серверы, которых в основном ответе нет.
  let extra = 0;
  if (!looksLikeClash(decodeMaybeBase64(text)) && !/mihomo|clash/i.test(userAgent)) {
    try {
      const r2 = await get(CLASH_UA);
      const t2 = r2.ok ? decodeMaybeBase64(await r2.text()) : '';
      if (looksLikeClash(t2)) {
        const have = new Set(servers.map(keyOf));
        for (const x of parseClashYaml(t2).servers) if (!have.has(keyOf(x))) { servers.push(x); have.add(keyOf(x)); extra++; }
      }
    } catch { /* второй формат необязателен */ }
  }
  if (!servers.length) throw parsed.error ?? new Error('В подписке не найдено ни одного сервера, старый список не тронут.');
  return {
    servers, skipped: parsed.skipped, routing: parsed.routing ?? null, telegram: parsed.telegram ?? [], extraFromClash: extra,
    title: titleFrom(res.headers.get('profile-title')),
    userinfo: parseUserInfo(res.headers.get('subscription-userinfo')),
    intervalHours: Number(res.headers.get('profile-update-interval')) || 12,
    announce: titleFrom(res.headers.get('announce') ?? ''),
  };
}
