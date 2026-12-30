package app

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Группы собираются сами из того, что нашлось на компьютере: программы одного издателя (по цифровой подписи), части одной программы в
// разных папках, игра вместе со своим античитом. Списков «что с чем показывать» здесь нет, есть только исключения из общего правила.

// издатели, у которых слишком много непохожих программ, и общие подписи, которыми подписывают чужое: одной подписи для группы мало
var broadBrands = []string{"microsoft", "google", "net", "signpath foundation", "open source developer", "certum"}

// слова, которые в названии издателя ничего не значат
var legalWords = []string{"inc", "llc", "ltd", "limited", "co", "corp", "corporation", "company", "gmbh", "ag", "sa", "pte", "pty", "plc", "oy", "ab", "as", "bv", "srl", "sarl", "fz", "opco", "pbc", "ооо", "ао"}

// папки в Program Files, где лежат программы разных издателей
var sharedVendors = []string{"microsoft", "common files", "windows nt", "windowsapps", "google", "epic games", "steam", "steamlibrary", "games", "dotnet", "reference assemblies"}

func brandWords(signer string) (out []string) {
	if i := strings.Index(strings.ToLower(signer), " http"); i > 0 { // «Anomaly Innovations, Inc https://…»
		signer = signer[:i]
	}
	for _, w := range strings.FieldsFunc(signer, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if !slices.Contains(legalWords, strings.ToLower(w)) {
			out = append(out, w)
		}
	}
	return
}

// brandKey — издатель без «Inc.» и «LLC»: у одной фирмы в разных сертификатах они пишутся по-разному.
func brandKey(signer string) string { return strings.ToLower(strings.Join(brandWords(signer), " ")) }

func broadBrand(key string) bool {
	return slices.ContainsFunc(broadBrands, func(b string) bool { return key == b || strings.HasPrefix(key, b+" ") })
}

func plainName(s string) string { return reNorm.ReplaceAllString(strings.ToLower(s), "") }

// brandTitle — издатель для человека: «GIGA-BYTE TECHNOLOGY CO., LTD.» → «Giga-Byte Technology».
func brandTitle(signer string) string {
	if i := strings.Index(strings.ToLower(signer), " http"); i > 0 {
		signer = signer[:i]
	}
	var out []string
	for _, w := range strings.FieldsFunc(signer, func(r rune) bool { return r == ' ' || r == ',' }) {
		if slices.Contains(legalWords, strings.ToLower(strings.Trim(w, "."))) {
			continue
		}
		if len([]rune(w)) > 4 && w == strings.ToUpper(w) {
			low, start := []rune(strings.ToLower(w)), true
			for i, r := range low {
				if start {
					low[i] = unicode.ToUpper(r)
				}
				start = !unicode.IsLetter(r)
			}
			w = string(low)
		}
		out = append(out, w)
	}
	return strings.Join(out, " ")
}

// groupName — как назвать группу: общее имя, общее первое слово («NVIDIA App», «NVIDIA Container» → «NVIDIA») или издатель.
func groupName(names []string, brand string) string {
	count, first := map[string]int{}, map[string]string{}
	same := true
	for _, n := range names {
		same = same && plainName(n) == plainName(names[0])
		w, _, _ := strings.Cut(strings.TrimSpace(n), " ")
		if k := strings.ToLower(w); len([]rune(k)) > 1 {
			if first[k] == "" {
				first[k] = w
			}
			count[k]++
		}
	}
	if same && len(names) > 0 {
		return names[0]
	}
	best := ""
	for _, k := range sortedKeys(anyKeys2(count)) {
		if count[k] > 1 && count[k]*2 >= len(names) && (best == "" || count[k] > count[best]) {
			best = k
		}
	}
	if best != "" {
		return first[best]
	}
	return OrS(brand, names[0])
}

func anyKeys2(m map[string]int) M {
	out := M{}
	for k := range m {
		out[k] = true
	}
	return out
}

