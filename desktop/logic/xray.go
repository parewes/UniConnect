package logic

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Tags — теги входов и выходов.
var Tags = map[string]string{"tun": "in-tun", "socks": "in-socks", "http": "in-http", "proxy": "proxy", "direct": "direct", "block": "block",
	"dnsOut": "dns-out", "apiIn": "api-in", "probeIn": "in-probe", "tgws": "tg-ws"}

// Settings — настройки генератора (как settings в JS); отсутствующее берётся по умолчанию.
type Settings struct {
	Mode            string
	Tun             M
	SystemProxy     M
	Sniffing        M
	IPType          string
	LogLevel        string
	AccessLog       bool
	BypassMesh      bool
	ForceDirect     M
	API             M
	AccessLogFile   string
	Probe           M
	RemoteDirect    bool
	BlockQuic       bool // в режиме правил UDP 443 отклоняется: браузер переходит на TCP, где виден домен
	LauncherDirect  bool // загрузки лаунчеров игр (Epic, Steam…) идут напрямую, не через VPN
	AntiCheatDirect bool // игры с античитом идут напрямую (anticheat.go)
	Exclude         []string
}

// SettingsFrom — settings-объект (как в JS) → Settings с умолчаниями.
func SettingsFrom(s M, singbox bool) Settings {
	if s == nil {
		s = M{}
	}
	tunDef := M{"enabled": true, "name": "tun_uniconnect", "mtu": 1500}
	sniffDef := M{"enabled": true, "routeOnly": true, "quic": false, "excludedDomains": L{}}
	if singbox {
		sniffDef = M{"quic": false}
	}
	out := Settings{
		Mode:            OrS(Str(s["mode"]), "rules"),
		Tun:             Merge(tunDef, objOr(s["tun"])),
		SystemProxy:     Merge(M{"enabled": true, "socksPort": 10808, "httpPort": 10809, "listen": "127.0.0.1"}, objOr(s["systemProxy"])),
		Sniffing:        Merge(sniffDef, objOr(s["sniffing"])),
		IPType:          "auto",
		LogLevel:        "warning",
		AccessLog:       Truthy(s["accessLog"]),
		BypassMesh:      true,
		ForceDirect:     Merge(M{"domains": L{}, "ips": L{}}, objOr(s["forceDirect"])),
		RemoteDirect:    Truthy(s["remoteDirect"]),
		LauncherDirect:  Truthy(s["launcherDirect"]),
		AntiCheatDirect: Truthy(s["antiCheatDirect"]),
		BlockQuic:       Truthy(s["blockQuic"]),
	}
	if s["mode"] == nil {
		out.Mode = "rules"
	} else {
		out.Mode = Str(s["mode"])
	}
	if s["ipType"] != nil {
		out.IPType = Str(s["ipType"])
	}
	if s["logLevel"] != nil {
		out.LogLevel = Str(s["logLevel"])
	}
	if s["bypassMesh"] != nil {
		out.BypassMesh = s["bypassMesh"] != false && Truthy(s["bypassMesh"])
	}
	if api := Obj(s["api"]); api != nil && Truthy(api["port"]) {
		if singbox {
			out.API = M{"port": api["port"], "secret": Or(api["secret"], ""), "ui": api["ui"]}
			if api["secret"] == nil {
				out.API["secret"] = ""
			}
		} else {
			out.API = M{"port": api["port"]}
		}
	}
	if s["accessLogFile"] != nil {
		out.AccessLogFile = Str(s["accessLogFile"])
	}
	if p := Obj(s["probe"]); p != nil && Truthy(p["port"]) {
		out.Probe = M{"port": p["port"]}
	}
	out.Exclude = StrList(s["excludeAddresses"])
	return out
}

