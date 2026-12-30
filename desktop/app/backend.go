package app

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

const Version = "2.1.0"

var defaultPing = M{"method": "uni", "display": "both", "url": "http://cp.cloudflare.com/generate_204", "timeout": 4000, "attempts": 2, "exact": true}

func defaultSettings() M {
	return M{
		"mode": "rules", "coreProfile": coreAdaptive, "remoteDns": false, "tun": true, "systemProxy": true, "autoConnect": false, "ipType": "auto",
		"subs":      M{"autoUpdate": true, "intervalMin": 120, "onStart": true, "pingOnStart": false, "notify": false, "expiryNotify": true, "expiryDays": 3},
		"onboarded": false, "geoUpdateDays": 7, "remoteDirect": false, "launcherDirect": false, "antiCheatDirect": false, "defaultsV": 4, "blockQuic": true, "gameMode": true, "toasts": "all", "serviceSets": M{}, "setExtras": M{}, "sendHwid": true, "tlsFingerprint": "auto",
		"logLevel": "warning", "sniffQuic": false, "socksPort": 10808, "httpPort": 10809, "userAgent": "auto", "lan": false,
		"autoHealth": true, "accessLog": false, "bypassMesh": true, "checkUpdates": true,
		"autostart": false, "bootStart": false, "lang": "system", "appIcon": "classic", "ownIcons": L{}, "uiMode": "advanced", "mainOff": false, "routesKeep": true, "warmCore": true, "tunnelV": 2, "routesOff": L{}, "autoProto": false, "autoProtoMode": "together", "autoPick": false, "smartSwitch": true, "svc": M{"server": ""}, "killSwitch": false, "sealed": true, "updates": M{"auto": true, "autoInstall": false}, "webPanel": "uniconnect",
		"trayOnClose": true, "trayOnMinimize": false,
		"auto": M{"mode": "selected", "ids": L{}, "failover": false}, "warp": M{"on": false, "mode": "chain"},
		"ping":  Copy(defaultPing),
		"theme": M{"preset": "dark", "accent": nil, "radius": 14, "fontScale": 1, "density": "comfortable", "motion": true},
	}
}

func normalizeAuto(a M) M {
	mode := Str(a["mode"])
	if !slices.Contains([]string{"selected", "fastest", "order"}, mode) {
		mode = "selected"
	}
	ids := L{}
	seen := map[string]bool{}
	for _, x := range Arr(a["ids"]) {
		if s, ok := x.(string); ok && !seen[s] && len(ids) < 200 {
			seen[s] = true
			ids = append(ids, s)
		}
	}
	// «Переключаться при сбое» по умолчанию выключено: само переподключение без спроса включают только явно
	return M{"mode": mode, "ids": ids, "failover": Truthy(a["failover"])}
}

// normalizeGuard — защита от утечек: что не должно идти напрямую, если VPN выключен или упал.
func normalizeGuard(g M) M {
	apps := L{}
	for _, a := range Arr(g["apps"]) {
		if m := Obj(a); m != nil && Str(m["exe"]) != "" && len(apps) < 100 {
			apps = append(apps, M{"exe": Str(m["exe"]), "path": Str(m["path"]), "name": OrS(Str(m["name"]), Str(m["exe"]))})
		}
	}
	sets, domains := L{}, L{}
	for _, x := range Arr(g["sets"]) {
		if v := Str(x); v != "" && len(sets) < 100 {
			sets = append(sets, v)
		}
	}
	for _, x := range Arr(g["domains"]) {
		v := strings.TrimSpace(Str(x))
		if !strings.HasPrefix(v, "regexp:") {
			v = strings.ToLower(v)
		}
		if v != "" && len(domains) < 500 {
			domains = append(domains, v)
		}
	}
	return M{"on": Truthy(g["on"]), "apps": apps, "sets": sets, "domains": domains}
}

func normalizeWarp(w M) M {
	mode := "chain"
	if Str(w["mode"]) == "solo" {
		mode = "solo"
	}
	return M{"on": Truthy(w["on"]), "mode": mode}
}

func clamp(v, lo, hi float64) float64 { return max(lo, min(hi, v)) }

func normalizePing(p M) M {
	m := Merge(CopyM(defaultPing), p)
	if m["method"] == "http" {
		m["method"] = "head"
	}
	if !slices.Contains([]string{"uni", "tcp", "icmp", "get", "head"}, Str(m["method"])) {
		m["method"] = "uni"
	}
	if !slices.Contains([]string{"numbers", "bars", "both", "dots"}, Str(m["display"])) {
		m["display"] = "both"
	}
	t, _ := Num(m["timeout"])
	if t == 0 {
		t = 3000
	}
	m["timeout"] = int(clamp(t, 1000, 15000))
	a, _ := Num(m["attempts"])
	if a == 0 {
		a = 1
	}
	m["attempts"] = int(clamp(a+0.5, 1, 5))
	m["url"] = OrS(strings.TrimSpace(OrS(Str(p["url"]), Str(p["customUrl"]))), Str(defaultPing["url"]))
	delete(m, "target")
	delete(m, "customUrl")
	return m
}

var udpProtocols = map[string]bool{"hysteria2": true, "tuic": true, "wireguard": true, "amneziawg": true, "hysteria": true, "masque": true, "shadowquic": true, "openvpn": true, "ikev2": true, "l2tp": true}

var tunNames = []string{"tun_uniconnect", "tun_uniconnect2", "tun_uniconnect3"}

// tunAddrs — адрес адаптера для каждого имени: если адрес держит чужой или оставшийся адаптер, Windows отвечает «The object already exists»
var tunAddrs = [][2]string{{"198.18.0.1/30", "fdfe:dcba:9876::1/126"}, {"172.19.0.1/30", "fdfe:dcba:9877::1/126"}, {"10.211.0.1/30", "fdfe:dcba:9878::1/126"}}
var reAdapterBusy = regexp.MustCompile(`(?i)already exists|object already|уже существует|open existing adapter|Element not found|Элемент не найден|0x000000B7|Timed out waiting for device`)
var reNoise = regexp.MustCompile(`(?i)inbound/(?:http|socks|mixed)\[in-[a-z]+\].*(?:use of closed network connection|wsasend: An (?:established|existing) connection|forcibly closed|read http request: EOF|: invalid argument$|connection reset by peer|broken pipe)`)

type dnsEntry struct {
	ips []string
	at  time.Time
}

// lookup — IPv4 сервера с кэшем: свежий ответ (до maxAge) берётся без запроса.
func (b *Backend) lookup(host string, maxAge, timeout time.Duration) []string {
	if net.ParseIP(host) != nil {
		return []string{host}
	}
	b.mu.Lock()
	e, ok := b.dnsCache[host]
	b.mu.Unlock()
	if ok && time.Since(e.at) < maxAge {
		return e.ips
	}
	ips := resolveV4(host, timeout)
	if len(ips) > 0 {
		b.mu.Lock()
		if b.dnsCache == nil {
			b.dnsCache = map[string]dnsEntry{}
		}
		b.dnsCache[host] = dnsEntry{ips, time.Now()}
		b.mu.Unlock()
		return ips
	}
	if ok { // DNS не ответил — лучше старый адрес, чем никакого
		return e.ips
	}
	return nil
}

func uid() string { b := make([]byte, 4); rand.Read(b); return hex.EncodeToString(b) }

