package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// testBackend — состояние в памяти и временной папке: сеть, реестр и ядро не трогаются.
func testBackend(t *testing.T, state M) *Backend {
	t.Helper()
	dir := t.TempDir()
	b := New(dir, filepath.Join(dir, "runtime"), dir, func(string, any) {})
	st := M{"servers": L{}, "subscriptions": L{}, "apps": L{}, "profiles": L{}, "settings": defaultSettings(), "profile": DefaultProfile(), "zapret": normalizeZapret(nil)}
	b.state = Merge(st, state)
	return b
}

func TestProxyRestore(t *testing.T) {
	const ours, bypass = "127.0.0.1:10809", "localhost;<local>"
	user := M{"enable": true, "server": "proxy.corp:3128", "override": "*.corp;<local>"}
	next, keep := planTake(user, nil, nil, false, ours, bypass)
	if Str(next["server"]) != ours || !Truthy(next["enable"]) || Str(next["override"]) != "*.corp;localhost;<local>" {
		t.Fatalf("включение: %v", next)
	}
	set := M{"server": ours}
	// повторное включение (переподключение) не принимает свой же прокси за пользовательский
	if _, again := planTake(next, keep, set, true, "127.0.0.1:10810", bypass); Str(again["server"]) != "proxy.corp:3128" {
		t.Fatalf("после переподключения забыт прокси пользователя: %v", again)
	}
	if back := planDrop(next, keep, set); !Truthy(back["enable"]) || Str(back["server"]) != "proxy.corp:3128" || Str(back["override"]) != "*.corp;<local>" {
		t.Fatalf("возврат: %v", back)
	}
	// прокси сменила другая программа: не трогаем
	if back := planDrop(M{"enable": true, "server": "127.0.0.1:7890"}, keep, set); back != nil {
		t.Fatalf("чужой прокси затёрт: %v", back)
	}
	// пользователь сам выключил прокси во время работы: прежний не включаем
	if back := planDrop(M{"enable": false, "server": ours}, keep, set); Truthy(back["enable"]) {
		t.Fatalf("прокси включён против воли пользователя: %v", back)
	}
	// прокси не было вовсе: значения удаляются, а не остаются нашими
	_, none := planTake(M{"enable": false, "server": nil, "override": nil}, nil, nil, false, ours, bypass)
	if back := planDrop(next, none, set); Truthy(back["enable"]) || back["server"] != nil || back["override"] != nil {
		t.Fatalf("после отключения остались следы: %v", back)
	}
	// след прошлого аварийного запуска на том же порту — не прокси пользователя
	if _, k := planTake(M{"enable": true, "server": ours}, nil, nil, false, ours, bypass); Truthy(k["enable"]) {
		t.Fatalf("свой след принят за прокси пользователя: %v", k)
	}
	// запись старой версии (адрес не сохранялся): чужой адрес не трогаем, локальный выключаем
	if planDrop(user, nil, nil) != nil || Truthy(planDrop(M{"enable": true, "server": ours}, nil, nil)["enable"]) {
		t.Fatal("переход со старой версии")
	}
}

// Полный круг через Backend: включение, сбой, следующий запуск.
func TestProxyCrashRecovery(t *testing.T) {
	if !isWindows {
		t.Skip("только Windows")
	}
	reg := M{"enable": true, "server": "corp:1", "override": nil, "pac": nil}
	saved := winProxy
	defer func() { winProxy = saved }()
	winProxy = proxyIO{read: func() (M, error) { return Merge(reg), nil }, write: func(m M) error { reg = Merge(reg, m); return nil }}
	b := testBackend(t, nil)
	if _, err := b.takeProxy(10809, 10808); err != nil || Str(reg["server"]) != "127.0.0.1:10809" {
		t.Fatal(err, reg)
	}
	b2 := testBackend(t, nil) // программу убили: новое состояние читается с диска
	b2.state = Merge(b2.state, loadJSON(b.file()))
	b2.dropProxy()
	if Str(reg["server"]) != "corp:1" || !Truthy(reg["enable"]) || reg["override"] != nil {
		t.Fatalf("прокси пользователя не вернулся: %v", reg)
	}
	b2.dropProxy() // повторно — ничего не меняет
	if Str(reg["server"]) != "corp:1" {
		t.Fatal("повторное снятие испортило настройки")
	}
}

