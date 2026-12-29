package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Эта проверка появилась после сбоя 29.12.2026: с включёнными вместе адаптером VPN и собственным Zapret прямые соединения на порты 80 и
// 443 на настоящем компьютере не проходили, а стенд этого не видел, потому что проверял их по отдельности. Меняется каждый
// выключатель по очереди, и после каждого должны открываться сайты без VPN, сайт через VPN и другой порт.
func checkDirect(dir string) error {
	if runtime.GOOS != "windows" || os.Getenv("UNICONNECT_STAND") == "" && os.Getenv("GITHUB_ACTIONS") == "" {
		return errors.New("эта проверка меняет сеть компьютера: только на стенде (UNICONNECT_STAND=1)")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "uc-direct-")
	if err != nil {
		return err
	}
	link, _, stop, err := startServer(dir, tmp, twoHosts)
	if err != nil {
		return err
	}
	defer stop()
	p, err := startProgram(dir, tmp, map[string]any{"tun": true, "mode": "rules", "ipType": "ipv4"})
	if err != nil {
		return err
	}
	defer p.kill()
	if err := p.addServer(link); err != nil {
		return err
	}
	if _, err := p.call("connect"); err != nil {
		return p.fail("не подключилось", err)
	}
	// выборочная маршрутизация: напрямую идёт всё, кроме отмеченного
	if _, err := p.call("setMain", false); err != nil {
		return p.fail("режим «только отмеченное»", err)
	}
	client := &http.Client{Timeout: 8 * time.Second, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}}
	open := func(url string) error {
		res, err := client.Get(url)
		if err != nil {
			return err
		}
		_ = res.Body.Close()
		return nil
	}
	sites := []string{"https://www.gstatic.com/generate_204", "http://www.msftconnecttest.com/connecttest.txt", "https://example.com/", "https://www.cloudflare.com/cdn-cgi/trace"}
	all := func(what string) error {
		for _, u := range sites {
			if err := wait(25*time.Second, func() error { return open(u) }); err != nil {
				return p.fail(what+": не открывается "+u, err)
			}
		}
		st, _ := p.call("getState")
		z, _ := st.(map[string]any)["zapret"].(map[string]any)
		rt, _ := z["runtime"].(map[string]any)
		fmt.Printf("OK %s: прямые сайты открываются; Zapret работает: %v%s\n", what, rt["running"], map[bool]string{true: ", причина: " + fmt.Sprint(rt["error"])}[rt["error"] != nil])
		return nil
	}
	for _, x := range []struct {
		what, method string
		arg          any
	}{
		{"только VPN", "", nil},
		{"VPN и Zapret с сервисом", "setZapret", map[string]any{"enabled": true, "presets": map[string]any{"discord": true}}},
		{"VPN и Zapret с программой", "setZapret", map[string]any{"custom": []any{map[string]any{"name": "Игра", "exe": "game.exe"}}}},
		{"карты не закрываются заранее", "setSettings", map[string]any{"sealed": false}},
		{"карты закрываются заранее", "setSettings", map[string]any{"sealed": true}},
		{"весь интернет через VPN", "setMain", true},
		{"снова только отмеченное", "setMain", false},
		{"Zapret выключен", "setZapret", map[string]any{"enabled": false}},
	} {
		if x.method != "" {
			if _, err := p.call(x.method, x.arg); err != nil {
				return p.fail(x.what, err)
			}
			time.Sleep(12 * time.Second) // модуль успевает заметить, что мешает
		}
		if err := all(x.what); err != nil {
			return err
		}
	}
	if _, err := p.call("disconnect"); err != nil {
		return p.fail("отключение", err)
	}
	if err := all("VPN выключен"); err != nil {
		return err
	}
	if b, _ := os.ReadFile(filepath.Join(p.data, "server.log")); strings.Contains(string(b), "Zapret выключил себя сам") {
		fmt.Println("ВНИМАНИЕ: модуль отключал себя, потому что терял пакеты; сайты при этом открывались")
	}
	return nil
}
