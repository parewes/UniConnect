package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// «Разблокировать сервер»: ядро режет и подготавливает первые пакеты соединения до сервера
// (см. uniconnect-core/unblock). Здесь — настройки по серверу и по сети, подстановка в конфиг и самотест.

// Профили ядра в порядке перебора.
var ubOrder = []string{"sni-rec", "sni", "labels", "rec-chunks", "chunks", "first", "slow"}

var ubPresets = []M{
	{"id": "sni-rec", "label": "Разрез имени + записи", "desc": "Имя сайта в приветствии TLS режется посередине, приветствие делится на две записи TLS и два пакета."},
	{"id": "sni", "label": "Разрез имени", "desc": "Приветствие TLS уходит двумя пакетами, граница — посередине имени сайта."},
	{"id": "labels", "label": "По частям имени", "desc": "Каждая часть имени сайта разрезана, записи TLS тоже."},
	{"id": "rec-chunks", "label": "Мелкие записи", "desc": "Приветствие делится на записи TLS по 30–80 байт, каждая отдельным пакетом."},
	{"id": "chunks", "label": "Мелкие пакеты", "desc": "Первые данные уходят пакетами по 20–60 байт."},
	{"id": "first", "label": "Первый байт отдельно", "desc": "Самый первый байт уходит отдельным пакетом, остальное следом."},
	{"id": "slow", "label": "Медленно по 1–4 байта", "desc": "До конца имени сайта — по 1–4 байта с паузами. Самый медленный, но иногда единственный рабочий."},
}

var ubSplits = map[string]bool{"sni": true, "labels": true, "first": true, "chunks": true, "none": true}
var reUbRange = regexp.MustCompile(`^\d{1,4}(-\d{1,4})?$`)

func normUbManual(v any) M {
	m := Obj(v)
	out := M{"split": "sni", "records": true, "segments": true, "size": "20-60", "delay": "5-15", "until": "all", "packets": 1}
	if s := Str(m["split"]); ubSplits[s] {
		out["split"] = s
	}
	for _, k := range []string{"records", "segments"} {
		if v, ok := m[k].(bool); ok {
			out[k] = v
		}
	}
	for _, k := range []string{"size", "delay"} {
		if s := strings.ReplaceAll(Str(m[k]), " ", ""); reUbRange.MatchString(s) {
			out[k] = s
		}
	}
	if Str(m["until"]) == "sni" {
		out["until"] = "sni"
	}
	if n := Int(m["packets"]); n >= 1 && n <= 8 {
		out["packets"] = n
	}
	return out
}

func normalizeUnblock(v any) M {
	out := M{}
	for id, raw := range Obj(v) {
		c := Obj(raw)
		if c == nil {
			continue
		}
		prof := Str(c["profile"])
		if prof != "auto" && prof != "manual" && !slices.Contains(ubOrder, prof) {
			prof = "auto"
		}
		nets := M{}
		for k, n := range Obj(c["nets"]) {
			if nm := Obj(n); nm != nil && (Str(nm["profile"]) == "off" || slices.Contains(ubOrder, Str(nm["profile"]))) {
				nets[k] = M{"profile": nm["profile"], "label": nm["label"], "at": nm["at"]}
			}
		}
		out[id] = M{"on": Truthy(c["on"]), "profile": prof, "manual": normUbManual(c["manual"]), "nets": nets, "last": c["last"]}
	}
	return out
}

// Параметры для ядра (поле "unblock" сервера) или nil.
func ubOptions(c M, netKey string) M {
	if c == nil || !Truthy(c["on"]) {
		return nil
	}
	switch p := Str(c["profile"]); p {
	case "manual":
		m := normUbManual(c["manual"])
		return M{"split": m["split"], "records": m["records"], "segments": m["segments"], "size": m["size"], "delay": m["delay"], "until": m["until"], "packets": m["packets"]}
	case "auto":
		if n := Obj(Path(c, "nets", netKey)); n != nil {
			if Str(n["profile"]) == "off" {
				return nil
			}
			return M{"profile": n["profile"]}
		}
		return M{"profile": ubOrder[0]}
	default:
		return M{"profile": p}
	}
}

