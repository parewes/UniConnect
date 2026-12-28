package app

import (
	"bufio"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	mrand "math/rand/v2"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Telegram через WebSocket — часть сервиса Telegram в Zapret. Адреса серверов Telegram провайдеры закрывают целиком, и
// подбор стратегии Zapret тут не помогает: соединение до них просто не доходит. Но у Telegram есть второй вход, через
// который работает web.telegram.org, — WebSocket. В самом Telegram ничего настраивать не нужно («Отключить прокси»): ядро
// отдаёт его соединения сюда, а отсюда они уходят через WebSocket. Байты не меняются и не расшифровываются: из первых 64
// видно только, какой нужен дата-центр и где кончается пакет.
//
// Способ, домены запасного пути и разбор пакетов — из TG WS Proxy (github.com/Flowseal/tg-ws-proxy).
// MIT License, Copyright (c) 2026 Flowseal. Текст лицензии — в LICENSE-tg-ws-proxy.txt.

const (
	tgWSAddr   = "149.154.167.220:443" // вход WebSocket для дата-центров 2 и 4
	tgFrontSNI = "sprinthost.ru"       // то же соединение с другим именем в TLS: помогает, когда режут по имени

	tgAbridged     = 0xefefefef
	tgIntermediate = 0xeeeeeeee
	tgPadded       = 0xdddddddd

	tgCool    = 30 * time.Second // сколько не трогать путь, который не ответил
	tgIdleMax = 45 * time.Second // сколько держать готовое соединение, которое Telegram не дождался
	tgMaxMsg  = 16 << 20
)

// Домены запасного пути записаны так же, как в исходном проекте (см. tgDomain).
var tgDomains = tgDecode("virkgj", "vmmzovy", "mkuosckvso", "zaewayzmplad", "twdmbzcm", "awzwsldi", "clngqrflngqin", "tjacxbqtj",
	"bxaxtxmrw", "dmohrsgmohcrwb", "vwbmtmoi", "khgrre", "ulihssf", "tmhqsdqmfpmk", "xwuwoqbm", "orgcnunpj", "zhkuldz",
	"zypoljnslxa", "efabnxaowuzs", "zaftuzsftqdq")

func tgDecode(list ...string) []string {
	out := make([]string, len(list))
	for i, s := range list {
		b := []byte(s)
		for j := range b {
			b[j] = 'a' + byte((int(b[j]-'a')-len(b)%26+26)%26)
		}
		out[i] = string(b) + ".co.uk"
	}
	return out
}

// tgKey — дата-центр Telegram; media — его отдельный вход для файлов.
type tgKey struct {
	dc    int
	media bool
}

// tgPath — один из способов дойти до дата-центра.
type tgPath struct {
	id   string // для памяти об удачах и неудачах
	kind string // ws — WebSocket самого Telegram, cf — запасной через Cloudflare, vpn, tcp — напрямую
	addr string
	host string
	sni  string
	tls  bool
}

// rank — чем меньше, тем предпочтительнее путь.
func (p tgPath) rank() int {
	switch p.kind {
	case "ws":
		return 0
	case "cf":
		return 1
	}
	return 2
}

type tgOpts struct {
	cf  bool // запасной путь через Cloudflare
	vpn bool // можно ли в крайнем случае идти через VPN
}

// tgPrograms — какие программы Telegram ведёт Zapret (пусто — никакие). У программы со своим маршрутом через VPN он и
// остаётся. vpn — можно ли в крайнем случае идти через VPN: если для Telegram выбрано «Напрямую», то нельзя.
func tgPrograms(z M, apps []M) (exes []string, vpn bool) {
	if !Truthy(z["enabled"]) || !Truthy(z["bypassVpn"]) || !Truthy(z["tgws"]) || !Truthy(Path(z, "presets", "telegram")) {
		return nil, false
	}
	mode := map[string]string{}
	for _, a := range apps {
		mode[strings.ToLower(Str(a["exe"]))] = Str(a["mode"])
	}
	vpn = true
	for _, p := range zapretPresets {
		if p.id != "telegram" {
			continue
		}
		for _, e := range p.exes {
			switch mode[strings.ToLower(e)] {
			case "vpn", "proxy":
				continue
			case "direct":
				vpn = false
			}
			exes = append(exes, e)
		}
	}
	return exes, vpn
}

func tgNets() []string {
	var out []string
	for _, n := range telegramNets {
		out = append(out, n.String())
	}
	return out
}

// под mu: Telegram ведёт ядро, поэтому кнопка VPN его не останавливает.
func (b *Backend) tgNeedsCore() bool {
	exes, _ := tgPrograms(Obj(b.state["zapret"]), objs(b.state["apps"]))
	return len(exes) > 0 && Truthy(b.settings()["tun"]) && len(b.servers()) > 0
}

// tgCore — сервис Telegram включили или выключили: ядро без VPN нужно или больше не нужно.
func (b *Backend) tgCore(needs bool) {
	switch st := b.statusState(); {
	case needs && (st == "off" || st == "error"):
		b.Log("Zapret: запускаю ядро без VPN, чтобы вести Telegram через WebSocket.")
		_ = b.SetMain(false)
	case !needs && st == "on" && b.mainOffNow() && !b.keepRoutes():
		b.Disconnect()
	}
}

// под mu: состояние для вкладки Zapret
func (b *Backend) tgPublic(z M) M {
	out := b.tg.public()
	if out == nil {
		return nil
	}
	exes, _ := tgPrograms(z, objs(b.state["apps"]))
	on := Str(b.status["state"]) == "on"
	out["wanted"] = len(exes) > 0
	out["ready"] = on && b.live != nil && b.live.tg != nil && Truthy(b.status["tun"])
	out["core"] = on
	out["tun"] = Truthy(b.settings()["tun"]) && (!on || Truthy(b.status["tun"]))
	out["servers"] = len(b.servers()) > 0
	return out
}

type tgFind struct {
	done chan struct{}
	ok   bool
}

type tgWS struct {
	log    func(string)
	push   func()
	lookup func(host string) []string
	vpn    func() int // порт входа ядра, который ведёт через VPN; 0 — VPN выключен
	dial   func(ctx context.Context, addr string) (net.Conn, error)
	roots  *x509.CertPool // nil — системные
	paths  func(k tgKey, o tgOpts) []tgPath
	step   time.Duration // через сколько пробовать следующий путь, не дожидаясь ответа прежнего
	one    time.Duration // предел одной попытки
	all    time.Duration // предел всех попыток

	mu      sync.Mutex
	ln      net.Listener
	opts    tgOpts
	good    map[tgKey]string // последний рабочий путь
	goodCF  string
	bad     map[string]time.Time
	idle    map[tgKey][]*tgLink
	finding map[tgKey]*tgFind
	backAt  map[tgKey]time.Time // когда последний раз проверяли путь получше
	conns   map[net.Conn]bool
	seen    map[string]time.Time // какие виды путей сейчас работают
	said    map[string]time.Time
	err     string
	errAt   time.Time
}

func newTgWS(b *Backend) *tgWS {
	t := &tgWS{log: b.Log, push: b.pushZapret, step: 500 * time.Millisecond, one: 8 * time.Second, all: 20 * time.Second,
		lookup: func(h string) []string { return b.lookup(h, 30*time.Minute, 4*time.Second) },
		vpn: func() int {
			b.mu.Lock()
			defer b.mu.Unlock()
			if Str(b.status["state"]) != "on" || Truthy(b.status["mainOff"]) {
				return 0
			}
			return Int(b.apiInfo["probePort"])
		}}
	t.dial, t.paths = t.dialDirect, tgPaths
	t.init()
	return t
}

func (t *tgWS) init() {
	t.good, t.bad, t.idle, t.finding = map[tgKey]string{}, map[string]time.Time{}, map[tgKey][]*tgLink{}, map[tgKey]*tgFind{}
	t.backAt, t.conns, t.seen, t.said = map[tgKey]time.Time{}, map[net.Conn]bool{}, map[string]time.Time{}, map[string]time.Time{}
}

// ---------- вход: сюда соединения Telegram отдаёт ядро ----------

// listen — открыть вход (один раз на всё время работы программы) и вернуть его порт.
func (t *tgWS) listen() (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ln == nil {
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			return 0, err
		}
		t.ln = ln
		go func() {
			for {
				c, err := ln.Accept()
				if errors.Is(err, net.ErrClosed) {
					return
				}
				if err != nil {
					time.Sleep(100 * time.Millisecond)
					continue
				}
				go t.serve(c)
			}
		}()
	}
	return t.ln.Addr().(*net.TCPAddr).Port, nil
}

