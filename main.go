// Deskly — живой рабочий стол для Windows. Только стандартная библиотека Go и WinAPI.
package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

//go:embed web
var webFS embed.FS

type Mon struct {
	I  int  `json:"i"`
	X  int  `json:"x"`
	Y  int  `json:"y"`
	W  int  `json:"w"`
	H  int  `json:"h"`
	P  bool `json:"p"`
	ox int
	oy int
}

type Conf struct {
	Look struct {
		Taskbar    string `json:"taskbar"`
		Tint       string `json:"tint"`
		Opacity    int    `json:"opacity"`
		HideIcons  bool   `json:"hideIcons"`
		Glass      int    `json:"glass"`
		Shape      string `json:"shape"`
		Explorer   bool   `json:"explorer"`
		ExGlass    int    `json:"exGlass"`
		Dock       bool   `json:"dock"`
		DockHide   bool   `json:"dockHide"`
		Start      bool   `json:"start"`
		Corner     bool   `json:"corner"`
		StartGlass int    `json:"startGlass"`
		DockSize   int    `json:"dockSize"`
		DockMag    int    `json:"dockMag"`
		DockTint   string `json:"dockTint"`
		DockApps   []struct {
			Id   string `json:"id"`
			Name string `json:"name"`
		} `json:"dockApps"`
	} `json:"look"`
	Modes    map[string]bool `json:"modes"`
	Settings struct {
		Autostart bool `json:"autostart"`
		PauseFull bool `json:"pauseFull"`
	} `json:"settings"`
}

type App struct {
	mu      sync.Mutex
	state   map[string]json.RawMessage
	conf    Conf
	subs    map[chan []byte]bool
	mons    []Mon
	live    map[string]any
	dir     string
	key     string
	port    int
	pending json.RawMessage // что открыть в настройках
}

// Меняется с каждой сборкой: по ней новая версия узнаёт старую
var build = "dev"
var exePath string

var app = &App{subs: map[chan []byte]bool{}, live: map[string]any{}, state: map[string]json.RawMessage{}}

func (a *App) load() {
	b, _ := webFS.ReadFile("web/defaults.json")
	if err := json.Unmarshal(b, &a.state); err != nil {
		log.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(a.dir, "settings.json")); err == nil {
		m := map[string]json.RawMessage{}
		if json.Unmarshal(b, &m) == nil {
			for k, v := range m {
				// новые настройки берём из стандартных, чтобы старый файл подходил
				d, o := map[string]json.RawMessage{}, map[string]json.RawMessage{}
				if json.Unmarshal(a.state[k], &d) == nil && json.Unmarshal(v, &o) == nil && d != nil && o != nil {
					for x, y := range o {
						d[x] = y
					}
					v, _ = json.Marshal(d)
				}
				a.state[k] = v
			}
		} else {
			os.Rename(filepath.Join(a.dir, "settings.json"), filepath.Join(a.dir, "settings.broken.json"))
			log.Print("settings.json повреждён, взяты настройки по умолчанию")
		}
	}
	a.reconf()
}
func (a *App) reconf() {
	b, _ := json.Marshal(a.state)
	var c Conf
	json.Unmarshal(b, &c)
	a.conf = c
}
func (a *App) save() {
	b, _ := json.MarshalIndent(a.state, "", " ")
	p := filepath.Join(a.dir, "settings.json")
	if err := os.WriteFile(p+".tmp", b, 0o600); err != nil {
		log.Print("сохранение: ", err)
		return
	}
	if err := os.Rename(p+".tmp", p); err != nil {
		log.Print("сохранение: ", err)
	}
}
func (a *App) getConf() Conf { a.mu.Lock(); defer a.mu.Unlock(); return a.conf }

func (a *App) emit(ev string, v any) {
	b, _ := json.Marshal(v)
	a.mu.Lock()
	a.emitL(ev, b)
	a.mu.Unlock()
}
func (a *App) emitL(ev string, b []byte) {
	m := []byte("event: " + ev + "\ndata: " + string(b) + "\n\n")
	for c := range a.subs {
		select {
		case c <- m:
		default:
			// медленный клиент: пропускаем кадр спектра/мыши, но не состояние
			if ev == "state" || ev == "mons" {
				go func(c chan []byte) {
					defer func() { recover() }()
					select {
					case c <- m:
					case <-time.After(3 * time.Second):
					}
				}(c)
			}
		}
	}
}
func (a *App) setLive(m map[string]any) {
	a.mu.Lock()
	defer a.mu.Unlock()
	d := map[string]any{}
	for k, v := range m {
		if fmt.Sprint(a.live[k]) != fmt.Sprint(v) {
			a.live[k] = v
			d[k] = v
		}
	}
	if len(d) > 0 {
		b, _ := json.Marshal(d)
		a.emitL("live", b)
	}
}
func (a *App) setMons(m []Mon) { a.mu.Lock(); a.mons = m; a.mu.Unlock(); a.emit("mons", m) }

