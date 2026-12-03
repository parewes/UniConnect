package logic

import (
	"encoding/json"
	"strings"
	"testing"
)

// «Сайты моей страны — напрямую» идут раньше правил «через VPN» (ru-blocked), и в доменах, и в IP, и в DNS.
func TestHomeCountryFirst(t *testing.T) {
	p, err := MakePreset("ru-direct")
	if err != nil {
		t.Fatal(err)
	}
	c := HomeCountry("pl")
	p["home"] = M{"cc": "pl", "domains": c["domains"], "ips": c["ips"]}
	p, err = NormalizeProfile(p)
	if err != nil || Path(p, "home", "cc") != "pl" {
		t.Fatalf("home lost in normalization: %v %v", err, p["home"])
	}
	srv := M{"id": "a", "name": "A", "protocol": "shadowsocks", "address": "1.2.3.4", "port": 8388, "method": "aes-128-gcm", "password": "x"}
	res, err := GenerateSingboxConfig(GenInput{Profile: p, Servers: []M{srv}, SelectedServerID: "a", Settings: M{"mode": "rules", "tun": true}, Uni: true})
	if err != nil {
		t.Fatal(err)
	}
	j, _ := json.Marshal(res.Config["route"])
	route := string(j)
	route = route[strings.Index(route, `"rules":`):] // порядок важен только в правилах
	pos := func(s string) int { return strings.Index(route, s) }
	if pos(`"domain_suffix":["pl",`) < 0 || pos(`geoip-pl`) < 0 {
		t.Fatalf("no home rules: %s", route)
	}
	if pos(`"domain_suffix":["pl",`) > pos(`geosite-ru-blocked`) || pos(`geoip-pl`) > pos(`geoip-ru-blocked`) {
		t.Fatalf("home rules must come before ru-blocked: %s", route)
	}
	d, _ := json.Marshal(res.Config["dns"])
	if !strings.Contains(string(d), `"domain_suffix":["pl","allegroimg.com"`) {
		t.Fatalf("home domains should resolve via local DNS: %s", d)
	}
}

// Набор — это и сайты, и программа на ПК: правило процесса + geosite.
func TestServiceSetApps(t *testing.T) {
	p, _ := MakePreset("standard")
	srv := M{"id": "a", "name": "A", "protocol": "shadowsocks", "address": "1.2.3.4", "port": 8388, "method": "aes-128-gcm", "password": "x"}
	res, err := GenerateSingboxConfig(GenInput{Profile: p, Servers: []M{srv}, SelectedServerID: "a", Settings: M{"mode": "rules", "tun": true}, Uni: true,
		ServiceSets: ActiveRuleSets(M{"claude": "direct", "discord": "a"})})
	if err != nil {
		t.Fatal(err)
	}
	j, _ := json.Marshal(res.Config["route"])
	r := string(j)
	for _, want := range []string{`claude\\.exe`, `discord\\.exe`, `"geosite-anthropic"`, `"geosite-discord"`} {
		if !strings.Contains(r, want) {
			t.Errorf("no %s in route: %.600s", want, r)
		}
	}
	for _, c := range HomeCountries {
		if _, err := MakePreset(Str(c["cc"]) + "-direct"); err != nil && c["cc"] != "ru" {
			t.Errorf("no profile for %v", c["cc"])
		}
	}
}
