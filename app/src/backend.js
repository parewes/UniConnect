// Вся логика приложения без привязки к Electron: можно тестировать обычным Node.
import path from 'node:path';
import os from 'node:os';
import { promises as fs } from 'node:fs';
import { defaultProfile, importIncyRouting, normalizeEntry, GEO_IP_URL, GEO_SITE_URL, OLD_GEO } from './profile.js';
import { WEB_PANELS, API_PORT, ensureUiRoot, installPanel, panelUrl } from './webpanel.js';
import { KillSwitch } from './killswitch.js';
import { tunRights, grantTunRights, hint, OS_NAME } from './platform.js';
import { presetInfo, makePreset, normalizeProfile, parseBackup, BACKUP_KIND } from './presets.js';
import { randomUUID } from 'node:crypto';
import { parseServerLink } from './links.js';
import { generateXrayConfig, hostsOf } from './xray.js';
import { checkUpdate, installUpdate, appVersion, RELEASES_URL } from './updater.js';
import { generateSingboxConfig } from './singbox.js';
import { pickCore, enginesFor, CORES, hybridPlan, setUniAvailable } from './cores.js';
import { registerWarp, parseEndpoint, WARP_DEFAULT_ENDPOINT } from './warp.js';
import { scanRunningProcesses, labelFor, APP_MODES, expandApps } from './apps.js';
import { fetchSubscription } from './subscription.js';
import { tcpPing, icmpPing, best, normalizePing, targetUrl, DEFAULT_PING } from './ping.js';
import { freePort, waitPort, physicalInterfaces, physicalAddress, resolveV4, isPrivateIp, requestViaProxy, lanAddresses } from './netutil.js';
import { AwgManager, parseWgConf, generateAwgRelayConfig, ipv4Complement, AWG_DOWNLOAD } from './awg.js';
import { spawn } from 'node:child_process';
import { setSystemProxy, clearSystemProxy, isAdmin } from './sysproxy.js';
import { CoreManager, download, unzip } from './coremgr.js';
import { ZapretManager, normalizeZapret, ZAPRET_PRESETS, updateBundle } from './zapret.js';
import { StatsCollector } from './stats.js';
import { scanInstalled, pickFilesDialog, filesToApps } from './appscan.js';
import { detectBrowserFp, applyFingerprint } from './browserfp.js';
import { activeRuleSets, ruleSetCatalog } from './rulesets.js';
import { looksLikeClash, parseClashYaml, looksLikeOvpn, parseOvpn, parseTelegramProxy, telegramLinkFor } from './clash.js';
import { scanMac, scanLinux, unixFileToApp } from './appscan-unix.js';
import { mergeApps } from './appscan.js';
import { setAutostart, isAutostart } from './autostart.js';
import crypto from 'node:crypto';
import net from 'node:net';
import { loadJson, saveJson } from './store.js';

import { chainOf } from './cores.js';
const chainCheck = (servers, srv) => chainOf(srv, new Map(servers.map((x) => [x.id, x])));

// Строки ядра, которые выглядят как ошибки, но означают лишь, что программа сама закрыла соединение
// (браузер отменил загрузку, наша проверка туннеля раз в 25 секунд). В журнал их не пишем.
const NOISE = /inbound\/(?:http|socks|mixed)\[in-[a-z]+\].*(?:use of closed network connection|wsasend: An (?:established|existing) connection|forcibly closed|read http request: EOF|: invalid argument$|connection reset by peer|broken pipe)/i;
export const isCoreNoise = (line) => NOISE.test(String(line));

const UDP_PROBE_URL = 'http://cp.cloudflare.com/generate_204'; // проверка UDP-серверов: крошечный ответ 204

export const XRAY_PROTOCOLS = new Set(['vless', 'vmess', 'trojan', 'shadowsocks']);

export const DEFAULT_SETTINGS = {
  mode: 'rules', // rules | global
  tun: true,
  systemProxy: true,
  autoConnect: false,
  core: 'auto', // auto | xray | singbox
  ipType: 'auto',
  // подписки: автообновление, при запуске, уведомления, предупреждение об окончании
  subs: { autoUpdate: true, intervalMin: 120, onStart: true, pingOnStart: false, notify: false, expiryNotify: true, expiryDays: 3 },
  onboarded: false, // мастер первого запуска пройден
  geoUpdateDays: 7, // гео-базы и наборы правил обновляются раз в N дней (0 — не обновлять)
  tunnels: [], // дополнительные туннели: [{ id, label, serverId }]
  remoteDirect: true, // удалённый доступ (SSH 22, RDP 3389, VNC 5900, AnyDesk, TeamViewer…) — мимо VPN
  serviceSets: {}, // наборы по сервисам: { openai: 'proxy', ru: 'direct', ads: 'block', riot: '<id сервера>' }
  sendHwid: true, // ID устройства в запросах подписки (панели с лимитом устройств)
  tlsFingerprint: 'auto', // TLS-отпечаток: auto — как у браузера по умолчанию, server — как в подписке
  logLevel: 'warning',
  sniffQuic: false,
  socksPort: 10808,
  httpPort: 10809,
  userAgent: 'v2rayN/7.0',
  lan: false, // раздавать прокси в локальную сеть (слушать 0.0.0.0)
  autoHealth: true, // фоновая проверка доступности серверов
  accessLog: false, // подробный лог каждого соединения (засоряет журнал)
  bypassMesh: true, // Tailscale, Radmin и рассылки всегда мимо VPN (STUN — нет: на нём держится голос в играх)
  checkUpdates: true, // раз за запуск проверять новую версию на GitHub
  tunEngine: 'singbox', // кто держит TUN: sing-box (Xray-серверы работают за ним мостом) или сам Xray
  awgPath: '', // путь к amneziawg.exe, если установлен не по умолчанию
  autostart: false, // запускаться вместе с системой: Windows — планировщик, macOS — LaunchAgent, Linux — ~/.config/autostart
  lang: 'system', // язык интерфейса: system (как в системе) или en, ru, uk, pl, de, es, tr, zh
  appIcon: 'classic', // иконка приложения (окно, трей, кнопка подключения)
  killSwitch: false, // аварийное отключение: VPN упал сам — интернет блокируется до переподключения
  webPanel: 'zashboard', // веб-панель в браузере: zashboard | metacubexd | yacd
  trayOnClose: true, // крестик прячет в трей
  trayOnMinimize: false, // кнопка «свернуть» тоже прячет в трей, а не на панель задач
  auto: { mode: 'selected', ids: [], failover: true }, // автоподключение: какой сервер брать и из каких
  warp: { on: false, mode: 'chain' }, // кнопка WARP: chain — поверх выбранного сервера, solo — только WARP
  ping: { ...DEFAULT_PING },
  theme: { preset: 'dark', accent: null, radius: 14, fontScale: 1, density: 'comfortable', motion: true },
};

// Автоподключение: selected — выбранный сервер, fastest — самый быстрый из списка, order — по порядку списка (запасные)
export function normalizeAuto(a = {}) {
  return {
    mode: ['selected', 'fastest', 'order'].includes(a?.mode) ? a.mode : 'selected',
    ids: [...new Set((Array.isArray(a?.ids) ? a.ids : []).filter((x) => typeof x === 'string'))].slice(0, 200),
    failover: a?.failover !== false,
  };
}
export function normalizeWarp(w = {}) { return { on: !!w?.on, mode: w?.mode === 'solo' ? 'solo' : 'chain' }; }

const UDP_PROTOCOLS = new Set(['hysteria2', 'tuic', 'wireguard', 'amneziawg', 'hysteria', 'masque', 'shadowquic', 'openvpn']);
const uid = () => Math.random().toString(36).slice(2, 10);
// Windows: ядро, убитое при переподключении, не успевает удалить свой адаптер wintun, и следующее ядро получает
// «Cannot create a file when that file already exists» / «open existing adapter: Element not found».
export const ADAPTER_BUSY = /already exists|уже существует|open existing adapter|Element not found|Элемент не найден|0x000000B7|Timed out waiting for device/i;
export const TUN_NAMES = ['tun_uniconnect', 'tun_uniconnect2'];
// Есть ли у компьютера настоящий (глобальный) IPv6. Нет — значит прямые соединения на IPv6-адреса сразу падают
// («A socket operation was attempted to an unreachable network»), поэтому DNS отдаёт только IPv4.
export function hasGlobalIPv6(ifaces = os.networkInterfaces()) {
  return Object.entries(ifaces).some(([name, list]) => !/tun_uniconnect|wintun|singbox|utun/i.test(name)
    && (list ?? []).some((a) => (a.family === 'IPv6' || a.family === 6) && !a.internal && /^[23]/.test(a.address) && !/^2001:0?:/i.test(a.address)));
}


// ссылка подписки без мелких различий: регистр домена, «/» в конце, #метка, порядок параметров
export function subKey(url) {
  try {
    const u = new URL(String(url).trim());
    u.hash = '';
    u.searchParams.sort();
    return `${u.protocol}//${u.host.toLowerCase()}${u.pathname.replace(/\/+$/, '')}${u.search}`;
  } catch { return String(url).trim().replace(/\/+$/, ''); }
}

export class Backend {
  constructor({ dataDir, runtimeDir = null, rootDir = null, emit = () => {} }) {
    this.dataDir = dataDir;
    this.emit = emit;
    this.file = path.join(dataDir, 'state.json');
    this.core = new CoreManager({ coreDir: runtimeDir ?? path.join(dataDir, 'core'), rootDir, emit: (e, p) => this.onCoreEvent(e, p) });
    this.killArmed = false; // VPN был включён и не выключался вручную: его падение — повод заблокировать интернет
    this.kill = new KillSwitch({
      programs: () => [this.core.binPath('uni'), this.core.binPath('xray'), this.core.binPath('singbox'), process.execPath],
      log: (t) => this.log(t),
      getSaved: () => this.state?.killSaved ?? null,
      persist: async (v) => { this.state.killSaved = v; await this.save(); this.pushState(); },
    });
    this.status = { state: 'off' };
    this.logs = [];
    this.pings = {};
    this.pingAt = {};
    this.health = {};
    this.pingRun = null;
    this.reserved = new Set();
    this.autoRetries = 0;
    this.tunBroken = false;
    this.tunSlot = 0; // какое имя адаптера TUN сейчас используем (меняется, если старый адаптер «застрял»)
    this.tunRetries = 0;
    this.ports = null;
    this.httpPort = null;
    this.awg = new AwgManager({ dir: this.core.dir, getPath: () => this.state?.settings?.awgPath });
    this.awgActive = false;
    this.admin = false;
    this.busy = Promise.resolve();
    this.reconnectTimer = null;
    this.rootDir = rootDir;
    this.aux = null; // вспомогательный Xray (мост для WARP через XHTTP)
    this.apiInfo = null;
    this.autoBad = new Map();
    this.wdFails = 0;
    this.zd = { exes: [], domains: [], ips: [] };
    this.zapretBundle = { dir: null, version: null, strategies: [] };
    this.zapret = new ZapretManager({
      dataDir, rootDir, getCfg: () => this.state.zapret, saveCfg: () => this.save(), log: (t) => this.log(t), onChange: () => this.pushZapret(),
      isAdmin: async () => this.admin || (await isAdmin()),
    });
    this.stats = new StatsCollector({ getInfo: () => this.statsInfo(), emit: (n, p) => this.emit(n, p) });
  }

  async init() {
    const saved = await loadJson(this.file, {});
    this.state = {
      servers: saved.servers ?? [],
      subscriptions: saved.subscriptions ?? [],
      selectedServerId: saved.selectedServerId ?? null,
      profile: saved.profile ?? { ...defaultProfile(), name: 'Стандартный' },
      apps: saved.apps ?? [],
      profiles: Array.isArray(saved.profiles) ? saved.profiles : [], // свои сохранённые профили маршрутизации
      settings: { ...DEFAULT_SETTINGS, ...(saved.settings ?? {}), auto: normalizeAuto(saved.settings?.auto), warp: normalizeWarp(saved.settings?.warp), ping: normalizePing(saved.settings?.ping), theme: { ...DEFAULT_SETTINGS.theme, ...(saved.settings?.theme ?? {}) } },
      zapret: normalizeZapret(saved.zapret),
      proxyOwned: saved.proxyOwned ?? false,
      killSaved: saved.killSaved ?? null, // прежняя политика брандмауэра, пока действует аварийная блокировка
      apiSecret: saved.apiSecret ?? crypto.randomBytes(12).toString('hex'), // постоянный пароль API: вкладка веб-панели не отваливается после переподключения
    };
    // гео-базы: старые Loyalsoldier → runetfreedom (в них есть ru-blocked и ru-available-only-inside)
    for (const p of [this.state.profile, ...this.state.profiles.map((x) => x.profile).filter(Boolean)]) {
      if (p.geo && (OLD_GEO.test(p.geo.geositeUrl ?? '') || OLD_GEO.test(p.geo.geoipUrl ?? ''))) p.geo = { ...p.geo, geoipUrl: GEO_IP_URL, geositeUrl: GEO_SITE_URL };
    }
    if (this.dropDuplicateSubs()) await this.save();
    setUniAvailable(await fs.access(this.core.uniPath).then(() => true, () => false)); // своё ядро в программе
    this.admin = await isAdmin();
    this.tunInfo = await this.tunRightsInfo().catch(() => null);
    this.state.settings.autostart = await isAutostart().catch(() => !!this.state.settings.autostart);
    if (this.state.proxyOwned) { // прошлый запуск закрылся аварийно
      await clearSystemProxy().catch(() => {});
      this.state.proxyOwned = false;
      await this.save();
    }
    if (this.state.killSaved) { // прошлый запуск закрылся, не сняв блокировку: возвращаем интернет
      await this.kill.release({ quiet: true }).catch(() => {});
      this.log('Аварийное отключение: снята блокировка, оставшаяся после прошлого запуска.');
    }
    this.startHealth();
    this.startSubTimer();
    if (this.state.settings.checkUpdates !== false && !process.env.UNICONNECT_NO_UPDATE_CHECK) {
      clearTimeout(this.updTimer);
      this.updTimer = setTimeout(() => this.checkUpdate({ quiet: true }).catch(() => {}), 15000);
      this.updTimer.unref?.();
    }
    this.zapretBundle = await this.zapret.info().catch(() => this.zapretBundle);
    if (this.state.zapret.enabled) this.zapret.syncWatch(); // запуск Zapret вместе с приложением
  }

