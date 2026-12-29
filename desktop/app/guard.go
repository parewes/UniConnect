package app

// Защита от утечек: выбранные программы, наборы и сайты не идут напрямую, когда VPN выключен или упал.
//  • Ядро работает: VPN включён — защищённое идёт через VPN, выключен кнопкой — отказ (правила в logic/guard.go).
//  • UniConnect не держит подключение (отключено, ядро упало, программа закрыта): программы блокирует
//    брандмауэр Windows по пути к exe — правило остаётся, даже если UniConnect закрыт, и снимается при подключении.
//  • Подключено без TUN: программа может обойти системный прокси, поэтому брандмауэр остаётся. Путь через прокси
//    на 127.0.0.1 он не закрывает.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

const guardRule = "UniConnect-Guard"

var guardMu sync.Mutex
var guardNet, guardAdmin = netsh, isAdmin // в тестах подменяются: настоящий брандмауэр они не трогают
var guardGen atomic.Int64                 // поколение запроса: устаревшая асинхронная установка не перетрёт новую

// guardSelf — сам UniConnect и его ядро. Их нельзя блокировать брандмауэром:
// иначе приложение не сможет поднять VPN, а ядро будет жаловаться на сеть.
func guardSelf(exe string) bool {
	name := strings.ToLower(filepath.Base(exe))
	return name == "uniconnect.exe" || strings.HasPrefix(name, "uniconnect-core") // ядро бывает в трёх профилях, имя файла их называет
}

// guardInput — то, что уходит в генератор конфига: exe программ и записи наборов/сайтов.
func guardInput(g, extras M) M {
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
		for _, set := range WithExtras(ActiveRuleSets(chosen), extras) {
			entries = append(entries, StrList(set["match"])...)
			apps = append(apps, StrList(set["apps"])...)
		}
	}
	for _, d := range StrList(g["domains"]) {
		if list, err := guardEntry(d); err == nil {
			entries = append(entries, list...)
		}
	}
	if len(apps) == 0 && len(entries) == 0 {
		return nil
	}
	return M{"apps": ToL(uniqStr(apps)), "entries": ToL(uniqStr(entries))}
}

// guardEntry — строка из «Сайты и домены». Форматы те же, что в наборах, но целая зона (.ru) и общая CDN здесь разрешены:
// защита никого не уводит на чужой маршрут, а закрыть лишнее человек вправе.
func guardEntry(raw string) ([]string, error) {
	list, err := ParseUserRule(raw)
	if err == nil {
		return list, nil
	}
	h := strings.TrimSpace(strings.ToLower(raw))
	if h = HostName(strings.TrimPrefix(strings.TrimPrefix(h, "domain:"), "*.")); h != "" {
		return []string{"domain:" + h}, nil
	}
	return nil, err
}

// guardNeedsCore — в защите есть сайты или наборы: их закрывает ядро, поэтому кнопка VPN его не останавливает.
func guardNeedsCore(g, extras M) bool {
	in := guardInput(g, extras)
	return in != nil && (len(Arr(in["entries"])) > 0 || len(StrList(g["sets"])) > 0)
}

var reAppVer = regexp.MustCompile(`(?i)\\app-\d[^\\]*\\`)

// guardFiles — какие файлы закрыть для выбранного exe. Discord, Slack и другие ставят каждое обновление в новую папку
// app-1.2.3: старый путь пропадает, и правило по нему перестало бы действовать.
func guardFiles(p string) []string {
	files := []string{p}
	if loc := reAppVer.FindStringIndex(p); loc != nil && !strings.ContainsAny(p, "[*?") {
		more, _ := filepath.Glob(p[:loc[0]] + `\app-*\` + p[loc[1]:])
		files = append(files, more...)
	}
	return uniqStr(slices.DeleteFunc(files, func(f string) bool { st, err := os.Stat(f); return err != nil || st.IsDir() }))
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
		out = append(out, guardFiles(p)...) // файла уже нет: правило с таким путём только мусорит в брандмауэре
	}
	return uniqStr(out)
}

// guardJob — последняя просьба к брандмауэру: какие программы закрыть. Повтор той же просьбы ничего не делает,
// а новая отменяет ещё не начатую: иначе снятие блокировки, пришедшее раньше, чем она встала, терялось и она «залипала».
type guardJob struct {
	want string
	done chan struct{}
}

// guardFirewall — включить (on) или снять блокировку программ брандмауэром. Канал закрывается, когда всё применено.
func (b *Backend) guardFirewall(on bool) <-chan struct{} {
	done := make(chan struct{})
	if !isWindows {
		close(done)
		return done
	}
	var progs []string
	if on {
		b.mu.Lock()
		g := CopyM(Obj(b.settings()["guard"]))
		b.mu.Unlock()
		progs = guardPrograms(g)
	}
	on = len(progs) > 0
	want := strings.Join(progs, "\n")
	b.mu.Lock()
	was := Truthy(b.state["guardFw"])
	if j := b.guardLast; j != nil && j.want == want {
		b.mu.Unlock()
		return j.done
	} else if j == nil && !on && !was {
		b.mu.Unlock()
		close(done)
		return done
	}
	b.guardLast = &guardJob{want, done}
	gen := guardGen.Add(1)
	b.mu.Unlock()
	go func() {
		defer close(done)
		guardMu.Lock()
		defer guardMu.Unlock()
		// Пока ставили правила, состояние успело измениться (быстрое вкл/выкл VPN):
		// не трогаем брандмауэр, иначе останутся «залипшие» правила и ядро не сможет подключиться.
		if guardGen.Load() != gen {
			return
		}
		if !guardAdmin() {
			b.Log("Защита от утечек: нужны права администратора, иначе брандмауэр Windows не изменить.")
			return
		}
		_, _ = guardNet("advfirewall", "firewall", "delete", "rule", "name="+guardRule)
		n := 0
		if on {
			for _, p := range progs {
				if _, err := guardNet("advfirewall", "firewall", "add", "rule", "name="+guardRule, "dir=out", "action=block", "enable=yes", fmt.Sprintf(`program="%s"`, p)); err == nil {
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
	return done
}

// waitGuard — дождаться брандмауэра, но не дольше нескольких секунд: из-за него нельзя зависнуть при отключении и выходе.
func waitGuard(done <-chan struct{}) {
	select {
	case <-done:
	case <-time.After(5 * time.Second):
	}
}

// guardSync — привести брандмауэр в соответствие с состоянием подключения.
func (b *Backend) guardSync() <-chan struct{} {
	b.mu.Lock()
	st, tun := Str(b.status["state"]), Truthy(b.status["tun"])
	b.mu.Unlock()
	switch st {
	case "on":
		return b.guardFirewall(b.quitting.Load() || !tun && !b.guardFree.Load())
	case "connecting": // пока подключаемся, остаётся как есть
		done := make(chan struct{})
		close(done)
		return done
	}
	b.guardFree.Store(false)
	return b.guardFirewall(true)
}

// GuardRelease — снять блокировку вручную (кнопка «Пустить без VPN»): действует до следующего отключения.
func (b *Backend) GuardRelease() {
	b.guardFree.Store(true)
	b.guardFirewall(false)
}
