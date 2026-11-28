// Готовые профили маршрутизации и резервная копия настроек.
// Профиль = правила «напрямую / через VPN / блок», DNS и порядок проверки (см. profile.js).
import { defaultProfile, normalizeEntry } from './profile.js';

const d = (...list) => list.map((x) => `domain:${x}`);
const g = (...list) => list.map((x) => `geosite:${x}`);
const PRIVATE = ['geoip:private'];
// Гео-базы runetfreedom (как в v2rayN для России): одни и те же категории в Xray (geosite.dat/geoip.dat) и sing-box (.srs).
//  geosite:ru-blocked — заблокированное в России (antifilter + re:filter), geoip:ru-blocked — их адреса,
//  geosite:ru-available-only-inside — российские сервисы, которые открываются только из России,
//  geosite:category-ru — российские сайты вне зоны .ru, geoip:ru / geoip:pl — адреса стран.

// Российские сайты: зоны .ru/.su/.рф + списки, плюс крупные сервисы с CDN вне .ru (на случай, если их нет в базе)
const RU_DIRECT = {
  domains: [...g('category-ru', 'ru-available-only-inside'), ...d('ru', 'su', 'xn--p1ai', 'yandex.net', 'yandex.com', 'yastatic.net', 'vk.com', 'vk.me', 'userapi.com', 'mycdn.me', 'mail.ru', 'wbstatic.net', 'wbbasket.ru')],
  ips: ['geoip:ru', ...PRIVATE],
};
// Заблокированное в России — всегда через VPN, даже если оно в зоне .ru
const RU_BLOCKED = { domains: g('ru-blocked'), ips: ['geoip:ru-blocked'] };

// Что обычно открывают через VPN, но в списке блокировок РКН этого может не быть (ИИ сами закрыты для России и т. п.)
const NEEDS_VPN = [
  ...g('youtube', 'discord', 'telegram', 'twitter', 'facebook', 'instagram', 'openai', 'anthropic'),
  ...d('gemini.google.com', 'aistudio.google.com', 'perplexity.ai', 'whatsapp.com', 'whatsapp.net', 'threads.net', 'linkedin.com', 'licdn.com',
    'medium.com', 'soundcloud.com', 'patreon.com', 'notion.so', 'canva.com', 'spotify.com', 'scdn.co', 'netflix.com', 'nflxvideo.net', 'twitch.tv', 'ttvnw.net', 'jtvnw.net'),
];

// Игры: базы category-games и roblox + лаунчеры, которых в базе может не быть, и сеть игровых серверов Roblox
const GAMES = {
  domains: [...g('category-games', 'roblox', 'steam'), ...d('steamserver.net', 'steamcontent.com', 'epicgames.dev', 'riotgames.com', 'playvalorant.com', 'faceit.com',
    'battle.net', 'rbxcdn.com', 'xboxlive.com', 'playstation.net', 'wargaming.net', 'lesta.ru', 'hoyoverse.com', 'mihoyo.com')],
  ips: ['128.116.0.0/17', ...PRIVATE], // Roblox (AS22697): игра и голос — UDP на эти адреса
};

const ADS = g('category-ads-all');

function build({ name, globalProxy = true, direct = { domains: [], ips: [] }, proxy = { domains: [], ips: [] }, block = { domains: [], ips: [] }, localDns, routeOrder }) {
  const p = defaultProfile();
  p.name = name;
  p.globalProxy = globalProxy;
  p.rules = { direct: { domains: [], ips: [], ...direct }, proxy: { domains: [], ips: [], ...proxy }, block: { domains: [], ips: [], ...block } };
  if (localDns) p.localDns = localDns;
  if (routeOrder) p.routeOrder = routeOrder;
  return p;
}
// заблокированное проверяется раньше «напрямую»: заблокированный сайт в зоне .ru всё равно пойдёт через VPN
const BLOCKED_FIRST = ['block', 'proxy', 'direct'];

