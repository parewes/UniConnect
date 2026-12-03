//go:build windows

package app

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var sizeofProcessEntry = unsafe.Sizeof(windows.ProcessEntry32{})