// applyUnblock — копии серверов с полем "unblock" для тех, где разблокировка включена.
func (b *Backend) applyUnblock(servers []M) []M {
	b.mu.Lock()
	cfg := normalizeUnblock(b.state["unblock"])
	b.mu.Unlock()
	needNet := false
	for _, c := range cfg {
		if Truthy(Obj(c)["on"]) && Str(Obj(c)["profile"]) == "auto" {
			needNet = true
		}
	}
	key := ""
	if needNet {
		key, _ = networkKey()
	}
	out := make([]M, 0, len(servers))
	for _, x := range servers {
		if ub := ubOptions(Obj(cfg[Str(x["id"])]), key); ub != nil && UnblockTCP(x) {
			x = Merge(M{}, x, M{"unblock": ub})
			b.Log(fmt.Sprintf("Разблокировка «%s»: %s.", Str(x["name"]), ubDescribe(ub)))
		}
		out = append(out, x)
	}
	return out
}

func ubDescribe(ub M) string {
	if p := Str(ub["profile"]); p != "" {
		for _, x := range ubPresets {
			if x["id"] == p {
				return "профиль «" + Str(x["label"]) + "»"
			}
		}
		return p
	}
	return fmt.Sprintf("вручную (%v, записи %v, пакеты %v)", ub["split"], ub["records"], ub["segments"])
}

// Ключ сети: Wi-Fi по имени, иначе по шлюзу. Хранится только локально, в отчёт не попадает.
var netCache struct {
	sync.Mutex
	at         time.Time
	key, label string
}

// networkKeyCached — без запуска команд (можно звать под замком).
func networkKeyCached() (string, string) {
	netCache.Lock()
	defer netCache.Unlock()
	return netCache.key, netCache.label
}

func networkKey() (string, string) {
	netCache.Lock()
	defer netCache.Unlock()
	if time.Since(netCache.at) < time.Minute && netCache.key != "" {
		return netCache.key, netCache.label
	}
	key, label := detectNetwork()
	netCache.at, netCache.key, netCache.label = time.Now(), key, label
	return key, label
}

var (
	reSSID  = regexp.MustCompile(`(?m)^\s*SSID\s*:\s*(.+?)\s*$`)
	reRoute = regexp.MustCompile(`(?m)^\s*0\.0\.0\.0\s+0\.0\.0\.0\s+(\d+\.\d+\.\d+\.\d+)\s+\S+\s+(\d+)`)
	reMAC   = regexp.MustCompile(`([0-9a-fA-F]{2}[-:]){5}[0-9a-fA-F]{2}`)
)

func detectNetwork() (string, string) {
	switch runtime.GOOS {
	case "windows":
		if out, err := runQuiet("netsh", "wlan", "show", "interfaces"); err == nil {
			if m := reSSID.FindStringSubmatch(out); m != nil {
				return "wifi-" + sha8s(m[1]), "Wi-Fi «" + m[1] + "»"
			}
		}
		if out, err := runQuiet("route", "print", "-4", "0.0.0.0"); err == nil {
			best, metric := "", 1<<30
			for _, m := range reRoute.FindAllStringSubmatch(out, -1) {
				if n, _ := strconv.Atoi(m[2]); n < metric {
					best, metric = m[1], n
				}
			}
			if best != "" {
				mac := ""
				if a, err := runQuiet("arp", "-a", best); err == nil {
					mac = strings.ToLower(reMAC.FindString(a))
				}
				return "gw-" + sha8s(best+mac), "сеть со шлюзом " + best
			}
		}
	case "linux":
		if f, err := os.Open("/proc/net/route"); err == nil {
			defer f.Close()
			sc := bufio.NewScanner(f)
			for sc.Scan() {
				fs := strings.Fields(sc.Text())
				if len(fs) > 2 && fs[1] == "00000000" && fs[2] != "00000000" {
					v, _ := strconv.ParseUint(fs[2], 16, 32)
					gw := fmt.Sprintf("%d.%d.%d.%d", v&255, v>>8&255, v>>16&255, v>>24)
					return "gw-" + sha8s(gw+fs[0]), "сеть со шлюзом " + gw
				}
			}
		}
	}
	return "default", "эта сеть"
}

func sha8s(s string) string { return fmt.Sprintf("%08x", crc32s(s)) }

func crc32s(s string) uint32 {
	h := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		h = (h ^ uint32(s[i])) * 16777619
	}
	return h
}

