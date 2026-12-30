package app

import (
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

var reInterface = regexp.MustCompile(`(?im)^\s*\[Interface\]`)

func (b *Backend) AddLinks(text string) (M, error) {
	added, bad, tg := 0, 0, 0
	kind := ""
	b.mu.Lock()
	have := map[string]bool{}
	for _, x := range b.servers() {
		have[Str(x["id"])] = true
	}
	add := func(s M) {
		if !have[Str(s["id"])] {
			b.state["servers"] = append(Arr(b.state["servers"]), s)
			have[Str(s["id"])] = true
			added++
		}
	}
	var err error
	switch {
	case reInterface.MatchString(text):
		var s M
		if s, err = ParseWgConf(text, ""); err == nil {
			add(s)
			kind = Str(s["protocol"])
		} else {
			err = fmt.Errorf("Конфиг не разобран: %v", err)
		}
	case LooksLikeOvpn(text):
		var s M
		if s, err = ParseOvpn(text, ""); err == nil {
			add(s)
			kind = "openvpn"
		} else {
			err = fmt.Errorf("Конфиг OpenVPN не разобран: %v", err)
		}
	case LooksLikeClash(text):
		var list []M
		list, bad, err = ParseClashYaml(text)
		for _, s := range list {
			add(s)
		}
		kind = "clash"
	default:
		for _, l := range strings.Split(text, "\n") {
			l = strings.TrimSpace(l)
			if l == "" {
				continue
			}
			if t := ParseTelegramProxy(l); t != nil {
				if b.addTelegramProxy(t, nil) {
					tg++
				}
				continue
			}
			if s, e := ParseServerLink(l); e == nil {
				add(s)
			} else {
				bad++
			}
		}
	}
	if err != nil {
		b.mu.Unlock()
		return nil, err
	}
	if b.state["selectedServerId"] == nil {
		b.fixSelection()
	}
	b.mu.Unlock()
	b.saveAndPush()
	out := M{"added": added, "bad": bad}
	if kind != "" {
		out["kind"] = kind
	}
	if tg > 0 {
		out["telegram"] = tg
	}
	return out, nil
}

// под mu
func (b *Backend) addTelegramProxy(t M, subID any) bool {
	for _, x := range objs(b.state["telegramProxies"]) {
		if Str(x["id"]) == Str(t["id"]) {
			return false
		}
	}
	t = CopyM(t)
	t["subId"] = subID
	b.state["telegramProxies"] = append(Arr(b.state["telegramProxies"]), t)
	return true
}

func (b *Backend) RemoveTelegramProxy(id string) {
	b.mu.Lock()
	out := L{}
	for _, x := range objs(b.state["telegramProxies"]) {
		if Str(x["id"]) != id {
			out = append(out, x)
		}
	}
	b.state["telegramProxies"] = out
	b.mu.Unlock()
	b.saveAndPush()
}

func (b *Backend) TelegramProxyLink(id string) any {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, x := range objs(b.state["telegramProxies"]) {
		if Str(x["id"]) == id {
			return x["link"]
		}
	}
	return nil
}

func (b *Backend) TelegramLink(kind string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	set := b.settings()
	key, pkey := "socks", "socksPort"
	if kind == "http" {
		key, pkey = "http", "httpPort"
	}
	port := Int(set[pkey])
	if b.ports != nil && Int(b.ports[key]) > 0 {
		port = Int(b.ports[key])
	}
	var user, pass string
	if a := Obj(set["proxyAuth"]); a != nil && Truthy(a["enabled"]) {
		user, pass = Str(a["user"]), Str(a["pass"])
	}
	return TelegramLinkFor(OrS(kind, "socks"), "127.0.0.1", port, user, pass)
}

func (b *Backend) hwidHeaders() map[string]string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.settings()["sendHwid"] == false {
		return map[string]string{}
	}
	if Str(b.state["hwid"]) == "" {
		u := uid() + uid() + uid() + uid()
		b.state["hwid"] = strings.ToUpper(u[:8] + "-" + u[8:12] + "-4" + u[13:16] + "-a" + u[17:20] + "-" + u[20:32])
	}
	osn := map[string]string{"win32": "Windows", "darwin": "macOS", "linux": "Linux"}[osName]
	return map[string]string{"x-hwid": Str(b.state["hwid"]), "x-device-os": OrS(osn, osName), "x-ver-os": osVersion(), "x-device-model": "PC " + runtime.GOARCH}
}

func osVersion() string {
	if b, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		return strings.TrimSpace(string(b))
	}
	return winVersion()
}

