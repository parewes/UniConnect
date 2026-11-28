// Запуск вместе с Windows: задача планировщика «при входе в систему» с высшими правами,
// поэтому окно подтверждения UAC при каждом старте не появляется (приложению нужны права администратора для TUN).
import { execFile } from 'node:child_process';
import { promises as fs } from 'node:fs';
import path from 'node:path';

const TASK = 'UniConnect';
const win = process.platform === 'win32';
const run = (args) => new Promise((resolve) => execFile('schtasks', args, { windowsHide: true }, (err, stdout, stderr) => resolve({ ok: !err, out: `${stdout}${stderr}`.trim() })));

export async function isAutostart() {
  if (!win) return false;
  return (await run(['/Query', '/TN', TASK])).ok;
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
  if (!win) throw new Error('Автозапуск с системой доступен только в Windows.');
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
