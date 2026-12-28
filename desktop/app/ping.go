package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

const udpProbeURL = "http://cp.cloudflare.com/generate_204"

func (b *Backend) tunActive() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return Str(b.status["state"]) == "on" && Truthy(b.status["tun"])
}

func msOrNil(v int) any {
	if v < 0 {
		return nil
	}
	return v
}

func (b *Backend) PingServers(scope string, override M) (M, error) {
	b.mu.Lock()
	if b.pingRun != nil {
		b.mu.Unlock()
		return nil, errors.New("Проверка уже идёт, подождите")
	}
	cfg := normalizePing(Merge(CopyM(Obj(b.settings()["ping"])), override))
	// Своя группа «Авто» — не сервер: у неё нет собственного отклика, поэтому измеряется каждый её участник отдельно.
	var list []M
	for _, x := range b.servers() {
		sub := Str(x["subId"])
		if id, one := strings.CutPrefix(scope, "id:"); one { // точечная проверка одного сервера
			if Str(x["id"]) == id {
				if isAutoGroup(x) {
					list = append(list, b.groupMembers(x)...)
				} else {
					list = append(list, x)
				}
			}
			continue
		}
		if isAutoGroup(x) {
			continue
		}
		if scope == "all" || (scope == "manual" && sub == "") || (scope != "manual" && sub == scope) {
			list = append(list, x)
		}
	}
	method := Str(cfg["method"])
	needURL := method == "get" || method == "head"
	if needURL && !regexp.MustCompile(`(?i)^https?://\S+$`).MatchString(Str(cfg["url"])) {
		b.mu.Unlock()
		return nil, errors.New("Тестовый URL должен начинаться с http:// или https://")
	}
	if len(list) == 0 {
		b.mu.Unlock()
		return nil, errors.New("Нет серверов для проверки")
	}
	if needURL && !b.core.Installed() {
		b.mu.Unlock()
		return nil, errNoCore
	}
	pending := L{}
	for _, x := range list {
		pending = append(pending, x["id"])
	}
	b.pingRun = M{"done": 0, "total": len(list), "scope": scope, "method": method, "pending": pending}
	run := Copy(b.pingRun)
	stop := make(chan struct{})
	b.pingStop = stop
	b.mu.Unlock()
	stopped := func() bool {
		select {
		case <-stop:
			return true
		default:
			return false
		}
	}
	b.Emit("pingState", run)
	msg := fmt.Sprintf("Проверка серверов: %d шт., способ «%s»", len(list), method)
	if needURL {
		msg += ", адрес " + Str(cfg["url"])
	}
	b.Log(msg)
	var i int
	var imu sync.Mutex
	var wg sync.WaitGroup
	for w := 0; w < 12; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				imu.Lock()
				if i >= len(list) || stopped() {
					imu.Unlock()
					return
				}
				s := list[i]
				i++
				imu.Unlock()
				ms := b.pingOne(s, cfg)
				id := Str(s["id"])
				at := time.Now().UnixMilli()
				how := pingHow(s, cfg, ms)
				b.mu.Lock()
				if stopped() { // остановили, пока ждали ответа: этот результат уже не нужен
					b.mu.Unlock()
					return
				}
				b.pings[id], b.pingAt[id], b.pingHow[id] = msOrNil(ms), at, how
				b.pingRun["done"] = Int(b.pingRun["done"]) + 1
				left := L{}
				for _, p := range Arr(b.pingRun["pending"]) {
					if Str(p) != id {
						left = append(left, p)
					}
				}
				b.pingRun["pending"] = left
				run := Copy(b.pingRun)
				b.mu.Unlock()
				b.Emit("ping", M{"id": id, "ms": msOrNil(ms), "at": at, "how": how})
				b.Emit("pingState", run)
			}
		}()
	}
	finished := make(chan struct{})
	go func() { wg.Wait(); close(finished) }()
	select {
	case <-finished:
	case <-stop: // начатые проверки доживают в фоне до своего тайм-аута, их результат отбрасывается
	}
	ok := 0
	b.mu.Lock()
	for _, s := range list {
		if b.pings[Str(s["id"])] != nil {
			ok++
		}
	}
	done := Int(b.pingRun["done"])
	b.pingRun, b.pingStop = nil, nil
	b.mu.Unlock()
	if stopped() {
		b.Log(fmt.Sprintf("Проверка серверов остановлена: проверено %d из %d", done, len(list)))
	} else {
		b.Log(fmt.Sprintf("Проверка завершена: доступно %d из %d", ok, len(list)))
	}
	b.Emit("pingState", nil)
	b.pushState()
	return M{"total": len(list), "ok": ok, "done": done, "cancelled": stopped()}, nil
}

// CancelPing — остановить проверку серверов. Уже полученные значения остаются.
func (b *Backend) CancelPing() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.pingStop != nil {
		select {
		case <-b.pingStop:
		default:
			close(b.pingStop)
		}
	}
}

