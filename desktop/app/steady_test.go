package app

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// То, из-за чего человек остаётся без интернета или без серверов: прокси на мёртвый порт, оборванная подписка, испорченный файл.

func TestLoopbackProxies(t *testing.T) {
	for in, want := range map[string]string{
		"127.0.0.1:10809": "127.0.0.1:10809", "localhost:8080": "localhost:8080", "[::1]:3128": "[::1]:3128", "127.0.0.2:1": "127.0.0.2:1",
		"http=127.0.0.1:8080;https=proxy.corp:3128;socks=127.0.0.1:1080": "127.0.0.1:8080 127.0.0.1:1080",
		"http://127.0.0.1:7890/": "127.0.0.1:7890", "proxy.corp:3128": "", "": "", "127.0.0.1": "", "10.0.0.1:3128": "",
	} {
		if got := strings.Join(loopbackProxies(in), " "); got != want {
			t.Errorf("%q: %q, а должно быть %q", in, got, want)
		}
	}
}

// Прокси в «реестре» теста: настоящий он не трогает.
func fakeProxy(t *testing.T, reg M, alive ...string) (*Backend, *M, *[]bool) {
	t.Helper()
	saved, was := winProxy, proxyAnswers
	t.Cleanup(func() { winProxy, proxyAnswers = saved, was })
	armed := &[]bool{}
	cur := &reg
	winProxy = proxyIO{read: func() (M, error) { return Merge(*cur), nil }, write: func(m M) error { *cur = Merge(*cur, m); return nil }, arm: func(on bool) { *armed = append(*armed, on) }}
	proxyAnswers = func(a string) bool { return slices.Contains(alive, a) }
	return testBackend(t, nil), cur, armed
}

func TestProxyComesBack(t *testing.T) {
	if !isWindows {
		t.Skip("только Windows")
	}
	pac := "http://corp/proxy.pac"
	for _, x := range []struct {
		name  string
		user  M
		alive []string
		want  M
	}{
		{"прокси не было", M{"enable": false, "server": nil, "override": nil, "pac": nil}, nil, M{"enable": false, "server": nil}},
		{"прокси фирмы", M{"enable": true, "server": "proxy.corp:3128", "override": "*.corp", "pac": nil}, nil, M{"enable": true, "server": "proxy.corp:3128"}},
		{"другой VPN работает", M{"enable": true, "server": "127.0.0.1:7890", "override": nil, "pac": nil}, []string{"127.0.0.1:7890"}, M{"enable": true, "server": "127.0.0.1:7890"}},
		{"другой VPN уже закрыт", M{"enable": true, "server": "127.0.0.1:7890", "override": nil, "pac": nil}, nil, M{"enable": false, "server": "127.0.0.1:7890"}},
		{"сценарий автонастройки", M{"enable": false, "server": nil, "override": nil, "pac": pac}, nil, M{"enable": false, "server": nil, "pac": pac}},
	} {
		b, reg, _ := fakeProxy(t, x.user, x.alive...)
		if _, err := b.takeProxy(10809, 10808); err != nil {
			t.Fatal(err)
		}
		if Str((*reg)["server"]) != "127.0.0.1:10809" || !Truthy((*reg)["enable"]) || (*reg)["pac"] != x.user["pac"] {
			t.Errorf("%s: поставлено %v", x.name, *reg)
		}
		b.dropProxy()
		for k, v := range x.want {
			if (*reg)[k] != v {
				t.Errorf("%s: %s = %v, а должно быть %v", x.name, k, (*reg)[k], v)
			}
		}
		if owned, _, _ := b.proxyState(); owned {
			t.Errorf("%s: прокси всё ещё числится нашим", x.name)
		}
	}
}

// Порт перестал отвечать, пока программа работает: прокси снимается со второй проверки, чужой — никогда.
func TestProxyTick(t *testing.T) {
	if !isWindows {
		t.Skip("только Windows")
	}
	b, reg, armed := fakeProxy(t, M{"enable": false, "server": nil, "override": nil, "pac": nil}, "127.0.0.1:10809")
	b.settings()["autostart"] = true
	_, _ = b.takeProxy(10809, 10808)
	if (*armed)[len(*armed)-1] {
		t.Error("сразу после входа в Windows команда выключила бы прокси, который программа только что поставила")
	}
	b.started = time.Now().Add(-armAfter - time.Minute)
	b.proxyTick()
	if !(*armed)[len(*armed)-1] || !Truthy((*reg)["enable"]) {
		t.Errorf("пропадёт питание — прокси останется: %v", *armed)
	}
	proxyAnswers = func(string) bool { return false }
	b.proxyTick()
	if !Truthy((*reg)["enable"]) {
		t.Error("одна неудача — ещё не сбой: ядро могло перезапускаться")
	}
	b.proxyTick()
	if Truthy((*reg)["enable"]) || (*armed)[len(*armed)-1] {
		t.Errorf("прокси на мёртвый порт остался: %v", *reg)
	}

	b, reg, _ = fakeProxy(t, M{"enable": false, "server": nil, "override": nil, "pac": nil})
	_, _ = b.takeProxy(10809, 10808)
	(*reg)["server"] = "127.0.0.1:7890" // пользователь запустил другую программу
	b.proxyTick()
	b.proxyTick()
	b.proxyTick()
	if !Truthy((*reg)["enable"]) || Str((*reg)["server"]) != "127.0.0.1:7890" {
		t.Errorf("тронут чужой прокси: %v", *reg)
	}
}

