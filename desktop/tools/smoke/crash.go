package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
)

// Ядро VPN падает раз за разом, а мимо VPN не должно уйти ничего: пока он работает, сетевые карты закрыты для программ заранее
// (app/live.go, syncSeal). Через адаптер здесь идёт весь трафик машины, как у пользователя.
//
// Утечку видно двумя способами. По ответу: за leakAddr и leakUDP отвечает тестовый сервер, а мимо VPN ответили бы настоящие. И по
// захвату пакетов на самой сетевой карте (pktmon из Windows): там виден и пакет, на который никто не ответил.

// hole — обращение к leakAddr и leakUDP прямо через сетевую карту с адресом ip: так поступают WebRTC в браузере и торренты.
func hole(ip net.IP) (tcp, udp error) {
	d := net.Dialer{Timeout: 3 * time.Second, LocalAddr: &net.TCPAddr{IP: ip}}
	c, tcp := d.Dial("tcp4", leakAddr+":80")
	if tcp == nil {
		tcp = ask(c, leakAddr)
		_ = c.Close()
	}
	u, udp := net.DialUDP("udp4", &net.UDPAddr{IP: ip}, &net.UDPAddr{IP: net.ParseIP(leakUDP), Port: 123})
	if udp != nil {
		return
	}
	defer u.Close()
	udp = errors.New("время не пришло")
	for range 4 {
		if _, err := u.Write(askTime); err != nil {
			udp = err
			time.Sleep(200 * time.Millisecond)
			continue
		}
		_ = u.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		if n, _ := u.Read(make([]byte, 200)); n > 0 {
			return tcp, nil
		}
	}
	return
}

// ask — запрос по открытому соединению; ответ читается целиком, чтобы по нему же спросить ещё раз.
func ask(c net.Conn, host string) error {
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := fmt.Fprintf(c, "GET /uniconnect-smoke HTTP/1.1\r\nHost: %s\r\n\r\n", host); err != nil {
		return err
	}
	res, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	_, err = io.Copy(io.Discard, res.Body)
	return err
}

// sniffer — захват пакетов к двум адресам проверки на сетевой карте.
type sniffer struct{ file string }

func pktmon(args ...string) (string, error) {
	out, err := exec.Command("pktmon", args...).CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("pktmon %s: %v: %s", strings.Join(args, " "), err, bytes.TrimSpace(out))
	}
	return string(out), nil
}

var reComp = regexp.MustCompile(`(?m)^\s*(\d+)\s+([0-9A-Fa-f]{2}(?:-[0-9A-Fa-f]{2}){5})\s`)

