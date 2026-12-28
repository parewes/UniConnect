package logic

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
)

// DNSTypes — виды DNS в профиле.
var DNSTypes = []string{"DoH", "DoT", "DoU", "TCP"}

const (
	GeoIPURL   = "https://raw.githubusercontent.com/runetfreedom/russia-v2ray-rules-dat/release/geoip.dat"
	GeoSiteURL = "https://raw.githubusercontent.com/runetfreedom/russia-v2ray-rules-dat/release/geosite.dat"
)

// OldGeo — старые базы Loyalsoldier (без ru-blocked).
var OldGeo = regexp.MustCompile(`Loyalsoldier/v2ray-rules-dat`)

func emptyGroup() M { return M{"domains": L{}, "ips": L{}} }

// DefaultProfile — профиль маршрутизации по умолчанию.
func DefaultProfile() M {
	return M{
		"name": "Default", "globalProxy": true, "routeOrder": L{"block", "direct", "proxy"}, "domainStrategy": "AsIs", "fakeDns": false,
		"remoteDns":      M{"type": "DoH", "address": "https://1.1.1.1/dns-query"},
		"localDns":       M{"type": "DoU", "address": "77.88.8.8"},
		"dnsHosts":       M{},
		"rules":          M{"direct": emptyGroup(), "proxy": emptyGroup(), "block": emptyGroup()},
		"serverBindings": L{},
		"excludedRoutes": L{"100.64.0.0/10", "172.16.0.0/12", "192.168.0.0/16", "224.0.0.0/4", "255.255.255.255"},
		"geo":            M{"geoipUrl": GeoIPURL, "geositeUrl": GeoSiteURL, "updateIntervalHours": 12},
	}
}

var reGeo = regexp.MustCompile(`(?i)^geo(ip|site):`)

// NormalizeEntry — geoip:RU → geoip:ru.
func NormalizeEntry(raw string) string {
	e := strings.TrimSpace(raw)
	if reGeo.MatchString(e) {
		i := strings.Index(e, ":")
		return strings.ToLower(e[:i]) + ":" + strings.ToLower(e[i+1:])
	}
	return e
}

var reIPEntry = regexp.MustCompile(`(?i)^[0-9a-f:.]+(/\d{1,3})?$`)
var reGeoIP = regexp.MustCompile(`(?i)^geoip:`)

// IsIPEntry — запись — адрес/подсеть или geoip.
func IsIPEntry(e string) bool {
	if reGeoIP.MatchString(e) {
		return true
	}
	if !reIPEntry.MatchString(e) {
		return false
	}
	_, ok := parseIPEntry(e) // «fb.cc» и «10.0.0» состоят из тех же символов, но адресами не являются
	return ok
}

func toBool(v any) bool { return v == true || strings.ToLower(Str(v)) == "true" }

func pickDNS(typ any, addresses any, fbDomain, fbIP any) M {
	t := Str(typ)
	ok := false
	for _, x := range DNSTypes {
		if x == t {
			ok = true
		}
	}
	if !ok {
		t = "DoU"
	}
	addr := Path(addresses, t)
	if !Truthy(addr) {
		if t == "DoH" {
			addr = fbDomain
		} else {
			addr = fbIP
		}
	}
	return M{"type": t, "address": strings.TrimSpace(Str(addr))}
}

func decodeB64Str(s string) string { return string(B64(strings.TrimSpace(s))) }

// ImportIncyRouting — incy://routing/add/… → профиль.
func ImportIncyRouting(input string) (M, error) {
	text := strings.TrimSpace(input)
	if m := regexp.MustCompile(`(?s)^incy://routing/(?:add|onadd)/(.+)$`).FindStringSubmatch(text); m != nil {
		text = decodeB64Str(m[1])
	} else if !strings.HasPrefix(text, "{") {
		text = decodeB64Str(text)
	}
	var d M
	if err := json.Unmarshal([]byte(text), &d); err != nil {
		return nil, err
	}
	p := DefaultProfile()
	p["name"] = OrS(Str(d["Name"]), "Imported")
	if d["GlobalProxy"] == nil {
		p["globalProxy"] = true
	} else {
		p["globalProxy"] = toBool(d["GlobalProxy"])
	}
	p["routeOrder"] = ToL(strings.Split(OrS(Str(d["RouteOrder"]), "block-direct-proxy"), "-"))
	p["domainStrategy"] = OrS(Str(d["DomainStrategy"]), "AsIs")
	p["fakeDns"] = toBool(d["FakeDNS"])
	p["remoteDns"] = pickDNS(d["RemoteDNSType"], d["remoteDnsAddresses"], d["RemoteDNSDomain"], d["RemoteDNSIP"])
	p["localDns"] = pickDNS(d["DomesticDNSType"], d["domesticDnsAddresses"], d["DomesticDNSDomain"], d["DomesticDNSIP"])
	if h := Obj(d["DnsHosts"]); h != nil {
		p["dnsHosts"] = h
	}
	sites := func(a any) L {
		out := L{}
		for _, x := range StrList(a) {
			out = append(out, NormalizeEntry(x))
		}
		return out
	}
	p["rules"] = M{
		"direct": M{"domains": sites(d["DirectSites"]), "ips": sites(d["DirectIp"])},
		"proxy":  M{"domains": sites(d["ProxySites"]), "ips": sites(d["ProxyIp"])},
		"block":  M{"domains": sites(d["BlockSites"]), "ips": sites(d["BlockIp"])},
	}
	geo := Obj(p["geo"])
	p["geo"] = M{"geoipUrl": Or(d["Geoipurl"], geo["geoipUrl"]), "geositeUrl": Or(d["Geositeurl"], geo["geositeUrl"]), "updateIntervalHours": Or(d["geoUpdateIntervalHours"], 12)}
	return p, nil
}

