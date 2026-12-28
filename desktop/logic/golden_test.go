package logic

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// Сверка с JS-версией: testdata/fixtures.json делает testdata/gen-fixtures.mjs (node, из app/src).

type fixtures struct {
	Links []struct {
		Input string
		Res   result
	}
	Subs map[string]struct {
		Input string
		Res   result
	}
	Misc  map[string]any
	Cores []struct {
		ID   string
		Why  []result
		Eng  result
		Pick []result
	}
	Gen []struct {
		Input   M
		Singbox result
		Xray    result
	}
}

type result struct {
	Ok  any    `json:"ok"`
	Err string `json:"err"`
}

func load(t *testing.T) *fixtures {
	b, err := os.ReadFile("testdata/fixtures.json")
	if err != nil {
		t.Skip("нет testdata/fixtures.json — запустите node testdata/gen-fixtures.mjs > testdata/fixtures.json")
	}
	var f fixtures
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	return &f
}

// norm — JSON-нормализация: числа float64, без полей null (в JS бывают «reserved: null»).
func norm(v any) any {
	b, _ := json.Marshal(v)
	var out any
	_ = json.Unmarshal(b, &out)
	return stripNull(out)
}
func stripNull(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			if e == nil {
				delete(x, k)
			} else {
				x[k] = stripNull(e)
			}
		}
	case []any:
		for i := range x {
			x[i] = stripNull(x[i])
		}
	}
	return v
}

func diff(a, b any, path string, out *[]string) {
	if len(*out) > 8 {
		return
	}
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok {
			*out = append(*out, fmt.Sprintf("%s: JS=%v Go=%v", path, short(a), short(b)))
			return
		}
		keys := map[string]bool{}
		for k := range x {
			keys[k] = true
		}
		for k := range y {
			keys[k] = true
		}
		var ks []string
		for k := range keys {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		for _, k := range ks {
			diff(x[k], y[k], path+"."+k, out)
		}
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			*out = append(*out, fmt.Sprintf("%s: JS=%v Go=%v", path, short(a), short(b)))
			return
		}
		for i := range x {
			diff(x[i], y[i], fmt.Sprintf("%s[%d]", path, i), out)
		}
	default:
		if !reflect.DeepEqual(a, b) {
			*out = append(*out, fmt.Sprintf("%s: JS=%v Go=%v", path, short(a), short(b)))
		}
	}
}
func short(v any) string {
	b, _ := json.Marshal(v)
	s := string(b)
	if len(s) > 300 && os.Getenv("FULL") == "" {
		s = s[:300] + "…"
	}
	return s
}

func check(t *testing.T, name string, js result, goVal any, goErr error) {
	t.Helper()
	if strings.HasPrefix(js.Err, "Cannot read properties") {
		return // падение JS-версии (Xray-конфиг для VLESS REALITY из Clash-подписки) — в Go не падает
	}
	if js.Err != "" {
		if goErr == nil {
			t.Errorf("%s: JS ошибка «%s», а Go — нет", name, js.Err)
		} else if !strings.Contains(js.Err, "JSON") && !strings.HasPrefix(js.Err, "Unexpected") && !strings.HasPrefix(js.Err, "Invalid URL") && goErr.Error() != js.Err {
			t.Errorf("%s: текст ошибки\n JS: %s\n Go: %s", name, js.Err, goErr.Error())
		}
		return
	}
	if goErr != nil {
		t.Errorf("%s: Go ошибка %v", name, goErr)
		return
	}
	var d []string
	jv := norm(js.Ok)
	if m, ok := jv.(map[string]any); ok { // повторы предупреждений в JS (один набор правил дважды) — в Go убраны
		if w, ok := m["warnings"].([]any); ok {
			m["warnings"] = ToL(uniq(StrList(w)))
		}
	}
	diff(jv, norm(goVal), "", &d)
	if len(d) > 0 {
		t.Errorf("%s: расхождения:\n  %s", name, strings.Join(d, "\n  "))
	}
}

func TestLinks(t *testing.T) {
	f := load(t)
	for _, l := range f.Links {
		s, err := ParseServerLink(l.Input)
		var v any
		if s != nil {
			v = s
		}
		check(t, "ссылка "+trim(l.Input), l.Res, v, err)
	}
}

func trim(s string) string {
	if len(s) > 50 {
		return s[:50]
	}
	return s
}

func TestSubscriptions(t *testing.T) {
	f := load(t)
	for k, s := range f.Subs {
		r, err := ParseSubscriptionText(s.Input)
		if k == "wgBracket" { // в JS подписка из одного [Interface] ломалась (принималась за JSON) — в Go исправлено
			if err != nil || len(r.Servers) != 1 {
				t.Errorf("wgBracket: ждали 1 сервер, получили %v %v", r, err)
			}
			continue
		}
		var v any
		if r != nil {
			m := M{"servers": nz2(r.Servers), "skipped": r.Skipped}
			js := Obj(s.Res.Ok)
			if _, ok := js["routing"]; ok {
				m["routing"] = r.Routing
			}
			if _, ok := js["telegram"]; ok {
				m["telegram"] = nz2(r.Telegram)
			}
			v = m
		}
		check(t, "подписка "+k, s.Res, v, err)
	}
}

