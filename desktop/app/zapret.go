package app

// Zapret внутри UniConnect. Обычно сервисы открывает собственный модуль ядра, см. zapret_own.go. Здесь — общие для него и
// прежнего движка списки программ и сайтов и сам прежний движок (winws + WinDivert): он работает, только если его сборка лежит
// у пользователя и выбран вручную.
// Стратегии берутся из general*.bat сборки Flowseal: из .bat берётся строка запуска winws.exe, пути и списки
// подставляются наши, а списки UniConnect пишет сам (по выбранным приложениям и своим доменам).

import (
	"archive/zip"
	"bufio"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

const zDummyDomain = "domain.example.abc"
const zDummyIP = "203.0.113.113/32"
const zIdle = 25 * time.Second // «по требованию»: сколько ждать после закрытия приложения
const zMaxLearned = 300
const zAntiCheat = "anticheat" // под этим ключом в learned лежат адреса самих античитов: они идут в исключения

type zPreset struct {
	id, name, hint string
	exes, domains  []string
	ips            []string
	google         bool
	bundle         *regexp.Regexp
	probes         []string // что проверять при автоподборе
	hidden         bool     // в «Сервисах» не показывается: включается вместе со своей программой в списке ниже (zapret_apps.go)
}

var zapretPresets = []zPreset{
	{id: "discord", name: "Discord", hint: "Клиент и сайт, голосовые каналы и видео", exes: []string{"Discord.exe", "DiscordPTB.exe", "DiscordCanary.exe", "DiscordDevelopment.exe", "Discord Helper.exe", "DiscordHookHelper.exe", "DiscordHookHelper64.exe"},
		domains: []string{"discord.com", "discord.gg", "discord.media", "discordapp.com", "discordapp.net", "discordcdn.com", "discord.app", "discord.co", "discord.new", "discord.gift", "discord.gifts", "discord.store", "discord.status", "discordstatus.com", "discordsays.com", "dis.gd"},
		bundle:  regexp.MustCompile(`(?i)discord|^\^?dis\.gd$`), probes: []string{"https://discord.com", "https://gateway.discord.gg", "https://cdn.discordapp.com"}},
	{id: "youtube", name: "YouTube", hint: "В браузере и приложениях (отдельной программы нет — работает по доменам)", google: true,
		domains: []string{"youtube.com", "youtu.be", "ytimg.com", "googlevideo.com", "ggpht.com", "youtube-nocookie.com", "youtubei.googleapis.com", "youtubekids.com"},
		probes:  []string{"https://www.youtube.com", "https://i.ytimg.com", "https://redirector.googlevideo.com"}},
	{id: "telegram", name: "Telegram", hint: "Клиент и web.telegram.org. В самом Telegram прокси не нужен: оставьте «Отключить прокси»", exes: []string{"Telegram.exe", "AyuGram.exe", "Kotatogram.exe", "64Gram.exe"},
		domains: []string{"telegram.org", "t.me", "telegram.me", "telegram.dog", "telegra.ph", "telesco.pe", "tdesktop.com", "cdn-telegram.org", "tg.dev"},
		probes:  []string{"https://web.telegram.org", "https://telegram.org"},
		ips:     []string{"91.108.4.0/22", "91.108.8.0/22", "91.108.12.0/22", "91.108.16.0/22", "91.108.20.0/22", "91.108.56.0/22", "149.154.160.0/20", "185.76.151.0/24"}},
	{id: "roblox", name: "Roblox", hint: "Игра, лаунчер, Roblox Studio и сайт", hidden: true,
		exes:    []string{"RobloxPlayerBeta.exe", "RobloxPlayerLauncher.exe", "RobloxPlayerInstaller.exe", "RobloxStudioBeta.exe", "RobloxStudioLauncherBeta.exe", "RobloxStudioInstaller.exe", "RobloxCrashHandler.exe"},
		domains: []string{"roblox.com", "rbxcdn.com", "rbx.com", "robloxlabs.com"}, ips: []string{"128.116.0.0/17"}, // подсеть серверов игры — та же, что в наборе Roblox (logic/rulesets.json)
		probes: []string{"https://www.roblox.com", "https://setup.rbxcdn.com"}},
	{id: "spotify", name: "Spotify", hint: "Приложение и веб-плеер", exes: []string{"Spotify.exe", "SpotifyWebHelper.exe"}, domains: []string{"spotify.com", "scdn.co", "spotifycdn.com", "pscdn.co"},
		probes: []string{"https://open.spotify.com", "https://i.scdn.co"}},
}

// ---------- нормализация ----------

var reScheme = regexp.MustCompile(`^[a-z][a-z0-9+.-]*://`)
var reDomainOK = regexp.MustCompile(`^[a-z0-9_-]+(\.[a-z0-9_-]+)*$`)

func zNormDomain(s string) string {
	v := strings.ToLower(strings.TrimSpace(s))
	if v == "" || strings.HasPrefix(v, "#") {
		return ""
	}
	v = reScheme.ReplaceAllString(v, "")
	if i := strings.IndexAny(v, "/?#"); i >= 0 {
		v = v[:i]
	}
	v = regexp.MustCompile(`:\d+$`).ReplaceAllString(v, "")
	v = strings.TrimPrefix(strings.TrimPrefix(v, "*."), ".")
	exact := strings.HasPrefix(v, "^")
	v = strings.TrimPrefix(v, "^")
	if !reDomainOK.MatchString(v) || (!exact && !strings.Contains(v, ".")) {
		return ""
	}
	if exact {
		return "^" + v
	}
	return v
}

func zNormIP(s string) string {
	v := strings.ToLower(strings.TrimSpace(s))
	ip, bits, ok := strings.Cut(v, "/")
	p := net.ParseIP(ip)
	if p == nil {
		return ""
	}
	if ok {
		max := 128
		if p.To4() != nil {
			max = 32
		}
		n := 0
		if _, err := fmt.Sscan(bits, &n); err != nil || n > max || n < 0 || !regexp.MustCompile(`^\d{1,3}$`).MatchString(bits) {
			return ""
		}
	}
	return v
}

var reRange = regexp.MustCompile(`^([1-9]\d{0,4})(?:-([1-9]\d{0,4}))?$`)

func zValidRange(v any) string {
	s := regexp.MustCompile(`\s+`).ReplaceAllString(Str(v), "")
	if s == "" {
		return ""
	}
	for _, item := range strings.Split(s, ",") {
		m := reRange.FindStringSubmatch(item)
		if m == nil {
			return ""
		}
		a, b := Int(m[1]), Int(m[1])
		if m[2] != "" {
			b = Int(m[2])
		}
		if a > 65535 || b > 65535 || a > b {
			return ""
		}
	}
	return s
}

func zLines(v any) []string {
	if l, ok := v.(L); ok {
		return StrList(l)
	}
	return regexp.MustCompile(`[\s,;]+`).Split(Str(v), -1)
}

func zMap(list []string, f func(string) string) L {
	seen := map[string]bool{}
	out := L{}
	for _, x := range list {
		if y := f(x); y != "" && !seen[y] {
			seen[y] = true
			out = append(out, y)
		}
	}
	return out
}

func zPick(v any, allowed []string, def string) string {
	for _, a := range allowed {
		if Str(v) == a {
			return a
		}
	}
	return def
}

func normalizeZapret(raw M) M {
	if raw == nil {
		raw = M{}
	}
	presets := M{}
	src := Obj(raw["presets"])
	if src == nil {
		src = M{"discord": true}
	}
	for _, p := range zapretPresets {
		if v, ok := src[p.id]; ok {
			presets[p.id] = Truthy(v)
		}
	}
	seen := map[string]bool{}
	custom := L{}
	reID := regexp.MustCompile(`^[\w-]{1,40}$`)
	for i, c := range objs(raw["custom"]) {
		if i >= 400 {
			break
		}
		exe := exeBase(OrS(Str(c["exe"]), Str(c["path"])))
		if exe == "" {
			continue
		}
		id := Str(c["id"])
		if !reID.MatchString(id) {
			id = "c-" + strings.Trim(regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(exe), "-"), "-")
			if len(id) > 26 {
				id = id[:26]
			}
		}
		for seen[id] {
			id += "x"
		}
		seen[id] = true
		name := []rune(OrS(Str(c["name"]), strings.TrimSuffix(exe, ".exe")))
		if len(name) > 60 {
			name = name[:60]
		}
		x := M{"id": id, "name": string(name), "exe": exe, "path": Str(c["path"]), "domains": zMap(zLines(c["domains"]), zNormDomain), "enabled": c["enabled"] != false}
		if g := Str(c["group"]); g != "" { // строка списка, вместе с которой файл отметили
			x["group"] = g
		}
		if Truthy(c["manual"]) {
			x["manual"] = true
		}
		custom = append(custom, x)
	}
	learned := M{}
	for k, v := range Obj(raw["learned"]) {
		m := Obj(v)
		type kv struct {
			ip string
			t  float64
		}
		var items []kv
		for ip, t := range m {
			if net.ParseIP(ip) != nil {
				f, _ := Num(t)
				items = append(items, kv{ip, f})
			}
		}
		sort.Slice(items, func(i, j int) bool { return items[i].t > items[j].t })
		if len(items) > zMaxLearned {
			items = items[:zMaxLearned]
		}
		if len(items) > 0 {
			o := M{}
			for _, it := range items {
				o[it.ip] = it.t
			}
			learned[k] = o
		}
	}
	strat := Str(raw["strategy"])
	if strat == "" {
		strat = "general"
	}
	tcp := zValidRange(raw["tcpRange"])
	udp := zValidRange(raw["udpRange"])
	return M{
		"enabled": Truthy(raw["enabled"]), "strategy": strat, "engine": zPick(raw["engine"], []string{engineOwn, engineOld}, engineOwn),
		"scope": zPick(raw["scope"], []string{"apps", "all"}, "apps"), "ipset": zPick(raw["ipset"], []string{"none", "any", "loaded"}, "none"),
		"game":     zPick(raw["game"], []string{"off", "tcp", "udp", "all"}, "off"),
		"tcpRange": OrS(tcp, "1024-65535"), "udpRange": OrS(udp, "1024-65535"),
		"watch": Truthy(raw["watch"]), "learn": raw["learn"] != false, "bypassVpn": raw["bypassVpn"] != false,
		"tgws": raw["tgws"] != false, "tgwsCf": raw["tgwsCf"] != false, // Telegram через WebSocket и его запасной путь (tgws.go)
		"presets": presets, "custom": custom,
		"domains": zMap(zLines(raw["domains"]), zNormDomain), "ips": zMap(zLines(raw["ips"]), zNormIP), "exclude": zMap(zLines(raw["exclude"]), zNormDomain),
		"dir": strings.TrimSpace(Str(raw["dir"])), "learned": learned,
		"auto": raw["auto"] != false, "nets": zNets(raw["nets"]), "wins": zWins(raw["wins"]),
	}
}

