package logic

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// RemoteExes — программы удалённого доступа (мимо VPN при «Удалённый доступ напрямую»).
var RemoteExes = []string{"mstsc.exe", "msrdc.exe", "AnyDesk.exe", "TeamViewer.exe", "TeamViewer_Service.exe", "rustdesk.exe", "parsecd.exe", "pservice.exe", "Radmin.exe", "RServer3.exe", "sunshine.exe", "Moonlight.exe", "vncviewer.exe", "tvnviewer.exe", "chrome_remote_desktop_host.exe", "remoting_host.exe"}

// SbFlow — варианты Vision из Xray → «xtls-rprx-vision» для sing-box.
func SbFlow(flow string) any {
	if flow == "" {
		return nil
	}
	if re(`(?i)^xtls-rprx-vision`).MatchString(flow) {
		return "xtls-rprx-vision"
	}
	return flow
}

var sbLevels = map[string]string{"debug": "debug", "info": "info", "warning": "warn", "error": "error", "none": "panic"}

func isIP(h string) bool   { return re(`^[0-9.]+$`).MatchString(h) || strings.Contains(h, ":") }
func bare(h string) string { return re(`^\[|\]$`).ReplaceAllString(h, "") }
func cidr(e string) string {
	if strings.Contains(e, "/") {
		return e
	}
	if strings.Contains(e, ":") {
		return e + "/128"
	}
	return e + "/32"
}
func safeName(t string) string { return re(`[<>:"/\\|?*]`).ReplaceAllString(t, "_") }

// VoiceSetFile — «geoip:openai-voice»: адреса голосового режима ChatGPT. Этот набор программа составляет сама из списка
// OpenAI, поэтому он в текстовом виде, а не .srs.
const VoiceSetFile = "geoip-openai-voice.json"

// RulesetURLs — откуда качать наборы правил (.srs).
func RulesetURLs(kind, name string) []string {
	return []string{
		fmt.Sprintf("https://raw.githubusercontent.com/runetfreedom/russia-v2ray-rules-dat/release/sing-box/rule-set-%s/%s-%s.srs", kind, kind, name),
		fmt.Sprintf("https://cdn.jsdelivr.net/gh/runetfreedom/russia-v2ray-rules-dat@release/sing-box/rule-set-%s/%s-%s.srs", kind, kind, name),
		fmt.Sprintf("https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/sing/geo/%s/%s.srs", kind, name),
		fmt.Sprintf("https://cdn.jsdelivr.net/gh/MetaCubeX/meta-rules-dat@sing/geo/%s/%s.srs", kind, name),
		fmt.Sprintf("https://raw.githubusercontent.com/SagerNet/sing-%s/rule-set/%s-%s.srs", kind, kind, name),
	}
}

func tlsFrom(server M, st M) M {
	if st == nil || Str(st["security"]) == "none" || !Truthy(st["security"]) {
		return nil
	}
	tls := M{"enabled": true, "server_name": OrS(Str(st["sni"]), Str(server["address"]))}
	if Truthy(st["allowInsecure"]) {
		tls["insecure"] = true
	}
	if a := Str(st["alpn"]); a != "" {
		tls["alpn"] = ToL(strings.Split(a, ","))
	}
	if Truthy(st["fp"]) || Str(st["security"]) == "reality" {
		tls["utls"] = M{"enabled": true, "fingerprint": OrS(Str(st["fp"]), "chrome")}
	}
	if Str(st["security"]) == "reality" {
		tls["reality"] = M{"enabled": true, "public_key": PS(st, "reality", "pbk"), "short_id": PS(st, "reality", "sid")}
	}
	return tls
}

func transportFrom(st M) M {
	host := Str(st["host"])
	path := OrS(Str(st["path"]), "/")
	switch Str(st["network"]) {
	case "ws":
		var h any
		if host != "" {
			h = M{"Host": host}
		}
		return M{"type": "ws", "path": path, "headers": h}
	case "grpc":
		return M{"type": "grpc", "service_name": st["serviceName"]}
	case "httpupgrade":
		return M{"type": "httpupgrade", "path": path, "host": orNil(host)}
	case "h2", "http":
		var h any
		if host != "" {
			h = ToL(strings.Split(host, ","))
		}
		return M{"type": "http", "path": path, "host": h}
	}
	return nil
}

func needsXray(server M) bool { return XrayOnly(server) != "" || Path(server, "group", "xray") != nil }

type sbNode struct {
	kind  string // outbound | endpoint
	obj   M
	extra []M
}

func xrayNode(server M, tag string, warnings *[]string, detour string) *sbNode {
	if detour != "" {
		*warnings = append(*warnings, fmt.Sprintf("«%s»: сервер на Xray нельзя пустить через мост, мост пропущен.", Str(server["name"])))
	}
	if g := Obj(Path(server, "group", "xray")); g != nil {
		outs, bal, watch := XrayBuildGroup(g, "auto")
		return &sbNode{kind: "outbound", obj: Merge(M{"type": "xray", "tag": tag, "outbounds": outs, "balancer": bal}, watch)}
	}
	ob := XrayOutbound(server, "node", warnings)
	if ob == nil {
		return nil
	}
	return &sbNode{kind: "outbound", obj: M{"type": "xray", "tag": tag, "outbounds": L{ob}}}
}

// UnblockTCP — протоколы, у которых соединение с сервером идёт по TCP: им помогает дробление первых пакетов.
func UnblockTCP(server M) bool {
	if Obj(server["clash"]) != nil {
		t := PS(server, "clash", "type")
		return t != "hysteria" && t != "hysteria2" && t != "tuic" && t != "wireguard" && t != "mieru" || t == "mieru" && PS(server, "clash", "transport") != "UDP"
	}
	switch Str(server["protocol"]) {
	case "hysteria2", "hysteria", "tuic", "wireguard", "amneziawg":
		return false
	}
	if n := Path(server, "stream", "network"); n == "kcp" || n == "quic" || n == "xhttp" && PS(server, "stream", "xhttpMode") == "h3" {
		return false
	}
	return true
}

func buildSingboxNode(server M, tag string, warnings *[]string, detour string, uni bool) *sbNode {
	// «Разблокировать сервер»: только в UniConnect Core и только для звена, которое соединяется с сервером само
	ub := Obj(server["unblock"])
	if !uni || detour != "" || !UnblockTCP(server) {
		ub = nil
	}
	if uni {
		if cp := ClashProxyOf(server); cp != nil {
			if detour != "" {
				*warnings = append(*warnings, fmt.Sprintf("«%s»: %s пока нельзя пустить через мост, мост пропущен.", Str(server["name"]), Str(server["protocol"])))
			}
			n := &sbNode{kind: "outbound", obj: M{"type": "clash", "tag": tag, "proxy": Merge(cp, M{"name": tag})}}
			if ub != nil {
				n.obj["unblock"] = ub
			}
			return n
		}
		if needsXray(server) {
			n := xrayNode(server, tag, warnings, detour)
			if n != nil && ub != nil {
				n.obj["unblock"] = ub
			}
			return n
		}
	}
	dial := M{}
	if detour != "" {
		dial["detour"] = detour
	}
	var ubOut []M
	if ub != nil && Str(server["protocol"]) != "wireguard" {
		dial["detour"] = tag + "-ub"
		ubOut = []M{Merge(M{"type": "unblock", "tag": tag + "-ub"}, ub)}
	}
	if n := buildNativeNode(server, tag, warnings, dial); n != nil {
		n.extra = append(n.extra, ubOut...)
		return n
	}
	return nil
}

