//go:build !windows

package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	. "github.com/parewes/UniConnect/desktop/logic"
)

const isWindows = false

var osName = runtime.GOOS

func hideWindow(*exec.Cmd) {}

var bypass = []string{"localhost", "127.0.0.0/8", "::1", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16", "*.local"}

func run(name string, args ...string) error { return exec.Command(name, args...).Run() }

// Прежние настройки прокси умеем читать только в Windows (см. proxy.go): здесь он просто включается и выключается.
const bypassWin = ""

func readSystemProxy() (M, error) { return nil, nil }
func writeSystemProxy(M) error    { return nil }
func armProxyReset(bool)          {}
func readWinHTTP() string         { return "" }
func waitProcess(int)             {}

// Linux: GNOME (gsettings) и KDE (kwriteconfig); macOS: networksetup по всем сетевым службам.
func setSystemProxy(host string, http, socks int) (string, error) {
	if runtime.GOOS == "darwin" {
		return "", macProxy(host, http, socks, true)
	}
	applied := linuxProxy(host, http, socks, true)
	if applied == 0 {
		return fmt.Sprintf("В этом окружении рабочего стола нет общего системного прокси. Включите TUN или укажите в программах прокси %s:%d (HTTP) / %s:%d (SOCKS).", host, http, host, socks), nil
	}
	return "", nil
}

func clearSystemProxy() error {
	if runtime.GOOS == "darwin" {
		return macProxy("", 0, 0, false)
	}
	linuxProxy("", 0, 0, false)
	return nil
}

func macProxy(host string, http, socks int, on bool) error {
	out, err := exec.Command("networksetup", "-listallnetworkservices").Output()
	if err != nil {
		return err
	}
	lines := strings.Split(string(out), "\n")
	for _, sv := range lines[1:] {
		sv = strings.TrimSpace(sv)
		if sv == "" || strings.HasPrefix(sv, "*") {
			continue
		}
		if on {
			_ = run("networksetup", "-setwebproxy", sv, host, fmt.Sprint(http))
			_ = run("networksetup", "-setsecurewebproxy", sv, host, fmt.Sprint(http))
			_ = run("networksetup", "-setsocksfirewallproxy", sv, host, fmt.Sprint(socks))
			_ = run("networksetup", append([]string{"-setproxybypassdomains", sv}, bypass...)...)
		} else {
			_ = run("networksetup", "-setwebproxystate", sv, "off")
			_ = run("networksetup", "-setsecurewebproxystate", sv, "off")
			_ = run("networksetup", "-setsocksfirewallproxystate", sv, "off")
		}
	}
	return nil
}

func linuxProxy(host string, http, socks int, on bool) int {
	n := 0
	g := func(schema, k, v string) error { return run("gsettings", "set", schema, k, v) }
	if on {
		if g("org.gnome.system.proxy.http", "host", host) == nil {
			_ = g("org.gnome.system.proxy.http", "port", fmt.Sprint(http))
			_ = g("org.gnome.system.proxy.https", "host", host)
			_ = g("org.gnome.system.proxy.https", "port", fmt.Sprint(http))
			_ = g("org.gnome.system.proxy.socks", "host", host)
			_ = g("org.gnome.system.proxy.socks", "port", fmt.Sprint(socks))
			_ = g("org.gnome.system.proxy", "mode", "manual")
			n++
		}
	} else if g("org.gnome.system.proxy", "mode", "none") == nil {
		n++
	}
	for _, tool := range []string{"kwriteconfig6", "kwriteconfig5"} {
		w := func(k, v string) error {
			return run(tool, "--file", "kioslaverc", "--group", "Proxy Settings", "--key", k, v)
		}
		var err error
		if on {
			err = w("httpProxy", fmt.Sprintf("http://%s %d", host, http))
			_ = w("httpsProxy", fmt.Sprintf("http://%s %d", host, http))
			_ = w("socksProxy", fmt.Sprintf("socks://%s %d", host, socks))
			_ = w("ProxyType", "1")
		} else {
			err = w("ProxyType", "0")
		}
		if err == nil {
			n++
			break
		}
	}
	return n
}

func isAdmin() bool { return os.Geteuid() == 0 }

func netsh(args ...string) (string, error) {
	return "", fmt.Errorf("netsh есть только в Windows")
}

func autostartFile() string {
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "LaunchAgents", "com.uniconnect.app.plist")
	}
	return filepath.Join(home, ".config", "autostart", "uniconnect.desktop")
}

func isAutostart() bool { return exists(autostartFile()) }

func setAutostart(on bool, exe string) error {
	f := autostartFile()
	if !on {
		return os.RemoveAll(f)
	}
	_ = os.MkdirAll(filepath.Dir(f), 0o755)
	var body string
	if runtime.GOOS == "darwin" {
		body = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>Label</key><string>com.uniconnect.app</string>
<key>ProgramArguments</key><array><string>` + exe + `</string><string>--minimized</string></array>
<key>RunAtLoad</key><true/></dict></plist>
`
	} else {
		body = "[Desktop Entry]\nType=Application\nName=UniConnect\nExec=\"" + exe + "\" --minimized\nTerminal=false\nX-GNOME-Autostart-enabled=true\n"
	}
	return os.WriteFile(f, []byte(body), 0o644)
}

// запуск до входа пользователя пока реализован только для Windows
func isBootStart() bool { return false }

func setBootStart(on bool, _, _, _ string) error {
	if on {
		return fmt.Errorf("Запуск до входа в систему пока есть только в Windows")
	}
	return nil
}

func processPaths(...string) map[int]string { return nil }
func nativeArch() string                    { return runtime.GOARCH }

func runningProcesses() []string {
	out, err := exec.Command("ps", "-eo", "comm=").Output()
	if err != nil {
		return nil
	}
	var names []string
	for _, l := range strings.Split(string(out), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			names = append(names, filepath.Base(l))
		}
	}
	return names
}

func openPath(p string) {
	if runtime.GOOS == "darwin" {
		_ = exec.Command("open", p).Start()
	} else {
		_ = exec.Command("xdg-open", p).Start()
	}
}

// fullscreenBusy — признак полноэкранной игры; на macOS и Linux определяем игру только по имени процесса.
func fullscreenBusy() bool { return false }

// setShortcutIcon — ярлыки есть только в Windows.
func setShortcutIcon(string) error { return nil }

// saveFileDialog — окно «Сохранить как» есть только в Windows: окно скачает файл само.
func saveFileDialog(string, string, string) (string, error) { return "", errNoDialog }

// openURL — ссылку в браузере по умолчанию.
func openURL(u string) error {
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	return exec.Command(name, u).Start()
}