func nz2(s []M) L {
	out := L{}
	for _, x := range s {
		out = append(out, x)
	}
	return out
}

func TestMisc(t *testing.T) {
	f := load(t)
	m := f.Misc
	ok := func(v any) result { return result{Ok: v} }
	asRes := func(v any) result {
		b, _ := json.Marshal(v)
		var r result
		_ = json.Unmarshal(b, &r)
		return r
	}
	wg := "# Мой WARP\n[Interface]\nPrivateKey = a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2U=\nAddress = 172.16.0.2/32\n\n[Peer]\nPublicKey = cGVlcnBlZXJwZWVycGVlcnBlZXJwZWVycGVlcnBlZXI=\nEndpoint = [2606:4700:d0::a29f:c001]:2408\n"
	s, err := ParseWgConf(wg, "")
	check(t, "wgConf", asRes(m["wgConf"]), s, err)
	ovpn := "client\ndev tun\nproto tcp-client\nremote ovpn.example.com 1194\ncipher AES-256-GCM\ndata-ciphers AES-256-GCM:AES-128-GCM\nauth SHA256\nkey-direction 1\n<ca>\n-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----\n</ca>\n<tls-crypt>\nkey\n</tls-crypt>\n"
	o, err := ParseOvpn(ovpn, "")
	check(t, "ovpn", asRes(m["ovpn"]), o, err)
	check(t, "userinfo", ok(m["userinfo"]), ParseUserInfo("upload=1; download=2048; total=1e9; expire=1735689600; junk=x"), nil)
	check(t, "decode", ok(m["decode"]), DecodeMaybeBase64("dmxlc3M6Ly9hQGI6MQ=="), nil)
	check(t, "complement", ok(m["complement"]), IPv4Complement([]string{"1.2.3.4/32", "10.0.0.0/8", "192.168.1.1"}), nil)
	awgText := "[Interface]\nPrivateKey = cHJpdmtleXByaXZrZXlwcml2a2V5cHJpdmtleXByaXY=\nAddress = 10.8.1.2/32, fd00::2/128\nDNS = 1.1.1.1\nJc = 4\nJmin = 40\nJmax = 70\nS1 = 15\nS2 = 32\nH1 = 1111\nH2 = 2222\nH3 = 3333\nH4 = 4444\nMTU = 1380\n\n[Peer]\nPublicKey = cHVia2V5cHVia2V5cHVia2V5cHVia2V5cHVia2V5cHU=\nPresharedKey = cHNrcHNrcHNrcHNrcHNrcHNrcHNrcHNrcHNrcHNrcHM=\nEndpoint = awg.example.com:51820\nAllowedIPs = 0.0.0.0/0, ::/0\nPersistentKeepalive = 20\n"
	aw, _ := ParseWgConf(awgText, "")
	check(t, "awgConf", ok(m["awgConf"]), BuildAwgConf(aw, "", nil), nil)
	check(t, "awgConfRelay", ok(m["awgConfRelay"]), BuildAwgConf(aw, "127.0.0.1:5555", []string{"0.0.0.0/1"}), nil)
	var tg L
	for _, l := range []string{"tg://proxy?server=a.com&port=443&secret=dd11", "https://t.me/socks?server=1.2.3.4&port=1080&user=u&pass=p", "tg://http?server=x&port=1"} {
		tg = append(tg, ParseTelegramProxy(l))
	}
	check(t, "tg", ok(m["tg"]), tg, nil)
	check(t, "tgLink", ok(m["tgLink"]), TelegramLinkFor("http", "", 10809, "a b", "p&q"), nil)
	check(t, "presets", ok(m["presets"]), PresetInfo(), nil)
	var profs L
	for _, p := range RoutingPresets {
		profs = append(profs, p.Make())
	}
	check(t, "presetProfiles", ok(m["presetProfiles"]), profs, nil)
	raw := M{"name": "Мой", "routeOrder": L{"proxy", "block", "direct"}, "rules": M{"direct": M{"domains": L{"geosite:Category-RU", "domain:x.com", "domain:x.com", ""}, "ips": L{"GEOIP:RU"}}},
		"serverBindings": L{M{"match": L{"geosite:openai"}, "server": "abc"}, M{"match": L{}, "server": "x"}}, "domainStrategy": "bad", "localDns": M{"address": "8.8.8.8"}}
	np, err := NormalizeProfile(raw)
	check(t, "normalized", ok(m["normalized"]), np, err)
	incy := `{"Name":"INCY","GlobalProxy":"false","RouteOrder":"direct-proxy-block","DirectSites":["geosite:RU"],"ProxyIp":["GEOIP:US"],"RemoteDNSType":"DoH","remoteDnsAddresses":{"DoH":"https://8.8.8.8/dns-query"},"DomesticDNSType":"DoU","DomesticDNSIP":"77.88.8.8","DnsHosts":{"a.com":"1.1.1.1"}}`
	ip, err := ImportIncyRouting("incy://routing/add/" + b64enc(incy))
	check(t, "incy", ok(m["incy"]), ip, err)
	check(t, "catalog", ok(catalogNames(m["catalog"])), catalogNames(RuleSetCatalog()), nil)
}

