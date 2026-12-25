//go:build windows

package main

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const listenAddr = "127.0.0.1:0"

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
	procs    = map[string]*syscall.LazyProc{}
	procsMu  sync.Mutex
)

// Аргументы-указатели должны жить в куче до конца вызова
//
//go:uintptrescapes
func call(d *syscall.LazyDLL, name string, a ...uintptr) uintptr {
	procsMu.Lock()
	p := procs[name]
	if p == nil {
		p = d.NewProc(name)
		procs[name] = p
	}
	procsMu.Unlock()
	if p.Find() != nil {
		return 0
	}
	r, _, _ := p.Call(a...)
	return r
}

//go:uintptrescapes
func u(name string, a ...uintptr) uintptr { return call(user32, name, a...) }

var wsCache sync.Map // строки держим всегда, чтобы сборщик мусора их не забрал
func ws(s string) uintptr {
	if v, ok := wsCache.Load(s); ok {
		return uintptr(unsafe.Pointer(v.(*uint16)))
	}
	p, _ := syscall.UTF16PtrFromString(s)
	v, _ := wsCache.LoadOrStore(s, p)
	return uintptr(unsafe.Pointer(v.(*uint16)))
}

type rect struct{ L, T, R, B int32 }
type point struct{ X, Y int32 }

func neg(n int) uintptr { return uintptr(n) }
func winRect(h uintptr) (r rect) {
	u("GetWindowRect", h, uintptr(unsafe.Pointer(&r)))
	return
}
func className(h uintptr) string {
	var b [128]uint16
	u("GetClassNameW", h, uintptr(unsafe.Pointer(&b[0])), 128)
	return syscall.UTF16ToString(b[:])
}
func title(h uintptr) string {
	var b [512]uint16
	u("GetWindowTextW", h, uintptr(unsafe.Pointer(&b[0])), 512)
	return syscall.UTF16ToString(b[:])
}

// EnumWindows через один постоянный callback: их число в Go ограничено
var (
	enumMu  sync.Mutex
	enumOut []uintptr
	enumCB  = syscall.NewCallback(func(h, _ uintptr) uintptr { enumOut = append(enumOut, h); return 1 })
)

func windows() []uintptr {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumOut = nil
	u("EnumWindows", enumCB, 0)
	return enumOut
}
func children(p uintptr) []uintptr {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumOut = nil
	u("EnumChildWindows", p, enumCB, 0)
	return enumOut
}
func findChild(p uintptr, class string) uintptr { return u("FindWindowExW", p, 0, ws(class), 0) }

func platKey() string { return randHex(16) }
func platFatal(s string) {
	log.Print(s)
	u("MessageBoxW", 0, ws(s), ws("Deskly"), 0x10)
}
func platFirst() bool {
	p := kernel32.NewProc("CreateMutexW")
	h, _, e := p.Call(0, 0, ws("Local\\DesklyDesktopApp"))
	if e == syscall.Errno(183) {
		call(kernel32, "CloseHandle", h)
		return false
	}
	return true
}

/* ---------- Мониторы ---------- */
type monInfo struct {
	Size      uint32
	Mon, Work rect
	Flags     uint32
}

var monOut []uintptr
var monCB = syscall.NewCallback(func(h, _, _, _ uintptr) uintptr { monOut = append(monOut, h); return 1 })

func origin() (int, int, int, int) {
	g := func(n uintptr) int { return int(int32(u("GetSystemMetrics", n))) }
	return g(76), g(77), g(78), g(79)
}
func monitors() []Mon {
	monOut = nil
	u("EnumDisplayMonitors", 0, 0, monCB, 0)
	ox, oy, _, _ := origin()
	var pr, rest []Mon
	for _, h := range monOut {
		mi := monInfo{Size: 40}
		if u("GetMonitorInfoW", h, uintptr(unsafe.Pointer(&mi))) == 0 {
			continue
		}
		m := Mon{X: int(mi.Mon.L) - ox, Y: int(mi.Mon.T) - oy, W: int(mi.Mon.R - mi.Mon.L), H: int(mi.Mon.B - mi.Mon.T), P: mi.Flags&1 != 0, ox: ox, oy: oy}
		if m.P {
			pr = append(pr, m)
		} else {
			rest = append(rest, m)
		}
	}
	pr = append(pr, rest...)
	for i := range pr {
		pr[i].I = i
	}
	return pr
}
func sameMons(a, b []Mon) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

