//go:build windows

package app

import (
	"errors"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32c          = syscall.NewLazyDLL("user32.dll")
	kernel32c        = syscall.NewLazyDLL("kernel32.dll")
	pOpenClipboard   = user32c.NewProc("OpenClipboard")
	pCloseClipboard  = user32c.NewProc("CloseClipboard")
	pGetClipboardDat = user32c.NewProc("GetClipboardData")
	pGlobalLock      = kernel32c.NewProc("GlobalLock")
	pGlobalUnlock    = kernel32c.NewProc("GlobalUnlock")
)

// clipboardText — текст из буфера обмена Windows (без запроса разрешения у окна).
func clipboardText() (string, error) {
	for i := 0; i < 10; i++ { // буфер может быть занят другой программой — пробуем несколько раз
		if r, _, _ := pOpenClipboard.Call(0); r != 0 {
			break
		}
		if i == 9 {
			return "", errors.New("буфер обмена занят другой программой")
		}
		time.Sleep(30 * time.Millisecond)
	}
	defer pCloseClipboard.Call()
	h, _, _ := pGetClipboardDat.Call(13) // CF_UNICODETEXT
	if h == 0 {
		return "", nil
	}
	p, _, _ := pGlobalLock.Call(h)
	if p == 0 {
		return "", errors.New("не удалось прочитать буфер обмена")
	}
	defer pGlobalUnlock.Call(h)
	base := *(*unsafe.Pointer)(unsafe.Pointer(&p)) // память буфера принадлежит Windows, пока она заблокирована
	var buf []uint16
	for i := 0; i < 4<<20; i += 2 {
		c := *(*uint16)(unsafe.Add(base, i))
		if c == 0 {
			break
		}
		buf = append(buf, c)
	}
	return syscall.UTF16ToString(buf), nil
}
