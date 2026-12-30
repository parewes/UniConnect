package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	. "github.com/parewes/UniConnect/desktop/logic"
)

func touch(t *testing.T, root string, files ...string) {
	t.Helper()
	for _, f := range files {
		p := filepath.Join(root, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func partsOf(g *appGroup) string {
	if g == nil {
		return "нет такой группы"
	}
	var out []string
	for _, p := range g.products {
		out = append(out, p.name)
	}
	return strings.Join(out, ", ")
}

func TestBrandNames(t *testing.T) {
	for in, want := range map[string][2]string{
		"NVIDIA Corporation":                     {"nvidia", "Nvidia"},
		"MICRO-STAR INTERNATIONAL CO., LTD.":     {"micro star international", "Micro-Star International"},
		"Anomaly Innovations, Inc https://a.ly/": {"anomaly innovations", "Anomaly Innovations"},
		"Valve Corp.":                            {"valve", "Valve"},
		"OpenAI OpCo, LLC":                       {"openai", "OpenAI"},
		"":                                       {"", ""},
	} {
		if k, n := brandKey(in), brandTitle(in); k != want[0] || n != want[1] {
			t.Errorf("%q: %q и %q", in, k, n)
		}
	}
	for _, x := range []struct {
		names []string
		want  string
	}{{[]string{"NVIDIA App", "NVIDIA Container", "NVIDIA Container"}, "NVIDIA"}, {[]string{"GameInput", "GameInput"}, "GameInput"}, {[]string{"Hex", "OpenCode"}, "Фирма"}, {[]string{"MSI Center", "MSI Afterburner", "RivaTuner"}, "MSI"}} {
		if got := groupName(x.names, "Фирма"); got != x.want {
			t.Errorf("%v: %q", x.names, got)
		}
	}
}

// Группы собираются из того, что установлено: по подписи издателя, папке издателя и имени папки программы.
func TestBrandGroups(t *testing.T) {
	if !isWindows {
		t.Skip("только Windows")
	}
	sign := map[string]string{}
	app := func(name, exe, signer, source string) installedApp {
		sign[exe] = signer
		return installedApp{name: name, exe: exe, source: source, game: source == "Steam"}
	}
	const pf, menu = `C:\Program Files\`, "Меню «Пуск»"
	d := newDiscovery()
	d.learn([]installedApp{
		app("NVIDIA App", pf+`NVIDIA Corporation\NVIDIA App\a.exe`, "NVIDIA Corporation", menu), app("NVIDIA Container", pf+`NVIDIA Corporation\NvContainer\b.exe`, "NVIDIA Corporation", menu),
		app("Hex", `C:\Users\me\AppData\Roaming\hex\hex.exe`, "Anomaly Innovations, Inc https://a.ly/", menu), app("OpenCode", `C:\Users\me\AppData\Local\Programs\ai.opencode.desktop\OpenCode.exe`, "Anomaly Innovations, Inc", menu),
		app("Старая часть", `C:\Users\me\AppData\Roaming\ai.opencode.desktop\cli\old.exe`, "", menu),                                                  // без подписи, но папка та же
		app("ApCent", pf+`Gigabyte\AppCenter\ap.exe`, "GIGA-BYTE TECHNOLOGY CO., LTD.", menu), app("RGB Fusion", pf+`Gigabyte\RGB\rgb.exe`, "", menu), // папка издателя в Program Files
		app("Чужая", pf+`Shelf\One\one.exe`, "Somebody Ltd", menu), app("Другая", pf+`Shelf\Two\two.exe`, "Another Ltd", menu), // общая полка разных издателей
		app("Visual Studio Code", pf+`Code\Code.exe`, "Microsoft Corporation", menu), app("Teams", pf+`Teams X\Teams.exe`, "Microsoft Corporation", menu), // у Microsoft одной подписи мало
		app("GameInput", pf+`GameInput One\x.exe`, "Microsoft Corporation", menu), app("GameInput", pf+`Xbox Service\y.exe`, "Microsoft Corporation", menu), // но одинаковые названия — одно и то же
		app("Google Chrome", pf+`Google\Chrome\Application\chrome.exe`, "Google LLC", menu), app("Google Drive", pf+`Drive File\drive.exe`, "Google LLC", menu), // браузер ни с кем не соединяется
		app("Steam", pf+`Steam\steam.exe`, "Valve Corp.", menu), app("SteamVR", `D:\Lib\steamapps\common\SteamVR\vr.exe`, "Valve Corp.", menu), // семья берёт программы своего издателя
		app("Counter-Strike 2", `D:\Lib\steamapps\common\cs\cs2.exe`, "Valve Corp.", "Steam"), // а игра остаётся своей строкой
	})
	groups := byKey(groupApps(nil, d, true, func(f string) string { return sign[f] }))
	for key, want := range map[string][2]string{
		"brand:nvidia":               {"NVIDIA", "NVIDIA App, NVIDIA Container"},
		"brand:anomaly innovations":  {"Anomaly Innovations", "Hex, OpenCode, Старая часть"},
		"brand:giga byte technology": {"Gigabyte", "ApCent, RGB Fusion"},
		"brand:microsoft:gameinput":  {"GameInput", "GameInput, GameInput"},
		"family:steam":               {"Steam", "Steam, SteamVR"},
		"family:chrome":              {"Google Chrome", "Google Chrome"},
	} {
		if g := groups[key]; g == nil || g.name != want[0] || partsOf(g) != want[1] {
			t.Errorf("%s: %s; ждали %s", key, partsOf(g), want[1])
		}
	}
	if len(groups) != 6+5+1 { // Чужая, Другая, Code, Teams, Drive и CS2 — сами по себе
		for k, g := range groups {
			t.Logf("%s: %s", k, partsOf(g))
		}
		t.Errorf("строк %d", len(groups))
	}
	if g := groups["brand:nvidia"]; !strings.Contains(strings.Join(g.proof, ""), "NVIDIA Corporation") || len(StrList(g.member()["roots"])) != 2 {
		t.Errorf("причина или состав: %q %v", g.proof, g.member())
	}
}

// Античит стоит вместе с игрой и идёт её маршрутом; один на две игры — у обеих; без игры не показывается.
func TestGuardWithGame(t *testing.T) {
	if !isWindows {
		t.Skip("только Windows")
	}
	const pf = `C:\Program Files\`
	learn := func(list ...installedApp) map[string]*appGroup {
		d := newDiscovery()
		d.learn(list)
		return byKey(groupApps(nil, d, true, noSigner))
	}
	faceit, guard := installedApp{name: "FACEIT", exe: `C:\Users\me\AppData\Local\FACEIT\FACEIT.exe`, source: "Меню «Пуск»"}, installedApp{name: "FACEIT AC", root: pf + `FACEIT AC`, exe: pf + `FACEIT AC\faceitclient.exe`, source: "Античит"}
	cs := installedApp{name: "Counter-Strike 2", root: `D:\steamapps\common\cs`, exe: `D:\steamapps\common\cs\cs2.exe`, source: "Steam", game: true}
	groups := learn(faceit, guard, cs)
	for key, want := range map[string]string{`dir:d:\steamapps\common\cs`: "Counter-Strike 2, FACEIT AC", `dir:c:\users\me\appdata\local\faceit`: "FACEIT, FACEIT AC"} {
		g := groups[key]
		if partsOf(g) != want || g == nil || !slices.Equal(g.guards, []string{"FACEIT AC"}) {
			t.Fatalf("%s: %s", key, partsOf(g))
		}
		if m := jsonStr(g.member()); !strings.Contains(m, `FACEIT AC`) {
			t.Errorf("античит не попал в правило игры: %s", m)
		}
		if hasFold(g.ownExes(), "faceitclient.exe") {
			t.Error("Zapret отметил бы античит")
		}
	}
	if p := groups[`dir:d:\steamapps\common\cs`].products[1]; !p.shared || groups[`dir:d:\steamapps\common\cs`].products[0].shared {
		t.Error("общий на две игры античит не помечен")
	}
	if len(groups) != 2 {
		t.Errorf("античит остался отдельной строкой: %d", len(groups))
	}
	if groups = learn(cs); len(groups[`dir:d:\steamapps\common\cs`].guards) != 0 {
		t.Error("FACEIT не установлен, а игра помечена")
	}
	if groups = learn(guard); len(groups) != 0 {
		t.Error("античит без игры показан в списке")
	}
}

// Античит находится в папке игры сам, где бы игра ни была куплена.
func TestGuardsOnDisk(t *testing.T) {
	root := t.TempDir()
	touch(t, root, `Eac/Game/Binaries/Win64/EasyAntiCheat/x.dll`, `Eac/Game/Content/Paks/battleye/no.txt`, `Be/BattlEye/BEService.exe`, `Hoyo/games/G/HoYoKProtect.sys`, `None/game.exe`)
	for dir, want := range map[string]string{"Eac": "eac", "Be": "battleye", "Hoyo": "hoyo", "None": ""} {
		if got := strings.Join(guardsIn(filepath.Join(root, dir), 5, 5000), ","); got != want {
			t.Errorf("%s: %q, а должно быть %q", dir, got, want)
		}
	}
	SetGuardedGames([]string{"MyGame.exe"})
	defer SetGuardedGames(nil)
	if !zPastZapret("mygame.EXE") || zPastZapret("other.exe") {
		t.Error("Zapret не знает о найденной игре с античитом")
	}
}

// В папке Steam лежат игры, в папке Epic Games — Fortnite: маршрут лаунчера их не касается.
func TestSharedFolder(t *testing.T) {
	if !isWindows {
		t.Skip("только Windows")
	}
	root := `C:\Program Files\Shop`
	inner := []string{`c:\program files\shop\steamapps\common\g`}
	if r, f := splitRoot(root, inner); len(r)+len(f) != 0 {
		t.Errorf("папки нет, а части нашлись: %v %v", r, f)
	}
	dir := t.TempDir()
	touch(t, dir, `shop.exe`, `uninstall.exe`, `bin/cef/web.exe`, `ui/skin.txt`, `steamapps/common/g/g.exe`, `launcher/l.exe`)
	r, f := splitRoot(dir, []string{strings.ToLower(filepath.Join(dir, `steamapps\common\g`))})
	for i := range r {
		r[i] = filepath.Base(r[i])
	}
	if !slices.Equal(f, []string{filepath.Join(dir, "shop.exe")}) || slices.Contains(r, "steamapps") || slices.Contains(r, "ui") {
		t.Errorf("части: %v, файлы: %v", r, f)
	}
	for in, want := range map[string]string{`C:\Users\me\AppData\Local\Roblox\Versions\version-52ce6b`: `C:\Users\me\AppData\Local\Roblox`, `C:\Program Files\App\1.2.3`: `C:\Program Files\App`, `C:\Program Files\7-Zip`: `C:\Program Files\7-Zip`} {
		if got := steadyRoot(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
	if !okRoot(`C:\Program Files (x86)\Steam\bin`) || okRoot(`C:\Users\me\.local\bin`) || okRoot(`C:\Program Files\bin`) {
		t.Error("папка bin: своя внутри программы принимается, общая — нет")
	}
	touch(t, dir, `Epic/Fortnite/Epic Game.exe`, `Epic/Launcher/Portal/Binaries/Win32/EpicGameLauncher.exe`, `Epic/Launcher/Portal/Binaries/Win64/EpicGameLauncher.exe`)
	if got := namedExe(filepath.Join(dir, "Epic"), "Epic Game Launcher"); !strings.HasSuffix(got, `Win64\EpicGameLauncher.exe`) {
		t.Errorf("главный файл: %q", got)
	}
}

// Прежнее правило по имени файла растягивается на всю группу, только если человек выбрал всё, что в ней было.
func TestWholeBy(t *testing.T) {
	pr := func(key, exe string) *appProduct {
		return &appProduct{key: key, name: exe, main: `C:\x\` + exe, exes: []string{exe}}
	}
	set := func(id string, keys ...string) M {
		list := L{}
		for _, k := range keys {
			if e, ok := strings.CutPrefix(k, "exe:"); ok {
				list = append(list, M{"key": k, "exes": L{e}, "byName": true})
			} else {
				list = append(list, M{"key": k})
			}
		}
		return M{id: M{"members": list}}
	}
	openai := &appGroup{key: "family:openai", family: "openai", sure: true, products: []*appProduct{pr("a", "chatgpt.exe"), pr("b", "codex.exe"), pr("c", "uv.exe")}}
	discord := &appGroup{key: "family:discord", family: "discord", sure: true, products: []*appProduct{pr("a", "discord.exe"), pr("b", "discordptb.exe")}}
	brand := &appGroup{key: "brand:x", sure: true, products: []*appProduct{pr("a", "one.exe"), pr("b", "two.exe"), {key: "g", guard: "eac", main: `C:\g.exe`}}}
	for name, x := range map[string]struct {
		g    *appGroup
		sets M
		want string
	}{
		"выбраны все известные части": {openai, set("my-1", "exe:chatgpt.exe", "exe:codex.exe"), "exe:chatgpt.exe"},
		"выбрана одна из двух":        {discord, set("my-1", "exe:discordptb.exe"), ""},
		"программа была одна":         {brand, set("my-1", "a"), "a"},
		"по имени файла — часть":      {brand, set("my-1", "exe:one.exe"), ""},
		"группа уже выбрана целиком":  {brand, set("my-1", "brand:x", "a"), ""},
		"разные наборы":               {brand, Merge(set("my-1", "a"), set("my-2", "b")), ""},
		"ничего не выбрано":           {brand, M{}, ""},
	} {
		if got := x.g.wholeBy(x.sets); got != x.want {
			t.Errorf("%s: %q, а должно быть %q", name, got, x.want)
		}
	}
}

// Ползунок в Zapret отмечает все файлы группы и снимает их вместе с прежними записями; Roblox включается со своими сайтами.
func TestZapretApps(t *testing.T) {
	if !isWindows {
		t.Skip("только Windows")
	}
	b := testBackend(t, M{"zapret": M{"custom": L{M{"id": "old", "exe": "MyToolHelper.exe", "domains": L{"a.example.com"}}, M{"id": "gone", "exe": "absent.exe"}}}})
	b.disc.learn([]installedApp{{name: "MyTool", exe: `E:\Apps\MyTool\MyTool.exe`, source: "Меню «Пуск»"}, {name: "Roblox Player", exe: `E:\Apps\Roblox\RobloxPlayerBeta.exe`, source: "Меню «Пуск»"}})
	exes := func() string {
		var out []string
		for _, c := range objs(Path(b.state, "zapret", "custom")) {
			out = append(out, strings.ToLower(Str(c["exe"])))
		}
		slices.Sort(out)
		return strings.Join(out, " ")
	}
	step := func(key string, on bool, want string, roblox bool) {
		t.Helper()
		if err := b.ZapretApps([]string{key}, on); err != nil {
			t.Fatal(err)
		}
		if got := exes(); got != want || Truthy(Path(b.state, "zapret", "presets", "roblox")) != roblox {
			t.Errorf("%s %v: %s, roblox %v", key, on, got, Path(b.state, "zapret", "presets", "roblox"))
		}
	}
	step(`dir:e:\apps\mytool`, true, "absent.exe mytool.exe mytoolhelper.exe", false)
	for _, c := range objs(Path(b.state, "zapret", "custom")) {
		if Str(c["exe"]) == "MyToolHelper.exe" && (Str(c["group"]) == "" || len(StrList(c["domains"])) != 1) {
			t.Errorf("прежняя запись: %v", c)
		}
	}
	step(`dir:e:\apps\roblox`, true, "absent.exe mytool.exe mytoolhelper.exe", true)
	step(`dir:e:\apps\mytool`, false, "absent.exe", true)
	step("exe:absent.exe", false, "", true)
	step(`dir:e:\apps\roblox`, false, "", false)
	if n, err := b.ZapretFiles([]string{"mytool", "нет-такой.exe", "a|b"}); n != 2 || err != nil {
		t.Errorf("добавлено %d: %v", n, err)
	}
	if got := exes(); got != "mytool.exe нет-такой.exe" {
		t.Errorf("после добавления вручную: %s", got)
	}
	// у программы появился помощник — он отмечается сам
	g := &appGroup{key: `dir:e:\apps\mytool`, name: "MyTool", sure: true, products: []*appProduct{{key: `dir:e:\apps\mytool`, name: "MyTool", exes: []string{"MyTool.exe", "agent-new.exe", "update.exe"}}}}
	b.growZapret([]*appGroup{g})
	if got := exes(); got != "agent-new.exe mytool.exe нет-такой.exe" {
		t.Errorf("новый файл программы: %s", got)
	}
}

// Riot записывает свою папку как «E:/Riot Games/Riot Client/». Это та же папка: сведения о программе обновляются один раз, а не при каждом чтении списка.
func TestSlashRoots(t *testing.T) {
	if !isWindows {
		t.Skip("только Windows")
	}
	b := testBackend(t, nil)
	b.disc.learn([]installedApp{
		{name: "SlashTool", exe: `E:/Apps/SlashTool/SlashTool.exe`, root: "E:/Apps/SlashTool/", source: "Установленные"},
		{name: "SlashTool", exe: `E:\Apps\SlashTool\SlashTool.exe`, source: "Меню «Пуск»"}})
	if n := len(b.disc.all()); n != 1 {
		t.Errorf("одна папка записана как %d программы", n)
	}
	if _, err := b.assign(nameMember("SlashTool.exe", ""), nil, "direct"); err != nil {
		t.Fatal(err)
	}
	b.refreshMembers()
	once := jsonStr(b.settings()["setExtras"])
	if !strings.Contains(once, `E:\\Apps\\SlashTool`) || strings.Contains(once, "E:/") {
		t.Errorf("папка не узнана или записана иначе: %s", once)
	}
	seen := 0
	b.Emit = func(name string, _ any) {
		if name == "state" {
			seen++
		}
	}
	b.refreshMembers()
	if again := jsonStr(b.settings()["setExtras"]); again != once || seen != 0 {
		t.Errorf("второе чтение снова изменило набор (событий %d): %s", seen, again)
	}
}
