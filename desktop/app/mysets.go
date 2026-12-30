package app

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strings"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Свои наборы и программы в наборах. Хранятся в settings.setExtras рядом с тем, что человек добавил в наборы каталога (logic/sets.go).

const setsVersion = 1

// normalizeMember — запись о программе в наборе. Слишком широкая папка не принимается: она захватила бы чужие программы.
func normalizeMember(m M) M {
	out := M{"key": Str(m["key"]), "name": OrS(strings.TrimSpace(Str(m["name"])), Str(m["key"]))}
	var roots, store, files, exes []string
	for _, r := range StrList(m["roots"]) {
		if r = strings.TrimRight(strings.TrimSpace(r), `\/`); okRoot(r) {
			roots = append(roots, r)
		}
	}
	for _, s := range StrList(m["store"]) {
		if i := strings.LastIndex(s, "_"); i > 0 && !strings.ContainsAny(s, `\/`) {
			store = append(store, s)
		}
	}
	for _, f := range StrList(m["files"]) {
		if strings.Contains(f, `\`) && strings.HasSuffix(strings.ToLower(f), ".exe") {
			files = append(files, f)
		}
	}
	for _, e := range StrList(m["exes"]) {
		if e = strings.TrimSpace(e); e != "" && !strings.ContainsAny(e, `/\:*?"<>|`) {
			exes = append(exes, e)
		}
	}
	if len(roots)+len(store)+len(files)+len(exes) == 0 || out["key"] == "" {
		return nil
	}
	out["roots"], out["store"], out["files"], out["exes"] = ToL(uniqStr(roots)), ToL(uniqStr(store)), ToL(uniqStr(files)), ToL(uniqStr(exes))
	if Truthy(m["byName"]) {
		out["byName"] = true
	}
	return out
}

// quickSets — наборы, в которые программа попадает, когда человек просто выбирает для неё «Напрямую» или «Через VPN».
func quickName(to string, name func(string) string) string {
	switch to {
	case "direct":
		return "Мои программы напрямую"
	case "proxy":
		return "Мои программы через VPN"
	case "block":
		return "Мои программы без интернета"
	}
	return "Мои программы: " + name(to)
}

// setDraft — изменения наборов одной правкой: SetSettings применит их разом, без лишних пересборок.
type setDraft struct {
	sets, extras M
	off          []string
	order        float64
}

// под mu
func (b *Backend) draftSets() *setDraft {
	set := b.settings()
	d := &setDraft{sets: CopyM(Obj(set["serviceSets"])), extras: CopyM(Obj(set["setExtras"])), off: StrList(set["routesOff"])}
	if d.sets == nil {
		d.sets = M{}
	}
	if d.extras == nil {
		d.extras = M{}
	}
	for _, id := range MySets(d.extras) {
		n, _ := Num(Obj(d.extras[id])["order"])
		d.order = max(d.order, n)
	}
	return d
}

func (d *setDraft) patch() M {
	return M{"serviceSets": d.sets, "setExtras": d.extras, "routesOff": ToL(d.off)}
}

func (d *setDraft) create(name, target string) string {
	id := MySetPrefix + uid()
	d.order++
	d.extras[id] = M{"name": name, "order": d.order, "domains": L{}, "apps": L{}, "members": L{}}
	if target != "" {
		d.sets[id] = target
	}
	return id
}

// quick — набор «Мои программы …» с этой целью; paused — тот же, но выключенный (так переносятся выключенные правила).
func (d *setDraft) quick(to string, paused bool, name func(string) string) string {
	for _, id := range MySets(d.extras) {
		if Truthy(Obj(d.extras[id])["quick"]) && Str(d.sets[id]) == to && slices.Contains(d.off, "set:"+id) == paused {
			return id
		}
	}
	title := quickName(to, name)
	if paused {
		title += " (выключено)"
	}
	id := d.create(title, to)
	Obj(d.extras[id])["quick"] = true
	if paused {
		d.off = append(d.off, "set:"+id)
	}
	return id
}

