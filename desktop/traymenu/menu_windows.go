package traymenu

import (
	"errors"
	"fmt"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32, gdi32 = windows.NewLazySystemDLL("user32.dll"), windows.NewLazySystemDLL("gdi32.dll")
	shcore        = windows.NewLazySystemDLL("shcore.dll")

	registerClass, createWindow, destroyWindow = user32.NewProc("RegisterClassExW"), user32.NewProc("CreateWindowExW"), user32.NewProc("DestroyWindow")
	defWindowProc, getMessage, dispatch        = user32.NewProc("DefWindowProcW"), user32.NewProc("GetMessageW"), user32.NewProc("DispatchMessageW")
	postQuit, setTimer, killTimer              = user32.NewProc("PostQuitMessage"), user32.NewProc("SetTimer"), user32.NewProc("KillTimer")
	updateLayered, showWindow, setForeground   = user32.NewProc("UpdateLayeredWindow"), user32.NewProc("ShowWindow"), user32.NewProc("SetForegroundWindow")
	getCursorPos, monitorFrom, monitorInfo     = user32.NewProc("GetCursorPos"), user32.NewProc("MonitorFromPoint"), user32.NewProc("GetMonitorInfoW")
	loadCursor, trackMouse                     = user32.NewProc("LoadCursorW"), user32.NewProc("TrackMouseEvent")
	systemParameters, drawText                 = user32.NewProc("SystemParametersInfoW"), user32.NewProc("DrawTextW")
	foreground, keyState                       = user32.NewProc("GetForegroundWindow"), user32.NewProc("GetAsyncKeyState")

	createDC, deleteDC, dibSection, selectObject = gdi32.NewProc("CreateCompatibleDC"), gdi32.NewProc("DeleteDC"), gdi32.NewProc("CreateDIBSection"), gdi32.NewProc("SelectObject")
	deleteObject, createFont, setTextColor       = gdi32.NewProc("DeleteObject"), gdi32.NewProc("CreateFontW"), gdi32.NewProc("SetTextColor")
	setBkMode, gdiFlush                          = gdi32.NewProc("SetBkMode"), gdi32.NewProc("GdiFlush")
	dpiForMonitor                                = shcore.NewProc("GetDpiForMonitor")
)

type (
	pt      struct{ x, y int32 }
	area    struct{ left, top, right, bottom int32 }
	message struct {
		hwnd    uintptr
		id      uint32
		w, l    uintptr
		time    uint32
		at      pt
		private uint32
	}
	windowClass struct {
		size, style                                      uint32
		proc                                             uintptr
		extraClass, extraWindow                          int32
		instance, icon, cursor, brush, menu, name, small uintptr
	}
	bitmapHead struct {
		size          uint32
		w, h          int32
		planes, bits  uint16
		packed, image uint32
		px, py        int32
		used, needed  uint32
	}
	tracking struct {
		size, flags uint32
		hwnd        uintptr
		hover       uint32
	}
)

/* ---- надписи: их рисует Windows, белым по чёрному, а цвет и прозрачность накладываем сами ---- */

type textKey struct {
	s           string
	px          int
	bold, right bool
	w           int
}

type writer struct {
	dc    uintptr
	face  string
	fonts map[[2]int]uintptr
	done  map[textKey]*Mask
}

func newWriter(face string) *writer {
	dc, _, _ := createDC.Call(0)
	setTextColor.Call(dc, 0xffffff)
	setBkMode.Call(dc, 1)
	return &writer{dc: dc, face: face, fonts: map[[2]int]uintptr{}, done: map[textKey]*Mask{}}
}

func (t *writer) close() {
	deleteDC.Call(t.dc)
	for _, f := range t.fonts {
		deleteObject.Call(f)
	}
}

func (t *writer) font(px int, bold bool) uintptr {
	weight := 400
	if bold {
		weight = 600
	}
	key := [2]int{px, weight}
	if t.fonts[key] == 0 {
		face, _ := windows.UTF16PtrFromString(t.face)
		t.fonts[key], _, _ = createFont.Call(uintptr(-px), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 4, 0, uintptr(unsafe.Pointer(face))) // 4 — сглаживание без цветной каймы
	}
	return t.fonts[key]
}

