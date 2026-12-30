package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

const apiPortDefault = 9090 // постоянный порт: открытая вкладка панели переживает переподключение

var tunOffHint = map[string]string{
	"win32":  "Приложение запущено без прав администратора: TUN отключён, работает только системный прокси.",
	"darwin": "Режиму TUN нужны права: нажмите «Разрешить TUN» на главной (один раз, нужен пароль macOS). Пока работает системный прокси.",
	"linux":  "Режиму TUN нужны права: нажмите «Разрешить TUN» на главной (один раз, нужен пароль). Пока работает системный прокси.",
}

// ---------- TLS-отпечаток как у браузера по умолчанию ----------

var fpChoices = []string{"chrome", "firefox", "edge", "safari", "ios", "android", "randomized"}

func fpForBrowser(id string) (string, string) {
	s := strings.ToLower(id)
	rules := []struct{ re, fp, name string }{
		{`msedge|microsoft[- ]?edge|com\.microsoft\.edgemac|appx90nv`, "edge", "Microsoft Edge"},
		{`firefox|librewolf|waterfox|zen|floorp|mozilla`, "firefox", "Firefox"},
		{`safari|com\.apple\.`, "safari", "Safari"},
		{`yandex`, "chrome", "Яндекс Браузер"}, {`brave`, "chrome", "Brave"}, {`opera`, "chrome", "Opera"}, {`vivaldi`, "chrome", "Vivaldi"},
		{`chrom|google`, "chrome", "Google Chrome"},
	}
	for _, r := range rules {
		if s != "" && regexp.MustCompile(r.re).MatchString(s) {
			return r.fp, r.name
		}
	}
	return "chrome", "не определён (Chrome — самый частый)"
}

func (b *Backend) BrowserFingerprint() M {
	b.mu.Lock()
	c := b.fpCache
	b.mu.Unlock()
	if c == nil {
		id := defaultBrowserID()
		fp, name := fpForBrowser(id)
		c = M{"fp": fp, "name": name, "id": id}
		b.mu.Lock()
		if b.fpCache == nil {
			b.fpCache = c
		}
		c = b.fpCache
		b.mu.Unlock()
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return CopyM(c)
}

func (b *Backend) ResetFingerprint() { b.mu.Lock(); b.fpCache = nil; b.mu.Unlock() }

func applyFingerprint(servers []M, mode, browserFp string) []M {
	if mode == "" || mode == "server" {
		return servers
	}
	fp := mode
	if mode == "auto" {
		fp = browserFp
	}
	if !slices.Contains(fpChoices, fp) {
		return servers
	}
	out := make([]M, len(servers))
	for i, x := range servers {
		out[i] = x
		if st := Obj(x["shadowTls"]); st != nil {
			out[i] = Merge(CopyM(x), M{"shadowTls": Merge(CopyM(st), M{"fp": fp})})
		} else if s := Obj(x["stream"]); s != nil && (Str(s["security"]) == "tls" || Str(s["security"]) == "reality") {
			out[i] = Merge(CopyM(x), M{"stream": Merge(CopyM(s), M{"fp": fp})})
		}
	}
	return out
}

// ---------- подключение ----------

func copyList(list []M) []M {
	out := make([]M, len(list))
	for i, x := range list {
		out[i] = CopyM(x)
	}
	return out
}

type effective struct {
	server  M
	servers []M
	via     M
	note    string
	group   M   // своя группа «Авто», если выбрана она
	members []M // её участники
}

// под mu: выходной сервер с учётом кнопки WARP
func (b *Backend) effective() (*effective, error) {
	// копии: конфиг собирается без замка, а подписки и окно в это время могут менять серверы
	list := copyList(withoutGroups(b.servers()))
	ids := byID(list)
	sel := b.serverByID(Str(b.state["selectedServerId"]))
	if sel == nil {
		return nil, errors.New("Сначала добавьте и выберите сервер на вкладке «Серверы».")
	}
	if c := ids[Str(sel["id"])]; c != nil {
		sel = c
	} else {
		sel = CopyM(sel)
	}
	var grp M
	var members []M
	if isAutoGroup(sel) {
		for _, m := range b.groupMembers(sel) {
			if c := ids[Str(m["id"])]; c != nil {
				members = append(members, c)
			}
		}
		if len(members) == 0 {
			return nil, errors.New("В группе «" + Str(sel["name"]) + "» не осталось серверов. Откройте «Мосты и WARP» и добавьте их заново.")
		}
		grp, sel = sel, members[0]
	}
	w := Obj(b.settings()["warp"])
	if !Truthy(w["on"]) || Truthy(sel["warp"]) {
		return &effective{server: sel, servers: list, group: grp, members: members}, nil
	}
	var warp M
	for _, x := range list {
		if Truthy(x["warp"]) {
			warp = x
			break
		}
	}
	if warp == nil {
		return nil, errors.New("WARP включён, но не настроен. Выключите его или зарегистрируйте на вкладке «Мосты и WARP».")
	}
	repl := func(via any) ([]M, M) {
		out := make([]M, len(list))
		var w2 M
		for i, x := range list {
			out[i] = x
			if Str(x["id"]) == Str(warp["id"]) {
				w2 = CopyM(warp)
				if via == nil {
					delete(w2, "via")
				} else {
					w2["via"] = via
				}
				out[i] = w2
			}
		}
		return out, w2
	}
	if Str(w["mode"]) == "solo" {
		srv, ws := repl(nil)
		return &effective{server: ws, servers: srv, note: "WARP напрямую, без выбранного сервера."}, nil
	}
	if Str(sel["protocol"]) == "amneziawg" {
		return nil, errors.New("AmneziaWG нельзя использовать как мост для WARP. Выберите другой сервер или режим «Только WARP».")
	}
	srv, ws := repl(sel["id"])
	return &effective{server: ws, servers: srv, via: sel, note: fmt.Sprintf("WARP через сервер «%s».", sel["name"])}, nil
}

func (b *Backend) SetWarp(on any, mode any) (M, error) {
	b.mu.Lock()
	cur := Obj(b.settings()["warp"])
	// on=false — это «выключить», а не «оставить как было»: Or(false, …) раньше возвращал старое true,
	// и WARP нельзя было выключить ни на главной, ни во вкладке
	nextOn := cur["on"]
	if on != nil {
		nextOn = Truthy(on)
	}
	next := normalizeWarp(M{"on": nextOn, "mode": Or(mode, cur["mode"])})
	configured := false
	for _, x := range b.servers() {
		if Truthy(x["warp"]) {
			configured = true
		}
	}
	b.mu.Unlock()
	if Truthy(next["on"]) && !configured {
		if _, err := b.RegisterWarp(WarpEndpoints[0]); err != nil { // бросит понятную ошибку, если Cloudflare недоступен
			return nil, err
		}
	}
	b.mu.Lock()
	b.settings()["warp"] = next
	b.mu.Unlock()
	b.saveAndPush()
	b.reconnectIfOn(300, map[bool]string{true: "WARP включён", false: "WARP выключен"}[Truthy(next["on"])])
	return next, nil
}

func (b *Backend) scheduleReconnect(d time.Duration, reason string) {
	b.mu.Lock()
	if b.reconnect != nil {
		b.reconnect.Stop()
	}
	b.reconnect = time.AfterFunc(d, func() {
		b.safe(func() {
			if reason != "" {
				b.Log("Применяю изменения: " + reason)
			}
			_ = b.Connect()
		})
	})
	b.mu.Unlock()
}

func (b *Backend) stopReconnect() {
	b.mu.Lock()
	if b.reconnect != nil {
		b.reconnect.Stop()
	}
	b.mu.Unlock()
}

func (b *Backend) Connect() error {
	b.op.Lock()
	defer b.op.Unlock()
	return b.connectLocked(true)
}

func (b *Backend) Disconnect() {
	b.autoRun.Add(1) // «Отключить» сильнее незавершённых повторов автоподключения
	b.stopReconnect()
	b.killArmed = false // выключили сами: блокировать нечего
	if b.guardOnly() {
		return
	}
	b.onlyGuard.Store(false)
	b.setMainOff(false) // следующее подключение — снова полное
	b.op.Lock()
	defer b.op.Unlock()
	b.disconnectLocked()
	b.unseal()
	b.releaseGap()
	b.releaseKill()
}

// guardOnly — «выключить всё», когда включена защита наборов. VPN и все маршруты выключаются, остальной интернет идёт напрямую, а ядро
// остаётся: без него защищённые сайты в браузере пошли бы напрямую. Выключить и его — значит выключить саму защиту, и это отдельное
// решение человека. true — ядро осталось сторожить.
func (b *Backend) guardOnly() bool {
	b.mu.Lock()
	set := b.settings()
	stay := !b.quitting.Load() && Truthy(set["tun"]) && guardAdmin() && len(b.servers()) > 0 && guardNeedsCore(Obj(set["guard"]), Obj(set["setExtras"]))
	b.mu.Unlock()
	if !stay {
		return false
	}
	if b.onlyGuard.Swap(true) && b.statusState() == "on" {
		return true // уже так
	}
	b.setMainOff(true)
	b.op.Lock()
	defer b.op.Unlock()
	if err := b.connectLocked(true); err != nil {
		b.onlyGuard.Store(false)
		b.Log("Защита без VPN не запустилась: " + strings.SplitN(err.Error(), "\n", 2)[0])
		return false
	}
	b.Log("VPN и маршруты выключены. Ядро продолжает работать: защищённые наборы напрямую не выйдут, остальной интернет идёт как обычно.")
	return true
}

// wake — человек снова включает VPN или маршруты: режим «только защита» закончился.
func (b *Backend) wake() bool { return b.onlyGuard.Swap(false) }

func (b *Backend) setMainOff(v bool) {
	b.mu.Lock()
	b.settings()["mainOff"] = v
	b.mu.Unlock()
	b.save()
}

// keepRoutes — есть маршруты, которые должны работать и без основного подключения.
func (b *Backend) keepRoutes() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	set := b.settings()
	return set["routesKeep"] != false && b.routeCount() > 0 || Truthy(set["warmCore"]) || guardNeedsCore(Obj(set["guard"]), Obj(set["setExtras"])) || b.tgNeedsCore()
}

