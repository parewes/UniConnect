package app

import (
	"net"
	"strings"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// pinServerIPs — подставить в конфиг ядра заранее известные IP серверов вместо доменов.
// Ядру тогда не нужен DNS, чтобы найти сервер: подключение быстрее и не зависит от того, отвечает ли DNS
// в сети пользователя («lookup …: context deadline exceeded»). Домен остаётся там, где он нужен: SNI и Host.
func pinServerIPs(cfg M, resolved map[string][]string) int {
	ipOf := func(host string) string {
		if host == "" || net.ParseIP(strings.Trim(host, "[]")) != nil {
			return ""
		}
		if ips := resolved[host]; len(ips) > 0 {
			return ips[0]
		}
		return ""
	}
	n := 0
	for _, o := range objs(cfg["outbounds"]) {
		switch Str(o["type"]) {
		case "xray":
			for _, x := range objs(o["outbounds"]) {
				n += pinXray(x, ipOf)
			}
		case "clash":
			n += pinClash(Obj(o["proxy"]), ipOf)
		case "direct", "block", "dns", "selector", "urltest":
		default:
			n += pinNative(o, ipOf)
		}
	}
	for _, e := range objs(cfg["endpoints"]) { // WireGuard: у пиров нет SNI, адрес меняем как есть
		for _, p := range objs(e["peers"]) {
			if ip := ipOf(Str(p["address"])); ip != "" {
				p["address"] = ip
				n++
			}
		}
	}
	return n
}

func pinNative(o M, ipOf func(string) string) int {
	host := Str(o["server"])
	ip := ipOf(host)
	if ip == "" {
		return 0
	}
	if tls := Obj(o["tls"]); tls != nil && Truthy(tls["enabled"]) && Str(tls["server_name"]) == "" {
		tls["server_name"] = host
	}
	if tr := Obj(o["transport"]); tr != nil {
		switch Str(tr["type"]) {
		case "ws":
			hd := Obj(tr["headers"])
			if hd == nil {
				hd = M{}
				tr["headers"] = hd
			}
			if Str(hd["Host"]) == "" && Str(hd["host"]) == "" {
				hd["Host"] = host
			}
		case "httpupgrade":
			if Str(tr["host"]) == "" {
				tr["host"] = host
			}
		case "http":
			if len(Arr(tr["host"])) == 0 {
				tr["host"] = L{host}
			}
		}
	}
	o["server"] = ip
	return 1
}

func pinXray(x M, ipOf func(string) string) int {
	st := Obj(x["streamSettings"])
	sec := Str(st["security"])
	n := 0
	fix := func(host string) {
		if sec == "tls" {
			t := Obj(st["tlsSettings"])
			if t == nil {
				t = M{}
				st["tlsSettings"] = t
			}
			if Str(t["serverName"]) == "" {
				t["serverName"] = host
			}
		}
		for _, k := range []string{"wsSettings", "xhttpSettings", "splithttpSettings", "httpupgradeSettings"} {
			if s := Obj(st[k]); s != nil && Str(s["host"]) == "" {
				s["host"] = host
			}
		}
	}
	if sec == "reality" && Str(Obj(st["realitySettings"])["serverName"]) == "" {
		return 0 // без serverName REALITY берёт имя из адреса — не трогаем
	}
	set := Obj(x["settings"])
	for _, key := range []string{"vnext", "servers"} {
		for _, s := range objs(set[key]) {
			host := Str(s["address"])
			if ip := ipOf(host); ip != "" {
				if st != nil {
					fix(host)
				}
				s["address"] = ip
				n++
			}
		}
	}
	return n
}

func pinClash(p M, ipOf func(string) string) int {
	if p == nil {
		return 0
	}
	host := Str(p["server"])
	ip := ipOf(host)
	if ip == "" {
		return 0
	}
	switch Str(p["type"]) {
	case "wireguard", "ss", "ssr", "snell", "socks5", "http":
	default:
		// у TLS-протоколов имя для SNI берётся из адреса, если не задано: задаём явно
		if Str(p["sni"]) == "" && Str(p["servername"]) == "" {
			if _, ok := p["servername"]; ok || Str(p["type"]) == "vless" || Str(p["type"]) == "vmess" {
				p["servername"] = host
			} else {
				p["sni"] = host
			}
		}
		if ws := Obj(p["ws-opts"]); ws != nil {
			hd := Obj(ws["headers"])
			if hd == nil {
				hd = M{}
				ws["headers"] = hd
			}
			if Str(hd["Host"]) == "" {
				hd["Host"] = host
			}
		}
	}
	p["server"] = ip
	return 1
}
