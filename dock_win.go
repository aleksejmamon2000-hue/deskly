//go:build windows

package main

import (
	"encoding/json"
	"io/fs"
	"log"
	"math"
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

const deskTitle = "Deskly · настройки"

var (
	dwmapi    = syscall.NewLazyDLL("dwmapi.dll")
	iidStore  = guid{0x886D8EEB, 0x8CF2, 0x4446, [8]byte{0x8D, 0x02, 0xCD, 0xBA, 0x1D, 0xBD, 0xCF, 0x99}}
	clsLink   = guid{0x00021401, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidLink   = guid{0x000214F9, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidFile   = guid{0x0000010B, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	pkeyAUMID = struct {
		G guid
		N uint32
	}{guid{0x9F4C2855, 0x9F79, 0x4B39, [8]byte{0xA8, 0xD0, 0xE1, 0xD4, 0x2D, 0xE1, 0xD5, 0xF3}}, 5}

	dockMu    sync.Mutex
	dockItems []dockItem
	dockWins  = map[string][]uintptr{} // ключ -> окна
	dockOpen  = map[string]string{}    // ключ -> что запускать
	dockIDs   = map[string]string{}    // ключ -> id закрепления
	dockFrom  = map[string]time.Time{} // ключ -> когда запустили
	dockWnd   uintptr
	dockG     dockGeo
	dockLastF uintptr
	barHidden bool
)

/* ---------- Ярлыки и окна ---------- */
type linkInfo struct{ target, args, model string }

var links = map[string]linkInfo{}

func readLink(p string) linkInfo {
	if v, ok := links[p]; ok {
		return v
	}
	var v linkInfo
	P := func(p *unsafe.Pointer) uintptr { comKeep2 = p; return uintptr(unsafe.Pointer(p)) }
	var l, f, st unsafe.Pointer
	if !failed(call(ole32, "CoCreateInstance", uintptr(unsafe.Pointer(&clsLink)), 0, 1, uintptr(unsafe.Pointer(&iidLink)), P(&l))) && l != nil {
		if !failed(com(l, 0, uintptr(unsafe.Pointer(&iidFile)), P(&f))) && f != nil {
			if !failed(com(f, 5, ws(p), 0)) {
				var b [600]uint16
				com(l, 3, uintptr(unsafe.Pointer(&b[0])), 600, 0, 0)
				v.target = strings.ToLower(syscall.UTF16ToString(b[:]))
				var a [1024]uint16
				com(l, 10, uintptr(unsafe.Pointer(&a[0])), 1024)
				v.args = syscall.UTF16ToString(a[:])
				if !failed(com(l, 0, uintptr(unsafe.Pointer(&iidStore)), P(&st))) && st != nil {
					v.model = storeModel(st)
					release(st)
				}
			}
			release(f)
		}
		release(l)
	}
	links[p] = v
	return v
}
func linkTarget(p string) string { return readLink(p).target }

var comKeep2 *unsafe.Pointer

func procPath(h uintptr) string {
	var pid uint32
	u("GetWindowThreadProcessId", h, uintptr(unsafe.Pointer(&pid)))
	p := call(kernel32, "OpenProcess", 0x1000, 0, uintptr(pid))
	if p == 0 {
		return ""
	}
	defer call(kernel32, "CloseHandle", p)
	var b [600]uint16
	n := uint32(600)
	call(kernel32, "QueryFullProcessImageNameW", p, 0, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n)))
	return syscall.UTF16ToString(b[:])
}
func storeModel(s unsafe.Pointer) string {
	var v struct {
		vt uint16
		_  [3]uint16
		p  unsafe.Pointer
		_  uintptr
	}
	if failed(com(s, 5, uintptr(unsafe.Pointer(&pkeyAUMID)), uintptr(unsafe.Pointer(&v)))) {
		return ""
	}
	defer call(ole32, "PropVariantClear", uintptr(unsafe.Pointer(&v)))
	if v.vt == 31 && v.p != nil {
		return syscall.UTF16ToString(unsafe.Slice((*uint16)(v.p), strLen(v.p)))
	}
	return ""
}

var models = map[uintptr]string{}

func appModel(h uintptr) string {
	if m := models[h]; m != "" {
		return m
	}
	if len(models) > 200 {
		models = map[uintptr]string{}
	}
	var s unsafe.Pointer
	comKeep2 = &s
	if failed(call(shell32, "SHGetPropertyStoreForWindow", h, uintptr(unsafe.Pointer(&iidStore)), uintptr(unsafe.Pointer(&s)))) || s == nil {
		return ""
	}
	defer release(s)
	m := storeModel(s)
	if m != "" {
		models[h] = m
		log.Printf("док: окно %s, метка %s", filepath.Base(procPath(h)), m)
	}
	return m
}

func appWindow(h uintptr) bool {
	if u("IsWindowVisible", h) == 0 {
		return false
	}
	ex := u("GetWindowLongPtrW", h, neg(-20))
	if ex&0x80 != 0 || ex&0x08000000 != 0 || (u("GetWindow", h, 4) != 0 && ex&0x40000 == 0) {
		return false
	}
	var c uint32
	call(dwmapi, "DwmGetWindowAttribute", h, 14, uintptr(unsafe.Pointer(&c)), 4)
	if c != 0 || title(h) == "" {
		return false
	}
	switch className(h) {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd":
		return false
	}
	return true
}

/* ---------- Значки и надписи ---------- */
var dockIcons = map[string][]*pix{}

func dockIcon(path string) []*pix {
	path, _, _ = strings.Cut(path, "\t")
	if v, ok := dockIcons[path]; ok {
		return v
	}
	var m []*pix
	if px := shellPix(path, 128); px != nil {
		m = mips(&pix{128, 128, px})
	}
	dockIcons[path] = m
	return m
}

var texts = map[string]*pix{}

func gdiText(s string, px int, bold bool, font string) *pix {
	k := s + "\x00" + strconv.Itoa(px) + font + strconv.FormatBool(bold)
	if t := texts[k]; t != nil {
		return t
	}
	if len(texts) > 300 {
		texts = map[string]*pix{}
	}
	dc := call(gdi32, "CreateCompatibleDC", 0)
	wt := uintptr(400)
	if bold {
		wt = 600
	}
	f := call(gdi32, "CreateFontW", neg(-px), 0, 0, 0, wt, 0, 0, 0, 1, 0, 0, 4, 0, ws(font))
	of := call(gdi32, "SelectObject", dc, f)
	str, _ := syscall.UTF16FromString(s)
	var sz point
	call(gdi32, "GetTextExtentPoint32W", dc, uintptr(unsafe.Pointer(&str[0])), uintptr(len(str)-1), uintptr(unsafe.Pointer(&sz)))
	w, h := max(1, int(sz.X)), max(1, int(sz.Y))
	bm, bits := dib(w, h)
	ob := call(gdi32, "SelectObject", dc, bm)
	call(gdi32, "SetTextColor", dc, 0xFFFFFF)
	call(gdi32, "SetBkColor", dc, 0)
	call(gdi32, "TextOutW", dc, 0, 0, uintptr(unsafe.Pointer(&str[0])), uintptr(len(str)-1))
	call(gdi32, "GdiFlush")
	o := newPix(w, h)
	if bits != nil {
		src := unsafe.Slice((*byte)(bits), w*h*4)
		for i := 0; i < w*h; i++ {
			a := src[i*4+1]
			o.p[i*4], o.p[i*4+1], o.p[i*4+2], o.p[i*4+3] = a, a, a, a
		}
	}
	call(gdi32, "SelectObject", dc, ob)
	call(gdi32, "SelectObject", dc, of)
	call(gdi32, "DeleteObject", bm)
	call(gdi32, "DeleteObject", f)
	call(gdi32, "DeleteDC", dc)
	texts[k] = o
	return o
}
func dib(w, h int) (uintptr, unsafe.Pointer) {
	var b [48]byte
	*(*int32)(unsafe.Pointer(&b[0])) = 40
	*(*int32)(unsafe.Pointer(&b[4])) = int32(w)
	*(*int32)(unsafe.Pointer(&b[8])) = int32(-h)
	*(*uint16)(unsafe.Pointer(&b[12])) = 1
	*(*uint16)(unsafe.Pointer(&b[14])) = 32
	var bits unsafe.Pointer
	comKeep2 = &bits
	bm := call(gdi32, "CreateDIBSection", 0, uintptr(unsafe.Pointer(&b[0])), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	return bm, bits
}

/* ---------- Состав дока ---------- */
type pin struct {
	Id   string `json:"id"`
	Name string `json:"name"`
}

func pinnedPath(id string) string {
	switch {
	case strings.HasPrefix(id, "x:"):
		return id[2:]
	case strings.HasPrefix(id, "a:"):
		return `shell:AppsFolder\` + id[2:]
	}
	if a, ok := appByID(id); ok {
		return a.path
	}
	return ""
}

// Первый запуск дока: берём то, что уже закреплено на панели задач
func seedPins() []pin {
	out := []pin{{"x:" + filepath.Join(os.Getenv("WINDIR"), "explorer.exe"), "Проводник"}}
	d := filepath.Join(os.Getenv("APPDATA"), `Microsoft\Internet Explorer\Quick Launch\User Pinned\TaskBar`)
	filepath.WalkDir(d, func(p string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() && strings.EqualFold(filepath.Ext(p), ".lnk") && len(out) < 14 {
			t := linkTarget(p)
			if t != "" && !strings.HasSuffix(t, "explorer.exe") {
				out = append(out, pin{"x:" + p, strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))})
			}
		}
		return nil
	})
	return out
}
func (a *App) patchLook(f func(m map[string]json.RawMessage)) {
	a.mu.Lock()
	m := map[string]json.RawMessage{}
	json.Unmarshal(a.state["look"], &m)
	a.mu.Unlock()
	f(m)
	b, _ := json.Marshal(m)
	a.patch(map[string]json.RawMessage{"look": b}, "")
}
func savePins(p []pin) {
	b, _ := json.Marshal(p)
	app.patchLook(func(m map[string]json.RawMessage) { m["dockApps"] = b })
}
func refreshDock(c Conf) {
	wins := map[string][]uintptr{}
	name := map[string]string{}
	open := map[string]string{}
	order := []string{}
	for _, h := range windows() {
		if !appWindow(h) {
			continue
		}
		p := procPath(h)
		if p == "" {
			continue
		}
		// у explorer.exe есть и служебные окна, например надпись об активации
		if cl := className(h); strings.HasSuffix(strings.ToLower(p), `\explorer.exe`) && cl != "CabinetWClass" && cl != "ExploreWClass" {
			continue
		}
		k, n, o := strings.ToLower(p), strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)), p
		switch {
		case isBrowser(k) && !strings.HasPrefix(title(h), deskTitle):
			pr := browserProfile("", appModel(h))
			if n = "Google Chrome"; !strings.HasSuffix(k, `\chrome.exe`) {
				n = title(h)[strings.LastIndex(title(h), " - ")+1:]
				n = strings.TrimLeft(n, "- ")
			}
			o = p + "\t" + profileArg(pr)
			k += "|" + pr
		case strings.HasPrefix(title(h), deskTitle):
			k, n, o = "deskly", "Deskly", exePath
		case strings.HasSuffix(k, `\applicationframehost.exe`):
			id := appModel(h)
			if id == "" {
				continue
			}
			k, n, o = "a:"+strings.ToLower(id), title(h), `shell:AppsFolder\`+id
		}
		if wins[k] == nil {
			order = append([]string{k}, order...)
			name[k], open[k] = n, o
		}
		wins[k] = append(wins[k], h)
	}
	items := []dockItem{{key: "start", kind: "start", name: "Пуск"}}
	ids := map[string]string{}
	used := map[string]bool{}
	for _, p := range c.Look.DockApps {
		path := pinnedPath(p.Id)
		if path == "" {
			continue
		}
		k := strings.ToLower(path)
		if strings.HasPrefix(p.Id, "a:") {
			k = strings.ToLower(p.Id)
		} else if e, a, ok := strings.Cut(path, "\t"); ok {
			k = strings.ToLower(e) + "|" + browserProfile(a, "")
		} else if isBrowser(k) {
			k += "|default"
		} else if strings.HasSuffix(k, ".lnk") {
			l := readLink(path)
			if t := l.target; t != "" {
				if isBrowser(t) {
					t += "|" + browserProfile(l.args, l.model)
				}
				if !used[t] {
					k = t
				}
			}
		}
		if used[k] {
			continue
		}
		used[k] = true
		ids[k], open[k] = p.Id, path
		items = append(items, dockItem{key: k, kind: "app", name: p.Name, icon: dockIcon(path), run: wins[k] != nil})
	}
	first := true
	for _, k := range order {
		if used[k] {
			continue
		}
		if first && len(items) > 1 {
			items = append(items, dockItem{key: "sep1", kind: "sep"})
		}
		first = false
		items = append(items, dockItem{key: k, kind: "app", name: name[k], icon: dockIcon(open[k]), run: true})
	}
	items = append(items, dockItem{key: "sep2", kind: "sep"}, dockItem{key: "bin", kind: "bin", name: "Корзина", icon: dockIcon("shell:RecycleBinFolder")})
	if c.Look.DockHide {
		items = append(items, dockItem{key: "status", kind: "status", wide: 1.7})
	}
	open["bin"] = "shell:RecycleBinFolder"
	dockMu.Lock()
	dockItems, dockWins, dockOpen, dockIDs = items, wins, open, ids
	dockMu.Unlock()
}

/* ---------- Нажатия ---------- */
func dockHit(x float64) (dockItem, bool) {
	dockMu.Lock()
	defer dockMu.Unlock()
	for i := range dockG.x {
		if i < len(dockItems) && x >= dockG.x[i] && x < dockG.x[i]+dockG.w[i] {
			return dockItems[i], true
		}
	}
	return dockItem{}, false
}
func shellOpen(p string) {
	go func() {
		runtime.LockOSThread()
		call(ole32, "CoInitializeEx", 0, 2)
		file, args, _ := strings.Cut(p, "\t")
		if strings.HasPrefix(file, "shell:") { // корзину и приложения из магазина открывает сам Проводник
			file, args = filepath.Join(os.Getenv("WINDIR"), "explorer.exe"), file
		}
		a := uintptr(0)
		if args != "" {
			a = ws(args)
		}
		if r := call(shell32, "ShellExecuteW", 0, 0, ws(file), a, 0, 1); r <= 32 {
			log.Printf("не открылось (%d): %s", r, p)
		}
		time.Sleep(5 * time.Second) // поток нельзя закрывать, пока Windows запускает программу
	}()
}
func keyCombo(k ...uintptr) {
	for _, x := range k {
		u("keybd_event", x, 0, 0, 0)
	}
	for i := len(k) - 1; i >= 0; i-- {
		u("keybd_event", k[i], 0, 2, 0)
	}
}
func dockClick(x float64) {
	it, ok := dockHit(x)
	if !ok {
		return
	}
	dockMu.Lock()
	w, o := append([]uintptr{}, dockWins[it.key]...), dockOpen[it.key]
	fg := u("GetForegroundWindow")
	if fg == dockWnd || fg == 0 {
		fg = dockLastF
	}
	dockMu.Unlock()
	switch it.kind {
	case "sep":
		return
	case "start":
		keyCombo(0x5B)
		return
	case "status":
		keyCombo(0x5B, 'A') // быстрые настройки: сеть, звук, батарея
		return
	}
	if len(w) == 0 {
		dockMu.Lock()
		dockFrom[it.key] = time.Now()
		dockMu.Unlock()
		shellOpen(o)
		return
	}
	at := -1
	for i, h := range w {
		if h == fg {
			at = i
		}
	}
	if at >= 0 && u("IsIconic", fg) != 0 { // свёрнутое окно бывает «активным»: его надо развернуть
		at = -1
	}
	if at >= 0 && len(w) == 1 {
		u("PostMessageW", w[0], 0x0112, 0xF020, 0)
		return
	}
	h := w[0]
	if at >= 0 {
		h = w[len(w)-1] // по кругу между окнами одной программы
	}
	if u("IsIconic", h) != 0 {
		u("ShowWindowAsync", h, 9)
	}
	go u("SetForegroundWindow", h) // чужое окно может думать долго, док ждать не должен
}
func dockMenu(x float64) {
	it, ok := dockHit(x)
	c := app.getConf()
	m := u("CreatePopupMenu")
	add := func(id uintptr, s string) { u("AppendMenuW", m, 0, id, ws(s)) }
	dockMu.Lock()
	w, o, id := append([]uintptr{}, dockWins[it.key]...), dockOpen[it.key], dockIDs[it.key]
	dockMu.Unlock()
	if ok && it.kind == "app" {
		add(1, "Открыть новое окно")
		if id != "" {
			add(2, "Убрать из дока")
		} else {
			add(3, "Оставить в доке")
		}
		if len(w) > 0 {
			add(4, "Закрыть")
		}
		u("AppendMenuW", m, 0x800, 0, 0)
	}
	if c.Look.DockHide {
		add(5, "Показать панель Windows")
	} else {
		add(5, "Спрятать панель Windows")
	}
	add(6, "Настроить док")
	var p point
	u("GetCursorPos", uintptr(unsafe.Pointer(&p)))
	u("SetForegroundWindow", dockWnd)
	r := u("TrackPopupMenu", m, 0x100|0x20, uintptr(p.X), uintptr(p.Y), 0, dockWnd, 0)
	u("DestroyMenu", m)
	switch r {
	case 1:
		if it.key == "deskly" {
			platOpenPanel()
		} else {
			shellOpen(o)
		}
	case 2, 3:
		pins := []pin{}
		for _, q := range c.Look.DockApps {
			if q.Id != id {
				pins = append(pins, q)
			}
		}
		if r == 3 {
			n := "x:" + o
			if strings.HasPrefix(it.key, "a:") {
				n = "a:" + strings.TrimPrefix(o, `shell:AppsFolder\`)
			}
			pins = append(pins, pin{n, it.name})
		}
		go savePins(pins)
	case 4:
		for _, h := range w {
			u("PostMessageW", h, 0x0010, 0, 0)
		}
	case 5:
		go app.patchLook(func(m map[string]json.RawMessage) { m["dockHide"] = []byte(strconv.FormatBool(!c.Look.DockHide)) })
	case 6:
		app.mu.Lock()
		app.pending = []byte(`{"page":"look"}`)
		app.emitL("goto", app.pending)
		app.mu.Unlock()
		platOpenPanel()
	}
}

/* ---------- Место на экране ---------- */
type appBar struct {
	Size uint32
	Wnd  uintptr
	Msg  uint32
	Edge uint32
	R    rect
	L    uintptr
}

var barReg, barRedo bool

func reserve(on bool, m Mon, height int) {
	d := appBar{Wnd: dockWnd, Edge: 3}
	d.Size = uint32(unsafe.Sizeof(d))
	p := uintptr(unsafe.Pointer(&d))
	if !on || height <= 0 {
		if barReg {
			call(shell32, "SHAppBarMessage", 1, uintptr(unsafe.Pointer(&d)))
			barReg = false
		}
		return
	}
	if !barReg {
		call(shell32, "SHAppBarMessage", 0, uintptr(unsafe.Pointer(&d)))
		barReg = true
	}
	d.R = rect{int32(m.X + m.ox), int32(m.Y + m.oy + m.H - height), int32(m.X + m.ox + m.W), int32(m.Y + m.oy + m.H)}
	call(shell32, "SHAppBarMessage", 2, uintptr(unsafe.Pointer(&d)))
	d.R.T = d.R.B - int32(height)
	call(shell32, "SHAppBarMessage", 3, uintptr(unsafe.Pointer(&d)))
	runtime.KeepAlive(p)
}
func hideBar(hide bool) {
	if !hide && !barHidden {
		return
	}
	for _, h := range bars() {
		v := u("IsWindowVisible", h) != 0
		if hide && v {
			u("ShowWindowAsync", h, 0)
		} else if !hide && !v {
			u("ShowWindowAsync", h, 8)
		}
	}
	barHidden = hide
}
func langName(h uintptr) string {
	l := u("GetKeyboardLayout", u("GetWindowThreadProcessId", h, 0)) & 0x3ff
	if n := map[uintptr]string{0x09: "ENG", 0x19: "РУС", 0x22: "УКР", 0x15: "POL", 0x07: "DEU"}[l]; n != "" {
		return n
	}
	return ""
}

/* ---------- Сбор данных: отдельно от рисования ---------- */
var (
	dockShow  bool // под dockMu
	dockFull  bool // полноэкранная программа, под dockMu
	dockTall  int  // сколько места держать под док
	dockReady = make(chan bool)
)

func dockSizes(c Conf, dpi float64) (s, mag, gap float64) {
	s = math.Round(float64(min(96, max(32, c.Look.DockSize))) * dpi / 96)
	mag = float64(min(dockMax, max(0, c.Look.DockMag))) / 100
	return s, mag, dockGap(s, mag)
}
func dockWatch() {
	runtime.LockOSThread()
	call(ole32, "CoInitializeEx", 0, 2)
	<-dockReady
	seeded, resv := false, ""
	for ; !quitting; time.Sleep(400 * time.Millisecond) {
		c := app.getConf()
		app.mu.Lock()
		var m Mon
		if len(app.mons) > 0 {
			m = app.mons[0]
		}
		app.mu.Unlock()
		startGlass(c)
		fg := u("GetForegroundWindow")
		r, cn := winRect(fg), className(fg)
		full := fg != 0 && fg != dockWnd && cn != "Progman" && cn != "WorkerW" && cn != "Windows.UI.Core.CoreWindow" && r.L <= int32(m.X+m.ox) && r.T <= int32(m.Y+m.oy) && r.R >= int32(m.X+m.ox+m.W) && r.B >= int32(m.Y+m.oy+m.H) && u("IsWindowVisible", fg) != 0
		dockMu.Lock()
		dockFull = full
		dockMu.Unlock()
		if !c.Look.Dock || m.W == 0 {
			dockMu.Lock()
			dockShow = false
			dockMu.Unlock()
			if resv != "" {
				reserve(false, m, 0)
				resv = ""
			}
			hideBar(false)
			continue
		}
		if c.Look.DockApps == nil && !seeded {
			seeded = true
			savePins(seedPins())
			continue
		}
		t0 := time.Now()
		refreshDock(c)
		if d := time.Since(t0); d > 700*time.Millisecond {
			log.Printf("док: список программ собирался %d мс", d.Milliseconds())
		}
		hideBar(c.Look.DockHide)
		dockMu.Lock()
		if fg != msgWnd && fg != dockWnd && fg != 0 {
			dockLastF = fg
		}
		dockShow = !full
		tall := dockTall
		dockMu.Unlock()
		th := 0
		for _, h := range bars() {
			if className(h) == "Shell_TrayWnd" {
				q := winRect(h)
				th = int(q.B - q.T)
			}
		}
		if barRedo { // Проводник перезапустился
			barRedo, barReg, resv = false, false, ""
		}
		if k := strconv.Itoa(tall-th) + " " + strconv.Itoa(m.W) + " " + strconv.Itoa(m.H); tall > 0 && k != resv {
			resv = k
			reserve(true, m, tall-th)
		}
	}
	reserve(false, Mon{}, 0)
	hideBar(false)
	close(dockDone)
}

/* ---------- Меню «Пуск» и поиск ---------- */
var startDone = map[uintptr]int{}

func startWindows() (o []uintptr) {
	for h, i := uintptr(0), 0; i < 60; i++ {
		h = u("FindWindowExW", 0, h, ws("Windows.UI.Core.CoreWindow"), 0)
		if h == 0 {
			break
		}
		switch procName(h) {
		case "startmenuexperiencehost.exe", "searchhost.exe":
			o = append(o, h)
		}
	}
	return
}
func startGlass(c Conf) {
	a := 255
	if c.Look.Start {
		a = 255 * (100 - min(60, max(5, c.Look.StartGlass))) / 100
	} else if len(startDone) == 0 {
		return
	}
	for _, h := range startWindows() {
		if startDone[h] == a {
			continue
		}
		ok := setAlpha(h, a)
		var got byte
		var fl uint32
		u("GetLayeredWindowAttributes", h, 0, uintptr(unsafe.Pointer(&got)), uintptr(unsafe.Pointer(&fl)))
		log.Printf("пуск: %s «%s» прозрачность %d, принято=%v, стало %d", procName(h), title(h), a, ok, got)
		startDone[h] = a
	}
	if !c.Look.Start {
		startDone = map[uintptr]int{}
	}
}

/* ---------- Рисование и мышь: свой поток и своё окно ---------- */
func dockProc(h, m, w, l uintptr) uintptr {
	x := float64(int16(l & 0xffff))
	if h == cornerWnd && m >= 0x0200 && m <= 0x020E {
		cornerMouse(m)
		return 0
	}
	switch m {
	case 0x0021:
		return 3 // не забирать фокус у окна
	case 0x0202:
		dockClick(x)
		return 0
	case 0x0205:
		dockMenu(x)
		return 0
	}
	return u("DefWindowProcW", h, m, w, l)
}
func dockLoop() {
	runtime.LockOSThread()
	call(ole32, "OleInitialize", 0)
	wc := wndClass{Proc: syscall.NewCallback(dockProc), Inst: call(kernel32, "GetModuleHandleW", 0), Name: ws("DesklyDockWnd"), Cursor: u("LoadCursorW", 0, 32649)}
	wc.Size = uint32(unsafe.Sizeof(wc))
	u("RegisterClassExW", uintptr(unsafe.Pointer(&wc)))
	dockWnd = u("CreateWindowExW", 0x08080088, ws("DesklyDockWnd"), ws("DesklyDock"), 0x80000000, 0, 0, 10, 10, 0, 0, 0, 0)
	log.Printf("док: окно %x", dockWnd)
	initDrop(func(f any) uintptr { return syscall.NewCallback(f) })
	close(dockReady)
	var (
		cv     *pix
		dc, bm uintptr
		mem    []byte
		on     float64
		drawn  string
		shown  bool
		org    point
		last   = time.Now()
		slow   int
		msg    [64]byte
	)
	for !quitting {
		wait := uintptr(40)
		if on > 0 || dockBusy || cornerNow == cornerSize {
			wait = 10
		}
		u("MsgWaitForMultipleObjects", 0, 0, 0, wait, 0x04FF)
		for u("PeekMessageW", uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0, 1) != 0 {
			u("DispatchMessageW", uintptr(unsafe.Pointer(&msg[0])))
		}
		t0 := time.Now()
		c := app.getConf()
		app.mu.Lock()
		var m Mon
		if len(app.mons) > 0 {
			m = app.mons[0]
		}
		app.mu.Unlock()
		// другие программы умеют сворачивать все окна разом: док из них возвращаем
		for _, h := range []uintptr{dockWnd, cornerWnd} {
			if u("IsIconic", h) != 0 {
				u("ShowWindow", h, 4)
				drawn, shown, cornerNow = "", false, 0
				log.Print("док: окно было свёрнуто, вернул")
			}
		}
		cornerTick(c, m)
		dockMu.Lock()
		show := dockShow && c.Look.Dock && len(dockItems) > 0 && m.W > 0
		its := append([]dockItem{}, dockItems...)
		dockMu.Unlock()
		if !show {
			if shown {
				u("ShowWindow", dockWnd, 0)
				shown, drawn, on = false, "", 0
			}
			continue
		}
		dpi := float64(u("GetDpiForWindow", dockWnd))
		if dpi < 96 {
			dpi = 96
		}
		s, mag, gap := dockSizes(c, dpi)
		// если программ много, док сам становится мельче
		if w, lim := dockWidth(its, s, gap), float64(m.W)*.94; w > lim {
			s = math.Floor(s * lim / w)
			gap = math.Floor(gap * lim / w)
		}
		bar := dockBar(s, mag)
		W, H := min(m.W, int(dockWidth(its, s, gap))+240), int(bar+s*.18+s*.28*1.5+40)
		org = point{int32(m.X + m.ox + (m.W-W)/2), int32(m.Y + m.oy + m.H - H)}
		if cv == nil || cv.w != W || cv.h != H {
			if dc != 0 {
				call(gdi32, "DeleteDC", dc)
				call(gdi32, "DeleteObject", bm)
			}
			dc = call(gdi32, "CreateCompatibleDC", 0)
			var bits unsafe.Pointer
			comKeep3 = &bits
			bm, bits = dib(W, H)
			if bits == nil {
				cv = nil
				time.Sleep(time.Second)
				continue
			}
			call(gdi32, "SelectObject", dc, bm)
			mem = unsafe.Slice((*byte)(bits), W*H*4)
			cv, drawn = newPix(W, H), ""
		}
		var p point
		u("GetCursorPos", uintptr(unsafe.Pointer(&p)))
		mx, my := float64(p.X-org.X), float64(p.Y-org.Y)
		bw := dockWidth(its, s, gap)
		in := my >= float64(H)-bar-s*.18 && my < float64(H) && mx >= (float64(W)-bw)/2 && mx < (float64(W)+bw)/2
		dt := math.Min(.05, time.Since(last).Seconds())
		last = time.Now()
		if in {
			on = math.Min(1, on+dt*9)
			dockMX = mx
		} else {
			on = math.Max(0, on-dt*8)
		}
		fg := u("GetForegroundWindow")
		busy, active := false, -1
		dockMu.Lock()
		for i := range its {
			for _, h := range dockWins[its[i].key] {
				if h == fg {
					active = i
				}
			}
			if t, ok := dockFrom[its[i].key]; ok {
				e := time.Since(t).Seconds()
				if e > 8 || (its[i].run && e > .9) {
					delete(dockFrom, its[i].key)
				} else {
					its[i].bounce = math.Abs(math.Sin(e * math.Pi / .5))
					busy = true
				}
			}
		}
		dockTall = int(bar + s*.18 + s*.12)
		dockMu.Unlock()
		dockBusy = busy
		g := dockLayout(its, float64(W), s, gap, mag, dockMX, on)
		hov := -1
		if in {
			for i := range its {
				if mx >= g.x[i] && mx < g.x[i]+g.w[i] && its[i].kind != "sep" {
					hov = i
				}
			}
		}
		if overDock && hov >= 0 && its[hov].run {
			dragHover(its[hov].key)
		} else {
			dragHover("")
		}
		now := time.Now()
		st := [2]string{now.Format("15:04"), strings.TrimSpace(langName(fg) + "  " + now.Format("02.01"))}
		var sb strings.Builder
		sb.WriteString(st[0] + st[1] + c.Look.DockTint)
		for _, v := range []float64{float64(hov), float64(active), math.Round(on * 60), s, gap, mag} {
			sb.WriteString(strconv.FormatFloat(v, 'f', 2, 64) + ",")
		}
		if on > 0 {
			sb.WriteString(strconv.Itoa(int(dockMX)))
		}
		for i := range its {
			sb.WriteString(its[i].key + strconv.FormatBool(its[i].run) + strconv.FormatBool(its[i].icon != nil) + strconv.Itoa(int(its[i].bounce*40)))
		}
		if sig := sb.String(); sig != drawn {
			drawn = sig
			n := hexRGB(c.Look.DockTint)
			dockDraw(cv, its, g, s, gap, mag, hov, active, [3]float64{float64(n & 255), float64(n >> 8 & 255), float64(n >> 16 & 255)}, gdiText, st)
			copy(mem, cv.p)
			call(gdi32, "GdiFlush")
			sz, src := point{int32(W), int32(H)}, point{}
			bl := [4]byte{0, 0, 255, 1}
			ok := u("UpdateLayeredWindow", dockWnd, 0, uintptr(unsafe.Pointer(&org)), uintptr(unsafe.Pointer(&sz)), dc, uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&bl)), 2)
			if !shown {
				shown = true
				u("SetWindowPos", dockWnd, neg(-1), 0, 0, 0, 0, 0x0013|0x0040)
				log.Printf("док показан: %dx%d, полоса %.0f, значок %.0f, элементов %d, принято=%v", W, H, bar, s, len(its), ok != 0)
			}
			dockMu.Lock()
			dockG = g
			dockMu.Unlock()
		}
		if d := time.Since(t0); d > 60*time.Millisecond && slow < 30 {
			slow++
			log.Printf("док: заминка %d мс", d.Milliseconds())
		}
	}
	call(ole32, "RevokeDragDrop", dockWnd)
	call(ole32, "RevokeDragDrop", cornerWnd)
	u("DestroyWindow", cornerWnd)
	u("DestroyWindow", dockWnd)
}

var (
	dockBusy bool
	dockMX   float64
	comKeep3 *unsafe.Pointer
)

var dockDone = make(chan bool)

/* ---------- Страховка: вернуть панель, даже если программа упала ---------- */
func startGuard() {
	c := exec.Command(exePath, "--guard", strconv.Itoa(os.Getpid()))
	if err := c.Start(); err != nil {
		log.Print("страховка: ", err)
	}
}
func platGuard(pid string) {
	n, _ := strconv.Atoi(pid)
	h := call(kernel32, "OpenProcess", 0x100000, 0, uintptr(n))
	if h != 0 {
		call(kernel32, "WaitForSingleObject", h, 0xFFFFFFFF)
	}
	time.Sleep(1500 * time.Millisecond)
	if x := call(kernel32, "OpenMutexW", 0x100000, 0, ws("Local\\DesklyDesktopApp")); x != 0 {
		return // работает новая копия
	}
	for _, h := range bars() {
		if u("IsWindowVisible", h) == 0 {
			u("ShowWindow", h, 8)
		}
		setAlpha(h, 255)
		u("SetWindowRgn", h, 0, 1)
	}
	for _, h := range startWindows() {
		setAlpha(h, 255)
	}
	iconsHidden = true
	applyIcons(false)
}
