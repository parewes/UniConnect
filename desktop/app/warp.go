package app

// Cloudflare WARP: регистрация устройства и готовый WireGuard-сервер (как делает wgcf).
// Ключи создаются здесь же, на компьютере; в Cloudflare уходит только публичный ключ.

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// версии API «подвижные»: если Cloudflare что-то поменяет, правится только этот список
var warpAPI = []struct{ path, client string }{
	{"v0a2158", "a-7.21-0721"},
	{"v0a2483", "a-6.81-2410012252.0"},
	{"v0a1922", "a-6.3-1922"},
}

// WarpEndpoints — проверенные адреса WARP; первый — по умолчанию.
var WarpEndpoints = []string{"162.159.192.1:2408", "162.159.193.1:2408", "162.159.195.1:2408", "188.114.97.1:2408", "188.114.96.1:2408"}

// IPv6 только в квадратных скобках; хост — IP или доменное имя (без пробелов и мусора)
var reEndpoint = regexp.MustCompile(`(?i)^(?:\[([0-9a-f:.]+)\]|([a-z0-9](?:[a-z0-9.-]*[a-z0-9])?)):(\d{1,5})$`)

func parseWarpEndpoint(t string) (string, int, error) {
	t = strings.TrimSpace(t)
	if t == "" {
		t = WarpEndpoints[0]
	}
	m := reEndpoint.FindStringSubmatch(t)
	if m == nil {
		return "", 0, errors.New("Адрес WARP-сервера: IP:порт, например 162.159.192.1:2408")
	}
	p, _ := strconv.Atoi(m[3])
	if p < 1 || p > 65535 {
		return "", 0, errors.New("Порт WARP-сервера: от 1 до 65535")
	}
	return OrS(m[1], m[2]), p, nil
}

type warpKeys struct{ pub, priv string }

func newWarpKeys() (warpKeys, error) {
	k, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return warpKeys{}, err
	}
	return warpKeys{pub: base64.StdEncoding.EncodeToString(k.PublicKey().Bytes()), priv: base64.StdEncoding.EncodeToString(k.Bytes())}, nil
}

// warpServerFrom — сервер WireGuard из ответа Cloudflare.
func warpServerFrom(body []byte, keys warpKeys, endpoint string) (M, error) {
	var r struct {
		ID, Token string
		Config    struct {
			ClientID string `json:"client_id"`
			Peers    []struct {
				PublicKey string `json:"public_key"`
			}
			Interface struct {
				Addresses struct{ V4, V6 string }
			}
		}
	}
	if json.Unmarshal(body, &r) != nil || len(r.Config.Peers) == 0 || r.Config.Peers[0].PublicKey == "" || r.Config.Interface.Addresses.V4 == "" {
		return nil, errors.New("Cloudflare вернул неожиданный ответ. Попробуйте позже.")
	}
	host, port, err := parseWarpEndpoint(endpoint)
	if err != nil {
		return nil, err
	}
	local := L{r.Config.Interface.Addresses.V4 + "/32"}
	if v6 := r.Config.Interface.Addresses.V6; v6 != "" {
		local = append(local, v6+"/128")
	}
	var reserved any
	if b, err := base64.StdEncoding.DecodeString(r.Config.ClientID); err == nil && len(b) >= 3 {
		reserved = L{int(b[0]), int(b[1]), int(b[2])} // так WARP привязывает туннель к устройству
	}
	sum := sha1.Sum([]byte(keys.pub))
	return M{
		"id": "warp" + hex.EncodeToString(sum[:])[:6], "name": "WARP (Cloudflare)", "protocol": "wireguard", "warp": true,
		"address": host, "port": port, "privateKey": keys.priv, "publicKey": r.Config.Peers[0].PublicKey,
		"localAddresses": local, "reserved": reserved, "mtu": 1280, "warpDevice": M{"id": r.ID, "token": r.Token},
	}, nil
}

// warpRegister — одна попытка регистрации через данный HTTP-клиент (напрямую или через прокси).
func warpRegister(endpoint string, cl *http.Client) (M, error) {
	keys, err := newWarpKeys()
	if err != nil {
		return nil, err
	}
	var last error
	for _, v := range warpAPI {
		body, _ := json.Marshal(M{"key": keys.pub, "install_id": "", "fcm_token": "", "tos": time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
			"type": "Android", "model": "PC", "locale": "en_US"})
		req, _ := http.NewRequest("POST", "https://api.cloudflareclient.com/"+v.path+"/reg", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "okhttp/3.12.1")
		req.Header.Set("CF-Client-Version", v.client)
		res, err := cl.Do(req)
		if err != nil {
			last = err
			continue
		}
		data, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		res.Body.Close()
		if res.StatusCode < 200 || res.StatusCode >= 300 {
			last = fmt.Errorf("Cloudflare ответил HTTP %d", res.StatusCode)
			continue
		}
		return warpServerFrom(data, keys, endpoint)
	}
	if last == nil {
		last = errors.New("нет ответа")
	}
	return nil, last
}