// subKey — ссылка подписки без мелких различий (регистр домена, «/» в конце, #метка, порядок параметров).
func subKey(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" {
		return strings.TrimRight(strings.TrimSpace(raw), "/")
	}
	q := u.Query().Encode()
	if q != "" {
		q = "?" + q
	}
	return u.Scheme + "://" + strings.ToLower(u.Host) + strings.TrimRight(u.Path, "/") + q
}

func serverKey(x M) string {
	return fmt.Sprintf("%v|%v|%v|%v", x["protocol"], x["address"], x["port"], x["name"])
}

func serverTriple(x M) string {
	return fmt.Sprintf("%v|%v|%v", x["protocol"], x["address"], x["port"])
}

// serverIdentity — содержимое сервера без имени, id, подписки и моста: сервер тот же, если не изменилось ничего, кроме имени.
func serverIdentity(x M) string {
	c := CopyM(x)
	for _, k := range []string{"id", "name", "subId", "via", "json", "keptSince"} {
		delete(c, k)
	}
	data, _ := json.Marshal(c) // ключи map сортируются сами
	return string(data)
}

// под mu
func (b *Backend) remapServerIDs(idMap map[string]string) {
	if len(idMap) == 0 {
		return
	}
	m := func(id string) string {
		if v, ok := idMap[id]; ok {
			return v
		}
		return id
	}
	for _, a := range objs(b.state["apps"]) {
		if s := Str(a["serverId"]); s != "" {
			a["serverId"] = m(s)
		}
		if s := Str(a["server"]); s != "" && !strings.HasPrefix(s, "proto:") {
			a["server"] = m(s)
		}
	}
	if s := Str(b.state["selectedServerId"]); s != "" {
		b.state["selectedServerId"] = m(s)
	}
	set := b.settings()
	if auto := Obj(set["auto"]); auto != nil {
		ids := []string{}
		for _, x := range StrList(auto["ids"]) {
			ids = append(ids, m(x))
		}
		auto["ids"] = ToL(uniqStr(ids))
	}
	for k, v := range Obj(set["serviceSets"]) {
		Obj(set["serviceSets"])[k] = m(Str(v))
	}
	binds := objs(Path(b.state, "profile", "serverBindings"))
	for _, p := range objs(b.state["profiles"]) { // и в сохранённых профилях: их включат позже
		binds = append(binds, objs(Path(p, "profile", "serverBindings"))...)
	}
	for _, x := range binds {
		x["server"] = m(Str(x["server"]))
	}
	for _, x := range b.servers() { // участники своих групп «Авто»
		if ag := Obj(x["autoGroup"]); ag != nil {
			ids := []string{}
			for _, id := range StrList(ag["members"]) {
				ids = append(ids, m(id))
			}
			ag["members"] = ToL(ids)
		}
	}
	if sv := Obj(set["svc"]); sv != nil && Str(sv["server"]) != "" {
		sv["server"] = m(Str(sv["server"]))
	}
}

func (b *Backend) dropDuplicateSubs() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	keep := map[string]M{}
	drop := map[string]bool{}
	for _, sub := range objs(b.state["subscriptions"]) {
		k := subKey(Str(sub["url"]))
		if keep[k] != nil {
			drop[Str(sub["id"])] = true
		} else {
			keep[k] = sub
		}
	}
	if len(drop) == 0 {
		return 0
	}
	subByID := map[string]M{}
	for _, s := range objs(b.state["subscriptions"]) {
		subByID[Str(s["id"])] = s
	}
	idMap := map[string]string{}
	list := b.servers()
	for _, x := range list {
		if !drop[Str(x["subId"])] {
			continue
		}
		main := keep[subKey(Str(subByID[Str(x["subId"])]["url"]))]
		for _, y := range list {
			if Str(y["subId"]) == Str(main["id"]) && serverKey(y) == serverKey(x) {
				idMap[Str(x["id"])] = Str(y["id"])
				break
			}
		}
	}
	b.remapServerIDs(idMap)
	if sel := b.serverByID(Str(b.state["selectedServerId"])); sel != nil && drop[Str(sel["subId"])] {
		b.state["selectedServerId"] = nil
		for _, x := range list {
			if !drop[Str(x["subId"])] {
				b.state["selectedServerId"] = x["id"]
				break
			}
		}
	}
	subs, srv := L{}, L{}
	for _, s := range objs(b.state["subscriptions"]) {
		if !drop[Str(s["id"])] {
			subs = append(subs, s)
		}
	}
	for _, x := range list {
		if !drop[Str(x["subId"])] {
			srv = append(srv, x)
		}
	}
	b.state["subscriptions"], b.state["servers"] = subs, srv
	go b.Log(fmt.Sprintf("Убраны повторы подписок: %d.", len(drop)))
	return len(drop)
}

