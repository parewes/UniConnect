package main

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	. "github.com/parewes/UniConnect/desktop/logic"
	"github.com/parewes/UniConnect/desktop/traymenu"
)

func trayAt(state string, mainOff bool, routes int) M {
	return M{
		"status": M{"state": state, "mainOff": mainOff, "routes": routes}, "warp": M{"on": true}, "zapret": M{"on": true}, "selectedServerId": "a",
		"servers": []any{M{"id": "a", "name": "🇫🇮 Финляндия", "supported": true}, M{"id": "b", "name": "Польша", "supported": true}, M{"id": "c", "name": "Не подходит", "supported": false}},
	}
}

func trayTitles(m traymenu.Menu) string {
	var out []string
	for _, it := range m.Items {
		out = append(out, it.Title)
	}
	return strings.Join(out, "|")
}

func TestTrayModel(t *testing.T) {
	const middle = "|Открыть UniConnect|Авто-выбор сервера|Сервер|WARP|"
	for _, c := range []struct {
		state        string
		mainOff      bool
		routes       int
		title, items string
	}{
		{"on", false, 2, "Подключено · Финляндия", "Отключить VPN" + middle + "Выключить всё|Выход"},
		{"on", true, 3, "VPN выключен · маршрутов: 3", "Включить VPN" + middle + "Выключить всё|Выход"},
		{"connecting", false, 0, "Подключение… · Финляндия", "Отключить VPN" + middle + "Выключить всё|Выход"},
		{"off", false, 0, "Отключено · Финляндия", "Подключить" + middle + "Выход"},
		{"error", false, 0, "Ошибка подключения · Финляндия", "Подключить" + middle + "Выход"},
	} {
		m := trayModel(trayAt(c.state, c.mainOff, c.routes))
		if m.State != c.title || trayTitles(m) != c.items {
			t.Errorf("%s: «%s» %s", c.state, m.State, trayTitles(m))
		}
		if strings.Contains(trayTitles(m), "Zapret") {
			t.Error("Zapret из меню трея убран: он живёт на своей странице")
		}
		for _, it := range m.Items {
			if it.Do == nil && len(it.Sub) == 0 {
				t.Errorf("«%s» ничего не делает", it.Title)
			}
			if it.Title == "Сервер" && (len(it.Sub) != 2 || !it.Sub[0].Checked || it.Sub[1].Checked || it.Sub[0].Title != "Финляндия") {
				t.Errorf("серверы: %+v", it.Sub)
			}
			if it.Title == "WARP" && (it.Switch == nil || !*it.Switch) {
				t.Error("WARP включён, а ползунок нет")
			}
		}
	}
	// серверов ещё нет: выбирать нечего
	m := trayModel(M{"status": M{"state": "off"}})
	if m.State != "Отключено" || strings.Contains(trayTitles(m), "|Сервер|") {
		t.Errorf("пустой список: «%s» %s", m.State, trayTitles(m))
	}
}

func TestBiggestPNG(t *testing.T) {
	small, big := []byte("\x89PNG-1"), []byte("\x89PNG-самая большая")
	ico := []byte{0, 0, 1, 0, 2, 0}
	at := 6 + 2*16
	for _, p := range [][]byte{small, big} {
		e := make([]byte, 16)
		binary.LittleEndian.PutUint32(e[8:], uint32(len(p)))
		binary.LittleEndian.PutUint32(e[12:], uint32(at))
		ico, at = append(ico, e...), at+len(p)
	}
	ico = append(append(ico, small...), big...)
	if got := biggestPNG(ico); !bytes.Equal(got, big) {
		t.Errorf("взята не та картинка: %q", got)
	}
	for n := range len(ico) { // обрезанный файл не роняет программу
		_ = biggestPNG(ico[:n])
	}
}
