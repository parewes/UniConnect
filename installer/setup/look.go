//go:build windows

package main

import (
	"bytes"
	_ "embed"
	"image"
	"image/png"
	"math"
	"time"

	draw "github.com/parewes/UniConnect/desktop/traymenu"

	"uniconnect/installer/win"
)

// Окно установщика в стиле программы. Состояние то же, что у прежнего простого окна (gui.go): оно осталось запасным — для высокой
// контрастности и на случай, если это не открылось.

//go:embed logo.png
var logoPNG []byte

func hex(s string) draw.RGB { c, _ := draw.Hex(s); return c }

var (
	cBack, cSide, cCard          = hex("#0f1015"), hex("#15162a"), hex("#1a1c25")
	cText, cMuted, cLine         = hex("#eef0f6"), hex("#8d93a8"), hex("#2a2d3b")
	cAccent, cAccent2, cOK, cBad = hex("#7c8cff"), hex("#c084fc"), hex("#34d399"), hex("#fb7185")
	cWhite                       = hex("#ffffff")
)

const (
	winW, winH = 780, 500
	sideW      = 286
	radius     = 22
)

type button struct {
	id   string
	r    draw.Rect
	do   func()
	main bool
}

type look struct {
	w     *draw.Window
	st    *uiState
	logo  image.Image
	base  *draw.Canvas // всё неподвижное: перерисовывается, только когда что-то поменялось
	dirty bool
	list  []button
	hot   string
	down  string
	focus int // выбранная клавиатурой кнопка; -1 — ещё не пользовались
	time  float64
	shown float64 // полоса догоняет настоящий ход
	done  float64 // появление галочки

	desktop, launch, zapret bool
	onInstall               func()
	onFinish                func(bool)
}

func (l *look) p(x float64) float64 { return x * l.w.K }

// at — прямоугольник окна в точках экрана
func (l *look) at(x, y, w, h float64) draw.Rect {
	return draw.Rect{X: l.w.Edge + l.p(x), Y: l.w.Edge + l.p(y), W: l.p(w), H: l.p(h)}
}

func (l *look) label(c *draw.Canvas, s string, x, y, px float64, bold bool, col draw.RGB, width float64) float64 {
	limit := 0
	if width > 0 {
		limit = int(l.p(width))
	}
	m := l.w.Label(s, px, bold, 0, false)
	if limit > 0 && m != nil && m.W > limit {
		m = l.w.Label(s, px, bold, limit, false)
	}
	r := l.at(x, y, 0, 0)
	c.Text(m, r.X, r.Y, col, 1)
	if m == nil {
		return 0
	}
	return float64(m.W) / l.w.K
}

func (l *look) center(c *draw.Canvas, s string, x, y, w, px float64, bold bool, col draw.RGB) {
	if m := l.w.Label(s, px, bold, 0, false); m != nil {
		r := l.at(x, y, w, 0)
		c.Text(m, r.X+(r.W-float64(m.W))/2, r.Y, col, 1)
	}
}

func (l *look) icon(c *draw.Canvas, name string, x, y, size float64, col draw.RGB, a float64) {
	r := l.at(x, y, size, size)
	c.Icon(name, r.X, r.Y, r.W, col, a)
}

/* ---- неподвижная часть ---- */

