package logic

import (
	"slices"
	"testing"
)

// Ядро падает при старте, если default селектора нет среди его outbounds
// («default outbound not found: proxy»). Проверяем все сочетания: канал сервисов, выключенные маршруты, VPN выкл.
func TestSelectorDefaultsExist(t *testing.T) {
	p, _ := MakePreset("standard")
	srv := func(id, ip string) M {
		return M{"id": id, "name": id, "protocol": "shadowsocks", "address": ip, "port": 8388, "method": "aes-128-gcm", "password": "x"}
	}
	servers := []M{srv("a", "1.2.3.4"), srv("b", "5.6.7.8"), srv("c", "9.9.9.9")}
	sets := ActiveRuleSets(M{"discord": "proxy", "telegram": "proxy", "instagram": "proxy", "claude": "b"})
	for _, svc := range []string{"", "a", "b", "c"} {
		for _, off := range [][]string{nil, {"set:instagram"}, {"set:instagram", "set:discord", "set:claude"}} {
			for _, mainOff := range []bool{false, true} {
				res, err := GenerateSingboxConfig(GenInput{Profile: p, Servers: servers, SelectedServerID: "a", Uni: true,
					Settings: M{"mode": "rules", "tun": true, "api": M{"port": 9090, "secret": "s"}}, ServiceSets: sets, RouteSwitch: true, RoutesOff: off, MainOff: mainOff, ServiceVia: svc})
				if err != nil {
					t.Fatal(err)
				}
				for _, x := range Arr(res.Config["outbounds"]) {
					o := Obj(x)
					if Str(o["type"]) != "selector" || o["default"] == nil {
						continue
					}
					if !slices.Contains(StrList(o["outbounds"]), Str(o["default"])) {
						t.Errorf("svc=%q off=%v mainOff=%v: %s default %q not in %v", svc, off, mainOff, o["tag"], o["default"], o["outbounds"])
					}
				}
			}
		}
	}
}
