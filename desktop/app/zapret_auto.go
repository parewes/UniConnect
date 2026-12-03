package app

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Автоподбор стратегии Zapret под выбранные приложения.
// Вместо перебора всех стратегий на общем списке сайтов:
//   - проверяются только адреса выбранных приложений, все сразу, с коротким тайм-аутом;
//   - сначала то, что уже работало в этой сети, потом самые удачные стратегии, потом остальные;
//   - подбор останавливается на первой стратегии, при которой открывается всё;
//   - результат запоминается для сети (Wi-Fi / шлюз): в знакомой сети подбора нет вообще.

// Контроль: сайты, которые открываются везде. Если не открываются и они — дело не в блокировке.
var zControl = []zTarget{{"microsoft.com", "https://www.microsoft.com"}, {"ya.ru", "https://ya.ru"}}

const (
	zProbeTimeout = 2500 * time.Millisecond
	zStartWait    = 600 * time.Millisecond
)

func zNets(v any) M {
	out := M{}
	for k, raw := range Obj(v) {
		if m := Obj(raw); m != nil && Str(m["strategy"]) != "" {
			out[k] = M{"strategy": m["strategy"], "label": m["label"], "at": m["at"], "apps": m["apps"]}
		}
	}
	return out
}

func zWins(v any) M {
	out := M{}
	for k, n := range Obj(v) {
		if i := Int(n); i > 0 {
			out[k] = min(i, 1000)
		}
	}
	return out
}

// Стратегия для запуска: в режиме «Авто» — подобранная для текущей сети.
func (z *Zapret) autoStrategy(cfg M) string {
	if Truthy(cfg["auto"]) {
		key, _ := networkKey()
		if st := PS(cfg, "nets", key, "strategy"); st != "" {
			return st
		}
	}
	return OrS(Str(cfg["strategy"]), "general")
}

// Что проверять: адреса выбранных приложений (у готовых — свои, у своих — первые домены).
func zAppTargets(cfg M) []zTarget {
	var out []zTarget
	seen := map[string]bool{}
	add := func(u string) {
		if !seen[u] && len(out) < 12 {
			seen[u] = true
			out = append(out, zTarget{hostOf(u), u})
		}
	}
	for _, a := range zActiveApps(cfg, zBundleLists{}) {
		if len(a.probes) > 0 {
			for _, u := range a.probes {
				add(u)
			}
			continue
		}
		n := 0
		for _, d := range a.domains {
			if n < 2 && !strings.HasPrefix(d, "^") && strings.Contains(d, ".") {
				add("https://" + d)
				n++
			}
		}
	}
	for i, d := range StrList(cfg["domains"]) {
		if i < 2 && !strings.HasPrefix(d, "^") {
			add("https://" + d)
		}
	}
	return out
}

func zAppsSig(cfg M) string {
	var keys []string
	for _, a := range zActiveApps(cfg, zBundleLists{}) {
		keys = append(keys, a.key)
	}
	sort.Strings(keys)
	return strings.Join(keys, ",")
}

