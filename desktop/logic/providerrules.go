package logic

import (
	"encoding/json"
	"errors"
	"net"
	"regexp"
	"strings"
)

// Правила провайдеров: многие провайдеры и панели публикуют свои правила маршрутизации — ссылкой
// happ://routing/…, JSON Xray или sing-box, правилами Clash или просто списком доменов. Они не заменяют
// профиль пользователя, а добавляются к нему слоем: direct / proxy / block, как в профиле.

var reRoutingLink = regexp.MustCompile(`(?is)^[a-z0-9+.-]+://routing/(?:add|onadd)/(.+)$`)
var reDomainLike = regexp.MustCompile(`(?i)^(\*\.|\+\.|\.)?([a-z0-9-]+\.)+[a-z0-9-]{2,}$`)

func emptyRules() M {
	return M{"direct": M{"domains": L{}, "ips": L{}}, "proxy": M{"domains": L{}, "ips": L{}}, "block": M{"domains": L{}, "ips": L{}}}
}

type ruleAcc struct {
	m    M
	seen map[string]bool
}

func newAcc() *ruleAcc { return &ruleAcc{m: emptyRules(), seen: map[string]bool{}} }

// add — запись в нужную группу; e уже в синтаксисе профиля (domain:, full:, geosite:, geoip:, CIDR…)
func (a *ruleAcc) add(group, e string) {
	e = NormalizeEntry(e)
	if e == "" || (group != "direct" && group != "proxy" && group != "block") {
		return
	}
	key := group + "|" + strings.ToLower(e)
	if a.seen[key] {
		return
	}
	a.seen[key] = true
	g := Obj(a.m[group])
	k := "domains"
	if IsIPEntry(e) {
		k = "ips"
	}
	g[k] = append(Arr(g[k]), e)
}

func (a *ruleAcc) count() int {
	n := 0
	for _, g := range a.m {
		n += len(Arr(Obj(g)["domains"])) + len(Arr(Obj(g)["ips"]))
	}
	return n
}

// plainEntry — строка списка в синтаксис профиля: домены → domain:, IP/подсети как есть.
func plainEntry(s string) string {
	s = strings.Trim(strings.TrimSpace(s), `"',`)
	if s == "" || strings.HasPrefix(s, "#") || strings.HasPrefix(s, "//") || strings.HasPrefix(s, "!") {
		return ""
	}
	if i := strings.IndexAny(s, " \t"); i > 0 { // «домен  # комментарий»
		s = s[:i]
	}
	low := strings.ToLower(s)
	for _, p := range []string{"domain:", "full:", "geosite:", "geoip:", "regexp:", "keyword:", "ext:"} {
		if strings.HasPrefix(low, p) {
			return s
		}
	}
	if _, _, err := net.ParseCIDR(s); err == nil {
		return s
	}
	if net.ParseIP(s) != nil {
		return s
	}
	if m := reDomainLike.FindStringSubmatch(s); m != nil {
		return "domain:" + strings.TrimLeft(s, "*+.")
	}
	return ""
}

// policy — имя выхода провайдера → direct / proxy / block
func policy(p string) string {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "direct", "bypass", "domestic", "напрямую":
		return "direct"
	case "block", "reject", "reject-drop", "reject-tinygif", "reject-no-drop", "blackhole", "ads", "блок":
		return "block"
	}
	return "proxy"
}

// ParseProviderRules разбирает правила провайдера. def — куда отнести записи без указания (простой список,
// набор правил sing-box, payload Clash): "proxy", "direct" или "block".
func ParseProviderRules(input, def string) (name string, rules M, n int, err error) {
	text := strings.TrimSpace(strings.TrimPrefix(input, "\uFEFF"))
	if text == "" {
		return "", nil, 0, errors.New("Пусто: вставьте ссылку, JSON или список правил.")
	}
	if def == "" {
		def = "proxy"
	}
	acc := newAcc()
	if m := reRoutingLink.FindStringSubmatch(text); m != nil { // happ://routing/add/<base64>, incy://…, v2raytun://…
		text = decodeB64Str(m[1])
	} else if !strings.ContainsAny(text, "{[\n:,") && len(text) > 16 { // просто base64
		if d := decodeB64Str(text); strings.HasPrefix(strings.TrimSpace(d), "{") {
			text = d
		}
	}
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[") {
		var v any
		if json.Unmarshal([]byte(text), &v) != nil {
			return "", nil, 0, errors.New("Похоже на JSON, но он повреждён.")
		}
		name = parseJSONRules(v, def, acc)
	} else {
		name = parseTextRules(text, def, acc)
	}
	if acc.count() == 0 {
		return name, nil, 0, errors.New("Не нашёл ни одного правила: поддерживаются ссылки happ://routing/…, JSON Xray и sing-box, правила Clash и списки доменов и подсетей.")
	}
	return name, acc.m, acc.count(), nil
}

