package traymenu

import (
	"image"
	"math"
)

// Look — цвета и форма из темы окна (app/renderer/theme.js присылает их вместе с цветом заголовка).
type Look struct {
	Panel, Panel2, Text, Muted, Border, Accent, Accent2, OK, Warn, Bad RGB
	Radius                                                             float64
	Font                                                               string
}

var fonts = map[string]string{"mono": "Consolas", "bahn": "Bahnschrift", "georgia": "Georgia", "trebuchet": "Trebuchet MS", "comic": "Comic Sans MS"}

// LookFrom — цвета из сохранённых настроек; чего нет или что испорчено — как в тёмной теме.
func LookFrom(m map[string]any) Look {
	col := func(k, or string) RGB {
		s, _ := m[k].(string)
		if c, ok := Hex(s); ok {
			return c
		}
		c, _ := Hex(or)
		return c
	}
	l := Look{Panel: col("panel", "#181a20"), Panel2: col("panel2", "#20232b"), Text: col("text", "#e8eaf0"), Muted: col("muted", "#8a90a0"), Border: col("border", "#2a2d36"),
		Accent: col("accent", "#5b8cff"), Accent2: col("accent2", "#785fd9"), OK: col("ok", "#34d399"), Warn: col("warn", "#fbbf24"), Bad: col("bad", "#fb7185"), Radius: 14, Font: "Segoe UI"}
	if r, ok := m["radius"].(float64); ok {
		l.Radius = min(22, max(0, r))
	}
	if f, _ := m["font"].(string); fonts[f] != "" {
		l.Font = fonts[f]
	}
	return l
}

// Item — строка меню.
type Item struct {
	Icon, Title, Note string
	Main              bool  // большая цветная кнопка
	Switch            *bool // справа ползунок
	Danger, Disabled  bool
	Checked           bool   // строка списка: выбрана сейчас
	Sub               []Item // список сбоку
	Gap               bool   // перед строкой — черта
	Do                func()
}

// Menu — что показать. Tone: on, wait, bad или пусто — цвет точки состояния.
type Menu struct {
	Title, State, Tone string
	Picture            image.Image
	Items              []Item
}

/* ---- размеры при масштабе 100% ---- */

const (
	panelW, subW, pad    = 276.0, 262.0, 8.0
	headH, rowH, mainH   = 62.0, 36.0, 42.0
	gapH, shade, subRowH = 11.0, 26.0, 32.0
)

type row struct {
	item  *Item
	r     Rect
	hover float64 // 0…1, плавно
}

// view — разложенное меню. Координаты — от угла окна; окно с запасом: справа и слева от панели есть место для списка и теней.
type view struct {
	menu        Menu
	look        Look
	k           float64 // масштаб экрана
	W, H        int
	panel, side Rect
	rows, subs  []*row
	open        *row // чей список раскрыт
	openAt      float64
	scroll      float64
	hot         *row
	flip        bool // список слева от панели
	maxSub      float64
	text        func(s string, px float64, bold bool, w int, right bool) *Mask

	// нарисованное один раз: панель без строк, панель со строками в покое, список сбоку без строк и со строками
	bare, base, sideBare, sideFull *Canvas
	sideDirty                      bool
}

func (v *view) p(x float64) float64 { return math.Round(x * v.k) }

// lay — разложить строки. maxH — высота экрана в точках, flip — справа места нет.
func lay(m Menu, look Look, k, maxH float64, flip bool) *view {
	v := &view{menu: m, look: look, k: k, flip: flip, maxSub: maxH - 2*math.Round(shade*k)}
	margin := v.p(shade)
	x := margin
	if flip {
		x += v.p(subW) + v.p(6)
	}
	y := margin + v.p(pad) + v.p(headH)
	for i := range v.menu.Items {
		it := &v.menu.Items[i]
		if it.Gap {
			y += v.p(gapH)
		}
		h := v.p(rowH)
		if it.Main {
			h = v.p(mainH)
			if it.Note != "" {
				h = v.p(mainH + 8)
			}
		}
		v.rows = append(v.rows, &row{item: it, r: Rect{x + v.p(pad), y, v.p(panelW) - 2*v.p(pad), h}})
		if y += h; it.Main {
			y += v.p(6)
		}
	}
	v.panel = Rect{x, margin, v.p(panelW), y + v.p(pad) - margin}
	v.W, v.H = int(2*margin+v.p(panelW)+v.p(subW)+v.p(6)), int(v.panel.H+2*margin)
	v.H = max(v.H, int(min(maxH, v.p(420)))) // списку нужно место и при короткой панели
	return v
}