/* ---------- Браузерный движок (Edge) ---------- */
var (
	job       uintptr
	edgePath  string
	hostWnd   uintptr
	edgeWnd   uintptr
	msgWnd    uintptr
	deskCmd   *exec.Cmd
	panelMu   sync.Mutex
	panelLast time.Time
	uiThread  = make(chan func(), 16)
	quitting  bool
)

func findEdge() string {
	for _, e := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
		for _, p := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
			f := filepath.Join(os.Getenv(e), p)
			if _, err := os.Stat(f); err == nil && os.Getenv(e) != "" {
				return f
			}
		}
	}
	return ""
}

// Все дочерние процессы закрываются вместе с программой, даже если она упала
func makeJob() {
	job = call(kernel32, "CreateJobObjectW", 0, 0)
	var info [144]byte
	*(*uint32)(unsafe.Pointer(&info[16])) = 0x2000 // KILL_ON_JOB_CLOSE
	call(kernel32, "SetInformationJobObject", job, 9, uintptr(unsafe.Pointer(&info[0])), 144)
}
func startEdge(profile string, args ...string) (*exec.Cmd, error) {
	base := []string{"--user-data-dir=" + filepath.Join(app.dir, profile), "--no-first-run", "--no-default-browser-check", "--disable-sync", "--disable-background-mode", "--disable-extensions", "--disable-component-update", "--hide-crash-restore-bubble", "--lang=ru"}
	c := exec.Command(edgePath, append(base, args...)...)
	if err := c.Start(); err != nil {
		return nil, err
	}
	h := call(kernel32, "OpenProcess", 0x0101, 0, uintptr(c.Process.Pid))
	call(kernel32, "AssignProcessToJobObject", job, h)
	call(kernel32, "CloseHandle", h)
	go c.Wait()
	return c, nil
}
func findTitled(prefix string) uintptr {
	for _, h := range windows() {
		if strings.HasPrefix(className(h), "Chrome_WidgetWin") && strings.HasPrefix(title(h), prefix) {
			return h
		}
	}
	return 0
}
func platOpenPanel() {
	go func() {
		panelMu.Lock()
		defer panelMu.Unlock()
		if h := findTitled("Deskly · настройки"); h != 0 {
			if u("IsIconic", h) != 0 {
				u("ShowWindow", h, 9)
			}
			u("SetForegroundWindow", h)
			return
		}
		if time.Since(panelLast) < 4*time.Second {
			return
		}
		panelLast = time.Now()
		if _, err := startEdge("edge-panel", "--app="+app.url("panel.html"), "--window-size=1240,800"); err != nil {
			log.Print("окно настроек: ", err)
		}
	}()
}

/* ---------- Слой за иконками ---------- */
func onUI(f func()) {
	d := make(chan bool)
	uiThread <- func() { f(); close(d) }
	u("PostMessageW", msgWnd, 0x8001, 0, 0)
	<-d
}