// ---------- разбор .bat ----------

func zJoinCont(text string) string {
	t := strings.ReplaceAll(text, "\r", "")
	return regexp.MustCompile(`\^[ \t]*\n`).ReplaceAllString(t, " ")
}

func zTokenize(str string) []string {
	var out []string
	var cur strings.Builder
	q, has := false, false
	for _, ch := range str {
		if ch == '"' {
			q, has = !q, true
			continue
		}
		if !q && (ch == ' ' || ch == '\t' || ch == '\n') {
			if has || cur.Len() > 0 {
				out = append(out, cur.String())
			}
			cur.Reset()
			has = false
			continue
		}
		cur.WriteRune(ch)
		has = true
	}
	if has || cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

var reStart = regexp.MustCompile(`(?i)^\s*start\b`)
var reWinws = regexp.MustCompile(`(?i)winws2?\.exe"?\s+(.*)$`)

func zParseBat(text string) ([]string, error) {
	// в сборках 2.x между строками запуска бывают пустые строки: без них ^-переносы
	// склеиваются в одну команду, и аргументы не теряются
	t := strings.ReplaceAll(text, "\r", "")
	var lines []string
	for _, l := range strings.Split(t, "\n") {
		if strings.TrimSpace(l) != "" {
			lines = append(lines, l)
		}
	}
	for _, line := range strings.Split(zJoinCont(strings.Join(lines, "\n")), "\n") {
		if !reStart.MatchString(line) {
			continue
		}
		if m := reWinws.FindStringSubmatch(line); m != nil {
			return zTokenize(m[1]), nil
		}
	}
	return nil, errors.New("В .bat не найдена строка запуска winws.exe/winws2.exe")
}

var reVar = regexp.MustCompile(`%([A-Za-z_~0-9]+)%`)

func zExpand(tokens []string, vars map[string]string) ([]string, error) {
	out := make([]string, len(tokens))
	for i, t := range tokens {
		v := regexp.MustCompile(`\^(.)`).ReplaceAllString(t, "$1")
		v = reVar.ReplaceAllStringFunc(v, func(all string) string {
			if x, ok := vars[all[1:len(all)-1]]; ok {
				return x
			}
			return all
		})
		if m := reVar.FindString(v); m != "" {
			return nil, fmt.Errorf("Неизвестная переменная в .bat: %s", m)
		}
		out[i] = v
	}
	return out, nil
}

func zGameRanges(cfg M) (tcp, udp, anyR string) {
	g := Str(cfg["game"])
	tcp, udp = "12", "12"
	if g == "tcp" || g == "all" {
		tcp = OrS(zValidRange(cfg["tcpRange"]), "1024-65535")
	}
	if g == "udp" || g == "all" {
		udp = OrS(zValidRange(cfg["udpRange"]), "1024-65535")
	}
	if g == "udp" {
		return tcp, udp, udp
	}
	return tcp, udp, tcp
}

func zStrategies(dir string) L {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return L{}
	}
	var ids []string
	re := regexp.MustCompile(`(?i)^general.*\.bat$`)
	for _, e := range entries {
		if re.MatchString(e.Name()) {
			ids = append(ids, strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))
		}
	}
	sort.Slice(ids, func(i, j int) bool { return natLess(ids[i], ids[j]) })
	out := L{}
	for _, id := range ids {
		label := id
		if id == "general" {
			label = "general (основная)"
		}
		out = append(out, M{"id": id, "label": label})
	}
	return zNameStrategies(dir, out)
}

