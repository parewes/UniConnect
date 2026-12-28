//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
)

func userBase() string {
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "Application Support", "UniConnect")
	}
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "uniconnect")
	}
	return filepath.Join(home, ".config", "uniconnect")
}

func elevate() bool { return false }

func runGuard([]string) bool { return false }
func launchGuard(string)     {} // сторож прокси нужен только в Windows

func fatal(f string, a ...any) { fmt.Fprintf(os.Stderr, f+"\n", a...); os.Exit(1) }

var appURL string

func showWindow() {
	cmd := "xdg-open"
	if runtime.GOOS == "darwin" {
		cmd = "open"
	}
	_ = exec.Command(cmd, appURL).Start()
}

// Пока окно на Go есть только для Windows: здесь интерфейс открывается в браузере.
func runUI(url, _ string, minimized bool) {
	appURL = url
	fmt.Println("UniConnect:", url)
	backend.WatchGames(func(bool) {}) // вкладку браузера закрыть нельзя, но фоновые проверки серверов в игре приостанавливаются
	if !minimized && os.Getenv("UNICONNECT_NO_WINDOW") == "" {
		showWindow()
	}
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	<-ch
	quit()
}