// mask — надпись; w = 0 — по ширине текста, иначе лишнее заменяется многоточием.
func (t *writer) mask(s string, px float64, bold bool, w int, right bool) *Mask {
	key := textKey{s, int(px + .5), bold, right, w}
	if m, ok := t.done[key]; ok {
		return m
	}
	u, err := windows.UTF16FromString(s)
	if err != nil {
		return nil
	}
	old, _, _ := selectObject.Call(t.dc, t.font(key.px, bold))
	defer selectObject.Call(t.dc, old)
	r := area{}
	drawText.Call(t.dc, uintptr(unsafe.Pointer(&u[0])), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x20|0x800|0x400) // одной строкой, без подчёркиваний по &, только измерить
	if w == 0 {
		w = int(r.right) + 1
	}
	m := &Mask{W: w, H: int(r.bottom), A: make([]byte, w*int(r.bottom))}
	t.done[key] = m
	if m.W <= 0 || m.H <= 0 {
		return m
	}
	bmp, bits := dib(m.W, m.H)
	if bmp == 0 {
		return m
	}
	was, _, _ := selectObject.Call(t.dc, bmp)
	flags := uintptr(0x20 | 0x800 | 0x8000) // DT_END_ELLIPSIS
	if right {
		flags |= 2
	}
	r = area{0, 0, int32(m.W), int32(m.H)}
	drawText.Call(t.dc, uintptr(unsafe.Pointer(&u[0])), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags)
	gdiFlush.Call()
	for i := range m.A {
		m.A[i] = bits[i*4+1]
	}
	selectObject.Call(t.dc, was)
	deleteObject.Call(bmp)
	return m
}

// dib — картинка, в которую пишут и Windows, и мы; строки сверху вниз.
func dib(w, h int) (bmp uintptr, bits []byte) {
	head := bitmapHead{size: 40, w: int32(w), h: -int32(h), planes: 1, bits: 32}
	var p unsafe.Pointer
	bmp, _, _ = dibSection.Call(0, uintptr(unsafe.Pointer(&head)), 0, uintptr(unsafe.Pointer(&p)), 0, 0)
	if bmp == 0 || p == nil {
		return 0, nil
	}
	return bmp, unsafe.Slice((*byte)(p), w*h*4)
}

/* ---- окно меню ---- */

type popup struct {
	hwnd, dc, bmp uintptr
	bits          []byte
	canvas        *Canvas
	view          *view
	at            pt
	seen, out     float64 // появление и исчезновение, 0…1
	closing       bool
	last          time.Time
	ticking       bool
	run           func() // что сделать после закрытия
	inside        bool
}

var (
	current *popup // открытое меню; всё, что ниже, работает в его потоке
	busy    atomic.Bool
	proc    = syscall.NewCallback(windowProc)

	classAtom uintptr // номер класса окна: имя хранить не нужно, а без него нечему потеряться в памяти
)

// registerMenu — класс окна меню, один на всю программу.
func registerMenu() uintptr {
	if classAtom == 0 {
		name, _ := windows.UTF16PtrFromString("UniConnectTrayMenu")
		var inst windows.Handle
		_ = windows.GetModuleHandleEx(0, nil, &inst)
		arrow, _, _ := loadCursor.Call(0, 32512)
		wc := windowClass{proc: proc, instance: uintptr(inst), cursor: arrow, name: uintptr(unsafe.Pointer(name))}
		wc.size = uint32(unsafe.Sizeof(wc))
		classAtom, _, _ = registerClass.Call(uintptr(unsafe.Pointer(&wc)))
		runtime.KeepAlive(name)
	}
	return classAtom
}

// Plain — человек включил в Windows высокую контрастность: ему нужно обычное меню, а не наше.
func Plain() bool {
	hc := struct {
		size, flags uint32
		scheme      uintptr
	}{}
	hc.size = uint32(unsafe.Sizeof(hc))
	r, _, _ := systemParameters.Call(0x42, uintptr(hc.size), uintptr(unsafe.Pointer(&hc)), 0)
	return r != 0 && hc.flags&1 != 0
}

// Show — показать меню у курсора и дождаться, пока его закроют. Второе меню поверх первого не открывается.
func Show(m Menu, look Look) (err error) {
	var p pt
	getCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return showAt(m, look, p, nil)
}

