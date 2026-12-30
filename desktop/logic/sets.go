package logic

import (
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Наборы — единственное место, где выбирается маршрут: из каталога (rulesets.json) и свои. У набора есть цель (сервер, группа,
// «через VPN», «напрямую», «блокировать»), сайты и адреса, программы и папки программ. Свои наборы и добавленное человеком в наборы
// каталога хранятся в settings.setExtras, цели всех — в settings.serviceSets, поэтому обновление каталога ничего не стирает.
//
// setExtras: { id: { domains, apps, members, name (только у своих), order } }
// members: [{ key, name, roots: [папка], store: ["OpenAI.ChatGPT_2p2nqsd0c76g0"], files: [полный путь], exes: [имя файла] }]

// MySetPrefix — так начинаются id своих наборов.
const MySetPrefix = "my-"

func IsMySet(id string) bool { return strings.HasPrefix(id, MySetPrefix) }

// KnownSet — есть ли такой набор: в каталоге или среди своих.
func KnownSet(id string, extras M) bool {
	return RuleSets[id] != nil || IsMySet(id) && Obj(extras[id]) != nil
}

// SetName — название набора для человека.
func SetName(id string, extras M) string {
	if s := RuleSets[id]; s != nil {
		return Str(s["name"])
	}
	return OrS(Str(Obj(extras[id])["name"]), id)
}

// MySets — свои наборы в порядке, в котором их показывает окно.
func MySets(extras M) []string {
	var ids []string
	for id, x := range extras {
		if IsMySet(id) && Obj(x) != nil {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		a, _ := Num(Obj(extras[ids[i]])["order"])
		b, _ := Num(Obj(extras[ids[j]])["order"])
		if a != b {
			return a < b
		}
		return ids[i] < ids[j]
	})
	return ids
}

// AllSets — наборы с целью и всем составом: сначала «блокировать», потом свои, потом каталог.
func AllSets(chosen, extras M) []M {
	var mine []M
	for _, id := range MySets(extras) {
		if t := Str(chosen[id]); t != "" {
			mine = append(mine, M{"id": id, "name": SetName(id, extras), "match": L{}, "apps": L{}, "target": t, "mine": true})
		}
	}
	out := append(WithExtras(mine, extras), WithExtras(ActiveRuleSets(chosen), extras)...)
	sort.SliceStable(out, func(i, j int) bool { return Str(out[i]["target"]) == "block" && Str(out[j]["target"]) != "block" })
	return out
}

// MemberPaths — выражения для пути файла: всё, что лежит в папке приложения. Новая версия, новый помощник или переименованный exe в
// той же папке попадают в набор сами, без пересборки правил.
func MemberPaths(members []M) []string {
	var out []string
	any := func(p string) string { return strings.ReplaceAll(regexp.QuoteMeta(p), `\\`, `[\\/]`) }
	for _, m := range members {
		for _, r := range StrList(m["roots"]) {
			if r = strings.TrimRight(strings.ReplaceAll(r, "/", `\`), `\`); len(r) > 3 {
				out = append(out, `(?i)^`+any(r)+`[\\/]`)
			}
		}
		for _, s := range StrList(m["store"]) { // C:\Program Files\WindowsApps\Имя_1.2.3.0_x64__издатель\
			if name, publisher, ok := cutLast(s, "_"); ok {
				out = append(out, `(?i)^[a-z]:[\\/]program files[\\/]windowsapps[\\/]`+regexp.QuoteMeta(name)+`_[^\\/]*__`+regexp.QuoteMeta(publisher)+`[\\/]`)
			}
		}
		for _, f := range StrList(m["files"]) {
			if f = strings.ReplaceAll(f, "/", `\`); strings.Contains(f, `\`) {
				out = append(out, `(?i)^`+any(f)+`$`)
			}
		}
	}
	return uniq(out)
}

func cutLast(s, sep string) (a, b string, ok bool) {
	if i := strings.LastIndex(s, sep); i > 0 && i < len(s)-len(sep) {
		return s[:i], s[i+len(sep):], true
	}
	return "", "", false
}

// MemberExes — имена файлов тех, у кого папки нет: программу знают только по имени. byName — правило перенесено из прежних
// «Приложений», где имени было достаточно: оно продолжает действовать так же.
func MemberExes(members []M) []string {
	var out []string
	for _, m := range members {
		if Truthy(m["byName"]) || len(StrList(m["roots"]))+len(StrList(m["store"]))+len(StrList(m["files"])) == 0 {
			out = append(out, StrList(m["exes"])...)
		}
	}
	return uniq(out)
}

// procMatch — условие правила «эта программа»: по имени файла и по папке. fake — файлы, которые только называются так же, как
// известная программа, но её издателем не подписаны: по имени их не берём.
func procMatch(exes, paths, fake []string) M {
	var names M
	if len(exes) > 0 {
		names = procRegex(exes)
		if len(fake) > 0 {
			low := make([]string, len(fake))
			for i, f := range fake {
				low[i] = strings.ToLower(f)
			}
			slices.Sort(low)
			names = M{"type": "logical", "mode": "and", "rules": L{names, M{"process_path": ToL(slices.Compact(low)), "invert": true}}}
		}
	}
	switch {
	case len(paths) == 0:
		return names
	case names == nil:
		return M{"process_path_regex": ToL(paths)}
	case len(fake) == 0:
		return M{"process_path_regex": append(append(L{}, Arr(names["process_path_regex"])...), ToL(paths)...)}
	}
	return M{"type": "logical", "mode": "or", "rules": L{names, M{"process_path_regex": ToL(paths)}}}
}

// Имена правил: ядро возвращает их вместе с причиной маршрута, а окно превращает в понятный текст. Вид: «откуда:что/часть».
const (
	WhyService  = "service"  // устройство самой программы: DNS, проверка связи
	WhyLAN      = "lan"      // домашняя сеть
	WhyBlock    = "block"    // набор «блокировать»
	WhyBind     = "bind"     // свои домены и адреса
	WhyZapret   = "zapret"   // сервис, которым занят Zapret
	WhySet      = "set"      // набор: /site, /ip, /app
	WhyApp      = "app"      // своё правило программы
	WhyOption   = "option"   // настройка: лаунчеры, удалённый доступ, Tailscale
	WhyProfile  = "profile"  // профиль: /direct, /proxy, /block
	WhyProvider = "provider" // профиль провайдера
	WhyGuard    = "guard"    // защита от утечек
	WhyMode     = "mode"     // всё остальное
)

// because подписывает правила.
func because(why string, rules L) L {
	for i, r := range rules {
		rules[i] = Merge(Obj(r), M{"name": why})
	}
	return rules
}
