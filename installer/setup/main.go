//go:build windows

// UniConnect-windows-setup.exe: ставит UniConnect в %LOCALAPPDATA%\Programs\UniConnect,
// скачивает окно приложения (Electron), создаёт ярлыки и пункт в «Приложения и возможности».
// С ключом /uninstall работает как удаление (его копия лежит в папке программы как uninstall.exe).
package main

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"uniconnect/installer/win"
)

//go:embed payload.zip
var payload []byte

// подставляется при сборке: -ldflags "-X main.version=0.7.0"
var version = "0.0.0"

const appName = "UniConnect"

// файл удаления в папке программы (раньше назывался uninstall.exe)
const uninstName = "Uninstall UniConnect.exe"

func installDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = filepath.Join(os.Getenv("USERPROFILE"), "AppData", "Local")
	}
	return filepath.Join(base, "Programs", appName)
}

func main() {
	auto := false
	for _, a := range os.Args[1:] {
		if strings.EqualFold(a, "/uninstall") || strings.EqualFold(a, "--uninstall") {
			uninstall()
			return
		}
		if strings.EqualFold(a, "/update") || strings.EqualFold(a, "--update") {
			auto = true // кнопка «Обновить» в программе: ставим сразу, без вопросов, и запускаем UniConnect
		}
	}
	// «Uninstall UniConnect.exe», запущенный двойным щелчком (без ключа), — тоже удаление, а не установка
	if exe, err := os.Executable(); err == nil && strings.Contains(strings.ToLower(filepath.Base(exe)), "uninstall") {
		uninstall()
		return
	}
	install(auto)
}

/* ---------------- установка ---------------- */

func install(auto bool) {
	dir := installDir()
	_, statErr := os.Stat(filepath.Join(dir, "app", "server.js"))
	_, goErr := os.Stat(filepath.Join(dir, "UniConnect.exe"))
	update := statErr == nil || goErr == nil
	st := &uiState{progress: -1, showChecks: true, button: win.L("Установить", "Install"), title: win.L("Установка UniConnect ", "Install UniConnect ") + version,
		text: win.L("VPN-клиент для Windows: своё ядро в трёх вариантах, Zapret, WARP, веб-панель.\n\nПапка установки:\n", "VPN client for Windows: a core of its own in three editions, Zapret, WARP, web panel.\n\nInstall folder:\n") + dir}
	if update {
		st.title = win.L("Обновление UniConnect до ", "Update UniConnect to ") + version
		st.text = win.L("UniConnect уже установлен. Программа обновится, ваши серверы и настройки останутся на месте.\n\nПапка:\n", "UniConnect is already installed. It will be updated, your servers and settings stay in place.\n\nFolder:\n") + dir
		st.button = win.L("Обновить", "Update")
	}
	st.auto = auto
	var u *ui
	onInstall := func() {
		u = theUI
		desktop := checked(u.desktop)
		u.update(func(s *uiState) {
			s.busy, s.showChecks, s.progress, s.status, s.failed = true, false, 0, win.L("Подготовка…", "Preparing…"), false
		})
		go func() {
			err := doInstall(dir, desktop, func(stage string, p float64) {
				u.update(func(s *uiState) { s.status = stage; s.progress = int(p * 1000) })
			})
			u.update(func(s *uiState) {
				s.busy = false
				if err != nil {
					s.failed, s.progress, s.showChecks = true, -1, true
					s.status = win.L("Не получилось. Проверьте интернет и нажмите «Повторить».", "Failed. Check your internet connection and press “Retry”.")
					s.button = win.L("Повторить", "Retry")
					return
				}
				s.done, s.progress = true, 1000
				s.title = win.L("UniConnect установлен", "UniConnect is installed")
				s.text = win.L("Готово. UniConnect есть в меню «Пуск»"+map[bool]string{true: " и на рабочем столе", false: ""}[desktop]+".\n\nПри запуске Windows попросит права администратора: они нужны для TUN, Zapret и аварийного отключения.", "Done. UniConnect is in the Start menu"+map[bool]string{true: " and on the desktop", false: ""}[desktop]+".\n\nWhen it starts, Windows asks for administrator rights: they are needed for TUN, Zapret and the kill switch.")
				s.status = ""
				s.button = win.L("Готово", "Finish")
			})
			if err == nil && auto {
				time.Sleep(700 * time.Millisecond)
				pPostMessage.Call(u.hwnd, wmCommand, idInstall, 0) // «Готово»: запустить UniConnect и закрыть окно
			}
			if err != nil {
				win.MessageBox(u.hwnd, win.L("Установка не завершена:\n\n", "Installation did not finish:\n\n")+err.Error(), "UniConnect", win.MB_OK|win.MB_ICONERROR)
			}
		}()
	}
	onFinish := func(launch bool) {
		if launch {
			if err := win.ShellExecute("open", filepath.Join(dir, "UniConnect.exe"), "", dir); err != nil {
				win.MessageBox(0, err.Error(), "UniConnect", win.MB_OK|win.MB_ICONWARNING)
			}
		}
	}
	runUI(st, onInstall, onFinish, win.L("Установка UniConnect", "UniConnect Setup"))
}

