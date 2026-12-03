package logic

import "testing"

// подписка вперемешку: ссылка, конфиг AmneziaWG, снова ссылка, ссылка awg://
func TestMixedSubscriptionAwg(t *testing.T) {
	text := "vless://11111111-2222-3333-4444-555555555555@1.2.3.4:443?security=tls&sni=a.com#One\n" +
		"[Interface]\nPrivateKey = cGhvbmVwaG9uZXBob25lcGhvbmVwaG9uZXBob25lcGg=\nAddress = 10.8.1.2/32\nJc = 4\nJmin = 40\nJmax = 70\nS1 = 0\nS2 = 0\nH1 = 1\nH2 = 2\nH3 = 3\nH4 = 4\n" +
		"[Peer]\nPublicKey = cGVlcnBlZXJwZWVycGVlcnBlZXJwZWVycGVlcnBlZXI=\nEndpoint = 5.6.7.8:51820\nAllowedIPs = 0.0.0.0/0\n" +
		"trojan://pass@9.9.9.9:443#Two\n" +
		"awg://cGhvbmVwaG9uZXBob25lcGhvbmVwaG9uZXBob25lcGg%3D@7.7.7.7:4444?publickey=cGVlcnBlZXJwZWVycGVlcnBlZXJwZWVycGVlcnBlZXI%3D&address=10.0.0.2/32&jc=3&jmin=10&jmax=50#AWG\n"
	r, err := ParseSubscriptionText(text)
	if err != nil {
		t.Fatal(err)
	}
	var protos []string
	for _, s := range r.Servers {
		protos = append(protos, Str(s["protocol"]))
	}
	if len(protos) != 4 || protos[0] != "vless" || protos[1] != "amneziawg" || protos[2] != "trojan" || protos[3] != "amneziawg" {
		t.Fatalf("servers: %v (skipped %d)", protos, r.Skipped)
	}
	if Str(Obj(r.Servers[3]["awg"])["Jc"]) != "3" {
		t.Fatalf("awg params: %v", r.Servers[3]["awg"])
	}
}