func sniff(tmp string, mac net.HardwareAddr) (*sniffer, error) {
	list, err := pktmon("list")
	if err != nil {
		return nil, err
	}
	var ids []string // у карты в облаке бывает и вторая половина с тем же адресом: нужны обе
	for _, m := range reComp.FindAllStringSubmatch(list, -1) {
		if strings.EqualFold(m[2], strings.ReplaceAll(mac.String(), ":", "-")) {
			ids = append(ids, m[1])
		}
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("карты %v нет в списке:\n%s", mac, list)
	}
	s := &sniffer{filepath.Join(tmp, fmt.Sprintf("card-%d.etl", time.Now().UnixNano()))}
	for _, args := range [][]string{{"filter", "remove"}, {"filter", "add", "site", "-i", leakAddr}, {"filter", "add", "clock", "-i", leakUDP},
		append(append([]string{"start", "--capture", "--comp"}, ids...), "--pkt-size", "96", "--file-name", s.file)} {
		if _, err := pktmon(args...); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// stop — строки о пакетах, которые прошли через карту к этим адресам или от них.
func (s *sniffer) stop() ([]string, error) {
	if _, err := pktmon("stop"); err != nil {
		return nil, err
	}
	txt := s.file + ".txt"
	if _, err := pktmon("etl2txt", s.file, "--out", txt); err != nil {
		return nil, err
	}
	b, err := os.ReadFile(txt)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(string(b), "\x00", ""), "\n") { // бывает и UTF-16
		if strings.Contains(l, leakAddr+".") || strings.Contains(l, leakUDP+".") {
			out = append(out, strings.TrimSpace(l))
		}
	}
	return out, nil
}

// online — что Windows говорит программам об интернете: значок у часов, почта и магазин верят этому, а не проверяют сами.
func online() string {
	out, err := exec.Command("powershell", "-NoProfile", "-Command", `$m=[Activator]::CreateInstance([Type]::GetTypeFromCLSID('DCB00C01-570F-4A9B-8D69-199FDBA5723B'));`+
		`$l=@("интернет есть: $($m.IsConnectedToInternet)"); Get-NetConnectionProfile | % { $l+="$($_.InterfaceAlias) $($_.IPv4Connectivity)" }; [Console]::OutputEncoding=[Text.Encoding]::UTF8; $l -join ', '`).CombinedOutput()
	if err != nil {
		return err.Error()
	}
	return strings.TrimSpace(string(out))
}

func checkCrash(dir string) error {
	if runtime.GOOS != "windows" || os.Getenv("GITHUB_ACTIONS") == "" {
		return errors.New("эта проверка пускает через VPN весь компьютер и запускается только на тестовой машине GitHub с Windows")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "uc-crash-")
	if err != nil {
		return err
	}

	// Без VPN: проверочные адреса отвечают и напрямую, а захват это видит
	route, err := net.Dial("udp4", leakAddr+":80") // ничего не отправляет, только выбирает карту
	if err != nil {
		return err
	}
	ip := route.LocalAddr().(*net.UDPAddr).IP
	_ = route.Close()
	card, err := cardOf(ip)
	if err != nil {
		return err
	}
	seen, err := sniff(tmp, card.HardwareAddr)
	if err != nil {
		return err
	}
	if tcp, udp := hole(ip); tcp != nil || udp != nil {
		return fmt.Errorf("проверочные адреса не отвечают и без VPN: %v, %v", tcp, udp)
	}
	lines, err := seen.stop()
	if err != nil {
		return err
	}
	if len(lines) < 4 {
		return fmt.Errorf("захват не видит и обычных соединений: %q", lines)
	}
	fmt.Printf("OK без VPN: карта «%s», адреса отвечают напрямую, захват видит %d пакетов, например %s\n", card.Name, len(lines), lines[0])
	fmt.Println("Windows без VPN:", online())
	old, err := net.DialTimeout("tcp4", "1.1.1.1:80", 5*time.Second)
	if err != nil {
		return err
	}
	defer old.Close()
	if err := ask(old, "1.1.1.1"); err != nil {
		return err
	}
	const wire = "168.63.129.16:80" // служебный адрес облака: к нему у карты отдельный маршрут, и через VPN он не открывается
	near := func() error {
		c, err := net.DialTimeout("tcp4", wire, 4*time.Second)
		if err == nil {
			_ = c.Close()
		}
		return err
	}
	noWire := near()
	policy, _ := exec.Command("netsh", "advfirewall", "show", "allprofiles", "firewallpolicy").Output()

	link, serverLog, stop, err := startServer(dir, tmp, twoHosts)
	if err != nil {
		return err
	}
	defer stop()
	p, err := startProgram(dir, tmp, map[string]any{"tun": true, "mode": "global", "ipType": "ipv4"})
	if err != nil {
		return err
	}
	defer p.kill()
	if err := p.addServer(link); err != nil {
		return err
	}
	if err := p.connect(); err != nil {
		return err
	}
	journal := func() string { b, _ := os.ReadFile(filepath.Join(p.data, "server.log")); return string(b) }
	const connected, sealed = "Подключено за", "сетевые карты для них закрыты"
	page := "http://" + leakAddr + "/uniconnect-smoke"
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	opens := func() error {
		if err := wait(40*time.Second, func() error {
			res, err := client.Get(page)
			if err != nil {
				return err
			}
			defer res.Body.Close()
			if b, _ := io.ReadAll(io.LimitReader(res.Body, 200)); string(b) != answer {
				return fmt.Errorf("ответ %d %.80q", res.StatusCode, b)
			}
			return nil
		}); err != nil {
			return fmt.Errorf("%v\nтестовый сервер:\n%s", err, serverLog.tail(8))
		}
		return nil
	}
	if err := opens(); err != nil {
		return p.fail("сайт через VPN не открылся", err)
	}
	if !strings.Contains(journal(), sealed) {
		return p.fail("сетевые карты", errors.New("не закрыты"))
	}

	// VPN работает: прямого выхода нет, а всё, что должно работать, работает
	if tcp, udp := hole(ip); tcp == nil || udp == nil {
		return p.fail("программа, привязанная к сетевой карте, вышла мимо VPN", fmt.Errorf("%v, %v", tcp, udp))
	}
	if err := ask(old, "1.1.1.1"); err != nil {
		return p.fail("оборвалось соединение, открытое до VPN", err)
	}
	if noWire == nil {
		if err := near(); err != nil {
			return p.fail("закрыта сеть самой карты", err)
		}
	}
	real := func() error { // обычный сайт: туда ходит тестовый сервер, тоже через сетевую карту; он назван tailscaled.exe
		res, err := client.Get("https://www.gstatic.com/generate_204")
		if err != nil {
			return err
		}
		_ = res.Body.Close()
		if res.StatusCode != 204 {
			return fmt.Errorf("ответ %d", res.StatusCode)
		}
		return nil
	}
	if err := wait(30*time.Second, real); err != nil {
		return p.fail("программа с именем Tailscale не вышла через сетевую карту", err)
	}
	if out, _ := exec.Command("ping", "-n", "1", "-w", "800", "-S", ip.String(), "1.1.1.1").CombinedOutput(); bytes.Contains(out, []byte("General failure")) {
		return p.fail("проверка задержки", fmt.Errorf("ping закрыт: %s", out))
	}
	fmt.Printf("OK VPN работает: привязаться к карте и выйти мимо него нельзя, соединение, открытое раньше, живо, служебная сеть карты %v, Tailscale и ping работают\n", map[bool]string{true: "открыта", false: "(нет на этой машине)"}[noWire == nil])
	for _, s := range []int{5, 25} {
		time.Sleep(time.Duration(s) * time.Second)
		fmt.Printf("Windows с VPN, ещё через %d с: %s\n", s, online())
	}

	pr := startProber(page, nil, 16, 8*time.Millisecond)
	defer func() { close(pr.stop); pr.wg.Wait() }()
	var calls []*udpProber
	for range 4 {
		u, err := startUDP()
		if err != nil {
			return err
		}
		defer u.conn.Close()
		calls = append(calls, u)
	}
	take := func() (vpn, packets, failed int, leaks []time.Time) {
		vpn, failed, leaks = pr.take()
		for _, u := range calls {
			n, bare := u.take()
			packets, leaks = packets+n, append(leaks, bare...)
		}
		return
	}
	kill := func() (time.Time, error) {
		core := corePIDs()
		if len(core) != 1 {
			return time.Time{}, fmt.Errorf("процессов %v, а должен быть один", core)
		}
		t := time.Now()
		return t, exec.Command("taskkill", "/PID", fmt.Sprint(core[0]), "/F").Run()
	}
	// crash — ядро упало и поднялось. Возвращает, сколько ушло мимо VPN.
	crash := func() (took time.Duration, vpn, packets int, leaks []time.Duration, err error) {
		if _, _, _, early := take(); len(early) > 0 {
			return 0, 0, 0, nil, fmt.Errorf("УТЕЧКА: %d мимо VPN ещё до падения", len(early))
		}
		c := strings.Count(journal(), connected)
		t, err := kill()
		if err != nil {
			return
		}
		if err = wait(60*time.Second, func() error {
			if strings.Count(journal(), connected) == c {
				return errors.New("подключение не восстановилось")
			}
			return nil
		}); err != nil {
			return
		}
		took = time.Since(t)
		if err = opens(); err != nil {
			return
		}
		time.Sleep(time.Second)
		vpn, packets, _, at := take()
		for _, x := range at {
			leaks = append(leaks, x.Sub(t))
		}
		if vpn == 0 || packets == 0 {
			err = fmt.Errorf("после восстановления через VPN %d и %d UDP", vpn, packets)
		}
		return
	}
	again := func() error { // после второго сбоя подряд программа откажется от адаптера, после третьего сдастся: счёт обнуляет подключение кнопкой
		if _, err := p.call("connect"); err != nil {
			return err
		}
		return opens()
	}
	series := func(n int) (leaks []time.Duration, slowest time.Duration, vpn, packets int, err error) {
		for range n {
			took, v, u, l, err := crash()
			if err != nil {
				return nil, 0, 0, 0, err
			}
			leaks, slowest, vpn, packets = append(leaks, l...), max(slowest, took), vpn+v, packets+u
			if err := again(); err != nil {
				return nil, 0, 0, 0, err
			}
		}
		return
	}
	time.Sleep(2 * time.Second)
	if seen, err = sniff(tmp, card.HardwareAddr); err != nil {
		return err
	}
	const times = 10
	leaks, slowest, vpn, packets, err := series(times)
	if err != nil {
		return p.fail("ядро падает", err)
	}
	if lines, err = seen.stop(); err != nil {
		return err
	}
	if len(leaks) > 0 || len(lines) > 0 {
		return p.fail("ядро падает", fmt.Errorf("УТЕЧКА: ответов мимо VPN %d %v, пакетов на сетевой карте %d: %q", len(leaks), leaks, len(lines), lines[:min(6, len(lines))]))
	}
	fmt.Printf("OK ядро упало %d раз: через VPN %d соединений и %d пакетов UDP, мимо него 0, на сетевой карте 0 пакетов; VPN возвращался самое большее за %.1f с\n", times, vpn, packets, slowest.Seconds())

	// То же с выключенной защитой: видно, что проверка утечку заметила бы, и что выключатель работает
	if _, err := p.call("setSettings", map[string]any{"sealed": false}); err != nil {
		return p.fail("настройка", err)
	}
	if tcp, udp := hole(ip); tcp != nil || udp != nil {
		return p.fail("настройка выключена, а карта закрыта", fmt.Errorf("%v, %v", tcp, udp))
	}
	time.Sleep(20 * time.Second)
	fmt.Println("Windows с VPN, карты открыты:", online())
	if seen, err = sniff(tmp, card.HardwareAddr); err != nil {
		return err
	}
	if leaks, _, _, _, err = series(4); err != nil {
		return p.fail("ядро падает, карты открыты", err)
	}
	if lines, err = seen.stop(); err != nil {
		return err
	}
	fmt.Printf("для сравнения, без этой защиты: за 4 падения ответов мимо VPN %d %v, пакетов на сетевой карте %d\n", len(leaks), leaks, len(lines))
	if _, err := p.call("setSettings", map[string]any{"sealed": true, "killSwitch": true}); err != nil {
		return p.fail("настройка", err)
	}
	if tcp, udp := hole(ip); tcp == nil || udp == nil {
		return p.fail("настройка снова включена, а карта открыта", fmt.Errorf("%v, %v", tcp, udp))
	}

	// Три падения подряд: программа сдаётся, дальше держит «Аварийное отключение»
	take()
	if seen, err = sniff(tmp, card.HardwareAddr); err != nil {
		return err
	}
	for range 2 {
		if _, _, _, l, err := crash(); err != nil || len(l) > 0 {
			return p.fail("аварийное отключение", fmt.Errorf("%v, мимо VPN %v", err, l))
		}
	}
	if _, err := kill(); err != nil {
		return p.fail("аварийное отключение", err)
	}
	state := func() string {
		st, _ := p.call("getState")
		m, _ := st.(map[string]any)
		s, _ := m["status"].(map[string]any)
		return fmt.Sprint(s["state"])
	}
	if err := wait(60*time.Second, func() error {
		if s := state(); s != "error" {
			return errors.New(s)
		}
		return nil
	}); err != nil {
		return p.fail("аварийное отключение: программа не сдалась", err)
	}
	time.Sleep(3 * time.Second)
	tcp, udp := hole(ip)
	_, _, _, at := take()
	if lines, err = seen.stop(); err != nil {
		return err
	}
	if tcp == nil || udp == nil || len(at) > 0 || len(lines) > 0 {
		return p.fail("аварийное отключение", fmt.Errorf("УТЕЧКА: привязка к карте %v, %v; ответов мимо VPN %d; пакетов на сетевой карте %d: %q", tcp, udp, len(at), len(lines), lines[:min(6, len(lines))]))
	}
	fmt.Println("OK три падения подряд: VPN не поднялся, интернет закрыт, на сетевой карте 0 пакетов")

	if _, err := p.call("disconnect"); err != nil {
		return p.fail("отключение", err)
	}
	if err := wait(30*time.Second, func() error {
		if tcp, udp := hole(ip); tcp != nil || udp != nil {
			return fmt.Errorf("%v, %v", tcp, udp)
		}
		_, _, _, at := take()
		if len(at) == 0 {
			return errors.New("обычные программы напрямую не выходят")
		}
		return nil
	}); err != nil {
		return p.fail("после отключения VPN интернета нет", err)
	}
	if now, _ := exec.Command("netsh", "advfirewall", "show", "allprofiles", "firewallpolicy").Output(); !bytes.Equal(now, policy) {
		return p.fail("брандмауэр Windows не вернулся к прежним настройкам", fmt.Errorf("было\n%s\nстало\n%s", policy, now))
	}
	fmt.Println("OK отключили сами: интернет работает напрямую, брандмауэр Windows как был")
	fmt.Println("Windows после отключения:", online())
	return nil
}

func cardOf(ip net.IP) (*net.Interface, error) {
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
