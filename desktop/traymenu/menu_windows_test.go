package traymenu

import (
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// Надписи рисует настоящая Windows: они есть, не шире отведённого и не цветные.
func TestWriter(t *testing.T) {
	w := newWriter("Segoe UI")
	defer w.close()
	full, cut := w.mask("Отключить VPN", 14, true, 0, false), w.mask("Отключить VPN", 14, true, 40, false)
	ink := func(m *Mask) (n int) {
		for _, a := range m.A {
			if a > 100 {
				n++
			}
		}
		return
	}
	if full == nil || full.W < 60 || ink(full) < 100 {
		t.Fatalf("надпись не нарисовалась: %+v", full)
	}
	if cut.W != 40 || ink(cut) == 0 || ink(cut) >= ink(full) {
		t.Errorf("обрезанная надпись: %d точек из %d", ink(cut), ink(full))
	}
	if w.mask("Отключить VPN", 14, true, 0, false) != full {
		t.Error("надпись рисуется заново каждый кадр")
	}
}

func BenchmarkDraw(b *testing.B) {
	v := lay(sample(40), LookFrom(nil), 1.5, 1400, false)
	w := newWriter("Segoe UI")
	defer w.close()
	v.text = w.mask
	v.expand(v.rows[2])
	v.openAt = 1
	c := NewCanvas(v.W, v.H)
	for b.Loop() {
		v.draw(c)
	}
}

func picture(c *Canvas) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, c.W, c.H))
	for i := 0; i < c.W*c.H; i++ {
		if a := int(c.Pix[i*4+3]); a > 0 {
			img.SetNRGBA(i%c.W, i/c.W, color.NRGBA{byte(int(c.Pix[i*4+2]) * 255 / a), byte(int(c.Pix[i*4+1]) * 255 / a), byte(int(c.Pix[i*4]) * 255 / a), byte(a)})
		}
	}
	return img
}

// Снимки меню для показа: UNICONNECT_MENU_PNG=папка, в ней looks.json — { имя → цвета темы }.
func TestPictures(t *testing.T) {
	dir := os.Getenv("UNICONNECT_MENU_PNG")
	if dir == "" {
		t.Skip("не задан UNICONNECT_MENU_PNG")
	}
	looks := map[string]map[string]any{}
	b, err := os.ReadFile(filepath.Join(dir, "looks.json"))
	if err != nil || json.Unmarshal(b, &looks) != nil {
		t.Fatal(err)
	}
	var icon image.Image
	if f, err := os.Open(filepath.Join(dir, "icon.png")); err == nil {
		icon, _ = png.Decode(f)
		_ = f.Close()
	}
	for name, l := range looks {
		on := name != "off"
		m := Menu{Title: "UniConnect", State: "Подключено · Финляндия", Tone: "on", Picture: icon, Items: []Item{{Icon: "power", Title: "Отключить VPN", Note: "маршруты останутся", Main: true, Danger: true}, {Icon: "window", Title: "Открыть UniConnect"}, {Icon: "wand", Title: "Авто-выбор сервера"},
			{Icon: "servers", Title: "Сервер", Note: "Финляндия", Sub: []Item{{Title: "Финляндия", Checked: true}, {Title: "Польша"}, {Title: "Германия, Франкфурт"}, {Title: "Нидерланды"}, {Title: "Моё авто"}}},
			{Icon: "globe", Title: "WARP", Switch: &on}, {Icon: "stop", Title: "Выключить всё", Note: "VPN и маршруты", Gap: true}, {Icon: "exit", Title: "Выход", Note: "VPN отключится", Danger: true}}}
		look := LookFrom(l)
		v := lay(m, look, 1.5, 1400, false)
		w := newWriter(look.Font)
		v.text = w.mask
		v.expand(v.rows[3])
		v.openAt, v.rows[3].hover = 1, 1
		v.subs[2].hover = 1
		c := NewCanvas(v.W, v.H)
		v.draw(c)
		w.close()
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		_ = png.Encode(f, picture(c))
		_ = f.Close()
	}
}

// Настоящее окно: появляется, отвечает на мышь и клавиши, закрывается и запускает выбранное. UNICONNECT_MENU_LIVE=1 — на экране мелькнёт меню.
func TestLive(t *testing.T) {
	if os.Getenv("UNICONNECT_MENU_LIVE") == "" {
		t.Skip("не задан UNICONNECT_MENU_LIVE")
	}
	send := user32.NewProc("PostMessageW")
	chosen := make(chan string, 1)
	try := func(what string, steps func(p *popup, post func(msg, w, l uintptr))) string {
		m := sample(6)
		m.Items[1].Do = func() { chosen <- "открыть" }
		m.Items[2].Sub[1].Do = func() { chosen <- "второй сервер" }
		done := make(chan error, 1)
		go func() {
			done <- showAt(m, LookFrom(nil), pt{900, 800}, func(p *popup) {
				go func() {
					time.Sleep(260 * time.Millisecond)
					steps(p, func(msg, w, l uintptr) { send.Call(p.hwnd, msg, w, l); time.Sleep(60 * time.Millisecond) })
				}()
			})
		}()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("%s: %v", what, err)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: меню не закрылось", what)
		}
		select {
		case s := <-chosen:
			return s
		case <-time.After(300 * time.Millisecond):
			return ""
		}
	}
	for range 12 { // прежде меню переставало открываться после сборки мусора: Windows получала имя, которого уже нет в памяти
		runtime.GC()
		try("снова и снова", func(p *popup, post func(a, b, c uintptr)) { post(0x100, 0x1b, 0) })
	}
	xy := func(r Rect) uintptr { return uintptr(int(r.X+20)) | uintptr(int(r.Y+10))<<16 }
	if s := try("Esc", func(p *popup, post func(a, b, c uintptr)) { post(0x100, 0x1b, 0) }); s != "" {
		t.Errorf("Esc что-то запустил: %q", s)
	}
	if s := try("мышь", func(p *popup, post func(a, b, c uintptr)) {
		l := xy(p.view.rows[1].r)
		post(0x200, 0, l)
		post(0x202, 0, l)
	}); s != "открыть" {
		t.Errorf("щелчок: %q", s)
	}
	if s := try("клавиши", func(p *popup, post func(a, b, c uintptr)) {
		for _, k := range []uintptr{0x28, 0x28, 0x28, 0x27, 0x28, 0x0d} { // вниз до «Сервер», вправо, вниз, Enter
			post(0x100, k, 0)
		}
	}); s != "второй сервер" {
		t.Errorf("клавиши: %q", s)
	}
	if s := try("другое окно", func(p *popup, post func(a, b, c uintptr)) { post(0x6, 0, 0) }); s != "" {
		t.Errorf("закрытие щелчком мимо что-то запустило: %q", s)
	}
}
