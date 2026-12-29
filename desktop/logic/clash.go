package logic

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

var clashProto = map[string]string{"ss": "shadowsocks", "ssr": "ssr", "socks5": "socks", "http": "http", "vmess": "vmess", "vless": "vless", "trojan": "trojan",
	"snell": "snell", "hysteria": "hysteria", "hysteria2": "hysteria2", "wireguard": "wireguard", "tuic": "tuic", "ssh": "ssh", "mieru": "mieru",
	"anytls": "anytls", "sudoku": "sudoku", "masque": "masque", "trusttunnel": "trusttunnel", "openvpn": "openvpn", "shadowquic": "shadowquic",
	"openconnect": "openconnect", "ikev2": "ikev2", "l2tp": "l2tp", // только в UniConnect Core Full
	"gost-relay": "gost", "tailscale": "tailscale", "zerotier": "zerotier", "easytier": "easytier"}
var clashService = map[string]bool{"direct": true, "dns": true, "reject": true, "rematch": true, "pass": true, "compatible": true}

// UDPClash — протоколы mihomo поверх UDP.
var UDPClash = map[string]bool{"hysteria": true, "hysteria2": true, "tuic": true, "wireguard": true, "amneziawg": true, "masque": true, "shadowquic": true, "openvpn": true, "ikev2": true, "l2tp": true}

// ClashLinkSchemes — ссылки на протоколы, которые есть только в mihomo.
var ClashLinkSchemes = map[string]bool{"hysteria": true, "hy": true, "anytls": true, "ssr": true, "ssh": true, "mieru": true, "mierus": true, "trusttunnel": true, "tt": true,
	"openconnect": true, "anyconnect": true, "ikev2": true, "l2tp": true}

var reClash = regexp.MustCompile(`(?m)^(proxies|proxy-groups|proxy-providers|mixed-port|port|socks-port|rules):`)

// LooksLikeClash — текст похож на YAML-конфиг Clash/mihomo.
func LooksLikeClash(t string) bool { return reClash.MatchString(t) }

var reMbps = regexp.MustCompile(`^\d+(\.\d+)?$`)

// FromClashProxy — один прокси Clash → сервер UniConnect (запускается через mihomo как есть).
func FromClashProxy(p M) M {
	if p == nil || !Truthy(p["type"]) || clashService[strings.ToLower(Str(p["type"]))] {
		return nil
	}
	typ := strings.ToLower(Str(p["type"]))
	if clashProto[typ] == "" || (!Truthy(p["server"]) && typ != "tailscale" && typ != "zerotier" && typ != "easytier") {
		return nil
	}
	awg := typ == "wireguard" && Truthy(p["amnezia-wg-option"])
	tls := Truthy(p["tls"]) || Truthy(p["reality-opts"]) || map[string]bool{"trojan": true, "hysteria": true, "hysteria2": true, "tuic": true, "anytls": true, "trusttunnel": true}[typ]
	name := p["name"]
	proxy := M{}
	for k, v := range p {
		if k != "name" {
			proxy[k] = v
		}
	}
	for _, k := range []string{"up", "down"} {
		switch v := proxy[k].(type) {
		case float64:
			proxy[k] = numStr(v) + " Mbps"
		case int:
			proxy[k] = strconv.Itoa(v) + " Mbps"
		case string:
			if reMbps.MatchString(strings.TrimSpace(v)) {
				proxy[k] = strings.TrimSpace(v) + " Mbps"
			}
		}
	}
	key := p["uuid"]
	if key == nil {
		key = p["password"]
	}
	if key == nil {
		key = p["private-key"]
	}
	nm := ""
	if name != nil {
		nm = Str(name)
	}
	protocol := clashProto[typ]
	if awg {
		protocol = "amneziawg"
	}
	network := Str(p["network"])
	if p["network"] == nil {
		network = "tcp"
		if UDPClash[typ] {
			network = "udp"
		}
	}
	sec := "none"
	if Truthy(p["reality-opts"]) {
		sec = "reality"
	} else if tls {
		sec = "tls"
	}
	display := Str(name)
	if !Truthy(name) {
		display = typ + " " + Str(p["server"])
	}
	return M{
		"id":       "clash" + sha8(fmt.Sprintf("%s|%s|%s|%s|%s", typ, jsStr(p["server"]), jsStr(p["port"]), Str(key), nm)),
		"name":     display,
		"protocol": protocol,
		"address":  Str(p["server"]),
		"port":     Int(p["port"]),
		"stream":   M{"network": network, "security": sec, "fp": Str(Or(p["client-fingerprint"], ""))},
		"clash":    proxy,
	}
}

