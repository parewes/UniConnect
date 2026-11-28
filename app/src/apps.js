// Приложения: режим для каждой программы + автопоиск запущенных процессов.
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';

const run = promisify(execFile);

// vpn    – весь трафик приложения через туннель (TUN), включая UDP
// proxy  – только через системный прокси; то, что приложение шлёт мимо прокси, идёт напрямую
// direct – мимо VPN полностью
// default – решают обычные правила профиля
export const APP_MODES = ['default', 'vpn', 'proxy', 'direct'];

// Только подписи для списка. Режимы за пользователя НЕ выставляются.
export const KNOWN_APPS = [
  { label: 'Valorant', kind: 'game', exes: ['VALORANT.exe', 'VALORANT-Win64-Shipping.exe', 'RiotClientServices.exe', 'RiotClientUx.exe', 'vgc.exe'] },
  { label: 'Counter-Strike 2', kind: 'game', exes: ['cs2.exe'] },
  { label: 'Steam', kind: 'game', exes: ['steam.exe', 'steamwebhelper.exe', 'steamservice.exe'] },
  { label: 'League of Legends', kind: 'game', exes: ['LeagueClient.exe', 'LeagueClientUx.exe', 'LeagueClientUxRender.exe', 'League of Legends.exe'] },
  { label: 'Fortnite', kind: 'game', exes: ['FortniteLauncher.exe', 'FortniteClient-Win64-Shipping.exe', 'FortniteClient-Win64-Shipping_EAC_EOS.exe'] },
  { label: 'Roblox', kind: 'game', exes: ['RobloxPlayerLauncher.exe', 'RobloxPlayerBeta.exe', 'RobloxPlayerInstaller.exe'] },
  { label: 'Escape from Tarkov', kind: 'game', exes: ['BsgLauncher.exe', 'EscapeFromTarkov.exe'] },
  { label: 'Epic Games', kind: 'game', exes: ['EpicGamesLauncher.exe', 'EpicWebHelper.exe'] },
  { label: 'Battle.net', kind: 'game', exes: ['Battle.net.exe', 'Agent.exe'] },
  { label: 'Minecraft', kind: 'game', exes: ['MinecraftLauncher.exe', 'Minecraft.exe'] },
  { label: 'FACEIT', kind: 'game', exes: ['FACEIT.exe'] },
  { label: 'Discord', kind: 'chat', exes: ['Discord.exe'] },
  { label: 'Telegram', kind: 'chat', exes: ['Telegram.exe'] },
  { label: 'Chrome', kind: 'browser', exes: ['chrome.exe'] },
  { label: 'Edge', kind: 'browser', exes: ['msedge.exe'] },
  { label: 'Firefox', kind: 'browser', exes: ['firefox.exe'] },
];

export function labelFor(exe) {
  const k = KNOWN_APPS.find((a) => a.exes.some((e) => e.toLowerCase() === exe.toLowerCase()));
  return k ? { label: k.label, kind: k.kind } : null;
}

export async function scanRunningProcesses() {
  let names = [];
  if (process.platform === 'win32') {
    const { stdout } = await run('tasklist', ['/fo', 'csv', '/nh']);
    names = stdout.split(/\r?\n/).map((l) => l.match(/^"([^"]+)"/)?.[1]).filter(Boolean);
  } else {
    const { stdout } = await run('ps', ['-eo', 'comm=']);
    names = stdout.split('\n').map((l) => l.trim().split('/').pop()).filter(Boolean); // macOS отдаёт полный путь
  }
  return [...new Set(names)].sort((a, b) => a.localeCompare(b)).map((exe) => ({ exe, known: labelFor(exe) }));
}

// Правило на программу должно ловить и те процессы, которые реально ходят в сеть:
//  • лаунчер и игра — разные файлы (VALORANT.exe → VALORANT-Win64-Shipping.exe, RobloxPlayerLauncher.exe → RobloxPlayerBeta.exe);
//  • регистр имени: в списке «discord.exe», а на диске «Discord.exe» — ядро сравнивает имена буква в букву.
// Поэтому каждое правило раскрывается в семейство процессов и в варианты написания. Свои правила пользователя важнее:
// процесс, для которого задан свой режим, в чужое семейство не попадает.
export function expandApps(apps, running = []) {
  const actual = new Map(running.map((r) => [String(r.exe ?? r).toLowerCase(), String(r.exe ?? r)]));
  const own = new Set(apps.map((a) => a.exe.toLowerCase()));
  const out = [];
  for (const a of apps) {
    const lower = a.exe.toLowerCase();
    const fam = KNOWN_APPS.find((k) => k.exes.some((e) => e.toLowerCase() === lower));
    const base = a.exe.replace(/\.exe$/i, '');
    const names = [a.exe, ...(fam?.exes ?? []), ...(/\.exe$/i.test(a.exe) && !/-shipping$/i.test(base) ? [`${base}-Win64-Shipping.exe`] : [])]
      .filter((n) => n.toLowerCase() === lower || !own.has(n.toLowerCase()));
    const seen = new Set();
    for (const n of names) for (const v of [n, n.toLowerCase(), actual.get(n.toLowerCase())]) {
      if (v && !seen.has(v)) { seen.add(v); out.push({ ...a, exe: v, of: a.exe }); }
    }
  }
  return out;
}

// apps: [{ exe: 'Discord.exe', mode: 'vpn', serverId?: 'abc123' }, ...]
// tagFor(app) → тег выходного узла для приложения (по умолчанию общий «proxy»)
export function appRules(apps, tags, tagFor = () => tags.proxy) {
  const direct = [];
  const vpn = new Map();
  const proxy = new Map();
  const add = (m, tag, exe) => { if (!m.has(tag)) m.set(tag, []); m.get(tag).push(exe); };
  for (const a of apps) {
    if (a.mode === 'direct') direct.push(a.exe);
    else if (a.mode === 'vpn') add(vpn, tagFor(a), a.exe);
    else if (a.mode === 'proxy') add(proxy, tagFor(a), a.exe);
  }
  const rules = [];
  if (direct.length) rules.push({ type: 'field', process: direct, outboundTag: tags.direct });
  for (const [tag, exes] of vpn) rules.push({ type: 'field', process: exes, outboundTag: tag });
  const allProxy = [];
  for (const [tag, exes] of proxy) {
    rules.push({ type: 'field', process: exes, inboundTag: [tags.socks, tags.http], outboundTag: tag });
    allProxy.push(...exes);
  }
  // то, что приложение с режимом «прокси» всё же отправило в TUN, не забираем
  if (allProxy.length) rules.push({ type: 'field', process: allProxy, inboundTag: [tags.tun], outboundTag: tags.direct });
  return rules;
}