// Backend — состояние программы. Все изменения state — под mu; долгие операции (подключение) — по очереди через op.
type Backend struct {
	DataDir, RuntimeDir, RootDir string
	Emit                         func(name string, payload any)

	mu       sync.Mutex
	op       sync.Mutex // очередь подключений (как queue() в JS)
	state    M
	status   M
	logs     []string
	pings    M
	pingAt   M
	health   M
	pingRun  M
	pingStop chan struct{} // закрывается кнопкой «Остановить»
	pingHow  M             // чем и с каким исходом измерен сервер: id → {method, status, timeout}
	admin    bool

	core          *Core
	zapret        *Zapret
	disc          *discovery  // установленные и запускавшиеся программы
	onlyGuard     atomic.Bool // VPN и маршруты выключены, ядро осталось ради защиты наборов
	cliSeen       sync.Map    // процесс node → чья это консольная программа
	tg            *tgWS       // Telegram через WebSocket (nil — в тестах)
	zmu           sync.Mutex
	ubBusy        any    // идёт «Проверить обход»: {serverId, done, total}
	mainSwitch    bool   // основное подключение переключается без перезапуска ядра (режим Clash)
	routeSel      M      // маршруты-ползунки как селекторы ядра: ключ → {tag, target}
	lastSteps     string // сколько занял каждый шаг последнего подключения
	lastConnectMs int64
	zpush         *time.Timer
	zd            [3][]string // что Zapret пускает мимо VPN: программы, домены, IP
	kill          *KillSwitch
	stats         *Stats
	reserved      map[int]bool
	resMu         sync.Mutex

	ports, apiInfo                   M
	httpPort                         int
	autoRetries, tunRetries, tunSlot int
	tunBroken, killArmed, subBusy    bool
	geoBusy, wdBusy                  bool
	voiceTried                       time.Time
	wdFails                          int
	autoBad                          map[string]time.Time
	lastResolved                     map[string][]string
	reconnect, watchdog              *time.Timer
	exitCache                        M
	autoNames                        []string          // протоколы в группе автовыбора
	upd                              updater           // обновления с GitHub
	hot                              *hotSel           // что лежит в селекторах работающего ядра (смена сервера без переподключения)
	live                             *prepared         // конфигурация работающего ядра (к ней откатываемся)
	liveSelected                     string            // какой сервер был выбран, когда она применилась
	selNow                           map[string]string // селекторы, переключённые через API после запуска
	modeNow                          string            // режим Clash, переключённый через API после запуска
	quality                          *qualityBook      // история качества серверов (quality.go)
	qualityNow                       M                 // она же для окна
	smart                            *smartCtl         // умное переключение (smart.go)
	hotGen                           atomic.Int64      // растёт при каждом переключении через API ядра
	quitting                         atomic.Bool
	coreSwap                         atomic.Bool  // меняется файл ядра (cores.go): конфигурацию на ходу не применять
	liveOff                          atomic.Bool  // ядро упало после смены на ходу: до перезапуска программы так не меняем (live.go)
	liveAt, launchedAt               atomic.Int64 // когда меняли на ходу и когда ядро запустили, мс
	renewNext                        atomic.Bool  // следующее применение соединяется со всеми серверами заново
	gapMu                            sync.Mutex
	gapFree                          func() // снять фильтры, закрывающие прямой выход; nil — не стоят
	gapTimer                         *time.Timer
	gapPin                           atomic.Bool  // прямой выход закрыт до конца проверки, а не до смены состояния
	sealMu                           sync.Mutex   // сетевые карты закрыты, пока VPN работает (live.go)
	sealFree                         func()       // открыть их; nil — не закрыты
	sealSign, sealFail               string       // для кого и какие карты закрыты; последняя ошибка, чтобы не писать её каждый раз
	sealSeen                         time.Time    // когда VPN последний раз работал
	proxyMu                          sync.Mutex   // прокси Windows ставит и снимает кто-то один
	proxyGuard                       sync.Once    // сторож прокси запущен (proxyguard.go)
	proxyDead                        int          // сколько проверок подряд порт нашего прокси молчит (proxyTick)
	proxyArmed                       bool         // команда на случай пропажи питания поставлена или не нужна
	started                          time.Time    // когда программа запустилась
	saveMu                           sync.Mutex   // state.json пишет кто-то один
	guardLast                        *guardJob    // под mu
	guardFree                        atomic.Bool  // «Пустить без VPN» нажата: до следующего отключения программы не блокируются
	gameMode                         atomic.Bool  // запущена игра: окно скрыто, фоновые проверки на паузе
	autoRun                          atomic.Int64 // растёт, когда пользователь вмешался (отключил, подключил сам): отменяет повторы автоподключения
	directFails                      directFails  // таймауты напрямую, свёрнутые в одну строку журнала (под mu)
	dnsCache                         map[string]dnsEntry
	fpCache                          M
	timers                           []*time.Ticker
	tempSem                          chan struct{}
}

func New(dataDir, runtimeDir, rootDir string, emit func(string, any)) *Backend {
	b := &Backend{DataDir: dataDir, RuntimeDir: runtimeDir, RootDir: rootDir, Emit: emit,
		started: time.Now(), status: M{"state": "off"}, pings: M{}, pingAt: M{}, pingHow: M{}, health: M{}, reserved: map[int]bool{}, autoBad: map[string]time.Time{}, tempSem: make(chan struct{}, 3)}
	b.core = &Core{Dir: runtimeDir, RootDir: rootDir, OnLog: b.onCoreLog, OnExit: b.onCoreExit}
	b.core.readable = b.core.ruleSetReadable
	b.kill = &KillSwitch{Log: b.Log, Programs: func() []string { exe, _ := os.Executable(); return []string{b.core.Bin(), exe} },
		GetSaved: func() L { b.mu.Lock(); defer b.mu.Unlock(); return Arr(b.state["killSaved"]) },
		Persist: func(v L) {
			b.mu.Lock()
			if v == nil {
				b.state["killSaved"] = nil
			} else {
				b.state["killSaved"] = v
			}
			b.mu.Unlock()
			b.save()
		}}
	b.stats = &Stats{getInfo: b.statsInfo, emit: emit}
	b.quality, b.smart = newQualityBook(filepath.Join(dataDir, "quality.json")), newSmartCtl()
	b.zapret = newZapret(b)
	b.tg = newTgWS(b)
	b.disc = newDiscovery()
	UniAvailable = b.core.Installed() // один раз, пока окно ещё не подключено
	return b
}

func (b *Backend) file() string { return filepath.Join(b.DataDir, "state.json") }

func (b *Backend) Init() {
	saved := loadWhole(b.file())
	st := M{}
	for k, v := range saved { // неизвестные поля (Zapret и др.) сохраняем как есть
		st[k] = v
	}
	st["servers"] = Or(Arr(saved["servers"]), L{})
	st["subscriptions"] = Or(Arr(saved["subscriptions"]), L{})
	st["selectedServerId"] = saved["selectedServerId"]
	if Obj(saved["profile"]) == nil {
		p := DefaultProfile()
		p["name"] = "Стандартный"
		st["profile"] = p
	}
	st["apps"] = Or(Arr(saved["apps"]), L{})
	st["profiles"] = Or(Arr(saved["profiles"]), L{})
	ss := Obj(saved["settings"])
	set := Merge(defaultSettings(), ss)
	set["auto"] = normalizeAuto(Obj(Path(ss, "auto")))
	set["warp"] = normalizeWarp(Obj(Path(ss, "warp")))
	set["ping"] = normalizePing(Obj(Path(ss, "ping")))
	set["theme"] = Merge(Obj(defaultSettings()["theme"]), Obj(Path(ss, "theme")))
	if Int(set["webPanelV"]) < 2 { // своя веб-панель — по умолчанию (zashboard в версии на Go раньше не открывался)
		set["webPanel"], set["webPanelV"] = "uniconnect", 2
	}
	if Int(ss["tunnelV"]) < 2 { // 2.0: постоянный туннель — ядро наготове с запуска, кнопка и смена сервера мгновенные
		set["warmCore"], set["tunnelV"] = true, 2
	}
	set = migrateDefaults(set, ss)
	if was, now := Obj(set["serviceSets"]), normalizeSets(Obj(set["serviceSets"])); !jsonEqual(was, now) {
		set["serviceSets"] = now
		b.Log("Реклама и трекеры: вместо сервера VPN включена блокировка (фильтру сервер не нужен).")
	}
	set["setExtras"], _ = normalizeSetExtras(Obj(set["setExtras"]))
	st["settings"] = set
	moved := migrateSets(st, func(id string) string {
		for _, s := range objs(st["servers"]) {
			if Str(s["id"]) == id {
				return Str(s["name"])
			}
		}
		return "сервер"
	})
	st["zapret"] = normalizeZapret(Obj(saved["zapret"]))
	st["proxyOwned"] = Truthy(saved["proxyOwned"])
	if Str(saved["apiSecret"]) == "" {
		st["apiSecret"] = uid() + uid() + uid()
	}
	b.mu.Lock()
	b.state = st
	b.mu.Unlock()
	b.core.SetProfile(Str(set["coreProfile"]))
	if moved > 0 {
		b.Log(fmt.Sprintf("Правила программ и доменов перенесены в наборы: %d. Прежние записи сохранены в настройках (beforeSets).", moved))
	}
	if b.dropDuplicateSubs() > 0 || moved > 0 {
		b.save()
	}
	b.healRefs() // отпечатки серверов для маршрутов: и для настроек прежних версий тоже
	b.admin = isAdmin()
	set["autostart"] = isAutostart()
	set["bootStart"] = isBootStart()
	b.dropProxy() // прошлый запуск завершился аварийно и оставил наш прокси: возвращаем то, что было до него
	if Truthy(set["systemProxy"]) {
		go b.startGuard() // заранее, чтобы не задерживать первое подключение
	}
	if st["killSaved"] != nil {
		_ = b.kill.Release(true)
		b.Log("Аварийное отключение: снята блокировка, оставшаяся после прошлого запуска.")
	}
	b.startTimers()
	go b.smartLoop()
	go b.discoverLoop()
	go b.safe(func() {
		b.zapret.Info()
		if Truthy(Path(b.state, "zapret", "enabled")) {
			b.zapret.SyncWatch() // Zapret запускается вместе с приложением
		}
		b.pushState()
	})
}

