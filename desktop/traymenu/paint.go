// Package traymenu — меню значка в трее в цветах программы. Рисуется само: ни второго браузера, ни чужих библиотек, поэтому открывается сразу и
// ничего не занимает, пока закрыто.
//
// paint.go — рисование в памяти: скруглённые панели, тени, линии значков. Всё считается расстоянием до фигуры, края получаются гладкими.
package traymenu

import (
	"image"
	"math"
	"strconv"
	"strings"
)

// RGB — цвет без прозрачности, 0…1.
type RGB struct{ R, G, B float64 }

// Hex — «#rrggbb»; ok=false — это не цвет.
func Hex(s string) (c RGB, ok bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	v, err := strconv.ParseUint(s, 16, 32)
	if len(s) != 6 || err != nil {
		return RGB{}, false
	}
	return RGB{float64(v>>16&255) / 255, float64(v>>8&255) / 255, float64(v&255) / 255}, true
}

func mix(a, b RGB, k float64) RGB {
	return RGB{a.R + (b.R-a.R)*k, a.G + (b.G-a.G)*k, a.B + (b.B-a.B)*k}
}

func (c RGB) lum() float64 { return 0.299*c.R + 0.587*c.G + 0.114*c.B }

// Canvas — картинка BGRA с умноженной прозрачностью: в таком виде её берёт UpdateLayeredWindow.
type Canvas struct {
	W, H int
	Pix  []byte
}

func NewCanvas(w, h int) *Canvas { return &Canvas{w, h, make([]byte, w*h*4)} }

func (c *Canvas) Clear() { clear(c.Pix) }

func (c *Canvas) blend(x, y int, col RGB, a float64) {
	if a <= 0 || x < 0 || y < 0 || x >= c.W || y >= c.H {
		return
	}
	a = min(a, 1)
	p := c.Pix[(y*c.W+x)*4:][:4]
	for i, v := range [4]float64{col.B, col.G, col.R, 1} {
		p[i] = byte(math.Round(v*255*a + float64(p[i])*(1-a)))
	}
}

// Rect — прямоугольник в точках экрана.
type Rect struct{ X, Y, W, H float64 }

func (r Rect) has(x, y float64) bool { return x >= r.X && y >= r.Y && x < r.X+r.W && y < r.Y+r.H }
func (r Rect) in(d float64) Rect     { return Rect{r.X + d, r.Y + d, r.W - 2*d, r.H - 2*d} }

// расстояние от точки до скруглённого прямоугольника: внутри отрицательное
func (r Rect) dist(x, y, rad float64) float64 {
	rad = min(rad, r.W/2, r.H/2)
	qx, qy := math.Abs(x-r.X-r.W/2)-r.W/2+rad, math.Abs(y-r.Y-r.H/2)-r.H/2+rad
	return math.Hypot(max(qx, 0), max(qy, 0)) + min(max(qx, qy), 0) - rad
}

func (c *Canvas) each(r Rect, grow float64, f func(x, y int)) {
	for y := max(0, int(r.Y-grow)); y < min(c.H, int(math.Ceil(r.Y+r.H+grow))); y++ {
		for x := max(0, int(r.X-grow)); x < min(c.W, int(math.Ceil(r.X+r.W+grow))); x++ {
			f(x, y)
		}
	}
}

// Fill — заливка; to не nil — перелив слева направо.
func (c *Canvas) Fill(r Rect, rad float64, col RGB, to *RGB, a float64) {
	c.each(r, 1, func(x, y int) {
		k := min(1, max(0, .5-r.dist(float64(x)+.5, float64(y)+.5, rad)))
		if k == 0 {
			return
		}
		v := col
		if to != nil {
			v = mix(col, *to, (float64(x)+.5-r.X)/r.W)
		}
		c.blend(x, y, v, a*k)
	})
}