// Toggle — кнопка на главной: выключает основное подключение; если есть свои маршруты для сервисов и программ,
// они продолжают работать (всё остальное напрямую). Второе нажатие — выключить всё.
// Кнопка — это сам VPN: выключили — сервисы и программы со своим VPN продолжают работать (остальное напрямую),
// нажали ещё раз — VPN снова включён. Выключить совсем всё — «Выключить всё» в карточке маршрутов или в трее.
func (b *Backend) Toggle() error {
	s := b.statusState()
	mainOff := b.mainOffNow()
	if s == "on" && mainOff {
		return b.SetMain(true)
	}
	if s == "on" || s == "connecting" {
		if s == "on" && b.keepRoutes() {
			return b.SetMain(false)
		}
		b.Disconnect()
		return nil
	}
	b.setMainOff(false)
	return b.Connect()
}

// SetMain — основное подключение вкл/выкл; маршруты сервисов при этом не трогаются.
func (b *Backend) SetMain(on bool) error {
	if !on && !b.keepRoutes() {
		b.Disconnect()
		return nil
	}
	if b.wake() { // правила «только защиты» другие: одного переключателя мало
		b.setMainOff(!on)
		return b.Connect()
	}
	if b.statusState() == "on" {
		t0 := time.Now()
		if err := b.switchMain(on); err == nil {
			b.setMainOff(!on)
			b.mu.Lock()
			next := CopyM(b.status)
			b.mu.Unlock()
			next["mainOff"] = !on
			if on {
				next["since"] = time.Now().UnixMilli()
			}
			delete(next, "state")
			b.setStatus("on", next) // окно получает «status» сразу, а не со следующей статистикой
			if _, err := b.syncProxy(); err != nil {
				b.Log("Системный прокси: " + err.Error())
			}
			ms := time.Since(t0).Milliseconds()
			if on {
				b.Log(fmt.Sprintf("VPN включён (за %d мс, без переподключения).", ms))
			} else {
				b.Log(fmt.Sprintf("VPN выключен (за %d мс): всё идёт напрямую, кроме сервисов и программ со своим VPN.", ms))
			}
			return nil
		} else if !errors.Is(err, errNoSwitch) {
			b.Log("Быстрое переключение не удалось (" + err.Error() + "), переподключаюсь.")
		}
	}
	b.setMainOff(!on)
	if on {
		b.Log("VPN включён.")
	} else {
		b.Log("VPN выключен: всё идёт напрямую, кроме сервисов и программ со своим VPN.")
	}
	return b.Connect()
}

var errNoSwitch = errors.New("no switch")

// switchMain — режим ядра через Clash API: Rule (всё как обычно) или Routes (только маршруты, остальное напрямую).
// Открытые соединения закрываются, чтобы программы сразу переподключились по-новому.
func (b *Backend) switchMain(on bool) error {
	b.mu.Lock()
	ok, api := b.mainSwitch, CopyM(b.apiInfo)
	b.mu.Unlock()
	if !ok || api == nil || Int(api["apiPort"]) == 0 {
		return errNoSwitch
	}
	mode := map[bool]string{true: "Rule", false: "Routes"}[on]
	if err := b.clashDo("PATCH", "/configs", `{"mode":"`+mode+`"}`); err != nil {
		return err
	}
	// выключенные ползунком маршруты идут «как всё остальное»: через VPN, когда он включён, иначе напрямую.
	// Открытые соединения не рвём: они доживают по-старому, новые идут по-новому (иначе программы теряют связь).
	follow := map[bool]string{true: "proxy", false: "direct"}[on]
	b.mu.Lock()
	off, sel := b.routesOff(), CopyM(b.routeSel)
	b.mu.Unlock()
	for key, v := range sel {
		if slices.Contains(off, key) {
			if err := b.clashDo("PUT", "/proxies/"+url.PathEscape(PS(v, "tag")), jsonName(follow)); err != nil {
				b.Log("Маршрут " + key + " не переключился: " + err.Error())
			}
		}
	}
	return nil
}

// switchRoutes — ползунки маршрутов без перезапуска: селекторы через API ядра.
// false — какой-то из изменённых маршрутов так не переключить (нужно переподключение).
func (b *Backend) switchRoutes(oldOff, newOff []string) bool {
	b.mu.Lock()
	set := b.settings()
	sel, api, mainOff := CopyM(b.routeSel), CopyM(b.apiInfo), Truthy(set["mainOff"])
	guarded := guardInput(Obj(set["guard"]), Obj(set["setExtras"])) != nil
	b.mu.Unlock()
	if guarded { // какие маршруты выключены, записано в правилах защиты от утечек: нужен новый конфиг
		return false
	}
	if sel == nil || api == nil || Int(api["apiPort"]) == 0 {
		return false
	}
	var changed []string
	for _, k := range uniqStr(append(append([]string{}, oldOff...), newOff...)) {
		if slices.Contains(oldOff, k) != slices.Contains(newOff, k) {
			if sel[k] == nil {
				return false
			}
			changed = append(changed, k)
		}
	}
	follow := map[bool]string{true: "direct", false: "proxy"}[mainOff]
	for _, k := range changed {
		target := PS(sel, k, "target")
		if slices.Contains(newOff, k) {
			target = follow
		}
		if b.clashDo("PUT", "/proxies/"+url.PathEscape(PS(sel, k, "tag")), jsonName(target)) != nil {
			return false
		}
	}
	b.mu.Lock()
	n := b.routeCount()
	if Str(b.status["state"]) == "on" {
		b.status["routes"] = n
	}
	b.mu.Unlock()
	if mainOff { // маршрутам мог понадобиться прокси или, наоборот, стать не нужен
		_, _ = b.syncProxy()
	}
	for _, k := range changed {
		what := map[bool]string{true: "выключен", false: "включён"}[slices.Contains(newOff, k)]
		b.Log(fmt.Sprintf("Маршрут %s %s без переподключения.", strings.TrimPrefix(strings.TrimPrefix(k, "set:"), "app:"), what))
	}
	return true
}

func (b *Backend) releaseKill() {
	b.mu.Lock()
	saved := b.state["killSaved"]
	b.mu.Unlock()
	if b.kill.Active() || saved != nil {
		if err := b.kill.Release(false); err != nil {
			b.Log("Аварийное отключение: " + err.Error())
		}
		b.pushState()
	}
}

func (b *Backend) KillSwitchRelease() {
	b.killArmed = false
	b.stopReconnect()
	b.releaseKill()
}

func (b *Backend) cleanupNetwork() { b.dropProxy() }

// prepared — полностью собранная конфигурация. Пока её не запустили, работающее подключение не меняется.
type prepared struct {
	tun        bool
	slot       int // имя и адрес адаптера TUN
	data       []byte
	warnings   []string
	notes      []string // строки журнала, которые верны только после запуска
	meta       M
	secret     string
	lan        bool
	zd         [3][]string
	resolved   map[string][]string
	mainSwitch bool
	routeSel   M
	autoNames  []string
	hot        *hotSel
	tg         *tgOpts        // Telegram идёт через WebSocket (nil — нет)
	past       []netip.Prefix // сети, которые идут мимо адаптера (live.go)
	adaptive   bool           // в ядре работает и модуль «Запрета» (zapret_own.go)
}

// liveConn — работающее подключение: к нему возвращаемся, если новая конфигурация не запустилась.
type liveConn struct {
	prep     *prepared
	status   M
	selected string
	mainOff  bool
	sel      map[string]string // что переключили через API уже после запуска
	mode     string
}

