package main

// Рисование дока: чистый Go, без Windows, чтобы можно было проверить картинкой.

import (
	"fmt"
	"math"
)

type pix struct {
	w, h int
	p    []byte // BGRA, цвета умножены на прозрачность
}

func newPix(w, h int) *pix { return &pix{w, h, make([]byte, w*h*4)} }
func (d *pix) clear() {
	for i := range d.p {
		d.p[i] = 0
	}
}
func (d *pix) over(x, y int, b, g, r, a float64) { // цвет 0..255 не умноженный, a 0..1
	if x < 0 || y < 0 || x >= d.w || y >= d.h || a <= 0 {
		return
	}
	q := d.p[(y*d.w+x)*4:]
	k := 1 - a
	q[0] = byte(b*a + float64(q[0])*k + .5)
	q[1] = byte(g*a + float64(q[1])*k + .5)
	q[2] = byte(r*a + float64(q[2])*k + .5)
	q[3] = byte(255*a + float64(q[3])*k + .5)
}

// Скруглённый прямоугольник; line > 0 — только контур
func (d *pix) round(x, y, w, h, r float64, c [3]float64, a, line float64) {
	cx, cy := x+w/2, y+h/2
	for j := int(y) - 1; j <= int(y+h)+1; j++ {
		for i := int(x) - 1; i <= int(x+w)+1; i++ {
			qx := math.Abs(float64(i)+.5-cx) - w/2 + r
			qy := math.Abs(float64(j)+.5-cy) - h/2 + r
			s := math.Min(math.Max(qx, qy), 0) - r
			if qx > 0 || qy > 0 {
				s = math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - r
			}
			v := math.Min(1, math.Max(0, .5-s))
			if line > 0 {
				v *= math.Min(1, math.Max(0, .5+s+line))
			}
			d.over(i, j, c[2], c[1], c[0], a*v)
		}
	}
}

// Уменьшенные вдвое копии, чтобы значки не рябили
func mips(p *pix) []*pix {
	o := []*pix{p}
	for p.w >= 32 {
		n := newPix(p.w/2, p.h/2)
		for y := 0; y < n.h; y++ {
			for x := 0; x < n.w; x++ {
				for c := 0; c < 4; c++ {
					a, b := (y*2*p.w+x*2)*4+c, ((y*2+1)*p.w+x*2)*4+c
					n.p[(y*n.w+x)*4+c] = byte((int(p.p[a]) + int(p.p[a+4]) + int(p.p[b]) + int(p.p[b+4]) + 2) / 4)
				}
			}
		}
		o = append(o, n)
		p = n
	}
	return o
}
func (d *pix) image(m []*pix, x, y, w, h, alpha float64) {
	if len(m) == 0 || w < 1 || h < 1 {
		return
	}
	s := m[0]
	for _, q := range m {
		if float64(q.w) >= w {
			s = q
		}
	}
	al := int(alpha * 256)
	stepX, stepY := int(float64(s.w)/w*65536), int(float64(s.h)/h*65536)
	x0, y0 := max(0, int(math.Floor(x))), max(0, int(math.Floor(y)))
	x1, y1 := min(d.w, int(math.Ceil(x+w))), min(d.h, int(math.Ceil(y+h)))
	u0 := int(((float64(x0)+.5-x)/w*float64(s.w) - .5) * 65536)
	v := int(((float64(y0)+.5-y)/h*float64(s.h) - .5) * 65536)
	for j := y0; j < y1; j, v = j+1, v+stepY {
		jy, fy := v>>16, v>>8&255
		if jy < -1 || jy >= s.h {
			continue
		}
		q := d.p[(j*d.w+x0)*4:]
		uu := u0
		for i := x0; i < x1; i, uu = i+1, uu+stepX {
			ix, fx := uu>>16, uu>>8&255
			if ix >= 0 && jy >= 0 && ix+1 < s.w && jy+1 < s.h { // внутри картинки
				a := s.p[(jy*s.w+ix)*4:]
				b := s.p[((jy+1)*s.w+ix)*4:]
				a, b = a[:8:8], b[:8:8]
				w00, w01, w10, w11 := (256-fx)*(256-fy), fx*(256-fy), (256-fx)*fy, fx*fy
				ca := (int(a[3])*w00 + int(a[7])*w01 + int(b[3])*w10 + int(b[7])*w11) >> 16 * al >> 8
				if ca > 0 {
					k := 255 - ca
					for c := 0; c < 3; c++ {
						n := (int(a[c])*w00+int(a[c+4])*w01+int(b[c])*w10+int(b[c+4])*w11)>>16*al>>8 + (int(q[c])*k+127)/255
						q[c] = byte(min(255, n))
					}
					q[3] = byte(min(255, ca+(int(q[3])*k+127)/255))
				}
			} else {
				var t [4]int
				for e := 0; e < 4; e++ {
					xx, yy := ix+e&1, jy+e>>1
					if xx < 0 || yy < 0 || xx >= s.w || yy >= s.h {
						continue
					}
					wt := (256 - fx) * (256 - fy)
					switch e {
					case 1:
						wt = fx * (256 - fy)
					case 2:
						wt = (256 - fx) * fy
					case 3:
						wt = fx * fy
					}
					for c := range t {
						t[c] += int(s.p[(yy*s.w+xx)*4+c]) * wt
					}
				}
				ca := t[3] >> 16 * al >> 8
				for c := range t {
					q[c] = byte(min(255, t[c]>>16*al>>8+(int(q[c])*(255-ca)+127)/255))
				}
			}
			if i+1 < x1 {
				q = q[4:]
			}
		}
	}
}