func buildNativeNode(server M, tag string, warnings *[]string, dial M) *sbNode {
	base := M{"tag": tag, "server": bare(Str(server["address"])), "server_port": server["port"]}
	if x := XrayOnly(server); x != "" {
		*warnings = append(*warnings, fmt.Sprintf("«%s»: %s в sing-box не работает, нужен Xray.", Str(server["name"]), x))
		return nil
	}
	st := Obj(server["stream"])
	out := func(m M) *sbNode { return &sbNode{kind: "outbound", obj: Merge(m, dial)} }
	switch Str(server["protocol"]) {
	case "vless":
		return out(Merge(M{"type": "vless"}, base, M{"uuid": server["uuid"], "flow": SbFlow(Str(server["flow"])), "packet_encoding": "xudp",
			"tls": tlsFrom(server, st), "transport": transportFrom(st)}))
	case "vmess":
		return out(Merge(M{"type": "vmess"}, base, M{"uuid": server["uuid"], "security": OrS(Str(server["security"]), "auto"), "alter_id": 0,
			"tls": tlsFrom(server, st), "transport": transportFrom(st)}))
	case "trojan":
		// Trojan всегда по TLS: в ссылке без security=tls поток «none» превращал бы его в открытый текст
		tst := st
		if st == nil || Str(st["security"]) == "none" || !Truthy(st["security"]) {
			tst = Merge(M{}, st, M{"security": "tls"})
		}
		tls := tlsFrom(server, tst)
		if tls == nil {
			tls = M{"enabled": true, "server_name": server["address"]}
		}
		return out(Merge(M{"type": "trojan"}, base, M{"password": server["password"], "tls": tls, "transport": transportFrom(st)}))
	case "shadowsocks":
		plugin := M{}
		if n := PS(server, "plugin", "name"); n != "" {
			plugin = M{"plugin": n, "plugin_opts": orNil(PS(server, "plugin", "opts"))}
			if n != "obfs-local" && n != "v2ray-plugin" {
				*warnings = append(*warnings, fmt.Sprintf("«%s»: плагин %s не поддерживается (есть obfs-local, v2ray-plugin и ShadowTLS).", Str(server["name"]), n))
				return nil
			}
		}
		if stl := Obj(server["shadowTls"]); stl != nil {
			ver := orNum(stl["version"], 3)
			var pw any = stl["password"]
			if Int(stl["version"]) == 1 {
				pw = nil
			}
			var insecure any
			if Truthy(stl["insecure"]) {
				insecure = stl["insecure"]
			}
			stls := Merge(M{"type": "shadowtls"}, base, M{"tag": tag + "-stls", "version": ver, "password": pw,
				"tls": M{"enabled": true, "server_name": OrS(Str(stl["host"]), Str(server["address"])), "insecure": insecure, "utls": M{"enabled": true, "fingerprint": OrS(Str(stl["fp"]), "chrome")}}}, dial)
			return &sbNode{kind: "outbound", obj: Merge(M{"type": "shadowsocks", "tag": tag, "method": server["method"], "password": server["password"], "detour": tag + "-stls"}, plugin), extra: []M{stls}}
		}
		return out(Merge(M{"type": "shadowsocks"}, base, M{"method": server["method"], "password": server["password"]}, plugin))
	case "hysteria2":
		var obfs any
		if Truthy(server["obfs"]) {
			obfs = M{"type": server["obfs"], "password": server["obfsPassword"]}
		}
		var insecure any
		if Truthy(server["insecure"]) {
			insecure = server["insecure"]
		}
		var alpn any
		if a := Str(server["alpn"]); a != "" {
			alpn = ToL(strings.Split(a, ","))
		}
		if Truthy(server["pinSha256"]) {
			*warnings = append(*warnings, fmt.Sprintf("«%s»: pinSHA256 из ссылки не применяется (закрепление сертификата не поддерживается) — проверка сертификата идёт обычным способом.", Str(server["name"])))
		}
		var ports any
		if sp := Arr(server["serverPorts"]); len(sp) > 0 {
			ports = sp
		}
		return out(Merge(M{"type": "hysteria2"}, base, M{"server_ports": ports, "password": server["password"], "obfs": obfs,
			"tls": M{"enabled": true, "server_name": OrS(Str(server["sni"]), Str(server["address"])), "insecure": insecure, "alpn": alpn}}))
	case "tuic":
		var insecure any
		if Truthy(server["insecure"]) {
			insecure = server["insecure"]
		}
		return out(Merge(M{"type": "tuic"}, base, M{"uuid": server["uuid"], "password": server["password"],
			"congestion_control": OrS(Str(server["congestion"]), "bbr"), "udp_relay_mode": OrS(Str(server["udpRelayMode"]), "native"),
			"tls": M{"enabled": true, "server_name": OrS(Str(server["sni"]), Str(server["address"])), "insecure": insecure, "alpn": ToL(strings.Split(OrS(Str(server["alpn"]), "h3"), ","))}}))
	case "socks":
		return out(Merge(M{"type": "socks"}, base, M{"version": "5", "username": nilIfFalsy(server["username"]), "password": nilIfFalsy(server["password"])}))
	case "wireguard":
		addr := bare(Str(server["address"]))
		peer := M{"address": addr, "port": server["port"], "public_key": server["publicKey"], "allowed_ips": L{"0.0.0.0/0", "::/0"},
			"reserved": nilIfFalsy(server["reserved"]), "persistent_keepalive_interval": Or(server["keepalive"], 25)}
		if Truthy(server["presharedKey"]) {
			peer["pre_shared_key"] = server["presharedKey"]
		}
		obj := M{"type": "wireguard", "tag": tag, "address": server["localAddresses"], "private_key": server["privateKey"], "mtu": Or(server["mtu"], 1280),
			"peers": L{peer}}
		if !isIP(addr) {
			obj["domain_resolver"] = "dns-local"
		}
		return &sbNode{kind: "endpoint", obj: Merge(obj, dial)}
	}
	*warnings = append(*warnings, fmt.Sprintf("«%s»: протокол %s в sing-box не поддерживается.", Str(server["name"]), Str(server["protocol"])))
	return nil
}

func sbBuildChain(server M, tag string, byID map[string]M, warnings *[]string, uni bool) (outs, eps []M, err error) {
	chain, err := ChainOf(server, byID, 3)
	if err != nil {
		return nil, nil, err
	}
	for i, srv := range chain {
		t := tag
		if i > 0 {
			t = fmt.Sprintf("%s-via%d", tag, i)
		}
		next := ""
		if i+1 < len(chain) {
			next = fmt.Sprintf("%s-via%d", tag, i+1)
		}
		node := buildSingboxNode(srv, t, warnings, next, uni)
		if node == nil {
			return nil, nil, fmt.Errorf("«%s» не получится запустить в sing-box.", Str(srv["name"]))
		}
		if node.kind == "endpoint" {
			eps = append(eps, node.obj)
		} else {
			outs = append(outs, node.obj)
		}
		outs = append(outs, node.extra...)
	}
	return
}

func dnsServer(d M, tag string, detour string, warnings *[]string) M {
	raw := strings.TrimSpace(Str(d["address"]))
	if raw == "" || re(`(?i)^(system|local)$`).MatchString(raw) {
		return M{"type": "local", "tag": tag}
	}
	dial := M{}
	if detour != "" {
		dial["detour"] = detour
	}
	needResolver := func(host string) M {
		if isIP(host) {
			return M{}
		}
		return M{"domain_resolver": "dns-boot"}
	}
	if Str(d["type"]) == "DoH" {
		s := raw
		if !re(`(?i)^https?://`).MatchString(s) {
			s = "https://" + s
		}
		u, err := url.Parse(s)
		if err != nil || u.Host == "" {
			*warnings = append(*warnings, fmt.Sprintf("DNS «%s» не разобран, использован 1.1.1.1.", raw))
			return Merge(M{"type": "udp", "tag": tag, "server": "1.1.1.1"}, dial)
		}
		host := bare(u.Hostname())
		if strings.Contains(u.Host, "[") {
			host = bare(u.Hostname())
		}
		var port any
		if u.Port() != "" {
			port = Int(u.Port())
		}
		path := u.EscapedPath()
		if path == "" {
			path = "/"
		}
		return Merge(M{"type": "https", "tag": tag, "server": host, "server_port": port, "path": path}, needResolver(host), dial)
	}
	clean := re(`(?i)^(tls|tcp|udp)://`).ReplaceAllString(raw, "")
	host, port := clean, any(nil)
	if m := re(`^\[?([^\]]+?)\]?(?::(\d+))?$`).FindStringSubmatch(clean); m != nil {
		host = m[1]
		if m[2] != "" {
			port = Int(m[2])
		}
	}
	typ := "udp"
	switch Str(d["type"]) {
	case "DoT":
		typ = "tls"
	case "TCP":
		typ = "tcp"
	}
	return Merge(M{"type": typ, "tag": tag, "server": host, "server_port": port}, needResolver(host), dial)
}

