package app

import (
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// procKnown — что уже известно о процессах: путь и время запуска у процесса не меняются, поэтому спрашиваются один раз.
var procKnown struct {
	mu sync.Mutex
	by map[uint32]procInfo
	at map[uint32]time.Time
}

const procTrust = time.Minute // номер мог достаться другому процессу с тем же именем и родителем: раз в минуту проверяем

func osProcesses() (out []procInfo) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)
	procKnown.mu.Lock()
	defer procKnown.mu.Unlock()
	now := time.Now()
	by, at := make(map[uint32]procInfo, len(procKnown.by)+8), make(map[uint32]time.Time, len(procKnown.at)+8)
	e := windows.ProcessEntry32{Size: uint32(sizeofProcessEntry)}
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if e.ProcessID == 0 {
			continue
		}
		p := procInfo{pid: e.ProcessID, parent: e.ParentProcessID, exe: windows.UTF16ToString(e.ExeFile[:])}
		if old, ok := procKnown.by[p.pid]; ok && old.exe == p.exe && old.parent == p.parent && now.Sub(procKnown.at[p.pid]) < procTrust {
			p, at[p.pid] = old, procKnown.at[p.pid]
		} else {
			p.path, p.session = processPath(p.pid), sessionOf(p.pid)
			if h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, p.pid); err == nil {
				var born, x, y, z windows.Filetime
				if windows.GetProcessTimes(h, &born, &x, &y, &z) == nil {
					p.born = born.Nanoseconds()
				}
				_ = windows.CloseHandle(h)
			}
			at[p.pid] = now
		}
		by[p.pid] = p
		out = append(out, p)
	}
	procKnown.by, procKnown.at = by, at
	return
}

var aboutFiles sync.Map // путь → [2]string: описание и издатель

// fileAbout — что файл говорит о себе сам: описание и издатель. Это не проверка подписи.
func fileAbout(path string) (about, company string) {
	if path == "" {
		return
	}
	if v, ok := aboutFiles.Load(path); ok {
		x := v.([2]string)
		return x[0], x[1]
	}
	defer func() { aboutFiles.Store(path, [2]string{about, company}) }()
	var zero windows.Handle
	size, err := windows.GetFileVersionInfoSize(path, &zero)
	if err != nil || size == 0 {
		return
	}
	b := make([]byte, size)
	if windows.GetFileVersionInfo(path, 0, size, unsafe.Pointer(&b[0])) != nil {
		return
	}
	var at unsafe.Pointer
	var n uint32
	langs := []string{"040904B0", "040904E4", "041904B0", "000004B0"}
	if windows.VerQueryValue(unsafe.Pointer(&b[0]), `\VarFileInfo\Translation`, unsafe.Pointer(&at), &n) == nil && n >= 4 {
		x := *(*[2]uint16)(at)
		langs = append([]string{hex16(x[0]) + hex16(x[1])}, langs...)
	}
	read := func(field string) string {
		for _, l := range langs {
			var p *uint16
			var k uint32
			if windows.VerQueryValue(unsafe.Pointer(&b[0]), `\StringFileInfo\`+l+`\`+field, unsafe.Pointer(&p), &k) == nil && k > 1 && p != nil {
				return windows.UTF16PtrToString(p)
			}
		}
		return ""
	}
	return read("FileDescription"), read("CompanyName")
}

func hex16(v uint16) string {
	const digits = "0123456789ABCDEF"
	return string([]byte{digits[v>>12], digits[v>>8&15], digits[v>>4&15], digits[v&15]})
}