// Line — рамка толщиной w по внутреннему краю.
func (c *Canvas) Line(r Rect, rad, w float64, col RGB, a float64) {
	c.each(r, 1, func(x, y int) {
		d := r.dist(float64(x)+.5, float64(y)+.5, rad)
		c.blend(x, y, col, a*min(1, max(0, w/2+.5-math.Abs(d+w/2))))
	})
}

// Shadow — мягкая тень вокруг панели; внутри не рисуется, там панель.
func (c *Canvas) Shadow(r Rect, rad, size, a float64) {
	r.Y += size * .18
	c.each(r, size, func(x, y int) {
		if k := 1 - max(0, r.dist(float64(x)+.5, float64(y)+.5, rad)+size*.45)/(size*1.45); k > 0 {
			c.blend(x, y, RGB{}, a*k*k*k)
		}
	})
}

// Glow — мягкое пятно света с центром в x, y; за скруглённый прямоугольник in оно не выходит.
func (c *Canvas) Glow(in Rect, rad, x, y, size float64, col RGB, a float64) {
	c.each(Rect{x - size, y - size, 2 * size, 2 * size}, 0, func(i, j int) {
		px, py := float64(i)+.5, float64(j)+.5
		d := ((px-x)*(px-x) + (py-y)*(py-y)) / (size * size)
		if d >= 1 {
			return
		}
		if edge := in.dist(px, py, rad); edge < .5 {
			c.blend(i, j, col, a*(1-d)*(1-d)*min(1, .5-edge))
		}
	})
}

// Copy — перенести кусок r с такого же холста как есть.
func (c *Canvas) Copy(from *Canvas, r Rect) {
	x0, x1 := max(0, int(r.X)), min(c.W, int(math.Ceil(r.X+r.W)))
	for y := max(0, int(r.Y)); y < min(c.H, int(math.Ceil(r.Y+r.H))); y++ {
		copy(c.Pix[(y*c.W+x0)*4:(y*c.W+x1)*4], from.Pix[(y*from.W+x0)*4:])
	}
}

// Over — наложить холст с прозрачностью a, левым верхним углом в x, y.
func (c *Canvas) Over(from *Canvas, x, y int, a float64) {
	k := int(min(1, max(0, a)) * 256)
	for j := max(0, -y); j < min(from.H, c.H-y); j++ {
		i0, i1 := max(0, -x), min(from.W, c.W-x)
		if i0 >= i1 {
			return
		}
		src, dst := from.Pix[(j*from.W+i0)*4:(j*from.W+i1)*4], c.Pix[((j+y)*c.W+i0+x)*4:]
		for i := 0; i < len(src); i += 4 {
			s := src[i : i+4]
			if s[3] == 0 {
				continue
			}
			rest := 255 - int(s[3])*k>>8
			for n, d := 0, dst[i:i+4]; n < 4; n++ {
				d[n] = byte(int(s[n])*k>>8 + int(d[n])*rest/255)
			}
		}
	}
}

// Mask — надпись: насколько закрашена каждая точка.
type Mask struct {
	W, H int
	A    []byte
}

func (c *Canvas) Text(m *Mask, x, y float64, col RGB, a float64) {
	if m == nil {
		return
	}
	x0, y0 := int(math.Round(x)), int(math.Round(y))
	for j := 0; j < m.H; j++ {
		for i := 0; i < m.W; i++ {
			if v := m.A[j*m.W+i]; v > 0 {
				c.blend(x0+i, y0+j, col, a*float64(v)/255)
			}
		}
	}
}