type classified struct {
	dom                 M
	ip, domSets, ipSets []string
	ipPrivate           bool
}

func procRegex(exes []string) M {
	var low []string
	for _, e := range exes {
		low = append(low, strings.ToLower(e))
	}
	var esc []string
	for _, e := range uniq(low) {
		esc = append(esc, regexp.QuoteMeta(e))
	}
	return M{"process_path_regex": L{`(?i)(^|[\\/])(` + strings.Join(esc, "|") + `)$`}}
}

// GenerateSingboxConfig — конфиг sing-box (1.12+) из профиля.
func GenerateSingboxConfig(in GenInput) (*GenResult, error) {
	s := SettingsFrom(in.Settings, true)
	if in.RuleSetDir == "" {
		in.RuleSetDir = "rulesets"
	}
	var warnings []string
	byID := byIDOf(in.Servers)
	selected := byID[in.SelectedServerID]
	if selected == nil {
		return nil, errors.New("Выбранный сервер не найден")
	}
	profile := in.Profile
	uni := in.Uni

	type rset struct{ tag, kind, name, file string }
	var ruleSets []rset
	useSet := func(kind, rawName string) string {
		name := strings.ToLower(rawName)
		tag := kind + "-" + name
		if in.AvailableRuleSets != nil && !in.AvailableRuleSets[tag] {
			warnings = append(warnings, fmt.Sprintf("Набор правил %s:%s недоступен, пропущен.", kind, name))
			return ""
		}
		for _, r := range ruleSets {
			if r.tag == tag {
				return tag
			}
		}
		file := safeName(tag) + ".srs"
		if tag+".json" == VoiceSetFile {
			file = VoiceSetFile
		}
		ruleSets = append(ruleSets, rset{tag, kind, name, file})
		return tag
	}
	classify := func(ents []string) classified {
		var domain, suffix, keyword, regex []string
		c := classified{}
		for _, raw := range ents {
			e := strings.TrimSpace(raw)
			if e == "" {
				continue
			}
			if m := re(`(?i)^geosite:(.+)$`).FindStringSubmatch(e); m != nil {
				if t := useSet("geosite", m[1]); t != "" {
					c.domSets = append(c.domSets, t)
				}
			} else if m := re(`(?i)^geoip:(.+)$`).FindStringSubmatch(e); m != nil {
				if strings.ToLower(m[1]) == "private" {
					c.ipPrivate = true
				} else if t := useSet("geoip", m[1]); t != "" {
					c.ipSets = append(c.ipSets, t)
				}
			} else if m := re(`(?i)^domain:(.+)$`).FindStringSubmatch(e); m != nil {
				if h := HostName(m[1]); in.Strict && h != "" {
					m[1] = h
				}
				suffix = append(suffix, m[1])
			} else if m := re(`(?i)^full:(.+)$`).FindStringSubmatch(e); m != nil {
				if h := HostName(m[1]); in.Strict && h != "" {
					m[1] = h
				}
				domain = append(domain, m[1])
			} else if m := re(`(?i)^regexp:(.+)$`).FindStringSubmatch(e); m != nil {
				regex = append(regex, m[1])
			} else if m := re(`(?i)^keyword:(.+)$`).FindStringSubmatch(e); m != nil {
				keyword = append(keyword, m[1])
			} else if IsIPEntry(e) {
				c.ip = append(c.ip, cidr(e))
			} else if h := HostName(strings.TrimPrefix(e, "*.")); in.Strict && strings.Contains(h, ".") {
				suffix = append(suffix, h) // просто «example.com» — домен с поддоменами, а не подстрока (notexample.com сюда не входит)
			} else {
				keyword = append(keyword, e)
			}
		}
		c.dom = M{}
		for k, v := range map[string][]string{"domain": domain, "domain_suffix": suffix, "domain_keyword": keyword, "domain_regex": regex} {
			if len(v) > 0 {
				c.dom[k] = ToL(v)
			}
		}
		return c
	}
	domainRules := func(c classified, to M) L {
		r := L{}
		if len(c.dom) > 0 {
			r = append(r, Merge(c.dom, to))
		}
		if len(c.domSets) > 0 {
			r = append(r, Merge(M{"rule_set": ToL(c.domSets)}, to))
		}
		return r
	}
	ipRules := func(c classified, to M) L {
		r := L{}
		if len(c.ip) > 0 {
			r = append(r, Merge(M{"ip_cidr": ToL(c.ip)}, to))
		}
		if c.ipPrivate {
			r = append(r, Merge(M{"ip_is_private": true}, to))
		}
		if len(c.ipSets) > 0 {
			r = append(r, Merge(M{"rule_set": ToL(c.ipSets)}, to))
		}
		return r
	}

	var outbounds, endpoints []M
	addChain := func(srv M, tag string) error {
		o, e, err := sbBuildChain(srv, tag, byID, &warnings, uni)
		if err != nil {
			return err
		}
		outbounds = append(outbounds, o...)
		endpoints = append(endpoints, e...)
		return nil
	}
	tagExists := func(tag string) bool { return hasTag(outbounds, tag) || hasTag(endpoints, tag) }
	// маршрут-ползунок: селектор [куда ведёт, через VPN, напрямую]; выключенный — как всё остальное
	routeSel := M{}
	serverTags := M{}
	follow := Tags["proxy"]
	if in.MainOff {
		follow = Tags["direct"]
	}
	via := Tags["proxy"] // куда идут маршруты «через VPN»: за основным или в свой канал svc
	// своя группа «Авто» как цель маршрута: сама группа добавляется позже (selectionConfig), когда в конфиге есть хотя бы
	// два её участника; если остался один, маршрут ведёт прямо на него
	groupTag := func(g M) string {
		var alive []string
		for _, id := range StrList(g["members"]) {
			if t := Str(serverTags[id]); t != "" {
				alive = append(alive, t)
			}
		}
		switch len(alive) {
		case 0:
			return ""
		case 1:
			return alive[0]
		}
		return "grp-" + Str(g["id"])
	}
	hotTags := func() []string { // всё, на что маршрут можно переключить без перезапуска ядра
		if !in.Strict {
			return nil
		}
		var out []string
		for _, id := range sortedKeys(serverTags) {
			out = append(out, Str(serverTags[id]))
		}
		for _, g := range in.Groups {
			if t := groupTag(g); strings.HasPrefix(t, "grp-") {
				out = append(out, t)
			}
		}
		return out
	}
	routeTag := func(key, target string) string {
		if !in.RouteSwitch || target == Tags["direct"] {
			return target
		}
		tag := "rt-" + re(`[^\w.-]+`).ReplaceAllString(key, "-")
		if !tagExists(tag) {
			def := target
			if slices.Contains(in.RoutesOff, key) {
				def = follow
			}
			outbounds = append(outbounds, M{"type": "selector", "tag": tag, "outbounds": ToL(uniq(append([]string{target, via, Tags["proxy"], Tags["direct"]}, hotTags()...))), "default": def})
			routeSel[key] = M{"tag": tag, "target": target}
		}
		return tag
	}
	if s.API != nil && len(in.Servers) > 1 {
		used := map[string]bool{}
		for _, t := range Tags {
			used[t] = true
		}
		used["dns-boot"], used["dns-local"], used["dns-remote"] = true, true, true
		label := func(x M) string {
			b := strings.TrimSpace(Str(Or(Or(x["name"], x["address"]), x["id"])))
			if b == "" {
				b = Str(x["id"])
			}
			t := b
			for i := 2; used[t]; i++ {
				t = fmt.Sprintf("%s (%d)", b, i)
			}
			used[t] = true
			return t
		}
		selTag := label(selected)
		if err := addChain(selected, selTag); err != nil {
			return nil, err
		}
		serverTags[Str(selected["id"])] = selTag
		members := L{selTag}
		for _, x := range in.Servers {
			if Str(x["id"]) == Str(selected["id"]) || Str(x["id"]) == "hybrid-hop" || len(members) >= 200 {
				continue
			}
			var w []string
			tmp := "tmp-" + Str(x["id"])
			o, e, err := sbBuildChain(x, tmp, byID, &w, uni)
			if err != nil {
				continue
			}
			t := label(x)
			rename := func(m M) M {
				c := Merge(m)
				c["tag"] = strings.Replace(Str(m["tag"]), tmp, t, 1)
				if Truthy(m["detour"]) {
					c["detour"] = strings.Replace(Str(m["detour"]), tmp, t, 1)
				}
				return c
			}
			for _, x := range o {
				outbounds = append(outbounds, rename(x))
			}
			for _, x := range e {
				endpoints = append(endpoints, rename(x))
			}
			serverTags[Str(x["id"])] = t
			members = append(members, t)
		}
		outbounds = append(outbounds, M{"type": "selector", "tag": Tags["proxy"], "outbounds": members, "default": selTag, "interrupt_exist_connections": true})
		if in.ServiceVia != "" {
			def := Tags["proxy"]
			if t := Str(serverTags[in.ServiceVia]); t != "" {
				def = t
			}
			outbounds = append(outbounds, M{"type": "selector", "tag": "svc", "outbounds": append(L{Tags["proxy"]}, members...), "default": def, "interrupt_exist_connections": true})
			via = "svc"
		}
	} else if err := addChain(selected, Tags["proxy"]); err != nil {
		return nil, err
	}
	outbounds = append(outbounds, M{"type": "direct", "tag": Tags["direct"]})

	// serverTag — выход выбранного сервера или группы. Сервера сейчас нет — маршрут не выбрасывается и не уходит напрямую:
	// временно идёт общим путём через VPN, о чём сказано в предупреждении.
	serverTag := func(id, what string) string {
		for _, g := range in.Groups {
			if Str(g["id"]) != id {
				continue
			}
			if t := groupTag(g); t != "" {
				return t
			}
			warnings = append(warnings, fmt.Sprintf("%s: в группе «%s» не осталось серверов, пока используется общий VPN.", what, Str(g["name"])))
			return via
		}
		srv := byID[id]
		if srv == nil {
			warnings = append(warnings, fmt.Sprintf("%s: выбранного сервера сейчас нет в списке, пока используется общий VPN. Выбор сохранён.", what))
			return via
		}
		if t := Str(serverTags[id]); t != "" {
			return t
		}
		if id == Str(selected["id"]) {
			return Tags["proxy"]
		}
		tag := "srv-" + id
		if !tagExists(tag) {
			if err := addChain(srv, tag); err != nil {
				warnings = append(warnings, fmt.Sprintf("%s: сервер «%s» не запускается (%s), пока используется общий VPN.", what, Str(srv["name"]), err.Error()))
				return via
			}
		}
		return tag
	}
	// action — действие правила: блок, напрямую, через VPN, свой сервер или группа
	action := func(target, what string) M {
		switch target {
		case "block":
			return M{"action": "reject"}
		case "direct":
			return M{"outbound": Tags["direct"]}
		case "proxy", "vpn":
			return M{"outbound": via}
		}
		return M{"outbound": serverTag(target, what)}
	}

	var bindingRules L
	type bound struct {
		c  classified
		to M
	}
	var bounds []bound // явные домены и адреса (Strict)
	for _, b := range Arr(profile["serverBindings"]) {
		bm := Obj(b)
		if in.Strict {
			list := entries(bm["match"])
			if len(list) > 0 {
				bounds = append(bounds, bound{classify(list), action(Str(bm["server"]), "Правило для "+list[0])})
			}
			continue
		}
		srv := byID[Str(bm["server"])]
		if srv == nil {
			warnings = append(warnings, fmt.Sprintf("Привязка: сервер %s не найден, правило пропущено.", Str(bm["server"])))
			continue
		}
		tag := "srv-" + Str(srv["id"])
		if !tagExists(tag) {
			if err := addChain(srv, tag); err != nil {
				warnings = append(warnings, fmt.Sprintf("Привязка «%s» пропущена: %s", Str(srv["name"]), err.Error()))
				continue
			}
		}
		c := classify(entries(bm["match"]))
		bindingRules = append(bindingRules, domainRules(c, M{"outbound": tag})...)
		bindingRules = append(bindingRules, ipRules(c, M{"outbound": tag})...)
	}

	v4only := s.IPType == "ipv4"
	var ipStrategy any
	if v, ok := map[string]string{"ipv4": "ipv4_only", "prefer4": "prefer_ipv4", "prefer6": "prefer_ipv6", "ipv6": "prefer_ipv6"}[s.IPType]; ok {
		ipStrategy = v
	}
	var exclIP []string
	for _, e := range entries(profile["excludedRoutes"]) {
		if IsIPEntry(e) {
			exclIP = append(exclIP, cidr(e))
		}
	}
	var acExes, acDomains, acNets []string // игры с античитом
	if s.AntiCheatDirect {
		acExes, acDomains, acNets = antiCheatDirect(in)
	}
	inbounds := L{}
	if Truthy(s.Tun["enabled"]) {
		exclude := append(append([]string{}, exclIP...), s.Exclude...)
		for _, n := range acNets {
			if !v4only || !strings.Contains(n, ":") {
				exclude = append(exclude, n)
			}
		}
		addr := L{"198.18.0.1/30", "fdfe:dcba:9876::1/126"}
		if v4only {
			addr = L{"198.18.0.1/30"}
		}
		var ex any
		if len(exclude) > 0 {
			ex = ToL(exclude)
		}
		inbounds = append(inbounds, M{"type": "tun", "tag": Tags["tun"], "interface_name": s.Tun["name"], "mtu": s.Tun["mtu"], "address": addr,
			"auto_route": true, "strict_route": true, "stack": "mixed", "route_exclude_address": ex})
	}
	if Truthy(s.SystemProxy["enabled"]) {
		inbounds = append(inbounds,
			M{"type": "socks", "tag": Tags["socks"], "listen": s.SystemProxy["listen"], "listen_port": s.SystemProxy["socksPort"]},
			M{"type": "http", "tag": Tags["http"], "listen": s.SystemProxy["listen"], "listen_port": s.SystemProxy["httpPort"]})
	}
	if s.Probe != nil {
		inbounds = append(inbounds, M{"type": "http", "tag": "in-probe", "listen": "127.0.0.1", "listen_port": s.Probe["port"]})
	}
	if len(inbounds) == 0 {
		return nil, errors.New("Включите хотя бы один режим: TUN или системный прокси")
	}

	sniffer := L{"dns", "http", "tls"}
	if Truthy(s.Sniffing["quic"]) {
		sniffer = append(sniffer, "quic")
	}
	rules := L{M{"action": "sniff", "sniffer": sniffer}, M{"protocol": "dns", "action": "hijack-dns"}, M{"ip_is_private": true, "outbound": Tags["direct"]}}
	named := func(why string, list L) L { // подпись правила: только в порядке приложения, прежний генератор её не знал
		if in.Strict {
			return because(why, list)
		}
		return list
	}
	if in.Strict {
		rules = L{Merge(Obj(rules[0]), M{"name": WhyService}), Merge(Obj(rules[1]), M{"name": WhyService}), Merge(Obj(rules[2]), M{"name": WhyLAN})}
	}
	if tg := in.Telegram; tg != nil && in.Strict {
		// раньше общего разбора: он ждёт до 0,3 с, пока не поймёт, что внутри не HTTP и не DNS, а Telegram спешит. Своё TLS
		// (сайт, обновления программы) идёт дальше по обычным правилам
		who := Merge(procRegex(tg.Exes), M{"network": "tcp", "ip_cidr": ToL(tg.Nets)})
		rules = append(L{Merge(who, M{"action": "sniff", "sniffer": L{"tls"}}),
			M{"type": "logical", "mode": "and", "rules": L{who, M{"protocol": "tls", "invert": true}}, "outbound": Tags["tgws"]}}, rules...)
		outbounds = append(outbounds, M{"type": "socks", "tag": Tags["tgws"], "server": "127.0.0.1", "server_port": tg.Port, "version": "5", "network": "tcp"})
	}
	if s.Probe != nil {
		rules = append(L{M{"inbound": L{"in-probe"}, "outbound": Tags["proxy"]}}, rules...)
	}
	if len(exclIP) > 0 {
		rules = append(rules, named(WhyLAN+":excluded", L{M{"ip_cidr": ToL(exclIP), "outbound": Tags["direct"]}})...)
	}

	tagOfApp := func(a M) string {
		mode := Str(a["mode"])
		if in.Strict {
			if sid := Str(a["serverId"]); sid != "" {
				return serverTag(sid, OrS(Str(a["of"]), Str(a["exe"])))
			}
			if mode == "vpn" {
				return via
			}
			return Tags["proxy"]
		}
		if !Truthy(a["serverId"]) || (mode != "vpn" && mode != "proxy") {
			if mode == "vpn" {
				return via
			}
			return Tags["proxy"]
		}
		srv := byID[Str(a["serverId"])]
		if srv == nil {
			warnings = append(warnings, fmt.Sprintf("%s: выбранный сервер не найден, использован общий.", Str(a["exe"])))
			return Tags["proxy"]
		}
		if t := Str(serverTags[Str(srv["id"])]); t != "" && in.ServiceVia != "" {
			return t // свой сервер программы: не следует за основным, даже когда совпадает с ним
		}
		if Str(srv["id"]) == Str(selected["id"]) {
			return Tags["proxy"]
		}
		tag := "srv-" + Str(srv["id"])
		if !tagExists(tag) {
			if err := addChain(srv, tag); err != nil {
				warnings = append(warnings, fmt.Sprintf("%s: сервер «%s» не запускается в sing-box (%s), использован общий.", Str(a["exe"]), Str(srv["name"]), err.Error()))
				return Tags["proxy"]
			}
		}
		return tag
	}
	type grp struct {
		tag  string
		exes []string
	}
	var byDirect, byZapret []string // zapret — программы, которыми занят Zapret: свой выбор в наборах важнее
	var byVPN, byProxy []*grp
	put := func(list *[]*grp, tag, exe string) {
		for _, g := range *list {
			if g.tag == tag {
				g.exes = append(g.exes, exe)
				return
			}
		}
		*list = append(*list, &grp{tag, []string{exe}})
	}
	for _, a := range in.Apps {
		switch Str(a["mode"]) {
		case "direct":
			if in.Strict && Truthy(a["zapret"]) {
				byZapret = append(byZapret, Str(a["exe"]))
				continue
			}
			byDirect = append(byDirect, Str(a["exe"]))
		case "vpn":
			put(&byVPN, routeTag("app:"+strings.ToLower(OrS(Str(a["of"]), Str(a["exe"]))), tagOfApp(a)), Str(a["exe"])) // все exe одной программы — один ползунок
		case "proxy":
			put(&byProxy, tagOfApp(a), Str(a["exe"]))
		}
	}

	var appRules L
	if len(byDirect) > 0 {
		appRules = append(appRules, Merge(procRegex(byDirect), M{"outbound": Tags["direct"]}))
	}
	for _, g := range byVPN {
		appRules = append(appRules, Merge(procRegex(g.exes), M{"outbound": g.tag}))
	}
	var proxyAll []string
	for _, g := range byProxy {
		appRules = append(appRules, Merge(M{"inbound": L{Tags["socks"], Tags["http"]}}, procRegex(g.exes), M{"outbound": g.tag}))
		proxyAll = append(proxyAll, g.exes...)
	}
	if len(proxyAll) > 0 {
		appRules = append(appRules, Merge(M{"inbound": L{Tags["tun"]}}, procRegex(proxyAll), M{"outbound": Tags["direct"]}))
	}
	if !in.Strict { // порядок приложения — ниже: сайт из набора важнее маршрута программы
		rules, appRules = append(rules, appRules...), nil
	}

	var forcedE []string
	for _, d := range entries(s.ForceDirect["domains"]) {
		if re(`(?i)^(domain|full|regexp|keyword|geosite):`).MatchString(d) {
			forcedE = append(forcedE, d)
		} else {
			forcedE = append(forcedE, "domain:"+d)
		}
	}
	for _, ip := range entries(s.ForceDirect["ips"]) {
		if IsIPEntry(ip) {
			forcedE = append(forcedE, ip)
		}
	}
	if in.Telegram != nil {
		for _, d := range in.Telegram.Domains {
			forcedE = append(forcedE, "domain:"+d)
		}
	}
	toDirect := M{"outbound": Tags["direct"]}
	var zapretCls classified
	var lateIPRules L // правила по адресам для соединений, у которых известен только домен (вход SOCKS/HTTP): после resolve
	if in.Strict {    // строгие блокировки раньше всего: их не обходит ни своя программа, ни исключение
		for _, set := range in.ServiceSets {
			if Str(set["target"]) != "block" {
				continue
			}
			c, no, why := classify(entries(set["match"])), M{"action": "reject"}, WhyBlock+":"+Str(set["id"])
			if who := procMatch(StrList(set["apps"]), StrList(set["paths"]), in.Fake); who != nil {
				rules = append(rules, named(why+"/app", L{Merge(who, no)})...)
			}
			rules = append(rules, named(why+"/site", domainRules(c, no))...)
			lateIPRules = append(lateIPRules, named(why+"/ip", ipRules(c, no))...)
		}
		for i, x := range bounds {
			why := fmt.Sprintf("%s:%d", WhyBind, i)
			rules = append(append(rules, named(why, domainRules(x.c, x.to))...), named(why, ipRules(x.c, x.to))...)
			lateIPRules = append(lateIPRules, named(why, ipRules(x.c, x.to))...)
		}
		// сервисы Zapret идут напрямую целиком (программа, домены, адреса): набор того же сервиса их не перехватывает
		zapretCls = classify(forcedE)
		rules = append(append(rules, named(WhyZapret, domainRules(zapretCls, toDirect))...), named(WhyZapret, ipRules(zapretCls, toDirect))...)
		forcedE = nil
	}

	setTarget := func(t, name string) M {
		if in.Strict {
			return action(t, "Набор «"+name+"»")
		}
		switch t {
		case "block":
			return M{"action": "reject"}
		case "direct":
			return M{"outbound": Tags["direct"]}
		case "proxy":
			return M{"outbound": via}
		}
		srv := byID[t]
		if srv == nil {
			return nil
		}
		if st := Str(serverTags[Str(srv["id"])]); st != "" && in.ServiceVia != "" {
			return M{"outbound": st}
		}
		if Str(srv["id"]) == Str(selected["id"]) {
			return M{"outbound": Tags["proxy"]}
		}
		tag := "srv-" + Str(srv["id"])
		if !tagExists(tag) {
			if err := addChain(srv, tag); err != nil {
				warnings = append(warnings, fmt.Sprintf("Набор: сервер «%s» не запускается (%s), использован общий.", Str(srv["name"]), err.Error()))
				return M{"outbound": Tags["proxy"]}
			}
		}
		return M{"outbound": tag}
	}
	if len(acExes) > 0 { // раньше наборов: у них бывают общие адреса (Cloudflare), и соединение античита ушло бы чужим маршрутом
		rules = append(rules, named(WhyOption+":games", L{Merge(procRegex(acExes), toDirect)})...)
	}
	var setIPRules L
	var directSetCls, blockSetCls []classified
	type setDNS struct {
		c    classified
		tag  string
		who  M
		mine bool
	}
	var setsDNS []setDNS
	var mySetApps, setApps L // программы своих наборов важнее программ каталога
	var countryIP L          // адреса целой страны — не адрес сервиса, маршрут программы они не меняют
	for _, set := range in.ServiceSets {
		to := setTarget(Str(set["target"]), Str(set["name"]))
		if to != nil && to["outbound"] != nil && Str(set["target"]) != "direct" {
			to = M{"outbound": routeTag("set:"+Str(set["id"]), Str(to["outbound"]))}
		}
		if to == nil {
			warnings = append(warnings, fmt.Sprintf("Набор «%s»: сервер не найден, набор пропущен.", Str(set["name"])))
			continue
		}
		c := classify(entries(set["match"]))
		if Str(set["target"]) == "direct" {
			directSetCls = append(directSetCls, c)
		}
		if Str(set["target"]) == "block" {
			blockSetCls = append(blockSetCls, c)
		} else {
			setsDNS = append(setsDNS, setDNS{c, Str(to["outbound"]), procMatch(StrList(set["apps"]), StrList(set["paths"]), in.Fake), Truthy(set["mine"])})
		}
		if in.Strict {
			if Str(set["target"]) == "block" {
				continue // уже стоят первыми
			}
			why := WhySet + ":" + Str(set["id"])
			if who := procMatch(StrList(set["apps"]), StrList(set["paths"]), in.Fake); who != nil {
				if list := named(why+"/app", L{Merge(who, to)}); Truthy(set["mine"]) {
					mySetApps = append(mySetApps, list...)
				} else {
					setApps = append(setApps, list...)
				}
			}
			rules = append(rules, named(why+"/site", domainRules(c, to))...)
			if list := named(why+"/ip", ipRules(c, to)); Str(RuleSets[Str(set["id"])]["group"]) == "countries" {
				countryIP = append(countryIP, list...)
			} else {
				setIPRules = append(setIPRules, list...)
			}
			continue
		}
		// набор — это и сайты (geosite/домены), и программа на ПК: её трафик целиком, даже без домена (голос, игры по UDP)
		if exes := StrList(set["apps"]); len(exes) > 0 {
			rules = append(rules, Merge(procRegex(exes), to))
		}
		rules = append(rules, domainRules(c, to)...)
		setIPRules = append(setIPRules, ipRules(c, to)...)
	}
	setIPRules = append(lateIPRules, setIPRules...)
	if len(setIPRules) > 0 {
		rules = append(rules, named(WhyService, L{M{"action": "resolve", "strategy": ipStrategy}})...)
		rules = append(rules, setIPRules...)
	}
	if in.Strict {
		rules = append(append(rules, named(WhyApp, appRules)...), mySetApps...)
		if len(byZapret) > 0 {
			rules = append(rules, named(WhyZapret, L{Merge(procRegex(byZapret), toDirect)})...)
		}
		rules = append(rules, setApps...)
		if len(countryIP) > 0 {
			if len(setIPRules) == 0 {
				rules = append(rules, named(WhyService, L{M{"action": "resolve", "strategy": ipStrategy}})...)
			}
			rules = append(rules, countryIP...)
		}
	}
	service := len(rules)
	if s.LauncherDirect { // Epic Games, Steam и другие лаунчеры: загрузки идут напрямую, на скорости провайдера
		rules = append(rules, Merge(procRegex(LauncherExes), M{"outbound": Tags["direct"]}))
		forcedE = append(forcedE, LauncherDomains...)
	}
	forcedE = append(forcedE, acDomains...)
	forced := classify(forcedE)
	rules = append(rules, domainRules(forced, M{"outbound": Tags["direct"]})...)
	rules = append(rules, ipRules(forced, M{"outbound": Tags["direct"]})...)
	if s.RemoteDirect {
		rules = append(rules, M{"network": "tcp", "port": L{22, 3389, 5900, 5938, 7070}, "outbound": Tags["direct"]})
		rules = append(rules, Merge(procRegex(RemoteExes), M{"outbound": Tags["direct"]}))
	}
	if s.BypassMesh {
		rules = append(rules, M{"ip_cidr": ToL(MeshDirectIPs), "outbound": Tags["direct"]})
		rules = append(rules, M{"network": "udp", "port": L{41641}, "outbound": Tags["direct"]})
	}
	rules = append(rules[:service:service], named(WhyOption, slices.Clone(rules[service:]))...)

	groups := map[string]M{"block": {"action": "reject"}, "direct": {"outbound": Tags["direct"]}, "proxy": {"outbound": Tags["proxy"]}}
	cls := map[string]classified{}
	for _, g := range []string{"block", "direct", "proxy"} {
		r := Obj(Path(profile, "rules", g))
		cls[g] = classify(append(entries(r["domains"]), entries(r["ips"])...))
	}
	type provider struct {
		id  string
		cls map[string]classified
	}
	var provided []provider
	if in.Strict {
		for _, p := range toMs(profile["provided"]) {
			x := provider{Str(p["id"]), map[string]classified{}}
			for _, g := range []string{"block", "direct", "proxy"} {
				r := Obj(Path(p, "rules", g))
				x.cls[g] = classify(append(entries(r["domains"]), entries(r["ips"])...))
			}
			provided = append(provided, x)
		}
	}
	// «Сайты моей страны — напрямую»: раньше остальных правил, чтобы, например, польский сайт из списков
	// блокировок РКН (ru-blocked) не ушёл на сервер VPN, а открывался напрямую, как и должен в Польше
	home := classify(append(entries(Path(profile, "home", "domains")), entries(Path(profile, "home", "ips"))...))
	isIPBinding := func(r M) bool {
		rs := StrList(r["rule_set"])
		return Truthy(r["ip_cidr"]) || Truthy(r["ip_is_private"]) || (len(rs) > 0 && strings.HasPrefix(rs[0], "geoip-"))
	}
	if in.Strict && s.Mode != "rules" && s.BlockQuic && !Truthy(s.Sniffing["quic"]) && (len(in.ServiceSets) > 0 || len(bounds) > 0) {
		// и в режиме «всё через VPN»: иначе сайты наборов по QUIC уходили бы не своим маршрутом
		rules = append(rules, named(WhyOption+":quic", L{M{"network": "udp", "port": L{443}, "action": "reject"}})...)
	}
	if in.Strict {
		// кнопка VPN выключена: правила профиля «через VPN» не действуют, через VPN идут только маршруты наборов и программ
		if in.RouteSwitch {
			groups["proxy"]["clash_mode"] = "Rule"
		} else if in.MainOff {
			groups["proxy"] = M{"outbound": Tags["direct"]}
		}
	}
	if s.Mode == "rules" {
		// QUIC (UDP 443) без снифинга не показывает домен: YouTube, Google и сайты из списков уходили по IP, мимо правил —
		// то через VPN, то напрямую. Отказ заставляет браузер сразу перейти на TCP/TLS, где домен виден и правила работают.
		if s.BlockQuic && !Truthy(s.Sniffing["quic"]) {
			rules = append(rules, named(WhyOption+":quic", L{M{"network": "udp", "port": L{443}, "action": "reject"}})...)
		}
		for _, r := range bindingRules {
			if !isIPBinding(Obj(r)) {
				rules = append(rules, r)
			}
		}
		order := entries(profile["routeOrder"])
		rules = append(rules, named(WhyProfile+":home", domainRules(home, groups["direct"]))...)
		for _, g := range order {
			if groups[g] != nil {
				rules = append(rules, named(WhyProfile+":"+g, domainRules(cls[g], groups[g]))...)
			}
		}
		var ipPart, ipBind L
		ipPart = append(ipPart, named(WhyProfile+":home", ipRules(home, groups["direct"]))...)
		for _, g := range order {
			if groups[g] != nil {
				ipPart = append(ipPart, named(WhyProfile+":"+g, ipRules(cls[g], groups[g]))...)
			}
		}
		// Профили провайдеров — после своего: что решил человек, чужой список не меняет. Между собой — в том порядке, в котором они стоят
		// в окне, а внутри каждого — как в профиле.
		for _, x := range provided {
			for _, g := range order {
				if groups[g] != nil {
					ipPart = append(ipPart, named(WhyProvider+":"+x.id+"/"+g, domainRules(x.cls[g], groups[g]))...)
				}
			}
			for _, g := range order {
				if groups[g] != nil {
					ipPart = append(ipPart, named(WhyProvider+":"+x.id+"/"+g, ipRules(x.cls[g], groups[g]))...)
				}
			}
		}
		for _, r := range bindingRules {
			if isIPBinding(Obj(r)) {
				ipBind = append(ipBind, r)
			}
		}
		if len(ipPart) > 0 || len(ipBind) > 0 {
			rules = append(rules, named(WhyService, L{M{"action": "resolve", "strategy": ipStrategy}})...)
			rules = append(rules, ipBind...)
			rules = append(rules, ipPart...)
		}
	}
	finalTag := Tags["direct"]
	if s.Mode == "global" || Truthy(profile["globalProxy"]) {
		finalTag = Tags["proxy"]
	}

	dnsServers := L{
		dnsServer(objOr(profile["remoteDns"]), "dns-remote", Tags["proxy"], &warnings),
		dnsServer(objOr(profile["localDns"]), "dns-local", "", &warnings),
		M{"type": "local", "tag": "dns-boot"},
	}
	dnsRules := L{}
	if hosts := objOr(profile["dnsHosts"]); len(hosts) > 0 {
		pre := M{}
		var names L
		for _, k := range sortedKeys(hosts) {
			v := hosts[k]
			if a := Arr(v); a != nil {
				pre[k] = a
			} else {
				pre[k] = L{v}
			}
			names = append(names, k)
		}
		dnsServers = append(dnsServers, M{"type": "hosts", "tag": "dns-hosts", "predefined": pre})
		dnsRules = append(dnsRules, M{"domain": names, "server": "dns-hosts"})
	}
	if uni {
		var hosts []string
		for _, x := range in.Servers {
			hosts = append(hosts, Str(x["address"]))
			if g := Obj(Path(x, "group", "xray")); g != nil {
				var outs []M
				for _, o := range Arr(g["outbounds"]) {
					outs = append(outs, Obj(o))
				}
				hosts = append(hosts, HostsOf(outs)...)
			}
		}
		var keep []string
		for _, h := range uniq(hosts) {
			if h != "" && !isIP(bare(h)) {
				keep = append(keep, h)
			}
		}
		if len(keep) > 0 {
			dnsRules = append(dnsRules, M{"domain": ToL(keep), "server": "dns-local"})
		}
	}
	dnsOwn := len(dnsRules)         // имена из dnsHosts и адреса самих серверов: их спрашивают у местного DNS всегда
	offTags := map[string]bool{}    // маршруты, выключенные ползунком: при выключенном VPN они идут напрямую
	offServers := map[string]bool{} // DNS этих маршрутов
	for _, key := range in.RoutesOff {
		if t := PS(routeSel, key, "tag"); t != "" {
			offTags[t] = true
		}
	}
	// блокировка и в DNS: реклама и трекеры не получают адреса вовсе (NXDOMAIN), как в AdGuard/pi-hole
	dnsBlock := M{"action": "predefined", "rcode": "NXDOMAIN"}
	if in.Strict {
		// у каждого маршрута через VPN свой DNS, который ходит тем же путём: имя не узнаёт чужой сервер, а ответ (узел CDN)
		// подходит стране этого маршрута
		dnsVia := map[string]string{Tags["direct"]: "dns-local", Tags["proxy"]: "dns-remote"}
		dnsTo := func(tag string) M {
			if dnsVia[tag] == "" {
				name := fmt.Sprintf("dns-via-%d", len(dnsVia)-1)
				dnsServers = append(dnsServers, dnsServer(objOr(profile["remoteDns"]), name, tag, &warnings))
				dnsVia[tag] = name
				offServers[name] = offTags[tag]
			}
			return M{"server": dnsVia[tag]}
		}
		for _, x := range bounds {
			if x.to["outbound"] == nil {
				dnsRules = append(dnsRules, domainRules(x.c, dnsBlock)...)
			} else {
				dnsRules = append(dnsRules, domainRules(x.c, dnsTo(Str(x.to["outbound"])))...)
			}
		}
		for _, c := range blockSetCls { // фильтр рекламы действует и для программ со своим маршрутом
			dnsRules = append(dnsRules, domainRules(c, dnsBlock)...)
		}
		dnsRules = append(dnsRules, domainRules(zapretCls, M{"server": "dns-local"})...)
		for _, x := range setsDNS { // имя из набора спрашивается путём набора, какая бы программа ни спросила
			dnsRules = append(dnsRules, domainRules(x.c, dnsTo(x.tag))...)
		}
		// программы, которые спрашивают DNS сами; остальные ходят через службу Windows, для них работают правила по доменам
		if len(byDirect) > 0 {
			dnsRules = append(dnsRules, Merge(procRegex(byDirect), M{"server": "dns-local"}))
		}
		for _, g := range byVPN {
			dnsRules = append(dnsRules, Merge(procRegex(g.exes), dnsTo(g.tag)))
		}
		for _, mine := range []bool{true, false} {
			for _, x := range setsDNS {
				if x.who != nil && x.mine == mine { // программа набора спрашивает DNS сама: имя, которого нет в списках, тоже идёт её путём
					dnsRules = append(dnsRules, Merge(x.who, dnsTo(x.tag)))
				}
			}
			if mine && len(byZapret) > 0 {
				dnsRules = append(dnsRules, Merge(procRegex(byZapret), M{"server": "dns-local"}))
			}
		}
		blockSetCls, directSetCls = nil, nil // уже учтены
		dnsRules = append(dnsRules, domainRules(forced, M{"server": "dns-local"})...)
	}
	if s.Mode == "rules" {
		dnsRules = append(dnsRules, domainRules(cls["block"], dnsBlock)...)
	}
	for _, c := range blockSetCls {
		dnsRules = append(dnsRules, domainRules(c, dnsBlock)...)
	}
	if s.Mode == "rules" {
		dnsRules = append(dnsRules, domainRules(home, M{"server": "dns-local"})...)
		dnsRules = append(dnsRules, domainRules(cls["direct"], M{"server": "dns-local"})...)
		if len(provided) > 0 {
			dnsRules = append(dnsRules, domainRules(cls["proxy"], M{"server": "dns-remote"})...) // своё «через VPN» важнее чужого «напрямую»
			for _, x := range provided {
				dnsRules = append(dnsRules, domainRules(x.cls["block"], dnsBlock)...)
				dnsRules = append(dnsRules, domainRules(x.cls["direct"], M{"server": "dns-local"})...)
			}
		}
	}
	for _, c := range directSetCls {
		dnsRules = append(dnsRules, domainRules(c, M{"server": "dns-local"})...)
	}
	// «Напрямую» принудительно (лаунчеры, удалённый доступ): DNS местный, иначе CDN отдаёт узел рядом с сервером VPN,
	// а не с вами, и загрузка идёт напрямую, но с далёкого узла — медленно
	if !in.Strict {
		dnsRules = append(dnsRules, domainRules(forced, M{"server": "dns-local"})...)
	}
	if s.LauncherDirect {
		dnsRules = append(dnsRules, Merge(procRegex(LauncherExes), M{"server": "dns-local"}))
	}
	if len(acExes) > 0 {
		dnsRules = append(dnsRules, Merge(procRegex(acExes), M{"server": "dns-local"}))
	}
	if Truthy(profile["fakeDns"]) {
		warnings = append(warnings, "FakeDNS в sing-box пока не поддерживается, он отключён. Для FakeDNS выберите ядро Xray.")
	}

	// защита от утечек: выбранные программы, наборы и сайты не идут напрямую. Раньше списка rule_set: у защиты могут быть
	// свои geosite/geoip, и без описания в конфиге ядро не запустится
	guardApps := false
	if g := in.Guard; g != nil && (in.Strict || in.MainOff || in.RouteSwitch) {
		gc := classify(StrList(g["entries"]))
		apps, paths := StrList(g["apps"]), StrList(g["paths"])
		guardApps = len(apps)+len(paths) > 0
		reject, refuse := M{"action": "reject"}, M{"action": "predefined", "rcode": "REFUSED"}
		if in.Strict {
			who := domainRules(gc, M{})
			if guardApps {
				who = append(L{procMatch(apps, paths, nil)}, who...) // чужой файл с известным именем защита тоже не выпустит: лишнего не закроет
			}
			local := func(r M) bool { // домашняя сеть и виртуальные сети — не интернет
				c := StrList(r["ip_cidr"])
				return Truthy(r["ip_is_private"]) || len(c) > 0 && (slices.Equal(c, exclIP) || slices.Equal(c, MeshDirectIPs))
			}
			leak := func(r M) int {
				switch out := Str(r["outbound"]); {
				case out == Tags["tgws"], out == Tags["direct"] && !local(r):
					return leakFull
				case offTags[out]:
					return leakOff
				}
				return leakNo
			}
			dnsLeak := func(r M) int {
				switch srv := Str(r["server"]); {
				case srv == "dns-local":
					return leakFull
				case offServers[srv]:
					return leakOff
				}
				return leakNo
			}
			dnsRules = append(slices.Clone(dnsRules[:dnsOwn]), guardRules(dnsRules[dnsOwn:], who, guardActs(in.RouteSwitch, in.MainOff, M{"server": "dns-remote"}, refuse), dnsLeak)...)
			rules = guardRules(rules, append(slices.Clone(who), ipRules(gc, M{})...), guardActs(in.RouteSwitch, in.MainOff, M{"outbound": Tags["proxy"], "name": WhyGuard}, Merge(reject, M{"name": WhyGuard})), leak)
		} else {
			if in.RouteSwitch {
				reject["clash_mode"], refuse["clash_mode"] = "Routes", "Routes"
			}
			if guardApps {
				rules = append(rules, Merge(procRegex(apps), reject))
			}
			rules = append(append(rules, domainRules(gc, reject)...), ipRules(gc, reject)...)
			dnsRules = append(dnsRules, domainRules(gc, refuse)...)
		}
	}

	var ruleSetDefs L
	var rsOut []M
	for _, r := range ruleSets {
		format := "binary"
		if r.file == VoiceSetFile {
			format = "source"
		}
		ruleSetDefs = append(ruleSetDefs, M{"tag": r.tag, "type": "local", "format": format, "path": filepath.Join(in.RuleSetDir, r.file)})
		rsOut = append(rsOut, M{"tag": r.tag, "kind": r.kind, "name": r.name, "file": r.file})
	}
	level := sbLevels[s.LogLevel]
	if level == "" {
		level = "warn"
	}

	dns := M{"servers": dnsServers, "rules": dnsRules, "final": "dns-remote", "strategy": ipStrategy}
	if in.Strict { // соединение без имени сайта (игры, звонки, свой протокол) узнаётся по адресу, который выдал наш DNS
		dns["reverse_mapping"] = true
	}
	route := M{"rules": rules, "final": finalTag, "auto_detect_interface": true, "default_domain_resolver": "dns-local"}
	if len(ruleSetDefs) > 0 {
		route["rule_set"] = ruleSetDefs
	}
	// find_process нужен и для правил по процессам (в том числе для защиты от утечек):
	// без него sing-box не может сопоставить программу и правило молча не работает.
	if s.API != nil || guardApps || len(mySetApps) > 0 || s.LauncherDirect || len(acExes) > 0 || in.Telegram != nil {
		route["find_process"] = true
	}
	ob := make(L, len(outbounds))
	for i, o := range outbounds {
		ob[i] = o
	}
	config := M{"log": M{"level": level, "timestamp": true}, "dns": dns,
		"inbounds": inbounds, "outbounds": ob, "route": route}
	if len(endpoints) > 0 {
		ep := make(L, len(endpoints))
		for i, e := range endpoints {
			ep[i] = e
		}
		config["endpoints"] = ep
	}
	if s.API != nil {
		ca := M{"external_controller": fmt.Sprintf("127.0.0.1:%s", Str(s.API["port"])), "secret": s.API["secret"]}
		if Truthy(s.API["ui"]) {
			ca["external_ui"] = s.API["ui"]
		}
		config["experimental"] = M{"clash_api": ca}
	}
	if in.BindAddress != "" {
		for _, o := range outbounds {
			if Truthy(o["server"]) {
				o["inet4_bind_address"] = in.BindAddress
			}
		}
	}
	if rsOut == nil {
		rsOut = []M{}
	}
	return &GenResult{Config: Clean(config).(M), Warnings: uniq(warnings), Meta: metaOf(s), RuleSets: rsOut, RouteSel: routeSel, ServerTags: serverTags}, nil
}

