package app

import (
	"bufio"
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Всё ниже работает на 127.0.0.1: вместо Telegram — подставной сервер, в интернет тесты не ходят.

// tgClient — начало соединения, как его делает Telegram Desktop без прокси, и шифр для следующих пакетов.
func tgClient(proto uint32, dc int) (hello []byte, enc cipher.Stream) {
	h := make([]byte, 64)
	for {
		_, _ = rand.Read(h)
		if h[0] != 0xef && h[0] != 0x16 && !tgForeign(h) {
			break
		}
	}
	block, _ := aes.NewCipher(h[8:40])
	enc = cipher.NewCTR(block, h[40:56])
	plain := bytes.Clone(h)
	binary.LittleEndian.PutUint32(plain[56:], proto)
	binary.LittleEndian.PutUint16(plain[60:], uint16(int16(dc)))
	out := make([]byte, 64)
	enc.XORKeyStream(out, plain)
	copy(h[56:], out[56:])
	return h, enc
}

func tgPacket(proto uint32, body []byte) []byte {
	if proto == tgAbridged {
		if n := len(body) / 4; n < 0x7f {
			return append([]byte{byte(n)}, body...)
		} else {
			return append([]byte{0x7f, byte(n), byte(n >> 8), byte(n >> 16)}, body...)
		}
	}
	return append(binary.LittleEndian.AppendUint32(nil, uint32(len(body))), body...)
}

func TestTgHelloAndSplit(t *testing.T) {
	if tgDomains[0] != "pclead.co.uk" || len(tgDomains) != 20 {
		t.Fatalf("домены запасного пути: %v", tgDomains)
	}
	for _, d := range tgDomains {
		if !reDomainOK.MatchString(d) {
			t.Errorf("домен %q", d)
		}
	}
	for _, proto := range []uint32{tgAbridged, tgIntermediate, tgPadded} {
		for _, dc := range []int{2, -4, 203, -1} {
			hello, enc := tgClient(proto, dc)
			x, ok := parseTgHello(hello)
			if !ok || x.proto != proto || x.dc != max(dc, -dc) || x.media != (dc < 0) {
				t.Fatalf("proto %x dc %d: разобрано %+v %v", proto, dc, x.tgKey, ok)
			}
			var want [][]byte
			var stream []byte
			for _, n := range []int{40, 4, 1024, 508, 70000, 12, 300000} {
				body := make([]byte, n)
				_, _ = rand.Read(body)
				p := tgPacket(proto, body)
				enc.XORKeyStream(p, p)
				want = append(want, p)
				stream = append(stream, p...)
			}
			s := &tgSplitter{proto: x.proto, dec: x.dec}
			var got [][]byte
			for i, step := 0, 1; i < len(stream); step = step*3%4099 + 1 { // куски произвольной длины, в том числе по байту
				j := min(len(stream), i+step)
				for _, p := range s.feed(bytes.Clone(stream[i:j])) {
					got = append(got, bytes.Clone(p))
				}
				i = j
			}
			if len(got) != len(want) || len(s.flush()) != 0 {
				t.Fatalf("proto %x: пакетов %d, ожидал %d", proto, len(got), len(want))
			}
			for i := range want {
				if !bytes.Equal(got[i], want[i]) {
					t.Fatalf("proto %x: пакет %d изменился", proto, i)
				}
			}
		}
	}
	if _, ok := parseTgHello(bytes.Repeat([]byte{7}, 64)); ok {
		t.Error("случайные байты приняты за Telegram")
	}
	// непонятный поток не теряется и не задерживается
	hello, enc := tgClient(tgIntermediate, 2)
	x, _ := parseTgHello(hello)
	bad := make([]byte, 100)
	enc.XORKeyStream(bad, bad) // длина 0 — это не пакет
	s := &tgSplitter{proto: x.proto, dec: x.dec}
	if out := bytes.Join(s.feed(bad), nil); !bytes.Equal(out, bad) || len(s.feed([]byte{1, 2, 3})) != 1 {
		t.Error("непонятный поток должен идти как есть")
	}
}

// fakeTg — вход WebSocket: проверяет запрос и кадры, отвечает на каждый пакет его же содержимым задом наперёд.
type fakeTg struct {
	ln     net.Listener
	cert   *tls.Certificate
	mu     sync.Mutex
	hosts  []string
	names  []string // SNI
	hellos [][]byte
	frames [][]byte
	status int  // ответ вместо 101
	mute   bool // принял WebSocket и молчит
	pongs  atomic.Int32
	opened atomic.Int32
}

func newFakeTg(t *testing.T, cert *tls.Certificate) *fakeTg {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeTg{ln: ln, cert: cert}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go f.serve(c)
		}
	}()
	return f
}