func streamSettings(server M) M {
	st := Obj(server["stream"])
	if st == nil {
		return nil
	}
	net := strings.ToLower(OrS(Str(st["network"]), "tcp"))
	n := net
	if net == "splithttp" {
		n = "xhttp"
	} else if net == "mkcp" {
		n = "kcp"
	}
	out := M{"network": n, "security": st["security"]}
	sec := Str(st["security"])
	und := func(v string) any {
		if v == "" {
			return nil
		}
		return v
	}
	if sec == "tls" {
		var alpn any
		if a := Str(st["alpn"]); a != "" {
			alpn = ToL(strings.Split(a, ","))
		}
		var ai any
		if Truthy(st["allowInsecure"]) {
			ai = true
		}
		out["tlsSettings"] = M{"serverName": OrS(Str(st["sni"]), Str(server["address"])), "fingerprint": und(Str(st["fp"])), "alpn": alpn, "allowInsecure": ai}
	} else if sec == "reality" {
		r := objOr(st["reality"])
		out["realitySettings"] = M{"serverName": st["sni"], "fingerprint": OrS(Str(st["fp"]), "chrome"), "publicKey": r["pbk"], "shortId": r["sid"], "spiderX": und(Str(r["spx"]))}
	}
	host := und(Str(st["host"]))
	path := OrS(Str(st["path"]), "/")
	switch n {
	case "xhttp":
		out["xhttpSettings"] = M{"path": path, "host": host, "mode": OrS(Str(st["mode"]), "auto"), "extra": nilIfFalsy(st["extra"])}
	case "ws":
		var h any
		if host != nil {
			h = M{"Host": host}
		}
		out["wsSettings"] = M{"path": path, "headers": h}
	case "grpc":
		var mm any
		if Str(st["mode"]) == "multi" {
			mm = true
		}
		out["grpcSettings"] = M{"serviceName": st["serviceName"], "authority": und(Str(st["authority"])), "multiMode": mm}
	case "httpupgrade":
		out["httpupgradeSettings"] = M{"path": path, "host": host}
	}
	if (n == "tcp" || n == "raw") && Str(st["headerType"]) == "http" {
		var h any
		if host != nil {
			h = M{"Host": ToL(strings.Split(Str(host), ","))}
		}
		out["rawSettings"] = M{"header": M{"type": "http", "request": M{"path": ToL(strings.Split(path, ",")), "headers": h}}}
	}
	if n == "kcp" {
		out["kcpSettings"] = M{}
		masks := L{}
		ht := Str(st["headerType"])
		if ht != "" && ht != "none" {
			var v any
			if ht == "dns" {
				v = und(Str(st["host"]))
			}
			masks = append(masks, M{"type": "mkcp-legacy", "settings": M{"header": ht, "value": v}})
		}
		seed := M{}
		if Truthy(st["seed"]) {
			seed = M{"value": st["seed"]}
		}
		masks = append(masks, M{"type": "mkcp-legacy", "settings": seed})
		out["finalmask"] = M{"udp": masks}
	}
	if n == "xdrive" {
		if st["extra"] != nil {
			out["xdriveSettings"] = st["extra"]
		} else {
			out["xdriveSettings"] = M{}
		}
	}
	if orig := Obj(st["xray"]); orig != nil {
		merged := Merge(out)
		for k, v := range orig {
			if k != "sockopt" {
				merged[k] = v
			}
		}
		merged["network"] = out["network"]
		if fp := Str(st["fp"]); fp != "" {
			for _, k := range []string{"tlsSettings", "realitySettings"} {
				if m := Obj(merged[k]); m != nil {
					merged[k] = Merge(m, M{"fingerprint": fp})
				}
			}
		}
		return merged
	}
	return out
}

func nilIfFalsy(v any) any {
	if Truthy(v) {
		return v
	}
	return nil
}

