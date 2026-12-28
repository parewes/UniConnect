package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

var smartStart = time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

// smartSim — группа серверов с выдуманными замерами: проверка раз в 15 секунд, как у настоящего цикла.
type smartSim struct {
	st    smartState
	cur   string
	order []string
	book  *qualityBook
	at    time.Time
	moves []string
}

func newSim(t *testing.T, cur string, order ...string) *smartSim {
	s := &smartSim{cur: cur, order: order, book: newQualityBook(filepath.Join(t.TempDir(), "quality.json")), at: smartStart}
	s.st.moved(s.at)
	return s
}

func (s *smartSim) members() map[string]smartMember {
	out := map[string]smartMember{}
	for _, t := range s.order {
		out[t] = smartMember{s.book.samples(t, s.at, smartWindow), s.book.sum(t, s.at, 24).loss()}
	}
	return out
}

// run — d времени подряд; ms говорит, что ответил сервер на проверку номер i.
func (s *smartSim) run(d time.Duration, game bool, ms func(server string, i int) int) {
	for i := 0; i < int(d/smartEvery); i++ {
		s.at = s.at.Add(smartEvery)
		for _, t := range s.order {
			if t == s.cur || !game && i%7 == 0 {
				s.book.add(t, ms(t, i), s.at)
			}
		}
		if to := s.st.better(s.at, s.cur, s.order, s.members(), 120, game, false); to != "" {
			s.st.moved(s.at)
			s.moves = append(s.moves, to)
			s.cur = to
		}
	}
}

func TestSmartKeepsGoodServer(t *testing.T) {
	for name, ms := range map[string]func(string, int) int{
		"другой чуть быстрее": func(s string, _ int) int { return map[string]int{"a": 140, "b": 60}[s] },
		"один долгий ответ из десяти": func(s string, i int) int {
			if s == "a" && i%10 == 5 {
				return 2500
			}
			return map[string]int{"a": 90, "b": 80}[s]
		},
		"один потерянный замер из десяти": func(s string, i int) int {
			if s == "a" && i%10 == 5 {
				return -1
			}
			return map[string]int{"a": 90, "b": 80}[s]
		},
		"другой быстрый, но теряет": func(s string, i int) int {
			if s == "b" && i%2 == 0 {
				return -1
			}
			return map[string]int{"a": 250, "b": 60}[s]
		},
	} {
		s := newSim(t, "a", "a", "b")
		s.run(time.Hour, false, ms)
		if len(s.moves) > 0 {
			t.Errorf("%s: сервер сменился %v", name, s.moves)
		}
	}
}

func TestSmartLeavesBadServer(t *testing.T) {
	for name, bad := range map[string]func(int) int{
		"задержка выросла": func(int) int { return 700 },
		"треть потерь": func(i int) int {
			if i%3 == 0 {
				return -1
			}
			return 90
		},
	} {
		good := func(srv string, _ int) int { return map[string]int{"a": 90, "b": 100, "c": 300}[srv] }
		worse := func(srv string, i int) int {
			if srv == "a" {
				return bad(i)
			}
			return good(srv, i)
		}
		for _, game := range []bool{false, true} { // в игре терпим: сервер отвечает, хоть и хуже
			s := newSim(t, "a", "a", "b", "c")
			s.run(20*time.Minute, false, good)
			if len(s.moves) > 0 {
				t.Fatalf("%s: сервер сменился, пока всё хорошо: %v", name, s.moves)
			}
			s.run(6*time.Minute, game, worse)
			if want := map[bool]string{false: "b", true: ""}[game]; strings.Join(s.moves, ",") != want {
				t.Errorf("%s, игра %v: переходы %v, а ожидалось «%s»", name, game, s.moves, want)
			}
		}
	}
}

// Оба сервера портятся по очереди: переходы редеют, а не идут каждые пару минут.
func TestSmartDoesNotRush(t *testing.T) {
	s := newSim(t, "a", "a", "b")
	for i := range 40 {
		s.run(3*time.Minute, false, func(srv string, _ int) int {
			if (srv == "a") == (i%2 == 0) {
				return 900
			}
			return 80
		})
	}
	if n := len(s.moves); n == 0 || n > 12 {
		t.Errorf("за два часа переходов: %d", n)
	}
}

