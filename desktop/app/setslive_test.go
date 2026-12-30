package app

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Настоящее ядро, но всё на 127.0.0.1: ни адаптера, ни прокси Windows, ни прав администратора. «VPN» — маленький SOCKS-сервер, который
// можно уронить и поднять, «интернет» — веб-сервер, который помнит, кто и откуда к нему пришёл.

type fakeVPN struct {
	mu   sync.Mutex
	l    net.Listener
	port int
	hits int
	open map[net.Conn]bool
}

func (v *fakeVPN) start(t *testing.T) {
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", v.port))
	if err != nil {
		t.Fatal(err)
	}
	v.mu.Lock()
	v.l, v.port, v.open = l, l.Addr().(*net.TCPAddr).Port, map[net.Conn]bool{}
	v.mu.Unlock()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			v.mu.Lock()
			v.open[c] = true
			v.mu.Unlock()
			go v.serve(c)
		}
	}()
}

func (v *fakeVPN) stop() {
	v.mu.Lock()
	defer v.mu.Unlock()
	_ = v.l.Close()
	for c := range v.open {
		_ = c.Close()
	}
}

func (v *fakeVPN) serve(c net.Conn) {
	defer c.Close()
	b := make([]byte, 300)
	if _, err := io.ReadFull(c, b[:2]); err != nil {
		return
	}
	_, _ = io.ReadFull(c, b[:b[1]])
	_, _ = c.Write([]byte{5, 0})
	if _, err := io.ReadFull(c, b[:4]); err != nil {
		return
	}
	switch b[3] {
	case 1:
		_, _ = io.ReadFull(c, b[:4])
	case 4:
		_, _ = io.ReadFull(c, b[:16])
	case 3:
		_, _ = io.ReadFull(c, b[:1])
		_, _ = io.ReadFull(c, b[:b[0]])
	}
	_, _ = io.ReadFull(c, b[:2])
	to, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", binary.BigEndian.Uint16(b[:2]))) // имя не важно: весь «интернет» здесь
	if err != nil {
		return
	}
	defer to.Close()
	v.mu.Lock()
	v.hits++
	v.mu.Unlock()
	_, _ = c.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 0})
	go func() { _, _ = io.Copy(to, c); _ = to.Close() }()
	_, _ = io.Copy(c, to)
}

func (v *fakeVPN) count() int { v.mu.Lock(); defer v.mu.Unlock(); return v.hits }

