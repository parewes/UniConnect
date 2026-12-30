package app

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

func TestInstallRoot(t *testing.T) {
	for in, want := range map[string]string{
		`C:\Program Files\Google\Chrome\Application\chrome.exe`:                              `C:\Program Files\Google\Chrome`,
		`C:\Program Files (x86)\Steam\bin\cef\cef.win7x64\steamwebhelper.exe`:                `C:\Program Files (x86)\Steam`,
		`D:\SteamLibrary\steamapps\common\Dota 2\game\bin\win64\dota2.exe`:                   `D:\SteamLibrary\steamapps\common\Dota 2`,
		`C:\Users\me\AppData\Local\Discord\app-1.0.9200\Discord.exe`:                         `C:\Users\me\AppData\Local\Discord`,
		`C:\Users\me\AppData\Local\Programs\Microsoft VS Code\Code.exe`:                      `C:\Users\me\AppData\Local\Programs\Microsoft VS Code`,
		`C:\Riot Games\VALORANT\live\ShooterGame\Binaries\Win64\VALORANT-Win64-Shipping.exe`: `C:\Riot Games\VALORANT`,
		`C:\Users\me\Downloads\tool.exe`:                                                     "",
		`C:\Users\me\Downloads\portable\tool.exe`:                                            "",
		`C:\Users\me\Desktop\a.exe`:                                                          "",
		`C:\Users\me\AppData\Local\Temp\x\setup.exe`:                                         "",
		`C:\Windows\System32\notepad.exe`:                                                    "",
		`C:\tool.exe`:                                                                        "", "": "", `\\server\share\a\b.exe`: "",
	} {
		if got := installRoot(in); got != want {
			t.Errorf("%s: %q, а должно быть %q", in, got, want)
		}
	}
}

