// Сквозная проверка собранной программы на любой системе: тестовый сервер Shadowsocks на этом же компьютере →
// UniConnect добавляет его по ссылке → подключается → сайт открывается через локальный прокси программы.
// TUN и системный прокси выключены, настройки пишутся во временную папку. Потом то же делают программы с именами игр и
// античитов: они должны идти мимо сервера, а с выключенной настройкой — через него.
//
//	go run ./tools/smoke -dir <распакованная папка UniConnect>
//	go run ./tools/smoke -dir <папка> -proxy    # Windows, только тестовая машина: остаётся ли прокси в параметрах (proxy_windows.go)
//	go run ./tools/smoke -dir <папка> -smart    # умное переключение: серверы с задержкой, потерями и сбоями (smart.go)
//	go run ./tools/smoke -dir <папка> -live     # правки во время работы: VPN не прерывается, утечек нет (live.go; Windows — только тестовая машина)
//	go run ./tools/smoke -dir <папка> -guard    # защита наборов с настоящим адаптером (guard.go; только стенд с Windows)
//	go run ./tools/smoke -dir <папка> -direct   # VPN и Zapret включены вместе: прямые сайты открываются (direct.go; только стенд с Windows)
//	go run ./tools/smoke -dir <папка> -crash    # ядро падает раз за разом: мимо VPN не уходит ни одного пакета (crash.go; только тестовая машина с Windows)
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Имя настоящее, но тестовый сервер направляет всё к себе: этот ответ можно получить только через него,
// поэтому проверке не нужны ни интернет, ни внешний DNS.
const (
	target = "http://example.com/uniconnect-smoke"
	answer = "uniconnect-smoke-ok"
)

