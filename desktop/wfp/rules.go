// Package wfp закрывает прямой выход в интернет на то время, пока ядро VPN перезапускается: туннеля в эти секунды нет, и
// программы пошли бы напрямую, показав настоящий IP. Фильтры ставятся через Windows Filtering Platform в «динамической»
// сессии: Windows сама убирает их, когда сессия закрыта или программа завершилась, — после сбоя ничего не остаётся.
// Правила брандмауэра Windows не меняются.
//
// Обёртка над WFP (types_*, syscall_*, zsyscall_*) — из WireGuard for Windows, лицензия MIT (LICENSE-wireguard-windows.txt).
package wfp

import "net/netip"

// rule — одно правило для исходящих соединений. Срабатывает правило с наибольшим весом.
type rule struct {
	name     string
	weight   uint8
	block    bool
	app      string // путь к программе
	loopback bool
	port     uint16 // порт назначения
	nets     []netip.Prefix
}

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
		rule{name: "DNS", weight: 14, block: true, port: 53},
		rule{name: "local network", weight: 12, nets: localNets},
		rule{name: "everything else", block: true})
}
