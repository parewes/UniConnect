package app

import (
	"encoding/json"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Умное переключение. «Авто-выбор», свои группы «Авто» и автовыбор протокола раньше вело ядро: один замер раз в минуту-две,
// и если другой сервер хоть раз ответил быстрее, все соединения обрывались. Теперь группа в ядре — обычный селектор, а решает
// программа: она помнит историю серверов (quality.go), знает, что идёт игра, и отличает сбой сервера от пропавшего интернета.
//   - сервер не отвечает несколько раз подряд, а другие отвечают — уходим сразу и закрываем его соединения, чтобы программы
//     открыли их заново;
//   - сервер стал заметно хуже и остаётся таким — уходим мягко: новые соединения идут по-новому, открытые доживают по-старому;
//   - не отвечает никто — дело не в сервере, остаёмся;
//   - идёт игра — меняем только сервер, который перестал отвечать.

const (
	smartEvery     = 15 * time.Second  // нынешний сервер
	smartOthers    = 100 * time.Second // остальные участники
	smartWindow    = 10 * time.Minute  // по каким замерам судим
	smartLast      = 8
	smartNeed      = 3 // столько проверок подряд другой сервер должен быть лучше
	smartHold      = 3 * time.Minute
	smartHoldMax   = 30 * time.Minute
	smartProbeWait = 4 * time.Second
	smartRetry     = 1200 * time.Millisecond
)

// smartMember — что известно об участнике группы.
type smartMember struct {
	samples []probeSample // не старше smartWindow, по порядку
	dayLoss float64       // доля неудач за сутки
}

// cost — «цена» сервера в миллисекундах: обычная задержка, её разброс и потери. n — по скольким замерам.
// Обычная — это медиана: один долгий ответ её не меняет. Один потерянный замер из восьми почти не заметен, три — уже очень.
func (m smartMember) cost() (ms float64, n int) {
	s := m.samples[max(0, len(m.samples)-smartLast):]
	var ok []float64
	for _, x := range s {
		if x.ms > 0 {
			ok = append(ok, float64(x.ms))
		}
	}
	if len(ok) == 0 {
		return 1e6, len(s)
	}
	sort.Float64s(ok)
	mid := ok[len(ok)/2]
	if len(ok)%2 == 0 {
		mid = (ok[len(ok)/2-1] + mid) / 2
	}
	dev, worst := 0.0, 0.0 // без самого большого отклонения: один скачок ничего не значит, два — уже разброс
	for _, x := range ok {
		d := max(x-mid, mid-x)
		dev, worst = dev+d, max(worst, d)
	}
	loss := 1 - float64(len(ok))/float64(len(s))
	return mid + (dev-worst)/float64(max(1, len(ok)-1)) + 1200*math.Pow(loss, 1.5) + 400*m.dayLoss, len(s)
}

func (m smartMember) alive(since time.Time) bool {
	n := len(m.samples)
	return n > 0 && m.samples[n-1].ms > 0 && !m.samples[n-1].at.Before(since)
}

// smartState — что помним о группе между проверками.
type smartState struct {
	since time.Time     // когда выбран нынешний сервер
	dark  bool          // в прошлый раз не отвечал никто
	hold  time.Duration // сколько после этого не меняем его ради скорости
	worse int           // сколько проверок подряд есть сервер заметно лучше
}

func cheapest(order []string, members map[string]smartMember, fits func(smartMember) bool) (best string, cost float64) {
	for _, t := range order {
		if m := members[t]; fits(m) {
			if c, _ := m.cost(); best == "" || c < cost {
				best, cost = t, c
			}
		}
	}
	return
}

// better — на какой сервер перейти ради качества; «» — остаёмся. first — подключились только что: берём лучший сразу.
func (s *smartState) better(at time.Time, cur string, order []string, members map[string]smartMember, tolerance int, game, first bool) string {
	have, n := members[cur].cost()
	if game || !first && n < smartNeed {
		s.worse = 0
		return ""
	}
	best, cost := cheapest(order, members, func(m smartMember) bool { return m.alive(at.Add(-5*time.Minute)) && (first || len(m.samples) >= 2) })
	if best == "" || best == cur || cost*1.25+float64(max(tolerance, 60)) >= have {
		s.worse = 0
		return ""
	}
	if first {
		return best
	}
	if s.worse++; s.worse < smartNeed || at.Sub(s.since) < s.hold {
		return ""
	}
	return best
}

// instead — кто заменит сервер, который молчит с момента since. «» — никто не отвечает: пропал интернет, а не сервер.
func instead(since time.Time, cur string, order []string, members map[string]smartMember) string {
	best, _ := cheapest(order, members, func(m smartMember) bool { return m.alive(since) })
	if best == cur {
		return ""
	}
	return best
}

// moved — сервер сменили. Если меняем часто, в следующий раз ждём дольше: метаться хуже, чем сидеть на среднем сервере.
func (s *smartState) moved(at time.Time) {
	if s.hold == 0 || at.Sub(s.since) > 5*s.hold {
		s.hold = smartHold
	} else {
		s.hold = min(2*s.hold, smartHoldMax)
	}
	s.since, s.worse = at, 0
}

// ---------- работа с ядром ----------

type smartCtl struct {
	mu     sync.Mutex
	states map[string]*smartState // тег группы → состояние
	now    map[string]string      // тег группы → выбранный участник; переживает переподключение
	wake   chan struct{}
	hinted time.Time
	dark   bool        // не отвечает ни один сервер
	runs   atomic.Bool // цикл уже идёт: полный сброс запускает программу заново, а цикл нужен один

	// только для цикла
	seen   map[string]*hotSel // тег группы → конфигурация, для которой уже выбран первый сервер
	last   time.Time
	addrs  string
	minute time.Time
	saved  time.Time
	idle   int // минут подряд без соединений
}

func newSmartCtl() *smartCtl {
	return &smartCtl{states: map[string]*smartState{}, now: map[string]string{}, seen: map[string]*hotSel{}, wake: make(chan struct{}, 1)}
}

// forget — забыть выбранные серверы (полный сброс программы).
func (c *smartCtl) forget() {
	c.mu.Lock()
	c.states, c.now, c.dark = map[string]*smartState{}, map[string]string{}, false
	c.mu.Unlock()
}

// hint — ядро не смогло открыть соединение через сервер: проверить его сейчас, а не по расписанию.
func (c *smartCtl) hint() {
	c.mu.Lock()
	gap := 3 * time.Second
	if c.dark { // пропал интернет: ошибок много, но нового они не говорят
		gap = smartEvery
	}
	ok := time.Since(c.hinted) > gap
	if ok {
		c.hinted = time.Now()
	}
	c.mu.Unlock()
	if ok {
		c.poke()
	}
}

// poke — проверить группы сейчас.
func (c *smartCtl) poke() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// smartHint — строка журнала ядра об ошибке на выходе через VPN.
func smartHint(line string) bool {
	if strings.Contains(line, "ERROR ") && strings.Contains(line, ") → ") { // собственное ядро: сюда попадают только серверы
		return true
	}
	_, out, ok := strings.Cut(line, "using outbound/")
	return ok && !strings.HasPrefix(out, "direct[") && !strings.HasPrefix(out, "block[")
}

// seedSmart — с кого начинать в новой конфигурации: с прежнего выбора, а если его нет — с лучшего по истории.
func (b *Backend) seedSmart(cfg M, h *hotSel) {
	b.mu.Lock()
	keys := map[string]string{}
	for t, id := range h.ids {
		keys[t] = qualityKey(b.serverByID(id))
	}
	b.mu.Unlock()
	now := time.Now()
	for _, o := range objs(cfg["outbounds"]) {
		tag := Str(o["tag"])
		members := h.smart[tag]
		if len(members) == 0 {
			continue
		}
		b.smart.mu.Lock()
		first := b.smart.now[tag]
		b.smart.mu.Unlock()
		if !slices.Contains(members, first) {
			first = members[0]
			best := -1
			for _, t := range members {
				if s := b.quality.sum(keys[t], now, 24).score(); s > best {
					first, best = t, s
				}
			}
		}
		o["default"], h.first[tag] = first, first
	}
}

// api — запрос к ядру, который не меняет выбор (в отличие от clashDo).
func (b *Backend) api(method, path string) (M, error) {
	b.mu.Lock()
	a := CopyM(b.apiInfo)
	b.mu.Unlock()
	if Int(a["apiPort"]) == 0 {
		return nil, errNoSwitch
	}
	req, _ := http.NewRequest(method, fmt.Sprintf("http://127.0.0.1:%d%s", Int(a["apiPort"]), path), nil)
	req.Header.Set("Authorization", "Bearer "+Str(a["secret"]))
	res, err := (&http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}}).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var m M
	if method == "GET" {
		err = json.NewDecoder(res.Body).Decode(&m)
	}
	if err == nil && res.StatusCode >= 300 {
		err = fmt.Errorf("API ядра: HTTP %d", res.StatusCode)
	}
	return m, err
}

