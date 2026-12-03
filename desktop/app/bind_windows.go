//go:build windows

package app

import (
	"net"
	"strings"
	"syscall"
)

// IP_UNICAST_IF / IPV6_UNICAST_IF: сокет уходит через указанный адаптер, даже когда маршрут по умолчанию — TUN.
// Так проверки «напрямую» (пинг серверов, диагностика) идут мимо VPN по-настоящему, а не через туннель.
const ipUnicastIf = 31

// bindDirect — привязать соединение к физическому адаптеру с адресом local (или к первому физическому).
func bindDirect(d *net.Dialer, local, network string) {
	idx := 0
	for _, it := range physicalInterfaces() {
		if local == "" || it.address == local {
			idx = it.index
			break
		}
	}
	if idx == 0 {
		if local != "" {
			d.LocalAddr = localAddr(local, network)
		}
		return
	}
	d.Control = func(network, _ string, c syscall.RawConn) error {
		var serr error
		err := c.Control(func(fd uintptr) {
			h := syscall.Handle(fd)
			if strings.HasSuffix(network, "6") {
				serr = syscall.SetsockoptInt(h, syscall.IPPROTO_IPV6, ipUnicastIf, idx)
				return
			}
			// для IPv4 номер адаптера передаётся в сетевом порядке байт
			v := uint32(idx)
			serr = syscall.SetsockoptInt(h, syscall.IPPROTO_IP, ipUnicastIf, int(int32(v>>24|(v>>8)&0xff00|(v<<8)&0xff0000|v<<24)))
		})
		if err != nil {
			return err
		}
		return serr
	}
}

func localAddr(local, network string) net.Addr {
	if network == "udp" {
		return &net.UDPAddr{IP: net.ParseIP(local)}
	}
	return &net.TCPAddr{IP: net.ParseIP(local)}
}