func (a *App) patch(p map[string]json.RawMessage, from string) {
	a.mu.Lock()
	for k, v := range p {
		if _, ok := a.state[k]; ok {
			a.state[k] = v
		}
	}
	a.reconf()
	a.save()
	b, _ := json.Marshal(map[string]any{"from": from, "state": a.state})
	a.emitL("state", b)
	c := a.conf
	a.mu.Unlock()
	platApply(c)
}
func (a *App) toggleMode(name string) {
	a.mu.Lock()
	m := map[string]bool{}
	for k, v := range a.conf.Modes {
		m[k] = v
	}
	a.mu.Unlock()
	m[name] = !m[name]
	b, _ := json.Marshal(m)
	a.patch(map[string]json.RawMessage{"modes": b}, "")
}

func safeName(s string) string {
	s = filepath.Base(strings.ReplaceAll(s, "\\", "/"))
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/|?*%#`, r) || r < 32 {
			return '_'
		}
		return r
	}, s)
}

var mediaExt = map[string]string{".jpg": "image", ".jpeg": "image", ".png": "image", ".webp": "image", ".gif": "image", ".bmp": "image", ".avif": "image", ".mp4": "video", ".webm": "video", ".m4v": "video", ".mov": "video"}

func (a *App) handler() http.Handler {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(webFS, "web")
	mux.Handle("GET /", http.FileServerFS(sub))
	reply := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-store")
		c := make(chan []byte, 64)
		a.mu.Lock()
		for _, x := range []struct {
			n string
			v any
		}{{"mons", a.mons}, {"state", map[string]any{"from": "", "state": a.state}}, {"live", a.live}} {
			b, _ := json.Marshal(x.v)
			c <- []byte("event: " + x.n + "\ndata: " + string(b) + "\n\n")
		}
		a.subs[c] = true
		a.mu.Unlock()
		defer func() { a.mu.Lock(); delete(a.subs, c); a.mu.Unlock() }()
		f := w.(http.Flusher)
		t := time.NewTicker(15 * time.Second)
		defer t.Stop()
		for {
			select {
			case m := <-c:
				if _, err := w.Write(m); err != nil {
					return
				}
				f.Flush()
			case <-t.C:
				io.WriteString(w, ":\n\n")
				f.Flush()
			case <-r.Context().Done():
				return
			}
		}
	})
	mux.HandleFunc("POST /api/patch", func(w http.ResponseWriter, r *http.Request) {
		m := map[string]json.RawMessage{}
		if err := json.NewDecoder(io.LimitReader(r.Body, 16<<20)).Decode(&m); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		a.patch(m, r.URL.Query().Get("from"))
	})
	mux.HandleFunc("POST /api/open", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
		if !json.Valid(b) {
			b = []byte("{}")
		}
		a.mu.Lock()
		a.pending = b
		a.emitL("goto", b)
		a.mu.Unlock()
		platOpenPanel()
	})
	mux.HandleFunc("GET /api/pending", func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		p := a.pending
		a.pending = nil
		a.mu.Unlock()
		if p == nil {
			p = []byte("{}")
		}
		reply(w, p)
	})
	mux.HandleFunc("POST /api/media", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Cmd string }
		json.NewDecoder(r.Body).Decode(&q)
		platMedia(q.Cmd)
	})
	mux.HandleFunc("POST /api/volume", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ V float32 }
		json.NewDecoder(r.Body).Decode(&q)
		platVolume(min(1, max(0, q.V)))
	})
	mux.HandleFunc("GET /api/apps", func(w http.ResponseWriter, r *http.Request) { reply(w, platApps()) })
	mux.HandleFunc("GET /api/icon", func(w http.ResponseWriter, r *http.Request) {
		b := platIcon(r.URL.Query().Get("id"))
		if b == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "max-age=3600")
		w.Write(b)
	})
	mux.HandleFunc("POST /api/launch", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Id string }
		json.NewDecoder(r.Body).Decode(&q)
		platLaunch(q.Id)
	})
	mux.HandleFunc("GET /api/version", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, build) })
	mux.HandleFunc("POST /api/quit", func(w http.ResponseWriter, r *http.Request) { go platQuit() })
	mux.HandleFunc("POST /api/upload", func(w http.ResponseWriter, r *http.Request) {
		n := safeName(r.URL.Query().Get("name"))
		kind := mediaExt[strings.ToLower(filepath.Ext(n))]
		if kind == "" {
			http.Error(w, "Подходят картинки (jpg, png, webp, gif) и видео (mp4, webm)", 415)
			return
		}
		id := randHex(4)
		n = id + "_" + n
		p := filepath.Join(a.dir, "media", n)
		f, err := os.Create(p)
		if err == nil {
			_, err = io.Copy(f, r.Body)
			f.Close()
		}
		if err != nil {
			os.Remove(p)
			http.Error(w, "Не удалось сохранить файл: "+err.Error(), 500)
			return
		}
		reply(w, map[string]string{"id": "u" + id, "type": kind, "file": n})
	})
	mux.HandleFunc("POST /api/unlink", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ File string }
		json.NewDecoder(r.Body).Decode(&q)
		if q.File != "" && q.File == safeName(q.File) {
			os.Remove(filepath.Join(a.dir, "media", q.File))
		}
	})
	mux.HandleFunc("GET /media/{f}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join(a.dir, "media", safeName(r.PathValue("f"))))
	})
	host := fmt.Sprintf("127.0.0.1:%d", a.port)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if r.Host != host {
			http.Error(w, "host", 403)
			return
		}
		if (strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/media/")) && r.URL.Query().Get("k") != a.key {
			http.Error(w, "key", 403)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}
