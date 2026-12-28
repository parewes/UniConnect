package app

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Постоянный туннель. Все серверы, свои группы «Авто» и группы автовыбора протокола лежат в одном
// селекторе proxy. Сменить сервер = переключить селектор через API ядра: TUN не пересоздаётся,
// трафик ни на миг не уходит напрямую, а маршруты сервисов (свой селектор svc) вообще не трогаются.

type hotSel struct {
	tags    map[string]string   // id сервера или группы → тег в селекторах
	auto    map[string]string   // id сервера → тег группы автовыбора протокола (соседи на одном адресе)
	names   map[string][]string // тег группы → протоколы или имена участников
	kinds   map[string]string   // тег группы → "proto" | "group" | "pool"
	bal     map[string]bool     // группа «balance»: участники работают вместе
	cur     string              // что выбрано в proxy
	svc     string              // что выбрано в svc («» — канала нет)
	ok      bool                // можно переключать без переподключения
	options map[string][]string // селектор → что в нём есть
	kept    bool                // применена на ходу: соединения прежние

	// умное переключение (smart.go): группы, в которых сервер выбирает программа, а не ядро
	ids       map[string]string   // тег сервера → его id
	smart     map[string][]string // тег группы → теги участников
	first     map[string]string   // тег группы → с кого начали
	tolerance map[string]int      // тег группы → на сколько мс другой сервер должен быть лучше
}

type groupInfo struct {
	g       M
	members []M
}

