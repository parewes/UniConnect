package app

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	. "github.com/parewes/UniConnect/desktop/logic"
)

func TestLeftProxy(t *testing.T) {
	ours := M{"enable": true, "server": "127.0.0.1:10809", "override": "<local>"}
	state := M{"proxyOwned": true, "proxyPrev": M{"enable": true, "server": "corp:1", "override": nil}, "proxySet": M{"server": "127.0.0.1:10809"}}
	if next := leftProxy(state, ours); !Truthy(next["enable"]) || Str(next["server"]) != "corp:1" {
		t.Errorf("прокси пользователя не вернулся: %v", next)
	}
	if next := leftProxy(state, M{"enable": true, "server": "127.0.0.1:7890"}); next != nil {
		t.Errorf("чужой прокси затёрт: %v", next)
	}
	if next := leftProxy(Merge(state, M{"proxyOwned": false}), ours); next != nil {
		t.Errorf("программа уже сняла прокси сама, а сторож пишет %v", next)
	}
	if next := leftProxy(M{}, ours); next != nil {
		t.Errorf("настроек нет, а сторож пишет %v", next)
	}
}

func TestProxyNeeded(t *testing.T) {
	b := testBackend(t, nil)
	set := func(p M) M { return Merge(b.settings(), p) }
	for name, x := range map[string]struct {
		set       M
		tun, want bool
	}{
		"VPN включён":                     {set(M{"mainOff": false}), false, true},
		"VPN включён, TUN":                {set(M{"mainOff": false}), true, true},
		"VPN выключен":                    {set(M{"mainOff": true}), false, false},
		"VPN выключен, TUN":               {set(M{"mainOff": true}), true, false},
		"прокси выключен в настройках":    {set(M{"systemProxy": false}), false, false},
		"VPN выключен, но защищены сайты": {set(M{"mainOff": true, "guard": M{"on": true, "domains": L{"example.com"}}}), false, true},
		"то же с TUN: он защищает и так":  {set(M{"mainOff": true, "guard": M{"on": true, "domains": L{"example.com"}}}), true, false},
	} {
		if got := b.proxyNeeded(x.set, x.tun); got != x.want {
			t.Errorf("%s: %v", name, got)
		}
	}
	b.settings()["serviceSets"] = M{"youtube": "proxy"} // свой маршрут через VPN работает и при выключенной кнопке
	if !b.proxyNeeded(set(M{"mainOff": true}), false) || b.proxyNeeded(set(M{"mainOff": true}), true) {
		t.Error("маршрут без TUN остался без прокси, или с TUN прокси лишний")
	}
}

// Сторож на подставных параметрах Windows; настоящие проверяет tools/smoke -proxy.
func TestGuardProxy(t *testing.T) {
	saved := winProxy
	defer func() { winProxy = saved }()
	var reg M
	armed := true
	winProxy = proxyIO{read: func() (M, error) { return Merge(reg), nil }, write: func(m M) error { reg = Merge(m); return nil }, arm: func(on bool) { armed = on }}
	dir := t.TempDir()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	dead := l.Addr().String()
	_ = l.Close() // на этом адресе уже никто не отвечает
	if err := saveJSON(filepath.Join(dir, "state.json"), M{"proxyOwned": true, "proxyPrev": M{"enable": false}, "proxySet": M{"server": dead}}); err != nil {
		t.Fatal(err)
	}
	reg = M{"enable": true, "server": dead}
	if msg := GuardProxy(dir, -1, func() bool { return true }); msg != "" || !Truthy(reg["enable"]) {
		t.Errorf("новая копия программы работает, а сторож вмешался: %q %v", msg, reg)
	}
	if msg := GuardProxy(dir, -1, func() bool { return false }); !strings.Contains(msg, "возвращён") || Truthy(reg["enable"]) || reg["server"] != nil || armed {
		t.Errorf("прокси остался: %q %v", msg, reg)
	}
	before, _ := os.ReadFile(filepath.Join(dir, "state.json"))
	if len(before) == 0 || !Truthy(loadJSON(filepath.Join(dir, "state.json"))["proxyOwned"]) {
		t.Error("сторож изменил state.json")
	}
}

func TestNoProxyWhileQuitting(t *testing.T) {
	if !isWindows {
		t.Skip("только Windows")
	}
	saved := winProxy
	defer func() { winProxy = saved }()
	reg := M{"enable": false}
	winProxy = proxyIO{read: func() (M, error) { return Merge(reg), nil }, write: func(m M) error { reg = Merge(m); return nil }}
	b := testBackend(t, nil)
	b.quitting.Store(true)
	if _, err := b.takeProxy(10809, 10808); err != nil || Truthy(reg["enable"]) {
		t.Errorf("при выходе прокси включился: %v %v", reg, err)
	}
}