  pushZapret() {
    if (this.zapretPush) return;
    this.zapretPush = setTimeout(() => { this.zapretPush = null; this.pushState(); }, 250);
    this.zapretPush.unref?.();
  }

  log(text) {
    const line = `[${new Date().toLocaleTimeString('ru-RU')}] ${text}`;
    this.logs.push(line);
    if (this.logs.length > 1000) this.logs.shift();
    this.emit('log', line);
  }

  save() { return saveJson(this.file, this.state); }
  pushState() { this.emit('state', this.publicState()); }

  // последовательное выполнение тяжёлых операций (connect/disconnect)
  queue(fn) {
    const next = this.busy.then(fn, fn);
    this.busy = next.catch(() => {});
    return next;
  }

  onCoreEvent(event, payload) {
    if (event === 'log') {
      if (isCoreNoise(payload)) { this.noise = (this.noise ?? 0) + 1; return; }
      this.logs.push(payload);
      if (this.logs.length > 500) this.logs.shift();
      this.emit('log', payload);
    } else if (event === 'core-exit' && this.status.state === 'on') {
      const code = payload == null ? 'сигнал' : payload | 0; // Windows отдаёт -1 как 4294967295
      const name = CORES[this.core.lastCore]?.label ?? 'Xray';
      const tail = this.core.tail.slice(-6).join('\n');
      const wasTun = !!this.status.tun;
      if (this.state.settings.killSwitch) this.kill.engage('ядро VPN остановилось').then(() => this.pushState(), (e) => this.log(`Аварийное отключение не сработало: ${e.message}`));
      this.log(`Ядро ${name} остановилось, код ${code}.${tail ? '\n' + tail : ''}`);
      this.cleanupNetwork().finally(() => {
        // Первая попытка спасти соединение: перезапуск без TUN (на системном прокси), затем с запасным ядром
        if (this.autoRetries < 2) {
          this.autoRetries++;
          if (wasTun && ADAPTER_BUSY.test(this.core.tail.join('\n')) && this.tunRetries < 2) {
            this.tunRetries++;
            this.tunSlot = (this.tunSlot + 1) % TUN_NAMES.length;
            this.log('Адаптер TUN после прошлого запуска ещё не освободился: переподключаюсь с другим именем адаптера, TUN остаётся включённым.');
          } else if (wasTun) this.tunBroken = true;
          this.log(`Пробую восстановить подключение автоматически (попытка ${this.autoRetries} из 2)…`);
          this.setStatus('connecting');
          this.queue(() => this._connect(false)).catch(() => {});
          return;
        }
        this.setStatus('error', { error: `Ядро ${name} неожиданно остановилось (код ${code}).${tail ? `\n\nПоследние строки лога:\n${tail}` : ''}\n\nОткройте «Диагностику» на главной: она покажет, что именно мешает.` });
      });
    }
  }

  setStatus(state, extra = {}) {
    this.status = { state, ...extra };
    this.emit('status', this.status);
    this.pushState();
  }

  publicState() {
    const s = this.state;
    const byId = new Map(s.servers.map((x) => [x.id, x]));
    const udp = UDP_PROTOCOLS;
    return {
      servers: s.servers.map((x) => {
        const engines = enginesFor(x, byId);
        return {
          id: x.id, name: x.name, protocol: x.protocol, subId: x.subId ?? null, locked: !!x.subId, udp: UDP_PROTOCOLS.has(x.protocol), via: x.via ?? null, warp: !!x.warp, json: !!x.json, group: x.group ? { count: x.group.count, protocols: x.group.protocols, strategy: x.group.strategy } : null,
          endpoint: ['wireguard', 'amneziawg'].includes(x.protocol) ? `${x.address}:${x.port}` : undefined,
          network: x.stream?.network ?? (udp.has(x.protocol) ? 'udp' : 'tcp'),
          security: x.stream?.security ?? (udp.has(x.protocol) ? (['wireguard', 'amneziawg'].includes(x.protocol) ? (x.protocol === 'amneziawg' ? 'awg' : 'wg') : 'tls') : 'none'),
          engines, supported: engines.length > 0 || !!hybridPlan(x, byId), hybrid: !engines.length && !!hybridPlan(x, byId),
        };
      }),
      subscriptions: s.subscriptions.map(({ url, ...rest }) => rest),
      serviceSetCatalog: ruleSetCatalog(),
      tunnelPlan: this.tunnelPlan().map(({ id, label, name, address, serverId }) => ({ id, label, name, address: address.split('/')[0], serverId })),
      telegramProxies: (s.telegramProxies ?? []).map(({ secret, pass, ...rest }) => ({ ...rest, hasSecret: !!secret })),
      hwid: s.hwid ?? null,
      geoUpdatedAt: s.geoUpdatedAt ?? null,
      selectedServerId: s.selectedServerId,
      profile: s.profile,
      profilePresets: presetInfo(),
      profiles: s.profiles.map(({ id, name, savedAt }) => ({ id, name, savedAt })),
      apps: s.apps.map((a) => ({ ...a, known: labelFor(a.exe) })),
      protocols: [...new Set(s.servers.map((x) => x.protocol))],
      settings: s.settings,
      status: this.status,
      admin: this.admin,
      tunReady: process.platform === 'win32' ? this.admin : !!this.tunInfo?.ready,
      pings: this.pings,
      pingAt: this.pingAt,
      health: this.health,
      pinging: this.pingRun,
      lanAddresses: physicalInterfaces().map((i) => i.address),
      ports: this.ports,
      platform: process.platform,
      shell: process.env.UNICONNECT_SHELL || 'browser',
      cores: { xray: !!this.coreInfo?.xray, singbox: !!this.coreInfo?.singbox, awg: !!this.coreInfo?.awg, uni: !!this.coreInfo?.uni },
      update: this.update ?? { current: appVersion() },
      version: appVersion(),
      warp: { ...s.settings.warp, configured: s.servers.some((x) => x.warp), serverId: s.servers.find((x) => x.warp)?.id ?? null },
      zapret: this.zapretPublic(),
      killSwitch: { active: this.kill.active, reason: this.kill.reason, supported: this.kill.supported },
      traffic: this.stats.last,
    };
  }

  // ---------- серверы и подписки ----------
  async addLinks(text) {
    let added = 0, bad = 0;
    if (/^\s*\[Interface\]/im.test(text)) { // целый конфиг WireGuard / AmneziaWG
      try {
        const srv = parseWgConf(text);
        if (!this.state.servers.some((x) => x.id === srv.id)) { this.state.servers.push(srv); added = 1; }
        if (!this.state.selectedServerId) this.state.selectedServerId = srv.id;
        await this.save(); this.pushState();
        return { added, bad: 0, kind: srv.protocol };
      } catch (e) { throw new Error(`Конфиг не разобран: ${e.message}`); }
    }
    const addSrv = (srv) => { if (!this.state.servers.some((x) => x.id === srv.id)) { this.state.servers.push(srv); added++; } };
    let kind = null, tg = 0;
    if (looksLikeOvpn(text)) { // файл OpenVPN
      try { addSrv(parseOvpn(text)); kind = 'openvpn'; } catch (e) { throw new Error(`Конфиг OpenVPN не разобран: ${e.message}`); }
    } else if (looksLikeClash(text)) { // конфиг Clash / mihomo целиком
      const r = parseClashYaml(text);
      r.servers.forEach(addSrv); bad = r.skipped; kind = 'clash';
    } else {
      for (const line of text.split(/\r?\n/)) {
        const l = line.trim();
        if (!l) continue;
        const t = parseTelegramProxy(l);
        if (t) { if (this.addTelegramProxy(t)) tg++; continue; }
        try { addSrv(parseServerLink(l)); } catch { bad++; }
      }
    }
    if (!this.state.selectedServerId && this.state.servers[0]) this.state.selectedServerId = this.state.servers[0].id;
    await this.save(); this.pushState();
    return { added, bad, ...(kind ? { kind } : {}), ...(tg ? { telegram: tg } : {}) };
  }

  // ID устройства для панелей с ограничением числа устройств (Remnawave, Marzban и др.): заголовки x-hwid…
  hwidHeaders() {
    if (this.state.settings.sendHwid === false) return {};
    this.state.hwid ??= randomUUID().toUpperCase();
    const osName = { win32: 'Windows', darwin: 'macOS', linux: 'Linux' }[process.platform] ?? process.platform;
    return { 'x-hwid': this.state.hwid, 'x-device-os': osName, 'x-ver-os': os.release(), 'x-device-model': `PC ${process.arch}` };
  }

  // прокси для Telegram (MTProto / SOCKS / HTTP): сам UniConnect их не запускает, Telegram подключается к ним напрямую
  addTelegramProxy(t, subId = null) {
    this.state.telegramProxies ??= [];
    if (this.state.telegramProxies.some((x) => x.id === t.id)) return false;
    this.state.telegramProxies.push({ ...t, subId });
    return true;
  }
  removeTelegramProxy(id) { this.state.telegramProxies = (this.state.telegramProxies ?? []).filter((x) => x.id !== id); return this.save().then(() => this.pushState()); }

  // ссылка, по которой Telegram сам добавит прокси UniConnect (SOCKS5 или HTTP), чтобы ходить через VPN
  telegramLink(kind = 'socks') {
    const port = kind === 'http' ? (this.ports?.http ?? this.state.settings.httpPort) : (this.ports?.socks ?? this.state.settings.socksPort);
    const auth = this.state.settings.proxyAuth?.enabled ? this.state.settings.proxyAuth : null;
    return telegramLinkFor({ kind, port, user: auth?.user, pass: auth?.pass });
  }

  // ---------- дополнительные туннели: свой адаптер на каждый сервер ----------
  // settings.tunnels: [{ id, label, serverId }] → имена адаптеров и адреса 198.18.N.1/30 (основной TUN — 198.18.0.1/30)
  tunnelPlan() {
    const byId = new Map(this.state.servers.map((x) => [x.id, x]));
    return (this.state.settings.tunnels ?? []).filter((t) => t?.serverId).slice(0, 200).map((t, i) => ({
      id: t.id, label: t.label || byId.get(t.serverId)?.name || `Туннель ${i + 2}`, serverId: t.serverId,
      name: process.platform === 'darwin' ? undefined : `uc_tunnel${i + 2}`,
      address: `198.18.${i + 1}.1/30`, gateway: `198.18.${i + 1}.2`,
    }));
  }
  // Windows: у адаптера туннеля маршрут по умолчанию с большой метрикой — им пользуются только программы,
  // привязанные к этому адаптеру/IP, а весь остальной трафик идёт как раньше
  async routeTunnels() {
    if (process.platform !== 'win32') return;
    const { execFile } = await import('node:child_process');
    const run = (args) => new Promise((resolve) => execFile('netsh', args, { windowsHide: true, timeout: 10000 }, (e, out) => resolve(e ? '' : String(out))));
    for (const t of this.tunnelPlan()) {
      for (let attempt = 0; attempt < 10; attempt++) { // адаптер появляется не сразу
        const r = await run(['interface', 'ipv4', 'add', 'route', 'prefix=0.0.0.0/0', `interface=${t.name}`, `nexthop=${t.gateway}`, 'metric=9000', 'store=active']);
        if (r || attempt === 9) break;
        await new Promise((ok) => setTimeout(ok, 500));
      }
    }
    this.log(`Туннели: ${this.tunnelPlan().map((t) => `${t.name} (${t.address.split('/')[0]}) → «${t.label}»`).join(', ')}`);
  }

  // сервер сменил id (обновление подписки, чистка дублей): переносим всё, что на него ссылалось
  remapServerIds(idMap) {
    if (!idMap.size) return;
    const s = this.state, m = (id) => idMap.get(id) ?? id;
    for (const a of s.apps ?? []) { if (a.serverId) a.serverId = m(a.serverId); if (a.server && !String(a.server).startsWith('proto:')) a.server = m(a.server); }
    if (s.selectedServerId) s.selectedServerId = m(s.selectedServerId);
    if (s.settings?.auto?.ids?.length) s.settings.auto.ids = [...new Set(s.settings.auto.ids.map(m))];
    for (const [k, v] of Object.entries(s.settings?.serviceSets ?? {})) s.settings.serviceSets[k] = m(v);
    for (const b of s.profile?.serverBindings ?? []) b.server = m(b.server);
    for (const t of s.settings?.tunnels ?? []) t.serverId = m(t.serverId);
  }

  // одна и та же подписка, добавленная дважды (до 0.9.4 так было можно): лишние копии убираем вместе с их серверами
  dropDuplicateSubs() {
    const s = this.state, keep = new Map(), drop = new Set();
    for (const sub of s.subscriptions) { const k = subKey(sub.url); if (keep.has(k)) drop.add(sub.id); else keep.set(k, sub); }
    if (!drop.size) return 0;
    const key = (x) => `${x.protocol}|${x.address}|${x.port}|${x.name}`;
    // каждый сервер удаляемой копии → такой же сервер оставшейся подписки (отметки автоподключения, программы, наборы)
    const idMap = new Map();
    for (const x of s.servers.filter((y) => drop.has(y.subId))) {
      const main = keep.get(subKey(s.subscriptions.find((y) => y.id === x.subId).url));
      const twin = s.servers.find((y) => y.subId === main.id && key(y) === key(x));
      if (twin) idMap.set(x.id, twin.id);
    }
    this.remapServerIds(idMap);
    const sel = s.servers.find((x) => x.id === s.selectedServerId);
    if (sel && drop.has(sel.subId)) s.selectedServerId = s.servers.find((x) => !drop.has(x.subId))?.id ?? null;
    s.subscriptions = s.subscriptions.filter((x) => !drop.has(x.id));
    s.servers = s.servers.filter((x) => !drop.has(x.subId));
    this.log?.(`Убраны повторы подписок: ${drop.size}.`);
    return drop.size;
  }

