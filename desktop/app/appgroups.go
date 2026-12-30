package app

import (
	"encoding/json"
	"hash/fnv"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Программы для окна: одна программа — одна строка, внутри её процессы. Чья это программа, решают пакет Microsoft Store, цифровая
// подпись и папка установки. Название файла само по себе ничего не доказывает: чужой файл с известным именем показывается отдельно и в
// правило не попадает.

// appFamily — продукты одного сервиса, которые идут одним маршрутом. Общего издателя для этого мало: Chrome и Antigravity подписаны
// одинаково, но это разные семейства.
type appFamily struct {
	id, name string
	exes     []string // имена файлов, маленькими буквами
	packages []string // начало имени пакета Store
	signers  []string // чьей должна быть подпись (начало имени, маленькими): у сертификата после обновления имя то же
	roots    []string // последняя часть папки установки: помощники, у которых своё имя файла
	cli      []string // часть пути в командной строке node: консольные программы
	vendor   bool     // name — это издатель: если программа нашлась одна, группа называется её именем
	alone    bool     // браузер: другие программы того же издателя к нему не присоединяются
}

var appFamilies = []appFamily{
	{id: "openai", name: "OpenAI", vendor: true, exes: []string{"chatgpt.exe", "codex.exe", "codex-windows-sandbox-service.exe", "codex-computer-use-swift.exe", "codex-command-runner.exe"}, packages: []string{"openai."}, signers: []string{"openai"}, cli: []string{`@openai\codex`}},
	{id: "claude", name: "Anthropic", vendor: true, exes: []string{"claude.exe", "claude-make-data-folder.exe", "claude-ssh-askpass.exe", "claude-ssh-broker.exe", "claude-ssh-proxy.exe", "cowork-svc.exe"}, packages: []string{"claude_", "anthropic"}, signers: []string{"anthropic"}, cli: []string{`@anthropic-ai\claude-code`}},
	{id: "gemini", name: "Google AI", vendor: true, exes: []string{"gemini.exe", "antigravity.exe"}, packages: []string{"google.gemini", "google.antigravity"}, signers: []string{"google"}, roots: []string{"antigravity", "gemini"}, cli: []string{`@google\gemini-cli`}},
	{id: "discord", name: "Discord", exes: []string{"discord.exe", "discordptb.exe", "discordcanary.exe", "discorddevelopment.exe", "discordsystemhelper.exe"}, packages: []string{"discordinc."}, signers: []string{"discord"}, roots: []string{"discord", "discordptb", "discordcanary"}},
	{id: "chrome", name: "Google Chrome", alone: true, exes: []string{"chrome.exe", "chrome_proxy.exe"}, signers: []string{"google"}, roots: []string{"chrome"}},
	{id: "edge", name: "Microsoft Edge", alone: true, exes: []string{"msedge.exe"}, packages: []string{"microsoft.microsoftedge"}, signers: []string{"microsoft"}},
	{id: "firefox", name: "Firefox", alone: true, exes: []string{"firefox.exe"}, packages: []string{"mozilla."}, signers: []string{"mozilla"}, roots: []string{"mozilla firefox"}},
	{id: "yandex", name: "Яндекс Браузер", alone: true, exes: []string{"browser.exe"}, signers: []string{"yandex"}, roots: []string{"yandexbrowser"}},
	{id: "opera", name: "Opera", alone: true, exes: []string{"opera.exe"}, signers: []string{"opera"}},
	{id: "brave", name: "Brave", alone: true, exes: []string{"brave.exe"}, signers: []string{"brave"}},
	{id: "vivaldi", name: "Vivaldi", alone: true, exes: []string{"vivaldi.exe"}, signers: []string{"vivaldi"}},
	{id: "telegram", name: "Telegram", exes: []string{"telegram.exe"}, packages: []string{"telegrammessengerllp."}, signers: []string{"telegram"}},
	{id: "steam", name: "Steam", exes: []string{"steam.exe", "steamwebhelper.exe", "steamservice.exe"}, signers: []string{"valve"}},
	{id: "epic", name: "Epic Games", vendor: true, exes: []string{"epicgameslauncher.exe", "epicwebhelper.exe", "epiconlineserviceshost.exe", "epiconlineservicesuserhelper.exe"}, signers: []string{"epic games"}, roots: []string{"launcher"}},
	{id: "riot", name: "Riot Games", vendor: true, exes: []string{"valorant.exe", "valorant-win64-shipping.exe", "leagueclient.exe", "leagueclientux.exe", "leagueclientuxrender.exe", "league of legends.exe", "riotclientservices.exe",
		"riot client.exe", "riotclientux.exe", "riotclientuxrender.exe", "riotclientcrashhandler.exe", "vgc.exe", "vgtray.exe", "vgm.exe"}, signers: []string{"riot games"}, roots: []string{"valorant", "riot client", "riot vanguard", "league of legends"}},
}

// имя файла, которое носят многие: само по себе оно подозрений не вызывает, решает только подпись
var commonNames = []string{"browser.exe", "launcher.exe"}

// procView — процесс и всё, что о нём известно.
type procView struct {
	procInfo
	about, company string
	signer         string // чья подпись; «» — нет или не проверялась
	cli            string // семейство, которому принадлежит консольная программа внутри node или python
	own            bool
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
var innerDirs = []string{"bin", "app", "application", "resources", "x64", "x86", "win64", "win32", "current", "live", "binaries", "programs", "client", "release", "tools", "lib", "cmd", "usr", "mingw64", "cli", "versions"}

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

// proven — доказано ли, что файл принадлежит семейству, и чем.
func (f *appFamily) proven(exe, signer, store string) string {
	signed := signer != "" && slices.ContainsFunc(f.signers, func(s string) bool { return strings.HasPrefix(strings.ToLower(signer), s) })
	switch {
	case store != "" && slices.ContainsFunc(f.packages, func(s string) bool { return strings.HasPrefix(strings.ToLower(store), s) }):
		return "пакет Microsoft Store: " + store
	case signed && slices.Contains(f.exes, strings.ToLower(exe)):
		return "подпись: " + signer
	}
	return ""
}

func familyByID(id string) *appFamily {
	for i := range appFamilies {
		if appFamilies[i].id == id {
			return &appFamilies[i]
		}
	}
	return nil
}

func namedFamily(exe string) *appFamily {
	low := strings.ToLower(exe)
	for i := range appFamilies {
		if slices.Contains(appFamilies[i].exes, low) {
			return &appFamilies[i]
		}
	}
	return nil
}

// familyRoot — папка называется как продукт семейства. Подпись при этом всё равно нужна.
func familyRoot(root, signer string) *appFamily {
	base := strings.ToLower(root[strings.LastIndex(root, `\`)+1:])
	for i := range appFamilies {
		f := &appFamilies[i]
		if base != "" && slices.Contains(f.roots, base) && slices.ContainsFunc(f.signers, func(s string) bool { return strings.HasPrefix(strings.ToLower(signer), s) }) {
			return f
		}
	}
	return nil
}

// needsSigner — подпись проверяется только там, где от неё что-то зависит: чтение большого файла не бесплатно.
func needsSigner(path, exe, root string) bool {
	if path == "" {
		return false
	}
	base := strings.ToLower(root[strings.LastIndex(root, `\`)+1:])
	return namedFamily(exe) != nil || base != "" && slices.ContainsFunc(appFamilies, func(f appFamily) bool { return slices.Contains(f.roots, base) })
}

// appProduct — продукт: одна папка установки, пакет Store или отдельный файл.
type appProduct struct {
	key, name, store, file, main string
	roots, exes, sources         []string
	files                        []string // программы прямо в папке, внутри которой лежат и чужие (Steam)
	guard                        string   // это античит
	shared                       bool     // античит, который охраняет несколько игр: он стоит у каждой, но маршрута ни одной не определяет
	guarded                      []string // античиты, найденные в папке игры
	procs                        []groupedProc
	game, menu, service, quiet   bool // quiet — встроенная программа Microsoft: пока она закрыта, в общем списке её нет
}

// appGroup — строка в окне: программа или семейство продуктов.
type appGroup struct {
	key, name, family string
	kind              string // system — Windows, own — UniConnect, «» — остальное
	sure              bool
	why               string   // почему не подтверждено
	proof             []string // почему считаем, что это она
	guards            []string // чем защищена игра
	joined            bool     // античит, который уже показан у своей игры
	products          []*appProduct
}

type groupedProc struct {
	procView
	kind  string
	depth int
	guest bool   // общая оболочка (node, powershell) или часть Windows, которую запустило это приложение: правило её не касается
	from  string // кто запустил
}

func (g *appGroup) procs() (out []groupedProc) {
	for _, p := range g.products {
		out = append(out, p.procs...)
	}
	return
}

// member — как программа записывается в набор: папками и пакетами, а не именами файлов.
func (g *appGroup) member() M {
	var roots, store, files, exes []string
	for _, p := range g.products {
		roots = append(roots, p.roots...)
		if p.store != "" {
			store = append(store, p.store)
		}
		if p.file != "" {
			files = append(files, p.file)
		}
		files = append(files, p.files...)
		exes = append(exes, p.exes...)
	}
	return M{"key": g.key, "name": g.name, "roots": ToL(uniqStr(roots)), "store": ToL(uniqStr(store)), "files": ToL(uniqStr(files)), "exes": ToL(uniqStr(exes))}
}

// names — имена файлов программы, а у семейства ещё и все известные имена его помощников.
func (g *appGroup) names() (out []string) {
	for _, p := range g.products {
		out = append(out, p.exes...)
		if p.main != "" {
			out = append(out, exeBase(p.main))
		}
	}
	if f := familyByID(g.family); f != nil {
		out = append(out, f.exes...)
	}
	return uniqStr(out)
}

// среда, на которой программа написана: её название в свойствах файла о самой программе не говорит
var runtimeNames = []string{"bun", "electron", "deno", "node.js javascript runtime", "node.js", "python", "java(tm) platform se binary", "openjdk platform binary"}

func firstWord(p procView, or string) string {
	if slices.Contains(runtimeNames, strings.ToLower(strings.TrimSpace(p.about))) {
		return p.exe
	}
	if a := strings.TrimSpace(p.about); a != "" && len([]rune(a)) <= 48 && !strings.EqualFold(a, p.exe) {
		return cleanName(a)
	}
	return or
}

// windowsPart — стандартные программы Windows, которые лежат в Program Files: WordPad, проигрыватель, Hyper-V.
func windowsPart(root string) bool {
	low := strings.ToLower(root)
	return slices.ContainsFunc([]string{`\windows nt`, `\windows nt\accessories`, `\common files\microsoft shared`, `\internet explorer`, `\windows media player`, `\windows photo viewer`, `\hyper-v`}, func(s string) bool { return strings.HasSuffix(low, s) })
}

// groupApps — процессы и установленные программы по строкам. closed — показывать и то, что сейчас не запущено.
func groupApps(list []procView, d *discovery, closed bool, signer func(string) string) []*appGroup {
	byPID, raw := map[uint32]procView{}, []procInfo{}
	for _, p := range list {
		byPID[p.pid] = p
		raw = append(raw, p.procInfo)
	}
	ordered, _ := procTree(raw)

	// 1. чьи это папки: достаточно одного подтверждённого файла, чтобы его помощники из той же папки были при нём
	type place struct {
		key, root, store string
		known            *knownApp
	}
	places, owner, proofs := map[uint32]place{}, map[string]*appFamily{}, map[string]string{}
	claim := func(key, exe, root, store, sign string) {
		if owner[key] != nil {
			return
		}
		for i := range appFamilies {
			if why := appFamilies[i].proven(exe, sign, store); why != "" {
				owner[key], proofs[key] = &appFamilies[i], why
				return
			}
		}
		if root != "" && sign != "" {
			if f := familyRoot(root, sign); f != nil {
				owner[key], proofs[key] = f, "подпись: "+sign
			}
		}
	}
	for _, p := range list {
		if p.path == "" || isWindowsFile(p.path) {
			continue
		}
		x := place{}
		x.key, x.root, x.store, x.known = d.find(p.path)
		places[p.pid] = x
		claim(x.key, p.exe, x.root, x.store, p.signer)
	}
	var installed []*knownApp
	if closed {
		installed = d.all()
		for _, a := range installed {
			root := ""
			if len(a.roots) > 0 {
				root = a.roots[0]
			}
			sign := ""
			if exe := exeBase(a.main); a.main != "" && needsSigner(a.main, exe, root) {
				sign = signer(a.main)
			}
			claim(a.key, exeBase(a.main), root, a.store, sign)
		}
	}

	groups, order := map[string]*appGroup{}, []string{}
	group := func(key, name string) *appGroup {
		if groups[key] == nil {
			groups[key] = &appGroup{key: key, name: name, sure: true}
			order = append(order, key)
		}
		return groups[key]
	}
	product := func(g *appGroup, key, name string) *appProduct {
		for _, p := range g.products {
			if p.key == key {
				return p
			}
		}
		p := &appProduct{key: key, name: name}
		g.products = append(g.products, p)
		return p
	}
	fill := func(p *appProduct, x place, path string) {
		if x.known != nil {
			p.name, p.main, p.game, p.menu, p.sources = OrS(x.known.name, p.name), OrS(x.known.main, p.main), p.game || x.known.game, p.menu || x.known.menu, x.known.sources
			p.exes = uniqStr(append(p.exes, x.known.exes...))
			p.roots = uniqStr(append(p.roots, x.known.roots...))
			p.guard, p.guarded = x.known.guard, x.known.guarded
			p.files = x.known.files
		}
		if x.root != "" && (x.known == nil || !x.known.split) { // в общей папке (Steam) маршрут берут только её собственные части
			p.roots = uniqStr(append(p.roots, x.root))
		}
		p.store = OrS(x.store, p.store)
		if x.root == "" && x.store == "" && path != "" {
			p.file = path
		}
		p.main = OrS(p.main, path)
	}

	// 2. процессы
	where, inside := map[uint32]*appProduct{}, map[uint32]*appGroup{}
	for _, x := range ordered { // родитель всегда раньше потомков
		p := byPID[x.pid]
		kind := procKind(p.exe, p.own)
		g := groupedProc{procView: p, kind: kind}
		upG, upP := inside[p.parent], where[p.parent]
		if q, ok := byPID[p.parent]; !ok || q.born != 0 && p.born != 0 && q.born > p.born {
			upG, upP = nil, nil // номер родителя достался другому процессу
		} else {
			g.from = q.exe
		}
		put := func(gr *appGroup, pr *appProduct) {
			pr.procs = append(pr.procs, g)
			where[p.pid], inside[p.pid] = pr, gr
		}
		inWindows := isWindowsFile(p.path)
		switch {
		case kind == "own":
			gr := group("own", "UniConnect")
			gr.kind = "own"
			put(gr, product(gr, "own", "UniConnect"))
			continue
		case kind == "shared" && p.cli != "":
			if f := familyByID(p.cli); f != nil { // консольная программа: имя файла общее, но видно, что внутри
				gr := group("family:"+f.id, f.name)
				gr.family = f.id
				g.guest = true
				put(gr, product(gr, "cli:"+f.id, "Консольная программа (node)"))
				continue
			}
		case kind == "system" || inWindows && kind != "anticheat" || p.path == "" && p.session == 0 && kind != "anticheat" && isWindows: // путь служб Windows показывает не всегда
			if (kind == "shared" || kind == "") && upG != nil && upG.kind == "" { // cmd, curl, powershell, которых запустила программа
				g.guest = true
				put(upG, upP)
				continue
			}
			gr := group("system", "Windows")
			gr.kind = "system"
			g.kind = "system"
			put(gr, product(gr, "system", "Windows"))
			continue
		}
		if kind == "shared" && upG != nil && upG.kind == "" {
			g.guest = true
			put(upG, upP)
			continue
		}
		pl, ok := places[p.pid]
		if !ok { // путь закрыт (античит, служба): всё, что есть, — имя
			pl = place{key: "name:" + strings.ToLower(p.exe)}
		}
		if f := owner[pl.key]; f != nil {
			gr := group("family:"+f.id, f.name)
			gr.family = f.id
			gr.proof = uniqStr(append(gr.proof, proofs[pl.key]))
			pr := product(gr, pl.key, firstWord(p, p.exe))
			fill(pr, pl, p.path)
			put(gr, pr)
			continue
		}
		if f := namedFamily(p.exe); f != nil && !slices.Contains(commonNames, strings.ToLower(p.exe)) && kind != "anticheat" {
			why := "файл не подписан издателем"
			switch {
			case p.path == "":
				why = "Windows не показывает, где лежит файл"
			case p.signer != "":
				why = "файл подписан другим издателем: " + p.signer
			}
			gr := group("maybe:"+f.id+":"+strings.ToLower(OrS(p.path, p.exe)), p.exe)
			gr.family, gr.sure, gr.why = f.id, false, "Назван как «"+f.name+"», но "+why
			pr := product(gr, gr.key, p.exe)
			pr.file, pr.main = p.path, p.path
			put(gr, pr)
			continue
		}
		name := p.exe
		if pl.root != "" {
			name = pl.root[strings.LastIndex(pl.root, `\`)+1:]
		} else if pl.store != "" {
			name = pl.store[:strings.LastIndex(pl.store, "_")]
		}
		if pl.known == nil {
			name = firstWord(p, name)
		} else {
			name = OrS(pl.known.name, name)
		}
		gr := group(pl.key, name)
		pr := product(gr, pl.key, name)
		fill(pr, pl, p.path)
		put(gr, pr)
	}
	// 3. установленное, но не запущенное
	for _, a := range installed {
		if !a.menu && !a.game && a.guard == "" && len(a.sources) > 0 && a.sources[0] != "Запускалась" {
			continue
		}
		key, name := a.key, a.name
		f := owner[a.key]
		if f != nil {
			key, name = "family:"+f.id, f.name
		} else if n := namedFamily(exeBase(a.main)); n != nil && !slices.Contains(commonNames, strings.ToLower(exeBase(a.main))) {
			continue // непроверенный файл с известным именем в список установленного не берём
		}
		gr := group(key, name)
		if f != nil {
			gr.family = f.id
			gr.proof = uniqStr(append(gr.proof, proofs[a.key]))
		}
		root := ""
		if len(a.roots) > 0 {
			root = a.roots[0]
		}
		pr := product(gr, a.key, a.name)
		fill(pr, place{key: a.key, root: root, store: a.store, known: a}, a.file)
		pr.quiet = f == nil && !a.game && (strings.HasSuffix(a.store, "_8wekyb3d8bbwe") || slices.ContainsFunc(a.roots, windowsPart))
	}

	// 4. что к чему относится: один издатель, игра и её античит
	joinBrands(groups, &order, signer)
	joinAntiCheat(groups, &order)

	out := make([]*appGroup, 0, len(order))
	for _, k := range order {
		g := groups[k]
		if g == nil {
			continue
		}
		sort.SliceStable(g.products, func(i, j int) bool {
			a, b := g.products[i], g.products[j]
			if (a.guard == "") != (b.guard == "") { // сначала игра, потом её античит
				return a.guard == ""
			}
			if x, y := strings.ToLower(a.name), strings.ToLower(b.name); x != y {
				return x < y
			}
			return a.key < b.key
		})
		for _, pr := range g.products {
			in := map[uint32]int{}
			pr.service = len(pr.procs) > 0
			for i := range pr.procs { // вложенность — внутри продукта
				p := &pr.procs[i]
				if d, ok := in[p.parent]; ok {
					p.depth = d + 1
				}
				in[p.pid] = p.depth
				pr.service = pr.service && p.session == 0
				if !p.guest && p.path != "" {
					pr.exes = uniqStr(append(pr.exes, p.exe))
				}
			}
			sort.Strings(pr.exes)
		}
		if g.kind == "" && g.sure && len(g.proof) == 0 {
			g.proof = groupProof(g)
		}
		for _, pr := range g.products { // «codex.exe» → «Codex»
			if n := strings.TrimSuffix(pr.name, ".exe"); n != pr.name && n != "" {
				pr.name = strings.ToUpper(n[:1]) + n[1:]
			}
		}
		if f := familyByID(g.family); f != nil && f.vendor && g.sure {
			if own := g.productNames(); len(own) == 1 {
				g.name = own[0]
			}
		}
		out = append(out, g)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if a, b := strings.ToLower(out[i].name), strings.ToLower(out[j].name); a != b {
			return a < b
		}
		return out[i].key < out[j].key
	})
	return out
}

// groupProof — почему эти файлы считаются одной программой.
func groupProof(g *appGroup) (out []string) {
	for _, p := range g.products {
		switch {
		case p.store != "":
			out = append(out, "пакет Microsoft Store: "+p.store)
		case len(p.roots) > 0:
			out = append(out, "общая папка: "+strings.Join(p.roots, ", "))
		case p.file != "":
			out = append(out, "отдельный файл")
		}
	}
	return uniqStr(out)
}

// ---------- маршрут программы ----------

type routed struct {
	who    *regexp.Regexp
	names  map[string]bool
	set    M
	zapret bool
}

// router — какой маршрут выбран для файла: своё правило программы, свои наборы, Zapret, наборы каталога, затем профиль. Тот же порядок,
// что у ядра (logic/singbox.go).
func (b *Backend) router(set M, apps []M, zapretExes []string, fake []string) func(path, exe string) M {
	byApp := map[string]M{}
	off := StrList(set["routesOff"])
	for _, a := range apps {
		if m := Str(a["mode"]); m != "" && m != "default" && !slices.Contains(off, "app:"+strings.ToLower(Str(a["exe"]))) {
			byApp[strings.ToLower(Str(a["exe"]))] = M{"by": "app", "to": m, "server": Str(a["server"])}
		}
	}
	var mine, catalog []routed
	for _, s := range AllSets(Obj(set["serviceSets"]), Obj(set["setExtras"])) {
		if slices.Contains(off, "set:"+Str(s["id"])) {
			continue
		}
		r := routed{names: map[string]bool{}, set: M{"by": "set", "to": s["target"], "set": s["name"], "id": s["id"]}}
		for _, e := range StrList(s["apps"]) {
			r.names[strings.ToLower(e)] = true
		}
		if p := StrList(s["paths"]); len(p) > 0 {
			r.who = regexp.MustCompile("(?:" + strings.Join(p, ")|(?:") + ")")
		}
		if Truthy(s["mine"]) {
			mine = append(mine, r)
		} else {
			catalog = append(catalog, r)
		}
	}
	zap := routed{names: map[string]bool{}, set: M{"by": "zapret", "to": "direct"}}
	for _, e := range zapretExes {
		zap.names[strings.ToLower(e)] = true
	}
	all := append(append(mine, zap), catalog...)
	return func(path, exe string) M {
		k := strings.ToLower(exe)
		if r := byApp[k]; r != nil {
			return r
		}
		copycat := slices.ContainsFunc(fake, func(f string) bool { return strings.EqualFold(f, path) })
		for _, r := range all {
			if r.names[k] && !copycat || r.who != nil && path != "" && r.who.MatchString(path) {
				return r.set
			}
		}
		return M{"by": "rules", "to": map[bool]string{true: "direct", false: "rules"}[Truthy(set["mainOff"])]}
	}
}

// ---------- окно ----------

// groupsNow — программы этого компьютера сейчас.
func (b *Backend) groupsNow(closed bool) []*appGroup {
	var list []procView
	for _, p := range osProcesses() {
		v := procView{procInfo: p, own: pathInside(p.path, b.RootDir, b.RuntimeDir)}
		v.about, v.company = fileAbout(p.path)
		if p.path != "" && !isWindowsFile(p.path) {
			if _, root, _, _ := b.disc.find(p.path); needsSigner(p.path, p.exe, root) {
				v.signer = fileSigner(p.path)
			}
		}
		if low := strings.ToLower(p.exe); low == "node.exe" || low == "python.exe" || low == "bun.exe" || low == "deno.exe" {
			v.cli = b.cliFamily(p)
		}
		list = append(list, v)
	}
	out := groupApps(list, b.disc, closed, fileSigner)
	var fake, fine []string
	for _, g := range out {
		if g.kind == "" && g.sure {
			for _, p := range g.procs() {
				if !p.guest && namedFamily(p.exe) != nil {
					fine = append(fine, strings.ToLower(p.path))
				}
			}
			for _, p := range g.products { // запоминаем то, чего нет в каталоге: portable останется в списке и после закрытия
				if len(p.procs) > 0 && p.main != "" && !strings.HasPrefix(p.key, "name:") && !strings.HasPrefix(p.key, "cli:") {
					b.disc.remember(&knownApp{key: p.key, name: p.name, roots: p.roots, store: p.store, file: p.file, main: p.main, exes: p.exes, sources: []string{"Запускалась"}})
				}
			}
		} else if !g.sure {
			for _, p := range g.procs() {
				if p.path != "" {
					fake = append(fake, p.path)
				}
			}
		}
	}
	b.mu.Lock()
	known := StrList(b.state["fakeApps"]) // файл, который однажды выдал себя за известную программу, остаётся под подозрением
	// файл с тем же путём оказался подписан (программу переустановили) — подозрение снимается
	next := slices.DeleteFunc(uniqStr(append(slices.Clone(known), fake...)), func(f string) bool { return slices.Contains(fine, strings.ToLower(f)) })
	changed := !slices.Equal(next, known)
	if changed {
		b.state["fakeApps"] = ToL(next[max(0, len(next)-200):])
	}
	b.mu.Unlock()
	if changed {
		b.save()
	}
	return out
}

func (b *Backend) cliFamily(p procInfo) string {
	key := strconv.Itoa(int(p.pid)) + "|" + strconv.FormatInt(p.born, 10)
	if v, ok := b.cliSeen.Load(key); ok {
		return v.(string)
	}
	line, id := strings.ToLower(strings.ReplaceAll(commandLine(p.pid), "/", `\`)), ""
	for _, f := range appFamilies {
		if slices.ContainsFunc(f.cli, func(s string) bool { return strings.Contains(line, `\node_modules\`+s+`\`) }) {
			id = f.id
			break
		}
	}
	b.cliSeen.Store(key, id)
	return id
}

// AppGroups — программы для окна. rev — что у окна уже есть: если ничего не изменилось, список второй раз не передаётся.
func (b *Backend) AppGroups(rev string) M {
	conns := map[string]map[string]int{}
	for _, c := range b.coreConns() {
		k := strings.ToLower(OrS(Str(c["path"]), Str(c["process"])))
		if conns[k] == nil {
			conns[k] = map[string]int{}
		}
		conns[k][Str(c["outbound"])]++
	}
	groups := b.groupsNow(true)
	b.mu.Lock()
	set := CopyM(b.settings())
	apps := objs(b.state["apps"])
	fake := StrList(b.state["fakeApps"])
	kin := kinOf(groups, b.looseExes())
	b.mu.Unlock()
	var zexes []string
	zapret := Truthy(Path(b.zapret.cfg(), "enabled"))
	if zapret {
		zexes, _, _ = b.zapret.DirectSet()
	}
	route := b.router(set, apps, zexes, fake)
	guard := StrList(Path(set, "guard", "sets"))
	guardOn := Truthy(Path(set, "guard", "on"))
	extras := Obj(set["setExtras"])
	in := memberOf(extras)
	out := L{}
	for _, g := range groups {
		products, total, all := L{}, 0, map[string]M{}
		for _, p := range g.products {
			procs := L{}
			for _, x := range p.procs {
				m := M{"pid": int(x.pid), "exe": x.exe, "path": x.path, "depth": x.depth, "kind": x.kind, "about": x.about, "company": OrS(x.signer, x.company), "guest": x.guest, "from": x.from}
				if g.kind == "" {
					r := route(x.path, x.exe)
					m["route"] = r
					if !x.guest && !p.shared {
						all[jsonStr(r)] = r
					}
				}
				c := conns[strings.ToLower(x.path)]
				if c == nil {
					c = conns[strings.ToLower(x.exe)]
				}
				if c != nil {
					ways := M{}
					for way, n := range c {
						ways[way] = n
					}
					m["conns"] = ways
				}
				procs = append(procs, m)
			}
			total += len(p.procs)
			if len(p.procs) == 0 && g.kind == "" && !p.shared { // закрыта: маршрут тот, который будет после запуска
				r := route(p.main, exeBase(p.main))
				all[jsonStr(r)] = r
			}
			products = append(products, M{"key": p.key, "name": p.name, "main": p.main, "where": OrS(strings.Join(p.roots, ", "), p.file, p.store), "procs": procs, "game": p.game, "guard": guardName(p.guard), "sources": ToL(p.sources)})
		}
		names, files := []string{}, map[string]bool{}
		if g.kind == "" && g.sure {
			for _, n := range uniqStr(append(g.ownExes(), kin[g]...)) {
				names = append(names, strings.ToLower(n))
			}
			for _, a := range apps { // правило по имени файла, которого сейчас не видно, тоже относится к этой строке
				if e := Str(a["exe"]); hasFold(kin[g], e) && !hasFold(g.names(), e) {
					r := route("", e)
					all[jsonStr(r)] = r
				}
			}
			for _, p := range g.products {
				for _, e := range append(slices.Clone(p.exes), exeBase(p.main)) {
					if e != "" {
						files[strings.ToLower(e)] = true
					}
				}
			}
		}
		ways := L{}
		for _, k := range sortedKeys(anyKeys(all)) {
			ways = append(ways, all[k])
		}
		m := M{"key": g.key, "name": g.name, "family": g.family, "kind": g.kind, "sure": g.sure, "why": g.why, "proof": ToL(g.proof), "count": total, "products": products, "routes": ways,
			"game":    len(g.guards) > 0 || slices.ContainsFunc(g.products, func(p *appProduct) bool { return p.game }),
			"service": total > 0 && !slices.ContainsFunc(g.products, func(p *appProduct) bool { return !p.service || p.menu }),
			"quiet":   total == 0 && !slices.ContainsFunc(g.products, func(p *appProduct) bool { return !p.quiet }),
			"notes":   ToL(gameNotes(g, route, zapret)), "names": ToL(names), "files": len(files), "guards": ToL(uniqStr(g.guards))}
		id, byHand, mixed := in(g)
		for _, w := range ways { // правило, перенесённое по имени файла: программа в своём наборе, хотя запись о ней другая
			if r := Obj(w); id == "" && Str(r["by"]) == "set" && IsMySet(Str(r["id"])) {
				id, mixed = Str(r["id"]), len(ways) > 1
			}
		}
		if id != "" {
			m["set"], m["manual"] = id, byHand
			m["guarded"] = guardOn && slices.Contains(guard, id)
			m["mixed"] = mixed && len(ways) > 1
		}
		out = append(out, m)
	}
	for _, m := range strayApps(groups, extras, apps, route) {
		m["guarded"] = guardOn && slices.Contains(guard, Str(m["set"]))
		out = append(out, m)
	}
	h := fnv.New64a()
	_ = json.NewEncoder(h).Encode(out)
	now := strconv.FormatUint(h.Sum64(), 36)
	if now == rev {
		return M{"rev": now}
	}
	return M{"rev": now, "list": out}
}

func anyKeys(m map[string]M) M {
	out := M{}
	for k := range m {
		out[k] = true
	}
	return out
}

func first(l L) any {
	if len(l) == 0 {
		return nil
	}
	return l[0]
}

// memberOf — в какой набор человек положил программу, добавил ли он её сам и вся ли группа там лежит.
func memberOf(extras M) func(g *appGroup) (id string, byHand, mixed bool) {
	by, hand := map[string]string{}, map[string]bool{}
	for _, id := range sortedKeys(extras) {
		for _, m := range objs(Obj(extras[id])["members"]) {
			by[Str(m["key"])], hand[Str(m["key"])] = id, Truthy(m["manual"])
		}
	}
	return func(g *appGroup) (id string, byHand, mixed bool) {
		if id := by[g.key]; id != "" {
			return id, hand[g.key], false
		}
		n := 0
		for _, p := range g.products {
			if p.guard != "" && len(g.products) > 1 { // у общего античита свои правила, маршрут игры он не определяет
				continue
			}
			n++
			if x := by[p.key]; x != "" {
				mixed = mixed || id != "" && id != x
				if id == "" {
					id, byHand = x, hand[p.key]
				}
			}
		}
		return id, byHand, mixed || id != "" && n > 1
	}
}

// strayApps — программы, для которых маршрут выбран, а на компьютере их нет. Правило действует и видно в списке: его можно изменить и убрать.
func strayApps(groups []*appGroup, extras M, apps []M, route func(path, exe string) M) (out []M) {
	keys, names := map[string]bool{}, map[string]bool{}
	for _, g := range groups {
		if g.kind != "" || !g.sure {
			continue
		}
		keys[g.key] = true
		for _, p := range g.products {
			keys[p.key] = true
		}
		for _, n := range g.names() {
			names[strings.ToLower(n)] = true
		}
	}
	add := func(m M, set string) {
		key, exes := Str(m["key"]), StrList(m["exes"])
		if keys[key] || Truthy(m["byName"]) && slices.ContainsFunc(exes, func(e string) bool { return names[strings.ToLower(e)] || ownerOf(groups, e) != nil }) {
			return
		}
		keys[key] = true
		file, where := strings.Join(StrList(m["files"]), ", "), strings.Join(append(StrList(m["roots"]), StrList(m["store"])...), ", ")
		exe := ""
		if len(exes) > 0 {
			exe = exes[0]
		}
		at := file
		if r := StrList(m["roots"]); at == "" && len(r) > 0 {
			at = r[0] + `\` + exe
		}
		title, here := m["name"], false
		if at == "" { // mstsc.exe, ssh.exe: это части самой Windows, а не пропавшие программы
			if file = windowsExe(exe); file != "" {
				about, _ := fileAbout(file)
				title = OrS(strings.TrimSpace(about), Str(title))
				at, here = file, true
			}
		}
		row := M{"key": key, "name": title, "family": "", "here": here, "names": ToL([]string{strings.ToLower(exe)}), "files": 1, "guards": L{}, "kind": "", "sure": true, "why": "", "proof": L{}, "count": 0, "routes": L{route(at, exe)}, "game": IsAntiCheatGame(exe), "service": false, "quiet": false, "notes": L{},
			"stray": true, "manual": Truthy(m["byName"]) || Truthy(m["manual"]), "exes": ToL(exes),
			"products": L{M{"key": key, "name": title, "main": file, "where": OrS(file, where, strings.Join(exes, ", ")), "procs": L{}, "game": false, "sources": L{}}}}
		if set != "" {
			row["set"] = set
		}
		out = append(out, row)
	}
	for _, id := range sortedKeys(extras) {
		for _, m := range objs(Obj(extras[id])["members"]) {
			add(m, id)
		}
	}
	for _, a := range apps {
		if m := nameMember(Str(a["exe"]), Str(a["path"])); m != nil {
			add(m, "")
		}
	}
	return out
}

// gameNotes — о чём предупредить у игры с античитом. UniConnect ничего не меняет ни в игре, ни в античите: маршрут выбирает человек.
func gameNotes(g *appGroup, route func(path, exe string) M, zapret bool) (out []string) {
	guarded := slices.ContainsFunc(g.procs(), func(p groupedProc) bool { return p.kind == "anticheat" || IsAntiCheatGame(p.exe) })
	if !guarded || g.kind != "" {
		return
	}
	ways := map[string]bool{}
	for _, p := range g.procs() {
		if !p.guest {
			ways[Str(route(p.path, p.exe)["to"])] = true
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