// selectionConfig дописывает в конфиг группы и выставляет, что выбрано в proxy и svc.
func selectionConfig(cfg M, serverTags M, groups []groupInfo, resolved map[string][]string, selID, groupID string, autoProto bool, svcID string, canBalance, protoTogether bool, pool []string, autoPick, smart bool) *hotSel {
	h := &hotSel{tags: map[string]string{}, auto: map[string]string{}, names: map[string][]string{}, kinds: map[string]string{}, bal: map[string]bool{},
		ids: map[string]string{}, smart: map[string][]string{}, first: map[string]string{}, tolerance: map[string]int{}}
	var proxy, svc M
	byTag := map[string]M{}
	for _, o := range append(objs(cfg["outbounds"]), objs(cfg["endpoints"])...) {
		byTag[Str(o["tag"])] = o
		if Str(o["type"]) == "selector" {
			switch Str(o["tag"]) {
			case "proxy":
				proxy = o
			case "svc":
				svc = o
			}
		}
	}
	if proxy == nil {
		return h
	}
	h.ok = true
	idOf := map[string]string{}
	for id, t := range serverTags {
		h.tags[id] = Str(t)
		idOf[Str(t)] = id
	}
	h.ids = idOf
	add := func(o M) {
		cfg["outbounds"] = append(Arr(cfg["outbounds"]), o)
		t := Str(o["tag"])
		h.bal[t] = Str(o["type"]) == "balance"
		proxy["outbounds"] = append(Arr(proxy["outbounds"]), t)
		if svc != nil {
			svc["outbounds"] = append(Arr(svc["outbounds"]), t)
		}
	}
	defer func() {
		h.options = map[string][]string{}
		for _, o := range objs(cfg["outbounds"]) {
			if Str(o["type"]) == "selector" {
				h.options[Str(o["tag"])] = StrList(o["outbounds"])
			}
		}
	}()
	group := func(tag string, members []string, tolerance int, together bool) M {
		if together { // «работать сообща»: соединения раскладываются по всем живым участникам, упавший выпадает
			return M{"type": "balance", "tag": tag, "outbounds": ToL(members), "url": "http://cp.cloudflare.com/generate_204", "interval": "1m", "idle_timeout": "30m"}
		}
		if smart { // сервер выбирает программа: история, потери, игра (smart.go)
			h.smart[tag], h.tolerance[tag] = members, tolerance
			return M{"type": "selector", "tag": tag, "outbounds": ToL(members), "default": members[0], "interrupt_exist_connections": false}
		}
		return M{"type": "urltest", "tag": tag, "outbounds": ToL(members), "url": "http://cp.cloudflare.com/generate_204", "interval": "1m",
			"tolerance": max(tolerance, 50), "idle_timeout": "30m", "interrupt_exist_connections": true}
	}
	// свои группы «Авто»
	for _, gi := range groups {
		var members, names []string
		for _, m := range gi.members {
			if t := Str(serverTags[Str(m["id"])]); t != "" {
				members = append(members, t)
				names = append(names, Str(m["name"]))
			}
		}
		if len(members) < 2 {
			continue
		}
		tag := "grp-" + Str(gi.g["id"])
		ag := Obj(gi.g["autoGroup"])
		o := group(tag, members, Int(ag["tolerance"]), Str(ag["mode"]) == "balance" && canBalance)
		add(o)
		h.tags[Str(gi.g["id"])] = tag
		h.names[tag], h.kinds[tag] = names, "group"
	}
	// автовыбор протокола: серверы на одном адресе (по имени или по IP)
	ips := func(host string) []string {
		if net.ParseIP(host) != nil {
			return []string{host}
		}
		return resolved[host]
	}
	same := func(a, c string) bool {
		if a == "" || c == "" {
			return false
		}
		if strings.EqualFold(a, c) {
			return true
		}
		for _, x := range ips(a) {
			if slices.Contains(ips(c), x) {
				return true
			}
		}
		return false
	}
	type cluster struct {
		host string
		tags []string
	}
	var clusters []*cluster
	tags := make([]string, 0, len(idOf))
	for t := range idOf {
		tags = append(tags, t)
	}
	order := map[string]int{}
	for i, t := range StrList(proxy["outbounds"]) {
		order[t] = i
	}
	sort.Slice(tags, func(i, j int) bool { return order[tags[i]] < order[tags[j]] })
	for _, t := range tags {
		o := byTag[t]
		if o == nil {
			continue
		}
		host := hostOfOutbound(o)
		var hit *cluster
		for _, c := range clusters {
			if same(c.host, host) {
				hit = c
				break
			}
		}
		if hit == nil {
			hit = &cluster{host: host}
			clusters = append(clusters, hit)
		}
		hit.tags = append(hit.tags, t)
	}
	for i, c := range clusters {
		if len(c.tags) < 2 {
			continue
		}
		tag := fmt.Sprintf("auto-%d", i+1)
		add(group(tag, c.tags, 300, protoTogether && canBalance))
		var names []string
		for _, t := range c.tags {
			h.auto[idOf[t]] = tag
			names = append(names, protoNames[Str(byTag[t]["type"])])
		}
		h.names[tag], h.kinds[tag] = names, "proto"
	}
	// «Авто-выбор»: пул серверов в одной группе
	var poolTags, poolNames []string
	for _, id := range pool {
		if t := h.tags[id]; t != "" && !strings.HasPrefix(t, "grp-") && len(poolTags) < 40 {
			poolTags = append(poolTags, t)
			poolNames = append(poolNames, t)
		}
	}
	if len(poolTags) >= 2 && smart {
		add(group("pool", poolTags, 120, false))
	} else if len(poolTags) >= 2 {
		add(M{"type": "urltest", "tag": "pool", "outbounds": ToL(poolTags), "url": "http://cp.cloudflare.com/generate_204", "interval": "2m",
			"tolerance": 120, "idle_timeout": "30m", "interrupt_exist_connections": true})
	}
	if len(poolTags) >= 2 {
		h.tags["@pool"], h.names["pool"], h.kinds["pool"] = "pool", poolNames, "pool"
	}
	pick := func(id string) string {
		if t := h.tags[id]; strings.HasPrefix(t, "grp-") {
			return t
		}
		if autoProto && h.auto[id] != "" {
			return h.auto[id]
		}
		return h.tags[id]
	}
	cur := ""
	if autoPick {
		cur = h.tags["@pool"]
	}
	if cur == "" && groupID != "" {
		cur = h.tags[groupID]
	}
	if cur == "" {
		cur = pick(selID)
	}
	if cur != "" {
		proxy["default"] = cur
		h.cur = cur
	}
	if svc != nil {
		if t := pick(svcID); t != "" {
			svc["default"] = t
		}
		h.svc = Str(svc["default"])
	}
	return h
}