func (t *tgWS) configure(o tgOpts) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.opts == o {
		return
	}
	t.opts = o
	clear(t.good) // запрещённый теперь путь не должен остаться «последним рабочим»
	clear(t.seen)
	t.err = ""
	for k, list := range t.idle {
		for _, l := range list {
			l.close()
		}
		delete(t.idle, k)
	}
}

func (t *tgWS) allowCF(v bool) {
	t.mu.Lock()
	o := t.opts
	t.mu.Unlock()
	o.cf = v
	t.configure(o)
}

func (t *tgWS) close() {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ln != nil {
		_ = t.ln.Close()
		t.ln = nil
	}
	for c := range t.conns {
		_ = c.Close()
	}
	for _, list := range t.idle {
		for _, l := range list {
			l.close()
		}
	}
	clear(t.idle)
}

func (t *tgWS) track(c net.Conn, on bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if on {
		t.conns[c] = true
	} else {
		delete(t.conns, c)
	}
}

func isTelegramAddr(a netip.Addr) bool {
	return slices.ContainsFunc(telegramNets, func(n netip.Prefix) bool { return n.Contains(a.Unmap()) })
}

// tgSocks — SOCKS5 от ядра. Чужие адреса не принимаются: этот вход — не прокси для всех подряд.
func tgSocks(c net.Conn) (dst netip.AddrPort, err error) {
	b := make([]byte, 256)
	read := func(n int) []byte {
		if err == nil {
			_, err = io.ReadFull(c, b[:n])
		}
		return b[:n]
	}
	reply := func(code byte) { _, _ = c.Write([]byte{5, code, 0, 1, 0, 0, 0, 0, 0, 0}) }
	h := read(2)
	if err != nil || h[0] != 5 {
		return dst, errors.Join(err, errors.New("не SOCKS5"))
	}
	if read(int(h[1])); err != nil {
		return dst, err
	}
	if _, err = c.Write([]byte{5, 0}); err != nil {
		return dst, err
	}
	h = read(4)
	if err != nil {
		return dst, err
	}
	n := map[byte]int{1: 4, 4: 16}[h[3]]
	if h[1] != 1 || n == 0 {
		reply(7)
		return dst, errors.New("нужен CONNECT по адресу")
	}
	a := read(n + 2)
	if err != nil {
		return dst, err
	}
	ip, _ := netip.AddrFromSlice(a[:n])
	dst = netip.AddrPortFrom(ip.Unmap(), binary.BigEndian.Uint16(a[n:]))
	if !isTelegramAddr(dst.Addr()) {
		reply(2)
		return dst, errors.New("адрес не из сетей Telegram")
	}
	reply(0)
	return dst, nil
}

