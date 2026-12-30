package logic

import (
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const voiceIP = "102.37.57.54" // адрес из списка голосового режима ChatGPT

// Маленькая модель ядра: ведёт соединение по правилам сверху вниз, как sing-box, и говорит, куда оно попадёт.
type conn struct{ exe, host, ip string }

func (c conn) path() string {
	if strings.Contains(c.exe, `\`) {
		return c.exe
	}
	return `C:\Apps\` + c.exe
}

func fitsRule(r M, c conn, mode string) bool {
	if Truthy(r["invert"]) {
		r = Merge(r)
		delete(r, "invert")
		return !fitsRule(r, c, mode)
	}
	if p := StrList(r["process_path"]); len(p) > 0 && !slices.ContainsFunc(p, func(x string) bool { return strings.EqualFold(x, c.path()) }) {
		return false
	}
	if Str(r["type"]) == "logical" {
		n := 0
		list := Arr(r["rules"])
		for _, x := range list {
			if fitsRule(Obj(x), c, mode) {
				n++
			}
		}
		return Str(r["mode"]) == "or" && n > 0 || Str(r["mode"]) == "and" && n == len(list)
	}
	if m := Str(r["clash_mode"]); m != "" && m != mode {
		return false
	}
	if r["protocol"] != nil || r["network"] != nil || r["port"] != nil {
		return false // обычное TCP-соединение на 443
	}
	if in := StrList(r["inbound"]); len(in) > 0 && !slices.Contains(in, "in-tun") {
		return false
	}
	if p := StrList(r["process_path_regex"]); len(p) > 0 && !slices.ContainsFunc(p, func(x string) bool { return regexp.MustCompile(x).MatchString(c.path()) }) {
		return false
	}
	addr := []string{"domain", "domain_suffix", "domain_keyword", "domain_regex", "rule_set", "ip_cidr", "ip_is_private"}
	if !slices.ContainsFunc(addr, func(k string) bool { return r[k] != nil }) {
		return true
	}
	ip, _ := netip.ParseAddr(c.ip)
	return slices.Contains(StrList(r["domain"]), c.host) && c.host != "" ||
		slices.ContainsFunc(StrList(r["domain_suffix"]), func(d string) bool { return c.host == d || strings.HasSuffix(c.host, "."+d) }) ||
		slices.ContainsFunc(StrList(r["domain_keyword"]), func(d string) bool { return strings.Contains(c.host, d) }) ||
		slices.ContainsFunc(StrList(r["domain_regex"]), func(d string) bool { return c.host != "" && regexp.MustCompile(d).MatchString(c.host) }) ||
		slices.ContainsFunc(StrList(r["ip_cidr"]), func(x string) bool {
			p, err := netip.ParsePrefix(x)
			return err == nil && ip.IsValid() && p.Contains(ip)
		}) ||
		slices.ContainsFunc(StrList(r["rule_set"]), func(t string) bool {
			return t == "geosite-"+strings.SplitN(c.host, ".", 2)[0] || t+".json" == VoiceSetFile && c.ip == voiceIP
		}) ||
		Truthy(r["ip_is_private"]) && ip.IsValid() && ip.IsPrivate()
}

func walk(rules L, c conn, mode string) M {
	for _, x := range rules {
		if r := Obj(x); fitsRule(r, c, mode) && Str(r["action"]) != "sniff" && Str(r["action"]) != "resolve" {
			return r
		}
	}
	return nil
}

func goesTo(cfg M, c conn, mode string) string {
	r := walk(Arr(Path(cfg, "route", "rules")), c, mode)
	switch {
	case r == nil && mode == "Routes":
		return "direct" // это правило дописывает mainSwitchConfig
	case r == nil:
		return PS(cfg, "route", "final")
	case Str(r["action"]) == "reject":
		return "reject"
	}
	return Str(r["outbound"])
}

func asksDNS(cfg M, c conn, mode string) string {
	r := walk(Arr(Path(cfg, "dns", "rules")), c, mode)
	switch {
	case r == nil && mode == "Routes":
		return "dns-local"
	case r == nil:
		return PS(cfg, "dns", "final")
	case Str(r["action"]) == "predefined":
		return "reject"
	}
	return Str(r["server"])
}

// Защищённое никогда не выходит напрямую: VPN включён — через VPN, выключен — отказ. Свой маршрут через VPN остаётся своим.
func TestStrictGuard(t *testing.T) {
	in := strictInput(func(in *GenInput) {
		in.Profile["serverBindings"] = L{M{"match": L{"own.example"}, "server": "c"}, M{"match": L{"bound.example"}, "server": "direct"}}
		in.Profile["rules"] = M{"direct": M{"domains": L{"domain:home.example"}, "ips": L{"198.51.100.0/24"}}, "proxy": M{"domains": L{}, "ips": L{}}, "block": M{"domains": L{}, "ips": L{}}}
		in.Settings["forceDirect"] = M{"domains": L{"zapret.example"}, "ips": L{}}
		in.Settings["launcherDirect"] = true
		in.Apps = []M{{"exe": "chrome.exe", "mode": "vpn", "serverId": "c"}, {"exe": "bank.exe", "mode": "direct"}, {"exe": "free.exe", "mode": "direct"}, {"exe": "old.exe", "mode": "proxy"}, {"exe": "off.exe", "mode": "vpn"}}
		in.ServiceSets = []M{{"id": "d", "name": "D", "target": "direct", "match": L{"domain:set.example"}, "apps": L{"set.exe"}}}
		in.RoutesOff = []string{"app:off.exe"}
		in.Guard = M{"apps": L{"guard.exe", "bank.exe", "old.exe", "set.exe", "off.exe"},
			"entries": L{"domain:home.example", "domain:zapret.example", "domain:bound.example", "domain:set.example", "domain:own.example", "geosite:telegram", "203.0.113.0/24"}}
	})
	res, err := GenerateSingboxConfig(in)
	if err != nil {
		t.Fatal(err)
	}
	cfg := res.Config
	other := "93.184.215.14"
	for _, x := range []struct {
		what    string
		c       conn
		on, off string
	}{
		{"программа", conn{"guard.exe", "any.test", other}, "proxy", "reject"},
		{"программа с режимом «Напрямую»", conn{"bank.exe", "any.test", other}, "proxy", "reject"},
		{"программа с режимом «Прокси»", conn{"old.exe", "any.test", other}, "proxy", "reject"},
		{"программа набора «напрямую»", conn{"set.exe", "any.test", other}, "proxy", "reject"},
		{"программа с выключенным маршрутом", conn{"off.exe", "any.test", other}, "rt-app-off.exe", "reject"},
		{"сайт из правил профиля «напрямую»", conn{"x.exe", "www.home.example", other}, "proxy", "reject"},
		{"сайт из Zapret", conn{"x.exe", "zapret.example", other}, "proxy", "reject"},
		{"сайт из набора «напрямую»", conn{"x.exe", "set.example", other}, "proxy", "reject"},
		{"сайт с привязкой «напрямую»", conn{"x.exe", "bound.example", other}, "proxy", "reject"},
		{"сайт из программы «Напрямую»", conn{"free.exe", "home.example", other}, "proxy", "reject"},
		{"список geosite", conn{"x.exe", "telegram.test", other}, "proxy", "reject"},
		{"подсеть", conn{"x.exe", "", "203.0.113.9"}, "proxy", "reject"},
		{"свой сервер сайта", conn{"x.exe", "own.example", other}, "S-c", "S-c"},
		{"свой сервер программы", conn{"chrome.exe", "home.example", other}, "rt-app-chrome.exe", "rt-app-chrome.exe"},
		{"домашняя сеть", conn{"guard.exe", "", "192.168.1.5"}, "direct", "direct"},
		{"незащищённая программа", conn{"free.exe", "any.test", other}, "direct", "direct"},
		{"незащищённый адрес", conn{"x.exe", "", "198.51.100.7"}, "direct", "direct"},
	} {
		if got := goesTo(cfg, x.c, "Rule"); got != x.on {
			t.Errorf("%s, VPN включён: %s, ожидал %s", x.what, got, x.on)
		}
		if got := goesTo(cfg, x.c, "Routes"); got != x.off {
			t.Errorf("%s, VPN выключен: %s, ожидал %s", x.what, got, x.off)
		}
	}
	for host, want := range map[string][2]string{"home.example": {"dns-remote", "reject"}, "zapret.example": {"dns-remote", "reject"}, "own.example": {asksDNS(cfg, conn{"x.exe", "own.example", ""}, "Rule"), asksDNS(cfg, conn{"x.exe", "own.example", ""}, "Rule")}} {
		c := conn{"x.exe", host, ""}
		if on, off := asksDNS(cfg, c, "Rule"), asksDNS(cfg, c, "Routes"); on != want[0] || off != want[1] {
			t.Errorf("DNS для %s: %s / %s, ожидал %v", host, on, off, want)
		}
	}
	// каждый список, на который ссылаются правила, описан в конфиге: иначе ядро не запустится
	defined := map[string]bool{}
	for _, x := range Arr(Path(cfg, "route", "rule_set")) {
		defined[PS(x, "tag")] = true
	}
	var check func(any)
	check = func(x any) {
		for _, tag := range StrList(Obj(x)["rule_set"]) {
			if !defined[tag] {
				t.Errorf("список %s не описан в конфиге", tag)
			}
		}
		for _, y := range Arr(Obj(x)["rules"]) {
			check(y)
		}
	}
	check(M{"rules": Path(cfg, "route", "rules")})
	check(M{"rules": Path(cfg, "dns", "rules")})
	if !slices.ContainsFunc(res.RuleSets, func(x M) bool { return Str(x["tag"]) == "geosite-telegram" }) {
		t.Error("список защиты не попал в загрузку")
	}
}