type subFetch struct {
	servers         []M
	skipped, extra  int
	routing         M
	telegram        []M
	title, announce string
	routingText     string // правила провайдера из заголовка routing
	userinfo        M
	intervalHours   int
	failed          []string // «Авто»: форматы, которые не загрузились; часть типов серверов могла прийти только в них
}

// autoUAs — форматы для «Авто»: ссылки, JSON Xray (балансировщики, XHTTP), Clash/mihomo (AmneziaWG и др.).
var autoUAs = []struct{ ua, name string }{{"v2rayN/7.0", "ссылки v2rayN"}, {"Happ/3.0", "JSON Xray (Happ)"}, {"clash.meta", "Clash / mihomo"}}

// fetchSubscriptionAuto — «Авто»: подписка запрашивается во всех форматах сразу. За основу берётся тот, где больше
// серверов, недостающие добавляются из остальных: AmneziaWG есть только в Clash, балансировщики — только в JSON Xray.
func fetchSubscriptionAuto(get subGet, rawURL string, headers map[string]string) (*subFetch, string, error) {
	type res struct {
		f   *subFetch
		err error
	}
	out := make([]res, len(autoUAs))
	var wg sync.WaitGroup
	for i, u := range autoUAs {
		wg.Add(1)
		go func(i int, ua string) {
			defer wg.Done()
			f, err := fetchSubscription(get, rawURL, ua, headers)
			out[i] = res{f, err}
		}(i, u.ua)
	}
	wg.Wait()
	var firstErr error
	var failed []string
	list := make([]*subFetch, len(out))
	for i, r := range out {
		if r.err != nil {
			failed = append(failed, autoUAs[i].name)
			if firstErr == nil {
				firstErr = r.err
			}
			continue
		}
		list[i] = r.f
	}
	best, f := mergeFormats(list)
	if best < 0 {
		return nil, "", firstErr
	}
	f.failed = failed
	return f, autoUAs[best].name, nil
}

// mergeFormats — одна подписка в разных форматах → один список без потерь и повторов. Возвращает номер основного формата.
func mergeFormats(list []*subFetch) (int, *subFetch) {
	best := -1
	for i, f := range list {
		if f != nil && len(f.servers) > 0 && (best < 0 || len(f.servers) > len(list[best].servers)) { // при равенстве остаётся раньше стоящий (ссылки — самый совместимый)
			best = i
		}
	}
	if best < 0 {
		return -1, nil
	}
	key := func(x M) string {
		if Obj(x["group"]) != nil { // балансировщик: адреса у него нет, отличается именем
			return "group|" + Str(x["name"])
		}
		return ServerKey(x)
	}
	f := *list[best]
	f.servers = append([]M{}, f.servers...)
	have, ids := map[string]bool{}, map[string]bool{}
	for _, x := range f.servers {
		have[key(x)], ids[Str(x["id"])] = true, true
	}
	for i, o := range list {
		if o == nil || i == best {
			continue
		}
		for _, x := range o.servers {
			if k := key(x); !have[k] && !ids[Str(x["id"])] {
				have[k], ids[Str(x["id"])] = true, true
				f.servers = append(f.servers, x)
				f.extra++
			}
		}
		if f.routing == nil {
			f.routing = o.routing
		}
		if len(f.telegram) == 0 {
			f.telegram = o.telegram
		}
		if f.userinfo == nil {
			f.userinfo = o.userinfo
		}
		f.title, f.announce, f.routingText = OrS(f.title, o.title), OrS(f.announce, o.announce), OrS(f.routingText, o.routingText)
	}
	return best, &f
}

const keepLost = 7 * 24 * time.Hour

// keepLostKinds — часть форматов не загрузилась: серверы тех видов, которых в ответе нет совсем (например, AmneziaWG без
// формата Clash), остаются из прежнего списка. Не дольше недели: если провайдер их убрал, они не должны висеть вечно.
func keepLostKinds(old, fresh []M, now time.Time) []M {
	kinds := map[string]bool{}
	for _, x := range fresh {
		kinds[Str(x["protocol"])] = true
	}
	var keep []M
	for _, o := range old {
		if kinds[Str(o["protocol"])] {
			continue
		}
		since := int64(Int(o["keptSince"]))
		if since == 0 {
			since = now.UnixMilli()
		}
		if now.Sub(time.UnixMilli(since)) > keepLost {
			continue
		}
		x := CopyM(o)
		x["keptSince"] = since
		keep = append(keep, x)
	}
	return keep
}

// subGet — чем скачивать подписку: обычным запросом (по правилам маршрутизации) или через VPN.
type subGet func(rawURL string, headers map[string]string, timeout time.Duration) (*http.Response, error)