// tgHello — что видно из первых 64 байт соединения Telegram.
type tgHello struct {
	tgKey
	proto uint32
	dec   cipher.Stream
}

func parseTgHello(h []byte) (x tgHello, ok bool) {
	if len(h) < 64 {
		return x, false
	}
	block, err := aes.NewCipher(h[8:40])
	if err != nil {
		return x, false
	}
	x.dec = cipher.NewCTR(block, h[40:56])
	var plain [64]byte
	x.dec.XORKeyStream(plain[:], h[:64])
	x.proto = binary.LittleEndian.Uint32(plain[56:])
	if x.proto != tgAbridged && x.proto != tgIntermediate && x.proto != tgPadded {
		return x, false
	}
	x.dc = int(int16(binary.LittleEndian.Uint16(plain[60:])))
	if x.dc < 0 {
		x.dc, x.media = -x.dc, true
	}
	return x, true
}

// адреса дата-центров — на случай, если программа не назвала номер
var tgDCs = map[string]int{"149.154.175.50": 1, "149.154.167.51": 2, "149.154.175.100": 3, "149.154.167.91": 4, "149.154.171.5": 5, "91.105.192.100": 203}

func tgKnownDC(dc int) bool { return dc >= 1 && dc <= 5 || dc == 203 }

// tgForeign — начало HTTP или TLS: это сайт или обновление, а не переписка.
func tgForeign(h []byte) bool {
	s := string(h[:min(4, len(h))])
	return h[0] == 0x16 && len(h) > 2 && h[1] == 3 && h[2] <= 4 || s == "GET " || s == "POST" || s == "HEAD" || s == "OPTI"
}