func attach() bool {
	prog := u("FindWindowW", ws("Progman"), 0)
	if prog == 0 {
		return false
	}
	var res uintptr
	u("SendMessageTimeoutW", prog, 0x052C, 0xD, 1, 0, 1000, uintptr(unsafe.Pointer(&res)))
	u("SendMessageTimeoutW", prog, 0x052C, 0, 0, 0, 1000, uintptr(unsafe.Pointer(&res)))
	raised := u("GetWindowLongPtrW", prog, neg(-20))&0x00200000 != 0 // Windows 11 24H2 и новее
	parent, after := uintptr(0), uintptr(0)
	if raised {
		parent, after = prog, findChild(prog, "SHELLDLL_DefView")
	} else {
		for _, h := range windows() {
			if findChild(h, "SHELLDLL_DefView") != 0 {
				if w := u("FindWindowExW", 0, h, ws("WorkerW"), 0); w != 0 {
					parent = w
				}
			}
		}
		if parent == 0 {
			parent = prog
			after = findChild(prog, "SHELLDLL_DefView")
		}
	}
	log.Printf("рабочий стол: raised=%v parent=%x class=%s", raised, parent, className(parent))
	_, _, W, H := origin()
	onUI(func() {
		ex := uintptr(0x08000000) // NOACTIVATE
		if raised {
			ex |= 0x80000
		}
		hostWnd = u("CreateWindowExW", ex, ws("DesklyWnd"), ws("DesklyHost"), 0x40000000|0x02000000, 0, 0, uintptr(W), uintptr(H), parent, 0, 0, 0)
		if raised {
			u("SetLayeredWindowAttributes", hostWnd, 0, 255, 2)
		}
	})
	if hostWnd == 0 {
		log.Print("не удалось создать слой")
		return false
	}
	c, err := startEdge("edge-desk", "--app="+app.url("desk.html"), "--window-position=-32000,-32000", "--window-size=1280,720", "--force-device-scale-factor=1", "--autoplay-policy=no-user-gesture-required",
		"--disable-backgrounding-occluded-windows", "--disable-renderer-backgrounding", "--disable-background-timer-throttling", "--disable-features=CalculateNativeWinOcclusion,Translate,msEdgeSidebarV2")
	if err != nil {
		log.Print("движок обоев: ", err)
		return false
	}
	deskCmd = c
	edgeWnd = 0
	for i := 0; i < 200 && edgeWnd == 0; i++ {
		time.Sleep(100 * time.Millisecond)
		edgeWnd = findTitled("DESKLY-DESK")
	}
	if edgeWnd == 0 {
		log.Print("окно движка не появилось за 20 секунд")
		return false
	}
	st := u("GetWindowLongPtrW", edgeWnd, neg(-16))
	u("SetWindowLongPtrW", edgeWnd, neg(-16), st&^uintptr(0x80CF0000)|0x40000000)
	x := u("GetWindowLongPtrW", edgeWnd, neg(-20))
	u("SetWindowLongPtrW", edgeWnd, neg(-20), x&^uintptr(0x40000)|0x08000080)
	u("SetParent", edgeWnd, hostWnd)
	fit()
	u("SetWindowPos", hostWnd, after, 0, 0, uintptr(W), uintptr(H), 0x0010|0x0040)
	if raised {
		if w := findChild(prog, "WorkerW"); w != 0 {
			u("SetWindowPos", w, 1, 0, 0, 0, 0, 0x0013) // системные обои под нашим слоем
		}
	}
	time.Sleep(500 * time.Millisecond)
	fit()
	return true
}

// Прячем рамку окна Edge за край слоя: сама страница должна точно совпасть с экраном
func fit() {
	_, _, W, H := origin()
	u("SetWindowPos", edgeWnd, 0, 0, 0, uintptr(W), uintptr(H+40), 0x0014|0x0040)
	time.Sleep(250 * time.Millisecond)
	for _, c := range children(edgeWnd) {
		if className(c) == "Chrome_RenderWidgetHostHWND" {
			o, r := winRect(edgeWnd), winRect(c)
			l, t := int(r.L-o.L), int(r.T-o.T)
			ew, eh := int(o.R-o.L)-int(r.R-r.L), int(o.B-o.T)-int(r.B-r.T)
			log.Printf("рамка движка: слева %d, сверху %d", l, t)
			if l >= 0 && t >= 0 && l < 200 && t < 200 && ew >= 0 && eh >= 0 && ew < 300 && eh < 300 {
				u("SetWindowPos", edgeWnd, 0, neg(-l), neg(-t), uintptr(W+ew), uintptr(H+eh), 0x0014)
			}
			return
		}
	}
	log.Print("страница движка не найдена, рамка не обрезана")
}
func detach() {
	if deskCmd != nil && deskCmd.Process != nil {
		deskCmd.Process.Kill()
	}
	if h := hostWnd; h != 0 {
		onUI(func() { u("DestroyWindow", h) })
	}
	hostWnd, edgeWnd, deskCmd = 0, 0, nil
}

