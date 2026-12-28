package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Понятные названия стратегий. В сборке больше двадцати файлов general*.bat с именами вида «ALT12», и многие отличаются
// только числами. Что делает стратегия, читается прямо из её строки запуска, поэтому описание всегда совпадает с делом
// и работает для новых сборок. Похожие собираются в семейства: в списке видна одна стратегия от каждого, остальные —
// варианты, которые пробует автоподбор и которые можно выбрать вручную.

type zKind struct {
	family, about string
}

var zMethods = map[string]string{"fake": "подмена", "multisplit": "разрезание", "multidisorder": "перестановка", "hostfakesplit": "ложное имя", "fakedsplit": "ложные фрагменты",
	"syndata": "данные в SYN", "circular": "самонастройка", "udplen": "длина UDP", "quic_upgrade": "версия QUIC"}

var zMethodAlias = map[string]string{"split": "multisplit", "split2": "multisplit", "disorder": "multidisorder", "disorder2": "multidisorder", "multidisorder_legacy": "multidisorder",
	"fakeddisorder": "fakedsplit", "hostfake": "hostfakesplit"}

var zFamilies = map[string]string{"circular": "Самонастройка", "syndata": "Данные в первом пакете", "hostfakesplit": "Ложное имя сайта", "fakedsplit": "Ложные фрагменты",
	"multidisorder": "Перестановка частей", "multisplit": "Разрезание", "fake": "Подмена пакетов"}

// zDescribe — семейство стратегии и что она делает с каждым видом трафика.
func zDescribe(tokens []string) zKind {
	type area struct {
		title   string
		methods []string
	}
	areas := map[string]*area{"youtube": {title: "YouTube"}, "sites": {title: "сайты"}, "quic": {title: "QUIC"}, "voice": {title: "голос Discord"}}
	count := map[string]int{}
	flush := func(sec []string) {
		all := strings.Join(sec, "\n")
		has := func(s string) bool { return strings.Contains(all, s) }
		where, tcp := "", false
		switch {
		case has("GameFilter"):
			return
		case has("--filter-udp=443"):
			where = "quic"
		case has("--filter-udp=") && (has("50000") || has("discord")):
			where = "voice"
		case has("--filter-tcp=") && has("list-google"):
			where, tcp = "youtube", true
		case has("--filter-tcp=") && has("443"):
			where, tcp = "sites", true
		default:
			return
		}
		for _, t := range sec {
			var list []string
			if v, ok := strings.CutPrefix(t, "--lua-desync="); ok {
				list = []string{strings.SplitN(v, ":", 2)[0]}
			} else if v, ok := strings.CutPrefix(t, "--dpi-desync="); ok { // сборки 1.x
				list = strings.Split(v, ",")
			}
			for _, m := range list {
				m = OrS(zMethodAlias[m], m)
				if zMethods[m] == "" {
					continue
				}
				if tcp {
					count[m]++
				}
				if a := areas[where]; !slices.Contains(a.methods, zMethods[m]) {
					a.methods = append(a.methods, zMethods[m])
				}
			}
		}
	}
	var sec []string
	for _, t := range append(slices.Clone(tokens), "--new") {
		if t == "--new" {
			flush(sec)
			sec = nil
			continue
		}
		sec = append(sec, t)
	}
	main := ""
	for _, m := range []string{"circular", "syndata"} { // редкие приёмы определяют стратегию целиком
		if main == "" && count[m] > 0 {
			main = m
		}
	}
	if main == "" {
		for _, m := range []string{"hostfakesplit", "fakedsplit", "multidisorder", "multisplit"} {
			if count[m] > 0 && (main == "" || count[m] > count[main]) {
				main = m
			}
		}
	}
	if main == "" && count["fake"] > 0 {
		main = "fake"
	}
	k := zKind{family: zFamilies[main]}
	if main == "multisplit" && count["fake"] > 0 {
		k.family = "Подмена и разрезание"
	}
	var parts []string
	for _, id := range []string{"youtube", "sites", "quic", "voice"} {
		if a := areas[id]; len(a.methods) > 0 {
			parts = append(parts, a.title+": "+strings.Join(a.methods, " + "))
		}
	}
	k.about = strings.Join(parts, " · ")
	return k
}

// zNameStrategies — дописать к списку понятные названия; main — первая стратегия каждого семейства.
func zNameStrategies(dir string, list L) L {
	seen := map[string]int{}
	for _, s := range objs(list) {
		var k zKind
		if text, err := os.ReadFile(filepath.Join(dir, Str(s["id"])+".bat")); err == nil {
			if toks, err := zParseBat(string(text)); err == nil {
				k = zDescribe(toks)
			}
		}
		if k.family == "" { // незнакомый приём: показываем как есть, под именем файла
			s["main"], s["about"] = true, k.about
			continue
		}
		seen[k.family]++
		s["family"], s["about"], s["main"], s["variant"] = k.family, k.about, seen[k.family] == 1, seen[k.family]
		s["label"] = k.family
		if n := seen[k.family]; n > 1 {
			s["label"] = k.family + ", вариант " + Str(n)
		}
	}
	return list
}
