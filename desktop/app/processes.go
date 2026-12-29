package app

import (
	"slices"
	"sort"
	"strings"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Запущенные процессы для страницы «Приложения»: кто кого запустил, чей это файл и куда сейчас идут его соединения. Только
// чтение: ни в процессы, ни в их память программа не вмешивается.

type procInfo struct {
	pid, parent uint32
	exe, path   string
	born        int64 // время запуска: номер родителя мог достаться другому процессу
}

// Процессы самой Windows: их соединения — это работа системы, и правило по имени svchost.exe задело бы всё сразу.
var systemExes = []string{"system", "registry", "smss.exe", "csrss.exe", "wininit.exe", "winlogon.exe", "services.exe", "lsass.exe", "svchost.exe", "fontdrvhost.exe", "dwm.exe",
	"memory compression", "secure system", "lsaiso.exe", "sihost.exe", "taskhostw.exe", "runtimebroker.exe", "conhost.exe", "dllhost.exe", "spoolsv.exe", "searchindexer.exe", "msmpeng.exe", "wmiprvse.exe", "audiodg.exe", "ctfmon.exe"}

// Общие оболочки: под одним именем файла работают совсем разные программы.
var sharedExes = []string{"node.exe", "python.exe", "pythonw.exe", "java.exe", "javaw.exe", "powershell.exe", "pwsh.exe", "cmd.exe", "wscript.exe", "cscript.exe", "rundll32.exe", "msedgewebview2.exe", "electron.exe", "dotnet.exe"}

// procKind — что это за процесс: «» обычный, system — часть Windows, shared — общая оболочка, anticheat — античит, own — мы сами.
func procKind(exe string, own bool) string {
	low := strings.ToLower(exe)
	switch {
	case own:
		return "own"
	case IsAntiCheat(exe):
		return "anticheat"
	case slices.Contains(systemExes, low):
		return "system"
	case slices.Contains(sharedExes, low):
		return "shared"
	}
	return ""
}

// procTree — процессы в порядке дерева: сразу после родителя идут его потомки, depth — вложенность.
func procTree(list []procInfo) (out []procInfo, depth map[uint32]int) {
	byPID, kids := map[uint32]procInfo{}, map[uint32][]procInfo{}
	for _, p := range list {
		byPID[p.pid] = p
	}
	var roots []procInfo
	for _, p := range list {
		if up, ok := byPID[p.parent]; ok && p.parent != p.pid && p.parent != 0 && (up.born == 0 || p.born == 0 || up.born <= p.born) {
			kids[p.parent] = append(kids[p.parent], p)
		} else {
			roots = append(roots, p)
		}
	}
	order := func(l []procInfo) {
		sort.SliceStable(l, func(i, j int) bool { return strings.ToLower(l[i].exe) < strings.ToLower(l[j].exe) })
	}
	depth = map[uint32]int{}
	seen := map[uint32]bool{}
	var walk func(l []procInfo, d int)
	walk = func(l []procInfo, d int) {
		order(l)
		for _, p := range l {
			if seen[p.pid] {
				continue
			}
			seen[p.pid] = true
			depth[p.pid] = d
			out = append(out, p)
			walk(kids[p.pid], d+1)
		}
	}
	walk(roots, 0)
	return
}

// Processes — список для окна.
func (b *Backend) Processes() L {
	conns := map[string]map[string]int{} // программа → выход → сколько соединений
	for _, c := range b.coreConns() {
		exe := strings.ToLower(Str(c["process"]))
		if conns[exe] == nil {
			conns[exe] = map[string]int{}
		}
		conns[exe][Str(c["outbound"])]++
	}
	list, depth := procTree(osProcesses())
	names := map[uint32]string{}
	for _, p := range list {
		names[p.pid] = p.exe
	}
	out := L{}
	for _, p := range list {
		own := pathInside(p.path, b.RootDir, b.RuntimeDir)
		about, company := fileAbout(p.path)
		m := M{"pid": int(p.pid), "exe": p.exe, "path": p.path, "depth": depth[p.pid], "kind": procKind(p.exe, own), "about": about, "company": company}
		if depth[p.pid] > 0 {
			m["parent"] = names[p.parent]
		}
		if c := conns[strings.ToLower(p.exe)]; c != nil {
			ways := M{}
			for way, n := range c {
				ways[way] = n
			}
			m["conns"] = ways
		}
		out = append(out, m)
	}
	return out
}
