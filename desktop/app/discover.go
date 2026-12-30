package app

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Распознавание программ. Что установлено, говорят реестр, пакеты Microsoft Store, меню «Пуск», Steam и Epic; что запущено — список
// процессов. Приложение — это папка (или пакет Store), а не имя файла: всё, что лежит в ней, принадлежит ему, и новая версия или новый
// помощник попадают туда сами. Имя файла без подписи издателя ничего не доказывает.
//
// Ничего не сканируется впустую: каталог читается один раз и потом, когда Windows сообщает об установке или удалении; процессы — по
// списку, и изучаются только новые; подпись файла проверяется один раз, пока файл не изменился.

// installedApp — одна запись о программе из любого источника.
type installedApp struct {
	name, publisher string
	root            string // папка установки, если источник её знает
	exe             string // главный файл
	store           string // «Имя_издатель» пакета Store
	source          string
	game            bool
	launch          bool // её запускает человек, хотя ярлыка с путём нет
}

// knownApp — программа в каталоге.
type knownApp struct {
	key, name string
	roots     []string
	store     string
	file      string // программа из одного файла: папки у неё нет
	main      string // главный файл: по нему значок и подпись
	exes      []string
	publisher string
	sources   []string
	game      bool
	menu      bool     // есть в меню «Пуск»: человек её запускает сам
	split     bool     // внутри папки лежат другие программы: roots — только её собственные части
	files     []string // программы прямо в такой папке
	guard     string   // это античит (appbrands.go)
	guarded   []string // античиты в папке игры
}

// discovery — каталог и то, что известно о файлах.
type discovery struct {
	mu      sync.Mutex
	apps    map[string]*knownApp
	roots   []string             // папки установки, длинные раньше: своя папка внутри чужой важнее
	seen    map[string]*knownApp // программы, которых нет в каталоге, но которые запускали (portable)
	at      time.Time
	version int // растёт с каждым изменением
	saved   int
	paths   sync.Map // файлы, которые уже видели среди запущенных
}

func newDiscovery() *discovery {
	return &discovery{apps: map[string]*knownApp{}, seen: map[string]*knownApp{}}
}

// broadDirs — папки, в которых лежат чужие друг другу программы. Набор «вся эта папка» захватил бы лишнее.
var broadDirs = []string{"common files", "windowsapps", "package cache", "microsoft", "packages", "temp", "tmp", "npm", "local", "locallow", "roaming", "bin", "scripts", "shims"}

