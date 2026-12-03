// ucgen — служебная утилита для тестов: ссылка или .conf → конфиг ядра (как в приложении), вход SOCKS/HTTP вместо TUN.
//
//	ucgen link|conf <ссылка|файл> <out.json> <socks> <http> [extra-json]
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"

	"github.com/parewes/UniConnect/desktop/logic"
)

func main() {
	a := os.Args[1:]
	var srv logic.M
	var err error
	if a[0] == "conf" {
		b, _ := os.ReadFile(a[1])
		srv, err = logic.ParseWgConf(string(b), "awg")
	} else {
		srv, err = logic.ParseServerLink(a[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if !logic.Truthy(srv["id"]) {
		srv["id"] = "x1"
	}
	profile := logic.DefaultProfile()
	ex := logic.M{}
	if len(a) > 5 {
		_ = json.Unmarshal([]byte(a[5]), &ex)
	}
	if v := logic.Obj(ex["localDns"]); v != nil {
		profile["localDns"] = v
	}
	if v := logic.Obj(ex["hosts"]); v != nil {
		profile["dnsHosts"] = v
	}
	socks, _ := strconv.Atoi(a[3])
	httpP, _ := strconv.Atoi(a[4])
	mode := "global"
	if m, ok := ex["mode"].(string); ok {
		mode = m
	}
	res, err := logic.GenerateSingboxConfig(logic.GenInput{Profile: profile, Servers: []logic.M{srv}, SelectedServerID: logic.Str(srv["id"]), Uni: true, RuleSetDir: "rulesets",
		Settings: logic.M{"mode": mode, "tun": logic.M{"enabled": false}, "systemProxy": logic.M{"enabled": true, "socksPort": socks, "httpPort": httpP, "listen": "127.0.0.1"}, "logLevel": "info"}})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	res.Config["log"] = logic.M{"level": "info", "timestamp": true}
	b, _ := json.MarshalIndent(res.Config, "", " ")
	_ = os.WriteFile(a[2], b, 0o644)
	ob := ""
	for _, o := range append(logic.Arr(res.Config["outbounds"]), logic.Arr(res.Config["endpoints"])...) {
		if logic.Str(logic.Obj(o)["tag"]) == "proxy" {
			ob = logic.Str(logic.Obj(o)["type"])
		}
	}
	w, _ := json.Marshal(res.Warnings)
	fmt.Printf("{\"protocol\":%q,\"warnings\":%s,\"outbound\":%q}\n", logic.Str(srv["protocol"]), w, ob)
}
