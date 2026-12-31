//go:build windows

package main

import (
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"uniconnect/installer/win"
)

var (
	pRegisterClassEx  = win.User32.NewProc("RegisterClassExW")
	pCreateWindowEx   = win.User32.NewProc("CreateWindowExW")
	pDefWindowProc    = win.User32.NewProc("DefWindowProcW")
	pGetMessage       = win.User32.NewProc("GetMessageW")
	pTranslateMessage = win.User32.NewProc("TranslateMessage")
	pDispatchMessage  = win.User32.NewProc("DispatchMessageW")
	pIsDialogMessage  = win.User32.NewProc("IsDialogMessageW")
	pPostQuitMessage  = win.User32.NewProc("PostQuitMessage")
	pSendMessage      = win.User32.NewProc("SendMessageW")
	pPostMessage      = win.User32.NewProc("PostMessageW")
	pShowWindow       = win.User32.NewProc("ShowWindow")
	pSetWindowText    = win.User32.NewProc("SetWindowTextW")
	pEnableWindow     = win.User32.NewProc("EnableWindow")
	pDestroyWindow    = win.User32.NewProc("DestroyWindow")
	pLoadImage        = win.User32.NewProc("LoadImageW")
	pLoadCursor       = win.User32.NewProc("LoadCursorW")
	pGetSystemMetrics = win.User32.NewProc("GetSystemMetrics")
	pAdjustWindowRect = win.User32.NewProc("AdjustWindowRectEx")
	pSetForeground    = win.User32.NewProc("SetForegroundWindow")
	pCreateFont       = win.Gdi32.NewProc("CreateFontW")
	pGetStockObject   = win.Gdi32.NewProc("GetStockObject")
	pSetBkColor       = win.Gdi32.NewProc("SetBkColor")
	pSetTextColor     = win.Gdi32.NewProc("SetTextColor")
	pInitCommonCtrls  = win.Comctl32.NewProc("InitCommonControlsEx")
	pBeginPaint       = win.User32.NewProc("BeginPaint")
	pEndPaint         = win.User32.NewProc("EndPaint")
	pInvalidateRect   = win.User32.NewProc("InvalidateRect")
	pFillRect         = win.User32.NewProc("FillRect")
	pDrawText         = win.User32.NewProc("DrawTextW")
	pDrawIconEx       = win.User32.NewProc("DrawIconEx")
	pSetTimer         = win.User32.NewProc("SetTimer")
	pGetClientRect    = win.User32.NewProc("GetClientRect")
	pSelectObject     = win.Gdi32.NewProc("SelectObject")
	pDeleteObject     = win.Gdi32.NewProc("DeleteObject")
	pDeleteDC         = win.Gdi32.NewProc("DeleteDC")
	pCreateSolidBrush = win.Gdi32.NewProc("CreateSolidBrush")
	pCreateCompatDC   = win.Gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatBmp  = win.Gdi32.NewProc("CreateCompatibleBitmap")
	pBitBlt           = win.Gdi32.NewProc("BitBlt")
	pSetBkMode        = win.Gdi32.NewProc("SetBkMode")
	pEllipse          = win.Gdi32.NewProc("Ellipse")
	msimg32           = syscall.NewLazyDLL("msimg32.dll")
	pGradientFill     = msimg32.NewProc("GradientFill")
	uxtheme           = syscall.NewLazyDLL("uxtheme.dll")
	pSetWindowTheme   = uxtheme.NewProc("SetWindowTheme")
	dwmapi            = syscall.NewLazyDLL("dwmapi.dll")
	pDwmSetAttr       = dwmapi.NewProc("DwmSetWindowAttribute")
)

const (
	wsOverlapped     = 0x00C00000 | 0x00080000 | 0x00020000 // заголовок, системное меню, свернуть
	wsChild          = 0x40000000
	wsVisible        = 0x10000000
	wsTabStop        = 0x00010000
	bsDefPush        = 0x1
	bsAutoCheck      = 0x3
	ssIcon           = 0x3
	ssEndEllipsis    = 0x4000
	wmDestroy        = 0x0002
	wmClose          = 0x0010
	wmSetFont        = 0x0030
	wmCommand        = 0x0111
	wmCtlColorStatic = 0x0138
	wmCtlColorBtn    = 0x0135
	wmPaint          = 0x000F
	wmEraseBkgnd     = 0x0014
	wmTimer          = 0x0113
	pbmSetBarColor   = 0x0409
	pbmSetBkColor    = 0x2001
	wmApp            = 0x8001
	bmGetCheck       = 0x00F0
	bmSetCheck       = 0x00F1
	pbmSetPos        = 0x0402
	pbmSetRange32    = 0x0406
	stmSetIcon       = 0x0170
	swHide           = 0
	swShow           = 5
	idInstall        = 1 // Enter
	idCancel         = 2 // Esc
	idDesktop        = 10
	idLaunch         = 11
)

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	X, Y    int32
	Private uint32
}

