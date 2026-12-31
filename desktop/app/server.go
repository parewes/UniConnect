package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Server — HTTP для окна: тот же протокол, что у app/server.js (POST /api, SSE /events, файлы окна).
type Server struct {
	B          *Backend
	Token      string
	Web        fs.FS // папка renderer
	Port       int
	OnQuit     func()
	OnEvent    func(name string, payload any) // трей
	OnIcons    func(changed bool)             // значок окна и трея поменялся
	OnTitleBar func(M)                        // цвет заголовка окна
	Service    bool                           // запущен как служба (без окна, до входа пользователя)

	mu      sync.Mutex
	clients map[chan []byte]bool
}

func (s *Server) Broadcast(name string, payload any) {
	data, err := json.Marshal(M{"name": name, "payload": payload})
	if err != nil {
		return
	}
	msg := append(append([]byte("data: "), data...), '\n', '\n')
	s.mu.Lock()
	for c := range s.clients {
		select {
		case c <- msg:
		default: // окно не успевает читать — пропускаем событие, следующее состояние всё равно придёт
		}
	}
	s.mu.Unlock()
	if s.OnEvent != nil {
		s.OnEvent(name, payload)
	}
}

var mimeTypes = map[string]string{".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8",
	".png": "image/png", ".svg": "image/svg+xml", ".json": "application/json", ".ico": "image/x-icon", ".woff2": "font/woff2", ".webp": "image/webp", ".gif": "image/gif", ".jpg": "image/jpeg", ".ttf": "font/ttf", ".otf": "font/otf", ".woff": "font/woff"}

type apiFn func(a L) (any, error)

func arg(a L, i int) any {
	if i < len(a) {
		return a[i]
	}
	return nil
}
func sarg(a L, i int) string { return Str(arg(a, i)) }
func marg(a L, i int) M      { return Or(Obj(arg(a, i)), M{}).(M) }
func ok(v any) (any, error)  { return v, nil }

