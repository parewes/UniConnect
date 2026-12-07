package logic

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
)

// B64 — base64 как Buffer.from(s, 'base64') в Node: терпит url-safe алфавит, пробелы и отсутствие '='.
func B64(s string) []byte {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '+', r == '/':
			b.WriteRune(r)
		case r == '-':
			b.WriteByte('+')
		case r == '_':
			b.WriteByte('/')
		case r == '=':
			goto done
		}
	}
done:
	t := b.String()
	if len(t)%4 == 1 {
		t = t[:len(t)-1]
	}
	out, _ := base64.RawStdEncoding.DecodeString(t)
	return out
}

// DecodeURIComponent — как в JS (ошибка на битом %XX).
func DecodeURIComponent(s string) (string, error) { return url.PathUnescape(s) }

func mustDec(s string) string {
	d, err := DecodeURIComponent(s)
	if err != nil {
		return s
	}
	return d
}

// jsURL — разбор ссылки, близкий к WHATWG URL: hostname с [] для IPv6, имя и пароль ещё закодированы.
type jsURL struct {
	u        *url.URL
	hostname string
	port     string
	username string // закодированное
	password string
	hasPass  bool
	hash     string // «#…» как есть
	q        url.Values
}

func parseURL(raw string) (*jsURL, error) {
	// «#имя» режем сами: Go отвергает всю ссылку из-за «100%» в имени, а WHATWG URL такое терпит
	frag, hasFrag := "", false
	if i := strings.Index(raw, "#"); i >= 0 {
		raw, frag, hasFrag = raw[:i], raw[i+1:], true
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("Invalid URL: %s", raw)
	}
	j := &jsURL{u: u, q: u.Query()}
	if hasFrag && frag != "" {
		j.hash = "#" + frag
	}
	host := u.Host
	if strings.HasPrefix(host, "[") {
		if i := strings.Index(host, "]"); i >= 0 {
			j.hostname = host[:i+1]
			if strings.HasPrefix(host[i+1:], ":") {
				j.port = host[i+2:]
			}
		}
	} else if i := strings.LastIndex(host, ":"); i >= 0 {
		j.hostname, j.port = host[:i], host[i+1:]
	} else {
		j.hostname = host
	}
	if u.User != nil {
		j.username = encUser(u.User.Username())
		if p, ok := u.User.Password(); ok {
			j.password, j.hasPass = encUser(p), true
		}
	}
	return j, nil
}

// имя и пароль в WHATWG URL хранятся закодированными; обратно кодируем то, что Go раскодировал
func encUser(s string) string {
	return strings.NewReplacer("%", "%25", "@", "%40", ":", "%3A", "/", "%2F", "#", "%23", "?", "%3F", " ", "%20").Replace(s)
}

// safeDecode — имя из #фрагмента: «100%» и прочие некорректные %-последовательности не роняют разбор ссылки,
// раскодируются только корректные куски.
func safeDecode(t string) string {
	return re(`(?i)(%[0-9a-f]{2})+`).ReplaceAllStringFunc(t, func(m string) string {
		if d, err := DecodeURIComponent(m); err == nil {
			return d
		}
		return m
	})
}

func nameOf(u *jsURL, fallback string) string {
	if u.hash != "" {
		return safeDecode(u.hash[1:])
	}
	return fallback
}

// legacySs — старый формат Shadowsocks: ss://base64(метод:пароль@хост:порт)#имя → SIP002.
func legacySs(raw string) string {
	m := re(`(?i)^ss://([^#?@]+)(\?[^#]*)?(#.*)?$`).FindStringSubmatch(raw)
	if m == nil {
		return raw
	}
	dec := string(B64(strings.ReplaceAll(m[1], " ", "+")))
	at := strings.LastIndex(dec, "@")
	if at < 0 || !strings.Contains(dec[:at], ":") {
		return raw
	}
	return "ss://" + base64.RawURLEncoding.EncodeToString([]byte(dec[:at])) + "@" + dec[at+1:] + m[2] + m[3]
}

