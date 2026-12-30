package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Собственный Zapret: сервисы открывает адаптивный модуль ядра UniConnect Core, без winws, .bat и чужих сборок. Он сам
// подбирает, как изменить первые пакеты соединения, запоминает удачное для каждой сети, а если готовые приёмы не помогли —
// составляет свои. Готовым берётся только подписанный драйвер WinDivert: без драйвера Windows менять пакеты не даёт.
//
// Пока работает основное ядро, модуль живёт в нём: так он знает и программы, и сайты, а правки применяются на ходу. Без VPN то
// же ядро запускается отдельным процессом с одним этим модулем. Отсюда ни то ни другое не трогает сам VPN.

const (
	engineOwn = "own"
	engineOld = "winws" // прежний движок: внешняя сборка zapret, если она лежит у пользователя
	ownSites  = "own-sites"
	ownApp    = "app-" // свои программы: чтобы не совпасть с сервисом из каталога ядра
	ownPort   = 28400
)

// zSolo — ядро, в котором нет ничего, кроме адаптивного модуля.
type zSolo struct {
	core   *Core
	port   int
	secret string
	data   string // конфиг, с которым оно работает
}

func zOwnEngine(cfg M) bool { return Str(cfg["engine"]) != engineOld }

// zOwnName — как называется сервис модуля для человека.
func zOwnName(cfg M, id string) string {
	if id == ownSites {
		return "Свои сайты"
	}
	for _, p := range zapretPresets {
		if p.id == id {
			return p.name
		}
	}
	for _, c := range objs(cfg["custom"]) {
		if ownApp+Str(c["id"]) == id {
			return Str(c["name"])
		}
	}
	return id
}

// zOwnSection — раздел adaptive для ядра; nil — открывать нечего. Telegram сюда не входит: его блокируют по адресам, и для
// него есть путь через WebSocket (tgws.go).
func zOwnSection(cfg M, driver, state string) M {
	services, define, probes := L{}, L{}, M{}
	skip := map[string]bool{}
	for _, d := range StrList(cfg["exclude"]) {
		skip[strings.TrimPrefix(d, "^")] = true
	}
	add := func(id, name string, domains, ips, exes, links []string) {
		var match []string
		for _, d := range domains {
			switch exact := strings.TrimPrefix(d, "^"); {
			case skip[exact]:
			case exact != d:
				match = append(match, "full:"+exact)
			default:
				match = append(match, d)
			}
		}
		match = append(match, ips...)
		if len(match)+len(exes) == 0 {
			return
		}
		if len(links) == 0 {
			for _, d := range domains {
				if len(links) < 3 && !strings.HasPrefix(d, "^") && !skip[d] && strings.Contains(d, ".") {
					links = append(links, "https://"+d+"/")
				}
			}
		}
		services = append(services, id)
		define = append(define, M{"id": id, "name": name, "match": ToL(match), "apps": ToL(exes)})
		if len(links) > 0 { // без ссылок проверять нечего: модуль берёт то, что помогло другим
			probes[id] = ToL(links)
		}
	}
	for _, a := range zActiveApps(cfg, zBundleLists{}) {
		switch {
		case a.key == "telegram":
		case a.preset:
			links := make([]string, len(a.probes))
			for i, u := range a.probes {
				if links[i] = u; strings.Count(u, "/") == 2 {
					links[i] += "/"
				}
			}
			add(a.key, a.name, a.domains, a.ips, a.exes, links)
		default:
			add(ownApp+a.key, a.name, a.domains, nil, a.exes, nil)
		}
	}
	past := zExcluded(cfg)
	ips := slices.DeleteFunc(StrList(cfg["ips"]), func(ip string) bool { return slices.Contains(past, ip) })
	add(ownSites, "Свои сайты", StrList(cfg["domains"]), ips, nil, nil)
	if len(services) == 0 {
		return nil
	}
	return M{"services": services, "define": define, "probes": probes, "driver": driver, "state": state}
}

// driverDir — папка с драйвером WinDivert; «» — его нет.
func (z *Zapret) driverDir() string {
	for _, dir := range z.b.core.binDirs() {
		d := filepath.Join(dir, "windivert")
		if exists(filepath.Join(d, "WinDivert.dll")) && exists(filepath.Join(d, "WinDivert64.sys")) {
			return d
		}
	}
	return ""
}