func subServer(id, url string) M {
	return M{"id": id, "subId": "s", "name": id, "protocol": "trojan", "address": id + ".example", "port": 443}
}

const goodSub = "trojan://p@a.example:443?sni=a.example#A\ntrojan://p@b.example:443?sni=b.example#B\n"

func subBackend(t *testing.T, link string) *Backend {
	b := testBackend(t, M{"subscriptions": L{M{"id": "s", "name": "Проверка", "url": link, "updatedAt": 5}}, "servers": L{subServer("old1", ""), subServer("old2", "")}})
	b.settings()["userAgent"] = "test"
	return b
}

// Любая неудача оставляет прежние серверы, называет причину и нигде не показывает ссылку: в ней ключ.
func TestSubscriptionKeepsList(t *testing.T) {
	const secret = "TOKEN-123456"
	for _, x := range []struct {
		name, why string
		serve     http.HandlerFunc
	}{
		{"обрыв посередине", "оборвалось", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "5000")
			_, _ = io.WriteString(w, goodSub)
		}},
		{"соединение закрыто", "оборвалось", func(w http.ResponseWriter, _ *http.Request) {
			c, _, _ := http.NewResponseController(w).Hijack()
			_ = c.Close()
		}},
		{"нет такой ссылки", "HTTP 404", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(404) }},
		{"сайт сломан", "HTTP 502", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(502) }},
		{"вместо списка страница", "", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, "<html><body>Войдите</body></html>")
		}},
		{"пусто", "", func(http.ResponseWriter, *http.Request) {}},
	} {
		srv := httptest.NewServer(x.serve)
		b := subBackend(t, srv.URL+"/sub/"+secret)
		_, err := b.RefreshSubscription("s")
		srv.Close()
		if err == nil || !strings.Contains(err.Error(), x.why) {
			t.Errorf("%s: %v", x.name, err)
			continue
		}
		if n := len(b.servers()); n != 2 {
			t.Errorf("%s: осталось серверов %d", x.name, n)
		}
		note := Str(Path(b.subByID("s"), "error", "text"))
		if note == "" || Int(b.subByID("s")["updatedAt"]) != 5 {
			t.Errorf("%s: у подписки %v", x.name, b.subByID("s"))
		}
		if all := err.Error() + note + strings.Join(b.logs, "\n"); strings.Contains(all, secret) || strings.Contains(all, "http://127") {
			t.Errorf("%s: видна ссылка подписки: %s", x.name, all)
		}
	}
}

func TestSubscriptionRefresh(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, goodSub) }))
	defer srv.Close()
	b := subBackend(t, srv.URL+"/sub/x")
	if r, err := b.RefreshSubscription("s"); err != nil || Int(r["count"]) != 2 {
		t.Fatalf("%v %v", r, err)
	}
	if Str(b.servers()[0]["address"]) != "a.example" || b.subByID("s")["error"] != nil {
		t.Errorf("%v", b.servers())
	}

	// обычный путь закрыт, VPN работает: подписка приходит через него
	through := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Host != "127.0.0.1:1" {
			w.WriteHeader(500)
			return
		}
		_, _ = io.WriteString(w, goodSub)
	}))
	defer through.Close()
	u, _ := url.Parse(through.URL)
	b = subBackend(t, "http://127.0.0.1:1/sub/x")
	b.status = M{"state": "on"}
	b.apiInfo = M{"probePort": Int(u.Port())}
	if r, err := b.RefreshSubscription("s"); err != nil || Int(r["count"]) != 2 {
		t.Errorf("через VPN: %v %v", r, err)
	}
	b.status = M{"state": "off"}
	if _, err := b.RefreshSubscription("s"); err == nil {
		t.Error("VPN выключен, а подписка пришла через него")
	}
}

func TestSubReason(t *testing.T) {
	for want, err := range map[string]error{
		"не найден (DNS)":      &url.Error{Op: "Get", URL: "https://x/SECRET", Err: &net.OpError{Op: "dial", Err: &net.DNSError{Err: "no such host", Name: "x"}}},
		"не ответил вовремя":   &url.Error{Op: "Get", URL: "https://x/SECRET", Err: errors.New("net/http: TLS handshake timeout")},
		"оборвалось":           &url.Error{Op: "Get", URL: "https://x/SECRET", Err: io.EOF},
		"недоступен":           &url.Error{Op: "Get", URL: "https://x/SECRET", Err: errors.New("https://x/SECRET is strange")},
		"не принимает соедине": errors.New("connectex: actively refused it"),
	} {
		if got := subReason(err); !strings.Contains(got, want) || strings.Contains(got, "SECRET") {
			t.Errorf("%v: %q", err, got)
		}
	}
}

