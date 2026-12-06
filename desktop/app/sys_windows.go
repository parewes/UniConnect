//go:build windows

package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	. "github.com/parewes/UniConnect/desktop/logic"
)

const isWindows = true
const osName = "win32"

// hideWindow — служебные программы (netsh, schtasks, ping) запускаются без чёрного окна.
func hideWindow(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

const inetKey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`
const bypassWin = "localhost;127.*;10.*;172.16.*;172.17.*;172.18.*;172.19.*;172.2*;172.30.*;172.31.*;192.168.*;<local>"

var wininet = windows.NewLazySystemDLL("wininet.dll")
var internetSetOption = wininet.NewProc("InternetSetOptionW")

func refreshInet() {
	internetSetOption.Call(0, 39, 0, 0) // INTERNET_OPTION_SETTINGS_CHANGED
	internetSetOption.Call(0, 37, 0, 0) // INTERNET_OPTION_REFRESH
}

func setSystemProxy(host string, http, socks int) (string, error) {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, inetKey, registry.SET_VALUE)
	if err != nil {
		return "", err
	}
	defer k.Close()
	if err := k.SetStringValue("ProxyServer", fmt.Sprintf("%s:%d", host, http)); err != nil {
		return "", err
	}
	_ = k.SetStringValue("ProxyOverride", bypassWin)
	if err := k.SetDWordValue("ProxyEnable", 1); err != nil {
		return "", err
	}
	refreshInet()
	return "", nil
}

func clearSystemProxy() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, inetKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	err = k.SetDWordValue("ProxyEnable", 0)
	refreshInet()
	return err
}

func isAdmin() bool {
	var sid *windows.SID
	if err := windows.AllocateAndInitializeSid(&windows.SECURITY_NT_AUTHORITY, 2, windows.SECURITY_BUILTIN_DOMAIN_RID, windows.DOMAIN_ALIAS_RID_ADMINS, 0, 0, 0, 0, 0, 0, &sid); err != nil {
		return false
	}
	defer windows.FreeSid(sid)
	ok, err := windows.Token(0).IsMember(sid)
	return err == nil && ok
}

func runHidden(name string, args ...string) (string, error) {
	c := exec.Command(name, args...)
	hideWindow(c)
	out, err := c.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// netsh: аргументы с кавычками (program="C:\…") передаются как есть
func netsh(args ...string) (string, error) {
	c := exec.Command("netsh")
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000, CmdLine: "netsh " + strings.Join(args, " ")}
	out, err := c.CombinedOutput()
	if err != nil {
		line := strings.SplitN(strings.TrimSpace(string(out)), "\n", 2)[0]
		return "", fmt.Errorf("netsh %s: %s", strings.Join(args[:min(3, len(args))], " "), OrS(line, err.Error()))
	}
	return string(out), nil
}

const autostartTask = "UniConnect"

func isAutostart() bool {
	_, err := runHidden("schtasks", "/Query", "/TN", autostartTask)
	return err == nil
}

// setAutostart — задача планировщика при входе в систему, с правами администратора (без окна UAC).
func setAutostart(on bool, exe string) error {
	if !on {
		out, err := runHidden("schtasks", "/Delete", "/TN", autostartTask, "/F")
		if err != nil && isAutostart() {
			return fmt.Errorf("Не удалось убрать автозапуск: %s", strings.SplitN(out, "\n", 2)[0])
		}
		return nil
	}
	out, err := runHidden("schtasks", "/Create", "/TN", autostartTask, "/TR", fmt.Sprintf(`"%s" --minimized`, exe), "/SC", "ONLOGON", "/RL", "HIGHEST", "/DELAY", "0000:10", "/F")
	if err != nil {
		return fmt.Errorf("Не удалось создать задачу автозапуска (нужны права администратора): %s", strings.SplitN(out, "\n", 2)[0])
	}
	return nil
}

const bootTask = "UniConnect Service"

func isBootStart() bool {
	_, err := runHidden("schtasks", "/Query", "/TN", bootTask)
	return err == nil
}

// setBootStart — VPN поднимается при загрузке Windows, ещё до входа пользователя: задача планировщика ONSTART от имени
// SYSTEM запускает программу без окна (--service). Когда пользователь войдёт и откроет UniConnect, окно и трей
// берёт на себя обычный экземпляр (служба передаёт ему работу и подключение поднимается заново, без утечек).
func setBootStart(on bool, exe, data, rt string) error {
	if !on {
		out, err := runHidden("schtasks", "/Delete", "/TN", bootTask, "/F")
		if err != nil && isBootStart() {
			return fmt.Errorf("Не удалось убрать запуск до входа в систему: %s", strings.SplitN(out, "\n", 2)[0])
		}
		return nil
	}
	tr := fmt.Sprintf(`"%s" --service --data "%s" --runtime "%s"`, exe, data, rt)
	out, err := runHidden("schtasks", "/Create", "/TN", bootTask, "/TR", tr, "/SC", "ONSTART", "/RU", "SYSTEM", "/RL", "HIGHEST", "/F")
	if err != nil {
		return fmt.Errorf("Не удалось создать задачу запуска при загрузке (нужны права администратора): %s", strings.SplitN(out, "\n", 2)[0])
	}
	return nil
}

// runningProcesses — имена запущенных программ.
func runningProcesses() []string {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)
	e := windows.ProcessEntry32{Size: uint32(sizeofProcessEntry)}
	var out []string
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		out = append(out, windows.UTF16ToString(e.ExeFile[:]))
	}
	return out
}

var shQueryNotify = windows.NewLazySystemDLL("shell32.dll").NewProc("SHQueryUserNotificationState")

// fullscreenBusy — Windows сообщает, что на переднем плане полноэкранное приложение Direct3D (игра) или идёт презентация.
// QUNS_BUSY (2) — полноэкранное окно, QUNS_RUNNING_D3D_FULL_SCREEN (3), QUNS_PRESENTATION_MODE (4).
// Обычное окно с играми «без рамки» тоже считается полноэкранным. Видео в браузере на весь экран — тоже, и это нормально:
// окно UniConnect им не нужно.
func fullscreenBusy() bool {
	if shQueryNotify.Find() != nil {
		return false
	}
	var state uint32
	if hr, _, _ := shQueryNotify.Call(uintptr(unsafe.Pointer(&state))); hr != 0 {
		return false
	}
	return state == 3 // только эксклюзивный полноэкранный Direct3D: «занято» (2) бывает и от видео, и от F11 в браузере
}

func openPath(p string) { c := exec.Command("explorer.exe", p); hideWindow(c); _ = c.Start() }

// setShortcutIcon — значок ярлыков UniConnect в меню «Пуск» и на рабочем столе.
func setShortcutIcon(ico string) error {
	q := strings.ReplaceAll(ico, "'", "''")
	exe, _ := os.Executable()
	qe := strings.ReplaceAll(exe, "'", "''")
	// все ярлыки на UniConnect.exe: меню «Пуск», рабочий стол и закреплённые на панели задач
	script := `$ErrorActionPreference = 'SilentlyContinue'
$ws = New-Object -ComObject WScript.Shell
$pin = Join-Path $env:APPDATA 'Microsoft\Internet Explorer\Quick Launch\User Pinned'
$dirs = @([Environment]::GetFolderPath('Programs'), [Environment]::GetFolderPath('Desktop'), [Environment]::GetFolderPath('CommonDesktopDirectory'), (Join-Path $pin 'TaskBar'), (Join-Path $pin 'StartMenu'))
foreach ($d in $dirs) {
  if (-not (Test-Path $d)) { continue }
  Get-ChildItem -Path $d -Filter *.lnk -Recurse | ForEach-Object {
    $l = $ws.CreateShortcut($_.FullName)
    if ($l.TargetPath -eq '` + qe + `' -or $_.BaseName -eq 'UniConnect') { $l.IconLocation = '` + q + `,0'; $l.Save() }
  }
}
ie4uinit.exe -show`
	_, err := PowerShell(script, 30*time.Second)
	// сказать Проводнику, что значки поменялись: панель задач и рабочий стол перерисуются сразу
	shell32 := syscall.NewLazyDLL("shell32.dll")
	if p := shell32.NewProc("SHChangeNotify"); p.Find() == nil {
		p.Call(0x08000000, 0, 0, 0) // SHCNE_ASSOCCHANGED, SHCNF_IDLIST
	}
	return err
}

// PowerShell — скрипт без окна; вывод в UTF-8.
func PowerShell(script string, timeout time.Duration) (string, error) {
	return runPS(script, timeout, false)
}

// PowerShellSTA — то же в однопоточном режиме (нужен для окон выбора файлов).
func PowerShellSTA(script string, timeout time.Duration) (string, error) {
	return runPS(script, timeout, true)
}

func runPS(script string, timeout time.Duration, sta bool) (string, error) {
	u := utf16.Encode([]rune("[Console]::OutputEncoding = [System.Text.Encoding]::UTF8\n" + script))
	raw := make([]byte, len(u)*2)
	for i, v := range u {
		raw[i*2], raw[i*2+1] = byte(v), byte(v>>8)
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	args := []string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass"}
	if sta {
		args = append(args, "-STA")
	}
	c := exec.CommandContext(ctx, "powershell", append(args, "-EncodedCommand", base64.StdEncoding.EncodeToString(raw))...)
	hideWindow(c)
	var out, errb bytes.Buffer
	c.Stdout, c.Stderr = &out, &errb
	if err := c.Run(); err != nil {
		return "", fmt.Errorf("PowerShell: %s", OrS(strings.SplitN(strings.TrimSpace(errb.String()), "\n", 2)[0], err.Error()))
	}
	return strings.TrimPrefix(out.String(), string(rune(0xFEFF))), nil
}

// saveFileDialog — системное окно «Сохранить как»; пустой путь — отменили.
func saveFileDialog(name, title, filter string) (string, error) {
	q := func(s string) string { return strings.ReplaceAll(s, "'", "''") }
	script := `Add-Type -AssemblyName System.Windows.Forms
$f = New-Object System.Windows.Forms.Form
$f.TopMost = $true; $f.ShowInTaskbar = $false; $f.Opacity = 0; $f.StartPosition = 'CenterScreen'; $f.Show()
$d = New-Object System.Windows.Forms.SaveFileDialog
$d.Title = '` + q(title) + `'; $d.FileName = '` + q(name) + `'; $d.Filter = '` + q(filter) + `'; $d.OverwritePrompt = $true
$d.InitialDirectory = [Environment]::GetFolderPath('MyDocuments')
$r = $d.ShowDialog($f)
$f.Close()
if ($r -eq [System.Windows.Forms.DialogResult]::OK) { $d.FileName } else { '' }`
	out, err := PowerShellSTA(script, 10*time.Minute)
	return strings.TrimSpace(out), err
}

// openURL — ссылку в браузере по умолчанию.
func openURL(u string) error {
	c := exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	hideWindow(c)
	return c.Start()
}
