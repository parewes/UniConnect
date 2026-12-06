package logic

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

var jsonService = map[string]bool{"freedom": true, "blackhole": true, "dns": true, "loopback": true, "direct": true, "block": true, "selector": true, "urltest": true}

func list(v any) L {
	switch x := v.(type) {
	case L:
		return x
	case nil:
		return L{}
	case string:
		if x == "" {
			return L{}
		}
	}
	return L{v}
}
func csv(v any) string {
	var p []string
	for _, e := range list(v) {
		p = append(p, Str(e))
	}
	return strings.Join(p, ",")
}

func xrayStream(ssAny any) M {
	ss := Obj(ssAny)
	if ss == nil {
		ss = M{}
	}
	netRaw := Str(ss["network"])
	net := map[string]string{"raw": "tcp", "splithttp": "xhttp", "h2": "http"}[netRaw]
	if net == "" {
		net = OrS(netRaw, "tcp")
		if ss["network"] == nil {
			net = "tcp"
		}
	}
	tls := objOr(ss["tlsSettings"])
	rl := objOr(ss["realitySettings"])
	x := objOr(Or(ss["xhttpSettings"], ss["splithttpSettings"]))
	if ss["xhttpSettings"] != nil {
		x = objOr(ss["xhttpSettings"])
	}
	ws := objOr(ss["wsSettings"])
	hu := objOr(ss["httpupgradeSettings"])
	pick := M{}
	switch net {
	case "xhttp":
		pick = x
	case "ws":
		pick = ws
	case "httpupgrade":
		pick = hu
	}
	host := OrS(Str(pick["host"]), PS(pick, "headers", "Host"), PS(pick, "headers", "host"))
	out := M{
		"network": net, "security": OrS(Str(ss["security"]), "none"),
		"sni": OrS(Str(tls["serverName"]), Str(rl["serverName"])), "fp": OrS(Str(tls["fingerprint"]), Str(rl["fingerprint"])),
		"alpn": csv(tls["alpn"]), "allowInsecure": Truthy(tls["allowInsecure"]),
		"reality": M{"pbk": OrS(Str(rl["publicKey"]), Str(rl["password"])), "sid": Str(rl["shortId"]), "spx": Str(rl["spiderX"])},
		"path":    Str(pick["path"]), "host": host, "mode": Str(x["mode"]),
		"serviceName": PS(ss, "grpcSettings", "serviceName"), "authority": PS(ss, "grpcSettings", "authority"),
	}
	if net == "xhttp" && Truthy(x["extra"]) {
		out["extra"] = x["extra"]
	}
	if net == "xdrive" {
		out["extra"] = objOr(ss["xdriveSettings"])
	}
	if net == "kcp" || net == "mkcp" {
		k := objOr(ss["kcpSettings"])
		out["seed"] = Str(k["seed"])
		out["headerType"] = PS(k, "header", "type")
	}
	raw := Obj(ss["rawSettings"])
	if raw == nil {
		raw = Obj(ss["tcpSettings"])
	}
	if net == "tcp" && PS(raw, "header", "type") == "http" {
		r := objOr(Path(raw, "header", "request"))
		h := Path(r, "headers", "Host")
		if h == nil {
			h = Path(r, "headers", "host")
		}
		out["headerType"], out["path"], out["host"] = "http", csv(r["path"]), csv(h)
	}
	out["xray"] = ss
	return out
}

func objOr(v any) M {
	if m := Obj(v); m != nil {
		return m
	}
	return M{}
}