func (d *setDraft) extra(id string) M {
	x := Obj(d.extras[id])
	if x == nil {
		x = M{"domains": L{}, "apps": L{}, "members": L{}}
	}
	d.extras[id] = x
	return x
}

func (d *setDraft) add(id string, m M) {
	x := d.extra(id)
	list := L{}
	for _, y := range objs(x["members"]) {
		if Str(y["key"]) != Str(m["key"]) {
			list = append(list, y)
		}
	}
	x["members"] = append(list, m)
}

// drop — убрать программу из всех наборов: она бывает только в одном. Опустевший набор «Мои программы …» исчезает сам.
func (d *setDraft) drop(keys []string) {
	for _, id := range sortedKeys(d.extras) {
		x := Obj(d.extras[id])
		if x == nil || len(Arr(x["members"])) == 0 {
			continue
		}
		list := L{}
		for _, y := range objs(x["members"]) {
			if !slices.Contains(keys, Str(y["key"])) {
				list = append(list, y)
			}
		}
		x["members"] = list
		d.tidy(id)
	}
}

func (d *setDraft) tidy(id string) {
	x := Obj(d.extras[id])
	if x != nil && Truthy(x["quick"]) && len(Arr(x["members"]))+len(Arr(x["domains"]))+len(Arr(x["apps"])) == 0 {
		d.remove(id)
	}
}

func (d *setDraft) remove(id string) {
	delete(d.extras, id)
	delete(d.sets, id)
	d.off = slices.DeleteFunc(d.off, func(k string) bool { return k == "set:"+id })
}

// под mu: имя сервера или группы для названия набора
func (b *Backend) targetName(id string) string {
	if s := byID(b.servers())[id]; s != nil {
		return Str(s["name"])
	}
	if r := Obj(Obj(b.state["serverRefs"])[id]); r != nil && Str(r["name"]) != "" {
		return Str(r["name"])
	}
	return "сервер"
}

// CreateSet — новый набор. target пуст — набор пока ничего не меняет: например, он нужен только защите от утечек.
func (b *Backend) CreateSet(p M) (M, error) {
	name := strings.TrimSpace(Str(p["name"]))
	if name == "" {
		return nil, errors.New("Назовите набор")
	}
	b.mu.Lock()
	d := b.draftSets()
	if len(MySets(d.extras)) >= 100 {
		b.mu.Unlock()
		return nil, errors.New("Своих наборов уже сто")
	}
	id := d.create(name, OrS(Str(p["target"]), "proxy"))
	b.mu.Unlock()
	if err := b.SetSettings(d.patch()); err != nil {
		return nil, err
	}
	if ex := Obj(p["extras"]); ex != nil {
		if _, err := b.SetSetExtras(id, Merge(ex, M{"name": name})); err != nil {
			return M{"id": id}, err
		}
	}
	return M{"id": id}, nil
}

// RemoveSet — удалить свой набор вместе с его местом в защите.
func (b *Backend) RemoveSet(id string) error {
	if !IsMySet(id) {
		return errors.New("Набор из каталога удалить нельзя, его можно выключить")
	}
	b.mu.Lock()
	d := b.draftSets()
	d.remove(id)
	guard := CopyM(Obj(b.settings()["guard"]))
	b.mu.Unlock()
	patch := d.patch()
	if sets := StrList(guard["sets"]); slices.Contains(sets, id) {
		patch["guard"] = M{"sets": ToL(slices.DeleteFunc(sets, func(x string) bool { return x == id }))}
	}
	return b.SetSettings(patch)
}

// AssignApp — положить программу в набор. to: «» — по правилам, direct/proxy/block или id сервера — в «Мои программы …», id набора — в него.
func (b *Backend) AssignApp(key, to string) (M, error) {
	var g *appGroup
	for _, x := range b.groupsNow(true) {
		if x.key == key {
			g = x
		}
	}
	if g == nil {
		return nil, errors.New("Программа больше не найдена. Обновите список")
	}
	if g.kind != "" {
		return nil, errors.New("Для этой строки маршрут не выбирается")
	}
	m := normalizeMember(g.member())
	if m == nil {
		return nil, errors.New("Windows не показывает, где лежит эта программа: добавьте её файл вручную")
	}
	return b.assign(m, g, to)
}

