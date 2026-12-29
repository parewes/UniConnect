package app

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// fixedPart — то, чего ядро на ходу не меняет (fixedOf в uniconnect-core/unicore/reload.go), и режимы, о которых оно узнаёт
// только при запуске. Одинаково до и после правки — VPN при ней не прерывается.
func fixedPart(cfg M) string {
	without := func(m M, keys ...string) M {
		m = CopyM(m)
		for _, k := range keys {
			delete(m, k)
		}
		return m
	}
	out := without(cfg, "outbounds", "endpoints", "dns", "inbounds")
	out["route"] = without(Obj(cfg["route"]), "rules", "rule_set", "final", "find_process", "find_neighbor")
	out["log"] = without(Obj(cfg["log"]), "level")
	out["experimental"] = M{"clash_api": without(Obj(Path(cfg, "experimental", "clash_api")), "default_mode")}
	for _, in := range objs(cfg["inbounds"]) {
		if t := Str(in["type"]); t != "socks" && t != "http" && t != "mixed" {
			out["inbound "+t] = in
		}
	}
	var modes []string
	var walk func(rules any)
	walk = func(rules any) {
		for _, r := range objs(rules) {
			if m := Str(r["clash_mode"]); m != "" {
				modes = append(modes, m)
			}
			walk(r["rules"])
		}
	}
	walk(Path(cfg, "route", "rules"))
	walk(Path(cfg, "dns", "rules"))
	slices.Sort(modes)
	out["modes"] = strings.Join(slices.Compact(modes), ",")
	return string(mustJSON(out))
}

// Правки в Zapret, программах, маршрутах, DNS и защите не касаются того, из-за чего ядро пришлось бы перезапускать.
func TestEditsKeepTunnel(t *testing.T) {
	ss := func(id, ip string) M {
		return M{"id": id, "name": "Сервер " + id, "protocol": "shadowsocks", "address": ip, "port": 8388, "method": "aes-128-gcm", "password": "x"}
	}
	b := testBackend(t, M{"servers": L{ss("a", "192.0.2.1"), ss("b", "192.0.2.2")}, "selectedServerId": "a"})
	defer b.tg.close()
	set := b.settings()
	set["ipType"], set["tlsFingerprint"], set["svc"] = "ipv4", "server", M{"server": "a"}
	profile := Obj(b.state["profile"])
	profile["localDns"] = M{"type": "DoU", "address": "192.168.0.1"} // домашний адрес: проверять его ответ программа не станет
	build := func() (fixed, all string) {
		t.Helper()
		b.mu.Lock()
		eff, err := b.effective()
		b.mu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
		p, err := b.prepareCore(true, 0, eff, CopyM(b.settings()))
		if err != nil {
			t.Fatal(err)
		}
		var cfg M
		if err := json.Unmarshal(p.data, &cfg); err != nil {
			t.Fatal(err)
		}
		return fixedPart(cfg), string(p.data)
	}
	zapret := func(m M) func() { return func() { b.state["zapret"] = normalizeZapret(m) } }
	option := func(k string, v any) func() { return func() { set[k] = v } }
	first, prev := build()
	if !strings.Contains(first, `"Routes,Rule"`) || !strings.Contains(first, `"inbound tun"`) {
		t.Fatalf("сравнивать нечего: %s", first)
	}
	for _, x := range []struct {
		name string
		edit func()
		same bool
	}{
		{"Zapret включён, в нём Telegram и Discord", zapret(M{"enabled": true, "presets": M{"telegram": true, "discord": true}}), true},
		{"Telegram в Zapret выключен", zapret(M{"enabled": true, "presets": M{"telegram": false, "discord": true}}), true},
		{"своя программа и сайт в Zapret", zapret(M{"enabled": true, "presets": M{"discord": true}, "custom": L{M{"exe": "chat.exe", "domains": L{"chat.example"}}}, "ips": L{"203.0.113.7"}}), true},
		{"Zapret выключен", zapret(M{"enabled": false}), true},
		{"программа через VPN, другая напрямую", func() {
			b.state["apps"] = L{M{"exe": "browser.exe", "mode": "vpn", "server": "b"}, M{"exe": "bank.exe", "mode": "direct"}}
		}, true},
		{"программы убраны", func() { b.state["apps"] = L{} }, true},
		{"наборы сервисов", option("serviceSets", M{"claude": "b", "discord": "direct"}), true},
		{"свои правила", func() {
			profile["rules"] = M{"direct": M{"domains": L{"domain:d.example"}, "ips": L{"198.51.100.0/24"}}, "proxy": emptyRules(), "block": M{"domains": L{"ads.example"}, "ips": L{}}}
		}, true},
		{"сайт через другой сервер", func() { profile["serverBindings"] = L{M{"match": L{"mail.example"}, "server": "b"}} }, true},
		{"другой DNS", func() { profile["remoteDns"] = M{"type": "DoH", "address": "https://9.9.9.9/dns-query"} }, true},
		{"защита от утечек", option("guard", M{"on": true, "domains": L{"secret.example"}}), true},
		{"другой сервер", func() { b.state["selectedServerId"] = "b" }, true},
		{"VPN выключен кнопкой", option("mainOff", true), true},
		{"VPN включён кнопкой", option("mainOff", false), true},
		{"режим «Всё через VPN»", option("mode", "global"), true},
		{"режим «По правилам»", option("mode", "rules"), true},
		{"подробный журнал", option("logLevel", "debug"), true},
		{"QUIC не блокируется", option("blockQuic", false), true},
		{"локальный порт", option("httpPort", 18809), true},
		// а здесь меняется сам адаптер
		{"сети мимо адаптера", func() { profile["excludedRoutes"] = L{"192.168.0.0/16"} }, false},
	} {
		x.edit()
		fixed, all := build()
		if all == prev {
			t.Errorf("%s: конфиг не изменился, проверка ничего не проверяет", x.name)
		}
		if (fixed == first) != x.same {
			t.Errorf("%s: без перезапуска %v, а должно быть %v\nбыло  %s\nстало %s", x.name, !x.same, x.same, first, fixed)
		}
		prev = all
	}
}

