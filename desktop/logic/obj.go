// Package logic — логика UniConnect без системных вызовов: разбор ссылок и подписок, профили маршрутизации,
// генераторы конфигов sing-box и Xray. Перенос app/src/*.js на Go; формат данных тот же (JSON),
// поэтому настройки и подписки старой версии читаются без переделки.
package logic

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// M — JSON-объект. Значение nil означает «поля нет» (как undefined в JS) и убирается Clean.
type M = map[string]any

// L — JSON-массив.
type L = []any

func sha8(s string) string {
	h := sha1.Sum([]byte(s))
	return hex.EncodeToString(h[:])[:8]
}

// Str — строка из значения (как String(v ?? ”) в JS для простых типов).
func Str(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		return numStr(x)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case json.Number:
		return x.String()
	}
	return fmt.Sprint(v)
}

func numStr(f float64) string {
	if f == math.Trunc(f) && math.Abs(f) < 1e15 {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// Num — Number(v) из JS; NaN → 0, ok=false.
func Num(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	case nil:
		return 0, true
	case string:
		t := strings.TrimSpace(x)
		if t == "" {
			return 0, true
		}
		f, err := strconv.ParseFloat(t, 64)
		if err != nil {
			return 0, false
		}
		return f, true
	}
	return 0, false
}

// Int — Number(v) || 0 как целое.
func Int(v any) int {
	f, ok := Num(v)
	if !ok || math.IsNaN(f) {
		return 0
	}
	return int(f)
}

// Truthy — правдивость значения как в JS.
func Truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case float64:
		return x != 0 && !math.IsNaN(x)
	case int:
		return x != 0
	}
	return true
}

// Or — a || b.
func Or(a any, b any) any {
	if Truthy(a) {
		return a
	}
	return b
}

// OrS — строковое a || b.
func OrS(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// Obj — v как объект (или nil).
func Obj(v any) M {
	m, _ := v.(M)
	return m
}

// Arr — v как массив (или nil).
func Arr(v any) L {
	a, _ := v.(L)
	return a
}

// Path — значение по цепочке ключей (a?.b?.c).
func Path(v any, keys ...string) any {
	cur := v
	for _, k := range keys {
		m := Obj(cur)
		if m == nil {
			return nil
		}
		cur = m[k]
	}
	return cur
}

// PS — строка по цепочке ключей.
func PS(v any, keys ...string) string { return Str(Path(v, keys...)) }

// Clean — копия без полей nil (JSON.parse(JSON.stringify(x)) в JS). nil внутри массивов → null, как в JS.
func Clean(v any) any {
	switch x := v.(type) {
	case M:
		if x == nil {
			return nil
		}
		out := M{}
		for k, val := range x {
			if cv := Clean(val); cv != nil {
				out[k] = cv
			}
		}
		return out
	case L:
		if x == nil {
			return nil
		}
		out := make(L, len(x))
		for i, val := range x {
			out[i] = Clean(val)
		}
		return out
	case []string:
		out := make(L, len(x))
		for i, s := range x {
			out[i] = s
		}
		return out
	case []M:
		out := make(L, len(x))
		for i, m := range x {
			out[i] = Clean(m)
		}
		return out
	}
	return v
}

// Copy — глубокая копия через JSON.
func Copy(v any) any {
	b, _ := json.Marshal(v)
	var out any
	_ = json.Unmarshal(b, &out)
	return out
}

// Merge — {...a, ...b} (поверхностно).
func Merge(parts ...M) M {
	out := M{}
	for _, p := range parts {
		for k, v := range p {
			out[k] = v
		}
	}
	return out
}

// StrList — массив строк из JSON-массива.
func StrList(v any) []string {
	var out []string
	switch x := v.(type) {
	case L:
		for _, e := range x {
			out = append(out, Str(e))
		}
	case []string:
		out = append(out, x...)
	}
	return out
}

// ToL — []string → L.
func ToL(s []string) L {
	out := make(L, len(s))
	for i, x := range s {
		out[i] = x
	}
	return out
}

func uniq(s []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range s {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

func splitTrim(s, sep string) []string {
	var out []string
	for _, p := range strings.Split(s, sep) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func sortedKeys(m M) []string {
	k := make([]string, 0, len(m))
	for x := range m {
		k = append(k, x)
	}
	sort.Strings(k)
	return k
}

// Конфиги и подписки разбираются сразу в нескольких потоках (пинг, форматы подписки): обычная map здесь
// роняла всю программу с «concurrent map writes».
var reCache sync.Map

func re(p string) *regexp.Regexp {
	if r, ok := reCache.Load(p); ok {
		return r.(*regexp.Regexp)
	}
	r, _ := reCache.LoadOrStore(p, regexp.MustCompile(p))
	return r.(*regexp.Regexp)
}
