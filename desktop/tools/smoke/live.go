package main

import (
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
// настоящий IP — показываться даже на миг. В Windows проверяется с настоящим адаптером, в Linux — через локальный прокси.
//
// Как видно утечку: через адаптер идёт один адрес, 1.0.0.1. Тестовый сервер отвечает за него сам, а если соединение ушло
// мимо VPN, ответит настоящий 1.0.0.1. Всё остальное у машины идёт как обычно.

const leakAddr = "1.0.0.1"

// allBut — все адреса IPv4, кроме одного.
func allBut(ip string) []string {
	a := netip.MustParseAddr(ip)
	var out []string
	for bits := 1; bits <= 32; bits++ {
		b := a.As4()
		b[(bits-1)/8] ^= 0x80 >> ((bits - 1) % 8)
		out = append(out, netip.PrefixFrom(netip.AddrFrom4(b), bits).Masked().String())
	}
	return out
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

func startProber(link string, proxy *url.URL) *prober {
	p := &prober{stop: make(chan struct{})}
	t := &http.Transport{DisableKeepAlives: true}
	if proxy != nil {
		t.Proxy = http.ProxyURL(proxy)
	}
	c := &http.Client{Timeout: 2 * time.Second, Transport: t, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for i := 0; i < 8; i++ {
		p.wg.Add(1)
		go func() {
			defer p.wg.Done()
			time.Sleep(time.Duration(i) * 7 * time.Millisecond)
			for {
				select {
				case <-p.stop:
					return
				case <-time.After(50 * time.Millisecond):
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
		b, _ := exec.Command("tasklist", "/FI", "IMAGENAME eq uniconnect-core.exe", "/FO", "CSV", "/NH").Output()
		for _, l := range strings.Split(string(b), "\n") {
			if f := strings.Split(l, `","`); len(f) > 1 {
				if n, err := strconv.Atoi(f[1]); err == nil {
					out = append(out, n)
				}
			}
		}
	} else {
		b, _ := exec.Command("pgrep", "-x", "uniconnect-core").Output()
		for _, f := range strings.Fields(string(b)) {
			n, _ := strconv.Atoi(f)
			out = append(out, n)
		}
	}
	return slices.DeleteFunc(out, func(n int) bool { return n == serverPID })
}

func checkLive(dir string) error {
	tun := runtime.GOOS == "windows"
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
	link, serverLog, stop, err := startServer(dir, tmp, true)
	if err != nil {
		return err
	}
	defer stop()
	kinds, _ := exec.Command(filepath.Join(dir, "bin", exeName("uniconnect-core")), "protocols").Output()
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
		if _, err := p.call("updateProfile", map[string]any{"excludedRoutes": allBut(leakAddr)}); err != nil {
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

	pr := startProber(page, proxy)
	defer func() { close(pr.stop); pr.wg.Wait() }()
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
		fmt.Printf("OK %s: %s за %.1f с, через VPN %d, не открылось %d, мимо VPN 0\n", name, map[bool]string{true: "на ходу", false: "с перезапуском"}[swap], took.Seconds(), vpn, failed)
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

	// Меняется сам адаптер: без перезапуска нельзя, но и мимо VPN в это время ничего не выходит
	nets := append(allBut(leakAddr)[1:], "128.0.0.0/2", "192.0.0.0/2") // вместо 128.0.0.0/1: адреса те же, а настройка другая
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
	for _, at := range leaks {
		fmt.Printf("мимо VPN через %d мс после падения ядра\n", at.Sub(killed).Milliseconds())
		// закрыть выход раньше, чем Windows сообщит о падении, нельзя, а ответ приходит ещё позже
		if at.Sub(killed) > 1500*time.Millisecond {
			return p.fail("ядро упало", errors.New("УТЕЧКА: прямой выход не закрылся"))
		}
	}
	if err := wait(10*time.Second, outside); err != nil {
		return p.fail("ядро упало: прямой выход остался закрытым", err)
	}
	if n := corePIDs(); len(n) != 1 || n[0] == core[0] {
		return p.fail("ядро упало", fmt.Errorf("процессы %v", n))
	}
	fmt.Printf("OK ядро упало: VPN снова работает через %.1f с, через VPN %d, не открылось %d, мимо VPN %d\n", took.Seconds(), vpn, failed, len(leaks))

	// Отключили сами: выход открыт
	if _, err := p.call("disconnect"); err != nil {
		return p.fail("отключение", err)
	}
	if err := wait(10*time.Second, func() error {
		res, err := (&http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Get(page)
		if err == nil {
			_ = res.Body.Close()
		}
		return err
	}); err != nil {
		return p.fail("после отключения VPN интернета нет", err)
	}
	fmt.Println("OK после отключения интернет работает напрямую")
	return nil
}
