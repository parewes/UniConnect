import test from 'node:test';
import assert from 'node:assert/strict';
import path from 'node:path';
import os from 'node:os';
import { promises as fs } from 'node:fs';
import { parseVdfPaths, parseAcf, gameExes, steamGames, epicGames, appsFromWindows, mergeApps, filesToApps } from '../src/appscan.js';
import { parseTasklist, parseNetstat, exeName } from '../src/procnet.js';

const tmp = () => fs.mkdtemp(path.join(os.tmpdir(), 'uni-scan-'));
const touch = async (...p) => { const f = path.join(...p); await fs.mkdir(path.dirname(f), { recursive: true }); await fs.writeFile(f, ''); return f; };

test('procnet: tasklist, netstat и имя exe', () => {
  assert.deepEqual(parseTasklist('"Discord.exe","1234","Console","1","90 000 K"\r\n"System Idle Process","0","Services","0","8 K"\r\n'), [{ exe: 'Discord.exe', pid: 1234 }, { exe: 'System Idle Process', pid: 0 }]);
  const n = parseNetstat(`
  TCP    192.168.1.5:50123      162.159.130.234:443    ESTABLISHED     1234
  TCP    [::1]:5000             [::]:0                 LISTENING       99
  TCP    [2606:4700::1]:443     [fe80::1%12]:55        ESTABLISHED     77
  UDP    0.0.0.0:5353           *:*                                    5
  мусор`);
  assert.equal(n.length, 4);
  assert.deepEqual(n[0], { proto: 'tcp', localIp: '192.168.1.5', localPort: 50123, remoteIp: '162.159.130.234', remotePort: 443, pid: 1234 });
  assert.equal(n[2].remoteIp, 'fe80::1');
  assert.equal(n[3].proto, 'udp'); assert.equal(n[3].remoteIp, null);
  assert.equal(exeName('"C:\\Games\\Foo Bar\\foo.exe" --arg'), 'foo.exe');
  assert.equal(exeName('Discord.exe'), 'Discord.exe');
  assert.equal(exeName(''), '');
});

test('Steam: библиотеки из libraryfolders.vdf, игры из appmanifest', async () => {
  assert.deepEqual(parseVdfPaths('"libraryfolders"\n{\n\t"0"\n\t{\n\t\t"path"\t\t"C:\\\\Program Files (x86)\\\\Steam"\n\t}\n\t"1"\n\t{\n\t\t"path"\t\t"D:\\\\Games\\\\SteamLibrary"\n\t}\n}'), ['C:\\Program Files (x86)\\Steam', 'D:\\Games\\SteamLibrary']);
  assert.deepEqual(parseAcf('"AppState"\n{\n\t"appid"\t\t"730"\n\t"name"\t\t"Counter-Strike 2"\n\t"installdir"\t\t"Counter-Strike Global Offensive"\n}'), { appid: '730', name: 'Counter-Strike 2', installdir: 'Counter-Strike Global Offensive' });
  const root = await tmp();
  const lib = path.join(root, 'SteamLib');
  await fs.mkdir(path.join(root, 'Steam', 'steamapps'), { recursive: true });
  await fs.writeFile(path.join(root, 'Steam', 'steamapps', 'libraryfolders.vdf'), `"libraryfolders" { "1" { "path" "${lib.replace(/\\/g, '\\\\')}" } }`);
  await fs.mkdir(path.join(lib, 'steamapps'), { recursive: true });
  await fs.writeFile(path.join(lib, 'steamapps', 'appmanifest_730.acf'), '"AppState" { "appid" "730" "name" "Counter-Strike 2" "installdir" "CS2" }');
  await fs.writeFile(path.join(lib, 'steamapps', 'appmanifest_228980.acf'), '"AppState" { "appid" "228980" "name" "Steamworks Common Redistributables" "installdir" "Steamworks Shared" }');
  await touch(lib, 'steamapps', 'common', 'CS2', 'game', 'bin', 'win64', 'cs2.exe');
  await touch(lib, 'steamapps', 'common', 'CS2', 'game', 'bin', 'win64', 'crashhandler64.exe');
  await touch(lib, 'steamapps', 'common', 'CS2', 'vc_redist.x64.exe');
  const games = await steamGames(path.join(root, 'Steam'));
  assert.equal(games.length, 1);
  assert.equal(games[0].name, 'Counter-Strike 2');
  assert.equal(games[0].exe, 'cs2.exe');
  assert.equal(games[0].source, 'Steam');
});

