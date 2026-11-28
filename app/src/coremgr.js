// Управление ядром Xray: скачивание, проверка конфига, запуск/остановка.
import { spawn, execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { promises as fs, createWriteStream } from 'node:fs';
import { RULESET_URLS } from './singbox.js';
import { Readable } from 'node:stream';
import { pipeline } from 'node:stream/promises';
import path from 'node:path';
import os from 'node:os';
import { fileURLToPath } from 'node:url';

const run = promisify(execFile);
const win = process.platform === 'win32';
const XRAY_BIN = win ? 'xray.exe' : 'xray';
const SB_BIN = win ? 'sing-box.exe' : 'sing-box';
const CORE_NAMES = { xray: 'Xray', singbox: 'sing-box', uni: 'UniConnect Core' };
// Своё ядро (sing-box + Xray + mihomo в одном процессе) лежит в программе: app/bin/uniconnect-core(.exe)
export const UNI_BIN = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'bin', win ? 'uniconnect-core.exe' : 'uniconnect-core'); // fileURLToPath: путь с кириллицей и пробелами
const sbLike = (core) => core === 'singbox' || core === 'uni';
const arm = process.arch === 'arm64';
import { coreAssets } from './platform.js';

const exists = (p) => fs.access(p).then(() => true, () => false);

export async function download(url, dest, onProgress) {
  const res = await fetch(url, { headers: { 'User-Agent': 'vpn-client' }, redirect: 'follow' });
  if (!res.ok) throw new Error(`Загрузка ${url}: HTTP ${res.status}`);
  const total = Number(res.headers.get('content-length')) || 0;
  let got = 0;
  const src = Readable.fromWeb(res.body);
  src.on('data', (c) => { got += c.length; if (total) onProgress?.(got / total); });
  await pipeline(src, createWriteStream(dest));
}

// Windows 10+ содержит tar.exe (bsdtar), который умеет распаковывать zip
export async function unzip(zip, dir) {
  await fs.mkdir(dir, { recursive: true });
  if (/\.tar\.gz$/.test(zip)) { await run('tar', ['-xzf', zip, '-C', dir]); return; }
  if (win) { await run('tar.exe', ['-xf', zip, '-C', dir]); return; }
  // macOS: unzip есть всегда; на минимальном Linux его может не быть — тогда python3 или bsdtar
  const tries = [['unzip', ['-o', '-q', zip, '-d', dir]], ['python3', ['-m', 'zipfile', '-e', zip, dir]], ['bsdtar', ['-xf', zip, '-C', dir]]];
  let last;
  for (const [cmd, args] of tries) {
    try { await run(cmd, args); return; } catch (e) { last = e; if (e.code !== 'ENOENT') break; }
  }
  throw new Error(last?.code === 'ENOENT' ? 'Нечем распаковать zip: установите пакет unzip.' : `Распаковка ${path.basename(zip)}: ${last?.message}`);
}

async function walk(dir) {
  const out = [];
  for (const e of await fs.readdir(dir, { withFileTypes: true })) {
    const p = path.join(dir, e.name);
    if (e.isDirectory()) out.push(...await walk(p)); else out.push(p);
  }
  return out;
}

const versionOf = async (bin, args) => {
  try { return (await run(bin, args, { timeout: 5000 })).stdout.split('\n')[0].trim(); } catch { return 'установлен'; }
};

export class CoreManager {
  // coreDir: папка runtime (ядра, гео-базы, wintun.dll); rootDir: папка программы (там может лежать свой wintun.dll)
  constructor({ coreDir, emit, rootDir = null }) {
    this.dir = coreDir;
    this.rootDir = rootDir;
    this.emit = emit;
    this.proc = null;
    this.running_core = null;
    this.tail = [];
    this.lastCore = null;
  }

  get xrayPath() { return path.join(this.dir, XRAY_BIN); }
  get singboxPath() { return path.join(this.dir, SB_BIN); }
  get uniPath() { return process.env.UNICONNECT_CORE || UNI_BIN; }
  binPath(core) { return core === 'uni' ? this.uniPath : core === 'singbox' ? this.singboxPath : this.xrayPath; }
  get ruleSetDir() { return path.join(this.dir, 'rulesets'); }

  async status() {
    const xv = (await exists(this.xrayPath)) ? await versionOf(this.xrayPath, ['version']) : null;
    const sv = (await exists(this.singboxPath)) ? await versionOf(this.singboxPath, ['version']) : null;
    const uv = (await exists(this.uniPath)) ? await versionOf(this.uniPath, ['version']) : null;
    return {
      uni: !!uv, uniVersion: uv,
      xray: !!xv, version: xv, // version/xray оставлены для совместимости
      singbox: !!sv, singboxVersion: sv,
      wintun: win ? await exists(path.join(this.dir, 'wintun.dll')) : true,
      geo: (await exists(path.join(this.dir, 'geoip.dat'))) && (await exists(path.join(this.dir, 'geosite.dat'))),
    };
  }