// liveSnapshot — nil, если ядро не работает.
func (b *Backend) liveSnapshot() *liveConn {
	if !b.core.Running() {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.live == nil || Str(b.status["state"]) != "on" {
		return nil
	}
	return &liveConn{prep: b.live, status: CopyM(b.status), selected: b.liveSelected, mainOff: Truthy(b.status["mainOff"])}
}

// stopCoreLocked — остановить ядро и дождаться, пока Windows уберёт адаптер (под op).
func (b *Backend) stopCoreLocked() {
	b.mu.Lock()
	b.ports, b.apiInfo, b.httpPort, b.live = nil, nil, 0, nil
	if b.watchdog != nil {
		b.watchdog.Stop()
	}
	hadTun := Truthy(b.status["tun"])
	b.mu.Unlock()
	b.stats.Reset()
	b.core.Stop()
	if hadTun && isWindows { // адаптер wintun удаляется не сразу: ждём, пока он пропадёт (обычно доли секунды)
		name := tunNames[b.tunSlot%len(tunNames)]
		for t0 := time.Now(); time.Since(t0) < 1500*time.Millisecond; time.Sleep(100 * time.Millisecond) {
			if _, err := net.InterfaceByName(name); err != nil {
				break
			}
		}
	}
}

func (b *Backend) disconnectLocked() {
	if b.statusState() != "off" {
		waitGuard(b.guardFirewall(true)) // сначала блокировка, потом остановка ядра: без просвета напрямую
	}
	b.stopCoreLocked()
	b.cleanupNetwork()
	b.setStatus("off", nil)
}

// с этим кодом Windows закрывает программы при выключении, перезагрузке и выходе пользователя (DBG_TERMINATE_PROCESS)
const coreEndedByWindows = 0x40010004

func (b *Backend) onCoreExit(code int, tail []string) {
	if b.statusState() != "on" {
		return
	}
	b.mu.Lock()
	wasTun, mainOff := Truthy(b.status["tun"]), Truthy(b.status["mainOff"])
	ks := Truthy(b.settings()["killSwitch"])
	b.mu.Unlock()
	// Windows завершает сеанс и сама закрыла ядро: это не сбой. Прокси и блокировку в такой момент ставить нельзя: они
	// остались бы после перезагрузки. Если выключение отменили, подключаемся снова.
	pause := time.Duration(0)
	if uint32(code) == coreEndedByWindows {
		pause = 20 * time.Second
	}
	// Первым делом закрываем прямой выход: адаптера уже нет, и программы пошли бы напрямую. Фильтры встают сразу, а брандмауэру
	// «Аварийного отключения» нужна секунда, поэтому он вступает, только если VPN не поднялся или фильтры не встали.
	protect := pause == 0 && !b.quitting.Load() && (b.gapMatters(wasTun, mainOff) || ks && isWindows && !mainOff)
	closed := protect && b.holdGap()
	block := func() {
		if !ks || !protect {
			return
		}
		if err := b.kill.Engage("ядро VPN остановилось"); err != nil {
			b.Log("Аварийное отключение не сработало: " + err.Error())
		}
		b.pushState()
	}
	if !closed {
		block()
	}
	byLive := pause == 0 && time.Since(time.UnixMilli(b.liveAt.Load())) < liveCrash
	if byLive {
		b.liveOff.Store(true)
		b.Log("Ядро остановилось сразу после смены настроек на ходу: до перезапуска программы буду менять их с перезапуском ядра.")
	}
	t := strings.Join(tail[max(0, len(tail)-6):], "\n")
	msg := fmt.Sprintf("Ядро UniConnect Core остановилось, код %d.", code)
	if t != "" {
		msg += "\n" + t
	}
	b.Log(msg)
	b.cleanupNetwork()
	if b.quitting.Load() {
		return
	}
	if time.Since(time.UnixMilli(b.launchedAt.Load())) > steady { // иначе третье падение за неделю работы оставило бы без VPN
		b.autoRetries, b.tunRetries = 0, 0
	}
	if b.autoRetries < 2 {
		b.autoRetries++
		if wasTun && reAdapterBusy.MatchString(strings.Join(tail, "\n")) && b.tunRetries < 2 {
			b.tunRetries++
			b.tunSlot = (b.tunSlot + 1) % len(tunNames)
			b.Log("Адрес или имя адаптера TUN заняты: переподключаюсь с другим адресом и именем адаптера, TUN остаётся включённым.")
		} else if wasTun && pause == 0 && b.autoRetries > 1 && time.Since(time.UnixMilli(b.launchedAt.Load())) < tunProved && !byLive && !ks {
			// второй раз подряд сразу после запуска. С первого раза не отказываемся: без TUN программы показали бы настоящий IP,
			// а «Аварийное отключение» обещает, что его не покажут вовсе
			b.tunBroken = true
		}
		b.Log(fmt.Sprintf("Пробую восстановить подключение автоматически (попытка %d из 2)…", b.autoRetries))
		b.setStatus("connecting", nil)
		run := b.autoRun.Load()
		go b.safe(func() {
			time.Sleep(pause)
			b.op.Lock()
			defer b.op.Unlock()
			// пока ждали очереди, подключение уже подняли или пользователь нажал «Отключить»
			if b.quitting.Load() || b.statusState() == "on" || b.autoRun.Load() != run {
				return
			}
			_ = b.connectLocked(false)
		})
		return
	}
	e := fmt.Sprintf("Ядро UniConnect Core неожиданно остановилось (код %d).", code)
	if t != "" {
		e += "\n\nПоследние строки лога:\n" + t
	}
	if ks && protect { // с состоянием «error» фильтры снимутся: к этому времени должен стоять брандмауэр
		run := b.autoRun.Load()
		b.setStatus("connecting", nil)
		block()
		if b.quitting.Load() || b.autoRun.Load() != run || b.statusState() != "connecting" { // пользователь отключил VPN или подключился сам
			b.releaseKill()
			return
		}
	}
	b.setStatus("error", M{"error": e + "\n\nОткройте «Диагностику» на главной: она покажет, что именно мешает."})
}

// launch — запустить собранную конфигурацию (ядро к этому моменту остановлено) и сделать её текущей.
func (b *Backend) launch(p *prepared) error {
	cfgPath := filepath.Join(b.core.Dir, "config-uniconnect.json")
	if err := os.WriteFile(cfgPath, p.data, 0o644); err != nil {
		return err
	}
	b.tunSlot = p.slot
	b.configureTg(p)
	b.liveAt.Store(0)
	b.launchedAt.Store(time.Now().UnixMilli())
	if err := b.core.Start(cfgPath, Int(p.meta["apiPort"])); err != nil {
		return err
	}
	b.adopt(p)
	return nil
}

// rollback — новая конфигурация не запустилась: возвращаем прежнюю вместе с тем, что в ней уже было переключено.
func (b *Backend) rollback(old *liveConn, cause error) bool {
	b.core.Stop()
	b.Log("Новая конфигурация не запустилась, возвращаю прежнюю.")
	if err := b.launch(old.prep); err != nil {
		b.Log("Прежняя конфигурация тоже не запустилась: " + strings.SplitN(err.Error(), "\n", 2)[0])
		b.core.Stop()
		return false
	}
	for tag, name := range old.sel {
		if err := b.clashDo("PUT", "/proxies/"+url.PathEscape(tag), jsonName(name)); err != nil {
			b.Log("Прежний выбор «" + tag + "» не восстановлен: " + err.Error())
		}
	}
	if old.mode != "" {
		_ = b.clashDo("PATCH", "/configs", `{"mode":"`+old.mode+`"}`)
	}
	b.mu.Lock()
	b.settings()["mainOff"] = old.mainOff
	if b.serverByID(old.selected) != nil { // на экране должен быть тот сервер, через который трафик идёт на самом деле
		b.state["selectedServerId"] = old.selected
	}
	b.liveSelected = old.selected
	b.mu.Unlock()
	b.keepOld(old, cause)
	b.startWatchdog()
	b.saveAndPush()
	return true
}

// keepOld — статус «подключено» с пометкой, почему новые настройки не применились.
func (b *Backend) keepOld(old *liveConn, cause error) {
	b.mu.Lock()
	st := CopyM(b.status)
	b.mu.Unlock()
	if Str(st["state"]) != "on" {
		st = CopyM(old.status)
	}
	delete(st, "state")
	delete(st, "applying")
	st["notApplied"] = strings.SplitN(cause.Error(), "\n", 2)[0]
	b.setStatus("on", st)
}

const proxyOffNote = "работает только локальный прокси"

// localOnlyNote — предупреждение, что без TUN и системного прокси программы через VPN сами не пойдут.
func localOnlyNote(tunWanted, tun, sysProxy bool) string {
	switch {
	case tun || sysProxy:
		return ""
	case tunWanted:
		return "TUN сейчас недоступен, а системный прокси выключен: " + proxyOffNote + ". Включите «Системный прокси» на главной, чтобы трафик пошёл через VPN."
	}
	return "TUN и системный прокси выключены: " + proxyOffNote + " (SOCKS и HTTP на 127.0.0.1). Включите один из них на главной, чтобы трафик пошёл через VPN."
}

func (b *Backend) connectLocked(manual bool) error { return b.connectTry(manual, 0) }

// connectTry — подключение или смена конфигурации. Если VPN уже работает, ядро принимает новую конфигурацию на ходу
// (live.go). Когда так нельзя, она сначала проверяется ядром, и только потом старое ядро останавливается: соединения рвутся,
// но напрямую в эти секунды никто не выходит. Не запустилась новая — возвращается прежняя.
func (b *Backend) connectTry(manual bool, depth int) (err error) {
	t0 := time.Now()
	old := b.liveSnapshot()
	gen := b.hotGen.Load()
	renew := b.renewNext.Swap(false) && old != nil // сервер завис: соединиться со всеми заново
	applied := false                               // сменили на ходу, ядро не останавливалось
	swapped := false                               // старое ядро уже остановлено
	delegated := false                             // итог уже обработал повторный вызов
	if old == nil {
		b.disconnectLocked()
	}
	if manual {
		b.autoRetries, b.tunRetries = 0, 0
	}
	if old == nil {
		b.setStatus("connecting", nil)
	} else {
		st := CopyM(old.status)
		delete(st, "state")
		delete(st, "notApplied")
		st["applying"] = true
		b.setStatus("on", st)
	}
	defer func() {
		if err == nil || delegated {
			return
		}
		if old != nil && !swapped && b.core.Running() {
			b.Log("Новые настройки не применены, продолжает работать прежняя конфигурация: " + err.Error())
			b.keepOld(old, err)
			return
		}
		if old != nil && swapped && b.rollback(old, err) {
			b.Log("Причина: " + err.Error())
			return
		}
		b.stopCoreLocked()
		b.cleanupNetwork()
		b.Log("Ошибка подключения: " + err.Error())
		b.mu.Lock()
		ks := Truthy(b.settings()["killSwitch"])
		b.mu.Unlock()
		if ks && b.killArmed {
			if e := b.kill.Engage("VPN не подключился"); e != nil {
				b.Log("Аварийное отключение не сработало: " + e.Error())
			}
			b.pushState()
		}
		b.setStatus("error", M{"error": err.Error()})
	}()
	if !b.core.Installed() {
		return errNoCore
	}
	b.healRefs()
	b.mu.Lock()
	eff, err := b.effective()
	if err != nil {
		b.mu.Unlock()
		return err
	}
	set := CopyM(b.settings())
	selected := Str(b.state["selectedServerId"])
	b.mu.Unlock()
	if _, err := PickCore(eff.server, byID(eff.servers), "auto", map[string]bool{"uni": true}); err != nil {
		return err
	}
	var warnings []string
	if eff.note != "" {
		warnings = append(warnings, eff.note)
	}
	b.admin = isAdmin()
	tun := Truthy(set["tun"])
	if tun && !(b.admin || (!isWindows && tunRightsReady(b.core.Bin()))) {
		tun = false
		warnings = append(warnings, OrS(tunOffHint[osName], tunOffHint["linux"]))
	}
	if tun && b.tunBroken {
		tun = false
		warnings = append(warnings, "TUN в этой сессии вызвал падение ядра и отключён. Работает системный прокси.")
	}
	sysProxy := Truthy(set["systemProxy"])
	type step struct {
		tun, onlyIfBusy bool
		fallback        string
	}
	plan := []step{{tun: tun}}
	if tun {
		for i := 1; i < len(tunNames); i++ {
			plan = append(plan, step{tun: true, onlyIfBusy: true, fallback: "Адрес или имя адаптера TUN заняты (другим VPN или адаптером после прошлого запуска): пробую другой адрес и имя адаптера."})
		}
		if sysProxy && !(Truthy(set["killSwitch"]) && b.killArmed) { // VPN уже работал, и мимо него ничего уйти не должно: без TUN ушло бы
			plan = append(plan, step{tun: false, fallback: "TUN не запустился, подключаюсь через системный прокси."})
		}
	}
	var st *prepared
	var lastErr error
	for _, s := range plan {
		if s.onlyIfBusy && !(lastErr != nil && reAdapterBusy.MatchString(lastErr.Error())) {
			continue
		}
		if tun && !s.tun && old != nil && old.prep.tun {
			continue // TUN только что работал: вернёмся к прежней конфигурации, а не перейдём молча на прокси
		}
		slot := b.tunSlot
		if s.onlyIfBusy {
			slot = (b.tunSlot + 1) % len(tunNames)
			time.Sleep(time.Second)
		}
		if s.fallback != "" {
			b.Log(s.fallback)
			warnings = append(warnings, s.fallback)
		}
		var p *prepared
		p, lastErr = b.prepareCore(s.tun, slot, eff, set)
		if lastErr != nil && old != nil && !swapped {
			return lastErr // старое ядро ещё работает: просто остаёмся на нём
		}
		if lastErr == nil && old != nil && !swapped {
			// пока собирали конфиг, в работающем ядре что-то переключили (сервер, маршрут): собираем заново
			stale := func() bool { return b.hotGen.Load() != gen && depth < 3 }
			if stale() {
				delegated = true
				b.renewNext.Store(renew)
				return b.connectTry(manual, depth+1)
			}
			why := b.applyLive(old, p, renew)
			if why == nil {
				b.mu.Lock()
				b.liveSelected = selected
				b.mu.Unlock()
				if stale() { // и во время применения тоже: новый конфиг мог вернуть прежний выбор
					delegated = true
					return b.connectTry(manual, depth+1)
				}
				st, applied = p, true
				break
			}
			gone := errors.Is(why, errCoreGone)
			if !gone {
				if lastErr = b.checkConfig(p.data); lastErr != nil {
					return lastErr
				}
				if stale() {
					delegated = true
					return b.connectTry(manual, depth+1)
				}
			}
			for i := 0; gone && i < 40 && b.statusState() == "on"; i++ { // onCoreExit сначала приберёт за упавшим ядром
				time.Sleep(50 * time.Millisecond)
			}
			b.mu.Lock()
			old.sel, old.mode, old.selected = b.selNow, b.modeNow, OrS(b.liveSelected, old.selected)
			if !gone {
				old.status, old.mainOff = CopyM(b.status), Truthy(b.status["mainOff"])
			}
			b.mu.Unlock()
			swapped = true
			note := "Перезапускаю ядро: " + restartWhy(why) + "."
			if b.gapMatters(old.prep.tun, old.mainOff) && b.holdGap() {
				note += " На эти секунды прямой выход закрыт, настоящий IP не виден."
			}
			b.Log(note)
			b.setStatus("connecting", M{"swap": true, "tun": old.prep.tun, "serverName": old.status["serverName"], "since": old.status["since"], "mainOff": old.mainOff})
			b.stopCoreLocked()
		}
		if lastErr == nil {
			lastErr = b.launch(p)
		}
		if lastErr == nil {
			st = p
			break
		}
		how := ""
		if s.tun {
			how = ", TUN"
		}
		b.Log(fmt.Sprintf("Попытка не удалась (UniConnect Core%s): %s", how, strings.SplitN(lastErr.Error(), "\n", 2)[0]))
		b.core.Stop()
		if s.tun && old == nil && (s.onlyIfBusy || !reAdapterBusy.MatchString(lastErr.Error())) {
			b.tunBroken = true // если раньше TUN работал, виноват новый конфиг, а не TUN: его не отключаем
		}
	}
	if st == nil {
		return lastErr
	}
	for _, n := range st.notes {
		b.Log(n)
	}
	warnings = append(warnings, st.warnings...)
	if n := localOnlyNote(Truthy(set["tun"]), st.tun, sysProxy); n != "" {
		warnings = append(warnings, n)
	}
	httpPort, socksPort := Int(st.meta["httpPort"]), Int(st.meta["socksPort"])
	b.mu.Lock()
	needProxy := b.proxyNeeded(set, st.tun)
	b.mu.Unlock()
	if needProxy && httpPort > 0 {
		note, err := b.takeProxy(httpPort, socksPort)
		if err != nil {
			warnings = append(warnings, "Системный прокси не включился: "+err.Error())
		} else if note != "" {
			warnings = append(warnings, note)
		}
	} else {
		b.dropProxy()
	}
	if st.lan && httpPort > 0 {
		addr := "IP этого компьютера"
		if l := lanAddresses(); len(l) > 0 {
			addr = l[0]
		}
		fw := ""
		if isWindows {
			fw = " Windows"
		}
		warnings = append(warnings, fmt.Sprintf("LAN: другие устройства сети могут подключаться к %s:%d (HTTP) или :%d (SOCKS). Разрешите порты в брандмауэре%s.", addr, httpPort, socksPort, fw))
	}
	how := "только локальный прокси"
	if st.tun {
		how = "TUN"
	} else if sysProxy {
		how = "системный прокси"
	}
	name := Str(eff.server["name"])
	via := ""
	if eff.via != nil {
		via = fmt.Sprintf(" через «%s»", eff.via["name"])
		name = fmt.Sprintf("%s через %s", eff.server["name"], eff.via["name"])
	}
	b.mu.Lock()
	steps := b.lastSteps
	if !applied {
		b.lastConnectMs = time.Since(t0).Milliseconds()
	}
	b.liveSelected = selected
	b.mu.Unlock()
	if steps != "" {
		steps = " (" + steps + " с)"
	}
	shown := Str(eff.server["name"])
	if eff.group != nil {
		shown = Str(eff.group["name"]) + "» (группа, начинает с «" + shown
		via += ")"
	}
	if applied {
		b.Log(fmt.Sprintf("Изменения применены за %.1f с%s: VPN и маршруты продолжали работать.", time.Since(t0).Seconds(), steps))
	} else {
		b.Log(fmt.Sprintf("Подключено за %.1f с%s: «%s»%s, ядро UniConnect Core, %s", time.Since(t0).Seconds(), steps, shown, via, how))
	}
	b.killArmed = true
	b.releaseKill()
	b.mu.Lock()
	mainOff, routes := Truthy(set["mainOff"]), b.routeCount()
	b.mu.Unlock()
	if mainOff {
		b.Log(fmt.Sprintf("Основное выключено, маршрутов через VPN: %d. Остальное — напрямую.", routes))
	}
	if eff.group != nil {
		name = Str(eff.group["name"])
	}
	b.mu.Lock()
	hs := b.hot
	var sf M
	if hs != nil {
		sf = hs.statusFor(hs.cur)
	}
	b.mu.Unlock()
	if Truthy(sf["autoPick"]) {
		name = "Авто-выбор"
	}
	since := any(time.Now().UnixMilli())
	if old != nil && old.mainOff == mainOff && old.status["since"] != nil { // VPN не выключали: отсчёт продолжается
		since = old.status["since"]
	}
	b.setStatus("on", Merge(M{"since": since, "warnings": ToL(warnings), "tun": st.tun, "sysProxy": sysProxy, "serverName": name, "mainOff": mainOff, "routes": routes}, sf))
	b.startWatchdog()
	if applied && b.hotGen.Load() != gen { // переключили что-то в последний миг: статус и конфиг ещё раз сверятся с выбором
		b.scheduleReconnect(500*time.Millisecond, "")
	}
	return nil
}

// checkConfig — ядро проверяет новый конфиг отдельным процессом, работающее подключение при этом не трогается.
func (b *Backend) checkConfig(data []byte) error {
	file := filepath.Join(b.core.Dir, "config-next.json")
	if err := os.WriteFile(file, data, 0o644); err != nil {
		return err
	}
	defer os.Remove(file)
	return b.core.Test(file)
}

// под mu
func (b *Backend) resolveApps(apps []M, servers []M) []M {
	ids := byID(servers)
	out := []M{}
	for _, a := range apps {
		sv := Str(a["server"])
		if sv == "" {
			out = append(out, a)
			continue
		}
		id := ""
		if strings.HasPrefix(sv, "proto:") {
			proto := sv[6:]
			var pool []M
			for _, x := range servers {
				if Str(x["protocol"]) == proto && slices.Contains(EnginesFor(x, ids), "uni") {
					pool = append(pool, x)
				}
			}
			sortByScore(pool, func(x M) float64 {
				if v, ok := b.pings[Str(x["id"])].(int); ok {
					return float64(v)
				}
				return 1e9
			})
			if len(pool) > 0 {
				id = Str(pool[0]["id"])
			} else {
				go b.Log(fmt.Sprintf("%s: нет подходящих серверов %s, использован общий.", a["exe"], strings.ToUpper(proto)))
			}
		} else {
			id = sv // сервер, группа «Авто» или пропавший сервер: генератор сам решит и предупредит
		}
		c := CopyM(a)
		if id != "" {
			c["serverId"] = id
		} else {
			delete(c, "serverId")
		}
		out = append(out, c)
	}
	return out
}

var reIPv4 = regexp.MustCompile(`^[0-9.]+$`)

// stepTimer — сколько занял каждый шаг подключения (в журнал, чтобы было видно, что тормозит).
type stepTimer struct {
	at    time.Time
	steps []string
}

func newSteps() *stepTimer { return &stepTimer{at: time.Now()} }

func (t *stepTimer) mark(name string) {
	if d := time.Since(t.at); d >= 150*time.Millisecond {
		t.steps = append(t.steps, fmt.Sprintf("%s %.1f", name, d.Seconds()))
	}
	t.at = time.Now()
}

// prepareCore — собрать конфигурацию целиком. Работающее подключение и состояние программы не меняются:
// всё, что относится к новому ядру, вступает в силу в launch.
func (b *Backend) prepareCore(tun bool, slot int, eff *effective, set M) (*prepared, error) {
	p := &prepared{tun: tun, slot: slot, lan: Truthy(set["lan"])}
	note := func(f string, a ...any) { p.notes = append(p.notes, fmt.Sprintf(f, a...)) }
	tm := newSteps()
	defer func() {
		b.mu.Lock()
		b.lastSteps = strings.Join(tm.steps, ", ")
		b.mu.Unlock()
	}()
	servers, server := eff.servers, eff.server
	if fpMode := OrS(Str(set["tlsFingerprint"]), "auto"); fpMode != "server" {
		fp := ""
		if fpMode == "auto" {
			bf := b.BrowserFingerprint()
			fp = Str(bf["fp"])
			b.mu.Lock()
			logged := b.fpCache["logged"] != nil
			b.fpCache["logged"] = true
			b.mu.Unlock()
			if !logged {
				b.Log(fmt.Sprintf("Маскировка TLS: отпечаток %s (браузер по умолчанию: %s).", bf["fp"], bf["name"]))
			}
		}
		servers = applyFingerprint(servers, fpMode, fp)
		for _, x := range servers {
			if Str(x["id"]) == Str(server["id"]) {
				server = x
			}
		}
	}
	tm.mark("отпечаток TLS")
	servers = b.applyUnblock(servers) // «Разблокировать сервер»
	tm.mark("разблокировка")
	for _, x := range servers {
		if Str(x["id"]) == Str(server["id"]) {
			server = x
		}
	}
	ports := map[int]bool{}
	b.resMu.Lock()
	for p := range b.reserved {
		ports[p] = true
	}
	b.resMu.Unlock()
	own := b.ownPorts() // порты работающего ядра освободятся к запуску нового
	socksPort, err := freePortOr(Int(set["socksPort"]), ports, own)
	if err != nil {
		return nil, err
	}
	ports[socksPort] = true
	httpPort, err := freePortOr(Int(set["httpPort"]), ports, own)
	if err != nil {
		return nil, err
	}
	ports[httpPort] = true
	if socksPort != Int(set["socksPort"]) || httpPort != Int(set["httpPort"]) {
		note("Порты заняты другой программой, использую %d и %d.", socksPort, httpPort)
	}
	// у работающего ядра порт API на ходу не сменить: он остаётся прежним, даже если освободился обычный
	apiStart, probeStart := apiPortDefault, 0
	b.mu.Lock()
	if b.live != nil && Int(b.apiInfo["apiPort"]) > 0 {
		apiStart, probeStart = Int(b.apiInfo["apiPort"]), Int(b.apiInfo["probePort"])
	}
	b.mu.Unlock()
	apiPort, err := freePortOr(apiStart, ports, own)
	if err != nil {
		return nil, err
	}
	ports[apiPort] = true
	if probeStart == 0 {
		probeStart = apiPort + 1
	}
	probePort, err := freePortOr(probeStart, ports, own)
	if err != nil {
		return nil, err
	}
	b.mu.Lock()
	secret := Str(b.state["apiSecret"])
	profile := b.profileWithProviders(CopyM(b.state["profile"])) // + включённые правила провайдеров
	// В режиме «по правилам» VPN и маршруты-ползунки переключаются без перезапуска ядра (режим Clash и селекторы)
	switchable := Str(set["mode"]) == "rules"
	apps := b.resolveApps(b.activeApps(objs(b.state["apps"])), servers)
	sets := b.activeServiceSets(set)
	if switchable {
		apps = b.resolveApps(b.switchApps(objs(b.state["apps"])), servers)
		sets = b.switchServiceSets(set)
	}
	routesOff := b.routesOff()
	zapretOn := Truthy(Path(b.state, "zapret", "enabled"))
	tgExes, tgVPN := tgPrograms(Obj(b.state["zapret"]), apps)

	nApps := len(Arr(b.state["apps"]))
	groupIDs := b.groupTargets()
	extras := Obj(set["setExtras"])
	fake := StrList(b.state["fakeApps"])
	mainOff := Truthy(set["mainOff"])
	b.mu.Unlock()
	// DNS для прямых сайтов: если он по UDP не отвечает из этой сети (например, Яндекс-DNS из-за границы через
	// мобильный интернет), спрашиваем его же по DoT/DoH — см. dnsplan.go
	localDNS, dnsMode := PS(profile, "localDns", "address"), ""
	if t := PS(profile, "localDns", "type"); t == "" || t == "DoU" || t == "udp" {
		var why string
		if dnsMode, why = b.localDNSPlan(localDNS); why != "" {
			b.Log(why)
		}
	}
	// Zapret: его приложения и сайты идут мимо VPN, иначе обход блокировок не при чём
	var zd [3][]string
	if zapretOn {
		zd[0], zd[1], zd[2] = b.zapret.DirectSet()
		have := map[string]bool{}
		for _, a := range apps {
			have[strings.ToLower(Str(a["exe"]))] = true
		}
		for _, e := range zd[0] {
			if !have[strings.ToLower(e)] {
				apps = append(apps, M{"exe": e, "mode": "direct", "zapret": true})
			}
		}
	}
	p.zd = zd
	var tg *TelegramWS
	if len(tgExes) > 0 && b.tg != nil {
		if port, err := b.tg.listen(); err != nil {
			b.Log("Telegram через WebSocket не включился: " + err.Error())
		} else {
			tg, p.tg = &TelegramWS{Port: port, Exes: tgExes, Nets: tgNets(), Domains: tgDomains}, &tgOpts{vpn: tgVPN}
		}
	}
	tm.mark("Zapret")
	mode := set["mode"]
	// кнопка VPN переключает режим Clash «Routes» (всё, что не в маршрутах, — напрямую) / «Rule»
	if mainOff && !switchable { // всё, что не в маршрутах, — напрямую
		mode = "rules"
		profile["globalProxy"] = false
	}
	_ = os.MkdirAll(b.core.Dir, 0o755)
	// адреса серверов заранее: ядро не ждёт DNS при подключении
	var hosts []string
	for _, x := range servers {
		hosts = append(hosts, Str(x["address"]))
		if g := Obj(Path(x, "group", "xray")); g != nil {
			hosts = append(hosts, HostsOf(objs(g["outbounds"]))...)
		}
	}
	var domains []string
	for _, h := range uniqStr(hosts) {
		if h != "" && !reIPv4.MatchString(h) && !strings.Contains(h, ":") {
			domains = append(domains, h)
		}
	}
	domains = domains[:min(120, len(domains))]
	resolved := map[string][]string{}
	var rmu sync.Mutex
	var wg sync.WaitGroup
	for _, h := range domains {
		wg.Add(1)
		go func(h string) {
			defer wg.Done()
			if ips := b.lookup(h, 30*time.Minute, 3*time.Second); len(ips) > 0 { // обычно уже есть после проверки серверов
				rmu.Lock()
				resolved[h] = ips
				rmu.Unlock()
			}
		}(h)
	}
	wg.Wait()
	tm.mark("DNS серверов")
	p.resolved = resolved
	var running []string
	if nApps > 0 {
		running = runningProcesses()
	}
	ipType := Str(set["ipType"])
	if ipType == "auto" && !hasGlobalIPv6() {
		ipType = "ipv4"
	}
	listen := "127.0.0.1"
	if Truthy(set["lan"]) {
		listen = "0.0.0.0"
	}
	in := GenInput{
		Strict: true, Groups: groupIDs, ServiceSets: AllSets(sets, extras), Fake: fake, Profile: profile, Servers: servers, SelectedServerID: Str(server["id"]),
		RouteSwitch: switchable, RoutesOff: routesOff, MainOff: mainOff, Guard: guardInput(Obj(set["guard"]), extras), ServiceVia: b.serviceVia(set, Str(server["id"])),
		Telegram: tg, Apps: ExpandApps(apps, running), Resolved: resolved, RuleSetDir: b.core.RuleSetDir(), Uni: true,
		Settings: M{
			"accessLog": set["accessLog"], "bypassMesh": set["bypassMesh"], "remoteDirect": set["remoteDirect"] != false, "launcherDirect": set["launcherDirect"] != false, "antiCheatDirect": set["antiCheatDirect"] != false, "blockQuic": set["blockQuic"] != false,
			"mode": mode, "ipType": ipType, "logLevel": set["logLevel"],
			"tun":         M{"enabled": tun, "name": tunNames[slot%len(tunNames)]},
			"systemProxy": M{"enabled": true, "socksPort": socksPort, "httpPort": httpPort, "listen": listen},
			"sniffing":    M{"enabled": true, "routeOnly": true, "quic": set["sniffQuic"]},
			"forceDirect": M{"domains": ToL(zd[1]), "ips": ToL(zd[2])},
			"api":         M{"port": apiPort, "secret": secret, "ui": filepath.Base(b.ensureUIRoot())}, "probe": M{"port": probePort}, "excludeAddresses": L{},
		},
	}
	tm.mark("подготовка")
	gen, err := GenerateSingboxConfig(in)
	if err != nil {
		return nil, err
	}
	applyLocalDNS(gen.Config, localDNS, dnsMode)
	setTunAddr := func() {
		for _, ib := range objs(gen.Config["inbounds"]) {
			if Str(ib["type"]) == "tun" {
				a := tunAddrs[slot%len(tunAddrs)]
				addr := L{a[0]}
				if len(Arr(ib["address"])) > 1 {
					addr = append(addr, a[1])
				}
				ib["address"] = addr
			}
		}
	}
	setTunAddr()
	if len(gen.RuleSets) > 0 {
		avail := b.core.EnsureRuleSets(gen.RuleSets, func(t string) { b.Emit("progress", M{"text": t, "p": 0}) })
		b.Emit("progress", nil)
		if len(avail) < len(gen.RuleSets) {
			in.AvailableRuleSets = avail
			if gen, err = GenerateSingboxConfig(in); err != nil {
				return nil, err
			}
			applyLocalDNS(gen.Config, localDNS, dnsMode)
			setTunAddr()
		}
	}
	warnings := []string{"Ядро: UniConnect Core" + map[bool]string{true: " " + b.core.Version(), false: ""}[b.core.Version() != ""]}
	if len(zd[0]) > 0 || len(zd[1]) > 0 {
		warnings = append(warnings, fmt.Sprintf("Zapret: %d приложений и %d доменов идут мимо VPN, чтобы их обработал Zapret.", len(zd[0]), len(zd[1])))
	}
	for _, w := range gen.Warnings {
		if !strings.HasPrefix(w, "TUN: нужны права") {
			warnings = append(warnings, w)
		}
	}
	if Truthy(set["remoteDns"]) {
		if b.core.Has("remote-dns") {
			Obj(gen.Config["route"])["remote_dns"] = true
		} else {
			warnings = append(warnings, "Remote DNS: это ядро передавать имена сайтов серверу не умеет, адреса ищет «Удалённый DNS» через VPN.")
		}
	}
	switch {
	case switchable:
		mainSwitchConfig(gen.Config, mainOff)
	case mainOff:
		mainOffConfig(gen.Config)
	}
	if !switchable {
		keepModes(gen.Config)
	}
	p.mainSwitch = switchable
	if switchable {
		p.routeSel = gen.RouteSel
	}
	// все серверы и группы — в селекторах: смена сервера дальше идёт без переподключения
	b.mu.Lock()
	groups := b.groupList()
	for i := range groups {
		groups[i].g, groups[i].members = CopyM(groups[i].g), copyList(groups[i].members)
	}
	b.mu.Unlock()
	groupID := ""
	if eff.group != nil {
		groupID = Str(eff.group["id"])
	}
	together := OrS(Str(set["autoProtoMode"]), "together") == "together"
	hot := selectionConfig(gen.Config, gen.ServerTags, groups, resolved, Str(server["id"]), groupID, Truthy(set["autoProto"]), in.ServiceVia, b.core.HasBalance(), together, b.poolIDs(), Truthy(set["autoPick"]), set["smartSwitch"] != false)
	b.seedSmart(gen.Config, hot)
	if eff.via != nil || Truthy(Obj(set["warp"])["on"]) {
		hot.ok = false
	}
	autoNames := hot.names[hot.cur]
	switch hot.kinds[hot.cur] {
	case "pool":
		note("Авто-выбор: %d серверов в списке — работает лучший, с упавшего UniConnect уходит сам.", len(autoNames))
	case "group":
		note("Группа «%s»: %s — %s", eff.group["name"], joinNames(autoNames), map[bool]string{true: "работают вместе, при сбое нагрузка уходит на остальные.", false: "работает самый быстрый, при сбое подключение переходит на другой."}[Str(Obj(eff.group["autoGroup"])["mode"]) == "balance" && b.core.HasBalance()])
	case "proto":
		if together && b.core.HasBalance() {
			note("Автовыбор протокола: %s на одном сервере работают вместе — если один отвалится, нагрузка перейдёт на остальные.", joinNames(autoNames))
		} else {
			note("Автовыбор протокола: %s на одном сервере — если текущий перестанет отвечать, подключение перейдёт на другой.", joinNames(autoNames))
		}
	}
	p.autoNames, p.hot = autoNames, hot
	if b.zapret != nil {
		if s := b.zapret.forCore(); s != nil {
			gen.Config["adaptive"], p.adaptive = s, true
		}
	}
	if n := pinServerIPs(gen.Config, resolved); n > 0 {
		note("Адреса серверов подставлены заранее (%d): ядру не нужен DNS, чтобы их найти.", n)
	}
	if p.data, err = json.MarshalIndent(gen.Config, "", "  "); err != nil {
		return nil, err
	}
	tm.mark("конфиг")
	p.warnings, p.meta, p.secret, p.past = warnings, gen.Meta, secret, pastTunnel(gen.Config)
	return p, nil
}

// ownPorts — порты, которые сейчас держит наше же ядро.
func (b *Backend) ownPorts() map[int]bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := map[int]bool{}
	for _, v := range []any{b.ports["socks"], b.ports["http"], b.apiInfo["apiPort"], b.apiInfo["probePort"]} {
		if n := Int(v); n > 0 && b.live != nil {
			out[n] = true
		}
	}
	return out
}