// SSPlugin — плагины Shadowsocks (SIP002) и ShadowTLS.
func SSPlugin(q url.Values) M {
	out := M{}
	if raw := q.Get("plugin"); raw != "" {
		parts := strings.Split(mustDec(raw), ";")
		name, rest := parts[0], parts[1:]
		opts := map[string]string{}
		var kept []string
		for _, kv := range rest {
			if kv == "" {
				continue
			}
			kept = append(kept, kv)
			if i := strings.Index(kv, "="); i < 0 {
				opts[kv] = "true"
			} else {
				opts[kv[:i]] = kv[i+1:]
			}
		}
		n := strings.ToLower(strings.TrimSpace(name))
		if n == "shadow-tls" || n == "shadowtls" {
			out["shadowTls"] = M{"password": opts["password"], "host": OrS(opts["host"], opts["sni"]), "version": orNum(opts["version"], 3)}
		} else {
			if n == "simple-obfs" {
				n = "obfs-local"
			}
			out["plugin"] = M{"name": n, "opts": strings.Join(kept, ";")}
		}
	}
	if st := q.Get("shadow-tls"); st != "" {
		var j M
		if json.Unmarshal(B64(mustDec(st)), &j) == nil && j != nil {
			out["shadowTls"] = M{"password": OrS(Str(j["password"])), "host": OrS(Str(j["host"]), Str(j["sni"])), "version": orNum(j["version"], 3)}
		}
	}
	return out
}

func orNum(v any, def int) int {
	if n := Int(v); n != 0 {
		return n
	}
	return def
}

func parseExtra(v string) any {
	if v == "" {
		return nil
	}
	var j any
	if json.Unmarshal([]byte(v), &j) != nil {
		return nil
	}
	switch j.(type) {
	case M, L:
		return j
	}
	return nil
}

func streamFrom(q url.Values) M {
	return M{
		"network":       OrS(q.Get("type"), "tcp"),
		"security":      OrS(q.Get("security"), "none"),
		"sni":           OrS(q.Get("sni"), q.Get("peer")),
		"fp":            q.Get("fp"),
		"alpn":          q.Get("alpn"),
		"allowInsecure": truthyQ(q.Get("allowInsecure")) || truthyQ(q.Get("insecure")),
		"reality":       M{"pbk": q.Get("pbk"), "sid": q.Get("sid"), "spx": q.Get("spx")},
		"path":          q.Get("path"),
		"host":          q.Get("host"),
		"mode":          q.Get("mode"),
		"serviceName":   q.Get("serviceName"),
		"authority":     q.Get("authority"),
		"headerType":    q.Get("headerType"),
		"seed":          q.Get("seed"),
		"extra":         parseExtra(q.Get("extra")),
	}
}

func schemeOf(raw string) string {
	if i := strings.Index(raw, "://"); i >= 0 {
		return strings.ToLower(raw[:i])
	}
	return strings.ToLower(raw)
}

// схемы, которые разбираются как обычный URL
var urlSchemes = map[string]bool{"ss": true, "vless": true, "trojan": true, "hysteria2": true, "hy2": true, "tuic": true,
	"wireguard": true, "wg": true, "awg": true, "amneziawg": true, "socks": true, "socks5": true}

