package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

var reANSI = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// Core — процесс UniConnect Core (sing-box + Xray + mihomo в одном файле).
// Останавливается закрытием stdin: в Windows так адаптер TUN успевает удалиться.
type Core struct {
	Dir, RootDir string
	OnLog        func(string)
	OnExit       func(code int, tail []string)

	mu    sync.Mutex
	cmd   *exec.Cmd
	stdin io.WriteCloser
	tail  []string
	done  chan struct{}
	ver   string
	feats map[string]bool // типы выходов, которые знает ядро (uniconnect-core protocols)
}

// Has — знает ли ядро тип выхода (например "balance"). Список спрашивается у ядра один раз.
func (c *Core) Has(typ string) bool {
	c.mu.Lock()
	f := c.feats
	c.mu.Unlock()
	if f == nil {
		f = map[string]bool{}
		if c.Installed() {
			cmd := exec.Command(c.Bin(), "protocols")
			hideWindow(cmd)
			if out, err := cmd.Output(); err == nil {
				var list []M
				if json.Unmarshal(out, &list) == nil {
					for _, p := range list {
						f[Str(p["type"])] = true
					}
				}
			}
		}
		c.mu.Lock()
		c.feats = f
		c.mu.Unlock()
	}
	return f[typ]
}

// HasBalance — группа «balance» (все участники вместе) есть в этом ядре.
func (c *Core) HasBalance() bool { return c.Has("balance") }

func exeName(n string) string {
	if isWindows {
		return n + ".exe"
	}
	return n
}

func (c *Core) Bin() string {
	if p := os.Getenv("UNICONNECT_CORE"); p != "" {
		return p
	}
	name := exeName("uniconnect-core")
	for _, p := range []string{filepath.Join(c.RootDir, "bin", name), filepath.Join(c.RootDir, name), filepath.Join(c.RootDir, "app", "bin", name), filepath.Join(c.Dir, name)} {
		if exists(p) {
			return p
		}
	}
	return filepath.Join(c.RootDir, "bin", name)
}

func (c *Core) Installed() bool    { return exists(c.Bin()) }
func (c *Core) RuleSetDir() string { return filepath.Join(c.Dir, "rulesets") }

func (c *Core) Version() string {
	if c.ver != "" || !c.Installed() {
		return c.ver
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.Bin(), "version")
	hideWindow(cmd)
	out, _ := cmd.Output()
	// «uniconnect-core 1.0.0 (sing-box 1.14.6, Xray 25.10.15, mihomo 1.19.34)» → «1.0.0 (sing-box …)»
	first := strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
	if m := regexp.MustCompile(`(?i)^uniconnect-core\s+v?(.+)$`).FindStringSubmatch(first); m != nil {
		c.ver = strings.TrimSpace(m[1])
	} else if m := regexp.MustCompile(`(?i)version\s+v?([\w.\-+]+)`).FindStringSubmatch(string(out)); m != nil {
		c.ver = m[1]
	}
	return c.ver
}

func (c *Core) Status() M {
	return M{"uni": c.Installed(), "uniVersion": c.Version(), "uniPath": c.Bin(), "xray": false, "singbox": false, "awg": false, "wintun": true, "dir": c.Dir}
}

func (c *Core) Tail() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string{}, c.tail...)
}

func (c *Core) Test(cfg string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.Bin(), "check", "-c", cfg, "-D", c.Dir)
	cmd.Dir = c.Dir
	hideWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		why := strings.TrimSpace(reANSI.ReplaceAllString(string(out), ""))
		return fmt.Errorf("UniConnect Core не принял конфиг: %s", OrS(why, err.Error()))
	}
	return nil
}

