package logic

import (
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestUserRules(t *testing.T) {
	good := map[string][]string{
		"example.com":                     {"domain:example.com"},
		"*.Example.com":                   {"domain:example.com"},
		".example.com":                    {"domain:example.com"},
		"https://cdn.example.com:443/a?b": {"domain:cdn.example.com"},
		"full:api.example.com":            {"full:api.example.com"},
		"example.{com,ru, kz}":            {"domain:example.com", "domain:example.ru", "domain:example.kz"},
		"img*.example.com":                {`regexp:^img[^.]*\.example\.com$`},
		"d1234.cloudfront.net":            {"domain:d1234.cloudfront.net"},
		"пример.рф":                       {"domain:xn--e1afmkfd.xn--p1ai"},
		"bücher.example":                  {"domain:xn--bcher-kva.example"},
		"203.0.113.7":                     {"203.0.113.7/32"},
		"203.0.113.0/24":                  {"203.0.113.0/24"},
		"2001:db8::/32":                   {"2001:db8::/32"},
		"geosite:YouTube":                 {"geosite:youtube"},
	}
	for in, want := range good {
		got, err := ParseUserRule(in)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%q → %v, %v; ожидал %v", in, got, err, want)
		}
	}
	for _, in := range []string{".com", "ru", "*.kz", "domain:es", "co.uk", "*.com.ru", "cloudfront.net", "*.akamaihd.net", "img*.com", "*", "*.*", "0.0.0.0/0", "::/0", "exa mple.com", "regexp:(", "a*.cloudfront.net"} {
		if got, err := ParseUserRule(in); err == nil {
			t.Errorf("%q должно отклоняться, а получилось %v", in, got)
		}
	}
	if HostName("") != "" || HostName("///") != "" {
		t.Error("пустой домен")
	}
}

func TestIPEntry(t *testing.T) {
	for in, want := range map[string]bool{"1.2.3.4": true, "10.0.0.0/8": true, "2001:db8::1": true, "geoip:ru": true, "fb.cc": false, "10.0.0": false, "abc.de": false, "1.2.3.4/99": false, "dead.beef": false} {
		if IsIPEntry(in) != want {
			t.Errorf("IsIPEntry(%q) = %v", in, !want)
		}
	}
}

func strictInput(edit func(*GenInput)) GenInput {
	srv := func(id, ip string) M {
		return M{"id": id, "name": "S-" + id, "protocol": "shadowsocks", "address": ip, "port": 8388, "method": "aes-128-gcm", "password": "x"}
	}
	p, _ := MakePreset("standard")
	in := GenInput{Strict: true, Uni: true, RouteSwitch: true, Profile: p, SelectedServerID: "a", ServiceVia: "b",
		Servers:  []M{srv("a", "1.2.3.4"), srv("b", "5.6.7.8"), srv("c", "9.9.9.9")},
		Groups:   []M{{"id": "g1", "name": "Авто", "members": L{"a", "c"}}, {"id": "g2", "name": "Пустая", "members": L{"нет"}}},
		Settings: M{"mode": "rules", "tun": true, "blockQuic": true, "api": M{"port": 9090, "secret": "s"}}}
	edit(&in)
	return in
}

func ruleIndex(cfg M, fits func(M) bool) int {
	return slices.IndexFunc(Arr(Path(cfg, "route", "rules")), func(r any) bool { return fits(Obj(r)) })
}
func hasDomain(r M, d string) bool { return slices.Contains(StrList(r["domain_suffix"]), d) }
func hasProc(r M, exe string) bool {
	return strings.Contains(strings.Join(StrList(r["process_path_regex"]), ""), strings.ReplaceAll(exe, ".", `\.`))
}