func main() {
	if len(os.Args) == 4 && os.Args[1] == "fetch" { // копия этой проверки под именем другой программы, см. checkAntiCheat
		fetch(os.Args[2], os.Args[3])
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "sleep" { // она же под именем игры, см. checkSmart
		time.Sleep(10 * time.Minute)
		return
	}
	dir := flag.String("dir", "", "папка с UniConnect и bin/uniconnect-core")
	proxy := flag.Bool("proxy", false, "проверить, что прокси не остаётся в параметрах Windows")
	smart := flag.Bool("smart", false, "проверить умное переключение серверов (около десяти минут)")
	live := flag.Bool("live", false, "проверить, что правки не прерывают VPN и не показывают настоящий IP")
	crash := flag.Bool("crash", false, "проверить, что при падении ядра мимо VPN ничего не уходит (только Windows)")
	guard := flag.Bool("guard", false, "проверить защиту наборов: VPN выключен, ядро упало, VPN вернулся (только Windows, стенд)")
	direct := flag.Bool("direct", false, "проверить, что прямые сайты открываются вместе с VPN и Zapret (только Windows, стенд)")
	zapret := flag.Bool("zapret", false, "проверить собственный Zapret с настоящим драйвером (только Windows)")
	flag.Parse()
	check, done := run, "программа и ядро работают, сайт открылся через сервер"
	if *proxy {
		check, done = checkProxy, "прокси не остаётся в параметрах Windows"
	}
	if *smart {
		check, done = checkSmart, "сервер меняется только тогда, когда это нужно"
	}
	if *live {
		check, done = checkLive, "правки не прерывают VPN, мимо него ничего не уходит"
	}
	if *crash {
		check, done = checkCrash, "при падении ядра мимо VPN не ушло ни одного пакета"
	}
	if *guard {
		check, done = checkGuard, "защищённый набор без VPN закрыт, остальной интернет работает"
	}
	if *direct {
		check, done = checkDirect, "прямые сайты открываются и с VPN, и с Zapret"
	}
	if *zapret {
		check, done = checkZapret, "Zapret работает и без VPN, и вместе с ним"
	}
	if err := check(*dir); err != nil {
		// строка «::error::» видна в GitHub Actions как пометка у шага
		fmt.Printf("::error::%s/%s: %s\n", runtime.GOOS, runtime.GOARCH, strings.ReplaceAll(err.Error(), "\n", " ⏎ "))
		os.Exit(1)
	}
	fmt.Printf("OK %s/%s: %s\n", runtime.GOOS, runtime.GOARCH, done)
}

type journal struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (j *journal) Write(p []byte) (int, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.b.Write(p)
}

func (j *journal) tail(n int) string {
	j.mu.Lock()
	defer j.mu.Unlock()
	lines := strings.Split(strings.TrimSpace(j.b.String()), "\n")
	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}

// Порт, свободный и для TCP, и для UDP: сервер Shadowsocks занимает оба, а в Windows
// часть UDP-портов зарезервирована системой, даже когда TCP с тем же номером свободен.
func freePort() int {
	// Windows резервирует порты целыми сотнями подряд, поэтому берём случайные и ниже тех, что система раздаёт сама
	var last error
	for range 200 {
		port := 20000 + rand.IntN(12000)
		addr := fmt.Sprintf("127.0.0.1:%d", port)
		l, err := net.Listen("tcp", addr)
		if err != nil {
			last = err
			continue
		}
		u, err := net.ListenPacket("udp", addr)
		_ = l.Close()
		if err != nil {
			last = err
			continue
		}
		_ = u.Close()
		return port
	}
	panic(last)
}

func exeName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// coreFile — ядро, которое запустит программа: стандартный профиль из cores.json или единственное, как раньше.
func coreFile(dir string) string {
	raw, err := os.ReadFile(filepath.Join(dir, "bin", "cores.json"))
	if err == nil {
		var m struct {
			Cores []struct{ Profile, File string }
		}
		_ = json.Unmarshal(raw, &m)
		for _, c := range m.Cores {
			if c.Profile == "adaptive" {
				return filepath.Join(dir, "bin", c.File)
			}
		}
	}
	return filepath.Join(dir, "bin", exeName("uniconnect-core"))
}

// fake — что подменяет тестовый сервер.
type fake int

const (
	everything fake = iota // всё попадает на один сайт, кроме порта 443: замер задержки в ядре всегда идёт на настоящий www.gstatic.com, подделать его сертификат нельзя
	somePorts              // порт 80 и время по UDP, остальное идёт куда просили: с включённым адаптером через сервер проходит и DNS самой машины
	twoHosts               // только leakAddr и leakUDP. Через адаптер идёт весь трафик машины, поэтому сам сервер ходит мимо туннеля, прямо через сетевую карту, как Tailscale, и назван его именем
)

// startServer — тестовый сервер: то же ядро в роли сервера Shadowsocks.
func startServer(dir, tmp string, what fake) (link string, log *journal, stop func(), err error) {
	coreBin := coreFile(dir)
	out, err := exec.Command(coreBin, "version").CombinedOutput()
	if err != nil {
		return "", nil, nil, fmt.Errorf("ядро не запускается: %v: %s", err, out)
	}
	fmt.Print(string(out))
	if s := os.Getenv("SMOKE_SERVER"); s != "" { // собственное ядро — клиент: сервер Shadowsocks изображает прежнее
		coreBin = s
	}
	site, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, nil, err
	}
	go func() {
		_ = http.Serve(site, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			for r.URL.Path == "/stream" && r.Context().Err() == nil { // долгое соединение
				_, _ = io.WriteString(w, ".")
				_ = http.NewResponseController(w).Flush()
				time.Sleep(200 * time.Millisecond)
			}
			_, _ = io.WriteString(w, answer)
		}))
	}()
	probe, err := newRoad("www.gstatic.com:443", 0)
	if err != nil {
		return "", nil, nil, err
	}
	port := freePort()
	file := filepath.Join(tmp, "server.json")
	cfg := fmt.Sprintf(`{"log":{"level":"info"},"inbounds":[{"type":"shadowsocks","tag":"in","listen":"127.0.0.1","listen_port":%d,"method":"aes-128-gcm","password":"smoke-test"}],"outbounds":[{"type":"direct","tag":"direct"}],"route":{"rules":[{"port":443,"network":"tcp","action":"route","outbound":"direct","override_address":"127.0.0.1","override_port":%d},{"action":"route-options","override_address":"127.0.0.1","override_port":%d}],"final":"direct"}}`, port, probe.l.Addr().(*net.TCPAddr).Port, site.Addr().(*net.TCPAddr).Port)
	if what != everything {
		clock, err := net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			return "", nil, nil, err
		}
		go func() {
			b := make([]byte, 200)
			for {
				_, from, err := clock.ReadFrom(b)
				if errors.Is(err, net.ErrClosed) {
					return
				}
				if err == nil {
					_, _ = clock.WriteTo([]byte(answer), from)
				}
			}
		}()
		toSite, toClock, card := "", "", ""
		if what == twoHosts {
			toSite, toClock, card = fmt.Sprintf(`"ip_cidr":["%s/32"],`, leakAddr), fmt.Sprintf(`"ip_cidr":["%s/32"],`, leakUDP), `"auto_detect_interface":true,`
			data, err := os.ReadFile(coreBin)
			if err != nil {
				return "", nil, nil, err
			}
			coreBin = filepath.Join(tmp, exeName("tailscaled"))
			if err := os.WriteFile(coreBin, data, 0o755); err != nil {
				return "", nil, nil, err
			}
		}
		cfg = fmt.Sprintf(`{"log":{"level":"info"},"inbounds":[{"type":"shadowsocks","tag":"in","listen":"127.0.0.1","listen_port":%d,"method":"aes-128-gcm","password":"smoke-test"}],"outbounds":[{"type":"direct","tag":"direct"}],"route":{%s"rules":[{%s"port":80,"network":"tcp","action":"route","outbound":"direct","override_address":"127.0.0.1","override_port":%d},{%s"port":123,"network":"udp","action":"route","outbound":"direct","override_address":"127.0.0.1","override_port":%d}],"final":"direct"}}`,
			port, card, toSite, site.Addr().(*net.TCPAddr).Port, toClock, clock.LocalAddr().(*net.UDPAddr).Port)
	}
	if err := os.WriteFile(file, []byte(cfg), 0o600); err != nil {
		return "", nil, nil, err
	}
	log = &journal{}
	srv := exec.Command(coreBin, "run", "-c", file, "-D", tmp, "--disable-color")
	srv.Stdout, srv.Stderr = log, log
	if err := srv.Start(); err != nil {
		return "", nil, nil, err
	}
	serverPID = srv.Process.Pid
	link = fmt.Sprintf("ss://%s@127.0.0.1:%d#smoke", base64.RawURLEncoding.EncodeToString([]byte("aes-128-gcm:smoke-test")), port)
	return link, log, func() { _ = srv.Process.Kill(); _, _ = srv.Process.Wait(); _, _ = site.Close(), probe.l.Close() }, nil
}

