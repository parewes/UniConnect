// Package app — backend UniConnect на Go: состояние, подписки, подключение через UniConnect Core, системные настройки.
// Перенос app/src/backend.js и системных модулей; HTTP API для окна тот же, что у server.js.
package app

import (
	"encoding/json"
	"os"
	"path/filepath"

	. "github.com/parewes/UniConnect/desktop/logic"
)

func loadJSON(file string) M {
	b, err := os.ReadFile(file)
	if err != nil {
		return M{}
	}
	var m M
	if json.Unmarshal(b, &m) != nil || m == nil {
		return M{}
	}
	return m
}

// saveJSON — атомарно: во временный файл, потом переименование.
func saveJSON(file string, data any) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// list — массив объектов из state.
func objs(v any) []M {
	var out []M
	for _, x := range Arr(v) {
		if m := Obj(x); m != nil {
			out = append(out, m)
		}
	}
	return out
}

func toL(ms []M) L {
	out := L{}
	for _, m := range ms {
		out = append(out, m)
	}
	return out
}

// CopyM — глубокая копия объекта; пустое или не-объект даёт M{} (а не панику при приведении типа).
func CopyM(v any) M {
	if m, ok := Copy(v).(M); ok && m != nil {
		return m
	}
	return M{}
}
