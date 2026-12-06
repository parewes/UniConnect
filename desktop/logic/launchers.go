package logic

// Лаунчеры игр (Epic Games, Steam, Battle.net, EA, Ubisoft, GOG, Riot…): загрузка игр и обновлений должна идти
// напрямую, на полной скорости провайдера, а не через VPN-сервер. Это включено по умолчанию («Лаунчеры напрямую»).
// Программу, которую пользователь явно отметил «VPN» на странице «Приложения», это правило не трогает:
// правила приложений стоят раньше.

// LauncherExes — процессы лаунчеров и их помощников (сопоставление по имени файла без учёта регистра).
var LauncherExes = []string{
	// Epic Games Store (качает сам EpicGamesLauncher.exe)
	"EpicGamesLauncher.exe", "EpicWebHelper.exe", "EpicOnlineServicesHost.exe", "EpicGamesLauncherUpdater.exe",
	// Steam
	"steam.exe", "steamwebhelper.exe", "steamservice.exe", "steamerrorreporter.exe",
	// Battle.net / Blizzard
	"Battle.net.exe", "Agent.exe", "Blizzard Update Agent.exe",
	// EA app / Origin
	"EADesktop.exe", "EABackgroundService.exe", "EALocalHostSvc.exe", "Origin.exe", "OriginWebHelperService.exe", "EACefSubProcess.exe",
	// Ubisoft Connect
	"UbisoftConnect.exe", "upc.exe", "UplayWebCore.exe", "UplayService.exe", "UbisoftGameLauncher.exe",
	// GOG Galaxy
	"GalaxyClient.exe", "GalaxyClientService.exe", "GalaxyCommunication.exe",
	// Riot
	"RiotClientServices.exe", "RiotClientUx.exe", "RiotClientUxRender.exe",
	// Rockstar, Wargaming/Lesta, Minecraft, itch.io, Playnite
	"RockstarService.exe", "SocialClubHelper.exe", "wgc.exe", "WargamingGameCenter.exe", "MinecraftLauncher.exe", "itch.exe", "Playnite.DesktopApp.exe",
}

// LauncherDomains — адреса магазинов и их CDN (в синтаксисе профиля). Нужны, когда загрузку ведёт не сам лаунчер
// (встроенный браузер, служба Windows), и чтобы DNS для них отвечал местный: тогда выдаётся ближайший к вам узел CDN.
var LauncherDomains = []string{
	// Epic Games
	"domain:epicgames.com", "domain:epicgames.dev", "domain:epicgamescdn.com", "domain:unrealengine.com", "domain:easyanticheat.net",
	"full:epicgames-download1.akamaized.net", "full:egdownload.fastly-edge.com",
	// Steam
	"domain:steampowered.com", "domain:steamcommunity.com", "domain:steamcontent.com", "domain:steamserver.net", "domain:steamstatic.com",
	"domain:steamusercontent.com", "domain:steamgames.com", "domain:steam-chat.com", "full:steamcdn-a.akamaihd.net",
	// Battle.net / Blizzard
	"domain:battle.net", "domain:blizzard.com", "full:blzddist1-a.akamaihd.net", "full:blzddist2-a.akamaihd.net", "full:blzddist3-a.akamaihd.net",
	// EA / Origin
	"domain:ea.com", "domain:origin.com", "full:origin-a.akamaihd.net", "full:eaassets-a.akamaihd.net",
	// Ubisoft
	"domain:ubisoft.com", "domain:ubi.com",
	// GOG
	"domain:gog.com", "domain:gog-statics.com",
	// Riot
	"domain:riotgames.com", "domain:riotcdn.net", "domain:leagueoflegends.com", "domain:playvalorant.com",
	// Rockstar, Wargaming, Lesta
	"domain:rockstargames.com", "domain:wargaming.net", "domain:lesta.ru",
}
