package app

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	. "github.com/parewes/UniConnect/desktop/logic"
)

func countrySets() []M {
	var out []M
	for _, it := range RuleSets {
		if Str(it["group"]) == "countries" {
			out = append(out, it)
		}
	}
	return out
}

// Набор любой страны не ждёт скачивания: его списки лежат в программе или рядом с ней (desktop/rulesets).
func TestCountrySetsNeedNoDownload(t *testing.T) {
	c, n := &Core{Dir: t.TempDir()}, 0
	for _, it := range countrySets() {
		for _, e := range StrList(it["match"]) {
			kind, name, _ := strings.Cut(e, ":")
			if kind != "geoip" && kind != "geosite" {
				continue
			}
			n++
			file := kind + "-" + name + ".srs"
			if exists(filepath.Join("..", "rulesets", file)) {
				continue
			}
			tag := kind + "-" + name
			ok := c.EnsureRuleSets([]M{{"tag": tag, "kind": "test", "name": "нет-такого", "file": file}}, func(s string) { t.Errorf("%s: %s", Str(it["id"]), s) })
			if !ok[tag] {
				t.Errorf("%s: списка %s нет в программе", Str(it["id"]), file)
			}
			seed, _ := geoSeed.ReadFile("geoseed/" + file)
			if got, _ := os.ReadFile(filepath.Join(c.RuleSetDir(), file)); len(got) == 0 || !bytes.Equal(got, seed) {
				t.Errorf("%s записан не целиком", file)
			}
		}
	}
	if n < 8 {
		t.Errorf("проверено списков: %d", n)
	}
	if left, _ := filepath.Glob(filepath.Join(c.RuleSetDir(), "*.part")); len(left) > 0 {
		t.Errorf("остались временные файлы: %v", left)
	}
}

// Скачанный (обновлённый) список копия из программы не затирает.
func TestSeedKeepsUpdatedList(t *testing.T) {
	c := &Core{Dir: t.TempDir()}
	_ = os.MkdirAll(c.RuleSetDir(), 0o755)
	file := filepath.Join(c.RuleSetDir(), "geoip-pl.srs")
	newer := string(srsOf("новый"))
	_ = os.WriteFile(file, []byte(newer), 0o644)
	ok := c.EnsureRuleSets([]M{{"tag": "geoip-pl", "kind": "geoip", "name": "pl", "file": "geoip-pl.srs"}}, func(s string) { t.Error(s) })
	if got, _ := os.ReadFile(file); !ok["geoip-pl"] || string(got) != newer {
		t.Errorf("список заменён копией из программы: %q", got)
	}
}

// Ядро читает каждый список из программы (как TestStrictCoreCheck — только если задан UNICONNECT_CORE).
func TestSeedCoreCheck(t *testing.T) {
	bin := os.Getenv("UNICONNECT_CORE")
	if bin == "" {
		t.Skip("не задан UNICONNECT_CORE")
	}
	files, err := fs.Glob(geoSeed, "geoseed/*.srs")
	if err != nil || len(files) != 6 {
		t.Fatalf("списков в программе %d, ошибка %v", len(files), err)
	}
	check := func(dir, file string) error {
		data, _ := json.Marshal(M{
			"outbounds": L{M{"type": "direct", "tag": "direct"}},
			"route": M{"rules": L{M{"rule_set": L{"x"}, "outbound": "direct"}}, "final": "direct",
				"rule_set": L{M{"type": "local", "tag": "x", "format": "binary", "path": file}}},
		})
		cfg := filepath.Join(dir, "c.json")
		_ = os.WriteFile(cfg, data, 0o644)
		return (&Core{Dir: dir}).Test(cfg)
	}
	dir := t.TempDir()
	for _, f := range files {
		file := filepath.Join(dir, filepath.Base(f))
		if !seedRuleSet(file) {
			t.Fatalf("%s не записан", file)
		}
		if err := check(dir, file); err != nil {
			t.Errorf("%s: %v", filepath.Base(f), err)
		}
	}
	broken := filepath.Join(dir, "broken.srs")
	_ = os.WriteFile(broken, []byte("SRS"), 0o644)
	if check(dir, broken) == nil {
		t.Error("ядро не читает списки при проверке: этот тест ничего не доказывает")
	}
}
