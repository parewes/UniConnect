package logic

import (
	"regexp"
	"strings"
	"testing"
)

// Порядок правил на одном конфиге: блокировки → свои исключения → сайты и адреса наборов → программы (свои наборы, каталог) → профиль →
// профили провайдеров → всё остальное.
func setsConfig(t *testing.T, edit func(*GenInput)) M {
	t.Helper()
	extras := M{
		"my-1":   M{"name": "Напрямую", "order": 1, "apps": L{"browser.exe"}, "members": L{M{"key": "dir", "name": "Игра", "roots": L{`D:\Games\Some Game`}}}},
		"my-2":   M{"name": "Работа", "order": 2, "domains": L{"tracker.example", "203.0.113.0/24"}, "members": L{M{"key": "store", "store": L{"Corp.Messenger_8wekyb3d8bbwe"}}, M{"key": "f", "files": L{`C:\Tools\cli.exe`}}}},
		"claude": M{"domains": L{"mcp.partner.example"}},
	}
	in := strictInput(func(in *GenInput) {
		in.Settings["antiCheatDirect"], in.Settings["launcherDirect"], in.Settings["remoteDirect"] = false, false, false
		in.Profile["rules"] = M{"direct": M{"domains": L{"domain:mine.example"}, "ips": L{}}, "proxy": M{"domains": L{"domain:shop.example"}, "ips": L{}}, "block": M{"domains": L{}, "ips": L{}}}
		in.Profile["provided"] = L{M{"id": "p1", "rules": M{"direct": M{"domains": L{"domain:shop.example", "domain:cinema.example"}, "ips": L{}}, "proxy": M{"domains": L{}, "ips": L{}}, "block": M{"domains": L{"domain:mine.example", "domain:spy.example"}, "ips": L{}}}}}
		in.Profile["serverBindings"] = L{M{"match": L{"exception.claude.ai"}, "server": "direct"}}
		in.ServiceSets = AllSets(M{"my-1": "direct", "my-2": "c", "claude": "a", "ads": "block"}, extras)
		in.Fake = []string{`C:\Users\u\Downloads\claude.exe`}
		edit(in)
	})
	res, err := GenerateSingboxConfig(in)
	if err != nil {
		t.Fatal(err)
	}
	return res.Config
}

func TestSetPriorities(t *testing.T) {
	cfg := setsConfig(t, func(*GenInput) {})
	const ip = "93.184.215.14"
	for _, x := range []struct {
		what string
		c    conn
		want string
	}{
		{"браузер напрямую, обычный сайт", conn{`C:\B\browser.exe`, "news.example", ip}, "direct"},
		{"тот же браузер, сайт из набора", conn{`C:\B\browser.exe`, "claude.ai", ip}, "rt-set-claude"},
		{"тот же браузер, поддомен API", conn{`C:\B\browser.exe`, "api.anthropic.com", ip}, "rt-set-claude"},
		{"тот же браузер, свой домен в наборе каталога", conn{`C:\B\browser.exe`, "mcp.partner.example", ip}, "rt-set-claude"},
		{"тот же браузер, адрес из своего набора", conn{`C:\B\browser.exe`, "", "203.0.113.9"}, "rt-set-my-2"},
		{"своё исключение важнее набора", conn{`C:\B\browser.exe`, "exception.claude.ai", ip}, "direct"},
		{"любой файл в папке игры", conn{`D:\Games\Some Game\bin\new-helper.exe`, "news.example", ip}, "direct"},
		{"соседняя папка с похожим именем", conn{`D:\Games\Some Game 2\game.exe`, "news.example", ip}, "proxy"},
		{"программа из Store после обновления", conn{`C:\Program Files\WindowsApps\Corp.Messenger_9.1.2.0_x64__8wekyb3d8bbwe\app\m.exe`, "news.example", ip}, "rt-set-my-2"},
		{"пакет другого издателя", conn{`C:\Program Files\WindowsApps\Corp.Messenger_9.1.2.0_x64__aaaaaaaaaaaaa\m.exe`, "news.example", ip}, "proxy"},
		{"отдельный файл", conn{`C:\Tools\cli.exe`, "news.example", ip}, "rt-set-my-2"},
		{"программа набора", conn{`C:\Users\u\AppData\Local\AnthropicClaude\claude.exe`, "news.example", ip}, "rt-set-claude"},
		{"чужой файл с её именем", conn{`C:\Users\u\Downloads\claude.exe`, "news.example", ip}, "proxy"},
		{"своё правило профиля важнее блокировки провайдера", conn{"x.exe", "mine.example", ip}, "direct"},
		{"своё «через VPN» важнее «напрямую» провайдера", conn{"x.exe", "shop.example", ip}, "proxy"},
		{"правило провайдера", conn{"x.exe", "cinema.example", ip}, "direct"},
		{"блокировка провайдера", conn{"x.exe", "spy.example", ip}, "reject"},
	} {
		if got := goesTo(cfg, x.c, "Rule"); got != x.want {
			t.Errorf("%s: %s, а должно быть %s", x.what, got, x.want)
		}
	}
	for host, want := range map[string]string{"claude.ai": "", "news.example": "dns-local", "tracker.example": ""} {
		got := asksDNS(cfg, conn{`C:\B\browser.exe`, host, ip}, "Rule")
		if want != "" && got != want || want == "" && !strings.HasPrefix(got, "dns-via-") {
			t.Errorf("DNS для %s: %s", host, got)
		}
	}
	// у каждого правила, кроме «всего остального», есть подпись: по ней окно объясняет маршрут
	for i, r := range Arr(Path(cfg, "route", "rules")) {
		if Str(Obj(r)["name"]) == "" {
			t.Errorf("правило %d без подписи: %v", i, r)
		}
	}
	if PB := Path(cfg, "dns", "reverse_mapping"); PB != true {
		t.Error("ядро не узнает сайт по адресу")
	}
}