  // wintun.dll: сначала свой из папки программы (как в INCY/Karing), иначе официальный с wintun.net
  async ensureWintun(tmp, onProgress) {
    if (!win) return;
    const target = path.join(this.dir, 'wintun.dll');
    if (await exists(target)) return;
    const own = this.rootDir && path.join(this.rootDir, 'wintun.dll');
    if (own && await exists(own)) { await fs.copyFile(own, target); return; }
    onProgress?.('Скачиваю wintun.dll…', 0);
    const wz = path.join(tmp, 'wintun.zip');
    await download('https://www.wintun.net/builds/wintun-0.14.1.zip', wz, (p) => onProgress?.('Скачиваю wintun.dll…', p));
    await unzip(wz, path.join(tmp, 'wintun'));
    await fs.copyFile(path.join(tmp, 'wintun', 'wintun', 'bin', arm ? 'arm64' : 'amd64', 'wintun.dll'), target);
  }

  async installXray(tmp, onProgress) {
    onProgress?.('Ищу последнюю версию Xray…', 0);
    const rel = await (await fetch('https://api.github.com/repos/XTLS/Xray-core/releases/latest', { headers: { 'User-Agent': 'vpn-client' } })).json();
    const want = coreAssets().xray; // Windows, macOS (Apple Silicon / Intel), Linux (x64 / arm64)
    const asset = rel.assets?.find((a) => a.name === want);
    if (!asset) throw new Error(`В релизе Xray ${rel.tag_name ?? '?'} нет файла ${want}`);
    const zip = path.join(tmp, 'xray.zip');
    await fs.rm(this.xrayPath, { force: true }); // на macOS у старого файла может быть владелец root (права для TUN)
    await download(asset.browser_download_url, zip, (p) => onProgress?.(`Скачиваю Xray ${rel.tag_name}…`, p));
    await unzip(zip, this.dir);
    if (!win) await fs.chmod(this.xrayPath, 0o755);
  }

  async installSingbox(tmp, onProgress) {
    onProgress?.('Ищу последнюю версию sing-box…', 0);
    const res = await fetch('https://api.github.com/repos/SagerNet/sing-box/releases/latest', { headers: { 'User-Agent': 'vpn-client' } });
    const rel = await res.json();
    const ver = String(rel.tag_name ?? '').replace(/^v/, '');
    const want = coreAssets().singbox(ver);
    const asset = rel.assets?.find((a) => a.name === want);
    if (!asset) throw new Error(`В релизе sing-box ${rel.tag_name ?? '?'} нет файла ${want}`);
    const arc = path.join(tmp, want);
    await download(asset.browser_download_url, arc, (p) => onProgress?.(`Скачиваю sing-box ${rel.tag_name}…`, p));
    const out = path.join(tmp, 'sb');
    await unzip(arc, out);
    // в архиве есть папка sing-box-<версия>-<платформа>/: берём sing-box и все .dll рядом
    for (const f of await walk(out)) {
      const base = path.basename(f);
      if (base === SB_BIN || (win && /\.dll$/i.test(base))) { await fs.rm(path.join(this.dir, base), { force: true }); await fs.copyFile(f, path.join(this.dir, base)); }
    }
    if (!(await exists(this.singboxPath))) throw new Error('В архиве sing-box не нашёлся исполняемый файл.');
    if (!win) await fs.chmod(this.singboxPath, 0o755);
  }

  // which: 'xray' | 'singbox' | 'all'
  async install(which = 'all', onProgress) {
    await fs.mkdir(this.dir, { recursive: true });
    const tmp = await fs.mkdtemp(path.join(os.tmpdir(), 'vpncore-'));
    try {
      if (which === 'xray' || which === 'all') await this.installXray(tmp, onProgress);
      if (which === 'singbox' || which === 'all') await this.installSingbox(tmp, onProgress);
      await this.ensureWintun(tmp, onProgress);
    } finally {
      await fs.rm(tmp, { recursive: true, force: true });
    }
  }

  // Откуда скачаны geoip.dat/geosite.dat (в архиве Xray лежат базы v2fly без ru-blocked)
  async geoSource() { return (await fs.readFile(path.join(this.dir, 'geo-source.txt'), 'utf8').catch(() => '')).trim(); }

  async updateGeo(geo, onProgress) {
    await fs.mkdir(this.dir, { recursive: true });
    for (const [name, url] of [['geoip.dat', geo.geoipUrl], ['geosite.dat', geo.geositeUrl]]) {
      onProgress?.(`Обновляю ${name}…`, 0);
      const tmp = path.join(this.dir, `${name}.part`);
      await download(url, tmp, (p) => onProgress?.(`Обновляю ${name}…`, p));
      await fs.rename(tmp, path.join(this.dir, name));
    }
    await fs.writeFile(path.join(this.dir, 'geo-source.txt'), geo.geositeUrl);
  }

