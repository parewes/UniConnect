//go:build !windows

package app

import (
	"os/exec"
	"runtime"
	"strings"
)

// tunRightsReady — может ли ядро создать TUN без запуска программы от root (Linux: capabilities, macOS: setuid root).
func tunRightsReady(bin string) bool {
	if runtime.GOOS == "linux" {
		out, err := exec.Command("getcap", bin).Output()
		return err == nil && strings.Contains(string(out), "cap_net_admin")
	}
	out, err := exec.Command("stat", "-f", "%Su %p", bin).Output()
	return err == nil && strings.HasPrefix(string(out), "root") && strings.Contains(string(out), "4")
}

func grantTunRights(bin string) error {
	if runtime.GOOS == "linux" {
		return exec.Command("pkexec", "setcap", "cap_net_admin,cap_net_bind_service,cap_net_raw+ep", bin).Run()
	}
	script := `do shell script "chown root:wheel '` + bin + `' && chmod u+s '` + bin + `'" with administrator privileges`
	return exec.Command("osascript", "-e", script).Run()
}

func defaultBrowserID() string {
	if runtime.GOOS == "darwin" {
		out, _ := exec.Command("defaults", "read", "com.apple.LaunchServices/com.apple.launchservices.secure", "LSHandlers").Output()
		return string(out)
	}
	out, _ := exec.Command("xdg-settings", "get", "default-web-browser").Output()
	return strings.TrimSpace(string(out))
}
