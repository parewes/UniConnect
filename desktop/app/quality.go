package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"sync"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Качество серверов: каждый настоящий запрос через сервер (corePing) попадает сюда. Свежие замеры нужны умному переключению
// (smart.go), итоги по часам — рейтингу за час, сутки и неделю. У каждой сети (Wi-Fi, кабель) своя история: сервер, который
// хорош дома, может не работать через мобильный интернет. В файле quality.json нет ни адресов, ни имён серверов — только отпечатки.

const (
	qualityURL     = "https://www.gstatic.com/generate_204" // ядро проверяет им же вместо любого адреса http://
	qualityWeek    = 7 * 24
	qualityRecent  = 400 // свежих замеров на сервер: час при проверке раз в 10 секунд
	qualityServers = 300 // серверов на сеть
	qualityNets    = 8
)

type probeSample struct {
	at time.Time
	ms int // -1 — сервер не ответил
}

// hourStat — итог часа: замеров, неудач, сумма задержек, сумма скачков между соседними замерами, худшая задержка.
type hourStat struct{ n, fail, sum, dev, max int }

func (h hourStat) MarshalJSON() ([]byte, error) {
	return json.Marshal([]int{h.n, h.fail, h.sum, h.dev, h.max})
}

func (h *hourStat) UnmarshalJSON(b []byte) error {
	var v []int
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	if len(v) >= 5 && v[0] >= v[1] && v[1] >= 0 {
		*h = hourStat{v[0], v[1], v[2], v[3], v[4]}
	}
	return nil
}

func (h *hourStat) add(ms, prev int) {
	h.n++
	if ms < 0 {
		h.fail++
		return
	}
	h.sum += ms
	h.max = max(h.max, ms)
	if prev > 0 {
		h.dev += max(ms-prev, prev-ms)
	}
}

type serverQuality struct {
	Seen   int64               `json:"seen"` // час последнего замера
	Hours  map[int64]*hourStat `json:"h"`    // номер часа от 1970 года → итог
	recent []probeSample
	last   int // прошлая удачная задержка
}

// qualitySum — качество за промежуток времени.
type qualitySum struct {
	n, fail    int
	ms, jitter float64
}

func (q qualitySum) loss() float64 {
	if q.n == 0 {
		return 0
	}
	return float64(q.fail) / float64(q.n)
}

// score — оценка 0…100: больше всего весят потери, потом задержка, потом её скачки. -1 — замеров мало.
func (q qualitySum) score() int {
	if q.n < 5 {
		return -1
	}
	if q.fail == q.n {
		return 0
	}
	s := 100 - min(60, q.loss()*400) - min(30, max(0, q.ms-100)*30/600) - min(10, q.jitter/10)
	return int(math.Round(max(1, s)))
}

type qualityBook struct {
	mu    sync.Mutex
	file  string
	net   string
	nets  map[string]map[string]*serverQuality // сеть → отпечаток сервера → история
	lost  []lostProbe
	dirty bool
}

// lostProbe — неудача, о которой ещё неизвестно, чья она. В историю она попадает, только если вскоре через какой-нибудь сервер
// запрос прошёл: когда не отвечает никто, пропал сам интернет, и серверы в этом не виноваты.
type lostProbe struct {
	key string
	at  time.Time
}

const qualityBlame = 130 * time.Second // фоновая проверка всех серверов идёт раз в две минуты

func newQualityBook(file string) *qualityBook {
	q := &qualityBook{file: file, net: "default", nets: map[string]map[string]*serverQuality{}}
	var saved struct {
		Nets map[string]map[string]*serverQuality `json:"nets"`
	}
	if b, err := os.ReadFile(file); err == nil && json.Unmarshal(b, &saved) == nil { // испорченный файл — просто пустая история
		for n, list := range saved.Nets {
			for k, s := range list {
				if s == nil {
					delete(list, k)
					continue
				}
				if s.Hours == nil {
					s.Hours = map[int64]*hourStat{}
				}
				for h, v := range s.Hours {
					if v == nil {
						delete(s.Hours, h)
					}
				}
			}
			if list != nil {
				q.nets[n] = list
			}
		}
	}
	return q
}

// qualityKey — отпечаток сервера: не меняется от имени, а настройки по нему не узнать.
func qualityKey(x M) string {
	if x == nil || isAutoGroup(x) || Str(x["protocol"]) == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(serverIdentity(x)))
	return hex.EncodeToString(sum[:8])
}

// setNet — другая сеть: свежие замеры прежней для неё ничего не значат.
func (q *qualityBook) setNet(key string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if key == "" || key == q.net {
		return
	}
	q.net = key
	q.forgetRecent()
}

// restart — компьютер спал или сменилась сеть: прежние свежие замеры устарели, история остаётся.
func (q *qualityBook) restart() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.forgetRecent()
}

func (q *qualityBook) forgetRecent() {
	q.lost = nil
	for _, list := range q.nets {
		for _, s := range list {
			s.recent, s.last = nil, 0
		}
	}
}

func hourOf(t time.Time) int64 { return t.Unix() / 3600 }

