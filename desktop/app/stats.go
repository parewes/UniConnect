package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Stats — трафик и соединения из clash_api ядра (как StatsCollector в JS).
type Stats struct {
	getInfo func() M
	emit    func(string, any)

	mu     sync.Mutex
	until  time.Time
	ticker *time.Ticker
	prev   M
	last   M
	live   []M
	errors int
}

func (s *Stats) Last() any {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.last == nil {
		return nil
	}
	return s.last
}

func (s *Stats) Watch() {
	s.mu.Lock()
	s.until = time.Now().Add(15 * time.Second)
	start := s.ticker == nil
	if start {
		s.ticker = time.NewTicker(1500 * time.Millisecond)
	}
	t := s.ticker
	s.mu.Unlock()
	if start {
		go func() {
			s.tick()
			for range t.C {
				if !s.tick() {
					return
				}
			}
		}()
	}
}

func (s *Stats) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ticker != nil {
		s.ticker.Stop()
		s.ticker = nil
	}
	s.prev, s.last, s.live = nil, nil, nil
}

func (s *Stats) Reset() {
	s.mu.Lock()
	s.prev, s.last, s.live, s.errors = nil, nil, nil, 0
	s.mu.Unlock()
}

func clashGet(port int, secret, path string) (M, error) {
	req, _ := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d%s", port, path), nil)
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	res, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("clash_api %d", res.StatusCode)
	}
	var m M
	return m, json.NewDecoder(res.Body).Decode(&m)
}

func num(v any) float64 { f, _ := Num(v); return f }

var reSep = regexp.MustCompile(`[\\/]`)

func parseClash(j M) (up, down, mem float64, list []M) {
	for _, c := range objs(j["connections"]) {
		md := Obj(c["metadata"])
		start, _ := time.Parse(time.RFC3339Nano, Str(c["start"]))
		proc := Str(md["process"])
		if proc == "" && Str(md["processPath"]) != "" {
			parts := reSep.Split(Str(md["processPath"]), -1)
			proc = parts[len(parts)-1]
		}
		out := ""
		if ch := Arr(c["chains"]); len(ch) > 0 {
			out = Str(ch[0])
		}
		list = append(list, M{"id": c["id"], "start": start.UnixMilli(), "network": Str(md["network"]), "host": OrS(Str(md["host"]), Str(md["destinationIP"])),
			"ip": Str(md["destinationIP"]), "port": num(md["destinationPort"]), "process": proc, "path": Str(md["processPath"]), "inbound": Str(md["type"]), "outbound": out,
			"rule": Str(c["rule"]), "up": num(c["upload"]), "down": num(c["download"])})
	}
	return num(j["uploadTotal"]), num(j["downloadTotal"]), num(j["memory"]), list
}

var reSrvTag = regexp.MustCompile(`^srv-([^-]+)`)

func outboundLabel(tag string, names map[string]string) string {
	switch tag {
	case "":
		return "—"
	case "direct":
		return "Напрямую"
	case "block":
		return "Блок"
	case "proxy":
		return "VPN"
	case Tags["tgws"]:
		return "Напрямую · WebSocket"
	}
	if m := reSrvTag.FindStringSubmatch(tag); m != nil {
		if n, ok := names[m[1]]; ok {
			return "VPN · " + n
		}
		return "VPN (другой сервер)"
	}
	return tag
}