// Запуск: UNICONNECT_CORE=<путь> go test ./app -run SetsLive -v
func TestSetsLive(t *testing.T) {
	bin := os.Getenv("UNICONNECT_CORE")
	if bin == "" {
		t.Skip("не задан UNICONNECT_CORE")
	}
	var mu sync.Mutex
	seen := map[string]int{}
	web, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer web.Close()
	webPort := web.Addr().(*net.TCPAddr).Port
	go func() {
		_ = http.Serve(web, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			host, _, _ := net.SplitHostPort(r.Host)
			mu.Lock()
			seen[host]++
			mu.Unlock()
			w.Header().Set("Connection", "close")
			_, _ = io.WriteString(w, "ok")
		}))
	}()
	vpn := &fakeVPN{}
	vpn.start(t)
	defer vpn.stop()
	self, _ := os.Executable() // «браузер» — сама эта проверка: она ходит через прокси ядра
	browser := filepath.Base(self)

	run := func(name string, only bool) (get func(host string) error, stop func()) {
		httpPort, _ := freePort(28200, nil)
		api, _ := freePort(httpPort+5, nil)
		p := DefaultProfile()
		p["dnsHosts"] = M{"claude.ai": "127.0.0.1", "api.anthropic.com": "127.0.0.1", "news.example": "127.0.0.1", "work.example": "127.0.0.1"}
		extras := M{"my-1": M{"name": "Напрямую", "apps": L{browser}}, "my-2": M{"name": "Работа", "domains": L{"work.example"}}}
		chosen := M{"my-1": "direct", "my-2": "a", "claude": "a"}
		in := GenInput{Strict: true, Uni: true, RouteSwitch: true, MainOff: true, Profile: p, SelectedServerID: "a", AvailableRuleSets: map[string]bool{},
			Servers:     []M{{"id": "a", "name": "A", "protocol": "socks", "address": "127.0.0.1", "port": vpn.port}},
			ServiceSets: AllSets(chosen, extras), Guard: guardInput(M{"on": true, "sets": L{"claude"}}, extras),
			Settings: M{"mode": "rules", "tun": M{"enabled": false}, "systemProxy": M{"enabled": true, "socksPort": httpPort + 1, "httpPort": httpPort, "listen": "127.0.0.1"}, "api": M{"port": api, "secret": "s"}, "blockQuic": true}}
		if only { // «Выключить всё» при включённой защите
			in.RoutesOff, in.ServiceSets = []string{"set:my-1", "set:my-2", "set:claude"}, AllSets(M{"my-2": "a", "claude": "a"}, extras)
		}
		gen, err := GenerateSingboxConfig(in)
		if err != nil {
			t.Fatal(err)
		}
		mainSwitchConfig(gen.Config, true)
		dir := t.TempDir()
		data, _ := json.Marshal(gen.Config)
		file := filepath.Join(dir, "c.json")
		_ = os.WriteFile(file, data, 0o600)
		cmd := exec.Command(bin, "run", "-c", file, "-D", dir)
		out, _ := os.Create(filepath.Join(dir, "log.txt"))
		cmd.Stdout, cmd.Stderr = out, out
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		if !waitPort(httpPort, 10*time.Second) {
			log, _ := os.ReadFile(out.Name())
			t.Fatalf("%s: ядро не запустилось\n%s", name, log)
		}
		return func(host string) error {
			r, err := requestViaProxy(httpPort, fmt.Sprintf("http://%s:%d/", host, webPort), "GET", nil, "", 4*time.Second)
			if err != nil {
				return err
			}
			if r.Body != "ok" {
				return fmt.Errorf("ответ %q", r.Body)
			}
			return nil
		}, func() { _ = cmd.Process.Kill(); _ = cmd.Wait(); _ = out.Close() }
	}
	came := func(host string) int { mu.Lock(); defer mu.Unlock(); return seen[host] }
	// проверка одного шага: открылся ли сайт, прошёл ли он через VPN, и не пришёл ли к «интернету» мимо него
	step := func(get func(string) error, what, host string, opens, viaVPN bool) {
		t.Helper()
		before, hits := came(host), vpn.count()
		err := get(host)
		if (err == nil) != opens {
			t.Errorf("%s: %s открылся: %v (%v)", what, host, err == nil, err)
		}
		if got := vpn.count() > hits; got != viaVPN {
			t.Errorf("%s: %s через VPN: %v", what, host, got)
		}
		if !opens && came(host) != before {
			t.Errorf("%s: %s утёк напрямую", what, host)
		}
	}

	get, stop := run("наборы", false)
	defer func() { stop() }()
	step(get, "браузер напрямую", "news.example", true, false)
	step(get, "тот же браузер, сайт набора", "claude.ai", true, true)
	step(get, "тот же браузер, API набора", "api.anthropic.com", true, true)
	step(get, "свой набор", "work.example", true, true)
	vpn.stop()
	step(get, "сервер упал", "claude.ai", false, false)
	step(get, "сервер упал", "work.example", false, false)
	step(get, "сервер упал, остальное", "news.example", true, false)
	vpn.start(t)
	var back time.Duration
	for t0 := time.Now(); ; time.Sleep(200 * time.Millisecond) {
		if get("claude.ai") == nil {
			back = time.Since(t0)
			break
		}
		if time.Since(t0) > 20*time.Second {
			t.Fatal("сервер вернулся, а сайт набора не открывается")
		}
	}
	t.Logf("после возвращения сервера сайт набора открылся через %v", back.Round(100*time.Millisecond))
	step(get, "сервер вернулся", "claude.ai", true, true)
	stop()

	get, stop = run("только защита", true)
	step(get, "VPN выключен, набор под защитой", "claude.ai", false, false)
	step(get, "VPN выключен, набор под защитой", "api.anthropic.com", false, false)
	step(get, "VPN выключен, набор без защиты", "work.example", true, false)
	step(get, "VPN выключен, остальное", "news.example", true, false)
}

