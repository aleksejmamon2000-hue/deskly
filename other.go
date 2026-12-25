//go:build !windows

package main

import (
	"fmt"
	"math"
	"math/rand"
	"time"
)

// Заглушка для проверки интерфейса вне Windows.
const listenAddr = "127.0.0.1:8123"

func platKey() string      { return "test" }
func platFirst() bool      { return true }
func platFatal(s string)   { fmt.Println(s) }
func platApply(c Conf)     { fmt.Printf("apply %+v\n", c) }
func platOpenPanel()       { fmt.Println("open") }
func platMedia(c string)   { fmt.Println("media", c) }
func platVolume(v float32) { fmt.Println("vol", v); app.setLive(map[string]any{"vol": v}) }

type AppInfo struct {
	Id   string `json:"id"`
	Name string `json:"name"`
}

func platApps() []AppInfo {
	return []AppInfo{{"a", "Telegram"}, {"b", "Minecraft Launcher"}, {"c", "Inkscape"}, {"d", "Steam"}}
}
func platIcon(string) []byte { return nil }
func platLaunch(s string)    { fmt.Println("launch", s) }
func platQuit()              {}
func platRun() {
	app.setMons([]Mon{{I: 0, W: 1920, H: 1080, P: true}})
	app.setLive(map[string]any{"title": "Ночной поезд", "artist": "Тестовая группа", "playing": true, "vol": 0.64, "cpu": 23, "ram": 57})
	for t := 0.0; ; t += 0.05 {
		s := make([]int, 48)
		for i := range s {
			s[i] = int(math.Abs(math.Sin(float64(i)*0.5+t*3))*70*rand.Float64() + 5)
		}
		app.emit("spec", s)
		time.Sleep(50 * time.Millisecond)
	}
}

func platGuard(string) {}