func aggregate(list []M, names map[string]string) M {
	type acc struct {
		name     string
		up, down float64
		count    int
		outs     []string
	}
	proc, out := map[string]*acc{}, map[string]*acc{}
	for _, c := range list {
		p := OrS(Str(c["process"]), "—")
		label := outboundLabel(Str(c["outbound"]), names)
		a := proc[p]
		if a == nil {
			a = &acc{name: p}
			proc[p] = a
		}
		a.up += num(c["up"])
		a.down += num(c["down"])
		a.count++
		if !strings.Contains("\x00"+strings.Join(a.outs, "\x00")+"\x00", "\x00"+label+"\x00") {
			a.outs = append(a.outs, label)
		}
		o := out[label]
		if o == nil {
			o = &acc{name: label}
			out[label] = o
		}
		o.up += num(c["up"])
		o.down += num(c["down"])
		o.count++
	}
	top := func(m map[string]*acc, withOuts bool) L {
		var l []*acc
		for _, a := range m {
			l = append(l, a)
		}
		sort.Slice(l, func(i, j int) bool {
			x, y := l[i].up+l[i].down, l[j].up+l[j].down
			if x != y {
				return x > y
			}
			return l[i].count > l[j].count
		})
		r := L{}
		for _, a := range l {
			e := M{"name": a.name, "up": a.up, "down": a.down, "count": a.count}
			if withOuts {
				e["outbounds"] = ToL(a.outs)
			}
			r = append(r, e)
		}
		return r
	}
	bp := top(proc, true)
	return M{"byProcess": bp[:min(30, len(bp))], "byOutbound": top(out, false)}
}

func (s *Stats) tick() bool {
	s.mu.Lock()
	expired := time.Now().After(s.until)
	s.mu.Unlock()
	if expired {
		s.Stop()
		return false
	}
	info := s.getInfo()
	if info == nil {
		s.mu.Lock()
		s.prev, s.last = nil, nil
		s.mu.Unlock()
		s.emit("traffic", nil)
		return true
	}
	j, err := clashGet(Int(info["apiPort"]), Str(info["secret"]), "/connections")
	autoNow := ""
	if err == nil && Truthy(info["auto"]) { // какой протокол сейчас выбрал автовыбор
		if j2, e2 := clashGet(Int(info["apiPort"]), Str(info["secret"]), "/proxies/"+url.PathEscape(OrS(Str(info["autoTag"]), "proxy-auto"))); e2 == nil {
			autoNow = Str(j2["now"])
		}
	}
	s.mu.Lock()
	if err != nil {
		s.errors++
		if s.errors == 1 { // одиночный сбой при старте ядра — не показываем
			s.mu.Unlock()
			return true
		}
		s.last = Merge(CopyM(Or(s.last, M{})), M{"error": err.Error()})
		last := s.last
		s.mu.Unlock()
		s.emit("traffic", last)
		return true
	}
	s.errors = 0
	up, down, mem, list := parseClash(j)
	s.live = list
	now := time.Now()
	upS, downS := 0, 0
	if s.prev != nil {
		dt := max(0.2, now.Sub(time.UnixMilli(int64(Int(s.prev["at"])))).Seconds())
		if pu := num(s.prev["up"]); up >= pu {
			upS = int((up - pu) / dt)
		}
		if pd := num(s.prev["down"]); down >= pd {
			downS = int((down - pd) / dt)
		}
	}
	s.last = M{"at": now.UnixMilli(), "kind": "singbox", "autoNow": autoNow, "up": up, "down": down, "upSpeed": upS, "downSpeed": downS, "conns": len(list), "memory": mem, "via": nil, "direct": nil}
	s.prev = M{"at": now.UnixMilli(), "up": up, "down": down}
	last := s.last
	s.mu.Unlock()
	s.emit("traffic", last)
	return true
}

func (s *Stats) Connections() M {
	info := s.getInfo()
	if info == nil {
		return Merge(M{"kind": nil, "total": 0, "list": L{}}, aggregate(nil, nil))
	}
	names, _ := info["names"].(map[string]string)
	s.mu.Lock()
	live := append([]M{}, s.live...)
	s.mu.Unlock()
	sort.Slice(live, func(i, j int) bool { return num(live[i]["start"]) > num(live[j]["start"]) })
	list := L{}
	for _, c := range live[:min(300, len(live))] {
		list = append(list, Merge(CopyM(c), M{"outboundLabel": outboundLabel(Str(c["outbound"]), names)}))
	}
	return Merge(M{"kind": "singbox", "total": len(live), "list": list}, aggregate(live, names))
}