// ---- API ----

func (b *Backend) UnblockInfo() M {
	key, label := networkKey()
	return M{"presets": anyM(ubPresets), "order": ToL(ubOrder), "net": M{"key": key, "label": label}}
}

func anyM(ms []M) L {
	out := make(L, len(ms))
	for i, m := range ms {
		out[i] = m
	}
	return out
}

// SetUnblock(serverId, patch): on, profile, manual; forgetNet: ключ сети, чей подобранный профиль забыть.
func (b *Backend) SetUnblock(id string, patch M) (M, error) {
	b.mu.Lock()
	all := normalizeUnblock(b.state["unblock"])
	cur := Obj(all[id])
	if cur == nil {
		cur = Obj(normalizeUnblock(M{id: M{"profile": "auto"}})[id])
	}
	for _, k := range []string{"on", "profile"} {
		if v, ok := patch[k]; ok {
			cur[k] = v
		}
	}
	if m := Obj(patch["manual"]); m != nil {
		cur["manual"] = Merge(CopyM(Obj(cur["manual"])), m)
	}
	if k := Str(patch["forgetNet"]); k != "" {
		delete(Obj(cur["nets"]), k)
	}
	all[id] = cur
	all = normalizeUnblock(all)
	b.state["unblock"] = all
	b.mu.Unlock()
	b.saveAndPush()
	if b.serverInUse(id) {
		b.reconnectIfOn(300, "изменилась разблокировка сервера")
	}
	return Obj(all[id]), nil
}

func (b *Backend) serverInUse(id string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if Str(b.state["selectedServerId"]) == id {
		return true
	}
	for _, a := range objs(b.state["apps"]) {
		if Str(a["server"]) == id {
			return true
		}
	}
	return strings.Contains(string(mustJSON(Path(b.state, "settings", "serviceSets"))), id)
}

func mustJSON(v any) []byte { j, _ := json.Marshal(v); return j }

// Адреса проверки (UC_UB_URL / UC_UB_BIG — для тестов без интернета).
var (
	ubURL = OrS(os.Getenv("UC_UB_URL"), "https://www.gstatic.com/generate_204")
	ubBig = OrS(os.Getenv("UC_UB_BIG"), "https://speed.cloudflare.com/__down?bytes=262144")
)