type rect struct{ L, T, R, B int32 }

// Состояние, которое меняет фоновая установка; окно перечитывает его по сообщению wmApp
type uiState struct {
	sync.Mutex
	title, text, status, button string
	progress                    int // 0..1000, -1 — полоса скрыта
	busy, done, failed          bool
	showChecks                  bool
	auto                        bool // тихое обновление из программы: начать сразу, по окончании запустить UniConnect

	// новое окно (look.go)
	head, sub string
	steps     []string    // что делает установка, по порядку
	step      int         // какой шаг идёт
	news      [][3]string // значок, название, пояснение
	others    []string    // найденные чужие обходы блокировок
}

type ui struct {
	hwnd, text, status, progress, desktop, launch, install, cancel uintptr
	st                                                             *uiState
	onInstall                                                      func()
	onFinish                                                       func(launch bool)
	white, foot                                                    uintptr
	icon, fTitle, fSub                                             uintptr
	title                                                          string  // заголовок рисуется в шапке сам
	shown, target                                                  float64 // полоса прогресса едет плавно к цели
	phase                                                          float64 // блик по шапке во время установки
	busy                                                           bool
}

/* ---- оформление: шапка с градиентом бренда, тонкая полоса прогресса, плавное движение ---- */
const (
	cw, ch   = 600, 420
	headH    = 112
	footY    = 362
	colA     = 0x4F46E5 // индиго (RGB)
	colB     = 0xA855F7 // фиолетовый
	colFoot  = 0xF6F7FB
	colLine  = 0xE6E8F0
	colTrack = 0xE7E9F2
)

func rgb(c uint32) uintptr { return uintptr((c>>16)&0xFF | ((c>>8)&0xFF)<<8 | (c&0xFF)<<16) } // RGB → COLORREF (BGR)
func mix(a, b uint32, t float64) uint32 {
	ch := func(sh uint) uint32 {
		x, y := float64((a>>sh)&0xFF), float64((b>>sh)&0xFF)
		return uint32(x+(y-x)*t) & 0xFF
	}
	return ch(16)<<16 | ch(8)<<8 | ch(0)
}

type triVertex struct {
	X, Y                    int32
	Red, Green, Blue, Alpha uint16
}
type gradRect struct{ UL, LR uint32 }

func vtx(x, y int32, c uint32) triVertex {
	return triVertex{X: x, Y: y, Red: uint16((c>>16)&0xFF) << 8, Green: uint16((c>>8)&0xFF) << 8, Blue: uint16(c&0xFF) << 8}
}
func hgrad(dc uintptr, x0, y0, x1, y1 int32, c0, c1 uint32) {
	v := [2]triVertex{vtx(x0, y0, c0), vtx(x1, y1, c1)}
	g := gradRect{0, 1}
	pGradientFill.Call(dc, uintptr(unsafe.Pointer(&v[0])), 2, uintptr(unsafe.Pointer(&g)), 1, 0)
}
func fill(dc uintptr, r rect, c uint32) {
	b, _, _ := pCreateSolidBrush.Call(rgb(c))
	pFillRect.Call(dc, uintptr(unsafe.Pointer(&r)), b)
	pDeleteObject.Call(b)
}
func circle(dc uintptr, x, y, r int32, c uint32) {
	b, _, _ := pCreateSolidBrush.Call(rgb(c))
	ob, _, _ := pSelectObject.Call(dc, b)
	pen, _, _ := pGetStockObject.Call(8) // NULL_PEN
	op, _, _ := pSelectObject.Call(dc, pen)
	pEllipse.Call(dc, uintptr(x-r), uintptr(y-r), uintptr(x+r), uintptr(y+r))
	pSelectObject.Call(dc, op)
	pSelectObject.Call(dc, ob)
	pDeleteObject.Call(b)
}
func text(dc uintptr, s string, f uintptr, c uint32, r rect, flags uintptr) {
	pSelectObject.Call(dc, f)
	pSetTextColor.Call(dc, rgb(c))
	pDrawText.Call(dc, win.UP(s), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags)
}
func base(x int32) uint32 { return mix(colA, colB, float64(x)/float64(cw)) }

