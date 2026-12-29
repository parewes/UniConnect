package app

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Diagnose — «Диагностика»: ядро, права, порты, сервер, интернет напрямую и через VPN, DNS, Zapret, WARP.
// Каждая строка: {id, title, level: ok|warn|fail, detail}. Проверки идут параллельно.
func (b *Backend) Diagnose() (L, error) {
	type row struct{ id, title, level, detail string }
	var mu sync.Mutex
	rows := map[string]row{}
	order := []string{}
	add := func(id, title, level, detail string) {
		mu.Lock()
		if !slices.Contains(order, id) {
			order = append(order, id)
		}
		rows[id] = row{id, title, level, detail}
		mu.Unlock()
	}
	// порядок строк — как здесь, даже если проверки закончатся в другом порядке
	for _, id := range []string{"core", "admin", "ports", "proxy", "server", "direct", "dns", "vpn", "speed", "zapret", "warp", "unblock"} {
		order = append(order, id)
	}

	b.mu.Lock()
	set := CopyM(b.settings())
	st := CopyM(b.status)
	ports := CopyM(b.ports)
	steps, lastMs := b.lastSteps, b.lastConnectMs
	server := byID(b.servers())[Str(b.state["selectedServerId"])]
	localDNS := PS(b.state, "profile", "localDns", "address")
	homeProbe := homeProbeDomain(OrS(PS(b.state, "profile", "home", "cc"), Str(b.settings()["country"])))
	ub := normalizeUnblock(b.state["unblock"])
	b.mu.Unlock()
	on := Str(st["state"]) == "on"
	tun := Truthy(set["tun"])
	phys := physicalAddress()

	// ядро
	if b.core.Installed() {
		add("core", "Ядро", "ok", OrS(strings.SplitN(b.core.Version(), "\n", 2)[0], "UniConnect Core установлен"))
	} else {
		add("core", "Ядро", "fail", "UniConnect Core не найден. Переустановите программу.")
	}
	// права
	switch {
	case isAdmin():
		add("admin", "Права администратора", "ok", "есть (нужны для TUN, Zapret и аварийного отключения)")
	case tun:
		add("admin", "Права администратора", "warn", "нет: TUN не включится. Запустите UniConnect от имени администратора.")
	default:
		add("admin", "Права администратора", "ok", "нет, но TUN выключен — для системного прокси они не нужны")
	}
	// порты
	var pp []string
	warnPorts := false
	for _, x := range []struct {
		name string
		port int
	}{{"SOCKS", Int(set["socksPort"])}, {"HTTP", Int(set["httpPort"])}} {
		own := on && (Int(ports["socks"]) == x.port || Int(ports["http"]) == x.port)
		switch {
		case own:
			pp = append(pp, fmt.Sprintf("%s %d: работает", x.name, x.port))
		case isPortFree(x.port):
			pp = append(pp, fmt.Sprintf("%s %d: свободен", x.name, x.port))
		default:
			warnPorts = true
			pp = append(pp, fmt.Sprintf("%s %d: занят другой программой (возьмём соседний)", x.name, x.port))
		}
	}
	add("ports", "Локальные порты", map[bool]string{true: "warn", false: "ok"}[warnPorts], strings.Join(pp, "; "))

	var wg sync.WaitGroup
	run := func(f func()) { wg.Add(1); go func() { defer wg.Done(); f() }() }

	// прокси Windows: только читаем
	if isWindows {
		run(func() {
			cur, err := winProxy.read()
			if err != nil {
				add("proxy", "Прокси Windows", "warn", "не удалось прочитать настройки: "+err.Error())
				return
			}
			_, _, ours := b.proxyState()
			level, detail := proxyReport(cur, readWinHTTP(), Str(ours["server"]))
			add("proxy", "Прокси Windows", level, detail)
		})
	}
	// сервер
	run(func() {
		switch {
		case server == nil:
			add("server", "Выбранный сервер", "fail", "Сервер не выбран. Добавьте подписку или ссылку на вкладке «Серверы».")
		case isAutoGroup(server): // своя группа «Авто»: адреса у неё нет, проверяем участников
			b.mu.Lock()
			members := b.groupMembers(server)
			b.mu.Unlock()
			alive, udp, total := 0, 0, 0
			var mu sync.Mutex
			var g sync.WaitGroup
			for i, m := range members {
				if i >= 8 {
					break
				}
				total++
				if !UnblockTCP(m) {
					udp++
					continue
				}
				g.Add(1)
				go func(m M) {
					defer g.Done()
					if tcpPing(Str(m["address"]), Int(m["port"]), 4*time.Second, phys) > 0 {
						mu.Lock()
						alive++
						mu.Unlock()
					}
				}(m)
			}
			g.Wait()
			name := "Группа «" + Str(server["name"]) + "»"
			switch {
			case total == 0:
				add("server", name, "fail", "в группе не осталось серверов: соберите её заново на вкладке «Мосты и WARP»")
			case alive+udp == 0:
				add("server", name, "fail", fmt.Sprintf("ни один из %d серверов не отвечает: провайдер блокирует адреса или серверы выключены", total))
			case alive+udp < total:
				add("server", name, "warn", fmt.Sprintf("отвечают %d из %d (UDP-протоколы считаются живыми: TCP к ним неприменим) — группа работает на живых", alive+udp, total))
			default:
				add("server", name, "ok", fmt.Sprintf("отвечают все %d", total))
			}
		case !UnblockTCP(server):
			add("server", "Сервер «"+Str(server["name"])+"»", "ok", strings.ToUpper(Str(server["protocol"]))+" работает по UDP: проверка TCP к нему неприменима")
		default:
			host, port := Str(server["address"]), Int(server["port"])
			if ms := tcpPing(host, port, 4*time.Second, phys); ms > 0 {
				add("server", "Сервер «"+Str(server["name"])+"»", "ok", fmt.Sprintf("отвечает за %d мс", ms))
			} else {
				add("server", "Сервер «"+Str(server["name"])+"»", "fail", "не отвечает: сервер выключен, порт закрыт или провайдер блокирует адрес. Попробуйте другой сервер или «Разблокировать сервер».")
			}
		}
	})
	// интернет напрямую (мимо TUN)
	run(func() {
		best := -1
		for _, h := range []string{"1.1.1.1", "8.8.8.8"} {
			if ms := tcpPing(h, 443, 4*time.Second, phys); ms > 0 && (best < 0 || ms < best) {
				best = ms
			}
		}
		if best > 0 {
			add("direct", "Интернет напрямую", "ok", fmt.Sprintf("есть, %d мс", best))
		} else {
			add("direct", "Интернет напрямую", "fail", "нет связи без VPN: проверьте Wi-Fi или кабель. Сайты «напрямую» и «VPN выключен» сейчас не откроются.")
		}
	})
	// DNS для прямых сайтов. Когда подключено, спрашиваем через само ядро (Clash API /dns/query): это ровно тот путь,
	// которым ходят программы. Напрямую из UniConnect порт 53 при TUN закрыт защитой от утечек DNS (strict_route).
	run(func() {
		if on {
			how := map[string]string{"tls": " по DNS-over-TLS", "https": " по DNS-over-HTTPS", "cf": " (сейчас вместо него Cloudflare DoH)"}[b.dnsModeNow(localDNS)]
			if ms, err := b.coreDNS(homeProbe); err == nil {
				add("dns", "DNS для прямых сайтов", "ok", fmt.Sprintf("%s → %s%s: ответ за %d мс", homeProbe, OrS(localDNS, "DNS по умолчанию"), how, ms))
				return
			} else if net.ParseIP(localDNS) != nil {
				// по UDP из этой сети не отвечает: пробуем тот же DNS по DoT/DoH и сразу чиним подключение
				b.forgetDNSPlan(localDNS)
				if mode, _ := b.localDNSPlan(localDNS); mode == "tls" || mode == "https" {
					add("dns", "DNS для прямых сайтов", "warn", fmt.Sprintf("%s по UDP не отвечает из этой сети, а по %s отвечает. Переключаю на него — подключение обновится за пару секунд", localDNS, map[string]string{"tls": "DNS-over-TLS", "https": "DNS-over-HTTPS"}[mode]))
					b.scheduleReconnect(1500*time.Millisecond, "DNS для прямых сайтов: "+localDNS+" по "+strings.ToUpper(mode))
					return
				}
				add("dns", "DNS для прямых сайтов", "fail", fmt.Sprintf("%s не отвечает из этой сети ни по UDP, ни по DoT/DoH (%s): сайты напрямую не откроются. Выберите другой DNS в «Маршрутизация → DNS»", localDNS, err.Error()))
			} else {
				add("dns", "DNS для прямых сайтов", "fail", fmt.Sprintf("%s не отвечает (%s): сайты напрямую не откроются. Выберите другой DNS в «Маршрутизация → DNS»", OrS(localDNS, "DNS для прямых сайтов"), err.Error()))
			}
			return
		}
		if net.ParseIP(localDNS) == nil {
			add("dns", "DNS для прямых сайтов", "ok", "сервер "+OrS(localDNS, "по умолчанию")+" (проверка только для адреса IP)")
			return
		}
		ok, best := 0, -1
		for i := 0; i < 3; i++ {
			if ms := dnsProbe(localDNS, phys, 2*time.Second); ms > 0 {
				ok++
				if best < 0 || ms < best {
					best = ms
				}
			}
		}
		switch {
		case ok == 3:
			add("dns", "DNS для прямых сайтов", "ok", fmt.Sprintf("%s отвечает, %d мс", localDNS, best))
		case ok > 0:
			add("dns", "DNS для прямых сайтов", "warn", fmt.Sprintf("%s отвечает с перебоями (%d из 3). Сайты напрямую могут открываться через раз — выберите другой DNS в «Маршрутизация → DNS»", localDNS, ok))
		default:
			add("dns", "DNS для прямых сайтов", "fail", localDNS+" не отвечает: сайты напрямую не откроются. Выберите другой DNS в «Маршрутизация → DNS» (например, Cloudflare 1.1.1.1)")
		}
	})
	// интернет через VPN
	run(func() {
		if !on {
			add("vpn", "Интернет через VPN", "warn", "проверка доступна после подключения")
			return
		}
		if ms, err := b.CheckConnection(); err == nil {
			add("vpn", "Интернет через VPN", "ok", fmt.Sprintf("ответ за %d мс", ms))
		} else {
			add("vpn", "Интернет через VPN", "fail", "запрос через сервер не прошёл: "+err.Error()+". Попробуйте другой сервер.")
		}
	})
	// WARP
	if Truthy(Path(set, "warp", "on")) {
		run(func() {
			if ms := tcpPing("api.cloudflareclient.com", 443, 4*time.Second, phys); ms > 0 {
				add("warp", "Регистрация WARP", "ok", fmt.Sprintf("api.cloudflareclient.com доступен, %d мс", ms))
			} else {
				add("warp", "Регистрация WARP", "warn", "api.cloudflareclient.com недоступен напрямую: WARP зарегистрируется через ваш сервер")
			}
		})
	}
	wg.Wait()

	// скорость подключения
	if lastMs > 0 {
		lvl, d := "ok", fmt.Sprintf("последнее подключение — %.1f с", float64(lastMs)/1000)
		if steps != "" {
			d += " (" + steps + " с)"
		}
		if lastMs > 10000 {
			lvl = "warn"
			d += ". Дольше всего Windows создаёт адаптер TUN; кнопка VPN и ползунки маршрутов переключаются без переподключения"
		}
		add("speed", "Время подключения", lvl, d)
	}
	// Zapret
	if b.zapret != nil && isWindows && Truthy(Path(b.zapretPublic(), "enabled")) {
		zs := b.zapret.Status()
		own := zOwnEngine(b.zapret.cfg())
		switch {
		case own && Truthy(zs["running"]):
			add("zapret", "Zapret", "ok", "работает собственный модуль ядра")
		case own && zs["error"] != nil:
			add("zapret", "Zapret", "fail", Str(zs["error"]))
		case own:
			add("zapret", "Zapret", "warn", "включён, но сейчас не работает"+OrS(map[bool]string{true: " (ждёт запуска выбранных программ)"}[Truthy(Path(b.zapretPublic(), "watch"))], ""))
		case Str(Obj(b.zapret.Info())["dir"]) == "":
			add("zapret", "Zapret", "fail", "сборка zapret не найдена в папке программы. Нажмите «Обновить сборку» на вкладке Zapret.")
		case !isAdmin():
			add("zapret", "Zapret", "fail", "нужны права администратора (WinDivert)")
		case Truthy(zs["running"]):
			add("zapret", "Zapret", "ok", "работает, стратегия «"+Str(zs["strategy"])+"»")
		default:
			add("zapret", "Zapret", "warn", "включён, но сейчас не запущен"+OrS(map[bool]string{true: " (ждёт запуска выбранных программ)"}[Truthy(Path(b.zapretPublic(), "watch"))], ""))
		}
	}
	// разблокировка серверов
	n := 0
	for _, c := range ub {
		if Truthy(Obj(c)["on"]) {
			n++
		}
	}
	if n > 0 {
		add("unblock", "Разблокировать сервер", "ok", fmt.Sprintf("включено для %d %s", n, plural(n, "сервера", "серверов", "серверов")))
	}

	out := L{}
	for _, id := range order {
		if r, ok := rows[id]; ok {
			out = append(out, M{"id": r.id, "title": r.title, "level": r.level, "detail": r.detail})
		}
	}
	var sum []string
	for _, r := range out {
		sum = append(sum, Str(Obj(r)["id"])+"="+Str(Obj(r)["level"]))
	}
	b.Log("Диагностика: " + strings.Join(sum, " "))
	return out, nil
}