func TestStrictOrder(t *testing.T) {
	in := strictInput(func(in *GenInput) {
		in.Profile["serverBindings"] = L{M{"match": L{"mail.example.com"}, "server": "c"}, M{"match": L{"bad.example.org", "203.0.113.0/24"}, "server": "block"}}
		in.Profile["rules"] = M{"direct": M{"domains": L{"domain:profile-direct.test"}, "ips": L{}}, "proxy": M{"domains": L{"domain:profile-proxy.test"}, "ips": L{}}, "block": M{"domains": L{}, "ips": L{}}}
		in.Settings["forceDirect"] = M{"domains": L{"discord.com"}, "ips": L{"198.51.100.0/24"}}
		in.Apps = []M{{"exe": "chrome.exe", "mode": "vpn", "serverId": "c"}, {"exe": "bank.exe", "mode": "direct"}}
		in.ServiceSets = []M{{"id": "yt", "name": "YouTube", "target": "g1", "match": L{"domain:youtube.com"}, "apps": L{"yt.exe"}}, {"id": "rb", "name": "Roblox", "target": "пропал", "match": L{"domain:roblox.com"}}}
	})
	res, err := GenerateSingboxConfig(in)
	if err != nil {
		t.Fatal(err)
	}
	cfg := res.Config
	order := []int{ // свои исключения → Zapret → сайты наборов → программы → профиль
		ruleIndex(cfg, func(r M) bool { return hasDomain(r, "mail.example.com") && Str(r["outbound"]) == "S-c" }),
		ruleIndex(cfg, func(r M) bool { return hasDomain(r, "bad.example.org") && Str(r["action"]) == "reject" }),
		ruleIndex(cfg, func(r M) bool { return hasDomain(r, "discord.com") && Str(r["outbound"]) == "direct" }),
		ruleIndex(cfg, func(r M) bool { return hasDomain(r, "youtube.com") && Str(r["outbound"]) == "rt-set-yt" }),
		ruleIndex(cfg, func(r M) bool { return hasDomain(r, "roblox.com") && Str(r["outbound"]) == "rt-set-rb" }),
		ruleIndex(cfg, func(r M) bool { return hasProc(r, "bank.exe") && Str(r["outbound"]) == "direct" }),
		ruleIndex(cfg, func(r M) bool { return hasProc(r, "chrome.exe") && Str(r["outbound"]) == "rt-app-chrome.exe" }),
		ruleIndex(cfg, func(r M) bool { return hasProc(r, "yt.exe") && Str(r["outbound"]) == "rt-set-yt" }),
		ruleIndex(cfg, func(r M) bool { return Str(r["network"]) == "udp" && Str(r["action"]) == "reject" }),
		ruleIndex(cfg, func(r M) bool { return hasDomain(r, "profile-direct.test") || hasDomain(r, "profile-proxy.test") }),
	}
	for i, x := range order {
		if x < 0 || i > 0 && x <= order[i-1] {
			t.Fatalf("порядок правил нарушен на шаге %d: %v", i, order)
		}
	}
	// выключенная кнопка VPN: правила профиля «через VPN» действуют только в режиме Rule
	if i := ruleIndex(cfg, func(r M) bool { return hasDomain(r, "profile-proxy.test") }); Str(Obj(Arr(Path(cfg, "route", "rules"))[i])["clash_mode"]) != "Rule" {
		t.Error("правило профиля через VPN работает и при выключенном VPN")
	}
	target := func(key string) string { return PS(res.RouteSel, key, "target") }
	if target("set:yt") != "grp-g1" {
		t.Errorf("группа «Авто» как цель набора: %q", target("set:yt"))
	}
	if target("set:rb") != "svc" { // пропавший сервер: набор остаётся и идёт общим путём через VPN
		t.Errorf("пропавший сервер: %q", target("set:rb"))
	}
	if !slices.ContainsFunc(res.Warnings, func(w string) bool {
		return strings.Contains(w, "Roblox") && strings.Contains(w, "Выбор сохранён")
	}) {
		t.Errorf("нет предупреждения о пропавшем сервере: %v", res.Warnings)
	}
	// DNS каждого маршрута идёт его же путём
	detour := map[string]string{}
	for _, x := range Arr(Path(cfg, "dns", "servers")) {
		detour[PS(x, "tag")] = PS(x, "detour")
	}
	dnsOf := func(d string) string {
		for _, r := range Arr(Path(cfg, "dns", "rules")) {
			if hasDomain(Obj(r), d) {
				if PS(r, "action") == "predefined" {
					return "block"
				}
				return OrS(detour[PS(r, "server")], PS(r, "server"))
			}
		}
		return ""
	}
	for d, want := range map[string]string{"mail.example.com": "S-c", "bad.example.org": "block", "discord.com": "dns-local", "youtube.com": "rt-set-yt", "roblox.com": "rt-set-rb"} {
		if got := dnsOf(d); got != want {
			t.Errorf("DNS для %s: %q, ожидал %q", d, got, want)
		}
	}
}

// Весь список режимов: набор в «всё через VPN» тоже не теряет QUIC, а без наборов ничего лишнего не блокируется.
func TestStrictGlobalQuic(t *testing.T) {
	quic := func(sets []M) bool {
		res, err := GenerateSingboxConfig(strictInput(func(in *GenInput) { in.Settings["mode"] = "global"; in.ServiceSets = sets }))
		if err != nil {
			t.Fatal(err)
		}
		return ruleIndex(res.Config, func(r M) bool { return Str(r["network"]) == "udp" && Str(r["action"]) == "reject" }) >= 0
	}
	if quic(nil) || !quic([]M{{"id": "x", "name": "X", "target": "c", "match": L{"domain:x.test"}}}) {
		t.Error("QUIC в режиме «всё через VPN»")
	}
}

func TestExtras(t *testing.T) {
	sets := WithExtras(ActiveRuleSets(M{"youtube": "proxy"}), M{"youtube": M{"domains": L{"*.my-cdn.example", ".com"}, "apps": L{"player.exe"}}})
	if !slices.Contains(StrList(sets[0]["match"]), "domain:my-cdn.example") || !slices.Contains(StrList(sets[0]["apps"]), "player.exe") {
		t.Errorf("свои домены и программы не попали в набор: %v", sets[0])
	}
	if slices.Contains(StrList(sets[0]["match"]), "domain:com") {
		t.Error("зона .com попала в набор")
	}
	if slices.Contains(StrList(RuleSets["youtube"]["match"]), "domain:my-cdn.example") {
		t.Error("стандартный набор испорчен")
	}
}

// Раньше параллельный разбор ронял программу: «concurrent map writes».
func TestRegexpCacheParallel(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				re("^x" + strings.Repeat("a", (i*j)%50) + "$")
			}
		}(i)
	}
	wg.Wait()
}
