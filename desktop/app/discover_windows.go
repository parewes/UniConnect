package app

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	. "github.com/parewes/UniConnect/desktop/logic"
)

const uninstallKey = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`
const packagesKey = `Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\Repository\Packages`

type regPlace struct {
	root registry.Key
	path string
	view uint32
}

// 64- и 32-битные программы и установленные только для этого пользователя
var uninstallPlaces = []regPlace{{registry.LOCAL_MACHINE, uninstallKey, registry.WOW64_64KEY}, {registry.LOCAL_MACHINE, uninstallKey, registry.WOW64_32KEY}, {registry.CURRENT_USER, uninstallKey, 0}}

func isWindowsFile(path string) bool {
	low := strings.ToLower(path)
	return strings.HasPrefix(low, strings.ToLower(os.Getenv("SystemRoot"))+`\`)
}

// windowsExe — программа из самой Windows с таким именем.
func windowsExe(exe string) string {
	if exe == "" || strings.ContainsAny(exe, `\/:`) {
		return ""
	}
	for _, dir := range []string{`System32`, `System32\OpenSSH`} {
		if f := filepath.Join(os.Getenv("SystemRoot"), dir, exe); exists(f) {
			return f
		}
	}
	return ""
}

func expandEnv(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	if out, err := registry.ExpandString(s); err == nil {
		return out
	}
	return s
}

// installedApps — всё, что Windows знает об установленных программах. Только чтение.
func installedApps() (out []installedApp) {
	for _, p := range uninstallPlaces {
		k, err := registry.OpenKey(p.root, p.path, registry.READ|p.view)
		if err != nil {
			continue
		}
		names, _ := k.ReadSubKeyNames(-1)
		_ = k.Close()
		for _, n := range names {
			x, err := registry.OpenKey(p.root, p.path+`\`+n, registry.QUERY_VALUE|p.view)
			if err != nil {
				continue
			}
			str := func(v string) string { s, _, _ := x.GetStringValue(v); return strings.TrimSpace(s) }
			hidden, _, _ := x.GetIntegerValue("SystemComponent")
			a := installedApp{name: str("DisplayName"), publisher: str("Publisher"), source: "Установленные", root: strings.Trim(expandEnv(str("InstallLocation")), `"`)}
			icon := strings.Trim(reIconIndex.ReplaceAllString(expandEnv(str("DisplayIcon")), ""), `"`)
			_ = x.Close()
			if a.name == "" || hidden == 1 || strings.HasPrefix(n, "KB") {
				continue
			}
			if strings.HasSuffix(strings.ToLower(icon), ".exe") && exists(icon) && !isWindowsFile(icon) {
				a.exe = icon
			}
			if a.root != "" && !exists(a.root) {
				a.root = ""
			}
			if a.root != "" && a.exe == "" {
				a.exe = namedExe(a.root, a.name)
				a.launch = a.exe != ""
			}
			if a.root != "" || a.exe != "" {
				out = append(out, a)
			}
		}
	}
	out = append(out, storeApps()...)
	out = append(out, menuApps()...)
	out = append(out, guardApps()...)
	out = append(out, windowsGames()...)
	steam := ""
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam`, registry.QUERY_VALUE); err == nil {
		steam, _, _ = k.GetStringValue("SteamPath")
		_ = k.Close()
	}
	pf := OrS(os.Getenv("ProgramFiles(x86)"), `C:\Program Files (x86)`)
	games := steamGames(OrS(strings.ReplaceAll(steam, "/", `\`), filepath.Join(pf, "Steam")))
	games = append(games, epicGames(filepath.Join(OrS(os.Getenv("ProgramData"), `C:\ProgramData`), "Epic", "EpicGamesLauncher", "Data", "Manifests"))...)
	for _, g := range games {
		out = append(out, installedApp{name: Str(g["name"]), exe: Str(g["path"]), root: Str(g["root"]), source: Str(g["source"]), game: !steamTool(Str(g["name"]))})
	}
	return
}

// windowsGames — игры, которые узнала сама Windows (игровая панель и игровой режим), где бы они ни были куплены.
func windowsGames() (out []installedApp) {
	const store = `System\GameConfigStore\Children`
	k, err := registry.OpenKey(registry.CURRENT_USER, store, registry.READ)
	if err != nil {
		return nil
	}
	defer k.Close()
	names, _ := k.ReadSubKeyNames(-1)
	for _, n := range names {
		x, err := registry.OpenKey(k, n, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		file, _, _ := x.GetStringValue("MatchedExeFullPath")
		_ = x.Close()
		// javaw.exe и подобные — общая оболочка: по ней одной игру не узнать
		if file != "" && !slices.Contains(sharedExes, strings.ToLower(exeBase(file))) && !isWindowsFile(file) && exists(file) {
			out = append(out, installedApp{exe: file, source: "Игры Windows", game: true})
		}
	}
	return
}

// storeApps — пакеты Microsoft Store этого пользователя.
func storeApps() (out []installedApp) {
	k, err := registry.OpenKey(registry.CURRENT_USER, packagesKey, registry.READ)
	if err != nil {
		return nil
	}
	defer k.Close()
	names, _ := k.ReadSubKeyNames(-1)
	for _, full := range names { // OpenAI.ChatGPT_1.2026.1.0_x64__2p2nqsd0c76g0
		parts := strings.Split(full, "_")
		if len(parts) < 5 {
			continue
		}
		x, err := registry.OpenKey(k, full, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		show, _, _ := x.GetStringValue("DisplayName")
		root, _, _ := x.GetStringValue("PackageRootFolder")
		_ = x.Close()
		low := strings.ToLower(root)
		if !strings.Contains(low, `\windowsapps\`) { // части самой Windows
			continue
		}
		if show == "" || strings.HasPrefix(show, "@") || strings.HasPrefix(show, "ms-resource") {
			show = parts[0][strings.LastIndex(parts[0], ".")+1:]
			if p := strings.Split(parts[0], "."); len(p) == 3 && reHexName.MatchString(p[0]) { // A025C540.Yandex.Music → Yandex Music
				show = p[1] + " " + p[2]
			}
		}
		if strings.Contains(low, "vclibs") || strings.Contains(low, ".net.native") || strings.Contains(low, "ui.xaml") || strings.Contains(low, "runtime") || strings.Contains(low, "extension") {
			continue
		}
		out = append(out, installedApp{name: show, store: parts[0] + "_" + parts[len(parts)-1], source: "Microsoft Store", exe: packageExe(root)})
	}
	return
}

// packageExe — главный файл пакета по его описанию.
func packageExe(root string) string {
	b, err := os.ReadFile(filepath.Join(root, "AppxManifest.xml"))
	if err != nil {
		return ""
	}
	if m := reAppxExe.FindSubmatch(b); m != nil {
		return filepath.Join(root, strings.ReplaceAll(string(m[1]), "/", `\`))
	}
	return ""
}

// menuApps — ярлыки меню «Пуск» всех пользователей и этого.
func menuApps() (out []installedApp) {
	for _, dir := range []string{filepath.Join(os.Getenv("ProgramData"), `Microsoft\Windows\Start Menu\Programs`), filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs`)} {
		n := 0
		_ = filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return nil
			}
			if n++; n > 3000 {
				return filepath.SkipAll
			}
			if !strings.EqualFold(filepath.Ext(path), ".lnk") {
				return nil
			}
			if st, err := e.Info(); err != nil || st.Size() > 256<<10 {
				return nil
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			target, args := linkTarget(b)
			name := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
			if sq := reSquirrel.FindStringSubmatch(args); sq != nil && target != "" { // Update.exe --processStart Discord.exe
				if got, _ := filepath.Glob(filepath.Join(filepath.Dir(target), "app-*", sq[1])); len(got) > 0 {
					target = got[len(got)-1]
				}
			}
			if !strings.HasSuffix(strings.ToLower(target), ".exe") || reJunk.MatchString(exeBase(target)) || reNoLink.MatchString(name) || isWindowsFile(target) || !exists(target) {
				return nil
			}
			out = append(out, installedApp{name: name, exe: target, source: "Меню «Пуск»"})
			return nil
		})
	}
	return
}