// maxSub — больше этого подписка быть не может: дальше это не список серверов.
const maxSub = 32 << 20

// subTrouble — до сайта подписки не добрались: есть смысл попробовать другим путём. Ответ сайта («нет такой страницы») сюда не относится.
type subTrouble struct{ why string }

func (e *subTrouble) Error() string {
	return "Подписка не загрузилась: " + e.why + ". Прежний список серверов на месте."
}

// subReason — понятная причина. Ссылку подписки сюда не берём: в ней ключ, а текст попадает в журнал.
func subReason(err error) string {
	var u *url.Error
	if errors.As(err, &u) {
		err = u.Err
	}
	var dns *net.DNSError
	var cert *tls.CertificateVerificationError
	var n net.Error
	text := err.Error()
	switch {
	case errors.As(err, &dns):
		return "адрес сайта подписки не найден (DNS)"
	case errors.As(err, &cert):
		return "у сайта подписки неверный сертификат"
	case strings.Contains(text, "TLS handshake timeout"), errors.As(err, &n) && n.Timeout():
		return "сайт подписки не ответил вовремя"
	case errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, io.EOF), strings.Contains(text, "EOF"), strings.Contains(text, "reset"), strings.Contains(text, "forcibly closed"):
		return "соединение с сайтом подписки оборвалось"
	case strings.Contains(text, "refused"):
		return "сайт подписки не принимает соединения"
	}
	return "сайт подписки недоступен"
}

func subStatus(code int) error {
	why := map[int]string{401: "сайт требует войти", 402: "подписка не оплачена", 403: "доступ запрещён: ссылка отозвана или устройство не разрешено", 404: "по этой ссылке подписки больше нет",
		410: "подписка удалена", 429: "слишком много запросов, попробуйте позже"}[code]
	if why == "" {
		why = "ошибка на сайте подписки"
		if code < 500 {
			why = "сайт отказал"
		}
	}
	return fmt.Errorf("Подписка не обновилась: %s (HTTP %d). Прежний список серверов на месте.", why, code)
}

func fetchSubscription(fetch subGet, rawURL, ua string, headers map[string]string) (*subFetch, error) {
	get := func(agent string) (int, string, map[string]string, error) {
		h := map[string]string{"User-Agent": agent}
		for k, v := range headers {
			h[k] = v
		}
		res, err := fetch(rawURL, h, 20*time.Second)
		if err != nil {
			return 0, "", nil, err
		}
		defer res.Body.Close()
		body, err := io.ReadAll(io.LimitReader(res.Body, maxSub+1))
		if err != nil { // оборвалось посередине: половина списка затёрла бы рабочий
			return 0, "", nil, err
		}
		if len(body) > maxSub {
			return 0, "", nil, errors.New("too big")
		}
		hd := map[string]string{}
		for _, k := range []string{"profile-title", "subscription-userinfo", "profile-update-interval", "announce", "routing"} {
			hd[k] = res.Header.Get(k)
		}
		return res.StatusCode, string(body), hd, nil
	}
	code, text, hd, err := get(ua)
	if err != nil {
		return nil, &subTrouble{subReason(err)}
	}
	if code < 200 || code > 299 {
		return nil, subStatus(code)
	}
	parsed, perr := ParseSubscriptionText(text)
	if parsed == nil {
		parsed = &SubResult{}
	}
	out := &subFetch{servers: append([]M{}, parsed.Servers...), skipped: parsed.Skipped, routing: parsed.Routing, telegram: parsed.Telegram}
	if !LooksLikeClash(DecodeMaybeBase64(text)) && !regexp.MustCompile(`(?i)mihomo|clash`).MatchString(ua) {
		if c2, t2, _, e2 := get(ClashUA); e2 == nil && c2 >= 200 && c2 < 300 {
			t2 = DecodeMaybeBase64(t2)
			if LooksLikeClash(t2) {
				have := map[string]bool{}
				for _, x := range out.servers {
					have[ServerKey(x)] = true
				}
				if list, _, err := ParseClashYaml(t2); err == nil {
					for _, x := range list {
						if !have[ServerKey(x)] {
							out.servers = append(out.servers, x)
							have[ServerKey(x)] = true
							out.extra++
						}
					}
				}
			}
		}
	}
	if len(out.servers) == 0 {
		if perr != nil {
			return nil, perr
		}
		return nil, errors.New("В подписке не найдено ни одного сервера, старый список не тронут.")
	}
	out.title = TitleFrom(hd["profile-title"])
	out.userinfo = ParseUserInfo(hd["subscription-userinfo"])
	out.announce = TitleFrom(hd["announce"])
	out.intervalHours = OrInt(Int(hd["profile-update-interval"]), 12)
	out.routingText = strings.TrimSpace(hd["routing"]) // Happ и панели кладут ссылку happ://routing/… в заголовок
	return out, nil
}

