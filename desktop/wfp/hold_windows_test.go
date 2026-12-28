package wfp

import (
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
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
