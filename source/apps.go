package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Apps are catalog entries the launcher doesn't download: programs that
// install and update themselves (like CADieux). The launcher opens the copy
// installed on this computer if it finds one, or the app's online version.
// Catalog fields: "kind": "app", "detect": {"linux": [paths], "windows": [paths]}, "url".

var winVar = regexp.MustCompile(`%([A-Za-z0-9_()]+)%`)

func expandPath(p string) string {
	p = winVar.ReplaceAllStringFunc(p, func(m string) string { return os.Getenv(strings.Trim(m, "%")) })
	if strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			p = filepath.Join(home, p[2:])
		}
	}
	return os.ExpandEnv(p)
}

// detectApp returns the installed program's path, or "" when it isn't installed.
func detectApp(cg CatGame) string {
	for _, p := range cg.Detect[platform] {
		p = expandPath(p)
		if p == "" || !filepath.IsAbs(p) {
			continue
		}
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	if platform == "windows" && cg.WindowsApp != nil {
		return findWinApp(cg.WindowsApp, installedApps())
	}
	return ""
}