func (t *tgWS) serve(c net.Conn) {
	t.track(c, true)
	defer t.track(c, false)
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(15 * time.Second))
	dst, err := tgSocks(c)
	if err != nil {
		return
	}
	head := make([]byte, 64)
	n, err := io.ReadAtLeast(c, head, 4)
	if n == 0 {
		return
	}
	if err == nil && n < 64 && !tgForeign(head[:n]) {
		_ = c.SetDeadline(time.Now().Add(1500 * time.Millisecond)) // начало у Telegram приходит целиком; не пришло — это не оно
		m, _ := io.ReadFull(c, head[n:])
		n += m
	}
	_ = c.SetDeadline(time.Time{})
	head = head[:n]
	hello, ok := parseTgHello(head)
	if ok && hello.dc == 0 {
		hello.dc = tgDCs[dst.Addr().String()]
	}
	if !ok || tgForeign(head) || !tgKnownDC(hello.dc) {
		t.passThrough(c, head, dst)
		return
	}

	up := make(chan []byte, 16) // читаем Telegram всё время: видно, что он передумал ждать
	gone, quit := make(chan struct{}), make(chan struct{})
	defer close(quit)
	go func() {
		defer close(up)
		defer close(gone)
		for {
			buf := make([]byte, 32<<10)
			n, err := c.Read(buf)
			if n > 0 {
				select {
				case up <- buf[:n]:
				case <-quit:
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	l, err := t.obtain(hello.tgKey, dst, gone)
	if err != nil {
		if !errors.Is(err, errTgGone) {
			t.failed(hello.tgKey, err)
		}
		return
	}
	defer l.close()
	t.relay(c, up, l, head, hello)
}

var errTgGone = errors.New("Telegram закрыл соединение")

func (t *tgWS) relay(c net.Conn, up <-chan []byte, l *tgLink, head []byte, hello tgHello) {
	start := time.Now()
	split := &tgSplitter{proto: hello.proto, dec: hello.dec, off: !l.ws}
	type end struct {
		n  int64
		at time.Time
	}
	down := make(chan end, 1)
	go func() {
		n := l.pump(c, func() { t.alive(hello.tgKey, l.path) })
		down <- end{n, time.Now()}
		_ = c.Close()
	}()
	err := l.send(head)
	for chunk := range up {
		for _, p := range split.feed(chunk) {
			if err == nil {
				err = l.send(p)
			}
		}
		if err != nil {
			_ = c.Close()
			for range up { // дочитать, чтобы не держать чтение
			}
			break
		}
	}
	clientEnd := time.Now()
	if tail := split.flush(); err == nil && len(tail) > 0 {
		err = l.send(tail)
	}
	l.close()
	e := <-down
	if e.n == 0 && (e.at.Before(clientEnd) || err != nil || clientEnd.Sub(start) > 4*time.Second) {
		t.lost(hello.tgKey, l.path, tgCool) // путь открылся, но Telegram по нему так и не ответил
	}
}

// passThrough — не переписка: сайт, обновление, звонок по TCP. Идёт напрямую, как раньше.
func (t *tgWS) passThrough(c net.Conn, head []byte, dst netip.AddrPort) {
	ctx, cancel := context.WithTimeout(context.Background(), t.one)
	r, err := t.dial(ctx, dst.String())
	cancel()
	if err != nil {
		return
	}
	t.track(r, true)
	defer t.track(r, false)
	defer r.Close()
	if _, err = r.Write(head); err != nil {
		return
	}
	half := func(dst, src net.Conn) {
		_, _ = io.Copy(dst, src)
		if w, ok := dst.(interface{ CloseWrite() error }); ok {
			_ = w.CloseWrite()
		}
		_ = dst.SetReadDeadline(time.Now().Add(time.Minute))
	}
	done := make(chan struct{})
	go func() { half(c, r); close(done) }()
	half(r, c)
	<-done
}

// ---------- выбор пути ----------

// tgPaths — все способы дойти до дата-центра, от предпочтительного к запасным.
func tgPaths(k tgKey, o tgOpts) []tgPath {
	n := k.dc
	if n == 203 {
		n = 2
	}
	var out []tgPath
	names := []string{""}
	if k.media {
		names = []string{"-1", ""}
	}
	for _, s := range names {
		h := fmt.Sprintf("kws%d%s.web.telegram.org", n, s)
		p := tgPath{id: fmt.Sprintf("ws%d%s", n, s), kind: "ws", addr: h + ":443", host: h, tls: true}
		if n == 2 || n == 4 {
			p.addr = tgWSAddr
			out = append(out, p)
			p.id, p.sni = "front"+p.id, tgFrontSNI
		}
		out = append(out, p)
	}
	if o.cf {
		for _, d := range tgDomains {
			h := fmt.Sprintf("kws%d.%s", k.dc, d)
			out = append(out, tgPath{id: "cf:" + d, kind: "cf", addr: h + ":443", host: h, tls: true},
				tgPath{id: "cf80:" + d, kind: "cf", addr: h + ":80", host: h}) // внутри и так шифр Telegram
		}
	}
	return append(out, tgPath{id: fmt.Sprintf("vpn%d", k.dc), kind: "vpn"}, tgPath{id: fmt.Sprintf("tcp%d", k.dc), kind: "tcp"})
}

const tgCFPerTry = 8

// order — в каком порядке пробовать сейчас: последний рабочий, вход самого Telegram, часть запасных, VPN, напрямую.
func (t *tgWS) order(k tgKey) []tgPath {
	t.mu.Lock()
	o, good, goodCF, now := t.opts, t.good[k], t.goodCF, time.Now()
	resting := map[string]bool{}
	for id, until := range t.bad {
		if now.Before(until) {
			resting[id] = true
		} else {
			delete(t.bad, id)
		}
	}
	t.mu.Unlock()
	var ws, cf, cf80, vpn, tcp []tgPath
	var first []tgPath
	for _, p := range t.paths(k, o) {
		if resting[p.id] {
			continue
		}
		switch {
		case p.id == good:
			first = append(first, p)
		case p.kind == "ws":
			ws = append(ws, p)
		case p.kind == "vpn":
			if o.vpn && t.vpn != nil && t.vpn() > 0 {
				vpn = append(vpn, p)
			}
		case p.kind == "tcp":
			tcp = append(tcp, p)
		case p.tls:
			cf = append(cf, p)
		default:
			cf80 = append(cf80, p)
		}
	}
	shuffle := func(l []tgPath) {
		mrand.Shuffle(len(l), func(i, j int) { l[i], l[j] = l[j], l[i] })
		if i := slices.IndexFunc(l, func(p tgPath) bool { return p.id == goodCF }); i > 0 { // домен, который открылся для другого дата-центра
			l[0], l[i] = l[i], l[0]
		}
	}
	shuffle(cf)
	shuffle(cf80)
	if strings.HasPrefix(goodCF, "cf80:") {
		cf, cf80 = cf80, cf
	}
	var mix []tgPath // два домена обычным способом, один другим: режут либо TLS, либо порт 80
	for len(mix) < tgCFPerTry && len(cf)+len(cf80) > 0 {
		if len(mix)%3 == 2 && len(cf80) > 0 || len(cf) == 0 {
			mix, cf80 = append(mix, cf80[0]), cf80[1:]
		} else {
			mix, cf = append(mix, cf[0]), cf[1:]
		}
	}
	cut := min(4, len(mix))
	return slices.Concat(first, ws, mix[:cut], vpn, mix[cut:], tcp)
}

type tgResult struct {
	l    *tgLink
	p    tgPath
	err  error
	took time.Duration
}

// rest — сколько не трогать путь после неудачи. Мгновенный отказ чаще значит, что у компьютера ещё нет сети (проснулся,
// сменил Wi-Fi), поэтому после него повторяем скоро.
func (r tgResult) rest() time.Duration {
	var st tgStatus
	if r.took < time.Second && !errors.As(r.err, &st) {
		return 4 * time.Second
	}
	return tgCool
}

// race — пути пробуются по очереди, но следующий не ждёт, пока прежний замолчит окончательно: у Telegram мало терпения
// (первая попытка — секунда). Кто ответил первым, того и берём.
func (t *tgWS) race(k tgKey, dst netip.AddrPort) (*tgLink, error) {
	paths := t.order(k)
	ctx, cancel := context.WithTimeout(context.Background(), t.all)
	defer cancel()
	ch := make(chan tgResult, len(paths))
	next, busy := 0, 0
	start := func() {
		if next < len(paths) && ctx.Err() == nil {
			p := paths[next]
			next++
			busy++
			go func() { t0 := time.Now(); l, err := t.open(ctx, p, dst); ch <- tgResult{l, p, err, time.Since(t0)} }()
		}
	}
	start()
	tick := time.NewTicker(t.step)
	defer tick.Stop()
	var why []string
	for busy > 0 {
		select {
		case r := <-ch:
			busy--
			if r.err == nil {
				if r.p.rank() < 2 { // WebSocket уже ответил; VPN и прямое соединение проверит только ответ Telegram
					t.mark(k, r.p)
				}
				go func(rest int) {
					for range rest {
						if x := <-ch; x.l != nil {
							x.l.close()
						}
					}
				}(busy)
				return r.l, nil
			}
			if ctx.Err() == nil {
				t.lost(k, r.p, r.rest())
			}
			why = append(why, tgWhy(r.p, r.err))
			start()
		case <-tick.C:
			start()
		}
	}
	if len(why) == 0 {
		return nil, errors.New("пути только что не ответили, жду до полминуты")
	}
	return nil, errors.New(strings.Join(uniqStr(why), "; "))
}

func tgWhy(p tgPath, err error) string {
	name := map[string]string{"ws": "WebSocket", "cf": "Cloudflare", "vpn": "VPN", "tcp": "напрямую"}[p.kind]
	var ne net.Error
	var st tgStatus
	switch {
	case errors.As(err, &st):
		return name + ": " + st.Error()
	case errors.Is(err, context.DeadlineExceeded) || errors.As(err, &ne) && ne.Timeout():
		return name + ": нет ответа"
	case errors.Is(err, errTgDNS):
		return name + ": имя не найдено"
	}
	return name + ": соединение оборвано"
}

// obtain — готовое соединение для дата-центра. Пока рабочий путь неизвестен, его ищет одно соединение, остальные ждут.
// Telegram не дождался — найденное не выбрасываем: он переподключится через секунду и получит его сразу.
func (t *tgWS) obtain(k tgKey, dst netip.AddrPort, gone <-chan struct{}) (*tgLink, error) {
	if l := t.takeIdle(k); l != nil {
		return l, nil
	}
	t.mu.Lock()
	find, lead := t.finding[k], false
	if t.good[k] != "" {
		find = nil
	} else if find == nil {
		find, lead = &tgFind{done: make(chan struct{})}, true
		t.finding[k] = find
	}
	t.mu.Unlock()
	if find != nil && !lead {
		select {
		case <-find.done:
		case <-gone:
			return nil, errTgGone
		}
		if !find.ok {
			return nil, errTgGone // причину уже сообщил тот, кто искал
		}
	}
	ch := make(chan tgResult, 1)
	go func() {
		l, err := t.race(k, dst)
		if lead {
			t.mu.Lock()
			delete(t.finding, k)
			t.mu.Unlock()
			find.ok = err == nil
			close(find.done)
		}
		ch <- tgResult{l: l, err: err}
	}()
	select {
	case r := <-ch:
		return r.l, r.err
	case <-gone:
		go func() {
			if r := <-ch; r.l != nil {
				t.park(k, r.l)
			} else if r.err != nil {
				t.failed(k, r.err)
			}
		}()
		return nil, errTgGone
	}
}

func (t *tgWS) takeIdle(k tgKey) *tgLink {
	for {
		t.mu.Lock()
		list := t.idle[k]
		if len(list) == 0 {
			t.mu.Unlock()
			return nil
		}
		l := list[len(list)-1]
		t.idle[k] = list[:len(list)-1]
		t.mu.Unlock()
		if time.Since(l.at) < tgIdleMax && l.open() {
			return l
		}
		l.close()
	}
}

func (t *tgWS) park(k tgKey, l *tgLink) {
	if !l.ws { // сервер ещё ничего не подтвердил: хранить нечего
		l.close()
		return
	}
	l.at = time.Now()
	t.mu.Lock()
	full := t.ln == nil || len(t.idle[k]) >= 3
	if !full {
		t.idle[k] = append(t.idle[k], l)
	}
	t.mu.Unlock()
	if full {
		l.close()
		return
	}
	time.AfterFunc(tgIdleMax, func() {
		t.mu.Lock()
		i := slices.Index(t.idle[k], l)
		if i >= 0 {
			t.idle[k] = slices.Delete(t.idle[k], i, i+1)
		}
		t.mu.Unlock()
		if i >= 0 {
			l.close()
		}
	})
}

// mark — путь рабочий: в следующий раз с него и начнём.
func (t *tgWS) mark(k tgKey, p tgPath) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.good[k] = p.id
	delete(t.bad, p.id)
	if p.kind == "cf" {
		t.goodCF = p.id
	}
}

// lost — путь не ответил и пока отдыхает.
func (t *tgWS) lost(k tgKey, p tgPath, rest time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.bad[p.id] = time.Now().Add(rest)
	if t.good[k] == p.id {
		delete(t.good, k)
	}
	if t.goodCF == p.id {
		t.goodCF = ""
	}
}

var tgVia = map[string]string{"ws": "через WebSocket, напрямую к серверам Telegram", "cf": "через WebSocket запасным путём (Cloudflare)",
	"vpn": "через VPN: WebSocket сейчас не отвечает", "tcp": "напрямую: WebSocket не понадобился"}

const tgSeenFor = 10 * time.Minute

// alive — Telegram ответил по этому пути.
func (t *tgWS) alive(k tgKey, p tgPath) {
	t.mark(k, p)
	now := time.Now()
	t.mu.Lock()
	changed := t.err != "" || now.Sub(t.seen[p.kind]) > tgSeenFor
	t.err = ""
	t.seen[p.kind] = now
	say := now.Sub(t.said[p.kind]) > time.Hour
	if say {
		t.said[p.kind] = now
	}
	every := 10 * time.Minute
	if p.rank() == 2 {
		every = 2 * time.Minute
	}
	back := p.rank() > 0 && now.Sub(t.backAt[k]) > every
	if back {
		t.backAt[k] = now
	}
	t.mu.Unlock()
	if say {
		t.log("Telegram подключён " + tgVia[p.kind] + ".")
	}
	if changed {
		t.push()
	}
	if back { // чуть позже отдыха: пути, не ответившие при подключении, к этому времени снова в очереди
		time.AfterFunc(tgCool+10*time.Second, func() { t.better(k, p.rank()) })
	}
}

// better — работаем запасным путём: время от времени проверяем, не открылся ли путь получше.
func (t *tgWS) better(k tgKey, rank int) {
	n := 0
	for _, p := range t.order(k) {
		if p.rank() >= rank || n == 5 {
			continue
		}
		n++
		ctx, cancel := context.WithTimeout(context.Background(), t.one)
		l, err := t.open(ctx, p, netip.AddrPort{})
		cancel()
		if err == nil {
			t.mark(k, p)
			t.park(k, l)
			return
		}
		t.lost(k, p, tgCool)
	}
}

func (t *tgWS) failed(k tgKey, err error) {
	t.mu.Lock()
	now := time.Now()
	text := err.Error()
	changed := t.err != text
	t.err, t.errAt = text, now
	say := now.Sub(t.said["err"]) > time.Minute
	if say {
		t.said["err"] = now
	}
	t.mu.Unlock()
	if say {
		t.log(fmt.Sprintf("Telegram: сервер %d пока недоступен (%s). Telegram повторит сам.", k.dc, text))
	}
	if changed {
		t.push()
	}
}

// public — состояние для окна: какими путями Telegram работает сейчас.
func (t *tgWS) public() M {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	via := L{}
	for _, k := range []string{"ws", "cf", "vpn", "tcp"} {
		if at, ok := t.seen[k]; ok && time.Since(at) < tgSeenFor {
			via = append(via, k)
		}
	}
	text := t.err
	if time.Since(t.errAt) > tgSeenFor { // Telegram давно закрыт: старая ошибка уже ни о чём не говорит
		text = ""
	}
	return M{"via": via, "error": text}
}

// ---------- соединения ----------

var errTgDNS = errors.New("имя не найдено")

// tgStatus — сервер ответил, но не WebSocket.
type tgStatus int

func (s tgStatus) Error() string { return "HTTP " + strconv.Itoa(int(s)) }

// dialDirect — соединение мимо VPN, через настоящий сетевой адаптер (там его и обрабатывает Zapret).
func (t *tgWS) dialDirect(ctx context.Context, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	ips := []string{host}
	if net.ParseIP(host) == nil {
		if ips = t.lookup(host); len(ips) == 0 {
			return nil, errTgDNS
		}
	}
	for _, ip := range ips[:min(2, len(ips))] {
		network := "tcp4"
		if strings.Contains(ip, ":") {
			network = "tcp6"
		}
		d := net.Dialer{Timeout: t.one}
		bindDirect(&d, "", network)
		var c net.Conn
		if c, err = d.DialContext(ctx, network, net.JoinHostPort(ip, port)); err == nil {
			return c, nil
		}
		var ne net.Error
		if ctx.Err() == nil && d.Control != nil && !(errors.As(err, &ne) && ne.Timeout()) {
			// этот адаптер не подошёл: пусть адаптер выберет ядро, для этих адресов в нём есть правило «напрямую»
			if c, err = (&net.Dialer{Timeout: t.one}).DialContext(ctx, network, net.JoinHostPort(ip, port)); err == nil {
				return c, nil
			}
		}
		if ctx.Err() != nil {
			break
		}
	}
	return nil, err
}

func (t *tgWS) open(ctx context.Context, p tgPath, dst netip.AddrPort) (*tgLink, error) {
	ctx, cancel := context.WithTimeout(ctx, t.one)
	defer cancel()
	switch p.kind {
	case "tcp":
		c, err := t.dial(ctx, dst.String())
		if err != nil {
			return nil, err
		}
		return &tgLink{c: c, r: bufio.NewReaderSize(c, 32<<10), path: p}, nil
	case "vpn":
		port := t.vpn()
		if port == 0 {
			return nil, errors.New("VPN выключен")
		}
		c, err := (&net.Dialer{}).DialContext(ctx, "tcp4", "127.0.0.1:"+strconv.Itoa(port))
		if err != nil {
			return nil, err
		}
		r, _, err := tgRequest(ctx, c, "CONNECT", fmt.Sprintf("CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", dst, dst), 200)
		if err != nil {
			c.Close()
			return nil, err
		}
		return &tgLink{c: c, r: r, path: p}, nil
	}
	c, err := t.dial(ctx, p.addr)
	if err != nil {
		return nil, err
	}
	if p.tls {
		cfg := &tls.Config{ServerName: p.host, NextProtos: []string{"http/1.1"}, RootCAs: t.roots, MinVersion: tls.VersionTLS12}
		if p.sni != "" {
			cfg.ServerName, cfg.InsecureSkipVerify, cfg.VerifyConnection = p.sni, true, tgVerify(p.host, t.roots)
		}
		tc := tls.Client(c, cfg)
		if err = tc.HandshakeContext(ctx); err != nil {
			c.Close()
			return nil, err
		}
		c = tc
	}
	var nonce [16]byte
	_, _ = rand.Read(nonce[:])
	key := base64.StdEncoding.EncodeToString(nonce[:])
	r, head, err := tgRequest(ctx, c, "GET", "GET /apiws HTTP/1.1\r\nHost: "+p.host+"\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: "+key+
		"\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Protocol: binary\r\n\r\n", 101)
	if err == nil {
		if sum := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11")); head.Get("Sec-WebSocket-Accept") != base64.StdEncoding.EncodeToString(sum[:]) {
			err = errors.New("ответил не WebSocket")
		}
	}
	if err != nil {
		c.Close()
		return nil, err
	}
	return &tgLink{c: c, r: r, ws: true, path: p}, nil
}

// tgRequest — отправить запрос и дождаться ответа с нужным кодом.
func tgRequest(ctx context.Context, c net.Conn, method, req string, want int) (*bufio.Reader, http.Header, error) {
	stop := context.AfterFunc(ctx, func() { _ = c.SetDeadline(time.Unix(1, 0)) })
	defer stop()
	if _, err := io.WriteString(c, req); err != nil {
		return nil, nil, err
	}
	r := bufio.NewReaderSize(c, 32<<10)
	res, err := http.ReadResponse(r, &http.Request{Method: method})
	if err != nil {
		return nil, nil, err
	}
	if res.StatusCode != want {
		return nil, nil, tgStatus(res.StatusCode)
	}
	if !stop() {
		return nil, nil, context.DeadlineExceeded
	}
	return r, res.Header, c.SetDeadline(time.Time{})
}

// tgVerify — в TLS названо чужое имя, но сертификат всё равно должен быть у Telegram.
func tgVerify(host string, roots *x509.CertPool) func(tls.ConnectionState) error {
	return func(cs tls.ConnectionState) error {
		if len(cs.PeerCertificates) == 0 {
			return errors.New("нет сертификата")
		}
		leaf, mid := cs.PeerCertificates[0], x509.NewCertPool()
		for _, c := range cs.PeerCertificates[1:] {
			mid.AddCert(c)
		}
		if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots, Intermediates: mid}); err != nil {
			return err
		}
		if leaf.VerifyHostname(host) == nil || slices.ContainsFunc(leaf.DNSNames, func(n string) bool { return n == "telegram.org" || strings.HasSuffix(n, ".telegram.org") }) {
			return nil
		}
		return errors.New("сертификат не Telegram")
	}
}