type dockItem struct {
	key, name string
	kind      string // app, start, status, bin, sep
	icon      []*pix
	run       bool
	bounce    float64 // 0..1
	wide      float64 // ширина в долях значка
}
type dockGeo struct{ x, w, k []float64 } // место, ширина места, увеличение

const dockMax = 35 // больше увеличивать нельзя: значок вылезет за край

func (it *dockItem) width() float64 {
	if it.kind == "sep" {
		return .12
	}
	if it.wide > 0 {
		return it.wide
	}
	return 1
}
func dockGap(s, mag float64) float64 { return math.Round(s * (.2 + mag*.55)) }

// Высота полосы: в неё целиком помещается самый большой значок
func dockBar(s, mag float64) float64 { return math.Round(s*(1+mag) + s*.36) }
func dockWidth(it []dockItem, s, gap float64) float64 {
	t := gap * 1.2
	for i := range it {
		t += it[i].width()*s + gap
	}
	return math.Round(t)
}

// Места постоянные, меняется только увеличение: ничего не прыгает и не выходит за полосу
func dockLayout(it []dockItem, W, s, gap, mag, mx, on float64) dockGeo {
	n := len(it)
	g := dockGeo{make([]float64, n), make([]float64, n), make([]float64, n)}
	x := (W-dockWidth(it, s, gap))/2 + gap*.6
	for i := range it {
		g.x[i], g.w[i], g.k[i] = x, it[i].width()*s+gap, 1
		if d := math.Abs(x+g.w[i]/2-mx) / (s * 1.9); d < 1 && it[i].kind != "sep" && it[i].kind != "status" {
			c := math.Cos(d * math.Pi / 2)
			g.k[i] = 1 + mag*on*c*c
		}
		x += g.w[i]
	}
	return g
}

type dockText func(s string, px int, bold bool, font string) *pix

var dockBack struct {
	key string
	p   *pix
}

func dockBase(W, H int, bw, bh, s float64, tint [3]float64) *pix {
	key := fmt.Sprint(W, H, bw, bh, s, tint)
	if dockBack.key == key {
		return dockBack.p
	}
	d := newPix(W, H)
	x0, y0 := (float64(W)-bw)/2, float64(H)-s*.18-bh
	r := bh * .32
	for i := 7; i > 0; i-- {
		o := float64(i) * 1.5
		d.round(x0-o, y0-o+2.5, bw+2*o, bh+2*o, r+o, [3]float64{0, 0, 0}, .028, 0)
	}
	// тело дока вырезаем из тени, чтобы стекло оставалось чистым
	body := newPix(W, H)
	body.round(x0, y0, bw, bh, r, [3]float64{255, 255, 255}, 1, 0)
	for y := 0; y < H; y++ {
		t := math.Min(1, math.Max(0, (float64(y)-y0)/bh))
		l := .24 * (1 - t) * (1 - t) // сверху светлее, как у стекла
		for x := 0; x < W; x++ {
			i := (y*W + x) * 4
			m := float64(body.p[i+3]) / 255
			if m == 0 {
				continue
			}
			for c := 0; c < 4; c++ {
				d.p[i+c] = byte(float64(d.p[i+c]) * (1 - m))
			}
			d.over(x, y, tint[2]+(255-tint[2])*l, tint[1]+(255-tint[1])*l, tint[0]+(255-tint[0])*l, m*.66)
		}
	}
	d.round(x0, y0, bw, bh, r, [3]float64{255, 255, 255}, .26, 1.2)
	dockBack.key, dockBack.p = key, d
	return d
}