// jsStr — `${v}` в шаблонной строке JS (undefined → "undefined").
func jsStr(v any) string {
	if v == nil {
		return "undefined"
	}
	return Str(v)
}

// yaml → JSON-совместимые значения (map[string]any, []any, float64)
func yamlToJSON(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := M{}
		for k, e := range x {
			out[k] = yamlToJSON(e)
		}
		return out
	case map[any]any:
		out := M{}
		for k, e := range x {
			out[fmt.Sprint(k)] = yamlToJSON(e)
		}
		return out
	case []any:
		out := make(L, len(x))
		for i, e := range x {
			out[i] = yamlToJSON(e)
		}
		return out
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case uint64:
		return float64(x)
	case float32:
		return float64(x)
	}
	return v
}

// ParseClashYaml — YAML-подписка Clash/mihomo.
func ParseClashYaml(text string) (servers []M, skipped int, err error) {
	var doc any
	if e := yaml.Unmarshal([]byte(text), &doc); e != nil {
		return nil, 0, fmt.Errorf("Не получилось прочитать YAML Clash: %s", e.Error())
	}
	list := Arr(Path(yamlToJSON(doc), "proxies"))
	seen := map[string]bool{}
	for _, item := range list {
		s := FromClashProxy(Obj(item))
		if s == nil {
			skipped++
			continue
		}
		for seen[Str(s["id"])] {
			s["id"] = "clash" + sha8(Str(s["id"])+strconv.Itoa(len(seen)))
		}
		seen[Str(s["id"])] = true
		servers = append(servers, s)
	}
	return servers, skipped, nil
}

// ClashProxyOf — сервер → прокси mihomo (или nil, если сервер запускается sing-box/Xray).
func ClashProxyOf(server M) M {
	if c := Obj(server["clash"]); c != nil {
		out := Merge(c)
		if fp := PS(server, "stream", "fp"); fp != "" {
			if _, ok := out["client-fingerprint"]; ok {
				out["client-fingerprint"] = fp
			}
		}
		return out
	}
	if Str(server["protocol"]) == "amneziawg" {
		return AwgToClash(server)
	}
	return nil
}

var reAwgInt = regexp.MustCompile(`^(jc|jmin|jmax|s1|s2|s3|s4)$`)

// AwgToClash — AmneziaWG из .conf → WireGuard mihomo с amnezia-wg-option.
func AwgToClash(s M) M {
	var v4, v6 any
	for _, a := range StrList(s["localAddresses"]) {
		if !strings.Contains(a, ":") && v4 == nil {
			v4 = re(`/\d+$`).ReplaceAllString(a, "")
		}
		if strings.Contains(a, ":") && v6 == nil {
			v6 = re(`/\d+$`).ReplaceAllString(a, "")
		}
	}
	opt := M{}
	for k, v := range Obj(s["awg"]) {
		key := strings.ToLower(k)
		if reAwgInt.MatchString(key) {
			f, _ := Num(v)
			opt[key] = f
		} else {
			opt[key] = Str(v)
		}
	}
	allowed := s["allowedIps"]
	if len(StrList(allowed)) == 0 {
		allowed = L{"0.0.0.0/0", "::/0"}
	}
	out := M{"type": "wireguard", "server": s["address"], "port": s["port"], "ip": v4, "ipv6": v6,
		"private-key": s["privateKey"], "public-key": s["publicKey"], "allowed-ips": allowed,
		"mtu": Or(s["mtu"], 1280), "udp": true, "persistent-keepalive": Or(s["keepalive"], 25)}
	if Truthy(s["presharedKey"]) {
		out["pre-shared-key"] = s["presharedKey"]
	}
	if s["reserved"] != nil {
		out["reserved"] = s["reserved"]
	}
	if len(opt) > 0 {
		out["amnezia-wg-option"] = opt
	}
	return out
}