// Picture — картинка в скруглённом квадрате; точки усредняются, поэтому уменьшение не рябит.
func (c *Canvas) Picture(img image.Image, r Rect, rad, a float64) {
	if img == nil {
		return
	}
	b := img.Bounds()
	kx, ky := float64(b.Dx())/r.W, float64(b.Dy())/r.H
	c.each(r, 0, func(x, y int) {
		k := min(1, max(0, .5-r.dist(float64(x)+.5, float64(y)+.5, rad)))
		var sr, sg, sb, sa, n float64
		for v := int((float64(y) - r.Y) * ky); v < max(int((float64(y)-r.Y)*ky)+1, int((float64(y)+1-r.Y)*ky)); v++ {
			for u := int((float64(x) - r.X) * kx); u < max(int((float64(x)-r.X)*kx)+1, int((float64(x)+1-r.X)*kx)); u++ {
				if p := (image.Point{b.Min.X + u, b.Min.Y + v}); p.In(b) {
					cr, cg, cb, ca := img.At(p.X, p.Y).RGBA()
					sr, sg, sb, sa, n = sr+float64(cr), sg+float64(cg), sb+float64(cb), sa+float64(ca), n+1
				}
			}
		}
		if sa > 0 {
			c.blend(x, y, RGB{sr / sa, sg / sa, sb / sa}, a*k*sa/n/65535)
		}
	})
}

/* ---- значки: те же рисунки, что в окне (app/renderer/icons.js), сетка 24×24 ---- */

type point struct{ x, y float64 }

// parsePath — путь SVG → ломаные. Понимает M, L, H, V, C, A, Z, прописные и строчные: других в наших значках нет.
func parsePath(d string) (out [][]point) {
	var toks []string
	for i := 0; i < len(d); {
		ch := d[i]
		switch {
		case ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z':
			toks = append(toks, d[i:i+1])
			i++
		case ch >= '0' && ch <= '9' || ch == '-' || ch == '.':
			j, dot := i+1, ch == '.'
			for ; j < len(d) && (d[j] >= '0' && d[j] <= '9' || d[j] == '.' && !dot); j++ {
				dot = dot || d[j] == '.'
			}
			toks = append(toks, d[i:j])
			i = j
		default:
			i++
		}
	}
	var cur, start point
	var line []point
	cmd, i := byte(0), 0
	isCmd := func(s string) bool { return s[0] >= 'A' }
	num := func() float64 {
		if i >= len(toks) || isCmd(toks[i]) {
			return 0
		}
		v, _ := strconv.ParseFloat(toks[i], 64)
		i++
		return v
	}
	flush := func() {
		if len(line) > 0 {
			out = append(out, line)
		}
		line = nil
	}
	for i < len(toks) {
		if isCmd(toks[i]) {
			cmd = toks[i][0]
			i++
		}
		rel := cmd >= 'a'
		at := func() point {
			p := point{num(), num()}
			if rel {
				p.x, p.y = p.x+cur.x, p.y+cur.y
			}
			return p
		}
		to := func(p point) { line = append(line, p); cur = p }
		switch cmd {
		case 'M', 'm':
			p := at()
			flush()
			start = p
			to(p)
			if cmd = 'L'; rel { // дальше без буквы идут отрезки
				cmd = 'l'
			}
		case 'L', 'l':
			to(at())
		case 'H', 'h':
			x := num()
			if rel {
				x += cur.x
			}
			to(point{x, cur.y})
		case 'V', 'v':
			y := num()
			if rel {
				y += cur.y
			}
			to(point{cur.x, y})
		case 'C', 'c':
			a, b, c, p0 := at(), at(), at(), cur
			for k := 1; k <= 10; k++ {
				t := float64(k) / 10
				u := 1 - t
				line = append(line, point{u*u*u*p0.x + 3*u*u*t*a.x + 3*u*t*t*b.x + t*t*t*c.x, u*u*u*p0.y + 3*u*u*t*a.y + 3*u*t*t*b.y + t*t*t*c.y})
			}
			cur = c
		case 'A', 'a':
			rx, ry, _, large, sweep := num(), num(), num(), num() != 0, num() != 0
			end := at()
			line = append(line, arc(cur, end, rx, ry, large, sweep)...)
			cur = end
		case 'Z', 'z':
			to(start)
			flush()
			cmd = 0
		default:
			i++
		}
	}
	flush()
	return out
}