func (s *Server) api() map[string]apiFn {
	b := s.B
	return map[string]apiFn{
		"getState": func(L) (any, error) { return b.PublicState(), nil },
		"getLogs":  func(L) (any, error) { return b.Logs(), nil },
		"toggle":   func(L) (any, error) { return nil, b.Toggle() },
		"connect": func(L) (any, error) {
			b.Log("Подключаюсь: команда из окна.")
			b.renewNext.Store(b.statusState() == "on") // VPN уже работает: человек хочет соединиться с сервером заново
			if b.wake() {
				b.setMainOff(false)
			}
			return nil, b.Connect()
		},
		"disconnect":              func(L) (any, error) { b.Disconnect(); return nil, nil },
		"addLinks":                func(a L) (any, error) { return b.AddLinks(sarg(a, 0)) },
		"addSubscription":         func(a L) (any, error) { return b.AddSubscription(sarg(a, 0), sarg(a, 1)) },
		"refreshSubscription":     func(a L) (any, error) { return b.RefreshSubscription(sarg(a, 0)) },
		"refreshAllSubscriptions": func(L) (any, error) { return b.RefreshAllSubscriptions(), nil },
		"removeSubscription":      func(a L) (any, error) { b.RemoveSubscription(sarg(a, 0)); return nil, nil },
		"saveAutoGroup":           func(a L) (any, error) { return b.SaveAutoGroup(Obj(arg(a, 0))) },
		"removeServer":            func(a L) (any, error) { return nil, b.RemoveServer(sarg(a, 0)) },
		"selectServer":            func(a L) (any, error) { return nil, b.SelectServer(sarg(a, 0)) },
		"pingAll":                 func(a L) (any, error) { return b.PingServers("all", Obj(arg(a, 0))) },
		"pingCancel":              func(L) (any, error) { b.CancelPing(); return nil, nil },
		"qualityClear":            func(L) (any, error) { b.QualityClear(); return nil, nil },
		"pingSubscription":        func(a L) (any, error) { return b.PingServers(sarg(a, 0), Obj(arg(a, 1))) },
		"setSettings":             func(a L) (any, error) { return nil, b.SetSettings(marg(a, 0)) },
		"providerRulesAdd":        func(a L) (any, error) { return b.AddProviderRules(Obj(arg(a, 0))) },
		"providerRulesSet":        func(a L) (any, error) { return nil, b.SetProviderRules(sarg(a, 0), Obj(arg(a, 1))) },
		"providerRulesGet":        func(a L) (any, error) { return b.ProviderRulesContent(sarg(a, 0)) },
		"providerRulesRemove":     func(a L) (any, error) { return nil, b.RemoveProviderRules(sarg(a, 0)) },
		"providerRulesRefresh":    func(a L) (any, error) { return b.RefreshProviderRules(sarg(a, 0)) },
		"importRouting":           func(a L) (any, error) { return b.ImportRouting(sarg(a, 0)) },
		"updateProfile":           func(a L) (any, error) { b.UpdateProfile(marg(a, 0)); return nil, nil },
		"setSetExtras":            func(a L) (any, error) { return b.SetSetExtras(sarg(a, 0), Obj(arg(a, 1))) },
		"setApps":                 func(a L) (any, error) { b.SetApps(Arr(arg(a, 0))); return nil, nil },
		"scanApps":                func(L) (any, error) { return b.ScanApps(), nil },
		"coreStatus":              func(L) (any, error) { return b.CoreStatus(), nil },
		"coreProfiles":            func(L) (any, error) { return b.CoreProfiles() },
		"setCoreProfile":          func(a L) (any, error) { return b.SetCoreProfile(sarg(a, 0)) },
		"measure":                 func(a L) (any, error) { return b.Measure(sarg(a, 0), sarg(a, 1)) },
		"installCore":             func(a L) (any, error) { return b.InstallCore(sarg(a, 0)) },
		"setVia":                  func(a L) (any, error) { return nil, b.SetVia(sarg(a, 0), sarg(a, 1)) },
		"updateGeo":               func(L) (any, error) { return b.UpdateGeo() },
		"checkConnection":         func(L) (any, error) { return b.CheckConnection() },
		"setWarp":                 func(a L) (any, error) { return b.SetWarp(arg(a, 0), arg(a, 1)) },
		"autoConnect": func(a L) (any, error) {
			b.Log("Подключаюсь: автовыбор сервера из окна.")
			return b.AutoConnect(marg(a, 0))
		},
		"panelWatch":          func(L) (any, error) { return b.PanelWatch(), nil },
		"panelConnections":    func(L) (any, error) { return b.PanelConnections(), nil },
		"panelRules":          func(L) (any, error) { return b.PanelRules(), nil },
		"telegramLink":        func(a L) (any, error) { return b.TelegramLink(sarg(a, 0)), nil },
		"exitInfo":            func(a L) (any, error) { return b.ExitInfo(sarg(a, 0)), nil },
		"telegramProxyLink":   func(a L) (any, error) { return b.TelegramProxyLink(sarg(a, 0)), nil },
		"removeTelegramProxy": func(a L) (any, error) { b.RemoveTelegramProxy(sarg(a, 0)); return nil, nil },
		"browserFingerprint":  func(L) (any, error) { b.ResetFingerprint(); return b.BrowserFingerprint(), nil },
		"applyProfilePreset":  func(a L) (any, error) { return b.ApplyProfilePreset(sarg(a, 0)) },
		"saveProfileAs":       func(a L) (any, error) { return b.SaveProfileAs(sarg(a, 0)) },
		"loadProfile":         func(a L) (any, error) { return b.LoadProfile(sarg(a, 0)) },
		"deleteProfile":       func(a L) (any, error) { b.DeleteProfile(sarg(a, 0)); return nil, nil },
		"exportSettings":      func(a L) (any, error) { return b.ExportSettings(marg(a, 0)), nil },
		"importSettings":      func(a L) (any, error) { return b.ImportSettings(arg(a, 0), marg(a, 1)) },
		"saveTextFile":        func(a L) (any, error) { return b.SaveTextFile(marg(a, 0)) },
		"setTitleBar":         func(a L) (any, error) { b.SetTitleBar(marg(a, 0), s.OnTitleBar); return nil, nil },
		"setMain":             func(a L) (any, error) { return nil, b.SetMain(Truthy(arg(a, 0))) },
		"grantTun":            func(L) (any, error) { return b.GrantTun() },
		"killSwitchRelease":   func(L) (any, error) { b.KillSwitchRelease(); return nil, nil },
		"resetAll":            func(a L) (any, error) { return b.ResetAll(marg(a, 0)), nil },
		"checkUpdate":         func(L) (any, error) { return b.CheckUpdate() },
		"downloadUpdate":      func(L) (any, error) { _, err := b.downloadUpdate(); return b.updatePublic(), err },
		"openReleases": func(L) (any, error) {
			openPath("https://github.com/parewes/UniConnect/releases/latest")
			return nil, nil
		},
		"openDataFolder":    func(L) (any, error) { b.OpenDataFolder(); return nil, nil },
		"openLicenses":      func(L) (any, error) { return nil, b.OpenLicenses() },
		"setAppIcon":        func(a L) (any, error) { return nil, b.SetAppIcon(marg(a, 0), s.OnIcons) },
		"saveAsset":         func(a L) (any, error) { return b.SaveAsset(sarg(a, 0), sarg(a, 1), sarg(a, 2)) },
		"removeAsset":       func(a L) (any, error) { b.RemoveAsset(sarg(a, 0), sarg(a, 1)); return nil, nil },
		"appIcons":          func(a L) (any, error) { return b.AppIcons(Arr(arg(a, 0))), nil },
		"scanInstalledApps": func(a L) (any, error) { return b.ScanInstalledApps(Truthy(arg(a, 0))) },
		"pickFiles":         func(a L) (any, error) { return pickFiles(marg(a, 0)) },
		// этап 0b
		"installUpdate":   func(L) (any, error) { return b.InstallUpdate() },
		"registerWarp":    func(a L) (any, error) { return b.RegisterWarp(sarg(a, 0)) },
		"updateWarp":      func(a L) (any, error) { return nil, b.UpdateWarp(sarg(a, 0), sarg(a, 1)) },
		"diagnose":        func(L) (any, error) { return b.Diagnose() },
		"webPanel":        func(a L) (any, error) { return b.WebPanel(sarg(a, 0)) },
		"updateWebPanel":  func(a L) (any, error) { return b.UpdateWebPanel(sarg(a, 0)) },
		"openExternal":    func(a L) (any, error) { return nil, b.OpenExternal(sarg(a, 0)) },
		"closeConnection": func(a L) (any, error) { return nil, b.CloseConnection(sarg(a, 0)) },
		"unblockInfo":     func(a L) (any, error) { return b.UnblockInfo(), nil },
		"setHomeCountry":  func(a L) (any, error) { return b.SetHomeCountry(sarg(a, 0)) },
		"homeCountries":   func(a L) (any, error) { return anyM(HomeCountries), nil },
		"setUnblock":      func(a L) (any, error) { return b.SetUnblock(sarg(a, 0), marg(a, 1)) },
		"unblockTest":     func(a L) (any, error) { return b.UnblockTest(sarg(a, 0), marg(a, 1)) },
		"setZapret":       func(a L) (any, error) { return nil, b.SetZapret(marg(a, 0)) },
		"zapretToggle":    func(a L) (any, error) { return nil, b.ZapretToggle(arg(a, 0)) },
		"zapretAutoPick":  func(L) (any, error) { return b.ZapretAutoPick() },
		"zapretCancel": func(L) (any, error) {
			b.zapret.mu.Lock()
			b.zapret.cancel = true
			b.zapret.mu.Unlock()
			return nil, nil
		},
		"zapretOwnPick":   func(a L) (any, error) { return nil, b.zapret.OwnPick(sarg(a, 0)) },
		"zapretOwnChange": func(a L) (any, error) { return nil, b.zapret.OwnChange(sarg(a, 0), marg(a, 1)) },
		"zapretOwnDrop":   func(a L) (any, error) { return nil, b.zapret.OwnDrop(sarg(a, 0)) },
		"zapretApps":      func(a L) (any, error) { return nil, b.ZapretApps(StrList(arg(a, 0)), Truthy(arg(a, 1))) },
		"zapretFiles":     func(a L) (any, error) { return b.ZapretFiles(StrList(arg(a, 0))) },
		"zapretUpdate":    func(L) (any, error) { return b.ZapretUpdate() },
		"appGroups":       func(a L) (any, error) { return b.AppGroups(sarg(a, 0)), nil },
		"appAssign":       func(a L) (any, error) { return b.AssignApp(sarg(a, 0), sarg(a, 1)) },
		"appFiles":        func(a L) (any, error) { return b.AddFiles(StrList(arg(a, 0)), sarg(a, 1)) },
		"appMove":         func(a L) (any, error) { return b.MoveApps(StrList(arg(a, 0)), sarg(a, 1)) },
		"appClear":        func(L) (any, error) { return nil, b.ClearApps() },
		"appRescan":       func(L) (any, error) { b.rescanApps(); return nil, nil },
		"setCreate":       func(a L) (any, error) { return b.CreateSet(marg(a, 0)) },
		"setRemove":       func(a L) (any, error) { return nil, b.RemoveSet(sarg(a, 0)) },
		"geoList":         func(L) (any, error) { return b.core.GeoList(), nil },
		"routeWhy":        func(a L) (any, error) { return b.Explain(marg(a, 0)) },
		"logReport":       func(L) (any, error) { return b.LogReport(), nil },
		"zapretCommand":   func(L) (any, error) { return b.zapret.Describe() },
		"zapretOthers":    func(L) (any, error) { return ToL(otherZapret(b.core.RootDir)), nil },
		"zapretStopOthers": func(L) (any, error) {
			if !isAdmin() {
				return nil, errors.New("Нужны права администратора: закройте UniConnect и запустите его заново.")
			}
			err := stopOtherZapret(b.core.RootDir)
			if err == nil {
				b.Log("Сторонний обход блокировок выключен: его служба больше не запускается сама.")
				b.zapret.SyncWatch() // теперь наш модуль может занять драйвер
			}
			return ToL(otherZapret(b.core.RootDir)), err
		},
	}
}