  // Наборы правил для sing-box (.srs): докачиваем недостающие, возвращаем множество доступных тегов
  // заново скачать уже используемые наборы правил (.srs): старый файл остаётся, если новый не скачался
  async refreshRuleSets(onProgress) {
    const files = (await fs.readdir(this.ruleSetDir).catch(() => [])).filter((f) => f.endsWith('.srs'));
    let ok = 0;
    for (const f of files) {
      const m = f.match(/^(geosite|geoip)-(.+)\.srs$/);
      if (!m) continue;
      onProgress?.(`Обновляю набор правил ${m[2]}…`, files.indexOf(f) / files.length);
      for (const url of RULESET_URLS(m[1], m[2])) {
        try { await download(url, path.join(this.ruleSetDir, `${f}.part`), null); await fs.rename(path.join(this.ruleSetDir, `${f}.part`), path.join(this.ruleSetDir, f)); ok++; break; } catch { await fs.rm(path.join(this.ruleSetDir, `${f}.part`), { force: true }); }
      }
    }
    return { total: files.length, ok };
  }

  async ensureRuleSets(list, onProgress) {
    await fs.mkdir(this.ruleSetDir, { recursive: true });
    const ok = new Set();
    for (const r of list) {
      const file = path.join(this.ruleSetDir, r.file);
      if (await exists(file)) { ok.add(r.tag); continue; }
      onProgress?.(`Скачиваю набор правил ${r.tag}…`, 0);
      for (const url of RULESET_URLS(r.kind, r.name)) {
        try { await download(url, `${file}.part`, null); await fs.rename(`${file}.part`, file); ok.add(r.tag); break; } catch { await fs.rm(`${file}.part`, { force: true }); }
      }
    }
    return ok;
  }

  env() { return { ...process.env, XRAY_LOCATION_ASSET: this.dir }; }

  async test(core, configPath) {
    const args = sbLike(core) ? ['check', '-c', configPath, '-D', this.dir] : ['run', '-test', '-c', configPath];
    try {
      await run(this.binPath(core), args, { env: this.env(), timeout: 20000, cwd: this.dir });
    } catch (e) {
      const why = ((e.stdout || '') + (e.stderr || '') || e.message).replace(/\x1b\[[0-9;]*m/g, '').trim(); // без цветовых кодов
      throw new Error(`${CORE_NAMES[core]} не принял конфиг: ${why}`);
    }
  }

  async start(core, configPath) {
    this.tail = [];
    const args = core === 'uni' ? ['run', '-c', configPath, '-D', this.dir, '--stop-on-stdin-close']
      : core === 'singbox' ? ['run', '-c', configPath, '-D', this.dir] : ['run', '-c', configPath];
    // своё ядро останавливается закрытием stdin: в Windows так адаптер TUN успевает удалиться
    const p = spawn(this.binPath(core), args, { env: this.env(), cwd: this.dir, windowsHide: true, stdio: [core === 'uni' ? 'pipe' : 'ignore', 'pipe', 'pipe'] });
    this.proc = p;
    this.running_core = core;
    const onData = (d) => {
      for (const raw of d.toString().split(/\r?\n/)) {
        const line = raw.replace(/\x1b\[[0-9;]*m/g, ''); // цвета старых версий sing-box
        if (!line.trim()) continue;
        this.tail.push(line);
        if (this.tail.length > 30) this.tail.shift();
        this.emit('log', line);
      }
    };
    p.stdout.on('data', onData);
    p.stderr.on('data', onData);
    p.on('exit', (code) => {
      // остановка по нашей команде (stop) уже обнулила this.proc: это не «неожиданное» завершение
      if (this.proc !== p) return;
      this.proc = null; this.running_core = null;
      this.emit('core-exit', code);
    });
    await new Promise((r) => setTimeout(r, sbLike(core) ? 2500 : 1500));
    if (this.proc !== p) throw new Error(`${CORE_NAMES[core]} сразу завершился (код ${p.exitCode == null ? '?' : p.exitCode | 0}).\n${this.tail.slice(-8).join('\n')}`);
  }

  async stop() {
    const p = this.proc;
    if (!p) return;
    this.proc = null; this.running_core = null;
    await new Promise((resolve) => {
      if (p.exitCode != null || p.signalCode != null) { resolve(); return; }
      p.once('exit', resolve);
      if (p.stdin && !p.stdin.destroyed) {
        // своё ядро: просим закрыться само (снимет TUN), и только если не успело — убиваем
        p.stdin.on('error', () => {});
        p.stdin.end();
        setTimeout(() => { try { p.kill(); } catch { /* уже закрыто */ } }, 4000);
        setTimeout(resolve, 5000);
      } else {
        p.kill();
        setTimeout(resolve, 3000);
      }
    });
  }

  get running() { return !!this.proc; }
}