func showAt(m Menu, look Look, at pt, ready func(*popup)) (err error) {
	if !busy.CompareAndSwap(false, true) {
		return nil
	}
	defer busy.Store(false)
	runtime.LockOSThread() // окно и его сообщения живут в одном потоке
	defer runtime.UnlockOSThread()
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("меню трея: %v", r)
		}
	}()
	work, k := screen(at)
	flip := float64(at.x)+(panelW/2+subW+20)*k > float64(work.right)
	v := lay(m, look, k, float64(work.bottom-work.top), flip)
	w := newWriter(look.Font)
	defer w.close()
	v.text = w.mask
	// панель над значком, по центру курсора; не помещается — сдвигается внутрь экрана
	x := clamp(float64(at.x)-v.panel.X-v.panel.W/2, float64(work.left)-v.panel.X+8*k, float64(work.right)-v.panel.X-v.panel.W-8*k)
	y := float64(at.y) - 10*k - v.panel.Y - v.panel.H
	if y+v.panel.Y < float64(work.top) { // значок наверху экрана: меню под ним
		y = float64(at.y) + 14*k - v.panel.Y
	}
	y = clamp(y, float64(work.top)-v.panel.Y+8*k, float64(work.bottom)-v.panel.Y-v.panel.H-8*k)
	return open(v, pt{int32(x), int32(y)}, ready)
}

func clamp(x, lo, hi float64) float64 { return max(lo, min(x, hi)) }

func screen(p pt) (work area, scale float64) {
	mon, _, _ := monitorFrom.Call(uintptr(uint32(p.x))|uintptr(uint32(p.y))<<32, 2)
	info := struct {
		size       uint32
		full, work area
		flags      uint32
	}{size: 40}
	monitorInfo.Call(mon, uintptr(unsafe.Pointer(&info)))
	dx, dy := uint32(96), uint32(96)
	if dpiForMonitor.Find() == nil {
		dpiForMonitor.Call(mon, 0, uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy)))
	}
	if info.work.right == 0 && info.work.bottom == 0 {
		info.work = area{0, 0, 1280, 720}
	}
	return info.work, float64(max(dx, 96)) / 96
}

func open(v *view, at pt, ready func(*popup)) error {
	p := &popup{view: v, at: at, last: time.Now()}
	current = p
	defer func() { current = nil }()
	p.hwnd, _, _ = createWindow.Call(0x80000|0x8|0x80, registerMenu(), 0, 0x80000000, uintptr(at.x), uintptr(at.y), uintptr(v.W), uintptr(v.H), 0, 0, 0, 0) // слоистое, поверх всех, без кнопки на панели задач
	if p.hwnd == 0 {
		return errors.New("меню трея: Windows не создала окно")
	}
	p.dc, _, _ = createDC.Call(0)
	p.bmp, p.bits = dib(v.W, v.H)
	if p.bmp == 0 {
		destroyWindow.Call(p.hwnd)
		return errors.New("меню трея: не хватило памяти на картинку")
	}
	old, _, _ := selectObject.Call(p.dc, p.bmp)
	p.canvas = &Canvas{v.W, v.H, p.bits}
	p.paint()
	showWindow.Call(p.hwnd, 5)
	setForeground.Call(p.hwnd) // иначе щелчок мимо меню его не закроет
	setTimer.Call(p.hwnd, 2, 60, 0)
	p.animate()
	if ready != nil {
		ready(p)
	}
	var m message
	for {
		if r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			break
		}
		dispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
	selectObject.Call(p.dc, old)
	deleteObject.Call(p.bmp)
	deleteDC.Call(p.dc)
	if p.run != nil {
		go func(f func()) {
			defer func() { _ = recover() }()
			f()
		}(p.run)
	}
	return nil
}

// paint — перерисовать и отдать Windows. Появляется меню снизу вверх, за десятую долю секунды.
func (p *popup) paint() {
	p.view.draw(p.canvas)
	t := p.seen * (2 - p.seen) * (1 - p.out)
	pos, size, zero := pt{p.at.x, p.at.y + int32((1-t)*8*p.view.k)}, pt{int32(p.view.W), int32(p.view.H)}, pt{}
	blend := [4]byte{0, 0, byte(t * 255), 1}
	updateLayered.Call(p.hwnd, 0, uintptr(unsafe.Pointer(&pos)), uintptr(unsafe.Pointer(&size)), p.dc, uintptr(unsafe.Pointer(&zero)), 0, uintptr(unsafe.Pointer(&blend)), 2)
}

func (p *popup) animate() {
	if !p.ticking {
		p.ticking, p.last = true, time.Now()
		setTimer.Call(p.hwnd, 1, 10, 0)
	}
}

