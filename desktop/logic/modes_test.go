package logic

import "testing"

// Два режима на одном и том же конфиге. Выборочный: через VPN — только отмеченное. Основной: через VPN — всё, кроме явных исключений.
// DNS каждого соединения идёт тем же путём, что и само соединение.
func TestTwoModes(t *testing.T) {
	in := strictInput(func(in *GenInput) {
		in.Profile["rules"] = M{"direct": M{"domains": L{"domain:mybank.example"}, "ips": L{}}, "proxy": M{"domains": L{}, "ips": L{}}, "block": M{"domains": L{}, "ips": L{}}}
		in.Settings["antiCheatDirect"], in.Settings["launcherDirect"], in.Settings["remoteDirect"] = false, false, false
		in.Apps = []M{{"exe": "work.exe", "mode": "vpn"}, {"exe": "torrent.exe", "mode": "direct"}}
		in.ServiceSets = []M{{"id": "claude", "name": "Claude", "target": "c", "match": L{"domain:claude.ai"}, "apps": L{"claude.exe"}}, {"id": "ru", "name": "Россия", "target": "direct", "match": L{"domain:ya.ru"}}}
	})
	res, err := GenerateSingboxConfig(in)
	if err != nil {
		t.Fatal(err)
	}
	const ip = "93.184.215.14"
	for _, x := range []struct {
		what           string
		c              conn
		all, only      string // куда идёт в основном и в выборочном режиме
		dnsAll, dnsOne string
	}{
		{"обычный сайт", conn{"browser.exe", "news.example", ip}, "proxy", "direct", "dns-remote", "dns-local"},
		{"игра с античитом", conn{"VALORANT-Win64-Shipping.exe", "riotgames.com", ip}, "proxy", "direct", "", ""},
		{"античит", conn{"vgc.exe", "riotgames.com", ip}, "proxy", "direct", "", ""},
		{"лаунчер", conn{"steam.exe", "steampowered.com", ip}, "proxy", "direct", "", ""},
		{"программа через VPN", conn{"work.exe", "news.example", ip}, "rt-app-work.exe", "rt-app-work.exe", "", ""},
		{"набор через свой сервер", conn{"browser.exe", "claude.ai", ip}, "rt-set-claude", "rt-set-claude", "", ""},
		{"программа набора", conn{"claude.exe", "news.example", ip}, "rt-set-claude", "rt-set-claude", "", ""},
		{"программа напрямую", conn{"torrent.exe", "news.example", ip}, "direct", "direct", "", ""},
		{"набор напрямую", conn{"browser.exe", "ya.ru", ip}, "direct", "direct", "dns-local", "dns-local"},
		{"сайт из профиля напрямую", conn{"browser.exe", "mybank.example", ip}, "direct", "direct", "dns-local", "dns-local"},
		{"домашняя сеть", conn{"browser.exe", "", "192.168.1.7"}, "direct", "direct", "", ""},
	} {
		if got := goesTo(res.Config, x.c, "Rule"); got != x.all {
			t.Errorf("%s, весь интернет через VPN: %s, а должно быть %s", x.what, got, x.all)
		}
		if got := goesTo(res.Config, x.c, "Routes"); got != x.only {
			t.Errorf("%s, только отмеченное: %s, а должно быть %s", x.what, got, x.only)
		}
		if x.dnsAll == "" {
			continue
		}
		if got := asksDNS(res.Config, x.c, "Rule"); got != x.dnsAll {
			t.Errorf("%s, весь интернет: DNS %s, а должен быть %s", x.what, got, x.dnsAll)
		}
		if got := asksDNS(res.Config, x.c, "Routes"); got != x.dnsOne {
			t.Errorf("%s, только отмеченное: DNS %s, а должен быть %s", x.what, got, x.dnsOne)
		}
	}
	tuns := 0
	for _, i := range Arr(res.Config["inbounds"]) {
		if PS(i, "type") == "tun" {
			tuns++
		}
	}
	if tuns > 1 {
		t.Errorf("туннелей %d", tuns)
	}
}
