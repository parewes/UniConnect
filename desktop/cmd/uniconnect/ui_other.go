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

// showWindow — окно без вкладок и строки адреса, если в системе есть браузер на Chromium, иначе вкладка в обычном браузере.
func showWindow() {
	if runtime.GOOS == "darwin" { // в UniConnect.app окно своё (packaging/macos/App.swift), сюда попадают из Терминала
		_ = exec.Command("open", appURL).Start()
		return
	}
	for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "brave-browser", "vivaldi-stable"} {
		if path, err := exec.LookPath(name); err == nil && asUser(path, "--app="+appURL, "--class=UniConnect").Start() == nil {
			return
		}
	}
	_ = asUser("xdg-open", appURL).Start()
}

// asUser — программу запустили через sudo: браузеру права root не нужны, и открыться он должен у того, кто сидит за компьютером.
func asUser(name string, args ...string) *exec.Cmd {
	user := os.Getenv("SUDO_USER")
	if os.Geteuid() != 0 || user == "" || user == "root" {
		return exec.Command(name, args...)
	}
	all := []string{"-u", user, "-H", "env"}
	for _, k := range []string{"DISPLAY", "WAYLAND_DISPLAY", "XAUTHORITY", "XDG_RUNTIME_DIR", "DBUS_SESSION_BUS_ADDRESS"} {
		if v := os.Getenv(k); v != "" {
			all = append(all, k+"="+v)
		}
	}
	if id := os.Getenv("SUDO_UID"); id != "" && os.Getenv("XDG_RUNTIME_DIR") == "" {
		all = append(all, "XDG_RUNTIME_DIR=/run/user/"+id, "DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/"+id+"/bus")
	}
	return exec.Command("sudo", append(append(all, name), args...)...)
}

// Своего окна на Go здесь нет: интерфейс показывает браузер, а на macOS — UniConnect.app.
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
