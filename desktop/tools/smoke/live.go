package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Правки во время работы VPN: Zapret, программы, маршруты. Долгое соединение не должно рваться, ядро — перезапускаться, а
// настоящий IP — показываться даже на миг. В Windows, а от имени root в Linux и macOS тоже, — с настоящим адаптером, иначе — через локальный прокси.
//
// Как видно утечку: через адаптер идут всего два адреса, 1.0.0.1 (сайт) и 162.159.200.1 (часы, UDP: так же ходят звонки и QUIC).
// Тестовый сервер отвечает за них сам, а если пакет ушёл мимо VPN, ответит настоящий. Всё остальное у машины идёт как обычно.

const leakAddr, leakUDP = "1.0.0.1", "162.159.200.1"

// allBut — все адреса IPv4, кроме этих.
func allBut(ips ...string) []string {
	var out []string
	var walk func(p netip.Prefix)
	walk = func(p netip.Prefix) {
		if !slices.ContainsFunc(ips, func(ip string) bool { return p.Contains(netip.MustParseAddr(ip)) }) {
			out = append(out, p.String())
		} else if p.Bits() < 32 {
			for _, half := range halves(p) {
				walk(half)
			}
		}
	}
	walk(netip.MustParsePrefix("0.0.0.0/0"))
	return out
}

func halves(p netip.Prefix) [2]netip.Prefix {
	b := p.Addr().As4()
	b[p.Bits()/8] |= 0x80 >> (p.Bits() % 8)
	return [2]netip.Prefix{netip.PrefixFrom(p.Addr(), p.Bits()+1), netip.PrefixFrom(netip.AddrFrom4(b), p.Bits()+1)}
}

// udpProber — один и тот же сокет всё время спрашивает время: так ведёт себя звонок, который не замечает смены сети.
type udpProber struct {
	mu    sync.Mutex
	conn  net.PacketConn
	vpn   int
	leaks []time.Time
}

var askTime = append([]byte{0x23}, make([]byte, 47)...) // запрос NTP

func startUDP() (*udpProber, error) {
	c, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		return nil, err
	}
	u := &udpProber{conn: c}
	to := &net.UDPAddr{IP: net.ParseIP(leakUDP), Port: 123}
	go func() {
		for {
			if _, err := c.WriteTo(askTime, to); errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(30 * time.Millisecond)
		}
	}()
	go func() {
		b := make([]byte, 200)
		for {
			n, _, err := c.ReadFrom(b)
			if errors.Is(err, net.ErrClosed) {
				return
			}
			if err != nil {
				time.Sleep(10 * time.Millisecond)
				continue
			}
			u.mu.Lock()
			if string(b[:n]) == answer {
				u.vpn++
			} else {
				u.leaks = append(u.leaks, time.Now())
			}
			u.mu.Unlock()
		}
	}()
	return u, nil
}

func (u *udpProber) take() (vpn int, leaks []time.Time) {
	u.mu.Lock()
	defer u.mu.Unlock()
	vpn, leaks = u.vpn, u.leaks
	u.vpn, u.leaks = 0, nil
	return
}

// prober всё время открывает новые соединения и помнит, куда они попали.
type prober struct {
	mu     sync.Mutex
	vpn    int
	failed int
	leaks  []time.Time
	stop   chan struct{}
	wg     sync.WaitGroup
}

func startProber(link string, proxy *url.URL, count int, pause time.Duration) *prober {
	p := &prober{stop: make(chan struct{})}
	t := &http.Transport{DisableKeepAlives: true}
	if count > 8 { // так много соединений заняли бы все порты машины: закрываем их сразу, без ожидания
		t.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			c, err := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, network, addr)
			if tcp, ok := c.(*net.TCPConn); ok && err == nil {
				_ = tcp.SetLinger(0)
			}
			return c, err
		}
	}
	if proxy != nil {
		t.Proxy = http.ProxyURL(proxy)
	}
	c := &http.Client{Timeout: 2 * time.Second, Transport: t, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for i := range count {
		p.wg.Add(1)
		go func() {
			defer p.wg.Done()
			time.Sleep(time.Duration(i) * 7 * time.Millisecond)
			for {
				select {
				case <-p.stop:
					return
				case <-time.After(pause):
				}
				res, err := c.Get(link)
				var body []byte
				if err == nil {
					body, err = io.ReadAll(io.LimitReader(res.Body, 200)) // оборвалось посередине — это не ответ чужого сайта
					_ = res.Body.Close()
				}
				p.mu.Lock()
				switch {
				case err != nil || proxy != nil && res.StatusCode >= 500: // прокси сам отвечает 502–503, когда соединиться не вышло
					p.failed++
				case string(body) == answer:
					p.vpn++
				default:
					p.leaks = append(p.leaks, time.Now())
				}
				p.mu.Unlock()
			}
		}()
	}
	return p
}