func b64s(s string) string { return string(B64(s)) }

func qmap(q url.Values) map[string]string {
	out := map[string]string{}
	for k, v := range q {
		if len(v) > 0 {
			out[k] = v[len(v)-1] // Object.fromEntries: последнее значение
		}
	}
	return out
}

func truthyQ(v string) bool { return v == "1" || v == "true" }
func orNil(v string) any {
	if v == "" {
		return nil
	}
	return v
}
func splitOrNil(v string) any {
	if v == "" {
		return nil
	}
	return ToL(strings.Split(v, ","))
}

// ParseClashLink — hysteria://, anytls://, ssr://, tuic:// (v4), ssh://, mieru://, trusttunnel://.
func ParseClashLink(raw string) (M, error) {
	scheme := strings.ToLower(raw[:strings.Index(raw, "://")])
	if scheme == "ssr" {
		d := b64s(raw[6:])
		main, query := d, ""
		if i := strings.Index(d, "/?"); i >= 0 {
			main, query = d[:i], d[i+2:]
		}
		parts := strings.Split(main, ":")
		pop := func() string {
			if len(parts) == 0 {
				return ""
			}
			v := parts[len(parts)-1]
			parts = parts[:len(parts)-1]
			return v
		}
		pass := b64s(pop())
		obfs, method, protocol := pop(), pop(), pop()
		port := Int(pop())
		host := strings.Join(parts, ":")
		qv, _ := url.ParseQuery(query)
		q := qmap(qv)
		dq := func(k string) string {
			if q[k] == "" {
				return ""
			}
			return b64s(q[k])
		}
		p := M{"name": OrS(dq("remarks"), "SSR "+host), "type": "ssr", "server": host, "port": port, "cipher": method, "password": pass, "protocol": protocol, "obfs": obfs, "udp": true}
		if v := dq("protoparam"); v != "" {
			p["protocol-param"] = v
		}
		if v := dq("obfsparam"); v != "" {
			p["obfs-param"] = v
		}
		return FromClashProxy(p), nil
	}
	fixed := raw
	if strings.HasPrefix(strings.ToLower(raw), "hy://") {
		fixed = "hysteria://" + raw[5:]
	}
	u, err := parseURL(fixed)
	if err != nil {
		return nil, err
	}
	q := qmap(u.q)
	host := strings.Trim(u.hostname, "[]")
	port := Int(u.port)
	user, pass := mustDec(u.username), mustDec(u.password)
	var p M
	switch scheme {
	case "hysteria", "hy":
		p = M{"name": nameOf(u, "Hysteria "+host), "type": "hysteria", "server": host, "port": port, "auth-str": orNil(OrS(q["auth"], user)),
			"protocol": OrS(q["protocol"], "udp"), "up": OrS(q["upmbps"], q["up"], "50"), "down": OrS(q["downmbps"], q["down"], "100"), "sni": orNil(OrS(q["peer"], q["sni"])),
			"skip-cert-verify": truthyQ(q["insecure"]), "alpn": splitOrNil(q["alpn"]), "obfs": orNil(OrS(q["obfsParam"], q["obfs"])), "udp": true}
	case "anytls":
		p = M{"name": nameOf(u, "AnyTLS "+host), "type": "anytls", "server": host, "port": port, "password": OrS(user, q["password"]),
			"sni": orNil(OrS(q["sni"], q["peer"])), "skip-cert-verify": truthyQ(q["insecure"]) || truthyQ(q["allowInsecure"]), "client-fingerprint": OrS(q["fp"], "chrome"), "alpn": splitOrNil(q["alpn"]), "udp": true}
		if user == "" && q["password"] == "" {
			p["password"] = nil
		}
	case "tuic":
		p = M{"name": nameOf(u, "TUIC "+host), "type": "tuic", "server": host, "port": port, "token": user, "sni": orNil(q["sni"]),
			"skip-cert-verify": truthyQ(q["allow_insecure"]) || truthyQ(q["insecure"]), "alpn": ToL(strings.Split(OrS(q["alpn"], "h3"), ",")), "congestion-controller": OrS(q["congestion_control"], "bbr"), "udp-relay-mode": OrS(q["udp_relay_mode"], "native"), "udp": true}
	case "ssh":
		var hk any
		if q["hostKey"] != "" {
			hk = L{q["hostKey"]}
		}
		pt := port
		if pt == 0 {
			pt = 22
		}
		p = M{"name": nameOf(u, "SSH "+host), "type": "ssh", "server": host, "port": pt, "username": user, "password": orNil(pass),
			"private-key": orNil(OrS(q["key"], q["privateKey"])), "host-key": hk}
	case "mieru", "mierus":
		p = M{"name": nameOf(u, "Mieru "+host), "type": "mieru", "server": host,
			"transport": strings.ToUpper(OrS(q["protocol"], q["transport"], "TCP")), "username": user, "password": pass, "multiplexing": orNil(q["multiplexing"])}
		if q["port-range"] != "" {
			p["port-range"] = q["port-range"]
		} else {
			p["port"] = port
		}
	case "trusttunnel", "tt":
		p = M{"name": nameOf(u, "TrustTunnel "+host), "type": "trusttunnel", "server": host, "port": port, "username": user, "password": pass,
			"sni": orNil(q["sni"]), "skip-cert-verify": truthyQ(q["insecure"]), "udp": true}
	case "openconnect", "anyconnect": // openconnect://имя:пароль@сервер/группа?group=…
		if port == 0 {
			port = 443
		}
		p = M{"name": nameOf(u, "OpenConnect "+host), "type": "openconnect", "server": host, "port": port, "username": user, "password": pass, "group": orNil(q["group"]),
			"path": orNil(strings.TrimSuffix(u.u.Path, "/")), "sni": orNil(q["sni"]), "skip-cert-verify": truthyQ(q["insecure"]), "tls": true, "udp": true}
	case "ikev2", "l2tp": // ikev2://имя:пароль@сервер?psk=…&remote-id=…
		if port == 0 {
			port = 500
		}
		p = M{"name": nameOf(u, map[string]string{"ikev2": "IKEv2 ", "l2tp": "L2TP "}[scheme]+host), "type": scheme, "server": host, "port": port, "username": orNil(user), "password": orNil(pass),
			"psk": orNil(q["psk"]), "local-id": orNil(q["local-id"]), "remote-id": orNil(q["remote-id"]), "skip-cert-verify": truthyQ(q["insecure"]), "udp": true}
	default:
		return nil, nil
	}
	for k, v := range p {
		if v == nil {
			delete(p, k)
		}
	}
	return FromClashProxy(p), nil
}

