package logic

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

func dl(xs ...string) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = "domain:" + x
	}
	return out
}
func gl(xs ...string) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = "geosite:" + x
	}
	return out
}
func cat(parts ...[]string) []string {
	var out []string
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

var private = []string{"geoip:private"}
var ruDirect = [2][]string{cat(gl("category-ru", "ru-available-only-inside"), dl(append([]string{"ru", "su", "xn--p1ai"}, CountrySites["ru"]...)...)), cat([]string{"geoip:ru"}, private)}
var ruBlocked = [2][]string{gl("ru-blocked"), {"geoip:ru-blocked"}}
var needsVPN = cat(gl("youtube", "discord", "telegram", "twitter", "facebook", "instagram", "openai", "anthropic"),
	dl("gemini.google.com", "aistudio.google.com", "perplexity.ai", "whatsapp.com", "whatsapp.net", "threads.net", "linkedin.com", "licdn.com",
		"medium.com", "soundcloud.com", "patreon.com", "notion.so", "canva.com", "spotify.com", "scdn.co", "netflix.com", "nflxvideo.net", "twitch.tv", "ttvnw.net", "jtvnw.net"))
var games = [2][]string{cat(gl("category-games", "roblox", "steam"), dl("steamserver.net", "steamcontent.com", "epicgames.dev", "riotgames.com", "playvalorant.com", "faceit.com",
	"battle.net", "rbxcdn.com", "xboxlive.com", "playstation.net", "wargaming.net", "lesta.ru", "hoyoverse.com", "mihoyo.com")), cat([]string{"128.116.0.0/17"}, private)}
var ads = gl("category-ads-all")
var blockedFirst = []string{"block", "proxy", "direct"}

type pr struct {
	name                 string
	global               bool
	direct, proxy, block [2][]string
	localDNS             M
	routeOrder           []string
}

func buildPreset(p pr) M {
	out := DefaultProfile()
	out["name"] = p.name
	out["globalProxy"] = p.global
	g := func(x [2][]string) M { return M{"domains": ToL(nz(x[0])), "ips": ToL(nz(x[1]))} }
	out["rules"] = M{"direct": g(p.direct), "proxy": g(p.proxy), "block": g(p.block)}
	if p.localDNS != nil {
		out["localDns"] = p.localDNS
	}
	if p.routeOrder != nil {
		out["routeOrder"] = ToL(p.routeOrder)
	}
	return out
}

// RoutingPreset — готовый профиль.
type RoutingPreset struct {
	ID, Name, Hint string
	Make           func() M
}

// presetCountry — id профиля → страна (профили стран выбираются списком стран, а не плиткой).
var presetCountry = map[string]string{"ru-direct": "ru", "pl-direct": "pl"}

// presetFor — плитки, которые имеют смысл только в одной стране (показываются, когда выбрана она).
var presetFor = map[string]string{"blocked-only": "ru", "ru-no-ads": "ru"}

// countryHint — описание профиля страны: зона, местные сервисы вне зоны и IP страны.
func countryHint(cc, tld string) string {
	extra := ""
	if xs := CountrySites[cc]; len(xs) > 0 {
		n := min(3, len(xs))
		extra = fmt.Sprintf(", местные сервисы вне зоны (%s и ещё %d)", strings.Join(xs[:n], ", "), len(xs)-n)
		if len(xs) <= 3 {
			extra = fmt.Sprintf(", местные сервисы вне зоны (%s)", strings.Join(xs, ", "))
		}
	}
	return fmt.Sprintf("Сайты .%s%s и IP страны (geoip:%s) напрямую: банки, госуслуги и магазины видят ваш настоящий адрес и открываются, даже если сервер не отвечает. Остальное через VPN.", tld, extra, cc)
}

// RoutingPresets — готовые профили маршрутизации.
var RoutingPresets = []RoutingPreset{
	{"standard", "Стандартный", "Всё через VPN, только домашняя сеть и роутер напрямую. Подходит почти всем.",
		func() M {
			return buildPreset(pr{name: "Стандартный", global: true, direct: [2][]string{nil, private}})
		}},
	{"ru-direct", "Россия напрямую", "Российские сайты и IP напрямую по гео-базам (geosite:category-ru, ru-available-only-inside, geoip:ru, зоны .ru/.su/.рф): быстрее, без капчи. Заблокированное в России (ru-blocked) — через VPN, остальное тоже через VPN.",
		func() M {
			return buildPreset(pr{name: "Россия напрямую", global: true, direct: ruDirect, proxy: ruBlocked, routeOrder: blockedFirst})
		}},
	{"pl-direct", "Польша напрямую", countryHint("pl", "pl"),
		func() M {
			c := HomeCountry("pl")
			return buildPreset(pr{name: "Польша напрямую", global: true, direct: [2][]string{StrList(c["domains"]), cat(StrList(c["ips"]), private)}, localDNS: M{"type": "DoU", "address": "1.1.1.1"}})
		}},
	{"blocked-only", "Только заблокированное", "Через VPN идёт только заблокированное в России по гео-базам (geosite:ru-blocked, geoip:ru-blocked), а ещё YouTube, Discord, Telegram, X, Instagram, ChatGPT, Claude и подобные. Всё остальное напрямую, VPN почти не тратит трафик.",
		func() M {
			return buildPreset(pr{name: "Только заблокированное", global: false, proxy: [2][]string{cat(ruBlocked[0], needsVPN), ruBlocked[1]}})
		}},
	{"games", "Игры напрямую", "Игры по гео-базам (geosite:category-games, roblox, steam) и серверы Roblox (128.116.0.0/17) напрямую ради низкого пинга, остальное через VPN. Саму игру ещё отметьте «Напрямую» на странице «Приложения».",
		func() M { return buildPreset(pr{name: "Игры напрямую", global: true, direct: games}) }},
	{"no-ads", "Без рекламы", "Как «Стандартный», но рекламные и следящие домены (geosite:category-ads-all) блокируются.",
		func() M {
			return buildPreset(pr{name: "Без рекламы", global: true, direct: [2][]string{nil, private}, block: [2][]string{ads, nil}})
		}},
	{"ru-no-ads", "Россия напрямую + без рекламы", "Российские сайты и IP напрямую по гео-базам, заблокированное в России — через VPN, остальное тоже через VPN, реклама блокируется.",
		func() M {
			return buildPreset(pr{name: "Россия напрямую + без рекламы", global: true, direct: ruDirect, proxy: ruBlocked, block: [2][]string{ads, nil}, routeOrder: blockedFirst})
		}},
}

// Профили стран: сайты в зоне страны и её IP напрямую, остальное через VPN. Россия — свой профиль
// (ru-direct: российские гео-базы + заблокированное в России через VPN), остальные — по зоне и geoip.
func init() {
	for _, c := range HomeCountries {
		cc, name := Str(c["cc"]), Str(c["name"])
		if cc == "ru" || cc == "pl" {
			continue
		}
		doms, ips := StrList(c["domains"]), StrList(c["ips"])
		tld := strings.TrimPrefix(doms[0], "domain:")
		title := name + " напрямую"
		presetCountry[cc+"-direct"] = cc
		RoutingPresets = append(RoutingPresets, RoutingPreset{ID: cc + "-direct", Name: title,
			Hint: countryHint(cc, tld),
			Make: func() M {
				return buildPreset(pr{name: title, global: true, direct: [2][]string{doms, cat(ips, private)}, localDNS: M{"type": "DoU", "address": "1.1.1.1"}})
			}})
	}
	// «Страна напрямую + без рекламы» — для каждой страны своя плитка (у России — ru-no-ads выше)
	for _, c := range HomeCountries {
		cc, name := Str(c["cc"]), Str(c["name"])
		if cc == "ru" {
			continue
		}
		doms, ips := StrList(c["domains"]), StrList(c["ips"])
		title := name + " напрямую + без рекламы"
		presetFor[cc+"-no-ads"] = cc
		RoutingPresets = append(RoutingPresets, RoutingPreset{ID: cc + "-no-ads", Name: title,
			Hint: fmt.Sprintf("Как «%s напрямую», но реклама и трекеры (geosite:category-ads-all) блокируются — и в DNS тоже.", name),
			Make: func() M {
				return buildPreset(pr{name: title, global: true, direct: [2][]string{doms, cat(ips, private)}, block: [2][]string{ads, nil}, localDNS: M{"type": "DoU", "address": "1.1.1.1"}})
			}})
	}
}

// PresetInfo — список готовых профилей для окна.
func PresetInfo() L {
	out := L{}
	for _, p := range RoutingPresets {
		x := M{"id": p.ID, "name": p.Name, "hint": p.Hint}
		if f := presetFor[p.ID]; f != "" {
			x["for"] = f
		}
		if cc := presetCountry[p.ID]; cc != "" {
			x["country"] = cc
			if c := HomeCountry(cc); c != nil {
				x["flag"], x["countryName"] = c["flag"], c["name"]
			}
		}
		out = append(out, x)
	}
	return out
}

// MakePreset — готовый профиль по id.
func MakePreset(id string) (M, error) {
	for _, p := range RoutingPresets {
		if p.ID == id {
			return p.Make(), nil
		}
	}
	return nil, errors.New("Такого готового профиля нет")
}

// BackupKind — метка файла настроек.
const BackupKind = "uniconnect-settings"

// oldBackupKind — так программа помечала свои файлы до 30.12.2026, а читать их отказывалась: импорт ждал BackupKind.
const oldBackupKind = "uniconnect-backup"

// ParseBackup — файл резервной копии.
func ParseBackup(input any) (M, error) {
	o, _ := input.(M)
	if s, ok := input.(string); ok {
		if err := json.Unmarshal([]byte(strings.TrimPrefix(s, string(rune(0xFEFF)))), &o); err != nil {
			return nil, errors.New("Это не файл настроек UniConnect (не JSON)")
		}
	}
	if o == nil || Str(o["kind"]) != BackupKind && Str(o["kind"]) != oldBackupKind {
		return nil, errors.New("Это не файл настроек UniConnect")
	}
	return o, nil
}
