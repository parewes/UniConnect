//go:build !windows

package app

import (
	"errors"

	. "github.com/parewes/UniConnect/desktop/logic"
)

func scanInstalledOS() ([]M, error) { return nil, nil }
func fileIconPNG(string) string     { return "" }
func pickFiles(M) (L, error) {
	return nil, errors.New("Окно выбора файлов пока есть только в Windows. Добавьте программу вручную по имени процесса.")
}

func runningApps() []M {
	out := []M{}
	for _, n := range runningProcesses() {
		out = append(out, M{"exe": n, "path": ""})
	}
	return out
}

func remotesByExe([]string) map[string][]string { return nil }
