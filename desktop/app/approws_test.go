package app

import (
	"slices"
	"strings"
	"testing"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// где лежит программа: «набор → цель» и правила по имени файла
func whereIs(b *Backend, key string) string {
	set := b.settings()
	x, out := Obj(set["setExtras"]), []string{}
	for _, id := range sortedKeys(x) {
		for _, m := range objs(Obj(x[id])["members"]) {
			if Str(m["key"]) == key {
				out = append(out, SetName(id, x)+" → "+Str(Obj(set["serviceSets"])[id]))
			}
		}
	}
	for _, a := range objs(b.state["apps"]) {
		if "exe:"+strings.ToLower(Str(a["exe"])) == key {
			out = append(out, "правило "+Str(a["mode"])+" "+Str(a["server"]))
		}
	}
	return strings.Join(out, "; ")
}

// Кнопки строки: каждая оставляет у программы ровно один маршрут, в том числе когда раньше было правило по имени файла.
func TestAppRowButtons(t *testing.T) {
	b := testBackend(t, M{"servers": L{M{"id": "s1", "name": "Финляндия"}}})
	g := &appGroup{key: "family:discord", name: "Discord", family: "discord", sure: true, products: []*appProduct{
		{key: `dir:c:\d\discord`, name: "Discord", main: `C:\D\Discord\Discord.exe`, roots: []string{`C:\D\Discord`}, exes: []string{"Discord.exe"}}}}
	old := nameMember("DiscordPTB.exe", "") // перенесено из прежних «Приложений»: одно из имён того же семейства
	other := nameMember("game.exe", "")
	if _, err := b.assignAll([]assignment{{old, []string{"exe:discordptb.exe"}, nil}, {other, []string{"exe:game.exe"}, nil}}, "proxy"); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct{ to, group, byName string }{
		{"direct", "Мои программы напрямую → direct", ""},
		{"s1", "Мои программы: Финляндия → s1", ""},
		{"only-proxy", "", "правило proxy "},
		{"proto:hy2", "", "правило vpn proto:hy2"},
		{"only-proxy:s1", "", "правило proxy s1"},
		{"proxy", "Мои программы через VPN → proxy", ""},
		{"", "", ""},
	} {
		if _, err := b.assign(nil, g, step.to); err != nil {
			t.Fatalf("%q: %v", step.to, err)
		}
		if got := whereIs(b, "family:discord"); got != step.group {
			t.Errorf("%q: %q, а должно быть %q", step.to, got, step.group)
		}
		if got := whereIs(b, "exe:discord.exe"); got != step.byName {
			t.Errorf("%q: правило %q, а должно быть %q", step.to, got, step.byName)
		}
		if got := whereIs(b, "exe:discordptb.exe"); got != "" {
			t.Errorf("%q: прежняя запись спорит с новой: %s", step.to, got)
		}
	}
	if got := whereIs(b, "exe:game.exe"); got != "Мои программы через VPN → proxy" {
		t.Errorf("задета чужая программа: %q", got)
	}
	nameless := &appGroup{key: "store:x", name: "Без имени", sure: true, products: []*appProduct{{key: "store:x", store: "X.App_123"}}}
	if _, err := b.assign(nil, nameless, onlyProxy); err == nil || !strings.Contains(err.Error(), "Запустите её") {
		t.Errorf("имя файла неизвестно, а правило принято: %v", err)
	}
}

// Служебного набора на странице наборов не видно, поэтому ответ «почему такой маршрут» ведёт в «Приложения».
func TestWhyAppRow(t *testing.T) {
	b := testBackend(t, nil)
	r, err := b.assign(nameMember("a.exe", ""), nil, "direct")
	if err != nil {
		t.Fatal(err)
	}
	if got := b.whyText(WhySet+":"+Str(r["set"])+"/app", ""); got != "Маршрут этой программы выбран в «Приложениях»" {
		t.Error(got)
	}
	if got := b.whyText(WhySet+":claude/app", ""); got != "Набор «Claude / Anthropic»: программа из набора" {
		t.Error(got)
	}
}

// Программа остаётся в том же наборе «Мои программы …» — набор не создаётся заново и не теряет защиту.
func TestQuickSetKeepsGuard(t *testing.T) {
	b := testBackend(t, nil)
	m := nameMember("a.exe", "")
	r, err := b.assign(m, nil, "proxy")
	if err != nil {
		t.Fatal(err)
	}
	id := Str(r["set"])
	_ = b.SetSettings(M{"guard": M{"on": true, "sets": L{id}}})
	if r, _ = b.assign(m, nil, "proxy"); Str(r["set"]) != id || !slices.Contains(StrList(Path(b.settings(), "guard", "sets")), id) {
		t.Errorf("набор другой: %v, было %s", r, id)
	}
}

func TestStrayApps(t *testing.T) {
	b := testBackend(t, nil)
	n, err := b.AddFiles([]string{"putty", `"D:\Нет такой\ssh.exe"`, "", "a|b.exe", "putty.exe"}, "direct")
	if err != nil || n != 2 {
		t.Fatalf("добавлено %d: %v", n, err)
	}
	b.SetApps(L{M{"exe": "old.exe", "mode": "proxy"}, M{"exe": "Tool.exe", "mode": "proxy"}})
	groups := []*appGroup{{key: `dir:c:\tool`, name: "Tool", sure: true, products: []*appProduct{{key: `dir:c:\tool`, main: `C:\Tool\tool.exe`, exes: []string{"tool.exe"}}}}}
	set := b.settings()
	rows := strayApps(groups, Obj(set["setExtras"]), objs(b.state["apps"]), b.router(set, objs(b.state["apps"]), nil, nil))
	got := map[string]string{}
	for _, x := range rows {
		if !Truthy(x["manual"]) || !Truthy(x["stray"]) {
			t.Errorf("%v: не отмечена", x["key"])
		}
		got[Str(x["key"])] = Str(Obj(Arr(x["routes"])[0])["to"])
	}
	if want := map[string]string{"exe:putty.exe": "direct", "exe:ssh.exe": "direct", "exe:old.exe": "proxy"}; !jsonEqual(got, want) {
		t.Fatalf("строки: %v", got)
	}
	// строка-папка меняется целиком
	if _, err := b.MoveApps([]string{"exe:putty.exe", "exe:ssh.exe", "exe:old.exe"}, "block"); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"exe:putty.exe", "exe:ssh.exe", "exe:old.exe"} {
		if w := whereIs(b, k); w != "Мои программы без интернета → block" {
			t.Errorf("%s: %q", k, w)
		}
	}
	if _, err := b.MoveApps([]string{"exe:нет.exe"}, "direct"); err == nil {
		t.Error("неизвестная запись принята")
	}
	// «Очистить»: программы по правилам, состав своего набора остаётся
	r, _ := b.CreateSet(M{"name": "Работа", "target": "proxy"})
	if _, err := b.MoveApps([]string{"exe:putty.exe"}, Str(r["id"])); err != nil {
		t.Fatal(err)
	}
	if err := b.ClearApps(); err != nil {
		t.Fatal(err)
	}
	if a, c := whereIs(b, "exe:putty.exe"), whereIs(b, "exe:ssh.exe"); a != "Работа → proxy" || c != "" || len(Arr(b.state["apps"])) != 0 {
		t.Errorf("после очистки: %q, %q, правил %d", a, c, len(Arr(b.state["apps"])))
	}
}

func TestCatalogNames(t *testing.T) {
	d := testBackend(t, nil).disc
	d.learn([]installedApp{
		{name: "PSFTP", exe: `C:\Program Files\PuTTY\psftp.exe`, source: "Меню «Пуск»"},
		{name: "PuTTY", exe: `C:\Program Files\PuTTY\putty.exe`, source: "Меню «Пуск»"},
		{name: "PuTTYgen", exe: `C:\Program Files\PuTTY\puttygen.exe`, source: "Меню «Пуск»"},
	})
	if a := d.all(); len(a) != 1 || a[0].name != "PuTTY" || a[0].main != `C:\Program Files\PuTTY\putty.exe` {
		t.Errorf("имя папки с несколькими ярлыками: %+v", a[0])
	}
	if !steamTool("Blender") || !steamTool("OBS Studio") || steamTool("Counter-Strike 2") {
		t.Error("программы и игры Steam перепутаны")
	}
}