func (p *popup) tick() {
	now := time.Now()
	dt := min(50, float64(now.Sub(p.last).Microseconds())/1000)
	p.last = now
	moving := p.view.tick(dt)
	if p.seen < 1 {
		p.seen, moving = min(1, p.seen+dt/120), true
	}
	if p.closing {
		if p.out, moving = min(1, p.out+dt/90), true; p.out == 1 {
			killTimer.Call(p.hwnd, 1)
			destroyWindow.Call(p.hwnd)
			return
		}
	}
	p.paint()
	if !moving {
		p.ticking = false
		killTimer.Call(p.hwnd, 1)
	}
}

// watch — Windows может не отдать меню фокус (например, поверх игры). Тогда о щелчке мимо оно узнаёт само.
func (p *popup) watch() {
	if fg, _, _ := foreground.Call(); fg == p.hwnd || p.inside {
		return
	}
	for _, k := range []uintptr{1, 2} {
		if r, _, _ := keyState.Call(k); r&0x8000 != 0 {
			p.close(nil)
		}
	}
}

func (p *popup) close(run func()) {
	if !p.closing {
		p.closing, p.run = true, run
		p.animate()
	}
}

func (p *popup) point(r *row) {
	if v := p.view; r != v.hot {
		v.hot = r
		if r != nil && len(r.item.Sub) > 0 {
			v.expand(r)
		} else if r != nil && v.open != nil && !isSub(v, r) {
			v.expand(nil)
		}
		p.animate()
	}
}

func isSub(v *view, r *row) bool {
	for _, x := range v.subs {
		if x == r {
			return true
		}
	}
	return false
}

func (p *popup) choose(r *row) {
	if r == nil || r.item.Disabled || p.closing {
		return
	}
	if len(r.item.Sub) > 0 {
		p.view.expand(r)
		p.animate()
		return
	}
	p.close(r.item.Do)
}

func (p *popup) key(code uintptr) {
	v := p.view
	switch code {
	case 0x1b: // Esc: сперва список, потом меню
		if v.open == nil {
			p.close(nil)
			return
		}
		v.hot = v.open
		v.expand(nil)
	case 0x26:
		v.step(-1)
	case 0x28:
		v.step(1)
	case 0x25, 0x27: // стрелки вбок открывают и закрывают список
		if (code == 0x25) == v.flip && v.hot != nil && len(v.hot.item.Sub) > 0 {
			v.expand(v.hot)
			v.hot = v.subs[0]
		} else if v.open != nil {
			v.hot = v.open
			v.expand(nil)
		}
	case 0x0d, 0x20:
		p.choose(v.hot)
		return
	default:
		return
	}
	p.animate()
}

func windowProc(hwnd, msg, w, l uintptr) uintptr {
	p := current
	if p == nil || p.hwnd != 0 && p.hwnd != hwnd {
		r, _, _ := defWindowProc.Call(hwnd, msg, w, l)
		return r
	}
	at := func() (float64, float64) { return float64(int16(l)), float64(int16(l >> 16)) }
	switch msg {
	case 0x113: // WM_TIMER
		if w == 2 {
			p.watch()
		} else {
			p.tick()
		}
		return 0
	case 0x200: // WM_MOUSEMOVE
		if !p.inside {
			p.inside = true
			t := tracking{flags: 2, hwnd: hwnd}
			t.size = uint32(unsafe.Sizeof(t))
			trackMouse.Call(uintptr(unsafe.Pointer(&t)))
		}
		p.point(p.view.at(at()))
		return 0
	case 0x2a3: // WM_MOUSELEAVE
		p.inside = false
		p.point(nil)
		return 0
	case 0x202: // WM_LBUTTONUP
		p.choose(p.view.at(at()))
		return 0
	case 0x20a: // WM_MOUSEWHEEL
		p.view.wheel(-float64(int16(w>>16)) / 120 * p.view.p(subRowH) * 2)
		p.animate()
		p.paint()
		return 0
	case 0x100: // WM_KEYDOWN
		p.key(w)
		return 0
	case 0x6: // WM_ACTIVATE: щёлкнули мимо или переключились на другую программу
		if w&0xffff == 0 {
			p.close(nil)
		}
	case 0x10: // WM_CLOSE
		p.close(nil)
		return 0
	case 0x2: // WM_DESTROY
		postQuit.Call(0)
		return 0
	}
	r, _, _ := defWindowProc.Call(hwnd, msg, w, l)
	return r
}
