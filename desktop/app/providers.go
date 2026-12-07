package app

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Правила провайдеров: ссылка happ://routing/…, адрес с правилами (JSON Xray/sing-box, Clash, список) или
// вставленный текст. Добавляются к профилю маршрутизации слоем, каждый источник включается отдельно,
// ссылки обновляются сами раз в 12 часов. Правила из подписки (заголовок routing или ссылка в теле)
// попадают сюда же выключенными — включить их можно одним нажатием.

const providerRefresh = 12 * time.Hour

// под mu
func (b *Backend) providerList() []M { return objs(b.state["providerRules"]) }

func providerPublic(x M) M {
	r := Obj(x["rules"])
	c := func(g string) int { return len(Arr(Obj(r[g])["domains"])) + len(Arr(Obj(r[g])["ips"])) }
	return M{"id": x["id"], "name": x["name"], "url": x["url"], "kind": x["kind"], "subId": x["subId"], "enabled": Truthy(x["enabled"]),
		"action": x["action"], "updatedAt": x["updatedAt"], "error": x["error"],
		"counts": M{"direct": c("direct"), "proxy": c("proxy"), "block": c("block")}}
}

// под mu (для PublicState)
func (b *Backend) providersPublicLocked() L {
	out := L{}
	for _, x := range b.providerList() {
		out = append(out, providerPublic(x))
	}
	return out
}