// probeFast — все адреса сразу; сколько открылось.
func probeFast(targets []zTarget) int {
	var ok int
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, t := range targets {
		wg.Add(1)
		go func(u string) {
			defer wg.Done()
			if zProbe(u, zProbeTimeout) {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}(t.url)
	}
	wg.Wait()
	return ok
}

// Порядок проверки: подобранная для сети, текущая, самые удачные раньше, потом остальные по порядку сборки.
func zCandidates(cfg M, list []M, netKey string) []string {
	var ids []string
	for _, s := range list {
		ids = append(ids, Str(s["id"]))
	}
	wins := Obj(cfg["wins"])
	pos := map[string]int{}
	for i, id := range ids {
		pos[id] = i
	}
	rest := append([]string{}, ids...)
	sort.SliceStable(rest, func(i, j int) bool { return Int(wins[rest[i]]) > Int(wins[rest[j]]) })
	var out []string
	seen := map[string]bool{}
	for _, id := range append([]string{PS(cfg, "nets", netKey, "strategy"), Str(cfg["strategy"])}, rest...) {
		if _, ok := pos[id]; ok && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func (z *Zapret) remember(netKey, label, id string, apps string) {
	b := z.b
	b.mu.Lock()
	c := Obj(b.state["zapret"])
	if c != nil {
		nets := zNets(c["nets"])
		nets[netKey] = M{"strategy": id, "label": label, "at": time.Now().UnixMilli(), "apps": apps}
		c["nets"] = nets
		w := zWins(c["wins"])
		w[id] = Int(w[id]) + 1
		c["wins"] = w
		c["strategy"] = id
	}
	b.mu.Unlock()
	b.save()
	b.pushZapret()
}

// quickPick подбирает стратегию. full — кнопка «Подобрать»: сначала проверяется, нужен ли Zapret вообще.
func (z *Zapret) quickPick(full bool) (M, error) {
	if z.Status()["testing"] != nil {
		return nil, errors.New("Подбор уже идёт.")
	}
	dir := z.resolveBundle()
	if dir == "" {
		return nil, errors.New("Сборка zapret не найдена.")
	}
	list := objs(zStrategies(dir))
	if len(list) == 0 {
		return nil, errors.New("В сборке нет файлов general*.bat.")
	}
	cfg := z.cfg()
	targets := zAppTargets(cfg)
	if len(targets) == 0 {
		targets = zLoadTargets(dir)
	}
	netKey, netLabel := networkKey()
	cands := zCandidates(cfg, list, netKey)
	z.mu.Lock()
	z.cancel = false
	z.mu.Unlock()
	total := len(targets)
	progress := func(extra M) {
		z.set(M{"testing": Merge(M{"n": len(cands), "total": total, "quick": true}, extra)})
	}
	t0 := time.Now()
	var results L
	defer func() { z.set(M{"testing": nil}) }()
	baseline := -1
	wasRunning := z.running()
	// 1) уже работающая стратегия: если всё открывается — ничего не перезапускаем
	if wasRunning && !full {
		cur := Str(z.Status()["strategy"])
		progress(M{"i": 0, "name": OrS(cur, "текущая"), "phase": "current"})
		score := probeFast(targets)
		results = append(results, M{"id": cur, "score": score})
		if score == total && cur != "" {
			z.remember(netKey, netLabel, cur, zAppsSig(cfg))
			z.b.Log(fmt.Sprintf("Zapret: стратегия «%s» подходит для выбранных приложений (%d из %d, %.1f с).", cur, score, total, time.Since(t0).Seconds()))
			return M{"best": M{"id": cur, "score": score}, "baseline": baseline, "total": total, "results": results}, nil
		}
	}
	// 2) открывается ли без Zapret вообще и есть ли интернет: иначе перебирать стратегии бессмысленно
	//    (в сети без блокировок или без связи перебор 20+ стратегий только дёргал бы трафик минутами)
	if z.running() {
		z.Stop(true)
	}
	progress(M{"i": 0, "name": "без Zapret", "phase": "baseline"})
	var control int
	var cw sync.WaitGroup
	cw.Add(1)
	go func() { defer cw.Done(); control = probeFast(zControl) }()
	baseline = probeFast(targets)
	cw.Wait()
	restore := func() {
		if wasRunning {
			_ = z.Start("", nil)
		}
	}
	if baseline == total {
		restore()
		cur := OrS(Str(z.Status()["strategy"]), z.autoStrategy(cfg))
		z.remember(netKey, netLabel, cur, zAppsSig(cfg))
		z.b.Log(fmt.Sprintf("Zapret: в сети «%s» выбранные приложения открываются и без него — подбор не нужен.", netLabel))
		return M{"skipped": true, "baseline": baseline, "total": total, "results": results}, nil
	}
	if control == 0 && baseline == 0 {
		restore()
		return nil, errors.New("нет связи с интернетом (не открываются даже проверочные сайты) — подбор отложен")
	}
	// 3) стратегии по очереди, до первой, при которой открывается всё
	var best M
	cancelled := false
	for i, id := range cands {
		z.mu.Lock()
		cancelled = z.cancel
		z.mu.Unlock()
		if cancelled {
			break
		}
		progress(M{"i": i + 1, "name": id, "phase": "test"})
		if err := z.Start(id, nil); err != nil {
			results = append(results, M{"id": id, "score": -1, "error": strings.SplitN(err.Error(), "\n", 2)[0]})
			if regexp.MustCompile(`администратор|только в Windows|Не найдена`).MatchString(err.Error()) {
				return nil, err
			}
			continue
		}
		time.Sleep(zStartWait)
		score := probeFast(targets)
		results = append(results, M{"id": id, "score": score})
		progress(M{"i": i + 1, "name": id, "score": score, "phase": "test"})
		if best == nil || score > Int(best["score"]) {
			best = M{"id": id, "score": score}
		}
		if score == total {
			break
		}
	}
	out := M{"best": best, "baseline": baseline, "total": total, "results": results, "cancelled": cancelled, "seconds": time.Since(t0).Seconds()}
	if best == nil || Int(best["score"]) <= 0 {
		if !cancelled {
			z.b.Log("Zapret: ни одна стратегия не открыла выбранные приложения. Возможно, их блокируют по адресам — попробуйте «Список адресов».")
		}
		if !wasRunning {
			z.Stop(true)
		} else {
			_ = z.Start("", nil)
		}
		return out, nil
	}
	id := Str(best["id"])
	if Str(z.Status()["strategy"]) != id || !z.running() {
		_ = z.Start(id, nil)
	}
	z.remember(netKey, netLabel, id, zAppsSig(cfg))
	z.b.Log(fmt.Sprintf("Zapret: подобрана стратегия «%s» для %s — открывается %d из %d (%.1f с).", id, netLabel, Int(best["score"]), total, time.Since(t0).Seconds()))
	return out, nil
}

// autoPickSoon — подбор в фоне чуть позже (после смены приложений или сети), если включён режим «Авто».
func (z *Zapret) autoPickSoon(why string) {
	z.mu.Lock()
	if z.autoTimer != nil {
		z.autoTimer.Stop()
	}
	z.autoTimer = time.AfterFunc(1500*time.Millisecond, func() {
		cfg := z.cfg()
		if !Truthy(cfg["enabled"]) || !Truthy(cfg["auto"]) || !isWindows {
			return
		}
		for i := 0; i < 40 && z.b.statusState() == "connecting"; i++ { // подключение подхватывает новый список «мимо VPN»
			time.Sleep(500 * time.Millisecond)
		}
		if !z.running() && Truthy(cfg["watch"]) { // «только пока программа открыта» — проверим при запуске программы
			return
		}
		z.b.Log("Zapret: " + why + " — проверяю, подходит ли стратегия…")
		if _, err := z.quickPick(false); err != nil {
			z.b.Log("Zapret: " + err.Error())
		}
	})
	z.mu.Unlock()
}

// checkNetwork — раз в минуту: другая сеть — своя стратегия (запомненная или подбор).
func (z *Zapret) checkNetwork(cfg M) {
	if !Truthy(cfg["auto"]) || !z.running() {
		return
	}
	z.mu.Lock()
	if time.Since(z.netAt) < time.Minute {
		z.mu.Unlock()
		return
	}
	z.netAt = time.Now()
	prev := z.netKey
	z.mu.Unlock()
	key, label := networkKey()
	z.mu.Lock()
	z.netKey = key
	z.mu.Unlock()
	if prev == "" || prev == key {
		if prev == "" && PS(cfg, "nets", key, "strategy") == "" {
			z.autoPickSoon("для этой сети стратегия ещё не подобрана")
		} else if a := PS(cfg, "nets", key, "apps"); a != "" && a != zAppsSig(cfg) {
			z.autoPickSoon("изменился список приложений")
		}
		return
	}
	if st := PS(cfg, "nets", key, "strategy"); st != "" {
		if Str(z.Status()["strategy"]) != st {
			z.b.Log(fmt.Sprintf("Zapret: другая сеть (%s), включаю подобранную для неё стратегию «%s».", label, st))
			_ = z.Start(st, nil)
		}
		return
	}
	z.autoPickSoon("другая сеть (" + label + ")")
}
