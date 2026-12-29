package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

func names(list []M) string {
	var out []string
	for _, x := range list {
		out = append(out, Str(x["name"]))
	}
	return strings.Join(out, ",")
}

func TestMergeFormats(t *testing.T) {
	node := func(p, name, addr string) M {
		return M{"id": p + name, "protocol": p, "name": name, "address": addr, "port": 443}
	}
	links := &subFetch{servers: []M{node("vless", "DE", "de.test"), node("trojan", "NL", "nl.test")}, title: "Подписка"}
	xray := &subFetch{servers: []M{node("vless", "DE (json)", "de.test"), {"id": "g", "protocol": "vless", "name": "Авто", "group": M{"x": 1}}}, routing: M{"r": 1}}
	clash := &subFetch{servers: []M{node("amneziawg", "AWG", "awg.test")}}
	best, f := mergeFormats([]*subFetch{links, xray, clash})
	if best != 0 || names(f.servers) != "DE,NL,Авто,AWG" || f.extra != 2 || f.routing == nil || f.title != "Подписка" {
		t.Fatalf("%d %s extra=%d", best, names(f.servers), f.extra)
	}
	if len(links.servers) != 2 {
		t.Fatal("исходный список изменён")
	}
	if best, _ := mergeFormats([]*subFetch{nil, {}, nil}); best != -1 {
		t.Fatal("пустые ответы не должны заменять рабочий список")
	}
	if best, f = mergeFormats([]*subFetch{nil, nil, clash}); best != 2 || len(f.servers) != 1 {
		t.Fatal("одного формата достаточно")
	}
}

// Сервис Zapret берёт программу целиком: все её процессы идут мимо VPN, а адреса запоминаются и у UDP.
func TestZapretServiceApps(t *testing.T) {
	b := &Backend{DataDir: t.TempDir(), state: M{"zapret": normalizeZapret(M{"enabled": true, "presets": M{"discord": true, "roblox": true, "spotify": false}})}}
	b.zapret = newZapret(b)
	exes, domains, ips := b.zapret.DirectSet()
	all := strings.Join(exes, ",") + "|" + strings.Join(domains, ",") + "|" + strings.Join(ips, ",")
	for _, x := range []string{"Discord.exe", "DiscordHookHelper64.exe", "RobloxPlayerBeta.exe", "RobloxStudioBeta.exe", "discord.com", "128.116.0.0/17"} {
		if !strings.Contains(all, x) {
			t.Errorf("нет %s: %s", x, all)
		}
	}
	if strings.Contains(all, "Spotify") {
		t.Error("выключенный сервис попал в список")
	}
	_, _, _, conns := parseClash(M{"connections": L{
		M{"chains": L{"direct"}, "metadata": M{"network": "udp", "destinationIP": "198.51.100.7", "processPath": `C:\Apps\Discord.exe`}},
		M{"chains": L{"direct"}, "metadata": M{"network": "udp", "destinationIP": "198.51.100.7", "processPath": `C:\Apps\Discord.exe`}},
		M{"chains": L{"proxy"}, "metadata": M{"network": "tcp", "destinationIP": "198.51.100.8", "processPath": `C:\Apps\Discord.exe`}},
		M{"chains": L{"direct"}, "metadata": M{"network": "udp", "destinationIP": "192.168.1.5", "processPath": `C:\Apps\Discord.exe`}},
		M{"chains": L{"direct"}, "metadata": M{"network": "tcp", "destinationIP": "198.51.100.9", "processPath": `C:\Apps\chrome.exe`}},
	}})
	if got := directRemotes(conns, []string{"Discord.exe"}); len(got) != 1 || strings.Join(got["discord.exe"], ",") != "198.51.100.7" {
		t.Errorf("адреса программы: %v", got)
	}
	if b.coreConns() != nil {
		t.Error("без VPN соединений ядра нет")
	}
}

func TestKeepLostKinds(t *testing.T) {
	now := time.Now()
	old := []M{{"id": "1", "name": "AWG", "protocol": "amneziawg"}, {"id": "2", "name": "старый vless", "protocol": "vless"},
		{"id": "3", "name": "давно", "protocol": "wireguard", "keptSince": now.Add(-8 * 24 * time.Hour).UnixMilli()}}
	if got := names(keepLostKinds(old, []M{{"protocol": "vless"}}, now)); got != "AWG" {
		t.Fatal(got)
	}
}

