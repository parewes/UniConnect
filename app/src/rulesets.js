// Наборы правил по сервисам (как «шаблоны» в Karing): нажал — выбрал, куда слать.
// У каждого набора есть свои домены (работают всегда) и гео-наборы (geosite/geoip, если скачались).
// target: 'direct' | 'proxy' | 'block' | <id сервера>; нет записи — решает профиль маршрутизации.

const d = (...xs) => xs.map((x) => (x.includes(':') ? x : `domain:${x}`));

export const RULE_SET_GROUPS = [
  { id: 'ai', name: 'Нейросети', icon: '🤖', items: [
    { id: 'openai', name: 'ChatGPT / OpenAI', icon: '💬', match: [...d('openai.com', 'chatgpt.com', 'chat.com', 'oaistatic.com', 'oaiusercontent.com', 'sora.com', 'openai.org'), 'geosite:openai'] },
    { id: 'claude', name: 'Claude / Anthropic', icon: '✳️', match: [...d('claude.ai', 'claude.com', 'anthropic.com', 'claudeusercontent.com', 'clau.de'), 'geosite:anthropic'] },
    { id: 'gemini', name: 'Gemini / AI Studio', icon: '♊', match: d('gemini.google.com', 'aistudio.google.com', 'generativelanguage.googleapis.com', 'bard.google.com', 'notebooklm.google.com', 'labs.google', 'deepmind.google') },
    { id: 'copilot', name: 'Copilot', icon: '🧭', match: d('copilot.microsoft.com', 'copilot.cloud.microsoft', 'sydney.bing.com', 'githubcopilot.com') },
    { id: 'grok', name: 'Grok / xAI', icon: '✖️', match: d('grok.com', 'x.ai') },
    { id: 'perplexity', name: 'Perplexity', icon: '🔎', match: d('perplexity.ai', 'pplx.ai') },
    { id: 'deepseek', name: 'DeepSeek', icon: '🐋', match: d('deepseek.com') },
    { id: 'aimedia', name: 'Midjourney, Suno, ElevenLabs', icon: '🎨', match: d('midjourney.com', 'suno.com', 'suno.ai', 'elevenlabs.io', 'runwayml.com', 'character.ai', 'poe.com', 'udio.com', 'leonardo.ai', 'ideogram.ai', 'pika.art', 'klingai.com', 'heygen.com', 'krea.ai') },
    { id: 'mistral', name: 'Mistral / Le Chat', icon: '🌬️', match: d('mistral.ai') },
    { id: 'huggingface', name: 'Hugging Face', icon: '🤗', match: d('huggingface.co', 'hf.co', 'hf.space') },
    { id: 'codeai', name: 'Cursor, Windsurf, Replit', icon: '⌨️', match: d('cursor.com', 'cursor.sh', 'cursorapi.com', 'windsurf.com', 'codeium.com', 'replit.com', 'v0.dev', 'bolt.new', 'lovable.dev') },
    { id: 'meta-ai', name: 'Meta AI, Qwen, Kimi', icon: '🧠', match: d('meta.ai', 'qwen.ai', 'qwenlm.ai', 'kimi.com', 'moonshot.ai', 'minimax.io', 'z.ai', 'manus.im', 'you.com', 'phind.com') },
  ] },
  { id: 'games', name: 'Игры', icon: '🎮', items: [
    { id: 'riot', name: 'Valorant / Riot / LoL', icon: '🎯', match: d('riotgames.com', 'riotcdn.net', 'playvalorant.com', 'leagueoflegends.com', 'pvp.net', 'riot.net', 'vivox.com', 'rgpub.io') },
    { id: 'roblox', name: 'Roblox', icon: '🟥', match: [...d('roblox.com', 'rbxcdn.com', 'rbx.com', 'robloxlabs.com', 'roblox.cn'), 'geosite:roblox', '128.116.0.0/17'] },
    { id: 'steam', name: 'Steam / CS2 / Dota', icon: '🚂', match: [...d('steampowered.com', 'steamcommunity.com', 'steamstatic.com', 'steamcontent.com', 'steamserver.net', 'valvesoftware.com', 'counter-strike.net', 'dota2.com'), 'geosite:steam'] },
    { id: 'epic', name: 'Epic Games / Fortnite', icon: '⚫', match: d('epicgames.com', 'epicgames.dev', 'unrealengine.com', 'fortnite.com', 'easyanticheat.net', 'epicgamescdn.com') },
    { id: 'blizzard', name: 'Battle.net / Blizzard', icon: '❄️', match: d('battle.net', 'blizzard.com', 'blz-contentstack.com', 'battlenet.com.cn') },
    { id: 'ea', name: 'EA / Origin', icon: '🅴', match: d('ea.com', 'origin.com', 'eaplay.com', 'tnt-ea.com') },
    { id: 'faceit', name: 'FACEIT', icon: '🟧', match: d('faceit.com', 'faceit-cdn.net') },
    { id: 'minecraft', name: 'Minecraft', icon: '⛏️', match: d('minecraft.net', 'mojang.com', 'minecraftservices.com') },
    { id: 'consoles', name: 'Xbox / PlayStation', icon: '🕹️', match: d('xbox.com', 'xboxlive.com', 'playstation.com', 'playstation.net', 'sonyentertainmentnetwork.com') },
  ] },
  { id: 'video', name: 'Видео и музыка', icon: '📺', items: [
    { id: 'youtube', name: 'YouTube', icon: '▶️', match: [...d('youtube.com', 'youtu.be', 'googlevideo.com', 'ytimg.com', 'ggpht.com', 'youtube-nocookie.com', 'youtubei.googleapis.com'), 'geosite:youtube'] },
    { id: 'twitch', name: 'Twitch', icon: '💜', match: d('twitch.tv', 'ttvnw.net', 'jtvnw.net', 'twitchcdn.net') },
    { id: 'netflix', name: 'Netflix', icon: '🎬', match: [...d('netflix.com', 'nflxvideo.net', 'nflximg.net', 'nflxext.com', 'nflxso.net'), 'geosite:netflix'] },
    { id: 'tiktok', name: 'TikTok', icon: '🎵', match: [...d('tiktok.com', 'tiktokv.com', 'tiktokcdn.com', 'byteoversea.com', 'ibytedtos.com', 'muscdn.com'), 'geosite:tiktok'] },
    { id: 'spotify', name: 'Spotify', icon: '🟢', match: d('spotify.com', 'scdn.co', 'spotifycdn.com', 'spotify.design', 'pscdn.co') },
  ] },
  { id: 'social', name: 'Соцсети', icon: '🌐', items: [
    { id: 'instagram', name: 'Instagram', icon: '📸', match: [...d('instagram.com', 'cdninstagram.com', 'ig.me', 'threads.net', 'threads.com'), 'geosite:instagram'] },
    { id: 'meta', name: 'Facebook / Messenger', icon: '📘', match: [...d('facebook.com', 'fbcdn.net', 'fb.com', 'fb.me', 'messenger.com', 'meta.com', 'facebook.net'), 'geosite:facebook'] },
    { id: 'x', name: 'X (Twitter)', icon: '🐦', match: [...d('x.com', 'twitter.com', 'twimg.com', 't.co'), 'geosite:twitter'] },
    { id: 'reddit', name: 'Reddit', icon: '👽', match: d('reddit.com', 'redd.it', 'redditmedia.com', 'redditstatic.com') },
    { id: 'linkedin', name: 'LinkedIn', icon: '💼', match: d('linkedin.com', 'licdn.com') },
  ] },
  { id: 'messengers', name: 'Мессенджеры', icon: '💬', items: [
    { id: 'telegram', name: 'Telegram', icon: '✈️', match: [...d('telegram.org', 't.me', 'telegram.me', 'telesco.pe', 'tdesktop.com', 'telegra.ph'), 'geosite:telegram', 'geoip:telegram'] },
    { id: 'discord', name: 'Discord', icon: '🎧', match: [...d('discord.com', 'discord.gg', 'discordapp.com', 'discordapp.net', 'discord.media', 'discordcdn.com'), 'geosite:discord'] },
    { id: 'whatsapp', name: 'WhatsApp', icon: '📞', match: [...d('whatsapp.com', 'whatsapp.net', 'wa.me'), 'geosite:whatsapp'] },
    { id: 'signal', name: 'Signal', icon: '🔵', match: d('signal.org', 'whispersystems.org', 'signal.group') },
  ] },
  { id: 'services', name: 'Сервисы', icon: '🧩', items: [
    { id: 'google', name: 'Google', icon: '🔍', match: ['geosite:google'] },
    { id: 'github', name: 'GitHub', icon: '🐱', match: [...d('github.com', 'githubusercontent.com', 'githubassets.com', 'github.io'), 'geosite:github'] },
    { id: 'microsoft', name: 'Microsoft / Windows Update', icon: 'Ⓜ️', match: ['geosite:microsoft'] },
    { id: 'apple', name: 'Apple / iCloud', icon: '🍎', match: ['geosite:apple'] },
  ] },
  { id: 'countries', name: 'Страны', icon: '🗺️', items: [
    { id: 'ru', name: 'Россия (RU-трафик)', icon: '🇷🇺', match: ['geosite:category-ru', 'domain:ru', 'domain:su', 'domain:xn--p1ai', 'geoip:ru'] },
    { id: 'ru-blocked', name: 'Заблокированное в России', icon: '🚫', match: ['geosite:ru-blocked', 'geoip:ru-blocked'] },
    { id: 'pl', name: 'Польша', icon: '🇵🇱', match: ['domain:pl', 'geoip:pl'] },
    { id: 'ua', name: 'Украина', icon: '🇺🇦', match: ['domain:ua', 'geoip:ua'] },
    { id: 'by', name: 'Беларусь', icon: '🇧🇾', match: ['domain:by', 'geoip:by'] },
    { id: 'kz', name: 'Казахстан', icon: '🇰🇿', match: ['domain:kz', 'geoip:kz'] },
    { id: 'de', name: 'Германия', icon: '🇩🇪', match: ['domain:de', 'geoip:de'] },
    { id: 'us', name: 'США', icon: '🇺🇸', match: ['domain:us', 'geoip:us'] },
  ] },
  { id: 'safety', name: 'Реклама и безопасность', icon: '🛡️', items: [
    { id: 'ads', name: 'Реклама и трекеры', icon: '🛑', match: ['geosite:category-ads-all'] },
  ] },
];

