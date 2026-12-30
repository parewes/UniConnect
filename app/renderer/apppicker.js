'use strict';
/* Помощники для списков программ: значки и пути по имени файла, античиты, разбор введённого вручную и файлов со списком.
   Сам список — procs.js, группы в нём собирает программа (desktop/app/appgroups.go). */

const CAT = { installed: null, running: null, loading: false, error: '', at: 0 };

async function loadCatalog(force = false) {
  if (CAT.loading) return;
  CAT.loading = true; CAT.error = '';
  try {
    const [inst, run] = await Promise.all([
      call('scanInstalledApps', force).catch((e) => { CAT.error = e.message; return null; }),
      call('scanApps').catch(() => null),
    ]);
    CAT.installed = Array.isArray(inst) ? inst : (CAT.installed ?? []);
    CAT.running = Array.isArray(run) ? run : (CAT.running ?? []);
    CAT.at = Date.now();
  } finally { CAT.loading = false; render(); }
  loadIcons();
}

// настоящие иконки из exe (в окне UniConnect); без них остаются цветные буквы
async function loadIcons() {
  const paths = [...new Set([...(CAT.installed ?? []), ...(CAT.running ?? [])].map((x) => x?.path).filter(Boolean))]
    .filter((p) => !(p in (CAT.icons ?? {})));
  if (!paths.length) return;
  const got = await call('appIcons', paths).catch(() => null);
  if (!got || typeof got !== 'object') return;
  CAT.icons = { ...(CAT.icons ?? {}), ...Object.fromEntries(paths.map((p) => [p, got[p] ?? null])) };
  if (Object.keys(got).length) render();
}
// путь к exe по имени процесса: из установленных или запущенных программ
function pathOf(exe) {
  const k = exeKey(exe);
  return [...(CAT.installed ?? []), ...(CAT.running ?? [])].find((x) => exeKey(x?.exe) === k && x.path)?.path ?? '';
}
const iconOf = (path) => (path && CAT.icons?.[path]) || null;

const exeKey = (s) => String(s ?? '').toLowerCase();

// Античит ('service') или игра с ним ('game'): идут мимо VPN и Zapret. Сам античит Zapret не трогает и при выключенной настройке.
function antiCheatOf(exe, forZapret = false) {
  const a = S.zapret?.antiCheat, k = exeKey(exe), has = (list) => (list ?? []).some((x) => exeKey(x) === k);
  if (!forZapret && !a?.direct) return null; // маршрут игры выбирает человек; Zapret её пакеты не меняет в любом случае
  return has(a?.services) ? 'service' : has(a?.games) ? 'game' : null;
}

