// Package pktmon — захват пакетов на сетевой карте программой pktmon из Windows. Нужен проверкам: он видит и пакет, на который
// никто не ответил, и то, что Windows молча выбросила пакет программы. Только для тестовой машины: нужны права администратора.
package pktmon

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Capture — идущий захват.
type Capture struct {
	file string
	ips  []string
}

func run(args ...string) (string, error) {
	out, err := exec.Command("pktmon", args...).CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("pktmon %s: %v: %s", strings.Join(args, " "), err, bytes.TrimSpace(out))
	}
	return string(out), nil
}

var reComp = regexp.MustCompile(`(?m)^\s*(\d+)\s+([0-9A-Fa-f]{2}(?:-[0-9A-Fa-f]{2}){5})\s`)

// Start — записывать пакеты к адресам ips и от них на карте card. Файлы кладутся в dir.
func Start(dir string, card *net.Interface, ips ...string) (*Capture, error) {
	list, err := run("list")
	if err != nil {
		return nil, err
	}
	var ids []string // у карты в облаке бывает и вторая половина с тем же адресом: нужны обе
	for _, m := range reComp.FindAllStringSubmatch(list, -1) {
		if strings.EqualFold(m[2], strings.ReplaceAll(card.HardwareAddr.String(), ":", "-")) {
			ids = append(ids, m[1])
		}
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("карты %v нет в списке:\n%s", card.HardwareAddr, list)
	}
	c := &Capture{filepath.Join(dir, fmt.Sprintf("card-%d.etl", time.Now().UnixNano())), ips}
	if _, err := run("filter", "remove"); err != nil {
		return nil, err
	}
	for i, ip := range ips {
		if _, err := run("filter", "add", fmt.Sprint("address", i), "-i", ip); err != nil {
			return nil, err
		}
	}
	args := append(append([]string{"start", "--capture", "--comp"}, ids...), "--pkt-size", "96", "--file-name", c.file)
	if _, err := run(args...); err != nil {
		return nil, err
	}
	return c, nil
}

// Stop — закончить; строка на каждый пакет.
func (c *Capture) Stop() ([]string, error) {
	if _, err := run("stop"); err != nil {
		return nil, err
	}
	txt := c.file + ".txt"
	if _, err := run("etl2txt", c.file, "--out", txt); err != nil {
		return nil, err
	}
	b, err := os.ReadFile(txt)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(string(b), "\x00", ""), "\n") { // бывает и UTF-16
		if slices.ContainsFunc(c.ips, func(ip string) bool { return isPacket(l, ip) }) {
			out = append(out, strings.TrimSpace(l))
		}
	}
	return out, nil
}

// isPacket — строка о пакете («откуда > куда») с этим адресом, а не с похожим. После адреса идёт порт («1.0.0.1.80»), у ICMP —
// двоеточие или пробел. Адрес есть и в строке о самом фильтре, но стрелки там нет.
func isPacket(line, ip string) bool {
	if !strings.Contains(line, " > ") {
		return false
	}
	for at := 0; ; {
		i := strings.Index(line[at:], ip)
		if i < 0 {
			return false
		}
		i += at
		at = i + len(ip)
		digit := func(k int) bool { return k >= 0 && k < len(line) && line[k] >= '0' && line[k] <= '9' }
		if !digit(i-1) && !(i > 0 && line[i-1] == '.') && !digit(at) {
			return true
		}
	}
}

// CardOf — карта с таким адресом.
func CardOf(ip net.IP) (*net.Interface, error) {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	for _, i := range ifs {
		addrs, _ := i.Addrs()
		if slices.ContainsFunc(addrs, func(a net.Addr) bool { n, ok := a.(*net.IPNet); return ok && n.IP.Equal(ip) }) {
			return &i, nil
		}
	}
	return nil, fmt.Errorf("карта с адресом %v не нашлась", ip)
}