// «Все нейросети» — все наборы из группы сразу (плюс гео-набор category-ai, если он есть в базе)
{
  const ai = RULE_SET_GROUPS.find((g) => g.id === 'ai');
  ai.items.unshift({ id: 'ai-all', name: 'Все нейросети', icon: '✨', match: [...new Set(ai.items.flatMap((x) => x.match)), 'geosite:category-ai-!cn'] });
}

export const RULE_SETS = new Map(RULE_SET_GROUPS.flatMap((g) => g.items.map((x) => [x.id, { ...x, group: g.id }])));

// для окна: без списков доменов, только названия и сколько правил
export const ruleSetCatalog = () => RULE_SET_GROUPS.map((g) => ({ ...g, items: g.items.map(({ match, ...x }) => ({ ...x, count: match.length })) }));

// { id: target } → [{ match, target }] в порядке каталога; блок раньше остальных
export function activeRuleSets(chosen = {}) {
  const out = [];
  for (const [id, target] of Object.entries(chosen ?? {})) {
    const set = RULE_SETS.get(id);
    if (set && target) out.push({ id, name: set.name, match: set.match, target: String(target) });
  }
  return out.sort((a, b) => (a.target === 'block' ? -1 : 0) - (b.target === 'block' ? -1 : 0));
}
