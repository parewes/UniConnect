package app

import (
	"os"
	"slices"
	"strings"
	"testing"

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
	return procView{procInfo: procInfo{pid: pid, parent: parent, exe: path[strings.LastIndex(path, `\`)+1:], path: path, born: int64(pid)}, signer: signer}
}

func TestAppGroups(t *testing.T) {
	const store = `C:\Program Files\WindowsApps\`
	list := []procView{
		view(1, 0, `C:\Windows\System32\svchost.exe`, ""),
		view(10, 1, store+`OpenAI.ChatGPT-Desktop_1.2025.1_x64__2p2nqsd0c76g0\app\ChatGPT.exe`, ""),
		view(11, 10, store+`OpenAI.ChatGPT-Desktop_1.2025.1_x64__2p2nqsd0c76g0\app\resources\codex.exe`, ""),
		view(12, 11, `C:\Program Files\nodejs\node.exe`, "OpenJS Foundation"), // запустил Codex
		view(13, 0, `C:\Program Files\nodejs\node.exe`, "OpenJS Foundation"),  // чей-то свой
		view(20, 0, store+`Claude_20.3_x64__pzs8sxrjxfjjc\app\Claude.exe`, ""),
		view(21, 0, `C:\Users\me\.local\bin\claude.exe`, "Anthropic, PBC"),
		view(22, 0, `C:\Users\me\Downloads\claude.exe`, ""),
		view(23, 0, `C:\Tools\x\claude.exe`, "Somebody Ltd"),
		view(30, 0, `C:\Users\me\AppData\Local\Discord\app-1.0.1\Discord.exe`, "Discord Inc."),
		view(31, 30, `C:\Users\me\AppData\Local\Discord\app-1.0.2\Discord.exe`, "Discord Inc."), // обновилась, работает и старая
		view(32, 0, `C:\Users\me\AppData\Local\DiscordPTB\app-1.0.7\DiscordPTB.exe`, "Discord Inc."),
		view(40, 0, `C:\Users\me\AppData\Local\Yandex\YandexBrowser\Application\browser.exe`, "YANDEX LLC"),
		view(41, 0, `C:\Tools\y\browser.exe`, ""),
		view(50, 0, `C:\Program Files\Epic Games\Fortnite\FortniteGame\Binaries\Win64\FortniteClient-Win64-Shipping.exe`, ""),
		view(51, 1, `C:\Program Files (x86)\EasyAntiCheat_EOS\EasyAntiCheat_EOS.exe`, ""),
		view(60, 0, `C:\Riot Games\VALORANT\live\VALORANT.exe`, "Riot Games, Inc."),
		view(61, 1, `C:\Program Files\Riot Vanguard\vgc.exe`, "Riot Games, Inc."),
	}
	groups := map[string]appGroup{}
	for _, g := range groupApps(list) {
		groups[g.key] = g
	}
	pids := func(key string) (out []uint32) {
		for _, p := range groups[key].procs {
			out = append(out, p.pid)
		}
		slices.Sort(out)
		return
	}
	for key, want := range map[string][]uint32{
		"family:openai": {10, 11, 12}, "family:claude": {20, 21}, "family:discord": {30, 31, 32}, "family:yandex": {40}, "family:riot": {60, 61},
		`maybe:claude:c:\users\me\downloads\claude.exe`: {22}, `maybe:claude:c:\tools\x\claude.exe`: {23},
		`dir:c:\program files\nodejs`: {13}, `dir:c:\tools\y`: {41}, `dir:c:\program files\epic games\fortnite`: {50, 51}, "system": {1},
	} {
		if got := pids(key); !slices.Equal(got, want) {
			t.Errorf("%s: %v, а должно быть %v", key, got, want)
		}
	}
	if n := len(groups); n != 11 {
		t.Errorf("групп %d: %v", n, sortedGroupKeys(groups))
	}
	if got := groups["family:openai"].ruleExes(); !slices.Equal(got, []string{"ChatGPT.exe", "codex.exe"}) {
		t.Errorf("правило OpenAI: %v — node.exe есть и у других программ", got)
	}
	for _, key := range []string{`maybe:claude:c:\users\me\downloads\claude.exe`, "system"} {
		if got := groups[key].ruleExes(); got != nil {
			t.Errorf("%s: правило на %v", key, got)
		}
	}
	if got := groups["family:riot"].ruleExes(); !slices.Equal(got, []string{"VALORANT.exe"}) {
		t.Errorf("правило игры: %v", got)
	}
	if g := groups[`maybe:claude:c:\tools\x\claude.exe`]; g.sure || !strings.Contains(g.why, "Somebody Ltd") {
		t.Errorf("%+v", g.appID)
	}
	// порядок и ключи одни и те же, в каком бы порядке Windows ни отдала процессы
	first := groupApps(list)
	slices.Reverse(list)
	for i, g := range groupApps(list) {
		if g.key != first[i].key || len(g.procs) != len(first[i].procs) {
			t.Errorf("место %d: %s, а было %s", i, g.key, first[i].key)
		}
	}
}

func sortedGroupKeys(m map[string]appGroup) (out []string) {
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return
}

func TestRouteFor(t *testing.T) {
	b := testBackend(t, nil)
	route := func(set M, apps ...M) func(string) string {
		f := b.routeFor(set, apps, []M{{"id": "openai", "name": "ChatGPT", "target": "proxy", "apps": L{"ChatGPT.exe"}}})
		return func(e string) string { r := f(e); return Str(r["by"]) + ":" + Str(r["to"]) }
	}
	f := route(M{"mainOff": true}, M{"exe": "game.exe", "mode": "direct"})
	for e, want := range map[string]string{"chatgpt.exe": "set:proxy", "GAME.exe": "app:direct", "other.exe": "rules:direct"} {
		if got := f(e); got != want {
			t.Errorf("%s: %s, а должно быть %s", e, got, want)
		}
	}
	f = route(M{"routesOff": L{"set:openai", "app:game.exe"}}, M{"exe": "game.exe", "mode": "vpn"})
	if f("chatgpt.exe") != "rules:rules" || f("game.exe") != "rules:rules" {
		t.Errorf("выключенные маршруты: %s %s", f("chatgpt.exe"), f("game.exe"))
	}
}

func TestGameNotes(t *testing.T) {
	g := appGroup{appID: appID{sure: true}, procs: []groupedProc{{procView: view(1, 0, `C:\Riot Games\VALORANT\VALORANT.exe`, "")}, {procView: view(2, 0, `C:\x\vgc.exe`, ""), kind: "anticheat"}}}
	to := func(game, guard string) func(string) M {
		return func(e string) M { return M{"to": map[bool]string{true: guard, false: game}[e == "vgc.exe"]} }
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
	if got := gameNotes(appGroup{procs: g.procs[:0]}, to("vpn", "vpn"), true); got != nil {
		t.Errorf("обычная программа: %q", got)
	}
}

// Процессы этого компьютера: только чтение. Запуск: UNICONNECT_PROCS=1 go test ./app -run AppGroupsHere -v
func TestAppGroupsHere(t *testing.T) {
	if os.Getenv("UNICONNECT_PROCS") == "" {
		t.Skip("не задан UNICONNECT_PROCS")
	}
	var list []procView
	for _, p := range osProcesses() {
		v := procView{procInfo: p}
		v.about, v.company = fileAbout(p.path)
		if needsSigner(p) {
			v.signer = fileSigner(p.path)
		}
		list = append(list, v)
	}
	for _, g := range groupApps(list) {
		t.Logf("%-34s процессов %3d, подтверждено %v, правило на %v %s", g.name, len(g.procs), g.sure, g.ruleExes(), g.why)
	}
}