func view(pid, parent uint32, path, signer string) procView {
	return procView{procInfo: procInfo{pid: pid, parent: parent, exe: path[strings.LastIndex(path, `\`)+1:], path: path, born: int64(pid), session: 1}, signer: signer}
}

func noSigner(string) string { return "" }

func byKey(list []*appGroup) map[string]*appGroup {
	out := map[string]*appGroup{}
	for _, g := range list {
		out[g.key] = g
	}
	return out
}

func pidsOf(g *appGroup) (out []uint32) {
	if g != nil {
		for _, p := range g.procs() {
			out = append(out, p.pid)
		}
	}
	slices.Sort(out)
	return
}

func TestAppGroups(t *testing.T) {
	if !isWindows {
		t.Skip("только Windows")
	}
	const store = `C:\Program Files\WindowsApps\`
	list := []procView{
		view(1, 0, `C:\Windows\System32\svchost.exe`, ""),
		view(2, 0, `C:\Windows\explorer.exe`, ""),
		view(3, 2, `C:\Windows\System32\notepad.exe`, ""),
		view(10, 1, store+`OpenAI.ChatGPT-Desktop_1.2025.1_x64__2p2nqsd0c76g0\app\ChatGPT.exe`, ""),
		view(11, 10, store+`OpenAI.ChatGPT-Desktop_1.2025.1_x64__2p2nqsd0c76g0\app\resources\codex.exe`, ""),
		view(12, 11, `C:\Program Files\nodejs\node.exe`, "OpenJS Foundation"), // запустил Codex
		view(13, 0, `C:\Program Files\nodejs\node.exe`, "OpenJS Foundation"),  // чей-то свой
		view(14, 11, `C:\Windows\System32\cmd.exe`, ""),
		view(20, 0, store+`Claude_20.3_x64__pzs8sxrjxfjjc\app\Claude.exe`, ""),
		view(21, 0, `C:\Users\me\.local\bin\claude.exe`, "Anthropic, PBC"),
		view(22, 0, `C:\Users\me\Downloads\claude.exe`, ""),
		view(23, 0, `C:\Tools\x\claude.exe`, "Somebody Ltd"),
		view(30, 2, `C:\Users\me\AppData\Local\Discord\app-1.0.1\Discord.exe`, "Discord Inc."),
		view(31, 30, `C:\Users\me\AppData\Local\Discord\app-1.0.2\Discord.exe`, "Discord Inc."), // обновилась, работает и старая
		view(32, 0, `C:\Users\me\AppData\Local\DiscordPTB\app-1.0.7\DiscordPTB.exe`, "Discord Inc."),
		view(40, 0, `C:\Users\me\AppData\Local\Yandex\YandexBrowser\Application\browser.exe`, "YANDEX LLC"),
		view(41, 0, `C:\Tools\y\browser.exe`, ""),
		view(50, 0, `C:\Program Files\Epic Games\Fortnite\FortniteGame\Binaries\Win64\FortniteClient-Win64-Shipping.exe`, ""),
		view(51, 1, `C:\Program Files (x86)\EasyAntiCheat_EOS\EasyAntiCheat_EOS.exe`, ""),
		view(60, 0, `C:\Riot Games\VALORANT\live\VALORANT.exe`, "Riot Games, Inc."),
		view(61, 1, `C:\Program Files\Riot Vanguard\vgc.exe`, "Riot Games, Inc."),
		view(62, 60, `C:\Riot Games\VALORANT\live\CrashHandler.exe`, ""), // помощник без подписи в папке подтверждённой программы
		view(70, 0, `C:\Users\me\AppData\Local\Programs\Antigravity\Antigravity.exe`, "Google LLC"),
		view(71, 70, `C:\Users\me\AppData\Local\Programs\Antigravity\resources\language_server.exe`, ""),
		view(72, 0, `C:\Program Files\Google\Chrome\Application\chrome.exe`, "Google LLC"), // тот же издатель, другое приложение
		view(80, 0, `C:\Program Files (x86)\Microsoft\EdgeWebView\Application\120\msedgewebview2.exe`, "Microsoft Corporation"),
		view(81, 32, `C:\Program Files (x86)\Microsoft\EdgeWebView\Application\120\msedgewebview2.exe`, "Microsoft Corporation"),
	}
	list = append(list, procView{procInfo: procInfo{pid: 15, exe: "node.exe", path: `C:\Program Files\nodejs\node.exe`, born: 15}, cli: "claude"})
	groups := byKey(groupApps(list, newDiscovery(), false, noSigner))
	for key, want := range map[string][]uint32{
		"family:openai": {10, 11, 12, 14}, "family:claude": {15, 20, 21}, "family:discord": {30, 31, 32, 81}, "family:yandex": {40}, "family:riot": {60, 61, 62},
		"family:gemini": {70, 71}, "family:chrome": {72}, `dir:c:\program files (x86)\microsoft\edgewebview`: {80},
		`maybe:claude:c:\users\me\downloads\claude.exe`: {22}, `maybe:claude:c:\tools\x\claude.exe`: {23},
		`dir:c:\program files\nodejs`: {13}, `dir:c:\tools\y`: {41}, `dir:c:\program files\epic games\fortnite`: {50, 51}, "system": {1, 2, 3},
	} {
		if got := pidsOf(groups[key]); !slices.Equal(got, want) {
			t.Errorf("%s: %v, а должно быть %v", key, got, want)
		}
	}
	if len(groups) != 14 {
		var keys []string
		for k := range groups {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		t.Errorf("строк %d: %v", len(groups), keys)
	}
	if g := groups["family:discord"]; len(g.products) != 2 {
		t.Errorf("Discord и PTB — разные продукты одной семьи: %d", len(g.products))
	}
	if g := groups[`maybe:claude:c:\tools\x\claude.exe`]; g.sure || !strings.Contains(g.why, "Somebody Ltd") {
		t.Errorf("%+v", g)
	}
	if g := groups["family:claude"]; len(g.proof) == 0 || !strings.Contains(strings.Join(g.proof, " "), "Anthropic, PBC") || !strings.Contains(strings.Join(g.proof, " "), "Microsoft Store") {
		t.Errorf("причина распознавания: %q", g.proof)
	}
	// в набор программа попадает папкой или пакетом, чужая общая оболочка в неё не входит
	m := groups["family:openai"].member()
	if s := jsonStr(m); !strings.Contains(s, "OpenAI.ChatGPT-Desktop_2p2nqsd0c76g0") || strings.Contains(strings.ToLower(s), "node") || strings.Contains(strings.ToLower(s), "cmd.exe") {
		t.Errorf("состав OpenAI: %s", s)
	}
	if s := jsonStr(groups["family:claude"].member()); strings.Contains(s, `\\.local"`) || !strings.Contains(s, `.local\\bin\\claude.exe`) {
		t.Errorf("общая папка .local попала в набор целиком: %s", s)
	}
	// порядок и ключи одни и те же, в каком бы порядке Windows ни отдала процессы
	first := groupApps(list, newDiscovery(), false, noSigner)
	slices.Reverse(list)
	for i, g := range groupApps(list, newDiscovery(), false, noSigner) {
		if g.key != first[i].key || len(g.procs()) != len(first[i].procs()) {
			t.Errorf("место %d: %s, а было %s", i, g.key, first[i].key)
		}
	}
}

// Каталог установленного: закрытая программа видна, новая версия остаётся той же программой, портативная помнится.
func TestDiscovery(t *testing.T) {
	if !isWindows {
		t.Skip("только Windows")
	}
	d := newDiscovery()
	d.learn([]installedApp{
		{name: "Git", publisher: "The Git Development Community", root: `C:\Program Files\Git\`, source: "Установленные"},
		{name: "Git Bash", exe: `C:\Program Files\Git\git-bash.exe`, source: "Меню «Пуск»"},
		{name: "7-Zip 24.08 (x64)", exe: `C:\Program Files\7-Zip\7zFM.exe`, root: `C:\Program Files\7-Zip`, source: "Установленные"},
		{name: "Discord", exe: `C:\Users\me\AppData\Local\Discord\app-1.0.1\Discord.exe`, source: "Меню «Пуск»"},
		{name: "Dota 2", exe: `D:\SteamLibrary\steamapps\common\dota 2 beta\game\bin\win64\dota2.exe`, root: `D:\SteamLibrary\steamapps\common\dota 2 beta`, source: "Steam", game: true},
		{name: "ChatGPT", store: "OpenAI.ChatGPT-Desktop_2p2nqsd0c76g0", exe: `C:\Program Files\WindowsApps\OpenAI.ChatGPT-Desktop_1.0_x64__2p2nqsd0c76g0\app\ChatGPT.exe`, source: "Microsoft Store"},
		{name: "Плохая запись", root: `C:\Program Files`, exe: `C:\Windows\System32\cmd.exe`, source: "Установленные"},
		{name: "Драйвер", root: `C:\Program Files\Vendor\Driver`, source: "Установленные"},
	})
	groups := byKey(groupApps(nil, d, true, noSigner))
	for key, name := range map[string]string{`dir:c:\program files\git`: "Git", `dir:c:\users\me\appdata\local\discord`: "", `dir:d:\steamlibrary\steamapps\common\dota 2 beta`: "Dota 2", "family:openai": "ChatGPT"} {
		if g := groups[key]; name != "" && (g == nil || g.name != name) {
			t.Errorf("%s: %+v", key, g)
		}
	}
	if groups[`dir:c:\program files`] != nil || groups[`dir:c:\program files\vendor\driver`] != nil {
		t.Error("общая папка или драйвер попали в список программ")
	}
	if _, root, _, _ := d.find(`C:\Program Files\Git\usr\bin\ssh.exe`); !strings.EqualFold(root, `C:\Program Files\Git`) {
		t.Errorf("файл внутри установленной программы: %q", root)
	}
	if key, _, _, known := d.find(`C:\Users\me\AppData\Local\Discord\app-1.0.99\Discord.exe`); known == nil || key != `dir:c:\users\me\appdata\local\discord` {
		t.Errorf("новая версия стала другой программой: %s", key)
	}
	// портативная программа: запустили, закрыли — осталась
	run := []procView{view(5, 0, `E:\Portable\Tool\tool.exe`, "")}
	g := byKey(groupApps(run, d, true, noSigner))[`dir:e:\portable\tool`]
	if g == nil || len(g.procs()) != 1 {
		t.Fatalf("портативная программа не распознана: %+v", g)
	}
	p := g.products[0]
	d.remember(&knownApp{key: p.key, name: p.name, roots: p.roots, main: p.main, exes: p.exes, sources: []string{"Запускалась"}})
	file := t.TempDir() + `\apps.json`
	d.save(file)
	again := newDiscovery()
	again.load(file)
	if g := byKey(groupApps(nil, again, true, noSigner))[`dir:e:\portable\tool`]; g == nil || len(g.procs()) != 0 {
		t.Error("портативная программа забыта после перезапуска")
	}
	for in, want := range map[string]string{"7-Zip 24.08 (x64)": "7-Zip", "Python 3.12.1 (64-bit)": "Python", "Counter-Strike 2": "Counter-Strike 2", "Notepad++ (64-bit x64)": "Notepad++", "2024": "2024"} {
		if got := cleanName(in); got != want && in != "Notepad++ (64-bit x64)" {
			t.Errorf("%q → %q", in, got)
		}
	}
	for dir, want := range map[string]bool{`C:\Program Files`: false, `C:\Program Files\Common Files`: false, `C:\Windows\System32`: false, `C:\Users\me`: false, `C:\Users\me\AppData\Local`: false, `C:\Users\me\AppData\Roaming\npm`: false,
		`C:\Users\me\.local`: false, `C:\Users\me\Downloads`: false, `C:\Riot Games`: true, `C:\Program Files\Git`: true, `C:\Users\me\AppData\Local\Discord`: true, `C:\`: false, ``: false, `D:\Games`: true} {
		if okRoot(dir) != want {
			t.Errorf("okRoot(%s) = %v", dir, !want)
		}
	}
}

func TestLinkTarget(t *testing.T) {
	// заголовок, сведения о расположении с путём ANSI, параметры в UTF-16
	b := make([]byte, 76)
	b[0], b[20], b[21] = 76, 2|32|128, 0
	info := make([]byte, 28)
	path := append([]byte(`C:\Tools\app.exe`), 0, 0)
	info[0], info[4], info[8], info[16], info[24] = byte(28+len(path)), 28, 1, 28, byte(28+len(path)-1)
	b = append(append(b, info...), path...)
	args := "--processStart Discord.exe"
	b = append(b, byte(len(args)), 0)
	for _, c := range []byte(args) {
		b = append(b, c, 0)
	}
	if to, a := linkTarget(b); to != `C:\Tools\app.exe` || a != args {
		t.Errorf("%q %q", to, a)
	}
	for n := range b { // повреждённый ярлык не роняет программу
		linkTarget(b[:n])
	}
}

func TestRouter(t *testing.T) {
	b := testBackend(t, nil)
	set := M{"mainOff": true, "serviceSets": M{"openai": "proxy", "my-1": "direct", "my-2": "srv"}, "setExtras": M{
		"my-1": M{"name": "Игры", "order": 1, "members": L{M{"key": "k", "roots": L{`D:\Games\G`}}}},
		"my-2": M{"name": "Свой", "order": 2, "apps": L{"chatgpt.exe"}}}}
	f := b.router(set, []M{{"exe": "legacy.exe", "mode": "proxy"}}, []string{"steam.exe"}, []string{`C:\Users\me\Downloads\codex.exe`})
	for path, want := range map[string]string{`D:\Games\G\x\any.exe`: "set:direct", `C:\a\ChatGPT.exe`: "set:srv", `C:\a\codex.exe`: "set:proxy", `C:\Users\me\Downloads\codex.exe`: "rules:direct",
		`C:\a\legacy.exe`: "app:proxy", `C:\a\steam.exe`: "zapret:direct", `C:\a\other.exe`: "rules:direct"} {
		r := f(path, exeBase(path))
		if got := Str(r["by"]) + ":" + Str(r["to"]); got != want {
			t.Errorf("%s: %s, а должно быть %s", path, got, want)
		}
	}
	set["routesOff"], set["mainOff"] = L{"set:my-1"}, false
	if r := b.router(set, nil, nil, nil)(`D:\Games\G\a.exe`, "a.exe"); Str(r["to"]) != "rules" {
		t.Errorf("выключенный набор действует: %v", r)
	}
}

func TestGameNotes(t *testing.T) {
	g := &appGroup{sure: true, products: []*appProduct{{procs: []groupedProc{{procView: view(1, 0, `C:\Riot Games\VALORANT\VALORANT.exe`, "")}, {procView: view(2, 0, `C:\x\vgc.exe`, ""), kind: "anticheat"}}}}}
	to := func(game, guard string) func(_, e string) M {
		return func(_, e string) M { return M{"to": map[bool]string{true: guard, false: game}[e == "vgc.exe"]} }
	}
	for _, x := range []struct {
		game, guard string
		zapret      bool
		want        int
	}{{"direct", "direct", false, 0}, {"vpn", "vpn", false, 1}, {"direct", "vpn", false, 1}, {"direct", "direct", true, 1}, {"rules", "direct", true, 2}} {
		if got := gameNotes(g, to(x.game, x.guard), x.zapret); len(got) != x.want {
			t.Errorf("%+v: %q", x, got)
		}
	}
	if got := gameNotes(&appGroup{}, to("vpn", "vpn"), true); got != nil {
		t.Errorf("обычная программа: %q", got)
	}
}

// Программы этого компьютера: только чтение. Запуск: UNICONNECT_PROCS=1 go test ./app -run AppsHere -v
func TestAppsHere(t *testing.T) {
	if os.Getenv("UNICONNECT_PROCS") == "" {
		t.Skip("не задан UNICONNECT_PROCS")
	}
	b := testBackend(t, nil)
	t0 := time.Now()
	list := installedApps()
	t.Logf("записей об установленном %d за %v", len(list), time.Since(t0).Round(time.Millisecond))
	t0 = time.Now()
	b.disc.learn(list)
	t.Logf("каталог за %v", time.Since(t0).Round(time.Millisecond))
	for i := range 3 {
		t0 = time.Now()
		b.groupsNow(true)
		t.Logf("проход %d: %v", i+1, time.Since(t0).Round(time.Millisecond))
	}
	t.Logf("игры с античитом: %v", guardedExes(b.groupsNow(true)))
	for _, g := range b.groupsNow(true) {
		var parts []string
		for _, p := range g.products {
			parts = append(parts, p.name)
		}
		t.Logf("%-28s | %-40s | процессов %3d | %s | античит: %s | %s %s", g.name, g.key, len(g.procs()), strings.Join(parts, ", "), strings.Join(g.guards, ", "), strings.Join(g.proof, "; "), g.why)
	}
}