func randHex(n int) string { b := make([]byte, n); rand.Read(b); return hex.EncodeToString(b) }
func (a *App) url(page string) string {
	return fmt.Sprintf("http://127.0.0.1:%d/%s?k=%s", a.port, page, a.key)
}

func main() {
	exePath, _ = os.Executable()
	exe := exePath
	if len(os.Args) > 2 && os.Args[1] == "--guard" {
		platGuard(os.Args[2])
		return
	}
	app.dir = filepath.Join(filepath.Dir(exe), "data")
	// файл могли вынести из папки Deskly: настройки остаются в ней
	if _, err := os.Stat(filepath.Join(app.dir, "settings.json")); err != nil {
		alt := filepath.Join(filepath.Dir(exe), "Deskly", "data")
		if _, err := os.Stat(filepath.Join(alt, "settings.json")); err == nil {
			app.dir = alt
		}
	}
	if err := os.MkdirAll(filepath.Join(app.dir, "media"), 0o700); err != nil {
		platFatal("Не могу создать папку data рядом с программой: " + err.Error())
		return
	}
	sess := filepath.Join(app.dir, "session")
	if !platFirst() { // уже запущена
		b, _ := os.ReadFile(sess)
		open := string(b)
		if r, err := http.Get(strings.Replace(open, "/api/open", "/api/version", 1)); err == nil {
			v, _ := io.ReadAll(io.LimitReader(r.Body, 100))
			r.Body.Close()
			if r.StatusCode == 200 && string(v) == build { // та же версия: просто показываем окно
				http.Post(open, "application/json", strings.NewReader("{}"))
				return
			}
		}
		// другая версия: просим её закрыться и занимаем место
		http.Post(strings.Replace(open, "/api/open", "/api/quit", 1), "application/json", strings.NewReader("{}"))
		ok := false
		for i := 0; i < 50 && !ok; i++ {
			time.Sleep(200 * time.Millisecond)
			ok = platFirst()
		}
		if !ok {
			platFatal("Старая версия Deskly не закрылась. Нажми правой кнопкой на её значок возле часов, выбери «Выход» и запусти программу ещё раз.")
			return
		}
	}
	// обновление Deskly-new.exe встаёт на место Deskly.exe
	if dst := filepath.Join(filepath.Dir(exe), "Deskly.exe"); strings.EqualFold(filepath.Base(exe), "Deskly-new.exe") {
		for i := 0; i < 15; i++ {
			if os.Rename(exe, dst) == nil {
				exePath = dst
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
	}
	lf, err := os.OpenFile(filepath.Join(app.dir, "log.txt"), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err == nil {
		log.SetOutput(lf)
	}
	log.Print("Deskly, сборка ", build, ", файл ", exePath)
	app.load()
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		platFatal("Не удалось запустить: " + err.Error())
		return
	}
	app.port = ln.Addr().(*net.TCPAddr).Port
	app.key = platKey()
	os.WriteFile(sess, []byte(app.url("api/open")), 0o600)
	go http.Serve(ln, app.handler())
	platRun()
	os.Remove(sess)
}