/* Прежние папки остались только для карточки «Маршруты» на главной: по ним узнаётся значок у правил, записанных по имени файла. */
const APP_FOLDERS = [
  { id: 'valorant', name: 'Valorant + Riot Client', kind: 'game', hint: 'Игра, Riot Client, античит Vanguard; голосовой чат Vivox идёт из самой игры',
    exes: ['VALORANT.exe', 'VALORANT-Win64-Shipping.exe', 'Live.exe', 'RiotClientServices.exe', 'Riot Client.exe', 'RiotClientUx.exe', 'RiotClientUxRender.exe', 'RiotClientCrashHandler.exe', 'vgc.exe', 'vgtray.exe'] },
  { id: 'lol', name: 'League of Legends', kind: 'game', hint: 'Клиент, игра и Riot Client',
    exes: ['LeagueClient.exe', 'LeagueClientUx.exe', 'LeagueClientUxRender.exe', 'League of Legends.exe', 'RiotClientServices.exe', 'RiotClientUx.exe', 'RiotClientCrashHandler.exe'] },
  { id: 'cs2', name: 'Counter-Strike 2', kind: 'game', hint: 'Игра и старый CS:GO', exes: ['cs2.exe', 'csgo.exe'] },
  { id: 'faceit', name: 'FACEIT', kind: 'game', hint: 'Клиент FACEIT и античит', exes: ['FACEIT.exe', 'faceitclient.exe', 'FaceitService.exe'] },
  { id: 'roblox', name: 'Roblox', kind: 'game', hint: 'Игра, лаунчер, Roblox Studio и обработчик сбоев (голос и чат идут из самой игры)',
    exes: ['RobloxPlayerBeta.exe', 'RobloxPlayerLauncher.exe', 'RobloxPlayerInstaller.exe', 'RobloxStudioBeta.exe', 'RobloxStudioLauncherBeta.exe', 'RobloxStudioInstaller.exe', 'RobloxCrashHandler.exe'] },
  { id: 'fortnite', name: 'Fortnite', kind: 'game', hint: 'Игра и лаунчер',
    exes: ['FortniteLauncher.exe', 'FortniteClient-Win64-Shipping.exe', 'FortniteClient-Win64-Shipping_EAC_EOS.exe', 'FortniteClient-Win64-Shipping_BE.exe'] },
  { id: 'tarkov', name: 'Escape from Tarkov', kind: 'game', hint: 'Игра и лаунчер BSG', exes: ['BsgLauncher.exe', 'EscapeFromTarkov.exe'] },
  { id: 'steam', name: 'Steam', kind: 'game', hint: 'Клиент, встроенный браузер и служба', exes: ['steam.exe', 'steamwebhelper.exe', 'steamservice.exe'] },
  { id: 'epic', name: 'Epic Games', kind: 'game', hint: 'Лаунчер и онлайн-сервисы Epic', exes: ['EpicGamesLauncher.exe', 'EpicWebHelper.exe', 'EpicOnlineServicesHost.exe'] },
  { id: 'battlenet', name: 'Battle.net', kind: 'game', hint: 'Клиент Blizzard и агент обновлений', exes: ['Battle.net.exe', 'Agent.exe', 'BlizzardError.exe'] },
  { id: 'discord', name: 'Discord', kind: 'app', hint: 'Discord, PTB, Canary и помощники (голос и стримы идут из них же)',
    exes: ['Discord.exe', 'DiscordPTB.exe', 'DiscordCanary.exe', 'DiscordDevelopment.exe', 'Discord Helper.exe', 'DiscordHookHelper.exe', 'DiscordHookHelper64.exe'] },
  { id: 'telegram', name: 'Telegram', kind: 'app', hint: 'Telegram Desktop и популярные клиенты', exes: ['Telegram.exe', 'AyuGram.exe', 'Kotatogram.exe', '64Gram.exe'] },
  { id: 'remote', name: 'Удалённый доступ', kind: 'app', hint: 'SSH, RDP, AnyDesk, TeamViewer, RustDesk, Parsec, Radmin, Sunshine/Moonlight. Лучше «Напрямую»: без лагов и с доступом к домашней сети',
    exes: ['mstsc.exe', 'ssh.exe', 'putty.exe', 'kitty.exe', 'WinSCP.exe', 'MobaXterm.exe', 'Termius.exe', 'AnyDesk.exe', 'TeamViewer.exe', 'TeamViewer_Service.exe', 'rustdesk.exe', 'parsecd.exe', 'pservice.exe', 'Radmin.exe', 'RServer3.exe', 'sunshine.exe', 'Moonlight.exe', 'vncviewer.exe', 'tvnviewer.exe', 'msrdc.exe', 'RDCMan.exe', 'Royal TS.exe', 'mRemoteNG.exe', 'chrome_remote_desktop_host.exe', 'remoting_host.exe'] },
  { id: 'spotify', name: 'Spotify', kind: 'app', hint: 'Приложение Spotify', exes: ['Spotify.exe', 'SpotifyWebHelper.exe'] },
];
// Ввод вручную: «game.exe», «C:\Games\x\game.exe», несколько строк или через запятую
function parseManual(text) {
  return String(text ?? '').split(/[\r\n,;]+/).map((t) => t.trim().replace(/^"+|"+$/g, '')).filter(Boolean).map((t) => {
    let exe = t.split(/[\\/]/).pop();
    if (!/\.[a-z0-9]{1,5}$/i.test(exe)) exe += '.exe';
    return { name: exe.replace(/\.[^.]+$/, ''), exe, path: /[\\/]/.test(t) ? t : '', source: 'Вручную', kind: 'app' };
  }).filter((r) => r.exe.length > 4);
}

// Импорт: JSON-массив, объект с полем apps/custom/list либо просто список имён по строкам
function parseImport(text) {
  const t = String(text ?? '').trim();
  if (!t) return [];
  try {
    const j = JSON.parse(t);
    const arr = Array.isArray(j) ? j : (j?.apps ?? j?.custom ?? j?.list ?? []);
    return arr.flatMap((x) => {
      if (typeof x === 'string') return parseManual(x);
      const base = parseManual(x?.path || x?.exe || '')[0];
      if (!base) return [];
      return [{ ...base, name: x.name || base.name, path: x.path || base.path, domains: Array.isArray(x.domains) ? x.domains : undefined, source: 'Импорт' }];
    });
  } catch { return parseManual(t); }
}

function downloadText(name, text) {
  const a = h('a', { href: URL.createObjectURL(new Blob([text], { type: 'application/json' })), download: name });
  document.body.append(a); a.click(); a.remove();
}
