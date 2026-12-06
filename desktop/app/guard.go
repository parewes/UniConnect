package app

// Защита от утечек: выбранные программы, наборы и сайты не идут напрямую, когда VPN выключен или упал.
//  • VPN выключен кнопкой (маршруты работают): ядро их блокирует (правила в конфиге, см. Guard в GenInput).
//  • UniConnect не держит подключение (отключено, ядро упало, программа закрыта): программы блокирует
//    брандмауэр Windows по пути к exe — правило остаётся, даже если UniConnect закрыт, и снимается при подключении.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	. "github.com/parewes/UniConnect/desktop/logic"
)

const guardRule = "UniConnect-Guard"

var guardMu sync.Mutex
var guardGen atomic.Int64 // поколение запроса: устаревшая асинхронная установка не перетрёт новую

// guardSelf — сам UniConnect и его ядро. Их нельзя блокировать брандмауэром:
// иначе приложение не сможет поднять VPN, а ядро будет жаловаться на сеть.
func guardSelf(exe string) bool {
	switch strings.ToLower(filepath.Base(exe)) {
	case "uniconnect.exe", "uniconnect-core.exe", "uniconnect-core":
		return true
	}
	return false
}

// guardInput — то, что уходит в генератор конфига: exe программ и записи наборов/сайтов.
func guardInput(g M) M {
	if g == nil || !Truthy(g["on"]) {
		return nil
	}
	var apps []string
	for _, a := range Arr(g["apps"]) {
		if e := Str(Obj(a)["exe"]); e != "" && !guardSelf(e) {
			apps = append(apps, e)
		}
	}
	var entries []string
	if ids := StrList(g["sets"]); len(ids) > 0 {
		chosen := M{}
		for _, id := range ids {
			chosen[id] = "proxy"
		}
		for _, set := range ActiveRuleSets(chosen) {
			entries = append(entries, StrList(set["match"])...)
			apps = append(apps, StrList(set["apps"])...)
		}
	}
	for _, d := range StrList(g["domains"]) {
		d = strings.TrimPrefix(strings.TrimPrefix(d, "https://"), "http://")
		d = strings.Trim(strings.SplitN(d, "/", 2)[0], ". ")
		if d == "" {
			continue
		}
		if strings.Contains(d, ":") && !strings.HasPrefix(d, "geosite:") && !strings.HasPrefix(d, "geoip:") && !strings.HasPrefix(d, "domain:") {
			continue
		}
		if !strings.Contains(d, ":") {
			d = "domain:" + d
		}
		entries = append(entries, d)
	}
	if len(apps) == 0 && len(entries) == 0 {
		return nil
	}
	return M{"apps": ToL(apps), "entries": ToL(entries)}
}

// guardPrograms — пути к exe для брандмауэра (без пути правило не поставить).
func guardPrograms(g M) []string {
	if g == nil || !Truthy(g["on"]) || !isWindows {
		return nil
	}
	var out []string
	for _, a := range Arr(g["apps"]) {
		p := Str(Obj(a)["path"])
		if !strings.Contains(p, `\`) || !strings.HasSuffix(strings.ToLower(p), ".exe") || strings.Contains(p, `"`) || guardSelf(p) {
			continue
		}
		out = append(out, p)
	}
	return uniqStr(out)
}

// guardFirewall — включить (on) или снять блокировку программ брандмауэром.
func (b *Backend) guardFirewall(on bool) {
	if !isWindows {
		return
	}
	b.mu.Lock()
	progs := guardPrograms(Obj(b.settings()["guard"]))
	was := Truthy(b.state["guardFw"])
	b.mu.Unlock()
	if on && len(progs) == 0 {
		on = false
	}
	if !on && !was {
		return
	}
	gen := guardGen.Add(1)
	go func() {
		guardMu.Lock()
		defer guardMu.Unlock()
		// Пока ставили правила, состояние успело измениться (быстрое вкл/выкл VPN):
		// не трогаем брандмауэр, иначе останутся «залипшие» правила и ядро не сможет подключиться.
		if guardGen.Load() != gen {
			return
		}
		_, _ = netsh("advfirewall", "firewall", "delete", "rule", "name="+guardRule)
		n := 0
		if on {
			for _, p := range progs {
				if st, err := os.Stat(p); err != nil || st.IsDir() {
					continue // файла уже нет: правило с таким путём только мусорит в брандмауэре
				}
				if _, err := netsh("advfirewall", "firewall", "add", "rule", "name="+guardRule, "dir=out", "action=block", "enable=yes", fmt.Sprintf(`program="%s"`, p)); err == nil {
					n++
				} else {
					b.Log("Защита от утечек: " + err.Error())
				}
			}
		}
		b.mu.Lock()
		changed := Truthy(b.state["guardFw"]) != (n > 0)
		b.state["guardFw"] = n > 0
		b.mu.Unlock()
		b.save()
		if on && n > 0 {
			b.Log(fmt.Sprintf("Защита от утечек: VPN не подключён — %d %s без VPN заблокированы брандмауэром", n, plural(n, "программа", "программы", "программ")))
		} else if was && !on {
			b.Log("Защита от утечек: блокировка программ снята")
		}
		if changed {
			b.pushState()
		}
	}()
}

// GuardRelease — снять блокировку вручную (кнопка «Пустить без VPN»).
func (b *Backend) GuardRelease() { b.guardFirewall(false) }
