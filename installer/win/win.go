//go:build windows

// Общие функции установщика и лаунчера: окна сообщений, запуск программ, PowerShell, скачивание и распаковка.
package win

import (
	"archive/zip"
	"encoding/base64"
	"fmt"
	"hash/crc32"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var (
	User32   = syscall.NewLazyDLL("user32.dll")
	Kernel32 = syscall.NewLazyDLL("kernel32.dll")
	Gdi32    = syscall.NewLazyDLL("gdi32.dll")
	Comctl32 = syscall.NewLazyDLL("comctl32.dll")
	Shell32  = syscall.NewLazyDLL("shell32.dll")

	pMessageBoxW     = User32.NewProc("MessageBoxW")
	pShellExecuteW   = Shell32.NewProc("ShellExecuteW")
	pGetModuleHandle = Kernel32.NewProc("GetModuleHandleW")
)

const (
	MB_OK            = 0x0
	MB_OKCANCEL      = 0x1
	MB_YESNO         = 0x4
	MB_ICONERROR     = 0x10
	MB_ICONQUESTION  = 0x20
	MB_ICONWARNING   = 0x30
	MB_ICONINFO      = 0x40
	MB_DEFBUTTON2    = 0x100
	MB_SETFOREGROUND = 0x10000
	IDOK             = 1
	IDYES            = 6
)

// U: строка → UTF-16 для WinAPI
func U(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

func UP(s string) uintptr { return uintptr(unsafe.Pointer(U(s))) }

func MessageBox(owner uintptr, text, title string, flags uint32) int {
	r, _, _ := pMessageBoxW.Call(owner, UP(text), UP(title), uintptr(flags|MB_SETFOREGROUND))
	return int(r)
}

func ModuleHandle() uintptr { h, _, _ := pGetModuleHandle.Call(0); return h }

// ShellExecute: запуск с учётом манифеста (requireAdministrator покажет окно UAC)
func ShellExecute(verb, file, args, dir string) error {
	var a, d uintptr
	if args != "" {
		a = UP(args)
	}
	if dir != "" {
		d = UP(dir)
	}
	r, _, _ := pShellExecuteW.Call(0, UP(verb), UP(file), a, d, 1)
	if r <= 32 {
		return fmt.Errorf("не удалось запустить %s (код %d)", filepath.Base(file), r)
	}
	return nil
}

// Hidden: консольная программа без мигающего окна
func Hidden(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return c
}

// PowerShell: скрипт передаётся в -EncodedCommand (UTF-16), поэтому кириллица и кавычки не ломаются
func PowerShell(script string) (string, error) {
	u := utf16.Encode([]rune("$ProgressPreference='SilentlyContinue'\n" + script))
	b := make([]byte, len(u)*2)
	for i, c := range u {
		b[2*i], b[2*i+1] = byte(c), byte(c>>8)
	}
	out, err := Hidden("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand", base64.StdEncoding.EncodeToString(b)).CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// PSQuote: строка в одинарных кавычках PowerShell
func PSQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// Download: скачивание с ходом загрузки (progress от 0 до 1)
func Download(url, dest string, minBytes int64, progress func(float64)) error {
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, ResponseHeaderTimeout: 30 * time.Second, TLSHandshakeTimeout: 20 * time.Second}}
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", "UniConnect-Setup")
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("HTTP %d", res.StatusCode)
	}
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	total := res.ContentLength
	var got int64
	buf := make([]byte, 256<<10)
	last := time.Now()
	for {
		n, rerr := res.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				return werr
			}
			got += int64(n)
			if total > 0 && progress != nil && time.Since(last) > 100*time.Millisecond {
				progress(float64(got) / float64(total))
				last = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			return rerr
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if got < minBytes {
		return fmt.Errorf("скачался неполный файл (%d КБ)", got/1024)
	}
	return nil
}

// Unzip: распаковка; strip убирает первую папку пути (архив вида UniConnect/...); skip — что не трогать
func Unzip(r *zip.Reader, dest string, strip bool, skip func(rel string) bool, progress func(float64)) error {
	for i, f := range r.File {
		name := strings.ReplaceAll(f.Name, "\\", "/")
		if strip {
			if j := strings.Index(name, "/"); j >= 0 {
				name = name[j+1:]
			} else {
				continue
			}
		}
		if name == "" || strings.Contains(name, "..") {
			continue
		}
		if skip != nil && skip(name) {
			continue
		}
		p := filepath.Join(dest, filepath.FromSlash(name))
		if f.FileInfo().IsDir() || strings.HasSuffix(name, "/") {
			if err := os.MkdirAll(p, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := writeFile(f, p); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if progress != nil && i%20 == 0 {
			progress(float64(i) / float64(len(r.File)))
		}
	}
	return nil
}

// sameFile — на диске уже ровно этот файл (размер и CRC32): переписывать незачем, даже если он занят.
func sameFile(f *zip.File, p string) bool {
	in, err := os.Open(p)
	if err != nil {
		return false
	}
	defer in.Close()
	h := crc32.NewIEEE()
	n, err := io.Copy(h, in)
	return err == nil && uint64(n) == f.UncompressedSize64 && h.Sum32() == f.CRC32
}

func writeFile(f *zip.File, p string) error {
	if sameFile(f, p) {
		return nil
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	// занятый файл (запущенный .exe, библиотека) удалить нельзя, а переименовать можно: отодвигаем его в сторону
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		os.Remove(p + ".old")
		_ = os.Rename(p, p+".old")
	}
	w, err := os.Create(p)
	if err != nil {
		return err
	}
	if _, err := io.Copy(w, rc); err != nil {
		w.Close()
		return err
	}
	return w.Close()
}

// CopyDir: копирование папки (заготовка оболочки Electron)
func CopyDir(src, dst string) error {
	return filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		t := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(t, 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(t, b, 0o644)
	})
}

var pGetUILang = Kernel32.NewProc("GetUserDefaultUILanguage")

// RU: Windows на русском, украинском или белорусском — тексты по-русски, иначе по-английски
var RU = func() bool {
	l, _, _ := pGetUILang.Call()
	p := l & 0x3FF
	return p == 0x19 || p == 0x22 || p == 0x23
}()

// L: текст на языке Windows
func L(ru, en string) string {
	if RU {
		return ru
	}
	return en
}