// expand — раскрыть список строки; nil — закрыть.
func (v *view) expand(r *row) {
	if v.open == r {
		return
	}
	v.open, v.subs, v.scroll, v.openAt = r, nil, 0, 0
	if r == nil {
		return
	}
	n := float64(len(r.item.Sub))
	h := min(n*v.p(subRowH)+2*v.p(pad), v.maxSub, float64(v.H)-2*v.p(shade))
	x := v.panel.X + v.panel.W + v.p(6)
	if v.flip {
		x = v.panel.X - v.p(6) - v.p(subW)
	}
	y := min(max(v.p(shade), r.r.Y-v.p(pad)), float64(v.H)-v.p(shade)-h)
	v.side = Rect{x, y, v.p(subW), h}
	v.sideBare, v.sideDirty = nil, true
	for i := range r.item.Sub {
		it := &r.item.Sub[i]
		v.subs = append(v.subs, &row{item: it, r: Rect{x + v.p(pad), y + v.p(pad) + float64(i)*v.p(subRowH), v.side.W - 2*v.p(pad), v.p(subRowH)}})
		if it.Checked { // выбранный сервер сразу на виду
			v.wheel(float64(i)*v.p(subRowH) - h/2 + v.p(subRowH))
		}
	}
}

func (v *view) wheel(d float64) {
	if v.open != nil {
		v.scroll = min(max(0, v.scroll+d), max(0, float64(len(v.subs))*v.p(subRowH)+2*v.p(pad)-v.side.H))
		v.sideDirty = true
	}
}

// at — строка под мышью.
func (v *view) at(x, y float64) *row {
	if v.open != nil && v.side.has(x, y) {
		for _, r := range v.subs {
			if r.r.has(x, y+v.scroll) {
				return r
			}
		}
		return nil
	}
	for _, r := range v.rows {
		if r.r.has(x, y) && !r.item.Disabled {
			return r
		}
	}
	return nil
}

// step — клавиши: следующая строка сверху или снизу, в том списке, где сейчас выделение.
func (v *view) step(d int) {
	list, at := v.rows, -1
	for _, l := range [][]*row{v.rows, v.subs} {
		for i, r := range l {
			if r == v.hot && r != nil {
				list, at = l, i
			}
		}
	}
	for n := 0; n < len(list); n++ {
		if at += d; at < 0 {
			at = len(list) - 1
		} else if at >= len(list) {
			at = 0
		}
		if !list[at].item.Disabled {
			break
		}
	}
	if len(list) == 0 {
		return
	}
	if v.hot = list[at]; len(v.subs) > 0 && list[0] == v.subs[0] { // выделенная строка списка остаётся на виду
		top := v.hot.r.Y - v.side.Y - v.p(pad)
		v.scroll = math.Round(min(max(v.scroll, top+v.hot.r.H+2*v.p(pad)-v.side.H), top))
		v.wheel(0)
	}
}

// tick — движение за dt миллисекунд; false — всё уже на местах.
func (v *view) tick(dt float64) (moving bool) {
	near := func(x *float64, to, ms float64) {
		if *x == to {
			return
		}
		moving = true
		if d := dt / ms; math.Abs(to-*x) <= d {
			*x = to
		} else {
			*x += math.Copysign(d, to-*x)
		}
	}
	for i, l := range [][]*row{v.rows, v.subs} {
		for _, r := range l {
			to, was := 0.0, r.hover
			if r == v.hot || r == v.open {
				to = 1
			}
			near(&r.hover, to, 110)
			v.sideDirty = v.sideDirty || i == 1 && r.hover != was
		}
	}
	if v.open != nil {
		near(&v.openAt, 1, 130)
	}
	return
}

