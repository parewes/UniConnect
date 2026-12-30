package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Каталог установленных программ и игр (реестр, меню «Пуск», Steam, Epic) — перенос app/src/appscan.js.

var reJunk = regexp.MustCompile(`(?i)^(unins\w*|uninstall\w*|setup\w*|install\w*|vc_?redist[\w.]*|vcredist[\w.]*|dxsetup|dxwebsetup|crash\w*|unitycrash\w*|ue4prereq\w*|dotnet\w*|redist\w*|cef\w*|helper\w*|updater?|update|squirrel|7z\w*|notification_helper|elevate|createdump|installer\w*|easyanticheat\w*|beclient\w*|battleye\w*)\.exe$`)
var reSkipDir = regexp.MustCompile(`(?i)^(_?redist|__installer|directx|vcredist|eac|easyanticheat|battleye|crashreport\w*|crashpad\w*|engine|\.\w+)$`)
var reTok = regexp.MustCompile(`[^a-z0-9а-яё]+`)
var reNorm = regexp.MustCompile(`[^a-zа-яё0-9]+`)

func exeBase(p string) string {
	s := strings.TrimSpace(p)
	if m := regexp.MustCompile(`^"([^"]*)"`).FindStringSubmatch(s); m != nil {
		s = m[1]
	} else if m := regexp.MustCompile(`(?i)^(.*?\.exe)(\s|$)`).FindStringSubmatch(s); m != nil {
		s = m[1]
	}
	parts := regexp.MustCompile(`[\\/]`).Split(s, -1)
	return strings.TrimSpace(parts[len(parts)-1])
}

type foundExe struct {
	name, full string
	depth      int
}

func listExes(dir string, depth, maxDepth int, out *[]foundExe, budget *int) {
	if depth > maxDepth || *budget <= 0 {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if *budget--; *budget <= 0 {
			return
		}
		full := filepath.Join(dir, e.Name())
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".exe") && !reJunk.MatchString(e.Name()) {
			*out = append(*out, foundExe{e.Name(), full, depth})
		} else if e.IsDir() && !reSkipDir.MatchString(e.Name()) {
			listExes(full, depth+1, maxDepth, out, budget)
		}
	}
}

func tokens(s string) map[string]bool {
	out := map[string]bool{}
	for _, t := range reTok.Split(strings.ToLower(s), -1) {
		if len([]rune(t)) > 2 {
			out[t] = true
		}
	}
	return out
}

var reWin64 = regexp.MustCompile(`(?i)[\\/](binaries[\\/]win64|bin[\\/]win64|win64|x64)[\\/][^\\/]+$`)
var reBadExe = regexp.MustCompile(`(?i)launcher|crash|report|config|benchmark|editor|server|tool|[-_]test\b`)
var reHexName = regexp.MustCompile(`^[0-9A-F]{8}$`)

// namedExe — программа с тем же именем, что в списке Windows («Epic Games Launcher» → EpicGamesLauncher.exe), если Windows назвала только
// папку. Ищем по слоям: в общей папке рядом могут лежать игры на десятки тысяч файлов.
func namedExe(root, name string) string {
	want, level, budget := plainName(cleanName(name)), []string{root}, 6000
	for depth := 0; depth <= 4 && len(level) > 0 && want != ""; depth++ {
		var next []string
		found := ""
		for _, dir := range level {
			list, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, e := range list {
				if budget--; budget < 0 {
					return found
				}
				n := e.Name()
				if !e.IsDir() && strings.EqualFold(filepath.Ext(n), ".exe") && plainName(strings.TrimSuffix(n, filepath.Ext(n))) == want {
					if found == "" || reWin64.MatchString(filepath.Join(dir, n)) { // рядом лежат Win32 и Win64: запускается вторая
						found = filepath.Join(dir, n)
					}
				}
				if e.IsDir() && !reSkipDir.MatchString(n) && !reGameData.MatchString(n) && !strings.EqualFold(n, "steamapps") {
					next = append(next, filepath.Join(dir, n))
				}
			}
		}
		if found != "" {
			return found
		}
		level = next
	}
	return ""
}

