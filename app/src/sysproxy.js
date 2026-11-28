// Системный прокси Windows (реестр + уведомление WinINet). На других ОС ничего не делает.
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';

const run = promisify(execFile);
const KEY = 'HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings';
const win = process.platform === 'win32';

const reg = (name, type, value) => run('reg', ['add', KEY, '/v', name, '/t', type, '/d', String(value), '/f']);

async function refresh() {
  const script = `
$sig = '[DllImport("wininet.dll")] public static extern bool InternetSetOption(IntPtr h, int o, IntPtr b, int l);'
$t = Add-Type -MemberDefinition $sig -Name W -Namespace N -PassThru
$t::InternetSetOption([IntPtr]::Zero, 39, [IntPtr]::Zero, 0) | Out-Null
$t::InternetSetOption([IntPtr]::Zero, 37, [IntPtr]::Zero, 0) | Out-Null`;
  const enc = Buffer.from(script, 'utf16le').toString('base64');
  await run('powershell', ['-NoProfile', '-NonInteractive', '-EncodedCommand', enc]);
}

export async function setSystemProxy(host, port) {
  if (!win) return;
  await reg('ProxyServer', 'REG_SZ', `${host}:${port}`);
  await reg('ProxyOverride', 'REG_SZ', 'localhost;127.*;10.*;172.16.*;172.17.*;172.18.*;172.19.*;172.2*;172.30.*;172.31.*;192.168.*;<local>');
  await reg('ProxyEnable', 'REG_DWORD', 1);
  await refresh();
}

export async function clearSystemProxy() {
  if (!win) return;
  await reg('ProxyEnable', 'REG_DWORD', 0);
  await refresh();
}

export async function isAdmin() {
  if (!win) return typeof process.getuid === 'function' && process.getuid() === 0;
  try { await run('net', ['session']); return true; } catch { return false; }
}
