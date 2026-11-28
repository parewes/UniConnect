// Процессы и сетевые соединения Windows: кто запущен и к каким адресам подключён (для Zapret и списка приложений).
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { isPrivateIp } from './netutil.js';

const run = promisify(execFile);
const win = process.platform === 'win32';

// tasklist /fo csv /nh → [{ exe, pid }]
export function parseTasklist(text) {
  const out = [];
  for (const line of text.split(/\r?\n/)) {
    const m = line.match(/^"([^"]+)","(\d+)"/);
    if (m) out.push({ exe: m[1], pid: Number(m[2]) });
  }
  return out;
}

// netstat -ano → [{ proto, localIp, localPort, remoteIp, remotePort, pid }]. Состояния не разбираем: в некоторых локалях они переведены.
export function parseNetstat(text) {
  const out = [];
  const addr = (s) => {
    const m = s.match(/^\[(.+)\]:(\d+)$/) || s.match(/^([^:]+):(\d+)$/);
    return m ? { ip: m[1].replace(/%.*$/, ''), port: Number(m[2]) } : null;
  };
  for (const line of text.split(/\r?\n/)) {
    const t = line.trim().split(/\s+/);
    if (t.length < 4 || !/^(TCP|UDP)$/i.test(t[0])) continue;
    const proto = t[0].toLowerCase();
    const pid = Number(t[t.length - 1]);
    const local = addr(t[1]);
    const remote = proto === 'tcp' ? addr(t[2]) : null;
    if (!local || !Number.isFinite(pid)) continue;
    out.push({ proto, localIp: local.ip, localPort: local.port, remoteIp: remote?.ip ?? null, remotePort: remote?.port ?? null, pid });
  }
  return out;
}

export async function runningProcesses() {
  if (!win) {
    const { stdout } = await run('ps', ['-eo', 'pid=,comm=']);
    return stdout.split('\n').map((l) => l.trim().match(/^(\d+)\s+(.+)$/)).filter(Boolean).map((m) => ({ pid: Number(m[1]), exe: m[2] }));
  }
  const { stdout } = await run('tasklist', ['/fo', 'csv', '/nh'], { maxBuffer: 8 * 1024 * 1024 });
  return parseTasklist(stdout);
}

export async function runningExeSet() {
  return new Set((await runningProcesses()).map((p) => p.exe.toLowerCase()));
}

const isPublic = (ip) => ip && ip !== '0.0.0.0' && ip !== '::' && ip !== '::1' && !/^fe80:/i.test(ip) && !/^f[cd]/i.test(ip) && !isPrivateIp(ip) && !ip.startsWith('127.') && !ip.startsWith('169.254.') && !/^22[4-9]\.|^23\d\./.test(ip);

// Публичные адреса, к которым сейчас подключены процессы с заданными именами: { 'discord.exe': Set(ip) }
export async function remotesByExe(exes) {
  if (!win) return {};
  const wanted = new Set(exes.map((e) => e.toLowerCase()));
  const procs = (await runningProcesses()).filter((p) => wanted.has(p.exe.toLowerCase()));
  if (!procs.length) return {};
  const byPid = new Map(procs.map((p) => [p.pid, p.exe.toLowerCase()]));
  const { stdout } = await run('netstat', ['-ano', '-p', 'tcp'], { maxBuffer: 8 * 1024 * 1024 });
  const out = {};
  for (const c of parseNetstat(stdout)) {
    const exe = byPid.get(c.pid);
    if (!exe || !c.remoteIp || !isPublic(c.remoteIp)) continue;
    (out[exe] ??= new Set()).add(c.remoteIp);
  }
  return out;
}

// «Только имя файла» из пути, имени или командной строки: "C:\Games\Foo\foo.exe" --x → foo.exe
export function exeName(p) {
  let s = String(p ?? '').trim();
  const q = s.match(/^"([^"]*)"/);
  if (q) s = q[1];
  else { const m = s.match(/^(.*?\.exe)(?=\s|$)/i); if (m) s = m[1]; }
  return (s.split(/[\\/]/).pop() ?? '').trim();
}