// Питание пропало во время записи: настройки читаются из прежнего файла.
func TestStateFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "state.json")
	for _, s := range []string{`{"n":1}`, `{"n":2}`, `{"n":3}`} {
		if err := writeWhole(file, []byte(s)); err != nil {
			t.Fatal(err)
		}
	}
	if Int(loadWhole(file)["n"]) != 3 {
		t.Error(loadWhole(file))
	}
	for _, broken := range []string{"", `{"n":4,"serv`, strings.Repeat("\x00", 50)} {
		if err := os.WriteFile(file, []byte(broken), 0o644); err != nil {
			t.Fatal(err)
		}
		if Int(loadWhole(file)["n"]) != 2 {
			t.Errorf("%q: %v", broken, loadWhole(file))
		}
	}
	if err := writeWhole(file, []byte(`{"n":5}`)); err != nil || Int(loadWhole(file)["n"]) != 5 {
		t.Error(err)
	}
	if b, _ := os.ReadFile(file + ".bak"); string(b) != `{"n":2}` {
		t.Errorf("испорченный файл затёр хорошую копию: %q", b)
	}
	if len(loadWhole(filepath.Join(t.TempDir(), "none.json"))) != 0 {
		t.Error("файла нет")
	}
}

// Zapret не занимается тем, что человек отправил через VPN, и никогда — играми с античитом. YouTube остаётся по прежнему выбору.
func TestZapretLeavesVPN(t *testing.T) {
	b := testBackend(t, M{"zapret": normalizeZapret(M{"enabled": true, "presets": M{"discord": true, "youtube": true, "spotify": true},
		"custom": L{M{"name": "Игра", "exe": "game.exe"}, M{"name": "Работа", "exe": "work.exe"}, M{"name": "Valorant", "exe": "VALORANT.exe"}, M{"name": "Vanguard", "exe": "vgc.exe"}}})})
	b.zapret = newZapret(b)
	served := func(sets M, off L, apps ...any) string {
		b.settings()["serviceSets"], b.settings()["routesOff"], b.state["apps"] = sets, off, L(apps)
		var out []string
		for _, a := range zActiveApps(b.zapret.cfg(), zBundleLists{}) {
			out = append(out, OrS(map[bool]string{true: a.key}[a.preset], a.name))
		}
		return strings.Join(out, " ")
	}
	for _, x := range []struct {
		name string
		got  string
		want string
	}{
		{"ничего не отправлено через VPN", served(M{}, L{}), "discord youtube spotify Игра Работа"},
		{"Discord и YouTube через VPN", served(M{"discord": "proxy", "youtube": "proxy"}, L{}), "youtube spotify Игра Работа"},
		{"маршрут Discord выключен ползунком", served(M{"discord": "proxy"}, L{"set:discord"}), "discord youtube spotify Игра Работа"},
		{"Discord напрямую", served(M{"discord": "direct"}, L{}), "discord youtube spotify Игра Работа"},
		{"программа через VPN", served(M{}, L{}, M{"exe": "Work.exe", "mode": "vpn"}), "discord youtube spotify Игра"},
	} {
		if x.got != x.want {
			t.Errorf("%s: %q, а должно быть %q", x.name, x.got, x.want)
		}
	}
}

// Настройки прежней версии: «античит напрямую» снимается, остальные исключения остаются, новая установка начинает без них.
func TestDefaultsMigration(t *testing.T) {
	for _, x := range []struct {
		name  string
		saved M
		want  M
	}{
		{"новая установка", nil, M{"antiCheatDirect": false, "launcherDirect": false, "remoteDirect": false}},
		{"2.1 с прежними умолчаниями", M{"defaultsV": 3, "antiCheatDirect": true, "launcherDirect": true, "remoteDirect": true}, M{"antiCheatDirect": false, "launcherDirect": true, "remoteDirect": true}},
		{"2.0, настроек ещё не было", M{"defaultsV": 2, "mode": "rules"}, M{"antiCheatDirect": false, "launcherDirect": true, "remoteDirect": true}},
		{"выбор после обновления", M{"defaultsV": 4, "antiCheatDirect": true, "launcherDirect": false, "remoteDirect": true}, M{"antiCheatDirect": true, "launcherDirect": false, "remoteDirect": true}},
	} {
		got := migrateDefaults(Merge(defaultSettings(), x.saved), x.saved)
		for k, v := range x.want {
			if got[k] != v {
				t.Errorf("%s: %s = %v, а должно быть %v", x.name, k, got[k], v)
			}
		}
		if Int(got["defaultsV"]) != 4 {
			t.Errorf("%s: %v", x.name, got["defaultsV"])
		}
	}
}
