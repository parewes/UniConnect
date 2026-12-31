// Тест локального сервера: защита токеном, API, события и выход после закрытия окна.
import test from 'node:test';
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdtemp } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import http from 'node:http';

const PORT = 18000 + Math.floor(Math.random() * 1000);
const base = `http://127.0.0.1:${PORT}`;

test('сервер: токен, API, SSE и завершение при закрытии окна', async () => {
  const dir = await mkdtemp(path.join(os.tmpdir(), 'vpn-srv-'));
  const child = spawn(process.execPath, [new URL('../server.js', import.meta.url).pathname, '--no-window'], {
    env: { ...process.env, VPN_PORT: String(PORT), VPN_DATA_DIR: dir, VPN_RUNTIME_DIR: dir + '/rt', VPN_EXIT_GRACE_MS: '400' }, stdio: 'ignore',
  });
  const exited = new Promise((r) => child.on('exit', r));
  try {
    for (let i = 0; i < 50; i++) { try { if ((await (await fetch(`${base}/ping`)).text()) === 'vpn-client') break; } catch { /* ждём */ } await new Promise((r) => setTimeout(r, 100)); }

    const html = await (await fetch(`${base}/`)).text();
    const token = html.match(/name="token" content="([0-9a-f]+)"/)?.[1];
    assert.ok(token, 'токен вставлен в страницу');
    assert.ok((await fetch(`${base}/bridge.js`)).ok && (await fetch(`${base}/app.js`)).ok);
    assert.equal((await fetch(`${base}/..%2fserver.js`)).status, 404, 'выход за папку запрещён');

    const post = (headers, body) => fetch(`${base}/api`, { method: 'POST', headers: { 'content-type': 'application/json', ...headers }, body: JSON.stringify(body) });
    assert.equal((await post({}, { method: 'getState', args: [] })).status, 403, 'без токена нельзя');
    assert.equal((await post({ 'x-token': token, origin: 'http://evil.example' }, { method: 'getState', args: [] })).status, 403, 'чужой origin нельзя');
    const ok = await (await post({ 'x-token': token }, { method: 'getState', args: [] })).json();
    assert.ok(Array.isArray(ok.ok.servers));
    const added = await (await post({ 'x-token': token }, { method: 'addLinks', args: ['vless://00000000-0000-4000-8000-000000000001@a.example.com:443?type=ws&security=tls#T'] })).json();
    assert.equal(added.ok.added, 1);
    assert.match((await (await post({ 'x-token': token }, { method: 'nope', args: [] })).json()).error, /Неизвестный/);

    // SSE: сразу приходит состояние; закрытие соединения останавливает сервер
    await new Promise((resolve, reject) => {
      const req = http.get(`${base}/events?t=${token}`, (res) => {
        res.setEncoding('utf8');
        res.once('data', (d) => { try { assert.match(d, /retry|state/); } catch (e) { reject(e); } });
        let buf = '';
        res.on('data', (d) => { buf += d; if (buf.includes('"name":"state"')) { req.destroy(); resolve(); } });
      });
      req.on('error', (e) => { if (e.code !== 'ECONNRESET') reject(e); });
    });
    const code = await Promise.race([exited, new Promise((r) => setTimeout(() => r('timeout'), 6000))]);
    assert.notEqual(code, 'timeout', 'сервер должен завершиться после закрытия окна');
  } finally { child.kill(); }
});

test('сервер: новые страницы отдаются, методы Zapret, панели и автоподключения отвечают', async () => {
  const port = PORT + 1;
  const url = `http://127.0.0.1:${port}`;
  const dir = await mkdtemp(path.join(os.tmpdir(), 'vpn-srv2-'));
  const child = spawn(process.execPath, [new URL('../server.js', import.meta.url).pathname, '--no-window'], {
    env: { ...process.env, VPN_PORT: String(port), VPN_DATA_DIR: dir, VPN_RUNTIME_DIR: dir + '/rt', VPN_EXIT_GRACE_MS: '400' }, stdio: 'ignore',
  });
  try {
    for (let i = 0; i < 50; i++) { try { if ((await (await fetch(`${url}/ping`)).text()) === 'vpn-client') break; } catch { /* ждём */ } await new Promise((r) => setTimeout(r, 100)); }
    const html = await (await fetch(`${url}/`)).text();
    const token = html.match(/name="token" content="([0-9a-f]+)"/)?.[1];
    assert.ok(token);
    // все скрипты интерфейса подключены в нужном порядке и отдаются
    const order = [...html.matchAll(/<script src="([^"]+)"/g)].map((m) => m[1]);
    assert.deepEqual(order, ['titlebar.js', 'bridge.js', 'icons.js', 'dialog.js', 'backdrop.js', 'fx.js', 'motion.js', 'theme.js', 'perf.js', 'i18n-data.js', 'i18n.js', 'apppicker.js', 'zapret.js', 'unblock.js', 'panel.js', 'brands.js', 'look.js', 'onboard.js', 'lessons.js', 'learn.js', 'news.js', 'update.js', 'procs.js', 'sets.js', 'app.js']);
    for (const f of order) assert.ok((await fetch(`${url}/${f}`)).ok, f);

    const api = async (method, ...args) => (await (await fetch(`${url}/api`, { method: 'POST', headers: { 'content-type': 'application/json', 'x-token': token }, body: JSON.stringify({ method, args }) })).json());
    let st = (await api('getState')).ok;
    assert.equal(st.zapret.presets.discord, true, 'карта включённых пресетов доходит до интерфейса');
    assert.ok(st.zapret.presetInfo.length >= 5 && st.zapret.runtime && st.zapret.bundle);
    assert.deepEqual(st.warp, { on: false, mode: 'chain', configured: false, serverId: null });

    await api('setZapret', { presets: { telegram: true }, scope: 'all', game: 'tcp' });
    st = (await api('getState')).ok;
    assert.equal(st.zapret.presets.telegram, true);
    assert.equal(st.zapret.scope, 'all');

    const cmd = await api('zapretCommand');
    if (st.zapret.bundle.dir) assert.match(cmd.ok, /winws\.exe/, 'команда запуска собирается из .bat сборки');

    await api('setSettings', { auto: { mode: 'order', ids: [], failover: false } });
    st = (await api('getState')).ok;
    assert.equal(st.settings.auto.mode, 'order');
    assert.equal(st.settings.auto.failover, false);

    const rules = (await api('panelRules')).ok;
    assert.ok(rules.groups.direct && Array.isArray(rules.apps));
    const conns = (await api('panelConnections')).ok;
    assert.deepEqual(conns.list, [], 'без подключения соединений нет');
    assert.ok(Array.isArray((await api('scanInstalledApps')).ok));
    assert.match((await api('zapretToggle', true)).error ?? '', /./, 'вне Windows включение Zapret даёт понятную ошибку');
    assert.equal((await api('getState')).ok.zapret.enabled, false);
  } finally { child.kill(); }
});