var serverPID int // ядро, которое изображает сервер

// program — запущенный UniConnect.
type program struct {
	cmd         *exec.Cmd
	data        string // папка настроек
	httpPort    int
	base, token string
	log         *journal
	client      *http.Client
}

// startProgram — запустить UniConnect без окна. Настройки пишутся, только если их ещё нет: повторный запуск видит то, что
// осталось от прошлого.
func startProgram(dir, tmp string, settings map[string]any) (*program, error) {
	p := &program{data: filepath.Join(tmp, "data"), log: &journal{}, client: &http.Client{Timeout: 60 * time.Second, Transport: &http.Transport{}}}
	rt := filepath.Join(tmp, "runtime")
	for _, d := range []string{p.data, rt} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, err
		}
	}
	uiPort, file := freePort(), filepath.Join(p.data, "state.json")
	var state map[string]any
	if old, err := os.ReadFile(file); err == nil {
		if err := json.Unmarshal(old, &state); err != nil {
			return nil, err
		}
		p.httpPort = int(state["settings"].(map[string]any)["httpPort"].(float64))
	} else {
		p.httpPort = freePort()
		set := map[string]any{"onboarded": true, "tun": false, "systemProxy": false, "autostart": false, "autoConnect": false, "autoHealth": false,
			"checkUpdates": false, "gameMode": false, "mode": "global", "mainOff": false, "httpPort": p.httpPort, "socksPort": freePort(),
			"defaultsV": 3, "tunnelV": 2, "webPanelV": 2}
		for k, v := range settings {
			set[k] = v
		}
		js, _ := json.Marshal(map[string]any{"proxyOwned": false, "settings": set})
		if err := os.WriteFile(file, js, 0o600); err != nil {
			return nil, err
		}
	}
	p.cmd = exec.Command(filepath.Join(dir, exeName("UniConnect")), "--no-window")
	p.cmd.Stdout, p.cmd.Stderr = p.log, p.log
	p.cmd.Env = append(os.Environ(), "UNICONNECT_PORT="+fmt.Sprint(uiPort), "UNICONNECT_NO_ELEVATE=1", "UNICONNECT_NO_WINDOW=1",
		"__COMPAT_LAYER=RunAsInvoker", "VPN_DATA_DIR="+p.data, "VPN_RUNTIME_DIR="+rt, "VPN_ROOT="+dir)
	if err := p.cmd.Start(); err != nil {
		return nil, fmt.Errorf("программа не запускается: %v", err)
	}
	p.base = fmt.Sprintf("http://127.0.0.1:%d", uiPort)
	var page []byte
	if err := wait(30*time.Second, func() error {
		res, err := p.client.Get(p.base + "/")
		if err != nil {
			return err
		}
		defer res.Body.Close()
		page, err = io.ReadAll(res.Body)
		return err
	}); err != nil {
		defer p.kill()
		return nil, p.fail("интерфейс не открылся", err)
	}
	m := regexp.MustCompile(`name="token" content="([0-9a-f]+)"`).FindSubmatch(page)
	if m == nil {
		defer p.kill()
		return nil, p.fail("интерфейс не открылся", errors.New("на странице нет ключа: файлы окна не вошли в сборку"))
	}
	p.token = string(m[1])
	return p, nil
}