func TestPingHow(t *testing.T) {
	tcp := M{"method": "uni", "timeout": 3000}
	if h := pingHow(M{"protocol": "vless"}, tcp, -1); Str(h["method"]) != "TCP" || Str(h["status"]) != "timeout" || Int(h["timeout"]) != 3000 {
		t.Fatal(h)
	}
	if h := pingHow(M{"protocol": "hysteria2"}, tcp, 40); Str(h["method"]) != "запрос через сервер" || Str(h["status"]) != "ok" {
		t.Fatal(h)
	}
}

// Остановка проверки: кнопка нажата дважды и без идущей проверки — ничего не падает.
func TestCancelPing(t *testing.T) {
	b := testBackend(t, nil)
	b.CancelPing()
	b.pingStop = make(chan struct{})
	b.CancelPing()
	b.CancelPing()
	select {
	case <-b.pingStop:
	default:
		t.Fatal("проверка не остановлена")
	}
}

func TestSwapDir(t *testing.T) {
	dir := t.TempDir()
	put := func(d, text string) string {
		p := filepath.Join(dir, d)
		_ = os.MkdirAll(p, 0o755)
		_ = os.WriteFile(filepath.Join(p, "v"), []byte(text), 0o644)
		return p
	}
	read := func(p string) string { x, _ := os.ReadFile(filepath.Join(p, "v")); return string(x) }
	target := put("bundle", "1")
	if err := swapDir(put("new", "2"), target); err != nil || read(target) != "2" || exists(target+".old") {
		t.Fatal(err, read(target))
	}
	if err := swapDir(filepath.Join(dir, "нет такой"), target); err == nil || read(target) != "2" {
		t.Fatal("после неудачи прежняя сборка должна остаться:", err, read(target))
	}
}

func TestPathInside(t *testing.T) {
	dir := t.TempDir()
	if !pathInside(filepath.Join(dir, "zapret", "bin", "winws2.exe"), "", dir) || pathInside(dir+"-other"+string(filepath.Separator)+"winws.exe", dir) || pathInside("", dir) {
		t.Fatal("свой и чужой winws перепутаны")
	}
}

// Настоящая сборка в папке проекта: у каждой стратегии есть понятное имя, а видов немного.
func TestStrategyKinds(t *testing.T) {
	dir := filepath.Join("..", "..", "zapret")
	list := objs(zStrategies(dir))
	if len(list) == 0 {
		t.Skip("нет сборки zapret")
	}
	mains := 0
	for _, s := range list {
		if Str(s["family"]) == "" || !strings.Contains(Str(s["about"]), "QUIC") {
			t.Errorf("%v: нет описания (%v)", s["id"], s["about"])
		}
		if Truthy(s["main"]) {
			mains++
		}
		t.Logf("%-40v %-36v %v", s["id"], s["label"], s["about"])
	}
	if mains < 4 || mains > 9 {
		t.Errorf("видов стратегий: %d", mains)
	}
}

// Собственный ping: запрос с верной контрольной суммой, и ответ на него узнаётся.
func TestIcmpDirect(t *testing.T) {
	m, sum := echoRequest(0x1234, 7), uint32(0)
	for i := 0; i < len(m); i += 2 {
		sum += uint32(m[i])<<8 | uint32(m[i+1])
	}
	if sum = sum>>16 + sum&0xffff; sum != 0xffff || m[0] != 8 || m[4] != 0x12 || m[7] != 7 {
		t.Errorf("сумма %x, запрос %x", sum, m[:8])
	}
	if _, ok := icmpDirect("2001:db8::1", time.Second, "127.0.0.1"); ok {
		t.Error("IPv6 так не проверяется")
	}
	ms, ok := icmpDirect("127.0.0.1", 2*time.Second, "127.0.0.1")
	if !ok {
		t.Skip("нужны права администратора")
	}
	if ms < 1 || ms > 1000 {
		t.Errorf("этот компьютер ответил за %d мс", ms)
	}
	t0 := time.Now()
	if ms, ok := icmpDirect("192.0.2.1", 300*time.Millisecond, "0.0.0.0"); ms != -1 || !ok || time.Since(t0) > 2*time.Second {
		t.Errorf("адрес, которого нет: %d %v за %v", ms, ok, time.Since(t0))
	}
}
