package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Маршруты — сервисы и программы, у которых свой путь через VPN. Они работают и когда основное подключение
// выключено кнопкой на главной: тогда всё остальное идёт напрямую, а маршруты — через свои серверы.

// под mu
func (b *Backend) routesOff() []string {
	set := b.settings()
	if !b.onlyGuard.Load() {
		return StrList(set["routesOff"])
	}
	var all []string // «только защита»: выключены все маршруты, выбор человека при этом не меняется
	for id := range Obj(set["serviceSets"]) {
		all = append(all, "set:"+id)
	}
	for _, a := range objs(b.state["apps"]) {
		all = append(all, "app:"+strings.ToLower(Str(a["exe"])))
	}
	return all
}

// под mu: наборы сервисов без выключенных ползунками
func (b *Backend) activeServiceSets(set M) M {
	off := b.routesOff()
	out := M{}
	for k, v := range Obj(set["serviceSets"]) {
		if !slices.Contains(off, "set:"+k) {
			out[k] = v
		}
	}
	return out
}

// под mu: наборы для конфига с маршрутами-селекторами — выключенные ползунком маршруты тоже (их переключает API),
// кроме «напрямую» и «блок»: их выключение меняет правила, тут без перезапуска не обойтись
func (b *Backend) switchServiceSets(set M) M {
	off := b.routesOff()
	out := M{}
	for k, v := range Obj(set["serviceSets"]) {
		t := Str(v)
		if !slices.Contains(off, "set:"+k) || t != "direct" && t != "block" {
			out[k] = v
		}
	}
	return out
}

// под mu: то же для программ — выключенные «через VPN» остаются (селектор), остальные выключенные убираются
func (b *Backend) switchApps(apps []M) []M {
	off := b.routesOff()
	var out []M
	for _, a := range apps {
		if !slices.Contains(off, "app:"+strings.ToLower(Str(a["exe"]))) || Str(a["mode"]) == "vpn" {
			out = append(out, a)
		}
	}
	return out
}

// под mu: правила программ без выключенных ползунками
func (b *Backend) activeApps(apps []M) []M {
	off := b.routesOff()
	var out []M
	for _, a := range apps {
		if !slices.Contains(off, "app:"+strings.ToLower(Str(a["exe"]))) {
			out = append(out, a)
		}
	}
	return out
}

// под mu: сколько маршрутов ведёт через VPN (наборы «через VPN»/свой сервер, программы «через VPN», привязки доменов)
func (b *Backend) routeCount() int {
	n := 0
	for _, v := range b.activeServiceSets(b.settings()) {
		if t := Str(v); t != "" && t != "direct" && t != "block" {
			n++
		}
	}
	for _, a := range b.activeApps(objs(b.state["apps"])) {
		if m := Str(a["mode"]); m == "proxy" || m == "vpn" {
			n++
		}
	}
	return n + len(Arr(Path(b.state, "profile", "serverBindings")))
}

// mainOffConfig — основное выключено: всё, что не попало в маршруты, и DNS — напрямую.
func mainOffConfig(cfg M) {
	if r := Obj(cfg["route"]); r != nil {
		r["final"] = "direct"
	}
	if d := Obj(cfg["dns"]); d != nil {
		for _, s := range objs(d["servers"]) {
			if Str(s["tag"]) == "dns-local" {
				d["final"] = "dns-local"
			}
		}
	}
}

// mainSwitchConfig — в конец правил маршрутов и DNS добавляется режим Clash «Routes»: в нём всё, что не попало
// в маршруты сервисов и программ, идёт напрямую и через DNS провайдера. Режим переключается без перезапуска.
func mainSwitchConfig(cfg M, mainOff bool) {
	if r := Obj(cfg["route"]); r != nil {
		// оба режима должны упоминаться в правилах, иначе ядро не даст на них переключиться
		r["rules"] = append(Arr(r["rules"]),
			M{"clash_mode": "Routes", "action": "route", "outbound": "direct"},
			M{"clash_mode": "Rule", "action": "route", "outbound": OrS(Str(r["final"]), "direct")})
	}
	if d := Obj(cfg["dns"]); d != nil {
		for _, s := range objs(d["servers"]) {
			if Str(s["tag"]) == "dns-local" {
				d["rules"] = append(Arr(d["rules"]), M{"clash_mode": "Routes", "action": "route", "server": "dns-local"})
			}
		}
	}
	exp := Obj(cfg["experimental"])
	if exp == nil {
		exp = M{}
		cfg["experimental"] = exp
	}
	api := Obj(exp["clash_api"])
	if api == nil {
		api = M{}
		exp["clash_api"] = api
	}
	api["default_mode"] = map[bool]string{true: "Routes", false: "Rule"}[mainOff]
}