// Перенос правил на настоящих настройках: читается копия, печатаются только числа. Запуск: UNICONNECT_STATE=<копия state.json> UNICONNECT_CORE=…
func TestMigrateReal(t *testing.T) {
	file := os.Getenv("UNICONNECT_STATE")
	if file == "" {
		t.Skip("не задан UNICONNECT_STATE")
	}
	st := loadJSON(file)
	set := Obj(st["settings"])
	apps, sets, binds := len(Arr(st["apps"])), len(Obj(set["serviceSets"])), len(Arr(Path(st, "profile", "serverBindings")))
	old := testBackend(t, nil)
	before := old.router(Merge(set), objs(Copy(st["apps"])), nil, nil)
	exes := []string{}
	for _, a := range objs(st["apps"]) {
		exes = append(exes, Str(a["exe"]))
	}
	n := migrateSets(st, func(string) string { return "сервер" })
	set = Obj(st["settings"])
	after := old.router(set, objs(st["apps"]), nil, nil)
	for i, e := range exes {
		a, b := Str(before(`C:\x\`+e, e)["to"]), Str(after(`C:\x\`+e, e)["to"])
		if x := Obj(Arr(Path(st, "beforeSets", "apps"))[i]); a == "vpn" { // у программы мог быть свой сервер
			a = OrS(Str(x["server"]), "proxy")
		}
		if a != b && !(a == "rules" && b == "direct") {
			t.Errorf("программа %d: маршрут был %q, стал %q", i, a, b)
		}
	}
	members := 0
	for _, id := range MySets(Obj(set["setExtras"])) {
		x := Obj(Obj(set["setExtras"])[id])
		members += len(Arr(x["members"]))
		t.Logf("набор: программ %d, доменов %d, цель %v", len(Arr(x["members"])), len(Arr(x["domains"])), map[bool]string{true: "сервер", false: Str(Obj(set["serviceSets"])[id])}[isServerTarget(Str(Obj(set["serviceSets"])[id]))])
	}
	t.Logf("было: программ %d, наборов %d, привязок %d; перенесено %d, в наборах программ %d, осталось отдельно %d", apps, sets, binds, n, members, len(Arr(st["apps"])))
	if apps != members+len(Arr(st["apps"])) && len(Arr(Path(st, "beforeSets", "guard", "apps"))) == 0 {
		t.Error("программы потерялись")
	}
	// настройки целиком проходят проверку, конфигурацию принимает ядро
	if _, errs := normalizeSetExtras(Obj(set["setExtras"])); len(errs) > 0 {
		t.Errorf("ошибок в составе: %d", len(errs))
	}
	if os.Getenv("UNICONNECT_CORE") == "" {
		return
	}
	in := GenInput{Strict: true, Uni: true, RouteSwitch: true, Profile: Obj(st["profile"]), SelectedServerID: Str(st["selectedServerId"]), Servers: objs(st["servers"]), AvailableRuleSets: map[string]bool{},
		ServiceSets: AllSets(Obj(set["serviceSets"]), Obj(set["setExtras"])), Apps: objs(st["apps"]),
		Settings: M{"mode": "rules", "tun": M{"enabled": false}, "systemProxy": M{"enabled": true, "socksPort": 28301, "httpPort": 28302, "listen": "127.0.0.1"}, "api": M{"port": 28303, "secret": "s"}}}
	for _, s := range in.Servers {
		if Obj(s["autoGroup"]) == nil && Obj(s["group"]) == nil {
			in.SelectedServerID = Str(s["id"])
			break
		}
	}
	gen, err := GenerateSingboxConfig(in)
	if err != nil {
		t.Fatal("конфигурация не собралась")
	}
	mainSwitchConfig(gen.Config, true)
	dir := t.TempDir()
	data, _ := json.Marshal(gen.Config)
	cfg := filepath.Join(dir, "c.json")
	_ = os.WriteFile(cfg, data, 0o600)
	if err := (&Core{Dir: dir}).Test(cfg); err != nil {
		t.Error("ядро не приняло конфигурацию") // текст не печатаем: в нём бывают адреса
	}
}

// Нагрузка: сколько стоит один проход распознавания и список для окна. Запуск: UNICONNECT_PROCS=1 go test ./app -run '^$' -bench Apps
func BenchmarkAppsWindow(b *testing.B) {
	if os.Getenv("UNICONNECT_PROCS") == "" {
		b.Skip("не задан UNICONNECT_PROCS")
	}
	x := New(b.TempDir(), b.TempDir(), b.TempDir(), func(string, any) {})
	x.state = M{"servers": L{}, "subscriptions": L{}, "apps": L{}, "profiles": L{}, "settings": defaultSettings(), "profile": DefaultProfile(), "zapret": normalizeZapret(nil)}
	x.disc.learn(installedApps())
	rev := Str(x.AppGroups("")["rev"])
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		rev = Str(x.AppGroups(rev)["rev"])
	}
}

func BenchmarkAppsWatch(b *testing.B) {
	if os.Getenv("UNICONNECT_PROCS") == "" {
		b.Skip("не задан UNICONNECT_PROCS")
	}
	x := New(b.TempDir(), b.TempDir(), b.TempDir(), func(string, any) {})
	x.state = M{"servers": L{}, "subscriptions": L{}, "apps": L{}, "profiles": L{}, "settings": defaultSettings(), "profile": DefaultProfile(), "zapret": normalizeZapret(nil)}
	x.watchProcesses()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		x.watchProcesses()
	}
}