/* ---------- Панель задач и значки ---------- */
var lastBar = "normal"
var iconsHidden bool

func bars() (o []uintptr) {
	for _, h := range windows() {
		if c := className(h); c == "Shell_TrayWnd" || c == "Shell_SecondaryTrayWnd" {
			o = append(o, h)
		}
	}
	return
}
func applyBar(c Conf) {
	if c.Look.Dock && c.Look.DockHide { // панель спрятана: красить нечего
		c.Look.Taskbar, c.Look.Shape = "normal", "full"
	}
	if isNewBar {
		applyGlass(c)
		return
	}
	m := c.Look.Taskbar
	if m == "normal" || m == "" {
		if lastBar != "normal" {
			for _, h := range bars() {
				accent(h, 0, 0)
				u("SendMessageTimeoutW", h, 0x031E, 1, 0, 2, 500, 0)
			}
		}
		lastBar = "normal"
		return
	}
	n, _ := strconv.ParseUint(strings.TrimPrefix(c.Look.Tint, "#"), 16, 32)
	rgb := uint32(n)
	al := uint32(min(100, max(1, c.Look.Opacity)) * 255 / 100)
	col := al<<24 | (rgb&0xff)<<16 | rgb&0xff00 | rgb>>16&0xff
	state := uint32(2)
	switch m {
	case "clear":
		col = 0
	case "blur":
		state = 3
	case "acrylic":
		state = 4
	}
	for _, h := range bars() {
		accent(h, state, col)
	}
	lastBar = m
}
func accent(h uintptr, state, col uint32) {
	p := [4]uint32{state, 2, col, 0}
	d := struct {
		attr uint32
		data unsafe.Pointer
		size uintptr
	}{19, unsafe.Pointer(&p[0]), 16}
	u("SetWindowCompositionAttribute", h, uintptr(unsafe.Pointer(&d)))
}
func applyIcons(hide bool) {
	if hide == iconsHidden {
		return
	}
	var v uintptr
	for _, h := range windows() {
		if x := findChild(h, "SHELLDLL_DefView"); x != 0 {
			v = findChild(x, "SysListView32")
		}
	}
	if v != 0 {
		if hide {
			u("ShowWindow", v, 0)
		} else {
			u("ShowWindow", v, 5)
		}
		iconsHidden = hide
	}
}

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

var lastAuto = -1

func applyAuto(on bool) {
	n := 0
	if on {
		n = 1
	}
	if n == lastAuto {
		return
	}
	first := lastAuto == -1
	if first {
		call(advapi32, "RegDeleteKeyValueW", 0x80000001, ws(runKey), ws("Dymka")) // автозапуск под старым названием
	}
	lastAuto = n
	if on {
		v, _ := syscall.UTF16FromString(`"` + exePath + `" --quiet`)
		call(advapi32, "RegSetKeyValueW", 0x80000001, ws(runKey), ws("Deskly"), 1, uintptr(unsafe.Pointer(&v[0])), uintptr(len(v)*2))
	} else if !first {
		call(advapi32, "RegDeleteKeyValueW", 0x80000001, ws(runKey), ws("Deskly"))
	}
}

var applyMu sync.Mutex

func platApply(c Conf) {
	applyMu.Lock()
	defer applyMu.Unlock()
	if quitting {
		return
	}
	applyBar(c)
	applyIcons(c.Look.HideIcons && !iconsPeeking())
	applyAuto(c.Settings.Autostart)
}