// XrayOutbound — исходящий Xray для сервера.
func XrayOutbound(server M, tag string, warnings *[]string) M {
	und := func(v string) any {
		if v == "" {
			return nil
		}
		return v
	}
	switch Str(server["protocol"]) {
	case "vless":
		return M{"tag": tag, "protocol": "vless", "streamSettings": streamSettings(server), "settings": M{
			"vnext": L{M{"address": server["address"], "port": server["port"], "users": L{M{
				"id": server["uuid"], "encryption": OrS(Str(server["encryption"]), "none"), "flow": und(Str(server["flow"]))}}}}}}
	case "vmess":
		return M{"tag": tag, "protocol": "vmess", "streamSettings": streamSettings(server), "settings": M{
			"vnext": L{M{"address": server["address"], "port": server["port"], "users": L{M{
				"id": server["uuid"], "alterId": 0, "security": OrS(Str(server["security"]), "auto")}}}}}}
	case "trojan":
		return M{"tag": tag, "protocol": "trojan", "streamSettings": streamSettings(server), "settings": M{
			"servers": L{M{"address": server["address"], "port": server["port"], "password": server["password"]}}}}
	case "shadowsocks":
		return M{"tag": tag, "protocol": "shadowsocks", "settings": M{"servers": L{M{
			"address": server["address"], "port": server["port"], "method": server["method"], "password": server["password"]}}}}
	case "wireguard":
		addr := Str(server["address"])
		if strings.Contains(addr, ":") {
			addr = "[" + addr + "]"
		}
		return M{"tag": tag, "protocol": "wireguard", "settings": M{
			"secretKey": server["privateKey"], "address": server["localAddresses"], "mtu": Or(server["mtu"], 1280),
			"reserved": nilIfFalsy(server["reserved"]),
			"peers":    L{M{"publicKey": server["publicKey"], "endpoint": addr + ":" + Str(server["port"]), "allowedIPs": L{"0.0.0.0/0", "::/0"}, "keepAlive": 25}}}}
	}
	*warnings = append(*warnings, fmt.Sprintf("Сервер «%s» (%s) Xray не поддерживает, для него нужен sing-box.", Str(server["name"]), Str(server["protocol"])))
	return nil
}

// XrayBuildGroup — автовыбор из JSON-подписки: узлы балансировщика с префиксом тегов.
func XrayBuildGroup(grp M, tag string) (outbounds L, balancer M, watch M) {
	pre := tag + "-g-"
	mapT := func(t any) any {
		if t == nil {
			return nil
		}
		return pre + Str(t)
	}
	for _, o := range Arr(grp["outbounds"]) {
		c := Obj(Copy(o))
		c["tag"] = mapT(Obj(o)["tag"])
		if dp := Path(c, "streamSettings", "sockopt", "dialerProxy"); Truthy(dp) {
			Obj(Path(c, "streamSettings", "sockopt"))["dialerProxy"] = mapT(dp)
		}
		if pt := Path(c, "proxySettings", "tag"); Truthy(pt) {
			Obj(c["proxySettings"])["tag"] = mapT(pt)
		}
		outbounds = append(outbounds, c)
	}
	bal := objOr(grp["balancer"])
	var sel L
	for _, s := range Arr(bal["selector"]) {
		sel = append(sel, mapT(s))
	}
	strategy := objOr(bal["strategy"])
	if bal["strategy"] == nil {
		strategy = M{"type": "leastPing"}
	}
	balancer = M{"tag": tag, "selector": sel, "strategy": strategy}
	if fb := bal["fallbackTag"]; Truthy(fb) {
		for _, o := range Arr(grp["outbounds"]) {
			if Str(Obj(o)["tag"]) == Str(fb) {
				balancer["fallbackTag"] = mapT(fb)
				break
			}
		}
	}
	// пока замеры ещё не пришли (первые секунды) или все узлы «упали», Xray отправил бы трафик в первый выход
	// конфига — это бывает «direct». Запасной — первый узел самой группы.
	if balancer["fallbackTag"] == nil {
	find:
		for _, o := range outbounds {
			t := Str(Obj(o)["tag"])
			for _, p := range sel {
				if Str(p) != "" && strings.HasPrefix(t, Str(p)) {
					balancer["fallbackTag"] = t
					break find
				}
			}
		}
	}
	obs := objOr(grp["observatory"])
	probeURL := OrS(Str(obs["probeUrl"]), "https://www.gstatic.com/generate_204")
	probeInt := OrS(Str(obs["probeInterval"]), "1m")
	if Str(strategy["type"]) == "leastLoad" {
		watch = M{"burstObservatory": M{"subjectSelector": sel, "pingConfig": M{"destination": probeURL, "interval": probeInt, "timeout": "5s", "sampling": 2}}}
	} else {
		watch = M{"observatory": M{"subjectSelector": sel, "probeUrl": probeURL, "probeInterval": probeInt, "enableConcurrency": true}}
	}
	return
}