func xrayServer(o M) M {
	s := objOr(o["settings"])
	v := Obj(Path(s, "vnext"))
	_ = v
	var vv M
	if a := Arr(s["vnext"]); len(a) > 0 {
		vv = Obj(a[0])
	} else if a := Arr(s["servers"]); len(a) > 0 {
		vv = Obj(a[0])
	} else {
		vv = s
	}
	user := vv
	if a := Arr(vv["users"]); len(a) > 0 {
		user = Obj(a[0])
	}
	base := M{"address": vv["address"], "port": Int(vv["port"])}
	switch Str(o["protocol"]) {
	case "vless":
		var enc any
		if e := Str(user["encryption"]); e != "" && e != "none" {
			enc = e
		}
		return Merge(base, M{"protocol": "vless", "uuid": user["id"], "flow": Str(user["flow"]), "encryption": enc, "stream": xrayStream(o["streamSettings"])})
	case "vmess":
		return Merge(base, M{"protocol": "vmess", "uuid": user["id"], "security": OrS(Str(user["security"]), "auto"), "stream": xrayStream(o["streamSettings"])})
	case "trojan":
		pw := vv["password"]
		if pw == nil {
			pw = user["password"]
		}
		return Merge(base, M{"protocol": "trojan", "password": pw, "stream": xrayStream(o["streamSettings"])})
	case "shadowsocks":
		return Merge(base, M{"protocol": "shadowsocks", "method": vv["method"], "password": vv["password"]})
	case "hysteria", "hysteria2":
		ss := objOr(o["streamSettings"])
		hy := objOr(ss["hysteriaSettings"])
		tls := objOr(ss["tlsSettings"])
		pw := hy["auth"]
		if pw == nil {
			pw = hy["password"]
		}
		if pw == nil {
			pw = s["password"]
		}
		if pw == nil {
			pw = ""
		}
		return Merge(base, M{"protocol": "hysteria2", "password": pw, "sni": Str(tls["serverName"]), "insecure": Truthy(tls["allowInsecure"]),
			"alpn": csv(tls["alpn"]), "obfs": PS(hy, "obfs", "type"), "obfsPassword": PS(hy, "obfs", "password")})
	case "wireguard":
		var p M
		if a := Arr(s["peers"]); len(a) > 0 {
			p = Obj(a[0])
		}
		ep := Str(Path(p, "endpoint"))
		if Path(p, "endpoint") == nil {
			ep = "undefined"
		}
		host, port := ep, ""
		if m := re(`^(.*):(\d+)$`).FindStringSubmatch(ep); m != nil {
			host, port = m[1], m[2]
		}
		addr := list(s["address"])
		if len(addr) == 0 {
			addr = L{"172.16.0.2/32"}
		}
		var reserved any
		if r := Arr(s["reserved"]); len(r) == 3 {
			reserved = r
		}
		return M{"address": host, "port": Int(port), "protocol": "wireguard", "privateKey": s["secretKey"], "publicKey": Path(p, "publicKey"),
			"localAddresses": addr, "reserved": reserved, "mtu": orNum(s["mtu"], 1280)}
	}
	return nil
}

func sbStream(o M) M {
	t := objOr(o["transport"])
	tls := objOr(o["tls"])
	net := map[string]string{"http": "http", "ws": "ws", "grpc": "grpc", "httpupgrade": "httpupgrade"}[Str(t["type"])]
	if net == "" {
		net = "tcp"
	}
	sec := "none"
	if Truthy(Path(tls, "reality", "enabled")) {
		sec = "reality"
	} else if Truthy(tls["enabled"]) {
		sec = "tls"
	}
	hostL := list(t["host"])
	host := PS(t, "headers", "Host")
	if host == "" && len(hostL) > 0 {
		host = Str(hostL[0])
	}
	return M{"network": net, "security": sec, "sni": Str(tls["server_name"]), "fp": PS(tls, "utls", "fingerprint"),
		"alpn": csv(tls["alpn"]), "allowInsecure": Truthy(tls["insecure"]),
		"reality": M{"pbk": PS(tls, "reality", "public_key"), "sid": PS(tls, "reality", "short_id"), "spx": ""},
		"path":    Str(t["path"]), "host": host, "mode": "", "serviceName": Str(t["service_name"])}
}

