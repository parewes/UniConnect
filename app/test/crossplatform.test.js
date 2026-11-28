// macOS и Linux: ядра, права для TUN, системный прокси, автозапуск, список программ
import test from 'node:test';
import assert from 'node:assert/strict';
import { mkdtemp, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { coreAssets, tunRights, grantCommand, grantTunRights, hint } from '../src/platform.js';
import { parseServices, macCommands, setSystemProxy, clearSystemProxy } from '../src/sysproxy.js';
import { unixEntry, unixTarget, unixFile } from '../src/autostart.js';
import { parseDesktop, appFromDesktop, execName, appFromPlist, scanLinux } from '../src/appscan-unix.js';

test('ядра: правильные архивы для каждой системы и процессора', () => {
  assert.deepEqual([coreAssets('darwin', 'arm64').xray, coreAssets('darwin', 'x64').xray, coreAssets('linux', 'x64').xray, coreAssets('linux', 'arm64').xray, coreAssets('win32', 'x64').xray],
    ['Xray-macos-arm64-v8a.zip', 'Xray-macos-64.zip', 'Xray-linux-64.zip', 'Xray-linux-arm64-v8a.zip', 'Xray-windows-64.zip']);
  assert.equal(coreAssets('darwin', 'arm64').singbox('1.14.5'), 'sing-box-1.14.5-darwin-arm64.tar.gz');
  assert.equal(coreAssets('linux', 'x64').singbox('1.14.5'), 'sing-box-1.14.5-linux-amd64.tar.gz');
  assert.equal(coreAssets('win32', 'x64').singbox('1.14.5'), 'sing-box-1.14.5-windows-amd64.zip');
});

test('права для TUN: macOS — setuid root, Linux — cap_net_admin, root — сразу можно', async () => {
  const bins = ['/rt/xray', '/rt/sing-box'];
  const mac = { isRoot: () => false, stat: async (p) => (p.endsWith('xray') ? { uid: 0, mode: 0o104755 } : { uid: 501, mode: 0o100755 }) };
  const r1 = await tunRights(bins, 'darwin', mac);
  assert.deepEqual([r1.ready, r1.how, r1.missing], [false, 'setuid', ['/rt/sing-box']]);
  const linux = { isRoot: () => false, run: async (cmd, [b]) => ({ stdout: b.endsWith('xray') ? `${b} cap_net_admin,cap_net_raw=ep` : '' }) };
  assert.equal((await tunRights(bins, 'linux', linux)).ready, false);
  const linuxOk = { isRoot: () => false, run: async (cmd, [b]) => ({ stdout: `${b} cap_net_admin,cap_net_bind_service,cap_net_raw=ep` }) };
  assert.equal((await tunRights(bins, 'linux', linuxOk)).ready, true);
  assert.deepEqual(await tunRights(bins, 'linux', { isRoot: () => true }), { ready: true, how: 'root' });
  assert.equal((await tunRights(bins, 'win32')).how, 'admin');
});

test('выдача прав: одна команда с окном пароля, пути с пробелами экранированы', async () => {
  const [cmd, args] = grantCommand(['/home/u/My Apps/xray', "/rt/it's"], 'linux');
  assert.equal(cmd, 'pkexec');
  assert.equal(args[2], "setcap cap_net_admin,cap_net_bind_service,cap_net_raw+ep '/home/u/My Apps/xray' && setcap cap_net_admin,cap_net_bind_service,cap_net_raw+ep '/rt/it'\\''s'");
  const [mcmd, margs] = grantCommand(['/Users/u/Library/Application Support/UniConnect/runtime/xray'], 'darwin');
  assert.equal(mcmd, 'osascript');
  assert.match(margs[1], /^do shell script "chown root:wheel '\/Users\/u\/Library\/Application Support\/UniConnect\/runtime\/xray' && chmod u\+s .*" with administrator privileges/);
  await assert.rejects(grantTunRights(['/x'], 'darwin', { run: async () => { const e = new Error('User canceled. (-128)'); throw e; } }), /окно пароля закрыто/);
  assert.equal(grantCommand(['/x'], 'win32'), null);
  assert.match(hint('tunOff', 'darwin'), /Разрешить TUN/);
  assert.match(hint('noAdmin', 'win32'), /UniConnect\.exe/);
});

test('системный прокси macOS: включаем для всех активных сетевых служб', async () => {
  const list = 'An asterisk (*) denotes that a network service is disabled.\nWi-Fi\nThunderbolt Bridge\n*iPhone USB\nUSB 10/100/1000 LAN\n';
  assert.deepEqual(parseServices(list), ['Wi-Fi', 'Thunderbolt Bridge', 'USB 10/100/1000 LAN']);
  const on = macCommands(['Wi-Fi'], '127.0.0.1', 10809, 10808, true);
  assert.deepEqual(on.slice(0, 3), [['-setwebproxy', 'Wi-Fi', '127.0.0.1', '10809'], ['-setsecurewebproxy', 'Wi-Fi', '127.0.0.1', '10809'], ['-setsocksfirewallproxy', 'Wi-Fi', '127.0.0.1', '10808']]);
  assert.equal(on[3][0], '-setproxybypassdomains');
  const calls = [];
  let n = 0;
  const run = async (cmd, args) => {
    calls.push([cmd, ...args]);
    if (args[0] === '-listallnetworkservices') return { stdout: list };
    if (cmd === 'networksetup' && ++n === 1) { const e = new Error('x'); e.stderr = '** Error: Command requires admin privileges.'; throw e; }
    return { stdout: '' };
  };
  assert.deepEqual(await setSystemProxy('127.0.0.1', 10809, 10808, { platform: 'darwin', run }), { applied: ['macOS'] });
  const osa = calls.find((c) => c[0] === 'osascript');
  assert.ok(osa, 'без прав — одно окно пароля на все команды');
  assert.match(osa[2], /'\/usr\/sbin\/networksetup' '-setwebproxy' 'Wi-Fi'/);
});

test('системный прокси Linux: GNOME и KDE, а если их нет — понятная подсказка', async () => {
  const calls = [];
  const run = async (cmd, args) => { calls.push([cmd, ...args]); if (cmd === 'kwriteconfig6') throw Object.assign(new Error('no'), { code: 'ENOENT' }); return { stdout: '' }; };
  const r = await setSystemProxy('127.0.0.1', 10809, 10808, { platform: 'linux', run });
  assert.deepEqual(r.applied, ['GNOME', 'KDE']);
  assert.ok(calls.some((c) => c.join(' ') === 'gsettings set org.gnome.system.proxy mode manual'));
  assert.ok(calls.some((c) => c[0] === 'kwriteconfig5' && c.includes('ProxyType') && c.includes('1')));
  await clearSystemProxy({ platform: 'linux', run });
  assert.ok(calls.some((c) => c.join(' ') === 'gsettings set org.gnome.system.proxy mode none'));
  const none = await setSystemProxy('127.0.0.1', 10809, null, { platform: 'linux', run: async () => { throw new Error('ENOENT'); } });
  assert.deepEqual(none.applied, []);
  assert.match(none.note, /нет общего системного прокси.*TUN/);
});

test('автозапуск: LaunchAgent на macOS, .desktop на Linux', () => {
  assert.equal(unixFile('darwin', '/Users/u'), '/Users/u/Library/LaunchAgents/com.uniconnect.app.plist');
  assert.match(unixFile('linux', '/home/u'), /autostart\/uniconnect\.desktop$/);
  assert.match(unixEntry('/Applications/UniConnect.app/Contents/MacOS/Electron', 'darwin'), /<string>\/Applications\/UniConnect\.app\/Contents\/MacOS\/Electron<\/string><string>--minimized<\/string>/);
  assert.match(unixEntry('/home/u/Apps/UniConnect.AppImage', 'linux'), /^Exec=\/home\/u\/Apps\/UniConnect\.AppImage --minimized$/m);
  assert.match(unixEntry('/home/u/My Apps/UniConnect.AppImage', 'linux'), /^Exec="\/home\/u\/My Apps\/UniConnect\.AppImage" --minimized$/m);
  assert.equal(unixTarget({ APPIMAGE: '/a/b.AppImage' }, '/tmp/.mount/uniconnect', { electron: '33' }), '/a/b.AppImage');
  assert.equal(unixTarget({}, '/Applications/UniConnect.app/Contents/MacOS/Electron', { electron: '33' }), '/Applications/UniConnect.app/Contents/MacOS/Electron');
  assert.equal(unixTarget({}, '/usr/bin/node', {}), null, 'из исходников автозапуск не включается');
});

test('программы: ярлыки Linux (Flatpak, env, игры) и пакеты macOS', async () => {
  assert.equal(execName('env GDK_BACKEND=x11 /usr/bin/telegram-desktop -- %u'), 'telegram-desktop');
  assert.equal(execName('/usr/bin/flatpak run --branch=stable --command=com.discordapp.Discord com.discordapp.Discord'), 'discord');
  assert.equal(execName('"/opt/Some App/game" %F'), 'game');
  const d = parseDesktop('[Desktop Entry]\nName=Steam\nExec=/usr/bin/steam %U\nCategories=Network;Game;\n[Desktop Action x]\nName=Other\n');
  assert.deepEqual(appFromDesktop(d, '/usr/share/applications/steam.desktop'), { name: 'Steam', exe: 'steam', path: '/usr/bin/steam %U', source: 'Linux', kind: 'game' });
  assert.equal(appFromDesktop(parseDesktop('[Desktop Entry]\nName=X\nExec=x\nNoDisplay=true'), 'a'), null);
  const dir = await mkdtemp(path.join(os.tmpdir(), 'uc-desk-'));
  await writeFile(path.join(dir, 'tg.desktop'), '[Desktop Entry]\nType=Application\nName=Telegram\nExec=telegram-desktop -- %u\n');
  await writeFile(path.join(dir, 'notes.txt'), 'x');
  assert.deepEqual((await scanLinux([dir, '/nope'])).map((a) => a.exe), ['telegram-desktop']);
  assert.deepEqual(appFromPlist({ CFBundleExecutable: 'Discord', CFBundleName: 'Discord' }, '/Applications/Discord.app'), { name: 'Discord', exe: 'Discord', path: '/Applications/Discord.app', source: 'macOS', kind: 'app' });
  assert.equal(appFromPlist({ CFBundleExecutable: 'Factorio', LSApplicationCategoryType: 'public.app-category.strategy-games' }, '/Applications/factorio.app').kind, 'game');
});

test('правила программ: лаунчер тянет за собой игру, регистр имени не важен, свои правила важнее', async () => {
  const { expandApps } = await import('../src/apps.js');
  const { generateSingboxConfig } = await import('../src/singbox.js');
  const { generateXrayConfig } = await import('../src/xray.js');
  const { defaultProfile } = await import('../src/profile.js');
  const { parseServerLink } = await import('../src/links.js');
  const apps = [{ exe: 'VALORANT.exe', mode: 'direct' }, { exe: 'riotclientservices.exe', mode: 'vpn' }, { exe: 'discord.exe', mode: 'vpn' }, { exe: 'RobloxPlayerLauncher.exe', mode: 'direct' }];
  const ex = expandApps(apps, [{ exe: 'Discord.exe' }, { exe: 'VALORANT-Win64-Shipping.exe' }]);
  const of = (mode) => ex.filter((a) => a.mode === mode).map((a) => a.exe);
  assert.ok(of('direct').includes('VALORANT-Win64-Shipping.exe'), 'игра Valorant идёт по правилу лаунчера');
  assert.ok(of('direct').includes('RobloxPlayerBeta.exe'), 'Roblox: лаунчер → клиент');
  assert.ok(!of('direct').some((e) => e.toLowerCase() === 'riotclientservices.exe'), 'у Riot Client своё правило — его не перебиваем');
  assert.ok(of('vpn').includes('Discord.exe'), 'настоящее имя на диске из списка процессов');
  assert.ok(of('vpn').includes('riotclientservices.exe'));
  const srv = parseServerLink('trojan://pw@t.example.com:443?sni=t.example.com#T');
  const sb = generateSingboxConfig({ profile: defaultProfile(), servers: [srv], selectedServerId: srv.id, apps: ex, settings: { tun: { enabled: true } } }).config;
  const rule = sb.route.rules.find((r) => r.process_path_regex && r.outbound === 'proxy');
  const re = new RegExp(rule.process_path_regex[0].replace('(?i)', ''), 'i');
  assert.ok(re.test('C:\\Users\\u\\AppData\\Local\\Discord\\app-1.0\\DISCORD.EXE'), 'sing-box сравнивает без учёта регистра');
  assert.ok(!re.test('C:\\x\\notdiscord.exe'), 'и только целое имя файла');
  assert.ok(!sb.route.rules.some((r) => r.process_name), 'process_name (с учётом регистра) больше не используется');
  const xr = generateXrayConfig({ profile: defaultProfile(), servers: [srv], selectedServerId: srv.id, apps: ex, settings: {} }).config;
  assert.ok(xr.routing.rules.find((r) => r.process && r.outboundTag === 'direct').process.includes('VALORANT-Win64-Shipping.exe'));
});

test('обновление: сравнение версий, файл для каждой системы, ответ GitHub', async () => {
  const { newer, assetFor, checkUpdate } = await import('../src/updater.js');
  assert.ok(newer('0.8.10', '0.8.9') && newer('v0.9.0', '0.8.2') && !newer('0.8.2', '0.8.2') && !newer('0.8.1', '0.8.2'));
  assert.equal(assetFor('win32', 'x64'), 'uniconnect-windows-setup.exe');
  assert.equal(assetFor('darwin', 'arm64'), 'uniconnect-macos-arm64.dmg');
  assert.equal(assetFor('linux', 'x64'), 'uniconnect-linux-x64.deb');
  const fetchFn = async () => ({ ok: true, json: async () => ({ tag_name: 'v0.9.0', html_url: 'https://github.com/x/y/releases/tag/v0.9.0', body: 'notes',
    assets: [{ name: 'uniconnect-windows-setup.exe', browser_download_url: 'https://github.com/x/y/releases/download/v0.9.0/uniconnect-windows-setup.exe', size: 1 }] }) });
  const r = await checkUpdate({ current: '0.8.2', fetchFn, platform: 'win32', arch: 'x64' });
  assert.deepEqual([r.available, r.latest, r.asset.name], [true, '0.9.0', 'uniconnect-windows-setup.exe']);
  assert.equal((await checkUpdate({ current: '0.9.0', fetchFn, platform: 'win32' })).available, false);
});
