package main

import (
	"regexp"
	"strings"
)

// Браузеры, где у каждого профиля своё окно и свой значок
func isBrowser(exe string) bool {
	for _, n := range []string{`\chrome.exe`, `\msedge.exe`, `\brave.exe`, `\vivaldi.exe`, `\chromium.exe`} {
		if strings.HasSuffix(strings.ToLower(exe), n) {
			return true
		}
	}
	return false
}

var profArg = regexp.MustCompile(`(?i)--profile-directory=(?:"([^"]+)"|(\S+))`)
var profNum = regexp.MustCompile(`^profile(\d+)$`)

// Один и тот же профиль из ярлыка («Profile 1») и из метки окна (Chrome.UserData.Profile1)
func browserProfile(args, model string) string {
	s := ""
	if m := profArg.FindStringSubmatch(args); m != nil {
		s = m[1] + m[2]
	} else {
		l := strings.ToLower(model)
		if strings.Contains(l, "_crx_") { // сайт, установленный как программа
			return l
		}
		if i := strings.LastIndex(l, ".userdata."); i >= 0 {
			s = l[i+10:]
		}
	}
	s = strings.Map(func(r rune) rune {
		if r == ' ' || r == '_' || r == '-' || r == '.' {
			return -1
		}
		return r
	}, strings.ToLower(s))
	if s == "" {
		return "default"
	}
	return s
}
func profileArg(p string) string {
	if m := profNum.FindStringSubmatch(p); m != nil {
		return `--profile-directory="Profile ` + m[1] + `"`
	}
	if p == "default" {
		return `--profile-directory="Default"`
	}
	return ""
}