// natLess — сравнение с числами по значению (ALT2 < ALT10), как localeCompare({numeric:true}).
func natLess(a, b string) bool {
	re := regexp.MustCompile(`\d+|\D+`)
	x, y := re.FindAllString(strings.ToLower(a), -1), re.FindAllString(strings.ToLower(b), -1)
	for i := 0; i < len(x) && i < len(y); i++ {
		if x[i] == y[i] {
			continue
		}
		if x[i][0] >= '0' && x[i][0] <= '9' && y[i][0] >= '0' && y[i][0] <= '9' {
			return Int(x[i]) < Int(y[i])
		}
		return x[i] < y[i]
	}
	return len(x) < len(y)
}

type zPlan struct {
	exe, cwd string
	args     []string
}

func zBuildPlan(bundleDir, listsDir string, cfg M, strategyID string) (*zPlan, error) {
	found := false
	for _, s := range objs(zStrategies(bundleDir)) {
		if Str(s["id"]) == strategyID {
			found = true
		}
	}
	if !found {
		return nil, fmt.Errorf("Стратегия «%s» не найдена", strategyID)
	}
	bin := filepath.Join(bundleDir, "bin")
	text, err := os.ReadFile(filepath.Join(bundleDir, strategyID+".bat"))
	if err != nil {
		return nil, err
	}
	toks, err := zParseBat(string(text))
	if err != nil {
		return nil, err
	}
	tcp, udp, anyR := zGameRanges(cfg)
	sep := string(filepath.Separator)
	// сборки 2.x используют winws2 и дополнительные параметры YouTube WS из service.bat;
	// подставляем их значениями по умолчанию (ws-disorder), чтобы не запускать service.bat
	const wsOptsMark, wsProfMark = "\x00youtube-ws-options\x00", "\x00youtube-ws-profile\x00"
	wsOpts, wsProf := zYoutubeWS(bundleDir)
	vars := map[string]string{
		"BIN": bin + sep, "LISTS": listsDir + sep, "LUA": filepath.Join(bundleDir, "lua") + sep,
		"~dp0": bundleDir + sep, "GameFilterTCP": tcp, "GameFilterUDP": udp, "GameFilter": anyR,
		"YoutubeWSOptions": wsOptsMark, "YoutubeWSProfile": wsProfMark,
	}
	tokens, err := zExpand(toks, vars)
	if err != nil {
		return nil, err
	}
	var args []string
	for _, a := range tokens {
		switch a {
		case wsOptsMark:
			args = append(args, zTokenize(wsOpts)...)
		case wsProfMark:
			args = append(args, zTokenize(wsProf)...)
		default:
			if a != "" {
				args = append(args, a)
			}
		}
	}
	exe := filepath.Join(bin, "winws.exe")
	if exists(filepath.Join(bin, "winws2.exe")) {
		exe = filepath.Join(bin, "winws2.exe")
	}
	return &zPlan{exe: exe, args: args, cwd: bin}, nil
}

// zYoutubeWS — параметры YouTube WS по умолчанию из service.bat (режим ws-disorder).
func zYoutubeWS(bundleDir string) (opts, profile string) {
	lua := filepath.Join(bundleDir, "lua")
	opts = fmt.Sprintf(`--wf-tcp-empty=1 --ipcache-hostname=1 --lua-init=@"%s" --lua-init=@"%s"`,
		filepath.Join(lua, "wssize-compensate.lua"), filepath.Join(lua, "wssize-retry.lua"))
	profile = `--name=GooglevideoWS --filter-tcp=443 --hostlist-domains=googlevideo.com --payload=all --in-range=-s1 --lua-desync=wssize_first_retry --lua-desync=wssize_compensate --in-range=x --lua-desync=wssize:wsize=1:scale=1 --payload=tls_client_hello --lua-desync=multidisorder:pos=1,midsld-1:ip_id=zero --new`
	return
}

// ---------- сборка и списки ----------

func zIsBundle(dir string) bool {
	return exists(filepath.Join(dir, "bin", "winws.exe")) || exists(filepath.Join(dir, "bin", "winws2.exe"))
}

func zFindBundle(dir string) string {
	if dir == "" {
		return ""
	}
	if zIsBundle(dir) {
		return dir
	}
	entries, _ := os.ReadDir(dir) // архив релиза распаковывается с одной вложенной папкой
	for _, e := range entries {
		if e.IsDir() && zIsBundle(filepath.Join(dir, e.Name())) {
			return filepath.Join(dir, e.Name())
		}
	}
	return ""
}

func zBundleVersion(dir string) any {
	b, err := os.ReadFile(filepath.Join(dir, "service.bat"))
	if err != nil {
		return nil
	}
	if m := regexp.MustCompile(`LOCAL_VERSION=([\w.\-]+)`).FindStringSubmatch(string(b)); m != nil {
		return m[1]
	}
	return nil
}

func zReadLines(file string) []string {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, l := range strings.Split(strings.ReplaceAll(string(b), "\r", ""), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") || strings.HasPrefix(l, ";") || seen[l] {
			continue
		}
		seen[l] = true
		out = append(out, l)
	}
	return out
}

type zBundleLists struct{ general, google, exclude, ipsetExclude, ipsetLoaded []string }

func zLoadBundleLists(dir string) zBundleLists {
	L := filepath.Join(dir, "lists")
	all := zReadLines(filepath.Join(L, "ipset-all.txt"))
	backup := zReadLines(filepath.Join(L, "ipset-all.txt.backup"))
	loaded := backup
	if len(loaded) == 0 {
		for _, x := range all {
			if x != zDummyIP {
				loaded = append(loaded, x)
			}
		}
	}
	return zBundleLists{general: zReadLines(filepath.Join(L, "list-general.txt")), google: zReadLines(filepath.Join(L, "list-google.txt")),
		exclude: zReadLines(filepath.Join(L, "list-exclude.txt")), ipsetExclude: zReadLines(filepath.Join(L, "ipset-exclude.txt")), ipsetLoaded: loaded}
}

type zApp struct {
	key, name          string
	exes, domains, ips []string
	google, preset     bool
	probes             []string
}

func zActiveApps(cfg M, bl zBundleLists) []zApp {
	var out []zApp
	pre := Obj(cfg["presets"])
	vpnSets, vpnExes := StrList(cfg["vpnSets"]), StrList(cfg["vpnExes"])
	for _, p := range zapretPresets {
		if !Truthy(pre[p.id]) || slices.Contains(vpnSets, p.id) {
			continue
		}
		d := append([]string{}, p.domains...)
		if p.bundle != nil {
			for _, x := range bl.general {
				if p.bundle.MatchString(x) {
					d = append(d, x)
				}
			}
		}
		if p.google {
			d = append(d, bl.google...)
		}
		for i := range d {
			d[i] = strings.ToLower(d[i])
		}
		out = append(out, zApp{key: p.id, name: p.name, exes: p.exes, domains: uniqStr(d), ips: p.ips, google: p.google, preset: true, probes: p.probes})
	}
	for _, c := range objs(cfg["custom"]) {
		if c["enabled"] == false || zPastZapret(Str(c["exe"])) || slices.Contains(vpnExes, strings.ToLower(Str(c["exe"]))) {
			continue
		}
		out = append(out, zApp{key: Str(c["id"]), name: Str(c["name"]), exes: []string{Str(c["exe"])}, domains: StrList(c["domains"])})
	}
	return out
}

