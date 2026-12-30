package app

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	. "github.com/parewes/UniConnect/desktop/logic"
)

func oldState() M {
	return M{
		"servers": L{M{"id": "s1", "name": "Финляндия"}},
		"apps": L{M{"exe": "game.exe", "mode": "direct"}, M{"exe": "Bank.exe", "mode": "direct", "path": `C:\Bank\Bank.exe`}, M{"exe": "work.exe", "mode": "vpn"}, M{"exe": "film.exe", "mode": "vpn", "server": "s1"},
			M{"exe": "old.exe", "mode": "vpn"}, M{"exe": "sock.exe", "mode": "proxy"}, M{"exe": "fast.exe", "mode": "vpn", "server": "proto:hysteria2"}},
		"profile": M{"name": "Стандартный", "serverBindings": L{M{"match": L{"mail.example.com", "203.0.113.0/24"}, "server": "s1"}, M{"match": L{"news.example"}, "server": "direct"}, M{"match": L{".ru"}, "server": "direct"}}},
		"settings": M{"routesOff": L{"app:old.exe", "set:youtube"}, "serviceSets": M{"youtube": "s1", "claude": "proxy"}, "setExtras": M{"claude": M{"domains": L{"mcp.example"}}},
			"guard": M{"on": true, "apps": L{M{"exe": "secret.exe", "path": `C:\S\secret.exe`, "name": "Секрет"}}, "sets": L{"claude"}, "domains": L{"private.example", ".ru"}}},
	}
}

// Перенос прежних правил: ничего не потеряно, каждое действует так же, повторный запуск ничего не меняет.
func TestMigrateSets(t *testing.T) {
	st := oldState()
	name := func(string) string { return "Финляндия" }
	if n := migrateSets(st, name); n != 9 {
		t.Errorf("перенесено %d", n)
	}
	set := Obj(st["settings"])
	extras, sets := Obj(set["setExtras"]), Obj(set["serviceSets"])
	found := map[string]string{} // программа или домен → цель, выключенные помечены
	for _, id := range MySets(extras) {
		x, to := Obj(extras[id]), Str(sets[id])
		if slices.Contains(StrList(set["routesOff"]), "set:"+id) {
			to += " выключено"
		}
		for _, m := range objs(x["members"]) {
			found[strings.Join(StrList(m["exes"]), ",")] = to
		}
		for _, d := range StrList(x["domains"]) {
			found[d] = to
		}
	}
	for k, want := range map[string]string{"game.exe": "direct", "Bank.exe": "direct", "work.exe": "proxy", "film.exe": "s1", "old.exe": "proxy выключено", "mail.example.com": "s1", "203.0.113.0/24": "s1", "news.example": "direct", "secret.exe": "", "private.example": ""} {
		if got, ok := found[k]; !ok || got != want {
			t.Errorf("%s: %q (есть: %v), а было %q", k, got, ok, want)
		}
	}
	var left []string
	for _, a := range objs(st["apps"]) {
		left = append(left, Str(a["exe"]))
	}
	if !slices.Equal(left, []string{"sock.exe", "fast.exe"}) { // у набора нет цели «прокси» и «по протоколу»
		t.Errorf("остались отдельными правилами: %v", left)
	}
	if b := Arr(Path(st, "profile", "serverBindings")); len(b) != 1 || !strings.Contains(jsonStr(b), ".ru") {
		t.Errorf("правило на целую зону: %v", b)
	}
	g := Obj(set["guard"])
	if ids := StrList(g["sets"]); len(ids) != 2 || ids[0] != "claude" || !IsMySet(ids[1]) || len(Arr(g["apps"])) != 0 || !slices.Equal(StrList(g["domains"]), []string{".ru"}) {
		t.Errorf("защита: %v", g)
	}
	if !slices.Contains(StrList(set["routesOff"]), "set:youtube") || slices.Contains(StrList(set["routesOff"]), "app:old.exe") {
		t.Errorf("выключенные маршруты: %v", set["routesOff"])
	}
	if !jsonEqual(Obj(st["beforeSets"])["apps"], oldState()["apps"]) {
		t.Error("прежние записи не сохранены")
	}
	again := jsonStr(st)
	if migrateSets(st, name) != 0 || jsonStr(st) != again {
		t.Error("второй запуск изменил наборы")
	}
	// хранится то же, что проходит проверку настроек
	delete(extras, "claude") // у набора каталога настройки дописывают пустые поля
	if kept, errs := normalizeSetExtras(extras); len(errs) > 0 || !jsonEqual(kept, extras) {
		t.Errorf("настройки не принимают перенесённое: %v\n%s\n%s", errs, jsonStr(kept), jsonStr(extras))
	}
	// правило по имени файла действует как раньше: где бы файл ни лежал
	b := testBackend(t, nil)
	r := b.router(set, objs(st["apps"]), nil, nil)
	for path, want := range map[string]string{`D:\x\game.exe`: "direct", `E:\Other\Bank.exe`: "direct", `C:\w\WORK.EXE`: "proxy", `C:\f\film.exe`: "s1", `C:\o\old.exe`: "rules", `C:\s\sock.exe`: "proxy"} {
		if got := Str(r(path, exeBase(path))["to"]); got != want {
			t.Errorf("%s: %s, а было %s", path, got, want)
		}
	}
}