// ---------- автоподключение ----------

func (b *Backend) autoCandidates(exclude []string, mode string) []string {
	b.mu.Lock()
	a := CopyM(Obj(b.settings()["auto"]))
	if mode != "" {
		a["mode"] = mode
	}
	ids := StrList(a["ids"])
	list := b.servers()
	all := byID(list)
	sel := Str(b.state["selectedServerId"])
	var fresh, stale []M
	for _, x := range list {
		id := Str(x["id"])
		in := len(ids) == 0 && !Truthy(x["warp"]) || slices.Contains(ids, id)
		exit, _ := HybridPlan(x, all)
		if !in || slices.Contains(exclude, id) || (len(EnginesFor(x, all)) == 0 && exit == nil) {
			continue
		}
		if t, ok := b.autoBad[id]; ok && time.Since(t) < 5*time.Minute {
			stale = append(stale, x)
		} else {
			fresh = append(fresh, x)
		}
	}
	// предварительный отбор — быстрый (TCP): настоящий отклик через сервер замеряется ниже у пяти лучших,
	// иначе автоподключение поднимало бы отдельное ядро на каждый сервер списка
	exact := Str(b.status["state"]) == "on" && Truthy(Obj(b.settings()["ping"])["exact"])
	b.mu.Unlock()
	idsOf := func(l ...[]M) []string {
		var out []string
		for _, x := range l {
			for _, s := range x {
				out = append(out, Str(s["id"]))
			}
		}
		return out
	}
	if Str(a["mode"]) == "order" {
		rank := func(x M) float64 {
			if len(ids) > 0 {
				return float64(slices.Index(ids, Str(x["id"])))
			}
			return float64(slices.IndexFunc(list, func(y M) bool { return Str(y["id"]) == Str(x["id"]) }))
		}
		sortByScore(fresh, rank)
		sortByScore(stale, rank)
		return idsOf(fresh, stale)
	}
	ms := map[string]int{}
	var mmu sync.Mutex
	jobs := make(chan M)
	var wg sync.WaitGroup
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for x := range jobs {
				v := b.pingOne(x, M{"method": "uni", "timeout": 2500, "attempts": 1, "exact": exact})
				mmu.Lock()
				ms[Str(x["id"])] = v
				mmu.Unlock()
			}
		}()
	}
	for _, x := range fresh {
		jobs <- x
	}
	close(jobs)
	wg.Wait()
	score := func(x M) float64 {
		v, ok := ms[Str(x["id"])]
		switch {
		case !ok:
			return 5e8
		case v < 0:
			return 9e8
		}
		return float64(v)
	}
	sortByScore(fresh, score)
	if Str(a["mode"]) != "selected" || mode != "" {
		var top []M
		for _, x := range fresh {
			if ms[Str(x["id"])] >= 0 && len(top) < 5 {
				top = append(top, x)
			}
		}
		real := map[string]int{}
		var wg2 sync.WaitGroup
		bind := ""
		if b.tunActive() {
			bind = physicalAddress()
		}
		for _, x := range top {
			wg2.Add(1)
			go func(x M) {
				defer wg2.Done()
				b.tempSem <- struct{}{}
				defer func() { <-b.tempSem }()
				v := b.withTempProxy(x, bind, func(port int) int {
					return best(func() int {
						r, err := requestViaProxy(port, udpProbeURL, "GET", nil, "", 5*time.Second)
						if err != nil || r.Status >= 500 {
							return -1
						}
						return max(1, r.Ms)
					}, 2)
				})
				mmu.Lock()
				real[Str(x["id"])] = v
				mmu.Unlock()
			}(x)
		}
		wg2.Wait()
		var head []M
		for _, x := range top {
			if real[Str(x["id"])] >= 0 {
				head = append(head, x)
			}
		}
		sortByScore(head, func(x M) float64 { return float64(real[Str(x["id"])]) })
		if len(head) > 0 {
			inHead := map[string]bool{}
			for _, x := range head {
				inHead[Str(x["id"])] = true
			}
			rest := slices.DeleteFunc(slices.Clone(fresh), func(x M) bool { return inHead[Str(x["id"])] })
			fresh = append(head, rest...)
			b.Log(fmt.Sprintf("Автовыбор: лучший по настоящему запросу через сервер — «%s» (%d мс).", head[0]["name"], real[Str(head[0]["id"])]))
		}
	}
	if Str(a["mode"]) == "selected" {
		if i := slices.IndexFunc(fresh, func(x M) bool { return Str(x["id"]) == sel }); i > 0 && ms[sel] >= 0 {
			x := fresh[i]
			fresh = append([]M{x}, slices.Delete(fresh, i, i+1)...)
		}
	}
	return idsOf(fresh, stale)
}

