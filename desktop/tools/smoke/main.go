// Сквозная проверка собранной программы на любой системе: тестовый сервер Shadowsocks на этом же компьютере →
// UniConnect добавляет его по ссылке → подключается → сайт открывается через локальный прокси программы.
// TUN и системный прокси выключены, настройки пишутся во временную папку. Потом то же делают программы с именами игр и
// античитов: они должны идти мимо сервера, а с выключенной настройкой — через него.
//
//	go run ./tools/smoke -dir <распакованная папка UniConnect>
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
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
	dir := flag.String("dir", "", "папка с UniConnect и bin/uniconnect-core")
	flag.Parse()
	if err := run(*dir); err != nil {
		// строка «::error::» видна в GitHub Actions как пометка у шага
		fmt.Printf("::error::%s/%s: %s\n", runtime.GOOS, runtime.GOARCH, strings.ReplaceAll(err.Error(), "\n", " ⏎ "))
		os.Exit(1)
	}
	fmt.Printf("OK %s/%s: программа и ядро работают, сайт открылся через сервер\n", runtime.GOOS, runtime.GOARCH)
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
	var last error
	for i := 0; i < 50; i++ {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			panic(err)
		}
		port := l.Addr().(*net.TCPAddr).Port
		u, err := net.ListenPacket("udp", fmt.Sprintf("127.0.0.1:%d", port))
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

