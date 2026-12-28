//go:build windows

package main

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"fyne.io/systray"
	webview2 "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"

	"github.com/parewes/UniConnect/desktop/app"
	. "github.com/parewes/UniConnect/desktop/logic"
)

//go:embed web/assets/icon.ico
var iconICO []byte

func userBase() string {
	base := os.Getenv("APPDATA")
	if base == "" {
		base, _ = os.UserHomeDir()
	}
	return filepath.Join(base, "UniConnect")
}

var (
	user32         = windows.NewLazySystemDLL("user32.dll")
	messageBox     = user32.NewProc("MessageBoxW")
	showWindowProc = user32.NewProc("ShowWindow")
	setForeground  = user32.NewProc("SetForegroundWindow")
	getForeground  = user32.NewProc("GetForegroundWindow")
	isIconic       = user32.NewProc("IsIconic")
	sendMessage    = user32.NewProc("SendMessageW")
	loadImage      = user32.NewProc("LoadImageW")
	shellExecute   = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteW")
	dwmSetAttr     = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	setWindowPos   = user32.NewProc("SetWindowPos")
	setHook        = user32.NewProc("SetWindowsHookExW")
	unhook         = user32.NewProc("UnhookWindowsHookEx")
	nextHook       = user32.NewProc("CallNextHookEx")
	setClassLong   = user32.NewProc("SetClassLongPtrW")
	solidBrush     = windows.NewLazySystemDLL("gdi32.dll").NewProc("CreateSolidBrush")
)

// colorRef — "#rrggbb" → COLORREF (0x00BBGGRR).
func colorRef(hex string) (uint32, bool) {
	hex = strings.TrimPrefix(hex, "#")
	if len(hex) != 6 {
		return 0, false
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return 0, false
	}
	r, g, b := uint32(v>>16)&255, uint32(v>>8)&255, uint32(v)&255
	return b<<16 | g<<8 | r, true
}

// applyTitleBar — заголовок окна в цвет приложения, как у INCY (Windows 11); в Windows 10 — тёмный или светлый.
func applyTitleBar(h uintptr, tb M) {
	if h == 0 {
		return
	}
	dark := uint32(1)
	if v, ok := tb["dark"].(bool); ok && !v {
		dark = 0
	}
	dwmSetAttr.Call(h, 20, uintptr(unsafe.Pointer(&dark)), 4) // DWMWA_USE_IMMERSIVE_DARK_MODE
	if c, ok := colorRef(Str(tb["bg"])); ok {
		dwmSetAttr.Call(h, 35, uintptr(unsafe.Pointer(&c)), 4) // DWMWA_CAPTION_COLOR
		dwmSetAttr.Call(h, 34, uintptr(unsafe.Pointer(&c)), 4) // DWMWA_BORDER_COLOR
	}
	if c, ok := colorRef(Str(tb["text"])); ok {
		dwmSetAttr.Call(h, 36, uintptr(unsafe.Pointer(&c)), 4) // DWMWA_TEXT_COLOR
	}
	// Windows 10 не перерисовывает уже показанный заголовок сам: он оставался белым, пока окно не свернут
	setWindowPos.Call(h, 0, 0, 0, 0, 0, 0x37) // SWP_FRAMECHANGED без перемещения и изменения размера
	active := uintptr(0)
	if fg, _, _ := getForeground.Call(); fg == h {
		active = 1
	}
	sendMessage.Call(h, 0x86, 1-active, 0) // WM_NCACTIVATE туда и обратно
	sendMessage.Call(h, 0x86, active, 0)
}

// Библиотека окна показывает его сразу и лишь потом (долго) поднимает WebView2: всё это время были видны
// белый заголовок и белое поле. Перехватываем первое появление окна в этом потоке и красим его заранее.
var (
	paintTheme M
	paintHook  uintptr
	paintProc  = windows.NewCallback(func(code, wp, lp uintptr) uintptr {
		hook := paintHook
		if int32(code) == 5 && hook != 0 { // HCBT_ACTIVATE
			paintHook = 0
			unhook.Call(hook)
			if c, ok := colorRef(Str(paintTheme["bg"])); ok {
				brush, _, _ := solidBrush.Call(uintptr(c))
				setClassLong.Call(wp, ^uintptr(9), brush) // GCLP_HBRBACKGROUND = -10
			}
			applyTitleBar(wp, paintTheme)
		}
		r, _, _ := nextHook.Call(hook, code, wp, lp)
		return r
	})
)