func warpClient(proxyPort int, direct bool) *http.Client {
	tr := &http.Transport{TLSClientConfig: &tls.Config{}, DisableKeepAlives: true, Proxy: nil}
	if proxyPort > 0 {
		pu, _ := url.Parse("http://127.0.0.1:" + strconv.Itoa(proxyPort))
		tr.Proxy = http.ProxyURL(pu)
	} else if direct {
		d := &net.Dialer{Timeout: 10 * time.Second}
		if a := physicalAddress(); a != "" {
			bindDirect(d, a, "tcp") // мимо TUN: через физический адаптер
		}
		tr.DialContext = d.DialContext
	}
	return &http.Client{Transport: tr, Timeout: 20 * time.Second}
}

// RegisterWarp — регистрирует WARP и добавляет его в список серверов. Пробует: через текущее подключение,
// напрямую, а если api.cloudflareclient.com закрыт у провайдера — через временное ядро на рабочем сервере.
func (b *Backend) RegisterWarp(endpoint string) (string, error) {
	if _, _, err := parseWarpEndpoint(endpoint); err != nil {
		return "", err
	}
	b.mu.Lock()
	on := Str(b.status["state"]) == "on"
	httpPort := b.httpPort
	sel := Str(b.state["selectedServerId"])
	var cands []M
	for _, x := range b.servers() {
		if !Truthy(x["warp"]) && !Truthy(x["group"]) {
			cands = append(cands, CopyM(x))
		}
	}
	b.mu.Unlock()
	for i, c := range cands { // выбранный сервер — первым
		if Str(c["id"]) == sel {
			cands[0], cands[i] = cands[i], cands[0]
		}
	}
	var srv M
	var last error
	try := func(name string, f func() (M, error)) {
		if srv != nil {
			return
		}
		s, err := f()
		if err != nil {
			last = err
			b.Log(fmt.Sprintf("WARP: %s — не получилось (%s)", name, err.Error()))
			return
		}
		srv = s
	}
	if on && httpPort > 0 && waitPort(httpPort, 600*time.Millisecond) {
		try("через текущее подключение", func() (M, error) { return warpRegister(endpoint, warpClient(httpPort, false)) })
	}
	try("напрямую", func() (M, error) { return warpRegister(endpoint, warpClient(0, true)) })
	for i, c := range cands {
		if i >= 3 || srv != nil {
			break
		}
		c := c
		try("через сервер «"+Str(c["name"])+"»", func() (M, error) {
			var out M
			var err error
			b.withTempProxy(c, "", func(port int) int {
				out, err = warpRegister(endpoint, warpClient(port, false))
				if err != nil {
					return -1
				}
				return 1
			})
			if out == nil && err == nil {
				err = errors.New("сервер не запустился")
			}
			return out, err
		})
	}
	if srv == nil {
		msg := "нет ответа"
		if last != nil {
			msg = last.Error()
		}
		return "", fmt.Errorf("Не удалось зарегистрировать WARP: %s. Если api.cloudflareclient.com недоступен, подключитесь к другому серверу и повторите.", msg)
	}
	b.mu.Lock()
	id := Str(srv["id"])
	list := L{}
	for _, x := range b.servers() {
		if Str(x["id"]) != id {
			list = append(list, x)
		}
	}
	b.state["servers"] = append(list, srv)
	if Str(b.state["selectedServerId"]) == "" {
		b.state["selectedServerId"] = id
	}
	b.mu.Unlock()
	b.Log("WARP зарегистрирован в Cloudflare: " + Str(srv["address"]) + ":" + strconv.Itoa(Int(srv["port"])))
	b.saveAndPush()
	return id, nil
}

// UpdateWarp — сменить адрес WARP-сервера (другой IP:порт Cloudflare).
func (b *Backend) UpdateWarp(id, endpoint string) error {
	host, port, err := parseWarpEndpoint(endpoint)
	if err != nil {
		return err
	}
	b.mu.Lock()
	srv := b.serverByID(id)
	if srv == nil || Str(srv["protocol"]) != "wireguard" {
		b.mu.Unlock()
		return errors.New("WARP-сервер не найден")
	}
	srv["address"], srv["port"] = host, port
	b.mu.Unlock()
	b.saveAndPush()
	b.reconnectIfOn(400, "изменился адрес WARP")
	return nil
}
