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

// writeWhole — заменить файл целиком. Содержимое сначала попадает на диск, а прежний файл остаётся рядом с именем .bak: если питание
// пропадёт посередине, цел хотя бы один из них.
func writeWhole(file string, data []byte) error {
	tmp := file + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if e := f.Sync(); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if old, e := os.ReadFile(file); e == nil && json.Valid(old) {
		_ = os.Rename(file, file+".bak")
	}
	return os.Rename(tmp, file)
}

// loadWhole — файл или, если он повреждён или пропал, его прежний вид.
func loadWhole(file string) M {
	for _, f := range []string{file, file + ".bak"} {
		if b, err := os.ReadFile(f); err == nil {
			var m M
			if json.Unmarshal(b, &m) == nil && m != nil {
				return m
			}
		}
	}
	return M{}
}
