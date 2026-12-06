package app

import (
	"regexp"
	"strings"
	"sync"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Режим «игра запущена»: пока идёт игра, программа не должна отнимать у неё ресурсы. Окно интерфейса (WebView2 с
// анимациями и размытием) закрывается и не нагружает видеокарту и память, а фоновые проверки серверов, которые
// шлют десятки пакетов и добавляют пинг в игре, приостанавливаются. VPN и маршруты продолжают работать как раньше.

var reShipping = regexp.MustCompile(`(?i)(-win(64|32)-shipping(_eac_eos|_be)?\.exe|-shipping\.exe)$`)

// служебные процессы с «-Shipping» в имени, которые работают вместе с лаунчерами, а не с игрой
var reNotGame = regexp.MustCompile(`(?i)^(eosoverlay|epicwebhelper|unrealcef|crashreport|ue4prereq|cefsubprocess|easyanticheat)`)

var (
	gameProcOnce sync.Once
	gameProcSet  map[string]bool
)

// gameExeSet — процессы игр (не лаунчеров): из списка известных программ с типом «game».
func gameProcs() map[string]bool {
	gameProcOnce.Do(func() {
		launch := map[string]bool{}
		for _, e := range LauncherExes {
			launch[strings.ToLower(e)] = true
		}
		gameProcSet = map[string]bool{}
		for _, k := range KnownApps {
			km := Obj(k)
			if Str(km["kind"]) != "game" {
				continue
			}
			for _, e := range StrList(km["exes"]) {
				if le := strings.ToLower(e); !launch[le] {
					gameProcSet[le] = true
				}
			}
		}
	})
	return gameProcSet
}

// IsGameRunning — запущена ли сейчас игра: полноэкранное приложение Direct3D (по данным Windows) или известный процесс игры.
func IsGameRunning() bool {
	if fullscreenBusy() {
		return true
	}
	set := gameProcs()
	for _, p := range runningProcesses() {
		if reNotGame.MatchString(p) {
			continue
		}
		if set[strings.ToLower(p)] || reShipping.MatchString(p) {
			return true
		}
	}
	return false
}

// GameMode — состояние режима «игра запущена».
func (b *Backend) GameMode() bool { return b.gameMode.Load() }

// WatchGames следит за играми раз в 6 секунд и сообщает о смене состояния. Работает, пока включена настройка
// «Скрывать окно, когда запущена игра». Игра «включается» сразу, а «выключается» после трёх проверок подряд:
// короткие паузы и загрузки не заставляют окно мигать.
func (b *Backend) WatchGames(onChange func(on bool)) {
	go b.safe(func() {
		on, off := false, 0
		set := func(v bool) {
			on, off = v, 0
			b.gameMode.Store(v)
			if v {
				b.Log("Игра запущена: фоновые проверки серверов приостановлены, чтобы не мешать игре.")
			} else {
				b.Log("Игра закрыта: фоновые проверки возобновлены.")
			}
			onChange(v)
		}
		for !b.quitting.Load() {
			time.Sleep(6 * time.Second)
			b.mu.Lock()
			disabled := Path(b.settings(), "gameMode") == false
			b.mu.Unlock()
			if disabled {
				if on {
					set(false)
				}
				continue
			}
			switch {
			case IsGameRunning():
				off = 0
				if !on {
					set(true)
				}
			case on:
				if off++; off >= 3 {
					set(false)
				}
			}
		}
	})
}