// Блокировка не обходится ни программой, ни исключением.
func TestBlockFirst(t *testing.T) {
	cfg := setsConfig(t, func(in *GenInput) {
		in.ServiceSets = AllSets(M{"my-1": "direct", "my-3": "block"}, M{"my-1": M{"name": "a", "apps": L{"browser.exe"}}, "my-3": M{"name": "Не пускать", "domains": L{"bad.example"}, "apps": L{"spy.exe"}}})
		in.Profile["serverBindings"] = L{M{"match": L{"bad.example"}, "server": "direct"}}
	})
	for _, c := range []conn{{`C:\B\browser.exe`, "www.bad.example", "93.184.215.14"}, {`C:\S\spy.exe`, "news.example", "93.184.215.14"}} {
		if got := goesTo(cfg, c, "Routes"); got != "reject" {
			t.Errorf("%+v: %s", c, got)
		}
	}
}

// Защита набора: VPN выключен — ни сайт, ни программа, ни DNS набора напрямую не идут, остальное и домашняя сеть работают.
func TestGuardedSet(t *testing.T) {
	cfg := setsConfig(t, func(in *GenInput) {
		in.MainOff = true
		in.RoutesOff = []string{"set:claude"} // сам маршрут выключен ползунком, защита осталась
		in.Guard = M{"apps": L{"claude.exe"}, "paths": L{`(?i)^C:[\\/]Secret[\\/]`}, "entries": L{"domain:claude.ai", "domain:anthropic.com", "198.51.100.0/24"}}
	})
	for _, x := range []struct {
		c    conn
		want string
	}{
		{conn{`C:\B\browser.exe`, "claude.ai", "93.184.215.14"}, "reject"}, {conn{`C:\Secret\a.exe`, "news.example", "93.184.215.14"}, "reject"},
		{conn{`C:\A\claude.exe`, "news.example", "93.184.215.14"}, "reject"}, {conn{`C:\B\browser.exe`, "", "198.51.100.7"}, "reject"},
		{conn{`C:\B\browser.exe`, "news.example", "93.184.215.14"}, "direct"}, {conn{`C:\Secret\a.exe`, "", "192.168.1.5"}, "direct"},
	} {
		if got := goesTo(cfg, x.c, "Routes"); got != x.want {
			t.Errorf("%+v: %s, а должно быть %s", x.c, got, x.want)
		}
	}
	if got := asksDNS(cfg, conn{`C:\B\browser.exe`, "claude.ai", ""}, "Routes"); got != "reject" {
		t.Errorf("DNS защищённого сайта: %s", got)
	}
}

func TestMemberPaths(t *testing.T) {
	list := MemberPaths([]M{{"roots": L{`C:\Program Files\A+B (x)\`, `C:\`}, "store": L{"OpenAI.ChatGPT_2p2nqsd0c76g0", "bad"}, "files": L{"noslash.exe", `C:\x.exe`}}})
	if len(list) != 3 {
		t.Fatalf("%q", list)
	}
	for path, want := range map[string]bool{`c:\program files\a+b (x)\z\q.exe`: true, `C:/Program Files/A+B (x)/q.exe`: true, `C:\Program Files\A+B (x)2\q.exe`: false,
		`C:\Program Files\WindowsApps\OpenAI.ChatGPT_1.2026.1.0_x64__2p2nqsd0c76g0\app\ChatGPT.exe`: true, `C:\Program Files\WindowsApps\OpenAI.ChatGPTX_1.0_x64__2p2nqsd0c76g0\a.exe`: false, `C:\x.exe`: true, `C:\Windows\x.exe`: false} {
		got := false
		for _, r := range list {
			got = got || regexp.MustCompile(r).MatchString(path)
		}
		if got != want {
			t.Errorf("%s: %v", path, got)
		}
	}
}