// шапка рисуется в памяти и выводится одним кадром — без мерцания
func (u *ui) paintHeader(dc uintptr) {
	mem, _, _ := pCreateCompatDC.Call(dc)
	bmp, _, _ := pCreateCompatBmp.Call(dc, cw, headH)
	old, _, _ := pSelectObject.Call(mem, bmp)
	hgrad(mem, 0, 0, cw, headH, colA, colB)
	// мягкие круги, как живой фон в программе
	circle(mem, cw-70, -10, 90, mix(base(cw-70), 0xFFFFFF, .10))
	circle(mem, cw-190, headH+20, 70, mix(base(cw-190), 0xFFFFFF, .07))
	circle(mem, 60, headH+40, 80, mix(base(60), 0x000000, .08))
	if u.busy { // блик бежит по шапке, пока идёт установка
		w := int32(140)
		x := int32(u.phase) - w
		l, m, r := base(max(0, x)), mix(base(x+w/2), 0xFFFFFF, .22), base(min(cw, x+w))
		hgrad(mem, x, 0, x+w/2, headH, l, m)
		hgrad(mem, x+w/2, 0, x+w, headH, m, r)
	}
	pSetBkMode.Call(mem, 1) // TRANSPARENT
	if u.icon != 0 {
		circle(mem, 64, headH/2, 42, mix(base(64), 0xFFFFFF, .16))
		pDrawIconEx.Call(mem, 32, uintptr(headH/2-32), u.icon, 64, 64, 0, 0, 3)
	}
	text(mem, u.title, u.fTitle, 0xFFFFFF, rect{124, 26, cw - 24, 64}, 0x20|0x4|0x8000)
	text(mem, win.L("Все протоколы · умные маршруты · Zapret · ваш стиль", "Every protocol · smart routes · Zapret · your style"), u.fSub, 0xE4E2FF, rect{124, 62, cw - 24, 90}, 0x20|0x4|0x8000)
	pBitBlt.Call(dc, 0, 0, cw, headH, mem, 0, 0, 0x00CC0020) // SRCCOPY
	pSelectObject.Call(mem, old)
	pDeleteObject.Call(bmp)
	pDeleteDC.Call(mem)
}

func (u *ui) paintBody(dc uintptr) {
	fill(dc, rect{0, headH, cw, footY}, 0xFFFFFF)
	fill(dc, rect{0, footY, cw, ch}, colFoot)
	fill(dc, rect{0, footY, cw, footY + 1}, colLine)
}

var headRect = rect{0, 0, cw, headH}

func (u *ui) tick() {
	if u.target >= 0 && u.shown != u.target {
		if u.target < u.shown {
			u.shown = u.target
		} else {
			u.shown += max(3, (u.target-u.shown)*.16)
			u.shown = min(u.shown, u.target)
		}
		send(u.progress, pbmSetPos, uintptr(u.shown), 0)
	}
	if u.busy {
		u.phase += 9
		if u.phase > cw+300 {
			u.phase = -200
		}
		pInvalidateRect.Call(u.hwnd, uintptr(unsafe.Pointer(&headRect)), 0)
	}
}

var theUI *ui

func send(h uintptr, m uint32, w, l uintptr) uintptr {
	r, _, _ := pSendMessage.Call(h, uintptr(m), w, l)
	return r
}

func font(size int32, weight int32) uintptr {
	f, _, _ := pCreateFont.Call(uintptr(int64(-size)&0xFFFFFFFF), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, win.UP("Segoe UI"))
	return f
}

func (u *ui) child(class, text string, style uintptr, x, y, w, h int32, id uintptr, f uintptr) uintptr {
	c, _, _ := pCreateWindowEx.Call(0, win.UP(class), win.UP(text), wsChild|wsVisible|style, uintptr(x), uintptr(y), uintptr(w), uintptr(h), u.hwnd, id, win.ModuleHandle(), 0)
	send(c, wmSetFont, f, 1)
	return c
}

