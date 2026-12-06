package logic

import (
	"encoding/base64"
	"testing"
)

func TestLinkFixes(t *testing.T) {
	// IPv6 без скобок, имя с «100%» не ломает разбор
	s, err := ParseServerLink("trojan://pw@[2001:db8::1]:443#Speed 100%")
	if err != nil || Str(s["address"]) != "2001:db8::1" || Str(s["name"]) != "Speed 100%" {
		t.Fatalf("ipv6/name: %v %v", s, err)
	}
	// без порта — отказ
	if _, err := ParseServerLink("vless://u@host#x"); err == nil {
		t.Fatal("ожидалась ошибка без порта")
	}
	// Trojan без пароля
	if _, err := ParseServerLink("trojan://@host:443"); err == nil {
		t.Fatal("ожидалась ошибка без пароля")
	}
	// старый формат Shadowsocks
	old := "ss://" + base64.StdEncoding.EncodeToString([]byte("aes-256-gcm:secret@1.2.3.4:8388")) + "#old"
	s, err = ParseServerLink(old)
	if err != nil || Str(s["method"]) != "aes-256-gcm" || Str(s["password"]) != "secret" || Str(s["address"]) != "1.2.3.4" || Int(s["port"]) != 8388 {
		t.Fatalf("ss old: %v %v", s, err)
	}
	// Hysteria2: mport и pinSHA256
	s, err = ParseServerLink("hy2://pw@h.example:443?mport=20000-30000,40000&pinSHA256=ab:cd#h")
	if err != nil || len(Arr(s["serverPorts"])) != 2 || Str(s["pinSha256"]) != "ab:cd" {
		t.Fatalf("hy2: %v %v", s, err)
	}
	// Trojan без security=tls всё равно получает TLS в sing-box
	tr, _ := ParseServerLink("trojan://pw@h.example:443#t")
	var warns []string
	n := buildNativeNode(tr, "p", &warns, M{})
	if n == nil || Obj(n.obj["tls"]) == nil || Obj(n.obj["tls"])["enabled"] != true {
		t.Fatalf("trojan tls: %v", n)
	}
	// WireGuard: pre_shared_key и keepalive доходят до peer
	w, err := ParseServerLink("wireguard://PRIV@1.2.3.4:51820?publickey=PUB&presharedkey=PSK&keepalive=15#w")
	if err != nil {
		t.Fatal(err)
	}
	n = buildNativeNode(w, "w", &warns, M{})
	peer := Obj(Arr(n.obj["peers"])[0])
	if Str(peer["pre_shared_key"]) != "PSK" || Int(peer["persistent_keepalive_interval"]) != 15 {
		t.Fatalf("wg peer: %v", peer)
	}
}
