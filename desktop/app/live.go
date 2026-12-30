package app

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
	"github.com/parewes/UniConnect/desktop/wfp"
)

// Смена настроек без перерыва. Раньше любая правка (выключили Telegram в Zapret, добавили программу или маршрут) перезапускала
// ядро: адаптер VPN пропадал, и секунду-две программы ходили напрямую, показывая настоящий IP. Теперь ядро меняет правила,
// серверы и DNS на ходу (Core.Reload), а туннель и соединения, которых правка не касается, остаются.
// Перезапуск нужен, только когда меняется сам адаптер (TUN вкл/выкл, его адрес, исключённые сети). На эти секунды прямой выход
// закрывают фильтры Windows (пакет wfp): они исчезают вместе с программой, и после сбоя ничего не остаётся.
//
// О внезапном падении ядра программа узнаёт на сотые доли секунды позже, чем пропадает адаптер. Поэтому, пока VPN работает,
// сетевые карты закрыты для программ заранее (syncSeal): всё нужное и так идёт через адаптер, а когда он пропал, идти некуда.

const (
	liveCrash = 30 * time.Second // ядро упало так скоро после смены на ходу — виновата она
	tunProved = time.Minute      // ядро проработало столько с TUN — значит, падение не из-за TUN
	steady    = 10 * time.Minute // ядро проработало столько — прошлые падения к новому не относятся
	gapLimit  = 90 * time.Second // дольше прямой выход не закрываем: иначе при неудаче человек останется без интернета
	gapRoutes = 8 * time.Second  // то же, когда через VPN идут только наборы: дальше защищённые программы держит брандмауэр
	gapPinned = 5 * time.Minute  // «Проверка обхода» выключает VPN сама и может идти дольше
)

// applyLive — применить p в работающем ядре. При ошибке ядро работает по-прежнему; errCoreGone — оно остановилось.
func (b *Backend) applyLive(old *liveConn, p *prepared, renew bool) error {
	switch {
	case b.coreSwap.Load():
		return errSwap
	case b.liveOff.Load():
		return &errRestart{"после прошлой смены на ходу ядро остановилось"}
	case p.tun != old.prep.tun || p.slot != old.prep.slot:
		return &errRestart{"inbound tun"}
	}
	file := filepath.Join(b.core.Dir, "config-next.json")
	if err := os.WriteFile(file, p.data, 0o644); err != nil {
		return err
	}
	defer os.Remove(file)
	b.configureTg(p) // раньше правил: первое же соединение Telegram должно идти уже по-новому
	b.liveAt.Store(time.Now().UnixMilli())
	if err := b.core.Reload(file, renew); err != nil {
		b.configureTg(old.prep)
		return err
	}
	b.liveAt.Store(time.Now().UnixMilli())
	_ = os.WriteFile(filepath.Join(b.core.Dir, "config-uniconnect.json"), p.data, 0o644)
	p.hot.kept = true
	b.adopt(p)
	return nil
}

// configureTg — настройки Telegram через WebSocket для этой конфигурации.
func (b *Backend) configureTg(p *prepared) {
	if p.tg == nil {
		return
	}
	o := *p.tg
	b.mu.Lock()
	o.cf = Truthy(Path(b.state, "zapret", "tgwsCf")) // выключатель мог измениться уже после сборки конфигурации
	b.mu.Unlock()
	b.tg.configure(o)
}

// adopt — конфигурация p работает в ядре: теперь она текущая.
func (b *Backend) adopt(p *prepared) {
	httpPort, socksPort := Int(p.meta["httpPort"]), Int(p.meta["socksPort"])
	b.mu.Lock()
	defer b.mu.Unlock()
	b.zd, b.lastResolved, b.mainSwitch, b.routeSel, b.autoNames, b.hot, b.live = p.zd, p.resolved, p.mainSwitch, p.routeSel, p.autoNames, p.hot, p
	b.selNow, b.modeNow, b.exitCache = map[string]string{}, "", nil
	b.httpPort = httpPort
	b.apiInfo = M{"kind": "singbox", "apiPort": p.meta["apiPort"], "probePort": p.meta["probePort"], "secret": p.secret}
	b.ports = M{"socks": socksPort, "http": httpPort, "lan": p.lan}
}

// restartWhy — почему правку нельзя применить на ходу, словами для журнала.
func restartWhy(err error) string {
	var r *errRestart
	if !errors.As(err, &r) {
		return "сменить настройки на ходу не вышло: " + strings.SplitN(err.Error(), "\n", 2)[0]
	}
	switch {
	case strings.HasPrefix(r.what, "inbound tun"):
		return "меняется сам адаптер VPN"
	case r.what == "core":
		return "меняется само ядро"
	case r.what == "fakeip":
		return "меняется раздача адресов FakeDNS"
	case r.what == "experimental" || strings.HasPrefix(r.what, "clash mode"):
		return "меняется управление ядром"
	}
	return r.what
}