func (z *Zapret) ownFolder() string { return filepath.Join(z.b.DataDir, "zapret") }

// ownReady — почему собственный модуль сейчас не запустить; nil — можно.
func (z *Zapret) ownReady() error {
	c := z.b.core
	switch {
	case !isWindows:
		return errors.New("Zapret меняет пакеты через драйвер WinDivert, поэтому работает только в Windows.")
	case nativeArch() != "amd64":
		return fmt.Errorf("Zapret не поддерживает эту архитектуру Windows (%s): драйвер WinDivert есть только для 64-битных процессоров Intel и AMD.", nativeArch())
	case !isAdmin():
		return errors.New("Zapret нужны права администратора: запустите UniConnect.exe от имени администратора.")
	case !c.Installed():
		return errNoCore
	case !c.Has("adaptive"):
		return errors.New("В выбранном ядре нет адаптивного модуля. Выберите Core Lite Adaptive или Core Full: «Настройки → Ядро».")
	case z.driverDir() == "":
		return errors.New("Нет драйвера WinDivert (папка bin\\windivert рядом с программой). Обычно его удаляет антивирус: добавьте папку UniConnect в исключения и переустановите программу.")
	}
	return nil
}

func (z *Zapret) section(cfg M) M {
	return zOwnSection(cfg, z.driverDir(), filepath.Join(z.ownFolder(), "adaptive.json"))
}

// forCore — раздел adaptive для основного ядра; nil — сейчас модуль ему не нужен.
func (z *Zapret) forCore() M {
	cfg := z.cfg()
	if !Truthy(cfg["enabled"]) || !zOwnEngine(cfg) || z.sleeping() || z.ownReady() != nil {
		return nil
	}
	return z.section(cfg)
}

func (z *Zapret) sleeping() bool { z.mu.Lock(); defer z.mu.Unlock(); return z.asleep }

// inCore — модуль работает внутри основного ядра.
func (b *Backend) ownInCore() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.live != nil && b.live.adaptive
}

// soloConfig — конфиг отдельного ядра: серверов и туннеля в нём нет.
func soloConfig(section M, port int, secret string) string {
	b, _ := json.MarshalIndent(M{"version": 3, "log": M{"level": "info"}, "default": "direct", "adaptive": section,
		"experimental": M{"clash_api": M{"external_controller": fmt.Sprintf("127.0.0.1:%d", port), "secret": secret}}}, "", "  ")
	return string(b)
}

// ensureSolo — отдельное ядро работает с этими настройками.
func (z *Zapret) ensureSolo(section M) error {
	z.mu.Lock()
	s := z.solo
	z.mu.Unlock()
	file := filepath.Join(z.ownFolder(), "solo.json")
	if s != nil && s.core.Running() && s.core.Bin() == z.b.core.Bin() {
		data := soloConfig(section, s.port, s.secret)
		if data == s.data {
			return nil
		}
		if err := os.WriteFile(file, []byte(data), 0o600); err != nil {
			return err
		}
		if err := s.core.Reload(file, false); err == nil {
			s.data = data
			return nil
		}
	}
	z.stopSolo()
	if err := z.killStray(); err != nil {
		return err
	}
	if err := os.MkdirAll(z.ownFolder(), 0o755); err != nil {
		return err
	}
	port, err := freePort(ownPort, z.b.ownPorts())
	if err != nil {
		return err
	}
	s = &zSolo{port: port, secret: uid() + uid()}
	s.core = &Core{Dir: z.ownFolder(), RootDir: z.b.core.RootDir, want: z.b.core.Profile(), OnLog: z.pushTail}
	s.core.OnExit = func(code int, tail []string) {
		z.b.Log(fmt.Sprintf("Zapret: ядро неожиданно остановилось (код %d), запускаю снова.", code))
		z.set(M{"running": false, "ready": false, "pid": nil})
	}
	s.data = soloConfig(section, s.port, s.secret)
	if err := os.WriteFile(file, []byte(s.data), 0o600); err != nil {
		return err
	}
	if err := s.core.Start(file, s.port); err != nil {
		s.core.Stop()
		return err
	}
	z.mu.Lock()
	z.solo = s
	z.mu.Unlock()
	return nil
}

