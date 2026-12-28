package wfp

import (
	"net/netip"
	"slices"
	"testing"
)

const core = `C:\UniConnect\uniconnect-core.exe`

// allowed — что решат правила: выигрывает подходящее с наибольшим весом.
func allowed(app, dst string, port uint16) bool {
	ip := netip.MustParseAddr(dst)
	best, ok := -1, true
	for _, r := range rulesFor([]string{core}, nets("198.51.100.0/24", "2001:db8:5::/48")) {
		if r.loopback && !ip.IsLoopback() || r.app != "" && r.app != app || r.port != 0 && r.port != port ||
			len(r.nets) > 0 && !slices.ContainsFunc(r.nets, func(n netip.Prefix) bool { return n.Contains(ip) }) {
			continue
		}
		if int(r.weight) > best {
			best, ok = int(r.weight), !r.block
		}
	}
	return ok
}

func TestRules(t *testing.T) {
	const browser = `C:\browser.exe`
	for _, c := range []struct {
		app, dst string
		port     uint16
		want     bool
	}{
		{core, "203.0.113.5", 443, true}, // ядро соединяется с сервером
		{core, "192.168.1.1", 53, true},  // и ищет его адрес
		{browser, "203.0.113.5", 443, false},
		{browser, "2001:db8::1", 443, false},
		{browser, "127.0.0.1", 17890, true}, // локальный прокси
		{browser, "127.0.0.1", 53, true},
		{browser, "::1", 80, true},
		{browser, "192.168.1.20", 445, true}, // домашняя сеть
		{browser, "192.168.1.1", 53, false},  // DNS роутера спросил бы провайдера
		{browser, "fe80::1", 546, true},
		{browser, "fe80::1", 53, false},
		{browser, "255.255.255.255", 67, true}, // адрес в сети
		{browser, "172.15.0.1", 80, false},
		{browser, "172.31.0.1", 80, true},
		{browser, "198.51.100.7", 443, true}, // эта сеть и так идёт мимо VPN
		{browser, "2001:db8:5::1", 443, true},
		{browser, "198.51.100.7", 53, false},
	} {
		if got := allowed(c.app, c.dst, c.port); got != c.want {
			t.Errorf("%s → %s:%d: %v, а должно быть %v", c.app, c.dst, c.port, got, c.want)
		}
	}
	if n := len(rulesFor(nil, nil)); n != 4 {
		t.Error(n)
	}
}
