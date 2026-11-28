// Веб-панель в браузере: установка файлов, адрес, конфиг sing-box
import test from 'node:test';
import assert from 'node:assert/strict';
import { mkdtemp, mkdir, writeFile, readFile, access } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { installPanel, panelUrl, ensureUiRoot, WEB_PANELS } from '../src/webpanel.js';
import { generateSingboxConfig } from '../src/singbox.js';
import { defaultProfile } from '../src/profile.js';

test('панель: скачивается один раз, архив с подпапкой разворачивается, адрес содержит порт и пароль', async () => {
  const ui = await mkdtemp(path.join(os.tmpdir(), 'uc-ui-'));
  let downloads = 0;
  const download = async (url, dest) => { downloads++; assert.equal(url, WEB_PANELS.metacubexd.url); await writeFile(dest, 'zip'); };
  const unzip = async (zip, dir) => { await mkdir(path.join(dir, 'metacubexd-gh-pages', 'assets'), { recursive: true }); await writeFile(path.join(dir, 'metacubexd-gh-pages', 'index.html'), 'ok'); };
  const dest = await installPanel({ uiDir: ui, id: 'metacubexd', download, unzip });
  assert.equal(await readFile(path.join(dest, 'index.html'), 'utf8'), 'ok');
  await access(path.join(ui, 'index.html')); // заглушка в корне, чтобы sing-box не качал своё
  await installPanel({ uiDir: ui, id: 'metacubexd', download, unzip });
  assert.equal(downloads, 1, 'второй раз не качает');
  await installPanel({ uiDir: ui, id: 'metacubexd', download, unzip, force: true });
  assert.equal(downloads, 2, '«Обновить» качает заново');
  await assert.rejects(installPanel({ uiDir: ui, id: 'yacd', download: async () => { throw new Error('нет сети'); }, unzip }), /Не удалось скачать веб-панель Yacd: нет сети/);
  assert.equal(panelUrl({ id: 'zashboard', port: 9090, secret: 'abc' }), 'http://127.0.0.1:9090/ui/zashboard/#/setup?hostname=127.0.0.1&port=9090&secret=abc');
  assert.equal(panelUrl({ id: 'yacd', port: 9091, secret: 's' }), 'http://127.0.0.1:9091/ui/yacd/?hostname=127.0.0.1&port=9091&secret=s');
});

test('sing-box раздаёт папку панелей через clash_api', async () => {
  const ui = await ensureUiRoot(await mkdtemp(path.join(os.tmpdir(), 'uc-ui2-')));
  const server = { id: 'a', name: 'A', protocol: 'trojan', address: 'x.com', port: 443, password: 'p', stream: { network: 'tcp', security: 'tls', sni: 'x.com' } };
  const { config } = generateSingboxConfig({ profile: defaultProfile(), servers: [server], selectedServerId: 'a', settings: { socksPort: 10808, httpPort: 10809, api: { port: 9090, secret: 'k', ui } } });
  assert.deepEqual(config.experimental.clash_api, { external_controller: '127.0.0.1:9090', secret: 'k', external_ui: ui });
  assert.equal('disable_color' in config.log, false, 'sing-box 1.14 не знает поля disable_color и отказывается запускаться');
});