func (z *Zapret) hasSolo() bool { z.mu.Lock(); defer z.mu.Unlock(); return z.solo != nil }

func (z *Zapret) stopSolo() bool {
	z.mu.Lock()
	s := z.solo
	z.solo = nil
	z.mu.Unlock()
	if s == nil {
		return false
	}
	s.core.Stop()
	return true
}

// ownAsk — запрос к модулю, где бы он сейчас ни работал.
func (z *Zapret) ownAsk(method, path string, body any, limit time.Duration) (M, error) {
	port, secret := 0, ""
	if z.b.ownInCore() {
		z.b.mu.Lock()
		port, secret = Int(z.b.apiInfo["apiPort"]), Str(z.b.apiInfo["secret"])
		z.b.mu.Unlock()
	} else {
		z.mu.Lock()
		if z.solo != nil {
			port, secret = z.solo.port, z.solo.secret
		}
		z.mu.Unlock()
	}
	if port == 0 {
		return nil, errors.New("Zapret сейчас не работает: включите его.")
	}
	var data io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		data = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, fmt.Sprintf("http://127.0.0.1:%d/uniconnect/adaptive%s", port, path), data)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+secret)
	res, err := (&http.Client{Timeout: limit, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}}).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var out M
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&out); err != nil {
		return nil, err
	}
	if res.StatusCode >= 300 {
		return nil, errors.New(ownWhy(OrS(Str(out["message"]), Str(out["error"]))))
	}
	return out, nil
}

// ownWhy — слова модуля по-русски.
func ownWhy(s string) string {
	for _, x := range [][2]string{
		{"the rights of an administrator", "Zapret нужны права администратора."},
		{"is not the one from WinDivert", "Файлы драйвера WinDivert изменены или повреждены: модуль загружает только файлы автора. Переустановите программу."},
		{"the driver is not here", "Нет драйвера WinDivert. Обычно его удаляет антивирус: добавьте папку UniConnect в исключения и переустановите программу."},
		{"the driver does not start", "Драйвер WinDivert не запустился. Частые причины: его блокирует антивирус или работает другой обход (GoodbyeDPI, другой Zapret)."},
		{"it is switched off", "Zapret выключил себя сам: пока он работал, сайты напрямую не открывались, а без него открываются. Значит, драйвер WinDivert на этом компьютере теряет пакеты. Обычные причины: антивирус, другой обход или фильтр сетевой карты. Чтобы попробовать ещё раз, выключите Zapret и включите снова."},
		{"there is no internet, the module waits", "Нет интернета: Zapret подождёт и включится сам."},
		{"packets are not caught any more", "Драйвер WinDivert перестал отвечать, поэтому Zapret выключен, а соединения идут без изменений."},
		{"the search is running already", "Подбор уже идёт."},
		{"is not among the services", "Этот сервис сейчас не включён."},
		{"the module does not work now", "Zapret сейчас не работает: включите его."},
	} {
		if strings.Contains(s, x[0]) {
			return x[1]
		}
	}
	return OrS(s, "модуль не ответил")
}