// vendorOf — папка издателя: C:\Program Files\Издатель\Программа. Писать в Program Files может только администратор, поэтому это
// доказательство; рядом лежащие папки пользователя им не считаются.
func vendorOf(roots []string) string {
	for _, r := range roots {
		p := strings.Split(strings.ToLower(r), `\`)
		if len(p) >= 4 && strings.HasPrefix(p[1], "program files") && !slices.Contains(sharedVendors, p[2]) {
			return p[2]
		}
	}
	return ""
}

func vendorTitle(g *appGroup) string {
	for _, p := range g.products {
		for _, r := range p.roots {
			if vendorOf([]string{r}) != "" {
				return strings.Split(r, `\`)[2]
			}
		}
	}
	return ""
}

// leafOf — части одной программы в разных папках одного пользователя: Local\Programs\имя и Roaming\имя.
func leafOf(roots []string) string {
	for _, r := range roots {
		p := strings.Split(strings.ToLower(r), `\`)
		if leaf := p[len(p)-1]; len(p) > 5 && p[1] == "users" && p[3] == "appdata" && len(leaf) > 5 && !slices.Contains(innerDirs, leaf) && !slices.Contains(broadDirs, leaf) {
			return p[2] + `\` + leaf
		}
	}
	return ""
}

// joinBrands — собрать программы одного издателя в одну строку. Игры остаются своими строками, браузеры — тоже: маршрут им выбирают отдельно.
func joinBrands(groups map[string]*appGroup, order *[]string, signer func(string) string) {
	type item struct {
		g                           *appGroup
		sign, brand, vendor, leaf   string
		names                       []string
		games, taken, family, alone bool
	}
	var items []*item
	for _, k := range *order {
		g := groups[k]
		if g == nil || g.kind != "" || !g.sure || strings.HasPrefix(k, "name:") {
			continue
		}
		x := &item{g: g}
		f := familyByID(g.family)
		x.family, x.alone = f != nil, f != nil && f.alone
		var roots []string
		for _, p := range g.products {
			x.games = x.games || p.game
			x.taken = x.taken || p.guard != "" // античит присоединяется к игре, а не к издателю
			x.names = append(x.names, p.name)
			roots = append(roots, p.roots...)
			if x.sign == "" && p.main != "" {
				x.sign = signer(p.main)
			}
		}
		if x.alone || (x.taken || x.games) && !x.family {
			continue
		}
		x.brand = brandKey(x.sign)
		if !x.family {
			x.vendor, x.leaf = vendorOf(roots), leafOf(roots)
		}
		items = append(items, x)
	}
	parent := map[*item]*item{}
	var top func(x *item) *item
	top = func(x *item) *item {
		if parent[x] == nil {
			return x
		}
		return top(parent[x])
	}
	join := func(by func(x *item) string, signed bool) {
		at := map[string][]*item{}
		var keys []string
		for _, x := range items {
			if k := by(x); k != "" {
				if at[k] == nil {
					keys = append(keys, k)
				}
				at[k] = append(at[k], x)
			}
		}
		for _, k := range keys {
			list, brands := at[k], map[string]bool{}
			for _, x := range list {
				if x.brand != "" {
					brands[x.brand] = true
				}
			}
			if !signed && len(brands) > 1 { // папка одна, а издатели разные: это просто полка
				continue
			}
			for _, x := range list[1:] {
				a, b := top(list[0]), top(x)
				if a == b {
					continue
				}
				if b.family { // семья остаётся главной: у неё известный ключ
					a, b = b, a
				}
				if a.family && b.family {
					continue
				}
				parent[b] = a
			}
		}
	}
	join(func(x *item) string {
		if x.brand == "" {
			return ""
		}
		if broadBrand(x.brand) {
			if x.family {
				return ""
			}
			return x.brand + "|" + plainName(x.g.name) // у Microsoft — только одинаково названные части
		}
		return x.brand
	}, true)
	join(func(x *item) string { return x.vendor }, false)
	join(func(x *item) string { return x.leaf }, false)

	at := map[*item][]*item{}
	for _, x := range items {
		at[top(x)] = append(at[top(x)], x)
	}
	for _, x := range items {
		list := at[x]
		if len(list) < 2 {
			continue
		}
		var names, proof []string
		sign := ""
		for _, y := range list {
			names = append(names, y.names...)
			sign = OrS(sign, y.sign)
		}
		if sign != "" {
			proof = append(proof, "издатель по подписи: "+sign)
		}
		main := x.g
		if !x.family {
			key := "brand:" + OrS(brandKey(sign), x.vendor, x.leaf)
			if broadBrand(brandKey(sign)) {
				key += ":" + plainName(x.g.name)
			}
			title := brandTitle(sign)
			if x.vendor != "" && !slices.ContainsFunc(list, func(y *item) bool { return y.vendor != x.vendor }) {
				title = vendorTitle(x.g) // все в одной папке издателя: Program Files\Gigabyte
			}
			main = &appGroup{key: key, name: groupName(names, title), sure: true, proof: proof}
			(*order)[slices.Index(*order, x.g.key)] = key
			groups[key] = main
		}
		for _, y := range list {
			if y.g == main {
				continue
			}
			main.products = append(main.products, y.g.products...)
			delete(groups, y.g.key)
		}
		if x.family {
			main.proof = uniqStr(append(main.proof, proof...))
		}
	}
	*order = slices.DeleteFunc(*order, func(k string) bool { return groups[k] == nil })
}

// ---------- античиты ----------

// antiCheat — как узнать античит: его собственные процессы, папка установки и то, что он оставляет в папке игры.
type antiCheat struct {
	id, name string
	exes     []string
	dirs     []string // от Program Files, с главным файлом
	marks    *regexp.Regexp
}

var antiCheats = []antiCheat{
	{"vanguard", "Vanguard", []string{"vgc.exe", "vgtray.exe", "vgm.exe"}, []string{`Riot Vanguard\vgtray.exe`}, nil},
	{"eac", "Easy Anti-Cheat", []string{"easyanticheat.exe", "easyanticheat_eos.exe", "start_protected_game.exe"}, []string{`EasyAntiCheat_EOS\EasyAntiCheat_EOS.exe`, `EasyAntiCheat\EasyAntiCheat.exe`},
		regexp.MustCompile(`(?i)^(easyanticheat(_\w+)?(\.exe|\.dll)?|start_protected_game\.exe|.*_eac(_eos)?\.exe)$`)},
	{"battleye", "BattlEye", []string{"beservice.exe", "beservice_x64.exe"}, []string{`Common Files\BattlEye\BEService.exe`, `Common Files\BattlEye\BEService_x64.exe`}, regexp.MustCompile(`(?i)^(battleye|be(service|client)(_x64)?\.(exe|dll)|.*_be\.exe)$`)},
	{"faceit", "FACEIT AC", []string{"faceitservice.exe", "faceitclient.exe"}, []string{`FACEIT AC\faceitclient.exe`}, nil},
	{"ea", "EA AntiCheat", []string{"eaanticheat.gameservice.exe"}, []string{`EA\AC\EAAntiCheat.GameService.exe`}, regexp.MustCompile(`(?i)^eaanticheat\..*\.exe$`)},
	{"ace", "Anti-Cheat Expert", []string{"sguardsvc64.exe", "sguard64.exe"}, []string{`AntiCheatExpert\SGuard\x64\SGuardSvc64.exe`}, regexp.MustCompile(`(?i)^(anticheatexpert|ace-[\w-]+\.(sys|dll|exe))$`)},
	{"gameguard", "nProtect GameGuard", nil, nil, regexp.MustCompile(`(?i)^(gameguard|gamemon(64)?\.des)$`)},
	{"xigncode", "XIGNCODE3", nil, nil, regexp.MustCompile(`(?i)^(xigncode3?|x3\.xem)$`)},
	{"hoyo", "HoYoKProtect", nil, nil, regexp.MustCompile(`(?i)^(hoyokprotect|mhyprot\w*)\.sys$`)},
}

func antiCheatByID(id string) *antiCheat {
	for i := range antiCheats {
		if antiCheats[i].id == id {
			return &antiCheats[i]
		}
	}
	return nil
}

func guardName(id string) string {
	if a := antiCheatByID(id); a != nil {
		return a.name
	}
	return ""
}

// guardOf — античит, которому принадлежит файл; «» — это не античит.
func guardOf(exe string) string {
	for _, a := range antiCheats {
		if slices.Contains(a.exes, strings.ToLower(exe)) {
			return a.id
		}
	}
	return ""
}

// guardApps — установленные античиты: сами себя в списке программ Windows они обычно не показывают.
func guardApps() (out []installedApp) {
	for _, a := range antiCheats {
		for _, d := range a.dirs {
			for _, base := range uniqStr([]string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")}) {
				if file := filepath.Join(base, d); base != "" && exists(file) {
					root, _, _ := strings.Cut(d, `\`)
					if strings.HasPrefix(d, `Common Files\`) || strings.HasPrefix(d, `EA\`) {
						root = filepath.Dir(d)
					}
					out = append(out, installedApp{name: a.name, exe: file, root: filepath.Join(base, root), source: "Античит"})
				}
			}
		}
	}
	return
}

// папки с данными игры: античит в них не лежит, а файлов там десятки тысяч
var reGameData = regexp.MustCompile(`(?i)^(content|paks|data|.*_data|movies|assets?|locales?|audio|sounds?|textures|maps|mods|saves?|screenshots|logs|workshop|shadercache|node_modules)$`)

// guardsIn — какие античиты лежат в папке игры.
func guardsIn(root string, maxDepth, budget int) (out []string) {
	level := []string{root}
	for depth := 0; depth <= maxDepth && len(level) > 0; depth++ {
		var next []string
		for _, dir := range level {
			list, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, e := range list {
				if budget--; budget < 0 {
					return
				}
				for _, a := range antiCheats {
					if a.marks != nil && a.marks.MatchString(e.Name()) && !slices.Contains(out, a.id) {
						out = append(out, a.id)
					}
				}
				if e.IsDir() && !reGameData.MatchString(e.Name()) {
					next = append(next, filepath.Join(dir, e.Name()))
				}
			}
		}
		level = next
	}
	sort.Strings(out)
	return
}

// guards — античиты строки: свои процессы, найденное в папке игры и известные пары «игра — античит».
func (g *appGroup) guardIDs(here map[string]bool) (out []string) {
	for _, p := range g.products {
		if p.guard != "" {
			out = append(out, p.guard)
		}
		out = append(out, p.guarded...)
		for _, a := range antiCheats { // FACEIT охраняет CS2, только если он установлен
			if here[a.id] && slices.ContainsFunc(a.exes, func(e string) bool {
				return slices.ContainsFunc(append(slices.Clone(p.exes), exeBase(p.main)), func(x string) bool { return SameAntiCheat(e, x) }) ||
					slices.ContainsFunc(p.procs, func(x groupedProc) bool { return !x.guest && SameAntiCheat(e, x.exe) })
			}) {
				out = append(out, a.id)
			}
		}
	}
	out = uniqStr(out)
	sort.Strings(out)
	return
}

// joinAntiCheat — служба античита работает отдельно от игры, но относится к ней: игра и античит должны выходить в интернет одним путём.
// Поэтому античит показывается в группе игры и попадает в её правило. Один античит на несколько игр — в каждой из них.
func joinAntiCheat(groups map[string]*appGroup, order *[]string) {
	here, own := map[string]bool{}, map[string][]string{}
	for _, k := range *order {
		g := groups[k]
		if g == nil || g.kind != "" || !g.sure {
			continue
		}
		only := g.family == ""
		for _, p := range g.products {
			for _, x := range p.procs {
				if x.kind == "anticheat" {
					p.guard = OrS(p.guard, guardOf(x.exe))
				}
			}
			if p.guard != "" {
				here[p.guard], p.name = true, guardName(p.guard)
			}
			only = only && p.guard != ""
		}
		if only {
			own[k] = g.guardIDs(nil)
		}
	}
	for _, k := range slices.Clone(*order) {
		g := groups[k]
		if g == nil || g.kind != "" || !g.sure || own[k] != nil {
			continue
		}
		ids := g.guardIDs(here)
		for _, id := range ids {
			if a := antiCheatByID(id); a != nil {
				g.guards = append(g.guards, a.name)
			}
		}
		for guard, has := range own {
			if slices.ContainsFunc(has, func(id string) bool { return slices.Contains(ids, id) }) {
				g.products = append(g.products, groups[guard].products...)
				for _, p := range groups[guard].products {
					p.shared = groups[guard].joined // второй раз — значит, у него уже есть другая игра
				}
				groups[guard].joined = true
			}
		}
	}
	*order = slices.DeleteFunc(*order, func(k string) bool {
		g := groups[k]
		// античит без единой игры и не запущен: показывать нечего
		idle := own[k] != nil && len(g.procs()) == 0 && !slices.ContainsFunc(g.products, func(p *appProduct) bool { return p.menu })
		if g != nil && (g.joined || idle) {
			delete(groups, k)
			return true
		}
		return false
	})
}

// ---------- имена файлов ----------

// kin — файл с таким именем относится к этой программе, хотя сейчас его не видно: FortniteLauncher.exe → Fortnite.
func (g *appGroup) kin(exe string) bool {
	if g.kind != "" || !g.sure {
		return false
	}
	base := plainName(strings.TrimSuffix(strings.ToLower(exe), ".exe"))
	return slices.ContainsFunc(append([]string{g.name}, g.productNames()...), func(n string) bool {
		n = plainName(n)
		return len([]rune(n)) > 4 && strings.HasPrefix(base, n)
	})
}

func (g *appGroup) productNames() (out []string) {
	for _, p := range g.products {
		if p.guard == "" {
			out = append(out, p.name)
		}
	}
	return
}

// владелец файла с таким именем среди найденных программ
func ownerOf(groups []*appGroup, exe string) *appGroup {
	for _, g := range groups {
		if g.kind == "" && g.sure && slices.ContainsFunc(g.names(), func(n string) bool { return strings.EqualFold(n, exe) }) {
			return g
		}
	}
	var best *appGroup
	for _, g := range groups {
		if g.kin(exe) && (best == nil || len(g.name) > len(best.name)) {
			best = g
		}
	}
	return best
}

// имена, которые встречаются в разных программах: по ним одним ничего не выбирается
var everyExes = []string{"update.exe", "updater.exe", "crashpad_handler.exe", "elevate.exe", "notification_helper.exe", "launcher.exe", "helper.exe", "service.exe"}

// ownExes — файлы программы, по которым её можно узнать по имени. Античита среди них нет: его Zapret не касается.
func (g *appGroup) ownExes() []string {
	return slices.DeleteFunc(g.names(), func(e string) bool {
		low := strings.ToLower(e)
		return e == "" || IsAntiCheat(e) || slices.Contains(everyExes, low) || slices.Contains(sharedExes, low) || reJunk.MatchString(e)
	})
}
