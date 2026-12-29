package app

import (
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Группы на странице «Приложения»: одно приложение — одна строка со счётчиком процессов. Чьё приложение, решается по полному пути,
// пакету Microsoft Store и цифровой подписи файла. Название файла само по себе ничего не доказывает: программа с чужим именем
// показывается отдельно, как неподтверждённая, и в правило набора не попадает.

// appFamily — приложения одного издателя, которые идут одним маршрутом.
type appFamily struct {
	id, name string   // id — он же набор в каталоге маршрутизации, если такой есть
	exes     []string // имена файлов, маленькими буквами
	packages []string // начало имени пакета Store
	signers  []string // чьей должна быть подпись (часть имени, маленькими)
}

var appFamilies = []appFamily{
	{"openai", "OpenAI (ChatGPT, Codex)", []string{"chatgpt.exe", "codex.exe", "codex-windows-sandbox-service.exe", "codex-computer-use-swift.exe", "codex-command-runner.exe"}, []string{"openai."}, []string{"openai"}},
	{"claude", "Anthropic (Claude, Claude Code)", []string{"claude.exe", "claude-make-data-folder.exe", "claude-ssh-askpass.exe", "claude-ssh-broker.exe", "claude-ssh-proxy.exe", "cowork-svc.exe"}, []string{"claude_", "anthropic"}, []string{"anthropic"}},
	{"discord", "Discord", []string{"discord.exe", "discordptb.exe", "discordcanary.exe", "discorddevelopment.exe", "discordsystemhelper.exe"}, []string{"discordinc."}, []string{"discord"}},
	{"gemini", "Google Gemini и Antigravity", []string{"gemini.exe", "antigravity.exe"}, []string{"google.gemini", "google.antigravity"}, []string{"google"}},
	{"chrome", "Google Chrome", []string{"chrome.exe", "chrome_proxy.exe"}, nil, []string{"google"}},
	{"edge", "Microsoft Edge", []string{"msedge.exe"}, []string{"microsoft.microsoftedge"}, []string{"microsoft"}},
	{"firefox", "Firefox", []string{"firefox.exe"}, []string{"mozilla."}, []string{"mozilla"}},
	{"yandex", "Яндекс Браузер", nil, nil, []string{"yandex"}}, // файл называется browser.exe, как у многих: решает только подпись
	{"opera", "Opera", []string{"opera.exe"}, nil, []string{"opera"}},
	{"brave", "Brave", []string{"brave.exe"}, nil, []string{"brave"}},
	{"telegram", "Telegram", []string{"telegram.exe"}, []string{"telegrammessengerllp."}, []string{"telegram"}},
	{"steam", "Steam", []string{"steam.exe", "steamwebhelper.exe", "steamservice.exe"}, nil, []string{"valve"}},
	{"epic", "Epic Games", []string{"epicgameslauncher.exe", "epicwebhelper.exe", "epiconlineserviceshost.exe", "epiconlineservicesuserhelper.exe"}, nil, []string{"epic games"}},
	{"riot", "Riot Games", []string{"valorant.exe", "valorant-win64-shipping.exe", "leagueclient.exe", "leagueclientux.exe", "leagueclientuxrender.exe", "league of legends.exe", "riotclientservices.exe",
		"riot client.exe", "riotclientux.exe", "riotclientuxrender.exe", "riotclientcrashhandler.exe", "vgc.exe", "vgtray.exe", "vgm.exe"}, nil, []string{"riot games"}},
}

// procView — процесс и всё, что о нём известно.
type procView struct {
	procInfo
	about, company string
	signer         string // чья подпись; «» — нет или не проверялась
	own            bool
}

// appID — к какому приложению относится файл.
type appID struct {
	key, name, family string
	sure              bool
	why               string // почему не подтверждено
}

var reStorePath = regexp.MustCompile(`(?i)^[a-z]:\\program files\\windowsapps\\([^\\_]+)_[^\\]*__([a-z0-9]{13})\\`)

// storePackage — пакет Store по пути. В эту папку пишет только сама Windows, поэтому путь — доказательство.
func storePackage(path string) (name, publisher string) {
	if m := reStorePath.FindStringSubmatch(path); m != nil {
		return m[1], m[2]
	}
	return
}

var reVersionDir = regexp.MustCompile(`(?i)^(app-|v)?\d+([._-]\w+)*$`)

// папки, которые ничего не говорят о приложении: части одной программы лежат по разным таким папкам
var innerDirs = []string{"bin", "app", "application", "resources", "x64", "x86", "win64", "win32", "current", "live", "binaries", "programs", "client", "release", "tools", "lib"}

// общие папки пользователя: лежащие рядом файлы друг к другу не относятся
var loosePlaces = []string{"downloads", "desktop", "documents", "temp", "tmp", "загрузки", "рабочий стол", "документы"}

// installRoot — папка самого приложения; «» — файл лежит в общей папке или в Windows, и группа — только он сам.
func installRoot(path string) string {
	parts := strings.Split(strings.ReplaceAll(path, "/", `\`), `\`)
	if len(parts) < 3 || len(parts[0]) != 2 || parts[0][1] != ':' {
		return ""
	}
	dirs := parts[1 : len(parts)-1]
	low := make([]string, len(dirs))
	for i, d := range dirs {
		low[i] = strings.ToLower(d)
	}
	if low[0] == "windows" {
		return ""
	}
	from := 0 // где кончается общая часть пути
	switch {
	case low[0] == "program files" || low[0] == "program files (x86)" || low[0] == "programdata":
		from = 1
	case low[0] == "users" && len(low) > 2:
		from = 3
		if low[2] == "appdata" {
			from = 4
			if len(low) > 4 && low[3] == "local" && low[4] == "programs" {
				from = 5
			}
		} else if low[2] == "onedrive" || slices.Contains(loosePlaces, low[2]) {
			return ""
		}
	}
	if i := slices.Index(low, "steamapps"); i >= 0 && i+2 < len(low) && low[i+1] == "common" { // игры Steam — каждая сама по себе
		return strings.Join(parts[:1+i+3], `\`)
	}
	if from >= len(low) || slices.ContainsFunc(low[from:], func(d string) bool { return slices.Contains(loosePlaces, d) }) {
		return ""
	}
	end := from + 1
	if end < len(low) && !slices.Contains(innerDirs, low[end]) && !reVersionDir.MatchString(low[end]) { // Google\Chrome, Riot Games\VALORANT
		end++
	}
	return strings.Join(parts[:1+end], `\`)
}

// identify — какое это приложение.
func identify(p procView) appID {
	exe, signer := strings.ToLower(p.exe), strings.ToLower(p.signer)
	pkg, _ := storePackage(p.path)
	for _, f := range appFamilies {
		named := slices.Contains(f.exes, exe)
		signed := signer != "" && slices.ContainsFunc(f.signers, func(s string) bool { return strings.HasPrefix(signer, s) })
		stored := pkg != "" && slices.ContainsFunc(f.packages, func(s string) bool { return strings.HasPrefix(strings.ToLower(pkg)+"_", s) })
		switch {
		case stored, named && signed, f.exes == nil && signed && exe == "browser.exe":
			return appID{key: "family:" + f.id, name: f.name, family: f.id, sure: true}
		case named:
			why := "файл не подписан издателем"
			switch {
			case p.path == "":
				why = "Windows не показывает, где лежит файл"
			case signer != "":
				why = "файл подписан другим издателем: " + p.signer
			}
			return appID{key: "maybe:" + f.id + ":" + strings.ToLower(OrS(p.path, p.exe)), name: p.exe, family: f.id, why: "Назван как " + f.name + ", но " + why}
		}
	}
	if pkg != "" {
		return appID{key: "store:" + strings.ToLower(pkg), name: appName(p, pkg), sure: true}
	}
	if root := installRoot(p.path); root != "" {
		return appID{key: "dir:" + strings.ToLower(root), name: appName(p, filepath.Base(strings.ReplaceAll(root, `\`, "/"))), sure: true}
	}
	return appID{key: "file:" + strings.ToLower(OrS(p.path, p.exe)), name: appName(p, p.exe), sure: true}
}

func appName(p procView, or string) string {
	if a := strings.TrimSpace(p.about); a != "" && len([]rune(a)) <= 48 && !strings.EqualFold(a, p.exe) {
		return a
	}
	return or
}

// appGroup — приложение и его процессы в порядке дерева.
type appGroup struct {
	appID
	kind  string // system — Windows, own — UniConnect, "" — остальное
	procs []groupedProc
}

type groupedProc struct {
	procView
	kind  string
	depth int
	guest bool // общая оболочка (node, powershell), которую запустило это приложение: видна в группе, но правило её не касается
}

// groupApps — процессы по приложениям.
func groupApps(list []procView) []appGroup {
	byPID, raw := map[uint32]procView{}, []procInfo{}
	for _, p := range list {
		byPID[p.pid] = p
		raw = append(raw, p.procInfo)
	}
	ordered, _ := procTree(raw)
	groups, order := map[string]*appGroup{}, []string{}
	keyOf := map[uint32]string{}
	put := func(key string, id appID, kind string, g groupedProc) {
		if groups[key] == nil {
			groups[key] = &appGroup{appID: id, kind: kind}
			order = append(order, key)
		}
		groups[key].procs = append(groups[key].procs, g)
		keyOf[g.pid] = key
	}
	for _, x := range ordered { // родитель всегда раньше потомков
		p := byPID[x.pid]
		kind := procKind(p.exe, p.own)
		g := groupedProc{procView: p, kind: kind}
		up := keyOf[p.parent]
		if q, ok := byPID[p.parent]; !ok || q.born != 0 && p.born != 0 && q.born > p.born {
			up = "" // номер родителя достался другому процессу
		}
		switch {
		case kind == "own":
			put("own", appID{key: "own", name: "UniConnect", sure: true}, "own", g)
		case kind == "system":
			put("system", appID{key: "system", name: "Windows", sure: true}, "system", g)
		case kind == "shared" && up != "" && groups[up].kind == "":
			g.guest = true
			put(up, groups[up].appID, "", g)
		default:
			id := identify(p)
			put(id.key, id, "", g)
		}
	}
	joinAntiCheat(groups, &order)
	out := make([]appGroup, 0, len(order))
	for _, k := range order {
		g := groups[k]
		in, depth := map[uint32]int{}, 0
		for i := range g.procs { // вложенность — внутри группы
			p := &g.procs[i]
			if d, ok := in[p.parent]; ok {
				depth = d + 1
			} else {
				depth = 0
			}
			in[p.pid], p.depth = depth, depth
		}
		out = append(out, *g)
	}
	rank := func(g appGroup) int { return map[string]int{"system": 2, "own": 1}[g.kind] }
	sort.SliceStable(out, func(i, j int) bool {
		if a, b := rank(out[i]), rank(out[j]); a != b {
			return a < b
		}
		if a, b := strings.ToLower(out[i].name), strings.ToLower(out[j].name); a != b {
			return a < b
		}
		return out[i].key < out[j].key
	})
	return out
}

// joinAntiCheat — служба античита работает отдельно от игры, но относится к ней: если такая игра запущена одна, показываем вместе.
func joinAntiCheat(groups map[string]*appGroup, order *[]string) {
	for _, key := range slices.Clone(*order) {
		g := groups[key]
		if g.family != "" || g.kind != "" || !slices.ContainsFunc(g.procs, func(p groupedProc) bool { return p.kind == "anticheat" }) ||
			slices.ContainsFunc(g.procs, func(p groupedProc) bool { return IsAntiCheatGame(p.exe) }) {
			continue
		}
		var games []string
		for _, k := range *order {
			if k != key && slices.ContainsFunc(groups[k].procs, func(p groupedProc) bool {
				return slices.ContainsFunc(g.procs, func(a groupedProc) bool { return SameAntiCheat(a.exe, p.exe) })
			}) {
				games = append(games, k)
			}
		}
		if len(games) != 1 {
			continue
		}
		groups[games[0]].procs = append(groups[games[0]].procs, g.procs...)
		delete(groups, key)
		*order = slices.DeleteFunc(*order, func(k string) bool { return k == key })
	}
}

// ruleExes — на какие файлы группы ставить правило: сами программы приложения, без общих оболочек, античита и частей Windows.
func (g appGroup) ruleExes() []string {
	var out []string
	if !g.sure || g.kind != "" {
		return nil
	}
	for _, p := range g.procs {
		if !p.guest && p.kind == "" && !slices.ContainsFunc(out, func(e string) bool { return strings.EqualFold(e, p.exe) }) {
			out = append(out, p.exe)
		}
	}
	sort.Strings(out)
	return out
}

// routeFor — какой маршрут выбран для файла: свой режим программы, затем набор, затем общие правила.
func (b *Backend) routeFor(set M, apps []M, sets []M) func(exe string) M {
	byApp, bySet := map[string]M{}, map[string]M{}
	for _, a := range apps {
		if m := Str(a["mode"]); m != "" && m != "default" {
			byApp[strings.ToLower(Str(a["exe"]))] = M{"by": "app", "to": m}
		}
	}
	off := StrList(set["routesOff"])
	for _, s := range sets {
		if slices.Contains(off, "set:"+Str(s["id"])) {
			continue
		}
		for _, e := range StrList(s["apps"]) {
			if k := strings.ToLower(e); bySet[k] == nil {
				bySet[k] = M{"by": "set", "to": s["target"], "set": s["name"]}
			}
		}
	}
	return func(exe string) M {
		k := strings.ToLower(exe)
		if r := byApp[k]; r != nil && !slices.Contains(off, "app:"+k) {
			return r
		}
		if r := bySet[k]; r != nil {
			return r
		}
		return M{"by": "rules", "to": map[bool]string{true: "direct", false: "rules"}[Truthy(set["mainOff"])]}
	}
}

// AppGroups — группы для окна.
func (b *Backend) AppGroups() L {
	conns := map[string]map[string]int{}
	for _, c := range b.coreConns() {
		exe := strings.ToLower(Str(c["process"]))
		if conns[exe] == nil {
			conns[exe] = map[string]int{}
		}
		conns[exe][Str(c["outbound"])]++
	}
	b.mu.Lock()
	set := CopyM(b.settings())
	apps := objs(b.state["apps"])
	sets := WithExtras(ActiveRuleSets(Obj(set["serviceSets"])), Obj(set["setExtras"]))
	zapret := Truthy(Path(b.state, "zapret", "enabled"))
	b.mu.Unlock()
	route := b.routeFor(set, apps, sets)
	var list []procView
	for _, p := range osProcesses() {
		v := procView{procInfo: p, own: pathInside(p.path, b.RootDir, b.RuntimeDir)}
		v.about, v.company = fileAbout(p.path)
		if needsSigner(p) {
			v.signer = fileSigner(p.path)
		}
		list = append(list, v)
	}
	out := L{}
	for _, g := range groupApps(list) {
		procs := L{}
		for _, p := range g.procs {
			m := M{"pid": int(p.pid), "exe": p.exe, "path": p.path, "depth": p.depth, "kind": p.kind, "about": p.about, "company": OrS(p.signer, p.company), "guest": p.guest}
			if g.kind == "" {
				m["route"] = route(p.exe)
			}
			if c := conns[strings.ToLower(p.exe)]; c != nil {
				ways := M{}
				for way, n := range c {
					ways[way] = n
				}
				m["conns"] = ways
			}
			procs = append(procs, m)
		}
		out = append(out, M{"key": g.key, "name": g.name, "family": g.family, "kind": g.kind, "sure": g.sure, "why": g.why, "exes": ToL(g.ruleExes()), "procs": procs,
			"notes": ToL(gameNotes(g, route, zapret))})
	}
	return out
}

// needsSigner — подпись проверяется только там, где от неё что-то зависит: чтение большого файла не бесплатно.
func needsSigner(p procInfo) bool {
	low := strings.ToLower(p.exe)
	return p.path != "" && (low == "browser.exe" || slices.ContainsFunc(appFamilies, func(f appFamily) bool { return slices.Contains(f.exes, low) }))
}

// gameNotes — о чём предупредить у игры с античитом. UniConnect ничего не меняет ни в игре, ни в античите: маршрут выбирает человек.
func gameNotes(g appGroup, route func(string) M, zapret bool) (out []string) {
	guarded := slices.ContainsFunc(g.procs, func(p groupedProc) bool { return p.kind == "anticheat" || IsAntiCheatGame(p.exe) })
	if !guarded || g.kind != "" {
		return
	}
	ways := map[string]bool{}
	for _, p := range g.procs {
		if !p.guest {
			ways[Str(route(p.exe)["to"])] = true
		}
	}
	past := ways["direct"]
	delete(ways, "direct")
	switch {
	case past && len(ways) > 0:
		out = append(out, "Часть процессов идёт напрямую, часть — нет. Игра и античит видят разные адреса и могут разорвать соединение: выберите один маршрут для всей группы.")
	case len(ways) > 0:
		out = append(out, "Игра с античитом идёт не напрямую. Некоторые издатели ограничивают игру через VPN: если её выбрасывает из матча, выберите «Напрямую».")
	}
	if zapret {
		out = append(out, "Включён Zapret. Соединения античита он не меняет, но если игру выбрасывает, выключите Zapret на время игры и сравните.")
	}
	return
}