var reOvpnRemote = regexp.MustCompile(`(?m)^\s*remote\s+\S+`)
var reOvpnCA = regexp.MustCompile(`(?i)<ca>`)
var reOvpnLogin = regexp.MustCompile(`(?mi)^\s*auth-user-pass\b`)

// LooksLikeOvpn — текст похож на .ovpn.
func LooksLikeOvpn(t string) bool { return reOvpnRemote.MatchString(t) && reOvpnCA.MatchString(t) }

// ParseOvpn — файл OpenVPN → сервер mihomo.
func ParseOvpn(text, nameHint string) (M, error) {
	inline := func(tag string) any {
		m := regexp.MustCompile(`(?i)<` + tag + `>\s*([\s\S]*?)\s*</` + tag + `>`).FindStringSubmatch(text)
		if m == nil {
			return nil
		}
		return m[1]
	}
	opt := func(k string) string {
		m := regexp.MustCompile(`(?mi)^\s*` + k + `\s+(.+)$`).FindStringSubmatch(text)
		if m == nil {
			return ""
		}
		return strings.TrimSpace(m[1])
	}
	remote := strings.Fields(opt("remote"))
	if len(remote) == 0 || inline("ca") == nil {
		return nil, fmt.Errorf("В файле OpenVPN нужны строка remote и сертификат <ca>.")
	}
	proto := "udp"
	if len(remote) > 2 {
		proto = remote[2]
	} else if v := opt("proto"); v != "" {
		proto = v
	}
	login, _ := inline("auth-user-pass").(string)
	user, pass, _ := strings.Cut(strings.ReplaceAll(login, "\r", ""), "\n")
	if user == "" && reOvpnLogin.MatchString(text) {
		return nil, fmt.Errorf("Сервер спрашивает имя и пароль. Впишите их в файл, каждое на своей строке: <auth-user-pass>, имя, пароль, </auth-user-pass>.")
	}
	proto = strings.TrimSuffix(strings.ToLower(proto), "-client")
	pr := "udp"
	if strings.HasPrefix(proto, "tcp") {
		pr = "tcp"
	}
	port := ""
	if len(remote) > 1 {
		port = remote[1]
	} else {
		port = OrS(opt("port"), "1194")
	}
	var dc any
	if v := opt("data-ciphers"); v != "" {
		dc = ToL(strings.Split(v, ":"))
	}
	p := M{"name": OrS(nameHint, "OpenVPN "+remote[0]), "type": "openvpn", "server": remote[0], "port": Int(port),
		"proto": pr, "dev": OrS(opt("dev"), "tun"), "cipher": orNil(opt("cipher")), "data-ciphers": dc, "auth": orNil(opt("auth")), "comp-lzo": orNil(opt("comp-lzo")),
		"ca": inline("ca"), "cert": inline("cert"), "key": inline("key"), "tls-auth": inline("tls-auth"), "tls-crypt": inline("tls-crypt"), "tls-crypt-v2": inline("tls-crypt-v2"),
		"key-direction": orNil(opt("key-direction")), "username": orNil(strings.TrimSpace(user)), "password": orNil(strings.TrimSpace(pass)), "udp": true}
	for k, v := range p {
		if v == nil {
			delete(p, k)
		}
	}
	return FromClashProxy(p), nil
}

