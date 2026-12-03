package logic

import (
	"errors"
	"fmt"
	"strings"
)

// Cores — ядра.
var Cores = []struct{ ID, Label string }{{"xray", "Xray"}, {"singbox", "sing-box"}, {"awg", "AmneziaWG"}, {"uni", "UniConnect Core"}}

func coreLabel(id string) string {
	for _, c := range Cores {
		if c.ID == id {
			return c.Label
		}
	}
	return id
}

var xrayProtocols = map[string]bool{"vless": true, "vmess": true, "trojan": true, "shadowsocks": true, "wireguard": true}
var singboxProtocols = map[string]bool{"vless": true, "vmess": true, "trojan": true, "shadowsocks": true, "hysteria2": true, "tuic": true, "wireguard": true, "socks": true}

// NeedsMihomo — сервер запускает mihomo внутри UniConnect Core.
func NeedsMihomo(s M) bool { return Truthy(s["clash"]) || Str(s["protocol"]) == "amneziawg" }

func isVVT(p string) bool { return p == "vless" || p == "vmess" || p == "trojan" }

// IsXhttp — XHTTP-транспорт.
func IsXhttp(s M) bool {
	n := PS(s, "stream", "network")
	return isVVT(Str(s["protocol"])) && (n == "xhttp" || n == "splithttp")
}

var xrayOnlyNet = map[string]string{"xhttp": "XHTTP", "splithttp": "XHTTP", "kcp": "mKCP", "mkcp": "mKCP", "xdrive": "XDRIVE"}

// XrayOnly — что из сервера умеет только Xray ("" — ничего).
func XrayOnly(s M) string {
	if s == nil || !isVVT(Str(s["protocol"])) {
		return ""
	}
	if Str(s["protocol"]) == "vless" && Truthy(s["encryption"]) {
		return "VLESS Encryption"
	}
	n := strings.ToLower(PS(s, "stream", "network"))
	if v := xrayOnlyNet[n]; v != "" {
		return v
	}
	if (n == "tcp" || n == "raw") && PS(s, "stream", "headerType") == "http" {
		return "RAW с HTTP-маскировкой"
	}
	return ""
}

// ChainOf — [выходной сервер, мост 1, мост 2…].
func ChainOf(server M, byID map[string]M, max int) ([]M, error) {
	if max == 0 {
		max = 3
	}
	chain := []M{server}
	seen := map[string]bool{Str(server["id"]): true}
	cur := server
	for Truthy(cur["via"]) {
		next := byID[Str(cur["via"])]
		if next == nil {
			return nil, fmt.Errorf("Мост для «%s» не найден. Выберите его заново на вкладке «Мосты и WARP».", Str(cur["name"]))
		}
		if seen[Str(next["id"])] {
			return nil, errors.New("Цепочка мостов замкнулась в кольцо.")
		}
		chain = append(chain, next)
		seen[Str(next["id"])] = true
		cur = next
		if len(chain) > max+1 {
			return nil, fmt.Errorf("Слишком длинная цепочка мостов (максимум %d).", max)
		}
	}
	return chain, nil
}

