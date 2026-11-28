// Список установленных программ и игр (Steam, Epic, реестр, Меню Пуск) и системное окно выбора файлов.
// Всё, что требует Windows (реестр, ярлыки, диалог), идёт через PowerShell; разбор — обычный Node, его можно проверить тестами.
import path from 'node:path';
import { promises as fs } from 'node:fs';
import { execFile } from 'node:child_process';
import { exeName } from './procnet.js';

const win = process.platform === 'win32';

export function runPowerShell(script, { sta = false, timeout = 30000 } = {}) {
  const enc = Buffer.from(`[Console]::OutputEncoding = [System.Text.Encoding]::UTF8\n${script}`, 'utf16le').toString('base64');
  const args = ['-NoProfile', '-NonInteractive', ...(sta ? ['-STA'] : []), '-ExecutionPolicy', 'Bypass', '-EncodedCommand', enc];
  return new Promise((resolve, reject) => execFile('powershell', args, { windowsHide: true, timeout, maxBuffer: 32 * 1024 * 1024 }, (err, stdout, stderr) => {
    if (err) reject(new Error(String(stderr || err.message).trim().split('\n')[0] || 'PowerShell завершился с ошибкой'));
    else resolve(String(stdout).replace(/^\uFEFF/, ''));
  }));
}

const asArray = (x) => (x == null || x === '' ? [] : Array.isArray(x) ? x : [x]);
const JUNK = /^(unins\w*|uninstall\w*|setup\w*|install\w*|vc_?redist[\w.]*|vcredist[\w.]*|dxsetup|dxwebsetup|crash\w*|unitycrash\w*|ue4prereq\w*|dotnet\w*|redist\w*|cef\w*|helper\w*|updater?|update|squirrel|7z\w*|notification_helper|elevate|createdump|installer\w*|easyanticheat\w*|beclient\w*|battleye\w*)\.exe$/i;
const isJunk = (name) => JUNK.test(name);

/* ---------- Steam / Epic ---------- */
export function parseVdfPaths(text) {
  return [...String(text).matchAll(/"path"\s+"([^"]+)"/gi)].map((m) => m[1].replace(/\\\\/g, '\\'));
}

export function parseAcf(text) {
  const get = (k) => String(text).match(new RegExp(`"${k}"\\s+"([^"]*)"`, 'i'))?.[1] ?? '';
  return { appid: get('appid'), name: get('name'), installdir: get('installdir') };
}

async function listExes(dir, depth, maxDepth, out, budget) {
  if (depth > maxDepth || budget.left <= 0) return;
  let entries = [];
  try { entries = await fs.readdir(dir, { withFileTypes: true }); } catch { return; }
  for (const e of entries) {
    if (budget.left-- <= 0) return;
    const full = path.join(dir, e.name);
    if (e.isFile() && /\.exe$/i.test(e.name) && !isJunk(e.name)) out.push({ name: e.name, full, depth });
    else if (e.isDirectory() && !/^(_?redist|__installer|directx|vcredist|eac|easyanticheat|battleye|crashreport\w*|crashpad\w*|engine|\.\w+)$/i.test(e.name)) await listExes(full, depth + 1, maxDepth, out, budget);
  }
}

const tokens = (s) => String(s).toLowerCase().split(/[^a-z0-9а-яё]+/).filter((t) => t.length > 2);

// Основные процессы игры: exe в корне и «боевой» exe в Binaries\Win64 / bin\win64 (Unreal, Source 2 и т.п.)
export async function gameExes(dir, title = '') {
  const found = [];
  await listExes(dir, 0, 3, found, { left: 600 });
  const want = new Set(tokens(`${title} ${path.basename(dir)}`));
  const score = (x) => {
    let s = 0;
    if (/shipping/i.test(x.name)) s += 6;
    if (/[\\/](binaries[\\/]win64|bin[\\/]win64|win64|x64)[\\/][^\\/]+$/i.test(x.full)) s += 3;
    if (x.depth === 0) s += 2;
    for (const t of tokens(x.name.replace(/\.exe$/i, ''))) if (want.has(t)) s += 3;
    if (/launcher|crash|report|config|benchmark|editor|server|tool/i.test(x.name)) s -= 4;
    return s;
  };
  const ranked = found.map((x) => ({ ...x, s: score(x) })).filter((x) => x.s > 0).sort((a, b) => b.s - a.s || a.depth - b.depth);
  const seen = new Set();
  const out = [];
  for (const x of ranked) { const k = x.name.toLowerCase(); if (!seen.has(k)) { seen.add(k); out.push(x); } if (out.length >= 3) break; }
  return out.map((x) => ({ exe: x.name, path: x.full }));
}

