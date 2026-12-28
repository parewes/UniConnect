package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Античит Zapret не трогает никогда, игру с античитом — пока включена настройка.
func TestAntiCheatPastZapret(t *testing.T) {
	state := normalizeZapret(M{"presets": M{"discord": false}, "ips": L{"198.51.100.9"},
		"custom": L{M{"id": "game", "exe": "VALORANT.exe"}, M{"id": "guard", "exe": "vgc.exe"}, M{"id": "other", "exe": "other.exe"}},
		"learned": M{"game": M{"8.8.4.1": 1, "8.8.4.2": 1}, "guard": M{"8.8.4.2": 1, "8.8.4.3": 1}, "other": M{"8.8.4.3": 1, "8.8.4.4": 1},
			zAntiCheat: M{"8.8.4.5": 1, "198.51.100.9": 1}}})
	if len(Arr(state["custom"])) != 3 || len(Obj(Path(state, "learned", zAntiCheat))) != 2 {
		t.Fatalf("старые настройки потеряны: %v", state)
	}
	for _, on := range []bool{true, false} {
		cfg := Merge(state, M{"gamesDirect": on})
		apps := zActiveApps(cfg, zBundleLists{})
		var keys []string
		for _, a := range apps {
			keys = append(keys, a.key)
		}
		want := "game,other"
		if on {
			want = "other"
		}
		if got := strings.Join(keys, ","); got != want {
			t.Errorf("on=%v: Zapret обрабатывает %s, а должен %s", on, got, want)
		}
		dir := t.TempDir()
		zWriteLists(dir, cfg, apps, zBundleLists{})
		all, not := zReadLines(filepath.Join(dir, "ipset-all.txt")), zReadLines(filepath.Join(dir, "ipset-exclude-user.txt"))
		for ip, want := range map[string][2]bool{ // в обходе, в исключениях
			"8.8.4.1": {!on, false}, "8.8.4.2": {false, true}, "8.8.4.3": {false, true}, "8.8.4.4": {true, false}, "8.8.4.5": {false, true},
			"198.51.100.9": {true, false}, "104.160.128.0/19": {false, on},
		} {
			if got := [2]bool{slices.Contains(all, ip), slices.Contains(not, ip)}; got != want {
				t.Errorf("on=%v %s: %v, а должно быть %v", on, ip, got, want)
			}
		}
	}
}

// Исключения действуют, только если стратегия их читает.
func TestStrategiesReadExclusions(t *testing.T) {
	dir, _ := filepath.Abs("../../zapret")
	if !zIsBundle(dir) {
		t.Skip("нет сборки zapret в репозитории")
	}
	for _, s := range objs(zStrategies(dir)) {
		b, err := os.ReadFile(filepath.Join(dir, Str(s["id"])+".bat"))
		if err != nil || !strings.Contains(string(b), "ipset-exclude-user.txt") {
			t.Errorf("%v: нет своих исключений, %v", s["id"], err)
		}
	}
}

// Настоящий winws2 принимает списки с исключениями: проверяет параметры и файлы, но обход не включает.
// Запуск: UNICONNECT_WINWS=1 go test ./app -run WinwsAccepts
func TestWinwsAcceptsExclusions(t *testing.T) {
	if os.Getenv("UNICONNECT_WINWS") == "" {
		t.Skip("не задан UNICONNECT_WINWS")
	}
	dir, _ := filepath.Abs(filepath.Join("..", "..", "zapret"))
	lists := t.TempDir()
	bl := zLoadBundleLists(dir)
	cfg := Merge(normalizeZapret(M{"presets": M{"discord": true, "youtube": true, "roblox": true}, "learned": M{zAntiCheat: M{"8.8.4.5": 1, "2001:db8::5": 1}}}), M{"gamesDirect": true})
	zWriteLists(lists, cfg, zActiveApps(cfg, bl), bl)
	for _, s := range objs(zStrategies(dir)) {
		p, err := zBuildPlan(dir, lists, cfg, Str(s["id"]))
		if err != nil {
			t.Fatal(err)
		}
		run := func() ([]byte, error) {
			cmd := exec.Command(p.exe, append([]string{"--dry-run"}, p.args...)...)
			cmd.Dir = p.cwd
			return cmd.CombinedOutput()
		}
		out, err := run()
		if err != nil && strings.Contains(err.Error(), "0xc0000142") { // cygwin1.dll изредка не загружается с первого раза
			out, err = run()
		}
		if err != nil {
			t.Errorf("%v: %v: %.600s", s["id"], err, out)
		} else if first := Str(s["id"]) == "general"; first {
			t.Logf("%.1500s", out)
		}
	}
}
