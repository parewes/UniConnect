package traymenu

import (
	"math"
	"testing"
)

func box(s string, px float64, _ bool, w int, _ bool) *Mask { // вместо надписи — прямоугольник её размера
	if w == 0 {
		w = int(float64(len([]rune(s))) * px / 2)
	}
	m := &Mask{W: w, H: int(px * 1.3)}
	m.A = make([]byte, m.W*m.H)
	for i := range m.A {
		m.A[i] = 200
	}
	return m
}

func sample(servers int) Menu {
	on := true
	list := []Item{}
	for i := range servers {
		list = append(list, Item{Title: "Сервер", Checked: i == servers-1})
	}
	return Menu{Title: "UniConnect", State: "Подключено", Tone: "on", Items: []Item{{Icon: "power", Title: "Отключить VPN", Main: true, Danger: true}, {Icon: "window", Title: "Открыть UniConnect"},
		{Icon: "servers", Title: "Сервер", Sub: list}, {Icon: "globe", Title: "WARP", Switch: &on}, {Icon: "stop", Title: "Нельзя", Disabled: true}, {Icon: "exit", Title: "Выход", Gap: true, Danger: true}}}
}

func TestPaths(t *testing.T) {
	for name, shapes := range icons {
		for i, d := range shapes {
			lines := parsePath(d)
			if len(lines) == 0 {
				t.Errorf("%s/%d: пусто", name, i)
			}
			for _, l := range lines {
				for _, p := range l {
					if math.IsNaN(p.x+p.y) || p.x < 0 || p.y < 0 || p.x > 24 || p.y > 24 {
						t.Fatalf("%s/%d: точка %v вне сетки", name, i, p)
					}
				}
			}
		}
	}
	if l := parsePath("M2 2h4v4H2z"); len(l) != 1 || len(l[0]) != 5 || l[0][4] != l[0][0] {
		t.Errorf("квадрат: %v", l)
	}
	if l := parsePath("M5 12a7 7 0 1 0 14 0"); math.Abs(l[0][len(l[0])-1].x-19) > .01 || l[0][len(l[0])/2].y < 18 {
		t.Errorf("полукруг идёт не туда: %v", l[0])
	}
}

func TestLayout(t *testing.T) {
	for _, k := range []float64{1, 1.25, 1.5, 2} {
		for _, flip := range []bool{false, true} {
			v := lay(sample(60), LookFrom(nil), k, 1040, flip)
			v.text = box
			for _, r := range v.rows {
				if r.r.X < v.panel.X || r.r.Y < v.panel.Y || r.r.X+r.r.W > v.panel.X+v.panel.W || r.r.Y+r.r.H > v.panel.Y+v.panel.H {
					t.Errorf("×%v: строка %q вылезла из панели", k, r.item.Title)
				}
			}
			v.expand(v.rows[2])
			if s := v.side; s.X < 0 || s.Y < 0 || s.X+s.W > float64(v.W) || s.Y+s.H > float64(v.H) || (s.X < v.panel.X) != flip {
				t.Errorf("×%v, слева %v: список %v не помещается в окно %d×%d", k, flip, v.side, v.W, v.H)
			}
			last := v.subs[59]
			if y := last.r.Y - v.scroll; y < v.side.Y || y+last.r.H > v.side.Y+v.side.H+1 {
				t.Errorf("×%v: выбранный сервер не виден", k)
			}
			if v.at(last.r.X+5, last.r.Y-v.scroll+5) != last {
				t.Error("под мышью не та строка списка")
			}
			c := NewCanvas(v.W, v.H)
			v.openAt = 1
			v.draw(c)
			if c.Pix[3] != 0 {
				t.Error("угол окна непрозрачный: сквозь него нельзя было бы щёлкнуть")
			}
			if p := c.Pix[(int(v.panel.Y+v.panel.H/2)*v.W+int(v.panel.X+v.panel.W/2))*4+3]; p != 255 {
				t.Errorf("середина панели прозрачная: %d", p)
			}
		}
	}
}

func TestKeysAndHover(t *testing.T) {
	v := lay(sample(5), LookFrom(nil), 1, 1040, false)
	v.text = box
	if v.at(v.rows[4].r.X+5, v.rows[4].r.Y+5) != nil {
		t.Error("недоступная строка выбирается мышью")
	}
	v.step(-1)
	if v.hot != v.rows[5] {
		t.Error("вверх от пустоты — на последнюю строку")
	}
	v.step(-1)
	if v.hot != v.rows[3] {
		t.Error("недоступная строка не пропущена")
	}
	n := 0
	for v.tick(10) {
		if n++; n > 100 {
			t.Fatal("движение не останавливается")
		}
	}
	if v.rows[3].hover != 1 || v.rows[5].hover != 0 {
		t.Error("подсветка не на той строке")
	}
	v.expand(v.rows[2])
	v.hot = v.subs[0]
	v.step(1)
	if v.hot != v.subs[1] {
		t.Error("стрелка вышла из списка")
	}
	v.wheel(1e6)
	if v.scroll != 0 {
		t.Error("короткий список прокручивается")
	}
}

func TestLookFrom(t *testing.T) {
	l := LookFrom(map[string]any{"accent": "#ff0000", "panel": "нет", "radius": 99.0, "font": "mono", "text": 5})
	if l.Accent != (RGB{1, 0, 0}) || l.Radius != 22 || l.Font != "Consolas" || l.Panel != LookFrom(nil).Panel || l.Text != LookFrom(nil).Text {
		t.Errorf("%+v", l)
	}
	if LookFrom(map[string]any{"font": "C:\\evil"}).Font != "Segoe UI" {
		t.Error("чужое имя шрифта прошло")
	}
}
