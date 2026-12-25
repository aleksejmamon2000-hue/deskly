//go:build windows

package main

// Звук (спектр и громкость) и значки программ через COM.

import (
	"bytes"
	"hash/fnv"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"log"
	"math"
	"math/cmplx"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var comKeep *unsafe.Pointer // уводит переменные в кучу
var ole32 = syscall.NewLazyDLL("ole32.dll")
var gdi32 = syscall.NewLazyDLL("gdi32.dll")

type guid struct {
	A    uint32
	B, C uint16
	D    [8]byte
}

var (
	clsEnum    = guid{0xBCDE0395, 0xE52F, 0x467C, [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	iidEnum    = guid{0xA95664D2, 0x9614, 0x4F35, [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}}
	iidClient  = guid{0x1CB9AD4C, 0xDBFA, 0x4C32, [8]byte{0xB1, 0x78, 0xC2, 0xF5, 0x68, 0xA7, 0x03, 0xB2}}
	iidCapture = guid{0xC8ADBD64, 0xE71E, 0x48A0, [8]byte{0xA4, 0xDE, 0x18, 0x5C, 0x39, 0x5C, 0xD3, 0x17}}
	iidVolume  = guid{0x5CDF2C82, 0x841E, 0x4546, [8]byte{0x97, 0x22, 0x0C, 0xF7, 0x40, 0x78, 0x22, 0x9A}}
	iidImgFact = guid{0xBCC18B79, 0xBA16, 0x442F, [8]byte{0x80, 0xC4, 0x8A, 0x59, 0xC3, 0x0C, 0x46, 0x3B}}
)

// Вызов метода COM-объекта по номеру в таблице
//
//go:uintptrescapes
func com(o unsafe.Pointer, n int, a ...uintptr) uintptr {
	vt := *(*unsafe.Pointer)(o)
	f := *(*uintptr)(unsafe.Add(vt, uintptr(n)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(f, append([]uintptr{uintptr(o)}, a...)...)
	return r
}
func failed(r uintptr) bool { return int32(r) < 0 }
func release(o unsafe.Pointer) {
	if o != nil {
		com(o, 2)
	}
}

var volCh = make(chan float32, 8)

func platVolume(v float32) {
	select {
	case volCh <- v:
	default:
	}
}
func audioLoop() {
	runtime.LockOSThread()
	call(ole32, "CoInitializeEx", 0, 0)
	said := ""
	for {
		if e := audioSession(); e != said {
			said = e
			log.Print("звук: ", e)
		}
		time.Sleep(2 * time.Second) // сменили наушники или устройства пока нет
	}
}
func audioSession() string {
	var en, dev, vol, cl, cp, fm, id unsafe.Pointer
	P := func(p *unsafe.Pointer) uintptr { comKeep = p; return uintptr(unsafe.Pointer(p)) }
	G := func(g *guid) uintptr { return uintptr(unsafe.Pointer(g)) }
	if failed(call(ole32, "CoCreateInstance", G(&clsEnum), 0, 23, G(&iidEnum), P(&en))) || en == nil {
		return "нет службы звука"
	}
	defer func() { release(en) }()
	if failed(com(en, 4, 0, 0, P(&dev))) || dev == nil {
		return "нет устройства вывода"
	}
	defer func() { release(dev) }()
	devID := func(d unsafe.Pointer) string {
		id = nil
		if failed(com(d, 5, P(&id))) || id == nil {
			return ""
		}
		s := syscall.UTF16ToString(unsafe.Slice((*uint16)(id), 200)[:strLen(id)])
		call(ole32, "CoTaskMemFree", uintptr(id))
		return s
	}
	cur := devID(dev)
	if failed(com(dev, 3, G(&iidVolume), 23, 0, P(&vol))) || vol == nil {
		return "нет доступа к громкости"
	}
	defer func() { release(vol) }()
	rate, ch, capture := 0, 0, false
	if !failed(com(dev, 3, G(&iidClient), 23, 0, P(&cl))) && cl != nil {
		defer func() { release(cl) }()
		if !failed(com(cl, 8, P(&fm))) && fm != nil {
			ch = int(*(*uint16)(unsafe.Add(fm, 2)))
			rate = int(*(*uint32)(unsafe.Add(fm, 4)))
			bits := *(*uint16)(unsafe.Add(fm, 14))
			r := com(cl, 3, 0, 0x20000, 2000000, 0, uintptr(fm), 0)
			call(ole32, "CoTaskMemFree", uintptr(fm))
			if !failed(r) && bits == 32 && !failed(com(cl, 14, G(&iidCapture), P(&cp))) && cp != nil {
				defer func() { release(cp) }()
				capture = !failed(com(cl, 10))
			}
		}
	}
	const N = 2048
	buf := make([]float64, N)
	quiet, beat := 100, 0
	for {
		time.Sleep(33 * time.Millisecond)
		beat++
		for {
			select {
			case v := <-volCh:
				com(vol, 7, uintptr(math.Float32bits(v)), 0)
				continue
			default:
			}
			break
		}
		if beat%8 == 0 {
			var v float32
			var mu int32
			if failed(com(vol, 9, uintptr(unsafe.Pointer(&v)))) {
				return "устройство отключено"
			}
			com(vol, 15, uintptr(unsafe.Pointer(&mu)))
			app.setLive(map[string]any{"vol": math.Round(float64(v)*100) / 100, "muted": mu != 0, "playing": quiet < 60})
		}
		if beat%60 == 0 {
			var d unsafe.Pointer
			if !failed(com(en, 4, 0, 0, P(&d))) && d != nil {
				n := devID(d)
				release(d)
				if n != cur {
					return "устройство сменилось"
				}
			}
		}
		if !capture {
			continue
		}
		for {
			var n uint32
			if failed(com(cp, 5, uintptr(unsafe.Pointer(&n)))) {
				return "захват прервался"
			}
			if n == 0 {
				break
			}
			var data unsafe.Pointer
			var fr, fl uint32
			if failed(com(cp, 3, P(&data), uintptr(unsafe.Pointer(&fr)), uintptr(unsafe.Pointer(&fl)), 0, 0)) {
				return "захват прервался"
			}
			if fr > 0 && data != nil && fl&2 == 0 {
				s := unsafe.Slice((*float32)(data), int(fr)*ch)
				for i := 0; i < int(fr); i++ {
					buf = append(buf, float64(s[i*ch]+s[i*ch+min(1, ch-1)])/2)
				}
			} else {
				buf = append(buf, make([]float64, fr)...)
			}
			com(cp, 4, uintptr(fr))
		}
		if len(buf) > N {
			buf = append(buf[:0], buf[len(buf)-N:]...)
		}
		sp, loud := spectrum(buf, rate)
		if loud {
			quiet = 0
		} else {
			quiet++
		}
		if quiet < 10 {
			app.emit("spec", sp)
		}
	}
}
func strLen(p unsafe.Pointer) int {
	n := 0
	for n < 199 && *(*uint16)(unsafe.Add(p, n*2)) != 0 {
		n++
	}
	return n
}
func spectrum(b []float64, rate int) ([]int, bool) {
	n := len(b)
	x := make([]complex128, n)
	bits := 0
	for 1<<bits < n {
		bits++
	}
	for i, v := range b {
		j := 0
		for k := 0; k < bits; k++ {
			if i>>k&1 == 1 {
				j |= 1 << (bits - 1 - k)
			}
		}
		x[j] = complex(v*(0.5-0.5*math.Cos(2*math.Pi*float64(i)/float64(n))), 0)
	}
	for l := 2; l <= n; l <<= 1 {
		wl := cmplx.Exp(complex(0, -2*math.Pi/float64(l)))
		for i := 0; i < n; i += l {
			w := complex(1, 0)
			for k := 0; k < l/2; k++ {
				p, q := x[i+k], x[i+k+l/2]*w
				x[i+k], x[i+k+l/2] = p+q, p-q
				w *= wl
			}
		}
	}
	out := make([]int, 48)
	loud := false
	for i := range out {
		f0, f1 := 40*math.Pow(300, float64(i)/48), 40*math.Pow(300, float64(i+1)/48)
		a := max(1, int(f0*float64(n)/float64(rate)))
		z := min(n/2-1, max(a, int(f1*float64(n)/float64(rate))))
		m := 0.0
		for k := a; k <= z; k++ {
			m = max(m, cmplx.Abs(x[k])*4/float64(n))
		}
		db := 20*math.Log10(m+1e-9) + float64(i)*0.35
		out[i] = int(100 * min(1, max(0, (db+62)/58)))
		loud = loud || out[i] > 3
	}
	return out, loud
}

/* ---------- Программы для дока ---------- */
type AppInfo struct {
	Id   string `json:"id"`
	Name string `json:"name"`
	path string
}

var (
	appsMu  sync.Mutex
	appsMap map[string]AppInfo
	icons   = map[string][]byte{}
)

func platApps() []AppInfo {
	appsMu.Lock()
	defer appsMu.Unlock()
	appsMap = map[string]AppInfo{}
	pub := os.Getenv("PUBLIC")
	home, _ := os.UserHomeDir()
	for _, d := range []string{filepath.Join(os.Getenv("ProgramData"), `Microsoft\Windows\Start Menu\Programs`), filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs`), filepath.Join(home, "Desktop"), filepath.Join(home, `OneDrive\Desktop`), filepath.Join(pub, "Desktop")} {
		desk := strings.HasSuffix(d, "Desktop")
		filepath.WalkDir(d, func(p string, e fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if e.IsDir() {
				if desk && p != d {
					return filepath.SkipDir
				}
				return nil
			}
			x := strings.ToLower(filepath.Ext(p))
			if x != ".lnk" && x != ".url" {
				return nil
			}
			h := fnv.New64a()
			h.Write([]byte(strings.ToLower(p)))
			id := strconv.FormatUint(h.Sum64(), 36)
			appsMap[id] = AppInfo{id, strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)), p}
			return nil
		})
	}
	seen := map[string]bool{}
	out := []AppInfo{}
	for _, a := range appsMap {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		return a < b || a == b && out[i].path < out[j].path
	})
	uniq := out[:0]
	for _, a := range out {
		if k := strings.ToLower(a.Name); !seen[k] {
			seen[k] = true
			uniq = append(uniq, a)
		}
	}
	return uniq
}
func appByID(id string) (AppInfo, bool) {
	appsMu.Lock()
	n := appsMap == nil
	appsMu.Unlock()
	if n {
		platApps()
	}
	appsMu.Lock()
	defer appsMu.Unlock()
	a, ok := appsMap[id]
	return a, ok
}
func platLaunch(id string) {
	if a, ok := appByID(id); ok {
		go func() {
			runtime.LockOSThread()
			call(ole32, "CoInitializeEx", 0, 2)
			call(shell32, "ShellExecuteW", 0, 0, ws(a.path), 0, 0, 1)
		}()
	}
}

var iconMu sync.Mutex

func platIcon(id string) []byte {
	a, ok := appByID(id)
	if !ok {
		return nil
	}
	iconMu.Lock()
	defer iconMu.Unlock()
	if b, ok := icons[id]; ok {
		return b
	}
	c := make(chan []byte)
	go func() {
		runtime.LockOSThread() // поток не возвращаем: на нём включён COM
		call(ole32, "CoInitializeEx", 0, 2)
		c <- shellIcon(a.path, 96)
	}()
	b := <-c
	icons[id] = b
	return b
}
func shellIcon(path string, size int) []byte {
	px := shellPix(path, size)
	if px == nil {
		return nil
	}
	im := image.NewRGBA(image.Rect(0, 0, size, size))
	for i := 0; i < size*size; i++ {
		im.Set(i%size, i/size, color.RGBA{px[i*4+2], px[i*4+1], px[i*4], px[i*4+3]})
	}
	var o bytes.Buffer
	png.Encode(&o, im)
	return o.Bytes()
}
func shellPix(path string, size int) []byte {
	var f unsafe.Pointer
	comKeep = &f
	if failed(call(shell32, "SHCreateItemFromParsingName", ws(path), 0, uintptr(unsafe.Pointer(&iidImgFact)), uintptr(unsafe.Pointer(&f)))) || f == nil {
		return nil
	}
	defer release(f)
	var bm uintptr
	if failed(com(f, 3, uintptr(uint64(size)|uint64(size)<<32), 4, uintptr(unsafe.Pointer(&bm)))) || bm == 0 {
		return nil
	}
	defer call(gdi32, "DeleteObject", bm)
	var h [48]byte
	put := func(o int, v int32) { *(*int32)(unsafe.Pointer(&h[o])) = v }
	put(0, 40)
	put(4, int32(size))
	put(8, int32(-size))
	*(*uint16)(unsafe.Pointer(&h[12])) = 1
	*(*uint16)(unsafe.Pointer(&h[14])) = 32
	px := make([]byte, size*size*4)
	dc := u("GetDC", 0)
	r := call(gdi32, "GetDIBits", dc, bm, 0, uintptr(size), uintptr(unsafe.Pointer(&px[0])), uintptr(unsafe.Pointer(&h[0])), 0)
	u("ReleaseDC", 0, dc)
	if r == 0 {
		return nil
	}
	return px
}
