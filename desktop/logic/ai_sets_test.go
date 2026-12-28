package logic

import (
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func aiItems() []M {
	var out []M
	for _, it := range Arr(Obj(RuleSetGroups[0])["items"]) {
		out = append(out, Obj(it))
	}
	return out
}

func setItems() []M { // все наборы страницы «Маршрутизация»
	var out []M
	for _, g := range RuleSetGroups {
		for _, it := range Arr(Obj(g)["items"]) {
			out = append(out, Obj(it))
		}
	}
	return out
}

var rxDigits = regexp.MustCompile(`\\d\+?`)

// sampleConn — соединение браузера, которое должна поймать запись набора; false — запись про внешний список.
func sampleConn(t *testing.T, id, e string) (conn, bool) {
	c := conn{exe: "browser.exe", ip: "93.184.215.14"}
	if e == "geoip:openai-voice" { // голос в браузере: соединение сразу на IP, без домена
		c.ip = voiceIP
		return c, true
	}
	if strings.HasPrefix(e, "geosite:") || strings.HasPrefix(e, "geoip:") {
		return c, false
	}
	if p, err := netip.ParsePrefix(e); err == nil {
		c.ip = p.Addr().Next().String()
	} else if host, ok := strings.CutPrefix(e, "domain:"); ok {
		c.host = "www." + host
	} else if host, ok := strings.CutPrefix(e, "full:"); ok {
		c.host = host
	} else if rx, ok := strings.CutPrefix(e, "regexp:"); ok {
		c.host = strings.ReplaceAll(rxDigits.ReplaceAllString(strings.Trim(rx, "^$"), "1"), `\.`, ".")
		if !regexp.MustCompile(rx).MatchString(c.host) {
			t.Fatalf("%s: не подобрал пример для %q", id, e)
		}
	} else {
		t.Fatalf("%s: непонятная запись %q", id, e)
	}
	return c, true
}

// Каждый адрес каждого набора — и само соединение, и его DNS — идёт туда, куда выбран набор.
func TestAllSets(t *testing.T) {
	dnsWay := func(cfg M, c conn, mode string) string { // через что ходит DNS-сервер, которому достался запрос
		tag := asksDNS(cfg, c, mode)
		for _, x := range Arr(Path(cfg, "dns", "servers")) {
			if PS(x, "tag") == tag {
				return OrS(PS(x, "detour"), "direct")
			}
		}
		return tag
	}
	all := map[string]bool{}
	for _, it := range setItems() {
		id := Str(it["id"])
		for _, target := range []string{"c", "direct", "block"} {
			res, err := GenerateSingboxConfig(strictInput(func(in *GenInput) { in.ServiceSets = ActiveRuleSets(M{id: target}) }))
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]string{"c": "rt-set-" + id, "direct": "direct", "block": "reject"}[target]
			for _, e := range StrList(it["match"]) {
				c, ok := sampleConn(t, id, e)
				if !ok {
					continue
				}
				if id == "ai-all" {
					all[e] = true
				}
				if e == "geoip:openai-voice" && !slices.ContainsFunc(Arr(Path(res.Config, "route", "rule_set")), func(x any) bool {
					return PS(x, "format") == "source" && strings.HasSuffix(PS(x, "path"), VoiceSetFile)
				}) {
					t.Errorf("%s: список голоса не описан в конфиге", id)
				}
				for _, mode := range []string{"Rule", "Routes"} { // VPN включён и выключен
					if got := goesTo(res.Config, c, mode); got != want {
						t.Errorf("%s → %s, %s: %s идёт в %s", id, target, mode, e, got)
					}
					if c.host != "" {
						if got := dnsWay(res.Config, c, mode); got != want {
							t.Errorf("%s → %s, %s: DNS для %s идёт в %s", id, target, mode, e, got)
						}
					}
				}
			}
			for _, exe := range StrList(it["apps"]) { // программа целиком, даже с адресом не из списка
				c := conn{exe, "unknown.example", "93.184.215.14"}
				if got := goesTo(res.Config, c, "Routes"); got != want {
					t.Errorf("%s → %s: %s идёт в %s", id, target, exe, got)
				}
				if got := dnsWay(res.Config, c, "Routes"); target != "block" && got != want {
					t.Errorf("%s → %s: DNS программы %s идёт в %s", id, target, exe, got)
				}
			}
		}
	}
	for _, it := range aiItems() {
		for _, e := range StrList(it["match"]) {
			if !strings.HasPrefix(e, "geosite:") && !all[e] {
				t.Errorf("в «Все нейросети» нет %s из набора %s", e, Str(it["id"]))
			}
		}
	}
}

// Свой выбор у нейросети важнее общего набора, а общий набор нейросетей — важнее «Google» и «Microsoft».
func TestAISetsOrder(t *testing.T) {
	res, err := GenerateSingboxConfig(strictInput(func(in *GenInput) {
		in.ServiceSets = ActiveRuleSets(M{"ai-all": "c", "claude": "direct", "google": "direct", "microsoft": "direct", "github": "direct"})
	}))
	if err != nil {
		t.Fatal(err)
	}
	for host, want := range map[string]string{"claude.ai": "direct", "chatgpt.com": "rt-set-ai-all", "gemini.google.com": "rt-set-ai-all", "copilot.microsoft.com": "rt-set-ai-all"} {
		if got := goesTo(res.Config, conn{"browser.exe", host, "93.184.215.14"}, "Routes"); got != want {
			t.Errorf("%s идёт в %s, ожидал %s", host, got, want)
		}
	}
	var order []string
	for _, x := range ActiveRuleSets(M{"google": "direct", "ai-all": "c", "openai": "c", "ads": "block"}) {
		order = append(order, Str(x["id"]))
	}
	if got := strings.Join(order, " "); got != "ads openai ai-all google" {
		t.Errorf("порядок наборов: %s", got)
	}
}

// Включены все наборы сразу, у каждого свой маршрут: адрес и программа достаются своему набору, а не соседнему.
func TestSetsDoNotSteal(t *testing.T) {
	chosen := M{}
	for _, it := range setItems() {
		if id := Str(it["id"]); id != "ai-all" {
			chosen[id] = "c"
		}
	}
	res, err := GenerateSingboxConfig(strictInput(func(in *GenInput) { in.ServiceSets = ActiveRuleSets(chosen) }))
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range setItems() {
		id := Str(it["id"])
		if id == "ai-all" {
			continue
		}
		for _, e := range StrList(it["match"]) {
			if c, ok := sampleConn(t, id, e); ok {
				if got := goesTo(res.Config, c, "Routes"); got != "rt-set-"+id {
					t.Errorf("%s: %s забирает %s", id, e, got)
				}
			}
		}
		for _, exe := range StrList(it["apps"]) {
			if got := goesTo(res.Config, conn{exe, "unknown.example", "93.184.215.14"}, "Routes"); got != "rt-set-"+id {
				t.Errorf("%s: программу %s забирает %s", id, exe, got)
			}
		}
	}
}

// Набор сервиса работает и без списков из интернета: свои домены записаны в самом каталоге.
func TestSetsWorkOffline(t *testing.T) {
	bundled := map[string]bool{"ru-blocked": true, "ads": true} // их списки лежат в программе
	for _, it := range setItems() {
		n := 0
		for _, e := range StrList(it["match"]) {
			if !strings.HasPrefix(e, "geosite:") && !strings.HasPrefix(e, "geoip:") {
				n++
			}
		}
		if id := Str(it["id"]); n == 0 && !bundled[id] {
			t.Errorf("%s: без скачанного списка набор пуст", id)
		}
	}
}