// UnblockTest(serverId, {pick}) — «Проверить обход»: сервер без дробления и со всеми профилями.
// pick: запомнить лучший профиль для этой сети и включить разблокировку.
func (b *Backend) UnblockTest(id string, o M) (M, error) {
	b.mu.Lock()
	if b.ubBusy != nil {
		b.mu.Unlock()
		return nil, errors.New("проверка уже идёт")
	}
	list := b.servers()
	ids := byID(list)
	server := ids[id]
	b.ubBusy = M{"serverId": id}
	b.mu.Unlock()
	defer func() { b.mu.Lock(); b.ubBusy = nil; b.mu.Unlock(); b.pushState() }()
	b.pushState()
	if server == nil {
		return nil, errors.New("сервер не найден")
	}
	if !UnblockTCP(server) {
		return nil, errors.New("этот сервер работает по UDP (Hysteria2, TUIC, WireGuard): дробление TCP ему не поможет")
	}
	if !b.core.Installed() {
		return nil, errors.New("нет ядра UniConnect Core")
	}
	// TUN основного подключения перехватил бы проверку: на время проверки отключаемся
	was, wasMainOff := b.statusState(), b.mainOffNow()
	if was == "on" || was == "connecting" {
		b.Log("Проверка обхода: подключение выключено на время проверки.")
		b.Disconnect()
		defer func() {
			b.Log("Проверка обхода закончена, подключаюсь обратно.")
			if wasMainOff {
				_ = b.SetMain(false)
			} else {
				_ = b.Connect()
			}
		}()
	}
	if fpMode := OrS(Str(b.settings()["tlsFingerprint"]), "auto"); fpMode != "server" {
		fp := ""
		if fpMode == "auto" {
			fp = Str(b.BrowserFingerprint()["fp"])
		}
		server = applyFingerprint([]M{server}, fpMode, fp)[0]
	}
	names := append([]string{"off"}, ubOrder...)
	vm := map[string]M{}
	for _, n := range ubOrder {
		vm[n] = M{"profile": n}
	}
	cfg, tags, err := ProbeConfig(server, ids, names, vm)
	if err != nil {
		return nil, err
	}
	hosts := []string{Str(server["address"])}
	if g := Obj(Path(server, "group", "xray")); g != nil {
		hosts = append(hosts, HostsOf(objs(g["outbounds"]))...)
	}
	resolved := map[string][]string{}
	for _, h := range hosts {
		if h != "" && !reIPv4.MatchString(h) && !strings.Contains(h, ":") {
			if ips := b.lookup(h, 30*time.Minute, 4*time.Second); len(ips) > 0 {
				resolved[h] = ips
			}
		}
	}
	pinServerIPs(cfg, resolved)
	b.Log(fmt.Sprintf("Проверка обхода «%s»: %d вариантов…", Str(server["name"]), len(tags)))
	res, err := b.runProbe(cfg, tags)
	if err != nil {
		return nil, err
	}
	secrets := append(hosts, Str(server["sni"]), PS(server, "stream", "sni"), PS(server, "stream", "serverName"), Str(server["uuid"]), Str(server["password"]))
	for _, ips := range resolved {
		secrets = append(secrets, ips...)
	}
	rows := L{}
	best, bestMs := "", int64(1<<62)
	bestBig := false
	baseOK := false
	for i, r := range res {
		name := names[i]
		ok, big := Truthy(r["ok"]), Truthy(r["big"])
		ms := int64(Int(r["ms"]))
		row := M{"profile": name, "ok": ok, "big": big, "ms": ms, "kb": Int(r["bytes"]) / 1024, "kbps": Int(r["kbps"]), "error": ubErrText(Str(r["error"]), secrets)}
		rows = append(rows, row)
		if name == "off" {
			baseOK = ok && big
			continue
		}
		if ok && (big && !bestBig || big == bestBig && ms < bestMs) {
			best, bestMs, bestBig = name, ms, big
		}
	}
	key, label := networkKey()
	report := ubReport(server, rows, best)
	out := M{"rows": rows, "best": best, "blocked": !baseOK, "report": report, "net": label}
	choice := best
	if baseOK {
		choice = "off"
	}
	b.mu.Lock()
	all := normalizeUnblock(b.state["unblock"])
	cur := Obj(all[id])
	if cur == nil {
		cur = Obj(normalizeUnblock(M{id: M{"profile": "auto"}})[id])
	}
	cur["last"] = M{"at": time.Now().UnixMilli(), "best": best, "blocked": !baseOK, "net": label}
	if Truthy(o["pick"]) && choice != "" {
		nets := Obj(cur["nets"])
		nets[key] = M{"profile": choice, "label": label, "at": time.Now().UnixMilli()}
		cur["on"], cur["profile"] = true, "auto"
	}
	all[id] = cur
	b.state["unblock"] = normalizeUnblock(all)
	b.mu.Unlock()
	b.save()
	switch {
	case baseOK:
		b.Log("Проверка обхода: сервер отвечает и без дробления — в этой сети он не заблокирован.")
	case best != "":
		b.Log("Проверка обхода: лучше всего сработал профиль «" + best + "».")
	default:
		b.Log("Проверка обхода: ни один профиль не помог. Возможно, сервер заблокирован по адресу, а не по первым пакетам.")
	}
	return out, nil
}

func (b *Backend) runProbe(cfg M, tags []string) ([]M, error) {
	path := filepath.Join(b.core.Dir, "probe.json")
	data, _ := json.Marshal(cfg)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return nil, err
	}
	defer os.Remove(path)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, b.core.Bin(), "probe", "-c", path, "-D", b.core.Dir, "--tags", strings.Join(tags, ","),
		"--url", ubURL, "--big", ubBig, "--timeout", "8s", "--parallel", "4")
	hideWindow(cmd)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	var res []M
	if jerr := json.Unmarshal(out, &res); jerr != nil || len(res) != len(tags) {
		msg := strings.TrimSpace(stderr.String())
		if err != nil && msg == "" {
			msg = err.Error()
		}
		if len(msg) > 300 {
			msg = msg[len(msg)-300:]
		}
		return nil, fmt.Errorf("ядро не смогло провести проверку: %s (обновите ядро, если оно старое)", msg)
	}
	return res, nil
}