func setText(h uintptr, s string) { pSetWindowText.Call(h, win.UP(s)) }
func show(h uintptr, on bool) {
	if on {
		pShowWindow.Call(h, swShow)
	} else {
		pShowWindow.Call(h, swHide)
	}
}
func enable(h uintptr, on bool) {
	v := uintptr(0)
	if on {
		v = 1
	}
	pEnableWindow.Call(h, v)
}

// refresh: перенести состояние в элементы окна (только из потока окна)
func (u *ui) refresh() {
	s := u.st
	s.Lock()
	defer s.Unlock()
	if u.title != s.title {
		u.title = s.title
		pInvalidateRect.Call(u.hwnd, uintptr(unsafe.Pointer(&headRect)), 0)
	}
	if u.busy != s.busy {
		u.busy = s.busy
		u.phase = -200
		pInvalidateRect.Call(u.hwnd, uintptr(unsafe.Pointer(&headRect)), 0)
	}
	setText(u.text, s.text)
	setText(u.status, s.status)
	setText(u.install, s.button)
	show(u.progress, s.progress >= 0)
	u.target = float64(s.progress)
	if s.progress < 0 {
		u.shown = 0
	}
	show(u.desktop, s.showChecks)
	show(u.launch, s.showChecks || s.done)
	enable(u.launch, !s.busy)
	enable(u.install, !s.busy)
	show(u.cancel, !s.done)
	enable(u.cancel, !s.busy)
}

func (u *ui) update(f func(s *uiState)) {
	u.st.Lock()
	f(u.st)
	u.st.Unlock()
	if u.hwnd != 0 {
		pPostMessage.Call(u.hwnd, wmApp, 0, 0)
	} else if l := theLook; l != nil {
		l.w.Do(func() { l.dirty = true })
	}
}

func checked(h uintptr) bool { return send(h, bmGetCheck, 0, 0) == 1 }

func wndProc(hwnd, m, wp, lp uintptr) uintptr {
	u := theUI
	switch uint32(m) {
	case wmApp:
		u.refresh()
		return 0
	case wmTimer:
		u.tick()
		return 0
	case wmEraseBkgnd:
		u.paintBody(wp)
		return 1
	case wmPaint:
		var ps [72]byte // PAINTSTRUCT
		dc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps[0])))
		u.paintHeader(dc)
		pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps[0])))
		return 0
	case wmCtlColorBtn: // уголки кнопок — цвета нижней полосы
		return u.foot
	case wmCtlColorStatic: // белый фон у подписей и галочек
		pSetBkColor.Call(wp, 0xFFFFFF)
		if lp == u.status {
			pSetTextColor.Call(wp, 0x6B6B6B)
		} else if lp == u.text {
			pSetTextColor.Call(wp, 0x3A3A3A)
		}
		return u.white
	case wmCommand:
		switch wp & 0xFFFF {
		case idInstall:
			u.st.Lock()
			busy, done := u.st.busy, u.st.done
			u.st.Unlock()
			if busy {
				return 0
			}
			if done {
				u.onFinish(checked(u.launch))
				pDestroyWindow.Call(hwnd)
				return 0
			}
			u.onInstall()
		case idCancel:
			u.st.Lock()
			busy := u.st.busy
			u.st.Unlock()
			if !busy {
				pDestroyWindow.Call(hwnd)
			}
		}
		return 0
	case wmClose:
		u.st.Lock()
		busy := u.st.busy
		u.st.Unlock()
		if !busy {
			pDestroyWindow.Call(hwnd)
		}
		return 0
	case wmDestroy:
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, m, wp, lp)
	return r
}