// take — что насчитано с прошлого раза.
func (p *prober) take() (vpn, failed int, leaks []time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	vpn, failed, leaks = p.vpn, p.failed, p.leaks
	p.vpn, p.failed, p.leaks = 0, 0, nil
	return
}

// corePIDs — работающие ядра, кроме того, что изображает сервер.
func corePIDs() []int {
	var out []int
	if runtime.GOOS == "windows" {
		b, _ := exec.Command("tasklist", "/FI", "IMAGENAME eq uniconnect-core*", "/FO", "CSV", "/NH").Output()
		for _, l := range strings.Split(string(b), "\n") {
			if f := strings.Split(l, `","`); len(f) > 1 {
				if n, err := strconv.Atoi(f[1]); err == nil {
					out = append(out, n)
				}
			}
		}
	} else {
		b, _ := exec.Command("pgrep", "uniconnect-core").Output()
		for _, f := range strings.Fields(string(b)) {
			n, _ := strconv.Atoi(f)
			out = append(out, n)
		}
	}
	return slices.DeleteFunc(out, func(n int) bool { return n == serverPID })
}

// afterAll — VPN выключен: машина снова ходит напрямую, от туннеля ничего не осталось.
func afterAll(p *program, page string) error {
	if _, err := p.call("setSettings", map[string]any{"warmCore": false, "routesKeep": false, "guard": map[string]any{"on": false}}); err != nil {
		return p.fail("настройки", err)
	}
	if _, err := p.call("disconnect"); err != nil {
		return p.fail("VPN не выключился", err)
	}
	straight := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if err := wait(30*time.Second, func() error {
		res, err := straight.Get(page)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		if b, _ := io.ReadAll(io.LimitReader(res.Body, 200)); string(b) == answer {
			return errors.New("всё ещё через VPN")
		}
		_, err = net.DefaultResolver.LookupHost(context.Background(), "www.example.com")
		return err
	}); err != nil {
		return p.fail("после выключения VPN", err)
	}
	if left := corePIDs(); len(left) > 0 {
		return p.fail("после выключения VPN", fmt.Errorf("ядро всё ещё работает: %v", left))
	}
	fmt.Println("OK VPN выключен: сайты и имена снова открываются напрямую")
	return nil
}