// keepModes — правила, которые никогда не срабатывают (сайтов .invalid не бывает). Ядро узнаёт о режимах mainSwitchConfig при
// запуске, поэтому они есть и в остальных режимах: тогда «по правилам» включается и выключается без перезапуска.
func keepModes(cfg M) {
	if r := Obj(cfg["route"]); r != nil {
		for _, m := range []string{"Rule", "Routes"} {
			r["rules"] = append(Arr(r["rules"]), M{"clash_mode": m, "domain": L{"uniconnect.invalid"}, "action": "route", "outbound": "direct"})
		}
	}
}

// hostOfOutbound — адрес сервера в выходе ядра (для поиска того же сервера на других протоколах).
func hostOfOutbound(o M) string {
	switch Str(o["type"]) {
	case "xray":
		for _, x := range objs(o["outbounds"]) {
			for _, k := range []string{"vnext", "servers"} {
				for _, s := range objs(Path(x, "settings", k)) {
					return Str(s["address"])
				}
			}
		}
	case "clash":
		return Str(Path(o, "proxy", "server"))
	case "wireguard":
		for _, p := range objs(o["peers"]) {
			return Str(p["address"])
		}
	}
	return Str(o["server"])
}

var protoNames = map[string]string{"vless": "VLESS", "vmess": "VMess", "trojan": "Trojan", "hysteria2": "Hysteria2", "hysteria": "Hysteria", "tuic": "TUIC",
	"shadowsocks": "Shadowsocks", "wireguard": "WireGuard", "anytls": "AnyTLS", "xray": "Xray", "clash": "AmneziaWG/Clash", "naive": "Naive", "ssh": "SSH"}

// autoProtoConfig — автовыбор протокола: выбранный сервер и его «соседи» на том же адресе (другие протоколы)
// собираются в группу urltest. Ядро проверяет их раз в минуту и держится за рабочий; если он перестал
// отвечать — переходит на следующий. Возвращает названия протоколов в группе.
func joinNames(n []string) string { return strings.Join(uniqStr(n), ", ") }

var _ = fmt.Sprint

// SetHomeCountry — «Сайты моей страны — напрямую» ("" — выключить). Эти сайты и IP идут мимо VPN раньше
// остальных правил: банки, госуслуги и магазины открываются, даже если сервер VPN недоступен.
func (b *Backend) SetHomeCountry(cc string) (M, error) {
	c := HomeCountry(cc)
	if cc != "" && c == nil {
		return nil, fmt.Errorf("неизвестная страна %q", cc)
	}
	b.mu.Lock()
	p := Obj(b.state["profile"])
	if p == nil {
		b.mu.Unlock()
		return nil, errors.New("нет профиля маршрутизации")
	}
	dns := false
	if c == nil {
		delete(p, "home")
	} else {
		p["home"] = M{"cc": cc, "domains": c["domains"], "ips": c["ips"]}
		b.settings()["country"] = cc
		// Яндекс DNS хорош в России; из других стран он отвечал с перебоями — для прямых сайтов берём Cloudflare
		if cc != "ru" && PS(p, "localDns", "address") == "77.88.8.8" {
			p["localDns"] = M{"type": "DoU", "address": "1.1.1.1"}
			dns = true
		}
	}
	b.mu.Unlock()
	b.saveAndPush()
	switch {
	case c == nil:
		b.Log("Сайты своей страны напрямую: выключено.")
	default:
		b.Log(fmt.Sprintf("Сайты своей страны напрямую: %s (%s).", Str(c["name"]), strings.Join(append(StrList(c["domains"]), StrList(c["ips"])...), ", ")))
		if dns {
			b.Log("Локальный DNS для прямых сайтов: Cloudflare 1.1.1.1 вместо Яндекса.")
		}
	}
	b.reconnectIfOn(600, "изменились сайты своей страны")
	return M{"dns": dns}, nil
}