func plural(n int, one, few, many string) string {
	switch {
	case n%10 == 1 && n%100 != 11:
		return one
	case n%10 >= 2 && n%10 <= 4 && (n%100 < 10 || n%100 >= 20):
		return few
	}
	return many
}

// dnsProbe — запрос A для «ya.ru» к DNS-серверу по UDP с физического адаптера (мимо TUN). Мс или -1.
func dnsProbe(server, local string, timeout time.Duration) int {
	d := net.Dialer{Timeout: timeout}
	if local != "" {
		bindDirect(&d, local, "udp")
	}
	c, err := d.Dial("udp", net.JoinHostPort(server, "53"))
	if err != nil {
		return -1
	}
	defer c.Close()
	id := uint16(time.Now().UnixNano())
	q := make([]byte, 12, 64)
	binary.BigEndian.PutUint16(q[0:], id)
	binary.BigEndian.PutUint16(q[2:], 0x0100) // рекурсия
	binary.BigEndian.PutUint16(q[4:], 1)
	for _, l := range []string{"ya", "ru"} {
		q = append(q, byte(len(l)))
		q = append(q, l...)
	}
	q = append(q, 0, 0, 1, 0, 1)
	t0 := time.Now()
	_ = c.SetDeadline(t0.Add(timeout))
	if _, err := c.Write(q); err != nil {
		return -1
	}
	buf := make([]byte, 512)
	for {
		n, err := c.Read(buf)
		if err != nil {
			return -1
		}
		if n >= 12 && binary.BigEndian.Uint16(buf) == id {
			return max(1, int(time.Since(t0).Milliseconds()))
		}
	}
}

