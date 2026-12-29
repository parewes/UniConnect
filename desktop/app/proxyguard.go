package app

import (
	"net"
	"path/filepath"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Сторож прокси. Обычный выход прокси снимает сам, но если программу убили или она упала, в параметрах Windows остаётся
// адрес, на котором уже никто не отвечает, и интернета нет. Поэтому рядом с программой живёт второй её процесс без окна:
// ждёт, пока она завершится, и возвращает прокси, если она не успела. Он пишет только в параметры Windows: state.json
// принадлежит программе, и при следующем запуске она увидит, что прокси уже не её.

// StartProxyGuard — запустить сторожа для папки настроек (задаёт main; nil — в тестах и там, где он не нужен).
// Возвращается, когда сторож уже работает.
var StartProxyGuard func(data string)

// startGuard — один сторож на всё время работы программы. Если он уже запускается, ждём.
func (b *Backend) startGuard() {
	b.proxyGuard.Do(func() {
		if StartProxyGuard != nil {
			StartProxyGuard(b.DataDir)
		}
	})
}

// proxyNeeded — под mu: нужен ли прокси в параметрах Windows. Кнопка VPN выключена — ядро остаётся наготове, но прокси
// тогда только мешает: всё и так идёт напрямую. Он остаётся, если без TUN через него работают маршруты или защита от утечек.
func (b *Backend) proxyNeeded(set M, tun bool) bool {
	if !Truthy(set["systemProxy"]) {
		return false
	}
	return !Truthy(set["mainOff"]) || !tun && (b.routeCount() > 0 || guardNeedsCore(Obj(set["guard"]), Obj(set["setExtras"])))
}

// syncProxy — привести прокси Windows к тому, что нужно работающему ядру.
func (b *Backend) syncProxy() (note string, err error) {
	b.mu.Lock()
	httpPort, socksPort := Int(b.ports["http"]), Int(b.ports["socks"])
	ready := Str(b.status["state"]) == "on" && httpPort > 0
	need := b.proxyNeeded(b.settings(), Truthy(b.status["tun"]))
	b.mu.Unlock()
	switch {
	case !ready:
	case need:
		return b.takeProxy(httpPort, socksPort)
	default:
		b.dropProxy()
	}
	return "", nil
}

// sameProxy — в параметрах уже стоит то, что было до нас.
func sameProxy(cur, prev M) bool {
	return prev != nil && Str(cur["server"]) == Str(prev["server"]) && Truthy(cur["enable"]) == Truthy(prev["enable"])
}

// leftProxy — что записать вместо прокси, оставшегося от погибшей программы; nil — возвращать нечего.
func leftProxy(state, cur M) M {
	if !Truthy(state["proxyOwned"]) {
		return nil
	}
	prev, ours := Obj(state["proxyPrev"]), Obj(state["proxySet"])
	if len(prev) == 0 {
		prev = nil
	}
	if len(ours) == 0 {
		ours = nil
	}
	return planDrop(cur, prev, ours)
}

// GuardProxy — работа сторожа. alive — отвечает ли UniConnect (новая копия после обновления сама разберётся с прокси).
// Возвращает строку для журнала, если прокси пришлось вернуть.
func GuardProxy(data string, pid int, alive func() bool) string {
	waitProcess(pid)
	for i := 0; ; i++ {
		state := loadJSON(filepath.Join(data, "state.json"))
		cur, err := winProxy.read()
		if err != nil {
			return "Сторож прокси: не удалось прочитать параметры Windows: " + err.Error()
		}
		next := leftProxy(state, cur)
		if next == nil || alive() {
			return ""
		}
		// ядро живёт ещё несколько секунд после программы, и всё это время прокси работает
		if i >= 15 || !proxyAnswers(Str(cur["server"])) {
			next, _ = withoutDead(next)
			if err := winProxy.write(next); err != nil {
				return "Сторож прокси: не удалось вернуть параметры Windows: " + err.Error()
			}
			if winProxy.arm != nil {
				winProxy.arm(false)
			}
			return "UniConnect завершился аварийно: системный прокси возвращён к прежним настройкам."
		}
		time.Sleep(time.Second)
	}
}

func answers(addr string) bool {
	c, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}