// ParseServerLink — ссылка сервера → сервер UniConnect.
func ParseServerLink(link string) (M, error) {
	raw := strings.TrimSpace(link)
	scheme := schemeOf(raw)
	id := sha8(raw)
	if scheme == "vpn" {
		return ParseAmneziaKey(raw)
	}
	if ClashLinkSchemes[scheme] {
		s, err := ParseClashLink(raw)
		if err != nil {
			return nil, err
		}
		if s == nil {
			return nil, fmt.Errorf("Не получилось разобрать ссылку %s://", scheme)
		}
		return s, nil
	}
	if scheme == "vmess" {
		var j M
		if err := json.Unmarshal(B64(raw[8:]), &j); err != nil || j == nil {
			return nil, errors.New("vmess: повреждённая ссылка")
		}
		q := url.Values{}
		set := func(k, v string) { q.Set(k, v) }
		set("type", OrS(Str(j["net"]), "tcp"))
		set("security", OrS(Str(j["tls"]), "none"))
		set("sni", OrS(Str(j["sni"]), Str(j["host"])))
		set("path", Str(j["path"]))
		set("host", Str(j["host"]))
		set("alpn", Str(j["alpn"]))
		set("fp", Str(j["fp"]))
		if Str(j["net"]) == "grpc" { // VMess gRPC: serviceName лежит в path
			set("serviceName", Str(j["path"]))
			if Str(j["type"]) == "multi" {
				set("mode", "multi")
			}
		}
		ai := j["allowInsecure"]
		if ai == true || ai == float64(1) || ai == "1" || ai == "true" || j["skip-cert-verify"] == true {
			set("allowInsecure", "1")
		}
		name := j["ps"]
		if !Truthy(name) {
			name = j["add"]
		}
		return M{"id": id, "name": name, "protocol": "vmess", "address": j["add"], "port": Int(j["port"]),
			"uuid": j["id"], "security": OrS(Str(j["scy"]), "auto"), "stream": streamFrom(q)}, nil
	}

	if scheme == "ss" {
		raw = legacySs(raw)
	}
	if !urlSchemes[scheme] { // раньше проверки адреса: иначе вместо «неизвестная схема» было «нет порта»
		return nil, fmt.Errorf("Неизвестная схема ссылки: %s", scheme)
	}
	u, err := parseURL(raw)
	if err != nil {
		return nil, err
	}
	q := u.q
	// IPv6 в ссылке пишется в квадратных скобках, а ядру нужен голый адрес
	host := strings.TrimSuffix(strings.TrimPrefix(u.hostname, "["), "]")
	base := M{"id": id, "name": nameOf(u, host), "address": host, "port": Int(u.port)}
	// без адреса или порта сервер всё равно не запустится: лучше отказать сразу, чем держать «призрак» в списке
	if (scheme != "socks" && scheme != "socks5") || u.port != "" {
		if host == "" || Int(u.port) < 1 || Int(u.port) > 65535 {
			return nil, errors.New("В ссылке нет адреса или порта")
		}
	}
	with := func(extra M) M { return Merge(base, extra) }

	switch scheme {
	case "ss":
		var method, password string
		if u.hasPass && u.password != "" {
			method, password = mustDec(u.username), mustDec(u.password)
		} else {
			d := string(B64(mustDec(u.username)))
			i := strings.Index(d, ":")
			if i < 0 { // как в JS: slice(0, -1) и slice(0)
				method, password = d[:max(0, len(d)-1)], d
			} else {
				method, password = d[:i], d[i+1:]
			}
		}
		return Merge(with(M{"protocol": "shadowsocks", "method": method, "password": password}), SSPlugin(q)), nil
	case "vless":
		var enc any
		if e := q.Get("encryption"); e != "" && e != "none" {
			enc = e
		}
		return with(M{"protocol": "vless", "uuid": mustDec(u.username), "flow": q.Get("flow"), "encryption": enc, "stream": streamFrom(q)}), nil
	case "trojan":
		if u.username == "" {
			return nil, errors.New("В ссылке Trojan нет пароля")
		}
		return with(M{"protocol": "trojan", "password": mustDec(u.username), "stream": streamFrom(q)}), nil
	case "hysteria2", "hy2":
		pw := u.username
		if u.password != "" {
			pw += ":" + u.password
		}
		hy := with(M{"protocol": "hysteria2", "password": mustDec(pw), "sni": q.Get("sni"),
			"insecure": truthyQ(q.Get("insecure")) || truthyQ(q.Get("allowInsecure")),
			"obfs":     q.Get("obfs"), "obfsPassword": q.Get("obfs-password"), "alpn": q.Get("alpn")})
		if mp := q.Get("mport"); mp != "" { // порты-«прыжки»: 20000-30000,40000
			var ports []string
			for _, x := range strings.Split(mp, ",") {
				if x = strings.ReplaceAll(strings.TrimSpace(x), "-", ":"); x != "" {
					ports = append(ports, x)
				}
			}
			hy["serverPorts"] = ToL(ports)
		}
		if pin := q.Get("pinSHA256"); pin != "" {
			hy["pinSha256"] = pin
		}
		return hy, nil
	case "tuic":
		user := mustDec(u.username)
		if u.password == "" && !re(`(?i)^[0-9a-f-]{36}$`).MatchString(user) {
			return ParseClashLink(raw)
		}
		return with(M{"protocol": "tuic", "uuid": user, "password": mustDec(u.password), "sni": q.Get("sni"),
			"insecure":   truthyQ(q.Get("allow_insecure")) || truthyQ(q.Get("allowInsecure")) || truthyQ(q.Get("insecure")),
			"congestion": OrS(q.Get("congestion_control"), "bbr"), "udpRelayMode": OrS(q.Get("udp_relay_mode"), "native"),
			"alpn": OrS(q.Get("alpn"), "h3")}), nil
	case "wireguard", "wg", "awg", "amneziawg":
		var reserved any
		var nums L
		for _, p := range strings.Split(q.Get("reserved"), ",") {
			if f, ok := Num(p); ok && f == float64(int(f)) {
				nums = append(nums, int(f))
			}
		}
		if len(nums) == 3 {
			reserved = nums
		}
		var local []string
		for _, a := range strings.Split(OrS(q.Get("address"), q.Get("ip"), "172.16.0.2/32"), ",") {
			local = append(local, strings.TrimSpace(a))
		}
		// AmneziaWG в ссылке: параметры обфускации Jc, Jmin… S1, S2, H1…H4, I1…I5 — в любом регистре
		awg := M{}
		for _, k := range AwgKeys {
			for key, vals := range q {
				if strings.EqualFold(key, k) && len(vals) > 0 && vals[0] != "" {
					awg[k] = vals[0]
				}
			}
		}
		proto := "wireguard"
		if scheme == "awg" || scheme == "amneziawg" || len(awg) > 0 {
			proto = "amneziawg"
		}
		out := M{"protocol": proto, "privateKey": mustDec(u.username),
			"publicKey": OrS(q.Get("publickey"), q.Get("publicKey"), q.Get("public_key")), "localAddresses": ToL(local),
			"reserved": reserved, "mtu": orNum(q.Get("mtu"), 1280)}
		if psk := OrS(q.Get("presharedkey"), q.Get("presharedKey"), q.Get("psk")); psk != "" {
			out["presharedKey"] = psk
		}
		if proto == "amneziawg" {
			out["awg"] = awg
			out["allowedIps"] = ToL([]string{"0.0.0.0/0", "::/0"})
			out["keepalive"] = orNum(q.Get("keepalive"), 25)
		} else if k := orNum(q.Get("keepalive"), 0); k != 0 {
			out["keepalive"] = k
		}
		return with(out), nil
	case "socks", "socks5":
		user, pass := mustDec(u.username), mustDec(u.password)
		if user != "" && pass == "" {
			if d := string(B64(user)); strings.Contains(d, ":") {
				i := strings.Index(d, ":")
				user, pass = d[:i], d[i+1:]
			}
		}
		var uu, pp any
		if user != "" {
			uu = user
		}
		if pass != "" {
			pp = pass
		}
		return with(M{"protocol": "socks", "username": uu, "password": pp}), nil
	}
	return nil, fmt.Errorf("Неизвестная схема ссылки: %s", scheme)
}

