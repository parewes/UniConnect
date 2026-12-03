package logic

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestGuardRules(t *testing.T) {
	srv := M{"id": "s1", "name": "S", "protocol": "vless", "address": "example.com", "port": 443, "uuid": "00000000-0000-0000-0000-000000000000", "stream": M{"network": "tcp", "security": "tls"}}
	base := GenInput{Servers: []M{srv}, SelectedServerID: "s1", Uni: true, Settings: M{"mode": "rule", "tun": M{"enabled": true}},
		Guard: M{"apps": L{"telegram.exe"}, "entries": L{"domain:secret.example", "geosite:telegram"}}}
	gen := func(in GenInput) string {
		r, err := GenerateSingboxConfig(in)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(r.Config)
		return string(b)
	}
	if s := gen(base); strings.Contains(s, "secret.example") {
		t.Fatal("guard rules must not appear while the main switch is on")
	}
	off := base
	off.MainOff = true
	s := gen(off)
	if !strings.Contains(s, "secret.example") || !strings.Contains(s, `"rcode":"REFUSED"`) || !strings.Contains(s, "telegram") {
		t.Fatalf("guard missing: %s", s)
	}
}

func TestGroupFallback(t *testing.T) {
	grp := M{"outbounds": L{M{"tag": "direct", "protocol": "freedom"}, M{"tag": "proxy-1", "protocol": "vless"}, M{"tag": "proxy-2", "protocol": "vless"}},
		"balancer": M{"selector": L{"proxy"}}}
	_, bal, _ := XrayBuildGroup(grp, "auto")
	if bal["fallbackTag"] != "auto-g-proxy-1" {
		t.Fatalf("fallback %v", bal["fallbackTag"])
	}
}