func (f *fakeTg) addr() string { return f.ln.Addr().String() }

func (f *fakeTg) serve(c net.Conn) {
	defer c.Close()
	if f.cert != nil {
		c = tls.Server(c, &tls.Config{GetCertificate: func(h *tls.ClientHelloInfo) (*tls.Certificate, error) {
			f.mu.Lock()
			f.names = append(f.names, h.ServerName)
			f.mu.Unlock()
			return f.cert, nil
		}})
	}
	r := bufio.NewReader(c)
	req, err := http.ReadRequest(r)
	if err != nil {
		return
	}
	f.mu.Lock()
	f.hosts = append(f.hosts, req.Host)
	status, mute := f.status, f.mute
	f.mu.Unlock()
	if status != 0 {
		fmt.Fprintf(c, "HTTP/1.1 %d Nope\r\nContent-Length: 0\r\n\r\n", status)
		return
	}
	if req.URL.Path != "/apiws" || req.Header.Get("Sec-WebSocket-Protocol") != "binary" || req.Header.Get("Upgrade") != "websocket" {
		return
	}
	sum := sha1.Sum([]byte(req.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	fmt.Fprintf(c, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\nSec-WebSocket-Protocol: binary\r\n\r\n", base64.StdEncoding.EncodeToString(sum[:]))
	f.opened.Add(1)
	first := true
	for {
		op, p, ok := readFrame(r)
		if !ok || op == 8 {
			return
		}
		if op == 10 {
			f.pongs.Add(1)
			continue
		}
		f.mu.Lock()
		if first {
			f.hellos = append(f.hellos, p)
		} else {
			f.frames = append(f.frames, p)
		}
		f.mu.Unlock()
		if first || mute {
			first = false
			continue
		}
		slices.Reverse(p)
		half := len(p) / 2
		_, _ = c.Write(serverFrame(9, true, []byte("ping")))
		_, _ = c.Write(serverFrame(2, false, p[:half])) // ответ частями, между ними служебный кадр
		_, _ = c.Write(serverFrame(9, true, nil))
		_, _ = c.Write(serverFrame(0, true, p[half:]))
	}
}

func serverFrame(op byte, fin bool, p []byte) []byte {
	b := []byte{op}
	if fin {
		b[0] |= 0x80
	}
	switch {
	case len(p) < 126:
		b = append(b, byte(len(p)))
	case len(p) < 1<<16:
		b = binary.BigEndian.AppendUint16(append(b, 126), uint16(len(p)))
	default:
		b = binary.BigEndian.AppendUint64(append(b, 127), uint64(len(p)))
	}
	return append(b, p...)
}

func readFrame(r io.Reader) (op byte, p []byte, ok bool) {
	h := make([]byte, 8)
	if _, err := io.ReadFull(r, h[:2]); err != nil || h[0]&0x80 == 0 || h[1]&0x80 == 0 { // клиент обязан ставить маску
		return 0, nil, false
	}
	op = h[0] & 15
	n := int(h[1] & 0x7f)
	if n == 126 {
		_, _ = io.ReadFull(r, h[:2])
		n = int(binary.BigEndian.Uint16(h))
	} else if n == 127 {
		_, _ = io.ReadFull(r, h)
		n = int(binary.BigEndian.Uint64(h))
	}
	m := make([]byte, 4)
	_, _ = io.ReadFull(r, m)
	p = make([]byte, n)
	_, err := io.ReadFull(r, p)
	for i := range p {
		p[i] ^= m[i%4]
	}
	return op, p, err == nil
}

func testTg(t *testing.T, paths ...tgPath) (*tgWS, int) {
	x := &tgWS{log: func(s string) { t.Log(s) }, push: func() {}, step: 60 * time.Millisecond, one: 2 * time.Second, all: 4 * time.Second,
		opts: tgOpts{cf: true, vpn: true}, vpn: func() int { return 0 },
		dial: func(ctx context.Context, a string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp4", a)
		},
		paths: func(tgKey, tgOpts) []tgPath { return paths }}
	x.init()
	port, err := x.listen()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(x.close)
	return x, port
}

// socksDial — соединение через вход SOCKS5 (так к мосту обращается ядро).
func socksDial(port int, dst string) (net.Conn, byte, error) {
	c, err := net.Dial("tcp4", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		return nil, 0, err
	}
	_ = c.SetDeadline(time.Now().Add(15 * time.Second))
	ap := netip.MustParseAddrPort(dst)
	ip := ap.Addr().As4()
	_, _ = c.Write([]byte{5, 1, 0})
	b := make([]byte, 10)
	if _, err = io.ReadFull(c, b[:2]); err != nil {
		return nil, 0, err
	}
	_, _ = c.Write(binary.BigEndian.AppendUint16(append([]byte{5, 1, 0, 1}, ip[:]...), ap.Port()))
	if _, err = io.ReadFull(c, b); err != nil {
		return nil, 0, err
	}
	return c, b[1], nil
}

// talk — один обмен: пакет туда, ответ обратно.
func talk(t *testing.T, c net.Conn, proto uint32, enc cipher.Stream, n int) {
	t.Helper()
	body := make([]byte, n)
	_, _ = rand.Read(body)
	p := tgPacket(proto, body)
	enc.XORKeyStream(p, p)
	if _, err := c.Write(p); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(p))
	if _, err := io.ReadFull(c, got); err != nil {
		t.Fatalf("нет ответа: %v", err)
	}
	slices.Reverse(got)
	if !bytes.Equal(got, p) {
		t.Fatal("ответ изменился по дороге")
	}
}

func testCert(t *testing.T, name string) (*tls.Certificate, *x509.CertPool) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	crt, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(crt)
	return &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pool
}

const tgDC2 = "149.154.167.51:443"

func TestTgBridge(t *testing.T) {
	cert, pool := testCert(t, "*.web.telegram.org")
	f := newFakeTg(t, cert)
	x, port := testTg(t, tgPath{id: "ws2", kind: "ws", addr: f.addr(), host: "kws2.web.telegram.org", tls: true})
	x.roots = pool
	for _, proto := range []uint32{tgAbridged, tgIntermediate, tgPadded} {
		c, code, err := socksDial(port, tgDC2)
		if err != nil || code != 0 {
			t.Fatal(code, err)
		}
		hello, enc := tgClient(proto, 2)
		_, _ = c.Write(hello)
		for _, n := range []int{40, 600, 90000, 16} {
			talk(t, c, proto, enc, n)
		}
		c.Close()
		f.mu.Lock()
		if !bytes.Equal(f.hellos[len(f.hellos)-1], hello) || len(f.frames) != 4 || f.hosts[0] != "kws2.web.telegram.org" || f.names[0] != "kws2.web.telegram.org" {
			t.Fatalf("сервер получил: кадров %d, %v %v", len(f.frames), f.hosts, f.names)
		}
		f.frames = nil
		f.mu.Unlock()
	}
	if f.pongs.Load() == 0 {
		t.Error("на ping нужно отвечать")
	}
	if p := x.public(); jsonStr(p["via"]) != `["ws"]` || p["error"] != "" {
		t.Errorf("состояние: %v", p)
	}
	// чужой адрес: этот вход — не общий прокси
	if c, code, err := socksDial(port, "203.0.113.5:443"); err != nil || code == 0 {
		t.Errorf("чужой адрес принят: %v %v", code, err)
	} else {
		c.Close()
	}
}

// Имя в TLS чужое, но сертификат обязан быть у Telegram.
func TestTgFront(t *testing.T) {
	good, pool := testCert(t, "*.web.telegram.org")
	f := newFakeTg(t, good)
	p := tgPath{id: "frontws2", kind: "ws", addr: f.addr(), host: "kws2.web.telegram.org", sni: tgFrontSNI, tls: true}
	x, _ := testTg(t, p)
	x.roots = pool
	l, err := x.open(context.Background(), p, netip.AddrPort{})
	if err != nil {
		t.Fatal(err)
	}
	l.close()
	if f.names[0] != tgFrontSNI || f.hosts[0] != "kws2.web.telegram.org" {
		t.Error(f.names, f.hosts)
	}
	other, pool2 := testCert(t, "example.com")
	f2 := newFakeTg(t, other)
	p.addr, x.roots = f2.addr(), pool2
	if l, err = x.open(context.Background(), p, netip.AddrPort{}); err == nil {
		l.close()
		t.Error("чужой сертификат принят")
	}
	x.roots = pool // сертификат с нужным именем, но не от доверенного центра
	fake, _ := testCert(t, "*.web.telegram.org")
	f3 := newFakeTg(t, fake)
	p.addr = f3.addr()
	if l, err = x.open(context.Background(), p, netip.AddrPort{}); err == nil {
		l.close()
		t.Error("поддельный сертификат принят")
	}
}

// Прямой вход молчит, первый запасной отвечает отказом, второй работает. Telegram ждать не любит: первые соединения он
// бросает, но найденный путь пригождается следующим.
func TestTgFallback(t *testing.T) {
	hole, _ := net.Listen("tcp4", "127.0.0.1:0") // принимает и молчит
	defer hole.Close()
	no, ok := newFakeTg(t, nil), newFakeTg(t, nil)
	no.status = 502
	x, port := testTg(t, tgPath{id: "ws2", kind: "ws", addr: hole.Addr().String(), host: "kws2.web.telegram.org"},
		tgPath{id: "cf:a", kind: "cf", addr: no.addr(), host: "kws2.a", tls: false}, tgPath{id: "cf:b", kind: "cf", addr: ok.addr(), host: "kws2.b", tls: false})
	hello, _ := tgClient(tgAbridged, 2)
	c, _, _ := socksDial(port, tgDC2)
	_, _ = c.Write(hello)
	time.Sleep(20 * time.Millisecond)
	c.Close() // не дождался
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		x.mu.Lock()
		n := len(x.idle[tgKey{2, false}])
		x.mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if ok.opened.Load() != 1 {
		t.Fatal("путь не найден, пока Telegram не ждал")
	}
	t0 := time.Now()
	c, _, _ = socksDial(port, tgDC2)
	hello, enc := tgClient(tgAbridged, 2)
	_, _ = c.Write(hello)
	talk(t, c, tgAbridged, enc, 64)
	if ok.opened.Load() != 1 || time.Since(t0) > 500*time.Millisecond {
		t.Errorf("готовое соединение не пригодилось: открыто %d, %v", ok.opened.Load(), time.Since(t0))
	}
	c.Close()
	c, _, _ = socksDial(port, tgDC2) // дальше — сразу по рабочему пути
	hello, enc = tgClient(tgAbridged, 2)
	_, _ = c.Write(hello)
	talk(t, c, tgAbridged, enc, 64)
	c.Close()
	if o := x.order(tgKey{2, false}); len(o) == 0 || o[0].id != "cf:b" {
		t.Errorf("последний рабочий путь должен быть первым: %v", o)
	}
	if p := x.public(); jsonStr(p["via"]) != `["cf"]` {
		t.Errorf("состояние: %v", p)
	}
	// запасной путь запретили: он забыт и больше не используется
	x.paths = func(k tgKey, o tgOpts) []tgPath { return tgPaths(k, o) }
	x.allowCF(false)
	for _, p := range x.order(tgKey{2, true}) {
		if p.kind == "cf" {
			t.Errorf("запасной путь выключен: %v", p)
		}
	}
	if x.good[tgKey{2, false}] != "" {
		t.Error("запрещённый путь остался рабочим")
	}
}

// Путь открылся, а Telegram по нему молчит — следующая попытка идёт другим.
func TestTgMutePath(t *testing.T) {
	mute, ok := newFakeTg(t, nil), newFakeTg(t, nil)
	mute.mute = true
	x, port := testTg(t, tgPath{id: "ws2", kind: "ws", addr: mute.addr(), host: "a"}, tgPath{id: "cf:b", kind: "cf", addr: ok.addr(), host: "b"})
	c, _, _ := socksDial(port, tgDC2)
	hello, _ := tgClient(tgAbridged, 2)
	_, _ = c.Write(hello)
	time.Sleep(4200 * time.Millisecond) // столько Telegram ждёт ответа
	c.Close()
	for i := 0; i < 100 && x.order(tgKey{2, false})[0].id == "ws2"; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	c, _, _ = socksDial(port, tgDC2)
	hello, enc := tgClient(tgAbridged, 2)
	_, _ = c.Write(hello)
	talk(t, c, tgAbridged, enc, 64)
	c.Close()
}

// Сайт и обновления (TLS), HTTP и всё незнакомое идут напрямую по исходному адресу.
func TestTgPassThrough(t *testing.T) {
	ln, _ := net.Listen("tcp4", "127.0.0.1:0")
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); _, _ = io.Copy(c, c) }()
		}
	}()
	x, port := testTg(t)
	var asked []string
	var mu sync.Mutex
	x.dial = func(ctx context.Context, a string) (net.Conn, error) {
		mu.Lock()
		asked = append(asked, a)
		mu.Unlock()
		return net.Dial("tcp4", ln.Addr().String())
	}
	for _, first := range []string{"\x16\x03\x01\x02\x00\x01", "GET / HTTP/1.1\r\n\r\n", "\x01\x02\x03\x04\x05short", strings.Repeat("z", 100)} {
		c, _, err := socksDial(port, "149.154.167.99:443")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = c.Write([]byte(first))
		got := make([]byte, len(first))
		if _, err := io.ReadFull(c, got); err != nil || string(got) != first {
			t.Errorf("%q: %q %v", first, got, err)
		}
		c.Close()
	}
	if strings.Join(uniqStr(asked), ",") != "149.154.167.99:443" {
		t.Error(asked)
	}
}

