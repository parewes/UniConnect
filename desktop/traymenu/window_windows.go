package traymenu

import (
	"errors"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	postMessage, sendMessage, releaseCapture = user32.NewProc("PostMessageW"), user32.NewProc("SendMessageW"), user32.NewProc("ReleaseCapture")
	loadIcon, dpiAware                       = user32.NewProc("LoadImageW"), user32.NewProc("SetProcessDpiAwarenessContext")
	windowRect                               = user32.NewProc("GetWindowRect")
)

// Window — своё окно без рамки на том же холсте, что и меню: им пользуется установщик. Всё содержимое рисует Draw, координаты — в точках
// экрана, размер точки при масштабе 100% — K.
type Window struct {
	Title string
	W, H  float64 // размер при масштабе 100%, без тени
	Face  string

	Draw    func(c *Canvas)
	Step    func(dt float64) bool // прошло dt мс; true — перерисовать
	Move    func(x, y float64)    // курсор; -1, -1 — ушёл из окна
	Press   func(x, y float64) bool
	Release func(x, y float64)
	Key     func(code uintptr, shift bool)
	Closing func() bool // можно ли закрыть

	K, Edge float64 // масштаб и место под тень

	hwnd, dc, bmp uintptr
	canvas        *Canvas
	text          *writer
	last          time.Time
	inside        bool
	seen          float64

	mu   sync.Mutex
	todo []func()
}

const windowShadow = 26

var (
	frame     *Window
	frameProc = syscall.NewCallback(frameMessages)
)

func (w *Window) Label(s string, px float64, bold bool, width int, right bool) *Mask {
	return w.text.mask(s, px*w.K, bold, width, right)
}

// Do выполняет f в потоке окна.
func (w *Window) Do(f func()) {
	w.mu.Lock()
	w.todo = append(w.todo, f)
	w.mu.Unlock()
	postMessage.Call(w.hwnd, 0x8001, 0, 0)
}

func (w *Window) Close()          { postMessage.Call(w.hwnd, 0x10, 1, 0) }
func (w *Window) Minimize()       { showWindow.Call(w.hwnd, 6) }
func (w *Window) Handle() uintptr { return w.hwnd }

// Run показывает окно и возвращается, когда его закрыли.
func (w *Window) Run(ready func()) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if dpiAware.Find() == nil {
		dpiAware.Call(^uintptr(3)) // чёткие буквы при любом масштабе
	}
	var p pt
	getCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	work, k := screen(p)
	if room := float64(work.bottom-work.top) / (w.H + 2*windowShadow); k > room { // маленький экран с крупным масштабом
		k = max(.75, room)
	}
	w.K, w.Edge = k, windowShadow*k
	cw, ch := int(w.W*k+2*w.Edge), int(w.H*k+2*w.Edge)
	w.text = newWriter(w.Face)
	defer w.text.close()
	name, _ := windows.UTF16PtrFromString("UniConnectWindow")
	title, _ := windows.UTF16PtrFromString(w.Title)
	var inst windows.Handle
	_ = windows.GetModuleHandleEx(0, nil, &inst)
	arrow, _, _ := loadCursor.Call(0, 32512)
	big, _, _ := loadIcon.Call(uintptr(inst), 1, 1, 0, 0, 0x40)
	small, _, _ := loadIcon.Call(uintptr(inst), 1, 1, 16, 16, 0)
	wc := windowClass{proc: frameProc, instance: uintptr(inst), cursor: arrow, icon: big, small: small, name: uintptr(unsafe.Pointer(name))}
	wc.size = uint32(unsafe.Sizeof(wc))
	atom, _, _ := registerClass.Call(uintptr(unsafe.Pointer(&wc)))
	runtime.KeepAlive(name)
	if atom == 0 {
		return errors.New("окно: Windows не приняла класс")
	}
	frame = w
	defer func() { frame = nil }()
	x, y := int(work.left)+(int(work.right-work.left)-cw)/2, int(work.top)+(int(work.bottom-work.top)-ch)/2
	w.hwnd, _, _ = createWindow.Call(0x80000|0x40000, atom, uintptr(unsafe.Pointer(title)), 0x80000000|0x80000|0x20000, uintptr(x), uintptr(y), uintptr(cw), uintptr(ch), 0, 0, uintptr(inst), 0) // слоистое, с кнопкой на панели задач
	if w.hwnd == 0 {
		return errors.New("окно: Windows его не создала")
	}
	w.dc, _, _ = createDC.Call(0)
	var bits []byte
	if w.bmp, bits = dib(cw, ch); w.bmp == 0 {
		destroyWindow.Call(w.hwnd)
		return errors.New("окно: не хватило памяти на картинку")
	}
	old, _, _ := selectObject.Call(w.dc, w.bmp)
	w.canvas, w.last = &Canvas{cw, ch, bits}, time.Now()
	w.paint()
	showWindow.Call(w.hwnd, 5)
	setForeground.Call(w.hwnd)
	setTimer.Call(w.hwnd, 1, 16, 0)
	if ready != nil {
		ready()
	}
	var m message
	for {
		if r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			break
		}
		dispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
	selectObject.Call(w.dc, old)
	deleteObject.Call(w.bmp)
	deleteDC.Call(w.dc)
	return nil
}