// clashDo — запрос к API работающего ядра.
func (b *Backend) clashDo(method, path, body string) error {
	b.mu.Lock()
	api := CopyM(b.apiInfo)
	b.mu.Unlock()
	if Int(api["apiPort"]) == 0 {
		return errNoSwitch
	}
	b.hotGen.Add(1) // если сейчас собирается новая конфигурация, она учтёт это переключение
	req, _ := http.NewRequest(method, fmt.Sprintf("http://127.0.0.1:%d%s", Int(api["apiPort"]), path), strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+Str(api["secret"]))
	req.Header.Set("Content-Type", "application/json")
	res, err := (&http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{Proxy: nil}}).Do(req)
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("API ядра: HTTP %d", res.StatusCode)
	}
	// запоминаем переключённое: если новая конфигурация не запустится, прежняя вернётся с этим же выбором
	var v M
	_ = json.Unmarshal([]byte(body), &v)
	b.mu.Lock()
	defer b.mu.Unlock()
	if tag, ok := strings.CutPrefix(path, "/proxies/"); ok && method == "PUT" {
		if t, err := url.PathUnescape(tag); err == nil && b.selNow != nil {
			b.selNow[t] = Str(v["name"])
		}
	} else if path == "/configs" {
		b.modeNow = Str(v["mode"])
	}
	return nil
}

func jsonName(tag string) string {
	b, _ := json.Marshal(M{"name": tag})
	return string(b)
}

// hotTag — тег, на который переключить proxy для сервера или группы id; «» — так нельзя.
func (b *Backend) hotTag(id string) (string, *hotSel) {
	b.mu.Lock()
	defer b.mu.Unlock()
	h := b.hot
	if h == nil || !h.ok || Str(b.status["state"]) != "on" || b.apiInfo == nil {
		return "", nil
	}
	if Truthy(Obj(b.settings()["warp"])["on"]) { // WARP-цепочка собирается под выбранный сервер
		return "", nil
	}
	srv := b.serverByID(id)
	if srv == nil {
		return "", nil
	}
	t := h.tags[id]
	if !isAutoGroup(srv) && Truthy(b.settings()["autoProto"]) && h.auto[id] != "" {
		t = h.auto[id]
	}
	return t, h
}

// hotSwitch — сменить основной сервер без переподключения. false — нужно переподключаться.
func (b *Backend) hotSwitch(id string) bool {
	tag, h := b.hotTag(id)
	if tag == "" {
		return false
	}
	t0 := time.Now()
	if err := b.clashDo("PUT", "/proxies/proxy", jsonName(tag)); err != nil {
		b.Log("Быстрая смена сервера не удалась (" + err.Error() + "), переподключаюсь.")
		return false
	}
	b.mu.Lock()
	h.cur, b.liveSelected = tag, id
	b.autoNames = h.names[tag]
	srv := b.serverByID(id)
	name := Str(srv["name"])
	next := CopyM(b.status)
	b.mu.Unlock()
	delete(next, "state")
	next = Merge(next, h.statusFor(tag))
	next["serverName"] = name
	b.setStatus("on", next)
	extra := ""
	if h.svc != "" {
		extra = " Маршруты сервисов остались на своём канале."
	}
	b.Log(fmt.Sprintf("Сервер переключён за %d мс без переподключения: «%s».%s", time.Since(t0).Milliseconds(), name, extra))
	return true
}

