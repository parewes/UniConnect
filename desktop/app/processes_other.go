//go:build !windows

package app

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	. "github.com/parewes/UniConnect/desktop/logic"
)

func osProcesses() (out []procInfo) {
	entries, _ := os.ReadDir("/proc")
	for _, e := range entries {
		pid, err := strconv.ParseUint(e.Name(), 10, 32)
		if err != nil {
			continue
		}
		b, err := os.ReadFile("/proc/" + e.Name() + "/stat")
		if err != nil {
			continue
		}
		s := string(b) // номер (имя) состояние родитель …
		i, j := strings.IndexByte(s, '('), strings.LastIndexByte(s, ')')
		if i < 0 || j < i {
			continue
		}
		f := strings.Fields(s[j+1:])
		p := procInfo{pid: uint32(pid), exe: s[i+1 : j]}
		if len(f) > 19 {
			up, _ := strconv.ParseUint(f[1], 10, 32)
			p.parent = uint32(up)
			p.born, _ = strconv.ParseInt(f[19], 10, 64)
		}
		if to, err := os.Readlink("/proc/" + e.Name() + "/exe"); err == nil {
			p.path, p.exe = to, filepath.Base(to)
		}
		out = append(out, p)
	}
	return
}

func fileAbout(string) (about, company string) { return "", "" }

func fileSigner(string) string { return "" }

func isWindowsFile(string) bool { return false }
func windowsExe(string) string  { return "" }

func installedApps() []installedApp { return nil }

func watchInstalled() <-chan struct{} { return nil }

func commandLine(uint32) string { return "" }

func expandEnv(s string) string { return s }

func rememberSigner(string, string) {}

func knownSigners() M { return M{} }
