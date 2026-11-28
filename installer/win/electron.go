//go:build windows

package win

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Окно приложения: Electron той же версии, что и в launcher/setup-electron.ps1
const ElectronVersion = "33.2.1"

const electronMarker = "uniconnect-electron.txt"

func ElectronExe(root string) string {
	return filepath.Join(root, "runtime", "electron", "UniConnect.exe")
}

func ElectronReady(root string) bool {
	b, err := os.ReadFile(filepath.Join(root, "runtime", "electron", electronMarker))
	if _, e2 := os.Stat(ElectronExe(root)); e2 != nil {
		return false
	}
	return err == nil && strings.TrimSpace(string(b)) == ElectronVersion
}

// RefreshStub: свежая «прослойка» из launcher/electron-stub (она запускает app/electron-main.cjs)
func RefreshStub(root string) error {
	return CopyDir(filepath.Join(root, "launcher", "electron-stub"), filepath.Join(root, "runtime", "electron", "resources", "app"))
}

// InstallElectron: скачивает Electron (GitHub, затем зеркало), распаковывает в runtime\electron
func InstallElectron(root string, progress func(stage string, p float64)) error {
	name := fmt.Sprintf("electron-v%s-win32-x64.zip", ElectronVersion)
	urls := []string{
		"https://github.com/electron/electron/releases/download/v" + ElectronVersion + "/" + name,
		"https://npmmirror.com/mirrors/electron/" + ElectronVersion + "/" + name,
	}
	zipPath := filepath.Join(os.TempDir(), name)
	var errs []string
	ok := false
	for i, u := range urls {
		src := "GitHub"
		if i > 0 {
			src = L("зеркало", "mirror")
		}
		progress(L("Скачиваю окно приложения (", "Downloading the app window (")+src+")…", 0)
		err := Download(u, zipPath, 50<<20, func(p float64) {
			progress(L("Скачиваю окно приложения (", "Downloading the app window (")+src+")…", p)
		})
		if err == nil {
			ok = true
			break
		}
		errs = append(errs, src+": "+err.Error())
	}
	if !ok {
		return fmt.Errorf(L("не удалось скачать Electron.\n%s", "could not download Electron.\n%s"), strings.Join(errs, "\n"))
	}
	defer os.Remove(zipPath)
	progress(L("Распаковываю окно приложения…", "Unpacking the app window…"), 0)
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("архив Electron повреждён: %w", err)
	}
	defer r.Close()
	dest := filepath.Join(root, "runtime", "electron")
	tmp := dest + ".new"
	os.RemoveAll(tmp)
	if err := Unzip(&r.Reader, tmp, false, nil, func(p float64) {
		progress(L("Распаковываю окно приложения…", "Unpacking the app window…"), p)
	}); err != nil {
		return err
	}
	if err := os.Rename(filepath.Join(tmp, "electron.exe"), filepath.Join(tmp, "UniConnect.exe")); err != nil {
		return fmt.Errorf("в архиве нет electron.exe: %w", err)
	}
	os.RemoveAll(dest)
	if err := os.Rename(tmp, dest); err != nil {
		return err
	}
	if err := RefreshStub(root); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dest, electronMarker), []byte(ElectronVersion), 0o644)
}
