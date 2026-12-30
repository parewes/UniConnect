package logic

import (
	"net/netip"
	"slices"
	"strings"
	"sync/atomic"
)

// Игры с античитом уровня ядра (Vanguard, EasyAntiCheat, BattlEye, FACEIT). Античит следит за своими соединениями: лишняя
// задержка VPN и изменённые пакеты Zapret заканчиваются вылетом из матча. Поэтому такие игры по умолчанию идут напрямую:
// мимо VPN и мимо Zapret («Игры с античитом напрямую»). Свой выбор пользователя (режим программы, набор, правило для
// адреса, защита от утечек) важнее. Roblox сюда не входит: он заблокирован у многих провайдеров, и без обхода не откроется.

type antiCheatGroup struct {
	services []string // сам античит: Zapret не трогает его никогда
	games    []string
	domains  []string // чтобы DNS отвечал местный: ближайший к вам узел
	nets     []string // собственные сети издателя: идут мимо туннеля целиком, не заходя в ядро
}

var antiCheatGroups = []antiCheatGroup{
	{ // Riot: Valorant, League of Legends
		services: []string{"vgc.exe", "vgtray.exe", "vgm.exe"},
		games: []string{"VALORANT.exe", "VALORANT-Win64-Shipping.exe", "LeagueClient.exe", "LeagueClientUx.exe", "LeagueClientUxRender.exe", "League of Legends.exe",
			"RiotClientServices.exe", "Riot Client.exe", "RiotClientUx.exe", "RiotClientUxRender.exe", "RiotClientCrashHandler.exe"},
		domains: []string{"domain:riotgames.com", "domain:riotcdn.net", "domain:playvalorant.com", "domain:leagueoflegends.com", "domain:pvp.net", "domain:rgpub.io", "domain:vivox.com"},
		// AS6507 (Riot Games), объявленные сети по данным RIPE на 28.12.2026
		nets: []string{"43.229.64.0/22", "45.7.36.0/22", "45.250.208.0/22", "103.219.128.0/22", "103.240.224.0/22", "104.160.128.0/19", "138.0.12.0/22",
			"151.106.246.0/23", "151.106.248.0/22", "151.106.252.0/23", "151.106.254.0/24", "162.249.72.0/21", "185.40.64.0/22", "192.64.168.0/21", "192.207.0.0/24", "2a04:82c0::/29"},
	},
	{ // EasyAntiCheat: Fortnite, Apex Legends, Rust; start_protected_game.exe — его запускающий файл в остальных играх
		services: []string{"EasyAntiCheat.exe", "EasyAntiCheat_EOS.exe", "start_protected_game.exe"},
		games: []string{"FortniteLauncher.exe", "FortniteClient-Win64-Shipping.exe", "FortniteClient-Win64-Shipping_EAC_EOS.exe", "FortniteClient-Win64-Shipping_BE.exe",
			"r5apex.exe", "r5apex_dx12.exe", "Rust.exe", "RustClient.exe"},
		domains: []string{"domain:easyanticheat.net", "domain:easy.ac"},
	},
	{ // BattlEye: Rainbow Six Siege, Escape from Tarkov, PUBG, DayZ
		services: []string{"BEService.exe", "BEService_x64.exe"},
		games: []string{"RainbowSix.exe", "RainbowSix_Vulkan.exe", "RainbowSix_BE.exe", "EscapeFromTarkov.exe", "EscapeFromTarkov_BE.exe", "TslGame.exe", "TslGame_BE.exe",
			"DayZ_x64.exe", "DayZ_BE.exe"},
		domains: []string{"domain:battleye.com"},
	},
	{ // FACEIT и Counter-Strike 2
		services: []string{"FaceitService.exe", "faceitclient.exe"},
		games:    []string{"FACEIT.exe", "cs2.exe"},
	},
	{services: []string{"EAAntiCheat.GameService.exe"}},     // игры Electronic Arts
	{services: []string{"SGuardSvc64.exe", "SGuard64.exe"}}, // Anti-Cheat Expert
}