// kill — программу гасим без «выхода», вместе с дочерними процессами.
func (p *program) kill() {
	if runtime.GOOS == "windows" {
		_ = exec.Command("taskkill", "/PID", fmt.Sprint(p.cmd.Process.Pid), "/T", "/F").Run()
	} else {
		_ = p.cmd.Process.Signal(os.Interrupt)
		time.Sleep(3 * time.Second)
		_ = p.cmd.Process.Kill()
	}
	_, _ = p.cmd.Process.Wait()
}

func (p *program) fail(what string, e error) error {
	logs, _ := os.ReadFile(filepath.Join(p.data, "server.log"))
	l := strings.Split(strings.TrimSpace(string(logs)), "\n")
	return fmt.Errorf("%s: %v\nжурнал программы:\n%s\n%s", what, e, strings.Join(l[max(0, len(l)-15):], "\n"), p.log.tail(8))
}

func (p *program) call(method string, args ...any) (any, error) {
	body, _ := json.Marshal(map[string]any{"method": method, "args": args})
	req, _ := http.NewRequest("POST", p.base+"/api", bytes.NewReader(body))
	req.Header.Set("x-token", p.token)
	res, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var r struct {
		OK    any    `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.NewDecoder(res.Body).Decode(&r); err != nil {
		return nil, err
	}
	if r.Error != "" {
		return nil, errors.New(r.Error)
	}
	return r.OK, nil
}

// addServer — добавить тестовый сервер по ссылке и выбрать его.
func (p *program) addServer(link string) error {
	if _, err := p.call("addLinks", link); err != nil {
		return p.fail("ссылка не добавилась", err)
	}
	st, err := p.call("getState")
	if err != nil {
		return p.fail("нет состояния", err)
	}
	servers, _ := st.(map[string]any)["servers"].([]any)
	if len(servers) != 1 {
		return p.fail("ссылка не добавилась", fmt.Errorf("серверов: %d", len(servers)))
	}
	if _, err := p.call("selectServer", servers[0].(map[string]any)["id"]); err != nil {
		return p.fail("сервер не выбран", err)
	}
	return nil
}

// checkZapret — «Zapret» с настоящим драйвером: без VPN его ведёт отдельное ядро, с VPN — основное, и обратно. Сайты сервиса здесь
// никто не блокирует, поэтому проверяется, что модуль работает, видит это и ничего не портит.
func checkZapret(dir string) error {
	tmp, err := os.MkdirTemp("", "uc-zapret-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	link, _, stop, err := startServer(dir, tmp, everything)
	if err != nil {
		return err
	}
	defer stop()
	p, err := startProgram(dir, tmp, map[string]any{"mode": "rules"})
	if err != nil {
		return err
	}
	defer p.kill()
	zapret := func() (z map[string]any) {
		st, err := p.call("getState")
		if err == nil {
			z, _ = st.(map[string]any)["zapret"].(map[string]any)
		}
		return
	}
	at := func(v any, path ...string) any {
		for _, k := range path {
			m, _ := v.(map[string]any)
			v = m[k]
		}
		return v
	}
	ready := func(what string, alone bool) error {
		t0 := time.Now()
		if err := wait(60*time.Second, func() error {
			z := zapret()
			if at(z, "runtime", "error") != nil {
				return fmt.Errorf("%v", at(z, "runtime", "error"))
			}
			if at(z, "runtime", "running") != true || (at(z, "runtime", "pid") != nil) != alone {
				return fmt.Errorf("не работает: %v", z["runtime"])
			}
			list, _ := at(z, "ownState", "services").([]any)
			for _, s := range list {
				if state := at(s, "parts", "web", "state"); at(s, "service") == "discord" && (state == "free" || state == "found") {
					return nil
				}
			}
			return fmt.Errorf("о Discord ничего не известно: %v", z["ownState"])
		}); err != nil {
			return p.fail(what, err)
		}
		fmt.Printf("OK %s (%.1f с)\n", what, time.Since(t0).Seconds())
		return nil
	}
	if _, err := p.call("zapretToggle", true); err != nil {
		return p.fail("Zapret не включился", err)
	}
	if err := ready("без VPN: отдельное ядро с драйвером, Discord открывается", true); err != nil {
		return err
	}
	if _, err := p.call("setZapret", map[string]any{"presets": map[string]any{"spotify": true}, "custom": []any{map[string]any{"name": "Игра", "exe": "game.exe"}}}); err != nil {
		return p.fail("настройки не сохранились", err)
	}
	if err := wait(40*time.Second, func() error {
		if list, _ := at(zapret(), "ownState", "services").([]any); len(list) != 3 {
			return fmt.Errorf("сервисов: %d", len(list))
		}
		return nil
	}); err != nil {
		return p.fail("новые сервисы", err)
	}
	fmt.Println("OK сервис и игра добавлены на ходу")
	if err := p.addServer(link); err != nil {
		return err
	}
	if err := p.connect(); err != nil {
		return err
	}
	if err := ready("с VPN: модуль внутри основного ядра", false); err != nil {
		return err
	}
	if _, err := p.call("disconnect"); err != nil {
		return p.fail("VPN не выключился", err)
	}
	if err := ready("VPN выключен: снова отдельное ядро", true); err != nil {
		return err
	}
	if _, err := p.call("zapretToggle", false); err != nil {
		return p.fail("Zapret не выключился", err)
	}
	if z := zapret(); at(z, "runtime", "running") == true {
		return p.fail("Zapret не выключился", errors.New("всё ещё работает"))
	}
	fmt.Println("OK выключен")
	return nil
}

func (p *program) connect() error {
	if _, err := p.call("connect"); err != nil {
		return p.fail("не подключилось", err)
	}
	// ядро могло уже стоять «наготове» с выключенным основным VPN — включаем его, как кнопка в окне
	if _, err := p.call("setMain", true); err != nil {
		return p.fail("VPN не включился", err)
	}
	return nil
}

func run(dir string) error {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "uc-smoke-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	link, serverLog, stop, err := startServer(dir, tmp, everything)
	if err != nil {
		return err
	}
	defer stop()
	p, err := startProgram(dir, tmp, map[string]any{"antiCheatDirect": true, "defaultsV": 4}) // сама программа этого не навязывает: выбирает человек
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
	proxy := &url.URL{Scheme: "http", Host: fmt.Sprintf("127.0.0.1:%d", p.httpPort)}
	through := &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(proxy)}}
	if err := wait(60*time.Second, func() error {
		res, err := through.Get(target)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		body, err := io.ReadAll(io.LimitReader(res.Body, 200))
		if err != nil {
			return err
		}
		if string(body) != answer {
			return fmt.Errorf("ответ %d: %q", res.StatusCode, body)
		}
		return nil
	}); err != nil {
		return p.fail("сайт через VPN не открылся", fmt.Errorf("%v\nтестовый сервер:\n%s", err, serverLog.tail(8)))
	}
	if err := checkAntiCheat(tmp, proxy.String(), true); err != nil {
		return p.fail("игры с античитом", err)
	}
	if _, err := p.call("setSettings", map[string]any{"antiCheatDirect": false}); err != nil {
		return p.fail("настройка не сохранилась", err)
	}
	if err := checkAntiCheat(tmp, proxy.String(), false); err != nil {
		return p.fail("игры с античитом при выключенной настройке", err)
	}
	return nil
}

// checkAntiCheat — игры с античитом идут мимо VPN, а обычная программа через него. Программы — копии этой проверки: ядро
// узнаёт их по имени файла. Через тестовый сервер приходит его ответ, мимо него — настоящий example.com (нужен интернет).
func checkAntiCheat(tmp, proxy string, past bool) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(self)
	if err != nil {
		return err
	}
	for _, x := range []struct {
		name   string
		direct bool
	}{{"ordinary.exe", false}, {"vgc.exe", past}, {"VALORANT-Win64-Shipping.exe", past}, {"EasyAntiCheat_EOS.exe", past}} {
		file := filepath.Join(tmp, x.name)
		if err := os.WriteFile(file, data, 0o755); err != nil {
			return err
		}
		want := map[bool]string{true: "Example Domain", false: answer}[x.direct]
		if err := wait(40*time.Second, func() error {
			out, err := exec.Command(file, "fetch", proxy, "http://example.com/").CombinedOutput()
			if err != nil || !strings.Contains(string(out), want) {
				return fmt.Errorf("%s: нет «%s», а есть %.200q %v", x.name, want, out, err)
			}
			return nil
		}); err != nil {
			return err
		}
		fmt.Printf("OK %s: %s\n", x.name, map[bool]string{true: "мимо VPN", false: "через VPN"}[x.direct])
	}
	return nil
}

func fetch(proxy, link string) {
	u, err := url.Parse(proxy)
	if err == nil {
		c := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(u), DisableKeepAlives: true}}
		var res *http.Response
		if res, err = c.Get(link); err == nil {
			defer res.Body.Close()
			_, err = io.Copy(os.Stdout, io.LimitReader(res.Body, 4096))
		}
	}
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

func wait(limit time.Duration, try func() error) error {
	deadline := time.Now().Add(limit)
	for {
		err := try()
		if err == nil || time.Now().After(deadline) {
			return err
		}
		time.Sleep(500 * time.Millisecond)
	}
}