func doInstall(dir string, desktop bool, progress func(string, float64)) error {
	step := func(from, to float64) func(string, float64) {
		return func(s string, p float64) { progress(s, from+(to-from)*p) }
	}
	progress(win.L("Закрываю запущенный UniConnect…", "Closing running UniConnect…"), 0.01)
	stopRunning(dir)

	progress(win.L("Копирую файлы…", "Copying files…"), 0.03)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf(win.L("не могу создать папку %s: %w", "cannot create folder %s: %w"), dir, err)
	}
	os.RemoveAll(filepath.Join(dir, "app")) // старые файлы программы; config и runtime не трогаем
	zr, err := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		return fmt.Errorf(win.L("установщик повреждён: %w", "the installer is damaged: %w"), err)
	}
	keep := func(rel string) bool { // настройки и скачанные ядра пользователя не затираем
		if strings.HasPrefix(rel, "config/") || strings.HasPrefix(rel, "runtime/") {
			_, e := os.Stat(filepath.Join(dir, filepath.FromSlash(rel)))
			return e == nil
		}
		return false
	}
	if err := win.Unzip(zr, dir, true, keep, func(p float64) { step(0.03, 0.12)(win.L("Копирую файлы…", "Copying files…"), p) }); err != nil {
		return fmt.Errorf(win.L("не удалось скопировать файлы: %w", "could not copy files: %w"), err)
	}
	self, _ := os.Executable()
	if b, err := os.ReadFile(self); err == nil {
		os.WriteFile(filepath.Join(dir, uninstName), b, 0o755)
	}
	os.Remove(filepath.Join(dir, "uninstall.exe")) // старое имя из 0.7.0

	if goPayload() {
		// версия на Go: окно и backend в UniConnect.exe, ядро в bin; Electron и Node больше не нужны
		for _, old := range []string{"launcher", filepath.Join("runtime", "electron"), "Запустить.bat", "Собрать UniConnect.exe.bat"} {
			os.RemoveAll(filepath.Join(dir, old))
		}
		if _, err := os.Stat(filepath.Join(dir, "bin", "cores.json")); err == nil { // вместо одного прежнего ядра — три новых
			os.Remove(filepath.Join(dir, "bin", "uniconnect-core.exe"))
		}
	} else if win.ElectronReady(dir) {
		progress(win.L("Окно приложения уже скачано", "App window already downloaded"), 0.9)
		if err := win.RefreshStub(dir); err != nil {
			return err
		}
	} else if err := win.InstallElectron(dir, step(0.12, 0.92)); err != nil {
		return err
	}

	progress(win.L("Создаю ярлыки…", "Creating shortcuts…"), 0.95)
	if err := shortcuts(dir, desktop); err != nil {
		return fmt.Errorf(win.L("ярлыки: %w", "shortcuts: %w"), err)
	}
	progress(win.L("Готово", "Done"), 1)
	return nil
}