// tgLink — соединение с Telegram: WebSocket (ws) или обычное.
type tgLink struct {
	c    net.Conn
	r    *bufio.Reader
	ws   bool
	path tgPath
	at   time.Time
	wmu  sync.Mutex
	once sync.Once
}

func (l *tgLink) close() {
	l.once.Do(func() {
		if l.ws {
			_ = l.frame(8, nil)
		}
		_ = l.c.Close()
	})
}

// open — соединение, лежавшее про запас, ещё живо.
func (l *tgLink) open() bool {
	_ = l.c.SetReadDeadline(time.Now().Add(2 * time.Millisecond))
	_, err := l.r.Peek(1)
	_ = l.c.SetReadDeadline(time.Time{})
	var ne net.Error
	return err == nil || errors.As(err, &ne) && ne.Timeout()
}

func (l *tgLink) send(p []byte) error {
	if l.ws {
		return l.frame(2, p)
	}
	return l.write(p)
}

func (l *tgLink) write(p []byte) error {
	l.wmu.Lock()
	defer l.wmu.Unlock()
	_ = l.c.SetWriteDeadline(time.Now().Add(30 * time.Second))
	_, err := l.c.Write(p)
	return err
}

// frame — кадр WebSocket от клиента (с маской, как требует RFC 6455).
func (l *tgLink) frame(op byte, p []byte) error {
	b := append(make([]byte, 0, len(p)+14), 0x80|op)
	switch n := len(p); {
	case n < 126:
		b = append(b, 0x80|byte(n))
	case n < 1<<16:
		b = binary.BigEndian.AppendUint16(append(b, 0x80|126), uint16(n))
	default:
		b = binary.BigEndian.AppendUint64(append(b, 0x80|127), uint64(n))
	}
	var m [4]byte
	_, _ = rand.Read(m[:])
	b = append(b, m[:]...)
	at := len(b)
	b = append(b, p...)
	tgMask(b[at:], m, 0)
	return l.write(b)
}

