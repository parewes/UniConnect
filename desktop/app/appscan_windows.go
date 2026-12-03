//go:build windows

package app

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	. "github.com/parewes/UniConnect/desktop/logic"
)

const installedScript = `
$ErrorActionPreference = 'SilentlyContinue'
$progs = @()
foreach ($k in 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*','HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*','HKCU:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*') {
  Get-ItemProperty $k | Where-Object { $_.DisplayName -and -not $_.SystemComponent } | ForEach-Object { $progs += [pscustomobject]@{ name = [string]$_.DisplayName; loc = [string]$_.InstallLocation; icon = [string]$_.DisplayIcon } }
}
$links = @()
$sh = New-Object -ComObject WScript.Shell
foreach ($d in @("$env:ProgramData\Microsoft\Windows\Start Menu\Programs", "$env:APPDATA\Microsoft\Windows\Start Menu\Programs")) {
  Get-ChildItem -Path $d -Recurse -Filter *.lnk | ForEach-Object {
    $l = $sh.CreateShortcut($_.FullName)
    if ($l.TargetPath -like '*.exe') { $links += [pscustomobject]@{ name = [string]$_.BaseName; target = [string]$l.TargetPath; args = [string]$l.Arguments } }
  }
}
$steam = [string](Get-ItemProperty 'HKCU:\Software\Valve\Steam').SteamPath
[pscustomobject]@{ progs = @($progs); links = @($links); steam = $steam } | ConvertTo-Json -Compress -Depth 4
`

