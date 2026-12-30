package app

import (
	"fmt"
	"net/url"
	"slices"
	"strings"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Ссылки на серверы. Набор, программа и привязка хранят id сервера, а id после обновления подписки бывает другим.
// Для каждого выбранного сервера рядом лежит отпечаток (serverRefs): по нему сервер находится снова, даже если он
// пропадал из подписки на несколько обновлений. Не нашёлся — выбор пользователя не стирается: маршрут временно идёт
// общим путём через VPN, а окно показывает, какого сервера не хватает.

// isServerTarget — цель маршрута — конкретный сервер или группа, а не действие.
func isServerTarget(t string) bool {
	switch t {
	case "", "direct", "block", "proxy", "vpn", "main":
		return false
	}
	return !strings.HasPrefix(t, "proto:")
}

// под mu: все id серверов и групп, на которые что-то ссылается
func (b *Backend) usedTargets() []string {
	var out []string
	add := func(t string) {
		if isServerTarget(t) {
			out = append(out, t)
		}
	}
	set := b.settings()
	for _, v := range Obj(set["serviceSets"]) {
		add(Str(v))
	}
	add(Str(Obj(set["svc"])["server"]))
	for _, id := range StrList(Path(set, "auto", "ids")) {
		add(id)
	}
	for _, a := range objs(b.state["apps"]) {
		add(Str(a["server"]))
	}
	binds := objs(Path(b.state, "profile", "serverBindings"))
	for _, p := range objs(b.state["profiles"]) {
		binds = append(binds, objs(Path(p, "profile", "serverBindings"))...)
	}
	for _, x := range binds {
		add(Str(x["server"]))
	}
	add(Str(b.state["selectedServerId"]))
	return uniqStr(out)
}

// под mu: обновить отпечатки и вернуть серверы, которые нашлись под новым id. true — что-то изменилось.
func (b *Backend) healRefsLocked() bool {
	old := Obj(b.state["serverRefs"])
	ids := byID(b.servers())
	next, idMap := M{}, map[string]string{}
	for _, id := range b.usedTargets() {
		if s := ids[id]; s != nil {
			next[id] = targetRef(s)
			continue
		}
		r := Obj(old[id])
		if r == nil {
			continue
		}
		if x := b.findByRef(r); x != nil {
			idMap[id] = Str(x["id"])
			next[Str(x["id"])] = targetRef(x)
			continue
		}
		next[id] = r // пропал: помним, вдруг вернётся с подпиской
	}
	if len(idMap) > 0 {
		b.remapServerIDs(idMap)
		go b.Log(fmt.Sprintf("Маршруты: найдены под новыми номерами серверов: %d.", len(idMap)))
	}
	if len(idMap) == 0 && jsonEqual(old, next) {
		return false
	}
	b.state["serverRefs"] = next
	return true
}

func targetRef(s M) M {
	if isAutoGroup(s) {
		return M{"group": true, "name": s["name"]}
	}
	return serverRef(s)
}

func (b *Backend) healRefs() {
	b.mu.Lock()
	changed := b.healRefsLocked()
	b.mu.Unlock()
	if changed {
		b.save()
	}
}

// под mu: маршруты, у которых выбранного сервера сейчас нет: ключ маршрута → имя пропавшего сервера.
func (b *Backend) lostTargets() M {
	ids := byID(b.servers())
	refs := Obj(b.state["serverRefs"])
	out := M{}
	check := func(key, id string) {
		if !isServerTarget(id) {
			return
		}
		if s := ids[id]; s != nil && (!isAutoGroup(s) || len(b.groupMembers(s)) > 0) {
			return
		}
		out[key] = OrS(PS(refs, id, "name"), "сервер удалён")
	}
	for k, v := range Obj(b.settings()["serviceSets"]) {
		check("set:"+k, Str(v))
	}
	for _, a := range objs(b.state["apps"]) {
		check("app:"+strings.ToLower(Str(a["exe"])), Str(a["server"]))
	}
	for i, x := range objs(Path(b.state, "profile", "serverBindings")) {
		check(fmt.Sprintf("bind:%d", i), Str(x["server"]))
	}
	return out
}

// под mu: группы «Авто» для генератора
func (b *Backend) groupTargets() []M {
	var out []M
	for _, g := range b.groupList() {
		var ids []string
		for _, m := range g.members {
			ids = append(ids, Str(m["id"]))
		}
		out = append(out, M{"id": g.g["id"], "name": g.g["name"], "members": ToL(ids)})
	}
	return out
}

// normalizeSetExtras — свои наборы и то, что человек добавил в наборы каталога: домены, шаблоны и программы. Непонятные строки не
// сохраняются, причина возвращается.
func normalizeSetExtras(in M) (M, []error) {
	out := M{}
	var errs []error
	for id, v := range in {
		m := Obj(v)
		if m == nil || !KnownSet(id, in) {
			continue
		}
		var keep []string
		for _, line := range StrList(m["domains"]) {
			line = strings.TrimSpace(line)
			if line == "" || len(keep) >= 2000 {
				continue
			}
			if _, err := ParseUserRule(line); err != nil {
				errs = append(errs, err)
				continue
			}
			keep = append(keep, line) // храним то, что вписал человек: так понятнее при редактировании
		}
		var apps []string
		for _, e := range StrList(m["apps"]) {
			if e = strings.TrimSpace(e); e != "" && !strings.ContainsAny(e, `/\:*?"<>|`) && len(apps) < 100 {
				apps = append(apps, e)
			}
		}
		members, have := L{}, map[string]bool{}
		for _, x := range objs(m["members"]) {
			if x = normalizeMember(x); x != nil && !have[Str(x["key"])] && len(members) < 300 {
				have[Str(x["key"])] = true
				members = append(members, x)
			}
		}
		keep, apps = uniqStr(keep), uniqStr(apps)
		if len(keep)+len(apps)+len(members) == 0 && !IsMySet(id) {
			continue
		}
		one := M{"domains": ToL(keep), "apps": ToL(apps), "members": members}
		if IsMySet(id) {
			name := []rune(strings.TrimSpace(Str(m["name"])))
			one["name"] = OrS(string(name[:min(len(name), 60)]), "Мой набор")
			one["order"], _ = Num(m["order"])
			if Truthy(m["quick"]) {
				one["quick"] = true
			}
		}
		out[id] = one
	}
	return out, errs
}

// SetSetExtras — сохранить состав одного набора. Чего в v нет, то остаётся как было.
func (b *Backend) SetSetExtras(id string, v M) (M, error) {
	b.mu.Lock()
	all := CopyM(Obj(b.settings()["setExtras"]))
	b.mu.Unlock()
	if all == nil {
		all = M{}
	}
	if !KnownSet(id, all) {
		return nil, fmt.Errorf("Набор не найден")
	}
	was := Obj(all[id])
	one, errs := normalizeSetExtras(M{id: Merge(was, v)})
	if err := JoinErrs(errs); err != nil {
		return nil, err
	}
	delete(all, id)
	if x := Obj(one[id]); x != nil {
		if s := strings.TrimSpace(Str(v["name"])); s != "" && s != Str(was["name"]) {
			delete(x, "quick") // названный человеком набор больше не «Мои программы …»: сам он не исчезнет
		}
		all[id] = x
	}
	if err := b.SetSettings(M{"setExtras": all}); err != nil {
		return nil, err
	}
	return M{"saved": one[id]}, nil
}

// changedTargets — какие наборы получили другую цель. ok=false — набор включили, выключили или перевели
// «напрямую»/«блокировать»: это меняет сами правила, нужен новый конфиг.
func changedTargets(prefix string, old, next M) (diff map[string]string, ok bool) {
	diff = map[string]string{}
	viaVPN := func(t string) bool { return t != "" && t != "direct" && t != "block" }
	for _, k := range uniqStr(append(sortedKeys(old), sortedKeys(next)...)) {
		o, n := Str(old[k]), Str(next[k])
		if o == n {
			continue
		}
		if !viaVPN(o) || !viaVPN(n) {
			return nil, false
		}
		diff[prefix+k] = n
	}
	return diff, true
}

// hotTargets — перевести маршруты на другие серверы без перезапуска ядра: у каждого маршрута свой селектор, в нём все
// серверы и группы. Открытые соединения доживают на старом сервере, новые идут уже через новый.
func (b *Backend) hotTargets(diff map[string]string) bool {
	b.mu.Lock()
	h, off := b.hot, b.routesOff()
	ok := h != nil && h.ok && Str(b.status["state"]) == "on" && !Truthy(Obj(b.settings()["warp"])["on"])
	sel := CopyM(b.routeSel)
	b.mu.Unlock()
	if !ok {
		return false
	}
	type move struct{ key, tag, to string }
	var moves []move
	for key, t := range diff {
		tag, to := PS(sel, key, "tag"), h.routeTo(t)
		if tag == "" || to == "" || !slices.Contains(h.options[tag], to) {
			return false
		}
		moves = append(moves, move{key, tag, to})
	}
	for _, m := range moves {
		if slices.Contains(off, m.key) {
			continue // ползунок выключен: новая цель вступит в силу, когда маршрут включат
		}
		if err := b.clashDo("PUT", "/proxies/"+url.PathEscape(m.tag), jsonName(m.to)); err != nil {
			return false
		}
	}
	b.mu.Lock()
	for _, m := range moves {
		if r := Obj(b.routeSel[m.key]); r != nil {
			r["target"] = m.to
		}
	}
	b.mu.Unlock()
	return true
}

// routeTo — выход в работающем ядре для цели маршрута; «» — такого нет, нужен новый конфиг.
func (h *hotSel) routeTo(target string) string {
	if target == "proxy" || target == "vpn" {
		if h.svc != "" {
			return "svc"
		}
		return "proxy"
	}
	return h.tags[target]
}