func emptyRules() M { return M{"domains": L{}, "ips": L{}} }

// pretendCore — вместо ядра функция, отвечающая на его команды.
func pretendCore(t *testing.T, answer func(cmd, path string) string) *Core {
	r, w := io.Pipe()
	c := &Core{feats: map[string]bool{"reload": true}, cmd: &exec.Cmd{}, stdin: w, done: make(chan struct{})}
	go func() {
		sc := bufio.NewScanner(r)
		for sc.Scan() {
			cmd, rest, _ := strings.Cut(sc.Text(), " ")
			id, path, _ := strings.Cut(rest, " ")
			if a := answer(cmd, path); a == "" {
				close(c.done)
				return
			} else if !c.answered("@reload "+id+" "+a) || c.answered("@reload "+id+" "+a) {
				t.Error("ответ должен приниматься ровно один раз")
			}
		}
	}()
	t.Cleanup(func() { w.Close() })
	return c
}

func TestCoreReload(t *testing.T) {
	var got []string
	next := ""
	c := pretendCore(t, func(cmd, path string) string { got = append(got, cmd+" "+path); return next })
	next = "ok"
	if err := c.Reload(`C:\Мои файлы\next.json`, false); err != nil {
		t.Error(err)
	}
	if err := c.Reload("b", true); err != nil {
		t.Error(err)
	}
	next = "restart inbound tun[0]"
	var r *errRestart
	if err := c.Reload("c", false); !errors.As(err, &r) || r.what != "inbound tun[0]" || restartWhy(err) != "меняется сам адаптер VPN" {
		t.Errorf("%v", err)
	}
	next = "error bad rule"
	if err := c.Reload("d", false); err == nil || err.Error() != "bad rule" || errors.As(err, &r) {
		t.Errorf("%v", err)
	}
	next = ""
	if err := c.Reload("e", false); !errors.Is(err, errCoreGone) {
		t.Errorf("%v", err)
	}
	if want := `reload C:\Мои файлы\next.json|renew b|reload c|reload d|reload e`; strings.Join(got, "|") != want {
		t.Errorf("%q", got)
	}
	if c.answered("обычная строка журнала") || c.answered("@reload 99 ok") {
		t.Error("чужая строка принята за ответ")
	}
	c.feats = map[string]bool{}
	if err := c.Reload("f", false); !errors.As(err, &r) {
		t.Errorf("прежнее ядро так не умеет: %v", err)
	}
}