func TestAssign(t *testing.T) {
	b := testBackend(t, M{"servers": L{M{"id": "s1", "name": "Финляндия"}}, "apps": L{M{"exe": "tool.exe", "mode": "direct"}}})
	m := M{"key": `dir:c:\tools\tool`, "name": "Tool", "roots": L{`C:\Tools\Tool`}, "exes": L{"tool.exe"}}
	in := func() string {
		x := Obj(b.settings()["setExtras"])
		for _, id := range sortedKeys(x) {
			if len(Arr(Obj(x[id])["members"])) > 0 {
				return SetName(id, x) + " → " + Str(Obj(b.settings()["serviceSets"])[id])
			}
		}
		return ""
	}
	for _, step := range []struct{ to, want string }{{"direct", "Мои программы напрямую → direct"}, {"proxy", "Мои программы через VPN → proxy"}, {"s1", "Мои программы: Финляндия → s1"}, {"claude", "Claude / Anthropic → proxy"}, {"", ""}} {
		if _, err := b.assign(normalizeMember(m), nil, step.to); err != nil {
			t.Fatal(err)
		}
		got := in()
		if step.to == "claude" {
			if !strings.HasSuffix(got, "→ proxy") || !strings.Contains(got, "Claude") {
				t.Errorf("набор каталога: %s", got)
			}
		} else if got != step.want {
			t.Errorf("%q: %q, а должно быть %q", step.to, got, step.want)
		}
	}
	if n := len(MySets(Obj(b.settings()["setExtras"]))); n != 0 {
		t.Errorf("пустые «Мои программы» остались: %d", n)
	}
	if len(Arr(b.state["apps"])) != 0 {
		t.Error("прежнее правило по имени перебило бы набор")
	}
	if _, err := b.assign(normalizeMember(m), nil, "нет-такого"); err != nil { // незнакомый id — это сервер, который мог пропасть
		t.Error(err)
	}
	if normalizeMember(M{"key": "x", "roots": L{`C:\Program Files`, `C:\Windows\System32`, `C:\Users\me`}}) != nil {
		t.Error("общая папка принята в набор")
	}
	r, err := b.CreateSet(M{"name": "Работа", "target": "s1", "extras": M{"domains": L{"tracker.example"}}})
	if err != nil {
		t.Fatal(err)
	}
	id := Str(r["id"])
	if _, err := b.SetSetExtras(id, M{"domains": L{"tracker.example", ".com"}}); err == nil {
		t.Error("целая зона принята в набор")
	}
	_ = b.SetSettings(M{"guard": M{"on": true, "sets": L{id, "claude"}}})
	if err := b.RemoveSet(id); err != nil || KnownSet(id, Obj(b.settings()["setExtras"])) || slices.Contains(StrList(Path(b.settings(), "guard", "sets")), id) {
		t.Errorf("удалённый набор остался: %v", err)
	}
	if b.RemoveSet("claude") == nil {
		t.Error("набор каталога удалён")
	}
}