func TestSmartInstead(t *testing.T) {
	at := smartStart
	ok := func(ms int, ago time.Duration) smartMember {
		return smartMember{samples: []probeSample{{at.Add(-ago), ms}}}
	}
	began := at.Add(-10 * time.Second)
	m := map[string]smartMember{"a": ok(-1, time.Second), "b": ok(300, 2*time.Second), "c": ok(90, 2*time.Second), "d": ok(20, time.Minute)}
	if to := instead(began, "a", []string{"a", "b", "c", "d"}, m); to != "c" { // d быстрее всех, но отвечал ещё до сбоя
		t.Errorf("замена упавшего: %q", to)
	}
	m = map[string]smartMember{"a": ok(-1, time.Second), "b": ok(-1, time.Second), "d": ok(20, time.Minute)}
	if to := instead(began, "a", []string{"a", "b", "d"}, m); to != "" {
		t.Errorf("не отвечает никто, а переходим на %q", to)
	}
}

func TestSmartFirst(t *testing.T) {
	at := smartStart
	one := func(ms int) smartMember { return smartMember{samples: []probeSample{{at, ms}}} }
	var st smartState
	if to := st.better(at, "a", []string{"a", "b"}, map[string]smartMember{"a": one(600), "b": one(70)}, 120, false, true); to != "b" {
		t.Errorf("сразу после подключения: %q", to)
	}
	if to := st.better(at, "a", []string{"a", "b"}, map[string]smartMember{"a": one(600), "b": one(70)}, 120, true, true); to != "" {
		t.Errorf("подключились в игре, а сервер меняется на %q", to)
	}
}

func TestQualityBook(t *testing.T) {
	file := filepath.Join(t.TempDir(), "quality.json")
	q := newQualityBook(file)
	q.setNet("home")
	at := smartStart
	for i := range 100 { // a: каждый десятый замер потерян; b работает всегда
		at = at.Add(time.Minute)
		ms := 100
		if i%10 == 9 {
			ms = -1
		}
		q.add("a", ms, at)
		q.add("b", 50, at)
	}
	if s := q.sum("a", at, 24); s.n != 100 || s.fail != 10 || s.ms != 100 || s.score() < 50 || s.score() > 70 {
		t.Errorf("сутки: %+v, рейтинг %d", s, s.score())
	}
	if s := q.sum("a", at, 0); s.n < 59 || s.n > 61 {
		t.Errorf("час: %+v", s)
	}
	// пропал интернет: молчат все целый час, серверы не виноваты
	for range 60 {
		at = at.Add(time.Minute)
		q.add("a", -1, at)
		q.add("b", -1, at)
	}
	at = at.Add(time.Minute)
	q.add("b", 50, at)
	if s := q.sum("b", at, 24); s.fail > 3 || s.score() < 90 {
		t.Errorf("за пропавший интернет наказан сервер: %+v, рейтинг %d", s, s.score())
	}
	q.save()
	data, _ := os.ReadFile(file)
	if len(data) == 0 || strings.Contains(string(data), "server") {
		t.Errorf("файл: %.200s", data)
	}
	again := newQualityBook(file)
	again.setNet("home")
	if a, b := again.sum("a", at, 24), q.sum("a", at, 24); a != b {
		t.Errorf("после перезапуска %+v, а было %+v", a, b)
	}
	if again.setNet("cafe"); again.sum("a", at, 24).n != 0 {
		t.Error("в другой сети своя история")
	}
	if s := q.sum("b", at.Add(8*24*time.Hour), qualityWeek); s.n != 0 {
		t.Errorf("через неделю: %+v", s)
	}
	_ = os.WriteFile(file, []byte(`{"nets":{"x":{"a":null,"b":{"h":{"5":null,"6":[1]}}},"y":null}}`), 0o644)
	broken := newQualityBook(file)
	broken.setNet("x")
	broken.add("b", 10, at)
	broken.save()
	if broken.sum("b", at, 24).n != 1 {
		t.Error("испорченный файл")
	}
}

func TestQualityKey(t *testing.T) {
	a := M{"id": "1", "name": "Германия", "protocol": "vless", "address": "de.test", "port": 443, "uuid": "secret"}
	k := qualityKey(a)
	if k == "" || k != qualityKey(Merge(a, M{"id": "2", "name": "Германия, осталось 5 ГБ", "subId": "s"})) {
		t.Error("отпечаток зависит от имени")
	}
	if k == qualityKey(Merge(a, M{"address": "nl.test"})) || qualityKey(M{"id": "g", "protocol": "auto", "autoGroup": M{}}) != "" {
		t.Error("отпечаток")
	}
}