export async function steamGames(steamRoot, extraLibraries = []) {
  const libs = new Set([steamRoot, ...extraLibraries].filter(Boolean));
  try { for (const p of parseVdfPaths(await fs.readFile(path.join(steamRoot, 'steamapps', 'libraryfolders.vdf'), 'utf8'))) libs.add(p); } catch { /* нет файла */ }
  const games = [];
  for (const lib of libs) {
    const apps = path.join(lib, 'steamapps');
    let files = [];
    try { files = (await fs.readdir(apps)).filter((f) => /^appmanifest_\d+\.acf$/i.test(f)); } catch { continue; }
    for (const f of files) {
      let info;
      try { info = parseAcf(await fs.readFile(path.join(apps, f), 'utf8')); } catch { continue; }
      if (!info.name || !info.installdir || /^(Steamworks Common|Steam Linux Runtime|Proton)/i.test(info.name)) continue;
      const dir = path.join(apps, 'common', info.installdir);
      const exes = await gameExes(dir, info.name);
      if (exes.length) games.push({ name: info.name, source: 'Steam', kind: 'game', exe: exes[0].exe, path: exes[0].path, exes: exes.map((x) => x.exe) });
    }
  }
  return games;
}

export async function epicGames(manifestDir) {
  const games = [];
  let files = [];
  try { files = (await fs.readdir(manifestDir)).filter((f) => /\.item$/i.test(f)); } catch { return games; }
  for (const f of files) {
    let m;
    try { m = JSON.parse(await fs.readFile(path.join(manifestDir, f), 'utf8')); } catch { continue; }
    if (!m.DisplayName || !m.InstallLocation) continue;
    const launch = m.LaunchExecutable ? path.join(m.InstallLocation, m.LaunchExecutable.replace(/\\/g, path.sep)) : '';
    const extra = await gameExes(m.InstallLocation, m.DisplayName);
    const exes = [...new Set([launch && exeName(launch), ...extra.map((x) => x.exe)].filter(Boolean))].slice(0, 3);
    if (exes.length) games.push({ name: m.DisplayName, source: 'Epic Games', kind: 'game', exe: exes[0], path: launch || extra[0]?.path || '', exes });
  }
  return games;
}

/* ---------- реестр и Меню Пуск ---------- */
const SCRIPT = `
$ErrorActionPreference = 'SilentlyContinue'
$progs = @()
foreach ($k in 'HKLM:\\SOFTWARE\\Microsoft\\Windows\\CurrentVersion\\Uninstall\\*','HKLM:\\SOFTWARE\\WOW6432Node\\Microsoft\\Windows\\CurrentVersion\\Uninstall\\*','HKCU:\\SOFTWARE\\Microsoft\\Windows\\CurrentVersion\\Uninstall\\*') {
  Get-ItemProperty $k | Where-Object { $_.DisplayName -and -not $_.SystemComponent } | ForEach-Object { $progs += [pscustomobject]@{ name = [string]$_.DisplayName; loc = [string]$_.InstallLocation; icon = [string]$_.DisplayIcon } }
}
$links = @()
$sh = New-Object -ComObject WScript.Shell
foreach ($d in @("$env:ProgramData\\Microsoft\\Windows\\Start Menu\\Programs", "$env:APPDATA\\Microsoft\\Windows\\Start Menu\\Programs")) {
  Get-ChildItem -Path $d -Recurse -Filter *.lnk | ForEach-Object {
    $l = $sh.CreateShortcut($_.FullName)
    if ($l.TargetPath -like '*.exe') { $links += [pscustomobject]@{ name = [string]$_.BaseName; target = [string]$l.TargetPath; args = [string]$l.Arguments } }
  }
}
$steam = [string](Get-ItemProperty 'HKCU:\\Software\\Valve\\Steam').SteamPath
[pscustomobject]@{ progs = @($progs); links = @($links); steam = $steam } | ConvertTo-Json -Compress -Depth 4
`;

const normName = (s) => String(s).toLowerCase().replace(/[^a-zа-яё0-9]+/g, '');