// Программы и адреса защищённых наборов закрывает брандмауэр, когда UniConnect не держит подключение; LAN и сам UniConnect — никогда.
func TestGuardSetFirewall(t *testing.T) {
	if !isWindows {
		t.Skip("только Windows")
	}
	dir := filepath.Join(t.TempDir(), "Vendor", "Safe App")
	_ = os.MkdirAll(dir, 0o755)
	for _, n := range []string{"safe.exe", "uniconnect.exe"} {
		_ = os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o644)
	}
	b := testBackend(t, nil)
	extras := M{"my-1": M{"name": "Защита", "domains": L{"198.51.100.0/24", "192.168.0.0/16", "site.example"}, "members": L{M{"key": "k", "name": "Safe", "files": L{filepath.Join(dir, "safe.exe"), filepath.Join(dir, "uniconnect.exe"), filepath.Join(dir, "gone.exe")}}}}}
	g := M{"on": true, "sets": L{"my-1"}}
	progs := b.guardSetPrograms(g, extras)
	if len(progs) != 1 || !strings.HasSuffix(progs[0], "safe.exe") {
		t.Errorf("программы: %v", progs)
	}
	if nets := guardNets(g, extras); !slices.Equal(nets, []string{"198.51.100.0/24"}) {
		t.Errorf("адреса: %v", nets)
	}
	if guardNets(M{"on": false, "sets": L{"my-1"}}, extras) != nil || b.guardSetPrograms(M{"on": false, "sets": L{"my-1"}}, extras) != nil {
		t.Error("защита выключена, а правила есть")
	}
}

// «Только защита»: все маршруты выключены, выбор человека не тронут.
func TestOnlyGuardRoutes(t *testing.T) {
	b := testBackend(t, M{"apps": L{M{"exe": "A.exe", "mode": "proxy"}}})
	b.settings()["serviceSets"], b.settings()["routesOff"] = M{"claude": "proxy", "ads": "block"}, L{"set:x"}
	b.onlyGuard.Store(true)
	got := b.routesOff()
	slices.Sort(got)
	if !slices.Equal(got, []string{"app:a.exe", "set:ads", "set:claude"}) || len(b.switchServiceSets(b.settings())) != 1 {
		t.Errorf("%v", got)
	}
	if b.wake(); !slices.Equal(b.routesOff(), []string{"set:x"}) {
		t.Error("после включения VPN маршруты не вернулись")
	}
}

func TestSetCatalog(t *testing.T) {
	cat := setCatalog(M{"my-1": M{"name": "Мой", "members": L{M{"name": "Tool"}}}})
	first := Obj(cat[0])
	if Str(first["id"]) != "mine" || Str(Obj(Arr(first["items"])[0])["name"]) != "Мой" || len(setCatalog(M{})) != len(cat)-1 {
		t.Errorf("%v", first)
	}
}

