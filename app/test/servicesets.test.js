import test from 'node:test';
import assert from 'node:assert/strict';
import { generateSingboxConfig } from '../src/singbox.js';
import { defaultProfile } from '../src/profile.js';
import { activeRuleSets, ruleSetCatalog, RULE_SETS } from '../src/rulesets.js';

const servers = [
  { id: 'a', name: 'Финляндия', protocol: 'shadowsocks', address: '1.1.1.1', port: 1, method: 'aes-128-gcm', password: 'x' },
  { id: 'b', name: 'Польша', protocol: 'shadowsocks', address: '2.2.2.2', port: 2, method: 'aes-128-gcm', password: 'y' },
];
const gen = (sets) => generateSingboxConfig({ servers, selectedServerId: 'a', settings: {}, profile: defaultProfile(), uni: true, serviceSets: activeRuleSets(sets) });

test('наборы: Claude через свой сервер, RU напрямую, реклама в блок', () => {
  const { config, ruleSets } = gen({ claude: 'b', ru: 'direct', ads: 'block' });
  const r = config.route.rules;
  const claude = r.find((x) => x.domain_suffix?.includes('claude.ai'));
  assert.equal(claude.outbound, 'srv-b', 'Claude → Польша');
  assert.ok(config.outbounds.some((o) => o.tag === 'srv-b'));
  assert.ok(r.some((x) => x.domain_suffix?.includes('ru') && x.outbound === 'direct'), 'домены .ru напрямую');
  assert.ok(r.some((x) => x.action === 'reject'), 'реклама блокируется');
  assert.ok(ruleSets.some((x) => x.name === 'category-ads-all'));
  assert.ok(config.dns.rules.some((x) => x.domain_suffix?.includes('ru') && x.server === 'dns-local'), 'DNS для прямых — локальный');
});

test('каталог наборов: нейросети с Claude, игры с Valorant, страны', () => {
  const cat = ruleSetCatalog();
  const ids = cat.flatMap((g) => g.items.map((x) => x.id));
  for (const id of ['claude', 'openai', 'riot', 'roblox', 'ru', 'pl', 'us', 'youtube', 'telegram']) assert.ok(ids.includes(id), id);
  assert.equal(cat[0].items[0].match, undefined, 'в окно не уходят списки доменов');
  assert.ok(RULE_SETS.get('roblox').match.includes('128.116.0.0/17'));
});