// pingHow — чем измерен отклик и чем закончилось: число без способа измерения сравнивать не с чем.
func pingHow(s, cfg M, ms int) M {
	method := "TCP"
	timeout := Int(cfg["timeout"])
	switch m := Str(cfg["method"]); {
	case Truthy(cfg["exact"]) || Obj(s["group"]) != nil || m == "uni" && udpProtocols[Str(s["protocol"])] || m == "tcp" && udpProtocols[Str(s["protocol"])]:
		method, timeout = "запрос через сервер", max(timeout, 5000)
	case m == "get" || m == "head":
		method = "HTTP " + strings.ToUpper(m) + " через сервер"
	case m == "icmp":
		method = "ICMP"
	}
	status := "ok"
	if ms < 0 {
		status = "timeout"
	}
	return M{"method": method, "status": status, "timeout": timeout}
}

// pingOne — задержка до сервера в мс, -1 — не ответил.
func (b *Backend) pingOne(s M, cfg M) int {
	if isAutoGroup(s) { // своя группа «Авто»: лучший из участников
		b.mu.Lock()
		members := b.groupMembers(s)
		b.mu.Unlock()
		top := -1
		for i, m := range members {
			if i >= 8 {
				break
			}
			if v := b.pingOne(m, cfg); v > 0 && (top < 0 || v < top) {
				top = v
			}
		}
		return top
	}
	bind := ""
	if b.tunActive() {
		bind = physicalAddress()
	}
	timeout := time.Duration(Int(cfg["timeout"])) * time.Millisecond
	attempts := max(1, Int(cfg["attempts"]))
	method := Str(cfg["method"])
	// точная проверка: настоящий запрос через сервер. TCP-рукопожатие может пройти, а DPI потом режет соединение —
	// такой сервер в точной проверке честно «не отвечает». Группы «авто» проверяются так всегда: у них много узлов.
	if Truthy(cfg["exact"]) || Obj(s["group"]) != nil {
		return b.exactPing(s, cfg, bind)
	}
	if method == "get" || method == "head" {
		return b.withTempProxy(s, bind, func(port int) int {
			return best(func() int {
				r, err := requestViaProxy(port, Str(cfg["url"]), map[string]string{"get": "GET", "head": "HEAD"}[method], nil, "", timeout)
				if err != nil {
					return -1
				}
				return max(1, r.Ms)
			}, attempts)
		})
	}
	host := Str(s["address"])
	// Использование физического адаптера для DNS-запроса, если это возможно,
	// но в текущей реализации DNS-резолвер не поддерживает bindDirect.
	// Для улучшения стабильности проверки при активном TUN, доверяем локальному кэшу или резолвим через системный DNS.
	if ips := b.lookup(host, 0, 4*time.Second); len(ips) > 0 { // проверка всегда спрашивает свежий адрес и обновляет кэш
		host = ips[0]
	}
	if method == "icmp" {
		return best(func() int { return icmpPing(host, timeout, bind) }, attempts)
	}
	if udpProtocols[Str(s["protocol"])] { // Hysteria2, TUIC, WireGuard: TCP-порт у них не слушает
		return b.udpProbe(s, cfg, bind)
	}
	useBind := bind // пинг всегда напрямую: через физический адаптер, мимо TUN
	port := Int(s["port"])
	ms := best(func() int { return tcpPing(host, port, timeout, useBind) }, attempts)
	if ms < 0 && useBind != "" {
		ms = tcpPing(host, port, timeout, "")
	}
	if b.tunActive() && ms >= 0 && ms <= 2 && !isPrivateIP(host) { // ответил сам TUN, а не сервер
		return -1
	}
	return ms
}

func (b *Backend) exactPing(s, cfg M, bind string) int {
	b.tempSem <- struct{}{}
	defer func() { <-b.tempSem }()
	timeout := time.Duration(max(Int(cfg["timeout"]), 5000)) * time.Millisecond
	probe := Str(cfg["url"])
	if !strings.HasPrefix(probe, "http") {
		probe = udpProbeURL
	}
	if ms := b.corePing(s, probe, timeout, max(1, min(Int(cfg["attempts"]), 3))); ms != -2 {
		return ms
	}
	return b.withTempProxy(s, bind, func(port int) int {
		return best(func() int {
			r, err := requestViaProxy(port, probe, "GET", nil, "", timeout)
			if err != nil || r.Status >= 500 {
				return -1
			}
			return max(1, r.Ms)
		}, max(1, min(Int(cfg["attempts"]), 3)))
	})
}

func (b *Backend) udpProbe(s, cfg M, bind string) int {
	b.tempSem <- struct{}{}
	defer func() { <-b.tempSem }()
	timeout := time.Duration(max(Int(cfg["timeout"]), 5000)) * time.Millisecond
	if ms := b.corePing(s, udpProbeURL, timeout, 2); ms != -2 {
		return ms
	}
	return b.withTempProxy(s, bind, func(port int) int {
		return best(func() int {
			r, err := requestViaProxy(port, udpProbeURL, "GET", nil, "", timeout)
			if err != nil || r.Status >= 500 {
				return -1
			}
			return max(1, r.Ms)
		}, max(2, min(Int(cfg["attempts"]), 3)))
	})
}