func isURL(s string) bool {
	u, err := url.Parse(strings.TrimSpace(s))
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func fetchRulesText(raw string) (string, error) {
	res, err := httpGet(strings.TrimSpace(raw), map[string]string{"User-Agent": "UniConnect/" + Version}, 25*time.Second)
	if err != nil {
		return "", fmt.Errorf("не загрузилось: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return "", fmt.Errorf("сервер ответил HTTP %d", res.StatusCode)
	}
	body, _ := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	// некоторые панели отдают правила заголовком routing (как Happ)
	if h := res.Header.Get("routing"); h != "" && len(strings.TrimSpace(string(body))) == 0 {
		return h, nil
	}
	return string(body), nil
}

// AddProviderRules — источник по ссылке или текстом. action — куда отнести записи без указания.
func (b *Backend) AddProviderRules(p M) (M, error) {
	src := strings.TrimSpace(Str(p["source"]))
	action := Str(p["action"])
	if action != "direct" && action != "block" {
		action = "proxy"
	}
	text, link := src, ""
	if isURL(src) {
		link = src
		t, err := fetchRulesText(src)
		if err != nil {
			return nil, errors.New("Правила " + err.Error())
		}
		text = t
	}
	name, rules, n, err := ParseProviderRules(text, action)
	if err != nil {
		return nil, err
	}
	if s := strings.TrimSpace(Str(p["name"])); s != "" {
		name = s
	}
	if name == "" {
		if link != "" {
			u, _ := url.Parse(link)
			name = "Правила " + u.Host
		} else {
			name = "Мои правила"
		}
	}
	kind := "text"
	if link != "" {
		kind = "url"
	} else if reRoutingDeepLink(src) {
		kind = "link"
	}
	x := M{"id": uid(), "name": name, "url": link, "kind": kind, "enabled": true, "action": action, "rules": rules,
		"updatedAt": time.Now().UnixMilli()}
	if kind == "link" {
		x["source"] = src
	}
	b.mu.Lock()
	b.state["providerRules"] = append(Arr(b.state["providerRules"]), x)
	b.mu.Unlock()
	b.saveAndPush()
	b.Log(fmt.Sprintf("Правила провайдера «%s» добавлены: %d записей.", name, n))
	b.reconnectIfOn(300, "добавлены правила провайдера «"+name+"»")
	return providerPublic(x), nil
}

func reRoutingDeepLink(s string) bool {
	return strings.Contains(strings.ToLower(s), "://routing/")
}

// ProviderRulesContent — сами записи набора (в общем состоянии только их число: списки бывают на тысячи строк).
func (b *Backend) ProviderRulesContent(id string) (M, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, y := range b.providerList() {
		if Str(y["id"]) != id {
			continue
		}
		out := M{}
		for _, g := range []string{"direct", "proxy", "block"} {
			gr := Obj(Obj(y["rules"])[g])
			out[g] = ToL(append(StrList(gr["domains"]), StrList(gr["ips"])...))
		}
		return out, nil
	}
	return nil, errors.New("Таких правил уже нет.")
}

// SetProviderRules — вкл/выкл, имя, действие по умолчанию.
func (b *Backend) SetProviderRules(id string, patch M) error {
	b.mu.Lock()
	var x M
	for _, y := range b.providerList() {
		if Str(y["id"]) == id {
			x = y
		}
	}
	if x == nil {
		b.mu.Unlock()
		return errors.New("Таких правил уже нет.")
	}
	changed := false
	if v, ok := patch["enabled"]; ok && Truthy(v) != Truthy(x["enabled"]) {
		x["enabled"], changed = Truthy(v), true
	}
	if v := strings.TrimSpace(Str(patch["name"])); v != "" {
		x["name"] = v
	}
	name := Str(x["name"])
	on := Truthy(x["enabled"])
	b.mu.Unlock()
	b.saveAndPush()
	if changed {
		b.reconnectIfOn(300, map[bool]string{true: "включены правила «" + name + "»", false: "выключены правила «" + name + "»"}[on])
	}
	return nil
}

func (b *Backend) RemoveProviderRules(id string) error {
	b.mu.Lock()
	list, was := L{}, false
	for _, y := range b.providerList() {
		if Str(y["id"]) == id {
			was = Truthy(y["enabled"])
			continue
		}
		list = append(list, y)
	}
	b.state["providerRules"] = list
	b.mu.Unlock()
	b.saveAndPush()
	if was {
		b.reconnectIfOn(300, "удалены правила провайдера")
	}
	return nil
}

// RefreshProviderRules — перечитать источники по ссылкам (id «» — все). Возвращает, сколько обновилось.
func (b *Backend) RefreshProviderRules(id string) (int, error) {
	b.mu.Lock()
	var todo []M
	for _, y := range b.providerList() {
		if (id == "" || Str(y["id"]) == id) && Str(y["url"]) != "" {
			todo = append(todo, M{"id": y["id"], "url": y["url"], "action": y["action"], "enabled": y["enabled"]})
		}
	}
	b.mu.Unlock()
	updated, applied := 0, false
	var lastErr error
	for _, t := range todo {
		text, err := fetchRulesText(Str(t["url"]))
		var rules M
		if err == nil {
			_, rules, _, err = ParseProviderRules(text, Str(t["action"]))
		}
		b.mu.Lock()
		for _, y := range b.providerList() {
			if Str(y["id"]) != Str(t["id"]) {
				continue
			}
			if err != nil {
				y["error"] = err.Error()
				lastErr = err
				continue
			}
			delete(y, "error")
			y["updatedAt"] = time.Now().UnixMilli()
			if !jsonEqual(y["rules"], rules) {
				y["rules"] = rules
				updated++
				applied = applied || Truthy(y["enabled"])
			}
		}
		b.mu.Unlock()
	}
	b.saveAndPush()
	if applied {
		b.reconnectIfOn(500, "обновились правила провайдера")
	}
	if len(todo) == 1 && lastErr != nil {
		return 0, lastErr
	}
	return updated, nil
}

// providerTick — фоновое обновление источников по ссылкам.
func (b *Backend) providerTick() {
	b.mu.Lock()
	stale := false
	for _, y := range b.providerList() {
		if Str(y["url"]) != "" && time.Since(time.UnixMilli(int64(Int(y["updatedAt"])))) > providerRefresh {
			stale = true
		}
	}
	b.mu.Unlock()
	if stale {
		_, _ = b.RefreshProviderRules("")
	}
}

// под mu: профиль + включённые правила провайдеров (без повторов)
func (b *Backend) profileWithProviders(profile M) M {
	var on []M
	for _, y := range b.providerList() {
		if Truthy(y["enabled"]) {
			on = append(on, y)
		}
	}
	if len(on) == 0 {
		return profile
	}
	rules := CopyM(Obj(profile["rules"]))
	for _, g := range []string{"direct", "proxy", "block"} {
		gr := CopyM(Obj(rules[g]))
		for _, k := range []string{"domains", "ips"} {
			seen := map[string]bool{}
			list := L{}
			add := func(e string) {
				if e != "" && !seen[strings.ToLower(e)] {
					seen[strings.ToLower(e)] = true
					list = append(list, e)
				}
			}
			for _, e := range StrList(gr[k]) {
				add(e)
			}
			for _, y := range on {
				for _, e := range StrList(Obj(Obj(y["rules"])[g])[k]) {
					add(e)
				}
			}
			gr[k] = list
		}
		rules[g] = gr
	}
	out := CopyM(profile)
	out["rules"] = rules
	return out
}

// под mu: правила, пришедшие с подпиской, — источником (выключенным, если он новый)
func (b *Backend) providerFromSub(sub M, text string) {
	name, rules, n, err := ParseProviderRules(text, "proxy")
	if err != nil || n == 0 {
		return
	}
	b.providerFromSubRules(sub, name, rules, n)
}

// под mu
func (b *Backend) providerFromSubRules(sub M, name string, rules M, n int) {
	title := "Подписка: " + Str(sub["name"])
	if name != "" {
		title += " — " + name
	}
	for _, y := range b.providerList() {
		if Str(y["subId"]) == Str(sub["id"]) {
			if !jsonEqual(y["rules"], rules) {
				y["rules"], y["updatedAt"] = rules, time.Now().UnixMilli()
			}
			return
		}
	}
	b.state["providerRules"] = append(Arr(b.state["providerRules"]), M{"id": uid(), "name": title, "kind": "sub", "subId": sub["id"],
		"enabled": false, "action": "proxy", "rules": rules, "updatedAt": time.Now().UnixMilli()})
	go b.Log(fmt.Sprintf("Подписка «%s» прислала свои правила маршрутизации (%d записей). Они в Маршрутизация → «Правила провайдеров», включаются одним нажатием.", sub["name"], n))
}
