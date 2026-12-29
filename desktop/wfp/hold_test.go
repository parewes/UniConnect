package wfp

import (
	"net/netip"
	"slices"
	"testing"
)

const core = `C:\UniConnect\uniconnect-core.exe`

// allowed — что решат правила: выигрывает подходящее с наибольшим весом.
func allowed(app, dst string, port uint16) bool {
	return decide(rulesFor([]string{core}, nets("198.51.100.0/24", "2001:db8:5::/48")), app, dst, port, tcp, 0, false)
}

// decide — то же для любого набора правил. card — карта, через которую идёт соединение, again — оно было открыто раньше фильтров.
func decide(rules []rule, app, dst string, port uint16, proto uint8, card uint64, again bool) bool {
	ip := netip.MustParseAddr(dst)
	best, ok := -1, true
	for _, r := range rules {
		if r.loopback && !ip.IsLoopback() || r.app != "" && r.app != app || r.port != 0 && r.port != port || r.again && !again ||
			len(r.cards) > 0 && !slices.Contains(r.cards, card) || len(r.protos) > 0 && !slices.Contains(r.protos, proto) ||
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

// Пока VPN работает: через сетевые карты — только своё, через туннель — всё.
func TestSealRules(t *testing.T) {
	const browser, mesh, ping = `C:\browser.exe`, `C:\tailscaled.exe`, `C:\Windows\System32\PING.EXE`
	const tunnel, ethernet, wifi, other = 1, 2, 3, 4
	rules := sealRules([]string{core, mesh}, ping, nets("198.51.100.0/24"), nets("203.0.113.0/28", "2001:db8:7::/64"), []uint64{ethernet, wifi})
	for _, c := range []struct {
		app, dst string
		port     uint16
		proto    uint8
		card     uint64
		again    bool
		want     bool
	}{
		{browser, "93.184.216.34", 443, tcp, tunnel, false, true}, // обычная работа: всё через туннель
		{browser, "93.184.216.34", 443, udp, tunnel, false, true},
		{browser, "198.18.0.2", 53, udp, tunnel, false, true},
		{browser, "93.184.216.34", 443, tcp, ethernet, false, false}, // туннель пропал, или программа сама привязалась к карте
		{browser, "93.184.216.34", 443, udp, wifi, false, false},
		{browser, "2606:4700::1", 443, tcp, wifi, false, false},
		{browser, "93.184.216.34", 443, tcp, ethernet, true, true},  // соединение, открытое до VPN, не рвём
		{browser, "93.184.216.34", 443, udp, ethernet, true, false}, // а UDP мог перейти на карту из туннеля
		{browser, "93.184.216.34", 53, tcp, ethernet, true, false},
		{browser, "93.184.216.34", 443, tcp, other, false, true}, // виртуальная машина, другой VPN
		{browser, "192.168.1.20", 445, tcp, ethernet, false, true},
		{browser, "192.168.1.1", 53, udp, ethernet, false, false},
		{browser, "224.0.0.251", 5353, udp, ethernet, false, true},
		{browser, "fe80::1", 546, udp, ethernet, false, true},
		{browser, "255.255.255.255", 67, udp, ethernet, false, true}, // адрес в сети
		{browser, "203.0.113.1", 67, udp, ethernet, false, true},
		{browser, "93.184.216.34", 67, tcp, ethernet, false, false},
		{browser, "198.51.100.7", 27015, udp, ethernet, false, true}, // исключено пользователем или игра с античитом
		{browser, "203.0.113.5", 80, tcp, ethernet, false, true},     // сеть самой карты
		{browser, "2001:db8:7::9", 80, tcp, ethernet, false, true},
		{browser, "2001:db8:8::9", 80, tcp, ethernet, false, false},
		{core, "93.184.216.34", 443, tcp, ethernet, false, true},
		{core, "77.88.8.8", 53, udp, ethernet, false, true},
		{mesh, "93.184.216.34", 41641, udp, wifi, false, true},
		{ping, "93.184.216.34", 0, icmp4, ethernet, false, true},
		{ping, "93.184.216.34", 443, tcp, ethernet, false, false},
		{browser, "93.184.216.34", 0, icmp4, ethernet, false, false},
		{browser, "127.0.0.1", 10809, tcp, ethernet, false, true},
	} {
		if got := decide(rules, c.app, c.dst, c.port, c.proto, c.card, c.again); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
	for _, r := range rules {
		if r.block && len(r.cards) == 0 {
			t.Errorf("«%s» закрывает и туннель", r.name)
		}
	}
}

func TestPick(t *testing.T) {
	ifs := []netIf{
		{name: "Loopback Pseudo-Interface 1", luid: 1, kind: ifLoopback},
		{name: "Ethernet", luid: 2, kind: 6, hardware: true},
		{name: "Ethernet-WFP Native MAC Layer LightWeight Filter-0000", luid: 20, kind: 6, hardware: true, filter: true},
		{name: "Wi-Fi", luid: 3, kind: 71, hardware: true}, // выключен, но его могут включить
		{name: "vEthernet (External)", luid: 4, kind: 6},   // настоящая карта отдана Hyper-V, выход через него
		{name: "vEthernet (Default Switch)", luid: 5, kind: 6},
		{name: "tun_uniconnect2", luid: 6, kind: ifVirtual},
		{name: "Tun_UniConnect", luid: 7, kind: 6, hardware: true}, // даже если Windows назовёт его настоящим
		{name: "wg0", luid: 8, kind: ifVirtual, hardware: true},
		{name: "Teredo", luid: 9, kind: ifTunnel},
		{name: "PPPoE", luid: 10, kind: 23},
	}
	p := netip.MustParsePrefix
	routes := []netRoute{
		{2, p("0.0.0.0/0")}, {4, p("0.0.0.0/0")}, {6, p("0.0.0.0/1")}, {6, p("8.0.0.0/7")}, {7, p("0.0.0.0/0")}, {8, p("0.0.0.0/0")}, {10, p("0.0.0.0/0")}, {3, p("::/0")},
		{2, p("192.168.1.0/24")}, {2, p("192.168.1.5/32")}, {2, p("224.0.0.0/4")}, {2, p("255.255.255.255/32")}, {2, p("fe80::/64")},
		{2, p("203.0.113.7/32")}, {2, p("203.0.113.0/28")}, {2, p("203.0.113.15/32")}, // своя сеть с настоящими адресами
		{3, p("2001:db8:7::/64")}, {3, p("2000::/3")}, {2, p("128.0.0.0/1")}, {2, p("64.0.0.0/7")},
		{4, p("168.63.129.16/32")}, {4, p("203.0.113.0/28")},
	}
	cards, near := pick(ifs, routes)
	if want := []uint64{2, 3, 4, 10}; !slices.Equal(cards, want) {
		t.Errorf("карты %v, а должны быть %v", cards, want)
	}
	if want := nets("168.63.129.16/32", "203.0.113.0/28", "2001:db8:7::/64"); !slices.Equal(near, want) {
		t.Errorf("сети %v, а должны быть %v", near, want)
	}
	if cards, near := pick(nil, routes); cards != nil || len(near) != 0 {
		t.Errorf("%v %v", cards, near)
	}
}
