// Cloudflare WARP: регистрация устройства и готовый WireGuard-сервер (как делает wgcf).
// Ключи создаются здесь же, на вашем компьютере; в Cloudflare уходит только публичный ключ.
import { generateKeyPairSync, createHash } from 'node:crypto';

// Версия API и заголовок «подвижные»: если Cloudflare что-то поменяет, правится только этот список.
const API = [
  { path: 'v0a2158', client: 'a-7.21-0721' },
  { path: 'v0a2483', client: 'a-6.81-2410012252.0' },
  { path: 'v0a1922', client: 'a-6.3-1922' },
];
export const WARP_ENDPOINTS = ['162.159.192.1:2408', '162.159.193.1:2408', '162.159.195.1:2408', '188.114.97.1:2408', '188.114.96.1:2408'];
export const WARP_DEFAULT_ENDPOINT = WARP_ENDPOINTS[0];

export function generateWgKeys() {
  const { publicKey, privateKey } = generateKeyPairSync('x25519');
  const pub = publicKey.export({ type: 'spki', format: 'der' }).subarray(-32);
  const priv = privateKey.export({ type: 'pkcs8', format: 'der' }).subarray(-32);
  return { publicKey: pub.toString('base64'), privateKey: priv.toString('base64') };
}

export function parseEndpoint(text) {
  const t = String(text || '').trim() || WARP_DEFAULT_ENDPOINT;
  const m = t.match(/^\[?([^\]]+?)\]?:(\d{1,5})$/);
  if (!m) throw new Error('Адрес WARP-сервера: IP:порт, например 162.159.192.1:2408');
  return { address: m[1], port: Number(m[2]) };
}

// reserved = 3 байта из client_id (так WARP привязывает туннель к устройству)
export function reservedFrom(clientId) {
  if (!clientId) return null;
  const b = Buffer.from(clientId, 'base64');
  return b.length >= 3 ? [b[0], b[1], b[2]] : null;
}

export function warpServerFrom(resp, keys, endpoint) {
  const peer = resp?.config?.peers?.[0];
  const v4 = resp?.config?.interface?.addresses?.v4;
  const v6 = resp?.config?.interface?.addresses?.v6;
  if (!peer?.public_key || !v4) throw new Error('Cloudflare вернул неожиданный ответ. Попробуйте позже.');
  const { address, port } = parseEndpoint(endpoint);
  return {
    id: 'warp' + createHash('sha1').update(keys.publicKey).digest('hex').slice(0, 6),
    name: 'WARP (Cloudflare)',
    protocol: 'wireguard',
    warp: true,
    address, port,
    privateKey: keys.privateKey,
    publicKey: peer.public_key,
    localAddresses: [`${v4}/32`, ...(v6 ? [`${v6}/128`] : [])],
    reserved: reservedFrom(resp.config.client_id),
    mtu: 1280,
    warpDevice: { id: resp.id, token: resp.token },
  };
}

export async function registerWarp(endpoint = WARP_DEFAULT_ENDPOINT, fetchImpl = fetch) {
  const keys = generateWgKeys();
  let lastErr = null;
  for (const v of API) {
    try {
      const res = await fetchImpl(`https://api.cloudflareclient.com/${v.path}/reg`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'User-Agent': 'okhttp/3.12.1', 'CF-Client-Version': v.client },
        body: JSON.stringify({
          key: keys.publicKey, install_id: '', fcm_token: '', tos: new Date().toISOString(),
          type: 'Android', model: 'PC', locale: 'en_US',
        }),
        signal: AbortSignal.timeout(20000),
      });
      if (!res.ok) { lastErr = new Error(`Cloudflare ответил HTTP ${res.status}`); continue; }
      return warpServerFrom(await res.json(), keys, endpoint);
    } catch (e) { lastErr = e; }
  }
  throw new Error(`Не удалось зарегистрировать WARP: ${lastErr?.message ?? 'нет ответа'}. Если api.cloudflareclient.com недоступен, включите VPN на другом сервере и повторите.`);
}
