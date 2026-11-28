// Загрузка и разбор подписок с панелей (3x-ui, Marzban, Remnawave и т.п.)
import { parseServerLink } from './links.js';
import { looksLikeJson, parseJsonSubscription } from './jsonsub.js';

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
  const t = decodeMaybeBase64(text.trim());
  if (looksLikeJson(t)) return parseJsonSubscription(t); // конфиги Xray или sing-box
  if (/^(proxies|proxy-groups|mixed-port|port):/m.test(t)) throw new Error('Подписка отдаёт конфиг Clash (YAML), этот формат пока не поддерживается. В настройках смените User-Agent подписки на v2rayN/7.0 и обновите её.');
  const servers = [];
  let skipped = 0;
  for (const line of t.split(/\r?\n/)) {
    const l = line.trim();
    if (!l) continue;
    if (!/^[a-z0-9]+:\/\//i.test(l)) { skipped++; continue; }
    try { servers.push(parseServerLink(l)); } catch { skipped++; }
  }
  return { servers, skipped };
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

export async function fetchSubscription(url, userAgent = 'v2rayN/7.0') {
  const res = await fetch(url, { headers: { 'User-Agent': userAgent }, signal: AbortSignal.timeout(20000) });
  if (!res.ok) throw new Error(`Подписка вернула HTTP ${res.status}`);
  const { servers, skipped, routing } = parseSubscriptionText(await res.text());
  if (!servers.length) throw new Error('В подписке не найдено ни одного сервера, старый список не тронут.');
  return {
    servers, skipped, routing: routing ?? null,
    title: titleFrom(res.headers.get('profile-title')),
    userinfo: parseUserInfo(res.headers.get('subscription-userinfo')),
    intervalHours: Number(res.headers.get('profile-update-interval')) || 12,
  };
}