// hotService — канал сервисов без переподключения.
func (b *Backend) hotService(id string) bool {
	b.mu.Lock()
	h := b.hot
	ok := h != nil && h.ok && h.svc != "" && Str(b.status["state"]) == "on"
	var tag string
	if ok {
		tag = h.tags[id]
		if srv := b.serverByID(id); srv != nil && !isAutoGroup(srv) && Truthy(b.settings()["autoProto"]) && h.auto[id] != "" {
			tag = h.auto[id]
		}
	}
	b.mu.Unlock()
	if !ok || tag == "" {
		return false
	}
	if err := b.clashDo("PUT", "/proxies/svc", jsonName(tag)); err != nil {
		return false
	}
	b.mu.Lock()
	h.svc = tag
	b.mu.Unlock()
	return true
}

// hotAutoProto — автовыбор протокола вкл/выкл без переподключения.
func (b *Backend) hotAutoProto(on bool) bool {
	b.mu.Lock()
	h := b.hot
	sel := Str(b.state["selectedServerId"])
	srv := b.serverByID(sel)
	ok := h != nil && h.ok && Str(b.status["state"]) == "on" && srv != nil && !isAutoGroup(srv) && !Truthy(Obj(b.settings()["warp"])["on"])
	pick := Truthy(b.settings()["autoPick"])
	b.mu.Unlock()
	if !ok {
		return false
	}
	if pick { // сейчас работает «Авто-выбор»: автовыбор протокола вступит в силу, когда его выключат
		return true
	}
	tag := h.tags[sel]
	if on && h.auto[sel] != "" {
		tag = h.auto[sel]
	}
	if tag == "" {
		return false
	}
	if tag != h.cur {
		if err := b.clashDo("PUT", "/proxies/proxy", jsonName(tag)); err != nil {
			return false
		}
	}
	b.mu.Lock()
	h.cur = tag
	b.autoNames = h.names[tag]
	next := CopyM(b.status)
	b.mu.Unlock()
	delete(next, "state")
	next = Merge(next, h.statusFor(tag))
	b.setStatus("on", next)
	b.Log(map[bool]string{true: "Автовыбор протокола включён без переподключения.", false: "Автовыбор протокола выключен без переподключения."}[on])
	return true
}

// под mu: группы «Авто» с живыми участниками
func (b *Backend) groupList() []groupInfo {
	var out []groupInfo
	for _, x := range b.servers() {
		if isAutoGroup(x) {
			out = append(out, groupInfo{g: x, members: b.groupMembers(x)})
		}
	}
	return out
}

// hotNowTag — группа, у которой спрашивать «сейчас:» (urltest/balance), «» — не группа.
func (h *hotSel) nowTag() string {
	if h == nil || h.kinds[h.cur] == "" {
		return ""
	}
	return h.cur
}

// serviceVia — канал сервисов для генератора: id сервера или группы; «» — маршруты идут за основным.
// Пока пользователь канал не выбирал, он закрепляется за тем, что выбрано сейчас: дальше смена
// основного сервера сервисы не двигает (раньше они уезжали вместе с ним в другую страну).
func (b *Backend) serviceVia(set M, selID string) string {
	v := Str(Obj(set["svc"])["server"])
	if v == "main" {
		return ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if v != "" && b.serverByID(v) != nil {
		return v
	}
	cur := Str(b.state["selectedServerId"])
	if b.serverByID(cur) == nil {
		cur = selID
	}
	if v == "" && cur != "" {
		b.settings()["svc"] = M{"server": cur}
		go b.saveAndPush()
	}
	return cur
}

// hotPick — «Авто-выбор» вкл/выкл без переподключения: proxy → группа pool или выбранный сервер.
func (b *Backend) hotPick(on bool) bool {
	b.mu.Lock()
	h := b.hot
	sel := Str(b.state["selectedServerId"])
	ok := h != nil && h.ok && Str(b.status["state"]) == "on" && !Truthy(Obj(b.settings()["warp"])["on"])
	autoProto := Truthy(b.settings()["autoProto"])
	srv := b.serverByID(sel)
	b.mu.Unlock()
	if !ok {
		return false
	}
	tag := h.tags["@pool"]
	if !on {
		tag = h.tags[sel]
		if srv != nil && !isAutoGroup(srv) && autoProto && h.auto[sel] != "" {
			tag = h.auto[sel]
		}
	}
	if tag == "" {
		return false
	}
	if err := b.clashDo("PUT", "/proxies/proxy", jsonName(tag)); err != nil {
		return false
	}
	b.mu.Lock()
	h.cur = tag
	b.autoNames = h.names[tag]
	next := CopyM(b.status)
	b.mu.Unlock()
	delete(next, "state")
	next["autoPick"] = on
	if on {
		next["serverName"] = "Авто-выбор"
	} else if srv != nil {
		next["serverName"] = Str(srv["name"])
	}
	next = Merge(next, h.statusFor(tag))
	b.setStatus("on", next)
	b.smart.poke()
	b.Log(map[bool]string{true: "Авто-выбор включён: работает лучший сервер из списка, с упавшего UniConnect уходит сам — без переподключения.", false: "Авто-выбор выключен: снова выбранный сервер."}[on])
	return true
}

// poolIDs — серверы для «Авто-выбора»: список автоподключения, а если он пуст — все рабочие.
func (b *Backend) poolIDs() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	ids := StrList(Path(b.settings(), "auto", "ids"))
	if len(ids) > 0 {
		return ids
	}
	for _, x := range b.servers() {
		if !isAutoGroup(x) && !Truthy(x["warp"]) {
			ids = append(ids, Str(x["id"]))
		}
	}
	return ids
}