/* ---- рисунок ---- */

func (v *view) draw(c *Canvas) {
	if v.base == nil {
		v.bare = NewCanvas(v.W, v.H)
		v.drawPanel(v.bare, v.panel)
		v.head(v.bare)
		for _, r := range v.rows {
			if r.item.Gap {
				v.bare.Fill(Rect{r.r.X + v.p(6), r.r.Y - math.Round(v.p(gapH)/2), r.r.W - v.p(12), max(1, math.Round(v.k))}, 0, v.look.Text, nil, .1)
			}
		}
		v.base = NewCanvas(v.W, v.H)
		copy(v.base.Pix, v.bare.Pix)
		for _, r := range v.rows {
			v.drawRow(v.base, &row{item: r.item, r: r.r})
		}
	}
	copy(c.Pix, v.base.Pix)
	for _, r := range v.rows {
		if r.hover > 0 {
			c.Copy(v.bare, r.r)
			v.drawRow(c, r)
		}
	}
	if v.open != nil && v.openAt > 0 {
		v.list(c)
	}
}

func (v *view) drawPanel(c *Canvas, r Rect) {
	rad, dark := v.look.Radius*v.k, .62
	if v.look.Panel.lum() > .6 { // светлой панели хватает лёгкой тени
		dark = .4
	}
	c.Shadow(r, rad, v.p(shade)*.92, dark)
	c.Fill(r, rad, v.look.Panel, nil, 1)
	glow := Rect{r.X, r.Y, r.W, min(r.H, v.p(headH)+v.p(26))} // сверху лёгкий свет цвета темы, как на странице
	c.each(glow, 0, func(x, y int) {
		if d := r.dist(float64(x)+.5, float64(y)+.5, rad); d < -.5 {
			t := 1 - (float64(y)-glow.Y)/glow.H
			c.blend(x, y, mix(v.look.Accent, v.look.Accent2, (float64(x)-glow.X)/glow.W), .13*t*t)
		}
	})
	edge := mix(v.look.Border, v.look.Text, .1)
	c.Line(r, rad, max(1, math.Round(v.k)), edge, 1)
}

func (v *view) label(c *Canvas, s string, r Rect, px float64, bold, right bool, col RGB, a float64) {
	if s == "" || r.W < 4 {
		return
	}
	m := v.text(s, px*v.k, bold, int(r.W), right)
	if m != nil {
		c.Text(m, r.X, r.Y+(r.H-float64(m.H))/2, col, a)
	}
}

func (v *view) head(c *Canvas) {
	l, x, y := v.look, v.panel.X+v.p(16), v.panel.Y+v.p(13)
	size := v.p(38)
	pic := Rect{x, y, size, size}
	if v.menu.Picture != nil {
		c.Picture(v.menu.Picture, pic, v.p(10), 1)
	} else {
		c.Fill(pic, v.p(10), l.Accent, &l.Accent2, 1)
	}
	tx := x + size + v.p(12)
	w := v.panel.X + v.panel.W - v.p(14) - tx
	v.label(c, v.menu.Title, Rect{tx, y - v.p(1), w, v.p(21)}, 14.5, true, false, l.Text, 1)
	tone, ok := map[string]RGB{"on": l.OK, "wait": l.Warn, "bad": l.Bad}[v.menu.Tone]
	if !ok {
		tone = l.Muted
	}
	d := v.p(7)
	spot := Rect{tx + v.p(1), y + v.p(26), d, d}
	if ok {
		c.Fill(spot.in(-v.p(3)), v.p(8), tone, nil, .22)
	}
	c.Fill(spot, d, tone, nil, 1)
	v.label(c, v.menu.State, Rect{tx + v.p(15), y + v.p(20), w - v.p(15), v.p(19)}, 12.5, false, false, mix(l.Muted, l.Text, .15), 1)
}