func tgMask(p []byte, m [4]byte, from int) {
	for i := range p {
		p[i] ^= m[(from+i)&3]
	}
}

// pump — всё, что присылает Telegram, — программе. Возвращает, сколько байт пришло.
func (l *tgLink) pump(w io.Writer, first func()) (total int64) {
	buf := make([]byte, 32<<10)
	put := func(p []byte) bool {
		if len(p) == 0 {
			return true
		}
		if total == 0 {
			first()
		}
		total += int64(len(p))
		_, err := w.Write(p)
		return err == nil
	}
	if !l.ws {
		for {
			n, err := l.r.Read(buf)
			if !put(buf[:n]) || err != nil {
				return total
			}
		}
	}
	var h [8]byte
	read := func(n int) bool { _, err := io.ReadFull(l.r, h[:n]); return err == nil }
	for {
		if !read(2) {
			return total
		}
		op, masked, n := h[0]&15, h[1]&0x80 != 0, uint64(h[1]&0x7f)
		switch n {
		case 126:
			if !read(2) {
				return total
			}
			n = uint64(binary.BigEndian.Uint16(h[:]))
		case 127:
			if !read(8) {
				return total
			}
			n = binary.BigEndian.Uint64(h[:])
		}
		var m [4]byte
		if masked {
			if !read(4) {
				return total
			}
			copy(m[:], h[:4])
		}
		if op >= 8 { // служебный кадр
			if n > 125 {
				return total
			}
			p := make([]byte, n)
			if _, err := io.ReadFull(l.r, p); err != nil {
				return total
			}
			tgMask(p, m, 0)
			if op == 9 {
				_ = l.frame(10, p)
			}
			if op == 8 {
				return total
			}
			continue
		}
		if op > 2 || n > tgMaxMsg {
			return total
		}
		for off := 0; uint64(off) < n; {
			k, err := l.r.Read(buf[:min(uint64(len(buf)), n-uint64(off))])
			tgMask(buf[:k], m, off)
			off += k
			if !put(buf[:k]) || err != nil {
				return total
			}
		}
	}
}