// Прямой выход закрыт с остановки ядра до тех пор, пока VPN снова не заработал или окончательно не смог. Фильтры подменены.
func TestGap(t *testing.T) {
	if !isWindows {
		t.Skip("только Windows")
	}
	defer func(o func([]string, []netip.Prefix) (func(), error), a func() bool) { openHold, guardAdmin = o, a }(openHold, guardAdmin)
	var opened, closed atomic.Int32
	riot := []netip.Prefix{netip.MustParsePrefix("104.160.128.0/19")}
	openHold = func(allow []string, past []netip.Prefix) (func(), error) {
		if !slices.Equal(past, riot) {
			t.Errorf("сети мимо VPN: %v", past)
		}
		if len(allow) != 2 || !strings.Contains(allow[0], "uniconnect-core") {
			t.Errorf("кому можно выходить: %v", allow)
		}
		opened.Add(1)
		return func() { closed.Add(1) }, nil
	}
	guardAdmin = func() bool { return true }
	b := testBackend(t, nil)
	running := func() { // работает ядро, у которого сети Riot идут мимо адаптера
		b.live = &prepared{tun: true, past: pastTunnel(M{"inbounds": L{M{"type": "http"}, M{"type": "tun", "route_exclude_address": L{"104.160.130.1/19", "мусор"}}}})}
	}
	running()
	state := func(name string, o, c int32) {
		t.Helper()
		if opened.Load() != o || closed.Load() != c {
			t.Errorf("%s: поставлено %d (надо %d), снято %d (надо %d)", name, opened.Load(), o, closed.Load(), c)
		}
	}

	for _, x := range []struct {
		tun, off bool
		sets     M
		want     bool
	}{{true, false, M{}, true}, {false, false, M{}, false}, {true, true, M{}, false}, {true, true, M{"claude": "proxy"}, true}} {
		b.settings()["serviceSets"] = x.sets
		if got := b.gapMatters(x.tun, x.off); got != x.want {
			t.Errorf("%+v: %v", x, got)
		}
	}
	b.settings()["serviceSets"] = M{}

	b.holdGap()
	b.holdGap()
	b.setStatus("connecting", nil)
	b.setStatus("off", nil) // так выглядит восстановление после сбоя ядра: оно ещё не закончено
	b.setStatus("connecting", nil)
	state("идёт перезапуск", 1, 0)
	b.setStatus("on", nil)
	state("VPN снова работает", 1, 1)
	b.setStatus("on", nil)
	state("повторно ничего не снимаем", 1, 1)

	running()
	b.holdGap()
	b.Disconnect()
	state("пользователь отключил VPN", 2, 2)

	// «Проверка обхода» выключает VPN сама: до её конца прямой выход закрыт
	running()
	b.setStatus("on", M{"tun": true})
	b.core.RootDir = t.TempDir() // ядра нет: подключиться обратно не выйдет
	resume := b.pauseVPN()
	state("проверка идёт", 3, 2)
	resume()
	state("проверка закончена", 3, 3)

	// ядро упало: закрываем сразу, открываем, когда стало ясно, что VPN не поднять
	running()
	b.setStatus("on", M{"tun": true})
	b.onCoreExit(1, nil)
	if opened.Load() != 4 {
		t.Error("после падения ядра прямой выход открыт")
	}
	for i := 0; i < 100 && closed.Load() < 4; i++ {
		time.Sleep(50 * time.Millisecond)
	}
	state("VPN не поднялся", 4, 4)
	if b.statusState() != "error" {
		t.Errorf("состояние %s", b.statusState())
	}
	if b.tunBroken {
		t.Error("ядро работало давно: TUN в падении не виноват")
	}
	b.quitting.Store(true)
	if b.gapMatters(true, false) {
		t.Error("программа закрывается: блокировать нечего")
	}
}

// Настоящие фильтры тесты не ставят никогда: они закрыли бы интернет всей машине.
func init() {
	openHold = func([]string, []netip.Prefix) (func(), error) { return func() {}, nil }
	openSeal = func([]string, []netip.Prefix, []netip.Prefix, []uint64) (func(), error) { return func() {}, nil }
	sealCards = func() ([]uint64, []netip.Prefix, error) { return []uint64{1}, nil, nil }
}