export function appsFromWindows(data) {
  const out = [];
  for (const l of asArray(data.links)) {
    let exe = exeName(l.target);
    const squirrel = String(l.args ?? '').match(/--processStart\s+"?([^"\s]+\.exe)/i); // Discord, Slack и др.: ярлык ведёт на Update.exe
    if (squirrel) exe = squirrel[1];
    if (!exe || isJunk(exe) || /^(update|squirrel)\.exe$/i.test(exe) && !squirrel) continue;
    if (/uninstall|удал|readme|help|справк/i.test(l.name)) continue;
    out.push({ name: l.name, exe, path: squirrel ? '' : l.target, source: 'Меню Пуск', kind: 'app' });
  }
  for (const p of asArray(data.progs)) {
    const icon = String(p.icon ?? '').replace(/,\s*-?\d+$/, '').replace(/^"+|"+$/g, '');
    const exe = /\.exe$/i.test(icon) ? exeName(icon) : '';
    if (!exe || isJunk(exe)) continue;
    out.push({ name: p.name, exe, path: icon, source: 'Установленные', kind: 'app' });
  }
  return out;
}

export function mergeApps(list) {
  const byExe = new Map();
  for (const a of list) {
    const k = a.exe.toLowerCase();
    const cur = byExe.get(k);
    if (!cur) { byExe.set(k, { ...a }); continue; }
    if (a.kind === 'game' && cur.kind !== 'game') Object.assign(cur, { kind: 'game', source: a.source, name: a.name });
    if (!cur.path && a.path) cur.path = a.path;
  }
  const names = new Map();
  for (const a of byExe.values()) { // одинаковые названия у разных exe — различаем по имени файла
    const k = normName(a.name);
    names.set(k, (names.get(k) ?? 0) + 1);
  }
  return [...byExe.values()].map((a) => ({ ...a, title: names.get(normName(a.name)) > 1 ? `${a.name} (${a.exe})` : a.name }))
    .sort((a, b) => a.title.localeCompare(b.title, 'ru'));
}

let cache = null;
export async function scanInstalled({ force = false } = {}) {
  if (!win) return [];
  if (!force && cache && Date.now() - cache.at < 10 * 60 * 1000) return cache.list;
  let data = {};
  try { data = JSON.parse((await runPowerShell(SCRIPT, { timeout: 60000 })).trim() || '{}'); } catch (e) { if (!cache) throw e; return cache.list; }
  const all = [...appsFromWindows(data)];
  const pf86 = process.env['ProgramFiles(x86)'] || 'C:\\Program Files (x86)';
  const steamRoot = (data.steam ? String(data.steam).replace(/\//g, '\\') : path.join(pf86, 'Steam'));
  try { all.push(...await steamGames(steamRoot)); } catch { /* Steam не установлен */ }
  try { all.push(...await epicGames(path.join(process.env.ProgramData || 'C:\\ProgramData', 'Epic', 'EpicGamesLauncher', 'Data', 'Manifests'))); } catch { /* Epic не установлен */ }
  // игры: основной exe первым, остальные процессы той же игры — отдельными записями с пометкой
  const flat = [];
  for (const a of all) {
    flat.push(a);
    for (const e of (a.exes ?? []).slice(1)) flat.push({ name: `${a.name}`, exe: e, path: '', source: a.source, kind: 'game' });
  }
  cache = { at: Date.now(), list: mergeApps(flat) };
  return cache.list;
}

/* ---------- окно «Выбрать файл» ---------- */
export async function pickFilesDialog({ title = 'Выберите файл', multi = true, filter = 'Программы (*.exe)|*.exe|Все файлы (*.*)|*.*' } = {}) {
  if (!win) throw new Error('Окно выбора файлов доступно только в Windows.');
  const q = (s) => String(s).replace(/'/g, "''");
  const script = `
Add-Type -AssemblyName System.Windows.Forms
$f = New-Object System.Windows.Forms.Form
$f.TopMost = $true; $f.ShowInTaskbar = $false; $f.Opacity = 0; $f.StartPosition = 'CenterScreen'; $f.Show()
$d = New-Object System.Windows.Forms.OpenFileDialog
$d.Title = '${q(title)}'; $d.Filter = '${q(filter)}'; $d.Multiselect = ${multi ? '$true' : '$false'}; $d.CheckFileExists = $true
$r = $d.ShowDialog($f)
$f.Close()
if ($r -eq [System.Windows.Forms.DialogResult]::OK) { ConvertTo-Json -Compress -InputObject @($d.FileNames) } else { '[]' }
`;
  const out = (await runPowerShell(script, { sta: true, timeout: 10 * 60 * 1000 })).trim();
  try { return asArray(JSON.parse(out || '[]')).filter((p) => typeof p === 'string'); } catch { return []; }
}

// Файлы, выбранные в окне, → записи списка приложений
export const filesToApps = (files) => files.map((p) => ({ name: exeName(p).replace(/\.[^.]+$/, ''), exe: exeName(p), path: p, source: 'Файл', kind: 'app' })).filter((a) => a.exe);