// gameExes — основные процессы игры: exe в корне и «боевой» в Binaries\Win64 (Unreal, Source 2…).
func gameExes(dir, title string) []M {
	var found []foundExe
	budget := 600
	listExes(dir, 0, 3, &found, &budget)
	want := tokens(title + " " + filepath.Base(dir))
	type scored struct {
		foundExe
		s int
	}
	var ranked []scored
	for _, x := range found {
		s := 0
		if strings.Contains(strings.ToLower(x.name), "shipping") {
			s += 6
		}
		if reWin64.MatchString(x.full) {
			s += 3
		}
		if x.depth == 0 {
			s += 2
		}
		hits, other := 0, 0
		for t := range tokens(strings.TrimSuffix(x.name, filepath.Ext(x.name))) {
			if want[t] {
				hits += 3
				continue
			}
			near := false
			for w := range want { // «OBS Studio» → obs64.exe
				near = near || strings.HasPrefix(t, w)
			}
			if near {
				hits += 2
			} else {
				other++ // obs-ffmpeg-mux.exe — помощник, а не сама программа
			}
		}
		if hits > 0 {
			s += max(0, hits-other)
		}
		if reBadExe.MatchString(x.name) {
			s -= 4
		}
		if s > 0 {
			ranked = append(ranked, scored{x, s})
		}
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].s != ranked[j].s {
			return ranked[i].s > ranked[j].s
		}
		return ranked[i].depth < ranked[j].depth
	})
	seen := map[string]bool{}
	out := []M{}
	for _, x := range ranked {
		k := strings.ToLower(x.name)
		if !seen[k] {
			seen[k] = true
			out = append(out, M{"exe": x.name, "path": x.full})
		}
		if len(out) >= 3 {
			break
		}
	}
	return out
}

var reIconIndex = regexp.MustCompile(`,\s*-?\d+$`)
var reAppxExe = regexp.MustCompile(`(?i)<Application\s[^>]*Executable="([^"]+\.exe)"`)
var reVdfPath = regexp.MustCompile(`(?i)"path"\s+"([^"]+)"`)

func acfField(text, k string) string {
	m := regexp.MustCompile(`(?i)"` + k + `"\s+"([^"]*)"`).FindStringSubmatch(text)
	if m == nil {
		return ""
	}
	return m[1]
}

func steamGames(root string) []M {
	libs := []string{root}
	if b, err := os.ReadFile(filepath.Join(root, "steamapps", "libraryfolders.vdf")); err == nil {
		for _, m := range reVdfPath.FindAllStringSubmatch(string(b), -1) {
			libs = append(libs, strings.ReplaceAll(m[1], `\\`, `\`))
		}
	}
	var games []M
	for _, lib := range uniqStr(libs) {
		apps := filepath.Join(lib, "steamapps")
		entries, err := os.ReadDir(apps)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !regexp.MustCompile(`(?i)^appmanifest_\d+\.acf$`).MatchString(e.Name()) {
				continue
			}
			b, err := os.ReadFile(filepath.Join(apps, e.Name()))
			if err != nil {
				continue
			}
			name, dir := acfField(string(b), "name"), acfField(string(b), "installdir")
			if name == "" || dir == "" || regexp.MustCompile(`(?i)^(Steamworks Common|Steam Linux Runtime|Proton)`).MatchString(name) {
				continue
			}
			if ex := gameExes(filepath.Join(apps, "common", dir), name); len(ex) > 0 {
				games = append(games, M{"name": name, "source": "Steam", "kind": "game", "exe": ex[0]["exe"], "path": ex[0]["path"], "exes": exesOf(ex), "root": filepath.Join(apps, "common", dir)})
			}
		}
	}
	return games
}

func exesOf(l []M) L {
	out := L{}
	for _, x := range l {
		out = append(out, x["exe"])
	}
	return out
}

func epicGames(dir string) []M {
	var games []M
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	for _, e := range entries {
		if !strings.HasSuffix(strings.ToLower(e.Name()), ".item") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		var m M
		if err != nil || json.Unmarshal(b, &m) != nil || Str(m["DisplayName"]) == "" || Str(m["InstallLocation"]) == "" {
			continue
		}
		loc := Str(m["InstallLocation"])
		launch := ""
		if le := Str(m["LaunchExecutable"]); le != "" {
			launch = filepath.Join(loc, le)
		}
		extra := gameExes(loc, Str(m["DisplayName"]))
		var exes []string
		if launch != "" {
			exes = append(exes, exeBase(launch))
		}
		for _, x := range extra {
			exes = append(exes, Str(x["exe"]))
		}
		exes = uniqStr(exes)
		if len(exes) > 3 {
			exes = exes[:3]
		}
		if len(exes) == 0 {
			continue
		}
		p := launch
		if p == "" && len(extra) > 0 {
			p = Str(extra[0]["path"])
		}
		games = append(games, M{"name": m["DisplayName"], "source": "Epic Games", "kind": "game", "exe": exes[0], "path": p, "exes": ToL(exes), "root": loc})
	}
	return games
}

var reSquirrel = regexp.MustCompile(`(?i)--processStart\s+"?([^"\s]+\.exe)`)
var reNoLink = regexp.MustCompile(`(?i)uninstall|удал|readme|help|справк`)

func appsFromWindows(data M) []M {
	var out []M
	for _, l := range objs(asList(data["links"])) {
		exe := exeBase(Str(l["target"]))
		sq := reSquirrel.FindStringSubmatch(Str(l["args"]))
		if sq != nil {
			exe = sq[1]
		}
		if exe == "" || reJunk.MatchString(exe) || (sq == nil && regexp.MustCompile(`(?i)^(update|squirrel)\.exe$`).MatchString(exe)) || reNoLink.MatchString(Str(l["name"])) {
			continue
		}
		p := Str(l["target"])
		if sq != nil {
			p = ""
		}
		out = append(out, M{"name": l["name"], "exe": exe, "path": p, "source": "Меню Пуск", "kind": "app"})
	}
	for _, p := range objs(asList(data["progs"])) {
		icon := regexp.MustCompile(`,\s*-?\d+$`).ReplaceAllString(Str(p["icon"]), "")
		icon = strings.Trim(icon, `"`)
		if !strings.HasSuffix(strings.ToLower(icon), ".exe") {
			continue
		}
		exe := exeBase(icon)
		if exe == "" || reJunk.MatchString(exe) {
			continue
		}
		out = append(out, M{"name": p["name"], "exe": exe, "path": icon, "source": "Установленные", "kind": "app"})
	}
	return out
}

func asList(v any) any {
	if v == nil {
		return L{}
	}
	if _, ok := v.(L); ok {
		return v
	}
	return L{v}
}

func mergeApps(list []M) L {
	byExe := map[string]M{}
	var order []string
	for _, a := range list {
		k := strings.ToLower(Str(a["exe"]))
		cur := byExe[k]
		if cur == nil {
			byExe[k] = CopyM(a)
			order = append(order, k)
			continue
		}
		if Str(a["kind"]) == "game" && Str(cur["kind"]) != "game" {
			cur["kind"], cur["source"], cur["name"] = "game", a["source"], a["name"]
		}
		if Str(cur["path"]) == "" && Str(a["path"]) != "" {
			cur["path"] = a["path"]
		}
	}
	names := map[string]int{}
	for _, a := range byExe {
		names[reNorm.ReplaceAllString(strings.ToLower(Str(a["name"])), "")]++
	}
	out := []M{}
	for _, k := range order {
		a := byExe[k]
		a["title"] = a["name"]
		if names[reNorm.ReplaceAllString(strings.ToLower(Str(a["name"])), "")] > 1 {
			a["title"] = Str(a["name"]) + " (" + Str(a["exe"]) + ")"
		}
		out = append(out, a)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(Str(out[i]["title"])) < strings.ToLower(Str(out[j]["title"]))
	})
	return toL(out)
}