func sbServer(o M) M {
	base := M{"address": o["server"], "port": Int(o["server_port"])}
	tls := objOr(o["tls"])
	switch Str(o["type"]) {
	case "vless":
		return Merge(base, M{"protocol": "vless", "uuid": o["uuid"], "flow": Str(o["flow"]), "stream": sbStream(o)})
	case "vmess":
		return Merge(base, M{"protocol": "vmess", "uuid": o["uuid"], "security": OrS(Str(o["security"]), "auto"), "stream": sbStream(o)})
	case "trojan":
		return Merge(base, M{"protocol": "trojan", "password": o["password"], "stream": sbStream(o)})
	case "shadowsocks":
		out := Merge(base, M{"protocol": "shadowsocks", "method": o["method"], "password": o["password"]})
		if Truthy(o["plugin"]) {
			out["plugin"] = M{"name": o["plugin"], "opts": Str(Or(o["plugin_opts"], ""))}
		}
		if Truthy(o["_shadowTls"]) {
			out["shadowTls"] = o["_shadowTls"]
		}
		return out
	case "hysteria2":
		pw := o["password"]
		if pw == nil {
			pw = ""
		}
		return Merge(base, M{"protocol": "hysteria2", "password": pw, "sni": Str(tls["server_name"]), "insecure": Truthy(tls["insecure"]),
			"alpn": csv(tls["alpn"]), "obfs": PS(o, "obfs", "type"), "obfsPassword": PS(o, "obfs", "password")})
	case "tuic":
		pw := o["password"]
		if pw == nil {
			pw = ""
		}
		return Merge(base, M{"protocol": "tuic", "uuid": o["uuid"], "password": pw, "sni": Str(tls["server_name"]), "insecure": Truthy(tls["insecure"]),
			"congestion": OrS(Str(o["congestion_control"]), "bbr"), "udpRelayMode": OrS(Str(o["udp_relay_mode"]), "native"), "alpn": OrS(csv(tls["alpn"]), "h3")})
	}
	return nil
}

// XrayRouting — правила маршрутизации из конфига Xray → профиль UniConnect.
func XrayRouting(cfg M) M {
	rules := Arr(Path(cfg, "routing", "rules"))
	if Path(cfg, "routing", "rules") == nil || rules == nil {
		return nil
	}
	outs := Arr(cfg["outbounds"])
	proxyTags, blockTags, directTags := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, oa := range outs {
		o := Obj(oa)
		p, t := Str(o["protocol"]), Str(o["tag"])
		if !jsonService[p] {
			proxyTags[t] = true
		}
		if p == "blackhole" {
			blockTags[t] = true
		}
		if p == "freedom" {
			directTags[t] = true
		}
	}
	type grp struct{ d, i []string }
	out := map[string]*grp{"direct": {}, "proxy": {}, "block": {}}
	catchAll := ""
	for _, ra := range rules {
		r := Obj(ra)
		ot := Str(r["outboundTag"])
		to := ""
		switch {
		case Truthy(r["balancerTag"]) || (r["outboundTag"] != nil && proxyTags[ot]):
			to = "proxy"
		case r["outboundTag"] != nil && blockTags[ot]:
			to = "block"
		case r["outboundTag"] != nil && directTags[ot]:
			to = "direct"
		}
		if to == "" {
			continue
		}
		doms, ips := StrList(list(r["domain"])), StrList(list(r["ip"]))
		if len(doms) == 0 && len(ips) == 0 {
			if !Truthy(r["protocol"]) && !Truthy(r["port"]) && !Truthy(r["inboundTag"]) && !Truthy(r["source"]) && catchAll == "" {
				catchAll = to
			}
			continue
		}
		out[to].d = append(out[to].d, doms...)
		out[to].i = append(out[to].i, ips...)
	}
	res := M{}
	for k, g := range out {
		res[k] = M{"domains": ToL(nz(uniq(g.d))), "ips": ToL(nz(uniq(g.i)))}
	}
	var global bool
	if catchAll != "" {
		global = catchAll == "proxy"
	} else {
		global = len(outs) == 0 || !jsonService[Str(Path(outs[0], "protocol"))]
	}
	return M{"rules": res, "globalProxy": global}
}

