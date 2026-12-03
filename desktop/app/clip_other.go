//go:build !windows

package app

import (
	"errors"
	"os/exec"
	"runtime"
)

// clipboardText — на macOS pbpaste, на Linux xclip/wl-paste; иначе окно прочтёт буфер само.
func clipboardText() (string, error) {
	for _, c := range map[bool][][]string{true: {{"pbpaste"}}, false: {{"wl-paste", "-n"}, {"xclip", "-selection", "clipboard", "-o"}}}[runtime.GOOS == "darwin"] {
		if out, err := exec.Command(c[0], c[1:]...).Output(); err == nil {
			return string(out), nil
		}
	}
	return "", errors.New("нет доступа к буферу обмена")
}
