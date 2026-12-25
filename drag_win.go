//go:build windows

package main

// Перетаскивание: файл, текст или картинка над доком и в правом нижнем углу экрана.
// Сами ничего не принимаем и файлы не трогаем: только переключаем окна.

import (
	"log"
	"sync"
	"time"
	"unsafe"
)

type dropTarget struct {
	vt     *[7]uintptr
	corner bool
}

var (
	dropVt     [7]uintptr
	dropDock   = &dropTarget{}
	dropCorner = &dropTarget{corner: true}
	overDock   bool // что-то тащат над доком
	overCorner time.Time
	cornerWnd  uintptr
	cornerNow  int // текущий размер уголка, 0 — спрятан
	cornerTop  time.Time
	cornerDown bool
	cornerDone bool
	dragKey    string
	dragFrom   time.Time
	dragDone   bool

	peekMu    sync.Mutex
	iconsPeek time.Time // до какого времени показывать спрятанные значки
)

const (
	cornerSize  = 26 // пока что-то тащат
	cornerClick = 12 // обычный клик: маленький, чтобы не мешать окнам
)

func dropState(this uintptr, in bool) {
	if this == uintptr(unsafe.Pointer(dropCorner)) {
		if in && overCorner.IsZero() {
			overCorner = time.Now()
		} else if !in {
			overCorner = time.Time{}
		}
		return
	}
	overDock = in
}
func noEffect(p uintptr) uintptr {
	if p != 0 {
		*(*uint32)(unsafe.Pointer(p)) = 0
	}
	return 0
}
func initDrop(cb func(any) uintptr) {
	dropVt = [7]uintptr{
		cb(func(this, iid, out uintptr) uintptr {
			g := *(*guid)(unsafe.Pointer(iid))
			o := (*uintptr)(unsafe.Pointer(out))
			if g.B == 0 && g.C == 0 && g.D == clsLink.D && (g.A == 0 || g.A == 0x122) {
				*o = this
				return 0
			}
			*o = 0
			return 0x80004002
		}),
		cb(func(this uintptr) uintptr { return 1 }),
		cb(func(this uintptr) uintptr { return 1 }),
		cb(func(this, data, keys, pt, eff uintptr) uintptr { dropState(this, true); return noEffect(eff) }),
		cb(func(this, keys, pt, eff uintptr) uintptr { dropState(this, true); return noEffect(eff) }),
		cb(func(this uintptr) uintptr { dropState(this, false); return 0 }),
		cb(func(this, data, keys, pt, eff uintptr) uintptr { dropState(this, false); return noEffect(eff) }),
	}
	dropDock.vt, dropCorner.vt = &dropVt, &dropVt
	cornerWnd = u("CreateWindowExW", 0x08080088, ws("DesklyDockWnd"), ws("DesklyCorner"), 0x80000000, 0, 0, cornerSize, cornerSize, 0, 0, 0, 0)
	u("SetLayeredWindowAttributes", cornerWnd, 0, 1, 2) // почти невидимое, но мышь его чувствует
	a := call(ole32, "RegisterDragDrop", dockWnd, uintptr(unsafe.Pointer(dropDock)))
	b := call(ole32, "RegisterDragDrop", cornerWnd, uintptr(unsafe.Pointer(dropCorner)))
	log.Printf("перетаскивание: док=%x угол=%x", a, b)
}

// Уголок лежит поверх окон; в полноэкранных играх и видео его нет
func cornerTick(c Conf, m Mon) bool {
	held := u("GetAsyncKeyState", 1)&0x8000 != 0
	dockMu.Lock()
	full := dockFull
	dockMu.Unlock()
	want := 0
	if c.Look.Corner && !full && m.W > 0 {
		want = cornerClick
		if held {
			want = cornerSize
		}
	}
	if want != cornerNow || (want > 0 && time.Since(cornerTop) > time.Second) {
		cornerNow, cornerTop = want, time.Now()
		if want > 0 {
			u("SetWindowPos", cornerWnd, neg(-1), uintptr(m.X+m.ox+m.W-want), uintptr(m.Y+m.oy+m.H-want), uintptr(want), uintptr(want), 0x0010|0x0040)
		} else {
			u("ShowWindow", cornerWnd, 0)
		}
	}
	if !held {
		overCorner, cornerDone = time.Time{}, false
		overDock, dragKey, dragDone = false, "", false
		return false
	}
	if !overCorner.IsZero() && !cornerDone && time.Since(overCorner) > 180*time.Millisecond {
		cornerDone = true
		go showDesktop()
	}
	return true
}
func showDesktop() {
	open := false
	for _, h := range windows() {
		if appWindow(h) && u("IsIconic", h) == 0 {
			open = true
		}
	}
	log.Printf("угол: переход на рабочий стол, были открытые окна=%v", open)
	if app.getConf().Look.HideIcons { // иначе бросать файл будет некуда
		peekMu.Lock()
		iconsPeek = time.Now().Add(4 * time.Second)
		peekMu.Unlock()
		platApply(app.getConf())
	}
	if open {
		keyCombo(0x5B, 'D')
	}
}

// Пока показ значков не кончился, продлеваем его, если кнопка мыши ещё зажата
func iconsPeeking() bool {
	peekMu.Lock()
	defer peekMu.Unlock()
	if iconsPeek.IsZero() {
		return false
	}
	if u("GetAsyncKeyState", 1)&0x8000 != 0 {
		iconsPeek = time.Now().Add(4 * time.Second)
	}
	if time.Now().After(iconsPeek) {
		iconsPeek = time.Time{}
		return false
	}
	return true
}

// Держим файл над открытой программой: её окно выходит вперёд
func dragHover(key string) {
	if key != dragKey {
		dragKey, dragFrom, dragDone = key, time.Now(), false
		return
	}
	if key == "" || dragDone || time.Since(dragFrom) < 380*time.Millisecond {
		return
	}
	dragDone = true
	dockMu.Lock()
	w := append([]uintptr{}, dockWins[key]...)
	dockMu.Unlock()
	if len(w) == 0 {
		return
	}
	go raise(w[0])
}
func raise(h uintptr) {
	if h == u("GetForegroundWindow") {
		return
	}
	if u("IsIconic", h) != 0 {
		u("ShowWindowAsync", h, 9)
		time.Sleep(120 * time.Millisecond)
	}
	// во время перетаскивания Windows не даёт менять активное окно, но поднять его наверх можно
	if u("GetWindowLongPtrW", h, neg(-20))&8 == 0 {
		u("SetWindowPos", h, neg(-1), 0, 0, 0, 0, 0x4013)
		u("SetWindowPos", h, neg(-2), 0, 0, 0, 0, 0x4013)
	}
	r := u("SetForegroundWindow", h)
	log.Printf("док: окно поднято при перетаскивании, активно=%v", r != 0)
}

// Клик в угол: первый раз на рабочий стол, второй — обратно к окнам
func cornerMouse(m uintptr) {
	switch m {
	case 0x0201, 0x0203:
		cornerDown = true
	case 0x0202:
		if cornerDown {
			cornerDown = false
			log.Print("угол: клик")
			go keyCombo(0x5B, 'D')
		}
	}
}
