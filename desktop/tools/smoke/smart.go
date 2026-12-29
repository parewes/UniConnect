package main

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Умное переключение на настоящей программе и ядре: три «сервера» — это три дороги к одному тестовому серверу. Дороге можно
// добавить задержку или заставить её замолчать, не закрывая соединений, как это бывает с настоящими серверами.

type road struct {
	l     net.Listener
	to    string
	delay atomic.Int64 // мс до первого ответа в соединении
	dead  atomic.Bool
}

func newRoad(to string, delay time.Duration) (*road, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	r := &road{l: l, to: to}
	r.delay.Store(delay.Milliseconds())
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go r.serve(c)
		}
	}()
	return r, nil
}

func (r *road) serve(c net.Conn) {
	defer c.Close()
	if r.dead.Load() {
		_, _ = io.Copy(io.Discard, c)
		return
	}
	s, err := net.Dial("tcp", r.to)
	if err != nil {
		return
	}
	defer s.Close()
	pipe := func(dst, src net.Conn, wait bool) {
		b := make([]byte, 32<<10)
		for {
			n, err := src.Read(b)
			if wait && n > 0 {
				time.Sleep(time.Duration(r.delay.Load()) * time.Millisecond)
				wait = false
			}
			if n > 0 && !r.dead.Load() {
				if _, err := dst.Write(b[:n]); err != nil {
					break
				}
			}
			if err != nil {
				break
			}
		}
		_ = dst.Close()
		_ = src.Close()
	}
	go pipe(s, c, false)
	pipe(c, s, true)
}

// stream — долгое соединение через прокси программы, как у игры, звонка или загрузки.
type stream struct {
	mu   sync.Mutex
	last time.Time
	err  error
	body io.Closer
}

