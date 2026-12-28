//go:build windows

package main

import (
	"context"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/windows"

	"github.com/parewes/UniConnect/desktop/app"
)

// Сторож прокси (app/proxyguard.go) — второй процесс UniConnect.exe без окна. Запускает его посредник, который сразу
// завершается: иначе «Снять задачу» в диспетчере вместе с программой закрыла бы и сторожа, её дочерний процесс.
const (
	guardFlag  = "--proxy-guard"
	guardStart = "--proxy-guard-start"
)

func launchGuard(data string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := guardCommand(ctx, guardStart, strconv.Itoa(os.Getpid()), data)
	if err == nil {
		err = c.Run() // посредник завершился — сторож запущен и от программы уже не зависит
	}
	if err != nil {
		logLine("Сторож прокси не запустился: " + err.Error())
	}
}

func guardCommand(ctx context.Context, args ...string) (*exec.Cmd, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	c := exec.CommandContext(ctx, exe, args...)
	c.Dir = os.TempDir() // не держать папку программы
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return c, nil
}

// runGuard — true: это запуск посредника или сторожа, а не программы.
func runGuard(args []string) bool {
	if len(args) != 3 || args[0] != guardFlag && args[0] != guardStart {
		return false
	}
	if args[0] == guardStart {
		c, err := guardCommand(context.Background(), guardFlag, args[1], args[2])
		if err == nil {
			err = c.Start()
		}
		if err != nil {
			os.Exit(1)
		}
		return true
	}
	debug.SetMemoryLimit(24 << 20)
	pid, _ := strconv.Atoi(args[1])
	if msg := app.GuardProxy(args[2], pid, answering); msg != "" {
		logFile, _ = os.OpenFile(filepath.Join(args[2], "server.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		logLine(msg)
	}
	return true
}

// answering — UniConnect работает (например, новая копия сразу после обновления).
func answering() bool {
	c := http.Client{Timeout: 1500 * time.Millisecond, Transport: &http.Transport{DisableKeepAlives: true}}
	res, err := c.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/ping")
	if err != nil {
		return false
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64))
	return true
}

// firstToEnd — при выключении Windows узнать об этом раньше ядра и других программ: прокси надо успеть вернуть.
func firstToEnd() {
	_, _, _ = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetProcessShutdownParameters").Call(0x3FF, 0)
}
