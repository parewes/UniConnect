package app

// Защита от утечек: выбранные программы, наборы и сайты не идут напрямую, когда VPN выключен или упал.
//  • Ядро работает: VPN включён — защищённое идёт через VPN, выключен кнопкой — отказ (правила в logic/guard.go).
//  • UniConnect не держит подключение (отключено, ядро упало, программа закрыта): программы блокирует
//    брандмауэр Windows по пути к exe — правило остаётся, даже если UniConnect закрыт, и снимается при подключении.
//  • Подключено без TUN: программа может обойти системный прокси, поэтому брандмауэр остаётся. Путь через прокси
//    на 127.0.0.1 он не закрывает.

import (
	"fmt"
	"net/netip"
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
	var entries, paths []string
	if ids := StrList(g["sets"]); len(ids) > 0 {
		chosen := M{}
		for _, id := range ids {
			chosen[id] = "proxy"
		}
		for _, set := range AllSets(chosen, extras) {
			entries = append(entries, StrList(set["match"])...)
			for _, e := range StrList(set["apps"]) {
				if !guardSelf(e) {
					apps = append(apps, e)
				}
			}
			paths = append(paths, StrList(set["paths"])...)
		}
	}
	for _, d := range StrList(g["domains"]) {
		if list, err := guardEntry(d); err == nil {
			entries = append(entries, list...)
		}
	}
	if len(apps)+len(entries)+len(paths) == 0 {
		return nil
	}
	return M{"apps": ToL(uniqStr(apps)), "paths": ToL(uniqStr(paths)), "entries": ToL(uniqStr(entries))}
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

const guardMost = 80 // правил на программы: каждое ставится отдельной командой

// guardSetPrograms — файлы программ защищённых наборов: те, что запущены или запускались, и главные файлы установленных.
func (b *Backend) guardSetPrograms(g, extras M) (out []string) {
	ids := StrList(g["sets"])
	if !Truthy(g["on"]) || len(ids) == 0 || !isWindows || b.disc == nil {
		return nil
	}
	chosen := M{}
	for _, id := range ids {
		chosen[id] = "proxy"
	}
	b.mu.Lock()
	fake := StrList(b.state["fakeApps"])
	b.mu.Unlock()
	in := b.router(M{"serviceSets": chosen, "setExtras": extras}, nil, nil, fake)
	add := func(path string) {
		if path != "" && !guardSelf(path) && Str(in(path, exeBase(path))["by"]) == "set" {
			out = append(out, path)
		}
	}
	for _, x := range b.groupsNow(true) {
		if x.kind != "" {
			continue
		}
		for _, p := range x.products {
			add(p.main)
			for _, y := range p.procs {
				if !y.guest {
					add(y.path)
				}
			}
			if len(p.roots) == 1 && Str(in(p.main, exeBase(p.main))["by"]) == "set" { // помощники, которых сейчас нет среди запущенных
				budget, found := 400, []foundExe{}
				listExes(p.roots[0], 0, 3, &found, &budget)
				for _, f := range found {
					if slices.ContainsFunc(p.exes, func(e string) bool { return strings.EqualFold(e, f.name) }) {
						add(f.full)
					}
				}
			}
		}
	}
	for _, id := range ids {
		for _, m := range objs(Obj(extras[id])["members"]) {
			for _, f := range StrList(m["files"]) {
				if !guardSelf(f) {
					out = append(out, guardFiles(f)...)
				}
			}
		}
	}
	seen := map[string]bool{}
	out = slices.DeleteFunc(out, func(f string) bool {
		k := strings.ToLower(f)
		if seen[k] || strings.Contains(f, `"`) || !exists(f) {
			return true
		}
		seen[k] = true
		return false
	})
	if len(out) > guardMost {
		go b.Log(fmt.Sprintf("Защита от утечек: у защищённых наборов %d файлов программ, брандмауэром закрыты первые %d. Остальные закрывает ядро, пока UniConnect запущен.", len(out), guardMost))
		out = out[:guardMost]
	}
	return
}

// guardNets — адреса и подсети защищённых наборов, записанные прямо. Списки geoip сюда не входят: в них бывают чужие сети.
func guardNets(g, extras M) (out []string) {
	if !Truthy(g["on"]) {
		return nil
	}
	chosen := M{}
	for _, id := range StrList(g["sets"]) {
		chosen[id] = "proxy"
	}
	for _, s := range AllSets(chosen, extras) {
		for _, e := range StrList(s["match"]) {
			if p, err := netip.ParsePrefix(e); err == nil && !p.Addr().IsPrivate() && !p.Addr().IsLoopback() {
				out = append(out, p.Masked().String())
			}
		}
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
	var progs, nets []string
	if on {
		b.mu.Lock()
		g := CopyM(Obj(b.settings()["guard"]))
		extras := CopyM(Obj(b.settings()["setExtras"]))
		b.mu.Unlock()
		progs = uniqStr(append(guardPrograms(g), b.guardSetPrograms(g, extras)...))
		nets = guardNets(g, extras)
	}
	on = len(progs)+len(nets) > 0
	want := strings.Join(append(slices.Clone(progs), nets...), "\n")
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
			for i := 0; i < len(nets); i += 100 { // адреса наборов: закрыты для всех программ, даже когда UniConnect закрыт
				if _, err := guardNet("advfirewall", "firewall", "add", "rule", "name="+guardRule, "dir=out", "action=block", "enable=yes", "remoteip="+strings.Join(nets[i:min(len(nets), i+100)], ",")); err == nil {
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
			b.Log(fmt.Sprintf("Защита от утечек: VPN не подключён, программы и адреса защищённых наборов закрыты (%d %s брандмауэра)", n, plural(n, "правило", "правила", "правил")))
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