// darkFromStart — вызывать в потоке окна прямо перед его созданием.
func darkFromStart(tb M) {
	paintTheme = tb
	if bg := strings.TrimPrefix(Str(tb["bg"]), "#"); len(bg) == 6 {
		_ = os.Setenv("WEBVIEW2_DEFAULT_BACKGROUND_COLOR", "0xFF"+bg) // поле WebView2 до загрузки страницы
	}
	paintHook, _, _ = setHook.Call(5, paintProc, 0, uintptr(windows.GetCurrentThreadId())) // WH_CBT
}

// elevate — TUN и аварийному отключению нужны права администратора: перезапускаемся через окно UAC.
// Отказались в UAC — работаем дальше без прав (системный прокси).
func elevate() bool {
	if app.IsAdmin() || os.Getenv("UNICONNECT_NO_ELEVATE") != "" {
		return false
	}
	exe, _ := os.Executable()
	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(exe)
	args, _ := windows.UTF16PtrFromString(strings.Join(os.Args[1:], " "))
	r, _, _ := shellExecute.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(file)), uintptr(unsafe.Pointer(args)), 0, 1)
	return r > 32
}

func fatal(f string, a ...any) {
	t, _ := windows.UTF16PtrFromString(fmt.Sprintf(f, a...))
	c, _ := windows.UTF16PtrFromString("UniConnect")
	messageBox.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), 0x10)
	os.Exit(1)
}

var trayState atomic.Value // текущее состояние для значка трея

func trayNow() string { v, _ := trayState.Load().(string); return v }

var (
	winMu   sync.Mutex
	win     webview2.WebView
	appURL  string
	dataDir string
)

// showWindow — окно открыто: на передний план; закрыто — создаём заново (WebView живёт только пока окно открыто).
func showWindow() {
	winMu.Lock()
	w := win
	winMu.Unlock()
	if w != nil {
		w.Dispatch(func() {
			h := uintptr(w.Window())
			if r, _, _ := isIconic.Call(h); r != 0 {
				showWindowProc.Call(h, 9) // SW_RESTORE
			}
			showWindowProc.Call(h, 5) // SW_SHOW
			setForeground.Call(h)
		})
		return
	}
	go openWindow()
}

// iconFile — значок, выбранный в «Оформлении» (окно рисует его и присылает), иначе встроенный.
func iconFile() string {
	if f := filepath.Join(backend.IconDir(), "app.ico"); fileExists(f) {
		return f
	}
	f := filepath.Join(os.TempDir(), "uniconnect-icon.ico")
	if !fileExists(f) {
		_ = os.WriteFile(f, iconICO, 0o644)
	}
	return f
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

func setWindowIcon(h uintptr) {
	f := iconFile()
	p, _ := windows.UTF16PtrFromString(f)
	for _, sz := range []struct{ kind, px uintptr }{{0, 16}, {1, 48}} { // ICON_SMALL; ICON_BIG — крупнее, для панели задач при масштабе 125–150%
		ic, _, _ := loadImage.Call(0, uintptr(unsafe.Pointer(p)), 1, sz.px, sz.px, 0x10) // IMAGE_ICON, LR_LOADFROMFILE
		if ic != 0 {
			sendMessage.Call(h, 0x80, sz.kind, ic) // WM_SETICON
		}
	}
}

func openWindow() {
	defer func() { // сбой при открытии окна не должен ронять программу: она остаётся в трее
		if r := recover(); r != nil {
			logLine(fmt.Sprintf("Сбой окна: %v\n%s", r, debug.Stack()))
			if winMu.TryLock() {
				win = nil
				winMu.Unlock()
			}
		}
	}()
	winMu.Lock()
	if win != nil {
		winMu.Unlock()
		return
	}
	runtime.LockOSThread() // окно и его цикл сообщений — в одном потоке
	darkFromStart(backend.TitleBar())
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		DataPath:      filepath.Join(dataDir, "webview2"),
		AutoFocus:     true,
		WindowOptions: webview2.WindowOptions{Title: "UniConnect  v" + app.Version, Width: 1000, Height: 720, Center: true},
	})
	if w == nil {
		winMu.Unlock()
		fatal("Не удалось открыть окно: не найден Microsoft Edge WebView2 Runtime.\nУстановите его с https://go.microsoft.com/fwlink/p/?LinkId=2124703 и запустите UniConnect снова.")
		return
	}
	win = w
	winOpened.Store(time.Now().UnixNano())
	winMu.Unlock()
	setWindowIcon(uintptr(w.Window()))
	applyTitleBar(uintptr(w.Window()), backend.TitleBar()) // цвет заголовка — сразу, до загрузки интерфейса
	w.SetSize(900, 600, webview2.HintMin)
	w.Navigate(appURL)
	w.Run() // до закрытия окна
	winMu.Lock()
	win = nil
	winMu.Unlock()
	w.Destroy()
	runtime.UnlockOSThread()
	hidden := gameHidden.Swap(false)
	backend.Log("Окно закрыто, UniConnect работает в трее.")
	if !hidden && !trayOnClose() { // окно скрыто из-за игры — программа остаётся в трее при любых настройках
		quit()
	}
}

