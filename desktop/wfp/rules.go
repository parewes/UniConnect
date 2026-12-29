// Package wfp закрывает прямой выход в интернет, чтобы программы не показали настоящий IP:
//   - Open — на то время, пока ядро VPN перезапускается и туннеля нет: закрыто всё, кроме ядра и домашней сети;
//   - Seal — всё время, пока VPN работает: закрыты сами сетевые карты. Туннель это не задевает, а если ядро внезапно
//     упадёт, программам некуда идти, ещё пока мы об этом не узнали.
//
// Фильтры ставятся через Windows Filtering Platform в «динамической» сессии: Windows сама убирает их, когда сессия закрыта или
// программа завершилась, — после сбоя ничего не остаётся. Правила брандмауэра Windows не меняются.
//
// Обёртка над WFP (types_*, syscall_*, zsyscall_*) — из WireGuard for Windows, лицензия MIT (LICENSE-wireguard-windows.txt).
package wfp

import (
	"net/netip"
	"slices"
	"strings"
)

// rule — одно правило для исходящих соединений. Срабатывает правило с наибольшим весом.
type rule struct {
	name     string
	weight   uint8
	block    bool
	app      string // путь к программе
	loopback bool
	again    bool     // соединение, которое уже было открыто, когда фильтры поставили или сменили
	cards    []uint64 // сетевые карты (LUID), через которые оно идёт
	port     uint16   // порт назначения
	protos   []uint8  // протоколы: TCP, UDP, ICMP
	nets     []netip.Prefix
}

const (
	icmp4 = 1
	tcp   = 6
	udp   = 17
	icmp6 = 58
)

func nets(list ...string) (out []netip.Prefix) {
	for _, s := range list {
		out = append(out, netip.MustParsePrefix(s))
	}
	return
}

// Домашняя сеть: принтер, роутер, получение адреса. Настоящий IP она никому не показывает.
var localNets = nets("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16", "224.0.0.0/4", "255.255.255.255/32",
	"fe80::/10", "fc00::/7", "ff00::/8")

// rulesFor — кому что можно, пока туннеля нет: программам из allow — всё, остальным — только этот компьютер, домашняя
// сеть (причём без DNS роутера: он спросил бы сайты у провайдера) и past — сети, которые и при работающем VPN идут мимо него:
// их соединения, например игры с античитом, рвать незачем.
func rulesFor(allow []string, past []netip.Prefix) []rule {
	out := []rule{{name: "loopback", weight: 15, loopback: true}}
	for _, p := range allow {
		out = append(out, rule{name: "VPN core", weight: 15, app: p})
	}
	if len(past) > 0 {
		out = append(out, rule{name: "always past the VPN", weight: 12, nets: past})
	}
	return append(out,
		rule{name: "DNS", weight: 14, block: true, port: 53, protos: []uint8{udp, tcp}},
		rule{name: "local network", weight: 12, nets: localNets},
		rule{name: "everything else", block: true})
}

// sealRules — кому что можно, пока VPN работает. Закрыты только сетевые карты cards: соединения через туннель, другие VPN и
// виртуальные машины здесь ни при чём. Через карты по-прежнему ходят ядро и UniConnect (allow), домашняя сеть, сети, которые идут
// мимо туннеля (past) или записаны в маршрутах самих карт (near), и TCP-соединения, открытые до включения VPN: оборвать их значило бы
// подвесить программы. Настоящий IP они уже показали, а соединение из туннеля на карту перейти не может: у него другой адрес.
// ping — программа ping: ею UniConnect измеряет задержку до сервера.
func sealRules(allow []string, ping string, past, near []netip.Prefix, cards []uint64) []rule {
	out := []rule{{name: "loopback", weight: 15, loopback: true}, {name: "address of the computer", weight: 15, port: 67, protos: []uint8{udp}}}
	for _, p := range allow {
		out = append(out, rule{name: "VPN core", weight: 15, app: p})
	}
	if ping != "" {
		out = append(out, rule{name: "ping", weight: 15, app: ping, protos: []uint8{icmp4, icmp6}})
	}
	if len(past) > 0 {
		out = append(out, rule{name: "always past the VPN", weight: 12, nets: past})
	}
	if len(near) > 0 {
		out = append(out, rule{name: "networks of the cards", weight: 12, nets: near})
	}
	return append(out,
		rule{name: "DNS", weight: 14, block: true, port: 53, protos: []uint8{udp, tcp}, cards: cards},
		rule{name: "open already", weight: 13, again: true, protos: []uint8{tcp}},
		rule{name: "local network", weight: 12, nets: localNets},
		rule{name: "network cards", block: true, cards: cards})
}

// ---------- какие карты закрывать ----------

// netIf — сетевой интерфейс, netRoute — строка таблицы маршрутов Windows.
type netIf struct {
	name             string
	luid             uint64
	kind             uint32 // тип по IANA
	hardware, filter bool
}

type netRoute struct {
	luid uint64
	to   netip.Prefix
}

// OwnTunnel — так начинаются имена адаптеров UniConnect. Его карту закрывать нельзя ни при каких условиях.
const OwnTunnel = "tun_uniconnect"

const (
	ifLoopback = 24
	ifVirtual  = 53  // Wintun: наш туннель, WireGuard и другие VPN
	ifTunnel   = 131 // Teredo, 6to4
)

// pick — через какие карты можно выйти в интернет мимо VPN: настоящие (в том числе ещё не подключённые) и те, у которых есть
// маршрут по умолчанию. near — сети, до которых и при работающем туннеле ходят прямо через эти карты. Маршруты самого туннеля сюда
// не попадают: в них записан почти весь интернет.
func pick(ifs []netIf, routes []netRoute) (cards []uint64, near []netip.Prefix) {
	out := map[uint64]bool{}
	for _, r := range routes {
		if r.to.Bits() == 0 {
			out[r.luid] = true
		}
	}
	mine := map[uint64]bool{}
	for _, i := range ifs {
		if i.filter || i.kind == ifLoopback || i.kind == ifVirtual || i.kind == ifTunnel || strings.HasPrefix(strings.ToLower(i.name), OwnTunnel) ||
			!i.hardware && !out[i.luid] || mine[i.luid] {
			continue
		}
		mine[i.luid] = true
		cards = append(cards, i.luid)
	}
	for _, r := range routes {
		n := r.to.Masked()
		least := 8 // шире — это уже не сеть карты, а «почти весь интернет» по-другому
		if n.Addr().Is6() {
			least = 16
		}
		if mine[r.luid] && n.Bits() >= least && !slices.ContainsFunc(localNets, func(l netip.Prefix) bool { return covers(l, n) }) {
			near = append(near, n)
		}
	}
	slices.Sort(cards)
	slices.SortFunc(near, func(a, b netip.Prefix) int { // широкая сеть раньше тех, что внутри неё
		if c := a.Addr().Compare(b.Addr()); c != 0 {
			return c
		}
		return a.Bits() - b.Bits()
	})
	wide := near[:0]
	for _, n := range near {
		if len(wide) == 0 || !covers(wide[len(wide)-1], n) {
			wide = append(wide, n)
		}
	}
	return cards, wide
}

// covers — вся сеть n лежит внутри l.
func covers(l, n netip.Prefix) bool { return l.Bits() <= n.Bits() && l.Contains(n.Addr()) }
