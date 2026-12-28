package logic

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func toObjs(v any) (out []M) {
	for _, x := range Arr(v) {
		out = append(out, Obj(x))
	}
	return out
}

func withTelegram(in *GenInput) {
	in.Telegram = &TelegramWS{Port: 28005, Exes: []string{"Telegram.exe"}, Nets: []string{"149.154.160.0/20"}, Domains: []string{"relay.example"}}
	in.Settings["forceDirect"] = M{"domains": L{"telegram.org"}, "ips": L{"149.154.160.0/20"}}
	in.Apps = []M{{"exe": "Telegram.exe", "mode": "direct"}}
}

// Соединения Telegram уходят в мост раньше правила «Напрямую», а TLS (сайт, обновления) — по обычным правилам.
func TestTelegramRules(t *testing.T) {
	res, err := GenerateSingboxConfig(strictInput(withTelegram))
	if err != nil {
		t.Fatal(err)
	}
	cfg := res.Config
	ws := ruleIndex(cfg, func(r M) bool { return Str(r["outbound"]) == Tags["tgws"] })
	direct := ruleIndex(cfg, func(r M) bool { return hasProc(r, "telegram.exe") && Str(r["outbound"]) == Tags["direct"] })
	common := ruleIndex(cfg, func(r M) bool { return Str(r["action"]) == "sniff" && r["process_path_regex"] == nil })
	if ws < 1 || direct < ws || common >= 0 && common < ws {
		t.Fatalf("порядок: мост %d, напрямую %d, общий разбор %d", ws, direct, common)
	}
	rules := Arr(Path(cfg, "route", "rules"))
	sub := toObjs(Obj(rules[ws])["rules"])
	if len(sub) != 2 || !hasProc(sub[0], "telegram.exe") || Str(sub[0]["network"]) != "tcp" || !slices.Equal(StrList(sub[0]["ip_cidr"]), []string{"149.154.160.0/20"}) || Str(sub[1]["protocol"]) != "tls" || sub[1]["invert"] != true {
		t.Errorf("в мост должны идти только TCP-соединения программы с адресами Telegram, кроме TLS: %v", sub)
	}
	if sn := Obj(rules[ws-1]); Str(sn["action"]) != "sniff" || !hasProc(sn, "telegram.exe") {
		t.Errorf("перед мостом нужен быстрый разбор TLS: %v", sn)
	}
	out := slices.IndexFunc(toObjs(cfg["outbounds"]), func(o M) bool { return Str(o["tag"]) == Tags["tgws"] })
	if out < 0 {
		t.Fatal("нет выхода в мост")
	}
	if o := toObjs(cfg["outbounds"])[out]; Str(o["server"]) != "127.0.0.1" || Int(o["server_port"]) != 28005 {
		t.Error(o)
	}
	// адреса запасного пути — сразу напрямую и через обычный DNS, иначе мост зациклится через VPN
	if i := ruleIndex(cfg, func(r M) bool { return hasDomain(r, "relay.example") }); i < 0 || Str(Obj(rules[i])["outbound"]) != Tags["direct"] {
		t.Error("запасной путь должен идти напрямую")
	}
	if !slices.ContainsFunc(toObjs(Path(cfg, "dns", "rules")), func(r M) bool { return hasDomain(r, "relay.example") && Str(r["server"]) == "dns-local" }) {
		t.Error("нет DNS для запасного пути")
	}
	if Path(cfg, "route", "find_process") != true {
		t.Error("без имени программы правило не сработает")
	}
}

// Без Telegram и в старом режиме ничего не меняется.
func TestTelegramOff(t *testing.T) {
	gen := func(in GenInput) string {
		res, err := GenerateSingboxConfig(in)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(res.Config)
		return string(b)
	}
	if s := gen(strictInput(func(*GenInput) {})); strings.Contains(s, Tags["tgws"]) {
		t.Error("мост в конфигурации, где его не просили")
	}
}

// Защита от утечек важнее: защищённый Telegram не уйдёт в мост мимо VPN.
func TestTelegramGuard(t *testing.T) {
	for _, off := range []bool{false, true} {
		res, err := GenerateSingboxConfig(strictInput(func(in *GenInput) {
			withTelegram(in)
			in.MainOff = off
			in.Guard = M{"apps": L{"telegram.exe"}, "entries": L{}}
		}))
		if err != nil {
			t.Fatal(err)
		}
		ws := ruleIndex(res.Config, func(r M) bool { return Str(r["outbound"]) == Tags["tgws"] })
		guard := ruleIndex(res.Config, func(r M) bool {
			b, _ := json.Marshal(r)
			return strings.Contains(strings.ToLower(string(b)), `telegram`) && (Str(r["action"]) == "reject" || Str(r["outbound"]) == Tags["proxy"])
		})
		if ws < 0 || guard < 0 || guard > ws {
			t.Errorf("VPN выключен=%v: защита %d, мост %d", off, guard, ws)
		}
	}
}
