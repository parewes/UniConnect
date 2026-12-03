package app

import (
	"encoding/base64"
	"testing"

	. "github.com/parewes/UniConnect/desktop/logic"
)

func TestWarpServerFrom(t *testing.T) {
	k, err := newWarpKeys()
	if err != nil || len(k.pub) != 44 || len(k.priv) != 44 {
		t.Fatalf("keys: %v %q %q", err, k.pub, k.priv)
	}
	cid := base64.StdEncoding.EncodeToString([]byte{1, 2, 3, 4})
	body := []byte(`{"id":"dev","token":"tok","config":{"client_id":"` + cid + `","peers":[{"public_key":"bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo="}],"interface":{"addresses":{"v4":"172.16.0.2","v6":"2606:4700::2"}}}}`)
	s, err := warpServerFrom(body, k, "")
	if err != nil {
		t.Fatal(err)
	}
	if Str(s["address"]) != "162.159.192.1" || Int(s["port"]) != 2408 || len(Arr(s["localAddresses"])) != 2 || Arr(s["reserved"])[2] != 3 {
		t.Fatalf("bad server: %v", s)
	}
	if _, _, err := parseWarpEndpoint("[2606:4700:d0::a29f:c001]:2408"); err != nil {
		t.Fatal(err)
	}
}