// migrateDefaults — новые умолчания один раз и для уже установленной программы. saved — настройки, как они лежали на диске.
func migrateDefaults(set, ss M) M {
	if Int(ss["defaultsV"]) < 3 { // 2.1: новые умолчания применяем один раз и к уже установленной программе
		a := Obj(set["auto"])
		a["failover"] = false // «Переключаться при сбое» — только по желанию пользователя
		set["auto"] = a
		if ua := strings.TrimSpace(Str(set["userAgent"])); ua == "" || ua == "v2rayN/7.0" {
			set["userAgent"] = "auto" // User-Agent подписок подбирается сам (прежнее умолчание старой версии не считается выбором)
		}
		p := Obj(set["ping"])
		p["exact"] = true // пинг — реальный отклик через сервер, а не время TCP-рукопожатия
		set["ping"] = normalizePing(p)
	}
	if v := Int(ss["defaultsV"]); v < 4 {
		// «Античит напрямую» больше не навязывается: маршрут игры выбирает человек. Остальные прямые исключения у тех, кто уже пользуется
		// программой, остаются как были и видны списком на странице «Маршрутизация».
		set["antiCheatDirect"] = false
		if len(ss) > 0 {
			for _, k := range []string{"remoteDirect", "launcherDirect"} {
				if ss[k] == nil {
					set[k] = true
				}
			}
		}
		set["defaultsV"] = 4
	}
	return set
}

// ---------- журнал и события ----------

func (b *Backend) Log(text string) {
	line := fmt.Sprintf("[%s] %s", time.Now().Format("15:04:05"), text)
	b.mu.Lock()
	b.logs = append(b.logs, line)
	if len(b.logs) > 1000 {
		b.logs = b.logs[1:]
	}
	b.mu.Unlock()
	b.Emit("log", line)
}

func (b *Backend) onCoreLog(line string) {
	if reNoise.MatchString(line) || b.countDirectFail(line) {
		return
	}
	if smartHint(line) {
		b.smart.hint()
	}
	b.mu.Lock()
	b.logs = append(b.logs, line)
	if len(b.logs) > 1000 {
		b.logs = b.logs[1:]
	}
	b.mu.Unlock()
	b.Emit("log", line)
}

func (b *Backend) Logs() L {
	b.mu.Lock()
	defer b.mu.Unlock()
	return ToL(slices.Clone(b.logs))
}

func (b *Backend) notice(title, text string) {
	b.Log(title + ": " + text)
	b.Emit("notice", M{"title": title, "text": text})
}

func (b *Backend) save() {
	b.saveMu.Lock()
	defer b.saveMu.Unlock()
	b.mu.Lock()
	data, err := json.MarshalIndent(b.state, "", "  ")
	b.mu.Unlock()
	if err == nil {
		_ = os.MkdirAll(b.DataDir, 0o755)
		_ = writeWhole(b.file(), data)
	}
}

func (b *Backend) pushState()   { b.Emit("state", b.PublicState()) }
func (b *Backend) saveAndPush() { b.save(); b.pushState() }

func (b *Backend) setStatus(state string, extra M) {
	b.mu.Lock()
	prev := Str(b.status["state"])
	b.status = Merge(M{"state": state}, extra)
	if delete(b.status, "onlyGuard"); state == "on" && b.onlyGuard.Load() {
		b.status["onlyGuard"] = true
	}
	st := Copy(b.status)
	b.mu.Unlock()
	if state == "on" || state == "error" { // «off» бывает и посреди восстановления после сбоя: там прямой выход ещё закрыт
		b.syncSeal()
		b.releaseGap()
	}
	// Только событие status: полное состояние шлём отдельно при реальных изменениях.
	// Раньше здесь был pushState на каждый шаг подключения — окно перерисовывалось
	// 3–4 раза подряд, и главный экран «моргал».
	b.Emit("status", st)
	// защита от утечек: пока VPN не держит подключение, выбранные программы блокирует брандмауэр
	if state == "on" { // и без смены состояния: подключение могло перейти с TUN на системный прокси
		b.guardSync()
	}
	if prev != state && state != "connecting" && b.zapret != nil && isWindows && !b.quitting.Load() {
		go b.safe(b.zapret.tick) // модуль «Запрета» переходит в ядро или выходит из него
	}
	if prev != state {
		switch state {
		case "connecting":
			if prev == "on" { // переподключение: ядро остановят сразу после этого, поэтому блокировка должна уже стоять
				b.guardFree.Store(false)
				waitGuard(b.guardFirewall(true))
			}
		case "off", "error":
			b.guardSync()
			// обновление скачано и ждёт, пока VPN отключат (автоустановка)
			b.upd.mu.Lock()
			pending := b.upd.ready != "" && !b.upd.started
			b.upd.mu.Unlock()
			if state == "off" && prev == "on" && pending && !b.quitting.Load() && Truthy(b.updateCfg()["autoInstall"]) {
				go b.safe(func() { _, _ = b.InstallUpdate() })
			}
		}
	}
}

func (b *Backend) statusState() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return Str(b.status["state"])
}

// под mu
func (b *Backend) settings() M  { return Obj(b.state["settings"]) }
func (b *Backend) servers() []M { return objs(b.state["servers"]) }
func (b *Backend) serverByID(id string) M {
	for _, s := range b.servers() {
		if Str(s["id"]) == id {
			return s
		}
	}
	return nil
}
func byID(list []M) map[string]M {
	m := map[string]M{}
	for _, s := range list {
		m[Str(s["id"])] = s
	}
	return m
}

