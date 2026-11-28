// TLS-отпечаток (uTLS) под браузер, которым человек пользуется по умолчанию.
// Трафик к серверу выглядит как обычные запросы этого браузера: так незаметнее для DPI,
// чем один и тот же «chrome» у всех клиентов VPN.
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';

const run = promisify(execFile);
export const FP_CHOICES = ['chrome', 'firefox', 'edge', 'safari', 'ios', 'android', 'randomized'];

// ProgId / desktop-файл / bundle id браузера → отпечаток uTLS
export function fpForBrowser(id) {
  const s = String(id ?? '').toLowerCase();
  if (!s) return null;
  if (/msedge|microsoft[- ]?edge|com\.microsoft\.edgemac|appx90nv/.test(s)) return { fp: 'edge', name: 'Microsoft Edge' };
  if (/firefox|librewolf|waterfox|zen|floorp|mozilla/.test(s)) return { fp: 'firefox', name: 'Firefox' };
  if (/safari|com\.apple\./.test(s)) return { fp: 'safari', name: 'Safari' };
  if (/yandex/.test(s)) return { fp: 'chrome', name: 'Яндекс Браузер' };
  if (/brave/.test(s)) return { fp: 'chrome', name: 'Brave' };
  if (/opera/.test(s)) return { fp: 'chrome', name: 'Opera' };
  if (/vivaldi/.test(s)) return { fp: 'chrome', name: 'Vivaldi' };
  if (/chrom|google/.test(s)) return { fp: 'chrome', name: 'Google Chrome' };
  return null;
}

async function defaultBrowserId() {
  try {
    if (process.platform === 'win32') {
      const { stdout } = await run('reg', ['query', 'HKCU\\Software\\Microsoft\\Windows\\Shell\\Associations\\UrlAssociations\\https\\UserChoice', '/v', 'ProgId'], { windowsHide: true, timeout: 4000 });
      return /ProgId\s+REG_SZ\s+(\S+)/i.exec(stdout)?.[1] ?? '';
    }
    if (process.platform === 'darwin') {
      const { stdout } = await run('defaults', ['read', 'com.apple.LaunchServices/com.apple.launchservices.secure', 'LSHandlers'], { timeout: 4000 });
      const m = /LSHandlerRoleAll = "([^"]+)";\s*LSHandlerURLScheme = https;/i.exec(stdout) ?? /LSHandlerURLScheme = https;[^}]*LSHandlerRoleAll = "([^"]+)"/i.exec(stdout);
      return m?.[1] ?? 'com.apple.safari';
    }
    const { stdout } = await run('xdg-settings', ['get', 'default-web-browser'], { timeout: 4000 });
    return stdout.trim();
  } catch { return process.platform === 'darwin' ? 'com.apple.safari' : ''; }
}

let cached = null;
// { fp, name, id } — отпечаток браузера по умолчанию; если не понять — Chrome, он самый частый
export async function detectBrowserFp({ force = false } = {}) {
  if (cached && !force) return cached;
  const id = await defaultBrowserId();
  cached = { ...(fpForBrowser(id) ?? { fp: 'chrome', name: 'не определён (Chrome — самый частый)' }), id };
  return cached;
}

// подставить отпечаток в TLS/REALITY серверов. mode: 'auto' — браузер по умолчанию, 'server' — как в подписке, иначе конкретный
export function applyFingerprint(servers, mode, browserFp) {
  if (!mode || mode === 'server') return servers;
  const fp = mode === 'auto' ? browserFp : mode;
  if (!FP_CHOICES.includes(fp)) return servers;
  return servers.map((x) => {
    if (x.shadowTls) return { ...x, shadowTls: { ...x.shadowTls, fp } }; // ShadowTLS тоже показывает TLS-отпечаток
    return x.stream && ['tls', 'reality'].includes(x.stream.security) ? { ...x, stream: { ...x.stream, fp } } : x;
  });
}