// arc — дуга SVG без поворота осей.
func arc(a, b point, rx, ry float64, large, sweep bool) (out []point) {
	dx, dy := (a.x-b.x)/2, (a.y-b.y)/2
	if rx == 0 || ry == 0 || dx == 0 && dy == 0 {
		return []point{b}
	}
	if l := dx*dx/(rx*rx) + dy*dy/(ry*ry); l > 1 {
		rx, ry = rx*math.Sqrt(l), ry*math.Sqrt(l)
	}
	q := math.Sqrt(max(0, (rx*rx*ry*ry-rx*rx*dy*dy-ry*ry*dx*dx)/(rx*rx*dy*dy+ry*ry*dx*dx)))
	if large == sweep {
		q = -q
	}
	cx, cy := q*rx*dy/ry, -q*ry*dx/rx
	from, to := math.Atan2((dy-cy)/ry, (dx-cx)/rx), math.Atan2((-dy-cy)/ry, (-dx-cx)/rx)
	if sweep && to < from {
		to += 2 * math.Pi
	} else if !sweep && to > from {
		to -= 2 * math.Pi
	}
	n := max(3, int(math.Abs(to-from)/.22))
	for k := 1; k <= n; k++ {
		t := from + (to-from)*float64(k)/float64(n)
		out = append(out, point{(a.x+b.x)/2 + cx + rx*math.Cos(t), (a.y+b.y)/2 + cy + ry*math.Sin(t)})
	}
	return out
}

// первая фигура — силуэт: он ещё и чуть залит, как «Двухтонные» значки окна
var icons = map[string][]string{
	"window":  {"M5.8 3.6h12.4a3 3 0 0 1 3 3v10.8a3 3 0 0 1-3 3H5.8a3 3 0 0 1-3-3V6.6a3 3 0 0 1 3-3z", "M3 8.8h18M6.3 6.3h.01M9 6.3h.01"},
	"power":   {"M6.5 6.9a8.2 8.2 0 1 0 11 0", "M12 2.9v8.4"},
	"stop":    {"M12 2.9a9.1 9.1 0 1 0 0 18.2a9.1 9.1 0 1 0 0-18.2z", "M9 9l6 6M15 9l-6 6"},
	"wand":    {"M3.7 18.1L14.2 7.6a1.7 1.7 0 0 1 2.4 0l.2.2a1.7 1.7 0 0 1 0 2.4L6.3 20.7a1.7 1.7 0 0 1-2.4 0l-.2-.2a1.7 1.7 0 0 1 0-2.4z", "M12 9.8l2.6 2.6M19 14.4v4.6M16.7 16.7h4.6M8 2.9v4.6M5.7 5.2h4.6"},
	"servers": {"M5.5 3.6h13a2.6 2.6 0 0 1 2.6 2.6v2.1a2.6 2.6 0 0 1-2.6 2.6h-13a2.6 2.6 0 0 1-2.6-2.6V6.2a2.6 2.6 0 0 1 2.6-2.6z", "M5.5 13.1h13a2.6 2.6 0 0 1 2.6 2.6v2.1a2.6 2.6 0 0 1-2.6 2.6h-13a2.6 2.6 0 0 1-2.6-2.6v-2.1a2.6 2.6 0 0 1 2.6-2.6z", "M6.9 7.25h.01M6.9 16.75h.01M12.8 7.25h4.4M12.8 16.75h4.4"},
	"globe":   {"M12 2.9a9.1 9.1 0 1 0 0 18.2a9.1 9.1 0 1 0 0-18.2z", "M12 3c2.5 2.5 3.8 5.6 3.8 9s-1.3 6.5-3.8 9", "M12 3c-2.5 2.5-3.8 5.6-3.8 9c0 3.4 1.3 6.5 3.8 9", "M3.6 9h16.8M3.6 15h16.8"},
	"exit":    {"M13.5 3.6H7a3 3 0 0 0-3 3v10.8a3 3 0 0 0 3 3h6.5", "M10 12h10.8M17 8.2l3.8 3.8-3.8 3.8"},
	"check":   {"M4.6 12.8l4.2 4.2c.4.4 1 .4 1.4 0L19.4 7"},
	"right":   {"M9.2 6l5.2 5.3c.4.4.4 1 0 1.4L9.2 18"},
	"close":   {"M6.4 6.4l11.2 11.2M17.6 6.4L6.4 17.6"},
	"bolt":    {"M13.3 2.7L4.9 13c-.5.6-.1 1.5.7 1.5H11l-.9 6c-.2.9.9 1.4 1.4.7L19.2 11c.5-.6 0-1.5-.7-1.5H13l1.5-6.1c.2-.9-.7-1.4-1.2-.7z"},
	"palette": {"M12 2.9a9.1 9.1 0 0 0 0 18.2c1.4 0 2.1-1.1 1.8-2.2-.4-1.5.4-2.8 1.9-2.8h1.5a3.9 3.9 0 0 0 3.9-3.9C21.1 6.9 17 2.9 12 2.9z", "M7.3 12h.01M9.3 7.8h.01M14 7h.01M17.1 10.2h.01"},
	"help":    {"M12 2.9a9.1 9.1 0 1 0 0 18.2a9.1 9.1 0 1 0 0-18.2z", "M9.4 9.6a2.7 2.7 0 0 1 5.2.8c0 1.8-2.6 2-2.6 3.7M12 17h.01"},
	"chip":    {"M8.4 5.6h7.2a2.8 2.8 0 0 1 2.8 2.8v7.2a2.8 2.8 0 0 1-2.8 2.8H8.4a2.8 2.8 0 0 1-2.8-2.8V8.4a2.8 2.8 0 0 1 2.8-2.8z", "M9.8 9.8h4.4v4.4H9.8zM9 2.9v2.7M15 2.9v2.7M9 18.4v2.7M15 18.4v2.7M2.9 9h2.7M2.9 15h2.7M18.4 9h2.7M18.4 15h2.7"},
	"left":    {"M14.8 6l-5.2 5.3c-.4.4-.4 1 0 1.4l5.2 5.3"},
}