// tickOwn — раз в пять секунд: модуль работает там, где должен, и окно знает, что с сервисами. active — запущена выбранная
// программа, onlyApps — выбраны одни программы, без сайтов.
func (z *Zapret) tickOwn(cfg M, active, onlyApps bool) {
	z.mu.Lock()
	was := z.asleep
	switch {
	case !Truthy(cfg["watch"]) || !onlyApps:
		z.asleep, z.idle = false, time.Time{}
	case active:
		z.asleep, z.idle = false, time.Time{}
	case z.idle.IsZero() && !z.asleep:
		z.idle = time.Now()
		z.asleep = z.solo == nil && z.own == nil // ещё ничего не запускалось: ждём программу
	case time.Since(z.idle) > zIdle:
		z.asleep = true
	}
	asleep, recent := z.asleep, time.Since(z.applied) < 15*time.Second
	z.mu.Unlock()
	on := z.b.statusState() == "on"
	if was != asleep {
		if asleep && z.stopSolo() || asleep && z.b.ownInCore() {
			z.b.Log("Zapret: выбранные программы закрыты, модуль отключён.")
		} else if !asleep {
			z.b.Log("Zapret: запущена выбранная программа, включаю модуль.")
		}
	}
	apply := func() { // основное ядро получает или теряет модуль на ходу
		if on && !recent {
			z.mu.Lock()
			z.applied = time.Now()
			z.mu.Unlock()
			z.b.scheduleReconnect(300*time.Millisecond, "")
		}
	}
	if asleep {
		if z.b.ownInCore() {
			apply()
		}
		z.setOwn(nil)
		z.set(M{"running": false, "starting": false, "ready": false, "pid": nil, "error": nil})
		return
	}
	fail := func(err error) {
		z.mu.Lock()
		same := z.status["error"] == err.Error()
		z.failed = time.Now()
		z.mu.Unlock()
		z.setOwn(nil)
		z.set(M{"running": false, "starting": false, "ready": false, "pid": nil, "error": err.Error()})
		if !same {
			z.b.Log("Zapret: " + strings.SplitN(err.Error(), "\n", 2)[0])
		}
	}
	if err := z.ownReady(); err != nil {
		fail(err)
		return
	}
	section := z.section(cfg)
	if section == nil {
		z.stopSolo()
		z.setOwn(nil)
		z.set(M{"running": false, "starting": false, "ready": false, "pid": nil, "error": nil})
		return
	}
	switch {
	case z.b.ownInCore():
		z.stopSolo()
	case z.b.core.Running() && on: // ядро уже работает, но без модуля
		z.stopSolo()
		apply()
		return
	case z.b.core.Running() || z.b.statusState() == "connecting":
		return // подключение подхватит модуль само
	default:
		z.mu.Lock()
		wait := !z.failed.IsZero() && time.Since(z.failed) < time.Minute
		fresh := z.solo == nil
		z.mu.Unlock()
		if wait {
			return
		}
		if fresh {
			z.set(M{"starting": true, "error": nil})
		}
		if err := z.ensureSolo(section); err != nil {
			fail(err)
			return
		}
	}
	z.poll(cfg)
}

// poll — спросить модуль, как дела у сервисов.
func (z *Zapret) poll(cfg M) {
	answer, err := z.ownAsk("GET", "", nil, 3*time.Second)
	if err != nil {
		return // ядро как раз перезапускается: спросим в следующий раз
	}
	z.setOwn(answer)
	searching := false
	for _, s := range objs(answer["services"]) {
		searching = searching || Truthy(s["searching"])
	}
	z.mu.Lock()
	since, pid := z.status["since"], any(nil)
	if z.solo != nil {
		if cmd := z.solo.core.cmdPID(); cmd > 0 {
			pid = cmd
		}
	}
	if !Truthy(z.status["running"]) {
		since = time.Now().UnixMilli()
	}
	again := searching && !z.asking
	z.asking = z.asking || again
	if Truthy(answer["on"]) {
		z.failed = time.Time{}
	}
	z.mu.Unlock()
	if Truthy(answer["on"]) {
		z.set(M{"running": true, "starting": false, "ready": true, "pid": pid, "since": since, "error": nil, "strategy": nil})
	} else {
		z.set(M{"running": false, "starting": false, "ready": false, "pid": pid, "error": ownWhy(Str(answer["problem"]))})
	}
	if again { // идёт подбор: показываем его живьём
		time.AfterFunc(time.Second, func() {
			z.mu.Lock()
			z.asking = false
			z.mu.Unlock()
			z.b.safe(func() {
				if now := z.cfg(); Truthy(now["enabled"]) && zOwnEngine(now) && !z.sleeping() {
					z.poll(now)
				}
			})
		})
	}
}

var ownParts = map[string]string{"web": "сайт", "quic": "QUIC", "voice": "голос"}

// ownLine — итог подбора одной строкой: для журнала.
func ownLine(p M) string {
	name, open, of := Str(p["name"]), Int(p["open"]), Int(p["of"])
	switch Str(p["state"]) {
	case "free":
		return "открывается и без изменений"
	case "found":
		made := ""
		if Truthy(p["new"]) {
			made = ", приём составлен сейчас"
		}
		return fmt.Sprintf("«%s», открывается %d из %d%s", name, open, of, made)
	case "partial":
		return fmt.Sprintf("«%s», открывается %d из %d (без него %d)", name, open, of, Int(p["before"]))
	case "nothing":
		return "ни один приём не помог: возможно, сервис закрыт по адресам"
	case "offline":
		return "нет интернета, подбор отложен"
	case "set":
		return "«" + name + "», проверить нечем"
	case "ready":
		return "ничего не меняю, пока соединения проходят"
	}
	return ""
}

