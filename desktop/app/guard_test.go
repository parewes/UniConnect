package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	. "github.com/parewes/UniConnect/desktop/logic"
)

func TestGuardInput(t *testing.T) {
	g := normalizeGuard(M{"on": true, "apps": L{M{"exe": "Bank.exe", "path": `C:\Bank\Bank.exe`}, M{"exe": "UniConnect.exe"}}, "sets": L{"claude", "нет-такого"},
		"domains": L{"https://Example.com/path", "*.cdn.example.org", "203.0.113.0/24", "geosite:telegram", ".ru", "api.example.com:443", "не домен!"}})
	in := guardInput(g, nil)
	apps, entries := StrList(in["apps"]), StrList(in["entries"])
	if !slices.Contains(apps, "Bank.exe") || !slices.Contains(apps, "claude.exe") || slices.Contains(apps, "UniConnect.exe") {
		t.Errorf("программы: %v", apps)
	}
	all := "," + strings.Join(entries, ",") + ","
	for _, x := range []string{"domain:example.com", "domain:cdn.example.org", "203.0.113.0/24", "geosite:telegram", "domain:ru", "domain:api.example.com"} {
		if !strings.Contains(all, ","+x+",") {
			t.Errorf("нет %s: %s", x, all)
		}
	}
	if !guardNeedsCore(g, nil) || guardNeedsCore(M{"on": true, "apps": g["apps"]}, nil) || guardNeedsCore(M{"on": false, "sets": L{"claude"}}, nil) {
		t.Error("ядро нужно только наборам и сайтам")
	}
	b := &Backend{state: M{"settings": defaultSettings()}}
	if err := b.SetSettings(M{"guard": M{"domains": L{"ok.example", "не домен!"}}}); err == nil || !strings.Contains(err.Error(), "не домен!") {
		t.Errorf("ошибка в списке сайтов должна быть видна: %v", err)
	}
}

// Брандмауэр подменён: проверяется только порядок команд.
func TestGuardFirewall(t *testing.T) {
	if !isWindows {
		t.Skip("только Windows")
	}
	defer func(n func(...string) (string, error), a func() bool) { guardNet, guardAdmin = n, a }(guardNet, guardAdmin)
	var mu sync.Mutex
	rules, calls := map[string]bool{}, 0
	guardAdmin = func() bool { return true }
	guardNet = func(a ...string) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		calls++
		switch a[2] {
		case "delete":
			clear(rules)
		case "add":
			rules[strings.Trim(strings.TrimPrefix(a[len(a)-1], "program="), `"`)] = true
		}
		return "", nil
	}
	dir := t.TempDir()
	exe := func(v string) string {
		p := filepath.Join(dir, "Chat", v, "Chat.exe")
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, nil, 0o644)
		return p
	}
	oldExe, newExe := exe("app-1.0.1"), exe("app-1.0.2")
	b := &Backend{DataDir: dir, Emit: func(string, any) {}, status: M{"state": "off"}, state: M{"settings": Merge(defaultSettings(), M{"guard": normalizeGuard(M{"on": true, "apps": L{M{"exe": "Chat.exe", "path": oldExe}}})})}}
	b.zapret, b.core, b.stats, b.kill = newZapret(b), &Core{Dir: dir}, &Stats{}, &KillSwitch{GetSaved: func() L { return nil }}
	blocked := func(want int, what string) {
		t.Helper()
		mu.Lock()
		defer mu.Unlock()
		if len(rules) != want {
			t.Fatalf("%s: закрыто %v, ожидал %d", what, rules, want)
		}
	}
	waitGuard(b.guardSync())
	blocked(2, "не подключено: закрыты обе версии")
	n := calls
	waitGuard(b.guardSync())
	if calls != n {
		t.Error("повтор той же просьбы не должен трогать брандмауэр")
	}
	b.status = M{"state": "on", "tun": true}
	waitGuard(b.guardSync())
	blocked(0, "подключено с TUN")
	b.status = M{"state": "on", "tun": false}
	waitGuard(b.guardSync())
	blocked(2, "подключено без TUN")
	b.guardFree.Store(true)
	waitGuard(b.guardSync())
	blocked(0, "пущено вручную")
	b.status = M{"state": "off"}
	_ = os.Remove(oldExe)
	waitGuard(b.guardSync())
	blocked(1, "программа обновилась: старого файла нет")
	if !rules[newExe] || b.guardFree.Load() {
		t.Error("закрыт не тот файл")
	}
	// снятие пришло, пока блокировка ещё ставится: она не должна «залипнуть»
	b.status = M{"state": "on", "tun": true}
	waitGuard(b.guardSync())
	guardMu.Lock()
	first := b.guardFirewall(true)
	last := b.guardFirewall(false)
	guardMu.Unlock()
	waitGuard(first)
	waitGuard(last)
	blocked(0, "быстрое включение и выключение")
}