func OrInt(a, b int) int {
	if a != 0 {
		return a
	}
	return b
}

func (b *Backend) AddSubscription(rawURL, name string) (string, error) {
	rawURL = strings.TrimSpace(rawURL)
	if !regexp.MustCompile(`(?i)^https?://`).MatchString(rawURL) {
		return "", errors.New("Ссылка подписки должна начинаться с http:// или https://")
	}
	b.mu.Lock()
	for _, x := range objs(b.state["subscriptions"]) {
		if subKey(Str(x["url"])) == subKey(rawURL) {
			b.mu.Unlock()
			if _, err := b.RefreshSubscription(Str(x["id"])); err != nil {
				return "", err
			}
			b.Log(fmt.Sprintf("Подписка «%s» уже добавлена, обновил её.", OrS(Str(x["name"]), hostOf(Str(x["url"])))))
			return Str(x["id"]), nil
		}
	}
	id := uid()
	b.state["subscriptions"] = append(Arr(b.state["subscriptions"]), M{"id": id, "name": name, "url": rawURL, "updatedAt": 0, "userinfo": nil})
	b.mu.Unlock()
	if _, err := b.RefreshSubscription(id); err != nil {
		b.mu.Lock()
		out := L{}
		for _, x := range objs(b.state["subscriptions"]) {
			if Str(x["id"]) != id {
				out = append(out, x)
			}
		}
		b.state["subscriptions"] = out
		b.mu.Unlock()
		return "", err
	}
	return id, nil
}

func (b *Backend) subByID(id string) M {
	for _, x := range objs(b.state["subscriptions"]) {
		if Str(x["id"]) == id {
			return x
		}
	}
	return nil
}

// subWays — какими путями скачивать подписку. Сначала как все: по правилам маршрутизации. Если до сайта не добраться (его закрыл
// провайдер, прямой путь сломан), а VPN работает, — через VPN.
func (b *Backend) subWays() []subGet {
	ways := []subGet{httpGet}
	b.mu.Lock()
	port := Int(b.apiInfo["probePort"])
	on := Str(b.status["state"]) == "on" && port > 0
	b.mu.Unlock()
	if on {
		through := &url.URL{Scheme: "http", Host: fmt.Sprintf("127.0.0.1:%d", port)}
		ways = append(ways, func(rawURL string, headers map[string]string, timeout time.Duration) (*http.Response, error) {
			return httpGetVia(through, rawURL, headers, timeout)
		})
	}
	return ways
}

func (b *Backend) loadSubscription(subURL, ua string) (res *subFetch, format string, err error) {
	for i, get := range b.subWays() {
		var e error
		if ua == "auto" {
			res, format, e = fetchSubscriptionAuto(get, subURL, b.hwidHeaders())
		} else {
			res, e = fetchSubscription(get, subURL, ua, b.hwidHeaders())
		}
		if e == nil {
			if i > 0 {
				b.Log("Подписка загружена через VPN: обычным путём её сайт не ответил.")
			}
			return res, format, nil
		}
		if err == nil {
			err = e // показываем первую причину: она про обычный путь
		}
		var t *subTrouble
		if !errors.As(e, &t) {
			return nil, "", e // сайт ответил, и другой путь ответа не изменит
		}
	}
	return nil, "", err
}

