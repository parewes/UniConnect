// Тестовый сервер AmneziaWG (userspace) для локальной проверки клиента. Не часть ядра.
package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/netip"
	"os"
	"sync"

	awg "github.com/metacubex/amneziawg-go/device_v1"
	"github.com/metacubex/mipstack"
	"github.com/metacubex/wireguard-go/conn"
	"github.com/metacubex/wireguard-go/device"
	"github.com/metacubex/wireguard-go/tun"
	"golang.org/x/crypto/curve25519"
)

type dev struct {
	*mipstack.Stack
	ev   chan tun.Event
	once sync.Once
}

func (d *dev) File() *os.File           { return nil }
func (d *dev) Events() <-chan tun.Event { return d.ev }
func (d *dev) Close() error             { d.once.Do(func() { close(d.ev) }); return d.Stack.Close() }

func key() ([]byte, []byte) {
	k := make([]byte, 32)
	rand.Read(k)
	k[0] &= 248; k[31] = (k[31] & 127) | 64
	p, _ := curve25519.X25519(k, curve25519.Basepoint)
	return k, p
}

func main() {
	// args: port junk(yes/no)
	port := os.Args[1]
	junk := len(os.Args) > 2 && os.Args[2] == "awg"
	sk, spub := key()
	ck, cpub := key()
	st, err := mipstack.New(mipstack.Config{LocalAddresses: []netip.Prefix{netip.MustParsePrefix("10.66.0.1/32"), netip.MustParsePrefix("149.154.167.41/32")}, MTU: 1280})
	if err != nil { panic(err) }
	if err := st.Start(); err != nil { panic(err) }
	d := &dev{Stack: st, ev: make(chan tun.Event, 1)}
	logger := device.NewLogger(device.LogLevelError, "srv ")
	wg := awg.NewDevice(d, conn.NewDefaultBind(), logger, 2)
	cfg := fmt.Sprintf("private_key=%s\nlisten_port=%s\n", hex.EncodeToString(sk), port)
	if junk {
		cfg += "jc=4\njmin=40\njmax=70\ns1=15\ns2=32\nh1=1111111\nh2=2222222\nh3=3333333\nh4=4444444\n"
	}
	cfg += fmt.Sprintf("public_key=%s\nallowed_ip=10.66.0.2/32\n", hex.EncodeToString(cpub))
	if err := wg.IpcSet(cfg); err != nil { panic(err) }
	d.ev <- tun.EventUp
	wg.Up()
	ln, err := st.ListenTCP(context.Background(), "tcp", netip.MustParseAddrPort("10.66.0.1:80"))
	if err != nil { panic(err) }
	pc, err := st.ListenUDP(context.Background(), "udp", netip.MustParseAddrPort("10.66.0.1:7"))
	if err != nil { panic(err) }
	go func() {
		buf := make([]byte, 2048)
		for {
			n, a, err := pc.ReadFrom(buf)
			if err != nil { return }
			pc.WriteTo(append([]byte("ECHO:"), buf[:n]...), a)
		}
	}()
	tg, err := st.ListenTCP(context.Background(), "tcp", netip.MustParseAddrPort("149.154.167.41:80"))
	if err != nil { panic(err) }
	go http.Serve(tg, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "OK-TARGET") }))
	b := base64.StdEncoding.EncodeToString
	fmt.Printf("{\"serverPub\":%q,\"clientPriv\":%q}\n", b(spub), b(ck))
	os.Stdout.Sync()
	http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "OK-AWG") }))
}
