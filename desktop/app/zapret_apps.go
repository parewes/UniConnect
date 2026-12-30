package app

import (
	"os"
	"slices"
	"strings"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Программы во вкладке Zapret — тот же список групп, что в «Приложениях», только с ползунком. Обход работает по именам файлов, поэтому ползунок
// отмечает сразу все файлы группы, а новый помощник этой программы добавляется сам.

// looseExes — имена файлов, которые человек выбрал раньше: в правилах «Приложений», в наборах и в Zapret. Под mu.
func (b *Backend) looseExes() (out []string) {
	for _, x := range Obj(b.settings()["setExtras"]) {
		for _, m := range objs(Obj(x)["members"]) {
			if Truthy(m["byName"]) {
				out = append(out, StrList(m["exes"])...)
			}
		}
	}
	for _, a := range objs(b.state["apps"]) {
		out = append(out, Str(a["exe"]))
	}
	for _, c := range objs(Path(b.state, "zapret", "custom")) {
		out = append(out, Str(c["exe"]))
	}
	return uniqStr(out)
}

// kinOf — чьи это файлы: те, которых сейчас не видно, но имя которых начинается с названия программы.
func kinOf(groups []*appGroup, loose []string) map[*appGroup][]string {
	out := map[*appGroup][]string{}
	for _, e := range loose {
		if g := ownerOf(groups, e); g != nil {
			out[g] = append(out[g], e)
		}
	}
	return out
}

func hasFold(list []string, s string) bool {
	return slices.ContainsFunc(list, func(x string) bool { return strings.EqualFold(x, s) })
}

// ZapretApps — включить или выключить обход для строк списка. Строки, которых на компьютере нет, приходят ключом «exe:имя».
func (b *Backend) ZapretApps(keys []string, on bool) error {
	groups := b.groupsNow(true)
	b.mu.Lock()
	kin := kinOf(groups, b.looseExes())
	cfg := CopyM(b.state["zapret"])
	b.mu.Unlock()
	custom, presets := objs(cfg["custom"]), M{}
	for _, key := range keys {
		var names []string
		var g *appGroup
		for _, x := range groups {
			if x.key == key && x.kind == "" && x.sure {
				g = x
			}
		}
		if g != nil {
			names = uniqStr(append(g.ownExes(), kin[g]...))
		} else if e, ok := strings.CutPrefix(key, "exe:"); ok {
			names = []string{e}
		}
		if !on {
			custom = slices.DeleteFunc(custom, func(c M) bool { return hasFold(names, Str(c["exe"])) || g != nil && Str(c["group"]) == key })
		}
		for _, p := range zapretPresets { // у Roblox есть свои сайты и подсеть: они включаются вместе с программой
			if p.hidden && slices.ContainsFunc(names, func(n string) bool { return hasFold(p.exes, n) }) {
				presets[p.id] = on
				names = slices.DeleteFunc(names, func(n string) bool { return hasFold(p.exes, n) })
			}
		}
		if on {
			custom = zapretAdd(custom, g, names, false)
		}
	}
	return b.SetZapret(M{"custom": toL(custom), "presets": presets})
}

func zapretAdd(custom []M, g *appGroup, names []string, manual bool) []M {
	for _, n := range names {
		i := slices.IndexFunc(custom, func(c M) bool { return strings.EqualFold(Str(c["exe"]), n) })
		if i < 0 {
			custom = append(custom, M{"name": strings.TrimSuffix(n, ".exe"), "exe": n, "domains": L{}, "enabled": true})
			i = len(custom) - 1
		}
		custom[i]["enabled"] = true
		if g != nil {
			custom[i]["group"] = g.key
			for _, p := range g.products {
				if strings.EqualFold(exeBase(p.main), n) {
					custom[i]["path"] = p.main
				}
			}
		}
		if manual {
			custom[i]["manual"] = true
		}
	}
	return custom
}

// ZapretFiles — программы, которые человек указал сам: файлом или именем. Если программа есть в списке, отмечается вся её строка.
func (b *Backend) ZapretFiles(files []string) (int, error) {
	var names, paths []string
	for _, f := range files {
		if file, exe, ok := givenFile(f); ok {
			if _, err := os.Stat(file); err == nil && strings.Contains(file, `\`) {
				b.disc.meet(file, exe)
			}
			names, paths = append(names, exe), append(paths, file)
		}
	}
	if len(names) == 0 {
		return 0, nil
	}
	groups := b.groupsNow(true)
	b.mu.Lock()
	custom := objs(CopyM(b.state["zapret"])["custom"])
	b.mu.Unlock()
	presets := M{}
	for i, n := range names {
		g := ownerOf(groups, n)
		if g == nil {
			custom = zapretAdd(custom, nil, []string{n}, true)
			if strings.Contains(paths[i], `\`) {
				custom[slices.IndexFunc(custom, func(c M) bool { return strings.EqualFold(Str(c["exe"]), n) })]["path"] = paths[i]
			}
			continue
		}
		list := uniqStr(append(g.ownExes(), n))
		for _, p := range zapretPresets {
			if p.hidden && hasFold(p.exes, n) {
				presets[p.id] = true
				list = slices.DeleteFunc(list, func(n string) bool { return hasFold(p.exes, n) })
			}
		}
		custom = zapretAdd(custom, g, list, true)
	}
	return len(names), b.SetZapret(M{"custom": toL(custom), "presets": presets})
}

// growZapret — у отмеченной программы появился новый файл: обход берёт и его.
func (b *Backend) growZapret(groups []*appGroup) {
	b.mu.Lock()
	custom := objs(CopyM(b.state["zapret"])["custom"])
	b.mu.Unlock()
	was := len(custom)
	for _, g := range groups {
		if g.kind == "" && g.sure && slices.ContainsFunc(custom, func(c M) bool { return Str(c["group"]) == g.key }) {
			custom = zapretAdd(custom, g, slices.DeleteFunc(g.ownExes(), func(n string) bool {
				return slices.ContainsFunc(zapretPresets, func(p zPreset) bool { return p.hidden && hasFold(p.exes, n) })
			}), false)
		}
	}
	if len(custom) > was {
		_ = b.SetZapret(M{"custom": toL(custom)})
	}
}

// givenFile — что ввёл человек: полный путь или имя, с кавычками, с .exe и без.
func givenFile(f string) (file, exe string, ok bool) {
	file = strings.Trim(strings.TrimSpace(f), `"`)
	exe = exeBase(file)
	if !strings.Contains(exe, ".") {
		exe += ".exe"
	}
	return file, exe, !strings.ContainsAny(exe, `/:*?"<>|`) && len(exe) >= 5
}

// meet — программа, которой нет в каталоге, но на которую показали: она остаётся в списке.
func (d *discovery) meet(file, exe string) string {
	key, root, store, known := d.find(file)
	if known == nil {
		a := &knownApp{key: key, name: strings.TrimSuffix(exe, ".exe"), store: store, main: file, exes: []string{exe}, sources: []string{"Запускалась"}}
		if root != "" {
			a.roots = []string{root}
		} else if store == "" {
			a.file = file
		}
		d.remember(a)
	}
	return key
}
