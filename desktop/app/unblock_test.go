package app

import (
	"strings"
	"testing"

	. "github.com/parewes/UniConnect/desktop/logic"
)

func TestUbOptions(t *testing.T) {
	all := normalizeUnblock(M{"s1": M{"on": true, "profile": "auto", "nets": M{"n1": M{"profile": "labels"}, "n2": M{"profile": "off"}, "bad": M{"profile": "zzz"}}},
		"s2": M{"on": true, "profile": "manual", "manual": M{"split": "chunks", "size": "1-4", "delay": "x"}}, "s3": M{"on": false, "profile": "sni"}})
	if got := ubOptions(Obj(all["s1"]), "n1"); Str(got["profile"]) != "labels" {
		t.Errorf("per-network profile: %v", got)
	}
	if ubOptions(Obj(all["s1"]), "n2") != nil {
		t.Error("off for this network")
	}
	if got := ubOptions(Obj(all["s1"]), "other"); Str(got["profile"]) != "sni-rec" {
		t.Errorf("default: %v", got)
	}
	if got := ubOptions(Obj(all["s2"]), ""); got["split"] != "chunks" || got["size"] != "1-4" || got["delay"] != "5-15" {
		t.Errorf("manual: %v", got)
	}
	if ubOptions(Obj(all["s3"]), "") != nil {
		t.Error("disabled")
	}
	if Path(all, "s1", "nets", "bad") != nil {
		t.Error("bad preset kept")
	}
}

func TestUbConfig(t *testing.T) {
	vless := M{"id": "a", "name": "A", "protocol": "vless", "address": "example.org", "port": 443, "uuid": "u", "unblock": M{"profile": "sni"},
		"stream": M{"network": "tcp", "security": "reality", "sni": "www.example.com", "pbk": "k", "fp": "chrome"}}
	cfg, tags, err := ProbeConfig(vless, map[string]M{"a": vless}, []string{"off", "sni"}, map[string]M{"sni": {"profile": "sni"}})
	if err != nil || len(tags) != 2 {
		t.Fatal(err, tags)
	}
	j := string(mustJSON(cfg))
	if !strings.Contains(j, `"type":"unblock"`) || !strings.Contains(j, `"detour":"p-sni-ub"`) || strings.Count(j, `"type":"unblock"`) != 1 {
		t.Fatalf("config: %s", j)
	}
	if UnblockTCP(M{"protocol": "hysteria2"}) || !UnblockTCP(vless) || UnblockTCP(M{"clash": M{"type": "tuic"}}) {
		t.Error("UnblockTCP")
	}
	e := ubErrText(`Get "https://www.gstatic.com/generate_204": dial tcp 203.0.113.7:443: connectex: An existing connection was forcibly closed`, []string{"example.org"})
	if e != "соединение сброшено" {
		t.Errorf("err text: %q", e)
	}
	if e := ubErrText("weird example.org 203.0.113.7:443 thing", []string{"example.org"}); strings.Contains(e, "203.0") || strings.Contains(e, "example.org") {
		t.Errorf("leak: %q", e)
	}
}