// gameHidden — окно закрыто самой программой, потому что запущена игра.
var gameHidden atomic.Bool

// gameGrace — окно, открытое только что, не прячем: человек сам его открыл (в том числе когда игра уже идёт).
const gameGrace = time.Minute

var winOpened atomic.Int64 // когда открыли окно (UnixNano)

// onGame — запустилась или закрылась игра: окно (WebView2, GPU и память) закрываем, чтобы не мешать игре.
// Окно, которым сейчас пользуются, не трогаем.
func onGame(on bool) {
	if !on {
		return
	}
	winMu.Lock()
	w := win
	winMu.Unlock()
	if w == nil {
		return
	}
	w.Dispatch(func() {
		if fg, _, _ := getForeground.Call(); fg == uintptr(w.Window()) || time.Since(time.Unix(0, winOpened.Load())) < gameGrace {
			return
		}
		gameHidden.Store(true)
		backend.Log("Игра запущена: окно убрано в трей.")
		// именно Destroy (WM_CLOSE): окно уничтожается и цикл сообщений завершается сам. Terminate() только
		// останавливал цикл, и на экране оставалось мёртвое окно «Не отвечает».
		w.Destroy()
	})
}

func trayOnClose() bool {
	st := backend.PublicState()
	return Path(st, "settings", "trayOnClose") != false
}

// pngToICO — PNG внутри ICO (так трей принимает картинки состояния).
func pngToICO(png []byte) []byte {
	var b bytes.Buffer
	_ = binary.Write(&b, binary.LittleEndian, []uint16{0, 1, 1})
	b.Write([]byte{0, 0, 0, 0})
	_ = binary.Write(&b, binary.LittleEndian, []uint16{1, 32})
	_ = binary.Write(&b, binary.LittleEndian, []uint32{uint32(len(png)), 22})
	b.Write(png)
	return b.Bytes()
}

func trayIcon(state string) []byte {
	key := map[string]string{"on": "on", "connecting": "connecting", "error": "error"}[state]
	if key == "" {
		key = "off"
	}
	if b, err := os.ReadFile(filepath.Join(backend.IconDir(), "tray-"+key+".ico")); err == nil { // свой значок из «Оформления»
		return b
	}
	name := map[string]string{"on": "tray-on@2x.png", "connecting": "tray-wait@2x.png", "error": "tray-err@2x.png"}[state]
	if name == "" {
		name = "tray@2x.png"
	}
	if b, err := webFS.ReadFile("web/assets/" + name); err == nil {
		return pngToICO(b)
	}
	return iconICO
}

func runUI(url, data string, minimized bool) {
	appURL, dataDir = url, data
	firstToEnd()
	backend.WatchGames(onGame)
	if !minimized {
		go openWindow()
	}
	runtime.LockOSThread()
	systray.Run(func() {
		systray.SetIcon(trayIcon(""))
		systray.SetTitle("UniConnect")
		systray.SetTooltip("UniConnect — отключено")
		systray.SetOnTapped(showWindow)
		buildTrayMenu(backend.PublicState())
		server.OnTitleBar = func(tb M) {
			winMu.Lock()
			w := win
			winMu.Unlock()
			if w != nil {
				w.Dispatch(func() { applyTitleBar(uintptr(w.Window()), tb) })
			}
		}
		server.OnIcons = func(bool) {
			systray.SetIcon(trayIcon(trayNow()))
			winMu.Lock()
			w := win
			winMu.Unlock()
			if w != nil {
				w.Dispatch(func() { setWindowIcon(uintptr(w.Window())) })
			}
		}
		server.OnEvent = func(name string, payload any) {
			if name != "state" {
				return
			}
			st := Obj(payload)
			state := Str(Path(st, "status", "state"))
			mainOff := state == "on" && Truthy(Path(st, "status", "mainOff"))
			icon := state
			if mainOff {
				icon = "off" // VPN выключен, работают только маршруты сервисов
			}
			if icon != trayNow() {
				trayState.Store(icon)
				systray.SetIcon(trayIcon(icon))
			}
			tip := map[string]string{"on": "подключено", "connecting": "подключение…", "error": "ошибка"}[state]
			if mainOff {
				tip = "VPN выключен, маршруты сервисов работают"
			}
			systray.SetTooltip("UniConnect — " + OrS(tip, "отключено"))
			buildTrayMenu(st)
		}
	}, quit)
}

