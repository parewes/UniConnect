// Системный прокси: Windows (реестр + WinINet), macOS (networksetup), Linux (GNOME/KDE).
// setSystemProxy возвращает { applied: [где включён], note?: подсказка, если включить было некуда }.
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';

const execP = promisify(execFile);
const BYPASS_WIN = 'localhost;127.*;10.*;172.16.*;172.17.*;172.18.*;172.19.*;172.2*;172.30.*;172.31.*;192.168.*;<local>';
export const BYPASS = ['localhost', '127.0.0.0/8', '::1', '10.0.0.0/8', '172.16.0.0/12', '192.168.0.0/16', '169.254.0.0/16', '*.local'];

/* ---------- Windows ---------- */
const KEY = 'HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings';
async function winRefresh(run) {
  const script = `
$sig = '[DllImport("wininet.dll")] public static extern bool InternetSetOption(IntPtr h, int o, IntPtr b, int l);'
$t = Add-Type -MemberDefinition $sig -Name W -Namespace N -PassThru
$t::InternetSetOption([IntPtr]::Zero, 39, [IntPtr]::Zero, 0) | Out-Null
$t::InternetSetOption([IntPtr]::Zero, 37, [IntPtr]::Zero, 0) | Out-Null`;
  await run('powershell', ['-NoProfile', '-NonInteractive', '-EncodedCommand', Buffer.from(script, 'utf16le').toString('base64')]);
}
const winReg = (run, name, type, value) => run('reg', ['add', KEY, '/v', name, '/t', type, '/d', String(value), '/f']);

/* ---------- macOS ---------- */
// «An asterisk (*) denotes that a network service is disabled.» — первая строка пояснение, «*» — выключенные службы
export function parseServices(text) {
  return String(text).split('\n').slice(1).map((l) => l.trim()).filter((l) => l && !l.startsWith('*'));
}

export function macCommands(services, host, http, socks, on) {
  const out = [];
  for (const sv of services) {
    if (on) {
      out.push(['-setwebproxy', sv, host, String(http)], ['-setsecurewebproxy', sv, host, String(http)]);
      if (socks) out.push(['-setsocksfirewallproxy', sv, host, String(socks)]);
      out.push(['-setproxybypassdomains', sv, ...BYPASS]);
    } else {
      out.push(['-setwebproxystate', sv, 'off'], ['-setsecurewebproxystate', sv, 'off'], ['-setsocksfirewallproxystate', sv, 'off']);
    }
  }
  return out;
}

const shq = (s) => `'${String(s).replace(/'/g, `'\\''`)}'`;

async function macApply(run, host, http, socks, on) {
  const { stdout } = await run('networksetup', ['-listallnetworkservices']);
  const cmds = macCommands(parseServices(stdout), host, http, socks, on);
  try {
    for (const c of cmds) await run('networksetup', c);
  } catch (e) {
    if (!/admin|privilege|authoriz/i.test(String(e.stderr || e.message))) throw e;
    // без прав администратора macOS не даёт менять сеть: один раз спрашиваем пароль на все команды
    const script = cmds.map((c) => ['/usr/sbin/networksetup', ...c].map(shq).join(' ')).join(' && ');
    await run('osascript', ['-e', `do shell script "${script.replace(/\\/g, '\\\\').replace(/"/g, '\\"')}" with administrator privileges with prompt "UniConnect: включить системный прокси"`]);
  }
  return ['macOS'];
}

/* ---------- Linux ---------- */
async function linuxApply(run, host, http, socks, on) {
  const applied = [];
  // GNOME, Cinnamon, MATE, Budgie, Unity — общая схема org.gnome.system.proxy
  try {
    const g = (k, v, schema = 'org.gnome.system.proxy') => run('gsettings', ['set', schema, k, v]);
    if (on) {
      await g('host', host, 'org.gnome.system.proxy.http'); await g('port', String(http), 'org.gnome.system.proxy.http');
      await g('host', host, 'org.gnome.system.proxy.https'); await g('port', String(http), 'org.gnome.system.proxy.https');
      if (socks) { await g('host', host, 'org.gnome.system.proxy.socks'); await g('port', String(socks), 'org.gnome.system.proxy.socks'); }
      await g('ignore-hosts', `[${BYPASS.map((b) => `'${b}'`).join(', ')}]`);
      await g('mode', 'manual');
    } else await g('mode', 'none');
    applied.push('GNOME');
  } catch { /* нет gsettings или схемы */ }
  // KDE Plasma 5/6
  for (const tool of ['kwriteconfig6', 'kwriteconfig5']) {
    try {
      const w = (k, v) => run(tool, ['--file', 'kioslaverc', '--group', 'Proxy Settings', '--key', k, v]);
      if (on) {
        await w('httpProxy', `http://${host} ${http}`); await w('httpsProxy', `http://${host} ${http}`);
        if (socks) await w('socksProxy', `socks://${host} ${socks}`);
        await w('NoProxyFor', BYPASS.join(','));
        await w('ProxyType', '1');
      } else await w('ProxyType', '0');
      await run('dbus-send', ['--type=signal', '/KIO/Scheduler', 'org.kde.KIO.Scheduler.reparseSlaveConfiguration', 'string:']).catch(() => {});
      applied.push('KDE');
      break;
    } catch { /* нет этой версии */ }
  }
  return applied;
}

/* ---------- общий вход ---------- */
export async function setSystemProxy(host, port, socks = null, { platform = process.platform, run = execP } = {}) {
  if (platform === 'win32') {
    await winReg(run, 'ProxyServer', 'REG_SZ', `${host}:${port}`);
    await winReg(run, 'ProxyOverride', 'REG_SZ', BYPASS_WIN);
    await winReg(run, 'ProxyEnable', 'REG_DWORD', 1);
    await winRefresh(run);
    return { applied: ['Windows'] };
  }
  if (platform === 'darwin') return { applied: await macApply(run, host, port, socks, true) };
  if (platform === 'linux') {
    const applied = await linuxApply(run, host, port, socks, true);
    return applied.length ? { applied } : { applied, note: `В этом окружении рабочего стола нет общего системного прокси. Включите TUN или укажите в программах прокси ${host}:${port} (HTTP)${socks ? ` / ${host}:${socks} (SOCKS)` : ''}.` };
  }
  return { applied: [] };
}

export async function clearSystemProxy({ platform = process.platform, run = execP } = {}) {
  if (platform === 'win32') { await winReg(run, 'ProxyEnable', 'REG_DWORD', 0); await winRefresh(run); return; }
  if (platform === 'darwin') { await macApply(run, '', 0, 0, false); return; }
  if (platform === 'linux') await linuxApply(run, '', 0, 0, false);
}

export async function isAdmin() {
  if (process.platform !== 'win32') return typeof process.getuid === 'function' && process.getuid() === 0;
  try { await execP('net', ['session']); return true; } catch { return false; }
}