func scanInstalledOS() ([]M, error) {
	out, err := PowerShell(installedScript, 60*time.Second)
	if err != nil {
		return nil, err
	}
	var data M
	_ = json.Unmarshal([]byte(strings.TrimSpace(out)), &data)
	all := appsFromWindows(data)
	steam := strings.ReplaceAll(Str(data["steam"]), "/", `\`)
	if steam == "" {
		pf := os.Getenv("ProgramFiles(x86)")
		if pf == "" {
			pf = `C:\Program Files (x86)`
		}
		steam = filepath.Join(pf, "Steam")
	}
	all = append(all, steamGames(steam)...)
	pd := os.Getenv("ProgramData")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	all = append(all, epicGames(filepath.Join(pd, "Epic", "EpicGamesLauncher", "Data", "Manifests"))...)
	return all, nil
}

// runningApps — запущенные программы с путями к exe (для значков).
func runningApps() []M {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)
	e := windows.ProcessEntry32{Size: uint32(sizeofProcessEntry)}
	var out []M
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		name := windows.UTF16ToString(e.ExeFile[:])
		path := ""
		if h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, e.ProcessID); err == nil {
			buf := make([]uint16, windows.MAX_LONG_PATH)
			n := uint32(len(buf))
			if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) == nil {
				path = windows.UTF16ToString(buf[:n])
			}
			windows.CloseHandle(h)
		}
		out = append(out, M{"exe": name, "path": path})
	}
	return out
}

var (
	shell32           = windows.NewLazySystemDLL("shell32.dll")
	procSHGetFileInfo = shell32.NewProc("SHGetFileInfoW")
	user32            = windows.NewLazySystemDLL("user32.dll")
	procGetIconInfo   = user32.NewProc("GetIconInfo")
	procDestroyIcon   = user32.NewProc("DestroyIcon")
	procGetDC         = user32.NewProc("GetDC")
	procReleaseDC     = user32.NewProc("ReleaseDC")
	gdi32             = windows.NewLazySystemDLL("gdi32.dll")
	procGetObject     = gdi32.NewProc("GetObjectW")
	procGetDIBits     = gdi32.NewProc("GetDIBits")
	procDeleteObject  = gdi32.NewProc("DeleteObject")
)

type shFileInfo struct {
	hIcon         uintptr
	iIcon         int32
	dwAttributes  uint32
	szDisplayName [260]uint16
	szTypeName    [80]uint16
}

type iconInfo struct {
	fIcon    int32
	xHotspot uint32
	yHotspot uint32
	hbmMask  uintptr
	hbmColor uintptr
}

type bitmap struct {
	bmType       int32
	bmWidth      int32
	bmHeight     int32
	bmWidthBytes int32
	bmPlanes     uint16
	bmBitsPixel  uint16
	bmBits       uintptr
}

type bitmapInfo struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
	colors          [256]uint32
}

func dibits(hdc, hbm uintptr, w, h int) []byte {
	bi := bitmapInfo{biWidth: int32(w), biHeight: -int32(h), biPlanes: 1, biBitCount: 32}
	bi.biSize = 40
	buf := make([]byte, w*h*4)
	r, _, _ := procGetDIBits.Call(hdc, hbm, 0, uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&bi)), 0)
	if r == 0 {
		return nil
	}
	return buf
}

// fileIconPNG — значок файла (32×32, как в Проводнике) в виде data:image/png.
func fileIconPNG(path string) string {
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED) == nil {
		defer windows.CoUninitialize()
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return ""
	}
	var sfi shFileInfo
	if r, _, _ := procSHGetFileInfo.Call(uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&sfi)), unsafe.Sizeof(sfi), 0x100); r == 0 || sfi.hIcon == 0 { // SHGFI_ICON | SHGFI_LARGEICON
		return ""
	}
	defer procDestroyIcon.Call(sfi.hIcon)
	var ii iconInfo
	if r, _, _ := procGetIconInfo.Call(sfi.hIcon, uintptr(unsafe.Pointer(&ii))); r == 0 {
		return ""
	}
	defer procDeleteObject.Call(ii.hbmColor)
	defer procDeleteObject.Call(ii.hbmMask)
	var bm bitmap
	if ii.hbmColor == 0 {
		return ""
	}
	procGetObject.Call(ii.hbmColor, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm)))
	w, h := int(bm.bmWidth), int(bm.bmHeight)
	if w <= 0 || h <= 0 || w > 256 || h > 256 {
		return ""
	}
	hdc, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, hdc)
	px := dibits(hdc, ii.hbmColor, w, h)
	if px == nil {
		return ""
	}
	hasAlpha := false
	for i := 3; i < len(px); i += 4 {
		if px[i] != 0 {
			hasAlpha = true
			break
		}
	}
	var mask []byte
	if !hasAlpha {
		mask = dibits(hdc, ii.hbmMask, w, h)
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := (y*w + x) * 4
			a := px[i+3]
			if !hasAlpha {
				a = 255
				if mask != nil && mask[i] != 0 { // белое в маске — прозрачно
					a = 0
				}
			}
			img.SetNRGBA(x, y, color.NRGBA{R: px[i+2], G: px[i+1], B: px[i], A: a})
		}
	}
	var buf bytes.Buffer
	if png.Encode(&buf, img) != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

// pickFiles — системное окно «Открыть» для выбора exe.
func pickFiles(o M) (L, error) {
	q := func(s string) string { return strings.ReplaceAll(s, "'", "''") }
	title := OrS(Str(o["title"]), "Выберите файл")
	filter := OrS(Str(o["filter"]), "Программы (*.exe)|*.exe|Все файлы (*.*)|*.*")
	multi := "$true"
	if o["multi"] == false {
		multi = "$false"
	}
	script := `Add-Type -AssemblyName System.Windows.Forms
$f = New-Object System.Windows.Forms.Form
$f.TopMost = $true; $f.ShowInTaskbar = $false; $f.Opacity = 0; $f.StartPosition = 'CenterScreen'; $f.Show()
$d = New-Object System.Windows.Forms.OpenFileDialog
$d.Title = '` + q(title) + `'; $d.Filter = '` + q(filter) + `'; $d.Multiselect = ` + multi + `; $d.CheckFileExists = $true
$r = $d.ShowDialog($f)
$f.Close()
if ($r -eq [System.Windows.Forms.DialogResult]::OK) { ConvertTo-Json -Compress -InputObject @($d.FileNames) } else { '[]' }`
	out, err := PowerShellSTA(script, 10*time.Minute)
	if err != nil {
		return nil, err
	}
	var files []string
	_ = json.Unmarshal([]byte(strings.TrimSpace(out)), &files)
	return filesToApps(files), nil
}

// remotesByExe — публичные адреса, к которым сейчас подключены процессы с этими именами (для обучения Zapret).
func remotesByExe(exes []string) map[string][]string {
	wanted := map[string]bool{}
	for _, e := range exes {
		wanted[strings.ToLower(e)] = true
	}
	byPid := map[uint32]string{}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	e := windows.ProcessEntry32{Size: uint32(sizeofProcessEntry)}
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if n := strings.ToLower(windows.UTF16ToString(e.ExeFile[:])); wanted[n] {
			byPid[e.ProcessID] = n
		}
	}
	windows.CloseHandle(snap)
	if len(byPid) == 0 {
		return nil
	}
	out, err := runQuiet("netstat", "-ano", "-p", "tcp")
	if err != nil {
		return nil
	}
	res := map[string][]string{}
	seen := map[string]bool{}
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) < 5 || !strings.EqualFold(f[0], "TCP") {
			continue
		}
		pid := uint32(Int(f[len(f)-1]))
		exe := byPid[pid]
		if exe == "" {
			continue
		}
		host, _, err := net.SplitHostPort(f[2])
		if err != nil || !isPublicIP(host) || seen[exe+host] {
			continue
		}
		seen[exe+host] = true
		res[exe] = append(res[exe], host)
	}
	return res
}