/* ---------- меню трея: как в прежней версии ---------- */

var (
	trayMu   sync.Mutex
	traySig  string
	trayDone chan struct{}
)

var reFlag = regexp.MustCompile(`^\s*[\x{1F1E6}-\x{1F1FF}]{2}\s*`)

func trayObjs(v any) []M {
	var out []M
	for _, x := range Arr(v) {
		if m := Obj(x); m != nil {
			out = append(out, m)
		}
	}
	return out
}

func flagless(name string) string { return OrS(reFlag.ReplaceAllString(name, ""), name) }

// onClick — обработчик пункта меню; при перестройке меню старые обработчики завершаются.
func onClick(it *systray.MenuItem, done chan struct{}, fn func()) {
	go func() {
		for {
			select {
			case <-it.ClickedCh:
				go func() {
					defer func() { _ = recover() }()
					fn()
				}()
			case <-done:
				return
			}
		}
	}()
}

func buildTrayMenu(st M) {
	state := Str(Path(st, "status", "state"))
	mainOff := state == "on" && Truthy(Path(st, "status", "mainOff"))
	servers := trayObjs(st["servers"])
	sel := Str(st["selectedServerId"])
	selName := ""
	ids := []string{}
	for _, x := range servers {
		if Truthy(x["supported"]) {
			ids = append(ids, Str(x["id"])+"="+Str(x["name"]))
		}
		if Str(x["id"]) == sel {
			selName = flagless(Str(x["name"]))
		}
	}
	warpOn, zapOn := Truthy(Path(st, "warp", "on")), Truthy(Path(st, "zapret", "enabled"))
	routes := Int(Path(st, "status", "routes"))
	sig := fmt.Sprint(state, mainOff, sel, routes, warpOn, zapOn, strings.Join(ids, "|"))
	trayMu.Lock()
	defer trayMu.Unlock()
	if sig == traySig {
		return
	}
	traySig = sig
	if trayDone != nil {
		close(trayDone)
	}
	done := make(chan struct{})
	trayDone = done
	systray.ResetMenu()

	label := map[string]string{"on": "подключено", "connecting": "подключение…", "error": "ошибка", "off": "отключено"}[state]
	if mainOff {
		label = fmt.Sprintf("VPN выключен · маршрутов: %d", routes)
	}
	head := "UniConnect: " + OrS(label, "отключено")
	if selName != "" && !mainOff {
		head += " · " + selName
	}
	h := systray.AddMenuItem(head, "")
	h.Disable()
	systray.AddSeparator()
	onClick(systray.AddMenuItem("Открыть UniConnect", ""), done, showWindow)
	on := state == "on" || state == "connecting"
	toggle := "Подключить"
	if on && !mainOff {
		toggle = "Отключить VPN"
		if routes > 0 {
			toggle = "Отключить VPN (маршруты останутся)"
		}
	} else if mainOff {
		toggle = "Включить VPN"
	}
	onClick(systray.AddMenuItem(toggle, ""), done, func() { _ = backend.Toggle() })
	if on {
		onClick(systray.AddMenuItem("Выключить всё", "VPN и маршруты сервисов"), done, func() { backend.Disconnect() })
	}
	auto := systray.AddMenuItem("Авто-выбор сервера", "")
	if len(ids) == 0 {
		auto.Disable()
	}
	onClick(auto, done, func() {
		backend.Log("Подключаюсь: «Авто-выбор сервера» в трее.")
		_, _ = backend.AutoConnect(M{})
	})
	if len(servers) > 0 {
		srv := systray.AddMenuItem("Сервер", "")
		n := 0
		for _, x := range servers {
			if !Truthy(x["supported"]) {
				continue
			}
			if n++; n > 40 {
				break
			}
			id := Str(x["id"])
			it := srv.AddSubMenuItemCheckbox(flagless(Str(x["name"])), "", id == sel)
			onClick(it, done, func() { _ = backend.SelectServer(id) })
		}
	}
	systray.AddSeparator()
	onClick(systray.AddMenuItemCheckbox("WARP", "", warpOn), done, func() { _, _ = backend.SetWarp(!warpOn, nil) })
	onClick(systray.AddMenuItemCheckbox("Zapret", "", zapOn), done, func() {
		if err := backend.ZapretToggle(!zapOn); err != nil {
			backend.Log("Zapret: " + err.Error())
		}
	})
	systray.AddSeparator()
	quitLabel := "Выход"
	if on {
		quitLabel = "Выход (VPN отключится)"
	}
	onClick(systray.AddMenuItem(quitLabel, ""), done, systray.Quit)
}