func (b *Backend) AutoConnect(o M) (string, error) {
	exclude := StrList(o["exclude"])
	mode := Str(o["mode"])
	b.mu.Lock()
	if mode == "" {
		mode = Str(Path(b.settings(), "auto", "mode"))
	}
	if mode == "" {
		mode = "selected"
	}
	sel := Str(b.state["selectedServerId"])
	haveSel := b.serverByID(sel) != nil && !slices.Contains(exclude, sel)
	b.mu.Unlock()
	// «Мой сервер» (режим по умолчанию): подключаемся только к выбранному и никогда
	// не подменяем его другим за спиной пользователя. Не отвечает — честная ошибка.
	if mode == "selected" {
		if !haveSel {
			return "", errors.New("Автоподключение: сервер не выбран. Выберите сервер в списке.")
		}
		if err := b.Connect(); err != nil {
			return "", err
		}
		return sel, nil
	}
	if haveSel { // явный режим «самый быстрый»/«по порядку»: сначала выбранный, потом остальные
		if err := b.Connect(); err == nil {
			return sel, nil
		}
		exclude = append(exclude, sel)
	}
	ids := b.autoCandidates(exclude, Str(o["mode"]))
	if len(ids) == 0 {
		return "", errors.New("Автоподключение: нет подходящих серверов. Добавьте сервер или проверьте список в Настройки → Автоподключение.")
	}
	b.mu.Lock()
	n := 1
	if Truthy(Path(b.settings(), "auto", "failover")) {
		n = 5
	}
	b.mu.Unlock()
	var lastErr error
	for _, id := range ids[:min(n, len(ids))] {
		b.mu.Lock()
		name := id
		if s := b.serverByID(id); s != nil {
			name = Str(s["name"])
		}
		changed := Str(b.state["selectedServerId"]) != id
		b.state["selectedServerId"] = id
		b.mu.Unlock()
		if changed {
			b.saveAndPush()
		}
		if err := b.Connect(); err != nil {
			lastErr = err
			b.mu.Lock()
			b.autoBad[id] = time.Now()
			b.mu.Unlock()
			b.Log(fmt.Sprintf("Автоподключение: «%s» не подключился (%s).", name, strings.SplitN(err.Error(), "\n", 2)[0]))
			continue
		}
		b.mu.Lock()
		delete(b.autoBad, id)
		b.mu.Unlock()
		return id, nil
	}
	return "", lastErr
}