var (
	reIPAny = regexp.MustCompile(`\b\d{1,3}(\.\d{1,3}){3}(:\d+)?\b|\[?[0-9a-fA-F]{1,4}(:[0-9a-fA-F]{0,4}){2,7}\]?(:\d+)?`)
	reURL   = regexp.MustCompile(`(Get|Post) "[^"]*": `)
)

// Ошибка проверки по-русски и без адреса сервера, ключей и имени.
func ubErrText(e string, secrets []string) string {
	if e == "" {
		return ""
	}
	big := strings.HasPrefix(e, "big: ")
	e = strings.TrimPrefix(e, "big: ")
	e = reURL.ReplaceAllString(e, "")
	low := strings.ToLower(e)
	var t string
	switch {
	case strings.Contains(low, "timeout") || strings.Contains(low, "deadline"):
		t = "нет ответа (тайм-аут)"
	case strings.Contains(low, "reset") || strings.Contains(low, "eof") || strings.Contains(low, "forcibly closed") || strings.Contains(low, "broken pipe"):
		t = "соединение сброшено"
	case strings.Contains(low, "refused"):
		t = "сервер отклонил соединение"
	case strings.Contains(low, "certificate") || strings.Contains(low, "x509") || strings.Contains(low, "сертификат"):
		t = "ошибка сертификата"
	case strings.Contains(low, "no route") || strings.Contains(low, "unreachable"):
		t = "сервер недоступен"
	default:
		for _, s := range secrets {
			if len(s) > 3 {
				e = strings.ReplaceAll(e, s, "…")
			}
		}
		t = reIPAny.ReplaceAllString(e, "…")
		if len(t) > 120 {
			t = t[:120] + "…"
		}
	}
	if big {
		return "крупный ответ: " + t
	}
	return t
}

func ubLabel(id string) string {
	if id == "off" {
		return "Без дробления"
	}
	for _, x := range ubPresets {
		if x["id"] == id {
			return Str(x["label"])
		}
	}
	return id
}

func ubProto(server M) string {
	p := strings.ToUpper(OrS(Str(server["protocol"]), PS(server, "clash", "type"), "?"))
	parts := []string{p}
	if sec := PS(server, "stream", "security"); sec != "" && sec != "none" {
		parts = append(parts, strings.ToUpper(sec))
	}
	if n := PS(server, "stream", "network"); n != "" {
		parts = append(parts, strings.ToUpper(n))
	}
	if Obj(Path(server, "group", "xray")) != nil {
		parts = []string{"группа Xray"}
	}
	return strings.Join(parts, " · ")
}

// Короткий отчёт для копирования: без адреса сервера, подписки, ключей и имени сети.
func ubReport(server M, rows L, best string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "UniConnect %s · проверка обхода · %s\n", Version, runtime.GOOS)
	fmt.Fprintf(&sb, "Протокол: %s\n", ubProto(server))
	short := []M{}
	for _, r := range rows {
		m := Obj(r)
		line := ubLabel(Str(m["profile"])) + ": "
		if Truthy(m["ok"]) {
			line += fmt.Sprintf("✓ %d мс", Int(m["ms"]))
			if Truthy(m["big"]) {
				line += fmt.Sprintf(", крупный ответ ✓ (%d КБ, %.1f Мбит/с)", Int(m["kb"]), float64(Int(m["kbps"]))/1000)
			} else {
				line += fmt.Sprintf(", крупный ответ ✗ (%d КБ)", Int(m["kb"]))
				if e := Str(m["error"]); e != "" {
					line += " — " + e
				}
			}
		} else {
			line += "✗ " + OrS(Str(m["error"]), "не прошло")
		}
		sb.WriteString(line + "\n")
		short = append(short, M{"p": m["profile"], "ok": Truthy(m["ok"]), "big": Truthy(m["big"]), "ms": m["ms"], "kb": m["kb"]})
	}
	if best != "" {
		sb.WriteString("Лучший профиль: " + ubLabel(best) + " (" + best + ")\n")
	} else {
		sb.WriteString("Ни один профиль не помог.\n")
	}
	j, _ := json.Marshal(M{"v": Version, "os": runtime.GOOS, "proto": ubProto(server), "best": best, "r": short})
	sb.WriteString(string(j))
	return sb.String()
}