func segment(p, a, b point) float64 {
	dx, dy := b.x-a.x, b.y-a.y
	t := 0.0
	if l := dx*dx + dy*dy; l > 0 {
		t = min(1, max(0, ((p.x-a.x)*dx+(p.y-a.y)*dy)/l))
	}
	return math.Hypot(p.x-a.x-t*dx, p.y-a.y-t*dy)
}

func inside(p point, poly []point) (in bool) {
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		a, b := poly[i], poly[j]
		if (a.y > p.y) != (b.y > p.y) && p.x < (b.x-a.x)*(p.y-a.y)/(b.y-a.y)+a.x {
			in = !in
		}
	}
	return
}

var parsed = map[string][][][]point{}

// Icon — значок размером size точек.
func (c *Canvas) Icon(name string, x, y, size float64, col RGB, a float64) {
	shapes, ok := parsed[name]
	if !ok {
		for _, d := range icons[name] {
			shapes = append(shapes, parsePath(d))
		}
		parsed[name] = shapes
	}
	k, half := 24/size, 1.75/2
	c.each(Rect{x, y, size, size}, 2, func(px, py int) {
		p, near, fill := point{(float64(px) + .5 - x) * k, (float64(py) + .5 - y) * k}, math.Inf(1), false
		for i, lines := range shapes {
			for _, l := range lines {
				for j := 1; j < len(l); j++ {
					near = min(near, segment(p, l[j-1], l[j]))
				}
				fill = fill || i == 0 && len(l) > 3 && l[0] == l[len(l)-1] && inside(p, l)
			}
		}
		if fill {
			c.blend(px, py, col, a*.2)
		}
		c.blend(px, py, col, a*min(1, max(0, (half-near)/k+.5)))
	})
}
