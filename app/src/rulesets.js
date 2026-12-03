// Наборы правил по сервисам (как «шаблоны» в Karing): нажал — выбрал, куда слать.
// У каждого набора есть свои домены (работают всегда) и гео-наборы (geosite/geoip, если скачались).
// target: 'direct' | 'proxy' | 'block' | <id сервера>; нет записи — решает профиль маршрутизации.

const d = (...xs) => xs.map((x) => (x.includes(':') ? x : `domain:${x}`));

export const RULE_SET_GROUPS = [
  { id: 'ai', name: 'Нейросети', icon: '🤖', items: [
    { id: 'openai', name: 'ChatGPT / OpenAI', icon: '💬', match: [...d('openai.com', 'chatgpt.com', 'chat.com', 'oaistatic.com', 'oaiusercontent.com', 'sora.com', 'openai.org'), 'geosite:openai'], apps: ['ChatGPT.exe'], packages: ['com.openai.chatgpt'] },
    { id: 'claude', name: 'Claude / Anthropic', icon: '✳️', match: [...d('claude.ai', 'claude.com', 'anthropic.com', 'claudeusercontent.com', 'clau.de'), 'geosite:anthropic'], apps: ['claude.exe'], packages: ['com.anthropic.claude'] },
    { id: 'gemini', name: 'Gemini / AI Studio', icon: '♊', match: [...d('gemini.google.com', 'aistudio.google.com', 'generativelanguage.googleapis.com', 'bard.google.com', 'notebooklm.google.com', 'labs.google', 'deepmind.google'), 'geosite:google-gemini', 'geosite:google-deepmind'], packages: ['com.google.android.apps.bard'] },
    { id: 'copilot', name: 'Copilot', icon: '🧭', match: [...d('copilot.microsoft.com', 'copilot.cloud.microsoft', 'sydney.bing.com', 'githubcopilot.com'), 'geosite:github-copilot'], packages: ['com.microsoft.copilot'] },
    { id: 'grok', name: 'Grok / xAI', icon: '✖️', match: [...d('grok.com', 'x.ai'), 'geosite:xai'], packages: ['ai.x.grok'] },
    { id: 'perplexity', name: 'Perplexity', icon: '🔎', match: [...d('perplexity.ai', 'pplx.ai'), 'geosite:perplexity'], apps: ['Perplexity.exe'], packages: ['ai.perplexity.app.android'] },
    { id: 'deepseek', name: 'DeepSeek', icon: '🐋', match: [...d('deepseek.com'), 'geosite:deepseek'], packages: ['com.deepseek.chat'] },
    { id: 'aimedia', name: 'Midjourney, Suno, ElevenLabs', icon: '🎨', match: [...d('midjourney.com', 'suno.com', 'suno.ai', 'elevenlabs.io', 'runwayml.com', 'character.ai', 'poe.com', 'udio.com', 'leonardo.ai', 'ideogram.ai', 'pika.art', 'klingai.com', 'heygen.com', 'krea.ai'), 'geosite:elevenlabs'] },
    { id: 'mistral', name: 'Mistral / Le Chat', icon: '🌬️', match: d('mistral.ai'), packages: ['ai.mistral.chat'] },
    { id: 'huggingface', name: 'Hugging Face', icon: '🤗', match: [...d('huggingface.co', 'hf.co', 'hf.space'), 'geosite:huggingface'] },
    { id: 'codeai', name: 'Cursor, Windsurf, Replit', icon: '⌨️', match: [...d('cursor.com', 'cursor.sh', 'cursorapi.com', 'windsurf.com', 'codeium.com', 'replit.com', 'v0.dev', 'bolt.new', 'lovable.dev'), 'geosite:cursor', 'geosite:windsurf', 'geosite:trae', 'geosite:jetbrains-ai'], apps: ['Cursor.exe', 'Windsurf.exe', 'Trae.exe'] },
    { id: 'meta-ai', name: 'Meta AI, Qwen, Kimi', icon: '🧠', match: d('meta.ai', 'qwen.ai', 'qwenlm.ai', 'kimi.com', 'moonshot.ai', 'minimax.io', 'z.ai', 'manus.im', 'you.com', 'phind.com') },
  ] },
  { id: 'games', name: 'Игры', icon: '🎮', items: [
    { id: 'riot', name: 'Valorant / Riot / LoL', icon: '🎯', match: [...d('riotgames.com', 'riotcdn.net', 'playvalorant.com', 'leagueoflegends.com', 'pvp.net', 'riot.net', 'vivox.com', 'rgpub.io'), 'geosite:riot'], apps: ['RiotClientServices.exe', 'RiotClientUx.exe', 'VALORANT.exe', 'VALORANT-Win64-Shipping.exe', 'LeagueClient.exe', 'LeagueClientUx.exe', 'LeagueClientUxRender.exe', 'League of Legends.exe'], packages: ['com.riotgames.league.wildrift'] },
    { id: 'roblox', name: 'Roblox', icon: '🟥', match: [...d('roblox.com', 'rbxcdn.com', 'rbx.com', 'robloxlabs.com', 'roblox.cn'), 'geosite:roblox', '128.116.0.0/17'], apps: ['RobloxPlayerBeta.exe', 'RobloxPlayerLauncher.exe', 'RobloxStudioBeta.exe'], packages: ['com.roblox.client'] },
    { id: 'steam', name: 'Steam / CS2 / Dota', icon: '🚂', match: [...d('steampowered.com', 'steamcommunity.com', 'steamstatic.com', 'steamcontent.com', 'steamserver.net', 'valvesoftware.com', 'counter-strike.net', 'dota2.com'), 'geosite:steam'], apps: ['steam.exe', 'steamwebhelper.exe', 'steamservice.exe', 'cs2.exe', 'dota2.exe'], packages: ['com.valvesoftware.android.steam.community'] },
    { id: 'epic', name: 'Epic Games / Fortnite', icon: '⚫', match: [...d('epicgames.com', 'epicgames.dev', 'unrealengine.com', 'fortnite.com', 'easyanticheat.net', 'epicgamescdn.com'), 'geosite:epicgames'], apps: ['EpicGamesLauncher.exe', 'EpicWebHelper.exe', 'FortniteLauncher.exe', 'FortniteClient-Win64-Shipping.exe'], packages: ['com.epicgames.fortnite'] },
    { id: 'blizzard', name: 'Battle.net / Blizzard', icon: '❄️', match: [...d('battle.net', 'blizzard.com', 'blz-contentstack.com', 'battlenet.com.cn'), 'geosite:blizzard'], apps: ['Battle.net.exe', 'Overwatch.exe', 'Wow.exe', 'Diablo IV.exe'] },
    { id: 'ea', name: 'EA / Origin', icon: '🅴', match: [...d('ea.com', 'origin.com', 'eaplay.com', 'tnt-ea.com'), 'geosite:ea', 'geosite:origin'], apps: ['EADesktop.exe', 'EABackgroundService.exe', 'Origin.exe'] },
    { id: 'faceit', name: 'FACEIT', icon: '🟧', match: [...d('faceit.com', 'faceit-cdn.net'), 'geosite:faceit'], apps: ['FACEIT.exe'] },
    { id: 'minecraft', name: 'Minecraft', icon: '⛏️', match: [...d('minecraft.net', 'mojang.com', 'minecraftservices.com'), 'geosite:mojang'], apps: ['MinecraftLauncher.exe', 'Minecraft.Windows.exe'], packages: ['com.mojang.minecraftpe'] },
    { id: 'consoles', name: 'Xbox / PlayStation', icon: '🕹️', match: [...d('xbox.com', 'xboxlive.com', 'playstation.com', 'playstation.net', 'sonyentertainmentnetwork.com'), 'geosite:xbox', 'geosite:playstation', 'geosite:nintendo'], apps: ['XboxPcApp.exe'] },
  ] },
  { id: 'video', name: 'Видео и музыка', icon: '📺', items: [
    { id: 'youtube', name: 'YouTube', icon: '▶️', match: [...d('youtube.com', 'youtu.be', 'googlevideo.com', 'ytimg.com', 'ggpht.com', 'youtube-nocookie.com', 'youtubei.googleapis.com'), 'geosite:youtube'], packages: ['com.google.android.youtube', 'com.google.android.apps.youtube.music'] },
    { id: 'twitch', name: 'Twitch', icon: '💜', match: [...d('twitch.tv', 'ttvnw.net', 'jtvnw.net', 'twitchcdn.net'), 'geosite:twitch'], packages: ['tv.twitch.android.app'] },
    { id: 'netflix', name: 'Netflix', icon: '🎬', match: [...d('netflix.com', 'nflxvideo.net', 'nflximg.net', 'nflxext.com', 'nflxso.net'), 'geosite:netflix'], packages: ['com.netflix.mediaclient'] },
    { id: 'tiktok', name: 'TikTok', icon: '🎵', match: [...d('tiktok.com', 'tiktokv.com', 'tiktokcdn.com', 'byteoversea.com', 'ibytedtos.com', 'muscdn.com'), 'geosite:tiktok'], packages: ['com.zhiliaoapp.musically', 'com.ss.android.ugc.trill'] },
    { id: 'spotify', name: 'Spotify', icon: '🟢', match: [...d('spotify.com', 'scdn.co', 'spotifycdn.com', 'spotify.design', 'pscdn.co'), 'geosite:spotify'], apps: ['Spotify.exe'], packages: ['com.spotify.music'] },
  ] },
  { id: 'social', name: 'Соцсети', icon: '🌐', items: [
    { id: 'instagram', name: 'Instagram', icon: '📸', match: [...d('instagram.com', 'cdninstagram.com', 'ig.me', 'threads.net', 'threads.com'), 'geosite:instagram'], packages: ['com.instagram.android'] },
    { id: 'meta', name: 'Facebook / Messenger', icon: '📘', match: [...d('facebook.com', 'fbcdn.net', 'fb.com', 'fb.me', 'messenger.com', 'meta.com', 'facebook.net'), 'geosite:facebook'], apps: ['Messenger.exe'], packages: ['com.facebook.katana', 'com.facebook.orca'] },
    { id: 'x', name: 'X (Twitter)', icon: '🐦', match: [...d('x.com', 'twitter.com', 'twimg.com', 't.co'), 'geosite:twitter'], packages: ['com.twitter.android'] },
    { id: 'reddit', name: 'Reddit', icon: '👽', match: [...d('reddit.com', 'redd.it', 'redditmedia.com', 'redditstatic.com'), 'geosite:reddit'], packages: ['com.reddit.frontpage'] },
    { id: 'linkedin', name: 'LinkedIn', icon: '💼', match: [...d('linkedin.com', 'licdn.com'), 'geosite:linkedin'], packages: ['com.linkedin.android'] },
  ] },
  { id: 'messengers', name: 'Мессенджеры', icon: '💬', items: [
    { id: 'telegram', name: 'Telegram', icon: '✈️', match: [...d('telegram.org', 't.me', 'telegram.me', 'telesco.pe', 'tdesktop.com', 'telegra.ph'), 'geosite:telegram', 'geoip:telegram'], apps: ['Telegram.exe', 'AyuGram.exe', 'Kotatogram.exe', '64Gram.exe'], packages: ['org.telegram.messenger', 'org.telegram.messenger.web', 'org.thunderdog.challegram'] },
    { id: 'discord', name: 'Discord', icon: '🎧', match: [...d('discord.com', 'discord.gg', 'discordapp.com', 'discordapp.net', 'discord.media', 'discordcdn.com'), 'geosite:discord'], apps: ['Discord.exe', 'DiscordPTB.exe', 'DiscordCanary.exe'], packages: ['com.discord'] },
    { id: 'whatsapp', name: 'WhatsApp', icon: '📞', match: [...d('whatsapp.com', 'whatsapp.net', 'wa.me'), 'geosite:whatsapp'], apps: ['WhatsApp.exe', 'WhatsApp.Root.exe'], packages: ['com.whatsapp', 'com.whatsapp.w4b'] },
    { id: 'signal', name: 'Signal', icon: '🔵', match: [...d('signal.org', 'whispersystems.org', 'signal.group'), 'geosite:signal'], apps: ['Signal.exe'], packages: ['org.thoughtcrime.securesms'] },
  ] },
  { id: 'services', name: 'Сервисы', icon: '🧩', items: [
    { id: 'google', name: 'Google', icon: '🔍', match: ['geosite:google'] },
    { id: 'github', name: 'GitHub', icon: '🐱', match: [...d('github.com', 'githubusercontent.com', 'githubassets.com', 'github.io'), 'geosite:github'], apps: ['GitHubDesktop.exe'], packages: ['com.github.android'] },
    { id: 'microsoft', name: 'Microsoft / Windows Update', icon: 'Ⓜ️', match: ['geosite:microsoft'] },
    { id: 'apple', name: 'Apple / iCloud', icon: '🍎', match: ['geosite:apple', 'geosite:icloud'] },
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
  ai.items.unshift({ id: 'ai-all', name: 'Все нейросети', icon: '✨',
    match: [...new Set(ai.items.flatMap((x) => x.match)), 'geosite:category-ai-!cn', 'geosite:poe', 'geosite:groq', 'geosite:cerebras', 'geosite:category-ai-chat-!cn'],
    apps: [...new Set(ai.items.flatMap((x) => x.apps ?? []))], packages: [...new Set(ai.items.flatMap((x) => x.packages ?? []))] });
}

export const RULE_SETS = new Map(RULE_SET_GROUPS.flatMap((g) => g.items.map((x) => [x.id, { ...x, group: g.id }])));

// для окна: без списков доменов, только названия и сколько правил
export const ruleSetCatalog = () => RULE_SET_GROUPS.map((g) => ({ ...g, items: g.items.map(({ match, ...x }) => ({ ...x, count: match.length, geo: match.filter((m) => m.startsWith('geosite:')) })) }));

// { id: target } → [{ match, target }] в порядке каталога; блок раньше остальных
export function activeRuleSets(chosen = {}) {
  const out = [];
  for (const [id, target] of Object.entries(chosen ?? {})) {
    const set = RULE_SETS.get(id);
    if (set && target) out.push({ id, name: set.name, match: set.match, apps: set.apps, packages: set.packages, target: String(target) });
  }
  // блокировка — первой; «Все нейросети» — после отдельных наборов: свой выбор у ChatGPT или Claude важнее общего
  const umb = (x) => (x.id.endsWith('-all') ? 1 : 0);
  return out.sort((a, b) => ((a.target === 'block' ? -1 : 0) - (b.target === 'block' ? -1 : 0)) || (umb(a) - umb(b)));
}