// zPastZapret — программа отмечена в Zapret, но он её пакеты не меняет никогда: античит и игра с ним. По какому пути они идут,
// решают обычные правила маршрутизации.
func zPastZapret(exe string) bool { return IsAntiCheat(exe) || IsAntiCheatGame(exe) }

// zExcluded — адреса, которых Zapret не касается, даже если ими пользуется и выбранная программа: всё, что запомнено у
// античитов, и собственные сети игр. Адрес, который человек вписал в список сам, остаётся в обходе.
func zExcluded(cfg M) []string {
	var out []string
	learned := func(key string) {
		for ip := range Obj(Path(cfg, "learned", key)) {
			out = append(out, ip)
		}
	}
	learned(zAntiCheat)
	for _, c := range objs(cfg["custom"]) { // запомнено до того, как античиты перестали попадать в обход
		if IsAntiCheat(Str(c["exe"])) {
			learned(Str(c["id"]))
		}
	}
	out = append(out, AntiCheatNets()...)
	own := StrList(cfg["ips"])
	out = slices.DeleteFunc(uniqStr(out), func(ip string) bool { return slices.Contains(own, ip) })
	sort.Strings(out)
	return out
}

func zWriteLists(outDir string, cfg M, apps []zApp, bl zBundleLists) (domains, google, ips int, notes []string) {
	_ = os.MkdirAll(outDir, 0o755)
	var appDomains, googleDomains, appIPs []string
	for _, a := range apps {
		if a.google {
			googleDomains = append(googleDomains, a.domains...)
		} else {
			appDomains = append(appDomains, a.domains...)
		}
		appIPs = append(appIPs, a.ips...)
		for ip := range Obj(Path(cfg, "learned", a.key)) {
			appIPs = append(appIPs, ip)
		}
	}
	excluded := zExcluded(cfg)
	appIPs = slices.DeleteFunc(uniqStr(append(appIPs, StrList(cfg["ips"])...)), func(ip string) bool { return slices.Contains(excluded, ip) })
	appDomains, googleDomains = uniqStr(appDomains), uniqStr(googleDomains)
	userDomains := StrList(cfg["domains"])
	include := map[string]bool{}
	for _, d := range append(append(append([]string{}, appDomains...), googleDomains...), userDomains...) {
		include[strings.TrimPrefix(d, "^")] = true
	}
	keepEx := func(list []string) []string {
		var out []string
		for _, d := range list {
			if !include[strings.TrimPrefix(d, "^")] {
				out = append(out, d)
			}
		}
		return out
	}
	var general, gl, ipsetAll []string
	if Str(cfg["scope"]) == "all" {
		general = uniqStr(append(append(append([]string{}, bl.general...), appDomains...), googleDomains...))
		gl = uniqStr(append(append([]string{}, bl.google...), googleDomains...))
		switch Str(cfg["ipset"]) {
		case "any":
			ipsetAll = []string{}
		case "loaded":
			if len(bl.ipsetLoaded) > 0 {
				ipsetAll = uniqStr(append(append([]string{}, bl.ipsetLoaded...), appIPs...))
			} else {
				ipsetAll = appIPs
				notes = append(notes, "Полный список IP (ipset-all.txt.backup) не найден, использую только свои адреса.")
			}
		default:
			ipsetAll = appIPs
		}
	} else {
		general = uniqStr(append(append([]string{}, appDomains...), googleDomains...))
		gl = googleDomains
		ipsetAll = appIPs
	}
	if ipsetAll != nil && len(ipsetAll) == 0 && Str(cfg["ipset"]) != "any" {
		ipsetAll = []string{zDummyIP}
	}
	head := "# Создано UniConnect, правки перезаписываются\n"
	write := func(name string, lines []string, dummy string, header bool) {
		body := lines
		if len(body) == 0 && dummy != "" {
			body = []string{dummy}
		}
		text := ""
		if header {
			text = head
		}
		if len(body) > 0 {
			text += strings.Join(body, "\n") + "\n"
		}
		f := filepath.Join(outDir, name)
		if os.WriteFile(f+".tmp", []byte(text), 0o644) == nil {
			_ = os.Rename(f+".tmp", f)
		}
	}
	write("list-general.txt", general, zDummyDomain, true)
	write("list-general-user.txt", userDomains, zDummyDomain, true)
	write("list-google.txt", gl, zDummyDomain, true)
	write("list-exclude.txt", keepEx(bl.exclude), zDummyDomain, true)
	write("list-exclude-user.txt", keepEx(StrList(cfg["exclude"])), zDummyDomain, true)
	write("ipset-all.txt", ipsetAll, "", len(ipsetAll) > 0) // «any»: пустой файл — фильтр по IP выключен
	write("ipset-exclude.txt", bl.ipsetExclude, zDummyIP, true)
	write("ipset-exclude-user.txt", excluded, zDummyIP, true)
	return len(general) + len(userDomains), len(gl), len(ipsetAll), notes
}

// ---------- проверка доступности (подбор стратегии) ----------

type zTarget struct {
	name, url string
	cat       string // "discord", "youtube" или "" — для умного подбора по категориям
}

// zCatOf — категория адреса по имени хоста: голос/сайт Discord или видео YouTube.
func zCatOf(u string) string {
	h := strings.ToLower(hostOf(u))
	switch {
	case strings.Contains(h, "discord") || h == "dis.gd":
		return "discord"
	case strings.Contains(h, "youtube") || strings.Contains(h, "youtu.be") || strings.Contains(h, "ytimg") ||
		strings.Contains(h, "googlevideo") || strings.Contains(h, "ggpht"):
		return "youtube"
	}
	return ""
}

func zLoadTargets(dir string) []zTarget {
	var out []zTarget
	b, _ := os.ReadFile(filepath.Join(dir, "utils", "targets.txt"))
	re := regexp.MustCompile(`^\s*(\w+)\s*=\s*"(https://[^"]+)"`)
	for _, l := range strings.Split(strings.ReplaceAll(string(b), "\r", ""), "\n") {
		if m := re.FindStringSubmatch(l); m != nil {
			out = append(out, zTarget{name: m[1], url: m[2], cat: zCatOf(m[2])})
		}
	}
	if len(out) > 16 {
		out = out[:16]
	}
	if len(out) > 0 {
		return out
	}
	for _, u := range []string{"https://discord.com", "https://gateway.discord.gg", "https://cdn.discordapp.com", "https://www.youtube.com", "https://i.ytimg.com", "https://redirector.googlevideo.com"} {
		out = append(out, zTarget{name: hostOf(u), url: u, cat: zCatOf(u)})
	}
	return out
}