var reTg = regexp.MustCompile(`(?i)^(?:tg://(proxy|socks|http)|https?://t\.me/(proxy|socks))\?(.+)$`)

// ParseTelegramProxy — tg://proxy, tg://socks, t.me/proxy.
func ParseTelegramProxy(raw string) M {
	m := reTg.FindStringSubmatch(strings.TrimSpace(raw))
	if m == nil {
		return nil
	}
	kind := strings.ToLower(OrS(m[1], m[2]))
	qv, _ := url.ParseQuery(m[3])
	q := qmap(qv)
	if q["server"] == "" || q["port"] == "" {
		return nil
	}
	typ := kind
	if kind == "proxy" {
		typ = "mtproto"
	}
	key, ok := q["secret"]
	if !ok {
		key, ok = q["user"]
		if !ok {
			key = ""
		}
	}
	lk := kind
	return M{"id": "tg" + sha8(fmt.Sprintf("%s|%s|%s|%s", typ, q["server"], q["port"], key)), "type": typ, "server": q["server"], "port": Int(q["port"]),
		"secret": optQ(qv, "secret"), "user": optQ(qv, "user"), "pass": optQ(qv, "pass"), "link": "tg://" + lk + "?" + m[3]}
}

func optQ(q url.Values, k string) any {
	if v, ok := q[k]; ok && len(v) > 0 {
		return v[len(v)-1]
	}
	return nil
}

// TelegramLinkFor — ссылка, по которой Telegram сам добавит прокси UniConnect.
func TelegramLinkFor(kind, host string, port int, user, pass string) string {
	if kind == "" {
		kind = "socks"
	}
	if host == "" {
		host = "127.0.0.1"
	}
	parts := []string{"server=" + url.QueryEscape(host), "port=" + strconv.Itoa(port)}
	if user != "" {
		parts = append(parts, "user="+url.QueryEscape(user))
	}
	if pass != "" {
		parts = append(parts, "pass="+url.QueryEscape(pass))
	}
	return "tg://" + kind + "?" + strings.Join(parts, "&")
}
