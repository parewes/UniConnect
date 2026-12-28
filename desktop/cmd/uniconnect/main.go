// UniConnect для ПК на Go: backend, HTTP для окна, окно WebView2 и трей в одном exe.
// Ядро — отдельный процесс uniconnect-core рядом с программой (падение ядра не роняет программу).
package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/parewes/UniConnect/desktop/app"
)

//go:embed all:web
var webFS embed.FS

// port — порт окна и веб-панели на 127.0.0.1; UNICONNECT_PORT нужен только для проверки второй копии рядом с рабочей.
var port = func() int {
	if v, err := strconv.Atoi(os.Getenv("UNICONNECT_PORT")); err == nil && v > 1024 && v < 65536 {
		return v
	}
	return 17890
}()

// serviceMode — программа запущена службой при загрузке системы (--service): интерфейса нет, только VPN.
var serviceMode bool

var (
	backend *app.Backend
	server  *app.Server
	logMu   sync.Mutex
	logFile *os.File
)

func writable(d string) bool {
	if os.MkdirAll(d, 0o755) != nil {
		return false
	}
	f, err := os.CreateTemp(d, ".w")
	if err != nil {
		return false
	}
	f.Close()
	os.Remove(f.Name())
	return true
}

// dirs — как у прежней версии: config и runtime рядом с программой, если туда можно писать, иначе в папке пользователя.
func dirs() (root, data, rt string) {
	exe, _ := os.Executable()
	root = filepath.Dir(exe)
	if v := os.Getenv("VPN_ROOT"); v != "" {
		root = v
	}
	base := userBase()
	data, rt = filepath.Join(base, "config"), filepath.Join(base, "runtime")
	if writable(filepath.Join(root, "config")) && writable(filepath.Join(root, "runtime")) {
		data, rt = filepath.Join(root, "config"), filepath.Join(root, "runtime")
	}
	if v := os.Getenv("VPN_DATA_DIR"); v != "" {
		data = v
	}
	if v := os.Getenv("VPN_RUNTIME_DIR"); v != "" {
		rt = v
	}
	_ = os.MkdirAll(data, 0o755)
	_ = os.MkdirAll(rt, 0o755)
	return
}

// adoptOldSettings — первый запуск рядом с программой: берём копию настроек прежней версии (серверы, подписки, правила).
func adoptOldSettings(data string) string {
	dst := filepath.Join(data, "state.json")
	if _, err := os.Stat(dst); err == nil {
		return ""
	}
	src := filepath.Join(userBase(), "config", "state.json")
	if filepath.Clean(src) == filepath.Clean(dst) {
		return ""
	}
	b, err := os.ReadFile(src)
	if err != nil || os.WriteFile(dst, b, 0o644) != nil {
		return ""
	}
	return src
}

func logLine(s string) {
	logMu.Lock()
	defer logMu.Unlock()
	if logFile != nil {
		fmt.Fprintf(logFile, "%s %s\n", time.Now().Format("2006-01-02 15:04:05"), strings.TrimRight(s, "\n"))
	}
}

