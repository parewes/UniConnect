// Пинг UDP-серверов (Hysteria2, TUIC, WireGuard): раньше всегда «нет», теперь проверка через временное ядро
import test from 'node:test';
import assert from 'node:assert/strict';
import { mkdtemp } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { Backend } from '../src/backend.js';

test('Hysteria2: «UniConnect Ping» проверяет через временное ядро, а не по TCP', async () => {
  const b = new Backend({ dataDir: await mkdtemp(path.join(os.tmpdir(), 'uc-udp-')) });
  await b.init(); clearInterval(b.healthTimer);
  await b.addLinks('hysteria2://pw@pl.example.com:443?sni=pl.example.com#hy2-test\ntrojan://pw@127.0.0.1:1#tcp');
  const hy = b.state.servers.find((x) => x.protocol === 'hysteria2');
  const calls = []; let live = 0, peak = 0;
  b.withTempProxy = async (srv, fn) => { calls.push(srv.id); live++; peak = Math.max(peak, live); await new Promise((r) => setTimeout(r, 30)); live--; return 41; };
  assert.equal(await b.pingOne(hy, { method: 'uni', timeout: 3000, attempts: 1 }, null), 41);
  assert.equal(await b.pingOne(hy, { method: 'tcp', timeout: 3000, attempts: 1 }, null), 41);
  assert.deepEqual(calls, [hy.id, hy.id]);
  // фоновая проверка теперь включает и UDP-серверы, временных ядер не больше трёх сразу
  for (let i = 0; i < 6; i++) await b.addLinks(`hysteria2://pw@h${i}.example.com:443#h${i}`);
  calls.length = 0;
  const r = await b.pingServers('all', { method: 'uni', timeout: 1000, attempts: 1 });
  assert.equal(calls.length, 7, 'все Hysteria2 проверены');
  assert.ok(peak <= 3, `одновременно временных ядер: ${peak}`);
  assert.ok(r.ok >= 7);
  assert.equal(b.pings[hy.id], 41);
});