func (s *Server) send(w http.ResponseWriter, code int, body []byte, ctype string) {
	w.Header().Set("content-type", ctype)
	w.Header().Set("cache-control", "no-store")
	w.Header().Set("x-content-type-options", "nosniff")
	w.WriteHeader(code)
	_, _ = w.Write(body)
}

func (s *Server) Handler() http.Handler {
	api := s.api()
	s.clients = map[chan []byte]bool{}
	host := fmt.Sprintf("127.0.0.1:%d", s.Port)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host && r.Host != fmt.Sprintf("localhost:%d", s.Port) { // защита от DNS rebinding
			s.send(w, 403, []byte("forbidden"), "text/plain")
			return
		}
		switch {
		case r.Method == "GET" && r.URL.Path == "/ping":
			if s.Service { // экземпляр без окна, запущенный при загрузке Windows: обычный запуск заберёт у него работу
				s.send(w, 200, []byte("vpn-client-service"), "text/plain")
				return
			}
			s.send(w, 200, []byte("vpn-client"), "text/plain")
		case r.Method == "GET" && r.URL.Path == "/events":
			if r.URL.Query().Get("t") != s.Token {
				s.send(w, 403, []byte("forbidden"), "text/plain")
				return
			}
			fl, _ := w.(http.Flusher)
			w.Header().Set("content-type", "text/event-stream")
			w.Header().Set("cache-control", "no-cache")
			w.WriteHeader(200)
			ch := make(chan []byte, 256)
			s.mu.Lock()
			s.clients[ch] = true
			s.mu.Unlock()
			defer func() { s.mu.Lock(); delete(s.clients, ch); s.mu.Unlock() }()
			first, _ := json.Marshal(M{"name": "state", "payload": s.B.PublicState()})
			fmt.Fprintf(w, "retry: 1500\n\ndata: %s\n\n", first)
			if fl != nil {
				fl.Flush()
			}
			beat := time.NewTicker(15 * time.Second)
			defer beat.Stop()
			for {
				select {
				case <-r.Context().Done():
					return
				case m := <-ch:
					_, _ = w.Write(m)
				case <-beat.C:
					_, _ = io.WriteString(w, ": ping\n\n")
				}
				if fl != nil {
					fl.Flush()
				}
			}
		case r.Method == "POST" && r.URL.Path == "/api":
			if o := r.Header.Get("origin"); (o != "" && o != "http://"+r.Host) || r.Header.Get("x-token") != s.Token {
				s.send(w, 403, []byte("forbidden"), "text/plain")
				return
			}
			var req struct {
				Method string `json:"method"`
				Args   L      `json:"args"`
			}
			var out M
			if err := json.NewDecoder(io.LimitReader(r.Body, 64<<20)).Decode(&req); err != nil {
				out = M{"error": err.Error()}
			} else if fn := api[req.Method]; fn == nil {
				out = M{"error": "Неизвестный метод: " + req.Method}
			} else if v, err := safeCall(fn, req.Args); err != nil {
				out = M{"error": err.Error()}
			} else {
				out = M{"ok": v}
			}
			data, err := json.Marshal(out)
			if err != nil {
				data, _ = json.Marshal(M{"error": err.Error()})
			}
			s.send(w, 200, data, "application/json; charset=utf-8")
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/user-assets/"):
			// свои картинки пользователя: фон, кнопка, значки (только имя файла, без папок)
			name := path.Base(r.URL.Path)
			body, err := os.ReadFile(filepath.Join(s.B.AssetDir(), name))
			if err != nil || strings.ContainsAny(name, `/\`) || name == ".." {
				s.send(w, 404, []byte("not found"), "text/plain")
				return
			}
			ct := mimeTypes[path.Ext(name)]
			if ct == "" {
				ct = mime.TypeByExtension(path.Ext(name))
			}
			w.Header().Set("cache-control", "max-age=31536000, immutable") // имя меняется вместе с содержимым
			w.Header().Set("content-type", ct)
			_, _ = w.Write(body)
		case r.Method == "GET":
			rel := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
			if rel == "" {
				rel = "index.html"
			}
			if rel == "favicon.ico" || rel == "icon.png" {
				rel = "assets/icon.png"
			} else if rel == "logo.png" {
				rel = "assets/logo.png"
			}
			body, err := fs.ReadFile(s.Web, rel)
			if err != nil {
				s.send(w, 404, []byte("not found"), "text/plain")
				return
			}
			if rel == "index.html" || rel == "web.html" {
				body = []byte(strings.ReplaceAll(string(body), "__TOKEN__", s.Token))
			}
			ct := mimeTypes[path.Ext(rel)] // реестр Windows иногда отдаёт для .js text/plain — свой список надёжнее
			if ct == "" {
				ct = mime.TypeByExtension(path.Ext(rel))
			}
			if ct == "" {
				ct = "application/octet-stream"
			}
			s.send(w, 200, body, ct)
		default:
			s.send(w, 405, []byte("method not allowed"), "text/plain")
		}
	})
}

// safeCall — паника в обработчике превращается в ошибку для окна, программа не падает.
func safeCall(fn apiFn, a L) (v any, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("внутренняя ошибка: %v", r)
		}
	}()
	return fn(a)
}

// Listen — порт окна; занят — значит программа уже запущена.
func (s *Server) Listen() (net.Listener, error) {
	return net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", s.Port))
}
