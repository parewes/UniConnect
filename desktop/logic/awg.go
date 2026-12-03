package logic

import (
	"fmt"
	"math"
	"math/bits"
	"regexp"
	"strconv"
	"strings"
)

// AwgKeys — параметры обфускации AmneziaWG.
var AwgKeys = []string{"Jc", "Jmin", "Jmax", "S1", "S2", "S3", "S4", "H1", "H2", "H3", "H4", "I1", "I2", "I3", "I4", "I5"}

var reSec = regexp.MustCompile(`^\[(\w+)\]$`)
var reEndpoint = regexp.MustCompile(`^\[?([^\]]+?)\]?:(\d+)$`)

func splitList(v string) []string { return splitTrim(v, ",") }

// ParseWgConf — .conf WireGuard/AmneziaWG → сервер.
func ParseWgConf(text, nameHint string) (M, error) {
	iface := map[string]string{}
	var peers []map[string]string
	var cur map[string]string
	title := nameHint
	for _, raw := range re(`\r?\n`).Split(text, -1) {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			if title == "" {
				t := re(`^[#;]\s*`).ReplaceAllString(line, "")
				if r := []rune(t); len(r) > 60 {
					t = string(r[:60])
				}
				title = t
			}
			continue
		}
		if m := reSec.FindStringSubmatch(line); m != nil {
			switch strings.ToLower(m[1]) {
			case "interface":
				cur = iface
			case "peer":
				peers = append(peers, map[string]string{})
				cur = peers[len(peers)-1]
			default:
				cur = nil
			}
			continue
		}
		i := strings.Index(line, "=")
		if i < 0 || cur == nil {
			continue
		}
		cur[strings.ToLower(strings.TrimSpace(line[:i]))] = strings.TrimSpace(line[i+1:])
	}
	var peer map[string]string
	if len(peers) > 0 {
		peer = peers[0]
	}
	if iface["privatekey"] == "" || peer == nil || peer["publickey"] == "" || peer["endpoint"] == "" {
		return nil, fmt.Errorf("В конфиге должны быть PrivateKey, PublicKey пира и Endpoint.")
	}
	m := reEndpoint.FindStringSubmatch(peer["endpoint"])
	if m == nil {
		return nil, fmt.Errorf("Не понял Endpoint «%s», нужен вид адрес:порт.", peer["endpoint"])
	}
	awg := M{}
	for _, k := range AwgKeys {
		if v, ok := iface[strings.ToLower(k)]; ok {
			awg[k] = v
		}
	}
	obf := false
	for _, k := range []string{"Jc", "Jmin", "Jmax", "S1", "S2", "H1", "H2", "H3", "H4"} {
		if _, ok := awg[k]; ok {
			obf = true
		}
	}
	prefix, proto, label := "wg", "wireguard", "WireGuard"
	if obf {
		prefix, proto, label = "awg", "amneziawg", "AmneziaWG"
	}
	allowed := splitList(peer["allowedips"])
	if len(allowed) == 0 {
		allowed = []string{"0.0.0.0/0", "::/0"}
	}
	port, _ := strconv.Atoi(m[2])
	return M{
		"id": prefix + sha8(text), "name": OrS(title, label+" "+m[1]), "protocol": proto,
		"address": m[1], "port": port,
		"privateKey": iface["privatekey"], "publicKey": peer["publickey"], "presharedKey": peer["presharedkey"],
		"localAddresses": ToL(splitList(iface["address"])), "dns": ToL(splitList(iface["dns"])), "mtu": orNum(iface["mtu"], 1280),
		"allowedIps": ToL(allowed), "keepalive": orNum(peer["persistentkeepalive"], 25), "reserved": nil, "awg": awg,
	}, nil
}

func ip4ToInt(ip string) uint64 {
	var n uint64
	for _, o := range strings.Split(ip, ".") {
		v, _ := strconv.Atoi(o)
		n = n*256 + uint64(v)
	}
	return n
}
func intToIp4(n uint64) string {
	return fmt.Sprintf("%d.%d.%d.%d", (n>>24)&255, (n>>16)&255, (n>>8)&255, n&255)
}

// IPv4Complement — 0.0.0.0/0 без перечисленных адресов.
func IPv4Complement(excludes []string) []string {
	type rg struct{ a, b uint64 }
	ranges := []rg{{0, 0xFFFFFFFF}}
	for _, e := range excludes {
		parts := strings.SplitN(e, "/", 2)
		ip := parts[0]
		if !re(`^\d+\.\d+\.\d+\.\d+$`).MatchString(ip) {
			continue
		}
		l := 32
		if len(parts) == 2 {
			l, _ = strconv.Atoi(parts[1])
		}
		size := uint64(1) << uint(32-l)
		lo := ip4ToInt(ip) / size * size
		hi := lo + size - 1
		var next []rg
		for _, r := range ranges {
			if hi < r.a || lo > r.b {
				next = append(next, r)
				continue
			}
			if r.a < lo {
				next = append(next, rg{r.a, lo - 1})
			}
			if hi < r.b {
				next = append(next, rg{hi + 1, r.b})
			}
		}
		ranges = next
	}
	var out []string
	for _, r := range ranges {
		a, b := r.a, r.b
		for a <= b {
			size := uint64(1)
			for size < 1<<32 && a%(size*2) == 0 && size*2 <= b-a+1 {
				size *= 2
			}
			out = append(out, fmt.Sprintf("%s/%d", intToIp4(a), 32-bits.TrailingZeros64(size)))
			a += size
			if a == 0 {
				break
			}
		}
	}
	_ = math.Log2
	return out
}

// BuildAwgConf — конфиг для amneziawg.exe.
func BuildAwgConf(server M, endpoint string, allowedIps []string) string {
	lines := []string{"[Interface]", "PrivateKey = " + Str(server["privateKey"])}
	if la := StrList(server["localAddresses"]); len(la) > 0 {
		lines = append(lines, "Address = "+strings.Join(la, ", "))
	}
	dns := StrList(server["dns"])
	if len(dns) == 0 {
		dns = []string{"1.1.1.1", "1.0.0.1"}
	}
	lines = append(lines, "DNS = "+strings.Join(dns, ", "), "MTU = "+strconv.Itoa(orNum(server["mtu"], 1280)))
	awg := Obj(server["awg"])
	for _, k := range AwgKeys {
		if v, ok := awg[k]; ok && v != nil && Str(v) != "" {
			lines = append(lines, k+" = "+Str(v))
		}
	}
	allowed := allowedIps
	if len(allowed) == 0 {
		allowed = StrList(server["allowedIps"])
		if server["allowedIps"] == nil {
			allowed = []string{"0.0.0.0/0", "::/0"}
		}
	}
	host := endpoint
	if host == "" {
		a := Str(server["address"])
		if strings.Contains(a, ":") {
			a = "[" + a + "]"
		}
		host = a + ":" + Str(server["port"])
	}
	lines = append(lines, "", "[Peer]", "PublicKey = "+Str(server["publicKey"]))
	if Truthy(server["presharedKey"]) {
		lines = append(lines, "PresharedKey = "+Str(server["presharedKey"]))
	}
	lines = append(lines, "AllowedIPs = "+strings.Join(allowed, ", "), "Endpoint = "+host, "PersistentKeepalive = "+strconv.Itoa(orNum(server["keepalive"], 25)))
	return strings.Join(lines, "\r\n") + "\r\n"
}