// XrayBuildChain — сервер + мосты (dialerProxy).
func XrayBuildChain(server M, tag string, byID map[string]M, warnings *[]string) ([]M, error) {
	chain, err := ChainOf(server, byID, 3)
	if err != nil {
		return nil, err
	}
	var out []M
	for i, srv := range chain {
		t := tag
		if i > 0 {
			t = fmt.Sprintf("%s-via%d", tag, i)
		}
		ob := XrayOutbound(srv, t, warnings)
		if ob == nil {
			return nil, fmt.Errorf("«%s» не получится запустить в Xray.", Str(srv["name"]))
		}
		if i+1 < len(chain) {
			ss := Obj(ob["streamSettings"])
			if ss == nil {
				ss = M{"network": "tcp"}
			}
			ob["streamSettings"] = Merge(ss, M{"sockopt": M{"dialerProxy": fmt.Sprintf("%s-via%d", tag, i+1)}})
		}
		out = append(out, ob)
	}
	return out, nil
}

func xrayDNSAddress(d M, local bool, warnings *[]string) string {
	a := Str(d["address"])
	switch Str(d["type"]) {
	case "DoH":
		if local {
			return regexp.MustCompile(`^https://`).ReplaceAllString(a, "https+local://")
		}
		return a
	case "TCP":
		if local {
			return "tcp+local://" + a
		}
		return "tcp://" + a
	case "DoT":
		*warnings = append(*warnings, fmt.Sprintf("DoT (%s) в Xray напрямую не поддерживается, использован DNS по TCP.", a))
		if local {
			return "tcp+local://" + a
		}
		return "tcp://" + a
	}
	return a
}

func ruleFor(entries []string, outboundTag string) L {
	var dom, ip []string
	for _, e := range entries {
		if IsIPEntry(e) {
			ip = append(ip, e)
		} else {
			dom = append(dom, e)
		}
	}
	out := L{}
	if len(dom) > 0 {
		out = append(out, M{"type": "field", "domain": ToL(dom), "outboundTag": outboundTag})
	}
	if len(ip) > 0 {
		out = append(out, M{"type": "field", "ip": ToL(ip), "outboundTag": outboundTag})
	}
	return out
}

// MeshDirectIPs — рассылки, Tailscale/Radmin/Hamachi, служебные адреса.
var MeshDirectIPs = []string{"224.0.0.0/4", "255.255.255.255/32", "ff00::/8", "fe80::/10", "169.254.0.0/16", "100.64.0.0/10", "fd7a:115c:a1e0::/48", "26.0.0.0/8", "25.0.0.0/8"}

func isIPHost(h string) bool { return re(`^[0-9.]+$`).MatchString(h) || strings.Contains(h, ":") }

// HostsOf — домены серверов в исходящих Xray.
func HostsOf(outbounds []M) []string {
	var set []string
	add := func(s string) { set = append(set, s) }
	for _, o := range outbounds {
		st := Obj(o["settings"])
		if a, ok := st["address"].(string); ok {
			add(a)
		}
		for _, v := range Arr(st["vnext"]) {
			add(Str(Obj(v)["address"]))
		}
		for _, v := range Arr(st["servers"]) {
			add(Str(Obj(v)["address"]))
		}
		for _, p := range Arr(st["peers"]) {
			e := Str(Obj(p)["endpoint"])
			if Obj(p)["endpoint"] == nil {
				e = "undefined"
			}
			e = re(`:\d+$`).ReplaceAllString(e, "")
			add(strings.Trim(re(`^\[|\]$`).ReplaceAllString(e, ""), ""))
		}
	}
	var out []string
	for _, h := range uniq(set) {
		if h != "" && !isIPHost(h) {
			out = append(out, h)
		}
	}
	return out
}