// NormalizeProfile — профиль из файла или сохранённых: дополняем поля, чистим записи.
func NormalizeProfile(raw M) (M, error) {
	if raw == nil {
		return nil, errors.New("Профиль повреждён")
	}
	base := DefaultProfile()
	lines := func(a any) L {
		var out []string
		for _, x := range StrList(a) {
			if e := NormalizeEntry(x); e != "" {
				out = append(out, e)
			}
		}
		return ToL(nz(uniq(out)))
	}
	group := func(g string) M {
		return M{"domains": lines(Path(raw, "rules", g, "domains")), "ips": lines(Path(raw, "rules", g, "ips"))}
	}
	order := base["routeOrder"]
	if ro := StrList(raw["routeOrder"]); len(ro) == 3 {
		has := map[string]bool{}
		for _, x := range ro {
			has[x] = true
		}
		if has["block"] && has["direct"] && has["proxy"] {
			order = ToL(ro)
		}
	}
	ds := Str(raw["domainStrategy"])
	if ds != "AsIs" && ds != "IPIfNonMatch" && ds != "IPOnDemand" {
		ds = Str(base["domainStrategy"])
	}
	name := "Без названия"
	if raw["name"] != nil {
		name = Str(raw["name"])
	}
	if r := []rune(name); len(r) > 60 {
		name = string(r[:60])
	}
	hosts := Obj(raw["dnsHosts"])
	if hosts == nil {
		hosts = M{}
	}
	binds := L{}
	for _, b := range Arr(raw["serverBindings"]) {
		bm := Obj(b)
		m := lines(Path(bm, "match"))
		srv := Str(Path(bm, "server"))
		if len(m) > 0 && srv != "" {
			binds = append(binds, M{"match": m, "server": srv})
		}
	}
	excl := base["excludedRoutes"]
	if raw["excludedRoutes"] != nil && Arr(raw["excludedRoutes"]) != nil {
		excl = lines(raw["excludedRoutes"])
	}
	return Merge(base, M{
		"name": name, "globalProxy": raw["globalProxy"] != false, "routeOrder": order, "domainStrategy": ds, "fakeDns": Truthy(raw["fakeDns"]),
		"remoteDns": Merge(Obj(base["remoteDns"]), objOr(raw["remoteDns"])), "localDns": Merge(Obj(base["localDns"]), objOr(raw["localDns"])),
		"dnsHosts": hosts, "rules": M{"direct": group("direct"), "proxy": group("proxy"), "block": group("block")},
		"serverBindings": binds, "excludedRoutes": excl, "geo": Merge(Obj(base["geo"]), objOr(raw["geo"])),
		"home": normHome(raw["home"], lines),
	}), nil
}

