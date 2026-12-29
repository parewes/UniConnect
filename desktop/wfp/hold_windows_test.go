package wfp

import (
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/parewes/UniConnect/desktop/tools/pktmon"
)

// Фильтры здесь не ставятся: проверяется, во что превращаются правила.
func TestConditions(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rulesFor([]string{exe}, nil) {
		for _, v6 := range []bool{false, true} {
			conds, keep, free, err := conditions(r, v6)
			if err != nil {
				t.Fatalf("%s: %v", r.name, err)
			}
			switch {
			case r.app != "":
				blob := *keep[0].(**wtFwpByteBlob)
				path := windows.UTF16PtrToString((*uint16)(unsafe.Pointer(blob.data)))
				if len(conds) != 1 || !strings.HasPrefix(path, `\device\`) || !strings.HasSuffix(path, strings.ToLower(imagePath(exe)[3:])) || strings.Contains(path, "~") {
					t.Errorf("программа: %q", path)
				}
			case r.loopback:
				if len(conds) != 1 || conds[0].conditionValue.value != 1 {
					t.Errorf("%+v", conds)
				}
			case r.port != 0:
				if len(conds) != 3 || conds[0].conditionValue.value != 53 || conds[1].conditionValue.value != 17 || conds[2].conditionValue.value != 6 {
					t.Errorf("%+v", conds)
				}
			case r.nets != nil:
				if want := map[bool]int{false: 6, true: 3}[v6]; len(conds) != want || len(keep) != want {
					t.Errorf("сетей %d, а не %d", len(conds), want)
				}
			default:
				if len(conds) != 0 || !r.block || r.weight != 0 {
					t.Errorf("%+v", r)
				}
			}
			free()
		}
	}
	for _, r := range sealRules([]string{exe}, nil, nil, []uint64{7, 1 << 40}) {
		conds, keep, free, err := conditions(r, false)
		if err != nil {
			t.Fatalf("%s: %v", r.name, err)
		}
		var cards []uint64
		for _, k := range keep {
			if id, ok := k.(*uint64); ok {
				cards = append(cards, *id)
				if !slices.ContainsFunc(conds, func(c wtFwpmFilterCondition0) bool {
					return c.fieldKey == cFWPM_CONDITION_IP_LOCAL_INTERFACE && c.conditionValue._type == cFWP_UINT64 && c.conditionValue.value == uintptr(unsafe.Pointer(id))
				}) {
					t.Errorf("%s: %+v", r.name, conds)
				}
			}
		}
		if want := map[bool][]uint64{true: {7, 1 << 40}}[r.block]; !slices.Equal(cards, want) {
			t.Errorf("%s: карты %v, а должны быть %v", r.name, cards, want)
		}
		free()
	}
	if _, err := Seal([]string{exe}, nil, nil, nil); err == nil {
		t.Error("без списка карт фильтры закрыли бы и туннель")
	}
	_, keep, _, _ := conditions(rule{nets: []netip.Prefix{netip.MustParsePrefix("172.16.0.0/12")}}, false)
	if m := keep[0].(*wtFwpV4AddrAndMask); m.addr != 0xAC100000 || m.mask != 0xFFF00000 {
		t.Errorf("%x %x", m.addr, m.mask)
	}
	_, keep, _, _ = conditions(rule{nets: []netip.Prefix{netip.MustParsePrefix("fe80::/10")}}, true)
	if m := keep[0].(*wtFwpV6AddrAndMask); m.addr[0] != 0xfe || m.addr[1] != 0x80 || m.prefixLength != 10 {
		t.Errorf("%+v", m)
	}
}

// Настоящие фильтры: на секунды закрывают интернет всей машине, поэтому только на тестовой.
// Запуск: UNICONNECT_WFP=1 go test ./wfp -run HoldForReal (нужны права администратора и интернет)
func TestHoldForReal(t *testing.T) {
	if os.Getenv("UNICONNECT_WFP") == "" {
		t.Skip("не задан UNICONNECT_WFP")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	reach := func() error {
		c, err := net.DialTimeout("tcp4", "1.1.1.1:80", 4*time.Second)
		if err == nil {
			_ = c.Close()
		}
		return err
	}
	if err := reach(); err != nil {
		t.Fatalf("интернета нет и без фильтров: %v", err)
	}
	old, err := net.DialTimeout("tcp4", "1.1.1.1:80", 4*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	t0 := time.Now()
	h, err := Open([]string{other}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	t.Logf("фильтры стоят через %v", time.Since(t0))
	if reach() == nil {
		t.Error("прямой выход открыт")
	}
	answers := func(c net.Conn) bool {
		_ = c.SetDeadline(time.Now().Add(3 * time.Second))
		_, _ = io.WriteString(c, "GET / HTTP/1.1\r\nHost: 1.1.1.1\r\n\r\n")
		n, _ := c.Read(make([]byte, 100))
		return n > 0
	}
	if answers(old) {
		t.Error("соединение, открытое до фильтров, работает напрямую")
	}
	if c, err := net.DialTimeout("tcp4", l.Addr().String(), 2*time.Second); err != nil {
		t.Errorf("закрыт и сам компьютер: %v", err)
	} else {
		_ = c.Close()
	}
	t0 = time.Now()
	h.Close()
	if err := reach(); err != nil {
		t.Errorf("после снятия интернета нет: %v", err)
	}
	t.Logf("сняты через %v", time.Since(t0))

	h, err = Open([]string{self}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := reach(); err != nil {
		t.Errorf("закрыт выход и программе, которой можно: %v\n%s\n%s", err, self, imagePath(self))
	}
	h.Close()

	// Сеть, которая и так идёт мимо VPN: ни новые, ни открытые соединения не задеты
	if old, err = net.DialTimeout("tcp4", "1.1.1.1:80", 4*time.Second); err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	if h, err = Open([]string{other}, nets("1.1.1.0/24")); err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	if err := reach(); err != nil || !answers(old) {
		t.Errorf("задета сеть, которая идёт мимо VPN: %v", err)
	}
	if c, err := net.DialTimeout("tcp4", "1.0.0.1:80", 2*time.Second); err == nil {
		_ = c.Close()
		t.Error("остальные сети открыты")
	}
}

// Карта, через которую эта машина выходит в интернет, должна быть в списке.
func TestCards(t *testing.T) {
	t0 := time.Now()
	cards, near, err := Cards()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("за %v: карт %d, рядом сети %v", time.Since(t0).Round(100*time.Microsecond), len(cards), near)
	c, err := net.Dial("udp4", "1.1.1.1:53") // ничего не отправляет, только выбирает карту
	if err != nil {
		t.Skip("сети нет: ", err)
	}
	defer c.Close()
	ip := c.LocalAddr().(*net.UDPAddr).IP
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		addrs, _ := i.Addrs()
		if !slices.ContainsFunc(addrs, func(a net.Addr) bool { return a.(*net.IPNet).IP.Equal(ip) }) {
			continue
		}
		row := windows.MibIfRow2{InterfaceIndex: uint32(i.Index)}
		if err := windows.GetIfEntry2Ex(windows.MibIfEntryNormal, &row); err != nil {
			t.Fatal(err)
		}
		if row.Type == 53 { // включён VPN: выход идёт через его адаптер, а в списке его быть и не должно
			if slices.Contains(cards, row.InterfaceLuid) {
				t.Errorf("%s: туннель попал в список карт, которые закрываются", i.Name)
			}
			t.Skip("включён VPN: ", i.Name)
		}
		if !slices.Contains(cards, row.InterfaceLuid) {
			t.Errorf("%s (тип %d, флаги %x) не в списке", i.Name, row.Type, row.InterfaceAndOperStatusFlags)
		}
		return
	}
	t.Errorf("карта с адресом %v не нашлась", ip)
}

// Настоящие фильтры на сетевых картах: то, что остаётся программам, когда туннель пропал. Запуск — как у TestHoldForReal.
func TestSealForReal(t *testing.T) {
	if os.Getenv("UNICONNECT_WFP") == "" {
		t.Skip("не задан UNICONNECT_WFP")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	cards, near, err := Cards()
	if err != nil {
		t.Fatal(err)
	}
	reach := func(addr string) error {
		c, err := net.DialTimeout("tcp4", addr, 4*time.Second)
		if err == nil {
			_ = c.Close()
		}
		return err
	}
	answers := func(c net.Conn) bool {
		_ = c.SetDeadline(time.Now().Add(4 * time.Second))
		if _, err := io.WriteString(c, "GET / HTTP/1.1\r\nHost: 1.1.1.1\r\n\r\n"); err != nil {
			return false
		}
		n, _ := c.Read(make([]byte, 4096))
		return n > 0
	}
	clock := func(c net.Conn) bool { // время по UDP: так же ходят звонки и QUIC
		for range 4 {
			_, _ = c.Write(append([]byte{0x23}, make([]byte, 47)...))
			_ = c.SetReadDeadline(time.Now().Add(700 * time.Millisecond))
			if n, _ := c.Read(make([]byte, 100)); n >= 48 {
				return true
			}
		}
		return false
	}
	route, err := net.Dial("udp4", "1.1.1.1:53")
	if err != nil {
		t.Fatal(err)
	}
	card, err := pktmon.CardOf(route.LocalAddr().(*net.UDPAddr).IP)
	_ = route.Close()
	if err != nil {
		t.Fatal(err)
	}
	// sent — сколько пакетов ICMP вышло через карту. Ответа облако не пропустит, а о выброшенном пакете Windows не сообщает
	sent := func(send func() error) int {
		t.Helper()
		c, err := pktmon.Start(t.TempDir(), card, "8.8.4.4")
		if err != nil {
			t.Fatal(err)
		}
		if err := send(); err != nil {
			t.Error(err)
		}
		time.Sleep(300 * time.Millisecond)
		lines, err := c.Stop()
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range lines {
			t.Log(l)
		}
		return len(lines)
	}
	raw := func() error { // так задержку меряет UniConnect
		c, err := net.ListenPacket("ip4:icmp", "0.0.0.0")
		if err != nil {
			return err
		}
		defer c.Close()
		_, err = c.WriteTo([]byte{8, 0, 0xf7, 0xfe, 0, 1, 0, 0}, &net.IPAddr{IP: net.IPv4(8, 8, 4, 4)})
		return err
	}
	ping := func() error { _ = exec.Command("ping", "-n", "1", "-w", "500", "8.8.4.4").Run(); return nil }
	old, err := net.DialTimeout("tcp4", "1.1.1.1:80", 4*time.Second)
	if err != nil {
		t.Fatalf("интернета нет и без фильтров: %v", err)
	}
	defer old.Close()
	call, err := net.Dial("udp4", "162.159.200.1:123")
	if err != nil {
		t.Fatal(err)
	}
	defer call.Close()
	if !answers(old) || !clock(call) {
		t.Fatal("проверочные адреса не отвечают и без фильтров")
	}
	if a, b := sent(raw), sent(ping); a == 0 || b == 0 {
		t.Fatalf("захват не видит ICMP и без фильтров: %d, %d", a, b)
	}
	wire := reach("168.63.129.16:80") // служебный адрес Azure: к нему у карты отдельный маршрут

	t0 := time.Now()
	h, err := Seal([]string{other}, nil, near, cards)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	t.Logf("фильтры стоят через %v", time.Since(t0).Round(100*time.Microsecond))
	if reach("1.1.1.1:80") == nil {
		t.Error("прямой выход открыт")
	}
	if clock(call) {
		t.Error("UDP, начатый до фильтров, работает напрямую")
	}
	if !answers(old) {
		t.Error("оборвалось соединение TCP, открытое до фильтров")
	}
	if wire == nil {
		if err := reach("168.63.129.16:80"); err != nil {
			t.Errorf("закрыта сеть самой карты: %v", err)
		}
	}
	if n := sent(ping); n > 0 {
		t.Errorf("команда ping вышла напрямую: %d", n)
	}
	t.Logf("запрос ICMP от чужой программы с правами администратора: вышло пакетов %d", sent(raw))
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if err := reach(l.Addr().String()); err != nil {
		t.Errorf("закрыт и сам компьютер: %v", err)
	}

	// Список карт или программ сменился: новые фильтры встают раньше, чем снимаются прежние
	next, err := Seal([]string{other}, nil, near, append([]uint64{12345}, cards...))
	if err != nil {
		t.Fatal(err)
	}
	h.Close()
	if reach("1.1.1.1:80") == nil {
		t.Error("после смены фильтров прямой выход открыт")
	}
	if !answers(old) {
		t.Error("смена фильтров оборвала соединение TCP")
	}
	next.Close()
	if err := reach("1.1.1.1:80"); err != nil {
		t.Errorf("после снятия интернета нет: %v", err)
	}

	if h, err = Seal([]string{self}, nil, near, cards); err != nil {
		t.Fatal(err)
	}
	if err := reach("1.1.1.1:80"); err != nil {
		t.Errorf("закрыт выход и программе, которой можно: %v", err)
	}
	if sent(raw) == 0 {
		t.Error("ICMP закрыт и программе, которой можно")
	}
	h.Close()
	if h, err = Seal([]string{other}, nets("1.1.1.0/24"), near, cards); err != nil {
		t.Fatal(err)
	}
	if err := reach("1.1.1.1:80"); err != nil {
		t.Errorf("закрыта сеть, которая идёт мимо VPN: %v", err)
	}
	if reach("1.0.0.1:80") == nil {
		t.Error("остальные сети открыты")
	}
	h.Close()
	// Карта туннеля не названа — через неё можно всё: здесь вместо туннеля закрыта карта, которой нет
	if h, err = Seal([]string{other}, nil, nil, []uint64{12345}); err != nil {
		t.Fatal(err)
	}
	if err := reach("1.1.1.1:80"); err != nil {
		t.Errorf("закрыта карта, которой нет в списке: %v", err)
	}
	h.Close()
}