// GenInput — вход генераторов.
type GenInput struct {
	Profile           M
	Servers           []M
	SelectedServerID  string
	Apps              []M
	Settings          M
	Resolved          map[string][]string
	BindAddress       string
	RuleSetDir        string
	AvailableRuleSets map[string]bool // nil — не проверять
	Uni               bool
	ServiceSets       []M
	Fake              []string // файлы с именем известной программы, но без подписи её издателя: правило по имени их не берёт
	// Маршруты-ползунки как селекторы: включаются и выключаются через API ядра, без перезапуска.
	// Тогда в ServiceSets и Apps приходят и выключенные маршруты, а RoutesOff говорит, какие выключены.
	RouteSwitch bool
	RoutesOff   []string // "set:<id>", "app:<exe в нижнем регистре>"
	MainOff     bool     // VPN выключен: выключенный маршрут идёт напрямую, а не через VPN
	Guard       M        // защита от утечек: {apps: [exe], entries: [geosite:x, domain:y]} — когда VPN выключен, это не идёт напрямую
	// Канал сервисов: маршруты «через VPN» идут не за основным сервером, а через свой селектор svc.
	// Значение — id сервера («» — как раньше, за основным). Смена основного сервера сервисы не трогает.
	ServiceVia string
	// Strict — порядок и DNS приложения на Go (без него генератор совпадает с прежним на JS, с ним сверяются тесты):
	//   1) программы; 2) явные домены и адреса (привязки); 3) сервисы Zapret; 4) наборы: сначала «блокировать», потом
	//   остальные по каталогу; 5) служебное «напрямую» (лаунчеры, удалённый доступ, Tailscale); 6) правила профиля и
	//   провайдеров; 7) маршрут по умолчанию.
	// DNS каждого правила идёт тем же путём, что и само соединение.
	Strict bool
	Groups []M // свои группы «Авто»: {id, name, members: [id]} — их тоже можно назначить набору, программе и привязке
	// Telegram через WebSocket (сервис Telegram в Zapret): соединения программы с серверами Telegram ядро отдаёт местному
	// входу UniConnect. Это путь мимо VPN, поэтому для защиты от утечек он считается прямым.
	Telegram *TelegramWS
}

// TelegramWS — куда и что отдавать.
type TelegramWS struct {
	Port    int      // вход SOCKS на 127.0.0.1
	Exes    []string // программы Telegram
	Nets    []string // сети серверов Telegram
	Domains []string // сайты запасного пути: всегда напрямую и с местным DNS
}

// GenResult — результат генератора.
type GenResult struct {
	Config     M
	Warnings   []string
	Meta       M
	RuleSets   []M
	RouteSel   M // ключ маршрута → {tag: селектор, target: куда ведёт включённый}
	ServerTags M // id сервера → тег его выхода в конфиге (для своих групп «авто»)
}

func metaOf(s Settings) M {
	m := M{"tun": nil, "socksPort": nil, "httpPort": nil, "apiPort": nil, "probePort": nil}
	if Truthy(s.Tun["enabled"]) {
		m["tun"] = s.Tun["name"]
	}
	if Truthy(s.SystemProxy["enabled"]) {
		m["socksPort"], m["httpPort"] = s.SystemProxy["socksPort"], s.SystemProxy["httpPort"]
	}
	if s.API != nil {
		m["apiPort"] = s.API["port"]
	}
	if s.Probe != nil {
		m["probePort"] = s.Probe["port"]
	}
	return m
}

func byIDOf(servers []M) map[string]M {
	m := map[string]M{}
	for _, x := range servers {
		m[Str(x["id"])] = x
	}
	return m
}

func hasTag(list []M, tag string) bool {
	for _, o := range list {
		if Str(o["tag"]) == tag {
			return true
		}
	}
	return false
}

func entries(v any) []string { return StrList(v) }