// CountrySites — местные сервисы страны вне её доменной зоны (CDN, банки, магазины, медиа).
// Готовые гео-списки есть только для России; для остальных стран — этот список плюс зона и geoip.
// Для России здесь CDN и сервисы, которые должны идти напрямую даже с профилем «всё через VPN».
var CountrySites = map[string][]string{
	"ru": {"yandex.net", "yandex.com", "yastatic.net", "yandex.cloud", "yandexcloud.net", "ya.cc", "turbopages.org", "yandex.by", "yandex.kz", "yandex.uz",
		"vk.com", "vk.me", "vk.cc", "vk.link", "vkuser.net", "vkuseraudio.net", "vkuservideo.net", "vk-cdn.net", "userapi.com", "mycdn.me", "ok.me", "mradx.net",
		"mail.ru", "my.com", "ozonusercontent.com", "avito.st", "wbstatic.net", "wbbasket.ru", "sberbank.com", "tbank-online.com", "cdnvideo.net", "ngenix.net",
		"selcdn.net", "2gis.com", "okko.tv", "ivi.tv", "1tv.com", "tass.com", "habr.com"},
	"pl": {"allegroimg.com", "allegrostatic.com", "olxcdn.com", "ocdn.eu", "tvp.info", "ipla.tv", "blik.com", "inpost.eu", "empik.com"},
	"ua": {"ukr.net", "unian.net", "liga.net", "obozrevatel.com", "korrespondent.net", "ria.com", "olxcdn.com", "megogo.net"},
	"kz": {"olxcdn.com"},
	"de": {"n26.com", "deutschebahn.com", "db.com", "commerzbank.com", "gmx.net", "gmx.com", "telekom.com"},
	"fi": {"verkkokauppa.com", "nordea.com", "finnair.com"},
	"lt": {"swedbank.com"},
	"lv": {"swedbank.com", "airbaltic.com"},
	"ee": {"swedbank.com"},
	"tr": {"trendyol.com", "dsmcdn.com", "hepsiburada.com", "hepsiburada.net", "sahibinden.com", "shbdn.com", "n11.com", "yemeksepeti.com", "getir.com",
		"turkishairlines.com", "exxen.com", "blutv.com", "puhutv.com", "akbank.com"},
}

func withSites(cc string, base ...any) L {
	out := L(base)
	for _, d := range CountrySites[cc] {
		out = append(out, "domain:"+d)
	}
	return out
}

// HomeCountries — «Сайты моей страны — напрямую»: зона сайтов, местные сервисы и IP страны по гео-базе.
var HomeCountries = []M{
	{"cc": "pl", "name": "Польша", "flag": "🇵🇱", "domains": withSites("pl", "domain:pl"), "ips": L{"geoip:pl"}},
	{"cc": "ru", "name": "Россия", "flag": "🇷🇺", "domains": withSites("ru", "domain:ru", "domain:su", "domain:xn--p1ai", "geosite:category-ru"), "ips": L{"geoip:ru"}},
	{"cc": "ua", "name": "Украина", "flag": "🇺🇦", "domains": withSites("ua", "domain:ua"), "ips": L{"geoip:ua"}},
	{"cc": "by", "name": "Беларусь", "flag": "🇧🇾", "domains": withSites("by", "domain:by"), "ips": L{"geoip:by"}},
	{"cc": "kz", "name": "Казахстан", "flag": "🇰🇿", "domains": withSites("kz", "domain:kz"), "ips": L{"geoip:kz"}},
	{"cc": "de", "name": "Германия", "flag": "🇩🇪", "domains": withSites("de", "domain:de"), "ips": L{"geoip:de"}},
	{"cc": "fi", "name": "Финляндия", "flag": "🇫🇮", "domains": withSites("fi", "domain:fi"), "ips": L{"geoip:fi"}},
	{"cc": "lt", "name": "Литва", "flag": "🇱🇹", "domains": withSites("lt", "domain:lt"), "ips": L{"geoip:lt"}},
	{"cc": "lv", "name": "Латвия", "flag": "🇱🇻", "domains": withSites("lv", "domain:lv"), "ips": L{"geoip:lv"}},
	{"cc": "ee", "name": "Эстония", "flag": "🇪🇪", "domains": withSites("ee", "domain:ee"), "ips": L{"geoip:ee"}},
	{"cc": "cz", "name": "Чехия", "flag": "🇨🇿", "domains": withSites("cz", "domain:cz"), "ips": L{"geoip:cz"}},
	{"cc": "ge", "name": "Грузия", "flag": "🇬🇪", "domains": withSites("ge", "domain:ge"), "ips": L{"geoip:ge"}},
	{"cc": "am", "name": "Армения", "flag": "🇦🇲", "domains": withSites("am", "domain:am"), "ips": L{"geoip:am"}},
	{"cc": "tr", "name": "Турция", "flag": "🇹🇷", "domains": withSites("tr", "domain:tr"), "ips": L{"geoip:tr"}},
}

func HomeCountry(cc string) M {
	for _, c := range HomeCountries {
		if c["cc"] == cc {
			return c
		}
	}
	return nil
}

func normHome(v any, lines func(any) L) any {
	m := Obj(v)
	c := HomeCountry(Str(m["cc"]))
	if c == nil {
		return nil
	}
	return M{"cc": c["cc"], "domains": lines(m["domains"]), "ips": lines(m["ips"])}
}