// Offscreen — холст без окна, для проверок.
func (w *Window) Offscreen(k float64) (*Canvas, func()) {
	w.K, w.Edge, w.text = k, windowShadow*k, newWriter(w.Face)
	return NewCanvas(int(w.W*k+2*w.Edge), int(w.H*k+2*w.Edge)), w.text.close
}

func (w *Window) paint() {
	w.Draw(w.canvas)
	t := w.seen * (2 - w.seen)
	size, zero, blend := pt{int32(w.canvas.W), int32(w.canvas.H)}, pt{}, [4]byte{0, 0, byte(t * 255), 1}
	updateLayered.Call(w.hwnd, 0, 0, uintptr(unsafe.Pointer(&size)), w.dc, uintptr(unsafe.Pointer(&zero)), 0, uintptr(unsafe.Pointer(&blend)), 2)
}

func (w *Window) tick() {
	now := time.Now()
	dt := min(60, float64(now.Sub(w.last).Microseconds())/1000)
	if dt < 28 { // тридцать кадров в секунду достаточно
		return
	}
	w.last = now
	again := w.Step(dt)
	if w.seen < 1 {
		w.seen, again = min(1, w.seen+dt/160), true
	}
	if again {
		w.paint()
	}
}

func frameMessages(hwnd, msg, wp, lp uintptr) uintptr {
	w := frame
	if w == nil || w.hwnd != 0 && w.hwnd != hwnd {
		r, _, _ := defWindowProc.Call(hwnd, msg, wp, lp)
		return r
	}
	x, y := float64(int16(lp)), float64(int16(lp>>16))
	switch msg {
	case 0x113: // WM_TIMER
		w.tick()
		return 0
	case 0x8001:
		w.mu.Lock()
		list := w.todo
		w.todo = nil
		w.mu.Unlock()
		for _, f := range list {
			f()
		}
		return 0
	case 0x200: // WM_MOUSEMOVE
		if !w.inside {
			w.inside = true
			t := tracking{flags: 2, hwnd: hwnd}
			t.size = uint32(unsafe.Sizeof(t))
			trackMouse.Call(uintptr(unsafe.Pointer(&t)))
		}
		w.Move(x, y)
		return 0
	case 0x2a3: // WM_MOUSELEAVE
		w.inside = false
		w.Move(-1, -1)
		return 0
	case 0x201: // WM_LBUTTONDOWN: за пустое место окно тащат
		if !w.Press(x, y) {
			releaseCapture.Call()
			sendMessage.Call(hwnd, 0xa1, 2, 0)
		}
		return 0
	case 0x202:
		w.Release(x, y)
		return 0
	case 0x100: // WM_KEYDOWN
		shift, _, _ := keyState.Call(0x10)
		w.Key(wp, shift&0x8000 != 0)
		return 0
	case 0x10: // WM_CLOSE; 1 — закрывает сама программа
		if wp == 1 || w.Closing() {
			killTimer.Call(hwnd, 1)
			destroyWindow.Call(hwnd)
		}
		return 0
	case 0x2:
		postQuit.Call(0)
		return 0
	}
	r, _, _ := defWindowProc.Call(hwnd, msg, wp, lp)
	return r
}
