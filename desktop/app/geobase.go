package app

import (
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Базы правил (GeoSite, GeoIP): списки доменов и адресов в файлах .srs. Новый файл встаёт на место прежнего, только если он целый: тот
// формат, распаковывается до конца, не похудел в несколько раз и ядро его читает. Прежний остаётся рядом (.bak). Суммы SHA-256 лежат в
// rulesets.json: по ним видно, что файл на диске испортился, и тогда возвращается прежний или тот, что лежит в самой программе.
// Авторы списков сумм для .srs не публикуют, поэтому подлинность держится на HTTPS с проверкой сертификата.

const (
	geoMost  = 64 << 20
	geoRetry = 6 * time.Hour // не получилось: повторить раньше, чем через неделю
)

type geoBook struct {
	mu    sync.Mutex
	files map[string]geoFile
	fine  map[string]string // имя → размер и время файла, который уже проверен
}

type geoFile struct {
	SHA256 string `json:"sha256"`
	Size   int    `json:"size"`
	From   string `json:"from"`
	At     int64  `json:"at"`
}

func (c *Core) geoFile() string { return filepath.Join(c.RuleSetDir(), "rulesets.json") }

// под geo.mu
func (c *Core) loadGeo() {
	if c.geo.files != nil {
		return
	}
	c.geo.files, c.geo.fine = map[string]geoFile{}, map[string]string{}
	if data, err := os.ReadFile(c.geoFile()); err == nil {
		_ = json.Unmarshal(data, &c.geo.files)
		if c.geo.files == nil {
			c.geo.files = map[string]geoFile{}
		}
	}
}

func (c *Core) saveGeo() {
	data, _ := json.MarshalIndent(c.geo.files, "", "  ")
	_ = writeWhole(c.geoFile(), data)
}

// checkSRS — целый ли файл: подпись формата, версия и сжатое содержимое до последнего байта (у zlib в конце контрольная сумма).
func checkSRS(data []byte) error {
	if len(data) < 12 || string(data[:3]) != "SRS" {
		return errors.New("это не список правил")
	}
	if data[3] < 1 || data[3] > 4 {
		return fmt.Errorf("версия списка %d ядру не знакома", data[3])
	}
	z, err := zlib.NewReader(bytes.NewReader(data[4:]))
	if err != nil {
		return errors.New("список повреждён")
	}
	n, err := io.Copy(io.Discard, io.LimitReader(z, 1<<30))
	if err != nil || n == 0 {
		return errors.New("список повреждён или оборван")
	}
	return nil
}

func sumOf(data []byte) string { s := sha256.Sum256(data); return hex.EncodeToString(s[:]) }

// putRuleSet — поставить новый список на место прежнего. changed — содержимое другое.
func (c *Core) putRuleSet(name string, data []byte, from string) (changed bool, err error) {
	if err := checkSRS(data); err != nil {
		return false, err
	}
	file := filepath.Join(c.RuleSetDir(), name)
	old, _ := os.ReadFile(file)
	if checkSRS(old) != nil {
		old = nil
	}
	c.geo.mu.Lock()
	defer c.geo.mu.Unlock()
	c.loadGeo()
	if bytes.Equal(old, data) {
		c.geo.files[name] = geoFile{sumOf(data), len(data), from, time.Now().UnixMilli()}
		c.saveGeo()
		return false, nil
	}
	if len(old) > 4096 && len(data) < len(old)/5 { // список сократили в пять раз: скорее ошибка у автора, чем обновление
		return false, fmt.Errorf("новый список подозрительно мал: %d байт вместо %d", len(data), len(old))
	}
	part := filepath.Join(c.RuleSetDir(), "new-"+name)
	defer os.Remove(part)
	if err := os.WriteFile(part, data, 0o644); err != nil {
		return false, err
	}
	if c.readable != nil {
		if err := c.readable(part); err != nil {
			return false, fmt.Errorf("ядро не читает новый список: %w", err)
		}
	}
	if old != nil {
		_ = writeWhole(file+".bak", old)
	}
	if err := os.Rename(part, file); err != nil {
		return false, err
	}
	c.geo.files[name] = geoFile{sumOf(data), len(data), from, time.Now().UnixMilli()}
	delete(c.geo.fine, name)
	c.saveGeo()
	return true, nil
}

// goodRuleSet — список на месте и целый. Испорченный заменяется прежним или тем, что лежит в программе.
func (c *Core) goodRuleSet(name string) bool {
	file := filepath.Join(c.RuleSetDir(), name)
	c.geo.mu.Lock()
	defer c.geo.mu.Unlock()
	c.loadGeo()
	st, err := os.Stat(file)
	if err == nil && c.geo.fine[name] == fmt.Sprint(st.Size(), st.ModTime().UnixNano()) {
		return true // этот самый файл уже проверен
	}
	good := func(data []byte, want string) bool {
		return checkSRS(data) == nil && (want == "" || sumOf(data) == want)
	}
	fine := func() bool {
		if st, err := os.Stat(file); err == nil {
			c.geo.fine[name] = fmt.Sprint(st.Size(), st.ModTime().UnixNano())
		}
		return true
	}
	if data, err := os.ReadFile(file); err == nil && good(data, c.geo.files[name].SHA256) {
		return fine()
	}
	broken := err == nil
	if data, err := os.ReadFile(file + ".bak"); err == nil && good(data, "") && writeWhole(file, data) == nil {
		c.geo.files[name] = geoFile{sumOf(data), len(data), "прежняя копия", time.Now().UnixMilli()}
		c.saveGeo()
		c.say("Базы правил: " + name + " повреждён, возвращена прежняя копия.")
		return fine()
	}
	if seedRuleSet(file) {
		if data, err := os.ReadFile(file); err == nil {
			c.geo.files[name] = geoFile{sumOf(data), len(data), "из программы", time.Now().UnixMilli()}
			c.saveGeo()
		}
		return fine()
	}
	if broken {
		c.say("Базы правил: " + name + " повреждён, прежней копии нет: скачиваю заново.")
		_ = os.Remove(file)
	}
	return false
}

func (c *Core) say(s string) {
	if c.OnLog != nil {
		c.OnLog(s)
	}
}

// fetchRuleSet — скачать список: источники по очереди, пока один не даст целый файл.
func (c *Core) fetchRuleSet(kind, name, file string) (changed bool, err error) {
	err = errors.New("нет источников")
	for _, u := range RulesetURLs(kind, name) {
		var data []byte
		if data, err = geoFetch(u); err != nil {
			continue
		}
		if changed, err = c.putRuleSet(file, data, hostOf(u)); err == nil {
			return changed, nil
		}
	}
	return false, err
}

var geoFetch = func(url string) ([]byte, error) { // в тестах подменяется
	res, err := httpGet(url, nil, 60*time.Second)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, geoMost+1))
	if err == nil && len(data) > geoMost {
		err = errors.New("файл слишком большой")
	}
	if err == nil && res.ContentLength > 0 && int64(len(data)) != res.ContentLength {
		err = errors.New("ответ оборван")
	}
	return data, err
}