func TestTgOrder(t *testing.T) {
	x, _ := testTg(t)
	x.paths = tgPaths
	x.vpn = func() int { return 1 }
	kinds := func(k tgKey) string {
		var out []string
		for _, p := range x.order(k) {
			if len(out) == 0 || out[len(out)-1] != p.kind {
				out = append(out, p.kind)
			}
		}
		return strings.Join(out, " ")
	}
	if s := kinds(tgKey{2, true}); s != "ws cf vpn cf tcp" {
		t.Error(s)
	}
	x.vpn = func() int { return 0 }
	if s := kinds(tgKey{5, false}); s != "ws cf tcp" {
		t.Error(s)
	}
	for _, p := range x.order(tgKey{4, false}) {
		if p.kind == "ws" && (p.addr != tgWSAddr || p.host != "kws4.web.telegram.org") {
			t.Error(p)
		}
	}
	x.mark(tgKey{2, false}, tgPath{id: "cf80:" + tgDomains[3], kind: "cf"}) // домен сработал для одного дата-центра — первый среди запасных и для других
	if o := x.order(tgKey{5, false}); o[1].id != "cf80:"+tgDomains[3] {
		t.Error(o[1])
	}
}

func TestTgPrograms(t *testing.T) {
	z := normalizeZapret(M{"enabled": true, "presets": M{"telegram": true}})
	if z["tgws"] != true || z["tgwsCf"] != true {
		t.Error("для старых настроек путь должен быть включён сам")
	}
	if e, vpn := tgPrograms(z, nil); len(e) != 4 || !vpn {
		t.Error(e, vpn)
	}
	if e, vpn := tgPrograms(z, []M{{"exe": "telegram.exe", "mode": "vpn"}, {"exe": "AyuGram.exe", "mode": "direct"}}); slices.Contains(e, "Telegram.exe") || len(e) != 3 || vpn {
		t.Error("свой выбор в «Приложениях» важнее", e, vpn)
	}
	for _, off := range []M{{"enabled": false}, {"bypassVpn": false}, {"tgws": false}, {"presets": M{"telegram": false}}} {
		if e, _ := tgPrograms(normalizeZapret(Merge(CopyM(z), off)), nil); len(e) != 0 {
			t.Error(off, e)
		}
	}
	// кнопка VPN не останавливает ядро, пока Telegram идёт через него
	b := testBackend(t, M{"zapret": z, "servers": L{M{"id": "a", "address": "192.0.2.1"}}, "settings": Merge(defaultSettings(), M{"warmCore": false})})
	if !b.keepRoutes() {
		t.Error("ядро нужно Telegram")
	}
	b.state["zapret"] = normalizeZapret(M{"enabled": true})
	if b.keepRoutes() {
		t.Error("без Telegram ядро держать незачем")
	}
}