func onAccent(l Look) RGB {
	if mix(l.Accent, l.Accent2, .4).lum() > .6 {
		return RGB{.06, .07, .1}
	}
	return RGB{1, 1, 1}
}

func (v *view) drawRow(c *Canvas, r *row) {
	l, it, rad, a := v.look, r.item, max(3, (l0(v.look.Radius)-5))*v.k, 1.0
	if it.Disabled {
		a = .45
	}
	icon, mid := v.p(18), r.r.Y+r.r.H/2
	if it.Main {
		if it.Danger { // выключение не кричит: спокойная кнопка с цветной каймой
			c.Fill(r.r, rad+v.p(1), mix(l.Panel2, l.Accent, .16+.12*r.hover), nil, 1)
			c.Line(r.r, rad+v.p(1), max(1, math.Round(v.k)), l.Accent, .45+.35*r.hover)
			v.centered(c, it, r.r, l.Text)
			return
		}
		to := mix(l.Accent2, l.Accent, .25)
		c.Fill(r.r, rad+v.p(1), mix(l.Accent, RGB{1, 1, 1}, .14*r.hover), &to, 1)
		v.centered(c, it, r.r, onAccent(l))
		return
	}
	tone := l.Text
	if it.Danger {
		tone = mix(l.Text, l.Bad, r.hover)
	}
	if r.hover > 0 {
		back := l.Text
		if it.Danger {
			back = l.Bad
		}
		c.Fill(r.r, rad, back, nil, .09*r.hover)
	}
	x := r.r.X + v.p(10)
	c.Icon(it.Icon, x, math.Round(mid-icon/2), icon, mix(mix(l.Muted, l.Text, .25), tone, .3+.7*r.hover), a)
	x += icon + v.p(12)
	right := r.r.X + r.r.W - v.p(10)
	switch {
	case it.Switch != nil:
		v.toggle(c, right-v.p(34), mid, *it.Switch, a)
		right -= v.p(44)
	case len(it.Sub) > 0:
		s, name := v.p(15), "right"
		if v.flip {
			name = "left"
		}
		c.Icon(name, right-s+v.p(2), math.Round(mid-s/2), s, l.Muted, a)
		right -= s + v.p(4)
	}
	title := math.Min(right-x, float64(v.width(it.Title, 13.5))+v.p(2))
	v.label(c, it.Title, Rect{x, r.r.Y, title, r.r.H}, 13.5, false, false, tone, a)
	if it.Note != "" {
		v.label(c, it.Note, Rect{x + title + v.p(10), r.r.Y, right - x - title - v.p(10), r.r.H}, 12, false, true, l.Muted, a)
	}
}

func l0(r float64) float64 { return min(r, 16) }

func (v *view) width(s string, px float64) int {
	if m := v.text(s, px*v.k, false, 0, false); m != nil {
		return m.W
	}
	return 0
}

func (v *view) centered(c *Canvas, it *Item, r Rect, col RGB) {
	icon, w := v.p(18), 0.0
	if m := v.text(it.Title, 13.5*v.k, true, 0, false); m != nil {
		w = min(float64(m.W)+2, r.W-icon-v.p(30))
	}
	line := r
	if it.Note != "" { // пояснение второй строкой
		w = max(w, min(float64(v.width(it.Note, 11.5))+2, r.W-icon-v.p(30)))
		line = Rect{r.X, r.Y + v.p(6), r.W, r.H/2 - v.p(3)}
	}
	x := math.Round(r.X + (r.W-icon-v.p(10)-w)/2)
	c.Icon(it.Icon, x, math.Round(r.Y+(r.H-icon)/2), icon, col, 1)
	v.label(c, it.Title, Rect{x + icon + v.p(10), line.Y, w, line.H}, 13.5, true, false, col, 1)
	if it.Note != "" {
		v.label(c, it.Note, Rect{x + icon + v.p(10), line.Y + line.H, w, line.H - v.p(3)}, 11.5, false, false, col, .72)
	}
}