// ServersConfig — одни серверы, без правил и входов: ядро отвечает, какие из них запустит. Тег сервера — его id. warnings — серверы,
// которые нельзя записать и в конфиг.
func ServersConfig(servers []M) (cfg M, warnings map[string]string) {
	ids := byIDOf(servers)
	outs, eps := []M{}, []M{}
	warnings = map[string]string{}
	for _, s := range servers {
		id := Str(s["id"])
		var w []string
		o, e, err := sbBuildChain(s, id, ids, &w, true)
		if err != nil {
			warnings[id] = strings.TrimSpace(strings.Join(append(w, err.Error()), " "))
			continue
		}
		outs, eps = append(outs, o...), append(eps, e...)
	}
	outs = append(outs, M{"type": "direct", "tag": "direct"})
	cfg = M{"log": M{"level": "error"}, "dns": M{"servers": L{M{"type": "local", "tag": "dns-local"}}}, "outbounds": anyL(outs),
		"route": M{"final": "direct", "default_domain_resolver": "dns-local"}}
	if len(eps) > 0 {
		cfg["endpoints"] = anyL(eps)
	}
	return Clean(cfg).(M), warnings
}

// ProbeConfig — конфиг для самотеста «Проверить обход»: один и тот же сервер несколько раз, у каждой копии
// свой профиль дробления (nil — без дробления). Без TUN и входящих; соединения идут мимо TUN.
func ProbeConfig(server M, byID map[string]M, names []string, variants map[string]M) (M, []string, error) {
	var outs, eps []M
	var warnings []string
	var tags []string
	for _, name := range names {
		s := Merge(M{}, server)
		delete(s, "unblock")
		if ub := variants[name]; ub != nil {
			s["unblock"] = ub
		}
		o, e, err := sbBuildChain(s, "p-"+name, byID, &warnings, true)
		if err != nil {
			return nil, nil, err
		}
		outs, eps = append(outs, o...), append(eps, e...)
		tags = append(tags, "p-"+name)
	}
	outs = append(outs, M{"type": "direct", "tag": "direct"})
	cfg := M{
		"log":       M{"level": "error"},
		"dns":       M{"servers": L{M{"type": "local", "tag": "local"}}},
		"route":     M{"auto_detect_interface": true, "default_domain_resolver": "local", "final": "direct"},
		"outbounds": anyL(outs),
	}
	if len(eps) > 0 {
		cfg["endpoints"] = anyL(eps)
	}
	return cfg, tags, nil
}

func anyL(ms []M) L {
	out := make(L, len(ms))
	for i, m := range ms {
		out[i] = m
	}
	return out
}