// Сетевые карты закрыты, пока VPN работает и пока ядро поднимается после сбоя; отключили, не подключился — открыты.
func TestSeal(t *testing.T) {
	if !isWindows {
		t.Skip("только Windows")
	}
	defer func(s func([]string, []netip.Prefix, []netip.Prefix, []uint64) (func(), error), c func() ([]uint64, []netip.Prefix, error),
		h func([]string, []netip.Prefix) (func(), error), a func() bool) {
		openSeal, sealCards, openHold, guardAdmin = s, c, h, a
	}(openSeal, sealCards, openHold, guardAdmin)
	guardAdmin = func() bool { return true }
	openHold = func([]string, []netip.Prefix) (func(), error) { return func() {}, nil }
	cards := []uint64{2, 3}
	sealCards = func() ([]uint64, []netip.Prefix, error) {
		return cards, []netip.Prefix{netip.MustParsePrefix("203.0.113.0/28")}, nil
	}
	var mu sync.Mutex
	var steps []string
	var fail error
	n := 0
	openSeal = func(allow []string, past, near []netip.Prefix, got []uint64) (func(), error) {
		mu.Lock()
		defer mu.Unlock()
		if fail != nil {
			return nil, fail
		}
		if exe, _ := os.Executable(); !slices.Contains(allow, exe) {
			t.Errorf("кому можно выходить: %v", allow)
		}
		if len(near) != 1 || !slices.Equal(got, cards) || len(past) != 1 {
			t.Errorf("%v %v %v", past, near, got)
		}
		n++
		id := n
		steps = append(steps, fmt.Sprint("+", id))
		return func() { mu.Lock(); defer mu.Unlock(); steps = append(steps, fmt.Sprint("-", id)) }, nil
	}
	b := testBackend(t, nil)
	b.core.RootDir = t.TempDir()
	b.live = &prepared{tun: true, past: []netip.Prefix{netip.MustParsePrefix("198.51.100.0/24")}}
	want := func(name, s string) {
		t.Helper()
		mu.Lock()
		defer mu.Unlock()
		if got := strings.Join(steps, " "); got != s {
			t.Errorf("%s: %q, а должно быть %q", name, got, s)
		}
	}
	b.syncSeal()
	want("VPN ещё не включали", "")
	b.setStatus("on", M{"tun": false})
	want("без адаптера закрывать нельзя: программы ходят напрямую", "")
	b.setStatus("on", M{"tun": true})
	b.setStatus("on", M{"tun": true})
	b.syncSeal()
	want("VPN работает", "+1")
	cards = []uint64{2, 3, 4}
	b.syncSeal()
	want("вставили модем: новые фильтры раньше, чем снимаются прежние", "+1 +2 -1")
	b.setStatus("on", M{"tun": true, "mainOff": true})
	want("VPN выключен кнопкой, маршрутов нет", "+1 +2 -1 -2")
	b.setStatus("on", M{"tun": true})
	want("и включён", "+1 +2 -1 -2 +3")
	_ = b.SetSettings(M{"sealed": false})
	want("выключено в настройках", "+1 +2 -1 -2 +3 -3")
	b.setStatus("on", M{"tun": true})
	want("и остаётся выключенным", "+1 +2 -1 -2 +3 -3")
	_ = b.SetSettings(M{"sealed": true})
	want("включено", "+1 +2 -1 -2 +3 -3 +4")

	// ядро упало: карты закрыты до тех пор, пока не станет ясно, что VPN не поднять
	b.setStatus("connecting", nil)
	b.setStatus("off", nil)
	b.syncSeal()
	want("идёт восстановление", "+1 +2 -1 -2 +3 -3 +4")
	b.setStatus("on", M{"tun": true})
	want("восстановилось", "+1 +2 -1 -2 +3 -3 +4")
	b.setStatus("error", nil)
	want("не поднялся", "+1 +2 -1 -2 +3 -3 +4 -4")
	b.setStatus("on", M{"tun": true})
	b.setStatus("connecting", nil)
	b.sealSeen = time.Now().Add(-gapLimit - time.Second)
	b.syncSeal()
	want("подключается слишком долго: без интернета не оставляем", "+1 +2 -1 -2 +3 -3 +4 -4 +5 -5")
	b.setStatus("on", M{"tun": true})
	b.Disconnect()
	want("отключил пользователь", "+1 +2 -1 -2 +3 -3 +4 -4 +5 -5 +6 -6")

	steps = nil
	b.live = &prepared{tun: true, past: []netip.Prefix{netip.MustParsePrefix("198.51.100.0/24")}}
	b.setStatus("on", M{"tun": true})
	fail = errors.New("занято")
	cards = []uint64{2}
	b.syncSeal()
	b.syncSeal()
	want("новые не встали: прежние остаются", "+7")
	mu.Lock()
	fail, cards = nil, nil
	mu.Unlock()
	b.syncSeal()
	want("карт нет", "+7 -7")
	if said := strings.Count(strings.Join(b.logs, "\n"), "занято"); said != 1 {
		t.Errorf("об ошибке написано %d раз", said)
	}
}