func TestSmartGroups(t *testing.T) {
	cfg := func() M {
		ss := func(tag, host string) M {
			return M{"type": "shadowsocks", "tag": tag, "server": host, "server_port": 1}
		}
		return M{"outbounds": L{M{"type": "selector", "tag": "proxy", "outbounds": L{"A", "B", "C"}, "default": "A"}, ss("A", "1.1.1.1"), ss("B", "2.2.2.2"), ss("C", "3.3.3.3")}}
	}
	group := []groupInfo{{g: M{"id": "g1", "autoGroup": M{"mode": "fast", "tolerance": 500}}, members: []M{{"id": "a"}, {"id": "b"}}}}
	kind := func(c M, tag string) M {
		for _, o := range objs(c["outbounds"]) {
			if Str(o["tag"]) == tag {
				return o
			}
		}
		return nil
	}
	b := testBackend(t, M{"servers": L{server("a", "s", "A", "1.1.1.1"), server("b", "s", "B", "2.2.2.2"), server("c", "s", "C", "3.3.3.3")}})
	for range 10 { // по истории лучший — B
		b.quality.add(qualityKey(b.serverByID("a")), 700, time.Now())
		b.quality.add(qualityKey(b.serverByID("b")), 60, time.Now())
	}
	c := cfg()
	h := selectionConfig(c, M{"a": "A", "b": "B", "c": "C"}, group, nil, "a", "", false, "", true, true, []string{"a", "b", "c"}, true, true)
	b.seedSmart(c, h)
	pool, grp := kind(c, "pool"), kind(c, "grp-g1")
	if Str(pool["type"]) != "selector" || pool["interrupt_exist_connections"] != false || Str(pool["default"]) != "B" || h.first["pool"] != "B" {
		t.Errorf("авто-выбор: %v", pool)
	}
	if Str(grp["type"]) != "selector" || h.tolerance["grp-g1"] != 500 || !slices.Equal(h.smart["grp-g1"], []string{"A", "B"}) || h.ids["B"] != "b" {
		t.Errorf("своя группа: %v %+v", grp, h)
	}
	b.smart.now["pool"] = "C" // переподключение не меняет выбранный сервер
	if b.seedSmart(c, h); h.first["pool"] != "C" {
		t.Errorf("после переподключения: %v", h.first)
	}
	old := cfg()
	if h := selectionConfig(old, M{"a": "A", "b": "B", "c": "C"}, group, nil, "a", "", false, "", true, true, []string{"a", "b"}, true, false); Str(kind(old, "pool")["type"]) != "urltest" || len(h.smart) != 0 {
		t.Error("выключенная настройка: сервер должно выбирать ядро, как раньше")
	}
}

// Полный сброс: истории и выбранных серверов не остаётся ни в файле, ни в памяти, а второй цикл проверок не запускается.
func TestSmartReset(t *testing.T) {
	b := testBackend(t, M{"servers": L{server("a", "s", "A", "1.1.1.1")}})
	key := qualityKey(b.serverByID("a"))
	for range 10 {
		b.quality.add(key, 50, time.Now())
	}
	b.smart.now["pool"] = "A"
	b.pushQuality()
	if len(b.qualityNow) != 1 {
		t.Fatalf("история: %v", b.qualityNow)
	}
	b.quality.clear()
	b.smart.forget()
	b.pushQuality()
	if len(b.qualityNow) != 0 || len(b.smart.now) != 0 || b.quality.sum(key, time.Now(), 0).n != 0 {
		t.Errorf("после сброса осталось: %v %v", b.qualityNow, b.smart.now)
	}
	b.smart.runs.Store(true)
	done := make(chan struct{})
	go func() { b.smartLoop(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		b.quitting.Store(true)
		t.Error("запустился второй цикл проверок")
	}
}

func TestSmartHint(t *testing.T) {
	for line, want := range map[string]bool{
		"ERROR [123 5.0s] connection: open connection to example.com:443 using outbound/vless[DE 1]: dial tcp 1.2.3.4:443: i/o timeout": true,
		"ERROR [123 5.0s] connection: open connection to ya.ru:443 using outbound/direct[direct]: dial tcp: i/o timeout":                false,
		"INFO sing-box started": false,
	} {
		if smartHint(line) != want {
			t.Errorf("%v: %s", !want, line)
		}
	}
}