// setOwn запоминает ответ модуля; о новых итогах подбора пишет в журнал.
func (z *Zapret) setOwn(answer M) {
	z.mu.Lock()
	old := z.own
	z.own = answer
	z.mu.Unlock()
	if jsonStr(old) == jsonStr(answer) {
		return
	}
	z.b.pushZapret()
	if answer == nil {
		return
	}
	cfg := z.cfg()
	before := map[string]string{}
	line := func(s M) string {
		var parts []string
		for _, id := range []string{"web", "quic", "voice"} {
			if p := Obj(Path(s, "parts", id)); p != nil && !(id == "voice" && Str(p["state"]) == "set") {
				if l := ownLine(p); l != "" {
					parts = append(parts, ownParts[id]+": "+l)
				}
			}
		}
		return strings.Join(parts, "; ")
	}
	for _, s := range objs(old["services"]) {
		before[Str(s["service"])] = line(s)
	}
	for _, s := range objs(answer["services"]) {
		id := Str(s["service"])
		if l := line(s); l != "" && l != before[id] && !Truthy(s["searching"]) {
			z.b.Log(fmt.Sprintf("Zapret: %s — %s.", zOwnName(cfg, id), l))
		}
	}
}

// под mu Backend: состояние модуля для окна.
func (z *Zapret) ownPublic(cfg M) M {
	z.mu.Lock()
	own := CopyM(z.own)
	asleep := z.asleep
	z.mu.Unlock()
	services, made := L{}, L{}
	for _, s := range objs(own["services"]) {
		s["name"] = zOwnName(cfg, Str(s["service"]))
		for _, c := range objs(cfg["custom"]) { // по имени файла окно узнаёт, из какой это группы
			if ownApp+Str(c["id"]) == Str(s["service"]) {
				s["exe"] = c["exe"]
			}
		}
		services = append(services, s)
	}
	for _, o := range objs(own["own"]) {
		o["forName"] = zOwnName(cfg, Str(o["for"]))
		made = append(made, o)
	}
	return M{"on": Truthy(own["on"]), "asleep": asleep, "services": services, "made": made}
}

// OwnPick — «Подобрать заново»: service пустой — для всех включённых сервисов.
func (z *Zapret) OwnPick(service string) error {
	z.mu.Lock()
	own := z.own
	z.mu.Unlock()
	var list []string
	for _, s := range objs(own["services"]) {
		if id := Str(s["service"]); service == "" || service == id {
			list = append(list, id)
		}
	}
	if len(list) == 0 {
		return errors.New("Zapret сейчас не работает: включите его.")
	}
	cfg := z.cfg()
	time.AfterFunc(300*time.Millisecond, func() { z.b.safe(func() { z.poll(cfg) }) })
	var errs []error
	for _, id := range list {
		if _, err := z.ownAsk("POST", "/"+url.PathEscape(id), nil, 6*time.Minute); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", zOwnName(cfg, id), err))
		}
	}
	z.poll(cfg)
	return errors.Join(errs...)
}

// OwnChange — переименовать, выключить или включить приём, который составил модуль.
func (z *Zapret) OwnChange(id string, patch M) error {
	body := M{}
	if v, ok := patch["tag"]; ok {
		body["tag"] = strings.TrimSpace(Str(v))
	}
	if v, ok := patch["off"]; ok {
		body["off"] = Truthy(v)
	}
	out, err := z.ownAsk("PATCH", "/own/"+url.PathEscape(id), body, 10*time.Second)
	if err == nil {
		z.setOwn(out)
	}
	return err
}

func (z *Zapret) OwnDrop(id string) error {
	out, err := z.ownAsk("DELETE", "/own/"+url.PathEscape(id), nil, 10*time.Second)
	if err == nil {
		z.setOwn(out)
	}
	return err
}