// GenerateXrayConfig — конфиг Xray из профиля.
func GenerateXrayConfig(in GenInput) (*GenResult, error) {
	s := SettingsFrom(in.Settings, false)
	var warnings []string
	byID := byIDOf(in.Servers)
	selected := byID[in.SelectedServerID]
	if selected == nil {
		return nil, errors.New("Выбранный сервер не найден")
	}
	profile := in.Profile
	var gOut L
	var gBal, gWatch M
	isGroup := Path(selected, "group", "xray") != nil
	if isGroup {
		gOut, gBal, gWatch = XrayBuildGroup(Obj(Path(selected, "group", "xray")), Tags["proxy"])
		word := "узел"
		if len(Arr(gBal["selector"])) > 1 {
			word = "узлы"
		}
		warnings = append(warnings, fmt.Sprintf("Автовыбор: %s из подписки, Xray сам держит соединение через самый быстрый (%s).", word, PS(gBal, "strategy", "type")))
	}
	var outbounds []M
	if isGroup {
		for _, o := range gOut {
			outbounds = append(outbounds, Obj(o))
		}
	} else {
		ch, err := XrayBuildChain(selected, Tags["proxy"], byID, &warnings)
		if err != nil {
			return nil, err
		}
		outbounds = ch
	}
	outbounds = append(outbounds,
		M{"tag": Tags["direct"], "protocol": "freedom", "streamSettings": M{"sockopt": M{"domainStrategy": "UseIP"}}},
		M{"tag": Tags["block"], "protocol": "blackhole"},
		M{"tag": Tags["dnsOut"], "protocol": "dns"})

	var bindingRules L
	for _, b := range Arr(profile["serverBindings"]) {
		bm := Obj(b)
		srv := byID[Str(bm["server"])]
		if srv == nil {
			warnings = append(warnings, fmt.Sprintf("Привязка: сервер %s не найден, правило пропущено.", Str(bm["server"])))
			continue
		}
		tag := "srv-" + Str(srv["id"])
		if !hasTag(outbounds, tag) {
			ch, err := XrayBuildChain(srv, tag, byID, &warnings)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("Привязка «%s» пропущена: %s", Str(srv["name"]), err.Error()))
				continue
			}
			outbounds = append(outbounds, ch...)
		}
		var ms []string
		for _, m := range entries(bm["match"]) {
			ms = append(ms, strings.TrimSpace(m))
		}
		bindingRules = append(bindingRules, ruleFor(ms, tag)...)
	}

	appTag := map[string]string{}
	for _, a := range in.Apps {
		mode := Str(a["mode"])
		if !Truthy(a["serverId"]) || (mode != "vpn" && mode != "proxy") {
			continue
		}
		srv := byID[Str(a["serverId"])]
		if srv == nil {
			warnings = append(warnings, fmt.Sprintf("%s: выбранный сервер не найден, использован общий.", Str(a["exe"])))
			continue
		}
		tag := "srv-" + Str(srv["id"])
		if Str(srv["id"]) == Str(selected["id"]) {
			tag = Tags["proxy"]
		}
		if !hasTag(outbounds, tag) {
			ch, err := XrayBuildChain(srv, tag, byID, &warnings)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("%s: сервер «%s» не запускается в Xray (%s), использован общий.", Str(a["exe"]), Str(srv["name"]), err.Error()))
				continue
			}
			outbounds = append(outbounds, ch...)
		}
		appTag[Str(a["exe"])] = tag
	}

	fakeDNS := Truthy(profile["fakeDns"])
	routeOnly := Truthy(s.Sniffing["routeOnly"])
	if fakeDNS {
		routeOnly = false
		if Truthy(s.Sniffing["routeOnly"]) {
			warnings = append(warnings, "FakeDNS включён: «снифинг только для маршрутов» отключён, иначе адрес назначения останется фейковым.")
		}
	}
	var sniffing any
	if Truthy(s.Sniffing["enabled"]) {
		dest := L{"http", "tls"}
		if Truthy(s.Sniffing["quic"]) {
			dest = append(dest, "quic")
		}
		if fakeDNS {
			dest = append(dest, "fakedns")
		}
		var ex any
		if e := Arr(s.Sniffing["excludedDomains"]); len(e) > 0 {
			ex = e
		}
		sniffing = M{"enabled": true, "destOverride": dest, "routeOnly": routeOnly, "domainsExcluded": ex}
	}
	inbounds := L{}
	v4only := s.IPType == "ipv4"
	if Truthy(s.Tun["enabled"]) {
		gw := L{"172.19.0.1/30", "fc00::1/64"}
		rt := L{"0.0.0.0/0", "::/0"}
		if v4only {
			gw, rt = L{"172.19.0.1/30"}, L{"0.0.0.0/0"}
		}
		inbounds = append(inbounds, M{"tag": Tags["tun"], "port": 0, "protocol": "tun", "sniffing": sniffing,
			"settings": M{"name": s.Tun["name"], "mtu": s.Tun["mtu"], "gateway": gw, "dns": L{"1.1.1.1", "8.8.8.8"}, "autoSystemRoutingTable": rt, "autoOutboundsInterface": "auto"}})
	}
	if Truthy(s.SystemProxy["enabled"]) {
		inbounds = append(inbounds,
			M{"tag": Tags["socks"], "listen": s.SystemProxy["listen"], "port": s.SystemProxy["socksPort"], "protocol": "socks", "settings": M{"udp": true}, "sniffing": sniffing},
			M{"tag": Tags["http"], "listen": s.SystemProxy["listen"], "port": s.SystemProxy["httpPort"], "protocol": "http", "sniffing": sniffing})
	}
	if len(inbounds) == 0 {
		return nil, errors.New("Включите хотя бы один режим: TUN или системный прокси")
	}
	if s.Probe != nil {
		inbounds = append(inbounds, M{"tag": Tags["probeIn"], "listen": "127.0.0.1", "port": s.Probe["port"], "protocol": "http"})
	}
	if s.API != nil {
		inbounds = append(inbounds, M{"tag": Tags["apiIn"], "listen": "127.0.0.1", "port": s.API["port"], "protocol": "dokodemo-door", "settings": M{"address": "127.0.0.1"}})
	}

	rules := L{}
	if s.API != nil {
		rules = append(rules, M{"type": "field", "inboundTag": L{Tags["apiIn"]}, "outboundTag": "api"})
	}
	if s.Probe != nil {
		rules = append(rules, M{"type": "field", "inboundTag": L{Tags["probeIn"]}, "outboundTag": Tags["proxy"]})
	}
	if Truthy(s.Tun["enabled"]) {
		rules = append(rules, M{"type": "field", "inboundTag": L{Tags["tun"]}, "port": "53", "network": "udp", "outboundTag": Tags["dnsOut"]})
	}
	excl := entries(profile["excludedRoutes"])
	if len(excl) > 0 {
		rules = append(rules, M{"type": "field", "ip": ToL(excl), "outboundTag": Tags["direct"]})
	}
	if s.BypassMesh {
		rules = append(rules, M{"type": "field", "ip": ToL(MeshDirectIPs), "outboundTag": Tags["direct"]},
			M{"type": "field", "network": "udp", "port": "41641", "outboundTag": Tags["direct"]})
	}
	rules = append(rules, AppRules(in.Apps, Tags, func(a M) string {
		if t, ok := appTag[Str(a["exe"])]; ok {
			return t
		}
		return Tags["proxy"]
	})...)
	var forced []string
	for _, d := range entries(s.ForceDirect["domains"]) {
		if re(`(?i)^(domain|full|regexp|keyword|geosite):`).MatchString(d) {
			forced = append(forced, d)
		} else {
			forced = append(forced, "domain:"+d)
		}
	}
	forced = append(forced, entries(s.ForceDirect["ips"])...)
	if s.AntiCheatDirect {
		if exes, domains, _ := antiCheatDirect(in); len(exes) > 0 {
			rules = append(rules, M{"type": "field", "process": ToL(exes), "outboundTag": Tags["direct"]})
			forced = append(forced, domains...)
		}
	}
	if s.LauncherDirect { // Epic Games, Steam и другие лаунчеры: загрузки напрямую
		rules = append(rules, M{"type": "field", "process": ToL(LauncherExes), "outboundTag": Tags["direct"]})
		forced = append(forced, LauncherDomains...)
	}
	if len(forced) > 0 {
		rules = append(rules, ruleFor(forced, Tags["direct"])...)
	}
	if s.Mode == "rules" {
		groups := map[string]string{"block": Tags["block"], "direct": Tags["direct"], "proxy": Tags["proxy"]}
		done := false
		for _, g := range entries(profile["routeOrder"]) {
			if groups[g] == "" {
				continue
			}
			if g != "block" && !done {
				rules = append(rules, bindingRules...)
				done = true
			}
			r := Obj(Path(profile, "rules", g))
			rules = append(rules, ruleFor(append(entries(r["domains"]), entries(r["ips"])...), groups[g])...)
		}
		if !done {
			rules = append(rules, bindingRules...)
		}
	}
	finalTag := Tags["direct"]
	if s.Mode == "global" || Truthy(profile["globalProxy"]) {
		finalTag = Tags["proxy"]
	}
	rules = append(rules, M{"type": "field", "network": "tcp,udp", "outboundTag": finalTag})

	var directDomains []string
	for _, e := range entries(Path(profile, "rules", "direct", "domains")) {
		if !IsIPEntry(e) {
			directDomains = append(directDomains, e)
		}
	}
	for _, d := range forced { // «напрямую» принудительно — и DNS местный: CDN отдаст ближайший к вам узел, а не к серверу VPN
		if !IsIPEntry(d) {
			directDomains = append(directDomains, d)
		}
	}
	dnsServers := L{}
	localDNS, remoteDNS := objOr(profile["localDns"]), objOr(profile["remoteDns"])
	serverHosts := HostsOf(outbounds)
	if len(serverHosts) > 0 {
		var full L
		for _, h := range serverHosts {
			full = append(full, "full:"+h)
		}
		dnsServers = append(dnsServers, M{"address": xrayDNSAddress(localDNS, true, &warnings), "domains": full, "skipFallback": true})
	}
	if s.BypassMesh {
		dnsServers = append(dnsServers, M{"address": "100.100.100.100", "domains": L{"domain:ts.net"}, "skipFallback": true})
	}
	if len(directDomains) > 0 {
		dnsServers = append(dnsServers, M{"address": xrayDNSAddress(localDNS, true, &warnings), "domains": ToL(directDomains), "skipFallback": true})
	}
	if fakeDNS {
		dnsServers = append(dnsServers, "fakedns")
	}
	dnsServers = append(dnsServers, xrayDNSAddress(remoteDNS, false, &warnings))

	hosts := Merge(objOr(profile["dnsHosts"]))
	for _, h := range serverHosts {
		if ips := in.Resolved[h]; len(ips) > 0 {
			hosts[h] = ToL(ips)
		}
	}
	qs := "UseIP"
	if s.IPType == "ipv4" {
		qs = "UseIPv4"
	}
	logObj := M{"loglevel": s.LogLevel}
	if s.AccessLogFile != "" {
		logObj["access"] = s.AccessLogFile
	} else if !s.AccessLog {
		logObj["access"] = "none"
	}
	obAny := make(L, len(outbounds))
	for i, o := range outbounds {
		obAny[i] = o
	}
	config := M{"log": logObj, "dns": M{"hosts": hosts, "servers": dnsServers, "queryStrategy": qs},
		"inbounds": inbounds, "outbounds": obAny, "routing": M{"domainStrategy": profile["domainStrategy"], "rules": rules}}
	if s.API != nil {
		config["api"] = M{"tag": "api", "services": L{"StatsService"}}
		config["stats"] = M{}
		config["policy"] = M{"system": M{"statsInboundUplink": true, "statsInboundDownlink": true, "statsOutboundUplink": true, "statsOutboundDownlink": true}}
	}
	if fakeDNS {
		config["fakedns"] = L{M{"ipPool": "198.18.0.0/15", "poolSize": 65535}, M{"ipPool": "fc00::/18", "poolSize": 65535}}
	}
	if isGroup {
		for _, r := range rules {
			rm := Obj(r)
			if Str(rm["outboundTag"]) == Tags["proxy"] {
				delete(rm, "outboundTag")
				rm["balancerTag"] = Tags["proxy"]
			}
		}
		Obj(config["routing"])["balancers"] = L{gBal}
		for k, v := range gWatch {
			config[k] = v
		}
	}
	for _, a := range in.Apps {
		if Str(a["mode"]) != "default" {
			warnings = append(warnings, "Правила по процессам: проверьте на вашей версии Xray на Windows, в некоторых релизах сопоставление ломалось при включённом снифинге.")
			break
		}
	}
	if in.BindAddress != "" {
		for _, o := range outbounds {
			p := Str(o["protocol"])
			if p != "freedom" && p != "blackhole" && p != "dns" {
				o["sendThrough"] = in.BindAddress
			}
		}
	}
	return &GenResult{Config: Clean(config).(M), Warnings: uniq(warnings), Meta: metaOf(s)}, nil
}
