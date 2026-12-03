package app

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// DNS для прямых сайтов. Выбранный DNS (например, Яндекс 77.88.8.8 — с ним российские сайты получают
// «свои» адреса) по UDP:53 бывает закрыт сетью или провайдером — например, в некоторых сетях
// мобильного интернета. Тогда тот же DNS спрашиваем по DoT (853) или DoH (443): ответы те же, а эти порты
// обычно не режут. Итог запоминается для сети. При поднятом TUN порт 53 мимо туннеля закрыт strict_route,
// поэтому UDP там не проверить — берём запомненное, а DoT/DoH проверяем как есть.

var dnsTLSNames = map[string]string{
	"77.88.8.8": "common.dot.dns.yandex.net", "77.88.8.1": "common.dot.dns.yandex.net",
	"77.88.8.88": "safe.dot.dns.yandex.net", "77.88.8.2": "safe.dot.dns.yandex.net",
	"77.88.8.7": "family.dot.dns.yandex.net", "77.88.8.3": "family.dot.dns.yandex.net",
	"1.1.1.1": "cloudflare-dns.com", "1.0.0.1": "cloudflare-dns.com",
	"8.8.8.8": "dns.google", "8.8.4.4": "dns.google",
	"9.9.9.9": "dns.quad9.net", "149.112.112.112": "dns.quad9.net",
	"94.140.14.14": "dns.adguard-dns.com", "94.140.15.15": "dns.adguard-dns.com",
}

type dnsPlanEntry struct {
	mode string // udp | tls | https | cf
	at   time.Time
}

var (
	dnsPlanMu    sync.Mutex
	dnsPlanCache = map[string]dnsPlanEntry{}
	netKeyMu     sync.Mutex
	netKeyVal    string
	netKeyAt     time.Time
)

func currentNetKey() string {
	netKeyMu.Lock()
	defer netKeyMu.Unlock()
	if time.Since(netKeyAt) < time.Minute && netKeyVal != "" {
		return netKeyVal
	}
	netKeyVal, _ = detectNetwork()
	netKeyAt = time.Now()
	return netKeyVal
}

func dnsQuery(name string) []byte {
	id := uint16(time.Now().UnixNano())
	q := make([]byte, 12, 64)
	binary.BigEndian.PutUint16(q[0:], id)
	binary.BigEndian.PutUint16(q[2:], 0x0100)
	binary.BigEndian.PutUint16(q[4:], 1)
	for _, l := range bytes.Split([]byte(name), []byte(".")) {
		q = append(q, byte(len(l)))
		q = append(q, l...)
	}
	return append(q, 0, 0, 1, 0, 1)
}

func dnsAnswerOK(q, r []byte) bool {
	return len(r) >= 12 && r[0] == q[0] && r[1] == q[1] && r[3]&0x0f == 0 && binary.BigEndian.Uint16(r[6:]) > 0
}

// dotProbe — DNS-over-TLS (853) к ip с именем sni, мимо TUN. Мс или -1.
func dotProbe(ip, sni, local string, timeout time.Duration) int {
	d := &net.Dialer{Timeout: timeout}
	if local != "" {
		bindDirect(d, local, "tcp")
	}
	t0 := time.Now()
	c, err := tls.DialWithDialer(d, "tcp", net.JoinHostPort(ip, "853"), &tls.Config{ServerName: sni})
	if err != nil {
		return -1
	}
	defer c.Close()
	_ = c.SetDeadline(t0.Add(timeout))
	q := dnsQuery("ya.ru")
	msg := append([]byte{byte(len(q) >> 8), byte(len(q))}, q...)
	if _, err := c.Write(msg); err != nil {
		return -1
	}
	var l [2]byte
	if _, err := io.ReadFull(c, l[:]); err != nil {
		return -1
	}
	r := make([]byte, binary.BigEndian.Uint16(l[:]))
	if _, err := io.ReadFull(c, r); err != nil || !dnsAnswerOK(q, r) {
		return -1
	}
	return max(1, int(time.Since(t0).Milliseconds()))
}