// ---------- прямой выход закрыт, пока туннеля нет ----------

// openHold ставит фильтры и возвращает, чем их снять. В тестах подменяется.
var openHold = func(allow []string, past []netip.Prefix) (func(), error) {
	h, err := wfp.Open(allow, past)
	if err != nil {
		return nil, err
	}
	return h.Close, nil
}

// pastTunnel — сети, которые идут мимо адаптера и при работающем VPN: исключённые вручную и сети игр с античитом.
func pastTunnel(cfg M) (out []netip.Prefix) {
	for _, in := range objs(cfg["inbounds"]) {
		if Str(in["type"]) != "tun" {
			continue
		}
		for _, s := range StrList(in["route_exclude_address"]) {
			if n, err := netip.ParsePrefix(s); err == nil {
				out = append(out, n.Masked())
			}
		}
	}
	return
}

// gapMatters — есть ли что скрывать: VPN включён или через него идут отдельные маршруты и защищённые сайты.
func (b *Backend) gapMatters(tun, mainOff bool) bool {
	if !tun || !isWindows || b.quitting.Load() {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	set := b.settings()
	return !mainOff || b.routeCount() > 0 || guardInput(Obj(set["guard"]), Obj(set["setExtras"])) != nil
}

// holdGap — закрыть прямой выход. true — закрыт. Откроется, когда VPN снова работает, выключен или не смог подключиться
// (тогда действует «Аварийное отключение»), но не позже чем через gapLimit.
func (b *Backend) holdGap() bool {
	if !guardAdmin() {
		return false // без прав администратора нет и TUN
	}
	b.gapMu.Lock()
	defer b.gapMu.Unlock()
	if b.gapFree == nil {
		exe, _ := os.Executable()
		var past []netip.Prefix
		b.mu.Lock()
		if b.live != nil {
			past = b.live.past
		}
		b.mu.Unlock()
		free, err := openHold([]string{b.core.Bin(), exe}, past)
		if err != nil {
			go b.Log("Прямой выход на время перезапуска закрыть не удалось: " + err.Error())
			return false
		}
		b.gapFree = free
	}
	if b.gapTimer != nil {
		b.gapTimer.Stop()
	}
	limit := gapLimit
	if b.mainOffNow() { // через VPN идут только выбранные наборы: ради них весь интернет надолго не закрываем
		limit = gapRoutes
	}
	if b.gapPin.Load() {
		limit = gapPinned
	}
	b.gapTimer = time.AfterFunc(limit, func() {
		if b.statusState() == "on" {
			b.openGap()
			return
		}
		note := "прямой выход снова открыт."
		b.mu.Lock()
		ks := Truthy(b.settings()["killSwitch"]) && b.killArmed
		b.mu.Unlock()
		if ks {
			if err := b.kill.Engage("VPN долго не поднимается"); err != nil {
				b.Log("Аварийное отключение не сработало: " + err.Error())
			} else {
				note = "дальше интернет закрыт «Аварийным отключением»."
			}
			b.pushState()
		}
		b.unseal()
		if b.openGap() {
			b.Log("VPN долго не поднимается: " + note)
		}
	})
	return true
}

// releaseGap — VPN работает, выключен или не подключился: прямой выход больше не закрываем.
func (b *Backend) releaseGap() {
	if !b.gapPin.Load() {
		b.openGap()
	}
}

// ---------- сетевые карты закрыты, пока VPN работает ----------

// openSeal закрывает сетевые карты и возвращает, чем их открыть; sealCards — какие карты есть у компьютера. В тестах подменяются.
var (
	openSeal = func(allow []string, past, near []netip.Prefix, cards []uint64) (func(), error) {
		h, err := wfp.Seal(allow, past, near, cards)
		if err != nil {
			return nil, err
		}
		return h.Close, nil
	}
	sealCards = wfp.Cards
)

// meshExes — сети «компьютер — компьютер». Свои соединения они сами привязывают к сетевой карте, мимо любого туннеля; настройка
// «Не трогать Tailscale, Radmin и рассылки» обещает, что они продолжат работать.
var meshExes = []string{"tailscaled.exe", "zerotier-one_x64.exe", "zerotier-one_x86.exe", "zerotier-one_arm64.exe", "netbird.exe", "nebula.exe",
	"easytier-core.exe", "easytier-gui.exe", "RvControlSvc.exe", "hamachi-2.exe"}

// sealAllow — кому можно выходить через сетевую карту: UniConnect, все его ядра (выбранное могут сменить) и сети из meshExes.
func (b *Backend) sealAllow(mesh bool) []string {
	exe, _ := os.Executable()
	list := []string{b.core.Bin(), exe}
	if m, dir := b.core.manifest(); m != nil {
		for _, f := range m.Cores {
			list = append(list, filepath.Join(dir, f.File))
		}
	}
	if mesh {
		for _, p := range processPaths(meshExes...) {
			list = append(list, p)
		}
	}
	list = slices.DeleteFunc(list, func(p string) bool { return p == "" || !exists(p) })
	slices.Sort(list)
	return slices.Compact(list)
}

// syncSeal приводит фильтры в соответствие с состоянием: VPN работает и есть что скрывать — карты закрыты; выключен или не смог
// подключиться — открыты; ядро упало или перезапускается — остаются как были, но не дольше gapLimit. Вызывается при смене состояния
// и раз в несколько секунд: сетевую карту могли подключить на ходу.
func (b *Backend) syncSeal() {
	if !isWindows {
		return
	}
	b.sealMu.Lock()
	defer b.sealMu.Unlock()
	b.mu.Lock()
	set := b.settings()
	state, tun, mainOff := Str(b.status["state"]), Truthy(b.status["tun"]), Truthy(b.status["mainOff"])
	want, mesh := set["sealed"] != false, set["bypassMesh"] != false
	var past []netip.Prefix
	if b.live != nil {
		past = b.live.past
		// Zapret возвращает пакеты в сеть от имени драйвера, а не программы, и закрытая карта могла бы их не выпустить. Доказано только
		// одно: 29.12 на настоящем компьютере с включённым Zapret прямые соединения не проходили, а без него проходили. Пока вместе это
		// не проверено, с Zapret выход закрывается после сбоя, как раньше.
		want = want && !b.live.adaptive
	}
	b.mu.Unlock()
	if want && state != "on" && state != "error" && time.Since(b.sealSeen) < gapLimit {
		return
	}
	if !want || state != "on" || !b.gapMatters(tun, mainOff) || !guardAdmin() {
		b.unsealLocked()
		return
	}
	b.sealSeen = time.Now()
	cards, near, err := sealCards()
	if err == nil && len(cards) == 0 { // самолётный режим: закрывать нечего
		b.unsealLocked()
		return
	}
	if err == nil {
		allow := b.sealAllow(mesh)
		sign := fmt.Sprint(allow, past, near, cards)
		if b.sealFree != nil && b.sealSign == sign {
			return
		}
		var free func()
		if free, err = openSeal(allow, past, near, cards); err == nil {
			first := b.sealFree == nil
			b.unsealLocked() // прежние снимаем, когда новые уже действуют
			b.sealFree, b.sealSign, b.sealFail = free, sign, ""
			if first {
				b.Log("Мимо VPN программы не выйдут: сетевые карты для них закрыты, пока он работает.")
			}
			return
		}
	}
	if s := err.Error(); s != b.sealFail { // прежние фильтры, если были, остаются
		b.sealFail = s
		b.Log("Закрыть сетевые карты заранее не удалось: " + s + ". VPN работает; при сбое ядра выход закроется с задержкой в доли секунды.")
	}
}

// unseal — открыть сетевые карты: VPN выключен.
func (b *Backend) unseal() {
	b.sealMu.Lock()
	defer b.sealMu.Unlock()
	b.unsealLocked()
}

func (b *Backend) unsealLocked() {
	if b.sealFree != nil {
		b.sealFree()
	}
	b.sealFree, b.sealSign = nil, ""
}

func (b *Backend) openGap() bool {
	b.gapMu.Lock()
	defer b.gapMu.Unlock()
	if b.gapTimer != nil {
		b.gapTimer.Stop()
		b.gapTimer = nil
	}
	if b.gapFree == nil {
		return false
	}
	b.gapFree()
	b.gapFree = nil
	return true
}

// pauseVPN — выключить VPN на время проверки, не показывая настоящий IP. Возвращает, чем это закончить.
func (b *Backend) pauseVPN() (resume func()) {
	b.mu.Lock()
	tun, mainOff := Truthy(b.status["tun"]), Truthy(b.status["mainOff"])
	b.mu.Unlock()
	if b.gapMatters(tun, mainOff) {
		b.gapPin.Store(true)
		if b.holdGap() {
			b.Log("Пока VPN выключен, программы напрямую не выйдут.")
		} else {
			b.gapPin.Store(false)
		}
	}
	b.Disconnect()
	return func() {
		if mainOff {
			_ = b.SetMain(false)
		} else {
			_ = b.Connect()
		}
		b.gapPin.Store(false)
		b.releaseGap()
	}
}