func zProbe(u string, timeout time.Duration) bool {
	tr := &http.Transport{Proxy: nil, DisableKeepAlives: true, TLSClientConfig: &tls.Config{}}
	defer tr.CloseIdleConnections()
	req, err := http.NewRequest("HEAD", u, nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	res, err := (&http.Client{Transport: tr, Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
	if err != nil {
		return false
	}
	res.Body.Close()
	return true
}

// ---------- управление winws ----------

type Zapret struct {
	b       *Backend
	mu      sync.Mutex
	cmd     *exec.Cmd
	stopped chan struct{}
	stop_   bool
	tail    []string
	status  M
	ticker  *time.Ticker
	ticking bool
	idle    time.Time
	failed  time.Time
	cancel  bool
	bundle  M
	live    map[string]bool // какие из выбранных программ сейчас запущены (имена в нижнем регистре)
	// автоподбор: таймер, сеть, на которой проверяли, и когда
	autoTimer *time.Timer
	netKey    string
	netAt     time.Time
	waitsGame bool // подбор отложен до закрытия игры, об этом уже сказано в журнале
	// собственный модуль (zapret_own.go)
	solo    *zSolo
	own     M         // последний ответ модуля
	asleep  bool      // «только пока программа открыта», и она закрыта
	asking  bool      // уже назначен следующий вопрос модулю
	applied time.Time // когда основное ядро просили подхватить модуль
}

func newZapret(b *Backend) *Zapret {
	return &Zapret{b: b, status: M{"running": false, "starting": false, "ready": false, "pid": nil, "strategy": nil, "since": nil, "error": nil, "testing": nil, "lists": nil},
		bundle: M{"dir": nil, "version": nil, "strategies": L{}}}
}

func (z *Zapret) cfg() M {
	z.b.mu.Lock()
	defer z.b.mu.Unlock()
	cfg := CopyM(z.b.state["zapret"])
	sets, exes := z.b.onVPN()
	cfg["vpnSets"], cfg["vpnExes"] = ToL(sets), ToL(exes)
	return cfg
}

// под mu: onVPN — какие наборы и программы человек сам отправил через VPN. Обход блокировок им не нужен, и пакеты их серверов Zapret не
// трогает. YouTube и Telegram сюда не входят: первым Zapret занимается по отдельному выбору, второму нужен WebSocket.
func (b *Backend) onVPN() (sets, exes []string) {
	set := b.settings()
	off := StrList(set["routesOff"])
	past := func(to string) bool { return to == "" || to == "direct" || to == "block" || to == "zapret" }
	chosen := M{}
	for id, to := range Obj(set["serviceSets"]) {
		if !past(Str(to)) && !slices.Contains(off, "set:"+id) && id != "youtube" && id != "telegram" {
			sets = append(sets, id)
			chosen[id] = "proxy"
		}
	}
	for _, s := range AllSets(chosen, Obj(set["setExtras"])) {
		for _, e := range StrList(s["apps"]) {
			exes = append(exes, strings.ToLower(e))
		}
	}
	for _, a := range objs(b.state["apps"]) {
		e := strings.ToLower(Str(a["exe"]))
		switch m := Str(a["mode"]); {
		case slices.Contains(off, "app:"+e):
		case m == "vpn" || m == "proxy":
			exes = append(exes, e)
		case m == "direct": // свой режим программы важнее набора
			exes = slices.DeleteFunc(exes, func(x string) bool { return x == e })
		}
	}
	sort.Strings(sets)
	sort.Strings(exes)
	return slices.Compact(sets), slices.Compact(exes)
}

// served — чем Zapret сейчас занимается: одной строкой, чтобы заметить перемену.
func (z *Zapret) served() string {
	cfg := z.cfg()
	if !Truthy(cfg["enabled"]) {
		return ""
	}
	var keys []string
	for _, a := range zActiveApps(cfg, zBundleLists{}) {
		keys = append(keys, a.key)
	}
	return strings.Join(keys, "|")
}

// inGame — сейчас идёт игра. Если слежение за играми выключено в настройках, проверяем сами.
func (b *Backend) inGame() bool {
	if b.GameMode() {
		return true
	}
	b.mu.Lock()
	unwatched := Path(b.settings(), "gameMode") == false
	b.mu.Unlock()
	return unwatched && IsGameRunning()
}

func (z *Zapret) listsDir() string { return filepath.Join(z.b.DataDir, "zapret", "lists") }

func (z *Zapret) set(patch M) {
	z.mu.Lock()
	for k, v := range patch {
		z.status[k] = v
	}
	z.mu.Unlock()
	z.b.pushZapret()
}

func (z *Zapret) Status() M { z.mu.Lock(); defer z.mu.Unlock(); return CopyM(z.status) }

func (z *Zapret) resolveBundle() string {
	for _, c := range []string{Str(z.cfg()["dir"]), filepath.Join(z.b.DataDir, "zapret-bundle"), filepath.Join(z.b.RootDir, "zapret")} {
		if d := zFindBundle(c); d != "" {
			return d
		}
	}
	return ""
}

func (z *Zapret) Info() M {
	dir := z.resolveBundle()
	info := M{"dir": nil, "version": nil, "strategies": L{}, "driver": z.driverDir() != ""}
	if dir != "" {
		info = M{"dir": dir, "version": zBundleVersion(dir), "strategies": zStrategies(dir), "driver": info["driver"]}
	}
	z.mu.Lock()
	z.bundle = info
	z.mu.Unlock()
	return info
}

func (z *Zapret) pushTail(line string) {
	line = strings.TrimSpace(regexp.MustCompile(`[\x00-\x08\x0b-\x1f]`).ReplaceAllString(line, ""))
	if line == "" {
		return
	}
	z.mu.Lock()
	z.tail = append(z.tail, line)
	if len(z.tail) > 120 {
		z.tail = z.tail[1:]
	}
	z.mu.Unlock()
	if regexp.MustCompile(`(?i)error|fail|cannot|denied|conflict|ошиб`).MatchString(line) {
		z.b.Log("[zapret] " + line)
	}
}

func (z *Zapret) Tail(n int) L {
	z.mu.Lock()
	defer z.mu.Unlock()
	t := z.tail
	if len(t) > n {
		t = t[len(t)-n:]
	}
	return ToL(append([]string{}, t...))
}

func (z *Zapret) Describe() (string, error) {
	dir := z.resolveBundle()
	if dir == "" {
		return "", errors.New("Сборка zapret не найдена")
	}
	cfg := z.cfg()
	p, err := zBuildPlan(dir, z.listsDir(), cfg, Str(cfg["strategy"]))
	if err != nil {
		return "", err
	}
	parts := []string{p.exe}
	for _, a := range p.args {
		if strings.ContainsAny(a, " \t") {
			a = `"` + a + `"`
		}
		parts = append(parts, a)
	}
	return strings.Join(parts, " "), nil
}

func (z *Zapret) refreshLists(cfg M) {
	if cfg == nil {
		cfg = z.cfg()
	}
	dir := z.resolveBundle()
	if dir == "" || zOwnEngine(cfg) {
		return
	}
	bl := zLoadBundleLists(dir)
	d, _, ips, notes := zWriteLists(z.listsDir(), cfg, zActiveApps(cfg, bl), bl)
	for _, n := range notes {
		z.b.Log("Zapret: " + n)
	}
	z.mu.Lock()
	z.status["lists"] = M{"domains": d, "ips": ips}
	z.mu.Unlock()
}

// DirectSet — что пускать мимо VPN, чтобы Zapret мог работать (иначе трафик уйдёт в туннель).
func (z *Zapret) DirectSet() (exes, domains, ips []string) {
	cfg := z.cfg()
	if !Truthy(cfg["bypassVpn"]) || !(Truthy(cfg["enabled"]) || Truthy(z.Status()["running"])) {
		return nil, nil, nil
	}
	var bl zBundleLists
	if dir := z.resolveBundle(); dir != "" && !zOwnEngine(cfg) {
		bl = zLoadBundleLists(dir)
	}
	for _, a := range zActiveApps(cfg, bl) {
		exes = append(exes, a.exes...)
		for _, d := range a.domains {
			domains = append(domains, strings.TrimPrefix(d, "^"))
		}
		ips = append(ips, a.ips...)
	}
	for _, d := range StrList(cfg["domains"]) {
		domains = append(domains, strings.TrimPrefix(d, "^"))
	}
	ips = append(ips, StrList(cfg["ips"])...)
	return uniqStr(exes), uniqStr(domains), uniqStr(ips)
}

// killStray — убрать свой winws, оставшийся от прошлого запуска. Чужой (отдельно установленный Zapret) не закрываем:
// два обхода на одном драйвере мешают друг другу, поэтому объясняем, что мешает, и даём решить человеку.
func (z *Zapret) killStray() error {
	for pid, path := range processPaths("winws.exe", "winws2.exe") {
		if !z.ownPath(path) {
			return fmt.Errorf("Уже работает другой Zapret (%s, процесс %d). Два обхода мешают друг другу: закройте его или удалите его службу и включите Zapret снова.", OrS(path, "путь неизвестен"), pid)
		}
		_, _ = runQuiet("taskkill", "/PID", fmt.Sprint(pid), "/F")
		z.b.Log("Zapret: закрыт свой winws, оставшийся от прошлого запуска.")
		time.Sleep(400 * time.Millisecond)
	}
	return nil
}

// ownPath — файл лежит в папке программы, её данных или в сборке, указанной в настройках.
func (z *Zapret) ownPath(path string) bool {
	return pathInside(path, z.b.RootDir, z.b.DataDir, Str(z.cfg()["dir"]))
}

func pathInside(path string, dirs ...string) bool {
	if path == "" {
		return false
	}
	p := strings.ToLower(filepath.Clean(path))
	for _, d := range dirs {
		if d == "" {
			continue
		}
		if a, err := filepath.Abs(d); err == nil && strings.HasPrefix(p, strings.TrimRight(strings.ToLower(a), `\/`)+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// zMissing — каких файлов драйвера не хватает в сборке («» — всё на месте).
func zMissing(exe string) string {
	bin := filepath.Dir(exe)
	for _, f := range []string{"WinDivert.dll", "WinDivert64.sys"} {
		if !exists(filepath.Join(bin, f)) {
			return f
		}
	}
	if strings.EqualFold(filepath.Base(exe), "winws2.exe") && !exists(filepath.Join(bin, "cygwin1.dll")) {
		return "cygwin1.dll"
	}
	return ""
}

func (z *Zapret) Start(strategy string, override M) error {
	if zOwnEngine(z.cfg()) {
		z.mu.Lock()
		z.failed = time.Time{}
		z.mu.Unlock()
		z.tick()
		if e := Str(z.Status()["error"]); e != "" {
			return errors.New(e)
		}
		return nil
	}
	z.Stop(true)
	z.set(M{"starting": true, "error": nil, "ready": false})
	err := z.start(strategy, override)
	if err != nil {
		z.mu.Lock()
		z.failed = time.Now()
		z.mu.Unlock()
		z.set(M{"running": false, "starting": false, "ready": false, "pid": nil, "error": err.Error()})
	}
	return err
}

func (z *Zapret) start(strategy string, override M) error {
	if !isWindows {
		return errors.New("Zapret (winws + WinDivert) работает только в Windows.")
	}
	if a := nativeArch(); a != "amd64" {
		return fmt.Errorf("Zapret не поддерживает эту архитектуру Windows (%s): драйвер WinDivert в сборке есть только для 64-битных процессоров Intel и AMD.", a)
	}
	if !isAdmin() {
		return errors.New("Zapret нужны права администратора: запустите UniConnect.exe от имени администратора.")
	}
	dir := z.resolveBundle()
	if dir == "" {
		return errors.New("Не найдена папка zapret (в ней должен быть bin\\winws.exe или bin\\winws2.exe). Нажмите «Скачать сборку» на вкладке Zapret или укажите путь в её настройках.")
	}
	cfg := Merge(z.cfg(), override)
	list := objs(zStrategies(dir))
	if len(list) == 0 {
		return errors.New("В папке zapret нет файлов general*.bat.")
	}
	want := OrS(strategy, z.autoStrategy(cfg))
	st := Str(list[0]["id"])
	for _, s := range list {
		if Str(s["id"]) == want {
			st = want
		}
	}
	note := any(nil)
	if st != want {
		note = fmt.Sprintf("Стратегии «%s» нет в этой сборке, работает «%s».", want, st)
		z.b.Log("Zapret: " + Str(note))
	}
	if err := z.killStray(); err != nil {
		return err
	}
	z.refreshLists(cfg)
	plan, err := zBuildPlan(dir, z.listsDir(), cfg, st)
	if err != nil {
		return err
	}
	if !exists(plan.exe) {
		return errors.New("Нет файла bin\\winws.exe или bin\\winws2.exe. Антивирус мог его удалить: добавьте папку zapret в исключения и распакуйте сборку заново.")
	}
	if f := zMissing(plan.exe); f != "" {
		return fmt.Errorf("В сборке Zapret нет файла bin\\%s, без него обход не запустится. Обычно его удаляет антивирус: добавьте папку zapret в исключения и скачайте сборку заново.", f)
	}
	cmd := exec.Command(plan.exe, plan.args...)
	cmd.Dir = plan.cwd
	hideWindow(cmd)
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	z.mu.Lock()
	z.tail = nil
	z.stop_ = false
	z.mu.Unlock()
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%s не найден или заблокирован антивирусом: %v", filepath.Base(plan.exe), err)
	}
	done := make(chan struct{})
	z.mu.Lock()
	z.cmd, z.stopped = cmd, done
	z.mu.Unlock()
	go func() {
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			z.pushTail(sc.Text())
		}
	}()
	go func() {
		_ = cmd.Wait()
		pw.Close()
		close(done)
		z.mu.Lock()
		mine, stopping := z.cmd == cmd, z.stop_
		if mine {
			z.cmd = nil
		}
		z.mu.Unlock()
		if !mine || stopping {
			return
		}
		code := cmd.ProcessState.ExitCode()
		tail := strings.Join(StrList(z.Tail(4)), "\n")
		msg := fmt.Sprintf("%s неожиданно остановился (код %d).", filepath.Base(plan.exe), code)
		if tail != "" {
			msg += "\n" + tail
		}
		z.b.Log("Zapret: " + msg)
		z.mu.Lock()
		z.failed = time.Now()
		z.mu.Unlock()
		z.set(M{"running": false, "starting": false, "ready": false, "pid": nil, "error": msg})
	}()
	select {
	case <-done:
		tail := strings.Join(StrList(z.Tail(6)), "\n")
		return fmt.Errorf("%s остановился сразу после запуска (код %d).\n%s\nЧастые причины: нет прав администратора, антивирус блокирует WinDivert64.sys, запущен другой обход (GoodbyeDPI, Killer Network Service).", filepath.Base(plan.exe), cmd.ProcessState.ExitCode(), tail)
	case <-time.After(2200 * time.Millisecond):
	}
	scope := "только выбранные приложения"
	if Str(cfg["scope"]) == "all" {
		scope = "стандартные списки"
	}
	game := ""
	if g := Str(cfg["game"]); g != "off" {
		game = ", игровой фильтр " + strings.ToUpper(g)
	}
	z.b.Log(fmt.Sprintf("Zapret запущен: стратегия «%s», %s%s.", st, scope, game))
	z.mu.Lock()
	z.failed = time.Time{}
	z.mu.Unlock()
	z.set(M{"running": true, "starting": false, "ready": true, "pid": cmd.Process.Pid, "strategy": st, "since": time.Now().UnixMilli(), "error": nil, "note": note})
	return nil
}

func (z *Zapret) Stop(quiet bool) {
	z.mu.Lock()
	cmd, done := z.cmd, z.stopped
	z.stop_ = true
	z.cmd = nil
	z.mu.Unlock()
	if cmd != nil {
		if isWindows {
			_, _ = runQuiet("taskkill", "/PID", fmt.Sprint(cmd.Process.Pid), "/T", "/F")
		} else {
			_ = cmd.Process.Kill()
		}
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
		if isWindows && len(processPaths("winws.exe", "winws2.exe", "goodbyedpi.exe")) == 0 {
			_, _ = runQuiet("sc", "stop", "WinDivert") // отпускаем драйвер, если он больше никому не нужен
		}
		if !quiet {
			z.b.Log("Zapret остановлен.")
		}
	}
	if z.stopSolo() && !quiet {
		z.b.Log("Zapret выключен.")
	}
	z.setOwn(nil)
	z.set(M{"running": false, "starting": false, "ready": false, "pid": nil, "since": nil})
}

func (z *Zapret) running() bool {
	own := zOwnEngine(z.cfg())
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.cmd != nil || own && Truthy(z.status["running"])
}

// Драйвер WinDivert ещё выгружается после прошлого winws (так бывает сразу после обновления программы): это проходит
// само, поэтому такой запуск повторяем через минуту, а не ждём, пока пользователь переключит Zapret вручную.
var reDriverBusy = regexp.MustCompile(`(?i)windivert: error opening filter:.*(service cannot be started|marked for deletion|не может быть запущена|отмечена для удаления)`)

// SyncWatch — запуск и слежение за приложениями раз в 5 секунд, пока Zapret включён.
func (z *Zapret) SyncWatch() {
	z.mu.Lock()
	if z.ticker != nil {
		z.ticker.Stop()
		z.ticker = nil
	}
	z.mu.Unlock()
	if !Truthy(z.cfg()["enabled"]) {
		return
	}
	t := time.NewTicker(5 * time.Second)
	z.mu.Lock()
	z.ticker = t
	z.mu.Unlock()
	go func() {
		for range t.C {
			z.b.safe(z.tick)
		}
	}()
	z.b.safe(z.tick) // первая проверка сразу: включение сразу показывает ошибку запуска
}

func (z *Zapret) tick() {
	z.mu.Lock()
	if z.ticking || z.status["testing"] != nil || Truthy(z.status["starting"]) {
		z.mu.Unlock()
		return
	}
	z.ticking = true
	failed := z.failed
	errored := z.status["error"] != nil && !reDriverBusy.MatchString(Str(z.status["error"]))
	z.mu.Unlock()
	defer func() { z.mu.Lock(); z.ticking = false; z.mu.Unlock() }()
	cfg := z.cfg()
	if !Truthy(cfg["enabled"]) {
		return
	}
	apps := zActiveApps(cfg, zBundleLists{})
	running := map[string]bool{}
	for _, n := range runningProcesses() {
		running[strings.ToLower(n)] = true
	}
	// отмечены только игры, которые идут мимо Zapret: «по требованию» его запускать незачем
	past := len(apps)+len(StrList(cfg["domains"]))+len(StrList(cfg["ips"])) == 0 && slices.ContainsFunc(objs(cfg["custom"]), func(c M) bool { return c["enabled"] != false && zPastZapret(Str(c["exe"])) })
	active, allHaveExe := false, len(apps) > 0 || past
	live := map[string]bool{}
	for _, a := range apps {
		if len(a.exes) == 0 {
			allHaveExe = false
		}
		for _, e := range a.exes {
			if running[strings.ToLower(e)] {
				active = true
				live[strings.ToLower(e)] = true
			}
		}
	}
	z.mu.Lock()
	changed := !maps.Equal(z.live, live)
	z.live = live
	z.mu.Unlock()
	if changed {
		z.b.pushZapret()
	}
	if zOwnEngine(cfg) {
		if z.old() { // движок только что сменили
			z.Stop(true)
		}
		z.tickOwn(cfg, active, allHaveExe)
		return
	}
	if z.stopSolo() || z.b.ownInCore() {
		z.setOwn(nil)
	}
	retryOK := failed.IsZero() || time.Since(failed) > time.Minute
	if Truthy(cfg["watch"]) && allHaveExe { // «по требованию»: только пока запущено выбранное приложение
		if active {
			z.mu.Lock()
			z.idle = time.Time{}
			z.mu.Unlock()
			if !z.running() && retryOK {
				z.b.Log("Zapret: запущено выбранное приложение, включаю обход.")
				_ = z.Start("", nil)
			}
		} else if z.running() {
			z.mu.Lock()
			if z.idle.IsZero() {
				z.idle = time.Now()
			}
			idle := time.Since(z.idle) > zIdle
			if idle {
				z.idle = time.Time{}
			}
			z.mu.Unlock()
			if idle {
				z.b.Log("Zapret: выбранные приложения закрыты, отключаю обход.")
				z.Stop(false)
			}
		}
	} else if !z.running() && retryOK && !errored {
		_ = z.Start("", nil)
	}
	if Truthy(cfg["learn"]) && z.running() {
		var who []zApp
		if active {
			who = slices.Clone(apps)
		}
		// адреса античита запоминаются, чтобы исключить их; vgtray.exe — только значок и запущен всегда, ради него не проверяем
		if slices.ContainsFunc(AntiCheatServices(), func(e string) bool { return e != "vgtray.exe" && running[strings.ToLower(e)] }) {
			who = append(who, zApp{key: zAntiCheat, exes: AntiCheatServices()})
		}
		if len(who) > 0 {
			z.learn(who, running)
		}
	}
	z.checkNetwork(cfg)
}

// old — работает прежний движок, winws.
func (z *Zapret) old() bool { z.mu.Lock(); defer z.mu.Unlock(); return z.cmd != nil }

// learn — запоминает адреса, к которым подключаются выбранные приложения (без доменов их иначе не поймать).
func (z *Zapret) learn(apps []zApp, running map[string]bool) {
	var wanted []string
	for _, a := range apps {
		for _, e := range a.exes {
			if running[strings.ToLower(e)] {
				wanted = append(wanted, e)
			}
		}
	}
	if len(wanted) == 0 {
		return
	}
	byExe := remotesByExe(wanted)
	if byExe == nil {
		byExe = map[string][]string{}
	}
	for exe, ips := range directRemotes(z.b.coreConns(), wanted) {
		byExe[exe] = append(byExe[exe], ips...)
	}
	added, excluded := 0, 0
	now := float64(time.Now().UnixMilli())
	z.b.mu.Lock()
	zc := Obj(z.b.state["zapret"])
	learned := Obj(zc["learned"])
	if learned == nil {
		learned = M{}
		zc["learned"] = learned
	}
	for _, a := range apps {
		for _, e := range a.exes {
			ips := byExe[strings.ToLower(e)]
			if len(ips) == 0 {
				continue
			}
			bucket := Obj(learned[a.key])
			if bucket == nil {
				bucket = M{}
				learned[a.key] = bucket
			}
			for _, ip := range ips {
				if _, ok := bucket[ip]; !ok {
					if a.key == zAntiCheat {
						excluded++
					} else {
						added++
					}
				}
				bucket[ip] = now
			}
			if len(bucket) > zMaxLearned {
				keys := make([]string, 0, len(bucket))
				for k := range bucket {
					keys = append(keys, k)
				}
				sort.Slice(keys, func(i, j int) bool { x, _ := Num(bucket[keys[i]]); y, _ := Num(bucket[keys[j]]); return x < y })
				for _, k := range keys[:len(keys)-zMaxLearned] {
					delete(bucket, k)
				}
			}
		}
	}
	z.b.mu.Unlock()
	if added+excluded > 0 {
		z.b.save()
		z.refreshLists(nil)
		if added > 0 {
			z.b.Log(fmt.Sprintf("Zapret: запомнил %d новых адресов выбранных приложений.", added))
		}
		if excluded > 0 {
			z.b.Log(fmt.Sprintf("Zapret: адресов античита внесено в исключения: %d.", excluded))
		}
		z.b.pushZapret()
	}
}

// directRemotes — адреса, к которым программы подключены через ядро напрямую. netstat не показывает собеседника
// у UDP (голос, игры) и у программ, которые ходят через системный прокси, а ядро знает и адрес, и процесс.
func directRemotes(conns []M, exes []string) map[string][]string {
	out := map[string][]string{}
	for _, c := range conns {
		exe, ip := strings.ToLower(Str(c["process"])), Str(c["ip"])
		if Str(c["outbound"]) != Tags["direct"] || !isPublicIP(ip) || slices.Contains(out[exe], ip) {
			continue
		}
		if slices.ContainsFunc(exes, func(e string) bool { return strings.EqualFold(e, exe) }) {
			out[exe] = append(out[exe], ip)
		}
	}
	return out
}

func (z *Zapret) probeAll(targets []zTarget) int {
	ok := 0
	var mu sync.Mutex
	var wg sync.WaitGroup
	jobs := make(chan zTarget)
	for w := 0; w < 6; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for t := range jobs {
				if zProbe(t.url, 5*time.Second) {
					mu.Lock()
					ok++
					mu.Unlock()
				}
			}
		}()
	}
	for _, t := range targets {
		jobs <- t
	}
	close(jobs)
	wg.Wait()
	return ok
}

// AutoPick — кнопка «Подобрать»: быстрый подбор под выбранные приложения (см. zapret_auto.go).
func (z *Zapret) AutoPick() (M, error) {
	if zOwnEngine(z.cfg()) {
		return M{"own": true}, z.OwnPick("")
	}
	return z.quickPick(true)
}

func (z *Zapret) Shutdown() {
	z.mu.Lock()
	if z.ticker != nil {
		z.ticker.Stop()
		z.ticker = nil
	}
	z.cancel = true
	z.mu.Unlock()
	if z.running() {
		z.Stop(false)
	}
	z.stopSolo()
}

// UpdateBundle — свежая сборка Flowseal/zapret-discord-youtube с GitHub в config/zapret-bundle.
func (z *Zapret) UpdateBundle() (M, error) {
	res, err := httpGet("https://api.github.com/repos/Flowseal/zapret-discord-youtube/releases/latest", map[string]string{"User-Agent": "UniConnect", "Accept": "application/vnd.github+json"}, 20*time.Second)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub ответил %d", res.StatusCode)
	}
	var rel M
	if err := json.NewDecoder(res.Body).Decode(&rel); err != nil {
		return nil, err
	}
	var asset M
	for _, a := range objs(rel["assets"]) {
		if strings.HasSuffix(strings.ToLower(Str(a["name"])), ".zip") {
			asset = a
			break
		}
	}
	if asset == nil {
		return nil, errors.New("В последнем релизе нет zip-архива.")
	}
	work := filepath.Join(z.b.DataDir, "zapret-update")
	_ = os.RemoveAll(work)
	_ = os.MkdirAll(work, 0o755)
	defer os.RemoveAll(work)
	zipFile := filepath.Join(work, "bundle.zip")
	z.b.Log("Zapret: скачиваю " + OrS(Str(rel["tag_name"]), Str(asset["name"])) + "…")
	if err := download(Str(asset["browser_download_url"]), zipFile); err != nil {
		return nil, err
	}
	out := filepath.Join(work, "x")
	if err := unzipTo(zipFile, out); err != nil {
		return nil, err
	}
	root := zFindBundle(out)
	if root == "" {
		return nil, errors.New("В архиве нет bin\\winws.exe или bin\\winws2.exe: формат сборки изменился.")
	}
	target := filepath.Join(z.b.DataDir, "zapret-bundle")
	if err := swapDir(root, target); err != nil {
		return nil, fmt.Errorf("Новая сборка не установлена, прежняя осталась на месте: %v", err)
	}
	return M{"version": Or(zBundleVersion(target), rel["tag_name"]), "dir": target}, nil
}

// swapDir — поставить новую папку на место старой. Старая удаляется только после успеха: при ошибке она возвращается.
func swapDir(fresh, target string) error {
	old := target + ".old"
	_ = os.RemoveAll(old)
	had := exists(target)
	if had {
		if err := os.Rename(target, old); err != nil {
			return err
		}
	}
	if err := os.Rename(fresh, target); err != nil {
		if had {
			_ = os.Rename(old, target)
		}
		return err
	}
	_ = os.RemoveAll(old)
	return nil
}

func unzipTo(file, dir string) error {
	r, err := zip.OpenReader(file)
	if err != nil {
		return err
	}
	defer r.Close()
	base, _ := filepath.Abs(dir)
	for _, f := range r.File {
		p := filepath.Join(base, filepath.FromSlash(f.Name))
		if !strings.HasPrefix(p, base+string(filepath.Separator)) && p != base { // защита от «../» в архиве
			return fmt.Errorf("плохой путь в архиве: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(p, 0o755)
			continue
		}
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		rc, err := f.Open()
		if err != nil {
			return err
		}
		w, err := os.Create(p)
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(w, rc)
		rc.Close()
		w.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func runQuiet(name string, args ...string) (string, error) {
	c := exec.Command(name, args...)
	hideWindow(c)
	out, err := c.CombinedOutput()
	return string(out), err
}
