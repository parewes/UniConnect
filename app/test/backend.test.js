import test from 'node:test';
import assert from 'node:assert/strict';
import { mkdtemp, readFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { Backend } from '../src/backend.js';
import { parseSubscriptionText, parseUserInfo } from '../src/subscription.js';

const L1 = 'vless://00000000-0000-4000-8000-000000000001@a.example.com:443?type=xhttp&security=reality&pbk=K&sid=ab&sni=www.example.com&fp=chrome&path=%2Fx#Server%20A';
const L2 = 'trojan://pw@b.example.com:443?security=tls&sni=b.example.com#Server%20B';
const L3 = 'hysteria2://pw@c.example.com:443?sni=c.example.com#Hy';

async function fresh() {
  const dir = await mkdtemp(path.join(os.tmpdir(), 'vpn-test-'));
  const events = [];
  const b = new Backend({ dataDir: dir, emit: (n, p) => events.push([n, p]) });
  await b.init();
  return { b, dir, events };
}

test('подписка: base64 и обычный список, мусорные строки пропускаются', () => {
  const plain = [L1, L2, L3, 'garbage'].join('\n');
  const a = parseSubscriptionText(plain);
  assert.equal(a.servers.length, 3);
  assert.equal(a.skipped, 1);
  const b = parseSubscriptionText(Buffer.from(plain).toString('base64'));
  assert.equal(b.servers.length, 3);
  assert.equal(parseSubscriptionText('{"outbounds":[]}').servers.length, 0, 'JSON без серверов: пусто, а не ошибка формата');
});

test('заголовок subscription-userinfo', () => {
  assert.deepEqual(parseUserInfo('upload=1; download=2; total=3; expire=0'), { upload: 1, download: 2, total: 3, expire: 0 });
  assert.equal(parseUserInfo(null), null);
});

test('добавление ссылок, выбор сервера, hysteria2 теперь выбирается (нужен sing-box)', async () => {
  const { b } = await fresh();
  const r = await b.addLinks([L1, L2, L3, 'bad'].join('\n'));
  assert.deepEqual(r, { added: 3, bad: 1 });
  const st = b.publicState();
  assert.equal(st.servers.length, 3);
  assert.equal(st.selectedServerId, st.servers[0].id);
  assert.equal(st.servers.find((s) => s.protocol === 'hysteria2').supported, true);
  await b.selectServer(st.servers.find((s) => s.protocol === 'hysteria2').id);
  assert.deepEqual(b.publicState().servers.find((s) => s.protocol === 'hysteria2').engines, ['singbox']);
  await b.selectServer(st.servers[1].id);
  assert.equal(b.publicState().selectedServerId, st.servers[1].id);
  assert.ok(!JSON.stringify(st).includes('pbk'), 'секреты не уходят в интерфейс');
});

test('публичное состояние не содержит ссылок подписок', async () => {
  const { b } = await fresh();
  b.state.subscriptions.push({ id: 'x', name: 'n', url: 'https://secret.example/sub/TOKEN', updatedAt: 0, userinfo: null });
  assert.ok(!JSON.stringify(b.publicState()).includes('TOKEN'));
});

test('импорт профиля, правка списков, привязки и приложения сохраняются на диск', async () => {
  const { b, dir } = await fresh();
  await b.addLinks([L1, L2].join('\n'));
  const link = (await readFile(new URL('../samples/rus-routing.txt', import.meta.url), 'utf8'));
  await b.importRouting(link);
  assert.equal(b.state.profile.name, 'Rus');
  const second = b.state.servers[1].id;
  await b.updateProfile({ rules: { proxy: { domains: ['GeoSite:OpenAI', 'domain:x.com'], ips: [] } }, serverBindings: [{ match: ['geosite:openai'], server: second }, { match: [], server: second }] });
  assert.deepEqual(b.state.profile.rules.proxy.domains, ['geosite:openai', 'domain:x.com']);
  assert.equal(b.state.profile.serverBindings.length, 1);
  await b.setApps([{ exe: 'VALORANT.exe', mode: 'direct' }, { exe: 'x.exe', mode: 'default' }, { exe: '', mode: 'vpn' }]);
  assert.deepEqual(b.state.apps, [{ exe: 'VALORANT.exe', mode: 'direct' }]);

  const b2 = new Backend({ dataDir: dir });
  await b2.init();
  assert.equal(b2.state.profile.name, 'Rus');
  assert.equal(b2.state.apps[0].exe, 'VALORANT.exe');
  assert.equal(b2.state.servers.length, 2);
});

test('настройки темы объединяются, а не затираются', async () => {
  const { b } = await fresh();
  await b.setSettings({ theme: { preset: 'forest' } });
  const t = b.publicState().settings.theme;
  assert.equal(t.preset, 'forest');
  assert.equal(t.radius, 14);
});

test('подключение без ядра: понятная ошибка, статус error, сеть чистая', async () => {
  const { b } = await fresh();
  await b.addLinks(L1);
  await assert.rejects(b.connect(), /нужно ядро Xray/);
  assert.equal(b.status.state, 'error');
  assert.equal(b.state.proxyOwned, false);
});

test('подключение без сервера', async () => {
  const { b } = await fresh();
  await assert.rejects(b.connect(), /выберите сервер/i);
});
