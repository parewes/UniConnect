// Готовые профили маршрутизации и резервная копия настроек.
// Профиль = правила «напрямую / через VPN / блок», DNS и порядок проверки (см. profile.js).
import { defaultProfile, normalizeEntry } from './profile.js';

const d = (...list) => list.map((x) => `domain:${x}`);
const PRIVATE = ['geoip:private'];

// Российские сайты, которые не лежат в зоне .ru (CDN, приложения)
const RU_EXTRA = d('yandex.net', 'yandex.com', 'yastatic.net', 'yandexcloud.net', 'vk.com', 'vk.me', 'vkuser.net', 'userapi.com', 'vk-cdn.net',
  'mycdn.me', 'mail.ru', 'sberbank.com', 'sber.ru', 'tbank.ru', 'wbstatic.net', 'wbbasket.ru', 'ozone.ru', 'avito.st', 'kinopoisk.ru', 'rutube.ru', 'dzen.ru');

// Сервисы, которые обычно приходится открывать через VPN
const BLOCKED = d(
  // YouTube
  'youtube.com', 'youtu.be', 'googlevideo.com', 'ytimg.com', 'ggpht.com', 'youtube-nocookie.com', 'youtubei.googleapis.com', 'yt3.ggpht.com',
  // Instagram, Facebook, WhatsApp, Threads
  'instagram.com', 'cdninstagram.com', 'facebook.com', 'fbcdn.net', 'fb.com', 'messenger.com', 'whatsapp.com', 'whatsapp.net', 'threads.net',
  // X / Twitter
  'twitter.com', 'x.com', 'twimg.com', 't.co',
  // Discord
  'discord.com', 'discord.gg', 'discordapp.com', 'discordapp.net', 'discord.media', 'discordcdn.com',
  // ИИ
  'openai.com', 'chatgpt.com', 'oaistatic.com', 'oaiusercontent.com', 'claude.ai', 'anthropic.com', 'gemini.google.com', 'aistudio.google.com', 'perplexity.ai',
  // Telegram
  'telegram.org', 't.me', 'telegram.me', 'telesco.pe', 'tdesktop.com',
  // прочее
  'linkedin.com', 'licdn.com', 'medium.com', 'soundcloud.com', 'patreon.com', 'notion.so', 'canva.com', 'spotify.com', 'scdn.co', 'netflix.com', 'nflxvideo.net', 'twitch.tv', 'ttvnw.net', 'jtvnw.net');

// Игровые сервисы: напрямую ради пинга
const GAMES = d('steampowered.com', 'steamcommunity.com', 'steamcontent.com', 'steamserver.net', 'steamstatic.com', 'steam-chat.com', 'valvesoftware.com',
  'epicgames.com', 'epicgames.dev', 'unrealengine.com', 'riotgames.com', 'leagueoflegends.com', 'playvalorant.com', 'battle.net', 'blizzard.com',
  'ea.com', 'origin.com', 'ubisoft.com', 'ubi.com', 'rockstargames.com', 'faceit.com', 'roblox.com', 'rbxcdn.com', 'minecraft.net', 'mojang.com',
  'xboxlive.com', 'playstation.net', 'wargaming.net', 'lesta.ru', 'pubg.com', 'garena.com', 'hoyoverse.com', 'mihoyo.com');

const ADS = ['geosite:category-ads-all'];

function build({ name, globalProxy = true, direct = { domains: [], ips: [] }, proxy = { domains: [], ips: [] }, block = { domains: [], ips: [] }, localDns }) {
  const p = defaultProfile();
  p.name = name;
  p.globalProxy = globalProxy;
  p.rules = { direct: { domains: [], ips: [], ...direct }, proxy: { domains: [], ips: [], ...proxy }, block: { domains: [], ips: [], ...block } };
  if (localDns) p.localDns = localDns;
  return p;
}

export const ROUTING_PRESETS = [
  {
    id: 'standard', name: 'Стандартный', hint: 'Всё через VPN, только домашняя сеть и роутер напрямую. Подходит почти всем.',
    make: () => build({ name: 'Стандартный', direct: { ips: PRIVATE } }),
  },
  {
    id: 'ru-direct', name: 'Россия напрямую', hint: 'Сайты .ru, .su, .рф, Яндекс, VK, банки и российские IP идут напрямую (быстрее, без капчи), остальное через VPN.',
    make: () => build({ name: 'Россия напрямую', direct: { domains: [...d('ru', 'su', 'xn--p1ai'), ...RU_EXTRA], ips: ['geoip:ru', ...PRIVATE] } }),
  },
  {
    id: 'pl-direct', name: 'Польша напрямую', hint: 'Польские сайты (.pl) и польские IP напрямую: банки, госуслуги и магазины видят ваш настоящий адрес. Остальное через VPN.',
    make: () => build({ name: 'Польша напрямую', direct: { domains: d('pl'), ips: ['geoip:pl', ...PRIVATE] }, localDns: { type: 'DoU', address: '1.1.1.1' } }),
  },
  {
    id: 'blocked-only', name: 'Только заблокированное', hint: 'Через VPN идут только YouTube, Instagram, X, Discord, ChatGPT, Claude, Telegram и подобные. Всё остальное напрямую, VPN почти не тратит трафик.',
    make: () => build({ name: 'Только заблокированное', globalProxy: false, proxy: { domains: BLOCKED } }),
  },
  {
    id: 'games', name: 'Игры напрямую', hint: 'Steam, Epic, Riot, Battle.net, FACEIT, Roblox и другие идут напрямую ради низкого пинга, остальное через VPN. Саму игру ещё отметьте «Напрямую» на странице «Приложения».',
    make: () => build({ name: 'Игры напрямую', direct: { domains: GAMES, ips: PRIVATE } }),
  },
  {
    id: 'no-ads', name: 'Без рекламы', hint: 'Как «Стандартный», но рекламные и следящие домены блокируются.',
    make: () => build({ name: 'Без рекламы', direct: { ips: PRIVATE }, block: { domains: ADS } }),
  },
  {
    id: 'ru-no-ads', name: 'Россия напрямую + без рекламы', hint: 'Российские сайты напрямую, остальное через VPN, реклама блокируется.',
    make: () => build({ name: 'Россия напрямую + без рекламы', direct: { domains: [...d('ru', 'su', 'xn--p1ai'), ...RU_EXTRA], ips: ['geoip:ru', ...PRIVATE] }, block: { domains: ADS } }),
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
