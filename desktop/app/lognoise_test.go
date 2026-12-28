package app

import (
	"strings"
	"testing"
)

func TestDirectTimeoutsCollapsed(t *testing.T) {
	var d directFails
	hidden := []string{
		"+0300 2026-12-07 01:53:52 ERROR [3430015032 5.0s] connection: open connection to 203.0.113.7:443 using outbound/direct[direct]: dial tcp 203.0.113.7:443: i/o timeout",
		"+0300 2026-12-07 01:53:52 ERROR [239607916 5.0s] connection: open connection to 91.108.56.189:80 using outbound/direct[direct]: dial tcp 91.108.56.189:80: i/o timeout",
		`+0300 2026-12-07 01:53:52 ERROR [239607916 5.0s] inbound/http[in-http]: process connection from 127.0.0.1:54288: (open connection to 91.108.56.189:80 using outbound/direct[direct]: dial tcp 91.108.56.189:80: i/o timeout | Post "http://91.108.56.189/api": io: read/write on closed pipe)`,
	}
	for _, l := range hidden {
		if !d.add(l) {
			t.Fatalf("строка должна скрываться: %s", l)
		}
	}
	if d.count != 2 || d.telegram != 1 {
		t.Fatalf("count=%d telegram=%d, ждали 2 и 1", d.count, d.telegram)
	}
	// ошибка самого VPN-сервера остаётся в журнале
	if d.add("ERROR connection: open connection to example.com:443 using outbound/vless[proxy]: dial tcp 1.2.3.4:443: i/o timeout") {
		t.Fatal("ошибку выхода через VPN скрывать нельзя")
	}
	if !strings.Contains(d.summary(false), "Включите в Zapret сервис Telegram") {
		t.Fatal("в сводке нет подсказки про Telegram")
	}
	if s := d.summary(true); !strings.Contains(s, "WebSocket") || strings.Contains(s, "VPN.") {
		t.Fatalf("Telegram уже идёт через WebSocket, советовать VPN незачем: %s", s)
	}
}