// tgSplitter — поток Telegram по пакетам: на входе WebSocket один кадр должен быть одним пакетом. Длина пакета зашифрована
// ключом из первых 64 байт, поэтому рядом держим расшифрованную копию.
type tgSplitter struct {
	proto      uint32
	dec        cipher.Stream
	buf, plain []byte
	off        bool // не делить: обычное соединение или непонятный поток
}

func (s *tgSplitter) feed(chunk []byte) (out [][]byte) {
	if s.off {
		return [][]byte{chunk}
	}
	at := len(s.buf)
	s.buf = append(s.buf, chunk...)
	s.plain = append(s.plain, make([]byte, len(chunk))...)
	s.dec.XORKeyStream(s.plain[at:], chunk)
	pos := 0
	for pos < len(s.buf) {
		n := s.next(s.plain[pos:])
		if n < 0 || n > tgMaxMsg { // не разобрали: дальше отдаём как есть
			out = append(out, s.buf[pos:])
			s.buf, s.plain, s.off = nil, nil, true
			return out
		}
		if n == 0 || pos+n > len(s.buf) {
			break
		}
		out = append(out, s.buf[pos:pos+n:pos+n])
		pos += n
	}
	if pos > 0 { // отданные пакеты ссылаются на старый буфер, остаток — в новый
		s.buf, s.plain = slices.Clone(s.buf[pos:]), slices.Clone(s.plain[pos:])
	}
	return out
}

// next — длина первого пакета вместе с заголовком; 0 — заголовок пришёл не весь, −1 — это не пакет.
func (s *tgSplitter) next(p []byte) int {
	n := 0
	if s.proto == tgAbridged {
		n = 1 + int(p[0]&0x7f)*4
		if p[0]&0x7f == 0x7f {
			if len(p) < 4 {
				return 0
			}
			n = 4 + (int(p[1])|int(p[2])<<8|int(p[3])<<16)*4
		}
		if n == 1 || n == 4 && p[0]&0x7f == 0x7f {
			return -1
		}
		return n
	}
	if len(p) < 4 {
		return 0
	}
	if n = int(binary.LittleEndian.Uint32(p) & 0x7fffffff); n == 0 {
		return -1
	}
	return 4 + n
}

func (s *tgSplitter) flush() []byte { b := s.buf; s.buf, s.plain = nil, nil; return b }
