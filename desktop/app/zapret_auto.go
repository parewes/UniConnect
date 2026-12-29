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
var zControl = []zTarget{{name: "microsoft.com", url: "https://www.microsoft.com"}, {name: "ya.ru", url: "https://ya.ru"}}

const (
	zProbeTimeout = 2500 * time.Millisecond
	zStartWait    = 600 * time.Millisecond
)

func zNets(v any) M {
	out := M{}
	for k, raw := range Obj(v) {
		if m := Obj(raw); m != nil && Str(m["strategy"]) != "" {
			out[k] = M{"strategy": m["strategy"], "label": m["label"], "at": m["at"], "apps": m["apps"]}
			if Truthy(m["free"]) {
				Obj(out[k])["free"] = true
			}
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
// Каждой цели ставим категорию: голос/сайт Discord и видео YouTube проверяются отдельно,
// чтобы стратегия, которая «открывает всё подряд», не проигрывала той, что реально чинит голос.
func zAppTargets(cfg M) []zTarget {
	var out []zTarget
	seen := map[string]bool{}
	add := func(u, cat string) {
		if !seen[u] && len(out) < 16 {
			seen[u] = true
			out = append(out, zTarget{name: hostOf(u), url: u, cat: cat})
		}
	}
	for _, a := range zActiveApps(cfg, zBundleLists{}) {
		cat := a.key
		if cat != "discord" && cat != "youtube" {
			cat = ""
		}
		if len(a.probes) > 0 {
			for _, u := range a.probes {
				if cat == "" {
					cat = zCatOf(u)
				}
				add(u, cat)
			}
			continue
		}
		n := 0
		for _, d := range a.domains {
			if n < 2 && !strings.HasPrefix(d, "^") && strings.Contains(d, ".") {
				u := "https://" + d
				add(u, OrS(cat, zCatOf(u)))
				n++
			}
		}
	}
	for i, d := range StrList(cfg["domains"]) {
		if i < 2 && !strings.HasPrefix(d, "^") {
			u := "https://" + d
			add(u, zCatOf(u))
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

// zStat — результат проверки: сколько адресов открылось и как дела по категориям.
type zStat struct {
	ok, total int
	cats      map[string][2]int // категория → {открылось, всего}
}

func (s zStat) all() bool { return s.total > 0 && s.ok == s.total }

// pct — взвешенное покрытие, 0…100. Голос Discord важнее (вес 3), видео YouTube — 2,
// остальные адреса — 1: стратегия, которая чинит голос, не должна проигрывать «пусть открылось побольше».
func (s zStat) pct() float64 {
	var sum, wsum float64
	for cat, c := range s.cats {
		if c[1] == 0 {
			continue
		}
		w := 1.0
		switch cat {
		case "discord":
			w = 3
		case "youtube":
			w = 2
		}
		sum += w * float64(c[0]) / float64(c[1])
		wsum += w
	}
	if wsum == 0 {
		return 0
	}
	return sum / wsum * 100
}

// better — сравнение результатов: сначала «сколько открылось», при равенстве — категорийное покрытие.
func (s zStat) better(o zStat) bool {
	if s.ok != o.ok {
		return s.ok > o.ok
	}
	return s.pct() > o.pct()
}

// probeFast — все адреса сразу; считает общий результат и результат по категориям.
func probeFast(targets []zTarget) zStat {
	st := zStat{total: len(targets), cats: map[string][2]int{}}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, t := range targets {
		cat := t.cat
		wg.Add(1)
		go func(u, c string) {
			defer wg.Done()
			ok := zProbe(u, zProbeTimeout)
			mu.Lock()
			if ok {
				st.ok++
			}
			cc := st.cats[c]
			cc[1]++
			if ok {
				cc[0]++
			}
			st.cats[c] = cc
			mu.Unlock()
		}(t.url, cat)
	}
	wg.Wait()
	return st
}

// Порядок проверки: подобранная для сети, текущая, самые удачные раньше, потом остальные по порядку сборки.
func zCandidates(cfg M, list []M, netKey string) []string {
	var ids []string
	for _, s := range list {
		ids = append(ids, Str(s["id"]))
	}
	wins := Obj(cfg["wins"])
	pos, variant := map[string]int{}, map[string]int{}
	for i, id := range ids {
		pos[id], variant[id] = i, Int(list[i]["variant"])
	}
	// после проверенных — по одной стратегии каждого вида, потом их варианты: разные приёмы пробуются раньше похожих
	rest := append([]string{}, ids...)
	sort.SliceStable(rest, func(i, j int) bool {
		if a, b := Int(wins[rest[i]]), Int(wins[rest[j]]); a != b {
			return a > b
		}
		return variant[rest[i]] < variant[rest[j]]
	})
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

// remember запоминает стратегию для сети. free — всё открывалось и без Zapret: стратегия не проверена, удачей не считается.
func (z *Zapret) remember(netKey, label, id string, apps string, free bool) {
	b := z.b
	b.mu.Lock()
	c := Obj(b.state["zapret"])
	if c != nil {
		nets := zNets(c["nets"])
		nets[netKey] = M{"strategy": id, "label": label, "at": time.Now().UnixMilli(), "apps": apps}
		c["nets"] = nets
		if !free {
			w := zWins(c["wins"])
			w[id] = Int(w[id]) + 1
			c["wins"] = w
			c["strategy"] = id
		} else {
			Obj(nets[netKey])["free"] = true
		}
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
	if err := z.b.probeBlocked(cfg); err != nil {
		return nil, err
	}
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
	baseline := zStat{}
	wasRunning := z.running()
	// 1) уже работающая стратегия: если всё открывается — ничего не перезапускаем
	if wasRunning && !full {
		cur := Str(z.Status()["strategy"])
		progress(M{"i": 0, "name": OrS(cur, "текущая"), "phase": "current"})
		st := probeFast(targets)
		results = append(results, zResult(cur, st))
		if st.all() && cur != "" {
			z.remember(netKey, netLabel, cur, zAppsSig(cfg), false)
			z.b.Log(fmt.Sprintf("Zapret: стратегия «%s» подходит для выбранных приложений (%d из %d, голос/видео %s, %.1f с).", cur, st.ok, st.total, zCatText(st), time.Since(t0).Seconds()))
			return M{"best": zBest(cur, st), "baseline": baseline.ok, "total": total, "results": results}, nil
		}
	}
	// 2) открывается ли без Zapret вообще и есть ли интернет: иначе перебирать стратегии бессмысленно
	//    (в сети без блокировок или без связи перебор 20+ стратегий только дёргал бы трафик минутами)
	if z.running() {
		z.Stop(true)
	}
	progress(M{"i": 0, "name": "без Zapret", "phase": "baseline"})
	var control zStat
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
	if baseline.all() {
		restore()
		cur := OrS(Str(z.Status()["strategy"]), z.autoStrategy(cfg))
		z.remember(netKey, netLabel, cur, zAppsSig(cfg), true)
		z.b.Log(fmt.Sprintf("Zapret: в сети «%s» выбранные приложения открываются и без него — подбор не нужен.", netLabel))
		return M{"skipped": true, "baseline": baseline.ok, "total": total, "results": results}, nil
	}
	if control.ok == 0 && baseline.ok == 0 {
		restore()
		return nil, errors.New("нет связи с интернетом (не открываются даже проверочные сайты) — подбор отложен")
	}
	// 3) стратегии по очереди, до первой, при которой открывается всё
	var best M
	var bestSt zStat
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
		st := probeFast(targets)
		results = append(results, zResult(id, st))
		progress(M{"i": i + 1, "name": id, "score": st.ok, "total": total, "pct": st.pct(), "phase": "test"})
		if best == nil || st.better(bestSt) {
			best, bestSt = zBest(id, st), st
		}
		if st.all() {
			break
		}
	}
	out := M{"best": best, "baseline": baseline.ok, "total": total, "results": results, "cancelled": cancelled, "seconds": time.Since(t0).Seconds()}
	if best == nil || bestSt.ok <= 0 {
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
	z.remember(netKey, netLabel, id, zAppsSig(cfg), false)
	z.b.Log(fmt.Sprintf("Zapret: подобрана стратегия «%s» для %s — открывается %d из %d (голос/видео %s, %.1f с).", id, netLabel, bestSt.ok, total, zCatText(bestSt), time.Since(t0).Seconds()))
	return out, nil
}

// probeBlocked — можно ли сейчас проверять стратегии. При включённом VPN (TUN) проверка честная, только если адреса
// выбранных сервисов уже идут мимо туннеля; иначе она прошла бы через VPN и «подошла» бы любая стратегия.
func (b *Backend) probeBlocked(cfg M) error {
	if !b.tunActive() || b.mainOffNow() {
		return nil
	}
	b.mu.Lock()
	applied := len(b.zd[1]) > 0
	b.mu.Unlock()
	if Truthy(cfg["bypassVpn"]) && applied {
		return nil
	}
	return errors.New("Проверка пошла бы через VPN и дала бы неверный результат. Включите Zapret с настройкой «Мимо VPN» или отключите VPN на время подбора.")
}

// zBest / zResult — единый формат результата подбора для интерфейса и журнала.
func zBest(id string, st zStat) M {
	return M{"id": id, "score": st.ok, "total": st.total, "pct": st.pct()}
}

func zResult(id string, st zStat) M {
	return M{"id": id, "score": st.ok, "total": st.total, "pct": st.pct()}
}

// zCatText — «Discord 2/3, YouTube 1/2» для журнала.
func zCatText(st zStat) string {
	names := map[string]string{"discord": "Discord", "youtube": "YouTube"}
	var parts []string
	for _, cat := range []string{"discord", "youtube"} {
		if c, ok := st.cats[cat]; ok && c[1] > 0 {
			parts = append(parts, fmt.Sprintf("%s %d/%d", names[cat], c[0], c[1]))
		}
	}
	if len(parts) == 0 {
		return "нет категорий"
	}
	return strings.Join(parts, ", ")
}

// autoPickSoon — подбор в фоне чуть позже (после смены приложений или сети), если включён режим «Авто».
func (z *Zapret) autoPickSoon(why string) {
	z.mu.Lock()
	if z.autoTimer != nil {
		z.autoTimer.Stop()
	}
	z.autoTimer = time.AfterFunc(1500*time.Millisecond, func() {
		cfg := z.cfg()
		if !Truthy(cfg["enabled"]) || !Truthy(cfg["auto"]) || !isWindows || zOwnEngine(cfg) { // собственный модуль подбирает сам
			return
		}
		if z.b.inGame() { // подбор останавливает Zapret и минуту-две меняет стратегии: посреди матча это вылет
			z.mu.Lock()
			first := !z.waitsGame
			z.waitsGame = true
			z.autoTimer = time.AfterFunc(20*time.Second, func() { z.autoPickSoon(why) })
			z.mu.Unlock()
			if first {
				z.b.Log("Zapret: " + why + ". Идёт игра, поэтому стратегию проверю, когда она закроется.")
			}
			return
		}
		z.mu.Lock()
		z.waitsGame = false
		z.mu.Unlock()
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
	if z.b.inGame() { // стратегия во время игры не меняется; проверим через минуту
		return
	}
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