// watchInstalled — Windows сама скажет, когда программу установят, обновят или удалят: опрашивать реестр не нужно.
func watchInstalled() <-chan struct{} {
	out := make(chan struct{}, 1)
	places := append([]regPlace{{registry.CURRENT_USER, packagesKey, 0}}, uninstallPlaces...)
	for _, p := range places {
		k, err := registry.OpenKey(p.root, p.path, registry.NOTIFY|p.view)
		if err != nil {
			continue
		}
		go func() {
			defer k.Close()
			for {
				if windows.RegNotifyChangeKeyValue(windows.Handle(k), true, windows.REG_NOTIFY_CHANGE_NAME|windows.REG_NOTIFY_CHANGE_LAST_SET, 0, false) != nil {
					return
				}
				select {
				case out <- struct{}{}:
				default:
				}
				time.Sleep(time.Second)
			}
		}()
	}
	return out
}

// commandLine — с чем запущена общая оболочка (node, python). По ней узнаётся, чей это помощник: сама строка никуда не пишется и окну не
// передаётся, в ней бывают ключи.
func commandLine(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	const processCommandLine = 60
	buf := make([]uint64, 4096)
	size := uint32(len(buf) * 8)
	if windows.NtQueryInformationProcess(h, processCommandLine, unsafe.Pointer(&buf[0]), size, &size) != nil {
		return ""
	}
	s := (*windows.NTUnicodeString)(unsafe.Pointer(&buf[0]))
	if s.Buffer == nil || s.Length == 0 || int(s.Length) > len(buf)*8-16 {
		return ""
	}
	return windows.UTF16ToString(unsafe.Slice(s.Buffer, s.Length/2))
}

func sessionOf(pid uint32) uint32 {
	var s uint32
	if windows.ProcessIdToSessionId(pid, &s) != nil {
		return 0
	}
	return s
}