func server(id, sub, name, addr string) M {
	return M{"id": id, "subId": sub, "name": name, "protocol": "vless", "address": addr, "port": 443}
}

func TestHealRefs(t *testing.T) {
	b := testBackend(t, M{"servers": L{server("old", "s1", "Германия", "de.test"), server("x", "s2", "Германия", "other.test")},
		"apps": L{M{"exe": "game.exe", "mode": "vpn", "server": "old"}}})
	b.settings()["serviceSets"] = M{"youtube": "old", "roblox": "old"}
	b.healRefs()
	// сервер пропал из подписки: выбор остаётся и виден как потерянный
	b.state["servers"] = L{server("x", "s2", "Германия", "other.test"), server("y", "s2", "Германия", "third.test")}
	b.healRefs()
	if Str(Obj(b.settings()["serviceSets"])["youtube"]) != "old" {
		t.Fatal("выбор набора потерян")
	}
	if lost := b.lostTargets(); Str(lost["set:youtube"]) != "Германия" || Str(lost["app:game.exe"]) != "Германия" {
		t.Fatalf("потерянные маршруты: %v", lost)
	}
	// вернулся с другим id и именем: маршруты находят его по адресу
	b.state["servers"] = append(Arr(b.state["servers"]), server("new", "s1", "Германия | 80 ГБ", "de.test"))
	b.healRefs()
	if got := Str(Obj(b.settings()["serviceSets"])["roblox"]); got != "new" {
		t.Fatalf("набор не нашёл сервер: %q", got)
	}
	if got := Str(objs(b.state["apps"])[0]["server"]); got != "new" {
		t.Fatalf("программа не нашла сервер: %q", got)
	}
	if len(b.lostTargets()) != 0 {
		t.Fatalf("остались потерянные: %v", b.lostTargets())
	}
}

func TestChangedRoutes(t *testing.T) {
	if d, ok := changedTargets("set:", M{"a": "s1", "b": "proxy"}, M{"a": "s2", "b": "proxy"}); !ok || len(d) != 1 || d["set:a"] != "s2" {
		t.Fatal(d, ok)
	}
	for _, x := range [][2]M{{{"a": "s1"}, {}}, {{"a": "s1"}, {"a": "direct"}}, {{}, {"a": "s1"}}, {{"a": "block"}, {"a": "s1"}}} {
		if _, ok := changedTargets("set:", x[0], x[1]); ok {
			t.Errorf("%v → %v нельзя переключить без нового конфига", x[0], x[1])
		}
	}
	app := func(mode, srv string) []M { return []M{{"exe": "A.exe", "mode": mode, "server": srv}} }
	if d, ok := changedApps(app("vpn", "s1"), app("vpn", "")); !ok || d["app:a.exe"] != "vpn" {
		t.Fatal(d, ok)
	}
	if _, ok := changedApps(app("vpn", "s1"), app("direct", "")); ok {
		t.Fatal("смена режима требует нового конфига")
	}
}

func TestNormalizeSets(t *testing.T) {
	got := normalizeSets(M{"ads": "proxy", "youtube": "srv", "roblox": "", "новый-набор": "direct"})
	if Str(got["ads"]) != "block" || Str(got["youtube"]) != "srv" || got["roblox"] != nil || Str(got["новый-набор"]) != "direct" {
		t.Fatal(got)
	}
	ex, errs := normalizeSetExtras(M{"youtube": M{"domains": L{"ok.example", ".ru"}, "apps": L{"a.exe", `C:\x.exe`}}, "нет": M{"domains": L{"x.test"}}})
	if len(errs) != 1 || len(ex) != 1 || strings.Join(StrList(Path(ex, "youtube", "domains")), ",") != "ok.example" || strings.Join(StrList(Path(ex, "youtube", "apps")), ",") != "a.exe" {
		t.Fatal(ex, errs)
	}
}