// То же, что TestSetPriorities, но отвечает настоящее ядро: команда explain читает конфиг и никуда не соединяется.
// Запуск: UNICONNECT_CORE=<путь> go test ./app -run CoreExplains
func TestCoreExplains(t *testing.T) {
	bin := os.Getenv("UNICONNECT_CORE")
	if bin == "" {
		t.Skip("не задан UNICONNECT_CORE")
	}
	extras := M{"my-1": M{"name": "Напрямую", "order": 1, "apps": L{"browser.exe"}, "members": L{M{"key": "d", "roots": L{`D:\Games\Some Game`}}}},
		"my-2": M{"name": "Не пускать", "order": 2, "domains": L{"bad.example"}}}
	p := DefaultProfile()
	p["rules"] = M{"direct": M{"domains": L{"domain:mine.example"}, "ips": L{}}, "proxy": M{"domains": L{}, "ips": L{}}, "block": M{"domains": L{}, "ips": L{}}}
	p["provided"] = L{M{"id": "p1", "rules": M{"direct": M{"domains": L{"domain:cinema.example"}, "ips": L{}}, "proxy": M{"domains": L{}, "ips": L{}}, "block": M{"domains": L{"domain:mine.example"}, "ips": L{}}}}}
	in := GenInput{Strict: true, Uni: true, RouteSwitch: true, Profile: p, SelectedServerID: "a", AvailableRuleSets: map[string]bool{}, Fake: []string{`c:\users\u\downloads\claude.exe`},
		Servers:     []M{{"id": "a", "name": "A", "protocol": "shadowsocks", "address": "192.0.2.1", "port": 8388, "method": "aes-128-gcm", "password": "x"}, {"id": "b", "name": "B", "protocol": "shadowsocks", "address": "192.0.2.2", "port": 8388, "method": "aes-128-gcm", "password": "x"}},
		ServiceSets: AllSets(M{"my-1": "direct", "my-2": "block", "claude": "b"}, extras), Guard: M{"apps": L{}, "paths": L{}, "entries": L{"domain:claude.ai"}},
		Settings: M{"mode": "rules", "tun": M{"enabled": false}, "systemProxy": M{"enabled": true, "socksPort": 28051, "httpPort": 28052, "listen": "127.0.0.1"}, "api": M{"port": 28053, "secret": "s"}, "blockQuic": true}}
	gen, err := GenerateSingboxConfig(in)
	if err != nil {
		t.Fatal(err)
	}
	mainSwitchConfig(gen.Config, true) // «Только отмеченное»
	dir := t.TempDir()
	file := filepath.Join(dir, "c.json")
	data, _ := json.Marshal(gen.Config)
	_ = os.WriteFile(file, data, 0o600)
	for _, x := range []struct{ what, domain, app, route, rule string }{
		{"браузер напрямую, обычный сайт", "news.example", `C:\B\browser.exe`, "direct", "set:my-1/app"},
		{"тот же браузер, claude.ai", "claude.ai", `C:\B\browser.exe`, "rt-set-claude", "set:claude/site"},
		{"тот же браузер, API", "api.anthropic.com", `C:\B\browser.exe`, "rt-set-claude", "set:claude/site"},
		{"папка игры", "news.example", `D:\Games\Some Game\x\new.exe`, "direct", "set:my-1/app"},
		{"блокировка", "www.bad.example", `C:\B\browser.exe`, "block", "block:my-2/site"},
		{"программа набора", "news.example", `C:\A\claude.exe`, "rt-set-claude", "set:claude/app"},
		{"чужой файл с её именем", "news.example", `C:\Users\u\Downloads\claude.exe`, "direct", ""},
		{"профиль важнее провайдера", "mine.example", `C:\x.exe`, "direct", "profile:direct"},
		{"профиль провайдера", "cinema.example", `C:\x.exe`, "direct", "provider:p1/direct"},
	} {
		out, err := exec.Command(bin, "explain", "-c", file, "-D", dir, "--domain", x.domain, "--app", x.app, "--protocol", "tls").CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", x.what, err, out)
		}
		s := string(out)
		if !strings.Contains(s, x.route) || !strings.Contains(s, x.rule) {
			t.Errorf("%s: нужно %s по правилу %q, ядро ответило:\n%s", x.what, x.route, x.rule, s)
		}
	}
}

// Резервная копия прежней версии: её правила тоже становятся наборами, а копия «до переноса» остаётся от первого раза.
func TestImportOldBackup(t *testing.T) {
	b := testBackend(t, nil)
	b.settings()["setsV"] = setsVersion
	if _, err := b.ImportSettings(M{"kind": "uniconnect-backup", "version": 1, "settings": M{"serviceSets": M{"claude": "proxy"}, "guard": M{"on": true, "sets": L{"claude"}}}, "apps": L{M{"exe": "game.exe", "mode": "direct"}, M{"exe": "p.exe", "mode": "proxy"}}}, M{}); err != nil {
		t.Fatal(err)
	}
	extras := Obj(b.settings()["setExtras"])
	ids := MySets(extras)
	if len(ids) != 1 || Str(Obj(b.settings()["serviceSets"])[ids[0]]) != "direct" || len(Arr(b.state["apps"])) != 1 {
		t.Errorf("наборы %v, отдельные правила %v", extras, b.state["apps"])
	}
	if !Truthy(Path(b.settings(), "guard", "on")) || Str(Obj(b.settings()["serviceSets"])["claude"]) != "proxy" {
		t.Errorf("защита и наборы из копии: %v", b.settings()["guard"])
	}
}

// То, что программа сохранила, она же и загружает: раньше пометка файла при экспорте и импорте была разной.
func TestBackupRoundTrip(t *testing.T) {
	a := testBackend(t, nil)
	m := normalizeMember(M{"key": `dir:c:\tools\t`, "name": "T", "roots": L{`C:\Tools\T`}})
	if _, err := a.assign(m, nil, "direct"); err != nil {
		t.Fatal(err)
	}
	_ = a.SetSettings(M{"guard": M{"on": true, "sets": L{"claude"}}})
	file, _ := json.Marshal(a.ExportSettings(M{}))
	b := testBackend(t, nil)
	b.settings()["setsV"] = setsVersion
	if _, err := b.ImportSettings(string(file), M{}); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"serviceSets", "setExtras", "guard"} {
		if !jsonEqual(a.settings()[k], b.settings()[k]) {
			t.Errorf("%s: %s, а было %s", k, jsonStr(b.settings()[k]), jsonStr(a.settings()[k]))
		}
	}
}
