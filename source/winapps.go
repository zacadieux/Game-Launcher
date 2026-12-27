package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// On Windows, an installed program is listed under the Uninstall registry
// keys that Settings > Apps reads. Looking there finds a program wherever its
// installer put it. Catalog field: "windowsApp": {"name": "VidUp", "exe": "VidUp.exe"}.

type WinApp struct {
	Name string `json:"name"` // the start of its name in Settings > Apps
	Exe  string `json:"exe"`  // program file in its install folder
}

type uninstallEntry struct {
	Name, Location, Icon string
}

var (
	regMu      sync.Mutex
	regEntries []uninstallEntry
	regAt      time.Time
)

var uninstallKeys = []string{
	`HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall`,
	`HKLM\Software\Microsoft\Windows\CurrentVersion\Uninstall`,
	`HKLM\Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`,
}

var regLoading bool

// installedApps returns the list of installed programs without waiting: the
// registry is read in the background (it can take seconds) at most every 30
// seconds, so the launcher never freezes while Windows answers.
func installedApps() []uninstallEntry {
	regMu.Lock()
	defer regMu.Unlock()
	if (regEntries == nil || time.Since(regAt) > 30*time.Second) && !regLoading {
		regLoading = true
		go loadInstalledApps()
	}
	return regEntries
}

func loadInstalledApps() {
	all := []uninstallEntry{}
	for _, k := range uninstallKeys {
		c := exec.Command("reg", "query", k, "/s")
		hideConsole(c)
		if out, err := c.Output(); err == nil {
			all = append(all, parseUninstall(string(out))...)
		}
	}
	regMu.Lock()
	regEntries, regAt, regLoading = all, time.Now(), false
	regMu.Unlock()
}

// parseUninstall turns `reg query ... /s` output into entries.
func parseUninstall(out string) []uninstallEntry {
	var list []uninstallEntry
	var cur *uninstallEntry
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "HKEY_") {
			if cur != nil && cur.Name != "" {
				list = append(list, *cur)
			}
			cur = &uninstallEntry{}
			continue
		}
		if cur == nil {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 3 || !strings.HasPrefix(f[1], "REG_") {
			continue
		}
		// value text starts after the type column, spaces kept
		i := strings.Index(line, f[1]) + len(f[1])
		val := strings.TrimSpace(line[i:])
		switch f[0] {
		case "DisplayName":
			cur.Name = val
		case "InstallLocation":
			cur.Location = val
		case "DisplayIcon":
			cur.Icon = val
		}
	}
	if cur != nil && cur.Name != "" {
		list = append(list, *cur)
	}
	return list
}

// findWinApp returns the program's path from the installed-apps list, or "".
func findWinApp(w *WinApp, entries []uninstallEntry) string {
	if w == nil || w.Name == "" {
		return ""
	}
	for _, e := range entries {
		if !strings.HasPrefix(strings.ToLower(e.Name), strings.ToLower(w.Name)) {
			continue
		}
		var cands []string
		if e.Location != "" && w.Exe != "" {
			cands = append(cands, filepath.Join(strings.TrimRight(strings.Trim(e.Location, `"`), `\/`), w.Exe))
		}
		if icon := strings.Trim(e.Icon, `"`); icon != "" {
			if j := strings.LastIndex(icon, ","); j > 0 && !strings.HasSuffix(strings.ToLower(icon), ".exe") {
				icon = strings.Trim(icon[:j], `"`) // "C:\x\App.exe",0
			}
			if strings.HasSuffix(strings.ToLower(icon), ".exe") {
				if w.Exe != "" {
					cands = append(cands, filepath.Join(filepath.Dir(icon), w.Exe))
				}
				cands = append(cands, icon)
			}
		}
		for _, c := range cands {
			if st, err := os.Stat(c); err == nil && !st.IsDir() {
				return c
			}
		}
	}
	return ""
}