func run(dir string) error {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	appBin := filepath.Join(dir, "UniConnect"+ext)
	coreBin := filepath.Join(dir, "bin", "uniconnect-core"+ext)
	out, err := exec.Command(coreBin, "version").CombinedOutput()
	if err != nil {
		return fmt.Errorf("ядро не запускается: %v: %s", err, out)
	}
	fmt.Print(string(out))

	tmp, err := os.MkdirTemp("", "uc-smoke-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	data, rt := filepath.Join(tmp, "data"), filepath.Join(tmp, "runtime")
	for _, d := range []string{data, rt} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}

	site, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer site.Close()
	go func() {
		_ = http.Serve(site, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, answer) }))
	}()

	// тестовый сервер: то же ядро в роли сервера Shadowsocks
	ssPort := freePort()
	serverCfg := filepath.Join(tmp, "server.json")
	cfg := fmt.Sprintf(`{"log":{"level":"info"},"inbounds":[{"type":"shadowsocks","tag":"in","listen":"127.0.0.1","listen_port":%d,"method":"aes-128-gcm","password":"smoke-test"}],"outbounds":[{"type":"direct","tag":"direct"}],"route":{"rules":[{"action":"route-options","override_address":"127.0.0.1","override_port":%d}],"final":"direct"}}`, ssPort, site.Addr().(*net.TCPAddr).Port)
	if err := os.WriteFile(serverCfg, []byte(cfg), 0o600); err != nil {
		return err
	}
	serverLog := &journal{}
	srv := exec.Command(coreBin, "run", "-c", serverCfg, "-D", tmp, "--disable-color")
	srv.Stdout, srv.Stderr = serverLog, serverLog
	if err := srv.Start(); err != nil {
		return err
	}
	defer func() { _ = srv.Process.Kill(); _, _ = srv.Process.Wait() }()

	uiPort, httpPort, socksPort := freePort(), freePort(), freePort()
	state := map[string]any{"proxyOwned": false, "settings": map[string]any{
		"onboarded": true, "tun": false, "systemProxy": false, "autostart": false, "autoConnect": false, "autoHealth": false,
		"checkUpdates": false, "gameMode": false, "mode": "global", "mainOff": false, "httpPort": httpPort, "socksPort": socksPort,
		"defaultsV": 3, "tunnelV": 2, "webPanelV": 2,
	}}
	js, _ := json.Marshal(state)
	if err := os.WriteFile(filepath.Join(data, "state.json"), js, 0o600); err != nil {
		return err
	}
	appLog := &journal{}
	app := exec.Command(appBin, "--no-window")
	app.Stdout, app.Stderr = appLog, appLog
	app.Env = append(os.Environ(), "UNICONNECT_PORT="+fmt.Sprint(uiPort), "UNICONNECT_NO_ELEVATE=1", "UNICONNECT_NO_WINDOW=1",
		"__COMPAT_LAYER=RunAsInvoker", "VPN_DATA_DIR="+data, "VPN_RUNTIME_DIR="+rt, "VPN_ROOT="+dir)
	if err := app.Start(); err != nil {
		return fmt.Errorf("программа не запускается: %v", err)
	}
	// программу гасим без «выхода»: выход снимает системный прокси, а у проверки его не было
	defer func() {
		if runtime.GOOS == "windows" {
			_ = exec.Command("taskkill", "/PID", fmt.Sprint(app.Process.Pid), "/T", "/F").Run()
		} else {
			_ = app.Process.Signal(os.Interrupt)
			time.Sleep(3 * time.Second)
			_ = app.Process.Kill()
		}
		_, _ = app.Process.Wait()
	}()
	fail := func(what string, e error) error {
		logs, _ := os.ReadFile(filepath.Join(data, "server.log"))
		l := strings.Split(strings.TrimSpace(string(logs)), "\n")
		return fmt.Errorf("%s: %v\nжурнал программы:\n%s\n%s", what, e, strings.Join(l[max(0, len(l)-15):], "\n"), appLog.tail(8))
	}

	base := fmt.Sprintf("http://127.0.0.1:%d", uiPort)
	client := &http.Client{Timeout: 60 * time.Second}
	var page []byte
	if err := wait(30*time.Second, func() error {
		res, err := client.Get(base + "/")
		if err != nil {
			return err
		}
		defer res.Body.Close()
		page, err = io.ReadAll(res.Body)
		return err
	}); err != nil {
		return fail("интерфейс не открылся", err)
	}
	m := regexp.MustCompile(`name="token" content="([0-9a-f]+)"`).FindSubmatch(page)
	if m == nil {
		return fail("интерфейс не открылся", errors.New("на странице нет ключа: файлы окна не вошли в сборку"))
	}
	call := func(method string, args ...any) (any, error) {
		body, _ := json.Marshal(map[string]any{"method": method, "args": args})
		req, _ := http.NewRequest("POST", base+"/api", bytes.NewReader(body))
		req.Header.Set("x-token", string(m[1]))
		res, err := client.Do(req)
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

	link := fmt.Sprintf("ss://%s@127.0.0.1:%d#smoke", base64.RawURLEncoding.EncodeToString([]byte("aes-128-gcm:smoke-test")), ssPort)
	if _, err := call("addLinks", link); err != nil {
		return fail("ссылка не добавилась", err)
	}
	st, err := call("getState")
	if err != nil {
		return fail("нет состояния", err)
	}
	servers, _ := st.(map[string]any)["servers"].([]any)
	if len(servers) != 1 {
		return fail("ссылка не добавилась", fmt.Errorf("серверов: %d", len(servers)))
	}
	if _, err := call("selectServer", servers[0].(map[string]any)["id"]); err != nil {
		return fail("сервер не выбран", err)
	}
	if _, err := call("connect"); err != nil {
		return fail("не подключилось", err)
	}
	// ядро могло уже стоять «наготове» с выключенным основным VPN — включаем его, как кнопка в окне
	if _, err := call("setMain", true); err != nil {
		return fail("VPN не включился", err)
	}
	proxy := &url.URL{Scheme: "http", Host: fmt.Sprintf("127.0.0.1:%d", httpPort)}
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
		return fail("сайт через VPN не открылся", fmt.Errorf("%v\nтестовый сервер:\n%s", err, serverLog.tail(8)))
	}
	if err := checkAntiCheat(tmp, proxy.String(), true); err != nil {
		return fail("игры с античитом", err)
	}
	if _, err := call("setSettings", map[string]any{"antiCheatDirect": false}); err != nil {
		return fail("настройка не сохранилась", err)
	}
	if err := checkAntiCheat(tmp, proxy.String(), false); err != nil {
		return fail("игры с античитом при выключенной настройке", err)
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