func (b *Backend) assign(m M, g *appGroup, to string) (M, error) {
	b.mu.Lock()
	d := b.draftSets()
	keys := []string{Str(m["key"])}
	if g != nil {
		for _, p := range g.products {
			keys = append(keys, p.key)
		}
	}
	d.drop(keys)
	id := ""
	switch {
	case to == "":
	case KnownSet(to, d.extras):
		id = to
		if Str(d.sets[id]) == "" && RuleSets[id] != nil { // набор каталога, который ещё не включён: программу кладут в него, чтобы он работал
			d.sets[id] = "proxy"
		}
	case isServerTarget(to) || slices.Contains([]string{"direct", "proxy", "block"}, to):
		id = d.quick(to, false, b.targetName)
	default:
		b.mu.Unlock()
		return nil, errors.New("Такого набора нет")
	}
	if id != "" {
		d.add(id, m)
	}
	// прежнее правило по имени файла больше не нужно: иначе оно перебило бы набор
	apps, cut := L{}, false
	for _, a := range objs(b.state["apps"]) {
		if slices.ContainsFunc(StrList(m["exes"]), func(e string) bool { return strings.EqualFold(e, Str(a["exe"])) }) {
			cut = true
			continue
		}
		apps = append(apps, a)
	}
	b.mu.Unlock()
	if cut {
		b.SetApps(apps)
	}
	return M{"set": id}, b.SetSettings(d.patch())
}

