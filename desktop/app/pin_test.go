package app

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	. "github.com/parewes/UniConnect/desktop/logic"
)

func TestPinServerIPs(t *testing.T) {
	var cfg M
	_ = json.Unmarshal([]byte(`{"outbounds":[
	 {"type":"hysteria2","tag":"h","server":"a.example","server_port":443,"tls":{"enabled":true,"server_name":"a.example"}},
	 {"type":"vless","tag":"w","server":"b.example","server_port":443,"tls":{"enabled":true},"transport":{"type":"ws","path":"/x"}},
	 {"type":"trojan","tag":"ip","server":"1.2.3.4","server_port":443},
	 {"type":"xray","tag":"x","outbounds":[{"protocol":"vless","settings":{"vnext":[{"address":"c.example","port":443}]},"streamSettings":{"network":"xhttp","security":"tls","xhttpSettings":{"path":"/p"}}}]},
	 {"type":"xray","tag":"r","outbounds":[{"protocol":"vless","settings":{"vnext":[{"address":"c.example","port":443}]},"streamSettings":{"network":"tcp","security":"reality","realitySettings":{}}}]},
	 {"type":"clash","tag":"awg","proxy":{"type":"wireguard","server":"d.example","port":51820}},
	 {"type":"clash","tag":"tj","proxy":{"type":"trojan","server":"d.example","port":443}},
	 {"type":"direct","tag":"direct"}],
	 "endpoints":[{"type":"wireguard","peers":[{"address":"a.example","port":51820}]}]}`), &cfg)
	res := map[string][]string{"a.example": {"10.0.0.1"}, "b.example": {"10.0.0.2"}, "c.example": {"10.0.0.3"}, "d.example": {"10.0.0.4"}}
	if n := pinServerIPs(cfg, res); n != 6 {
		t.Fatalf("подставлено %d, ожидалось 6", n)
	}
	ob := objs(cfg["outbounds"])
	check := func(got, want any, what string) {
		if Str(got) != Str(want) {
			t.Errorf("%s: %v, ожидалось %v", what, got, want)
		}
	}
	check(ob[0]["server"], "10.0.0.1", "hysteria2")
	check(Path(ob[1], "tls", "server_name"), "b.example", "SNI vless")
	check(Path(ob[1], "transport", "headers", "Host"), "b.example", "Host ws")
	x := objs(ob[3]["outbounds"])[0]
	check(objs(Path(x, "settings", "vnext"))[0]["address"], "10.0.0.3", "xray адрес")
	check(Path(x, "streamSettings", "tlsSettings", "serverName"), "c.example", "xray SNI")
	check(Path(x, "streamSettings", "xhttpSettings", "host"), "c.example", "xray host")
	r := objs(ob[4]["outbounds"])[0]
	check(objs(Path(r, "settings", "vnext"))[0]["address"], "c.example", "REALITY без serverName не трогаем")
	check(Path(ob[5], "proxy", "server"), "10.0.0.4", "AmneziaWG")
	check(Path(ob[6], "proxy", "sni"), "d.example", "trojan в mihomo: SNI")
	check(objs(Path(objs(cfg["endpoints"])[0], "peers"))[0]["address"], "10.0.0.1", "WireGuard")
}

// UC_PIN_CONFIG=путь к config-uniconnect.json, UC_CORE=ядро: конфиг с подставленными адресами ядро принимает.
func TestPinRealConfig(t *testing.T) {
	file, core := os.Getenv("UC_PIN_CONFIG"), os.Getenv("UC_CORE")
	if file == "" || core == "" {
		t.Skip("нет UC_PIN_CONFIG/UC_CORE")
	}
	cfg := loadJSON(file)
	res := map[string][]string{}
	for _, o := range objs(cfg["outbounds"]) {
		for _, h := range []string{Str(o["server"]), Str(Path(o, "proxy", "server"))} {
			if h != "" {
				res[h] = []string{"192.0.2.10"}
			}
		}
		for _, x := range objs(o["outbounds"]) {
			for _, s := range objs(Path(x, "settings", "vnext")) {
				res[Str(s["address"])] = []string{"192.0.2.11"}
			}
		}
	}
	n := pinServerIPs(cfg, res)
	// без TUN и наборов правил: проверяем только серверы
	cfg["inbounds"] = L{M{"type": "mixed", "tag": "in", "listen": "127.0.0.1", "listen_port": 19999}}
	delete(cfg, "route")
	delete(cfg, "experimental")
	out := filepath.Join(t.TempDir(), "c.json")
	_ = saveJSON(out, cfg)
	if b, err := exec.Command(core, "check", "-c", out).CombinedOutput(); err != nil {
		t.Fatalf("ядро не приняло конфиг (подставлено %d): %s", n, b)
	}
	t.Logf("подставлено адресов: %d, ядро конфиг приняло", n)
}

// Пустое состояние (первый запуск) не должно ронять программу: раньше TitleBar() падал при открытии окна.
func TestEmptyStateNoPanic(t *testing.T) {
	b := New(t.TempDir(), t.TempDir(), t.TempDir(), func(string, any) {})
	b.mu.Lock()
	b.state = M{"settings": M{}}
	b.mu.Unlock()
	if tb := b.TitleBar(); tb == nil {
		t.Fatal("TitleBar вернул nil")
	}
	_ = b.ExportSettings(M{})
	_ = b.BrowserFingerprint()
}