func (v *view) toggle(c *Canvas, x, mid float64, on bool, a float64) {
	l, r := v.look, Rect{x, mid - v.p(20)/2, v.p(34), v.p(20)}
	d, knob := r.H-v.p(5), l.Text
	k := Rect{r.X + v.p(2.5), r.Y + (r.H-d)/2, d, d}
	if on {
		c.Fill(r, r.H, l.Accent, &l.Accent2, a)
		k.X, knob = r.X+r.W-d-v.p(2.5), RGB{1, 1, 1}
	} else {
		c.Fill(r, r.H, l.Text, nil, .16*a)
	}
	c.Fill(k, d, knob, nil, .95*a)
}

func (v *view) list(c *Canvas) {
	l, m := v.look, v.p(shade) // холст списка шире панели на тень
	at := Rect{m, m, v.side.W, v.side.H}
	if v.sideBare == nil {
		v.sideBare = NewCanvas(int(v.side.W+2*m), int(v.side.H+2*m))
		v.drawPanel(v.sideBare, at)
		v.sideFull = NewCanvas(v.sideBare.W, v.sideBare.H)
	}
	if v.sideDirty {
		v.sideDirty = false
		copy(v.sideFull.Pix, v.sideBare.Pix)
		v.lines(v.sideFull, at)
		if all := float64(len(v.subs))*v.p(subRowH) + 2*v.p(pad); all > v.side.H+1 { // бегунок прокрутки
			h := max(v.p(24), v.side.H*v.side.H/all)
			v.sideFull.Fill(Rect{m + v.side.W - v.p(5), m + v.p(6) + (v.side.H-v.p(12)-h)*v.scroll/(all-v.side.H), v.p(3), h}, v.p(2), l.Text, nil, .25)
		}
	}
	t := v.openAt * (2 - v.openAt) // к концу медленнее
	shift := math.Round((1 - t) * v.p(10))
	if !v.flip {
		shift = -shift
	}
	c.Over(v.sideFull, int(v.side.X-m+shift), int(v.side.Y-m), t)
}

// lines — строки списка. Рисуются на своём холсте: при прокрутке они не вылезают за панель, а у краёв тают.
func (v *view) lines(c *Canvas, at Rect) {
	l, rad := v.look, max(3, l0(v.look.Radius)-5)*v.k
	layer := NewCanvas(int(at.W), int(at.H))
	for _, r := range v.subs {
		q := Rect{r.r.X - v.side.X, r.r.Y - v.side.Y - v.scroll, r.r.W, r.r.H}
		if q.Y+q.H < 0 || q.Y > at.H {
			continue
		}
		if r.hover > 0 || r.item.Checked {
			back, a := l.Text, .09*r.hover
			if r.item.Checked {
				back, a = l.Accent, .16+.08*r.hover
			}
			layer.Fill(q.in(v.p(1)), rad, back, nil, a)
		}
		w := q.W - v.p(20)
		if r.item.Checked {
			s := v.p(16)
			layer.Icon("check", q.X+q.W-v.p(8)-s, math.Round(q.Y+(q.H-s)/2), s, l.Accent, 1)
			w -= s + v.p(6)
		}
		v.label(layer, r.item.Title, Rect{q.X + v.p(10), q.Y, w, q.H}, 13, r.item.Checked, false, l.Text, 1)
	}
	half, soft := v.p(pad)/2, v.p(6)
	for y := range layer.H {
		k := int(256 * min(1, max(0, min(float64(y)-half+1, at.H-half-float64(y))/soft)))
		for i := y * layer.W * 4; i < (y+1)*layer.W*4 && k < 256; i++ {
			layer.Pix[i] = byte(int(layer.Pix[i]) * k >> 8)
		}
	}
	c.Over(layer, int(at.X), int(at.Y), 1)
}