func tgGenInput(port int, exes []string) GenInput {
	return GenInput{Strict: true, Uni: true, RouteSwitch: true, MainOff: true, Profile: DefaultProfile(), SelectedServerID: "a",
		Servers:           []M{{"id": "a", "name": "A", "protocol": "shadowsocks", "address": "192.0.2.1", "port": 8388, "method": "aes-128-gcm", "password": "x"}},
		AvailableRuleSets: map[string]bool{}, Apps: []M{{"exe": exes[0], "mode": "direct"}},
		Telegram: &TelegramWS{Port: port, Exes: exes, Nets: tgNets(), Domains: tgDomains},
		Settings: M{"mode": "rules", "tun": M{"enabled": false}, "forceDirect": M{"domains": L{"telegram.org"}, "ips": L{"149.154.160.0/20"}}, "blockQuic": true}}
}

// Настоящее ядро: соединение программы с адресом Telegram приходит в мост, а чужое — нет. TUN не нужен: вход — SOCKS.
// Запуск: UNICONNECT_CORE=<путь к uniconnect-core.exe> go test ./app -run TgCore
func TestTgCore(t *testing.T) {
	bin := os.Getenv("UNICONNECT_CORE")
	if bin == "" {
		t.Skip("не задан UNICONNECT_CORE")
	}
	f := newFakeTg(t, nil)
	x, port := testTg(t, tgPath{id: "ws2", kind: "ws", addr: f.addr(), host: "kws2.web.telegram.org"})
	var direct atomic.Int32
	x.dial = func(ctx context.Context, a string) (net.Conn, error) {
		if a != f.addr() {
			direct.Add(1)
			return nil, io.EOF
		}
		return (&net.Dialer{}).DialContext(ctx, "tcp4", a)
	}
	socks, err := freePort(28100, nil)
	if err != nil {
		t.Fatal(err)
	}
	self, _ := os.Executable()
	in := tgGenInput(port, []string{filepath.Base(self)})
	in.Settings["systemProxy"] = M{"enabled": true, "socksPort": socks, "httpPort": socks + 1, "listen": "127.0.0.1"}
	in.Settings["logLevel"] = "debug"
	gen, err := GenerateSingboxConfig(in)
	if err != nil {
		t.Fatal(err)
	}
	mainSwitchConfig(gen.Config, true)
	data, _ := json.MarshalIndent(gen.Config, "", " ")
	dir := t.TempDir()
	file := filepath.Join(dir, "c.json")
	_ = os.WriteFile(file, data, 0o644)
	var out bytes.Buffer
	var omu sync.Mutex
	cmd := exec.Command(bin, "run", "-c", file, "-D", dir)
	cmd.Stdout, cmd.Stderr = lockedWriter{&omu, &out}, lockedWriter{&omu, &out}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	logs := func() string { omu.Lock(); defer omu.Unlock(); return out.String() }
	if !waitPort(socks, 10*time.Second) {
		t.Fatalf("ядро не запустилось:\n%s", logs())
	}
	c, code, err := socksDial(socks, tgDC2)
	if err != nil || code != 0 {
		t.Fatalf("%v %v\n%s", code, err, logs())
	}
	hello, enc := tgClient(tgPadded, 2)
	p := tgPacket(tgPadded, make([]byte, 40))
	enc.XORKeyStream(p, p)
	t0 := time.Now()
	_, _ = c.Write(append(bytes.Clone(hello), p...)) // Telegram шлёт начало и первый пакет вместе
	got := make([]byte, len(p))
	if _, err := io.ReadFull(c, got); err != nil {
		t.Fatalf("нет ответа через ядро: %v\n%s", err, logs())
	}
	t.Logf("первый ответ через %v", time.Since(t0))
	if d := time.Since(t0); d > 250*time.Millisecond {
		t.Errorf("ядро держит соединение Telegram слишком долго: %v", d)
	}
	talk(t, c, tgPadded, enc, 50000)
	c.Close()
	if direct.Load() != 0 {
		t.Error("мост пошёл напрямую")
	}
	if !strings.Contains(logs(), "outbound/socks[tg-ws]") {
		t.Errorf("в журнале ядра нет выхода tg-ws:\n%s", logs())
	}
}

type lockedWriter struct {
	mu *sync.Mutex
	w  io.Writer
}

func (l lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}
