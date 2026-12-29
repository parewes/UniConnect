package app

import (
	"errors"
	"net/netip"
	"os"
	"path/filepath"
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

const (
	liveCrash = 30 * time.Second // ядро упало так скоро после смены на ходу — виновата она
	tunProved = time.Minute      // ядро проработало столько с TUN — значит, падение не из-за TUN
	gapLimit  = 90 * time.Second // дольше прямой выход не закрываем: иначе при неудаче человек останется без интернета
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
	if b.gapPin.Load() {
		limit = gapPinned
	}
	b.gapTimer = time.AfterFunc(limit, func() {
		if b.openGap() {
			b.Log("VPN долго не поднимается: прямой выход снова открыт.")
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