  async addSubscription(url, name) {
    url = url.trim();
    if (!/^https?:\/\//i.test(url)) throw new Error('Ссылка подписки должна начинаться с http:// или https://');
    // та же подписка второй раз не добавляется: просто обновляем существующую
    const same = this.state.subscriptions.find((x) => subKey(x.url) === subKey(url));
    if (same) {
      await this.refreshSubscription(same.id);
      this.log(`Подписка «${same.name || same.url}» уже добавлена, обновил её.`);
      return same.id;
    }
    const sub = { id: uid(), name: name || '', url, updatedAt: 0, userinfo: null };
    this.state.subscriptions.push(sub);
    try { await this.refreshSubscription(sub.id); } catch (e) {
      this.state.subscriptions = this.state.subscriptions.filter((s) => s.id !== sub.id);
      throw e;
    }
    return sub.id;
  }

  async refreshSubscription(id) {
    const sub = this.state.subscriptions.find((s) => s.id === id);
    if (!sub) throw new Error('Подписка не найдена');
    const res = await fetchSubscription(sub.url, this.state.settings.userAgent, this.hwidHeaders());
    const old = this.state.servers.filter((x) => x.subId === id);
    const fresh = res.servers.map((x) => ({ ...x, subId: id }));
    // Мосты и привязки приложений живут на серверах и в настройках: переносим их на обновлённые серверы
    const keyOf = (x) => `${x.protocol}|${x.address}|${x.port}|${x.name}`;
    const idMap = new Map();
    for (const o of old) {
      const n = fresh.find((x) => x.id === o.id) ?? fresh.find((x) => keyOf(x) === keyOf(o));
      if (!n) continue;
      idMap.set(o.id, n.id);
      if (o.via) n.via = o.via;
    }
    this.state.servers = [...this.state.servers.filter((x) => x.subId !== id), ...fresh];
    for (const x of this.state.servers) if (x.via && idMap.has(x.via)) x.via = idMap.get(x.via);
    this.remapServerIds(idMap);
    this.dropDanglingVia();
    sub.name = sub.name || res.title || new URL(sub.url).hostname;
    sub.json = res.servers.some((x) => x.json);
    if (res.routing) this.saveSubRouting(sub, res.routing);
    sub.userinfo = res.userinfo;
    sub.announce = res.announce || '';
    sub.updatedAt = Date.now();
    // прокси Telegram из подписки: заменяем прежние этой же подписки
    this.state.telegramProxies = (this.state.telegramProxies ?? []).filter((x) => x.subId !== id);
    for (const t of res.telegram ?? []) this.addTelegramProxy(t, id);
    if (res.extraFromClash) this.log(`Подписка «${sub.name}»: из формата Clash добавлено ещё ${res.extraFromClash} (AmneziaWG, WireGuard и др.).`);
    this.fixSelection();
    await this.save(); this.pushState();
    return { count: res.servers.length, skipped: res.skipped };
  }

  // Правила из JSON-подписки (например «российские сайты напрямую») сохраняем как профиль, но не включаем сами:
  // у UniConnect свои правила, а этот профиль можно выбрать в Маршрутизация → Профили.
  saveSubRouting(sub, routing) {
    const total = Object.values(routing.rules).reduce((n, g) => n + g.domains.length + g.ips.length, 0);
    if (!total) return;
    const name = `Подписка: ${sub.name}`.slice(0, 60);
    const profile = normalizeProfile({ ...defaultProfile(), name, globalProxy: routing.globalProxy, rules: routing.rules });
    const list = this.state.profiles;
    const i = list.findIndex((x) => x.subId === sub.id || x.name === name);
    const entry = { id: list[i]?.id ?? uid(), name, savedAt: Date.now(), profile, subId: sub.id };
    if (i >= 0) list[i] = entry;
    else {
      list.push(entry);
      this.log(`В подписке «${sub.name}» есть свои правила маршрутизации (${total} записей). Они сохранены как профиль «${name}»: включить можно в Маршрутизация → Профили.`);
    }
  }

  // мост, которого больше нет, убираем: иначе подключение упрётся в «мост не найден»
  dropDanglingVia() {
    const ids = new Set(this.state.servers.map((x) => x.id));
    for (const x of this.state.servers) if (x.via && !ids.has(x.via)) { this.log(`Мост для «${x.name}» пропал из подписки и убран.`); delete x.via; }
    for (const a of this.state.apps) if (a.serverId && !ids.has(a.serverId)) delete a.serverId;
  }

  // ---------- подписки по расписанию ----------
  subCfg() { return { ...DEFAULT_SETTINGS.subs, ...(this.state.settings.subs ?? {}) }; }
  startSubTimer() {
    clearInterval(this.subTimer);
    this.subTimer = setInterval(() => { this.subTick().catch(() => {}); this.geoTick().catch(() => {}); }, 60000);
    this.subTimer.unref?.();
    const c = this.subCfg();
    if (c.onStart && this.state.subscriptions.length) {
      const t = setTimeout(async () => {
        await this.refreshAllSubscriptions({ quiet: true }).catch(() => {});
        if (c.pingOnStart && this.state.servers.length) this.pingAll().catch(() => {});
      }, 4000);
      t.unref?.();
    } else if (c.pingOnStart && this.state.servers.length) setTimeout(() => this.pingAll().catch(() => {}), 4000).unref?.();
    setTimeout(() => this.checkExpiry(), 6000).unref?.();
  }
  async subTick() {
    const c = this.subCfg();
    if (!c.autoUpdate || this.subBusy) return;
    const due = this.state.subscriptions.filter((x) => Date.now() - (x.updatedAt || 0) > Math.max(15, c.intervalMin) * 60000);
    if (!due.length) return;
    this.subBusy = true;
    try {
      for (const x of due) {
        try {
          const r = await this.refreshSubscription(x.id);
          if (c.notify) this.notice('Подписка обновлена', `«${x.name}»: серверов ${r.count}`);
        } catch (e) { this.log(`Автообновление «${x.name}»: ${String(e.message).split('\n')[0]}`); x.updatedAt = Date.now() - (Math.max(15, c.intervalMin) - 15) * 60000; } // повторим через 15 минут
      }
      this.checkExpiry();
    } finally { this.subBusy = false; }
  }
  // за N дней до окончания подписки — одно предупреждение в день
  checkExpiry() {
    const c = this.subCfg();
    if (!c.expiryNotify) return;
    const day = new Date().toDateString();
    for (const x of this.state.subscriptions) {
      const exp = x.userinfo?.expire;
      if (!exp) continue;
      const left = Math.ceil((exp * 1000 - Date.now()) / 86400000);
      if (left > c.expiryDays || x.expiryWarned === day) continue;
      x.expiryWarned = day;
      this.notice('Подписка скоро закончится', left <= 0 ? `«${x.name}» закончилась.` : `«${x.name}» закончится через ${left} ${left === 1 ? 'день' : left < 5 ? 'дня' : 'дней'}.`);
    }
  }
  notice(title, text) { this.log(`${title}: ${text}`); this.emit('notice', { title, text }); }

  async refreshAllSubscriptions() {
    const out = [];
    for (const s of [...this.state.subscriptions]) {
      try { out.push({ id: s.id, ...(await this.refreshSubscription(s.id)) }); } catch (e) { out.push({ id: s.id, error: e.message }); }
    }
    return out;
  }

  async removeSubscription(id) {
    this.state.subscriptions = this.state.subscriptions.filter((s) => s.id !== id);
    this.state.servers = this.state.servers.filter((x) => x.subId !== id);
    this.dropDanglingVia();
    this.fixSelection();
    await this.save(); this.pushState();
  }

  async removeServer(id) {
    const srv = this.state.servers.find((x) => x.id === id);
    if (srv?.subId) throw new Error('Серверы подписки нельзя удалять по одному. Можно удалить подписку целиком.');
    this.state.servers = this.state.servers.filter((x) => x.id !== id);
    for (const x of this.state.servers) if (x.via === id) delete x.via;
    this.fixSelection();
    await this.save(); this.pushState();
  }

  fixSelection() {
    if (!this.state.servers.some((x) => x.id === this.state.selectedServerId)) {
      this.state.selectedServerId = this.state.servers[0]?.id ?? null;
    }
  }

  async selectServer(id) {
    const srv = this.state.servers.find((x) => x.id === id);
    if (!srv) throw new Error('Сервер не найден');
    this.state.selectedServerId = id;
    await this.save(); this.pushState();
    if (this.status.state === 'on') this.scheduleReconnect(200, `выбран сервер «${srv.name}»`);
  }

  // scope: 'all' | id подписки | 'manual' (добавленные вручную). Отдельные серверы не проверяются: только вся подписка целиком.
  async pingServers(scope = 'all', override = null) {
    if (this.pingRun) throw new Error('Проверка уже идёт, подождите');
    const cfg = normalizePing({ ...this.state.settings.ping, ...(override ?? {}) });
    const needUrl = cfg.method === 'get' || cfg.method === 'head';
    const url = needUrl ? targetUrl(cfg) : null;
    const list = this.state.servers.filter((x) => scope === 'all' || (scope === 'manual' ? !x.subId : x.subId === scope));
    if (!list.length) throw new Error('Нет серверов для проверки');
    if (needUrl) {
      const cs = await this.core.status();
      if (!cs.xray && !cs.singbox) throw new Error('Для проверки через сервер нужно ядро. Скачайте его в Настройки → Ядра.');
    }
    this.pingRun = { done: 0, total: list.length, scope, method: cfg.method, pending: list.map((x) => x.id) }; // pending — ещё не проверенные (в окне у них крутится кружок)
    this.emit('pingState', this.pingRun);
    this.log(`Проверка серверов: ${list.length} шт., способ «${cfg.method}»${url ? `, адрес ${url}` : ''}`);
    let i = 0;
    const worker = async () => {
      while (i < list.length) {
        const s = list[i++];
        let ms = null;
        try { ms = await this.pingOne(s, cfg, url); } catch { ms = null; }
        this.pings[s.id] = ms; this.pingAt[s.id] = Date.now();
        this.pingRun = { ...this.pingRun, done: this.pingRun.done + 1, pending: this.pingRun.pending.filter((id) => id !== s.id) };
        this.emit('ping', { id: s.id, ms, at: this.pingAt[s.id] });
        this.emit('pingState', this.pingRun);
      }
    };
    try {
      await Promise.all(Array.from({ length: cfg.method === 'http' ? 3 : 12 }, worker));
    } finally {
      const ok = list.filter((s) => this.pings[s.id] != null).length;
      this.log(`Проверка завершена: доступно ${ok} из ${list.length}`);
      this.pingRun = null; this.emit('pingState', null); this.pushState();
    }
    return { total: list.length, ok: list.filter((s) => this.pings[s.id] != null).length };
  }

  pingAll(override) { return this.pingServers('all', override); }

  // Включённый TUN перехватывает даже наши проверки: «соединение» с сервером устанавливает локальный TUN за 1 мс.
  // Поэтому «UniConnect Ping» и методы через сервер привязываются к физическому адаптеру.
  tunActive() { return this.status.state === 'on' && !!this.status.tun; }

  async pingOne(s, cfg, url) {
    const bind = this.tunActive() ? physicalAddress() : null;
    if (cfg.method === 'get' || cfg.method === 'head') {
      return this.withTempProxy(s, (port) => best(() => requestViaProxy({ proxyPort: port, url, method: cfg.method.toUpperCase(), timeout: cfg.timeout }).then((r) => r.ms || 1, () => null), cfg.attempts), { bindAddress: bind });
    }
    const [ip] = await resolveV4(s.address);
    const host = ip ?? s.address;
    if (cfg.method === 'icmp') return best(() => icmpPing(host, cfg.timeout, cfg.method === 'icmp' ? bind : null), cfg.attempts);
    if (UDP_PROTOCOLS.has(s.protocol)) return this.udpProbe(s, cfg, bind); // Hysteria2, TUIC, WireGuard: TCP-порт у них не слушает
    const useBind = cfg.method === 'uni' ? bind : null;
    let ms = await best(() => tcpPing(host, s.port, cfg.timeout, useBind), cfg.attempts);
    // привязка к адресу сетевой карты (чтобы мерить мимо туннеля) иногда не срабатывает: адаптер сменился, адрес устарел.
    // Тогда пробуем без привязки, иначе живой сервер покажется «не проверенным».
    if (ms == null && useBind) ms = await best(() => tcpPing(host, s.port, cfg.timeout, null), 1);
    // 1-2 мс до чужого публичного адреса при включённом TUN: отвечает сам TUN, а не сервер
    if (this.tunActive() && ms != null && ms <= 2 && !isPrivateIp(host)) return null;
    return ms;
  }

  // UDP-серверы (QUIC, WireGuard) на TCP не отвечают: поднимаем временное ядро и делаем короткий запрос через сервер.
  // Два запроса подряд: второй идёт по уже открытому QUIC-соединению, поэтому лучший из них близок к настоящему пингу.
  udpProbe(s, cfg, bind) {
    return this.tempSlot(() => this.withTempProxy(s, (port) => best(() => requestViaProxy({ proxyPort: port, url: UDP_PROBE_URL, timeout: Math.max(cfg.timeout, 5000) })
      .then((r) => (r.status < 500 ? r.ms || 1 : null), () => null), Math.max(2, Math.min(cfg.attempts, 3))), { bindAddress: bind }));
  }

  // не больше трёх временных ядер одновременно
  async tempSlot(fn) {
    this.tempBusy ??= 0; this.tempWait ??= [];
    if (this.tempBusy >= 3) await new Promise((r) => this.tempWait.push(r));
    this.tempBusy++;
    try { return await fn(); } finally { this.tempBusy--; this.tempWait.shift()?.(); }
  }

  // Временный экземпляр ядра с одним сервером: нужен для реальной проверки «через сервер» и для регистрации WARP
  async withTempProxy(server, fn, { bindAddress = null } = {}) {
    const s = this.state;
    const cs = await this.core.status();
    const byId = new Map(s.servers.map((x) => [x.id, x]));
    let kind;
    try { kind = pickCore(server, byId, s.settings.core, { xray: cs.xray, singbox: cs.singbox, uni: cs.uni }); } catch { return null; }
    const socks = await freePort(20000 + Math.floor(Math.random() * 20000), this.reserved); this.reserved.add(socks);
    const http = await freePort(socks + 1, this.reserved); this.reserved.add(http);
    const empty = () => ({ domains: [], ips: [] });
    const profile = { ...s.profile, serverBindings: [], excludedRoutes: [], fakeDns: false, globalProxy: true, rules: { direct: empty(), proxy: empty(), block: empty() } };
    const input = {
      profile, servers: s.servers, selectedServerId: server.id, apps: [], bindAddress, resolved: this.lastResolved ?? {},
      settings: { mode: 'global', bypassMesh: false, ipType: s.settings.ipType, logLevel: 'error', tun: { enabled: false },
        systemProxy: { enabled: true, socksPort: socks, httpPort: http, listen: '127.0.0.1' }, sniffing: { enabled: false } },
    };
    const cfgPath = path.join(this.core.dir, `temp-${socks}.json`);
    let proc = null;
    try {
      const { config } = kind === 'singbox' || kind === 'uni' ? generateSingboxConfig({ ...input, ruleSetDir: this.core.ruleSetDir, uni: kind === 'uni' }) : generateXrayConfig(input);
      await fs.mkdir(this.core.dir, { recursive: true });
      await fs.writeFile(cfgPath, JSON.stringify(config));
      const args = kind === 'singbox' || kind === 'uni' ? ['run', '-c', cfgPath, '-D', this.core.dir] : ['run', '-c', cfgPath];
      proc = spawn(this.core.binPath(kind), args, { env: this.core.env(), cwd: this.core.dir, windowsHide: true, stdio: 'ignore' });
      let dead = false; proc.once('exit', () => { dead = true; }); proc.once('error', () => { dead = true; });
      const up = await waitPort(http, 5000);
      if (!up || dead) return null;
      return await fn(http);
    } catch { return null; } finally {
      try { proc?.kill(); } catch { /* ignore */ }
      this.reserved.delete(socks); this.reserved.delete(http);
      fs.rm(cfgPath, { force: true }).catch(() => {});
    }
  }

  // Фоновая проверка доступности (TCP), чтобы на главной всегда было видно, какие серверы живы
  startHealth() {
    clearInterval(this.healthTimer);
    this.healthTimer = setInterval(() => this.runHealth().catch(() => {}), 120000);
    this.healthTimer.unref?.();
    setTimeout(() => this.runHealth().catch(() => {}), 1500).unref?.();
  }

  async runHealth() {
    if (!this.state.settings.autoHealth || this.pingRun) return;
    const list = this.state.servers;
    let i = 0;
    const worker = async () => {
      while (i < list.length) {
        const s = list[i++];
        const ms = await this.pingOne(s, { method: 'uni', timeout: 3000, attempts: 1 }, null);
        this.health[s.id] = { ms, at: Date.now() };
      }
    };
    await Promise.all(Array.from({ length: 12 }, worker));
    this.emit('health', this.health);
  }

  // Что мешает подключению: пошаговая проверка для кнопки «Диагностика»
  async diagnose() {
    const s = this.state, out = [];
    const add = (id, title, level, detail) => out.push({ id, title, level, detail });
    const cs = await this.core.status();
    add('core', 'Ядра', cs.uni || cs.xray || cs.singbox ? 'ok' : 'fail',
      cs.uni || cs.xray || cs.singbox ? [cs.uni && String(cs.uniVersion ?? '').split('\n')[0],cs.xray && `Xray ${String(cs.version ?? '').match(/\d+(\.\d+)+/)?.[0] ?? ''}`, cs.singbox && `sing-box ${String(cs.singboxVersion ?? '').match(/\d+(\.\d+)+/)?.[0] ?? ''}`].filter(Boolean).join(', ') : 'Ни одно ядро не установлено. Настройки → Ядра → «Скачать / обновить всё».');
    if (s.servers.some((x) => x.protocol === 'amneziawg')) {
      const exe = await this.awg.find();
      add('awg', 'AmneziaWG for Windows', exe ? 'ok' : 'fail', exe ? exe : `не найден: установите (${AWG_DOWNLOAD}) или укажите путь в настройках`);
    }
    add('net', 'Физический адаптер (для точного пинга при TUN)', physicalAddress() ? 'ok' : 'warn', physicalAddress() ?? 'не найден: пинг при включённом TUN может быть неточным');
    this.admin = await isAdmin();
    if (process.platform !== 'win32') {
      const tr = await this.tunRightsInfo();
      add('admin', `Права для TUN (${OS_NAME})`, tr.ready ? 'ok' : (s.settings.tun ? 'warn' : 'ok'), tr.ready ? (tr.how === 'root' ? 'программа запущена от root' : 'выданы ядрам') : hint('noAdmin'));
    }
    if (process.platform === 'win32') {
      add('admin', 'Права администратора', this.admin ? 'ok' : (s.settings.tun ? 'warn' : 'ok'), this.admin ? 'есть' : hint('noAdmin'));
      add('wintun', 'wintun.dll (для TUN)', cs.wintun || cs.uni ? 'ok' : (s.settings.tun ? 'warn' : 'ok'), cs.uni ? 'встроен в UniConnect Core' : cs.wintun ? 'найден' : 'не найден: скачайте ядра в Настройки → Ядра');
    }
    const portsOk = [];
    for (const [name, p] of [['SOCKS', s.settings.socksPort], ['HTTP', s.settings.httpPort]]) {
      const own = this.status.state === 'on' && this.ports && (this.ports.socks === p || this.ports.http === p);
      portsOk.push(`${name} ${p}: ${own || await (await import('./netutil.js')).isPortFree(p) ? 'свободен' : 'занят другой программой (будет выбран соседний)'}`);
    }
    add('ports', 'Локальные порты', portsOk.some((t) => t.includes('занят')) ? 'warn' : 'ok', portsOk.join('; '));
    const server = s.servers.find((x) => x.id === s.selectedServerId);
    if (!server) add('server', 'Выбранный сервер', 'fail', 'Сервер не выбран. Добавьте подписку или ссылку на вкладке «Серверы».');
    else if (UDP_PROTOCOLS.has(server.protocol)) add('server', `Сервер «${server.name}»`, 'ok', `${server.protocol.toUpperCase()} работает по UDP: TCP-проверка не применима`);
    else {
      const ms = await tcpPing(server.address, server.port, 4000);
      add('server', `Сервер «${server.name}»`, ms == null ? 'fail' : 'ok', ms == null ? `${server.address}:${server.port} не отвечает. Сервер выключен, порт закрыт или провайдер блокирует адрес.` : `отвечает за ${ms} мс`);
    }
    if (this.status.state === 'on' && this.httpPort) {
      try { const r = await requestViaProxy({ proxyPort: this.httpPort, url: 'http://cp.cloudflare.com/generate_204', timeout: 8000 }); add('internet', 'Интернет через VPN', r.status < 500 ? 'ok' : 'warn', `ответ за ${r.ms} мс`); }
      catch (e) { add('internet', 'Интернет через VPN', 'fail', `запрос через туннель не прошёл: ${e.message}. Попробуйте другой сервер или режим без TUN.`); }
    } else add('internet', 'Интернет через VPN', 'warn', 'проверка доступна после подключения');
    const warp = s.settings.warp?.on ? await tcpPing('api.cloudflareclient.com', 443, 4000) : undefined;
    if (warp !== undefined) add('warp', 'Регистрация WARP (api.cloudflareclient.com)', warp == null ? 'warn' : 'ok', warp == null ? 'недоступен напрямую: UniConnect зарегистрирует WARP через ваш сервер (подключитесь или выберите рабочий сервер)' : `доступен, ${warp} мс`);
    if (this.tunBroken) add('tun', 'TUN в этой сессии', 'warn', 'ранее вызвал падение ядра, поэтому временно отключён. Перезапустите приложение, чтобы попробовать снова.');
    this.log('Диагностика: ' + out.map((r) => `${r.id}=${r.level}`).join(' '));
    return out;
  }

  // ---------- настройки, профиль, приложения ----------
  async setSettings(patch) {
    const old = this.state.settings;
    const theme = patch.theme ? { ...old.theme, ...patch.theme } : old.theme;
    const auto = patch.auto ? normalizeAuto({ ...old.auto, ...patch.auto }) : old.auto;
    const warp = patch.warp ? normalizeWarp({ ...old.warp, ...patch.warp }) : old.warp;
    if ('autostart' in patch && !!patch.autostart !== !!old.autostart) await setAutostart(!!patch.autostart, this.rootDir); // бросит понятную ошибку, настройка не изменится
    this.state.settings = { ...old, ...patch, theme, auto, warp, ping: patch.ping ? normalizePing({ ...old.ping, ...patch.ping }) : old.ping };
    if ('autoHealth' in patch) { if (patch.autoHealth) this.runHealth().catch(() => {}); }
    if (patch.subs) this.state.settings.subs = { ...DEFAULT_SETTINGS.subs, ...(old.subs ?? {}), ...patch.subs };
    if ('killSwitch' in patch && !patch.killSwitch) await this.releaseKill();
    if (patch.killSwitch && !old.killSwitch) {
      if (!this.kill.supported) this.log('Аварийное отключение работает только в Windows.');
      else if (!this.admin) this.log('Аварийное отключение: нужны права администратора, иначе блокировка не включится.');
      else this.log('Аварийное отключение включено: если VPN упадёт сам, интернет будет заблокирован до переподключения.');
    }
    if (patch.auto && this.status.state === 'on') this.startWatchdog();
    await this.save(); this.pushState();
    const netKeys = ['mode', 'tun', 'systemProxy', 'ipType', 'tlsFingerprint', 'serviceSets', 'remoteDirect', 'tunnels', 'sniffQuic', 'logLevel', 'core', 'lan', 'tunEngine'];
    const changed = netKeys.filter((k) => k in patch && patch[k] !== old[k]);
    if (this.status.state === 'on' && changed.length) this.scheduleReconnect(400, `изменились настройки (${changed.join(', ')})`);
  }

  async importRouting(text) {
    const p = importIncyRouting(text);
    p.serverBindings = this.state.profile.serverBindings ?? [];
    this.state.profile = p;
    await this.save(); this.pushState();
    if (this.status.state === 'on') this.scheduleReconnect(400, 'импортирован профиль маршрутизации');
    return { name: p.name };
  }

  async updateProfile(patch) {
    const p = this.state.profile;
    const lines = (a) => [...new Set((a ?? []).map(normalizeEntry).filter(Boolean))];
    if ('name' in patch) p.name = String(patch.name);
    if ('fakeDns' in patch) p.fakeDns = !!patch.fakeDns;
    if ('globalProxy' in patch) p.globalProxy = !!patch.globalProxy;
    if ('routeOrder' in patch && patch.routeOrder.length === 3) p.routeOrder = patch.routeOrder;
    if ('domainStrategy' in patch) p.domainStrategy = patch.domainStrategy;
    if (patch.remoteDns) p.remoteDns = { ...p.remoteDns, ...patch.remoteDns };
    if (patch.localDns) p.localDns = { ...p.localDns, ...patch.localDns };
    if (patch.excludedRoutes) p.excludedRoutes = lines(patch.excludedRoutes);
    if (patch.rules) {
      for (const g of ['direct', 'proxy', 'block']) {
        if (patch.rules[g]) p.rules[g] = { domains: lines(patch.rules[g].domains), ips: lines(patch.rules[g].ips) };
      }
    }
    if (patch.serverBindings) {
      p.serverBindings = patch.serverBindings
        .map((b) => ({ match: lines(b.match), server: b.server }))
        .filter((b) => b.match.length && b.server);
    }
    await this.save(); this.pushState();
    if (this.status.state === 'on') this.scheduleReconnect(600, 'изменились правила маршрутизации');
  }

  async setApps(apps) {
    this.state.apps = apps
      .filter((a) => a.exe && APP_MODES.includes(a.mode) && a.mode !== 'default')
      .map((a) => ({ exe: String(a.exe).trim(), mode: a.mode, ...(a.server && a.mode !== 'direct' ? { server: String(a.server) } : {}) }));
    await this.save(); this.pushState();
    if (this.status.state === 'on') this.scheduleReconnect(800, 'изменились правила программ');
  }

  scanApps() { return scanRunningProcesses(); }

  // ---------- профили маршрутизации: готовые и свои ----------
  async useProfile(p, label) {
    this.state.profile = p;
    await this.save(); this.pushState();
    if (this.status.state === 'on') this.scheduleReconnect(400, `профиль «${p.name}»`);
    this.log(`Профиль маршрутизации: ${label}`);
    return { name: p.name };
  }

  applyProfilePreset(id) {
    const p = makePreset(id);
    p.serverBindings = this.state.profile.serverBindings ?? []; // привязки серверов к доменам не теряем
    return this.useProfile(p, p.name);
  }

  async saveProfileAs(name) {
    const n = String(name ?? '').trim().slice(0, 60);
    if (!n) throw new Error('Введите название профиля');
    const list = this.state.profiles;
    const old = list.find((x) => x.name.toLowerCase() === n.toLowerCase());
    const profile = { ...structuredClone(this.state.profile), name: n };
    const entry = { id: old?.id ?? randomUUID().slice(0, 8), name: n, savedAt: Date.now(), profile };
    this.state.profiles = old ? list.map((x) => (x === old ? entry : x)) : [...list, entry];
    this.state.profile.name = n;
    await this.save(); this.pushState();
    return { id: entry.id, replaced: !!old };
  }

  loadProfile(id) {
    const e = this.state.profiles.find((x) => x.id === id);
    if (!e) throw new Error('Профиль не найден');
    const p = normalizeProfile({ ...structuredClone(e.profile), name: e.name });
    if (!p.serverBindings.length) p.serverBindings = this.state.profile.serverBindings ?? [];
    return this.useProfile(p, e.name);
  }

  async deleteProfile(id) {
    this.state.profiles = this.state.profiles.filter((x) => x.id !== id);
    await this.save(); this.pushState();
  }

  // ---------- резервная копия всех настроек ----------
  exportSettings({ withServers = false } = {}) {
    const s = this.state;
    const { autostart: _a, ...settings } = s.settings; // автозапуск привязан к компьютеру
    const { enabled: _e, learned: _l, ...zapret } = s.zapret;
    const out = {
      kind: BACKUP_KIND, version: 1, app: 'UniConnect', exportedAt: new Date().toISOString(),
      settings, profile: s.profile, profiles: s.profiles, apps: s.apps, zapret,
    };
    if (withServers) Object.assign(out, { servers: s.servers, subscriptions: s.subscriptions, selectedServerId: s.selectedServerId });
    return out;
  }

  async importSettings(input, { servers = true } = {}) {
    const o = parseBackup(input);
    const s = this.state, done = [];
    if (o.settings && typeof o.settings === 'object') {
      const patch = {};
      for (const k of Object.keys(DEFAULT_SETTINGS)) if (k !== 'autostart' && k in o.settings) patch[k] = o.settings[k];
      await this.setSettings(patch);
      done.push('настройки и оформление');
    }
    if (o.profile) { s.profile = normalizeProfile(o.profile); done.push(`профиль «${s.profile.name}»`); }
    if (Array.isArray(o.profiles) && o.profiles.length) {
      let n = 0;
      for (const e of o.profiles) {
        if (!e?.profile || !e.name) continue;
        const entry = { id: String(e.id ?? randomUUID().slice(0, 8)), name: String(e.name).slice(0, 60), savedAt: Number(e.savedAt) || Date.now(), profile: normalizeProfile({ ...e.profile, name: e.name }) };
        const i = s.profiles.findIndex((x) => x.name.toLowerCase() === entry.name.toLowerCase());
        if (i >= 0) s.profiles[i] = { ...entry, id: s.profiles[i].id }; else s.profiles.push(entry);
        n++;
      }
      if (n) done.push(`сохранённые профили: ${n}`);
    }
    if (Array.isArray(o.apps)) { await this.setApps(o.apps); done.push(`правила программ: ${s.apps.length}`); }
    if (o.zapret && typeof o.zapret === 'object') {
      const { enabled: _e, learned: _l, ...z } = o.zapret; // включение Zapret не трогаем: только его настройки
      await this.setZapret(z);
      done.push('настройки Zapret');
    }
    if (servers && (Array.isArray(o.servers) || Array.isArray(o.subscriptions))) {
      const subIds = new Set(s.subscriptions.map((x) => x.id)), subUrls = new Set(s.subscriptions.map((x) => x.url));
      let subs = 0, srv = 0;
      for (const sub of o.subscriptions ?? []) {
        if (!sub?.id || !sub.url || subIds.has(sub.id) || subUrls.has(sub.url)) continue;
        s.subscriptions.push(sub); subIds.add(sub.id); subUrls.add(sub.url); subs++;
      }
      const ids = new Set(s.servers.map((x) => x.id));
      for (const x of o.servers ?? []) {
        if (!x?.id || !x.protocol || ids.has(x.id) || (x.subId && !subIds.has(x.subId))) continue;
        s.servers.push(x); ids.add(x.id); srv++;
      }
      if (o.selectedServerId && ids.has(o.selectedServerId) && !s.servers.some((x) => x.id === s.selectedServerId)) s.selectedServerId = o.selectedServerId;
      this.fixSelection();
      if (subs || srv) done.push(`серверы: +${srv}${subs ? `, подписки: +${subs}` : ''}`);
    }
    await this.save(); this.pushState();
    if (this.status.state === 'on') this.scheduleReconnect(600, 'импортированы настройки');
    this.log(`Настройки импортированы: ${done.join(', ') || 'ничего нового'}.`);
    return { done };
  }

  // сохранить текст в файл родным окном Electron; null — окна нет, интерфейс скачает файл сам
  async saveTextFile({ name, text, title } = {}) {
    const hook = globalThis.__uniconnect?.saveFile;
    if (!hook) return null;
    return hook({ name: String(name ?? 'uniconnect.json'), text: String(text ?? ''), title: title ? String(title) : undefined });
  }

  // ---------- подключение ----------
  scheduleReconnect(ms, reason = '') {
    clearTimeout(this.reconnectTimer);
    this.reconnectTimer = setTimeout(() => {
      if (reason) this.log(`Переподключаюсь: ${reason}`);
      this.connect().catch(() => {});
    }, ms);
  }

  connect() { return this.queue(() => this._connect(true)); }
  disconnect() {
    clearTimeout(this.reconnectTimer);
    this.killArmed = false; // выключили сами: блокировать нечего
    return this.queue(async () => { await this._disconnect(); await this.releaseKill(); });
  }

  async releaseKill() {
    if (this.kill.active || this.state.killSaved) { await this.kill.release().catch((e) => this.log(`Аварийное отключение: ${e.message}`)); this.pushState(); }
  }

  // кнопка «Вернуть интернет» на главной
  async killSwitchRelease() {
    this.killArmed = false;
    clearTimeout(this.reconnectTimer);
    await this.releaseKill();
  }

  async cleanupNetwork() {
    if (this.state.proxyOwned) {
      await clearSystemProxy().catch(() => {});
      this.state.proxyOwned = false;
      await this.save();
    }
  }

  async _disconnect() {
    this.ports = null;
    this.httpPort = null;
    this.apiInfo = null;
    clearInterval(this.awgTimer);
    clearInterval(this.watchdog);
    this.stats.reset();
    const hadTun = !!this.status.tun;
    await this.core.stop();
    if (hadTun && process.platform === 'win32') await new Promise((r) => setTimeout(r, 1500)); // адаптер wintun удаляется не сразу
    await this.killAux();
    if (this.awgActive) { this.awgActive = false; await this.awg.stop(); }
    await this.cleanupNetwork();
    this.setStatus('off');
  }

  async _connect(manual = true) {
    await this._disconnect();
    if (manual) { this.autoRetries = 0; this.tunRetries = 0; }
    const s = this.state;
    this.setStatus('connecting');
    try {
      const warnings = [];
      const eff = this.effective(); // с учётом кнопки WARP: выходной сервер может быть WARP поверх выбранного
      const { server, servers } = eff;
      const cs = await this.core.status();
      this.coreInfo = cs;
      const byId = new Map(servers.map((x) => [x.id, x]));
      const awgExe = await this.awg.find();
      cs.awg = !!awgExe; this.coreInfo = cs;
      const installed = { xray: cs.xray, singbox: cs.singbox, awg: !!awgExe, uni: cs.uni };
      setUniAvailable(cs.uni);
      // своё ядро держит и WARP через XHTTP-мост само (WireGuard в sing-box, мост во встроенном Xray): связка не нужна
      const hybrid = cs.uni && ['auto', 'uni'].includes(s.settings.core ?? 'auto') ? null : hybridPlan(server, byId);
      let kind;
      if (hybrid) {
        if (!installed.xray || !installed.singbox) throw new Error('WARP через мост на XHTTP работает связкой Xray + sing-box. Скачайте оба ядра в Настройки → Ядра.');
        kind = 'singbox';
      } else kind = pickCore(server, byId, s.settings.core, installed);
      if (kind === 'awg') { await this._connectAwg(server, byId, cs); return; }
      // запасное ядро: только в режиме «Авто» и если оно тоже умеет этот сервер
      const alt = !hybrid && ['auto', 'uni'].includes(s.settings.core ?? 'auto') ? enginesFor(server, byId).find((c) => c !== kind && c !== 'uni' && installed[c]) : null;
      this.zd = s.zapret.enabled ? await this.zapret.directSet().catch(() => ({ exes: [], domains: [], ips: [] })) : { exes: [], domains: [], ips: [] };
      if (eff.note) warnings.push(eff.note);
      if (hybrid) warnings.push(`WARP через XHTTP-мост «${hybrid.bridge.name}»: мост держит вспомогательный Xray, WireGuard работает в sing-box.`);
      if (this.zd.exes.length || this.zd.domains.length) warnings.push(`Zapret: ${this.zd.exes.length} приложений и ${this.zd.domains.length} доменов идут мимо VPN, чтобы их обработал Zapret.`);

      this.admin = await isAdmin();
      let tun = s.settings.tun;
      if (tun && !(await this.canTun())) { tun = false; warnings.push(hint('tunOff')); }
      if (tun && !cs.wintun && !cs.uni) { tun = false; warnings.push('Нет wintun.dll: TUN отключён. Скачайте ядро в Настройки → Ядра.'); }
      if (tun && this.tunBroken) { tun = false; warnings.push('TUN в этой сессии вызвал падение ядра и отключён. Работает системный прокси.'); }
      if (!tun && !s.settings.systemProxy) {
        // ни TUN, ни системного прокси: ядро всё равно работает, программы можно направить на локальный прокси вручную
        warnings.push(s.settings.tun
          ? 'TUN сейчас недоступен, а системный прокси выключен: работает только локальный прокси. Включите «Системный прокси» на главной, чтобы трафик пошёл через VPN.'
          : 'TUN и системный прокси выключены: работает только локальный прокси (SOCKS и HTTP на 127.0.0.1). Включите один из них на главной, чтобы трафик пошёл через VPN.');
      }

      // лестница попыток: как просили → без TUN → запасное ядро без TUN
      // TUN у Xray молодой и плохо держит UDP (игры, голос). Если сервер умеет только Xray (XHTTP, «авто»),
      // TUN держит sing-box, а Xray работает за ним локальным мостом (SOCKS с UDP).
      const front = tun && kind === 'xray' && !hybrid && installed.singbox && (s.settings.tunEngine ?? 'singbox') === 'singbox';
      if (tun && kind === 'xray' && !hybrid && installed.singbox && !front) warnings.push('TUN держит Xray (выбрано в настройках).');
      const plan = [front ? { kind: 'singbox', tun, front: true } : { kind, tun, hybrid }];
      if (front) plan.push({ kind: 'singbox', tun, front: true, onlyIfAdapterBusy: true, fallback: 'Адаптер TUN после прошлого запуска ещё не освободился: пробую ещё раз с другим именем адаптера.' });
      if (front) plan.push({ kind, tun, hybrid, fallback: 'sing-box с мостом Xray не запустился, пробую TUN в самом Xray.' });
      else if (tun) plan.push({ kind, tun, hybrid, onlyIfAdapterBusy: true, fallback: 'Адаптер TUN после прошлого запуска ещё не освободился: пробую ещё раз с другим именем адаптера.' });
      if (tun && s.settings.systemProxy) plan.push({ kind, tun: false, hybrid, fallback: 'TUN не запустился, подключаюсь через системный прокси.' });
      if (alt && s.settings.systemProxy) plan.push({ kind: alt, tun: false, fallback: `Ядро ${CORES[kind].label} не запустилось, пробую ${CORES[alt].label}.` });

      let started = null, lastErr = null;
      for (const step of plan) {
        if (step.onlyIfAdapterBusy && !(lastErr && ADAPTER_BUSY.test(lastErr.message))) continue;
        try {
          if (step.onlyIfAdapterBusy) { this.tunSlot = (this.tunSlot + 1) % TUN_NAMES.length; await new Promise((r) => setTimeout(r, 2000)); }
          if (step.fallback) { this.log(step.fallback); warnings.push(step.fallback); }
          started = await this._startCore(step, server, cs, servers);
          break;
        } catch (e) {
          lastErr = e;
          this.log(`Попытка не удалась (${CORES[step.kind].label}${step.tun ? ', TUN' : ''}): ${String(e.message).split('\n')[0]}`);
          await this.core.stop().catch(() => {});
          await this.killAux();
          if (step.tun && !step.front && (step.onlyIfAdapterBusy || !ADAPTER_BUSY.test(e.message))) this.tunBroken = true; // отказ связки sing-box + Xray — ещё не приговор TUN: дальше TUN в самом Xray
        }
      }
      if (!started) throw lastErr;

      warnings.push(...started.warnings);
      if (s.settings.systemProxy && started.meta.httpPort) {
        s.proxyOwned = true; await this.save();
        const sp = await setSystemProxy('127.0.0.1', started.meta.httpPort, started.meta.socksPort);
        if (sp?.note) warnings.push(sp.note);
      }
      this.httpPort = started.meta.httpPort;
      this.apiInfo = { kind: started.kind === 'uni' ? 'singbox' : started.kind, apiPort: started.meta.apiPort, probePort: started.meta.probePort, secret: started.secret, accessFile: started.accessFile };
      this.ports = { socks: started.meta.socksPort, http: started.meta.httpPort, lan: !!s.settings.lan };
      if (s.settings.lan && this.ports.http) warnings.push(`LAN: другие устройства сети могут подключаться к ${lanAddresses()[0] ?? 'IP этого компьютера'}:${this.ports.http} (HTTP) или :${this.ports.socks} (SOCKS). Разрешите порты в брандмауэре${process.platform === 'win32' ? ' Windows' : ''}.`);
      const how = started.tun ? 'TUN' : s.settings.systemProxy ? 'системный прокси' : 'только локальный прокси';
      this.log(`Подключено: «${server.name}»${eff.via ? ` через «${eff.via.name}»` : ''}, ядро ${started.front ? 'sing-box + Xray (мост)' : CORES[started.kind].label}, ${how}`);
      if (started.tun && ['uni', 'singbox'].includes(started.kind) && this.tunnelPlan().length) this.routeTunnels().catch((er) => this.log(`Туннели: ${er.message}`));
      this.killArmed = true;
      await this.releaseKill();
      this.setStatus('on', { since: Date.now(), warnings, tun: started.tun, serverName: eff.via ? `${server.name} через ${eff.via.name}` : server.name });
      this.startWatchdog();
    } catch (e) {
      await this.core.stop().catch(() => {});
      await this.killAux();
      await this.cleanupNetwork();
      this.log(`Ошибка подключения: ${e.message}`);
      if (s.settings.killSwitch && this.killArmed) await this.kill.engage('VPN не подключился').catch((er) => this.log(`Аварийное отключение не сработало: ${er.message}`));
      this.setStatus('error', { error: e.message });
      throw e;
    }
  }

  // AmneziaWG: системная служба тоннеля; с мостом UDP-пакеты идут через локальный Xray и мост
  async _connectAwg(server, byId, cs) {
    const s = this.state;
    if (!this.admin) throw new Error('AmneziaWG ставит системный тоннель: запустите UniConnect от имени администратора.');
    const warnings = ['AmneziaWG: весь трафик компьютера идёт в тоннель, правила и режимы приложений не действуют.'];
    let opts = {};
    if (server.via) {
      if (!cs.xray) throw new Error('Для AmneziaWG через мост нужен Xray. Скачайте ядра в Настройки → Ядра.');
      const relayPort = await freePort(20000 + Math.floor(Math.random() * 20000), this.reserved);
      const relay = generateAwgRelayConfig(server, byId, relayPort);
      const cfgPath = path.join(this.core.dir, 'config-xray.json');
      await fs.mkdir(path.dirname(cfgPath), { recursive: true });
      await fs.writeFile(cfgPath, JSON.stringify(relay.config, null, 2));
      await this.core.test('xray', cfgPath);
      this.core.lastCore = 'xray';
      await this.core.start('xray', cfgPath);
      // адреса моста нельзя отдавать тоннелю, иначе он замкнётся сам на себя
      const ips = (await Promise.all(relay.bridgeHosts.map((h) => resolveV4(h)))).flat();
      if (!ips.length) { await this.core.stop().catch(() => {}); throw new Error('Не удалось узнать адрес моста: проверьте интернет и имя сервера.'); }
      opts = { endpoint: `127.0.0.1:${relayPort}`, allowedIps: [...ipv4Complement(ips), '::/0'] };
      warnings.push(`Мост: «${byId.get(server.via).name}», UDP-пакеты AmneziaWG идут через него.`);
    }
    try { await this.awg.start(server, opts); }
    catch (e) { await this.core.stop().catch(() => {}); throw e; }
    this.awgActive = true;
    this.httpPort = null; this.ports = null;
    this.awgTimer = setInterval(async () => {
      if (this.status.state === 'on' && this.awgActive && !(await this.awg.running())) {
        clearInterval(this.awgTimer);
        this.log('Служба AmneziaWG остановилась.');
        this.awgActive = false; await this.core.stop().catch(() => {});
        this.setStatus('error', { error: 'Тоннель AmneziaWG остановился. Нажмите «Подключиться», чтобы запустить его снова.' });
      }
    }, 5000);
    this.awgTimer.unref?.();
    this.log(`Подключено: «${server.name}», AmneziaWG${server.via ? ' через мост' : ''}`);
    this.setStatus('on', { since: Date.now(), warnings, tun: true, serverName: server.name, engine: 'awg' });
  }

  // «Сервер для приложения»: id сервера или proto:<протокол> (берётся самый быстрый из доступных)
  resolveApps(apps, kind) {
    const byId = new Map(this.state.servers.map((x) => [x.id, x]));
    return apps.map((a) => {
      if (!a.server) return a;
      let id = null;
      if (a.server.startsWith('proto:')) {
        const proto = a.server.slice(6);
        const pool = this.state.servers.filter((x) => x.protocol === proto && enginesFor(x, byId).includes(kind));
        pool.sort((p, q) => (this.pings[p.id] ?? 1e9) - (this.pings[q.id] ?? 1e9));
        id = pool[0]?.id ?? null;
        if (!id) this.log(`${a.exe}: нет подходящих серверов ${proto.toUpperCase()} для ядра ${CORES[kind].label}, использован общий.`);
      } else id = byId.has(a.server) ? a.server : null;
      return { ...a, serverId: id ?? undefined };
    });
  }

  // Приложения, которые обрабатывает Zapret, идут мимо VPN: добавляем их как «напрямую», если пользователь не задал иное
  withZapretApps(apps) {
    const have = new Set(apps.map((a) => a.exe.toLowerCase()));
    return [...apps, ...this.zd.exes.filter((e) => !have.has(e.toLowerCase())).map((exe) => ({ exe, mode: 'direct' }))];
  }

  // Мост для WARP через XHTTP: отдельный Xray со SOCKS (UDP включён), через него sing-box отправляет WireGuard
  async startAuxBridge(bridge, servers, resolved) {
    const s = this.state;
    const socks = await freePort(20000 + Math.floor(Math.random() * 20000), this.reserved); this.reserved.add(socks);
    const http = await freePort(socks + 1, new Set([socks, ...this.reserved])); this.reserved.add(http);
    const empty = () => ({ domains: [], ips: [] });
    const profile = { ...s.profile, serverBindings: [], excludedRoutes: [], fakeDns: false, globalProxy: true, rules: { direct: empty(), proxy: empty(), block: empty() } };
    const { config } = generateXrayConfig({
      profile, servers, selectedServerId: bridge.id, apps: [], resolved,
      settings: { mode: 'global', bypassMesh: false, ipType: s.settings.ipType, logLevel: 'warning', tun: { enabled: false }, systemProxy: { enabled: true, socksPort: socks, httpPort: http, listen: '127.0.0.1' }, sniffing: { enabled: false } },
    });
    const cfgPath = path.join(this.core.dir, 'config-xray-aux.json');
    await fs.mkdir(this.core.dir, { recursive: true });
    await fs.writeFile(cfgPath, JSON.stringify(config, null, 2));
    await this.core.test('xray', cfgPath);
    const proc = spawn(this.core.binPath('xray'), ['run', '-c', cfgPath], { env: this.core.env(), cwd: this.core.dir, windowsHide: true, stdio: 'ignore' });
    this.aux = proc;
    let dead = false;
    proc.once('error', () => { dead = true; });
    proc.once('exit', (code) => {
      dead = true;
      if (this.aux !== proc) return;
      this.aux = null;
      if (this.status.state === 'on') {
        this.log(`Вспомогательный Xray (локальный мост) остановился, код ${code}.`);
        this.core.stop().catch(() => {}).finally(() => this.cleanupNetwork().finally(() => this.setStatus('error', { error: 'Локальный мост (вспомогательный Xray) остановился. Нажмите «Подключиться», чтобы запустить заново.' })));
      }
    });
    const up = await waitPort(socks, 6000);
    this.reserved.delete(socks); this.reserved.delete(http);
    if (!up || dead) { await this.killAux(); throw new Error('Вспомогательный Xray для моста не запустился. Проверьте сервер-мост (адрес, порт, ключи).'); }
    // адреса всех серверов, к которым ходит мост (у «авто» это все узлы): их нельзя пускать в собственный TUN
    const hosts = [...new Set([bridge.address, ...config.outbounds.flatMap((o) => [o.settings?.address, ...(o.settings?.vnext ?? []).map((v) => v.address), ...(o.settings?.servers ?? []).map((v) => v.address)]).filter(Boolean)])];
    const ips = [];
    for (const host of hosts) ips.push(...(net.isIP(host) ? [host] : (resolved[host]?.length ? resolved[host] : await resolveV4(host))));
    if (!ips.length) { await this.killAux(); throw new Error(`Не удалось узнать адрес сервера «${bridge.name}» (${bridge.address}).`); }
    return { port: socks, ips: [...new Set(ips)] };
  }

  async killAux() {
    const proc = this.aux;
    this.aux = null;
    if (!proc) return;
    try { proc.kill(); } catch { /* уже закрыт */ }
  }

  // Один запуск ядра: свободные порты, конфиг, проверка, старт
  async _startCore({ kind, tun, hybrid = null, front = false }, server, cs, servers = this.state.servers) {
    const s = this.state;
    // TLS-отпечаток как у браузера по умолчанию (Настройки → Сеть → «Маскировка TLS»)
    const fpMode = s.settings.tlsFingerprint ?? 'auto';
    if (fpMode !== 'server') {
      const b = fpMode === 'auto' ? await detectBrowserFp() : null;
      servers = applyFingerprint(servers, fpMode, b?.fp);
      server = servers.find((x) => x.id === server.id) ?? server;
      if (b && !this.fpLogged) { this.fpLogged = true; this.log(`Маскировка TLS: отпечаток ${b.fp} (браузер по умолчанию: ${b.name}).`); }
    }
    const socksPort = await freePort(s.settings.socksPort, this.reserved);
    const httpPort = await freePort(s.settings.httpPort, new Set([socksPort, ...this.reserved]));
    if (socksPort !== s.settings.socksPort || httpPort !== s.settings.httpPort) this.log(`Порты заняты другой программой, использую ${socksPort} и ${httpPort}.`);
    const taken = new Set([socksPort, httpPort, ...this.reserved]);
    const sbLike = kind === 'singbox' || kind === 'uni';
    const apiPort = sbLike ? await freePort(API_PORT, taken) : await freePort(20000 + Math.floor(Math.random() * 20000), taken);
    const probePort = await freePort(apiPort + 1, new Set([...taken, apiPort]));
    const secret = s.apiSecret;
    const uiDir = sbLike ? await ensureUiRoot(path.join(this.core.dir, 'ui')).catch(() => null) : null;
    const accessFile = path.join(this.core.dir, 'xray-access.log');
    await fs.mkdir(this.core.dir, { recursive: true });
    await fs.rm(accessFile, { force: true }).catch(() => {});
    // адреса серверов узнаём заранее, пока туннель не поднят: иначе DNS пойдёт через ещё не работающий VPN
    const resolved = {};
    const groupHosts = servers.flatMap((x) => (x.group?.xray ? hostsOf(x.group.xray.outbounds) : [])); // узлы «авто»
    const domains = [...new Set([...servers.map((x) => x.address), ...groupHosts].filter((h) => h && !/^[0-9.]+$/.test(h) && !h.includes(':')))].slice(0, 120);
    await Promise.all(domains.map(async (h) => { const ips = await resolveV4(h); if (ips.length) resolved[h] = ips; }));
    this.lastResolved = resolved;
    let list = servers, excludeAddresses = [];
    if (front) {
      // Xray держит сервер (XHTTP, «авто»), sing-box — TUN и все правила; выбранный сервер для sing-box — это SOCKS локального Xray
      const aux = await this.startAuxBridge(server, servers, resolved);
      list = servers.map((x) => (x.id === server.id ? { id: server.id, name: server.name, protocol: 'socks', address: '127.0.0.1', port: aux.port } : x));
      excludeAddresses = aux.ips.map((ip) => (ip.includes(':') ? `${ip}/128` : `${ip}/32`)); // трафик Xray к серверу не должен замыкаться на собственный TUN
    } else if (hybrid) {
      const aux = await this.startAuxBridge(hybrid.bridge, servers, resolved);
      list = servers.map((x) => (x.id === hybrid.exit.id ? { ...x, via: 'hybrid-hop' } : x))
        .concat({ id: 'hybrid-hop', name: `Мост «${hybrid.bridge.name}» (локальный Xray)`, protocol: 'socks', address: '127.0.0.1', port: aux.port });
      excludeAddresses = aux.ips.map((ip) => (ip.includes(':') ? `${ip}/128` : `${ip}/32`)); // трафик к мосту не должен замыкаться на собственный TUN
    }
    const input = {
      serviceSets: activeRuleSets(s.settings.serviceSets),
      tunnels: tun && (kind === 'uni' || kind === 'singbox') ? this.tunnelPlan() : [],
      profile: s.profile, servers: list, selectedServerId: server.id, apps: expandApps(this.withZapretApps(this.resolveApps(s.apps, kind)), s.apps.length ? await scanRunningProcesses().catch(() => []) : []), resolved,
      settings: {
        accessLog: s.settings.accessLog, bypassMesh: s.settings.bypassMesh, remoteDirect: s.settings.remoteDirect !== false,
        mode: s.settings.mode, ipType: s.settings.ipType === 'auto' && !hasGlobalIPv6() ? 'ipv4' : s.settings.ipType, logLevel: s.settings.logLevel,
        tun: { enabled: tun, name: TUN_NAMES[this.tunSlot] }, systemProxy: { enabled: true, socksPort, httpPort, listen: s.settings.lan ? '0.0.0.0' : '127.0.0.1' }, // локальные порты есть всегда; системный прокси Windows включается отдельно
        sniffing: { enabled: true, routeOnly: true, quic: s.settings.sniffQuic },
        forceDirect: { domains: this.zd.domains, ips: this.zd.ips },
        api: { port: apiPort, secret, ui: uiDir }, probe: { port: probePort }, accessLogFile: kind === 'xray' ? accessFile : null, excludeAddresses,
      },
    };
    if (front) input.apps = [...input.apps, { exe: path.basename(this.core.binPath('xray')), mode: 'direct' }]; // сам мост — мимо TUN
    let gen;
    if (sbLike) {
      const rsDir = this.core.ruleSetDir;
      const uni = kind === 'uni';
      gen = generateSingboxConfig({ ...input, ruleSetDir: rsDir, uni });
      if (gen.ruleSets.length) {
        const avail = await this.core.ensureRuleSets(gen.ruleSets, (text) => this.log(text));
        if (avail.size < gen.ruleSets.length) gen = generateSingboxConfig({ ...input, ruleSetDir: rsDir, availableRuleSets: avail, uni });
      }
    } else {
      await this.ensureGeo();
      gen = generateXrayConfig(input);
    }
    const ver = cs[kind === 'uni' ? 'uniVersion' : kind === 'singbox' ? 'singboxVersion' : 'version'];
    const warnings = [`Ядро: ${CORES[kind].label}${ver ? ` (${ver})` : ''}`, ...gen.warnings.filter((w) => !w.startsWith('TUN: нужны права'))];
    const cfgPath = path.join(this.core.dir, kind === 'uni' ? 'config-uniconnect.json' : kind === 'singbox' ? 'config-singbox.json' : 'config-xray.json');
    await fs.mkdir(path.dirname(cfgPath), { recursive: true });
    await fs.writeFile(cfgPath, JSON.stringify(gen.config, null, 2));
    await this.core.test(kind, cfgPath);
    this.core.lastCore = kind;
    await this.core.start(kind, cfgPath);
    if (front) warnings.push(`TUN держит sing-box, сервер «${server.name}» — Xray (локальный мост).`);
    return { kind, tun, warnings, meta: gen.meta, secret, accessFile, front };
  }

  async toggle() {
    return this.status.state === 'on' || this.status.state === 'connecting' ? this.disconnect() : this.connect();
  }

  // ---------- WARP: кнопка «вкл/выкл» ----------
  // Выходной сервер с учётом WARP: chain — WARP поверх выбранного сервера (выбранный становится мостом), solo — только WARP
  effective() {
    const s = this.state;
    const sel = s.servers.find((x) => x.id === s.selectedServerId);
    if (!sel) throw new Error('Сначала добавьте и выберите сервер на вкладке «Серверы».');
    const w = s.settings.warp;
    if (!w?.on || sel.warp) return { server: sel, servers: s.servers, via: null, note: null };
    const warp = s.servers.find((x) => x.warp);
    if (!warp) throw new Error('WARP включён, но не настроен. Выключите его или зарегистрируйте на вкладке «Мосты и WARP».');
    if (w.mode === 'solo') {
      const servers = s.servers.map((x) => (x.id === warp.id ? { ...warp, via: undefined } : x));
      return { server: servers.find((x) => x.id === warp.id), servers, via: null, note: 'WARP напрямую, без выбранного сервера.' };
    }
    if (sel.protocol === 'amneziawg') throw new Error('AmneziaWG нельзя использовать как мост для WARP. Выберите другой сервер или режим «Только WARP».');
    const servers = s.servers.map((x) => (x.id === warp.id ? { ...warp, via: sel.id } : x));
    return { server: servers.find((x) => x.id === warp.id), servers, via: sel, note: `WARP через сервер «${sel.name}».` };
  }

  async setWarp(on, mode) {
    const s = this.state;
    const next = normalizeWarp({ on: on ?? s.settings.warp.on, mode: mode ?? s.settings.warp.mode });
    if (next.on && !s.servers.some((x) => x.warp)) {
      this.log('WARP: регистрирую устройство в Cloudflare…');
      await this.registerWarp(WARP_DEFAULT_ENDPOINT); // бросит понятную ошибку, если Cloudflare недоступен
    }
    s.settings.warp = next;
    await this.save(); this.pushState();
    if (this.status.state === 'on') this.scheduleReconnect(300, next.on ? 'WARP включён' : 'WARP выключен');
    return next;
  }

  // ---------- автоподключение ----------
  async autoCandidates({ exclude = [], mode } = {}) {
    const s = this.state, a = { ...s.settings.auto, ...(mode ? { mode } : {}) };
    const byId = new Map(s.servers.map((x) => [x.id, x]));
    let pool = s.servers.filter((x) => (a.ids.length ? a.ids.includes(x.id) : !x.warp) && !exclude.includes(x.id) && (enginesFor(x, byId).length || hybridPlan(x, byId)));
    const fresh = pool.filter((x) => !(this.autoBad.get(x.id) > Date.now() - 5 * 60000)); // недавно упавшие пробуем в последнюю очередь
    const stale = pool.filter((x) => !fresh.includes(x));
    if (a.mode === 'order') {
      const rank = (id) => (a.ids.length ? a.ids.indexOf(id) : s.servers.findIndex((x) => x.id === id));
      const by = (l) => l.sort((p, q) => rank(p.id) - rank(q.id));
      return [...by(fresh), ...by(stale)].map((x) => x.id);
    }
    const ms = {};
    const queue = [...fresh];
    await Promise.all(Array.from({ length: 8 }, async () => {
      while (queue.length) {
        const x = queue.shift();
        ms[x.id] = await this.pingOne(x, { method: 'uni', timeout: 2500, attempts: 1 }, null).catch(() => null); // UDP-серверы проверяются через временное ядро
      }
    }));
    const score = (x) => (ms[x.id] === undefined ? 5e8 : ms[x.id] == null ? 9e8 : ms[x.id]); // UDP не измерить: после живых TCP; не ответившие — в конец
    fresh.sort((p, q) => score(p) - score(q));
    // Быстрый замер нечестен: у TCP-серверов это путь только до сервера, у UDP (Hysteria, TUIC, WireGuard) — запрос через сервер.
    // Поэтому пять лучших проверяем одинаково — настоящим запросом через сам сервер — и выбираем по нему.
    if (a.mode !== 'selected' || mode) {
      const top = fresh.filter((x) => ms[x.id] != null).slice(0, 5);
      const real = {};
      await Promise.all(top.map(async (x) => {
        real[x.id] = await this.tempSlot(() => this.withTempProxy(x, (port) => best(() => requestViaProxy({ proxyPort: port, url: UDP_PROBE_URL, timeout: 5000 })
          .then((r) => (r.status < 500 ? r.ms || 1 : null), () => null), 2), { bindAddress: this.tunActive() ? physicalAddress() : null })).catch(() => null);
      }));
      const realScore = (x) => (real[x.id] == null ? 1e9 + score(x) : real[x.id]);
      const head = top.filter((x) => real[x.id] != null).sort((p, q) => realScore(p) - realScore(q));
      if (head.length) {
        const rest = fresh.filter((x) => !head.includes(x));
        fresh.splice(0, fresh.length, ...head, ...rest);
        this.log(`Автовыбор: лучший по настоящему запросу через сервер — «${head[0].name}» (${real[head[0].id]} мс).`);
      }
    }
    if (a.mode === 'selected') {
      const i = fresh.findIndex((x) => x.id === s.selectedServerId);
      if (i > 0 && ms[fresh[i].id] !== null) fresh.unshift(...fresh.splice(i, 1)); // выбранный первым, если он не «мёртвый»
    }
    return [...fresh, ...stale].map((x) => x.id);
  }

  // mode: 'fastest' — кнопка «Авто-выбор сервера»: самый быстрый, даже если в настройках «сначала выбранный»
  async autoConnect({ exclude = [], mode } = {}) {
    const s = this.state;
    const ids = await this.autoCandidates({ exclude, mode });
    if (!ids.length) throw new Error('Автоподключение: нет подходящих серверов. Добавьте сервер или проверьте список в Настройки → Автоподключение.');
    let lastErr = null;
    for (const id of ids.slice(0, s.settings.auto.failover ? 5 : 1)) {
      const srv = s.servers.find((x) => x.id === id);
      if (s.selectedServerId !== id) { s.selectedServerId = id; await this.save(); this.pushState(); }
      try { await this.connect(); this.autoBad.delete(id); return id; } catch (e) {
        lastErr = e;
        this.autoBad.set(id, Date.now());
        this.log(`Автоподключение: «${srv?.name ?? id}» не подключился (${String(e.message).split('\n')[0]}).`);
      }
    }
    throw lastErr;
  }

  // Запуск приложения: подключаемся сами, если включено «Подключаться при запуске»
  async autoStart() {
    const s = this.state;
    if (!s.settings.autoConnect || !s.servers.length) return;
    try { await this.autoConnect(); } catch (e) { this.log(`Автоподключение не удалось: ${String(e.message).split('\n')[0]}`); }
  }

  startWatchdog() {
    clearInterval(this.watchdog);
    this.wdFails = 0;
    if (!this.state.settings.auto.failover || !this.apiInfo?.probePort) return;
    this.watchdog = setInterval(() => this.watchdogTick().catch(() => {}), 25000);
    this.watchdog.unref?.();
  }

  // Каждые ~25 секунд проверяем туннель через отдельный вход, который идёт через VPN независимо от правил
  async watchdogTick() {
    if (this.status.state !== 'on' || !this.apiInfo?.probePort || this.wdBusy) return;
    this.wdBusy = true;
    try {
      let ok = true;
      try { ok = (await requestViaProxy({ proxyPort: this.apiInfo.probePort, url: 'http://cp.cloudflare.com/generate_204', timeout: 8000 })).status < 500; } catch { ok = false; }
      this.wdFails = ok ? 0 : this.wdFails + 1;
      if (this.wdFails < 2) return;
      this.wdFails = 0;
      const bad = this.state.selectedServerId;
      this.autoBad.set(bad, Date.now());
      this.log('Автоподключение: сервер не отвечает, ищу другой из списка…');
      await this.autoConnect({ exclude: [bad] }).catch((e) => this.log(`Автоподключение: ${String(e.message).split('\n')[0]}`));
    } finally { this.wdBusy = false; }
  }

  // ---------- права для TUN (macOS / Linux: выдаются ядрам, Windows: права самой программы) ----------
  async coreBins() {
    const cs = await this.core.status();
    return [cs.uni && this.core.uniPath, cs.xray && this.core.xrayPath, cs.singbox && this.core.singboxPath].filter(Boolean); // своё ядро тоже держит TUN
  }

  async tunRightsInfo() {
    if (process.platform === 'win32') return { ready: this.admin, how: 'admin' };
    return tunRights(await this.coreBins());
  }

  async canTun() { return (await this.tunRightsInfo()).ready; }

  async grantTun() {
    if (process.platform === 'win32') throw new Error('В Windows TUN работает, когда UniConnect запущен с правами администратора (UniConnect.exe просит их сам).');
    const bins = await this.coreBins();
    if (!bins.length) throw new Error('Сначала скачайте ядра: Настройки → Ядра → «Скачать / обновить всё».');
    await grantTunRights(bins);
    this.tunInfo = await this.tunRightsInfo();
    this.log(this.tunInfo.ready ? 'Права для TUN выданы ядрам.' : 'Права выданы не всем ядрам: попробуйте ещё раз.');
    this.pushState();
    if (this.tunInfo.ready && this.status.state === 'on' && this.state.settings.tun && !this.status.tun) this.scheduleReconnect(300, 'выданы права для TUN');
    return this.tunInfo;
  }

  // иконка окна и трея (PNG рисует интерфейс), только в своём окне Electron
  setAppIcon(icons = {}) {
    const hook = globalThis.__uniconnect?.setIcons;
    if (hook) hook(icons);
    return !!hook;
  }

  // ---------- веб-панель в браузере ----------
  async webPanel(id = this.state.settings.webPanel, { force = false } = {}) {
    if (!WEB_PANELS[id]) id = 'zashboard';
    const p = WEB_PANELS[id];
    if (this.status.state !== 'on') throw new Error('Сначала подключитесь: веб-панель показывает работу ядра, пока VPN включён.');
    if (this.apiInfo?.kind !== 'singbox') throw new Error('Веб-панель работает с ядром sing-box, а сейчас подключено через Xray. Выберите «sing-box» в Настройки → Ядра (или сервер, который его поддерживает) и переподключитесь.');
    await installPanel({ uiDir: path.join(this.core.dir, 'ui'), id, download, unzip, force, log: (t) => this.log(t) });
    return { url: panelUrl({ id, port: this.apiInfo.apiPort, secret: this.apiInfo.secret }), name: p.name };
  }

  async updateWebPanel(id = this.state.settings.webPanel) {
    if (!WEB_PANELS[id]) throw new Error('Неизвестная веб-панель');
    await installPanel({ uiDir: path.join(this.core.dir, 'ui'), id, download, unzip, force: true, log: (t) => this.log(t) });
    return { name: WEB_PANELS[id].name };
  }

  // ---------- панель ----------
  statsInfo() {
    const a = this.apiInfo;
    if (!a || this.status.state !== 'on' || !a.apiPort) return null;
    return { kind: a.kind, apiPort: a.apiPort, secret: a.secret, bin: this.core.binPath('xray'), env: this.core.env(), cwd: this.core.dir, accessFile: a.accessFile, servers: new Map(this.state.servers.map((x) => [x.id, x.name])) };
  }

  panelWatch() { this.stats.watch(); return this.stats.last; }
  panelConnections() { this.stats.watch(); return this.stats.connections(); }

  panelRules() {
    const s = this.state, p = s.profile;
    const byId = new Map(s.servers.map((x) => [x.id, x]));
    const group = (g) => ({ domains: p.rules[g].domains.slice(0, 500), ips: p.rules[g].ips.slice(0, 500), domainsTotal: p.rules[g].domains.length, ipsTotal: p.rules[g].ips.length });
    return {
      name: p.name, mode: s.settings.mode, globalProxy: !!p.globalProxy, final: s.settings.mode === 'global' || p.globalProxy ? 'proxy' : 'direct', order: p.routeOrder,
      groups: { direct: group('direct'), proxy: group('proxy'), block: group('block') },
      bindings: (p.serverBindings ?? []).map((b) => ({ match: b.match, server: byId.get(b.server)?.name ?? b.server })),
      apps: s.apps.map((a) => ({ exe: a.exe, mode: a.mode, server: a.server ? (a.server.startsWith('proto:') ? a.server.slice(6).toUpperCase() : (byId.get(a.server)?.name ?? '—')) : null })),
      zapretDirect: { exes: this.zd.exes, domains: this.zd.domains.slice(0, 300), domainsTotal: this.zd.domains.length, ips: this.zd.ips },
    };
  }

  // ---------- Zapret ----------
  zapretPublic() {
    const z = this.state.zapret;
    const { learned, ...cfg } = z;
    return {
      ...cfg,
      learned: Object.fromEntries(Object.entries(learned ?? {}).map(([k, m]) => [k, Object.keys(m).length])),
      runtime: { ...this.zapret.status, tail: this.zapret.tail.slice(-40) },
      bundle: this.zapretBundle,
      presetInfo: ZAPRET_PRESETS.map((p) => ({ id: p.id, name: p.name, hint: p.hint, exes: p.exes ?? [], domains: p.domains.length, ips: (p.ips ?? []).length })), // presets (из cfg) — карта «включено / выключено»
    };
  }

  async setZapret(patch = {}) {
    const old = this.state.zapret;
    const { learned: _ignored, ...clean } = patch;
    const next = normalizeZapret({ ...old, ...clean, presets: { ...old.presets, ...(clean.presets ?? {}) } });
    next.learned = old.learned;
    const sig = (z) => JSON.stringify([z.enabled && z.bypassVpn, z.presets, z.custom.map((c) => [c.exe, c.enabled, c.domains]), z.domains, z.ips]);
    this.state.zapret = next;
    await this.save();
    const z = this.zapret;
    if (next.dir !== old.dir) this.zapretBundle = await z.info().catch(() => this.zapretBundle);
    if (next.enabled && !old.enabled) { z.failedAt = 0; z.setStatus({ error: null }); }
    if (!next.enabled) { if (z.status.running || z.status.starting) await z.stop(); }
    else if (z.status.running) {
      if (['strategy', 'game', 'tcpRange', 'udpRange', 'dir'].some((k) => next[k] !== old[k])) await z.start().catch((e) => this.log(`Zapret: ${String(e.message).split('\n')[0]}`));
      else await z.refreshLists().catch(() => {}); // winws сам подхватывает изменённые списки, перезапуск не нужен
    }
    await z.syncWatch();
    if (this.status.state === 'on' && sig(old) !== sig(next)) this.scheduleReconnect(600, 'изменился список Zapret «мимо VPN»'); // список «мимо VPN» изменился
    this.pushState();
  }

  async zapretToggle(on) {
    const want = on ?? !this.state.zapret.enabled;
    await this.setZapret({ enabled: want });
    const st = this.zapret.status;
    if (want && !st.running && st.error) { // запуск не удался: возвращаем выключатель и показываем причину
      this.state.zapret.enabled = false;
      await this.save();
      await this.zapret.syncWatch();
      this.pushState();
      throw new Error(String(st.error).split('\n')[0]);
    }
  }

  async zapretAutoPick() {
    if (['on', 'connecting'].includes(this.status.state)) throw new Error('Отключите VPN на время подбора: иначе проверка идёт через туннель и результат неверный.');
    const res = await this.zapret.autoPick();
    if (res.best && res.best.score > res.baseline) {
      this.state.zapret.strategy = res.best.id;
      await this.save();
      this.log(`Zapret: подобрана стратегия «${res.best.id}» (доступно ${res.best.score} из ${res.total}).`);
    }
    if (this.state.zapret.enabled) await this.zapret.syncWatch();
    this.pushState();
    return res;
  }

  zapretCancel() { this.zapret.cancel = true; }
  zapretCommand() { return this.zapret.describe(); }

  async zapretUpdate() {
    const was = this.zapret.status.running;
    if (was) await this.zapret.stop();
    try {
      const res = await updateBundle({ dataDir: this.dataDir, download, unzip, log: (t) => this.log(t) });
      this.zapretBundle = await this.zapret.info();
      this.log(`Zapret: сборка обновлена до ${res.version ?? 'новой версии'}.`);
      return res;
    } finally {
      if (was) await this.zapret.start().catch((e) => this.log(`Zapret: ${String(e.message).split('\n')[0]}`));
      this.pushState();
    }
  }

  // ---------- выбор программ ----------
  async pickFiles(opts = {}) {
    const hook = globalThis.__uniconnect?.pickFiles; // родное окно Electron, если есть
    if (process.platform !== 'win32') {
      if (!hook) throw new Error('Окно выбора файлов есть только в окне UniConnect. Добавьте программу вручную по имени процесса.');
      return (await Promise.all((await hook(opts)).map((p) => unixFileToApp(p)))).filter(Boolean);
    }
    return filesToApps(hook ? await hook(opts) : await pickFilesDialog(opts));
  }

  async browserFingerprint() { return detectBrowserFp({ force: true }); }

  // иконки программ по путям к exe: { путь → data:image/png } (только в окне UniConnect)
  async appIcons(paths) {
    const hook = globalThis.__uniconnect?.fileIcon;
    if (!hook || !Array.isArray(paths)) return {};
    this.iconCache ??= new Map();
    const out = {};
    for (const p of paths.slice(0, 200)) {
      if (typeof p !== 'string' || !p) continue;
      if (!this.iconCache.has(p)) this.iconCache.set(p, await hook(p).catch(() => null));
      if (this.iconCache.get(p)) out[p] = this.iconCache.get(p);
    }
    return out;
  }

  async scanInstalledApps(force) {
    if (process.platform === 'darwin') return mergeApps(await scanMac());
    if (process.platform === 'linux') return mergeApps(await scanLinux());
    return scanInstalled({ force: !!force });
  }

  // ---------- ядро ----------
  async coreStatus() { const cs = await this.core.status(); cs.awg = !!(await this.awg.find()); this.coreInfo = cs; return cs; }

  async installCore(which = 'all') {
    const progress = (text, p) => this.emit('progress', { text, p });
    try {
      await this.core.install(which, progress);
      if (which !== 'singbox') {
        try { await this.core.updateGeo(this.state.profile.geo, progress); } catch (e) { this.emit('log', `Гео-базы не обновились: ${e.message}`); }
      }
    } finally { this.emit('progress', null); }
    this.coreInfo = await this.core.status();
    this.tunInfo = await this.tunRightsInfo().catch(() => null);
    if (process.platform !== 'win32' && this.state.settings.tun && !this.tunInfo?.ready) this.log('Ядра обновлены: права для TUN нужно выдать заново (кнопка «Разрешить TUN» на главной).');
    this.pushState();
    return this.coreInfo;
  }

  // ---------- WARP и мосты ----------
  async registerWarp(endpoint) {
    parseEndpoint(endpoint); // проверка формата до обращения к Cloudflare
    const viaProxy = (port) => async (url, opts = {}) => {
      const r = await requestViaProxy({ proxyPort: port, url, method: opts.method, headers: opts.headers, body: opts.body, timeout: 20000 });
      return { ok: r.status >= 200 && r.status < 300, status: r.status, json: async () => JSON.parse(r.body) };
    };
    let srv = null, lastErr = null;
    const attempts = [];
    if (this.status.state === 'on' && this.httpPort && await waitPort(this.httpPort, 600)) attempts.push(() => registerWarp(endpoint, viaProxy(this.httpPort)));
    attempts.push(() => registerWarp(endpoint));
    // запасной путь: временное ядро на рабочем сервере (если api.cloudflareclient.com закрыт у провайдера)
    const cands = this.state.servers.filter((x) => !x.warp && enginesFor(x, new Map(this.state.servers.map((y) => [y.id, y]))).length);
    cands.sort((a) => (a.id === this.state.selectedServerId ? -1 : 0));
    for (const c of cands.slice(0, 3)) {
      attempts.push(async () => {
        const out = await this.withTempProxy(c, (port) => registerWarp(endpoint, viaProxy(port)));
        if (!out) throw new Error(`через сервер «${c.name}» не получилось`);
        return out;
      });
    }
    for (const run of attempts) {
      try { srv = await run(); break; } catch (e) { lastErr = e; this.log(`WARP: попытка не удалась (${e.message})`); }
    }
    if (!srv) throw lastErr ?? new Error('Не удалось зарегистрировать WARP');
    this.state.servers = this.state.servers.filter((x) => x.id !== srv.id);
    this.state.servers.push(srv);
    if (!this.state.selectedServerId) this.state.selectedServerId = srv.id;
    await this.save(); this.pushState();
    return srv.id;
  }

  async updateWarp(id, endpoint) {
    const srv = this.state.servers.find((x) => x.id === id && x.protocol === 'wireguard');
    if (!srv) throw new Error('WARP-сервер не найден');
    Object.assign(srv, parseEndpoint(endpoint));
    await this.save(); this.pushState();
    if (this.status.state === 'on') this.scheduleReconnect(400, 'изменился адрес WARP');
  }

  // Мост: сервер serverId будет открываться через viaId (null — без моста)
  async setVia(serverId, viaId) {
    const srv = this.state.servers.find((x) => x.id === serverId);
    if (!srv) throw new Error('Сервер не найден');
    if (viaId) {
      if (viaId === serverId) throw new Error('Сервер не может быть мостом сам для себя');
      if (!this.state.servers.some((x) => x.id === viaId)) throw new Error('Мост не найден');
      const old = srv.via; srv.via = viaId;
      try { enginesFor(srv, new Map(this.state.servers.map((x) => [x.id, x]))); chainCheck(this.state.servers, srv); } catch (e) { srv.via = old; throw e; }
    } else delete srv.via;
    await this.save(); this.pushState();
    if (this.status.state === 'on') this.scheduleReconnect(400, 'изменился мост');
  }

  // ---------- обновление программы из GitHub ----------
  async checkUpdate({ quiet = false } = {}) {
    try {
      this.update = await checkUpdate();
      if (this.update.available && !quiet) this.log(`Доступна новая версия UniConnect ${this.update.latest} (у вас ${this.update.current}).`);
    } catch (e) {
      this.update = { current: appVersion(), error: e.message, checkedAt: Date.now() };
      if (!quiet) throw new Error(`Не удалось проверить обновления: ${e.message}`);
    }
    this.pushState();
    return this.update;
  }

  async installUpdate() {
    const info = this.update?.available ? this.update : await this.checkUpdate();
    if (!info.available) throw new Error(`Уже стоит последняя версия (${info.current}).`);
    if (process.platform !== 'win32') return { open: info.page ?? RELEASES_URL };
    this.log(`Обновление: скачиваю UniConnect ${info.latest}…`);
    try { await installUpdate(info, { onProgress: (text, p) => this.emit('progress', { text, p }) }); }
    finally { this.emit('progress', null); }
    this.log('Обновление: установщик запущен, UniConnect перезапустится сам.');
    return { started: true };
  }

  // Xray берёт geosite:/geoip: из geosite.dat/geoip.dat. В архиве Xray базы v2fly без ru-blocked — с ними Xray не запустится.
  async ensureGeo() {
    const geo = this.state.profile.geo ?? defaultProfile().geo;
    if ((await this.core.geoSource()) === geo.geositeUrl) return;
    this.log('Скачиваю гео-базы (geosite.dat, geoip.dat)…');
    try { await this.core.updateGeo(geo, (text, p) => this.emit('progress', { text, p })); this.log('Гео-базы обновлены.'); }
    catch (e) { this.log(`Гео-базы не скачались: ${e.message}. Xray возьмёт те, что есть.`); }
    finally { this.emit('progress', null); }
  }

  // гео-базы и наборы правил: geoip/geosite.dat и все скачанные .srs (по кнопке и по расписанию)
  async updateGeo({ quiet = false } = {}) {
    const prog = (text, p) => { if (!quiet) this.emit('progress', { text, p }); };
    let datErr = null;
    try { await this.core.updateGeo(this.state.profile.geo ?? defaultProfile().geo, prog); } catch (e) { datErr = e; }
    const rs = await this.core.refreshRuleSets(prog).catch(() => ({ total: 0, ok: 0 }));
    if (!quiet) this.emit('progress', null);
    this.state.geoUpdatedAt = Date.now();
    await this.save(); this.pushState();
    this.log(`Гео-базы обновлены${datErr ? ` (geoip/geosite.dat: ${datErr.message})` : ''}, наборов правил: ${rs.ok} из ${rs.total}. Новые базы применятся при следующем подключении.`);
    return this.core.status();
  }
  // раз в N дней (Настройки → Ядра → «Обновлять гео-базы»; 0 — не обновлять)
  async geoTick() {
    const days = Number(this.state.settings.geoUpdateDays ?? 7);
    if (!days || this.geoBusy) return;
    if (Date.now() - (this.state.geoUpdatedAt ?? 0) < days * 86400000) return;
    this.geoBusy = true;
    try { await this.updateGeo({ quiet: true }); } catch (e) { this.log(`Автообновление гео-баз: ${e.message}`); } finally { this.geoBusy = false; }
  }

  // выходной IP через VPN и страна (Cloudflare /cdn-cgi/trace), кэш на минуту
  async exitInfo() {
    if (this.status.state !== 'on') return null;
    const key = `${this.status.since}|${this.state.selectedServerId}`;
    if (this.exitCache?.key === key && Date.now() - this.exitCache.at < 60000) return this.exitCache.info;
    const port = this.apiInfo?.probePort ?? this.httpPort;
    if (!port) return null;
    const http = await import('node:http');
    const text = await new Promise((resolve) => {
      const req = http.request({ host: '127.0.0.1', port, path: 'http://cloudflare.com/cdn-cgi/trace', headers: { Host: 'cloudflare.com' }, timeout: 8000 }, (res) => {
        let b = ''; res.on('data', (c) => { b += c; }); res.on('end', () => resolve(b));
      });
      req.on('timeout', () => req.destroy()); req.on('error', () => resolve('')); req.end();
    });
    const kv = Object.fromEntries(text.split('\n').map((l) => l.split('=')).filter((x) => x.length === 2));
    const srv = this.state.servers.find((x) => x.id === this.state.selectedServerId);
    const info = kv.ip ? { ip: kv.ip, country: kv.loc ?? '', server: srv ? `${srv.address}:${srv.port}` : '' } : null;
    this.exitCache = { key, at: Date.now(), info };
    return info;
  }

  // быстрая проверка, что трафик реально идёт
  async checkConnection() {
    if (this.status.state !== 'on') throw new Error('Сначала подключитесь');
    const t0 = Date.now();
    const http = await import('node:http');
    const viaPort = this.apiInfo?.probePort ?? this.httpPort; // проверочный вход всегда идёт через VPN, даже если правила пускают сайт напрямую
    if (viaPort) {
      await new Promise((resolve, reject) => {
        const req = http.request({ host: '127.0.0.1', port: viaPort, path: 'http://cp.cloudflare.com/generate_204', headers: { Host: 'cp.cloudflare.com' }, timeout: 8000 }, (res) => { res.resume(); resolve(); });
        req.on('timeout', () => req.destroy(new Error('таймаут')));
        req.on('error', reject);
        req.end();
      });
    } else {
      await fetch('http://cp.cloudflare.com/generate_204', { signal: AbortSignal.timeout(8000) });
    }
    return Date.now() - t0;
  }

  getLogs() { return this.logs; }

  /* Полный сброс: отключаемся, снимаем всё, что программа меняла в системе, и стираем настройки, серверы, подписки, профили и WARP.
     Журнал (server.log) остаётся. Скачанные ядра, гео-базы и сборка Zapret удаляются только с withDownloads. */
  async resetAll({ withDownloads = false } = {}) {
    clearTimeout(this.reconnectTimer);
    await this.zapret.shutdown().catch(() => {});
    await this.queue(() => this._disconnect());
    await this.kill.release({ quiet: true }).catch(() => {});
    await clearSystemProxy().catch(() => {});
    if (await isAutostart().catch(() => false)) await setAutostart(false, this.rootDir).catch((e) => this.log('Сброс: автозапуск не убран: ' + e.message));
    const keep = new Set(['server.log', ...(withDownloads ? [] : ['zapret-bundle'])]);
    for (const name of await fs.readdir(this.dataDir).catch(() => [])) {
      if (keep.has(name)) continue;
      await fs.rm(path.join(this.dataDir, name), { recursive: true, force: true }).catch((e) => this.log(`Сброс: не удалось удалить ${name}: ${e.message}`));
    }
    if (withDownloads) {
      for (const f of [this.core.binPath('xray'), this.core.binPath('singbox'), path.join(this.core.dir, 'geoip.dat'), path.join(this.core.dir, 'geosite.dat')])
        await fs.rm(f, { force: true }).catch(() => {});
    }
    const apiSecret = this.state.apiSecret; // открытая веб-панель и окно программы не теряют доступ
    await saveJson(this.file, { apiSecret });
    this.pings = {}; this.pingAt = {}; this.health = {}; this.autoBad = new Map(); this.tunBroken = false; this.killArmed = false;
    await this.init();
    this.log(withDownloads ? 'Полный сброс: настройки, серверы и скачанные ядра удалены.' : 'Полный сброс: настройки, серверы, подписки и WARP удалены. Ядра оставлены.');
    this.pushState();
    return true;
  }

  async shutdown() {
    clearTimeout(this.reconnectTimer);
    clearInterval(this.healthTimer);
    clearInterval(this.watchdog);
    this.stats.stop();
    await this.zapret.shutdown().catch(() => {});
    await this.queue(() => this._disconnect());
    await this.kill.release({ quiet: true }).catch(() => {}); // закрываете программу: интернет не должен остаться заблокированным
  }
}