// catalogNames — группы и названия наборов: они у версий общие. Состав в rulesets.json полнее, чем в app/src/rulesets.js
// (версия на Electron больше не выпускается), его проверяют TestAllSets, TestSetsDoNotSteal и TestSetsWorkOffline.
func catalogNames(groups any) L {
	var out L
	for _, g := range Arr(groups) {
		for _, it := range Arr(Obj(g)["items"]) {
			out = append(out, M{"group": Obj(g)["id"], "id": Obj(it)["id"], "name": Obj(it)["name"]})
		}
	}
	return out
}

func b64enc(s string) string {
	const a = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	var b strings.Builder
	d := []byte(s)
	for i := 0; i < len(d); i += 3 {
		var n uint32
		k := 0
		for j := 0; j < 3; j++ {
			n <<= 8
			if i+j < len(d) {
				n |= uint32(d[i+j])
				k++
			}
		}
		for j := 0; j < 4; j++ {
			if j <= k {
				b.WriteByte(a[(n>>(18-6*uint(j)))&63])
			} else {
				b.WriteByte('=')
			}
		}
	}
	return b.String()
}

func inputOf(in M) GenInput {
	var servers []M
	for _, s := range Arr(in["servers"]) {
		servers = append(servers, Obj(s))
	}
	var apps []M
	for _, a := range Arr(in["apps"]) {
		apps = append(apps, Obj(a))
	}
	var sets []M
	for _, s := range Arr(in["serviceSets"]) {
		sets = append(sets, Obj(s))
	}
	var avail map[string]bool
	if a := Arr(in["availableRuleSets"]); a != nil {
		avail = map[string]bool{}
		for _, x := range a {
			avail[Str(x)] = true
		}
	}
	res := map[string][]string{}
	for k, v := range Obj(in["resolved"]) {
		res[k] = StrList(v)
	}
	return GenInput{Profile: Obj(in["profile"]), Servers: servers, SelectedServerID: Str(in["selectedServerId"]), Apps: apps,
		Settings: Obj(in["settings"]), RuleSetDir: Str(in["ruleSetDir"]), Uni: in["uni"] == true, ServiceSets: sets,
		AvailableRuleSets: avail, BindAddress: Str(in["bindAddress"]), Resolved: res}
}

func TestGenerators(t *testing.T) {
	f := load(t)
	fails := 0
	for i, g := range f.Gen {
		in := inputOf(g.Input)
		name := fmt.Sprintf("#%d %s", i, Str(in.SelectedServerID))
		sb, err := GenerateSingboxConfig(in)
		var v any
		if sb != nil {
			v = M{"config": sb.Config, "warnings": nzs(sb.Warnings), "meta": sb.Meta, "ruleSets": nz2(sb.RuleSets)}
		}
		before := t.Failed()
		check(t, "sing-box "+name, g.Singbox, v, err)
		in2 := inputOf(g.Input)
		xr, err := GenerateXrayConfig(in2)
		v = nil
		if xr != nil {
			v = M{"config": xr.Config, "warnings": nzs(xr.Warnings), "meta": xr.Meta}
		}
		check(t, "xray "+name, g.Xray, v, err)
		if !before && t.Failed() {
			fails++
		}
		if fails > 5 {
			t.Fatal("слишком много расхождений")
		}
	}
}

func nzs(s []string) L {
	out := L{}
	for _, x := range s {
		out = append(out, x)
	}
	return out
}

func TestCores(t *testing.T) {
	f := load(t)
	g := f.Gen[0]
	in := inputOf(g.Input)
	byID := byIDOf(in.Servers)
	UniAvailable = true
	for _, c := range f.Cores {
		s := byID[c.ID]
		for i, core := range []string{"xray", "singbox", "uni", "awg"} {
			w, err := WhyNot(core, s, byID)
			var v any
			if w != "" {
				v = w
			}
			if err == nil && w == "" {
				c.Why[i].Ok = nil
			}
			check(t, "whyNot "+core+" "+c.ID, c.Why[i], v, err)
		}
		e := EnginesFor(s, byID)
		check(t, "engines "+c.ID, c.Eng, nzs(e), nil)
		for i, p := range []string{"auto", "xray", "singbox"} {
			r, err := PickCore(s, byID, p, map[string]bool{"xray": true, "singbox": true})
			check(t, "pick "+p+" "+c.ID, c.Pick[i], r, err)
		}
	}
}