// Вместе с Zapret карты заранее не закрываются: драйвер возвращает пакеты в сеть от своего имени, и закрытая карта их не выпустила бы.
func TestSealZapret(t *testing.T) {
	if !isWindows {
		t.Skip("только Windows")
	}
	defer func(s func([]string, []netip.Prefix, []netip.Prefix, []uint64) (func(), error), a func() bool) {
		openSeal, guardAdmin = s, a
	}(openSeal, guardAdmin)
	guardAdmin = func() bool { return true }
	closed := 0
	openSeal = func([]string, []netip.Prefix, []netip.Prefix, []uint64) (func(), error) {
		closed++
		return func() { closed-- }, nil
	}
	b := testBackend(t, nil)
	b.live = &prepared{tun: true, adaptive: true}
	b.setStatus("on", M{"tun": true})
	if closed != 0 {
		t.Error("Zapret работает, а карты закрыты")
	}
	b.live = &prepared{tun: true}
	b.syncSeal()
	if closed != 1 {
		t.Error("Zapret выключен, а карты открыты")
	}
	b.live = &prepared{tun: true, adaptive: true}
	b.syncSeal()
	if closed != 0 {
		t.Error("Zapret включили на ходу, а карты остались закрыты")
	}
}

// «Аварийное отключение»: пока VPN поднимается, выход держат фильтры, а брандмауэр вступает, когда программа сдалась, и раньше, чем
// они снимутся. Окно всё это время отвечает.
func TestKillSwitch(t *testing.T) {
	if !isWindows {
		t.Skip("только Windows")
	}
	defer func(h func([]string, []netip.Prefix) (func(), error), a func() bool, n func(...string) (string, error)) {
		openHold, guardAdmin, killNet = h, a, n
	}(openHold, guardAdmin, killNet)
	guardAdmin = func() bool { return true }
	var mu sync.Mutex
	var steps []string
	var broken atomic.Bool
	add := func(s string) { mu.Lock(); defer mu.Unlock(); steps = append(steps, s) }
	openHold = func([]string, []netip.Prefix) (func(), error) {
		if broken.Load() {
			return nil, errors.New("занято")
		}
		add("фильтры")
		return func() { add("фильтры сняты") }, nil
	}
	killNet = func(args ...string) (string, error) {
		time.Sleep(20 * time.Millisecond) // настоящий ещё медленнее
		if args[1] == "set" && args[2] == ksProfiles[2] {
			add(args[4])
		}
		return "BlockInbound,AllowOutbound BlockInbound,AllowOutbound BlockInbound,AllowOutbound", nil
	}
	crash := func(retries int, ks, mainOff bool) (*Backend, string) {
		t.Helper()
		mu.Lock()
		steps = nil
		mu.Unlock()
		b := testBackend(t, nil)
		b.settings()["killSwitch"] = ks
		b.live = &prepared{tun: true}
		b.launchedAt.Store(time.Now().UnixMilli())
		b.autoRetries, b.killArmed = retries, true
		b.status = M{"state": "on", "tun": true, "mainOff": mainOff}
		b.op.Lock() // само переподключение здесь не нужно
		done := make(chan struct{})
		go func() { b.onCoreExit(1, nil); close(done) }()
		for {
			answered := make(chan struct{})
			go func() { b.PublicState(); close(answered) }()
			select {
			case <-answered:
			case <-time.After(5 * time.Second):
				t.Fatal("окно не отвечает: программа зависла")
			}
			select {
			case <-done:
				mu.Lock()
				defer mu.Unlock()
				return b, strings.Join(steps, ", ")
			case <-time.After(5 * time.Millisecond):
			}
		}
	}
	end := func(b *Backend) { b.quitting.Store(true); b.openGap(); b.op.Unlock() }

	b, got := crash(0, true, false)
	if got != "фильтры" || b.kill.Active() || b.statusState() != "connecting" {
		t.Errorf("первое падение: %q, %s", got, b.statusState())
	}
	end(b)
	b, got = crash(2, true, false)
	if got != "фильтры, BlockInbound,BlockOutbound, фильтры сняты" || !b.kill.Active() || b.statusState() != "error" || len(Arr(b.state["killSaved"])) != 3 {
		t.Errorf("третье падение: %q, %s", got, b.statusState())
	}
	b.op.Unlock()
	b.Disconnect()
	b.op.Lock()
	mu.Lock()
	if last := steps[len(steps)-1]; last != "BlockInbound,AllowOutbound" || b.kill.Active() || b.state["killSaved"] != nil {
		t.Errorf("отключили сами: %q", steps)
	}
	mu.Unlock()
	end(b)
	b, got = crash(2, false, false)
	if got != "фильтры, фильтры сняты" || b.kill.Active() {
		t.Errorf("настройка выключена: %q", got)
	}
	end(b)
	b, got = crash(2, true, true)
	if got != "" || b.kill.Active() {
		t.Errorf("VPN выключен кнопкой, скрывать нечего: %q", got)
	}
	end(b)
	broken.Store(true)
	b, got = crash(0, true, false)
	if got != "BlockInbound,BlockOutbound" || !b.kill.Active() {
		t.Errorf("фильтры не встали: %q", got)
	}
	end(b)
}