func main() {
	if runGuard(os.Args[1:]) {
		return
	}
	debug.SetMemoryLimit(96 << 20) // мягкий предел памяти: сборщик мусора работает чаще, чем раздувается процесс
	minimized := false
	args := os.Args[1:]
	for i, a := range args {
		switch a {
		case "--minimized", "--hidden", "--no-window":
			minimized = true
		case "--service": // запуск при загрузке Windows, до входа пользователя: без окна и трея
			serviceMode, minimized = true, true
		case "--data", "--runtime": // службе работает под SYSTEM: папки пользователя ей передают явно
			if i+1 < len(args) {
				os.Setenv(map[string]string{"--data": "VPN_DATA_DIR", "--runtime": "VPN_RUNTIME_DIR"}[a], args[i+1])
			}
		}
	}
	if alreadyRunning() || elevate() {
		return
	}
	root, data, rt := dirs()
	if fi, err := os.Stat(filepath.Join(data, "server.log")); err == nil && fi.Size() > 2<<20 {
		_ = os.Rename(filepath.Join(data, "server.log"), filepath.Join(data, "server.old.log"))
	}
	logFile, _ = os.OpenFile(filepath.Join(data, "server.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	// аварийное завершение Go (паника в фоне, гонка за данными) пишется сюда: в программе без консоли его иначе не видно
	if cf, err := os.OpenFile(filepath.Join(data, "crash.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		fmt.Fprintf(cf, "\n=== запуск %s ===\n", time.Now().Format("2006-01-02 15:04:05"))
		_ = debug.SetCrashOutput(cf, debug.CrashOptions{})
	}
	log.SetOutput(io.MultiWriter(os.Stderr, writerFunc(func(p []byte) { logLine(string(p)) })))
	defer func() {
		if r := recover(); r != nil {
			logLine(fmt.Sprintf("PANIC: %v\n%s", r, debug.Stack()))
			panic(r)
		}
	}()
	adopted := adoptOldSettings(data)

	tok := make([]byte, 16)
	_, _ = rand.Read(tok)
	web, _ := fs.Sub(webFS, "web")
	server = &app.Server{Token: hex.EncodeToString(tok), Web: web, Port: port, Service: serviceMode}
	app.QuitApp = quit
	if !serviceMode { // у службы свои параметры Windows: программ пользователя её прокси не касается
		app.StartProxyGuard = launchGuard
	}
	backend = app.New(data, rt, root, func(name string, payload any) {
		if name == "log" {
			logLine(fmt.Sprint(payload))
		}
		server.Broadcast(name, payload)
	})
	server.B = backend
	ln, err := server.Listen()
	if err != nil {
		fatal("Порт 127.0.0.1:%d занят другой программой: %v", port, err)
	}
	backend.Init()
	logLine(fmt.Sprintf("UniConnect %s (Go). Настройки: %s, ядро: %s", app.Version, data, rt))
	if adopted != "" {
		backend.Log("Подхвачены настройки прежней версии из " + adopted + " (копия, оригинал не тронут).")
	}
	mux := http.NewServeMux()
	mux.Handle("/", server.Handler())
	mux.HandleFunc("/show", func(w http.ResponseWriter, r *http.Request) { showWindow(); w.WriteHeader(204) })
	// обычный запуск после входа в систему забирает работу у службы: она отключается и освобождает порт
	mux.HandleFunc("/handoff", func(w http.ResponseWriter, r *http.Request) {
		if !serviceMode || r.Method != http.MethodPost {
			w.WriteHeader(404)
			return
		}
		w.WriteHeader(204)
		go func() { time.Sleep(300 * time.Millisecond); quit() }()
	})
	go func() { _ = http.Serve(ln, mux) }()
	go backend.AutoStart()
	if serviceMode {
		logLine("Режим службы: VPN запущен при загрузке системы, окна нет. Откройте UniConnect, чтобы управлять им.")
		select {} // работаем, пока не придёт /handoff или система не выключится
	}
	runUI(fmt.Sprintf("http://127.0.0.1:%d/", port), data, minimized)
}

type writerFunc func([]byte)

func (f writerFunc) Write(p []byte) (int, error) { f(p); return len(p), nil }

// alreadyRunning — программа уже запущена: показываем её окно и выходим.
func alreadyRunning() bool {
	c := http.Client{Timeout: 1500 * time.Millisecond}
	res, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/ping", port))
	if err != nil {
		return false
	}
	pingBody, _ := io.ReadAll(io.LimitReader(res.Body, 64))
	res.Body.Close()
	if serviceMode { // служба уже запущена или работает обычный экземпляр: второй не нужен
		return true
	}
	if strings.Contains(string(pingBody), "service") {
		// на экране работает не окно, а служба запуска при загрузке: просим её отдать порт и запускаемся как обычно.
		// Если права администратора ещё не получены — сначала запросим их (перезапуск сам придёт сюда снова)
		if elevate() {
			return true
		}
		if r, err := c.Post(fmt.Sprintf("http://127.0.0.1:%d/handoff", port), "text/plain", nil); err == nil {
			r.Body.Close()
		}
		for i := 0; i < 80; i++ { // до 20 секунд, пока служба отключит VPN и освободит порт
			time.Sleep(250 * time.Millisecond)
			if r, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/ping", port)); err != nil {
				return false
			} else {
				r.Body.Close()
			}
		}
		fatal("Служба UniConnect не освободила порт. Перезагрузите компьютер или завершите UniConnect.exe в диспетчере задач.")
		return true
	}
	if r, err := c.Post(fmt.Sprintf("http://127.0.0.1:%d/show", port), "text/plain", nil); err == nil {
		r.Body.Close()
		if r.StatusCode == 204 {
			return true
		}
	}
	fatal("UniConnect (прежняя версия) уже запущен. Закройте его в трее и запустите эту версию снова.")
	return true
}

var quitOnce sync.Once

// quit — отключиться, вернуть системный прокси и брандмауэр, выйти.
func quit() {
	quitOnce.Do(func() {
		done := make(chan struct{})
		go func() { backend.Shutdown(); close(done) }()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
		}
		logLine("Выход.")
		os.Exit(0)
	})
}