// dohProbe — DNS-over-HTTPS (443, /dns-query) к ip с именем sni, мимо TUN. Мс или -1.
func dohProbe(ip, sni, local string, timeout time.Duration) int {
	d := &net.Dialer{Timeout: timeout}
	if local != "" {
		bindDirect(d, local, "tcp")
	}
	tr := &http.Transport{Proxy: nil, TLSClientConfig: &tls.Config{ServerName: sni},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return d.DialContext(ctx, network, net.JoinHostPort(ip, "443"))
		}}
	defer tr.CloseIdleConnections()
	q := dnsQuery("ya.ru")
	req, _ := http.NewRequest("POST", "https://"+sni+"/dns-query", bytes.NewReader(q))
	req.Header.Set("Content-Type", "application/dns-message")
	req.Header.Set("Accept", "application/dns-message")
	t0 := time.Now()
	res, err := (&http.Client{Timeout: timeout, Transport: tr}).Do(req)
	if err != nil {
		return -1
	}
	defer res.Body.Close()
	r, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	if res.StatusCode != 200 || !dnsAnswerOK(q, r) {
		return -1
	}
	return max(1, int(time.Since(t0).Milliseconds()))
}

// localDNSPlan — как ходить к DNS ld из этой сети. mode: udp (как настроено), tls, https, cf (Cloudflare DoH).
func (b *Backend) localDNSPlan(ld string) (string, string) {
	if net.ParseIP(ld) == nil || isPrivateIP(ld) {
		return "udp", ""
	}
	key := currentNetKey() + "|" + ld
	dnsPlanMu.Lock()
	e, ok := dnsPlanCache[key]
	dnsPlanMu.Unlock()
	if ok && time.Since(e.at) < 6*time.Hour {
		return e.mode, ""
	}
	tun := b.tunActive()
	phys := physicalAddress()
	save := func(m string) {
		dnsPlanMu.Lock()
		dnsPlanCache[key] = dnsPlanEntry{m, time.Now()}
		dnsPlanMu.Unlock()
	}
	if !tun && (dnsProbe(ld, "", 1200*time.Millisecond) > 0 || dnsProbe(ld, "", 1500*time.Millisecond) > 0) {
		save("udp")
		return "udp", ""
	}
	sni := dnsTLSNames[ld]
	if sni != "" {
		if dotProbe(ld, sni, phys, 2500*time.Millisecond) > 0 {
			save("tls")
			return "tls", fmt.Sprintf("DNS %s для прямых сайтов %s — спрашиваю его же по DNS-over-TLS (порт 853): ответы те же.", ld, map[bool]string{true: "по UDP не проверить при поднятом TUN", false: "не отвечает по UDP из этой сети"}[tun])
		}
		if dohProbe(ld, sni, phys, 3*time.Second) > 0 {
			save("https")
			return "https", fmt.Sprintf("DNS %s для прямых сайтов не отвечает по UDP из этой сети — спрашиваю его же по DNS-over-HTTPS: ответы те же.", ld)
		}
	}
	if tun { // UDP при TUN не проверить, DoT/DoH не вышло — оставляем как настроено
		return "udp", ""
	}
	save("cf")
	return "cf", fmt.Sprintf("DNS %s для прямых сайтов не отвечает из этой сети ни по UDP, ни по DoT/DoH — на это подключение взят Cloudflare 1.1.1.1 (DoH).", ld)
}

// applyLocalDNS меняет в конфиге сервер dns-local по плану.
func applyLocalDNS(cfg M, ld, mode string) {
	if mode == "udp" || mode == "" {
		return
	}
	for _, s := range objs(Path(cfg, "dns", "servers")) {
		if Str(s["tag"]) != "dns-local" {
			continue
		}
		for _, k := range []string{"type", "server", "server_port", "path", "tls", "headers"} {
			delete(s, k)
		}
		switch mode {
		case "tls":
			s["type"], s["server"], s["tls"] = "tls", ld, M{"enabled": true, "server_name": dnsTLSNames[ld]}
		case "https":
			s["type"], s["server"], s["path"], s["tls"] = "https", ld, "/dns-query", M{"enabled": true, "server_name": dnsTLSNames[ld]}
		case "cf":
			s["type"], s["server"], s["path"] = "https", "1.1.1.1", "/dns-query"
		}
	}
}

// dnsModeNow — как сейчас ходим к ld (из памяти, без проверок).
func (b *Backend) dnsModeNow(ld string) string {
	dnsPlanMu.Lock()
	defer dnsPlanMu.Unlock()
	return dnsPlanCache[currentNetKey()+"|"+ld].mode
}

func (b *Backend) forgetDNSPlan(ld string) {
	key := currentNetKey() + "|" + ld
	dnsPlanMu.Lock()
	delete(dnsPlanCache, key)
	dnsPlanMu.Unlock()
}
