// Аварийное отключение (kill switch): если VPN упал не по вашей команде, интернет блокируется,
// пока UniConnect не подключится снова или вы не нажмёте «Отключить».
// Работает через брандмауэр Windows: исходящий трафик по умолчанию запрещается, разрешены только
// ядра и сам UniConnect (чтобы переподключиться), локальная сеть и DHCP. Прежняя политика сохраняется и возвращается.
import { execFile } from 'node:child_process';

export const RULE = 'UniConnect-KillSwitch';
const PROFILES = ['domainprofile', 'privateprofile', 'publicprofile'];
const DEFAULT_POLICY = 'BlockInbound,AllowOutbound';

// netsh: аргументы склеиваются как есть (пути с пробелами берём в кавычки сами)
export function netsh(args) {
  return new Promise((resolve, reject) => {
    execFile('netsh', args, { windowsHide: true, windowsVerbatimArguments: true, timeout: 15000 }, (err, stdout, stderr) => {
      if (err) reject(new Error(`netsh ${args.slice(0, 3).join(' ')}: ${(stdout || stderr || err.message).trim().split('\n')[0]}`));
      else resolve(String(stdout));
    });
  });
}

// «Политика брандмауэра  BlockInbound,AllowOutbound» — значения английские в любой локализации
export function parsePolicies(text) {
  const m = [...String(text).matchAll(/((?:Block|Allow)Inbound(?:Always)?),((?:Block|Allow)Outbound)/gi)].map((x) => `${x[1]},${x[2]}`);
  return m.length === 3 ? m : PROFILES.map(() => DEFAULT_POLICY);
}

const blocked = (policy) => policy.replace(/(Block|Allow)Outbound$/i, 'BlockOutbound');

export class KillSwitch {
  // programs(): пути к программам, которым интернет нужен и при блокировке (ядра, сам UniConnect)
  // saved / persist: прежняя политика хранится в state.json, чтобы вернуть её даже после аварийного закрытия
  constructor({ run = netsh, programs = () => [], log = () => {}, getSaved = () => null, persist = async () => {}, platform = process.platform }) {
    Object.assign(this, { run, programs, log, getSaved, persist, platform });
    this.active = false;
    this.reason = null;
    this.busy = Promise.resolve();
  }

  get supported() { return this.platform === 'win32'; }

  serial(fn) { const p = this.busy.then(fn, fn); this.busy = p.catch(() => {}); return p; }

  engage(reason = '') {
    return this.serial(async () => {
      if (!this.supported || this.active) return false;
      const saved = this.getSaved() ?? parsePolicies(await this.run(['advfirewall', 'show', 'allprofiles', 'firewallpolicy']).catch(() => ''));
      await this.persist(saved); // сначала запоминаем, что вернуть
      await this.run(['advfirewall', 'firewall', 'delete', 'rule', `name=${RULE}`]).catch(() => {});
      const add = (extra) => this.run(['advfirewall', 'firewall', 'add', 'rule', `name=${RULE}`, 'dir=out', 'action=allow', 'enable=yes', ...extra]);
      for (const p of [...new Set(this.programs().filter(Boolean))]) await add([`program="${p}"`]).catch((e) => this.log(`Аварийное отключение: ${e.message}`));
      await add(['remoteip=LocalSubnet']).catch(() => {});
      await add(['protocol=UDP', 'localport=68', 'remoteport=67']).catch(() => {}); // DHCP: адрес в сети не пропадёт
      for (let i = 0; i < PROFILES.length; i++) await this.run(['advfirewall', 'set', PROFILES[i], 'firewallpolicy', blocked(saved[i])]);
      this.active = true; this.reason = reason;
      this.log(`Аварийное отключение: интернет заблокирован${reason ? ` (${reason})` : ''}. Он вернётся, как только VPN подключится, или нажмите «Отключить».`);
      return true;
    });
  }

  release({ quiet = false } = {}) {
    return this.serial(async () => {
      const saved = this.getSaved();
      if (!this.supported || (!this.active && !saved)) return false;
      const pol = saved ?? PROFILES.map(() => DEFAULT_POLICY);
      for (let i = 0; i < PROFILES.length; i++) await this.run(['advfirewall', 'set', PROFILES[i], 'firewallpolicy', pol[i]]).catch((e) => this.log(`Аварийное отключение: ${e.message}`));
      await this.run(['advfirewall', 'firewall', 'delete', 'rule', `name=${RULE}`]).catch(() => {});
      await this.persist(null);
      const was = this.active;
      this.active = false; this.reason = null;
      if (!quiet && was) this.log('Аварийное отключение: блокировка снята.');
      return true;
    });
  }
}
