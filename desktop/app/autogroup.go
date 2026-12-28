package app

import (
	"errors"
	"strings"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Своя группа «Авто»: пользователь сам выбирает серверы, а подключение держит самый быстрый из них
// и переходит на другой, если текущий перестал отвечать (urltest ядра). В списке серверов группа —
// обычная строка с protocol "auto" и autoGroup: {members: [id], tolerance: мс}.

func isAutoGroup(s M) bool { return Obj(s["autoGroup"]) != nil }

// под mu: живые участники группы в порядке, который задал пользователь.
// После обновления подписки id серверов бывают новыми: тогда участник находится по отпечатку
// (протокол, адрес, порт, имя), потом по имени и протоколу, и id в группе обновляется.
func (b *Backend) groupMembers(g M) []M {
	ag := Obj(g["autoGroup"])
	ids := StrList(ag["members"])
	refs := objs(ag["refs"])
	var out []M
	changed := false
	for i, id := range ids {
		x := b.serverByID(id)
		if x == nil && i < len(refs) {
			x = b.findByRef(refs[i])
			if x != nil {
				ids[i], changed = Str(x["id"]), true
			}
		}
		if x != nil && !isAutoGroup(x) {
			out = append(out, x)
		}
	}
	if changed {
		ag["members"] = ToL(ids)
	}
	return out
}

func serverRef(x M) M {
	return M{"key": serverKey(x), "triple": serverTriple(x), "name": x["name"], "protocol": x["protocol"], "subId": x["subId"]}
}

// под mu
// Сначала полный отпечаток, потом адрес с портом (имя провайдеры меняют постоянно), потом имя (сменился адрес).
// Своя подписка важнее чужой; если подходит несколько разных серверов, ни один не берём: угадывать страну нельзя.
func (b *Backend) findByRef(r M) M {
	list := b.servers()
	if Truthy(r["group"]) {
		for _, x := range list {
			if isAutoGroup(x) && Str(x["name"]) == Str(r["name"]) {
				return x
			}
		}
		return nil
	}
	for _, fits := range []func(M) bool{
		func(x M) bool { return serverKey(x) == Str(r["key"]) },
		func(x M) bool { return Str(r["triple"]) != "" && serverTriple(x) == Str(r["triple"]) },
		func(x M) bool {
			return Str(x["name"]) == Str(r["name"]) && Str(x["protocol"]) == Str(r["protocol"])
		},
	} {
		var own, all []M
		for _, x := range list {
			if isAutoGroup(x) || !fits(x) {
				continue
			}
			all = append(all, x)
			if Str(x["subId"]) == Str(r["subId"]) {
				own = append(own, x)
			}
		}
		if len(own) == 1 {
			return own[0]
		}
		if len(own) == 0 && len(all) == 1 {
			return all[0]
		}
		if len(own) > 1 && serverKey(own[0]) == serverKey(own[1]) { // полные повторы: любой из них — тот же сервер
			return own[0]
		}
	}
	return nil
}

// SaveAutoGroup создаёт или меняет свою группу «Авто». Возвращает id.
func (b *Backend) SaveAutoGroup(p M) (string, error) {
	name := strings.TrimSpace(Str(p["name"]))
	if name == "" {
		name = "Моё авто"
	}
	var members []string
	b.mu.Lock()
	for _, id := range uniqStr(StrList(p["members"])) {
		if x := b.serverByID(id); x != nil && !isAutoGroup(x) {
			members = append(members, id)
		}
	}
	if len(members) < 2 {
		b.mu.Unlock()
		return "", errors.New("Выберите хотя бы два сервера: группе нужно, между чем переключаться.")
	}
	tol := Int(p["tolerance"])
	if tol <= 0 {
		tol = 150
	}
	id := Str(p["id"])
	refs := L{}
	for _, id := range members {
		refs = append(refs, serverRef(b.serverByID(id)))
	}
	mode := Str(p["mode"])
	if mode != "balance" {
		mode = "fast"
	}
	g := M{"protocol": "auto", "name": name, "address": "", "port": 0, "autoGroup": M{"members": ToL(members), "refs": refs, "tolerance": min(tol, 2000), "mode": mode}}
	list, found := L{}, false
	for _, x := range b.servers() {
		if id != "" && Str(x["id"]) == id && isAutoGroup(x) {
			g["id"], found = id, true
			list = append(list, g)
			continue
		}
		list = append(list, x)
	}
	if !found {
		id = "auto-" + uid()
		g["id"] = id
		list = append(list, g)
	}
	b.state["servers"] = list
	b.mu.Unlock()
	b.saveAndPush()
	return id, nil
}

func withoutGroups(list []M) []M {
	out := make([]M, 0, len(list))
	for _, x := range list {
		if !isAutoGroup(x) {
			out = append(out, x)
		}
	}
	return out
}