func (b *Backend) reservePorts(n int) ([]int, error) {
	b.resMu.Lock()
	defer b.resMu.Unlock()
	var out []int
	start := 20000 + rand.Intn(20000)
	for len(out) < n {
		p, err := freePort(start, b.reserved)
		if err != nil {
			for _, q := range out {
				delete(b.reserved, q)
			}
			return nil, err
		}
		b.reserved[p] = true
		out = append(out, p)
		start = p + 1
	}
	return out, nil
}

func (b *Backend) releasePorts(ps ...int) {
	b.resMu.Lock()
	for _, p := range ps {
		delete(b.reserved, p)
	}
	b.resMu.Unlock()
}

// withTempProxy — временное ядро с одним сервером (глобальный режим) для проверки через него.
func (b *Backend) withTempProxy(server M, bind string, fn func(port int) int) int {
	if !b.core.Installed() {
		return -1
	}
	b.mu.Lock()
	servers := withoutGroups(b.servers())
	if _, err := PickCore(server, byID(servers), "auto", map[string]bool{"uni": true}); err != nil {
		b.mu.Unlock()
		return -1
	}
	empty := func() M { return M{"domains": L{}, "ips": L{}} }
	profile := Merge(CopyM(Obj(b.state["profile"])), M{"serverBindings": L{}, "excludedRoutes": L{}, "fakeDns": false, "globalProxy": true,
		"rules": M{"direct": empty(), "proxy": empty(), "block": empty()}})
	ipType := b.settings()["ipType"]
	resolved := b.lastResolved
	b.mu.Unlock()
	ports, err := b.reservePorts(2)
	if err != nil {
		return -1
	}
	defer b.releasePorts(ports...)
	socks, http := ports[0], ports[1]
	gen, err := GenerateSingboxConfig(GenInput{Profile: profile, Servers: servers, SelectedServerID: Str(server["id"]), BindAddress: bind, Resolved: resolved,
		RuleSetDir: b.core.RuleSetDir(), Uni: true,
		Settings: M{"mode": "global", "bypassMesh": false, "ipType": ipType, "logLevel": "error", "tun": M{"enabled": false},
			"systemProxy": M{"enabled": true, "socksPort": socks, "httpPort": http, "listen": "127.0.0.1"}, "sniffing": M{"enabled": false}}})
	if err != nil {
		return -1
	}
	_ = os.MkdirAll(b.core.Dir, 0o755)
	cfgPath := filepath.Join(b.core.Dir, fmt.Sprintf("temp-%d.json", socks))
	data, _ := json.Marshal(gen.Config)
	if os.WriteFile(cfgPath, data, 0o644) != nil {
		return -1
	}
	defer os.Remove(cfgPath)
	cmd := exec.Command(b.core.Bin(), "run", "-c", cfgPath, "-D", b.core.Dir)
	cmd.Dir = b.core.Dir
	hideWindow(cmd)
	if cmd.Start() != nil {
		return -1
	}
	dead := make(chan struct{})
	go func() { _ = cmd.Wait(); close(dead) }()
	defer func() { _ = cmd.Process.Kill(); <-dead }()
	// на Windows большое ядро (с NaiveProxy) при первом запуске может проверять антивирус — ждём дольше
	if !waitPort(http, 15*time.Second) {
		return -1
	}
	select {
	case <-dead:
		return -1
	default:
	}
	return fn(http)
}

func (b *Backend) runHealth() {
	b.mu.Lock()
	if !Truthy(b.settings()["autoHealth"]) || b.pingRun != nil || b.gameMode.Load() { // в игре фоновые проверки не нужны: они добавляют пинг
		b.mu.Unlock()
		return
	}
	list := withoutGroups(b.servers()) // отклик группы «Авто» — это отклики её участников, своего у неё нет
	// точная проверка в фоне — только через уже работающее ядро: поднимать ядро на каждый сервер каждые 2 минуты слишком тяжело
	exact := Truthy(Obj(b.settings()["ping"])["exact"]) && Str(b.status["state"]) == "on"
	b.mu.Unlock()
	jobs := make(chan M)
	var wg sync.WaitGroup
	for w := 0; w < 12; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for s := range jobs {
				ms := b.pingOne(s, M{"method": "uni", "timeout": 3000, "attempts": 1, "exact": exact})
				b.mu.Lock()
				b.health[Str(s["id"])] = M{"ms": msOrNil(ms), "at": time.Now().UnixMilli()}
				b.mu.Unlock()
			}
		}()
	}
	for _, s := range list {
		if b.gameMode.Load() { // игра запустилась посреди проверки — остальные серверы подождут
			break
		}
		jobs <- s
	}
	close(jobs)
	wg.Wait()
	b.mu.Lock()
	h := Copy(b.health)
	b.mu.Unlock()
	b.Emit("health", h)
}

func sortByScore(l []M, score func(M) float64) {
	sort.SliceStable(l, func(i, j int) bool { return score(l[i]) < score(l[j]) })
}
