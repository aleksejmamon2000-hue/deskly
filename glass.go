//go:build windows

package main

// Стекло для панели задач и Проводника в новых Windows 11.
// Панель делаем полупрозрачной целиком, а цвет или размытие рисует наше окно под ней.

import (
	"fmt"
	"log"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type under struct {
	wnd  uintptr
	r    rect
	form string
	key  string
}

var (
	unders    = map[uintptr]*under{}
	exGlass   = map[uintptr]bool{}
	glassInit bool
	glassKey  string
)

func newTaskbar() bool {
	var v [71]uint32
	v[0] = 284
	syscall.NewLazyDLL("ntdll.dll").NewProc("RtlGetVersion").Call(uintptr(unsafe.Pointer(&v[0])))
	return v[3] >= 22621
}

var isNewBar = newTaskbar()

func setAlpha(h uintptr, a int) bool {
	x := u("GetWindowLongPtrW", h, neg(-20))
	if x&0x80000 == 0 {
		if a >= 255 {
			return true
		}
		u("SetWindowLongPtrW", h, neg(-20), x|0x80000)
	}
	return u("SetLayeredWindowAttributes", h, 0, uintptr(a), 2) != 0
}
func setForm(h uintptr, r rect, form string) {
	if form != "float" {
		u("SetWindowRgn", h, 0, 1)
		return
	}
	w, t := r.R-r.L, r.B-r.T
	g := call(gdi32, "CreateRoundRectRgn", uintptr(t/6), uintptr(t/16), uintptr(w-t/6+1), uintptr(t-t/16+1), uintptr(t*2/3), uintptr(t*2/3))
	u("SetWindowRgn", h, g, 1) // дальше областью владеет система
}
func hexRGB(s string) uint32 {
	n, _ := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32)
	c := uint32(n)
	return (c&0xff)<<16 | c&0xff00 | c>>16&0xff
}

// Средний цвет пустого места панели: по нему в журнале видно, что эффект сработал
func barColor(h uintptr) string {
	r := winRect(h)
	dc := u("GetDC", 0)
	defer u("ReleaseDC", 0, dc)
	var s [3]int
	for i := int32(0); i < 16; i++ {
		c := call(gdi32, "GetPixel", dc, uintptr(r.L+(r.R-r.L)/8+i*9), uintptr((r.T+r.B)/2))
		s[0] += int(c & 255)
		s[1] += int(c >> 8 & 255)
		s[2] += int(c >> 16 & 255)
	}
	return fmt.Sprintf("#%02x%02x%02x", s[0]/16, s[1]/16, s[2]/16)
}
func dropUnder(h uintptr) {
	if x := unders[h]; x != nil {
		if x.wnd != 0 {
			w := x.wnd
			onUI(func() { u("DestroyWindow", w) })
		}
		delete(unders, h)
	}
}

// Вызывается под applyMu
func applyGlass(c Conf) {
	m := c.Look.Taskbar
	if m == "" {
		m = "normal"
	}
	key := fmt.Sprint(c.Look)
	changed := key != glassKey
	glassKey = key
	idle := m == "normal" && c.Look.Shape != "float"
	if !idle || changed || !glassInit {
		live := map[uintptr]bool{}
		for _, h := range bars() {
			live[h] = true
			before := ""
			if changed {
				before = barColor(h)
			}
			alpha := 255
			if m != "normal" {
				alpha = 255 * (100 - min(85, max(5, c.Look.Glass))) / 100
			}
			ok := setAlpha(h, alpha)
			r := winRect(h)
			x := unders[h]
			if x == nil {
				x = &under{}
				unders[h] = x
			}
			if x.r != r || x.form != c.Look.Shape || !glassInit {
				setForm(h, r, c.Look.Shape)
			}
			if m == "blur" || m == "acrylic" || m == "color" {
				if x.wnd == 0 {
					onUI(func() {
						x.wnd = u("CreateWindowExW", 0x08000088, ws("DesklyWnd"), ws("DesklyGlass"), 0x80000000, uintptr(r.L), uintptr(r.T), uintptr(r.R-r.L), uintptr(r.B-r.T), 0, 0, 0, 0)
					})
					x.key, x.form = "", "?"
				}
				if x.key != key {
					state, col := uint32(3), uint32(0)
					switch m {
					case "acrylic":
						state, col = 4, 0x59000000|hexRGB(c.Look.Tint)
					case "color":
						state, col = 2, uint32(min(100, max(1, c.Look.Opacity))*255/100)<<24|hexRGB(c.Look.Tint)
					}
					accent(x.wnd, state, col)
					x.key = key
				}
				if x.r != r || x.form != c.Look.Shape {
					setForm(x.wnd, r, c.Look.Shape)
				}
				u("SetWindowPos", x.wnd, h, uintptr(r.L), uintptr(r.T), uintptr(r.R-r.L), uintptr(r.B-r.T), 0x0210|0x0040)
			} else if x.wnd != 0 {
				w := x.wnd
				x.wnd = 0
				onUI(func() { u("DestroyWindow", w) })
			}
			x.r, x.form = r, c.Look.Shape
			if changed {
				go func(h uintptr) {
					time.Sleep(700 * time.Millisecond)
					log.Printf("панель задач: вид=%s форма=%s прозрачность=%d принято=%v цвет %s -> %s", m, c.Look.Shape, alpha, ok, before, barColor(h))
				}(h)
			}
		}
		for h := range unders {
			if !live[h] || idle {
				dropUnder(h)
			}
		}
		glassInit = true
	}
	if c.Look.Explorer {
		a := 255 * (100 - min(60, max(5, c.Look.ExGlass))) / 100
		now := map[uintptr]bool{}
		for _, h := range windows() {
			if className(h) == "CabinetWClass" {
				now[h] = true
				if !exGlass[h] || changed {
					setAlpha(h, a)
				}
			}
		}
		exGlass = now
	} else if len(exGlass) > 0 {
		for h := range exGlass {
			setAlpha(h, 255)
		}
		exGlass = map[uintptr]bool{}
	}
}