func (b *Backend) PublicState() M {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := b.state
	list := b.servers()
	ids := byID(list)
	srv := L{}
	protos := []string{}
	byAddr := map[string]int{} // сколько серверов на одном адресе: у них возможен автовыбор протокола
	for _, x := range list {
		if a := strings.ToLower(Str(x["address"])); a != "" && Obj(x["group"]) == nil {
			byAddr[a]++
		}
	}
	for _, x := range list {
		engines := EnginesFor(x, ids)
		exit, _ := HybridPlan(x, ids)
		proto := Str(x["protocol"])
		protos = append(protos, proto)
		wg := proto == "wireguard" || proto == "amneziawg"
		network := PS(x, "stream", "network")
		security := PS(x, "stream", "security")
		if network == "" {
			network = map[bool]string{true: "udp", false: "tcp"}[udpProtocols[proto]]
		}
		if security == "" {
			security = "none"
			if udpProtocols[proto] {
				security = "tls"
				if proto == "amneziawg" {
					security = "awg"
				} else if wg {
					security = "wg"
				}
			}
		}
		item := M{"id": x["id"], "name": x["name"], "protocol": proto, "subId": x["subId"], "locked": Truthy(x["subId"]), "udp": udpProtocols[proto],
			"via": x["via"], "warp": Truthy(x["warp"]), "json": Truthy(x["json"]), "group": nil, "network": network, "security": security,
			"engines": ToL(engines), "supported": len(engines) > 0 || exit != nil || isAutoGroup(x), "hybrid": len(engines) == 0 && exit != nil, "ubTcp": UnblockTCP(x),
			"siblings": max(0, byAddr[strings.ToLower(Str(x["address"]))]-1), "autoGroup": x["autoGroup"]}
		if g := Obj(x["group"]); g != nil {
			item["group"] = M{"count": g["count"], "protocols": g["protocols"], "strategy": g["strategy"]}
		}
		if wg {
			item["endpoint"] = fmt.Sprintf("%v:%v", x["address"], x["port"])
		}
		srv = append(srv, item)
	}
	subs := L{}
	for _, x := range objs(s["subscriptions"]) {
		c := M{}
		for k, v := range x {
			if k != "url" {
				c[k] = v
			}
		}
		subs = append(subs, c)
	}
	tgs := L{}
	for _, t := range objs(s["telegramProxies"]) {
		c := M{"hasSecret": t["secret"] != nil}
		for k, v := range t {
			if k != "secret" && k != "pass" {
				c[k] = v
			}
		}
		tgs = append(tgs, c)
	}
	profs := L{}
	for _, p := range objs(s["profiles"]) {
		profs = append(profs, M{"id": p["id"], "name": p["name"], "savedAt": p["savedAt"]})
	}
	apps := L{}
	for _, a := range objs(s["apps"]) {
		apps = append(apps, Merge(CopyM(a), M{"known": LabelFor(Str(a["exe"]))}))
	}
	set := b.settings()
	var warpSrv M
	for _, x := range list {
		if Truthy(x["warp"]) {
			warpSrv = x
			break
		}
	}
	warp := Merge(CopyM(Obj(set["warp"])), M{"configured": warpSrv != nil, "serverId": nil})
	if warpSrv != nil {
		warp["serverId"] = warpSrv["id"]
	}
	tunReady := b.admin
	if !isWindows {
		tunReady = b.admin || tunRightsReady(b.core.Bin())
	}
	out := M{
		"servers": srv, "subscriptions": subs, "serviceSetCatalog": setCatalog(Obj(b.settings()["setExtras"])), "telegramProxies": tgs,
		"hwid": s["hwid"], "geoUpdatedAt": s["geoUpdatedAt"], "geoError": s["geoError"], "selectedServerId": s["selectedServerId"], "profile": s["profile"],
		"profilePresets": PresetInfo(), "profiles": profs, "apps": apps, "protocols": ToL(uniqStr(protos)), "settings": set,
		"status": b.status, "admin": b.admin, "tunReady": tunReady, "pings": b.pings, "pingAt": b.pingAt, "pingHow": b.pingHow, "health": b.health, "quality": b.qualityNow,
		"pinging": nilIfEmpty(b.pingRun), "lanAddresses": ToL(lanAddresses()), "ports": nilIfEmpty(b.ports), "platform": osName,
		"shell": "go", "cores": M{"xray": false, "singbox": false, "awg": false, "uni": b.core.Installed()},
		"update": b.updatePublic(), "version": Version, "providerRules": b.providersPublicLocked(), "warp": warp, "zapret": b.zapretPublic(), "unblock": normalizeUnblock(s["unblock"]), "ubBusy": b.ubBusy,
		"killSwitch": M{"active": b.kill.Active(), "reason": b.kill.Reason(), "supported": isWindows},
		"guardFw":    Truthy(b.state["guardFw"]),
		"lostRoutes": b.lostTargets(),
		"traffic":    b.stats.Last(),
	}
	// копия: окно сериализует её уже без замка, а проверки серверов в это время пишут в живые таблицы
	return CopyM(out)
}

func nilIfEmpty(m M) any {
	if m == nil {
		return nil
	}
	return m
}