// WhyNot — "" если ядро справится, иначе причина.
func WhyNot(core string, server M, byID map[string]M) (string, error) {
	chain, err := ChainOf(server, byID, 3)
	if err != nil {
		return "", err
	}
	proto := Str(server["protocol"])
	if core == "awg" {
		if proto != "amneziawg" {
			return "движок AmneziaWG запускает только свои серверы", nil
		}
		if len(chain) > 2 {
			return "AmneziaWG поддерживает один мост", nil
		}
		if len(chain) == 2 {
			bp := Str(chain[1]["protocol"])
			if !xrayProtocols[bp] || bp == "wireguard" {
				return "мост для AmneziaWG должен быть сервером VLESS, VMess, Trojan или Shadowsocks", nil
			}
		}
		return "", nil
	}
	var mih M
	for _, s := range chain {
		if NeedsMihomo(s) {
			mih = s
			break
		}
	}
	if core == "uni" {
		if len(chain) > 1 && mih != nil {
			return strings.ToUpper(Str(mih["protocol"])) + " пока нельзя пустить через мост", nil
		}
		return "", nil
	}
	if mih != nil {
		if Str(mih["protocol"]) == "amneziawg" {
			return "AmneziaWG работает в UniConnect Core или своим движком", nil
		}
		return strings.ToUpper(Str(mih["protocol"])) + " работает только в UniConnect Core", nil
	}
	if Truthy(server["group"]) && core != "xray" {
		return "автовыбор из JSON-подписки работает в Xray", nil
	}
	if Truthy(server["group"]) && len(chain) > 1 {
		return "автовыбор из JSON-подписки нельзя пустить через мост", nil
	}
	for _, s := range chain[1:] {
		if Truthy(s["group"]) {
			return "сервер с автовыбором нельзя использовать как мост", nil
		}
	}
	if Truthy(server["group"]) {
		return "", nil
	}
	for _, s := range chain {
		p := Str(s["protocol"])
		if core == "xray" {
			if !xrayProtocols[p] {
				return strings.ToUpper(p) + " не поддерживается в Xray", nil
			}
			if p == "wireguard" && len(chain) > 1 {
				return "WARP/WireGuard в цепочке мостов работает только в sing-box", nil
			}
			if Truthy(s["shadowTls"]) {
				return "ShadowTLS работает только в sing-box", nil
			}
			if n := PS(s, "plugin", "name"); n != "" {
				return "Плагин Shadowsocks " + n + " работает только в sing-box", nil
			}
		} else {
			if !singboxProtocols[p] {
				return strings.ToUpper(p) + " не поддерживается в sing-box", nil
			}
			if x := XrayOnly(s); x != "" {
				return x + " работает только в Xray (sing-box его не умеет)", nil
			}
		}
	}
	return "", nil
}

// HybridPlan — WARP/WireGuard через мост на XHTTP: вспомогательный Xray держит мост.
func HybridPlan(server M, byID map[string]M) (exit, bridge M) {
	chain, err := ChainOf(server, byID, 3)
	if err != nil || len(chain) != 2 {
		return nil, nil
	}
	exit, bridge = chain[0], chain[1]
	bp := Str(bridge["protocol"])
	if Str(exit["protocol"]) != "wireguard" || bp == "wireguard" || !xrayProtocols[bp] || !IsXhttp(bridge) {
		return nil, nil
	}
	return exit, bridge
}

// UniAvailable — своё ядро есть в программе.
var UniAvailable = false

// EnginesFor — какие ядра умеют сервер.
func EnginesFor(server M, byID map[string]M) []string {
	var out []string
	for _, c := range Cores {
		if c.ID == "uni" && !UniAvailable {
			continue
		}
		why, err := WhyNot(c.ID, server, byID)
		if err != nil {
			return nil
		}
		if why == "" {
			out = append(out, c.ID)
		}
	}
	return out
}

// PickCore — какое ядро запустит сервер. pref: auto | xray | singbox | uni.
func PickCore(server M, byID map[string]M, pref string, installed map[string]bool) (string, error) {
	if Str(server["protocol"]) == "amneziawg" {
		pref = "auto"
	}
	can := EnginesFor(server, byID)
	if _, err := ChainOf(server, byID, 3); err != nil {
		return "", err
	}
	explain := func() string {
		var p []string
		for _, c := range Cores {
			w, _ := WhyNot(c.ID, server, byID)
			if w == "" {
				w = "подходит"
			}
			p = append(p, c.Label+": "+w)
		}
		return strings.Join(p, "; ")
	}
	if pref == "auto" || pref == "uni" || pref == "" {
		if installed["uni"] {
			if w, _ := WhyNot("uni", server, byID); w == "" {
				return "uni", nil
			}
		}
	}
	if pref == "uni" {
		pref = "auto"
	}
	if pref == "xray" || pref == "singbox" {
		if w, _ := WhyNot(pref, server, byID); w != "" {
			return "", fmt.Errorf("Выбрано ядро %s, но %s. Переключите ядро на «Авто» в Настройки → Ядра.", coreLabel(pref), w)
		}
		if !installed[pref] {
			return "", fmt.Errorf("Ядро %s не установлено. Скачайте его в Настройки → Ядра.", coreLabel(pref))
		}
		return pref, nil
	}
	if len(can) == 0 {
		return "", fmt.Errorf("Этот сервер не получится запустить ни одним ядром. %s", explain())
	}
	for _, c := range can {
		if installed[c] {
			return c, nil
		}
	}
	return "", fmt.Errorf("Для этого сервера нужно ядро %s. Скачайте его в Настройки → Ядра.", coreLabel(can[0]))
}