func (b *Backend) RefreshSubscription(id string) (M, error) {
	b.mu.Lock()
	sub := b.subByID(id)
	if sub == nil {
		b.mu.Unlock()
		return nil, errors.New("Подписка не найдена")
	}
	subURL, ua := Str(sub["url"]), OrS(Str(b.settings()["userAgent"]), "auto")
	b.mu.Unlock()
	res, format, err := b.loadSubscription(subURL, ua)
	if err != nil { // рабочий список не трогаем, причину показываем у самой подписки
		b.mu.Lock()
		if sub = b.subByID(id); sub != nil {
			sub["error"] = M{"text": strings.SplitN(err.Error(), "\n", 2)[0], "at": time.Now().UnixMilli()}
		}
		b.mu.Unlock()
		b.pushState()
		return nil, err
	}
	b.mu.Lock()
	sub = b.subByID(id)
	if sub == nil {
		b.mu.Unlock()
		return nil, errors.New("Подписка не найдена")
	}
	var old, rest []M
	for _, x := range b.servers() {
		if Str(x["subId"]) == id {
			old = append(old, x)
		} else {
			rest = append(rest, x)
		}
	}
	fresh := []M{}
	for _, x := range res.servers {
		x = CopyM(x)
		x["subId"] = id
		fresh = append(fresh, x)
	}
	kept := 0
	if len(res.failed) > 0 {
		k := keepLostKinds(old, fresh, time.Now())
		kept = len(k)
		fresh = append(fresh, k...)
	}
	idMap := map[string]string{}
	taken := map[string]bool{}
	for _, o := range old {
		var n M
		for _, x := range fresh {
			if Str(x["id"]) == Str(o["id"]) {
				n = x
				break
			}
		}
		if n == nil {
			for _, x := range fresh {
				if serverKey(x) == serverKey(o) {
					n = x
					break
				}
			}
		}
		// Панели постоянно меняют имена («Франкфурт | осталось 80 ГБ»), а id считается от всей ссылки: затем ищем по
		// содержимому без имени, и в последнюю очередь по связке «протокол + адрес + порт», если она однозначна
		if n == nil {
			for _, x := range fresh {
				if !taken[Str(x["id"])] && serverIdentity(x) == serverIdentity(o) {
					n = x
					break
				}
			}
		}
		if n == nil {
			var cand []M
			for _, x := range fresh {
				if !taken[Str(x["id"])] && serverTriple(x) == serverTriple(o) {
					cand = append(cand, x)
				}
			}
			same := 0
			for _, y := range old {
				if serverTriple(y) == serverTriple(o) {
					same++
				}
			}
			if len(cand) == 1 && same == 1 {
				n = cand[0]
			}
		}
		if n == nil {
			continue
		}
		taken[Str(n["id"])] = true
		idMap[Str(o["id"])] = Str(n["id"])
		if o["via"] != nil {
			n["via"] = o["via"]
		}
	}
	all := append(rest, fresh...)
	b.state["servers"] = toL(all)
	for _, x := range all {
		if v, ok := idMap[Str(x["via"])]; ok {
			x["via"] = v
		}
	}
	b.remapServerIDs(idMap)
	b.healRefsLocked() // серверы, которых не было в прошлых обновлениях, возвращаются к своим маршрутам
	b.dropDanglingVia()
	if Str(sub["name"]) == "" {
		sub["name"] = OrS(res.title, hostOf(subURL))
	}
	sub["json"] = false
	for _, x := range res.servers {
		if Truthy(x["json"]) {
			sub["json"] = true
		}
	}
	if res.routingText != "" {
		b.providerFromSub(sub, res.routingText)
	}
	if res.routing != nil {
		b.saveSubRouting(sub, res.routing)
	}
	sub["userinfo"] = res.userinfo
	sub["announce"] = res.announce
	sub["updatedAt"] = time.Now().UnixMilli()
	delete(sub, "retryAt")
	delete(sub, "error")
	tgs := L{}
	for _, t := range objs(b.state["telegramProxies"]) {
		if Str(t["subId"]) != id {
			tgs = append(tgs, t)
		}
	}
	b.state["telegramProxies"] = tgs
	for _, t := range res.telegram {
		b.addTelegramProxy(t, id)
	}
	b.fixSelection()
	name := Str(sub["name"])
	b.mu.Unlock()
	if res.extra > 0 {
		b.Log(fmt.Sprintf("Подписка «%s»: из других форматов добавлено ещё %d (AmneziaWG, WireGuard и др.).", name, res.extra))
	}
	if kept > 0 {
		b.Log(fmt.Sprintf("Подписка «%s»: не загрузилась часть форматов (%s), %d серверов оставлены из прежнего списка.", name, strings.Join(res.failed, ", "), kept))
	}
	if format != "" {
		b.Log(fmt.Sprintf("Подписка «%s»: формат выбран автоматически — %s, серверов: %d.", name, format, len(res.servers)))
	}
	b.saveAndPush()
	return M{"count": len(fresh), "skipped": res.skipped, "kept": kept}, nil
}

// под mu
func (b *Backend) saveSubRouting(sub M, routing M) {
	total := 0
	for _, g := range Obj(routing["rules"]) {
		total += len(Arr(Obj(g)["domains"])) + len(Arr(Obj(g)["ips"]))
	}
	if total == 0 {
		return
	}
	b.providerFromSubRules(sub, "", Obj(routing["rules"]), total) // и слоем в «Правила провайдеров»
	name := []rune("Подписка: " + Str(sub["name"]))
	if len(name) > 60 {
		name = name[:60]
	}
	nm := string(name)
	raw := DefaultProfile()
	raw["name"], raw["globalProxy"], raw["rules"] = nm, routing["globalProxy"], routing["rules"]
	p, err := NormalizeProfile(raw)
	if err != nil {
		return
	}
	list := Arr(b.state["profiles"])
	for i, x := range objs(list) {
		if Str(x["subId"]) == Str(sub["id"]) || Str(x["name"]) == nm {
			list[i] = M{"id": x["id"], "name": nm, "savedAt": time.Now().UnixMilli(), "profile": p, "subId": sub["id"]}
			return
		}
	}
	b.state["profiles"] = append(list, M{"id": uid(), "name": nm, "savedAt": time.Now().UnixMilli(), "profile": p, "subId": sub["id"]})
	go b.Log(fmt.Sprintf("В подписке «%s» есть свои правила маршрутизации (%d записей). Они сохранены как профиль «%s»: включить можно в Маршрутизация → Профили.", sub["name"], total, nm))
}

