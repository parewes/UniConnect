// Аварийное отключение: команды брандмауэра, восстановление политики, связь с подключением
import test from 'node:test';
import assert from 'node:assert/strict';
import { KillSwitch, parsePolicies, RULE } from '../src/killswitch.js';
import { isCoreNoise } from '../src/backend.js';

const POLICY_RU = `
Параметры профиля домена:
----------------------------------------------------------------------
Политика брандмауэра                  BlockInbound,AllowOutbound

Параметры частного профиля:
----------------------------------------------------------------------
Политика брандмауэра                  BlockInboundAlways,AllowOutbound

Параметры общего профиля:
----------------------------------------------------------------------
Политика брандмауэра                  BlockInbound,AllowOutbound
Ok.`;

function fake() {
  const cmds = []; let saved = null;
  const ks = new KillSwitch({
    platform: 'win32',
    run: async (a) => { cmds.push(a.join(' ')); return a.includes('firewallpolicy') && a[1] === 'show' ? POLICY_RU : 'Ok.'; },
    programs: () => ['C:\\Users\\John Doe\\UniConnect\\runtime\\sing-box.exe', 'C:\\x\\xray.exe', 'C:\\x\\xray.exe'],
    getSaved: () => saved, persist: async (v) => { saved = v; },
  });
  return { ks, cmds, saved: () => saved };
}

test('политика брандмауэра читается из русского вывода netsh', () => {
  assert.deepEqual(parsePolicies(POLICY_RU), ['BlockInbound,AllowOutbound', 'BlockInboundAlways,AllowOutbound', 'BlockInbound,AllowOutbound']);
  assert.equal(parsePolicies('мусор').length, 3);
});

test('блокировка: разрешения для ядер, затем запрет исходящего; снятие возвращает прежнюю политику', async () => {
  const { ks, cmds, saved } = fake();
  assert.equal(await ks.engage('ядро упало'), true);
  assert.equal(ks.active, true);
  assert.equal(await ks.engage('ещё раз'), false, 'повторно не включается');
  const adds = cmds.filter((c) => c.includes('add rule'));
  assert.equal(adds.filter((c) => c.includes('program=')).length, 2, 'дубли программ убраны');
  assert.ok(adds.some((c) => c.includes('program="C:\\Users\\John Doe\\UniConnect\\runtime\\sing-box.exe"')), 'путь с пробелом в кавычках');
  assert.ok(adds.every((c) => c.includes(`name=${RULE}`) && c.includes('action=allow') && c.includes('dir=out')));
  const sets = cmds.filter((c) => c.startsWith('advfirewall set'));
  assert.deepEqual(sets, ['advfirewall set domainprofile firewallpolicy BlockInbound,BlockOutbound', 'advfirewall set privateprofile firewallpolicy BlockInboundAlways,BlockOutbound', 'advfirewall set publicprofile firewallpolicy BlockInbound,BlockOutbound']);
  assert.ok(cmds.indexOf(adds.at(-1)) < cmds.indexOf(sets[0]), 'сначала разрешения, потом запрет');
  assert.ok(saved(), 'прежняя политика сохранена');
  cmds.length = 0;
  await ks.release();
  assert.equal(ks.active, false);
  assert.equal(saved(), null);
  assert.deepEqual(cmds.slice(0, 3), ['advfirewall set domainprofile firewallpolicy BlockInbound,AllowOutbound', 'advfirewall set privateprofile firewallpolicy BlockInboundAlways,AllowOutbound', 'advfirewall set publicprofile firewallpolicy BlockInbound,AllowOutbound']);
  assert.ok(cmds.at(-1).includes('delete rule'));
});

test('вне Windows ничего не делает', async () => {
  const ks = new KillSwitch({ platform: 'linux', run: async () => { throw new Error('нельзя'); } });
  assert.equal(await ks.engage(), false);
  assert.equal(await ks.release(), false);
});

test('шум ядра (программа сама закрыла соединение) отделяется от настоящих ошибок', () => {
  assert.ok(isCoreNoise('+0300 2026-11-28 01:04:47 ERROR [547927023 106ms] inbound/http[in-http]: process connection from 127.0.0.1:60984: read http request: read tcp 127.0.0.1:10809->127.0.0.1:60984: use of closed network connection'));
  assert.ok(isCoreNoise('ERROR [1 0ms] inbound/socks[in-socks]: process connection from 127.0.0.1:56411: invalid argument'));
  assert.ok(isCoreNoise('ERROR [2 990ms] inbound/http[in-http]: process connection from 127.0.0.1:49409: write tcp4 127.0.0.1:10809->127.0.0.1:49409: wsasend: An established connection was aborted by the software in your host machine.'));
  assert.ok(!isCoreNoise('ERROR [3] outbound/hysteria2[srv-a]: dial: i/o timeout'));
  assert.ok(!isCoreNoise('FATAL[0000] start service: initialize inbound/tun[tun-in]: configure tun interface: Cannot create a file when that file already exists.'));
});
