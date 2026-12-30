package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// Защита наборов на стенде с настоящим адаптером: свой набор с одним сайтом под защитой, остальной интернет — напрямую. Без VPN сайт набора
// не открывается ни после «Выключить всё», ни сразу после падения ядра, а остальные сайты работают; VPN вернулся — вернулся и сайт.
func checkGuard(dir string) error {
	if runtime.GOOS != "windows" || os.Getenv("UNICONNECT_STAND") == "" && os.Getenv("GITHUB_ACTIONS") == "" {
		return errors.New("эта проверка меняет сеть компьютера: только на стенде (UNICONNECT_STAND=1)")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "uc-guard-")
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
	made, err := p.call("setCreate", map[string]any{"name": "Проверка", "target": "proxy", "extras": map[string]any{"domains": []any{"example.com"}}})
	if err != nil {
		return p.fail("набор не создан", err)
	}
	id, _ := made.(map[string]any)["id"].(string)
	if _, err := p.call("setSettings", map[string]any{"guard": map[string]any{"on": true, "sets": []any{id}}}); err != nil {
		return p.fail("защита не включилась", err)
	}
	if _, err := p.call("setMain", false); err != nil {
		return p.fail("режим «Только наборы»", err)
	}
	const inside, outside = "https://example.com/", "https://www.gstatic.com/generate_204"
	client := &http.Client{Timeout: 6 * time.Second, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}}
	open := func(url string) error {
		res, err := client.Get(url)
		if err == nil {
			_ = res.Body.Close()
		}
		return err
	}
	step := func(what string, opens bool) error {
		if err := wait(30*time.Second, func() error { return open(outside) }); err != nil {
			return p.fail(what+": остальной интернет не работает", err)
		}
		if opens {
			if err := wait(30*time.Second, func() error { return open(inside) }); err != nil {
				return p.fail(what+": сайт набора не открывается", err)
			}
		} else {
			for range 5 {
				if open(inside) == nil {
					return p.fail(what, errors.New("сайт защищённого набора открылся напрямую"))
				}
			}
		}
		fmt.Println("OK " + what)
		return nil
	}
	if err := step("маршруты работают", true); err != nil {
		return err
	}
	if _, err := p.call("disconnect"); err != nil {
		return p.fail("выключить всё", err)
	}
	if err := step("«Выключить всё»: защита осталась", false); err != nil {
		return err
	}
	if _, err := p.call("setMain", false); err != nil {
		return p.fail("включить маршруты снова", err)
	}
	if err := step("маршруты вернулись", true); err != nil {
		return err
	}
	if _, err := p.call("setSettings", map[string]any{"guard": map[string]any{"on": false}}); err != nil {
		return p.fail("защита не снялась", err)
	}
	if _, err := p.call("disconnect"); err != nil {
		return p.fail("отключение", err)
	}
	return step("защита снята, VPN выключен: сайт идёт напрямую", true)
}