func dockDraw(d *pix, it []dockItem, g dockGeo, s, gap, mag float64, hover, active int, tint [3]float64, txt dockText, status [2]string) {
	n := len(it)
	if n == 0 {
		d.clear()
		return
	}
	bw, bh := dockWidth(it, s, gap), dockBar(s, mag)
	copy(d.p, dockBase(d.w, d.h, bw, bh, s, tint).p)
	y0 := float64(d.h) - s*.18 - bh
	white := [3]float64{255, 255, 255}
	mid := y0 + bh/2 - s*.035 // чуть выше середины: внизу точки
	for i := range it {
		cx, z := g.x[i]+g.w[i]/2, s*g.k[i]
		room := (bh-z)/2 - s*.06
		y := mid - z/2 - it[i].bounce*math.Max(0, room)
		if i == hover && it[i].kind != "sep" {
			pw := math.Min(g.w[i]-2, it[i].width()*s+gap*.7)
			d.round(cx-pw/2, y0+s*.07, pw, bh-s*.14, bh*.24, white, .11, 0)
		}
		switch it[i].kind {
		case "sep":
			d.round(cx-.6, y0+bh*.24, 1.2, bh*.52, .6, white, .28, 0)
		case "start":
			q := z * .30
			for e := 0; e < 4; e++ {
				d.round(cx-q-z*.045+float64(e&1)*(q+z*.09), y+z/2-q-z*.045+float64(e>>1)*(q+z*.09), q, q, q*.30, white, []float64{.98, .84, .84, .70}[e], 0)
			}
		case "status":
			a, b := txt(status[0], int(s*.40), true, "Segoe UI"), txt(status[1], int(s*.25), false, "Segoe UI")
			tot := float64(a.h+b.h) * .92
			d.image([]*pix{a}, math.Round(cx-float64(a.w)/2), math.Round(mid-tot/2), float64(a.w), float64(a.h), 1)
			d.image([]*pix{b}, math.Round(cx-float64(b.w)/2), math.Round(mid+tot/2-float64(b.h)), float64(b.w), float64(b.h), .78)
		default:
			if len(it[i].icon) > 0 {
				d.image(it[i].icon, cx-z/2, y, z, z, 1)
			} else {
				d.round(cx-z*.44, y+z*.06, z*.88, z*.88, z*.22, [3]float64{120, 120, 140}, .9, 0)
				if l := []rune(it[i].name); len(l) > 0 {
					t := txt(string(l[0]), int(s*.5), true, "Segoe UI")
					d.image([]*pix{t}, math.Round(cx-float64(t.w)/2), math.Round(y+z/2-float64(t.h)/2), float64(t.w), float64(t.h), 1)
				}
			}
		}
		if it[i].run {
			c := math.Max(4, s*.075)
			w, a := c, .62
			if i == active { // программа, в которой ты сейчас
				w, a = s*.30, .98
			}
			d.round(cx-w/2, y0+bh-c-s*.055, w, c, c/2, white, a, 0)
		}
	}
	if hover >= 0 && hover < n && it[hover].name != "" && it[hover].kind != "status" {
		name := []rune(it[hover].name)
		if len(name) > 40 {
			name = append(name[:39], '…')
		}
		t := txt(string(name), int(math.Max(14, s*.28)), false, "Segoe UI")
		tw, th := float64(t.w)+24, float64(t.h)+10
		tx := math.Round(math.Min(float64(d.w)-tw-2, math.Max(2, g.x[hover]+g.w[hover]/2-tw/2)))
		ty := math.Round(math.Max(1, y0-th-9))
		d.round(tx, ty, tw, th, 9, [3]float64{28, 29, 38}, .95, 0)
		d.round(tx, ty, tw, th, 9, white, .17, 1)
		d.image([]*pix{t}, tx+12, ty+5, float64(t.w), float64(t.h), 1)
	}
}
