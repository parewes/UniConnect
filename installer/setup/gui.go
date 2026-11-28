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
}

type ui struct {
	hwnd, title, text, status, progress, desktop, launch, install, cancel uintptr
	st                                                                    *uiState
	onInstall                                                             func()
	onFinish                                                              func(launch bool)
	white                                                                 uintptr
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
	setText(u.title, s.title)
	setText(u.text, s.text)
	setText(u.status, s.status)
	setText(u.install, s.button)
	show(u.progress, s.progress >= 0)
	if s.progress >= 0 {
		send(u.progress, pbmSetPos, uintptr(s.progress), 0)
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
	pPostMessage.Call(u.hwnd, wmApp, 0, 0)
}

func checked(h uintptr) bool { return send(h, bmGetCheck, 0, 0) == 1 }

func wndProc(hwnd, m, wp, lp uintptr) uintptr {
	u := theUI
	switch uint32(m) {
	case wmApp:
		u.refresh()
		return 0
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
	big, _, _ := pLoadImage.Call(hInst, 1, 1, 56, 56, 0)   // крупный значок внутри окна
	cursor, _, _ := pLoadCursor.Call(0, 32512)
	white, _, _ := pGetStockObject.Call(0)
	u := &ui{st: st, onInstall: onInstall, onFinish: onFinish, white: white}
	theUI = u
	cls := win.U("UniConnectSetup")
	wc := wndClassEx{WndProc: syscall.NewCallback(wndProc), Instance: hInst, Icon: icon, IconSm: icon, Cursor: cursor, Background: 6, ClassName: cls}
	wc.Size = uint32(unsafe.Sizeof(wc))
	pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	const cw, ch = 580, 390
	r := rect{0, 0, cw, ch}
	pAdjustWindowRect.Call(uintptr(unsafe.Pointer(&r)), wsOverlapped, 0, 0)
	w, h := r.R-r.L, r.B-r.T
	sx, _, _ := pGetSystemMetrics.Call(0)
	sy, _, _ := pGetSystemMetrics.Call(1)
	x, y := (int32(sx)-w)/2, (int32(sy)-h)/2
	u.hwnd, _, _ = pCreateWindowEx.Call(0, uintptr(unsafe.Pointer(cls)), win.UP(title), wsOverlapped, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, hInst, 0)

	fBig, fText := font(24, 600), font(15, 400)
	ic := u.child("STATIC", "", ssIcon, 28, 26, 56, 56, 0, 0)
	send(ic, stmSetIcon, big, 0)
	u.title = u.child("STATIC", "", 0, 100, 28, 456, 34, 0, fBig)
	u.text = u.child("STATIC", "", 0, 100, 68, 456, 140, 0, fText) // место под 6 строк: описание, пустая строка, папка
	u.desktop = u.child("BUTTON", win.L("Ярлык на рабочем столе", "Desktop shortcut"), bsAutoCheck|wsTabStop, 100, 216, 420, 24, idDesktop, fText)
	u.launch = u.child("BUTTON", win.L("Запустить UniConnect после установки", "Launch UniConnect after setup"), bsAutoCheck|wsTabStop, 100, 244, 420, 24, idLaunch, fText)
	send(u.desktop, bmSetCheck, 1, 0)
	send(u.launch, bmSetCheck, 1, 0)
	u.progress = u.child("msctls_progress32", "", 0, 100, 282, 456, 16, 0, 0)
	send(u.progress, pbmSetRange32, 0, 1000)
	u.status = u.child("STATIC", "", ssEndEllipsis, 100, 304, 456, 22, 0, fText)
	u.cancel = u.child("BUTTON", win.L("Отмена", "Cancel"), wsTabStop, 320, 340, 110, 32, idCancel, fText)
	u.install = u.child("BUTTON", "", bsDefPush|wsTabStop, 440, 340, 120, 32, idInstall, fText)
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
