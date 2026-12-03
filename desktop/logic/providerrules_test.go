package logic

import (
	"encoding/base64"
	"strings"
	"testing"
)

func cnt(r M, g, k string) int { return len(Arr(Obj(r[g])[k])) }

func TestProviderRules(t *testing.T) {
	happ := `{"Name":"Мой провайдер","DirectSites":["geosite:category-ru","yandex.ru"],"ProxySites":["geosite:youtube"],"BlockSites":["geosite:category-ads-all"],"DirectIp":["geoip:ru","10.0.0.0/8"]}`
	link := "happ://routing/add/" + base64.StdEncoding.EncodeToString([]byte(happ))
	name, r, n, err := ParseProviderRules(link, "")
	if err != nil || name != "Мой провайдер" || n != 6 || cnt(r, "direct", "ips") != 2 || cnt(r, "block", "domains") != 1 {
		t.Fatalf("happ: %v %v %d %v", name, r, n, err)
	}
	if !strings.Contains(strings.Join(StrList(Obj(r["direct"])["domains"]), " "), "domain:yandex.ru") {
		t.Fatalf("plain domain must become domain:: %v", r["direct"])
	}
	xray := `{"routing":{"rules":[{"type":"field","domain":["geosite:discord","domain:discord.gg"],"outboundTag":"proxy"},{"type":"field","ip":["geoip:ru"],"outboundTag":"direct"},{"type":"field","domain":["geosite:category-ads"],"outboundTag":"block"}]}}`
	_, r, n, err = ParseProviderRules(xray, "")
	if err != nil || n != 4 || cnt(r, "proxy", "domains") != 2 || cnt(r, "direct", "ips") != 1 || cnt(r, "block", "domains") != 1 {
		t.Fatalf("xray: %v %d %v", r, n, err)
	}
	sb := `{"route":{"rules":[{"domain_suffix":["openai.com",".chatgpt.com"],"outbound":"proxy"},{"rule_set":["geoip-ru","geosite-ru"],"outbound":"direct"},{"domain_keyword":["ads"],"action":"reject"},{"ip_cidr":["1.2.3.0/24"],"outbound":"🇫🇮 Finland"}]}}`
	_, r, n, err = ParseProviderRules(sb, "")
	if err != nil || n != 6 || cnt(r, "proxy", "domains") != 2 || cnt(r, "proxy", "ips") != 1 || cnt(r, "direct", "ips") != 1 || cnt(r, "block", "domains") != 1 {
		t.Fatalf("sing-box: %v %d %v", r, n, err)
	}
	clash := "rules:\n  - DOMAIN-SUFFIX,youtube.com,PROXY\n  - DOMAIN,api.example.com,Auto\n  - GEOIP,RU,DIRECT\n  - IP-CIDR,8.8.8.0/24,🇫🇮 FI,no-resolve\n  - DOMAIN-KEYWORD,adservice,REJECT\n  - PROCESS-NAME,telegram.exe,PROXY\n  - MATCH,PROXY\n"
	_, r, n, err = ParseProviderRules(clash, "")
	if err != nil || n != 5 || cnt(r, "proxy", "domains") != 2 || cnt(r, "proxy", "ips") != 1 || cnt(r, "direct", "ips") != 1 || cnt(r, "block", "domains") != 1 {
		t.Fatalf("clash: %v %d %v", r, n, err)
	}
	payload := "payload:\n  - '+.discord.com'\n  - 'discord.gg'\n  - '162.159.0.0/16'\n"
	_, r, n, err = ParseProviderRules(payload, "proxy")
	if err != nil || n != 3 || cnt(r, "proxy", "domains") != 2 || cnt(r, "proxy", "ips") != 1 {
		t.Fatalf("payload: %v %d %v", r, n, err)
	}
	list := "# мой список\nexample.com\n*.test.org\n1.1.1.1\n2001:db8::/32\nне домен\n"
	_, r, n, err = ParseProviderRules(list, "direct")
	if err != nil || n != 4 || cnt(r, "direct", "domains") != 2 || cnt(r, "direct", "ips") != 2 {
		t.Fatalf("list: %v %d %v", r, n, err)
	}
	ruleset := `{"version":2,"rules":[{"domain_suffix":["x.com","twitter.com"]},{"ip_cidr":["104.244.42.0/24"]}]}`
	_, r, n, err = ParseProviderRules(ruleset, "proxy")
	if err != nil || n != 3 {
		t.Fatalf("rule-set: %v %d %v", r, n, err)
	}
	if _, _, _, err := ParseProviderRules("просто текст без правил", "proxy"); err == nil {
		t.Fatal("garbage must fail")
	}
}