// Конфиг со всеми новыми правилами принимает настоящее ядро. Сеть не нужна: uniconnect-core check ничего не запускает.
// Запуск: UNICONNECT_CORE=<путь к uniconnect-core.exe> go test ./app -run StrictCore
func TestStrictCoreCheck(t *testing.T) {
	bin := os.Getenv("UNICONNECT_CORE")
	if bin == "" {
		t.Skip("не задан UNICONNECT_CORE")
	}
	ss := func(id, ip string) M {
		return M{"id": id, "name": "Сервер " + id, "protocol": "shadowsocks", "address": ip, "port": 8388, "method": "aes-128-gcm", "password": "x"}
	}
	servers := []M{ss("a", "192.0.2.1"), ss("b", "192.0.2.2"), ss("c", "192.0.2.3")}
	groups := []groupInfo{{g: M{"id": "g1", "name": "Авто", "autoGroup": M{"members": L{"a", "c"}, "tolerance": 100}}, members: []M{servers[0], servers[2]}}}
	chosen := M{"youtube": "g1", "roblox": "нет-такого", "discord": "proxy", "ads": "block", "steam": "direct", "ai-all": "g1", "claude": "proxy", "gemini": "direct"}
	for id := range RuleSets { // включены все наборы: ядро должно принять каждую их запись
		if chosen[id] == nil {
			chosen[id] = "c"
		}
	}
	for _, mode := range []string{"rules", "global"} {
		for _, mainOff := range []bool{false, true} {
			p := DefaultProfile()
			p["serverBindings"] = L{M{"match": L{"mail.example.com", "203.0.113.0/24"}, "server": "c"}, M{"match": L{"x.example"}, "server": "block"}, M{"match": L{"y.example"}, "server": "g1"}}
			p["rules"] = M{"direct": M{"domains": L{"domain:d.test"}, "ips": L{}}, "proxy": M{"domains": L{"p.test"}, "ips": L{"198.51.100.0/24"}}, "block": M{"domains": L{}, "ips": L{}}}
			in := GenInput{Strict: true, Uni: true, RouteSwitch: mode == "rules", MainOff: mainOff, Profile: p, Servers: servers, SelectedServerID: "a", ServiceVia: "b",
				Groups:            []M{{"id": "g1", "name": "Авто", "members": L{"a", "c"}}},
				Apps:              []M{{"exe": "chrome.exe", "mode": "vpn", "serverId": "c"}, {"exe": "bank.exe", "mode": "direct"}, {"exe": "old.exe", "mode": "proxy"}},
				ServiceSets:       WithExtras(ActiveRuleSets(chosen), M{"youtube": M{"domains": L{"img*.example.com", "пример.рф"}}}),
				AvailableRuleSets: map[string]bool{},
				// маршруты к адаптеру ядро ставит только в Windows: в Linux они принадлежат системе или прошивке, и ядро об этом говорит
				Settings: M{"mode": mode, "tun": M{"enabled": runtime.GOOS == "windows", "name": "tun_test"}, "blockQuic": true, "launcherDirect": true, "antiCheatDirect": true, "remoteDirect": true, "bypassMesh": true,
					"systemProxy": M{"enabled": true, "socksPort": 28001, "httpPort": 28002, "listen": "127.0.0.1"}, "sniffing": M{"enabled": true},
					"forceDirect": M{"domains": L{"discord.com"}, "ips": L{"198.51.100.0/24"}}, "api": M{"port": 28003, "secret": "s"}, "probe": M{"port": 28004}},
				RoutesOff: []string{"set:discord"},
				Guard:     M{"apps": L{"guard.exe", "bank.exe"}, "entries": L{"domain:guard.test", "203.0.113.0/24"}},
				Telegram:  &TelegramWS{Port: 28005, Exes: []string{"Telegram.exe"}, Nets: tgNets(), Domains: tgDomains}}
			gen, err := GenerateSingboxConfig(in)
			if err != nil {
				t.Fatal(err)
			}
			if in.RouteSwitch {
				mainSwitchConfig(gen.Config, mainOff)
			} else {
				keepModes(gen.Config)
			}
			h := selectionConfig(gen.Config, gen.ServerTags, groups, nil, "a", "", true, "b", true, true, []string{"a", "b", "c"}, false, mode == "rules")
			if in.RouteSwitch && h.routeTo("g1") != "grp-g1" {
				t.Errorf("группа недоступна для переключения: %v", h.tags)
			}
			file := filepath.Join(t.TempDir(), "c.json")
			data, _ := json.MarshalIndent(gen.Config, "", "  ")
			_ = os.WriteFile(file, data, 0o644)
			c := &Core{Dir: filepath.Dir(file)}
			if err := c.Test(file); err != nil {
				t.Errorf("mode=%s mainOff=%v: %v", mode, mainOff, err)
				if keep := os.Getenv("KEEP_CONFIG"); keep != "" {
					_ = os.WriteFile(keep, data, 0o644)
				}
			}
		}
	}
}