/* ---------- Музыка: кнопки и название ---------- */
func platMedia(c string) {
	k := map[string]uintptr{"next": 0xB0, "prev": 0xB1, "pp": 0xB3, "mute": 0xAD}[c]
	if k != 0 {
		u("keybd_event", k, 0, 1, 0)
		u("keybd_event", k, 0, 3, 0)
	}
}
func procName(h uintptr) string {
	var pid uint32
	u("GetWindowThreadProcessId", h, uintptr(unsafe.Pointer(&pid)))
	p := call(kernel32, "OpenProcess", 0x1000, 0, uintptr(pid))
	if p == 0 {
		return ""
	}
	defer call(kernel32, "CloseHandle", p)
	var b [512]uint16
	n := uint32(512)
	call(kernel32, "QueryFullProcessImageNameW", p, 0, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n)))
	return strings.ToLower(filepath.Base(syscall.UTF16ToString(b[:])))
}
func nowPlaying() (string, string) {
	bt, ba := "", ""
	for _, h := range windows() {
		if u("IsWindowVisible", h) == 0 {
			continue
		}
		t := title(h)
		if t == "" {
			continue
		}
		for _, s := range []string{" - YouTube Music", " - YouTube", " | SoundCloud", " — Яндекс Музыка"} {
			if i := strings.Index(t, s); i > 0 && bt == "" {
				bt, ba = t[:i], strings.Trim(s, " -|—")
				if strings.HasPrefix(bt, "(") { // счётчик уведомлений
					if j := strings.Index(bt, ") "); j > 0 && j < 6 {
						bt = bt[j+2:]
					}
				}
			}
		}
		if i := strings.Index(t, " - "); i > 0 {
			switch procName(h) {
			case "spotify.exe", "aimp.exe", "deezer.exe":
				return t[i+3:], t[:i]
			}
		}
	}
	return bt, ba
}

/* ---------- Фоновые наблюдатели ---------- */
func watchMouse() {
	var lp point
	lb := false
	n := 0
	for {
		time.Sleep(16 * time.Millisecond)
		var p point
		if u("GetCursorPos", uintptr(unsafe.Pointer(&p))) == 0 {
			continue
		}
		b := u("GetAsyncKeyState", 1)&0x8000 != 0
		if p == lp && b == lb {
			continue
		}
		n++
		if b == lb && n%2 == 0 {
			continue
		}
		w := u("WindowFromPoint", uintptr(uint64(uint32(p.X))|uint64(uint32(p.Y))<<32))
		c := className(u("GetAncestor", w, 2))
		on := c == "Progman" || c == "WorkerW"
		ox, oy, _, _ := origin()
		ev := map[string]any{"t": "m", "x": int(p.X) - ox, "y": int(p.Y) - oy}
		if b != lb {
			ev["t"] = "u"
			if b {
				ev["t"] = "d"
			}
		}
		if on || (b != lb && !b) {
			app.emit("mouse", ev)
		}
		lp, lb = p, b
	}
}
func watchSystem() {
	var pi, pt uint64
	for i := 0; ; i++ {
		time.Sleep(400 * time.Millisecond)
		c := app.getConf()
		applyMu.Lock()
		if !quitting {
			applyBar(c) // Windows сама сбрасывает вид панели
			applyIcons(c.Look.HideIcons && !iconsPeeking())
		}
		applyMu.Unlock()
		l := map[string]any{}
		ps := map[string]bool{}
		if c.Settings.PauseFull {
			fg := u("GetForegroundWindow")
			if cn := className(fg); fg != 0 && cn != "Progman" && cn != "WorkerW" && cn != "Shell_TrayWnd" {
				r := winRect(fg)
				app.mu.Lock()
				for _, m := range app.mons {
					x, y := int32(m.X+m.ox), int32(m.Y+m.oy)
					if r.L <= x && r.T <= y && r.R >= x+int32(m.W) && r.B >= y+int32(m.H) {
						ps[strconv.Itoa(m.I)] = true
					}
				}
				app.mu.Unlock()
			}
		}
		l["paused"] = ps
		if i%4 == 0 {
			t, a := nowPlaying()
			l["title"], l["artist"] = t, a
			var id, k, us uint64
			call(kernel32, "GetSystemTimes", uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&k)), uintptr(unsafe.Pointer(&us)))
			if d := k + us - pt; pt != 0 && d > 0 {
				l["cpu"] = int(100 - min(100, (id-pi)*100/d))
			}
			pi, pt = id, k+us
			var ms [64]byte
			*(*uint32)(unsafe.Pointer(&ms[0])) = 64
			call(kernel32, "GlobalMemoryStatusEx", uintptr(unsafe.Pointer(&ms[0])))
			l["ram"] = int(*(*uint32)(unsafe.Pointer(&ms[4])))
		}
		app.setLive(l)
	}
}