// closeVia — закрыть соединения группы, которые идут через сервер member: программы сразу откроют их через новый.
func (b *Backend) closeVia(group, member string) (n int) {
	j, err := b.api("GET", "/connections")
	if err != nil {
		return
	}
	for _, c := range objs(j["connections"]) {
		if ch := StrList(c["chains"]); slices.Contains(ch, group) && slices.Contains(ch, member) {
			if _, err := b.api("DELETE", "/connections/"+url.PathEscape(Str(c["id"]))); err == nil {
				n++
			}
		}
	}
	return
}

// smartLoop работает всё время, пока открыта программа.
func (b *Backend) smartLoop() {
	if !b.smart.runs.CompareAndSwap(false, true) {
		return
	}
	pause := 2 * time.Second
	for !b.quitting.Load() {
		t := time.NewTimer(pause)
		select {
		case <-t.C:
		case <-b.smart.wake:
			t.Stop()
		}
		pause = 5 * time.Second
		b.safe(func() { pause = b.smartTick() })
	}
}

// localAddrs — адреса компьютера в сетях, кроме нашего туннеля: изменились — сеть другая.
func localAddrs() string {
	list, err := net.Interfaces()
	if err != nil {
		return ""
	}
	var out []string
	for _, i := range list {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 || slices.Contains(tunNames, i.Name) {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok || n.IP.To4() == nil || n.IP.IsLinkLocalUnicast() || slices.ContainsFunc(tunAddrs, func(t [2]string) bool { return t[0] == n.String() }) {
				continue // в macOS у туннеля другое имя, узнаём его по адресу
			}
			out = append(out, n.String())
		}
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

// smartTick — одна проверка. Возвращает, через сколько следующая.
func (b *Backend) smartTick() time.Duration {
	c, now := b.smart, time.Now()
	// сон компьютера и смена сети: прежние замеры ничего не значат
	slept := !c.last.IsZero() && now.Sub(c.last) > 2*time.Minute
	c.last = now
	if a := localAddrs(); a != c.addrs || slept {
		first := c.addrs == ""
		c.addrs = a
		netCache.Lock()
		netCache.at = time.Time{}
		netCache.Unlock()
		key, _ := networkKey()
		b.quality.setNet(key)
		if !first {
			b.quality.restart()
			clear(c.seen)
		}
		b.pushQuality()
	}
	b.mu.Lock()
	h, on := b.hot, Str(b.status["state"]) == "on"
	mainOff, main := Truthy(b.status["mainOff"]), Str(b.state["selectedServerId"])
	used := map[string]bool{}
	if h != nil {
		chosen := func(sel, def string) string { return OrS(b.selNow[sel], def) }
		if !mainOff {
			used[chosen("proxy", h.cur)] = true
		}
		if b.routeCount() > 0 {
			used[chosen("svc", h.svc)] = true
			for _, v := range b.routeSel {
				used[chosen(PS(v, "tag"), PS(v, "target"))] = true
			}
		}
	}
	b.mu.Unlock()
	if !on || h == nil || mainOff && len(used) == 0 {
		return 5 * time.Second
	}
	if now.Sub(c.minute) > time.Minute {
		c.minute = now
		if j, err := b.api("GET", "/connections"); err == nil {
			if len(Arr(j["connections"])) > 0 {
				c.idle = 0
			} else {
				c.idle++
			}
		}
		b.pushQuality()
		if now.Sub(c.saved) > 5*time.Minute && b.quality.save() {
			c.saved = now
		}
	}
	game, managed := b.inGame(), false
	for _, tag := range sortedTags(used) {
		if len(h.smart[tag]) > 1 {
			managed = true
			// правка, применённая на ходу, — не новое подключение: менять сервер сразу, без проверок, не из-за чего
			if b.smartGroup(h, tag, game, c.seen[tag] != h && !(h.kept && c.seen[tag] != nil)) {
				c.seen[tag] = h
			}
		}
	}
	if !managed && !mainOff { // работает один сервер: менять его нельзя, но история копится
		if srv := b.serverCopy(main); srv != nil && len(b.quality.samples(qualityKey(srv), now, time.Minute)) == 0 {
			b.corePing(srv, qualityURL, smartProbeWait, 1)
		}
	}
	if c.idle >= 5 { // через VPN никто не ходит: не будим сервер без нужды
		return time.Minute
	}
	return smartEvery
}

func sortedTags(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for t := range m {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

func (b *Backend) serverCopy(id string) M {
	b.mu.Lock()
	defer b.mu.Unlock()
	if x := b.serverByID(id); x != nil && !isAutoGroup(x) {
		return CopyM(x)
	}
	return nil
}

// smartGroup — проверить группу tag и, если нужно, сменить в ней сервер. false — проверить не вышло: первый выбор ещё впереди.
func (b *Backend) smartGroup(h *hotSel, tag string, game, first bool) bool {
	order := h.smart[tag]
	servers, keys := map[string]M{}, map[string]string{}
	for _, t := range order {
		if s := b.serverCopy(h.ids[t]); s != nil {
			servers[t], keys[t] = s, qualityKey(s)
		}
	}
	b.mu.Lock()
	cur := OrS(b.selNow[tag], h.first[tag])
	b.mu.Unlock()
	if servers[cur] == nil {
		return false
	}
	c := b.smart
	c.mu.Lock()
	st := c.states[tag]
	if st == nil {
		st = &smartState{}
		c.states[tag] = st
	}
	c.now[tag] = cur
	c.mu.Unlock()

	know := func() map[string]smartMember {
		at, out := time.Now(), map[string]smartMember{}
		for _, t := range order {
			if keys[t] != "" {
				out[t] = smartMember{b.quality.samples(keys[t], at, smartWindow), b.quality.sum(keys[t], at, 24).loss()}
			}
		}
		return out
	}
	measure := func(older time.Duration) { // замерить остальных, если их последний замер старше older
		var wg sync.WaitGroup
		slots := make(chan struct{}, 8)
		for _, t := range order {
			if t == cur || servers[t] == nil || len(b.quality.samples(keys[t], time.Now(), older)) > 0 {
				continue
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				slots <- struct{}{}
				defer func() { <-slots }()
				b.corePing(servers[t], qualityURL, smartProbeWait, 1)
			}()
		}
		wg.Wait()
	}

	dark := func(v bool) {
		c.mu.Lock()
		st.dark, c.dark = v, v
		c.mu.Unlock()
	}

	began := time.Now()
	need := 2 // столько раз подряд сервер должен промолчать
	if game {
		need = 3
	}
	fails, others := 0, make(chan struct{})
	for fails < need {
		if fails > 0 {
			time.Sleep(smartRetry)
		}
		ms := b.corePing(servers[cur], qualityURL, smartProbeWait, 1)
		if ms == -2 {
			return false // ядро уже другое или остановлено
		}
		if ms > 0 {
			break
		}
		if fails++; fails == 1 { // пока перепроверяем его, узнаём, кто отвечает прямо сейчас
			go b.safe(func() { defer close(others); measure(time.Since(began)) })
		}
	}
	if fails > 0 {
		<-others
	}
	if fails >= need {
		if _, err := b.api("GET", "/proxies/"+url.PathEscape(tag)); err != nil {
			return false // молчит само ядро
		}
		to := instead(began, cur, order, know())
		if to != "" {
			dark(false)
			b.smartMove(h, tag, cur, to, st, true, "Прежний сервер не отвечает")
			return true
		}
		if !st.dark { // пропал интернет, а не сервер
			b.Log(fmt.Sprintf("Умное переключение: не отвечает ни один сервер, остаюсь на «%s». Похоже, пропал интернет.", cur))
		}
		dark(true)
		return false
	}
	if st.dark { // интернет вернулся: неудачи за это время ничего не говорят о серверах
		dark(false)
		st.worse = 0
		b.quality.restart()
		return false
	}
	if !game { // в игре лишних проверок нет: они добавляют пинг
		older := smartOthers
		if first {
			older = 30 * time.Second
		}
		measure(older)
	}
	members := know()
	if to := st.better(time.Now(), cur, order, members, h.tolerance[tag], game, first); to != "" {
		why := "Нашёлся сервер быстрее"
		if !first {
			why = smartWhy(members[cur], members[to])
		}
		b.smartMove(h, tag, cur, to, st, false, why)
	}
	return true
}

// smartWhy — чем новый сервер лучше, словами для журнала.
func smartWhy(old, next smartMember) string {
	about := func(m smartMember) (ms, lost int) {
		s := m.samples[max(0, len(m.samples)-smartLast):]
		n, sum := 0, 0
		for _, x := range s {
			if x.ms > 0 {
				n, sum = n+1, sum+x.ms
			}
		}
		if n > 0 {
			ms = sum / n
		}
		return ms, (len(s) - n) * 100 / max(1, len(s))
	}
	a, lost := about(old)
	c, _ := about(next)
	if lost > 0 {
		return fmt.Sprintf("Прежний сервер стал хуже: %d мс, потерь %d%%; у нового %d мс", a, lost, c)
	}
	return fmt.Sprintf("Прежний сервер стал хуже: %d мс, у нового %d мс", a, c)
}

func (b *Backend) smartMove(h *hotSel, tag, from, to string, st *smartState, dead bool, why string) {
	b.mu.Lock()
	same := b.hot == h
	b.mu.Unlock()
	if !same { // пока проверяли, подключились заново
		return
	}
	if err := b.clashDo("PUT", "/proxies/"+url.PathEscape(tag), jsonName(to)); err != nil {
		b.Log("Умное переключение не удалось: " + err.Error())
		return
	}
	b.smart.mu.Lock()
	b.smart.now[tag] = to
	st.moved(time.Now())
	b.smart.mu.Unlock()
	how := "открытые соединения не тронуты"
	if dead {
		n := b.closeVia(tag, from)
		how = fmt.Sprintf("соединений переведено: %d", n)
	}
	b.Log(fmt.Sprintf("Умное переключение: «%s» → «%s». %s; %s.", from, to, why, how))
}