// под mu
func (b *Backend) dropDanglingVia() {
	ids := map[string]bool{}
	for _, x := range b.servers() {
		ids[Str(x["id"])] = true
	}
	for _, x := range b.servers() {
		if v := Str(x["via"]); v != "" && !ids[v] {
			go b.Log(fmt.Sprintf("Мост для «%s» пропал из подписки и убран.", x["name"]))
			delete(x, "via")
		}
	}
	for _, a := range objs(b.state["apps"]) {
		if v := Str(a["serverId"]); v != "" && !ids[v] {
			delete(a, "serverId")
		}
	}
}

func (b *Backend) subCfg() M {
	b.mu.Lock()
	defer b.mu.Unlock()
	return Merge(Obj(defaultSettings()["subs"]), Obj(b.settings()["subs"]))
}

func (b *Backend) RefreshAllSubscriptions() L {
	b.mu.Lock()
	var ids []string
	for _, s := range objs(b.state["subscriptions"]) {
		ids = append(ids, Str(s["id"]))
	}
	b.mu.Unlock()
	out := L{}
	for _, id := range ids {
		if r, err := b.RefreshSubscription(id); err != nil {
			out = append(out, M{"id": id, "error": err.Error()})
		} else {
			out = append(out, Merge(M{"id": id}, r))
		}
	}
	return out
}

func (b *Backend) subTick() {
	c := b.subCfg()
	if !Truthy(c["autoUpdate"]) || b.subBusy {
		return
	}
	interval := time.Duration(max(15, Int(c["intervalMin"]))) * time.Minute
	b.mu.Lock()
	var due []M
	for _, x := range objs(b.state["subscriptions"]) {
		if time.Since(time.UnixMilli(int64(Int(x["updatedAt"])))) > interval && time.Now().UnixMilli() > int64(Int(x["retryAt"])) {
			due = append(due, x)
		}
	}
	b.mu.Unlock()
	if len(due) == 0 {
		return
	}
	b.subBusy = true
	defer func() { b.subBusy = false }()
	for _, x := range due {
		r, err := b.RefreshSubscription(Str(x["id"]))
		if err != nil {
			b.Log(fmt.Sprintf("Автообновление «%s»: %s", x["name"], strings.SplitN(err.Error(), "\n", 2)[0]))
			b.mu.Lock()
			x["retryAt"] = time.Now().Add(15 * time.Minute).UnixMilli() // повторим через 15 минут, время последнего обновления остаётся честным
			b.mu.Unlock()
		} else if Truthy(c["notify"]) {
			b.notice("Подписка обновлена", fmt.Sprintf("«%s»: серверов %v", x["name"], r["count"]))
		}
	}
	b.checkExpiry()
}

func (b *Backend) checkExpiry() {
	c := b.subCfg()
	if !Truthy(c["expiryNotify"]) {
		return
	}
	day := time.Now().Format("2006-01-02")
	type warn struct{ t, x string }
	var out []warn
	b.mu.Lock()
	for _, x := range objs(b.state["subscriptions"]) {
		exp, _ := Num(Path(x, "userinfo", "expire"))
		if exp == 0 {
			continue
		}
		left := int((exp*1000 - float64(time.Now().UnixMilli()) + 86400000 - 1) / 86400000)
		if left > Int(c["expiryDays"]) || Str(x["expiryWarned"]) == day {
			continue
		}
		x["expiryWarned"] = day
		w := "дней"
		if left == 1 {
			w = "день"
		} else if left > 1 && left < 5 {
			w = "дня"
		}
		if left <= 0 {
			out = append(out, warn{"Подписка скоро закончится", fmt.Sprintf("«%s» закончилась.", x["name"])})
		} else {
			out = append(out, warn{"Подписка скоро закончится", fmt.Sprintf("«%s» закончится через %d %s.", x["name"], left, w)})
		}
	}
	b.mu.Unlock()
	for _, w := range out {
		b.notice(w.t, w.x)
	}
}