// okRoot — можно ли считать папку папкой одного приложения.
func okRoot(dir string) bool {
	dir = strings.TrimRight(strings.ReplaceAll(dir, "/", `\`), `\`)
	if up, base, ok := cutPath(dir); ok && slices.Contains([]string{"bin", "scripts"}, strings.ToLower(base)) && strings.Count(up, `\`) > 1 && okRoot(up) {
		return true // своя bin внутри папки программы
	}
	parts := strings.Split(dir, `\`)
	if len(parts) < 2 || len(parts[0]) != 2 || parts[0][1] != ':' {
		return false
	}
	low := strings.Split(strings.ToLower(dir), `\`)[1:]
	from := 0
	switch {
	case low[0] == "windows" || strings.HasPrefix(low[0], "$") || low[0] == "system volume information" || low[0] == "perflogs":
		return false
	case low[0] == "program files" || low[0] == "program files (x86)" || low[0] == "programdata":
		from = 1
	case low[0] == "users":
		if len(low) < 4 || strings.HasPrefix(low[2], ".") { // C:\Users\имя\.local, .cargo — там программы кого угодно
			return len(low) > 4 && !slices.Contains(broadDirs, low[len(low)-1])
		}
		from = 3
		if low[2] == "appdata" {
			from = 4
			if len(low) > 4 && low[3] == "local" && low[4] == "programs" {
				from = 5
			}
		} else if slices.Contains(loosePlaces, low[2]) && len(low) == 3 {
			return false
		}
	}
	return len(low) > from && !slices.Contains(broadDirs, low[len(low)-1]) && !slices.Contains(loosePlaces, low[len(low)-1])
}

func cutPath(dir string) (up, base string, ok bool) {
	i := strings.LastIndex(dir, `\`)
	if i < 0 {
		return "", dir, false
	}
	return dir[:i], dir[i+1:], true
}

var reVersionRoot = regexp.MustCompile(`(?i)^(version-\w+|versions|(app-|v)?\d+(\.\d+)+([._-]\w+)*)$`)

// winPath — путь Windows в одном виде. Riot записывает в реестр «C:/Riot Games/Riot Client/»: без этого та же папка считалась бы другой.
func winPath(p string) string {
	if p = strings.TrimSpace(p); len(p) > 2 && p[1] == ':' {
		return strings.TrimRight(strings.ReplaceAll(p, "/", `\`), `\`)
	}
	return p
}

// uniqPath — без повторов, регистр не важен.
func uniqPath(list []string) (out []string) {
	for _, p := range list {
		if !hasFold(out, p) {
			out = append(out, p)
		}
	}
	return
}

// steadyRoot — папка программы без номера версии: Roblox\Versions\version-52ce… → Roblox. Иначе после обновления это была бы другая программа.
func steadyRoot(dir string) string {
	dir = strings.TrimRight(dir, `\`)
	for {
		up, base, ok := cutPath(dir)
		if !ok || !reVersionRoot.MatchString(base) || !okRoot(up) {
			return dir
		}
		dir = up
	}
}

// splitRoot — в папке программы лежат и чужие (Steam и его игры, Epic Games и Fortnite). Своими остаются части без чужих папок.
func splitRoot(root string, inner []string) (roots, files []string) {
	list, err := os.ReadDir(root)
	if err != nil {
		return nil, nil
	}
	for _, e := range list {
		full := root + `\` + e.Name()
		low := strings.ToLower(full)
		switch {
		case !e.IsDir():
			if strings.HasSuffix(low, ".exe") && !reJunk.MatchString(e.Name()) {
				files = append(files, full)
			}
		case slices.ContainsFunc(inner, func(r string) bool { return r == low || strings.HasPrefix(r, low+`\`) }) || !okRoot(full):
		default:
			var found []foundExe
			budget := 2000
			listExes(full, 0, 4, &found, &budget)
			if len(found) > 0 {
				roots = append(roots, full)
			}
		}
	}
	return
}

// rootOf — папка приложения, которому принадлежит файл; «» — файл сам по себе.
func (d *discovery) rootOf(path string) string {
	low := strings.ToLower(strings.ReplaceAll(path, "/", `\`))
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, r := range d.roots {
		if strings.HasPrefix(low, r+`\`) {
			return path[:len(r)]
		}
	}
	if r := installRoot(path); r != "" && okRoot(r) {
		return r
	}
	return ""
}

var reAppVersion = regexp.MustCompile(`(?i)[\s,-]*(\(?(x64|x86|64-bit|32-bit|user|remove only|build)\)?|\(?v?\d+(\.\d+){1,4}\w*\)?|version\s*\d\S*)\s*$`)

// cleanName — «7-Zip 24.08 (x64)» → «7-Zip»: версия меняется, а программа та же.
func cleanName(s string) string {
	s = strings.TrimSpace(s)
	for range 4 {
		n := strings.TrimRight(reAppVersion.ReplaceAllString(s, ""), " ,-–")
		if n == s || len([]rune(n)) < 2 {
			break
		}
		s = n
	}
	if i := strings.LastIndex(s, "("); i > 1 && !strings.Contains(s[i:], ")") { // «IDLE (Python 3.12 64-bit)» → «IDLE»
		s = strings.TrimSpace(s[:i])
	}
	return s
}

// Steam продаёт не только игры, а в своих файлах этого не пишет
var steamTools = []string{"3dmark", "aseprite", "blender", "borderless gaming", "crosshair x", "displayfusion", "fps monitor", "gimp", "godot", "krita", "lossless scaling", "obs studio", "rpg maker", "sharex", "soundpad",
	"source filmmaker", "steamvr", "voicemod", "vtube studio", "wallpaper engine"}

func steamTool(name string) bool {
	return slices.ContainsFunc(steamTools, func(s string) bool { return strings.HasPrefix(strings.ToLower(name), s) })
}

// learn — собрать каталог из записей всех источников.
func (d *discovery) learn(list []installedApp) {
	apps := map[string]*knownApp{}
	var roots []string
	list = slices.Clone(list)
	for i, x := range list { // сначала папки: по ним решается, чей файл
		x.root, x.exe = steadyRoot(winPath(x.root)), winPath(x.exe)
		list[i] = x
		if x.root != "" && okRoot(x.root) {
			roots = append(roots, strings.ToLower(strings.TrimRight(x.root, `\`)))
		}
	}
	roots = uniqStr(roots)
	sort.Slice(roots, func(i, j int) bool {
		return len(roots[i]) > len(roots[j]) || len(roots[i]) == len(roots[j]) && roots[i] < roots[j]
	})
	d.mu.Lock()
	d.roots = roots
	d.mu.Unlock()
	rank := map[string]int{"Steam": 5, "Epic Games": 5, "Microsoft Store": 4, "Меню «Пуск»": 3, "Установленные": 2}
	best, titles := map[string]int{}, map[string][]string{}
	for _, x := range list {
		var key, root, file string
		switch {
		case x.store != "":
			key = "store:" + strings.ToLower(x.store)
		default:
			if x.root != "" && okRoot(x.root) {
				root = strings.TrimRight(x.root, `\`)
			} else if x.exe != "" {
				root = d.rootOf(x.exe)
			}
			if root != "" {
				key = "dir:" + strings.ToLower(root)
			} else if x.exe != "" && !isWindowsFile(x.exe) {
				file = x.exe
				key = "file:" + strings.ToLower(file)
			} else {
				continue
			}
		}
		a := apps[key]
		if a == nil {
			a = &knownApp{key: key, store: x.store, file: file}
			if root != "" {
				a.roots = []string{root}
			}
			apps[key] = a
		}
		// в папке несколько ярлыков (PuTTY, PuTTYgen, PSFTP): главный тот, что назван как сама папка
		own := func(name string) bool {
			return root != "" && strings.EqualFold(strings.ReplaceAll(name, " ", ""), strings.ReplaceAll(root[strings.LastIndex(root, `\`)+1:], " ", ""))
		}
		if r := rank[x.source]; x.name != "" && (r > best[key] || r == best[key] && own(x.name) && !own(a.name)) {
			if r == best[key] && x.exe != "" {
				a.main = x.exe
			}
			a.name, best[key] = cleanName(x.name), r
		}
		if x.name != "" && x.source != "Античит" {
			titles[key] = append(titles[key], x.name)
		}
		if x.exe != "" && (x.source == "Античит" || !reJunk.MatchString(exeBase(x.exe))) {
			if a.main == "" || x.source == "Меню «Пуск»" && !a.menu {
				a.main = x.exe
			}
			a.exes = uniqStr(append(a.exes, exeBase(x.exe)))
		}
		a.publisher = OrS(a.publisher, x.publisher)
		a.game = a.game || x.game
		a.menu = a.menu || x.launch || x.source == "Меню «Пуск»" || x.source == "Microsoft Store" && x.exe != "" || x.source == "Steam" || x.game
		if x.source != "" && !slices.Contains(a.sources, x.source) {
			a.sources = append(a.sources, x.source)
		}
	}
	for k, a := range apps { // драйверы, обновления и пакеты без единой программы человеку не нужны
		if a.main == "" && !a.game && a.store == "" {
			delete(apps, k)
		} else if a.name == "" {
			a.name = strings.TrimSuffix(exeBase(a.main), filepath.Ext(a.main))
			if len(a.roots) > 0 {
				_, a.name, _ = cutPath(a.roots[0])
			}
		}
	}
	for k, a := range apps {
		for _, e := range append(slices.Clone(a.exes), exeBase(a.main)) {
			a.guard = OrS(a.guard, guardOf(e))
		}
		if len(a.roots) == 0 {
			continue
		}
		root := a.roots[0]
		// ярлыков несколько и все начинаются с имени папки (Roblox Player, Roblox Studio): это части одной программы
		_, folder, _ := cutPath(root)
		if t := titles[k]; len(uniqStr(t)) > 1 && plainName(folder) != "" && !slices.ContainsFunc(t, func(n string) bool { return !strings.HasPrefix(plainName(n), plainName(folder)) }) {
			a.name = folder
		}
		low := strings.ToLower(root)
		var inner []string
		for _, r := range roots {
			if strings.HasPrefix(r, low+`\`) {
				inner = append(inner, r)
			}
		}
		if len(inner) > 0 {
			if r, f := splitRoot(root, inner); len(r)+len(f) > 0 {
				a.split, a.roots, a.files = true, r, f
			}
		}
		if a.guard == "" && !a.split {
			depth, budget := 2, 400
			if a.game {
				depth, budget = 5, 5000
			}
			a.guarded = guardsIn(root, depth, budget)
			a.game = a.game || len(a.guarded) > 0 // античит рядом с программой — это игра, где бы она ни была куплена
		}
	}
	d.mu.Lock()
	d.apps, d.at = apps, time.Now()
	d.version++
	d.mu.Unlock()
}

// find — приложение, которому принадлежит файл: из каталога или новое, увиденное впервые.
func (d *discovery) find(path string) (key, root, store string, known *knownApp) {
	if name, publisher := storePackage(path); name != "" {
		store = name + "_" + publisher
		key = "store:" + strings.ToLower(store)
	} else if root = d.rootOf(path); root != "" {
		key = "dir:" + strings.ToLower(root)
	} else {
		key = "file:" + strings.ToLower(path)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if known = d.apps[key]; known == nil {
		known = d.seen[key]
	}
	return
}

// remember — программа запускалась, но в каталоге её нет: portable или из своей папки. Она остаётся в списке и после закрытия.
func (d *discovery) remember(a *knownApp) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.apps[a.key] != nil {
		return
	}
	if old := d.seen[a.key]; old != nil {
		if n := len(old.exes); len(uniqStr(append(old.exes, a.exes...))) == n {
			return
		}
		a.exes = uniqStr(append(old.exes, a.exes...))
	}
	if len(d.seen) < 400 {
		d.seen[a.key] = a
		d.version++
	}
}

// guardedExes — файлы игр, которые охраняет античит.
func guardedExes(groups []*appGroup) (out []string) {
	for _, g := range groups {
		if len(g.guards) > 0 {
			out = append(out, g.ownExes()...)
		}
	}
	return uniqStr(out)
}

func (d *discovery) all() []*knownApp {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]*knownApp, 0, len(d.apps)+len(d.seen))
	for _, a := range d.apps {
		out = append(out, a)
	}
	for k, a := range d.seen {
		if d.apps[k] == nil {
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].key < out[j].key })
	return out
}

// ---------- запомненное между запусками ----------

func (d *discovery) load(file string) {
	saved := loadWhole(file)
	for _, x := range objs(saved["seen"]) {
		a := &knownApp{key: Str(x["key"]), name: Str(x["name"]), roots: StrList(x["roots"]), store: Str(x["store"]), file: Str(x["file"]), main: Str(x["main"]), exes: StrList(x["exes"]), sources: []string{"Запускалась"}}
		if a.key != "" && a.name != "" {
			d.seen[a.key] = a
		}
	}
	for k, v := range Obj(saved["signers"]) { // ключ — путь, размер и время файла: изменится файл — подпись проверится заново
		rememberSigner(k, Str(v))
	}
}

func (d *discovery) save(file string) {
	list := L{}
	d.mu.Lock()
	for _, a := range d.seen {
		list = append(list, M{"key": a.key, "name": a.name, "roots": ToL(a.roots), "store": a.store, "file": a.file, "main": a.main, "exes": ToL(a.exes)})
	}
	d.saved = d.version
	d.mu.Unlock()
	_ = saveJSON(file, M{"seen": list, "signers": knownSigners()})
}

// ---------- ярлыки ----------

// linkTarget — куда ведёт ярлык .lnk и с какими параметрами. Читается сам файл: запускать для этого PowerShell незачем.
func linkTarget(b []byte) (target, args string) {
	u32 := func(at int) int {
		if at+4 > len(b) || at < 0 {
			return 0
		}
		return int(binary.LittleEndian.Uint32(b[at:]))
	}
	u16 := func(at int) int {
		if at+2 > len(b) || at < 0 {
			return 0
		}
		return int(binary.LittleEndian.Uint16(b[at:]))
	}
	if len(b) < 76 || u32(0) != 76 {
		return
	}
	flags, at := u32(20), 76
	if flags&1 != 0 { // список идентификаторов оболочки
		at += 2 + u16(at)
	}
	if flags&2 != 0 { // сведения о расположении
		size, head := u32(at), u32(at+4)
		if size <= 0 || at+size > len(b) {
			return
		}
		if u32(at+8)&1 != 0 {
			if off := u32(at + 28); head >= 36 && off > 0 && off < size {
				target = utf16At(b, at+off) + utf16At(b, at+max(0, u32(at+32)))
			} else if off := u32(at + 16); off > 0 && off < size {
				target = ansiAt(b, at+off) + ansiAt(b, at+max(0, u32(at+24)))
			}
		}
		at += size
	}
	text := func() string {
		n := u16(at)
		at += 2
		if flags&128 != 0 {
			end := min(len(b), at+2*n)
			if at >= end {
				return ""
			}
			s := decode16(b[at:end])
			at += 2 * n
			return s
		}
		end := min(len(b), at+n)
		if at >= end {
			return ""
		}
		s := string(b[at:end])
		at += n
		return s
	}
	for _, bit := range []int{4, 8, 16} { // описание, относительный путь, рабочая папка
		if flags&bit != 0 {
			text()
		}
	}
	if flags&32 != 0 {
		args = text()
	}
	if flags&64 != 0 {
		text()
	}
	for at+8 <= len(b) && target == "" { // путь с переменными (%ProgramFiles%\…)
		size := u32(at)
		if size < 8 {
			break
		}
		if u32(at+4) == 0xA0000001 && at+8+260 < len(b) {
			target = expandEnv(utf16At(b, at+8+260))
		}
		at += size
	}
	return
}

func decode16(b []byte) string {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		u = append(u, binary.LittleEndian.Uint16(b[i:]))
	}
	return string(utf16.Decode(u))
}

func utf16At(b []byte, at int) string {
	for end := at; end+1 < len(b); end += 2 {
		if b[end] == 0 && b[end+1] == 0 {
			return decode16(b[at:end])
		}
	}
	return ""
}

func ansiAt(b []byte, at int) string {
	for end := at; end >= 0 && end < len(b); end++ {
		if b[end] == 0 {
			for _, c := range b[at:end] {
				if c >= 128 { // кодировка неизвестна: лучше ничего, чем испорченный путь
					return ""
				}
			}
			return string(b[at:end])
		}
	}
	return ""
}

// ---------- фон ----------

const (
	discoverFirst = 4 * time.Second // не мешать запуску программы и подключению
	discoverPause = 4 * time.Second // установщик меняет реестр много раз подряд: ждём, пока закончит
)

func (b *Backend) discoverFile() string { return filepath.Join(b.DataDir, "apps.json") }

// discoverLoop — каталог программ: сразу после запуска и потом, когда Windows сообщает, что список установленного изменился.
func (b *Backend) discoverLoop() {
	b.disc.load(b.discoverFile())
	time.Sleep(discoverFirst)
	changed := watchInstalled()
	for {
		b.rescanApps()
		if changed == nil {
			return
		}
		<-changed
		for quiet := false; !quiet; {
			select {
			case <-changed:
			case <-time.After(discoverPause):
				quiet = true
			}
		}
	}
}

func (b *Backend) rescanApps() {
	b.safe(func() {
		b.disc.learn(installedApps())
		b.refreshMembers()
		b.disc.save(b.discoverFile())
	})
}

// watchProcesses — появилась программа, которой раньше не было: запомнить её и, если она из набора, дополнить набор. Раз в несколько
// секунд читается только список процессов; изучаются файлы, которых ещё не видели.
func (b *Backend) watchProcesses() {
	fresh := false
	for _, p := range osProcesses() {
		if p.path != "" {
			if _, old := b.disc.paths.LoadOrStore(strings.ToLower(p.path), true); !old {
				fresh = true
			}
		}
	}
	if fresh {
		b.refreshMembers()
	}
	b.disc.mu.Lock()
	dirty := b.disc.version != b.disc.saved
	b.disc.mu.Unlock()
	if dirty {
		b.disc.save(b.discoverFile())
	}
}