var scanMu sync.Mutex
var scanCache struct {
	at   time.Time
	list L
}

func (b *Backend) ScanInstalledApps(force bool) (L, error) {
	scanMu.Lock()
	defer scanMu.Unlock()
	if !force && scanCache.list != nil && time.Since(scanCache.at) < 10*time.Minute {
		return scanCache.list, nil
	}
	all, err := scanInstalledOS()
	if err != nil {
		if scanCache.list != nil {
			return scanCache.list, nil
		}
		return nil, err
	}
	var flat []M
	for _, a := range all {
		flat = append(flat, a)
		ex := Arr(a["exes"])
		for i := 1; i < len(ex); i++ {
			flat = append(flat, M{"name": a["name"], "exe": ex[i], "path": "", "source": a["source"], "kind": "game"})
		}
	}
	scanCache.list, scanCache.at = mergeApps(flat), time.Now()
	return scanCache.list, nil
}

func filesToApps(files []string) L {
	out := L{}
	for _, p := range files {
		e := exeBase(p)
		if e == "" {
			continue
		}
		out = append(out, M{"name": strings.TrimSuffix(e, filepath.Ext(e)), "exe": e, "path": p, "source": "Файл", "kind": "app"})
	}
	return out
}

// appIcons — значки exe: { путь → data:image/png }.
var iconCache sync.Map

func (b *Backend) AppIcons(paths L) M {
	out := M{}
	for i, p := range paths {
		if i >= 300 {
			break
		}
		s := Str(p)
		if s == "" {
			continue
		}
		if v, ok := iconCache.Load(s); ok {
			if v != "" {
				out[s] = v
			}
			continue
		}
		v := fileIconPNG(s)
		iconCache.Store(s, v)
		if v != "" {
			out[s] = v
		}
	}
	return out
}