// AddFiles — программы, файл которых человек указал сам.
func (b *Backend) AddFiles(files []string, to string) (int, error) {
	n := 0
	for _, f := range files {
		key, root, store, known := b.disc.find(f)
		m := M{"key": key, "name": strings.TrimSuffix(exeBase(f), ".exe"), "exes": L{exeBase(f)}}
		switch {
		case store != "":
			m["store"] = L{store}
		case root != "":
			m["roots"] = L{root}
		default:
			m["files"] = L{f}
		}
		if known != nil {
			m["name"] = known.name
		} else if b.disc != nil {
			b.disc.remember(&knownApp{key: key, name: Str(m["name"]), roots: StrList(m["roots"]), store: store, file: strings.Join(StrList(m["files"]), ""), main: f, exes: []string{exeBase(f)}, sources: []string{"Запускалась"}})
		}
		if m = normalizeMember(m); m == nil {
			continue
		}
		if _, err := b.assign(m, nil, to); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// refreshMembers — программа из набора переехала или получила новую папку: набор узнаёт об этом сам.
func (b *Backend) refreshMembers() {
	b.mu.Lock()
	d := b.draftSets()
	b.mu.Unlock()
	any := false
	for _, x := range d.extras {
		any = any || len(Arr(Obj(x)["members"])) > 0
	}
	if !any {
		b.groupsNow(false) // запомнить то, чего нет в каталоге
		return
	}
	now := map[string]M{}
	for _, g := range b.groupsNow(true) {
		if g.kind == "" && g.sure {
			now[g.key] = g.member()
			for _, p := range g.products { // правило, перенесённое по имени файла, узнаёт свою программу
				for _, e := range p.exes {
					if k := "exe:" + strings.ToLower(e); now[k] == nil {
						now[k] = (&appGroup{key: k, name: g.name, products: []*appProduct{p}}).member()
					}
				}
			}
		}
	}
	changed := []string{}
	for id, x := range d.extras {
		for _, m := range objs(Obj(x)["members"]) {
			n := now[Str(m["key"])]
			if n == nil {
				continue
			}
			grew := false
			for _, k := range []string{"roots", "store", "files"} {
				was := StrList(m[k])
				if k == "files" && len(StrList(m["roots"]))+len(StrList(n["roots"])) > 0 {
					continue
				}
				if next := uniqStr(append(was, StrList(n[k])...)); len(next) > len(was) && len(next) <= 40 {
					m[k], grew = ToL(next), true
				}
			}
			if exes := uniqStr(append(StrList(m["exes"]), StrList(n["exes"])...)); len(exes) != len(StrList(m["exes"])) && len(exes) <= 100 && !Truthy(m["byName"]) {
				m["exes"] = ToL(exes) // для брандмауэра и списка, на правила не влияет
			}
			if grew {
				changed = append(changed, Str(m["name"]))
			}
		}
		d.extras[id] = x
	}
	if len(changed) == 0 {
		return
	}
	if err := b.SetSettings(M{"setExtras": d.extras}); err == nil {
		b.Log("Наборы: обновились сведения о программах: " + strings.Join(uniqStr(changed), ", ") + ".")
	}
}

// ---------- перенос прежних правил ----------

// migrateSets — правила «Приложений», «Свои домены и адреса» и список защиты переезжают в наборы. Прежние записи остаются в beforeSets:
// ничего не теряется. Правила «Прокси» и «по протоколу» в набор не переводятся (у набора нет такой цели) и работают как раньше.
func migrateSets(st M, name func(string) string) (moved int) {
	set := Obj(st["settings"])
	if Int(set["setsV"]) >= setsVersion {
		return 0
	}
	set["setsV"] = setsVersion
	d := &setDraft{sets: CopyM(Obj(set["serviceSets"])), extras: CopyM(Obj(set["setExtras"])), off: StrList(set["routesOff"])}
	if d.sets == nil {
		d.sets = M{}
	}
	if d.extras == nil {
		d.extras = M{}
	}
	before := M{"apps": Copy(Or(Arr(st["apps"]), L{})), "serverBindings": Copy(Or(Path(st, "profile", "serverBindings"), L{})), "guard": Copy(Or(Obj(set["guard"]), M{})), "routesOff": Copy(Or(Arr(set["routesOff"]), L{}))}

	apps := L{}
	for _, a := range objs(st["apps"]) {
		exe, mode, server, path := Str(a["exe"]), Str(a["mode"]), Str(a["server"]), Str(a["path"])
		to := map[string]string{"direct": "direct", "block": "block", "vpn": OrS(server, "proxy")}[mode]
		if to == "" || strings.HasPrefix(to, "proto:") {
			apps = append(apps, a)
			continue
		}
		off := "app:" + strings.ToLower(exe)
		paused := slices.Contains(d.off, off)
		m := M{"key": "exe:" + strings.ToLower(exe), "name": strings.TrimSuffix(strings.TrimSuffix(exe, ".exe"), ".EXE"), "exes": L{exe}, "byName": true} // как раньше: правило по имени файла
		if path != "" {
			m["files"] = L{path}
		}
		if m = normalizeMember(m); m == nil {
			apps = append(apps, a)
			continue
		}
		d.add(d.quick(to, paused, name), m)
		d.off = slices.DeleteFunc(d.off, func(k string) bool { return k == off })
		moved++
	}
	st["apps"] = apps

	bind := L{}
	for _, x := range objs(Path(st, "profile", "serverBindings")) {
		match, to := StrList(x["match"]), Str(x["server"])
		if to == "vpn" {
			to = "proxy"
		}
		if rules, errs := ParseUserRules(match); to == "" || len(errs) > 0 || len(rules) == 0 {
			bind = append(bind, x) // запись, которой в наборе места нет: остаётся как была
			continue
		}
		e := d.extra(d.quick(to, false, name))
		e["domains"] = ToL(uniqStr(append(StrList(e["domains"]), match...)))
		moved++
	}
	if p := Obj(st["profile"]); p != nil {
		p["serverBindings"] = bind
	}

	if g := Obj(set["guard"]); g != nil && len(Arr(g["apps"]))+len(Arr(g["domains"])) > 0 {
		id := d.create("Моя защита от утечек", "")
		e := d.extra(id)
		for _, a := range objs(g["apps"]) {
			m := M{"key": "exe:" + strings.ToLower(Str(a["exe"])), "name": OrS(Str(a["name"]), Str(a["exe"])), "exes": L{Str(a["exe"])}, "byName": true}
			if p := Str(a["path"]); p != "" {
				m["files"] = L{p}
			}
			if m = normalizeMember(m); m != nil {
				e["members"] = append(Arr(e["members"]), m)
				moved++
			}
		}
		keep := L{}
		for _, x := range StrList(g["domains"]) {
			if _, err := ParseUserRule(x); err != nil {
				keep = append(keep, x) // целая зона (.ru): в наборе нельзя, в защите можно
				continue
			}
			e["domains"] = append(Arr(e["domains"]), x)
			moved++
		}
		set["guard"] = Merge(g, M{"apps": L{}, "domains": keep, "sets": append(append(L{}, Arr(g["sets"])...), id)})
	}
	set["serviceSets"], set["setExtras"], set["routesOff"] = d.sets, d.extras, ToL(d.off)
	if moved > 0 && st["beforeSets"] == nil {
		st["beforeSets"] = before
	}
	return moved
}

// moveRules — перенести правила, которые появились уже после запуска: из резервной копии прежней версии.
func (b *Backend) moveRules() {
	b.mu.Lock()
	b.settings()["setsV"] = 0
	n := migrateSets(b.state, b.targetName)
	b.mu.Unlock()
	if n > 0 {
		b.saveAndPush()
		b.Log(fmt.Sprintf("Правила программ и доменов перенесены в наборы: %d.", n))
		b.reconnectIfOn(600, "правила перенесены в наборы")
	}
}

// ---------- почему такой маршрут ----------

// Explain — куда пойдёт соединение и какое правило это решило. Отвечает само ядро по действующим правилам, никуда не соединяясь.
func (b *Backend) Explain(q M) (M, error) {
	host, app := strings.TrimSpace(Str(q["host"])), strings.TrimSpace(Str(q["app"]))
	if host == "" && app == "" {
		return nil, errors.New("Введите сайт или адрес")
	}
	info := b.statsInfo()
	if info == nil {
		return nil, errors.New("Проверка работает при включённом подключении: отвечает само ядро")
	}
	path := "/uniconnect/explain?port=443&network=" + map[bool]string{true: "udp", false: "tcp"}[Str(q["network"]) == "udp"]
	switch {
	case host == "":
	case isIPText(host):
		path += "&ip=" + queryEscape(host)
	default:
		h := HostName(hostOnly(host))
		if h == "" {
			return nil, errors.New("Это не похоже на сайт или адрес")
		}
		host = h
		path += "&protocol=tls&domain=" + queryEscape(h)
	}
	if app != "" {
		path += "&app=" + queryEscape(app)
	}
	x, err := clashGet(Int(info["apiPort"]), Str(info["secret"]), path)
	if err != nil {
		return nil, fmt.Errorf("ядро не ответило: %w", err)
	}
	names, _ := info["names"].(map[string]string)
	out := M{"host": host, "app": app, "route": outboundLabel(Str(x["route"]), names), "blocked": Str(x["route"]) == "block", "by": Str(x["by"]), "dns": Str(x["dns_profile"])}
	b.mu.Lock()
	out["why"] = b.whyText(Str(x["rule"]), Str(x["level"]))
	if t := b.routeTarget(Str(x["route"])); t != "" {
		out["route"] = t
	}
	b.mu.Unlock()
	return out, nil
}

// под mu: куда ведёт селектор маршрута
func (b *Backend) routeTarget(tag string) string {
	switch tag {
	case "proxy", "svc":
		return "Через VPN"
	case "direct":
		return "Напрямую"
	case "block":
		return "Заблокировано"
	}
	for key, x := range b.routeSel {
		if Str(Obj(x)["tag"]) != tag {
			continue
		}
		id := strings.TrimPrefix(key, "set:")
		if slices.Contains(b.routesOff(), key) {
			return map[bool]string{true: "Напрямую (набор выключен)", false: "Через VPN (набор выключен)"}[Truthy(b.settings()["mainOff"])]
		}
		switch to := Str(Obj(b.settings()["serviceSets"])[id]); to {
		case "", "proxy":
			return "Через VPN"
		default:
			return "Через VPN: " + b.targetName(to)
		}
	}
	return ""
}

// под mu: подпись правила (logic/sets.go) словами
func (b *Backend) whyText(rule, level string) string {
	kind, what, _ := strings.Cut(rule, ":")
	what, part, _ := strings.Cut(what, "/")
	parts := map[string]string{"site": "сайт из списка набора", "ip": "адрес из списка набора", "app": "программа из набора"}
	extras := Obj(b.settings()["setExtras"])
	switch kind {
	case WhyLAN:
		if what == "excluded" {
			return "Исключённый маршрут: всегда мимо туннеля"
		}
		return "Домашняя сеть: всегда напрямую"
	case WhyBlock:
		return "Набор «" + SetName(what, extras) + "» блокирует: " + parts[part]
	case WhyBind:
		return "Своё правило для домена или адреса"
	case WhyZapret:
		return "Сервисом занят Zapret: идёт напрямую"
	case WhySet:
		return "Набор «" + SetName(what, extras) + "»: " + parts[part]
	case WhyApp:
		return "Своё правило программы"
	case WhyOption:
		switch what {
		case "quic":
			return "QUIC отклоняется, чтобы браузер перешёл на обычный HTTPS"
		case "games":
			return "Настройка «Игры с античитом напрямую»"
		}
		return "Настройка: лаунчеры игр, удалённый доступ или Tailscale — напрямую"
	case WhyProfile:
		return "Профиль «" + PS(b.state, "profile", "name") + "»: " + map[string]string{"direct": "список «напрямую»", "proxy": "список «через VPN»", "block": "список «блокировать»", "home": "сайты вашей страны"}[what]
	case WhyProvider:
		for _, y := range b.providerList() {
			if Str(y["id"]) == what {
				return "Профиль провайдера «" + Str(y["name"]) + "»"
			}
		}
		return "Профиль провайдера"
	case WhyGuard:
		return "Защита набора от утечек"
	}
	if level == "default" || kind == WhyMode || strings.HasPrefix(rule, "rule ") {
		if Truthy(b.settings()["mainOff"]) {
			return "Ни одно правило не подошло: VPN выключен, через него идут только наборы"
		}
		return "Ни одно правило не подошло: всё остальное идёт через VPN"
	}
	return rule
}

// setCatalog — наборы для окна: свои первыми, потом каталог.
func setCatalog(extras M) L {
	items := L{}
	for _, id := range MySets(extras) {
		x := Obj(extras[id])
		items = append(items, M{"id": id, "name": x["name"], "icon": "", "mine": true, "group": "mine", "apps": MemberNames(x), "count": len(Arr(x["domains"])), "geo": L{}})
	}
	cat := RuleSetCatalog()
	if len(items) == 0 {
		return cat
	}
	return append(L{M{"id": "mine", "name": "Мои наборы", "icon": "", "items": items}}, cat...)
}

// MemberNames — программы набора словами.
func MemberNames(x M) L {
	out := StrList(x["apps"])
	for _, m := range objs(x["members"]) {
		out = append(out, Str(m["name"]))
	}
	return ToL(uniqStr(out))
}

func hostOnly(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	if i := strings.LastIndex(s, ":"); i > 0 && !strings.Contains(s[:i], ":") {
		s = s[:i]
	}
	return s
}

func isIPText(s string) bool { return net.ParseIP(strings.Trim(s, "[]")) != nil }

func queryEscape(s string) string { return url.QueryEscape(strings.Trim(s, "[]")) }