func checkLive(dir string) error {
	tun := runtime.GOOS == "windows" || os.Geteuid() == 0
	if tun && os.Getenv("GITHUB_ACTIONS") == "" {
		return errors.New("эта проверка ставит адаптер VPN и фильтры Windows и запускается только на тестовой машине GitHub")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "uc-live-")
	if err != nil {
		return err
	}
	link, serverLog, stop, err := startServer(dir, tmp, somePorts)
	if err != nil {
		return err
	}
	defer stop()
	kinds, _ := exec.Command(coreFile(dir), "protocols").Output()
	live := strings.Contains(string(kinds), `"reload"`) // прежнее ядро менять правила на ходу не умеет: тогда важно, что нет утечки
	fmt.Printf("ядро меняет правила на ходу: %v, адаптер VPN: %v\n", live, tun)

	p, err := startProgram(dir, tmp, map[string]any{"tun": tun, "mode": "rules", "ipType": "ipv4"})
	if err != nil {
		return err
	}
	defer p.kill()
	if err := p.addServer(link); err != nil {
		return err
	}
	page := "http://" + leakAddr + "/uniconnect-smoke"
	var proxy *url.URL
	if tun {
		direct := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		res, err := direct.Get(page)
		if err != nil {
			return fmt.Errorf("%s не отвечает и без VPN, утечку было бы не видно: %v", leakAddr, err)
		}
		_ = res.Body.Close()
		fmt.Printf("без VPN на %s отвечает настоящий сайт: %d %s\n", leakAddr, res.StatusCode, res.Header.Get("Server"))
		u, err := startUDP()
		if err != nil {
			return err
		}
		time.Sleep(2 * time.Second)
		_ = u.conn.Close()
		if _, real := u.take(); len(real) == 0 { // так на машинах macOS у GitHub: утечка видна только по сайту
			fmt.Printf("%s по UDP не отвечает и без VPN: утечку UDP здесь не увидеть, проверяется только путь через VPN\n", leakUDP)
		}
		if _, err := p.call("updateProfile", map[string]any{"excludedRoutes": allBut(leakAddr, leakUDP)}); err != nil {
			return p.fail("исключённые сети", err)
		}
	} else {
		proxy = &url.URL{Scheme: "http", Host: fmt.Sprintf("127.0.0.1:%d", p.httpPort)}
	}
	if err := p.connect(); err != nil {
		return err
	}
	journal := func() string { b, _ := os.ReadFile(filepath.Join(p.data, "server.log")); return string(b) }
	count := func(text string) int { return strings.Count(journal(), text) }
	tr := &http.Transport{DisableKeepAlives: true, ResponseHeaderTimeout: 10 * time.Second}
	if proxy != nil {
		tr.Proxy = http.ProxyURL(proxy)
	}
	client := &http.Client{Transport: tr}
	opens := func() error {
		return wait(40*time.Second, func() error {
			res, err := client.Get(page)
			if err != nil {
				return err
			}
			defer res.Body.Close()
			if b, _ := io.ReadAll(io.LimitReader(res.Body, 200)); string(b) != answer {
				return fmt.Errorf("ответ %d %.80q", res.StatusCode, b)
			}
			return nil
		})
	}
	if err := opens(); err != nil {
		return p.fail("сайт через VPN не открылся", fmt.Errorf("%v\nтестовый сервер:\n%s", err, serverLog.tail(8)))
	}
	time.Sleep(3 * time.Second) // пусть закончится всё, что программа делает сразу после подключения
	core := corePIDs()
	if len(core) != 1 {
		return p.fail("ядро", fmt.Errorf("процессов %v, а должен быть один", core))
	}

	pr := startProber(page, proxy, 8, 50*time.Millisecond)
	defer func() { close(pr.stop); pr.wg.Wait() }()
	udp := &udpProber{}
	if tun {
		if udp, err = startUDP(); err != nil {
			return err
		}
		defer udp.conn.Close()
	}
	const applied, restarted, connected = "Изменения применены за", "Перезапускаю ядро", "Подключено за"
	// edit — правка, и как она должна примениться: на ходу или с перезапуском ядра.
	edit := func(name string, swap bool, method string, args ...any) error {
		st, err := openStream(client, "http://"+leakAddr+"/stream")
		if err != nil {
			return p.fail(name+": долгое соединение не открылось", err)
		}
		defer st.close()
		time.Sleep(300 * time.Millisecond)
		a, r, c := count(applied), count(restarted), count(connected)
		pr.take()
		udp.take()
		t := time.Now()
		if _, err := p.call(method, args...); err != nil {
			return p.fail(name, err)
		}
		if err := wait(60*time.Second, func() error {
			if count(applied)+count(connected) == a+c {
				return errors.New("правка не применилась")
			}
			return nil
		}); err != nil {
			return p.fail(name, err)
		}
		took := time.Since(t)
		time.Sleep(1500 * time.Millisecond)
		if err := opens(); err != nil {
			return p.fail(name+": после правки VPN не работает", err)
		}
		vpn, failed, leaks := pr.take()
		if len(leaks) > 0 {
			return p.fail(name, fmt.Errorf("УТЕЧКА: %d соединений ушли мимо VPN", len(leaks)))
		}
		packets, bare := udp.take()
		if len(bare) > 0 {
			return p.fail(name, fmt.Errorf("УТЕЧКА: %d пакетов UDP ушли мимо VPN", len(bare)))
		}
		if tun && packets == 0 {
			return p.fail(name, errors.New("UDP через VPN не ходит"))
		}
		if vpn == 0 {
			return p.fail(name, errors.New("ни одно проверочное соединение не прошло через VPN"))
		}
		now := corePIDs()
		if swap {
			if err := st.check(); err != nil {
				return p.fail(name+": долгое соединение оборвалось", err)
			}
			if !slices.Equal(now, core) || count(restarted) != r || count(connected) != c {
				return p.fail(name, fmt.Errorf("ядро перезапустилось: было %v, стало %v", core, now))
			}
			if failed > 4 { // соединение, у которого сайт ещё не определён, в момент смены правил закрывается, и программа открывает новое
				return p.fail(name, fmt.Errorf("новые соединения не открывались: %d из %d", failed, failed+vpn))
			}
		} else {
			if count(restarted) == r || slices.Equal(now, core) {
				return p.fail(name, errors.New("ядро должно было перезапуститься"))
			}
			if tun && !strings.Contains(journal()[strings.LastIndex(journal(), restarted):], "прямой выход закрыт") {
				return p.fail(name, errors.New("прямой выход на время перезапуска не закрыт"))
			}
		}
		core = now
		fmt.Printf("OK %s: %s за %.1f с, через VPN %d и %d UDP, не открылось %d, мимо VPN 0\n", name, map[bool]string{true: "на ходу", false: "с перезапуском"}[swap], took.Seconds(), vpn, packets, failed)
		return nil
	}

	zapret := func(telegram bool) map[string]any {
		return map[string]any{"enabled": true, "auto": false, "presets": map[string]any{"telegram": telegram, "discord": true}}
	}
	for _, x := range []struct {
		name, method string
		arg          any
	}{
		{"Zapret включён, в нём Telegram", "setZapret", zapret(true)},
		{"Telegram в Zapret выключен", "setZapret", zapret(false)},
		{"Telegram в Zapret включён", "setZapret", zapret(true)},
		{"Zapret выключен", "setZapret", map[string]any{"enabled": false}},
		{"программа напрямую", "setApps", []any{map[string]any{"exe": "somegame.exe", "mode": "direct"}}},
		{"программа через VPN", "setApps", []any{map[string]any{"exe": "somegame.exe", "mode": "vpn"}}},
		{"набор сервиса через VPN", "setSettings", map[string]any{"serviceSets": map[string]any{"claude": "proxy"}}},
		{"набор сервиса напрямую", "setSettings", map[string]any{"serviceSets": map[string]any{"claude": "direct"}}},
		{"свои правила", "updateProfile", map[string]any{"rules": map[string]any{"direct": map[string]any{"domains": []any{"domain:direct.example"}, "ips": []any{"203.0.113.0/24"}}}}},
		{"защита от утечек", "setSettings", map[string]any{"guard": map[string]any{"on": true, "domains": []any{"secret.example"}}}},
		{"режим «Всё через VPN»", "setSettings", map[string]any{"mode": "global"}},
		{"режим «По правилам»", "setSettings", map[string]any{"mode": "rules"}},
	} {
		if err := edit(x.name, live, x.method, x.arg); err != nil {
			return err
		}
	}
	if !tun {
		return nil
	}
	if runtime.GOOS != "windows" { // закрыть прямой выход на время перезапуска умеет только брандмауэр Windows
		return afterAll(p, page)
	}

	// Меняется сам адаптер: без перезапуска нельзя, но и мимо VPN в это время ничего не выходит
	nets := allBut(leakAddr, leakUDP)
	half := halves(netip.MustParsePrefix(nets[0]))
	nets = append(nets[1:], half[0].String(), half[1].String()) // адреса те же, а настройка другая
	if err := edit("сети мимо адаптера", false, "updateProfile", map[string]any{"excludedRoutes": nets}); err != nil {
		return err
	}
	outside := func() error { // адрес, который идёт мимо адаптера: после перезапуска снова открыт
		c, err := net.DialTimeout("tcp4", "1.1.1.1:80", 5*time.Second)
		if err == nil {
			_ = c.Close()
		}
		return err
	}
	if err := wait(10*time.Second, outside); err != nil {
		return p.fail("прямой выход остался закрытым", err)
	}

	// Ядро упало само
	pr.take()
	udp.take()
	c := count(connected)
	killed := time.Now()
	if err := exec.Command("taskkill", "/PID", fmt.Sprint(core[0]), "/F").Run(); err != nil {
		return err
	}
	if err := wait(60*time.Second, func() error {
		if count(connected) == c {
			return errors.New("подключение не восстановилось")
		}
		return nil
	}); err != nil {
		return p.fail("ядро упало", err)
	}
	took := time.Since(killed)
	if err := opens(); err != nil {
		return p.fail("ядро упало: VPN после восстановления не работает", err)
	}
	vpn, failed, leaks := pr.take()
	packets, bare := udp.take()
	for _, at := range append(leaks, bare...) {
		fmt.Printf("мимо VPN через %d мс после падения ядра\n", at.Sub(killed).Milliseconds())
	}
	if n := len(leaks) + len(bare); n > 0 { // сетевые карты закрыты заранее: уйти не должно ничего
		return p.fail("ядро упало", fmt.Errorf("УТЕЧКА: мимо VPN %d", n))
	}
	if err := wait(10*time.Second, outside); err != nil {
		return p.fail("ядро упало: прямой выход остался закрытым", err)
	}
	if n := corePIDs(); len(n) != 1 || n[0] == core[0] {
		return p.fail("ядро упало", fmt.Errorf("процессы %v", n))
	}
	fmt.Printf("OK ядро упало: VPN снова работает через %.1f с, через VPN %d и %d UDP, не открылось %d, мимо VPN 0\n", took.Seconds(), vpn, packets, failed)

	// Отключили сами: выход открыт. Заодно видно, что утечку эта проверка заметила бы: теперь всё идёт мимо VPN
	pr.take()
	udp.take()
	if _, err := p.call("disconnect"); err != nil {
		return p.fail("отключение", err)
	}
	seen, seenUDP := 0, 0
	if err := wait(20*time.Second, func() error {
		_, _, leaks := pr.take()
		_, bare := udp.take()
		if seen, seenUDP = seen+len(leaks), seenUDP+len(bare); seen == 0 || seenUDP == 0 {
			return fmt.Errorf("напрямую: соединений %d, пакетов UDP %d", seen, seenUDP)
		}
		return nil
	}); err != nil {
		return p.fail("после отключения VPN интернета нет, или проверка не видит утечек", err)
	}
	fmt.Printf("OK после отключения интернет работает напрямую, и проверка это видит: мимо VPN %d и %d UDP\n", seen, seenUDP)
	return nil
}
