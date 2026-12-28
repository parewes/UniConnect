//go:build windows

package win

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testKey = `'HKCU:\Software\Microsoft\Windows\CurrentVersion\Internet Settings'`

func setProxy(t *testing.T, enable, server, override string) {
	t.Helper()
	script := `Set-ItemProperty ` + testKey + ` -Name ProxyEnable -Value ` + enable + ` -Type DWord` + "\n"
	for name, v := range map[string]string{"ProxyServer": server, "ProxyOverride": override} {
		if v == "" {
			script += `Remove-ItemProperty ` + testKey + ` -Name ` + name + ` -ErrorAction SilentlyContinue` + "\n"
		} else {
			script += `Set-ItemProperty ` + testKey + ` -Name ` + name + ` -Value ` + PSQuote(v) + "\n"
		}
	}
	if _, err := PowerShell(script + "exit 0"); err != nil {
		t.Fatal(err)
	}
}

// Меняет настоящие параметры Windows, поэтому только на машине GitHub.
func TestProxyBack(t *testing.T) {
	if os.Getenv("GITHUB_ACTIONS") == "" {
		t.Skip("меняет параметры прокси Windows: только на тестовой машине")
	}
	defer setProxy(t, "0", "", "")
	const ours = "127.0.0.1:10809"
	for name, x := range map[string]struct{ state, enable, server, override, want string }{
		"прокси не было":           {`{"proxyOwned":true,"proxyPrev":{"enable":false,"server":null,"override":null},"proxySet":{"server":"127.0.0.1:10809"}}`, "1", ours, "<local>", "0||"},
		"был прокси пользователя":  {`{"proxyOwned":true,"proxyPrev":{"enable":true,"server":"proxy.corp:3128","override":"*.corp"},"proxySet":{"server":"127.0.0.1:10809"}}`, "1", ours, "<local>", "1|proxy.corp:3128|*.corp"},
		"пользователь выключил":    {`{"proxyOwned":true,"proxyPrev":{"enable":true,"server":"proxy.corp:3128","override":null},"proxySet":{"server":"127.0.0.1:10809"}}`, "0", ours, "", "0|proxy.corp:3128|"},
		"стоит чужой прокси":       {`{"proxyOwned":true,"proxyPrev":{"enable":false},"proxySet":{"server":"127.0.0.1:10809"}}`, "1", "127.0.0.1:7890", "", "1|127.0.0.1:7890|"},
		"программа сняла его сама": {`{"proxyOwned":false}`, "1", "proxy.corp:3128", "", "1|proxy.corp:3128|"},
		"запись старой версии":     {`{"proxyOwned":true}`, "1", ours, "", "0|" + ours + "|"},
		"настроек нет":             {"", "1", ours, "", "1|" + ours + "|"},
	} {
		dir := filepath.Join(t.TempDir(), "папка с 'кавычкой'")
		if err := os.MkdirAll(filepath.Join(dir, "config"), 0o755); err != nil {
			t.Fatal(err)
		}
		if x.state != "" {
			if err := os.WriteFile(filepath.Join(dir, "config", "state.json"), []byte(x.state), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		setProxy(t, x.enable, x.server, x.override)
		if out, err := PowerShell(ProxyBack(dir) + "exit 0"); err != nil {
			t.Fatalf("%s: %v %s", name, err, out)
		}
		out, err := PowerShell(`$p = Get-ItemProperty ` + testKey + `; "$($p.ProxyEnable)|$($p.ProxyServer)|$($p.ProxyOverride)"`)
		if got := strings.TrimSpace(out); err != nil || got != x.want {
			t.Errorf("%s: %q, а должно быть %q %v", name, got, x.want, err)
		}
	}
}