func (c *Core) Start(cfg string, readyPort int) error {
	cmd := exec.Command(c.Bin(), "run", "-c", cfg, "-D", c.Dir, "--stop-on-stdin-close")
	cmd.Dir = c.Dir
	hideWindow(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("UniConnect Core не запустился: %v", err)
	}
	done := make(chan struct{})
	c.mu.Lock()
	c.cmd, c.stdin, c.tail, c.done = cmd, stdin, nil, done
	c.mu.Unlock()
	go func() {
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			line := reANSI.ReplaceAllString(sc.Text(), "")
			if strings.TrimSpace(line) == "" {
				continue
			}
			c.mu.Lock()
			c.tail = append(c.tail, line)
			if len(c.tail) > 30 {
				c.tail = c.tail[1:]
			}
			c.mu.Unlock()
			if c.OnLog != nil {
				c.OnLog(line)
			}
		}
	}()
	go func() {
		_ = cmd.Wait()
		pw.Close()
		close(done)
		c.mu.Lock()
		mine := c.cmd == cmd // остановка по нашей команде уже обнулила c.cmd
		if mine {
			c.cmd, c.stdin = nil, nil
		}
		tail := append([]string{}, c.tail...)
		c.mu.Unlock()
		if mine && c.OnExit != nil {
			c.OnExit(cmd.ProcessState.ExitCode(), tail)
		}
	}()
	// ждём не фиксированное время, а готовности: API ядра открывается последним, после TUN и всех входов
	deadline := time.Now().Add(25 * time.Second)
	for {
		select {
		case <-done:
			t := c.Tail()
			return fmt.Errorf("UniConnect Core сразу завершился (код %d).\n%s", cmd.ProcessState.ExitCode(), strings.Join(t[max(0, len(t)-8):], "\n"))
		case <-time.After(50 * time.Millisecond):
		}
		if readyPort > 0 {
			if cn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", readyPort), 300*time.Millisecond); err == nil {
				cn.Close()
				return nil
			}
		}
		if time.Now().After(deadline) || (readyPort == 0 && time.Now().After(deadline.Add(-22*time.Second))) {
			return nil
		}
	}
}

func (c *Core) Running() bool { c.mu.Lock(); defer c.mu.Unlock(); return c.cmd != nil }

func (c *Core) Stop() {
	c.mu.Lock()
	cmd, stdin, done := c.cmd, c.stdin, c.done
	c.cmd, c.stdin = nil, nil
	c.mu.Unlock()
	if cmd == nil {
		return
	}
	if stdin != nil {
		stdin.Close() // просим закрыться само (снимет TUN), и только если не успело — убиваем
	}
	select {
	case <-done:
	case <-time.After(4 * time.Second):
		_ = cmd.Process.Kill()
		select {
		case <-done:
		case <-time.After(time.Second):
		}
	}
}

func download(rawURL, file string) error {
	res, err := httpGet(rawURL, nil, 60*time.Second)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("HTTP %d", res.StatusCode)
	}
	part := file + ".part"
	f, err := os.Create(part)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, res.Body)
	f.Close()
	if err != nil {
		os.Remove(part)
		return err
	}
	return os.Rename(part, file)
}

// EnsureRuleSets — скачать недостающие наборы правил (.srs); возвращает теги тех, что есть.
func (c *Core) EnsureRuleSets(list []M, progress func(string)) map[string]bool {
	_ = os.MkdirAll(c.RuleSetDir(), 0o755)
	ok := map[string]bool{}
	for _, r := range list {
		file := filepath.Join(c.RuleSetDir(), Str(r["file"]))
		if exists(file) {
			ok[Str(r["tag"])] = true
			continue
		}
		progress("Скачиваю набор правил " + Str(r["tag"]) + "…")
		for _, u := range RulesetURLs(Str(r["kind"]), Str(r["name"])) {
			if download(u, file) == nil {
				ok[Str(r["tag"])] = true
				break
			}
		}
	}
	return ok
}

var reSrs = regexp.MustCompile(`^(geosite|geoip)-(.+)\.srs$`)

// RefreshRuleSets — перекачать уже скачанные наборы правил.
func (c *Core) RefreshRuleSets(progress func(string, float64)) (total, ok int) {
	entries, _ := os.ReadDir(c.RuleSetDir())
	var files []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".srs") {
			files = append(files, e.Name())
		}
	}
	for i, f := range files {
		m := reSrs.FindStringSubmatch(f)
		if m == nil {
			continue
		}
		total++
		progress("Обновляю наборы правил…", float64(i)/float64(len(files)))
		for _, u := range RulesetURLs(m[1], m[2]) {
			if download(u, filepath.Join(c.RuleSetDir(), f)) == nil {
				ok++
				break
			}
		}
	}
	return
}

var errNoCore = errors.New("Не найдено ядро UniConnect Core (uniconnect-core.exe рядом с программой). Переустановите программу.")