func (b *Backend) AutoStart() {
	b.guardSync() // защита от утечек с первой секунды: пока VPN не подключился, выбранные программы заблокированы
	b.mu.Lock()
	on := Truthy(b.settings()["autoConnect"]) && len(b.servers()) > 0
	b.mu.Unlock()
	if on {
		run := b.autoRun.Load()
		if _, err := b.AutoConnect(M{}); err != nil {
			b.Log("Автоподключение не удалось: " + strings.SplitN(err.Error(), "\n", 2)[0])
			b.autoRetry(run)
		}
		return
	}
	if b.keepRoutes() { // VPN выключен, но у сервисов свои маршруты — они работают сразу
		b.mu.Lock()
		routes, warm, tg := b.routeCount(), Truthy(b.settings()["warmCore"]), b.tgNeedsCore()
		b.mu.Unlock()
		switch {
		case routes > 0:
			b.Log("Запускаю маршруты сервисов (VPN выключен, остальное напрямую).")
		case warm:
			b.Log("Постоянный туннель: ядро запускается заранее, кнопка включит VPN мгновенно.")
		case tg:
			b.Log("Zapret: ядро запускается без VPN, чтобы вести Telegram через WebSocket.")
		default:
			b.Log("Защита от утечек: ядро запускается без VPN, чтобы закрыть выбранные наборы и сайты.")
		}
		if err := b.SetMain(false); err != nil {
			b.Log("Маршруты не запустились: " + strings.SplitN(err.Error(), "\n", 2)[0])
		}
	}
}