func openStream(client *http.Client, link string) (*stream, error) {
	res, err := client.Get(link)
	if err != nil {
		return nil, err
	}
	s := &stream{last: time.Now(), body: res.Body}
	go func() {
		defer res.Body.Close()
		b := make([]byte, 100)
		for {
			n, err := res.Body.Read(b)
			s.mu.Lock()
			if n > 0 {
				s.last = time.Now()
			}
			s.err = err
			s.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	return s, nil
}

func (s *stream) state() (flows, closed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err == nil && time.Since(s.last) < 3*time.Second, s.err != nil
}

func (s *stream) close() { _ = s.body.Close() }

// check — соединение живо: данные идут.
func (s *stream) check() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	if d := time.Since(s.last); d > time.Second {
		return fmt.Errorf("данных нет %.1f с", d.Seconds())
	}
	return nil
}

func checkSmart(dir string) error {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "uc-smart-")
	if err != nil {
		return err
	}
	link, _, stop, err := startServer(dir, tmp, everything)
	if err != nil {
		return err
	}
	defer stop()
	u, err := url.Parse(link)
	if err != nil {
		return err
	}
	roads, links := map[string]*road{}, []string{}
	for _, x := range []struct {
		name  string
		delay time.Duration
	}{{"slow", 300 * time.Millisecond}, {"middle", 70 * time.Millisecond}, {"fast", 30 * time.Millisecond}} {
		r, err := newRoad(u.Host, x.delay)
		if err != nil {
			return err
		}
		defer r.l.Close()
		roads[x.name] = r
		links = append(links, strings.Replace(strings.Split(link, "#")[0], u.Host, r.l.Addr().String(), 1)+"#"+x.name)
	}
	p, err := startProgram(dir, tmp, map[string]any{"gameMode": true})
	if err != nil {
		return err
	}
	defer p.kill()
	if _, err := p.call("addLinks", strings.Join(links, "\n")); err != nil {
		return p.fail("ссылки не добавились", err)
	}
	state := func() map[string]any {
		_, _ = p.call("panelWatch")
		st, _ := p.call("getState")
		m, _ := st.(map[string]any)
		return m
	}
	servers, _ := state()["servers"].([]any)
	if len(servers) != 3 {
		return p.fail("ссылки не добавились", fmt.Errorf("серверов: %d", len(servers)))
	}
	if _, err := p.call("selectServer", servers[0].(map[string]any)["id"]); err != nil {
		return p.fail("сервер не выбран", err)
	}
	if _, err := p.call("setSettings", map[string]any{"autoPick": true}); err != nil { // после выбора: ручной выбор его выключает
		return p.fail("«Авто-выбор» не включился", err)
	}
	if err := p.connect(); err != nil {
		return err
	}

	current := func() string {
		t, _ := state()["traffic"].(map[string]any)
		s, _ := t["autoNow"].(string)
		return s
	}
	becomes := func(want string, limit time.Duration) error {
		return wait(limit, func() error {
			if got := current(); got != want {
				return fmt.Errorf("работает «%s», а должен «%s»", got, want)
			}
			return nil
		})
	}
	stays := func(want string, d time.Duration) error {
		for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(time.Second) {
			if got := current(); got != want && got != "" {
				return fmt.Errorf("сервер сменился на «%s», а должен оставаться «%s»", got, want)
			}
		}
		return nil
	}
	proxy := &url.URL{Scheme: "http", Host: fmt.Sprintf("127.0.0.1:%d", p.httpPort)}
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true, ResponseHeaderTimeout: 10 * time.Second}}
	opens := func() error {
		return wait(40*time.Second, func() error {
			res, err := client.Get(target)
			if err != nil {
				return err
			}
			defer res.Body.Close()
			b, _ := io.ReadAll(io.LimitReader(res.Body, 100))
			if string(b) != answer {
				return fmt.Errorf("ответ %d %q", res.StatusCode, b)
			}
			return nil
		})
	}
	logged := func(text string) bool {
		b, _ := os.ReadFile(filepath.Join(p.data, "server.log"))
		return strings.Contains(string(b), text)
	}

	var first, second *stream
	for _, s := range []struct {
		name string
		do   func() error
	}{
		{"после подключения выбран самый быстрый", func() error {
			if err := becomes("fast", 40*time.Second); err != nil {
				return err
			}
			if err := opens(); err != nil {
				return err
			}
			first, err = openStream(client, "http://example.com/stream")
			return err
		}},
		{"один долгий ответ сервер не меняет", func() error {
			roads["fast"].delay.Store(2500)
			time.Sleep(10 * time.Second)
			roads["fast"].delay.Store(30)
			return stays("fast", 50*time.Second)
		}},
		{"сервер стал хуже надолго: переход, открытое соединение живо", func() error {
			roads["fast"].delay.Store(900)
			if err := becomes("middle", 6*time.Minute); err != nil {
				return err
			}
			time.Sleep(3 * time.Second)
			if flows, _ := first.state(); !flows {
				return errors.New("открытое соединение оборвалось")
			}
			return opens()
		}},
		{"сервер замолчал: быстрый переход, его соединения закрыты", func() error {
			if second, err = openStream(client, "http://example.com/stream"); err != nil {
				return err
			}
			roads["middle"].dead.Store(true)
			if err := becomes("slow", time.Minute); err != nil {
				return err
			}
			if err := wait(15*time.Second, func() error {
				if _, closed := second.state(); !closed {
					return errors.New("соединение через упавший сервер висит")
				}
				return nil
			}); err != nil {
				return err
			}
			if flows, _ := first.state(); !flows { // оно идёт через «fast», его сбой не касается
				return errors.New("закрылось чужое соединение")
			}
			return opens()
		}},
		{"пропал интернет: не отвечает никто, сервер остаётся", func() error {
			for _, r := range roads {
				r.dead.Store(true)
			}
			if err := stays("slow", 45*time.Second); err != nil {
				return err
			}
			if !logged("не отвечает ни один сервер") {
				return errors.New("в журнале нет строки о том, что пропал интернет")
			}
			for _, r := range roads {
				r.dead.Store(false)
			}
			if err := opens(); err != nil {
				return err
			}
			return stays("slow", 30*time.Second)
		}},
		{"идёт игра, сервер замолчал: всё равно переходим", func() error {
			self, err := os.Executable()
			if err != nil {
				return err
			}
			data, err := os.ReadFile(self)
			if err != nil {
				return err
			}
			game := filepath.Join(tmp, "cs2.exe")
			if err := os.WriteFile(game, data, 0o755); err != nil {
				return err
			}
			c := exec.Command(game, "sleep")
			if err := c.Start(); err != nil {
				return err
			}
			defer func() { _ = c.Process.Kill(); _, _ = c.Process.Wait() }()
			if err := wait(30*time.Second, func() error {
				if !logged("Игра запущена") {
					return errors.New("программа не заметила игру")
				}
				return nil
			}); err != nil {
				return err
			}
			roads["slow"].dead.Store(true)
			if err := becomes("middle", 90*time.Second); err != nil {
				return err
			}
			return opens()
		}},
		{"история записана, адресов и имён в ней нет", func() error {
			q, _ := state()["quality"].(map[string]any)
			if len(q) != 3 {
				return fmt.Errorf("в окне история %d серверов из 3", len(q))
			}
			b, err := os.ReadFile(filepath.Join(p.data, "quality.json"))
			if err != nil {
				return err
			}
			for _, s := range []string{"127.0.0.1", "smoke-test", "middle", "aes-128"} {
				if strings.Contains(string(b), s) {
					return fmt.Errorf("в файле истории есть %q", s)
				}
			}
			return nil
		}},
	} {
		t := time.Now()
		if err := s.do(); err != nil {
			return p.fail(s.name, err)
		}
		fmt.Printf("OK %s (%.0f с)\n", s.name, time.Since(t).Seconds())
	}
	b, _ := os.ReadFile(filepath.Join(p.data, "server.log"))
	for _, l := range strings.Split(string(b), "\n") {
		if strings.Contains(l, "Умное переключение") {
			fmt.Println(strings.TrimSpace(l))
		}
	}
	return nil
}
