package app

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

func resolveV4(host string, timeout time.Duration) []string {
	if regexp.MustCompile(`^[0-9.]+$`).MatchString(host) {
		return []string{host}
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", host)
	if err != nil {
		return nil
	}
	var out []string
	for _, ip := range ips {
		out = append(out, ip.String())
	}
	return out
}

func isPortFree(port int) bool {
	l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		return false
	}
	l.Close()
	return true
}

func freePort(start int, taken map[int]bool) (int, error) { return freePortOr(start, taken, nil) }

// freePortOr — свободный порт; own — порты нашего работающего ядра, к запуску нового они освободятся.
func freePortOr(start int, taken, own map[int]bool) (int, error) {
	for p := start; p < start+200; p++ {
		if taken[p] {
			continue
		}
		if own[p] || isPortFree(p) {
			return p, nil
		}
	}
	return 0, fmt.Errorf("Не нашёл свободный порт рядом с %d", start)
}

func waitPort(port int, d time.Duration) bool {
	t0 := time.Now()
	for time.Since(t0) < d {
		c, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), 500*time.Millisecond)
		if err == nil {
			c.Close()
			return true
		}
		time.Sleep(120 * time.Millisecond)
	}
	return false
}

var reVirtual = regexp.MustCompile(`(?i)uniconnect|tun_|xray|wintun|sing-?box|\btun\b|\btap\b|tailscale|radmin|hamachi|zerotier|wireguard|amnezia|vpn|vethernet|vmware|virtualbox|hyper-v|loopback|pseudo|bluetooth|npcap|docker|wsl`)
var rePrivate = regexp.MustCompile(`^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.|127\.|169\.254\.)`)

func isPrivateIP(ip string) bool { return rePrivate.MatchString(ip) }

type iface struct {
	name, address string
	rank, index   int
}

func physicalInterfaces() []iface {
	var out []iface
	list, _ := net.Interfaces()
	for _, it := range list {
		if reVirtual.MatchString(it.Name) || it.Flags&net.FlagLoopback != 0 || it.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, _ := it.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok || ipn.IP.To4() == nil || strings.HasPrefix(ipn.IP.String(), "169.254.") {
				continue
			}
			ip := ipn.IP.String()
			r := 1
			if strings.HasPrefix(ip, "192.168.") {
				r = 3
			} else if isPrivateIP(ip) {
				r = 2
			}
			out = append(out, iface{it.Name, ip, r, it.Index})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].rank > out[j].rank })
	return out
}

func physicalAddress() string {
	if l := physicalInterfaces(); len(l) > 0 {
		return l[0].address
	}
	return ""
}

func lanAddresses() []string {
	out := []string{}
	for _, i := range physicalInterfaces() {
		out = append(out, i.address)
	}
	return out
}

// hasGlobalIPv6 — есть ли у компьютера настоящий IPv6 (без него DNS отдаёт только IPv4).
func hasGlobalIPv6() bool {
	list, _ := net.Interfaces()
	for _, it := range list {
		if regexp.MustCompile(`(?i)tun_uniconnect|wintun|singbox|utun`).MatchString(it.Name) {
			continue
		}
		addrs, _ := it.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok || ipn.IP.To4() != nil || ipn.IP.IsLoopback() {
				continue
			}
			s := ipn.IP.String()
			if regexp.MustCompile(`^[23]`).MatchString(s) && !regexp.MustCompile(`(?i)^2001:0?:`).MatchString(s) {
				return true
			}
		}
	}
	return false
}

type proxyResp struct {
	Status int
	Body   string
	Ms     int
}

// requestViaProxy — запрос через локальный HTTP-прокси ядра; ms — время до первого байта ответа.
func requestViaProxy(proxyPort int, rawURL, method string, headers map[string]string, body string, timeout time.Duration) (*proxyResp, error) {
	pu, _ := url.Parse("http://127.0.0.1:" + strconv.Itoa(proxyPort))
	tr := &http.Transport{Proxy: http.ProxyURL(pu), DisableKeepAlives: true, TLSClientConfig: &tls.Config{}}
	defer tr.CloseIdleConnections()
	cl := &http.Client{Transport: tr, Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if method == "" {
		method = "GET"
	}
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, rawURL, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "UniConnect")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	t0 := time.Now()
	var first time.Duration
	req = req.WithContext(httptrace.WithClientTrace(req.Context(), &httptrace.ClientTrace{GotFirstResponseByte: func() { first = time.Since(t0) }}))
	res, err := cl.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	return &proxyResp{Status: res.StatusCode, Body: string(b), Ms: int(first.Milliseconds())}, nil
}

// tcpPing — время установки TCP-соединения (мс) или -1.
func tcpPing(host string, port int, timeout time.Duration, local string) int {
	d := net.Dialer{Timeout: timeout}
	if local != "" {
		bindDirect(&d, local, "tcp")
	}
	t0 := time.Now()
	c, err := d.Dial("tcp", net.JoinHostPort(strings.Trim(host, "[]"), strconv.Itoa(port)))
	if err != nil {
		return -1
	}
	c.Close()
	return max(1, int(time.Since(t0).Milliseconds()))
}

var rePingOut = regexp.MustCompile(`(?i)time[=<]\s*(\d+(?:[.,]\d+)?)`)
var rePingOut2 = regexp.MustCompile(`(?i)[=<]\s*(\d+(?:[.,]\d+)?)\s*[^\s=<]*\s+TTL=`)

func parsePingOutput(t string) int {
	m := rePingOut.FindStringSubmatch(t)
	if m == nil {
		m = rePingOut2.FindStringSubmatch(t)
	}
	if m == nil {
		return -1
	}
	f, _ := strconv.ParseFloat(strings.Replace(m[1], ",", ".", 1), 64)
	return max(1, int(f+0.5))
}

func icmpPing(host string, timeout time.Duration, local string) int {
	ms := strconv.Itoa(int(timeout.Milliseconds()))
	var args []string
	if isWindows {
		args = []string{"-n", "1", "-w", ms}
		if local != "" {
			args = append(args, "-S", local)
		}
	} else {
		args = []string{"-c", "1", "-W", strconv.Itoa(int((timeout + 999*time.Millisecond) / time.Second))}
		if local != "" {
			args = append(args, "-I", local)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout+2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ping", append(args, host)...)
	hideWindow(cmd)
	out, _ := cmd.Output()
	return parsePingOutput(string(out))
}

// best — лучший результат из нескольких попыток (-1 — не ответил).
func best(fn func() int, attempts int) int {
	min := -1
	for i := 0; i < attempts; i++ {
		if v := fn(); v >= 0 && (min < 0 || v < min) {
			min = v
		}
	}
	return min
}

// httpGet — обычный запрос (подписки, загрузки).
func httpGet(rawURL string, headers map[string]string, timeout time.Duration) (*http.Response, error) {
	req, err := http.NewRequest("GET", rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "vpn-client")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	return (&http.Client{Timeout: timeout}).Do(req)
}

// isPublicIP — адрес в интернете (не локальный, не служебный, не мультикаст).
func isPublicIP(s string) bool {
	ip := net.ParseIP(s)
	if ip == nil || ip.IsUnspecified() || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsMulticast() {
		return false
	}
	return true
}