test('игра на Unreal: боевой exe из Binaries\\Win64 первым, заглушки и мусор отброшены', async () => {
  const d = await tmp();
  await touch(d, 'Valorant.exe');
  await touch(d, 'Game', 'Binaries', 'Win64', 'VALORANT-Win64-Shipping.exe');
  await touch(d, 'Engine', 'Binaries', 'ThirdParty', 'x.exe');
  await touch(d, 'unins000.exe');
  await touch(d, 'UnityCrashHandler64.exe');
  const ex = await gameExes(d, 'Valorant');
  assert.equal(ex[0].exe, 'VALORANT-Win64-Shipping.exe');
  assert.ok(ex.some((x) => x.exe === 'Valorant.exe'));
  assert.ok(!ex.some((x) => /unins|Crash|x\.exe/i.test(x.exe)));
});

test('Epic: манифесты .item', async () => {
  const man = await tmp(); const inst = await tmp();
  await touch(inst, 'Fortnite', 'FortniteLauncher.exe');
  await touch(inst, 'Fortnite', 'FortniteGame', 'Binaries', 'Win64', 'FortniteClient-Win64-Shipping.exe');
  await fs.writeFile(path.join(man, 'a.item'), JSON.stringify({ DisplayName: 'Fortnite', InstallLocation: path.join(inst, 'Fortnite'), LaunchExecutable: 'FortniteGame\\Binaries\\Win64\\FortniteClient-Win64-Shipping.exe' }));
  await fs.writeFile(path.join(man, 'bad.item'), '{не json');
  const g = await epicGames(man);
  assert.equal(g.length, 1);
  assert.equal(g[0].exe, 'FortniteClient-Win64-Shipping.exe');
  assert.equal(g[0].source, 'Epic Games');
  assert.deepEqual(await epicGames('/no/such/dir'), []);
});

test('Windows: ярлыки Squirrel (Discord), иконки реестра, дубли и одинаковые названия', () => {
  const list = appsFromWindows({
    links: [
      { name: 'Discord', target: 'C:\\Users\\a\\AppData\\Local\\Discord\\Update.exe', args: '--processStart Discord.exe' },
      { name: 'Uninstall Foo', target: 'C:\\Foo\\unins000.exe', args: '' },
      { name: 'Telegram', target: 'C:\\Telegram\\Telegram.exe', args: '' },
      { name: 'Мой Update', target: 'C:\\x\\Update.exe', args: '' },
    ],
    progs: [
      { name: 'Telegram Desktop', loc: '', icon: '"C:\\Telegram\\Telegram.exe",0' },
      { name: 'Без иконки', loc: 'C:\\x', icon: '' },
      { name: 'Удаление', loc: '', icon: 'C:\\x\\uninstall.exe' },
      { name: 'Opera', loc: '', icon: 'C:\\Opera\\launcher.exe,-1' },
    ],
  });
  const names = list.map((a) => `${a.name}:${a.exe}`);
  assert.ok(names.includes('Discord:Discord.exe'));
  assert.ok(!names.some((n) => /unins|uninstall|Мой Update/i.test(n)));
  const merged = mergeApps([...list, { name: 'Telegram', exe: 'Telegram.exe', path: '', source: 'Steam', kind: 'game' }]);
  assert.equal(merged.filter((a) => a.exe === 'Telegram.exe').length, 1);
  assert.equal(merged.find((a) => a.exe === 'Telegram.exe').path, 'C:\\Telegram\\Telegram.exe');
  const dup = mergeApps([{ name: 'App', exe: 'a.exe', path: '', source: 's', kind: 'app' }, { name: 'App', exe: 'b.exe', path: '', source: 's', kind: 'app' }]);
  assert.deepEqual(dup.map((a) => a.title), ['App (a.exe)', 'App (b.exe)']);
  assert.deepEqual(filesToApps(['C:\\G\\game one.exe']).map((a) => [a.name, a.exe]), [['game one', 'game one.exe']]);
});