// Третье падение подряд — программа сдаётся, но падения, между которыми ядро долго работало, не складываются. С «Аварийным
// отключением» от адаптера не отказываемся и после второго: без него программы вышли бы напрямую.
func TestCrashCount(t *testing.T) {
	for _, x := range []struct {
		worked  time.Duration
		ks      bool
		retries int // сколько падений было до этого
		state   string
		broken  bool
	}{
		{time.Second, false, 0, "connecting", false},
		{time.Second, false, 1, "connecting", true},
		{time.Second, true, 1, "connecting", false},
		{2 * time.Minute, false, 1, "connecting", false},
		{time.Second, false, 2, "error", false},
		{2 * steady, false, 2, "connecting", false},
	} {
		b := testBackend(t, nil)
		b.settings()["killSwitch"] = x.ks
		b.kill.set(true, "") // «уже стоит»: настоящий брандмауэр тест не трогает
		b.launchedAt.Store(time.Now().Add(-x.worked).UnixMilli())
		b.autoRetries = x.retries
		b.status = M{"state": "on", "tun": true}
		b.op.Lock() // само переподключение здесь не нужно
		b.onCoreExit(1, nil)
		if got := b.statusState(); got != x.state || b.tunBroken != x.broken {
			t.Errorf("%+v: состояние %s, адаптер отключён: %v", x, got, b.tunBroken)
		}
		b.quitting.Store(true)
		b.op.Unlock()
	}
}

// Падение сразу после смены на ходу: дальше в этом запуске программы ядро перезапускается, а TUN остаётся включённым.
func TestCrashAfterLive(t *testing.T) {
	b := testBackend(t, nil)
	b.launchedAt.Store(time.Now().UnixMilli())
	b.liveAt.Store(time.Now().UnixMilli())
	b.setStatus("on", M{"tun": false})
	b.autoRetries = 2 // без повторного подключения
	b.onCoreExit(1, nil)
	if !b.liveOff.Load() || b.tunBroken {
		t.Errorf("на ходу больше не меняем: %v, TUN сломан: %v", b.liveOff.Load(), b.tunBroken)
	}
	var r *errRestart
	if err := b.applyLive(&liveConn{prep: &prepared{}}, &prepared{}, false); !errors.As(err, &r) {
		t.Error(err)
	}
}
