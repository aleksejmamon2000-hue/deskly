package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
	"time"
)

func TestDock(t *testing.T) {
	ic := func(c [3]float64) []*pix {
		p := newPix(128, 128)
		p.round(8, 8, 112, 112, 28, c, 1, 0)
		p.round(40, 40, 48, 48, 24, [3]float64{255, 255, 255}, .9, 0)
		return mips(p)
	}
	it := []dockItem{{kind: "start", name: "Пуск"}}
	for i := 0; i < 9; i++ {
		it = append(it, dockItem{kind: "app", name: "Telegram", icon: ic([3]float64{40 + float64(i)*22, 200 - float64(i)*15, 230}), run: i%3 == 0})
	}
	it[4].icon = nil
	it[8].bounce = .8
	it = append(it, dockItem{kind: "sep"}, dockItem{kind: "bin", name: "Корзина", icon: ic([3]float64{150, 150, 160})}, dockItem{kind: "status", wide: 1.7})
	tx := func(s string, px int, b bool, f string) *pix {
		p := newPix(len([]rune(s))*px*6/10+1, px*13/10)
		p.round(1, float64(px)*.4, float64(p.w)-2, float64(px)*.6, 2, [3]float64{255, 255, 255}, .8, 0)
		return p
	}
	const W, H, s = 1100, 150, 52.0
	im := image.NewRGBA(image.Rect(0, 0, W, H*3))
	for n, on := range []float64{0, 1, 1} {
		mag := .22
		if n == 2 {
			mag = dockMax / 100.
		}
		gap := dockGap(s, mag)
		d := newPix(W, H)
		g := dockLayout(it, W, s, gap, mag, 430, on)
		h := -1
		if on > 0 {
			h = 4
		}
		dockDraw(d, it, g, s, gap, mag, h, 3, [3]float64{34, 40, 58}, tx, [2]string{"14:59", "РУС 25.12"})
		a := time.Now()
		for q := 0; q < 20; q++ {
			dockDraw(d, it, g, s, gap, mag, h, 3, [3]float64{34, 40, 58}, tx, [2]string{"14:59", "РУС 25.12"})
		}
		fmt.Println("кадр", time.Since(a)/20)
		for i := range g.x {
			if s*g.k[i] > dockBar(s, mag) {
				t.Fatal("значок выше полосы")
			}
			if i > 0 && it[i].kind == "app" && it[i-1].kind == "app" && (g.w[i]+g.w[i-1])/2 < s*(g.k[i]+g.k[i-1])/2 {
				t.Fatal("значки налезают")
			}
		}
		for y := 0; y < H; y++ {
			for x := 0; x < W; x++ {
				q := d.p[(y*W+x)*4:]
				k := 1 - float64(q[3])/255
				im.Set(x, y+n*H, color.RGBA{byte(float64(q[2]) + 90*k), byte(float64(q[1]) + 110*k), byte(float64(q[0]) + 140*k), 255})
			}
		}
	}
	f, _ := os.Create("/tmp/dock.png")
	png.Encode(f, im)
	f.Close()
}
