package app

import (
	"testing"

	. "github.com/parewes/UniConnect/desktop/logic"
)

func TestCmpVer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{{"2.0.0", "1.0.0", 1}, {"v2.0.1", "2.0.0", 1}, {"1.2.10", "1.2.9", 1}, {"2.0", "2.0.0", 0}, {"1.9.9", "2.0.0", -1}, {"2.0.0-beta", "2.0.0", 0}} {
		if got := cmpVer(c.a, c.b); got != c.want {
			t.Errorf("cmpVer(%q,%q)=%d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestSelectionConfig(t *testing.T) {
	ss := func(tag, host string) M {
		return M{"type": "shadowsocks", "tag": tag, "server": host, "server_port": 1, "method": "aes-128-gcm", "password": "x"}
	}
	cfg := M{"outbounds": L{
		M{"type": "selector", "tag": "proxy", "outbounds": L{"A", "B", "C", "D"}, "default": "A"},
		M{"type": "selector", "tag": "svc", "outbounds": L{"proxy", "A", "B", "C", "D"}, "default": "C"},
		ss("A", "1.2.3.4"), ss("B", "1.2.3.4"), ss("C", "5.6.7.8"), ss("D", "srv.example"),
	}}
	tags := M{"a": "A", "b": "B", "c": "C", "d": "D"}
	groups := []groupInfo{{g: M{"id": "g1", "autoGroup": M{"mode": "balance"}}, members: []M{{"id": "c", "name": "C"}, {"id": "d", "name": "D"}}}}
	h := selectionConfig(cfg, tags, groups, map[string][]string{"srv.example": {"5.6.7.8"}}, "a", "", true, "g1", true, true, nil, false, true)
	if !h.ok || h.cur != h.auto["a"] || h.auto["a"] == "" || h.auto["a"] != h.auto["b"] {
		t.Fatalf("auto protocol group: %+v", h)
	}
	if h.auto["c"] == "" || h.auto["c"] != h.auto["d"] { // один адрес по имени и по IP
		t.Fatalf("same address by resolved IP: %+v", h.auto)
	}
	if h.tags["g1"] != "grp-g1" || h.svc != "grp-g1" {
		t.Fatalf("group / service channel: %+v", h)
	}
	types := map[string]string{}
	for _, o := range objs(cfg["outbounds"]) {
		types[Str(o["tag"])] = Str(o["type"])
	}
	if types["grp-g1"] != "balance" || types[h.auto["a"]] != "balance" {
		t.Fatalf("balance groups: %v", types)
	}
	// без поддержки balance в ядре — обычный urltest
	cfg2 := M{"outbounds": L{M{"type": "selector", "tag": "proxy", "outbounds": L{"A", "B"}, "default": "A"}, ss("A", "1.2.3.4"), ss("B", "1.2.3.4")}}
	h2 := selectionConfig(cfg2, M{"a": "A", "b": "B"}, nil, nil, "b", "", false, "", false, true, []string{"a", "b"}, true, false)
	if h2.cur != "pool" || h2.auto["b"] == "" || h2.tags["@pool"] != "pool" { // «Авто-выбор» включён — выбран пул
		t.Fatalf("auto pick: %+v", h2)
	}
	for _, o := range objs(cfg2["outbounds"]) {
		if Str(o["tag"]) == h2.auto["b"] && Str(o["type"]) != "urltest" {
			t.Fatalf("fallback type %v", o["type"])
		}
	}
}
