// Package otherzapret находит и выключает другой обход блокировок, поставленный отдельно от UniConnect: сборки zapret (winws) и GoodbyeDPI.
// Два обхода одновременно ломают друг другу соединения. Программа и установщик ничего не удаляют: служба останавливается и перестаёт
// запускаться сама, включить её обратно можно в «Службах» Windows или сценарием той сборки, из которой она поставлена.
package otherzapret

import (
	"errors"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

// Found — что нашлось: служба или запущенная программа.
type Found struct {
	Name    string // как показать человеку
	Service string // имя службы; «» — просто программа
	pid     uint32
}

var programs = []string{"winws.exe", "winws2.exe", "goodbyedpi.exe"}

// service — своё ли это: по программе, которую запускает служба, а не по её названию.
func service(path string) string {
	low := strings.ToLower(path)
	for _, p := range programs {
		if strings.Contains(low, p) {
			return p
		}
	}
	return ""
}

func title(program string) string {
	if strings.HasPrefix(program, "goodbye") {
		return "GoodbyeDPI"
	}
	return "zapret"
}

// Find — другие обходы на компьютере. own — папка UniConnect: то, что лежит в ней, своё.
func Find(own string) (out []Found) {
	mine := func(path string) bool {
		low, dir := strings.ToLower(path), strings.ToLower(filepath.Clean(own))+`\`
		return own != "" && strings.Contains(low, dir)
	}
	if m, err := connect(windows.SC_MANAGER_CONNECT | windows.SC_MANAGER_ENUMERATE_SERVICE); err == nil {
		defer m.Disconnect()
		names, _ := m.ListServices()
		for _, n := range names {
			s, err := open(m, n, windows.SERVICE_QUERY_CONFIG|windows.SERVICE_QUERY_STATUS)
			if err != nil {
				continue
			}
			c, err := s.Config()
			st, _ := s.Query()
			_ = s.Close()
			if program := service(c.BinaryPathName); err == nil && program != "" && !mine(c.BinaryPathName) && (st.State != svc.Stopped || c.StartType == mgr.StartAutomatic) {
				out = append(out, Found{Name: title(program) + " («" + n + "»)", Service: n})
			}
		}
	}
	for pid, path := range running() {
		if program := service(filepath.Base(path)); !mine(path) && !(len(out) > 0) {
			out = append(out, Found{Name: title(program) + " (" + filepath.Base(path) + ")", pid: pid})
		}
	}
	return
}

func connect(rights uint32) (*mgr.Mgr, error) {
	h, err := windows.OpenSCManager(nil, nil, rights)
	if err != nil {
		return nil, err
	}
	return &mgr.Mgr{Handle: h}, nil
}

func open(m *mgr.Mgr, name string, rights uint32) (*mgr.Service, error) {
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	h, err := windows.OpenService(m.Handle, n, rights)
	if err != nil {
		return nil, err
	}
	return &mgr.Service{Name: name, Handle: h}, nil
}

// running — запущенные программы обхода: номер процесса → путь (или имя, если путь закрыт).
func running() map[uint32]string {
	out := map[uint32]string{}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return out
	}
	defer windows.CloseHandle(snap)
	e := windows.ProcessEntry32{}
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		name := windows.UTF16ToString(e.ExeFile[:])
		if !strings.EqualFold(service(name), name) {
			continue
		}
		out[e.ProcessID] = name
		if h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, e.ProcessID); err == nil {
			buf, n := make([]uint16, 4096), uint32(4096)
			if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) == nil {
				out[e.ProcessID] = windows.UTF16ToString(buf[:n])
			}
			_ = windows.CloseHandle(h)
		}
	}
	return out
}

// Stop выключает найденное: службу — и сейчас, и при следующих запусках Windows. Нужны права администратора.
func Stop(own string, list []Found) error {
	var errs []error
	if m, err := connect(windows.SC_MANAGER_CONNECT); err == nil {
		defer m.Disconnect()
		for _, f := range list {
			if f.Service == "" {
				continue
			}
			s, err := open(m, f.Service, windows.SERVICE_CHANGE_CONFIG|windows.SERVICE_QUERY_CONFIG|windows.SERVICE_QUERY_STATUS|windows.SERVICE_STOP)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			// только способ запуска, всё остальное в службе остаётся как было
			if err := windows.ChangeServiceConfig(s.Handle, windows.SERVICE_NO_CHANGE, windows.SERVICE_DEMAND_START, windows.SERVICE_NO_CHANGE, nil, nil, nil, nil, nil, nil, nil); err != nil {
				errs = append(errs, err)
			}
			if _, err := s.Control(svc.Stop); err != nil && !errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) {
				errs = append(errs, err)
			}
			for range 30 {
				if st, err := s.Query(); err != nil || st.State == svc.Stopped {
					break
				}
				time.Sleep(100 * time.Millisecond)
			}
			_ = s.Close()
		}
	} else {
		errs = append(errs, err)
	}
	dir := strings.ToLower(filepath.Clean(own)) + `\`
	for pid, path := range running() {
		if own != "" && strings.HasPrefix(strings.ToLower(path), dir) {
			continue
		}
		h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pid)
		if err == nil {
			err = windows.TerminateProcess(h, 1)
			_ = windows.CloseHandle(h)
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
