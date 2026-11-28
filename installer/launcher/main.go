//go:build windows

// UniConnect.exe: лаунчер в папке программы. Манифест просит права администратора (TUN, Zapret,
// аварийное отключение), затем запускается окно приложения runtime\electron\UniConnect.exe.
// Если окна ещё нет (портативная папка без установщика), оно один раз скачивается.
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"uniconnect/installer/win"
)

func main() {
	exe, _ := os.Executable()
	root := filepath.Dir(exe)
	if _, err := os.Stat(filepath.Join(root, "app", "electron-main.cjs")); err != nil {
		win.MessageBox(0, win.L("Рядом с UniConnect.exe нет папки app. Переустановите UniConnect или распакуйте архив целиком.", "There is no app folder next to UniConnect.exe. Reinstall UniConnect or unpack the whole archive."), "UniConnect", win.MB_OK|win.MB_ICONERROR)
		os.Exit(1)
	}
	el := win.ElectronExe(root)
	if _, err := os.Stat(el); err != nil {
		if win.MessageBox(0, win.L("Нужно один раз скачать окно приложения (около 110 МБ). Это займёт минуту-две.\n\nПродолжить?", "The app window needs to be downloaded once (about 110 MB). It takes a minute or two.\n\nContinue?"), "UniConnect", win.MB_OKCANCEL|win.MB_ICONINFO) != win.IDOK {
			return
		}
		// видимое окно PowerShell с ходом загрузки
		c := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", filepath.Join(root, "launcher", "setup-electron.ps1"))
		c.Dir = root
		c.Run()
		if _, err := os.Stat(el); err != nil {
			win.MessageBox(0, win.L("Не удалось подготовить окно приложения. Проверьте интернет и запустите UniConnect ещё раз.\n\nЗапасной вариант: «Запустить.bat» в папке программы.", "Could not prepare the app window. Check your internet connection and start UniConnect again.\n\nFallback: “Запустить.bat” in the app folder."), "UniConnect", win.MB_OK|win.MB_ICONERROR)
			os.Exit(1)
		}
	}
	args := os.Args[1:]
	c := exec.Command(el, args...)
	c.Dir = root
	if err := c.Start(); err != nil {
		win.MessageBox(0, win.L("Не удалось запустить UniConnect: ", "Could not start UniConnect: ")+err.Error()+"\n\n"+strings.Join(append([]string{el}, args...), " "), "UniConnect", win.MB_OK|win.MB_ICONERROR)
		os.Exit(1)
	}
}
