//go:build !windows

package app

import "net"

// bindDirect — на Linux и macOS достаточно адреса физического адаптера.
func bindDirect(d *net.Dialer, local, network string) {
	if local != "" {
		d.LocalAddr = localAddr(local, network)
	}
}

func localAddr(local, network string) net.Addr {
	if network == "udp" {
		return &net.UDPAddr{IP: net.ParseIP(local)}
	}
	return &net.TCPAddr{IP: net.ParseIP(local)}
}