// homeProbeDomain — сайт страны для проверки DNS «напрямую».
func homeProbeDomain(cc string) string {
	m := map[string]string{"ru": "ya.ru", "pl": "onet.pl", "ua": "ukr.net", "by": "onliner.by", "kz": "kaspi.kz", "de": "spiegel.de", "fi": "yle.fi",
		"lt": "delfi.lt", "lv": "delfi.lv", "ee": "delfi.ee", "cz": "seznam.cz", "ge": "tbc.ge", "am": "news.am", "tr": "hurriyet.com.tr"}
	return OrS(m[cc], "ya.ru")
}

// coreDNS — запрос имени через DNS самого ядра (по его правилам); время ответа в мс.
func (b *Backend) coreDNS(name string) (int, error) {
	b.mu.Lock()
	api := CopyM(b.apiInfo)
	b.mu.Unlock()
	if api == nil || Int(api["apiPort"]) == 0 {
		return -1, fmt.Errorf("ядро не запущено")
	}
	req, _ := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d/dns/query?name=%s&type=A", Int(api["apiPort"]), name), nil)
	req.Header.Set("Authorization", "Bearer "+Str(api["secret"]))
	t0 := time.Now()
	res, err := (&http.Client{Timeout: 8 * time.Second, Transport: &http.Transport{Proxy: nil}}).Do(req)
	if err != nil {
		return -1, fmt.Errorf("ядро не ответило")
	}
	defer res.Body.Close()
	var out struct {
		Status  int
		Answer  []any
		Message string `json:"message"`
	}
	_ = json.NewDecoder(res.Body).Decode(&out)
	if res.StatusCode >= 300 {
		return -1, fmt.Errorf("%s", OrS(out.Message, fmt.Sprintf("HTTP %d", res.StatusCode)))
	}
	if out.Status != 0 || len(out.Answer) == 0 {
		return -1, fmt.Errorf("пустой ответ")
	}
	return max(1, int(time.Since(t0).Milliseconds())), nil
}
