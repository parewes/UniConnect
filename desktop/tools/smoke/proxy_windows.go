package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Остаётся ли прокси UniConnect в параметрах Windows. Проверка меняет настоящие параметры, убивает программу и посылает ей
// сообщение о выключении Windows, поэтому запускается только на машине GitHub Actions.

const (
	inetKey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`
	onceKey = `Software\Microsoft\Windows\CurrentVersion\RunOnce`
)

type winProxy struct {
	on               bool
	server, override string // пусто — значения нет
}

func (p winProxy) String() string {
	return fmt.Sprintf("включён=%v %q %q", p.on, p.server, p.override)
}

func readProxy() (p winProxy) {
	k, err := registry.OpenKey(registry.CURRENT_USER, inetKey, registry.QUERY_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	n, _, _ := k.GetIntegerValue("ProxyEnable")
	p.on = n != 0
	p.server, _, _ = k.GetStringValue("ProxyServer")
	p.override, _, _ = k.GetStringValue("ProxyOverride")
	return
}

func writeProxy(p winProxy) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, inetKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	for name, v := range map[string]string{"ProxyServer": p.server, "ProxyOverride": p.override} {
		if v == "" {
			_ = k.DeleteValue(name)
		} else if err := k.SetStringValue(name, v); err != nil {
			return err
		}
	}
	return k.SetDWordValue("ProxyEnable", map[bool]uint32{true: 1}[p.on])
}

// armed — записана ли команда, которая снимет прокси при следующем входе в Windows.
func armed() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, onceKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue("UniConnectProxy")
	return err == nil && strings.Contains(v, "ProxyEnable")
}

func expect(limit time.Duration, want winProxy) error {
	return wait(limit, func() error {
		if got := readProxy(); got != want {
			return fmt.Errorf("в параметрах Windows %v, а должно быть %v", got, want)
		}
		return nil
	})
}

// processes — номера процессов с таким именем; parent != 0 — только дочерние.
func processes(name string, parent int) (out []uint32) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return
	}
	defer windows.CloseHandle(snap)
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		file := strings.ToLower(windows.UTF16ToString(e.ExeFile[:]))
		start, any := strings.CutSuffix(strings.ToLower(name), "*") // имя файла ядра называет и профиль
		if (file == start || any && strings.HasPrefix(file, start)) && (parent == 0 || int(e.ParentProcessID) == parent) {
			out = append(out, e.ProcessID)
		}
	}
	return
}

// endSession — сказать программе, что Windows выключается: сообщение приходит окну её значка в трее.
func endSession(pid int) error {
	user32 := windows.NewLazySystemDLL("user32.dll")
	class, _ := windows.UTF16PtrFromString("SystrayClass")
	var h uintptr
	for {
		h, _, _ = user32.NewProc("FindWindowExW").Call(0, h, uintptr(unsafe.Pointer(class)), 0)
		if h == 0 {
			return errors.New("окно значка в трее не найдено")
		}
		var owner uint32
		user32.NewProc("GetWindowThreadProcessId").Call(h, uintptr(unsafe.Pointer(&owner)))
		if int(owner) == pid {
			break
		}
	}
	user32.NewProc("PostMessageW").Call(h, 0x16, 1, 0) // WM_ENDSESSION
	return nil
}

func checkProxy(dir string) error {
	if os.Getenv("GITHUB_ACTIONS") == "" {
		return errors.New("эта проверка меняет параметры Windows и запускается только на тестовой машине GitHub")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "uc-proxy-")
	if err != nil {
		return err
	}
	link, _, stop, err := startServer(dir, tmp, everything)
	if err != nil {
		return err
	}
	defer stop()
	before := readProxy()
	defer func() { _ = writeProxy(before) }()

	none, corp := winProxy{}, winProxy{true, "proxy.corp:3128", "*.corp;<local>"}
	var p *program
	ours := func() error { // наш прокси стоит
		return wait(30*time.Second, func() error {
			if got := readProxy(); !got.on || got.server != fmt.Sprintf("127.0.0.1:%d", p.httpPort) {
				return fmt.Errorf("прокси UniConnect не включился: %v", got)
			}
			return nil
		})
	}
	start := func(user winProxy) error {
		if err := writeProxy(user); err != nil {
			return err
		}
		if p, err = startProgram(dir, tmp, map[string]any{"systemProxy": true}); err != nil {
			return err
		}
		return nil
	}
	step := func(name string, f func() error) error {
		t := time.Now()
		if err := f(); err != nil {
			return p.fail(name, err)
		}
		fmt.Printf("OK %s (%.1f с)\n", name, time.Since(t).Seconds())
		return nil
	}

	if err := start(none); err != nil {
		return err
	}
	defer func() { p.kill() }()
	if err := p.addServer(link); err != nil {
		return err
	}
	if err := p.connect(); err != nil {
		return err
	}
	for _, s := range []struct {
		name string
		do   func() error
	}{
		{"VPN включён: прокси стоит, команда на случай сбоя записана", func() error {
			if err := ours(); err != nil {
				return err
			}
			if !armed() {
				return errors.New("нет команды для следующего входа")
			}
			return nil
		}},
		{"VPN выключен кнопкой: прокси убран, ядро наготове", func() error {
			if _, err := p.call("setMain", false); err != nil {
				return err
			}
			if err := expect(5*time.Second, none); err != nil {
				return err
			}
			if armed() || len(processes("uniconnect-core*", p.cmd.Process.Pid)) == 0 {
				return errors.New("осталась команда для входа или ядро остановилось")
			}
			return nil
		}},
		{"VPN снова включён: прокси вернулся", func() error {
			if _, err := p.call("setMain", true); err != nil {
				return err
			}
			return ours()
		}},
		{"Windows закрыла ядро: прокси убран и сразу не возвращается", func() error {
			for _, pid := range processes("uniconnect-core*", p.cmd.Process.Pid) {
				h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pid)
				if err != nil {
					return err
				}
				err = windows.TerminateProcess(h, 0x40010004)
				_ = windows.CloseHandle(h)
				if err != nil {
					return err
				}
			}
			if err := expect(5*time.Second, none); err != nil {
				return err
			}
			for end := time.Now().Add(12 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
				if got := readProxy(); got != none {
					return fmt.Errorf("прокси снова стоит: %v", got)
				}
			}
			return nil
		}},
		{"выключение отменили: подключение вернулось само", ours},
		{"программу убили вместе с дочерними: прокси убран", func() error {
			p.kill()
			if err := expect(40*time.Second, none); err != nil {
				return err
			}
			if armed() {
				return errors.New("осталась команда для следующего входа")
			}
			return nil
		}},
		{"запуск с ядром наготове: прокси пользователя не тронут", func() error {
			if err := start(corp); err != nil {
				return err
			}
			if err := wait(40*time.Second, func() error {
				if len(processes("uniconnect-core*", p.cmd.Process.Pid)) == 0 {
					return errors.New("ядро не запустилось")
				}
				return nil
			}); err != nil {
				return err
			}
			time.Sleep(5 * time.Second)
			return expect(0, corp)
		}},
		{"был свой прокси, программу убили: он вернулся", func() error {
			if err := p.connect(); err != nil {
				return err
			}
			if err := ours(); err != nil {
				return err
			}
			if armed() {
				return errors.New("при следующем входе выключился бы прокси пользователя")
			}
			p.kill()
			return expect(40*time.Second, corp)
		}},
		{"прокси сменила другая программа: не трогаем", func() error {
			if err := start(none); err != nil {
				return err
			}
			if err := p.connect(); err != nil {
				return err
			}
			if err := ours(); err != nil {
				return err
			}
			other := winProxy{true, "127.0.0.1:7890", "<local>"}
			if err := writeProxy(other); err != nil {
				return err
			}
			p.kill()
			time.Sleep(12 * time.Second)
			return expect(0, other)
		}},
		{"Windows выключается: прокси убран за пару секунд, программа вышла", func() error {
			if err := start(none); err != nil {
				return err
			}
			if err := p.connect(); err != nil {
				return err
			}
			if err := ours(); err != nil {
				return err
			}
			if err := endSession(p.cmd.Process.Pid); err != nil {
				return err
			}
			if err := expect(3*time.Second, none); err != nil {
				return err
			}
			return wait(20*time.Second, func() error {
				if n := len(processes("UniConnect.exe", 0)); n > 0 {
					return fmt.Errorf("процессов UniConnect осталось: %d", n)
				}
				return nil
			})
		}},
	} {
		if err := step(s.name, s.do); err != nil {
			return err
		}
	}
	return nil
}