/* ---------- Главное окно сообщений и трей ---------- */
type wndClass struct {
	Size, Style               uint32
	Proc                      uintptr
	ClsExtra, WndExtra        int32
	Inst, Icon, Cursor, Brush uintptr
	Menu, Name                uintptr
	IconSm                    uintptr
}
type notifyIcon struct {
	Size       uint32
	Wnd        uintptr
	ID, Flags  uint32
	Msg        uint32
	Icon       uintptr
	Tip        [128]uint16
	State, Msk uint32
	Info       [256]uint16
	Ver        uint32
	InfoTitle  [64]uint16
	InfoFlags  uint32
	Guid       [16]byte
	Balloon    uintptr
}

var tray notifyIcon
var trayMsg uintptr

func addTray() { call(shell32, "Shell_NotifyIconW", 0, uintptr(unsafe.Pointer(&tray))) }
func trayMenu() {
	m := u("CreatePopupMenu")
	c := app.getConf()
	add := func(id uintptr, s string, on bool) {
		f := uintptr(0)
		if on {
			f = 8
		}
		u("AppendMenuW", m, f, id, ws(s))
	}
	add(1, "Открыть настройки", false)
	u("AppendMenuW", m, 0x800, 0, 0)
	add(2, "Игровой режим", c.Modes["game"])
	add(3, "Режим стримера", c.Modes["streamer"])
	add(4, "Музыкальный режим", c.Modes["music"])
	u("AppendMenuW", m, 0x800, 0, 0)
	add(9, "Выход", false)
	var p point
	u("GetCursorPos", uintptr(unsafe.Pointer(&p)))
	u("SetForegroundWindow", msgWnd)
	r := u("TrackPopupMenu", m, 0x100, uintptr(p.X), uintptr(p.Y), 0, msgWnd, 0)
	u("DestroyMenu", m)
	menuCmd(r)
}
func menuCmd(r uintptr) {
	switch r {
	case 1:
		platOpenPanel()
	case 2:
		go app.toggleMode("game")
	case 3:
		go app.toggleMode("streamer")
	case 4:
		go app.toggleMode("music")
	case 9:
		go platQuit()
	}
}
func wndProc(h, m, w, l uintptr) uintptr {
	if h == msgWnd && msgWnd != 0 {
		switch m {
		case 0x8001:
			for {
				select {
				case f := <-uiThread:
					f()
					continue
				default:
				}
				return 0
			}
		case 0x8002:
			if l&0xffff == 0x0202 {
				platOpenPanel()
			} else if l&0xffff == 0x0205 {
				trayMenu()
			}
			return 0
		case 0x0312:
			menuCmd(w)
			return 0
		case 0x0011:
			return 1
		case trayMsg:
			addTray()
			barRedo = true
			return 0
		}
	}
	return u("DefWindowProcW", h, m, w, l)
}
func platQuit() {
	applyMu.Lock()
	quitting = true
	select {
	case <-dockDone:
	case <-time.After(3 * time.Second):
	}
	app.mu.Lock()
	c := app.conf
	app.mu.Unlock()
	c.Look.Taskbar, c.Look.Shape, c.Look.Explorer = "normal", "full", false
	c.Look.Start = false
	startGlass(c)
	applyBar(c)
	applyIcons(false)
	applyMu.Unlock()
	detach()
	call(shell32, "Shell_NotifyIconW", 2, uintptr(unsafe.Pointer(&tray)))
	u("SystemParametersInfoW", 0x0014, 0, 0, 0) // вернуть обычные обои на экран
	u("PostMessageW", msgWnd, 0x0012, 0, 0)
}
func platRun() {
	runtime.LockOSThread()
	u("SetProcessDpiAwarenessContext", neg(-4))
	if edgePath = findEdge(); edgePath == "" {
		platFatal("Нужен Microsoft Edge или Google Chrome: на нём рисуются обои и окно настроек.")
		return
	}
	log.Print("движок: ", edgePath)
	makeJob()
	inst := call(kernel32, "GetModuleHandleW", 0)
	wc := wndClass{Proc: syscall.NewCallback(wndProc), Inst: inst, Name: ws("DesklyWnd")}
	wc.Size = uint32(unsafe.Sizeof(wc))
	u("RegisterClassExW", uintptr(unsafe.Pointer(&wc)))
	msgWnd = u("CreateWindowExW", 0, ws("DesklyWnd"), ws("DesklyMain"), 0, 0, 0, 0, 0, 0, 0, inst, 0)
	trayMsg = u("RegisterWindowMessageW", ws("TaskbarCreated"))
	ic, _ := webFS.ReadFile("web/icon.png")
	tray = notifyIcon{Wnd: msgWnd, ID: 1, Flags: 7, Msg: 0x8002}
	tray.Size = uint32(unsafe.Sizeof(tray))
	if len(ic) > 0 {
		tray.Icon = u("CreateIconFromResourceEx", uintptr(unsafe.Pointer(&ic[0])), uintptr(len(ic)), 1, 0x30000, 32, 32, 0)
	}
	t, _ := syscall.UTF16FromString("Deskly")
	copy(tray.Tip[:], t)
	addTray()
	for id, k := range map[uintptr]uintptr{1: 'D', 2: 'G', 3: 'S', 4: 'M'} { // Ctrl+Alt+...
		if u("RegisterHotKey", msgWnd, id, 0x4003, k) == 0 {
			log.Printf("клавиши Ctrl+Alt+%c заняты другой программой", rune(k))
		}
	}
	app.setMons(monitors())
	go func() {
		if len(os.Args) < 2 || os.Args[1] != "--quiet" {
			platOpenPanel()
		}
		platApply(app.getConf())
		startGuard()
		go dockLoop()
		go dockWatch()
		go audioLoop()
		go watchMouse()
		go watchSystem()
		fails := 0
		for !quitting {
			ok := attach()
			if ok {
				fails = 0
				start := time.Now()
				for !quitting && u("IsWindow", hostWnd) != 0 && u("IsWindow", edgeWnd) != 0 {
					time.Sleep(2 * time.Second)
					if m := monitors(); !sameMons(m, app.mons) && len(m) > 0 {
						app.setMons(m)
						_, _, W, H := origin()
						u("SetWindowPos", hostWnd, 0, 0, 0, uintptr(W), uintptr(H), 0x0014)
						fit()
					}
				}
				if !quitting {
					log.Print("слой обоев пропал, поднимаю заново")
					iconsHidden = false
					if time.Since(start) < 20*time.Second {
						fails++
					}
				}
			} else {
				fails++
			}
			if quitting {
				return
			}
			detach()
			if fails >= 4 {
				log.Print("слой обоев не запускается, больше не пробую")
				app.setLive(map[string]any{"error": "Не получилось встроить обои в рабочий стол. Подробности в data\\log.txt"})
				return
			}
			time.Sleep(time.Duration(2+fails*3) * time.Second)
			platApply(app.getConf())
		}
	}()
	var msg [64]byte
	for int32(u("GetMessageW", uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0)) > 0 {
		u("TranslateMessage", uintptr(unsafe.Pointer(&msg[0])))
		u("DispatchMessageW", uintptr(unsafe.Pointer(&msg[0])))
	}
}
