//go:build windows

package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	draw "github.com/parewes/UniConnect/desktop/traymenu"
)

func testLook(st *uiState, k float64) (*look, *draw.Canvas, func()) {
	logo, _ := png.Decode(bytes.NewReader(logoPNG))
	l := &look{st: st, logo: logo, dirty: true, focus: -1, desktop: true, launch: true, zapret: true, onInstall: func() {}, onFinish: func(bool) {}, time: 2600}
	l.w = &draw.Window{W: winW, H: winH, Face: "Segoe UI"}
	c, done := l.w.Offscreen(k)
	l.base = draw.NewCanvas(c.W, c.H)
	return l, c, done
}

func newsForTest() [][3]string {
	return [][3]string{{"palette", "Оформление под себя", "Готовые образы, живой фон, значки и эффекты"}, {"help", "Обучение за минуту", "Программа сама покажет, что где находится"},
		{"chip", "Собственное ядро", "Три варианта на выбор вместо трёх чужих движков"}, {"bolt", "Новый Zapret", "Сам подбирает способ, без winws и файлов BAT"}}
}

func states() map[string]*uiState {
	steps := []string{"Закрываю UniConnect", "Выключаю прежний Zapret", "Копирую файлы", "Ярлыки и список программ"}
	return map[string]*uiState{
		"install": {progress: -1, showChecks: true, button: "Установить", head: "Установка UniConnect", sub: `C:\Users\user\AppData\Local\Programs\UniConnect`, news: newsForTest()},
		"update":  {progress: -1, showChecks: true, button: "Обновить", head: "Обновление до 2.1.0", sub: "Серверы, подписки и настройки останутся на месте", news: newsForTest()[:3], others: []string{"zapret («zapret»)"}},
		"busy":    {busy: true, progress: 460, step: 2, steps: steps, head: "Обновляю UniConnect", sub: "Серверы, подписки и настройки останутся на месте", status: "Копирую файлы…"},
		"done":    {done: true, progress: 1000, step: 3, steps: steps, head: "Готово!", sub: "UniConnect 2.1.0 установлен. Приятного пользования", button: "Открыть UniConnect"},
		"failed":  {failed: true, progress: -1, step: 2, steps: steps, head: "Не получилось", sub: "Прежняя версия и настройки не пострадали", status: "не удалось скопировать файлы: диск заполнен", button: "Повторить"},
	}
}

// Каждое состояние окна рисуется, кнопки не налезают друг на друга и не выходят за край.
func TestLook(t *testing.T) {
	for name, st := range states() {
		for _, k := range []float64{1, 1.5} {
			l, c, done := testLook(st, k)
			l.shown = max(0, float64(st.progress))
			l.paint(c)
			for i, a := range l.list {
				if a.r.X < l.w.Edge || a.r.Y < l.w.Edge || a.r.X+a.r.W > float64(c.W)-l.w.Edge+1 || a.r.Y+a.r.H > float64(c.H)-l.w.Edge+1 {
					t.Errorf("%s: %s выходит за окно", name, a.id)
				}
				for _, b := range l.list[i+1:] {
					if a.r.X < b.r.X+b.r.W && b.r.X < a.r.X+a.r.W && a.r.Y < b.r.Y+b.r.H && b.r.Y < a.r.Y+a.r.H {
						t.Errorf("%s: %s налезает на %s", name, a.id, b.id)
					}
				}
			}
			if dir := os.Getenv("UNICONNECT_SETUP_PNG"); dir != "" && k == 1.5 {
				save(t, filepath.Join(dir, "setup-"+name+".png"), c)
			}
			done()
		}
	}
}

func save(t *testing.T, file string, c *draw.Canvas) {
	img := image.NewNRGBA(image.Rect(0, 0, c.W, c.H))
	for i := 0; i < len(c.Pix); i += 4 {
		if a := int(c.Pix[i+3]); a > 0 {
			img.SetNRGBA(i/4%c.W, i/4/c.W, color.NRGBA{uint8(min(255, int(c.Pix[i+2])*255/a)), uint8(min(255, int(c.Pix[i+1])*255/a)), uint8(min(255, int(c.Pix[i])*255/a)), uint8(a)})
		}
	}
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// Мышь и клавиатура: переключатель щёлкает, Enter нажимает главную кнопку, во время установки окно не закрывается.
func TestLookInput(t *testing.T) {
	st := states()["update"]
	l, c, done := testLook(st, 1)
	defer done()
	pressed := 0
	l.onInstall = func() { pressed++ }
	l.paint(c)
	find := func(id string) button {
		for _, b := range l.list {
			if b.id == id {
				return b
			}
		}
		t.Fatalf("нет кнопки %s", id)
		return button{}
	}
	b := find("desktop")
	if !l.hit(b.r.X+5, b.r.Y+5) {
		t.Fatal("щелчок мимо")
	}
	l.release(b.r.X+5, b.r.Y+5)
	if l.desktop {
		t.Error("переключатель не переключился")
	}
	z := find("zapret")
	l.hit(z.r.X+5, z.r.Y+5)
	l.release(0, 0) // увели в сторону — передумали
	if !l.zapret {
		t.Error("нажатие отпустили в стороне, а оно сработало")
	}
	if l.hit(l.w.Edge+20, l.w.Edge+20) {
		t.Error("за пустое место окно должно тащиться")
	}
	l.key(0x0d, false)
	if pressed != 1 {
		t.Errorf("Enter: нажатий %d", pressed)
	}
	l.key(0x09, false)
	if l.focus != 0 {
		t.Error("Tab не выбрал первую кнопку")
	}
	st.busy = true
	if l.closing() {
		t.Error("во время установки окно закрывается")
	}
}