func antiCheatHas(exe string, list func(antiCheatGroup) []string) bool {
	return slices.ContainsFunc(antiCheatGroups, func(g antiCheatGroup) bool {
		return slices.ContainsFunc(list(g), func(e string) bool { return strings.EqualFold(e, exe) })
	})
}

// IsAntiCheat — это процесс самого античита.
func IsAntiCheat(exe string) bool {
	return antiCheatHas(exe, func(g antiCheatGroup) []string { return g.services })
}

// IsAntiCheatGame — это игра с античитом или её лаунчер: из списка или найденная на этом компьютере.
func IsAntiCheatGame(exe string) bool {
	return antiCheatHas(exe, func(g antiCheatGroup) []string { return g.games }) || slices.ContainsFunc(GuardedGames(), func(e string) bool { return strings.EqualFold(e, exe) })
}

var guardedGames atomic.Pointer[[]string]

// GuardedGames — файлы игр, в папках которых нашёлся античит. Для них действует то же, что для игр из списка: Zapret их пакеты не меняет.
func GuardedGames() []string {
	if p := guardedGames.Load(); p != nil {
		return *p
	}
	return nil
}

func SetGuardedGames(exes []string) { guardedGames.Store(&exes) }

// SameAntiCheat — a — процесс античита, а game — игра, которую он охраняет.
func SameAntiCheat(a, game string) bool {
	has := func(list []string, e string) bool {
		return slices.ContainsFunc(list, func(x string) bool { return strings.EqualFold(x, e) })
	}
	return slices.ContainsFunc(antiCheatGroups, func(g antiCheatGroup) bool { return has(g.services, a) && has(g.games, game) })
}

func antiCheatAll(list func(antiCheatGroup) []string) (out []string) {
	for _, g := range antiCheatGroups {
		out = append(out, list(g)...)
	}
	return
}

// AntiCheatServices, AntiCheatGames, AntiCheatNets — всё из списка: античиты, игры, собственные сети издателей.
func AntiCheatServices() []string {
	return antiCheatAll(func(g antiCheatGroup) []string { return g.services })
}
func AntiCheatGames() []string {
	return antiCheatAll(func(g antiCheatGroup) []string { return g.games })
}
func AntiCheatNets() []string {
	return antiCheatAll(func(g antiCheatGroup) []string { return g.nets })
}

// antiCheatDirect — какие программы, домены и сети идут напрямую с учётом выбора пользователя. Программа, для которой выбран
// VPN (сама, вместе с набором или в защите от утечек), остаётся там; тогда и сети этой группы не выводятся из туннеля:
// адрес не говорит, какая программа к нему обращается.
func antiCheatDirect(in GenInput) (exes, domains, nets []string) {
	taken := map[string]bool{}
	take := func(list []string) {
		for _, e := range list {
			taken[strings.ToLower(e)] = true
		}
	}
	for _, a := range in.Apps {
		if m := Str(a["mode"]); m == "vpn" || m == "proxy" {
			take([]string{Str(a["exe"])})
		}
	}
	for _, set := range in.ServiceSets {
		if Str(set["target"]) != "direct" {
			take(StrList(set["apps"]))
		}
	}
	take(StrList(in.Guard["apps"]))
	var own []netip.Prefix // адреса, для которых у пользователя есть свои правила
	for _, b := range Arr(in.Profile["serverBindings"]) {
		for _, e := range entries(Obj(b)["match"]) {
			if p, err := netip.ParsePrefix(cidr(e)); err == nil {
				own = append(own, p)
			}
		}
	}
	for _, g := range antiCheatGroups {
		all := slices.Concat(g.services, g.games)
		free := slices.DeleteFunc(slices.Clone(all), func(e string) bool { return taken[strings.ToLower(e)] })
		exes = append(exes, free...)
		if len(free) < len(all) {
			continue
		}
		domains = append(domains, g.domains...)
		for _, n := range g.nets {
			if p := netip.MustParsePrefix(n); !slices.ContainsFunc(own, p.Overlaps) {
				nets = append(nets, n)
			}
		}
	}
	return
}
