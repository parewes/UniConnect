package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Стратегии сборки zapret из репозитория разбираются, все переменные .bat подставляются.
func TestZapretPlans(t *testing.T) {
	dir, _ := filepath.Abs("../../zapret")
	if !zIsBundle(dir) {
		t.Skip("нет сборки zapret в репозитории")
	}
	list := objs(zStrategies(dir))
	if len(list) < 5 {
		t.Fatalf("стратегий: %d", len(list))
	}
	if Str(list[0]["id"]) != "general" {
		t.Errorf("первой должна идти general, а не %v", list[0]["id"])
	}
	cfg := normalizeZapret(M{"game": "all"})
	lists := t.TempDir()
	for _, s := range list {
		p, err := zBuildPlan(dir, lists, cfg, Str(s["id"]))
		if err != nil {
			t.Fatalf("%v: %v", s["id"], err)
		}
		joined := strings.Join(p.args, " ")
		if strings.Contains(joined, "%") || !strings.Contains(joined, lists) {
			t.Errorf("%v: аргументы не подставлены: %.200s", s["id"], joined)
		}
	}
	bl := zLoadBundleLists(dir)
	d, _, ips, _ := zWriteLists(lists, cfg, zActiveApps(cfg, bl), bl)
	if d == 0 || ips == 0 {
		t.Errorf("списки пустые: доменов %d, IP %d", d, ips)
	}
	if b, _ := os.ReadFile(filepath.Join(lists, "list-general.txt")); !strings.Contains(string(b), "discord.com") {
		t.Error("Discord (готовое приложение по умолчанию) не попал в список")
	}
}

func TestZapretNormalize(t *testing.T) {
	z := normalizeZapret(M{"domains": "https://Example.com/path, bad, *.foo.org", "ips": L{"1.2.3.4/24", "999.1.1.1", "::1"}, "tcpRange": "80,443-500", "udpRange": "0-5"})
	if got := StrList(z["domains"]); strings.Join(got, ",") != "example.com,foo.org" {
		t.Errorf("домены: %v", got)
	}
	if got := StrList(z["ips"]); strings.Join(got, ",") != "1.2.3.4/24,::1" {
		t.Errorf("IP: %v", got)
	}
	if z["tcpRange"] != "80,443-500" || z["udpRange"] != "1024-65535" {
		t.Errorf("порты: %v %v", z["tcpRange"], z["udpRange"])
	}
}

func TestZapretAuto(t *testing.T) {
	cfg := normalizeZapret(M{"presets": M{"discord": true, "youtube": true}, "custom": L{M{"exe": "game.exe", "domains": L{"play.example.org", "cdn.example.org", "x.example.org"}}},
		"strategy": "ALT2", "nets": M{"n1": M{"strategy": "ALT5", "label": "Wi-Fi"}, "bad": M{}}, "wins": M{"ALT9": 5, "ALT": 2, "zzz": -1}})
	if cfg["auto"] != true {
		t.Fatal("auto must default to on")
	}
	tg := zAppTargets(cfg)
	if len(tg) != 8 || tg[0].url != "https://discord.com" || tg[7].url != "https://cdn.example.org" {
		t.Fatalf("targets: %v", tg)
	}
	list := []M{{"id": "general"}, {"id": "ALT"}, {"id": "ALT2"}, {"id": "ALT5"}, {"id": "ALT9"}}
	got := strings.Join(zCandidates(cfg, list, "n1"), ",")
	if got != "ALT5,ALT2,ALT9,ALT,general" {
		t.Fatalf("order: %s", got)
	}
	if Path(cfg, "nets", "bad") != nil || Path(cfg, "wins", "zzz") != nil {
		t.Fatal("junk kept")
	}
	if zAppsSig(cfg) == "" {
		t.Fatal("sig")
	}
}