// EnsureRuleSets — чтобы нужные наборы правил были на месте; возвращает теги тех, что есть.
func (c *Core) EnsureRuleSets(list []M, progress func(string)) map[string]bool {
	_ = os.MkdirAll(c.RuleSetDir(), 0o755)
	ok := map[string]bool{}
	for _, r := range list {
		name := Str(r["file"])
		if name == VoiceSetFile { // не скачивается: копия есть в самой программе
			if c.ensureVoice() {
				ok[Str(r["tag"])] = true
			}
			continue
		}
		if c.goodRuleSet(name) {
			ok[Str(r["tag"])] = true
			continue
		}
		progress("Скачиваю набор правил " + Str(r["tag"]) + "…")
		if _, err := c.fetchRuleSet(Str(r["kind"]), Str(r["name"]), name); err == nil {
			ok[Str(r["tag"])] = true
		}
	}
	return ok
}

// geoResult — чем кончилось обновление баз.
type geoResult struct {
	total, ok, changed int
	failed             []string // имена списков, которые остались прежними
	why                string
}

// RefreshRuleSets — обновить уже скачанные наборы правил. Что не обновилось, остаётся прежним и работает.
func (c *Core) RefreshRuleSets(progress func(string, float64)) (r geoResult) {
	entries, _ := os.ReadDir(c.RuleSetDir())
	var files []string
	for _, e := range entries {
		if reSrs.MatchString(e.Name()) {
			files = append(files, e.Name())
		}
	}
	for i, f := range files {
		m := reSrs.FindStringSubmatch(f)
		r.total++
		progress("Обновляю наборы правил…", float64(i)/float64(len(files)))
		changed, err := c.fetchRuleSet(m[1], m[2], f)
		if err != nil {
			r.failed, r.why = append(r.failed, strings.TrimSuffix(f, ".srs")), err.Error()
			continue
		}
		r.ok++
		if changed {
			r.changed++
		}
	}
	return
}

// GeoList — базы правил для окна: что стоит, откуда и когда обновлялось.
func (c *Core) GeoList() L {
	c.geo.mu.Lock()
	defer c.geo.mu.Unlock()
	c.loadGeo()
	out := L{}
	entries, _ := os.ReadDir(c.RuleSetDir())
	for _, e := range entries {
		if !reSrs.MatchString(e.Name()) {
			continue
		}
		x := c.geo.files[e.Name()]
		m := M{"name": strings.TrimSuffix(e.Name(), ".srs"), "sha256": x.SHA256, "from": x.From, "at": x.At}
		if st, err := e.Info(); err == nil {
			m["size"] = int(st.Size())
			if x.At == 0 {
				m["at"] = st.ModTime().UnixMilli()
			}
		}
		out = append(out, m)
	}
	return out
}

// ruleSetReadable — спросить само ядро, читает ли оно список: проверка конфига никуда не соединяется.
func (c *Core) ruleSetReadable(file string) error {
	if !c.Installed() {
		return nil
	}
	data, _ := json.Marshal(M{"outbounds": L{M{"type": "direct", "tag": "direct"}},
		"route": M{"rules": L{M{"rule_set": L{"x"}, "outbound": "direct"}}, "final": "direct", "rule_set": L{M{"type": "local", "tag": "x", "format": "binary", "path": file}}}})
	cfg := filepath.Join(c.Dir, "ruleset-check.json")
	defer os.Remove(cfg)
	if err := os.WriteFile(cfg, data, 0o644); err != nil {
		return nil
	}
	return c.Test(cfg)
}
