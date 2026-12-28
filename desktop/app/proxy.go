package app

import (
	"fmt"
	"slices"
	"strings"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Системный прокси. Правила простые:
//   - перед включением запоминаем, что стояло у пользователя (proxyPrev), и пишем это на диск ДО изменения:
//     после аварийного завершения следующий запуск вернёт всё как было;
//   - снимаем только своё: если, пока мы работали, прокси поменял пользователь или другая программа, не трогаем;
//   - повторное включение и выключение ничего не портит.

type proxyIO struct {
	read  func() (M, error)
	write func(M) error
	arm   func(on bool) // снять прокси при следующем входе в Windows, если до него не сняли мы; nil — в тестах
}

var winProxy = proxyIO{read: readSystemProxy, write: writeSystemProxy, arm: armProxyReset}

func isLoopbackProxy(server string) bool {
	s := strings.ToLower(strings.TrimSpace(server))
	return strings.HasPrefix(s, "127.0.0.1:") || strings.HasPrefix(s, "localhost:")
}

// ourProxy — стоит ли сейчас наш прокси. ours == nil — запись старой версии: она адрес не запоминала,
// поэтому своим считаем только локальный адрес.
func ourProxy(cur, ours M) bool {
	if ours == nil {
		return isLoopbackProxy(Str(cur["server"]))
	}
	return strings.EqualFold(Str(cur["server"]), Str(ours["server"]))
}

// mergeBypass — исключения пользователя остаются, наши (локальная сеть) добавляются.
func mergeBypass(user, own string) string {
	var out []string
	seen := map[string]bool{}
	for _, x := range strings.Split(user+";"+own, ";") {
		x = strings.TrimSpace(x)
		if k := strings.ToLower(x); x != "" && !seen[k] {
			seen[k] = true
			out = append(out, x)
		}
	}
	// <local> по договорённости Windows стоит последним
	if i := slices.Index(out, "<local>"); i >= 0 {
		out = append(slices.Delete(out, i, i+1), "<local>")
	}
	return strings.Join(out, ";")
}

// planTake — что записать в систему и что запомнить как «было до нас».
func planTake(cur, prev, ours M, owned bool, server, bypass string) (next, keep M) {
	if owned && prev != nil && ourProxy(cur, ours) {
		keep = prev // наш прокси уже стоит (переподключение): помним то, что было до первого включения
	} else {
		keep = M{"enable": Truthy(cur["enable"]), "server": cur["server"], "override": cur["override"]}
		if strings.EqualFold(Str(cur["server"]), server) || owned && ourProxy(cur, ours) {
			// порт только что занял наше ядро, значит, это наш же след после сбоя, а не чужой прокси
			keep["enable"], keep["server"] = false, nil
		}
	}
	return M{"enable": true, "server": server, "override": mergeBypass(Str(keep["override"]), bypass)}, keep
}

// planDrop — что вернуть; nil — ничего не трогать (прокси уже не наш).
func planDrop(cur, prev, ours M) M {
	if !ourProxy(cur, ours) {
		return nil
	}
	if prev == nil { // старая версия прежнее состояние не хранила: просто выключаем
		return M{"enable": false, "server": cur["server"], "override": cur["override"]}
	}
	next := CopyM(prev)
	if !Truthy(cur["enable"]) { // пользователь сам выключил прокси, пока мы работали: включать прежний не будем
		next["enable"] = false
	}
	return next
}

// takeProxy — включить системный прокси на порты ядра.
func (b *Backend) takeProxy(httpPort, socksPort int) (string, error) {
	b.proxyMu.Lock()
	defer b.proxyMu.Unlock()
	if b.quitting.Load() { // выходим или Windows выключается: снятый прокси обратно не ставим
		return "", nil
	}
	const host = "127.0.0.1"
	server := fmt.Sprintf("%s:%d", host, httpPort)
	if !isWindows {
		b.setProxyOwned(true, nil, nil)
		return setSystemProxy(host, httpPort, socksPort)
	}
	cur, err := winProxy.read()
	if err != nil {
		return "", err
	}
	owned, prev, ours := b.proxyState()
	next, keep := planTake(cur, prev, ours, owned, server, bypassWin)
	b.setProxyOwned(true, keep, M{"server": server}) // сначала на диск: если упадём посередине, будет что вернуть
	b.startGuard()                                   // и сторож раньше прокси: программу могут убить сразу после записи
	if err := winProxy.write(next); err != nil {
		return "", err
	}
	if winProxy.arm != nil {
		b.mu.Lock()
		auto := Truthy(b.settings()["autostart"])
		b.mu.Unlock()
		winProxy.arm(!auto && !Truthy(keep["enable"])) // с автозапуском прокси вернёт сама программа, а чужой прокси выключать нельзя
	}
	if Str(cur["pac"]) != "" {
		return "В Windows включён сценарий автонастройки прокси: программы могут идти по нему, а не через UniConnect. Сценарий не изменён; если сайты идут мимо VPN, включите TUN или отключите сценарий в параметрах прокси Windows.", nil
	}
	return "", nil
}

// dropProxy — вернуть системный прокси таким, каким он был до нас.
func (b *Backend) dropProxy() {
	b.proxyMu.Lock()
	defer b.proxyMu.Unlock()
	owned, prev, ours := b.proxyState()
	if !owned {
		return
	}
	if !isWindows {
		_ = clearSystemProxy()
		b.setProxyOwned(false, nil, nil)
		return
	}
	cur, err := winProxy.read()
	if err != nil {
		b.Log("Системный прокси: не удалось прочитать настройки Windows: " + err.Error())
		return // остаёмся владельцем: вернём при следующем отключении или запуске
	}
	if next := planDrop(cur, prev, ours); next == nil && sameProxy(cur, prev) {
		// прежние настройки уже вернул сторож
	} else if next == nil {
		b.Log("Системный прокси изменён не нами (пользователем или другой программой): оставляю как есть.")
	} else {
		if err := winProxy.write(next); err != nil {
			b.Log("Системный прокси: не удалось вернуть прежние настройки: " + err.Error())
			return
		}
		if Truthy(next["enable"]) {
			b.Log("Системный прокси: возвращён прежний адрес " + Str(next["server"]) + ".")
		}
	}
	if winProxy.arm != nil {
		winProxy.arm(false)
	}
	b.setProxyOwned(false, nil, nil)
}

func (b *Backend) proxyState() (owned bool, prev, ours M) {
	b.mu.Lock()
	defer b.mu.Unlock()
	prev, ours = Obj(b.state["proxyPrev"]), Obj(b.state["proxySet"])
	if len(prev) == 0 {
		prev = nil
	}
	if len(ours) == 0 {
		ours = nil
	}
	return Truthy(b.state["proxyOwned"]), prev, ours
}

func (b *Backend) setProxyOwned(on bool, prev, ours M) {
	b.mu.Lock()
	b.state["proxyOwned"] = on
	delete(b.state, "proxyPrev")
	delete(b.state, "proxySet")
	if prev != nil {
		b.state["proxyPrev"] = prev
	}
	if ours != nil {
		b.state["proxySet"] = ours
	}
	b.mu.Unlock()
	b.save()
}

// setSystemProxyNow — тумблер «Системный прокси» при работающем подключении: входы ядра слушают порты всегда,
// поэтому туннель не пересоздаётся, меняется только настройка Windows.
func (b *Backend) setSystemProxyNow(on bool) error {
	b.op.Lock()
	defer b.op.Unlock()
	b.mu.Lock()
	ready := Str(b.status["state"]) == "on" && Int(b.ports["http"]) > 0
	b.mu.Unlock()
	if !ready {
		return errNoSwitch
	}
	note, err := b.syncProxy()
	if err != nil {
		return err
	}
	b.mu.Lock()
	next := CopyM(b.status)
	tunWanted := Truthy(b.settings()["tun"])
	b.mu.Unlock()
	warnings := slices.DeleteFunc(StrList(next["warnings"]), func(s string) bool { return strings.Contains(s, proxyOffNote) })
	for _, w := range []string{note, localOnlyNote(tunWanted, Truthy(next["tun"]), on)} {
		if w != "" {
			warnings = append(warnings, w)
		}
	}
	delete(next, "state")
	next["warnings"], next["sysProxy"] = ToL(warnings), on
	b.setStatus("on", next)
	b.Log("Системный прокси " + map[bool]string{true: "включён", false: "выключен"}[on] + " без переподключения.")
	return nil
}