func (l *look) build() {
	c := l.base
	c.Clear()
	l.list = l.list[:0]
	all := l.at(0, 0, winW, winH)
	c.Shadow(all, l.p(radius), l.w.Edge, .6)
	c.Fill(all, l.p(radius), cBack, nil, 1)
	c.Line(all, l.p(radius), l.w.K, cLine, 1)
	s := l.st
	s.Lock()
	defer s.Unlock()
	x := float64(sideW + 34)
	wide := float64(winW) - x - 34
	l.add("min", l.at(winW-88, 14, 32, 28), l.w.Minimize, false)
	l.add("close", l.at(winW-50, 14, 32, 28), func() {
		if l.closing() {
			l.w.Close()
		}
	}, false)
	r := l.at(winW-80, 27, 14, 2)
	c.Fill(r, 1, cMuted, nil, l.lit("min"))
	l.icon(c, "close", winW-43, 19, 18, cMuted, l.lit("close"))

	y := 58.0
	head := s.head
	if head == "" {
		head = s.title
	}
	l.label(c, head, x, y, 25, true, cText, wide)
	l.label(c, s.sub, x, y+38, 14, false, cMuted, wide)
	y += 78
	switch {
	case s.busy || s.done || s.failed:
		for i, name := range s.steps {
			state := i - s.step
			if s.done {
				state = -1
			}
			col, a := cMuted, .55
			if state <= 0 {
				col, a = cText, 1
			}
			if state < 0 {
				c.Fill(l.at(x, y, 26, 26), l.p(13), cOK, nil, .18)
				l.icon(c, "check", x+5, y+5, 16, cOK, 1)
			} else if state == 0 && s.failed {
				c.Fill(l.at(x, y, 26, 26), l.p(13), cBad, nil, .2)
				l.icon(c, "close", x+5, y+5, 16, cBad, 1)
			} else {
				c.Line(l.at(x, y, 26, 26), l.p(13), 1.5*l.w.K, cLine, 1)
			}
			if m := l.w.Label(name, 15, state == 0, 0, false); m != nil {
				q := l.at(x+40, y+3, 0, 0)
				c.Text(m, q.X, q.Y, col, a)
			}
			y += 40
		}
		if s.failed {
			l.label(c, s.status, x, 346, 13.5, false, cBad, wide)
		}
	default:
		for _, f := range s.news {
			c.Fill(l.at(x, y, 38, 38), l.p(12), cAccent, &cAccent2, .2)
			l.icon(c, f[0], x+9, y+9, 20, cAccent, 1)
			l.label(c, f[1], x+52, y+1, 15, true, cText, wide-52)
			l.label(c, f[2], x+52, y+21, 13, false, cMuted, wide-52)
			y += 50
		}
		y = 340
		if len(s.others) > 0 {
			y -= 34
			l.toggle(c, "zapret", win.L("Выключить другой Zapret: ", "Switch off another Zapret: ")+s.others[0], x, y, wide, &l.zapret)
			y += 34
		}
		l.toggle(c, "desktop", win.L("Ярлык на рабочем столе", "Desktop shortcut"), x, y, wide, &l.desktop)
		l.toggle(c, "launch", win.L("Открыть UniConnect после установки", "Open UniConnect after setup"), x, y+34, wide, &l.launch)
	}
	// нижняя кнопка
	if !s.busy {
		b := l.at(x, 428, wide, 46)
		hot := l.hot == "main" || l.focused("main")
		c.Fill(b, l.p(15), cAccent, &cAccent2, 1)
		if hot {
			c.Fill(b, l.p(15), cWhite, nil, .12)
		}
		if l.down == "main" {
			c.Fill(b, l.p(15), draw.RGB{}, nil, .14)
		}
		l.center(c, s.button, x, 440, wide, 16, true, cWhite)
		l.add("main", b, l.press, true)
	}
	if l.focus >= 0 && l.focus < len(l.list) {
		c.Line(l.list[l.focus].r, l.p(12), 2*l.w.K, cWhite, .7)
	}
}

func (l *look) lit(id string) float64 {
	if l.hot == id || l.focused(id) {
		return 1
	}
	return .7
}

func (l *look) focused(id string) bool {
	return l.focus >= 0 && l.focus < len(l.list) && l.list[l.focus].id == id
}
func (l *look) add(id string, r draw.Rect, do func(), main bool) {
	l.list = append(l.list, button{id, r, do, main})
}

func (l *look) toggle(c *draw.Canvas, id, name string, x, y, w float64, on *bool) {
	r := l.at(x-8, y-2, w+16, 32)
	if l.hot == id {
		c.Fill(r, l.p(10), cWhite, nil, .05)
	}
	l.label(c, name, x, y+5, 14, false, cText, w-54)
	t := l.at(x+w-40, y+3, 40, 22)
	if *on {
		c.Fill(t, l.p(11), cAccent, &cAccent2, 1)
		c.Fill(l.at(x+w-20, y+5, 18, 18), l.p(9), cWhite, nil, 1)
	} else {
		c.Fill(t, l.p(11), cLine, nil, 1)
		c.Fill(l.at(x+w-38, y+5, 18, 18), l.p(9), cMuted, nil, 1)
	}
	l.add(id, r, func() { *on = !*on }, false)
}