func uniqStr(a []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range a {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// под mu: Zapret для окна — настройки, состояние winws, сборка, готовые приложения
func (b *Backend) zapretPublic() M {
	cfg := CopyM(b.state["zapret"])
	learned := M{}
	for k, v := range Obj(cfg["learned"]) {
		learned[k] = len(Obj(v))
	}
	cfg["learned"] = learned
	cfg["runtime"] = Merge(b.zapret.Status(), M{"tail": b.zapret.Tail(40)})
	b.zapret.mu.Lock()
	cfg["bundle"] = CopyM(b.zapret.bundle)
	live := b.zapret.live // tick заменяет её целиком, а не правит
	b.zapret.mu.Unlock()
	info := L{}
	for _, p := range zapretPresets {
		info = append(info, M{"id": p.id, "name": p.name, "hint": p.hint, "exes": ToL(p.exes), "domains": len(p.domains), "ips": len(p.ips), "hidden": p.hidden,
			"live": Truthy(cfg["enabled"]) && slices.ContainsFunc(p.exes, func(e string) bool { return live[strings.ToLower(e)] })})
	}
	cfg["presetInfo"] = info
	cfg["ownState"] = b.zapret.ownPublic(cfg)
	cfg["antiCheat"] = M{"on": true, "direct": Truthy(b.settings()["antiCheatDirect"]), "services": ToL(AntiCheatServices()), "games": ToL(append(AntiCheatGames(), GuardedGames()...))}
	cfg["tgState"] = b.tgPublic(Obj(b.state["zapret"]))
	if key, label := networkKeyCached(); key != "" {
		cfg["netNow"] = M{"key": key, "label": label}
	}
	return cfg
}

// pushZapret — состояние Zapret меняется часто (тестирование, хвост лога): шлём окну не чаще 4 раз в секунду.
func (b *Backend) pushZapret() {
	b.zmu.Lock()
	defer b.zmu.Unlock()
	if b.zpush != nil {
		return
	}
	b.zpush = time.AfterFunc(250*time.Millisecond, func() {
		b.zmu.Lock()
		b.zpush = nil
		b.zmu.Unlock()
		b.pushState()
	})
}

func (b *Backend) SetZapret(patch M) error {
	b.mu.Lock()
	old := CopyM(b.state["zapret"])
	clean := CopyM(patch)
	delete(clean, "learned")
	next := normalizeZapret(Merge(CopyM(old), clean, M{"presets": Merge(CopyM(old["presets"]), Obj(clean["presets"]))}))
	next["learned"] = old["learned"]
	needed := b.tgNeedsCore()
	b.state["zapret"] = next
	needs := b.tgNeedsCore()
	on := Str(b.status["state"]) == "on"
	sets, exes := b.onVPN()
	past := M{"vpnSets": ToL(sets), "vpnExes": ToL(exes)}
	b.mu.Unlock()
	b.save()
	z := b.zapret
	picked := func(cfg M) string { return zAppsSig(Merge(cfg, past)) } // без программ, которые Zapret не трогает
	own := zOwnEngine(next)
	if Str(next["dir"]) != Str(old["dir"]) || own != zOwnEngine(old) {
		z.Info()
	}
	if own != zOwnEngine(old) { // другой движок: прежний отпускает драйвер
		z.Stop(true)
	}
	if Truthy(next["enabled"]) && !Truthy(old["enabled"]) {
		z.mu.Lock()
		z.failed = time.Time{}
		z.mu.Unlock()
		z.set(M{"error": nil})
	}
	if !Truthy(next["enabled"]) {
		if z.running() || Truthy(z.Status()["starting"]) || z.hasSolo() {
			z.Stop(false)
		}
	} else if !own && z.running() {
		restart := false
		for _, k := range []string{"strategy", "game", "tcpRange", "udpRange", "dir"} {
			if Str(next[k]) != Str(old[k]) {
				restart = true
			}
		}
		if restart {
			if err := z.Start("", nil); err != nil {
				b.Log("Zapret: " + strings.SplitN(err.Error(), "\n", 2)[0])
			}
		} else {
			z.refreshLists(nil) // winws сам подхватывает изменённые списки
		}
	}
	z.SyncWatch()
	if Truthy(next["enabled"]) && Truthy(next["auto"]) && !own {
		key, _ := networkKey()
		switch {
		case picked(old) != picked(next) && picked(next) != "":
			z.autoPickSoon("изменился список приложений")
		case (!Truthy(old["enabled"]) || !Truthy(old["auto"])) && PS(next, "nets", key, "strategy") == "":
			z.autoPickSoon("стратегия для этой сети ещё не подобрана")
		}
	}
	sig := func(c M) string {
		return fmt.Sprint(Truthy(c["enabled"]) && zOwnEngine(c), jsonStr(c["exclude"]), Truthy(c["enabled"]) && Truthy(c["bypassVpn"]), Truthy(c["tgws"]), jsonStr(c["presets"]), jsonStr(c["custom"]), jsonStr(c["domains"]), jsonStr(c["ips"]))
	}
	if on && sig(old) != sig(next) {
		b.scheduleReconnect(600*time.Millisecond, "изменился список Zapret «мимо VPN»")
	}
	if b.tg != nil {
		b.tg.allowCF(Truthy(next["tgwsCf"]))
	}
	if needs != needed {
		go b.safe(func() { b.tgCore(needs) })
	}
	b.pushState()
	return nil
}

func jsonStr(v any) string { x, _ := json.Marshal(v); return string(x) }

func (b *Backend) ZapretToggle(on any) error {
	b.mu.Lock()
	want := !Truthy(Path(b.state, "zapret", "enabled"))
	b.mu.Unlock()
	if v, ok := on.(bool); ok {
		want = v
	}
	if err := b.SetZapret(M{"enabled": want}); err != nil {
		return err
	}
	st := b.zapret.Status()
	if want && !Truthy(st["running"]) && st["error"] != nil { // не запустился: возвращаем выключатель и показываем причину
		b.mu.Lock()
		Obj(b.state["zapret"])["enabled"] = false
		b.mu.Unlock()
		b.save()
		b.zapret.SyncWatch()
		b.pushState()
		return errors.New(strings.SplitN(Str(st["error"]), "\n", 2)[0])
	}
	return nil
}

func (b *Backend) ZapretAutoPick() (M, error) {
	if b.statusState() == "connecting" {
		return nil, errors.New("Подождите, пока закончится подключение VPN.")
	}
	res, err := b.zapret.AutoPick()
	if err != nil {
		return nil, err
	}
	if best := Obj(res["best"]); best != nil && Int(best["score"]) > Int(res["baseline"]) {
		b.mu.Lock()
		Obj(b.state["zapret"])["strategy"] = best["id"]
		b.mu.Unlock()
		b.save()
		b.Log(fmt.Sprintf("Zapret: подобрана стратегия «%v» (доступно %v из %v).", best["id"], best["score"], res["total"]))
	}
	b.mu.Lock()
	on := Truthy(Path(b.state, "zapret", "enabled"))
	b.mu.Unlock()
	if on {
		b.zapret.SyncWatch()
	}
	b.pushState()
	return res, nil
}

func (b *Backend) ZapretUpdate() (M, error) {
	was := b.zapret.running()
	if was {
		b.zapret.Stop(true)
	}
	defer func() {
		if was {
			if err := b.zapret.Start("", nil); err != nil {
				b.Log("Zapret: " + strings.SplitN(err.Error(), "\n", 2)[0])
			}
		}
		b.pushState()
	}()
	res, err := b.zapret.UpdateBundle()
	if err != nil {
		return nil, err
	}
	b.zapret.Info()
	b.Log(fmt.Sprintf("Zapret: сборка обновлена до %v.", Or(res["version"], "новой версии")))
	return res, nil
}

func (b *Backend) mainOffNow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return Truthy(b.settings()["mainOff"])
}

var errNotPorted = errors.New("Эта функция в версии на Go ещё не перенесена (этап 0b). Пока она есть в версии на Electron.")

// ---------- настройки ----------

func (b *Backend) SetSettings(patch M) error {
	b.mu.Lock()
	old := b.settings()
	b.mu.Unlock()
	if g := Obj(patch["guard"]); g != nil && g["domains"] != nil {
		var errs []error
		for _, d := range StrList(g["domains"]) {
			if _, err := guardEntry(d); err != nil && strings.TrimSpace(d) != "" {
				errs = append(errs, err)
			}
		}
		if err := JoinErrs(errs); err != nil {
			return err
		}
	}
	if v, ok := patch["autostart"]; ok && Truthy(v) != Truthy(old["autostart"]) {
		exe, _ := os.Executable()
		if err := setAutostart(Truthy(v), exe); err != nil {
			return err
		}
	}
	if v, ok := patch["bootStart"]; ok && Truthy(v) != Truthy(old["bootStart"]) {
		exe, _ := os.Executable()
		if err := setBootStart(Truthy(v), exe, b.DataDir, b.RuntimeDir); err != nil {
			return err
		}
		if Truthy(v) { // служба сама поднимает подключение: нужны автоподключение и выбранный сервер
			patch = Merge(CopyM(patch), M{"autoConnect": true})
		}
	}
	b.mu.Lock()
	old = b.settings() // пока включали автозапуск, настройки могли измениться: берём текущие, чтобы ничего не потерять
	next := Merge(CopyM(old), patch)
	if t := Obj(patch["theme"]); t != nil {
		next["theme"] = Merge(CopyM(Obj(old["theme"])), t)
	}
	if a := Obj(patch["auto"]); a != nil {
		next["auto"] = normalizeAuto(Merge(CopyM(Obj(old["auto"])), a))
	}
	if w := Obj(patch["warp"]); w != nil {
		next["warp"] = normalizeWarp(Merge(CopyM(Obj(old["warp"])), w))
	}
	if g := Obj(patch["guard"]); g != nil {
		next["guard"] = normalizeGuard(Merge(CopyM(Obj(old["guard"])), g))
		defer b.guardSync()                                                                    // сразу применить к брандмауэру
		if b.onlyGuard.Load() && !guardNeedsCore(Obj(next["guard"]), Obj(next["setExtras"])) { // защиту выключили: ядру сторожить нечего
			defer func() { go b.safe(b.Disconnect) }()
		}
	}
	if p := Obj(patch["ping"]); p != nil {
		next["ping"] = normalizePing(Merge(CopyM(Obj(old["ping"])), p))
	}
	if v, ok := patch["setExtras"]; ok {
		next["setExtras"], _ = normalizeSetExtras(Obj(v))
	}
	if v, ok := patch["ownIcons"]; ok {
		next["ownIcons"] = b.normalizeIcons(Arr(v))
	}
	if v, ok := patch["serviceSets"]; ok {
		next["serviceSets"] = normalizeSets(Obj(v))
	}
	if sb := Obj(patch["subs"]); sb != nil {
		next["subs"] = Merge(Obj(defaultSettings()["subs"]), Obj(old["subs"]), sb)
	}
	b.mu.Unlock()
	zapretWas := b.zapret.served()
	b.mu.Lock()
	b.state["settings"] = next
	b.healRefsLocked()
	on, connecting := Str(b.status["state"]) == "on", Str(b.status["state"]) == "connecting"
	b.mu.Unlock()
	if v, ok := patch["autoHealth"]; ok && Truthy(v) {
		go b.runHealth()
	}
	if v, ok := patch["killSwitch"]; ok {
		if !Truthy(v) {
			b.releaseKill()
		} else if !Truthy(old["killSwitch"]) {
			switch {
			case !isWindows:
				b.Log("Аварийное отключение работает только в Windows.")
			case !b.admin:
				b.Log("Аварийное отключение: нужны права администратора, иначе блокировка не включится.")
			default:
				b.Log("Аварийное отключение включено: если VPN упадёт сам, интернет будет заблокирован до переподключения.")
			}
		}
	}
	if on && b.zapret.served() != zapretWas {
		defer b.reconnectIfOn(300, "Zapret не занимается сервисами, которые идут через VPN")
	}
	if v, ok := patch["sealed"]; ok && Truthy(v) != (old["sealed"] != false) {
		b.syncSeal()
	}
	if patch["auto"] != nil && on {
		b.startWatchdog()
	}
	if v, ok := patch["warmCore"]; ok && Truthy(v) != Truthy(old["warmCore"]) {
		go func() {
			st := b.statusState()
			b.mu.Lock()
			routes := b.routeCount()
			b.mu.Unlock()
			switch {
			case Truthy(v) && (st == "off" || st == "error"):
				b.Log("Ядро наготове: запускаю его без VPN, кнопка будет включать VPN мгновенно.")
				_ = b.SetMain(false)
			case !Truthy(v) && st == "on" && b.mainOffNow() && routes == 0 && !b.keepRoutes():
				b.Disconnect()
			}
		}()
	}
	b.saveAndPush()
	var changed []string
	for _, k := range []string{"mode", "tun", "systemProxy", "ipType", "tlsFingerprint", "serviceSets", "setExtras", "remoteDirect", "launcherDirect", "antiCheatDirect", "blockQuic", "sniffQuic", "logLevel", "remoteDns", "lan", "routesOff", "autoProto", "autoProtoMode", "routesKeep", "guard", "svc", "autoPick", "smartSwitch"} {
		if v, ok := patch[k]; ok && !jsonEqual(v, old[k]) {
			changed = append(changed, k)
		}
	}
	// системный прокси — настройка Windows, ядро и туннель от неё не зависят
	if on && slices.Contains(changed, "systemProxy") {
		if err := b.setSystemProxyNow(Truthy(next["systemProxy"])); err == nil {
			changed = slices.DeleteFunc(changed, func(k string) bool { return k == "systemProxy" })
		} else if !errors.Is(err, errNoSwitch) {
			b.Log("Системный прокси: " + err.Error())
		}
	}
	// автовыбор протокола и канал сервисов — переключением селекторов, без переподключения
	if on && slices.Contains(changed, "autoProto") && b.hotAutoProto(Truthy(next["autoProto"])) {
		changed = slices.DeleteFunc(changed, func(k string) bool { return k == "autoProto" })
	}
	if on && slices.Contains(changed, "autoPick") && b.hotPick(Truthy(next["autoPick"])) {
		changed = slices.DeleteFunc(changed, func(k string) bool { return k == "autoPick" })
	}
	if on && slices.Contains(changed, "svc") {
		id := Str(Obj(next["svc"])["server"])
		if id != "main" && Str(Obj(old["svc"])["server"]) != "main" && b.hotService(id) {
			changed = slices.DeleteFunc(changed, func(k string) bool { return k == "svc" })
			b.Log("Канал сервисов переключён без переподключения.")
		}
	}
	// другой сервер у набора — тоже переключением: VPN и остальные маршруты продолжают работать
	if on && slices.Contains(changed, "serviceSets") {
		if diff, ok := changedTargets("set:", Obj(old["serviceSets"]), Obj(next["serviceSets"])); ok && b.hotTargets(diff) {
			changed = slices.DeleteFunc(changed, func(k string) bool { return k == "serviceSets" })
			if len(diff) > 0 {
				b.Log("Маршрут набора переключён без переподключения.")
			}
		}
	}
	if on && slices.Contains(changed, "routesOff") && b.switchRoutes(StrList(old["routesOff"]), StrList(next["routesOff"])) {
		changed = slices.DeleteFunc(changed, func(k string) bool { return k == "routesOff" })
		b.pushState()
	}
	// защита от утечек: наборы и сайты закрывает ядро, поэтому новый список должен попасть в его конфиг сразу, иначе
	// защита включена только на вид. Ждём чуть дольше: обычно отмечают несколько кнопок подряд
	if slices.Contains(changed, "guard") {
		changed = slices.DeleteFunc(changed, func(k string) bool { return k == "guard" })
		in := func(s M) string { return jsonStr(guardInput(Obj(s["guard"]), Obj(s["setExtras"]))) }
		if (on || connecting) && len(changed) == 0 && in(old) != in(next) {
			b.scheduleReconnect(1500*time.Millisecond, "изменилась защита от утечек")
		}
	}
	if (on || connecting) && len(changed) > 0 { // во время подключения — тоже: иначе изменение ждало бы следующего запуска
		b.scheduleReconnect(400*time.Millisecond, "изменились настройки ("+strings.Join(changed, ", ")+")")
	}
	return nil
}

// normalizeSets — для рекламы и трекеров есть только «блокировать» и «напрямую»: фильтру сервер VPN не нужен.
// Незнакомые наборы (из более новой версии) сохраняются как есть.
func normalizeSets(sets M) M {
	out := M{}
	for id, v := range sets {
		t := Str(v)
		if t == "" {
			continue
		}
		if Str(RuleSets[id]["group"]) == "safety" && t != "direct" {
			t = "block"
		}
		out[id] = t
	}
	return out
}

func jsonEqual(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func (b *Backend) reconnectIfOn(ms int, reason string) {
	if b.statusState() == "on" {
		b.scheduleReconnect(time.Duration(ms)*time.Millisecond, reason)
	}
}

func (b *Backend) ImportRouting(text string) (M, error) {
	p, err := ImportIncyRouting(text)
	if err != nil {
		return nil, err
	}
	b.mu.Lock()
	p["serverBindings"] = Or(Path(b.state, "profile", "serverBindings"), L{})
	b.state["profile"] = p
	b.mu.Unlock()
	b.saveAndPush()
	b.reconnectIfOn(400, "импортирован профиль маршрутизации")
	return M{"name": p["name"]}, nil
}

func lines(a any) L {
	out := []string{}
	for _, x := range Arr(a) {
		if e := NormalizeEntry(Str(x)); e != "" {
			out = append(out, e)
		}
	}
	return ToL(uniqStr(out))
}

func (b *Backend) UpdateProfile(patch M) {
	b.mu.Lock()
	p := Obj(b.state["profile"])
	if v, ok := patch["name"]; ok {
		p["name"] = Str(v)
	}
	for _, k := range []string{"fakeDns", "globalProxy"} {
		if v, ok := patch[k]; ok {
			p[k] = Truthy(v)
		}
	}
	if ro := Arr(patch["routeOrder"]); len(ro) == 3 {
		p["routeOrder"] = ro
	}
	if v, ok := patch["domainStrategy"]; ok {
		p["domainStrategy"] = v
	}
	for _, k := range []string{"remoteDns", "localDns"} {
		if d := Obj(patch[k]); d != nil {
			p[k] = Merge(CopyM(Obj(p[k])), d)
		}
	}
	if patch["excludedRoutes"] != nil {
		p["excludedRoutes"] = lines(patch["excludedRoutes"])
	}
	if r := Obj(patch["rules"]); r != nil {
		rules := Obj(p["rules"])
		for _, g := range []string{"direct", "proxy", "block"} {
			if gr := Obj(r[g]); gr != nil {
				rules[g] = M{"domains": lines(gr["domains"]), "ips": lines(gr["ips"])}
			}
		}
	}
	if sb := Arr(patch["serverBindings"]); patch["serverBindings"] != nil {
		out := L{}
		for _, x := range objs(sb) {
			m := lines(x["match"])
			if len(m) > 0 && Str(x["server"]) != "" { // server — id сервера или группы либо действие: proxy, direct, block
				out = append(out, M{"match": m, "server": x["server"]})
			}
		}
		p["serverBindings"] = out
	}
	b.mu.Unlock()
	b.saveAndPush()
	b.reconnectIfOn(600, "изменились правила маршрутизации")
}

// Тот же список режимов, что у генератора конфига: отдельная копия без «vpn» молча выбрасывала «VPN (TUN)».
var appModes = append(slices.Clone(AppModes), "block")

func (b *Backend) SetApps(apps L) {
	out := L{}
	for _, a := range objs(apps) {
		mode := Str(a["mode"])
		if Str(a["exe"]) == "" || !slices.Contains(appModes, mode) || mode == "default" {
			continue
		}
		e := M{"exe": strings.TrimSpace(Str(a["exe"])), "mode": mode}
		if Str(a["server"]) != "" && mode != "direct" {
			e["server"] = Str(a["server"])
		}
		if p := strings.TrimSpace(Str(a["path"])); p != "" { // путь, который человек указал сам: автопоиск его не меняет
			e["path"] = p
		}
		out = append(out, e)
	}
	b.mu.Lock()
	old := objs(b.state["apps"])
	b.state["apps"] = out
	b.healRefsLocked()
	b.mu.Unlock()
	b.saveAndPush()
	if diff, ok := changedApps(old, objs(out)); ok && (len(diff) == 0 || b.hotTargets(diff)) {
		if len(diff) > 0 && b.statusState() == "on" {
			b.Log("Сервер программы переключён без переподключения.")
		}
		return
	}
	b.reconnectIfOn(800, "изменились правила программ")
}

// changedApps — у каких программ «через VPN» сменился только сервер (это переключается без перезапуска ядра).
func changedApps(old, next []M) (map[string]string, bool) {
	flat := func(list []M) M {
		out := M{}
		for _, a := range list {
			out[strings.ToLower(Str(a["exe"]))] = a
		}
		return out
	}
	o, n := flat(old), flat(next)
	if len(o) != len(n) {
		return nil, false
	}
	diff := map[string]string{}
	for exe, v := range n {
		x, y := Obj(o[exe]), Obj(v)
		if x == nil || Str(x["mode"]) != Str(y["mode"]) {
			return nil, false
		}
		was, now := Str(x["server"]), Str(y["server"])
		if was == now {
			continue
		}
		if Str(y["mode"]) != "vpn" || strings.HasPrefix(now, "proto:") {
			return nil, false
		}
		diff["app:"+exe] = OrS(now, "vpn")
	}
	return diff, true
}

// ScanApps — запущенные программы: { exe, known, path } (путь нужен для значка).
func (b *Backend) ScanApps() L {
	seen := map[string]M{}
	var list []M
	for _, a := range runningApps() {
		n := Str(a["exe"])
		k := strings.ToLower(n)
		if n == "" || (isWindows && !strings.HasSuffix(k, ".exe")) {
			continue
		}
		if cur := seen[k]; cur != nil {
			if Str(cur["path"]) == "" {
				cur["path"] = a["path"]
			}
			continue
		}
		e := M{"exe": n, "known": LabelFor(n), "path": a["path"]}
		seen[k] = e
		list = append(list, e)
	}
	sort.Slice(list, func(i, j int) bool {
		return strings.ToLower(Str(list[i]["exe"])) < strings.ToLower(Str(list[j]["exe"]))
	})
	return toL(list)
}

func (b *Backend) useProfile(p M, label string) M {
	b.mu.Lock()
	b.state["profile"] = p
	b.mu.Unlock()
	b.saveAndPush()
	b.reconnectIfOn(400, "профиль «"+Str(p["name"])+"»")
	b.Log("Профиль маршрутизации: " + label)
	return M{"name": p["name"]}
}

func (b *Backend) ApplyProfilePreset(id string) (M, error) {
	p, err := MakePreset(id)
	if err != nil {
		return nil, err
	}
	b.mu.Lock()
	p["serverBindings"] = Or(Path(b.state, "profile", "serverBindings"), L{})
	b.mu.Unlock()
	return b.useProfile(p, Str(p["name"])), nil
}

func (b *Backend) SaveProfileAs(name string) (M, error) {
	n := []rune(strings.TrimSpace(name))
	if len(n) == 0 {
		return nil, errors.New("Введите название профиля")
	}
	if len(n) > 60 {
		n = n[:60]
	}
	nm := string(n)
	b.mu.Lock()
	list := objs(b.state["profiles"])
	var old M
	for _, x := range list {
		if strings.EqualFold(Str(x["name"]), nm) {
			old = x
		}
	}
	prof := CopyM(b.state["profile"])
	prof["name"] = nm
	id := uid()
	if old != nil {
		id = Str(old["id"])
	}
	entry := M{"id": id, "name": nm, "savedAt": time.Now().UnixMilli(), "profile": prof}
	out := L{}
	for _, x := range list {
		if Str(x["id"]) == id && old != nil {
			out = append(out, entry)
		} else {
			out = append(out, x)
		}
	}
	if old == nil {
		out = append(out, entry)
	}
	b.state["profiles"] = out
	Obj(b.state["profile"])["name"] = nm
	b.mu.Unlock()
	b.saveAndPush()
	return M{"id": id, "replaced": old != nil}, nil
}

func (b *Backend) LoadProfile(id string) (M, error) {
	b.mu.Lock()
	var e M
	for _, x := range objs(b.state["profiles"]) {
		if Str(x["id"]) == id {
			e = x
		}
	}
	bind := Path(b.state, "profile", "serverBindings")
	b.mu.Unlock()
	if e == nil {
		return nil, errors.New("Профиль не найден")
	}
	raw := CopyM(Obj(e["profile"]))
	raw["name"] = e["name"]
	p, err := NormalizeProfile(raw)
	if err != nil {
		return nil, err
	}
	if len(Arr(p["serverBindings"])) == 0 {
		p["serverBindings"] = Or(bind, L{})
	}
	return b.useProfile(p, Str(e["name"])), nil
}

func (b *Backend) DeleteProfile(id string) {
	b.mu.Lock()
	out := L{}
	for _, x := range objs(b.state["profiles"]) {
		if Str(x["id"]) != id {
			out = append(out, x)
		}
	}
	b.state["profiles"] = out
	b.mu.Unlock()
	b.saveAndPush()
}

func (b *Backend) ExportSettings(o M) M {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := b.state
	set := CopyM(b.settings())
	delete(set, "autostart")
	delete(set, "bootStart")
	out := M{"kind": BackupKind, "version": 1, "app": "UniConnect", "exportedAt": time.Now().UTC().Format(time.RFC3339),
		"settings": set, "profile": s["profile"], "profiles": s["profiles"], "apps": s["apps"], "serverRefs": s["serverRefs"]}
	if zc := CopyM(s["zapret"]); len(zc) > 0 {
		delete(zc, "enabled")
		delete(zc, "learned")
		out["zapret"] = zc
	}
	if Truthy(o["withServers"]) {
		out["servers"], out["subscriptions"], out["selectedServerId"] = s["servers"], s["subscriptions"], s["selectedServerId"]
	}
	return CopyM(out)
}

func (b *Backend) ImportSettings(input any, o M) (M, error) {
	bk, err := ParseBackup(input)
	if err != nil {
		return nil, err
	}
	done := []string{}
	if st := Obj(bk["settings"]); st != nil {
		patch := M{}
		for k := range defaultSettings() {
			if v, ok := st[k]; ok && k != "autostart" && k != "bootStart" {
				patch[k] = v
			}
		}
		if g := Obj(st["guard"]); g != nil {
			patch["guard"] = g
		}
		b.keepAssets(patch)
		if err := b.SetSettings(patch); err != nil {
			return nil, err
		}
		done = append(done, "настройки и оформление")
	}
	b.mu.Lock()
	if r := Obj(bk["serverRefs"]); len(r) > 0 { // отпечатки серверов: на другом компьютере у них могут быть другие id
		b.state["serverRefs"] = Merge(r, Obj(b.state["serverRefs"]))
	}
	if p := Obj(bk["profile"]); p != nil {
		if np, err := NormalizeProfile(p); err == nil {
			b.state["profile"] = np
			done = append(done, "профиль «"+Str(np["name"])+"»")
		}
	}
	n := 0
	for _, e := range objs(bk["profiles"]) {
		if Obj(e["profile"]) == nil || Str(e["name"]) == "" {
			continue
		}
		pr := CopyM(Obj(e["profile"]))
		pr["name"] = e["name"]
		np, err := NormalizeProfile(pr)
		if err != nil {
			continue
		}
		entry := M{"id": OrS(Str(e["id"]), uid()), "name": e["name"], "savedAt": Or(e["savedAt"], time.Now().UnixMilli()), "profile": np}
		list := Arr(b.state["profiles"])
		found := false
		for i, x := range objs(list) {
			if strings.EqualFold(Str(x["name"]), Str(e["name"])) {
				entry["id"] = x["id"]
				list[i] = entry
				found = true
			}
		}
		if !found {
			list = append(list, entry)
		}
		b.state["profiles"] = list
		n++
	}
	if n > 0 {
		done = append(done, fmt.Sprintf("сохранённые профили: %d", n))
	}
	b.mu.Unlock()
	if zc := Obj(bk["zapret"]); zc != nil {
		delete(zc, "enabled") // включение Zapret не трогаем: только его настройки
		delete(zc, "learned")
		_ = b.SetZapret(zc)
		done = append(done, "настройки Zapret")
	}
	if apps, ok := bk["apps"].(L); ok {
		b.SetApps(apps)
		done = append(done, fmt.Sprintf("правила программ: %d", len(apps)))
	}
	b.moveRules() // резервная копия прежней версии: её правила программ и доменов тоже становятся наборами
	if o["servers"] != false && (bk["servers"] != nil || bk["subscriptions"] != nil) {
		b.mu.Lock()
		subIDs, subURLs := map[string]bool{}, map[string]bool{}
		for _, x := range objs(b.state["subscriptions"]) {
			subIDs[Str(x["id"])], subURLs[Str(x["url"])] = true, true
		}
		subs, srv := 0, 0
		for _, sub := range objs(bk["subscriptions"]) {
			if Str(sub["id"]) == "" || Str(sub["url"]) == "" || subIDs[Str(sub["id"])] || subURLs[Str(sub["url"])] {
				continue
			}
			b.state["subscriptions"] = append(Arr(b.state["subscriptions"]), sub)
			subIDs[Str(sub["id"])], subURLs[Str(sub["url"])] = true, true
			subs++
		}
		ids := map[string]bool{}
		for _, x := range b.servers() {
			ids[Str(x["id"])] = true
		}
		for _, x := range objs(bk["servers"]) {
			if Str(x["id"]) == "" || Str(x["protocol"]) == "" || ids[Str(x["id"])] || (Str(x["subId"]) != "" && !subIDs[Str(x["subId"])]) {
				continue
			}
			b.state["servers"] = append(Arr(b.state["servers"]), x)
			ids[Str(x["id"])] = true
			srv++
		}
		if sel := Str(bk["selectedServerId"]); sel != "" && ids[sel] && b.serverByID(Str(b.state["selectedServerId"])) == nil {
			b.state["selectedServerId"] = sel
		}
		b.fixSelection()
		b.mu.Unlock()
		b.healRefs() // серверы могли прийти с другими id: наборы и программы находят их по отпечатку
		if subs > 0 || srv > 0 {
			d := fmt.Sprintf("серверы: +%d", srv)
			if subs > 0 {
				d += fmt.Sprintf(", подписки: +%d", subs)
			}
			done = append(done, d)
		}
	}
	b.saveAndPush()
	b.reconnectIfOn(600, "импортированы настройки")
	b.Log("Настройки импортированы: " + OrS(strings.Join(done, ", "), "ничего нового") + ".")
	return M{"done": ToL(done)}, nil
}

// под mu
func (b *Backend) fixSelection() {
	if b.serverByID(Str(b.state["selectedServerId"])) == nil {
		b.state["selectedServerId"] = nil
		if l := b.servers(); len(l) > 0 {
			b.state["selectedServerId"] = l[0]["id"]
		}
	}
}

func (b *Backend) PanelRules() M {
	b.mu.Lock()
	defer b.mu.Unlock()
	p := Obj(b.state["profile"])
	ids := byID(b.servers())
	set := b.settings()
	group := func(g string) M {
		r := Obj(Path(p, "rules", g))
		d, i := Arr(r["domains"]), Arr(r["ips"])
		return M{"domains": d[:min(500, len(d))], "ips": i[:min(500, len(i))], "domainsTotal": len(d), "ipsTotal": len(i)}
	}
	final := "direct"
	if Str(set["mode"]) == "global" || Truthy(p["globalProxy"]) {
		final = "proxy"
	}
	binds := L{}
	for _, x := range objs(p["serverBindings"]) {
		name := Str(x["server"])
		if s := ids[name]; s != nil {
			name = Str(s["name"])
		}
		binds = append(binds, M{"match": x["match"], "server": name})
	}
	apps := L{}
	for _, a := range objs(b.state["apps"]) {
		var srv any
		if sv := Str(a["server"]); sv != "" {
			if strings.HasPrefix(sv, "proto:") {
				srv = strings.ToUpper(sv[6:])
			} else if s := ids[sv]; s != nil {
				srv = s["name"]
			} else {
				srv = "—"
			}
		}
		apps = append(apps, M{"exe": a["exe"], "mode": a["mode"], "server": srv})
	}
	return M{"name": p["name"], "mode": set["mode"], "globalProxy": Truthy(p["globalProxy"]), "final": final, "order": p["routeOrder"],
		"groups": M{"direct": group("direct"), "proxy": group("proxy"), "block": group("block")}, "bindings": binds, "apps": apps,
		"zapretDirect": M{"exes": ToL(b.zd[0]), "domains": ToL(b.zd[1][:min(300, len(b.zd[1]))]), "domainsTotal": len(b.zd[1]), "ips": ToL(b.zd[2])}}
}

func (b *Backend) SetVia(serverID, viaID string) error {
	b.mu.Lock()
	srv := b.serverByID(serverID)
	if srv == nil {
		b.mu.Unlock()
		return errors.New("Сервер не найден")
	}
	if viaID != "" {
		if viaID == serverID {
			b.mu.Unlock()
			return errors.New("Сервер не может быть мостом сам для себя")
		}
		if b.serverByID(viaID) == nil {
			b.mu.Unlock()
			return errors.New("Мост не найден")
		}
		old := srv["via"]
		srv["via"] = viaID
		if _, err := ChainOf(srv, byID(b.servers()), 8); err != nil {
			srv["via"] = old
			b.mu.Unlock()
			return err
		}
	} else {
		delete(srv, "via")
	}
	b.mu.Unlock()
	b.saveAndPush()
	b.reconnectIfOn(400, "изменился мост")
	return nil
}

func (b *Backend) OpenDataFolder() { openPath(b.DataDir) }

// OpenLicenses — папка с лицензиями рядом с программой.
func (b *Backend) OpenLicenses() error {
	dir := filepath.Join(b.RootDir, "licenses")
	if !exists(dir) {
		return errors.New("Папки licenses рядом с программой нет. Лицензия ядра — в его репозитории: https://github.com/parewes/uniconnect-core")
	}
	openPath(dir)
	return nil
}

// ResetAll — отключиться, убрать всё, что меняли в системе, и стереть настройки (ядро и журнал остаются).
func (b *Backend) ResetAll(o M) bool {
	b.stopReconnect()
	b.mu.Lock()
	b.settings()["guard"] = normalizeGuard(nil) // иначе отключение поставит блокировку программ, а снять её будет некому
	b.mu.Unlock()
	b.op.Lock()
	b.disconnectLocked()
	b.op.Unlock()
	b.unseal()
	b.releaseGap()
	waitGuard(b.guardFirewall(false))
	_ = b.kill.Release(true)
	b.zapret.Shutdown()
	b.tg.close()
	if isAutostart() {
		exe, _ := os.Executable()
		if err := setAutostart(false, exe); err != nil {
			b.Log("Сброс: автозапуск не убран: " + err.Error())
		}
	}
	if isBootStart() {
		exe, _ := os.Executable()
		if err := setBootStart(false, exe, b.DataDir, b.RuntimeDir); err != nil {
			b.Log("Сброс: запуск до входа в систему не убран: " + err.Error())
		}
	}
	b.quality.clear() // и из памяти, иначе история запишется снова
	b.smart.forget()
	b.pushQuality()
	entries, _ := os.ReadDir(b.DataDir)
	for _, e := range entries {
		if e.Name() == "server.log" || (!Truthy(o["withDownloads"]) && e.Name() == "zapret-bundle") {
			continue
		}
		if err := os.RemoveAll(filepath.Join(b.DataDir, e.Name())); err != nil {
			b.Log("Сброс: не удалось удалить " + e.Name() + ": " + err.Error())
		}
	}
	b.mu.Lock()
	secret := b.state["apiSecret"]
	b.mu.Unlock()
	_ = saveJSON(b.file(), M{"apiSecret": secret})
	b.mu.Lock()
	b.pings, b.pingAt, b.pingHow, b.health, b.autoBad, b.tunBroken, b.killArmed = M{}, M{}, M{}, M{}, map[string]time.Time{}, false, false
	b.mu.Unlock()
	b.stopTimers()
	b.Init()
	b.Log("Полный сброс: настройки, серверы, подписки и WARP удалены. Ядро оставлено.")
	b.pushState()
	return true
}

func (b *Backend) Shutdown() {
	b.quitting.Store(true)
	blocked := b.guardFirewall(true) // до остановки ядра: после выхода из программы ставить блокировку уже некому
	b.dropProxy()                    // раньше всего остального: при выключении Windows даёт несколько секунд и завершает программу силой
	waitGuard(blocked)
	b.stopReconnect()
	b.stopTimers()
	b.stats.Stop()
	b.quality.save()
	b.zapret.Shutdown()
	b.op.Lock()
	b.disconnectLocked()
	b.op.Unlock()
	b.unseal()
	b.tg.close()
	_ = b.kill.Release(true)
}

func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return u.Hostname()
}

var _ = runtime.GOOS

// IsAdmin — запущена ли программа с правами администратора (root).
func IsAdmin() bool { return isAdmin() }
