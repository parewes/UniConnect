package logic

import "testing"

func TestOfficeVPNLinks(t *testing.T) {
	for link, want := range map[string]M{
		"openconnect://user:p%40ss@vpn.example/staff?group=Sales#Офис": {"protocol": "openconnect", "address": "vpn.example", "port": 443, "name": "Офис"},
		"ikev2://user:pass@vpn.example?remote-id=gw.example":           {"protocol": "ikev2", "address": "vpn.example", "port": 500, "name": "IKEv2 vpn.example"},
		"l2tp://user:pass@192.0.2.1?psk=secret#Old":                    {"protocol": "l2tp", "address": "192.0.2.1", "port": 500, "name": "Old"},
	} {
		s, err := ParseServerLink(link)
		if err != nil {
			t.Fatal(link, err)
		}
		for k, v := range want {
			if s[k] != v {
				t.Errorf("%s: %s = %v, ждали %v", link, k, s[k], v)
			}
		}
	}
	s, _ := ParseServerLink("openconnect://user:p%40ss@vpn.example/staff?group=Sales")
	if c := Obj(s["clash"]); c["password"] != "p@ss" || c["group"] != "Sales" || c["path"] != "/staff" {
		t.Error(c)
	}
	profile := "client\nremote vpn.example 443 tcp\nauth-user-pass\n<ca>\nCA\n</ca>\n"
	if _, err := ParseOvpn(profile, ""); err == nil {
		t.Error("имени и пароля нет, а сервер их спросит")
	}
	s, err := ParseOvpn(profile+"<auth-user-pass>\nuser\npass\n</auth-user-pass>\n", "")
	if err != nil {
		t.Fatal(err)
	}
	if c := Obj(s["clash"]); c["username"] != "user" || c["password"] != "pass" || c["proto"] != "tcp" || c["port"] != 443 {
		t.Error(c)
	}
}
