// Всё, что отличается между Windows, macOS и Linux: файлы ядер, права для TUN, подсказки.
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { promises as fs } from 'node:fs';

const run = promisify(execFile);
export const PLATFORM = process.platform; // win32 | darwin | linux
export const OS_NAME = { win32: 'Windows', darwin: 'macOS', linux: 'Linux' }[PLATFORM] ?? PLATFORM;

/* ---------- архивы ядер в релизах на GitHub ---------- */
export function coreAssets(platform = process.platform, arch = process.arch) {
  const arm = arch === 'arm64';
  const xray = {
    win32: arm ? 'Xray-windows-arm64-v8a.zip' : 'Xray-windows-64.zip',
    darwin: arm ? 'Xray-macos-arm64-v8a.zip' : 'Xray-macos-64.zip',
    linux: arm ? 'Xray-linux-arm64-v8a.zip' : 'Xray-linux-64.zip',
  }[platform];
  const sbPlat = { win32: 'windows', darwin: 'darwin', linux: 'linux' }[platform];
  const sbExt = platform === 'win32' ? 'zip' : 'tar.gz';
  return { xray, singbox: (ver) => `sing-box-${ver}-${sbPlat}-${arm ? 'arm64' : 'amd64'}.${sbExt}` };
}

/* ---------- права для TUN ----------
   Windows: вся программа запускается с правами администратора (UAC в манифесте).
   Linux:   ядрам один раз выдаются capabilities (cap_net_admin) через pkexec — программа остаётся обычной.
   macOS:   ядрам один раз ставится владелец root и бит setuid через окно пароля macOS.
   После обновления ядер права нужно выдать заново: новый файл их не наследует. */
export const isRoot = () => typeof process.getuid === 'function' && process.getuid() === 0;

const LINUX_CAPS = 'cap_net_admin,cap_net_bind_service,cap_net_raw+ep';

export async function binHasTunRights(bin, platform = process.platform, deps = {}) {
  const stat = deps.stat ?? ((p) => fs.stat(p));
  const exec = deps.run ?? run;
  try {
    if (platform === 'darwin') {
      const st = await stat(bin);
      return st.uid === 0 && (st.mode & 0o4000) !== 0;
    }
    if (platform === 'linux') {
      const { stdout } = await exec('getcap', [bin]);
      return /cap_net_admin/.test(stdout);
    }
  } catch { /* нет файла или getcap */ }
  return false;
}

// Готовы ли ядра работать в TUN без запуска всей программы от root
export async function tunRights(bins, platform = process.platform, deps = {}) {
  if (platform === 'win32') return { ready: false, how: 'admin' }; // на Windows решают права программы
  if ((deps.isRoot ?? isRoot)()) return { ready: true, how: 'root' };
  const list = bins.filter(Boolean);
  if (!list.length) return { ready: false, how: 'none' };
  const each = await Promise.all(list.map((b) => binHasTunRights(b, platform, deps)));
  return { ready: each.every(Boolean), how: platform === 'darwin' ? 'setuid' : 'caps', missing: list.filter((_, i) => !each[i]) };
}

const shq = (s) => `'${String(s).replace(/'/g, `'\\''`)}'`;

// Одна команда для окна пароля: на Linux — pkexec setcap, на macOS — osascript «with administrator privileges»
export function grantCommand(bins, platform = process.platform) {
  if (platform === 'linux') {
    const script = bins.map((b) => `setcap ${LINUX_CAPS} ${shq(b)}`).join(' && ');
    return ['pkexec', ['sh', '-c', script]];
  }
  if (platform === 'darwin') {
    const script = bins.map((b) => `chown root:wheel ${shq(b)} && chmod u+s ${shq(b)}`).join(' && ');
    const as = `do shell script "${script.replace(/\\/g, '\\\\').replace(/"/g, '\\"')}" with administrator privileges with prompt "UniConnect: разрешить режим TUN (весь трафик через VPN)"`;
    return ['osascript', ['-e', as]];
  }
  return null;
}

export async function grantTunRights(bins, platform = process.platform, deps = {}) {
  const cmd = grantCommand(bins.filter(Boolean), platform);
  if (!cmd) throw new Error('Здесь права для TUN выдаются запуском программы от имени администратора.');
  try {
    await (deps.run ?? run)(cmd[0], cmd[1], { timeout: 120000 });
  } catch (e) {
    const msg = String(e.stderr || e.message || '');
    if (/User canceled|-128|dismissed|Not authorized|126|127/i.test(msg)) throw new Error('Права не выданы: окно пароля закрыто или пароль не подошёл.');
    if (platform === 'linux' && /ENOENT|not found/i.test(msg)) throw new Error('Нет pkexec или setcap. Установите пакеты policykit-1 (polkit) и libcap2-bin, либо выполните в терминале: sudo setcap ' + LINUX_CAPS + ' ' + bins.join(' '));
    throw new Error(`Не удалось выдать права: ${msg.split('\n')[0]}`);
  }
}

/* ---------- подсказки, зависящие от системы ---------- */
export const HINT = {
  noAdmin: {
    win32: 'нет: TUN недоступен, работает системный прокси. Запускайте UniConnect.exe или «Запустить.bat».',
    darwin: 'нет: TUN недоступен, работает системный прокси. Нажмите «Разрешить TUN» на главной: macOS один раз спросит пароль.',
    linux: 'нет: TUN недоступен, работает системный прокси. Нажмите «Разрешить TUN» на главной: система один раз спросит пароль.',
  },
  tunOff: {
    win32: 'Приложение запущено без прав администратора: TUN отключён, работает только системный прокси.',
    darwin: 'Режиму TUN нужны права: нажмите «Разрешить TUN» на главной (один раз, нужен пароль macOS). Пока работает системный прокси.',
    linux: 'Режиму TUN нужны права: нажмите «Разрешить TUN» на главной (один раз, нужен пароль). Пока работает системный прокси.',
  },
};
export const hint = (key, platform = process.platform) => HINT[key][platform] ?? HINT[key].linux;