// Закрыть UniConnect из этой папки (окно, ядра, winws), иначе файлы заняты
// goPayload — внутри установщика версия на Go (нет app/server.js).
func goPayload() bool {
	zr, err := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		return false
	}
	for _, f := range zr.File {
		if f.Name == "UniConnect/app/server.js" {
			return false
		}
	}
	return true
}

// Заодно выключаем Zapret (winws и драйвер WinDivert держат файлы в zapret\bin); после запуска новой версии
// программа включит его снова, если он был включён в настройках.
func stopRunning(dir string) {
	win.PowerShell(`schtasks /End /TN "UniConnect Service" 2>$null | Out-Null`)
	win.PowerShell(`$d = ` + win.PSQuote(dir) + `
Get-Process | Where-Object { $_.Path -and $_.Path.StartsWith($d, [StringComparison]::OrdinalIgnoreCase) } | Stop-Process -Force -ErrorAction SilentlyContinue
Get-Process UniConnect, uniconnect-core, winws, winws2 -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
sc.exe stop WinDivert 2>$null | Out-Null
` + win.ProxyBack(dir))
	time.Sleep(1500 * time.Millisecond)
}

func dirSizeKB(dir string) int64 {
	var n int64
	filepath.Walk(dir, func(_ string, i os.FileInfo, err error) error {
		if err == nil && !i.IsDir() {
			n += i.Size()
		}
		return nil
	})
	return n / 1024
}

func shortcuts(dir string, desktop bool) error {
	desk := "$false"
	if desktop {
		desk = "$true"
	}
	_, err := win.PowerShell(fmt.Sprintf(`$ErrorActionPreference = 'Stop'
$dir = %s
$ws = New-Object -ComObject WScript.Shell
function Make($path) {
  $l = $ws.CreateShortcut($path)
  $l.TargetPath = Join-Path $dir 'UniConnect.exe'
  $l.WorkingDirectory = $dir
  $ico = Join-Path $dir 'app\assets\icon.ico'
  if (-not (Test-Path $ico)) { $ico = Join-Path $dir 'UniConnect.exe' }
  $l.IconLocation = $ico + ',0'
  $l.Description = 'UniConnect VPN'
  $l.Save()
}
Make (Join-Path ([Environment]::GetFolderPath('Programs')) 'UniConnect.lnk')
if (%s) { Make (Join-Path ([Environment]::GetFolderPath('Desktop')) 'UniConnect.lnk') }
$k = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\UniConnect'
New-Item -Path $k -Force | Out-Null
$un = Join-Path $dir 'Uninstall UniConnect.exe'
$s = @{ DisplayName = 'UniConnect'; DisplayVersion = %s; Publisher = 'UniConnect'; DisplayIcon = (Join-Path $dir 'UniConnect.exe'); InstallLocation = $dir; UninstallString = ('"' + $un + '" /uninstall') }
foreach ($n in $s.Keys) { New-ItemProperty -Path $k -Name $n -Value $s[$n] -PropertyType String -Force | Out-Null }
foreach ($n in 'NoModify', 'NoRepair') { New-ItemProperty -Path $k -Name $n -Value 1 -PropertyType DWord -Force | Out-Null }
New-ItemProperty -Path $k -Name EstimatedSize -Value %d -PropertyType DWord -Force | Out-Null
`, win.PSQuote(dir), desk, win.PSQuote(version), dirSizeKB(dir)))
	return err
}

/* ---------------- удаление ---------------- */