func (b *Backend) RemoveSubscription(id string) {
	b.mu.Lock()
	subs, srv := L{}, L{}
	for _, s := range objs(b.state["subscriptions"]) {
		if Str(s["id"]) != id {
			subs = append(subs, s)
		}
	}
	for _, x := range b.servers() {
		if Str(x["subId"]) != id {
			srv = append(srv, x)
		}
	}
	b.state["subscriptions"], b.state["servers"] = subs, srv
	pr, prOn := L{}, false // правила, пришедшие с этой подпиской, уходят вместе с ней
	for _, y := range b.providerList() {
		if Str(y["subId"]) == id {
			prOn = prOn || Truthy(y["enabled"])
			continue
		}
		pr = append(pr, y)
	}
	b.state["providerRules"] = pr
	b.dropDanglingVia()
	b.fixSelection()
	b.healRefsLocked()
	b.mu.Unlock()
	b.saveAndPush()
	if prOn {
		b.reconnectIfOn(300, "удалены правила подписки")
	}
}

func (b *Backend) RemoveServer(id string) error {
	b.mu.Lock()
	if s := b.serverByID(id); s != nil && Str(s["subId"]) != "" {
		b.mu.Unlock()
		return errors.New("Серверы подписки нельзя удалять по одному. Можно удалить подписку целиком.")
	}
	srv := L{}
	for _, x := range b.servers() {
		if Str(x["id"]) == id {
			continue
		}
		if Str(x["via"]) == id {
			delete(x, "via")
		}
		srv = append(srv, x)
	}
	b.state["servers"] = srv
	b.fixSelection()
	b.mu.Unlock()
	b.saveAndPush()
	return nil
}

func (b *Backend) SelectServer(id string) error {
	b.mu.Lock()
	s := b.serverByID(id)
	if s == nil {
		b.mu.Unlock()
		return errors.New("Сервер не найден")
	}
	b.state["selectedServerId"] = id
	name := Str(s["name"])
	if set := b.settings(); Truthy(set["autoPick"]) { // выбрали сервер руками — «Авто-выбор» выключается
		set["autoPick"] = false
	}
	b.mu.Unlock()
	b.saveAndPush()
	if b.hotSwitch(id) { // постоянный туннель: только селектор, без переподключения и без утечки
		return nil
	}
	b.reconnectIfOn(200, "выбран сервер «"+name+"»")
	return nil
}

// ---------- таймеры ----------

func (b *Backend) every(d time.Duration, fn func()) {
	t := time.NewTicker(d)
	b.timers = append(b.timers, t)
	go func() {
		for range t.C {
			b.safe(fn)
		}
	}()
}

// safe — фоновая задача: паника пишется в журнал, программа продолжает работать.
func (b *Backend) safe(fn func()) {
	defer func() {
		if r := recover(); r != nil {
			b.Log(fmt.Sprintf("Внутренняя ошибка в фоновой задаче: %v\n%s", r, debug.Stack()))
		}
	}()
	fn()
}

func (b *Backend) stopTimers() {
	for _, t := range b.timers {
		t.Stop()
	}
	b.timers = nil
}

func (b *Backend) startTimers() {
	b.every(time.Minute, func() { b.subTick(); b.geoTick() })
	b.every(5*time.Second, b.syncSeal)       // новая сетевая карта, запущенный Tailscale (live.go)
	b.every(5*time.Second, b.proxyTick)      // порт нашего прокси перестал отвечать (proxy.go)
	b.every(6*time.Second, b.watchProcesses) // новые программы (discover.go)
	b.every(2*time.Minute, b.runHealth)
	time.AfterFunc(1500*time.Millisecond, func() { b.safe(b.runHealth) })
	c := b.subCfg()
	b.mu.Lock()
	nSubs, nSrv := len(Arr(b.state["subscriptions"])), len(Arr(b.state["servers"]))
	b.mu.Unlock()
	time.AfterFunc(4*time.Second, func() {
		b.safe(func() {
			if Truthy(c["onStart"]) && nSubs > 0 {
				b.RefreshAllSubscriptions()
			}
			if Truthy(c["pingOnStart"]) && nSrv > 0 {
				_, _ = b.PingServers("all", nil)
			}
		})
	})
	time.AfterFunc(6*time.Second, func() { b.safe(b.checkExpiry) })
	// обновления с GitHub: через 20 с после запуска и раз в 6 часов
	time.AfterFunc(20*time.Second, func() { b.safe(func() { b.updateTick(true) }) })
	b.every(6*time.Hour, func() { b.updateTick(false) })
	b.every(time.Hour, b.providerTick) // правила провайдеров по ссылкам — раз в 12 часов
}

func sortedKeys(m M) []string {
	var k []string
	for x := range m {
		k = append(k, x)
	}
	sort.Strings(k)
	return k
}
