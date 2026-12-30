package logic

import (
	_ "embed"
	"encoding/json"
	"sort"
	"strings"
)

// Наборы правил по сервисам (как «шаблоны» в Karing). Каталог — rulesets.json (полнее, чем в прежней версии, app/src/rulesets.js).

//go:embed rulesets.json
var rulesetsJSON []byte

// RuleSetGroups — группы наборов (нейросети, игры, …).
var RuleSetGroups L

// RuleSets — id набора → набор (с полем group).
var RuleSets = map[string]M{}
var ruleSetOrder = map[string]int{}
var ruleSetGroup = map[string]int{}

func init() {
	if err := json.Unmarshal(rulesetsJSON, &RuleSetGroups); err != nil {
		panic(err)
	}
	n := 0
	for i, g := range RuleSetGroups {
		gm := Obj(g)
		for _, it := range Arr(gm["items"]) {
			im := Merge(Obj(it), M{"group": gm["id"]})
			RuleSets[Str(im["id"])] = im
			ruleSetOrder[Str(im["id"])] = n
			ruleSetGroup[Str(im["id"])] = i
			n++
		}
	}
}

// RuleSetCatalog — для окна: без списков доменов, только названия и число правил.
func RuleSetCatalog() L {
	out := L{}
	for _, g := range RuleSetGroups {
		gm := Merge(Obj(g))
		items := L{}
		for _, it := range Arr(gm["items"]) {
			im := Obj(it)
			x := M{}
			for k, v := range im {
				if k != "match" {
					x[k] = v
				}
			}
			x["count"] = len(Arr(im["match"]))
			geo := L{}
			for _, m := range StrList(im["match"]) {
				if strings.HasPrefix(m, "geosite:") {
					geo = append(geo, m)
				}
			}
			x["geo"] = geo
			items = append(items, x)
		}
		gm["items"] = items
		out = append(out, gm)
	}
	return out
}

// WithExtras — свои домены, шаблоны CDN и программы, добавленные пользователем в набор: extras = { id: {domains, apps} }.
// Стандартный состав набора не меняется, поэтому обновление каталога их не стирает.
func WithExtras(sets []M, extras M) []M {
	for i, set := range sets {
		ex := Obj(extras[Str(set["id"])])
		if ex == nil {
			continue
		}
		rules, _ := ParseUserRules(StrList(ex["domains"]))
		members := toMs(ex["members"])
		sets[i] = Merge(set, M{
			"match": ToL(uniq(append(StrList(set["match"]), rules...))),
			"apps":  ToL(uniq(append(append(StrList(set["apps"]), StrList(ex["apps"])...), MemberExes(members)...))),
		})
		if paths := MemberPaths(members); len(paths) > 0 {
			sets[i]["paths"] = ToL(paths)
		}
	}
	return sets
}

func toMs(v any) (out []M) {
	for _, x := range Arr(v) {
		if m := Obj(x); m != nil {
			out = append(out, m)
		}
	}
	return
}

// ActiveRuleSets — { id: target } → [{ id, name, match, target }]: «блок» раньше остальных.
// Порядок внутри — как в каталоге (в JS был порядок добавления; в Go порядок ключей объекта не сохраняется).
func ActiveRuleSets(chosen M) []M {
	var out []M
	for id, t := range chosen {
		set := RuleSets[id]
		if set != nil && Truthy(t) {
			out = append(out, M{"id": id, "name": set["name"], "match": set["match"], "apps": set["apps"], "packages": set["packages"], "target": Str(t)})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		bi, bj := Str(out[i]["target"]) == "block", Str(out[j]["target"]) == "block"
		if bi != bj {
			return bi
		}
		// «Все нейросети» — после отдельных нейросетей: свой выбор у ChatGPT или Claude важнее общего. Но раньше других
		// групп: иначе Gemini забирал набор «Google», а Copilot — «Microsoft»
		if gi, gj := ruleSetGroup[Str(out[i]["id"])], ruleSetGroup[Str(out[j]["id"])]; gi != gj {
			return gi < gj
		}
		ui, uj := strings.HasSuffix(Str(out[i]["id"]), "-all"), strings.HasSuffix(Str(out[j]["id"]), "-all")
		if ui != uj {
			return uj
		}
		return ruleSetOrder[Str(out[i]["id"])] < ruleSetOrder[Str(out[j]["id"])]
	})
	return out
}