func nz(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// XrayGroup — конфиг Xray с балансировщиком → один сервер «авто».
func XrayGroup(cfg M) M {
	var bals []M
	for _, b := range Arr(Path(cfg, "routing", "balancers")) {
		bm := Obj(b)
		if bm != nil && Truthy(bm["tag"]) && len(Arr(bm["selector"])) > 0 {
			bals = append(bals, bm)
		}
	}
	if len(bals) == 0 {
		return nil
	}
	rules := Arr(Path(cfg, "routing", "rules"))
	var catchAll M
	for i := len(rules) - 1; i >= 0; i-- {
		r := Obj(rules[i])
		if Truthy(r["balancerTag"]) && len(list(r["domain"])) == 0 && len(list(r["ip"])) == 0 {
			catchAll = r
			break
		}
	}
	bal := bals[0]
	for _, b := range bals {
		if catchAll != nil && Str(b["tag"]) == Str(catchAll["balancerTag"]) {
			bal = b
			break
		}
	}
	var outs []M
	for _, o := range Arr(cfg["outbounds"]) {
		om := Obj(o)
		if om != nil && Truthy(om["tag"]) && !jsonService[Str(om["protocol"])] {
			outs = append(outs, om)
		}
	}
	sel := StrList(bal["selector"])
	var members []M
	for _, o := range outs {
		for _, p := range sel {
			if strings.HasPrefix(Str(o["tag"]), p) {
				members = append(members, o)
				break
			}
		}
	}
	if len(members) < 2 {
		return nil
	}
	need := map[string]bool{}
	for _, m := range members {
		need[Str(m["tag"])] = true
	}
	for grew := true; grew; {
		grew = false
		for _, o := range outs {
			via := Path(o, "streamSettings", "sockopt", "dialerProxy")
			if via == nil {
				via = Path(o, "proxySettings", "tag")
			}
			vs := Str(via)
			if need[Str(o["tag"])] && via != nil && vs != "" && !need[vs] {
				for _, x := range outs {
					if Str(x["tag"]) == vs {
						need[vs] = true
						grew = true
						break
					}
				}
			}
		}
	}
	obs := Obj(cfg["observatory"])
	if obs == nil {
		obs = Obj(cfg["burstObservatory"])
	}
	probeURL := firstNonNil(Path(obs, "probeURL"), Path(obs, "probeUrl"), Path(obs, "pingConfig", "destination"), "https://www.gstatic.com/generate_204")
	probeInt := firstNonNil(Path(obs, "probeInterval"), Path(obs, "pingConfig", "interval"), "1m")
	var keep L
	for _, o := range outs {
		if need[Str(o["tag"])] {
			keep = append(keep, o)
		}
	}
	strategy := bal["strategy"]
	if strategy == nil {
		strategy = M{"type": "leastPing"}
	}
	var mtags L
	for _, m := range members {
		mtags = append(mtags, m["tag"])
	}
	return M{
		"outbounds":   keep,
		"balancer":    M{"selector": bal["selector"], "strategy": strategy, "fallbackTag": bal["fallbackTag"]},
		"observatory": M{"probeUrl": probeURL, "probeInterval": probeInt},
		"members":     mtags,
	}
}

func firstNonNil(v ...any) any {
	for _, x := range v {
		if x != nil {
			return x
		}
	}
	return nil
}

// LooksLikeJSON — текст начинается с { или [.
func LooksLikeJSON(text string) bool {
	t := strings.TrimSpace(text)
	return strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[")
}

// ParseJSONSubscription — JSON-подписка (конфиги Xray или sing-box).
func ParseJSONSubscription(text string) (*SubResult, error) {
	var data any
	t := strings.TrimPrefix(strings.TrimSpace(text), string(rune(0xFEFF)))
	if err := json.Unmarshal([]byte(t), &data); err != nil {
		return nil, fmt.Errorf("Подписка отдаёт повреждённый JSON: %s", err.Error())
	}
	var configs L
	switch {
	case Arr(data) != nil:
		configs = Arr(data)
	case Arr(Path(data, "configs")) != nil:
		configs = Arr(Path(data, "configs"))
	default:
		configs = L{data}
	}
	res := &SubResult{}
	seen := map[string]bool{}
	for ci, ca := range configs {
		cfg := Obj(ca)
		if cfg == nil {
			res.Skipped++
			continue
		}
		var outs []M
		if a := Arr(cfg["outbounds"]); a != nil {
			for _, o := range a {
				outs = append(outs, Obj(o))
			}
		} else {
			outs = []M{cfg}
		}
		sb := false
		for _, o := range outs {
			if o != nil && Truthy(o["type"]) && !Truthy(o["protocol"]) {
				sb = true
			}
		}
		var proxies []M
		for _, o := range outs {
			if o == nil {
				continue
			}
			k := Str(o["protocol"])
			if sb {
				k = Str(o["type"])
			}
			if !jsonService[k] {
				proxies = append(proxies, o)
			}
		}
		titleV := cfg["remarks"]
		if titleV == nil {
			titleV = cfg["name"]
		}
		title := strings.TrimSpace(Str(titleV))
		var group M
		if !sb {
			group = XrayGroup(cfg)
		}
		if group != nil {
			var first M
			for _, o := range Arr(group["outbounds"]) {
				first = xrayServer(Obj(o))
				if first != nil && Truthy(first["address"]) && Truthy(first["port"]) {
					break
				}
			}
			if first != nil && Truthy(first["address"]) && Truthy(first["port"]) {
				members := map[string]bool{}
				var mlist []string
				for _, m := range Arr(group["members"]) {
					members[Str(m)] = true
					mlist = append(mlist, Str(m))
				}
				var protos []string
				for _, o := range Arr(group["outbounds"]) {
					om := Obj(o)
					if members[Str(om["tag"])] {
						p := Str(om["protocol"])
						if p == "hysteria" {
							p = "hysteria2"
						}
						protos = append(protos, p)
					}
				}
				id := sha8("jsongroup|" + title + "|" + strings.Join(mlist, ",") + "|" + Str(first["address"]))
				for seen[id] {
					id = sha8(id + strconv.Itoa(ci))
				}
				seen[id] = true
				strat := PS(group, "balancer", "strategy", "type")
				if strat == "" {
					strat = "leastPing"
				}
				srv := Merge(M{"id": id, "name": OrS(title, "Авто")}, first, M{"json": true,
					"group": M{"count": len(mlist), "protocols": ToL(uniq(protos)), "strategy": strat, "xray": group}})
				res.Servers = append(res.Servers, srv)
				if res.Routing == nil {
					res.Routing = XrayRouting(cfg)
				}
				continue
			}
		}
		if sb {
			byTag := map[string]M{}
			for _, o := range outs {
				if o != nil && Truthy(o["tag"]) {
					byTag[Str(o["tag"])] = o
				}
			}
			used := map[string]bool{}
			for _, o := range proxies {
				if Str(o["type"]) != "shadowsocks" || !Truthy(o["detour"]) {
					continue
				}
				d := byTag[Str(o["detour"])]
				if d == nil || Str(d["type"]) != "shadowtls" {
					continue
				}
				used[Str(d["tag"])] = true
				o["server"], o["server_port"] = d["server"], d["server_port"]
				delete(o, "detour")
				o["_shadowTls"] = M{"password": Str(d["password"]), "host": PS(d, "tls", "server_name"), "version": orNum(d["version"], 3), "fp": PS(d, "tls", "utls", "fingerprint")}
			}
			var kept []M
			for _, o := range proxies {
				if !used[Str(o["tag"])] && Str(o["type"]) != "shadowtls" {
					kept = append(kept, o)
				}
			}
			proxies = kept
		}
		n := 0
		for _, o := range proxies {
			var s M
			if sb {
				s = sbServer(o)
			} else {
				s = xrayServer(o)
			}
			if s == nil || !Truthy(s["address"]) || !Truthy(s["port"]) {
				res.Skipped++
				continue
			}
			n++
			var label string
			if sb {
				label = OrS(Str(o["tag"]), title, Str(s["address"]))
			} else {
				label = OrS(title, Str(o["tag"]), Str(s["address"]))
			}
			name := label
			if !sb && len(proxies) > 1 {
				name = label + " · " + strconv.Itoa(n)
			}
			key := s["uuid"]
			if key == nil {
				key = s["password"]
			}
			if key == nil {
				key = ""
			}
			id := sha8("json|" + Str(s["protocol"]) + "|" + Str(s["address"]) + "|" + Str(s["port"]) + "|" + Str(key) + "|" + name)
			for seen[id] {
				id = sha8(id + strconv.Itoa(ci))
			}
			seen[id] = true
			res.Servers = append(res.Servers, Merge(M{"id": id, "name": name}, s, M{"json": true}))
		}
		if res.Routing == nil && !sb {
			res.Routing = XrayRouting(cfg)
		}
	}
	return res, nil
}
