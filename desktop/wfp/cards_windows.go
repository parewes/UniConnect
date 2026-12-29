package wfp

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Cards — сетевые карты этого компьютера, через которые можно выйти в интернет мимо VPN, и сети, доступные прямо через них.
func Cards() (cards []uint64, near []netip.Prefix, err error) {
	var ifs *windows.MibIfTable2
	if err := windows.GetIfTable2Ex(windows.MibIfTableNormalWithoutStatistics, &ifs); err != nil {
		if err := windows.GetIfTable2Ex(windows.MibIfTableNormal, &ifs); err != nil { // Windows 10 до 1703
			return nil, nil, fmt.Errorf("GetIfTable2Ex: %w", err)
		}
	}
	defer windows.FreeMibTable(unsafe.Pointer(ifs))
	var table *windows.MibIpForwardTable2
	if err := windows.GetIpForwardTable2(windows.AF_UNSPEC, &table); err != nil {
		return nil, nil, fmt.Errorf("GetIpForwardTable2: %w", err)
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))

	var list []netIf
	rows := unsafe.Slice(&ifs.Table[0], ifs.NumEntries)
	for i := range rows { // строка таблицы большая: без копий
		r := &rows[i]
		list = append(list, netIf{name: windows.UTF16ToString(r.Alias[:]), luid: r.InterfaceLuid, kind: r.Type, hardware: r.InterfaceAndOperStatusFlags&1 != 0, filter: r.InterfaceAndOperStatusFlags&2 != 0})
	}
	var routes []netRoute
	for _, r := range table.Rows() {
		if a, ok := addrOf(&r.DestinationPrefix.Prefix); ok {
			if p, err := a.Prefix(int(r.DestinationPrefix.PrefixLength)); err == nil {
				routes = append(routes, netRoute{r.InterfaceLuid, p})
			}
		}
	}
	cards, near = pick(list, routes)
	return cards, near, nil
}

// addrOf — адрес из SOCKADDR_INET: семейство, порт, дальше четыре байта IPv4 или метка потока и шестнадцать байт IPv6.
func addrOf(s *windows.RawSockaddrInet) (netip.Addr, bool) {
	var b [24]byte
	for i, w := range s.Data {
		binary.NativeEndian.PutUint32(b[4*i:], w)
	}
	switch s.Family {
	case windows.AF_INET:
		return netip.AddrFrom4([4]byte(b[:4])), true
	case windows.AF_INET6:
		return netip.AddrFrom16([16]byte(b[4:20])), true
	}
	return netip.Addr{}, false
}
