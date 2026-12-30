package app

import (
	"bytes"
	"compress/zlib"
	"errors"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

func srsOf(body string) []byte {
	var b bytes.Buffer
	b.WriteString("SRS\x01")
	z := zlib.NewWriter(&b)
	_, _ = z.Write([]byte(body))
	_ = z.Close()
	return b.Bytes()
}

// Повреждённая или подозрительная база не заменяет рабочую, а испорченная на диске возвращается к прежней копии.
func TestGeoBase(t *testing.T) {
	defer func(f func(string) ([]byte, error)) { geoFetch = f }(geoFetch)
	dir := t.TempDir()
	var said []string
	c := &Core{Dir: dir, RootDir: dir, OnLog: func(s string) { said = append(said, s) }}
	unread := false
	c.readable = func(string) error {
		if unread {
			return errors.New("ядро не прочитало")
		}
		return nil
	}
	_ = os.MkdirAll(c.RuleSetDir(), 0o755)
	const name = "geosite-openai.srs"
	file := filepath.Join(c.RuleSetDir(), name)
	need := []M{{"tag": "geosite-openai", "kind": "geosite", "name": "openai", "file": name}}
	quiet := func(string, float64) {}
	v1, v2 := srsOf(strings.Repeat("first list of domains ", 900)), srsOf(strings.Repeat("second list, a longer one ", 900))
	answer, fail := v1, error(nil)
	geoFetch = func(string) ([]byte, error) { return answer, fail }
	is := func(what string, want []byte) {
		t.Helper()
		if got, _ := os.ReadFile(file); !bytes.Equal(got, want) {
			t.Errorf("%s: на диске не тот список (%d байт)", what, len(got))
		}
	}
	if !c.EnsureRuleSets(need, func(string) {})["geosite-openai"] {
		t.Fatal("список не скачан")
	}
	is("первая загрузка", v1)
	if r := c.RefreshRuleSets(quiet); r.ok != 1 || r.changed != 0 {
		t.Errorf("тот же список: %+v", r)
	}
	answer = v2
	if r := c.RefreshRuleSets(quiet); r.changed != 1 {
		t.Errorf("новый список: %+v", r)
	}
	is("обновление", v2)
	for what, bad := range map[string][]byte{"страница ошибки": []byte("<html>404</html>"), "оборванный файл": v1[:len(v1)-9], "пустой": nil, "чужая версия": append([]byte("SRS\x09"), v1[4:]...), "похудел в разы": srsOf("x")} {
		answer = bad
		if what == "похудел в разы" { // чтобы порог сработал, прежний должен быть большим
			noise := make([]byte, 60000)
			rand.New(rand.NewSource(1)).Read(noise)
			big := srsOf(string(noise))
			_ = os.WriteFile(file, big, 0o644)
			if r := c.RefreshRuleSets(quiet); r.ok != 0 || len(big) < 4096 {
				t.Errorf("%s: принят (%d байт), %+v", what, len(big), r)
			}
			is(what, big)
			_ = os.WriteFile(file, v2, 0o644)
			continue
		}
		if r := c.RefreshRuleSets(quiet); r.ok != 0 || len(r.failed) != 1 || r.why == "" {
			t.Errorf("%s: %+v", what, r)
		}
		is(what, v2)
	}
	answer, unread = v1, true
	if r := c.RefreshRuleSets(quiet); r.ok != 0 {
		t.Error("ядро список не читает, а он встал на место")
	}
	is("ядро не читает", v2)
	unread, fail = false, errors.New("нет сети")
	c.RefreshRuleSets(quiet)
	is("нет сети", v2)

	// файл испортился на диске (пропало питание): возвращается прежняя копия, сеть для этого не нужна
	_ = os.WriteFile(file, v2[:50], 0o644)
	if !c.EnsureRuleSets(need, func(string) {})["geosite-openai"] || len(said) == 0 {
		t.Errorf("испорченная база не восстановлена: %q", said)
	}
	is("восстановление", v1)
	if left, _ := filepath.Glob(filepath.Join(c.RuleSetDir(), "new-*")); len(left) > 0 {
		t.Errorf("мусор: %v", left)
	}
	list := c.GeoList()
	if len(list) != 1 || Str(Obj(list[0])["sha256"]) != sumOf(v1) {
		t.Errorf("сведения для окна: %v", list)
	}
}

// Неудачное обновление не откладывает следующее на неделю.
func TestGeoRetry(t *testing.T) {
	now := time.Now()
	ago := func(d time.Duration) int64 { return now.Add(-d).UnixMilli() }
	for _, x := range []struct {
		what        string
		done, tried int64
		days        int
		want        bool
	}{
		{"обновлены вчера", ago(24 * time.Hour), ago(24 * time.Hour), 7, false}, {"прошла неделя", ago(8 * 24 * time.Hour), ago(8 * 24 * time.Hour), 7, true},
		{"неделя прошла, час назад не вышло", ago(8 * 24 * time.Hour), ago(time.Hour), 7, false}, {"не вышло семь часов назад", ago(8 * 24 * time.Hour), ago(7 * time.Hour), 7, true},
		{"выключено", 0, 0, 0, false}, {"ни разу", 0, 0, 7, true},
	} {
		if got := geoDue(now, x.done, x.tried, x.days); got != x.want {
			t.Errorf("%s: %v", x.what, got)
		}
	}
}
