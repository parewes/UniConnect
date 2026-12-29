package app

import (
	"fmt"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Журнал для разработчика: то же, что в окне, но без того, по чему можно войти на сервер или узнать человека. Ссылки на
// серверы, адреса подписок, пароли, ключи и UUID заменяются на слова, адреса своих серверов — на номера.

var (
	reShareLink = regexp.MustCompile(`(?i)\b(vless|vmess|ssr?|trojan|hysteria2?|hy2?|tuic|wireguard|wg|awg|anytls|naive(?:\+https|\+quic)?|socks5?|openconnect|anyconnect|ikev2|l2tp|ssh|mierus?|snell|trusttunnel|tt|tg|vpn|happ)://[^\s"'<>]+`)
	reWebLink   = regexp.MustCompile(`(?i)\b(https?://)(?:[^\s"'<>/@]+@)?([^\s"'<>/?#]+)([/?#][^\s"'<>]*)?`)
	reUUID      = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	reLongKey   = regexp.MustCompile(`[A-Za-z0-9+/_-]{42,}={0,2}`)
	reUserDir   = regexp.MustCompile(`(?i)([a-z]:\\Users\\|/home/|/Users/)(?:[^\\/"\r\n]{1,64}([\\/])|[^\\/\s"]+)`)
	reNamedOnes = regexp.MustCompile(`(?i)\b(password|passwd|token|secret|psk|private[_-]?key|authorization|cookie)(["']?\s*[:=]\s*["']?)(?:Bearer\s+)?[^\s"',;}]+`)
)

// secretKeys — поля серверов и подписок, значения которых в журнале быть не должны.
var secretKeys = map[string]bool{"uuid": true, "password": true, "psk": true, "privateKey": true, "private-key": true, "private_key": true, "preSharedKey": true, "pre-shared-key": true, "pre_shared_key": true,
	"auth": true, "auth-str": true, "auth_str": true, "token": true, "username": true, "obfsPassword": true, "obfs-password": true, "url": true, "secret": true, "key": true, "shortId": true, "sid": true, "pbk": true,
	"publicKey": true, "public-key": true, "apiSecret": true}

// redactor собирает то, что нужно скрыть, из настроек и возвращает замену для строк.
func (b *Backend) redactor() func(string) string {
	hide := map[string]string{}
	var walk func(v any, key string)
	walk = func(v any, key string) {
		switch x := v.(type) {
		case M:
			for k, y := range x {
				walk(y, k)
			}
		case L:
			for _, y := range x {
				walk(y, key)
			}
		case string:
			if secretKeys[key] && len(x) >= 5 {
				hide[x] = "<скрыто>"
			}
		}
	}
	b.mu.Lock()
	for i, s := range objs(b.state["servers"]) {
		walk(s, "")
		if a := Str(s["address"]); len(a) > 3 {
			hide[a] = fmt.Sprintf("<сервер %d>", i+1)
		}
	}
	for i, s := range objs(b.state["subscriptions"]) {
		walk(s, "")
		for _, w := range []string{Str(s["url"]), hostOf(Str(s["url"]))} {
			if len(w) > 3 {
				hide[w] = fmt.Sprintf("<подписка %d>", i+1)
			}
		}
	}
	walk(Obj(b.settings()["warp"]), "")
	if s := Str(b.state["apiSecret"]); len(s) >= 5 {
		hide[s] = "<скрыто>"
	}
	for name, ips := range b.lastResolved {
		if to := hide[name]; to != "" {
			for _, ip := range ips {
				hide[ip] = to
			}
		}
	}
	b.mu.Unlock()
	words := make([]string, 0, len(hide))
	for w := range hide {
		words = append(words, w)
	}
	sort.Slice(words, func(i, j int) bool { return len(words[i]) > len(words[j]) }) // длинные раньше: короткое может быть их частью
	pairs := make([]string, 0, 2*len(words))
	for _, w := range words {
		pairs = append(pairs, w, hide[w])
	}
	known := strings.NewReplacer(pairs...)
	return func(s string) string {
		s = reShareLink.ReplaceAllString(s, "$1://<скрыто>")
		s = known.Replace(s)
		s = reWebLink.ReplaceAllStringFunc(s, func(l string) string {
			m := reWebLink.FindStringSubmatch(l)
			if m[3] == "" || m[3] == "/" {
				return m[1] + m[2] + m[3]
			}
			return m[1] + m[2] + "/…"
		})
		s = reNamedOnes.ReplaceAllString(s, "$1$2<скрыто>")
		s = reUUID.ReplaceAllString(s, "<uuid>")
		s = reLongKey.ReplaceAllString(s, "<ключ>")
		return reUserDir.ReplaceAllString(s, "$1…$2")
	}
}

// LogReport — журнал для отправки: что за программа и ядро, что включено, и строки без секретов.
func (b *Backend) LogReport() string {
	hide := b.redactor()
	b.mu.Lock()
	set, st := CopyM(b.settings()), CopyM(b.status)
	servers, subs := len(Arr(b.state["servers"])), len(Arr(b.state["subscriptions"]))
	z := Obj(b.state["zapret"])
	zapret := "выключен"
	if Truthy(z["enabled"]) {
		zapret = map[bool]string{true: "собственный модуль", false: "winws"}[zOwnEngine(z)]
	}
	logs := append([]string{}, b.logs...)
	b.mu.Unlock()
	var out strings.Builder
	line := func(k string, v any) { fmt.Fprintf(&out, "%s: %v\n", k, v) }
	line("UniConnect", Version)
	line("Ядро", OrS(b.core.Version(), "не найдено"))
	line("Система", runtime.GOOS+"/"+nativeArch())
	line("Собрано", time.Now().Format("2006-01-02 15:04:05 -07:00"))
	line("Состояние", Str(st["state"]))
	line("Режим", Str(set["mode"]))
	line("TUN", Truthy(set["tun"]))
	line("Системный прокси", Truthy(set["systemProxy"]))
	line("Zapret", zapret)
	line("Серверов", servers)
	line("Подписок", subs)
	out.WriteString("\nСсылки, пароли, ключи и адреса своих серверов скрыты.\n\n")
	for _, l := range logs {
		out.WriteString(hide(l) + "\n")
	}
	return out.String()
}