// autoRetry — запуск (особенно до входа в систему) часто происходит раньше, чем поднялась сеть: повторяем через
// 5 с, 15 с, 45 с, 2 мин, затем раз в 5 минут. Прекращаем, как только пользователь вмешался или подключение уже есть.
func (b *Backend) autoRetry(run int64) {
	go b.safe(func() {
		delays := []time.Duration{5 * time.Second, 15 * time.Second, 45 * time.Second, 2 * time.Minute}
		for n := 0; !b.quitting.Load(); n++ {
			d := 5 * time.Minute
			if n < len(delays) {
				d = delays[n]
			}
			time.Sleep(d)
			b.mu.Lock()
			want := Truthy(b.settings()["autoConnect"]) && len(b.servers()) > 0
			b.mu.Unlock()
			if st := b.statusState(); b.autoRun.Load() != run || !want || st == "on" || st == "connecting" {
				return
			}
			b.Log(fmt.Sprintf("Автоподключение: повторная попытка (%d)…", n+1))
			if _, err := b.AutoConnect(M{}); err == nil {
				return
			}
		}
	})
}

func (b *Backend) startWatchdog() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.watchdog != nil {
		b.watchdog.Stop()
	}
	b.wdFails = 0
	if !Truthy(Path(b.settings(), "auto", "failover")) || Int(b.apiInfo["probePort"]) == 0 {
		return
	}
	var tick func()
	tick = func() {
		b.safe(b.watchdogTick)
		b.mu.Lock()
		if b.statusState2() == "on" {
			b.watchdog = time.AfterFunc(25*time.Second, tick)
		}
		b.mu.Unlock()
	}
	b.watchdog = time.AfterFunc(25*time.Second, tick)
}