/* ---- живая часть ---- */

func (l *look) side(c *draw.Canvas) {
	area := l.at(0, 0, sideW, winH)
	r, k := l.p(radius), l.w.K
	c.Fill(area, r, cSide, nil, 1)
	c.Fill(draw.Rect{X: area.X + area.W - r, Y: area.Y, W: r, H: area.H}, 0, cSide, nil, 1)
	t := l.time / 1000
	glow := func(x, y, size float64, col draw.RGB, a float64) {
		c.Glow(l.at(0, 0, sideW+2*radius, winH), l.p(radius), area.X+x*k, area.Y+y*k, size*k, col, a)
	}
	glow(70+30*math.Sin(t*.5), 90+20*math.Cos(t*.4), 210, cAccent, .55)
	glow(230+30*math.Cos(t*.35), 400+24*math.Sin(t*.45), 230, cAccent2, .42)
	c.Copy(l.base, l.at(sideW, 0, winW-sideW, winH)) // свет не выходит за край панели
	cx, cy := sideW/2.0, 196.0
	glow(cx, cy, 130+6*math.Sin(t*1.6), cAccent, .5)
	for i, o := range []struct{ r, speed, size float64 }{{70, .9, 7}, {92, -.6, 6}, {116, .38, 5}} {
		c.Line(l.at(cx-o.r, cy-o.r, 2*o.r, 2*o.r), o.r*k, k, cWhite, .13)
		a := t*o.speed + float64(i)*2.1
		x, y := cx+o.r*math.Cos(a), cy+o.r*math.Sin(a)
		col := []draw.RGB{cAccent, cAccent2, cOK}[i]
		glow(x, y, 16, col, .8)
		c.Fill(l.at(x-o.size/2, y-o.size/2, o.size, o.size), o.size*k, cWhite, nil, .95)
	}
	c.Picture(l.logo, l.at(cx-44, cy-44, 88, 88), l.p(26), 1)
	l.center(c, "UniConnect", 0, 348, sideW, 24, true, cWhite)
	l.center(c, version, 0, 382, sideW, 14, false, hex("#c9cbe6"))
	l.center(c, win.L("Ваш VPN. Ваши правила. Ваш стиль", "Your VPN. Your rules. Your style"), 0, 452, sideW, 12.5, false, hex("#a9adcf"))
}

func (l *look) paint(c *draw.Canvas) {
	if l.dirty {
		l.build()
		l.dirty = false
	}
	copy(c.Pix, l.base.Pix)
	l.side(c)
	s := l.st
	s.Lock()
	busy, done, step := s.busy, s.done, s.step
	status := s.status
	s.Unlock()
	x, wide := float64(sideW+34), float64(winW-sideW-68)
	if busy {
		// крутящаяся метка у текущего шага
		y := 136 + float64(step)*40
		for i := range 8 {
			a := float64(i)*math.Pi/4 + math.Floor(l.time/90)*math.Pi/4
			px, py := x+13+8.5*math.Cos(a), y+13+8.5*math.Sin(a)
			c.Fill(l.at(px-1.7, py-1.7, 3.4, 3.4), l.p(2), cAccent, nil, .18+.1*float64(i))
		}
		bar := l.at(x, 440, wide, 8)
		c.Fill(bar, l.p(4), cLine, nil, 1)
		full := bar
		full.W = max(bar.H, bar.W*l.shown/1000)
		c.Fill(full, l.p(4), cAccent, &cAccent2, 1)
		shine := bar.X + math.Mod(l.time/1400, 1.4)*bar.W
		c.Glow(full, l.p(4), shine, bar.Y+bar.H/2, l.p(46), cWhite, .7)
		l.label(c, status, x, 412, 13, false, cMuted, wide-60)
		if m := l.w.Label(percent(l.shown), 13, true, 0, false); m != nil {
			r := l.at(x, 412, wide, 0)
			c.Text(m, r.X+r.W-float64(m.W), r.Y, cText, 1)
		}
	}
	if done && l.done < 1 {
		c.Glow(l.at(0, 0, winW, winH), l.p(radius), l.w.Edge+l.p(x+150), l.w.Edge+l.p(210), l.p(340)*l.done, cOK, .25*(1-l.done))
	}
}

