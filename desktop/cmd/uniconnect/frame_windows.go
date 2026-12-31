package main

import (
	"sync/atomic"
	"time"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
)

// Заголовок окна рисует сама страница (app/renderer/titlebar.js): кнопки справа вверху, а тащить окно можно за любое пустое место у верхнего
// края. Рамка при этом настоящая: убрана только полоса заголовка, поэтому тень, изменение размера, прилипание к краям экрана и анимации
// Windows работают как у всех.

var (
	setWindowLong    = user32.NewProc("SetWindowLongPtrW")
	callWindowProc   = user32.NewProc("CallWindowProcW")
	postMessage      = user32.NewProc("PostMessageW")
	releaseCapture   = user32.NewProc("ReleaseCapture")
	isZoomed         = user32.NewProc("IsZoomed")
	windowDPI        = user32.NewProc("GetDpiForWindow")
	metricsForDPI    = user32.NewProc("GetSystemMetricsForDpi")
	systemMetrics    = user32.NewProc("GetSystemMetrics")
	systemMenu       = user32.NewProc("GetSystemMenu")
	enableMenuItem   = user32.NewProc("EnableMenuItem")
	trackPopupMenu   = user32.NewProc("TrackPopupMenu")
	cursorPos        = user32.NewProc("GetCursorPos")
	frameOld         uintptr          // процедура окна из библиотеки
	frameOwn         atomic.Bool      // заголовок рисует страница
	frameView        webview2.WebView // окно, которому сообщать о разворачивании; только в потоке окна
	frameReady       atomic.Int64     // какое по счёту окно уже нарисовало свои кнопки
	frameNumber      atomic.Int64
	frameProc        = windows.NewCallback(ownFrameProc)
	framePageTimeout = 15 * time.Second
)

type frameRect struct{ left, top, right, bottom int32 }

// frameTop — на сколько развёрнутое окно выступает за верх экрана: столько же занимает его невидимая рамка.
func frameTop(h uintptr) int32 {
	if windowDPI.Find() == nil && metricsForDPI.Find() == nil {
		dpi, _, _ := windowDPI.Call(h)
		a, _, _ := metricsForDPI.Call(33, dpi) // SM_CYSIZEFRAME
		b, _, _ := metricsForDPI.Call(92, dpi) // SM_CXPADDEDBORDER
		return int32(a + b)
	}
	a, _, _ := systemMetrics.Call(33)
	b, _, _ := systemMetrics.Call(92)
	return int32(a + b)
}

func ownFrameProc(h, msg, w, l uintptr) uintptr {
	if msg == 0x83 && w != 0 && frameOwn.Load() { // WM_NCCALCSIZE: бока и низ — как у Windows, верх — весь наш
		r := *(**frameRect)(unsafe.Pointer(&l)) // указатель передала Windows
		top := r.top
		res, _, _ := callWindowProc.Call(frameOld, h, msg, w, l)
		if z, _, _ := isZoomed.Call(h); z != 0 {
			top += frameTop(h)
		}
		r.top = top
		return res
	}
	res, _, _ := callWindowProc.Call(frameOld, h, msg, w, l)
	if msg == 0x5 && frameView != nil { // WM_SIZE
		tellZoomed(h)
	}
	return res
}

func tellZoomed(h uintptr) {
	v := "''"
	if z, _, _ := isZoomed.Call(h); z != 0 {
		v = "'on'"
	}
	frameView.Eval("document.documentElement.dataset.max=" + v)
}

func reframe(h uintptr) { setWindowPos.Call(h, 0, 0, 0, 0, 0, 0x37) } // SWP_FRAMECHANGED: пересчитать рамку, не двигая окно

// ownFrame — убрать полосу заголовка. Зовётся до первого появления окна, чтобы она не мелькала.
func ownFrame(h uintptr) {
	frameOld, _, _ = setWindowLong.Call(h, ^uintptr(3), frameProc) // GWLP_WNDPROC = -4
	if frameOld == 0 {
		frameOwn.Store(false)
		return
	}
	reframe(h)
}

// bindFrame — дать странице управление окном. Если она за отведённое время не нарисовала кнопки, возвращается обычный заголовок: окно без
// кнопок было бы не закрыть.
func bindFrame(w webview2.WebView) {
	if !frameOwn.Load() {
		return
	}
	frameView = w
	n, h := frameNumber.Add(1), uintptr(w.Window())
	_ = w.Bind("ucWindow", func(what string) string { return windowCommand(w, h, n, what) })
	time.AfterFunc(framePageTimeout, func() {
		if frameReady.Load() != n && frameNumber.Load() == n {
			w.Dispatch(func() { frameOwn.Store(false); reframe(h) })
		}
	})
}

// край окна → за какой угол или сторону Windows его тянет
var frameEdges = map[string]uintptr{"drag": 2, "top": 12, "topleft": 13, "topright": 14}

func windowCommand(w webview2.WebView, h uintptr, n int64, what string) string {
	system := func(code uintptr) { postMessage.Call(h, 0x112, code, 0) } // WM_SYSCOMMAND: так работают и звуки, и анимации Windows
	zoomed, _, _ := isZoomed.Call(h)
	switch what {
	case "ready":
		frameReady.Store(n)
	case "min":
		system(0xf020)
	case "max":
		if zoomed != 0 {
			system(0xf120)
		} else {
			system(0xf030)
		}
	case "close":
		system(0xf060)
	case "menu": // правая кнопка по заголовку: обычное меню окна
		w.Dispatch(func() { windowMenu(h, zoomed != 0) })
	default:
		if edge := frameEdges[what]; edge != 0 { // дальше окно тащит сама Windows. Сообщение, а не прямой вызов: сейчас работает обработчик страницы
			var p struct{ x, y int32 }
			cursorPos.Call(uintptr(unsafe.Pointer(&p)))
			releaseCapture.Call()
			postMessage.Call(h, 0xa1, edge, uintptr(uint16(p.x))|uintptr(uint16(p.y))<<16) // WM_NCLBUTTONDOWN
		}
	}
	if zoomed != 0 {
		return "max"
	}
	return ""
}

func windowMenu(h uintptr, zoomed bool) {
	m, _, _ := systemMenu.Call(h, 0)
	if m == 0 {
		return
	}
	for _, x := range []struct {
		id uintptr
		on bool
	}{{0xf120, zoomed}, {0xf010, !zoomed}, {0xf000, !zoomed}, {0xf020, true}, {0xf030, !zoomed}, {0xf060, true}} { // восстановить, переместить, размер, свернуть, развернуть, закрыть
		flag := uintptr(1) // MF_GRAYED
		if x.on {
			flag = 0
		}
		enableMenuItem.Call(m, x.id, flag)
	}
	var p struct{ x, y int32 }
	cursorPos.Call(uintptr(unsafe.Pointer(&p)))
	if id, _, _ := trackPopupMenu.Call(m, 0x100, uintptr(p.x), uintptr(p.y), 0, h, 0); id != 0 { // TPM_RETURNCMD
		postMessage.Call(h, 0x112, id, 0)
	}
}
