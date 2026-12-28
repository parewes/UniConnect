package logic

import (
	"net/netip"
	"slices"
	"strings"
	"testing"
)

func antiCheatConfig(t *testing.T, edit func(*GenInput)) M {
	t.Helper()
	in := strictInput(func(in *GenInput) {
		in.Settings["antiCheatDirect"] = true
		in.ServiceSets = []M{{"id": "yt", "name": "YouTube", "target": "g1", "match": L{"domain:youtube.com", "203.0.113.0/24"}, "apps": L{"yt.exe"}}}
	})
	edit(&in)
	res, err := GenerateSingboxConfig(in)
	if err != nil {
		t.Fatal(err)
	}
	return res.Config
}

func directProc(cfg M, exe string) int {
	return ruleIndex(cfg, func(r M) bool { return hasProc(r, exe) && Str(r["outbound"]) == "direct" })
}

func pastTun(cfg M) []string {
	for _, ib := range Arr(cfg["inbounds"]) {
		if m := Obj(ib); Str(m["type"]) == "tun" {
			return StrList(m["route_exclude_address"])
		}
	}
	return nil
}

func TestAntiCheatDirect(t *testing.T) {
	cfg := antiCheatConfig(t, func(*GenInput) {})
	set := ruleIndex(cfg, func(r M) bool { return hasDomain(r, "youtube.com") })
	for _, exe := range []string{"valorant-win64-shipping.exe", "vgc.exe", "easyanticheat_eos.exe", "beservice.exe", "faceit.exe"} {
		if i := directProc(cfg, exe); i < 0 || i > set {
			t.Errorf("%s: правило %d, набор %d", exe, i, set)
		}
	}
	if directProc(cfg, "robloxplayerbeta.exe") >= 0 {
		t.Error("Roblox без обхода не откроется")
	}
	if !slices.ContainsFunc(Arr(Path(cfg, "dns", "rules")), func(r any) bool { return hasProc(Obj(r), "vgc.exe") && Str(Obj(r)["server"]) == "dns-local" }) {
		t.Error("DNS античита не местный")
	}
	if Path(cfg, "route", "find_process") != true {
		t.Error("ядро не ищет процессы")
	}
	if nets := pastTun(cfg); !slices.Contains(nets, "104.160.128.0/19") || !slices.Contains(nets, "192.168.0.0/16") {
		t.Errorf("мимо туннеля: %v", nets)
	}

	// выбор пользователя важнее; остальные игры остаются как были
	for name, edit := range map[string]func(*GenInput){
		"программы через VPN": func(in *GenInput) {
			in.Apps = []M{{"exe": "VALORANT.exe", "mode": "vpn"}, {"exe": "vgc.exe", "mode": "vpn"}}
		},
		"набор через VPN": func(in *GenInput) {
			in.ServiceSets = append(in.ServiceSets, M{"id": "riot", "name": "Riot", "target": "c", "match": L{"domain:riotgames.com"}, "apps": L{"VALORANT.exe", "vgc.exe"}})
		},
		"защита от утечек": func(in *GenInput) { in.Guard = M{"apps": L{"VALORANT.exe", "vgc.exe"}, "entries": L{}} },
	} {
		cfg := antiCheatConfig(t, edit)
		for _, exe := range []string{"valorant.exe", "vgc.exe"} {
			if directProc(cfg, exe) >= 0 {
				t.Errorf("%s: %s идёт напрямую", name, exe)
			}
		}
		if slices.Contains(pastTun(cfg), "104.160.128.0/19") {
			t.Errorf("%s: сети Riot идут мимо туннеля", name)
		}
		if directProc(cfg, "beservice.exe") < 0 {
			t.Errorf("%s: задело BattlEye", name)
		}
	}
	nets := pastTun(antiCheatConfig(t, func(in *GenInput) {
		in.Profile["serverBindings"] = L{M{"match": L{"185.40.64.7"}, "server": "c"}}
	}))
	if slices.Contains(nets, "185.40.64.0/22") || !slices.Contains(nets, "104.160.128.0/19") {
		t.Errorf("правило для адреса: %v", nets)
	}
	if cfg := antiCheatConfig(t, func(in *GenInput) { in.Settings["antiCheatDirect"] = false }); directProc(cfg, "vgc.exe") >= 0 || slices.Contains(pastTun(cfg), "104.160.128.0/19") {
		t.Error("выключенная настройка действует")
	}
	v4 := pastTun(antiCheatConfig(t, func(in *GenInput) { in.Settings["ipType"] = "ipv4" }))
	if slices.ContainsFunc(v4, func(n string) bool { return strings.Contains(n, ":") }) {
		t.Error("адреса IPv6 у туннеля без IPv6")
	}
}

func TestAntiCheatLists(t *testing.T) {
	seen := map[string]bool{}
	for _, e := range slices.Concat(AntiCheatServices(), AntiCheatGames()) {
		k := strings.ToLower(e)
		if seen[k] || !strings.HasSuffix(k, ".exe") {
			t.Errorf("%q дважды или не программа", e)
		}
		seen[k] = true
	}
	for _, n := range AntiCheatNets() {
		if p, err := netip.ParsePrefix(n); err != nil || p != p.Masked() {
			t.Errorf("%s: %v", n, err)
		}
	}
	if !IsAntiCheat("VGC.exe") || IsAntiCheat("VALORANT.exe") || !IsAntiCheatGame("valorant.exe") || IsAntiCheatGame("chrome.exe") {
		t.Error("распознавание")
	}
}