func percent(v float64) string {
	n := int(v / 10)
	return string(append(appendInt(nil, n), " %"...))
}

func appendInt(b []byte, n int) []byte {
	if n >= 10 {
		b = appendInt(b, n/10)
	}
	return append(b, byte('0'+n%10))
}

func (l *look) step(dt float64) bool {
	l.time += dt
	l.st.Lock()
	target, done, busy := float64(l.st.progress), l.st.done, l.st.busy
	l.st.Unlock()
	if !busy {
		l.shown = max(0, min(target, l.shown))
	} else if target > l.shown {
		l.shown = min(target, l.shown+max(2, (target-l.shown)*.14))
	}
	if done && l.done < 1 {
		l.done = min(1, l.done+dt/700)
	}
	return true
}

func (l *look) find(x, y float64) *button {
	for i := range l.list {
		if b := &l.list[i]; x >= b.r.X && y >= b.r.Y && x < b.r.X+b.r.W && y < b.r.Y+b.r.H {
			return b
		}
	}
	return nil
}

func (l *look) move(x, y float64) {
	id := ""
	if b := l.find(x, y); b != nil {
		id = b.id
	}
	if id != l.hot {
		l.hot, l.dirty = id, true
	}
}

func (l *look) hit(x, y float64) bool {
	b := l.find(x, y)
	if b == nil {
		return false
	}
	l.down, l.focus, l.dirty = b.id, -1, true
	return true
}

func (l *look) release(x, y float64) {
	b, was := l.find(x, y), l.down
	l.down, l.dirty = "", true
	if b != nil && b.id == was {
		b.do()
	}
}

func (l *look) key(code uintptr, shift bool) {
	switch code {
	case 0x1b:
		if l.closing() {
			l.w.Close()
		}
	case 0x09:
		if n := len(l.list); n > 0 {
			d := 1
			if shift {
				d = n - 1
			}
			l.focus = (max(l.focus, -1) + d + n) % n
		}
	case 0x0d, 0x20:
		if l.focus >= 0 && l.focus < len(l.list) {
			l.list[l.focus].do()
		} else if code == 0x0d {
			for _, b := range l.list {
				if b.main {
					b.do()
					break
				}
			}
		}
	}
	l.dirty = true
}

func (l *look) closing() bool {
	l.st.Lock()
	defer l.st.Unlock()
	return !l.st.busy
}

// press — главная кнопка: установить, повторить или закончить
func (l *look) press() {
	l.st.Lock()
	busy, done := l.st.busy, l.st.done
	l.st.Unlock()
	switch {
	case busy:
	case done:
		l.onFinish(l.launch)
		l.w.Close()
	default:
		l.onInstall()
	}
}

// openLook показывает новое окно; ошибка — его нет, нужно прежнее.
func openLook(st *uiState, title string, onInstall func(), onFinish func(bool)) error {
	logo, err := png.Decode(bytes.NewReader(logoPNG))
	if err != nil {
		return err
	}
	l := &look{st: st, logo: logo, dirty: true, focus: -1, desktop: true, launch: true, zapret: true, onInstall: onInstall, onFinish: onFinish}
	l.w = &draw.Window{Title: title, W: winW, H: winH, Face: "Segoe UI", Step: l.step, Move: l.move, Press: l.hit, Release: l.release, Key: l.key, Closing: l.closing}
	l.w.Draw = func(c *draw.Canvas) {
		if l.base == nil {
			l.base = draw.NewCanvas(c.W, c.H)
		}
		l.paint(c)
	}
	theLook = l
	defer func() { theLook = nil }()
	return l.w.Run(func() {
		if st.auto {
			time.AfterFunc(350*time.Millisecond, func() { l.w.Do(l.press) })
		}
	})
}

var theLook *look