func parseJSONRules(v any, def string, acc *ruleAcc) string {
	switch x := v.(type) {
	case []any: // v2rayN: [{outboundTag, domain, ip}] или несколько профилей
		for _, r := range x {
			parseJSONRules(r, def, acc)
		}
		return ""
	case map[string]any:
		d := M(x)
		// Happ / Incy: DirectSites, ProxySites, BlockSites…
		if d["DirectSites"] != nil || d["ProxySites"] != nil || d["BlockSites"] != nil || d["DirectIp"] != nil || d["ProxyIp"] != nil || d["BlockIp"] != nil {
			for g, keys := range map[string][]string{"direct": {"DirectSites", "DirectIp"}, "proxy": {"ProxySites", "ProxyIp"}, "block": {"BlockSites", "BlockIp"}} {
				for _, k := range keys {
					for _, e := range StrList(d[k]) {
						if pe := plainEntry(e); pe != "" {
							acc.add(g, pe)
						} else {
							acc.add(g, e)
						}
					}
				}
			}
			return Str(d["Name"])
		}
		name := OrS(Str(d["name"]), Str(d["remarks"]), Str(d["Name"]))
		if r := Obj(d["routing"]); r != nil { // полный конфиг Xray
			parseJSONRules(Arr(r["rules"]), def, acc)
			return name
		}
		if r := Obj(d["route"]); r != nil { // полный конфиг sing-box
			parseJSONRules(Arr(r["rules"]), def, acc)
			return name
		}
		if rs := Arr(d["rules"]); rs != nil {
			if d["version"] != nil { // набор правил sing-box (source): действия нет — def
				for _, r := range rs {
					singboxRule(Obj(r), def, acc)
				}
				return name
			}
			parseJSONRules(rs, def, acc)
			return name
		}
		// одно правило Xray или sing-box
		if d["outboundTag"] != nil || d["balancerTag"] != nil || d["domain"] != nil || d["ip"] != nil && d["ip_cidr"] == nil {
			g := def
			if t := Str(d["outboundTag"]); t != "" {
				g = policy(t)
			} else if d["balancerTag"] != nil {
				g = "proxy"
			}
			for _, e := range StrList(d["domain"]) {
				acc.add(g, e)
			}
			for _, e := range StrList(d["ip"]) {
				acc.add(g, e)
			}
			return name
		}
		singboxRule(d, def, acc)
		return name
	}
	return ""
}

func singboxRule(r M, def string, acc *ruleAcc) {
	g := def
	if o := Str(r["outbound"]); o != "" {
		g = policy(o)
	}
	if a := Str(r["action"]); a == "reject" {
		g = "block"
	}
	for _, e := range StrList(r["domain_suffix"]) {
		acc.add(g, "domain:"+strings.TrimLeft(e, "."))
	}
	for _, e := range StrList(r["domain"]) {
		acc.add(g, "full:"+e)
	}
	for _, e := range StrList(r["domain_keyword"]) {
		acc.add(g, "keyword:"+e)
	}
	for _, e := range StrList(r["domain_regex"]) {
		acc.add(g, "regexp:"+e)
	}
	for _, e := range StrList(r["ip_cidr"]) {
		acc.add(g, e)
	}
	for _, e := range StrList(r["rule_set"]) { // geosite-xxx / geoip-xxx
		if m := regexp.MustCompile(`(?i)^(geosite|geoip)-(.+)$`).FindStringSubmatch(e); m != nil {
			acc.add(g, strings.ToLower(m[1])+":"+m[2])
		}
	}
	if sub := Arr(r["rules"]); sub != nil { // логическое правило
		for _, x := range sub {
			child := Obj(x)
			if child["outbound"] == nil && r["outbound"] != nil {
				child = Merge(Copy(child).(M), M{"outbound": r["outbound"]})
			}
			singboxRule(child, g, acc)
		}
	}
}

// parseTextRules — правила Clash (DOMAIN-SUFFIX,x,POLICY), payload rule-provider, простые списки.
func parseTextRules(text, def string, acc *ruleAcc) string {
	name := ""
	inRules := false
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		ln := strings.TrimSpace(raw)
		if ln == "" || strings.HasPrefix(ln, "#") || strings.HasPrefix(ln, "//") {
			continue
		}
		low := strings.ToLower(ln)
		if strings.HasPrefix(low, "name:") && name == "" {
			name = strings.Trim(strings.TrimSpace(ln[5:]), `"'`)
			continue
		}
		if strings.HasSuffix(low, ":") && !strings.HasPrefix(low, "-") { // rules: / payload: / другой раздел YAML
			inRules = low == "rules:" || low == "payload:"
			continue
		}
		ln = strings.TrimSpace(strings.TrimPrefix(ln, "- "))
		ln = strings.Trim(ln, `"'`)
		parts := strings.Split(ln, ",")
		kind := strings.ToUpper(strings.TrimSpace(parts[0]))
		val := ""
		if len(parts) > 1 {
			val = strings.TrimSpace(parts[1])
		}
		g := def
		if len(parts) > 2 {
			g = policy(parts[2])
		}
		switch kind {
		case "DOMAIN-SUFFIX", "HOST-SUFFIX":
			acc.add(g, "domain:"+strings.TrimLeft(val, "."))
		case "DOMAIN", "HOST":
			acc.add(g, "full:"+val)
		case "DOMAIN-KEYWORD", "HOST-KEYWORD":
			acc.add(g, "keyword:"+val)
		case "DOMAIN-REGEX":
			acc.add(g, "regexp:"+val)
		case "GEOSITE":
			acc.add(g, "geosite:"+strings.ToLower(val))
		case "GEOIP":
			acc.add(g, "geoip:"+strings.ToLower(val))
		case "IP-CIDR", "IP-CIDR6", "IP6-CIDR", "IP-ASN":
			if kind != "IP-ASN" {
				acc.add(g, val)
			}
		case "MATCH", "FINAL", "PROCESS-NAME", "PROCESS-PATH", "DST-PORT", "SRC-PORT", "NETWORK", "RULE-SET", "AND", "OR", "NOT", "SUB-RULE":
			// не сайты и не адреса: пропускаем
		default:
			if pe := plainEntry(ln); pe != "" {
				acc.add(def, pe)
			} else if !inRules && len(parts) == 1 {
				continue
			}
		}
	}
	return name
}