func uninstall() {
	exe, _ := os.Executable()
	dir := filepath.Dir(exe)
	if _, err := os.Stat(filepath.Join(dir, "app", "server.js")); err != nil {
		dir = installDir()
	}
	if win.MessageBox(0, win.L("Удалить UniConnect с этого компьютера?\n\n", "Remove UniConnect from this computer?\n\n")+dir, win.L("Удаление UniConnect", "Uninstall UniConnect"), win.MB_YESNO|win.MB_ICONQUESTION) != win.IDYES {
		return
	}
	wipe := win.MessageBox(0, win.L("Удалить и ваши настройки, серверы и подписки (папка config)?\n\n«Нет» — оставить их, чтобы после переустановки всё вернулось.", "Also remove your settings, servers and subscriptions (config folder)?\n\n“No” keeps them, so everything comes back after reinstalling."), win.L("Удаление UniConnect", "Uninstall UniConnect"), win.MB_YESNO|win.MB_ICONQUESTION) == win.IDYES

	// закрыть программу и вернуть то, что она могла оставить: блокировку брандмауэра, системный прокси, автозапуск
	win.PowerShell(`$d = ` + win.PSQuote(dir) + `
Get-Process | Where-Object { $_.Path -and $_.Path.StartsWith($d, [StringComparison]::OrdinalIgnoreCase) } | Stop-Process -Force -ErrorAction SilentlyContinue
Start-Sleep -Milliseconds 1200
` + win.ProxyBack(dir) + `$st = Join-Path $d 'config\state.json'
if (Test-Path $st) {
  try {
    $j = Get-Content $st -Raw -Encoding UTF8 | ConvertFrom-Json
    if ($j.killSaved) { $p = 'domainprofile', 'privateprofile', 'publicprofile'; for ($i = 0; $i -lt 3; $i++) { netsh advfirewall set $p[$i] firewallpolicy $j.killSaved[$i] | Out-Null } }
  } catch {}
}
netsh advfirewall firewall delete rule name=UniConnect-KillSwitch | Out-Null
netsh advfirewall firewall delete rule name=UniConnect-Guard | Out-Null
# Zapret: драйвер WinDivert, который запускал winws.exe
Get-Process winws, winws2 -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
sc.exe stop WinDivert 2>$null | Out-Null
sc.exe delete WinDivert 2>$null | Out-Null
# кэш и данные окна приложения (Electron)
foreach ($n in 'uniconnect', 'UniConnect') { Remove-Item (Join-Path $env:APPDATA $n) -Recurse -Force -ErrorAction SilentlyContinue }
schtasks /Delete /TN UniConnect /F 2>$null | Out-Null
schtasks /Delete /TN "UniConnect Service" /F 2>$null | Out-Null
Remove-Item (Join-Path ([Environment]::GetFolderPath('Programs')) 'UniConnect.lnk') -Force -ErrorAction SilentlyContinue
Remove-Item (Join-Path ([Environment]::GetFolderPath('Desktop')) 'UniConnect.lnk') -Force -ErrorAction SilentlyContinue
Remove-Item 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\UniConnect' -Recurse -Force -ErrorAction SilentlyContinue`)

	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		n := e.Name()
		if strings.EqualFold(n, filepath.Base(exe)) || (!wipe && strings.EqualFold(n, "config")) {
			continue
		}
		os.RemoveAll(filepath.Join(dir, n))
	}
	// сам себя удалить нельзя, пока запущен: это сделает cmd через пару секунд
	tail := `del /f /q "` + exe + `"`
	if wipe {
		tail = `rmdir /s /q "` + dir + `"`
	}
	c := win.Hidden("cmd.exe")
	c.SysProcAttr.CmdLine = "cmd.exe /c ping -n 3 127.0.0.1 >nul & " + tail // своя строка: экранирование Go cmd не понимает
	c.Start()
	msg := win.L("UniConnect удалён.", "UniConnect has been removed.")
	if !wipe {
		msg += win.L("\n\nНастройки и серверы остались в папке:\n", "\n\nSettings and servers are kept in:\n") + filepath.Join(dir, "config")
	}
	win.MessageBox(0, msg, win.L("Удаление UniConnect", "Uninstall UniConnect"), win.MB_OK|win.MB_ICONINFO)
}