export const ROUTING_PRESETS = [
  {
    id: 'standard', name: 'Стандартный', hint: 'Всё через VPN, только домашняя сеть и роутер напрямую. Подходит почти всем.',
    make: () => build({ name: 'Стандартный', direct: { ips: PRIVATE } }),
  },
  {
    id: 'ru-direct', name: 'Россия напрямую', hint: 'Российские сайты и IP напрямую по гео-базам (geosite:category-ru, ru-available-only-inside, geoip:ru, зоны .ru/.su/.рф): быстрее, без капчи. Заблокированное в России (ru-blocked) — через VPN, остальное тоже через VPN.',
    make: () => build({ name: 'Россия напрямую', direct: RU_DIRECT, proxy: RU_BLOCKED, routeOrder: BLOCKED_FIRST }),
  },
  {
    id: 'pl-direct', name: 'Польша напрямую', hint: 'Польские сайты (.pl) и польские IP (geoip:pl) напрямую: банки, госуслуги и магазины видят ваш настоящий адрес. Остальное через VPN.',
    make: () => build({ name: 'Польша напрямую', direct: { domains: d('pl'), ips: ['geoip:pl', ...PRIVATE] }, localDns: { type: 'DoU', address: '1.1.1.1' } }),
  },
  {
    id: 'blocked-only', name: 'Только заблокированное', hint: 'Через VPN идёт только заблокированное в России по гео-базам (geosite:ru-blocked, geoip:ru-blocked), а ещё YouTube, Discord, Telegram, X, Instagram, ChatGPT, Claude и подобные. Всё остальное напрямую, VPN почти не тратит трафик.',
    make: () => build({ name: 'Только заблокированное', globalProxy: false, proxy: { domains: [...RU_BLOCKED.domains, ...NEEDS_VPN], ips: RU_BLOCKED.ips } }),
  },
  {
    id: 'games', name: 'Игры напрямую', hint: 'Игры по гео-базам (geosite:category-games, roblox, steam) и серверы Roblox (128.116.0.0/17) напрямую ради низкого пинга, остальное через VPN. Саму игру ещё отметьте «Напрямую» на странице «Приложения».',
    make: () => build({ name: 'Игры напрямую', direct: GAMES }),
  },
  {
    id: 'no-ads', name: 'Без рекламы', hint: 'Как «Стандартный», но рекламные и следящие домены (geosite:category-ads-all) блокируются.',
    make: () => build({ name: 'Без рекламы', direct: { ips: PRIVATE }, block: { domains: ADS } }),
  },
  {
    id: 'ru-no-ads', name: 'Россия напрямую + без рекламы', hint: 'Российские сайты и IP напрямую по гео-базам, заблокированное в России — через VPN, остальное тоже через VPN, реклама блокируется.',
    make: () => build({ name: 'Россия напрямую + без рекламы', direct: RU_DIRECT, proxy: RU_BLOCKED, block: { domains: ADS }, routeOrder: BLOCKED_FIRST }),
  },
];

export const presetInfo = () => ROUTING_PRESETS.map(({ id, name, hint }) => ({ id, name, hint }));

export function makePreset(id) {
  const p = ROUTING_PRESETS.find((x) => x.id === id);
  if (!p) throw new Error('Такого готового профиля нет');
  return p.make();
}

// Профиль из файла или из сохранённых: дополняем недостающие поля, чистим записи
export function normalizeProfile(raw) {
  if (!raw || typeof raw !== 'object') throw new Error('Профиль повреждён');
  const base = defaultProfile();
  const lines = (a) => [...new Set((Array.isArray(a) ? a : []).map(normalizeEntry).filter(Boolean))];
  const group = (g) => ({ domains: lines(raw.rules?.[g]?.domains), ips: lines(raw.rules?.[g]?.ips) });
  const order = Array.isArray(raw.routeOrder) && raw.routeOrder.length === 3 && ['block', 'direct', 'proxy'].every((x) => raw.routeOrder.includes(x)) ? raw.routeOrder : base.routeOrder;
  return {
    ...base,
    name: String(raw.name ?? 'Без названия').slice(0, 60),
    globalProxy: raw.globalProxy !== false,
    routeOrder: order,
    domainStrategy: ['AsIs', 'IPIfNonMatch', 'IPOnDemand'].includes(raw.domainStrategy) ? raw.domainStrategy : base.domainStrategy,
    fakeDns: !!raw.fakeDns,
    remoteDns: { ...base.remoteDns, ...(raw.remoteDns ?? {}) },
    localDns: { ...base.localDns, ...(raw.localDns ?? {}) },
    dnsHosts: raw.dnsHosts && typeof raw.dnsHosts === 'object' ? raw.dnsHosts : {},
    rules: { direct: group('direct'), proxy: group('proxy'), block: group('block') },
    serverBindings: (Array.isArray(raw.serverBindings) ? raw.serverBindings : []).map((b) => ({ match: lines(b?.match), server: String(b?.server ?? '') })).filter((b) => b.match.length && b.server),
    excludedRoutes: Array.isArray(raw.excludedRoutes) ? lines(raw.excludedRoutes) : base.excludedRoutes,
    geo: { ...base.geo, ...(raw.geo ?? {}) },
  };
}

/* ---------- резервная копия ---------- */
export const BACKUP_KIND = 'uniconnect-settings';

// Из файла: принимаем текст или объект, проверяем, что это наша копия
export function parseBackup(input) {
  let o = input;
  if (typeof input === 'string') {
    try { o = JSON.parse(input.replace(/^﻿/, '')); } catch { throw new Error('Это не файл настроек UniConnect (не JSON)'); }
  }
  if (!o || typeof o !== 'object' || o.kind !== BACKUP_KIND) throw new Error('Это не файл настроек UniConnect');
  return o;
}