func (b *Backend) statusState2() string { return Str(b.status["state"]) } // под mu

func (b *Backend) watchdogTick() {
	b.mu.Lock()
	port := Int(b.apiInfo["probePort"])
	ok := Str(b.status["state"]) == "on" && port > 0 && !b.wdBusy
	b.wdBusy = ok
	b.mu.Unlock()
	if !ok {
		return
	}
	defer func() { b.mu.Lock(); b.wdBusy = false; b.mu.Unlock() }()
	r, err := requestViaProxy(port, "http://cp.cloudflare.com/generate_204", "GET", nil, "", 8*time.Second)
	if err == nil && r.Status < 500 {
		b.wdFails = 0
		return
	}
	if b.wdFails++; b.wdFails < 2 {
		return
	}
	b.wdFails = 0
	b.mu.Lock()
	bad := Str(b.state["selectedServerId"])
	mode := Str(Path(b.settings(), "auto", "mode"))
	b.mu.Unlock()
	if mode == "" || mode == "selected" {
		// «Мой сервер»: не ищем другой и не меняем выбор — просто переподключаемся к нему.
		b.Log("Автоподключение: выбранный сервер не отвечает — переподключаюсь к нему, сервер не меняю.")
		b.renewNext.Store(true)
		if err := b.Connect(); err != nil {
			b.Log("Автоподключение: " + strings.SplitN(err.Error(), "\n", 2)[0])
		}
		return
	}
	b.mu.Lock()
	b.autoBad[bad] = time.Now()
	b.mu.Unlock()
	b.Log("Автоподключение: сервер не отвечает, ищу другой из списка…")
	b.renewNext.Store(true)
	if _, err := b.AutoConnect(M{"exclude": L{bad}}); err != nil {
		b.Log("Автоподключение: " + strings.SplitN(err.Error(), "\n", 2)[0])
	}
}

// ---------- проверки ----------

func (b *Backend) probePort() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	if p := Int(b.apiInfo["probePort"]); p > 0 {
		return p
	}
	return b.httpPort
}

// ExitInfo — адрес, который видят сайты через VPN. path — чем определяется маршрут (мост, WARP, участник группы):
// при его смене прежний ответ из кэша не годится.
func (b *Backend) ExitInfo(path string) any {
	b.mu.Lock()
	on := Str(b.status["state"]) == "on"
	key := fmt.Sprintf("%v|%v|%s", b.status["since"], b.state["selectedServerId"], path)
	cache := b.exitCache
	srv := b.serverByID(Str(b.state["selectedServerId"]))
	b.mu.Unlock()
	if !on {
		return nil
	}
	if cache != nil && Str(cache["key"]) == key && time.Since(time.UnixMilli(int64(Int(cache["at"])))) < time.Minute {
		return cache["info"]
	}
	port := b.probePort()
	if port == 0 {
		return nil
	}
	var info any
	if r, err := requestViaProxy(port, "http://cloudflare.com/cdn-cgi/trace", "GET", nil, "", 8*time.Second); err == nil {
		kv := map[string]string{}
		for _, l := range strings.Split(r.Body, "\n") {
			if p := strings.SplitN(l, "=", 2); len(p) == 2 {
				kv[p[0]] = strings.TrimSpace(p[1])
			}
		}
		if kv["ip"] != "" {
			s := ""
			if srv != nil {
				s = fmt.Sprintf("%v:%v", srv["address"], srv["port"])
			}
			info = M{"ip": kv["ip"], "country": kv["loc"], "server": s}
		}
	}
	if info != nil { // неудачу не запоминаем: «повторить» должно спрашивать заново
		b.mu.Lock()
		b.exitCache = M{"key": key, "at": time.Now().UnixMilli(), "info": info}
		b.mu.Unlock()
	}
	return info
}

func (b *Backend) CheckConnection() (int, error) {
	if b.statusState() != "on" {
		return 0, errors.New("Сначала подключитесь")
	}
	t0 := time.Now()
	port := b.probePort() // проверочный вход всегда идёт через VPN, даже если правила пускают сайт напрямую
	if port == 0 {
		return 0, errors.New("Нет локального порта ядра")
	}
	if _, err := requestViaProxy(port, "http://cp.cloudflare.com/generate_204", "GET", nil, "", 8*time.Second); err != nil {
		return 0, err
	}
	return int(time.Since(t0).Milliseconds()), nil
}

// ---------- статистика ----------

func (b *Backend) statsInfo() M {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.apiInfo == nil || Str(b.status["state"]) != "on" || Int(b.apiInfo["apiPort"]) == 0 {
		return nil
	}
	names := map[string]string{}
	for _, s := range b.servers() {
		names[Str(s["id"])] = Str(s["name"])
	}
	return M{"apiPort": b.apiInfo["apiPort"], "secret": b.apiInfo["secret"], "names": names, "auto": len(b.autoNames) > 0, "autoTag": b.hot.nowTag()}
}

// coreConns — открытые соединения ядра; пусто, если VPN выключен.
func (b *Backend) coreConns() []M {
	info := b.statsInfo()
	if info == nil {
		return nil
	}
	j, err := clashGet(Int(info["apiPort"]), Str(info["secret"]), "/connections")
	if err != nil {
		return nil
	}
	_, _, _, list := parseClash(j)
	return list
}

func (b *Backend) PanelWatch() any     { b.stats.Watch(); return b.stats.Last() }
func (b *Backend) PanelConnections() M { b.stats.Watch(); return b.stats.Connections() }

// ---------- ядро и наборы правил ----------

func (b *Backend) CoreStatus() M { return b.core.Status() }

func (b *Backend) InstallCore(which string) (M, error) {
	if !b.core.Installed() {
		return nil, errNoCore
	}
	_, err := b.UpdateGeo()
	return b.core.Status(), err
}

func (b *Backend) UpdateGeo() (M, error) { return b.updateGeo(false) }

func (b *Backend) updateGeo(quiet bool) (M, error) {
	r := b.core.RefreshRuleSets(func(t string, p float64) {
		if !quiet {
			b.Emit("progress", M{"text": t, "p": p})
		}
	})
	if !quiet {
		b.Emit("progress", nil)
	}
	b.mu.Lock()
	now := time.Now().UnixMilli()
	b.state["geoTriedAt"] = now
	if r.total == 0 || r.ok > 0 { // не вышло ничего — дата остаётся прежней, и попытка повторится через несколько часов
		b.state["geoUpdatedAt"] = now
	}
	if len(r.failed) > 0 {
		b.state["geoError"] = M{"at": now, "text": fmt.Sprintf("Не обновились %d из %d (%s): работают прежние", len(r.failed), r.total, r.why), "names": ToL(r.failed)}
	} else {
		delete(b.state, "geoError")
	}
	voice := !quiet && b.voiceUsed() && Str(b.status["state"]) == "on"
	b.mu.Unlock()
	total, ok := r.total, r.ok
	if voice { // «Обновить сейчас»: вместе с базами и адреса голоса ChatGPT; по расписанию у них свой срок
		total++
		if err := b.refreshVoice(); err != nil {
			b.Log("Адреса голосового режима ChatGPT не обновились (" + err.Error() + "), работает прежний список.")
		} else {
			ok++
		}
	}
	b.saveAndPush()
	b.Log(fmt.Sprintf("Базы правил: проверено %d из %d, изменилось %d.", ok, total, r.changed))
	if r.changed > 0 {
		b.reconnectIfOn(800, "обновились базы правил")
	}
	if !quiet && r.total > 0 && r.ok == 0 {
		return b.core.Status(), fmt.Errorf("Базы правил не обновились: %s. Работают прежние.", r.why)
	}
	return b.core.Status(), nil
}

// geoDue — пора ли обновлять базы: прошёл выбранный срок, а после неудачи — несколько часов.
func geoDue(now time.Time, done, tried int64, days int) bool {
	return days > 0 && now.Sub(time.UnixMilli(done)) >= time.Duration(days)*24*time.Hour && now.Sub(time.UnixMilli(tried)) >= geoRetry
}

func (b *Backend) geoTick() {
	b.mu.Lock()
	days := 7
	if v, ok := Num(b.settings()["geoUpdateDays"]); ok {
		days = int(v)
	}
	done, tried := int64(Int(b.state["geoUpdatedAt"])), int64(Int(b.state["geoTriedAt"]))
	b.mu.Unlock()
	b.voiceTick(days)
	if b.geoBusy || !geoDue(time.Now(), done, tried, days) {
		return
	}
	b.geoBusy = true
	defer func() { b.geoBusy = false }()
	_, _ = b.updateGeo(true)
}

func (b *Backend) GrantTun() (M, error) {
	if isWindows {
		return nil, errors.New("В Windows TUN работает, когда UniConnect запущен с правами администратора (UniConnect.exe просит их сам).")
	}
	if err := grantTunRights(b.core.Bin()); err != nil {
		return nil, err
	}
	ready := tunRightsReady(b.core.Bin())
	b.Log(map[bool]string{true: "Права для TUN выданы ядру.", false: "Права не выданы: попробуйте ещё раз."}[ready])
	b.pushState()
	return M{"ready": ready}, nil
}
