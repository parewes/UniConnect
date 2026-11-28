// Запуск вместе с Windows: задача планировщика «при входе в систему» с высшими правами,
// поэтому окно подтверждения UAC при каждом старте не появляется (приложению нужны права администратора для TUN).
import { execFile } from 'node:child_process';
import { promises as fs } from 'node:fs';
import path from 'node:path';
import os from 'node:os';

const TASK = 'UniConnect';
const win = process.platform === 'win32';
const run = (args) => new Promise((resolve) => execFile('schtasks', args, { windowsHide: true }, (err, stdout, stderr) => resolve({ ok: !err, out: `${stdout}${stderr}`.trim() })));

/* ---------- macOS: LaunchAgent, Linux: ~/.config/autostart (XDG) ---------- */
export const LAUNCH_AGENT = 'com.uniconnect.app';
export const unixFile = (platform = process.platform, home = os.homedir()) => (platform === 'darwin'
  ? path.join(home, 'Library', 'LaunchAgents', `${LAUNCH_AGENT}.plist`)
  : path.join(process.env.XDG_CONFIG_HOME || path.join(home, '.config'), 'autostart', 'uniconnect.desktop'));

// что запускать: AppImage (Linux), иначе исполняемый файл Electron (UniConnect.app/Contents/MacOS/UniConnect)
export function unixTarget(env = process.env, execPath = process.execPath, versions = process.versions) {
  if (env.APPIMAGE) return env.APPIMAGE;
  if (versions.electron) return execPath;
  return null;
}

const xmlEsc = (s) => String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
export function unixEntry(target, platform = process.platform) {
  if (platform === 'darwin') {
    return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>${LAUNCH_AGENT}</string>
  <key>ProgramArguments</key>
  <array><string>${xmlEsc(target)}</string><string>--minimized</string></array>
  <key>RunAtLoad</key><true/>
  <key>ProcessType</key><string>Interactive</string>
</dict>
</plist>
`;
  }
  const q = /[\s"'\\]/.test(target) ? `"${target.replace(/(["\\`$])/g, '\\$1')}"` : target;
  return `[Desktop Entry]
Type=Application
Name=UniConnect
Comment=VPN client
Exec=${q} --minimized
Icon=uniconnect
Terminal=false
X-GNOME-Autostart-enabled=true
X-GNOME-Autostart-Delay=5
`;
}

export async function isAutostart() {
  if (!win) return fs.access(unixFile()).then(() => true, () => false);
  return (await run(['/Query', '/TN', TASK])).ok;
}

async function setUnixAutostart(on) {
  const file = unixFile();
  if (!on) { await fs.rm(file, { force: true }); return; }
  const target = unixTarget();
  if (!target) throw new Error('Автозапуск работает в установленной программе (UniConnect.app или AppImage), а не при запуске из исходников.');
  await fs.mkdir(path.dirname(file), { recursive: true });
  await fs.writeFile(file, unixEntry(target));
}

// Что запускать: UniConnect.exe рядом с папкой app, иначе «Запустить.bat»
export async function launchTarget(rootDir) {
  for (const name of ['UniConnect.exe', 'Запустить.bat']) {
    const file = path.join(rootDir, name);
    try { await fs.access(file); return file; } catch { /* дальше */ }
  }
  return null;
}

export function taskArgs(file) {
  const tr = `"${file}" --minimized`;
  return ['/Create', '/TN', TASK, '/TR', tr, '/SC', 'ONLOGON', '/RL', 'HIGHEST', '/DELAY', '0000:10', '/F'];
}

export async function setAutostart(on, rootDir) {
  if (!win) return setUnixAutostart(on);
  if (!on) {
    const r = await run(['/Delete', '/TN', TASK, '/F']);
    if (!r.ok && (await isAutostart())) throw new Error(`Не удалось убрать автозапуск: ${r.out.split('\n')[0]}`);
    return;
  }
  const file = await launchTarget(rootDir);
  if (!file) throw new Error('Не найден UniConnect.exe или «Запустить.bat» рядом с папкой app: автозапуск не к чему привязать.');
  const r = await run(taskArgs(file));
  if (!r.ok) throw new Error(`Не удалось создать задачу автозапуска (нужны права администратора): ${r.out.split('\n')[0]}`);
}
