// Готовые профили маршрутизации, свои профили и резервная копия настроек
import test from 'node:test';
import assert from 'node:assert/strict';
import { mkdtemp } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { Backend } from '../src/backend.js';
import { ROUTING_PRESETS, makePreset, normalizeProfile, parseBackup } from '../src/presets.js';
import { generateXrayConfig } from '../src/xray.js';
import { generateSingboxConfig } from '../src/singbox.js';

const fresh = async () => { const dir = await mkdtemp(path.join(os.tmpdir(), 'uc-pr-')); const b = new Backend({ dataDir: dir }); await b.init(); clearInterval(b.healthTimer); return { b, dir }; };
const LINK = 'vless://00000000-0000-4000-8000-000000000001@fi.example.com:443?type=tcp&security=tls&sni=fi.example.com#Финляндия';

test('готовые профили: их несколько, у каждого понятное описание, конфиги обоих ядер собираются', async () => {
  assert.ok(ROUTING_PRESETS.length >= 6);
  const { b } = await fresh();
  await b.addLinks(LINK);
  const server = b.state.servers[0];
  for (const x of ROUTING_PRESETS) {
    const p = makePreset(x.id);
    assert.equal(p.name, x.name); assert.ok(x.hint.length > 20, x.id);
    assert.deepEqual(normalizeProfile(p), p, `${x.id}: профиль уже нормализован`);
    const input = { profile: p, servers: [server], selectedServerId: server.id, apps: [], settings: b.state.settings };
    assert.doesNotThrow(() => generateXrayConfig(input), x.id);
    assert.doesNotThrow(() => generateSingboxConfig(input), x.id);
  }
  assert.equal(makePreset('blocked-only').globalProxy, false, '«Только заблокированное»: остальное напрямую');
  // гео-базы, а не только домены: заблокированное в России, российские сайты и адреса
  const bo = makePreset('blocked-only').rules.proxy;
  assert.ok(bo.domains.includes('geosite:ru-blocked') && bo.ips.includes('geoip:ru-blocked') && bo.domains.includes('geosite:youtube'));
  const ru = makePreset('ru-direct');
  assert.ok(ru.rules.direct.domains.includes('geosite:category-ru') && ru.rules.direct.domains.includes('geosite:ru-available-only-inside') && ru.rules.direct.ips.includes('geoip:ru'));
  assert.ok(ru.rules.proxy.domains.includes('geosite:ru-blocked'));
  assert.deepEqual(ru.routeOrder, ['block', 'proxy', 'direct'], 'заблокированный сайт в зоне .ru всё равно идёт через VPN');
  const sb = generateSingboxConfig({ profile: ru, servers: [server], selectedServerId: server.id, apps: [], settings: b.state.settings });
  assert.ok(sb.ruleSets.some((r) => r.tag === 'geosite-ru-blocked'), 'sing-box качает набор ru-blocked');
  assert.ok(makePreset('games').rules.direct.ips.includes('128.116.0.0/17'), 'серверы Roblox');
  assert.match(makePreset('standard').geo.geositeUrl, /runetfreedom/);
  assert.ok(makePreset('pl-direct').rules.direct.ips.includes('geoip:pl'));
  assert.ok(makePreset('no-ads').rules.block.domains.includes('geosite:category-ads-all'));
  assert.throws(() => makePreset('nope'), /нет/);
});

test('профили: применить готовый, сохранить свой, переключиться, удалить; привязки серверов не теряются', async () => {
  const { b } = await fresh();
  await b.addLinks(LINK);
  const sid = b.state.servers[0].id;
  await b.updateProfile({ serverBindings: [{ match: ['domain:openai.com'], server: sid }], rules: { direct: { domains: ['domain:mybank.pl'], ips: [] } } });
  const st = b.publicState();
  assert.ok(st.profilePresets.length >= 6 && st.profilePresets.every((x) => x.id && x.name && x.hint));
  const mine = await b.saveProfileAs('Дом');
  assert.equal(b.publicState().profiles[0].name, 'Дом');
  await b.applyProfilePreset('games');
  assert.equal(b.state.profile.name, 'Игры напрямую');
  assert.deepEqual(b.state.profile.serverBindings, [{ match: ['domain:openai.com'], server: sid }], 'привязки остались');
  assert.ok(!b.state.profile.rules.direct.domains.includes('domain:mybank.pl'));
  await b.loadProfile(mine.id);
  assert.equal(b.state.profile.name, 'Дом');
  assert.ok(b.state.profile.rules.direct.domains.includes('domain:mybank.pl'), 'свой профиль вернул свои правила');
  const again = await b.saveProfileAs('дом');
  assert.equal(again.replaced, true, 'то же имя — перезапись, а не копия');
  assert.equal(b.state.profiles.length, 1);
  await assert.rejects(b.saveProfileAs('  '), /название/);
  await b.deleteProfile(mine.id);
  assert.equal(b.state.profiles.length, 0);
});

test('резервная копия: экспорт и импорт переносят все настройки, серверы только по желанию', async () => {
  const { b: a } = await fresh();
  await a.addLinks(LINK);
  await a.setSettings({ tun: false, trayOnMinimize: true, theme: { preset: 'light', accent: '#ff0000' }, auto: { mode: 'fastest' } });
  await a.applyProfilePreset('pl-direct');
  await a.saveProfileAs('Польша мой');
  await a.setApps([{ exe: 'cs2.exe', mode: 'direct' }]);
  await a.setZapret({ presets: { telegram: true }, game: 'tcp' });

  const light = a.exportSettings();
  assert.equal(light.servers, undefined, 'по умолчанию без серверов и ключей');
  assert.equal(light.settings.autostart, undefined, 'автозапуск не переносится');
  assert.equal(light.zapret.enabled, undefined);
  const full = JSON.parse(JSON.stringify(a.exportSettings({ withServers: true })));
  assert.equal(full.servers.length, 1);

  const { b } = await fresh();
  const r = await b.importSettings(JSON.stringify(full));
  assert.ok(r.done.length >= 5, r.done.join('; '));
  assert.equal(b.state.settings.tun, false);
  assert.equal(b.state.settings.trayOnMinimize, true);
  assert.equal(b.state.settings.theme.preset, 'light');
  assert.equal(b.state.settings.auto.mode, 'fastest');
  assert.equal(b.state.profile.name, 'Польша мой');
  assert.equal(b.state.profiles[0].name, 'Польша мой');
  assert.deepEqual(b.state.apps, [{ exe: 'cs2.exe', mode: 'direct' }]);
  assert.equal(b.state.zapret.presets.telegram, true);
  assert.equal(b.state.zapret.game, 'tcp');
  assert.equal(b.state.servers.length, 1);
  assert.equal(b.state.selectedServerId, a.state.selectedServerId);
  // повторный импорт не плодит дубли
  await b.importSettings(full);
  assert.equal(b.state.servers.length, 1);
  assert.equal(b.state.profiles.length, 1);
  // чужие файлы отклоняются
  assert.throws(() => parseBackup('{"a":1}'), /не файл настроек/);
  await assert.rejects(b.importSettings('не json'), /не файл настроек/);
});