func (q *qualityBook) add(key string, ms int, at time.Time) {
	if key == "" {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	list := q.nets[q.net]
	if list == nil {
		list = map[string]*serverQuality{}
		q.nets[q.net] = list
	}
	s := list[key]
	if s == nil {
		s = &serverQuality{Hours: map[int64]*hourStat{}}
		list[key] = s
	}
	s.recent = append(s.recent, probeSample{at, ms})
	if len(s.recent) > qualityRecent {
		s.recent = slices.Clone(s.recent[len(s.recent)-qualityRecent:])
	}
	if ms < 0 {
		q.lost = append(q.lost, lostProbe{key, at})
		if len(q.lost) > 2*qualityServers {
			q.lost = slices.Clone(q.lost[qualityServers:])
		}
		return
	}
	s.hour(at).add(ms, s.last)
	s.last = ms
	for _, x := range q.lost {
		if other := list[x.key]; other != nil && at.Sub(x.at) <= qualityBlame {
			other.hour(x.at).add(-1, 0)
		}
	}
	q.lost, q.dirty = nil, true
}

// hour — итог часа, в который попадает at. Всё, что старше недели, забывается.
func (s *serverQuality) hour(at time.Time) *hourStat {
	h := hourOf(at)
	if s.Hours[h] == nil {
		s.Hours[h] = &hourStat{}
		for old := range s.Hours {
			if old <= h-qualityWeek {
				delete(s.Hours, old)
			}
		}
	}
	s.Seen = max(s.Seen, h)
	return s.Hours[h]
}

// samples — замеры не старше age, по порядку.
func (q *qualityBook) samples(key string, at time.Time, age time.Duration) []probeSample {
	q.mu.Lock()
	defer q.mu.Unlock()
	s := q.nets[q.net][key]
	if s == nil {
		return nil
	}
	i := len(s.recent)
	for i > 0 && at.Sub(s.recent[i-1].at) <= age {
		i--
	}
	return slices.Clone(s.recent[i:])
}

// sum — качество за последние hours часов; 0 — за последние 60 минут по свежим замерам.
func (q *qualityBook) sum(key string, at time.Time, hours int) qualitySum {
	var t hourStat
	if hours == 0 {
		prev := 0
		for _, x := range q.samples(key, at, time.Hour) {
			t.add(x.ms, prev)
			if x.ms > 0 {
				prev = x.ms
			}
		}
	} else {
		q.mu.Lock()
		if s := q.nets[q.net][key]; s != nil {
			for h, v := range s.Hours {
				if h > hourOf(at)-int64(hours) && h <= hourOf(at) {
					t.n, t.fail, t.sum, t.dev = t.n+v.n, t.fail+v.fail, t.sum+v.sum, t.dev+v.dev
				}
			}
		}
		q.mu.Unlock()
	}
	out := qualitySum{n: t.n, fail: t.fail}
	if ok := t.n - t.fail; ok > 0 {
		out.ms, out.jitter = float64(t.sum)/float64(ok), float64(t.dev)/float64(ok)
	}
	return out
}

// save пишет историю на диск, если она изменилась. Старые сети и серверы убираются.
func (q *qualityBook) save() bool {
	q.mu.Lock()
	if !q.dirty {
		q.mu.Unlock()
		return false
	}
	q.trim()
	data, err := json.Marshal(M{"v": 1, "nets": q.nets})
	q.dirty = false
	q.mu.Unlock()
	if err != nil {
		return false
	}
	_ = os.MkdirAll(filepath.Dir(q.file), 0o755)
	tmp := q.file + ".tmp"
	return os.WriteFile(tmp, data, 0o644) == nil && os.Rename(tmp, q.file) == nil
}

func (q *qualityBook) trim() {
	seen := func(list map[string]*serverQuality) (last int64) {
		for _, s := range list {
			last = max(last, s.Seen)
		}
		return
	}
	var nets []string
	for n, list := range q.nets {
		if len(list) == 0 {
			delete(q.nets, n)
			continue
		}
		nets = append(nets, n)
		if len(list) > qualityServers {
			keys := make([]string, 0, len(list))
			for k := range list {
				keys = append(keys, k)
			}
			sort.Slice(keys, func(i, j int) bool { return list[keys[i]].Seen > list[keys[j]].Seen })
			for _, k := range keys[qualityServers:] {
				delete(list, k)
			}
		}
	}
	sort.Slice(nets, func(i, j int) bool { return seen(q.nets[nets[i]]) > seen(q.nets[nets[j]]) })
	for i, n := range nets {
		if i >= qualityNets && n != q.net {
			delete(q.nets, n)
		}
	}
}

func (q *qualityBook) clear() {
	q.mu.Lock()
	q.nets, q.dirty = map[string]map[string]*serverQuality{}, true
	q.mu.Unlock()
	q.save()
}

// qualityPublic — для окна: id сервера → качество за час, сутки и неделю в нынешней сети.
func (b *Backend) qualityPublic() M {
	b.mu.Lock()
	keys := map[string]string{}
	for _, x := range b.servers() {
		if k := qualityKey(x); k != "" {
			keys[Str(x["id"])] = k
		}
	}
	b.mu.Unlock()
	now, out := time.Now(), M{}
	show := func(q qualitySum) any {
		if q.n == 0 {
			return nil
		}
		return M{"n": q.n, "loss": math.Round(q.loss()*1000) / 10, "ms": math.Round(q.ms), "jitter": math.Round(q.jitter), "score": q.score()}
	}
	for id, k := range keys {
		week := b.quality.sum(k, now, qualityWeek)
		if week.n == 0 {
			continue
		}
		day := b.quality.sum(k, now, 24)
		score := day.score()
		if score < 0 {
			score = week.score()
		}
		out[id] = M{"score": score, "hour": show(b.quality.sum(k, now, 0)), "day": show(day), "week": show(week)}
	}
	return out
}

// QualityClear — кнопка «Очистить историю».
func (b *Backend) QualityClear() {
	b.quality.clear()
	b.pushQuality()
	b.Log("История качества серверов очищена.")
}

func (b *Backend) pushQuality() {
	p := b.qualityPublic()
	b.mu.Lock()
	b.qualityNow = p
	b.mu.Unlock()
	b.Emit("quality", p)
}