// statusFor — поля статуса о том, что выбрано в proxy (для главной: «Авто вкл», «сейчас: …»).
func (h *hotSel) statusFor(tag string) M {
	if h == nil {
		return M{}
	}
	k := h.kinds[tag]
	return M{"autoProto": k == "proto", "autoGroup": k == "group", "autoPick": k == "pool", "together": h.bal[tag], "autoNames": ToL(h.names[tag])}
}

// corePing — задержка через уже работающее ядро: GET /proxies/<сервер>/delay (как в клиентах Clash).
// Настоящий запрос через сервер, но без запуска отдельного ядра на каждый пинг: так Hysteria2, TUIC,
// WireGuard и «точный пинг» проверяются быстро и не упираются в долгий старт ядра на Windows.
// -2 — ядро не запущено или этого сервера в нём нет: тогда проверяем по-старому, временным ядром.
func (b *Backend) corePing(s M, probeURL string, timeout time.Duration, attempts int) int {
	b.mu.Lock()
	h, api := b.hot, CopyM(b.apiInfo)
	running := Str(b.status["state"]) == "on"
	b.mu.Unlock()
	if h == nil || api == nil || !running || Int(api["apiPort"]) == 0 {
		return -2
	}
	tag := h.tags[Str(s["id"])]
	if tag == "" || strings.HasPrefix(tag, "grp-") {
		return -2
	}
	path := fmt.Sprintf("/proxies/%s/delay?timeout=%d&url=%s", url.PathEscape(tag), timeout.Milliseconds(), url.QueryEscape(probeURL))
	ms := best(func() int {
		req, _ := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d%s", Int(api["apiPort"]), path), nil)
		req.Header.Set("Authorization", "Bearer "+Str(api["secret"]))
		res, err := (&http.Client{Timeout: timeout + 2*time.Second, Transport: &http.Transport{Proxy: nil}}).Do(req)
		if err != nil {
			return -1
		}
		defer res.Body.Close()
		var m M
		if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&m) != nil {
			return -1
		}
		if d := Int(m["delay"]); d > 0 {
			return d
		}
		return -1
	}, max(1, attempts))
	b.mu.Lock()
	stopped := b.hot != h || Str(b.status["state"]) != "on" // ядро сменилось или остановлено посреди проверки: неудача не говорит о сервере
	b.mu.Unlock()
	same := probeURL == qualityURL || strings.HasPrefix(probeURL, "http://") // с другим адресом проверки цифры не сравнить
	if same && !(ms < 0 && stopped) {
		b.quality.add(qualityKey(s), ms, time.Now())
	}
	return ms
}
