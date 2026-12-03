package logic

import (
	_ "embed"
	"encoding/json"
	"strings"
)

// AppModes: vpn — всё через туннель; proxy — только через системный прокси; direct — мимо VPN; default — правила профиля.
var AppModes = []string{"default", "vpn", "proxy", "direct"}

//go:embed knownapps.json
var knownAppsJSON []byte

// KnownApps — подписи для списка программ.
var KnownApps L

func init() { _ = json.Unmarshal(knownAppsJSON, &KnownApps) }

// LabelFor — подпись известной программы.
func LabelFor(exe string) M {
	for _, k := range KnownApps {
		km := Obj(k)
		for _, e := range StrList(km["exes"]) {
			if strings.EqualFold(e, exe) {
				return M{"label": km["label"], "kind": km["kind"]}
			}
		}
	}
	return nil
}

// ExpandApps — правило на программу раскрывается в семейство процессов и варианты написания.
func ExpandApps(apps []M, running []string) []M {
	actual := map[string]string{}
	for _, r := range running {
		actual[strings.ToLower(r)] = r
	}
	own := map[string]bool{}
	for _, a := range apps {
		own[strings.ToLower(Str(a["exe"]))] = true
	}
	var out []M
	for _, a := range apps {
		exe := Str(a["exe"])
		lower := strings.ToLower(exe)
		var fam []string
		for _, k := range KnownApps {
			exes := StrList(Obj(k)["exes"])
			for _, e := range exes {
				if strings.ToLower(e) == lower {
					fam = exes
					break
				}
			}
			if fam != nil {
				break
			}
		}
		base := re(`(?i)\.exe$`).ReplaceAllString(exe, "")
		names := []string{exe}
		names = append(names, fam...)
		if re(`(?i)\.exe$`).MatchString(exe) && !re(`(?i)-shipping$`).MatchString(base) {
			names = append(names, base+"-Win64-Shipping.exe")
		}
		var filtered []string
		for _, n := range names {
			if strings.ToLower(n) == lower || !own[strings.ToLower(n)] {
				filtered = append(filtered, n)
			}
		}
		seen := map[string]bool{}
		for _, n := range filtered {
			for _, v := range []string{n, strings.ToLower(n), actual[strings.ToLower(n)]} {
				if v != "" && !seen[v] {
					seen[v] = true
					out = append(out, Merge(a, M{"exe": v, "of": exe}))
				}
			}
		}
	}
	return out
}

// AppRules — правила Xray по процессам. tagFor — тег выхода для приложения.
func AppRules(apps []M, tags map[string]string, tagFor func(M) string) L {
	var direct []string
	type grp struct {
		tag  string
		exes []string
	}
	var vpn, proxy []*grp
	add := func(list *[]*grp, tag, exe string) {
		for _, g := range *list {
			if g.tag == tag {
				g.exes = append(g.exes, exe)
				return
			}
		}
		*list = append(*list, &grp{tag, []string{exe}})
	}
	for _, a := range apps {
		switch Str(a["mode"]) {
		case "direct":
			direct = append(direct, Str(a["exe"]))
		case "vpn":
			add(&vpn, tagFor(a), Str(a["exe"]))
		case "proxy":
			add(&proxy, tagFor(a), Str(a["exe"]))
		}
	}
	rules := L{}
	if len(direct) > 0 {
		rules = append(rules, M{"type": "field", "process": ToL(direct), "outboundTag": tags["direct"]})
	}
	for _, g := range vpn {
		rules = append(rules, M{"type": "field", "process": ToL(g.exes), "outboundTag": g.tag})
	}
	var all []string
	for _, g := range proxy {
		rules = append(rules, M{"type": "field", "process": ToL(g.exes), "inboundTag": L{tags["socks"], tags["http"]}, "outboundTag": g.tag})
		all = append(all, g.exes...)
	}
	if len(all) > 0 {
		rules = append(rules, M{"type": "field", "process": ToL(all), "inboundTag": L{tags["tun"]}, "outboundTag": tags["direct"]})
	}
	return rules
}