// ParseAmneziaKey — vpn://… (AmneziaVPN): внутри конфиг AmneziaWG/WireGuard.
func ParseAmneziaKey(raw string) (M, error) {
	b := B64(strings.TrimSpace(raw[6:]))
	inflate := func(p []byte) (M, error) {
		r, err := zlib.NewReader(bytes.NewReader(p))
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(r)
		if err != nil {
			return nil, err
		}
		var j M
		return j, json.Unmarshal(data, &j)
	}
	var j M
	var err error
	if len(b) > 4 {
		j, err = inflate(b[4:])
	}
	if len(b) <= 4 || err != nil {
		if j, err = inflate(b); err != nil {
			return nil, errors.New("Ключ vpn:// не разобран")
		}
	}
	return amneziaFrom(j)
}

// ParseAmneziaJSON — подписка, которая отдаёт сам JSON AmneziaVPN (как внутри vpn://, но без сжатия).
func ParseAmneziaJSON(text string) (M, error) {
	var j M
	if err := json.Unmarshal([]byte(text), &j); err != nil {
		return nil, err
	}
	return amneziaFrom(j)
}

func amneziaFrom(j M) (M, error) {
	var found []string
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case string:
			if re(`^\s*\{`).MatchString(x) {
				var inner any
				if json.Unmarshal([]byte(x), &inner) == nil {
					walk(inner)
					return
				}
			}
			if re(`(?i)\[Interface\]`).MatchString(x) {
				found = append(found, x)
			}
		case M:
			for _, k := range jsonKeyOrder(x) {
				walk(x[k])
			}
		case L:
			for _, e := range x {
				walk(e)
			}
		}
	}
	walk(j)
	if len(found) == 0 {
		return nil, errors.New("В ключе vpn:// нет конфига AmneziaWG/WireGuard (протоколы OpenVPN/Cloak из Amnezia пока не поддерживаются)")
	}
	var lines []string
	for _, l := range re(`\r?\n`).Split(found[0], -1) {
		if !re(`\$[A-Z_]+`).MatchString(l) {
			lines = append(lines, l)
		}
	}
	return ParseWgConf(strings.Join(lines, "\n"), OrS(Str(j["description"]), Str(j["name"])))
}

// порядок ключей JSON неизвестен после разбора; для поиска конфига порядок не важен
func jsonKeyOrder(m M) []string { return sortedKeys(m) }