// runUI: окно установщика 560×340; вызывать из main, поток окна закреплён
func runUI(st *uiState, onInstall func(), onFinish func(bool), title string) {
	runtime.LockOSThread()
	icc := [2]uint32{8, 0x20 | 0x4000}
	pInitCommonCtrls.Call(uintptr(unsafe.Pointer(&icc)))
	hInst := win.ModuleHandle()
	icon, _, _ := pLoadImage.Call(hInst, 1, 1, 0, 0, 0x40) // значок окна из ресурсов (LR_DEFAULTSIZE)
	big, _, _ := pLoadImage.Call(hInst, 1, 1, 64, 64, 0)   // крупный значок в шапке
	cursor, _, _ := pLoadCursor.Call(0, 32512)
	white, _, _ := pGetStockObject.Call(0)
	u := theUI
	u.onInstall, u.onFinish, u.white = onInstall, onFinish, white
	cls := win.U("UniConnectSetup")
	wc := wndClassEx{WndProc: syscall.NewCallback(wndProc), Instance: hInst, Icon: icon, IconSm: icon, Cursor: cursor, Background: 6, ClassName: cls}
	wc.Size = uint32(unsafe.Sizeof(wc))
	pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	r := rect{0, 0, cw, ch}
	pAdjustWindowRect.Call(uintptr(unsafe.Pointer(&r)), wsOverlapped, 0, 0)
	w, h := r.R-r.L, r.B-r.T
	sx, _, _ := pGetSystemMetrics.Call(0)
	sy, _, _ := pGetSystemMetrics.Call(1)
	x, y := (int32(sx)-w)/2, (int32(sy)-h)/2
	u.hwnd, _, _ = pCreateWindowEx.Call(0, uintptr(unsafe.Pointer(cls)), win.UP(title), wsOverlapped, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, hInst, 0)

	// Windows 11: заголовок окна в цвет шапки, белый текст, скруглённые углы (на старых системах просто не сработает)
	if pDwmSetAttr.Find() == nil {
		cap, txt, corner := uint32(rgb(colA)), uint32(0xFFFFFF), uint32(2)
		pDwmSetAttr.Call(u.hwnd, 35, uintptr(unsafe.Pointer(&cap)), 4)
		pDwmSetAttr.Call(u.hwnd, 36, uintptr(unsafe.Pointer(&txt)), 4)
		pDwmSetAttr.Call(u.hwnd, 33, uintptr(unsafe.Pointer(&corner)), 4)
	}
	u.icon = big
	u.fTitle, u.fSub = font(25, 700), font(15, 400)
	u.foot, _, _ = pCreateSolidBrush.Call(rgb(colFoot))
	fText := font(15, 400)
	u.text = u.child("STATIC", "", 0, 32, 132, cw-64, 116, 0, fText) // описание, пустая строка, папка
	u.desktop = u.child("BUTTON", win.L("Ярлык на рабочем столе", "Desktop shortcut"), bsAutoCheck|wsTabStop, 32, 254, 520, 24, idDesktop, fText)
	u.launch = u.child("BUTTON", win.L("Запустить UniConnect после установки", "Launch UniConnect after setup"), bsAutoCheck|wsTabStop, 32, 280, 520, 24, idLaunch, fText)
	send(u.desktop, bmSetCheck, 1, 0)
	send(u.launch, bmSetCheck, 1, 0)
	u.progress = u.child("msctls_progress32", "", 0, 32, 318, cw-64, 8, 0, 0)
	if pSetWindowTheme.Find() == nil { // плоская полоса в цвет бренда вместо системной зелёной
		empty := win.U("")
		pSetWindowTheme.Call(u.progress, uintptr(unsafe.Pointer(empty)), uintptr(unsafe.Pointer(empty)))
		send(u.progress, pbmSetBarColor, 0, rgb(0x6366F1))
		send(u.progress, pbmSetBkColor, 0, rgb(colTrack))
	}
	send(u.progress, pbmSetRange32, 0, 1000)
	u.status = u.child("STATIC", "", ssEndEllipsis, 32, 332, cw-64, 22, 0, fText)
	u.cancel = u.child("BUTTON", win.L("Отмена", "Cancel"), wsTabStop, cw-244, footY+14, 110, 34, idCancel, fText)
	u.install = u.child("BUTTON", "", bsDefPush|wsTabStop, cw-126, footY+14, 110, 34, idInstall, fText)
	pSetTimer.Call(u.hwnd, 1, 16, 0)
	u.refresh()
	pShowWindow.Call(u.hwnd, swShow)
	pSetForeground.Call(u.hwnd)
	if st.auto {
		pPostMessage.Call(u.hwnd, wmCommand, idInstall, 0)
	}

	var m msg
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if d, _, _ := pIsDialogMessage.Call(u.hwnd, uintptr(unsafe.Pointer(&m))); d != 0 {
			continue
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}
