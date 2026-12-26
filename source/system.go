package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// ---------- windows (the launcher's own) ----------

func findChromium() string {
	if runtime.GOOS == "windows" {
		var names []string
		for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
			base := os.Getenv(env)
			if base == "" {
				continue
			}
			names = append(names,
				filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"),
				filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"),
				filepath.Join(base, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
			)
		}
		for _, n := range names {
			if _, err := os.Stat(n); err == nil {
				return n
			}
		}
		return ""
	}
	if runtime.GOOS == "darwin" {
		for _, n := range []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
		} {
			if _, err := os.Stat(n); err == nil {
				return n
			}
		}
		return ""
	}
	for _, n := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "brave-browser", "microsoft-edge", "microsoft-edge-stable", "vivaldi"} {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	for _, p := range []string{"/snap/bin/chromium", "/var/lib/flatpak/exports/bin/com.google.Chrome", "/var/lib/flatpak/exports/bin/org.chromium.Chromium"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func openWindow(dataDir, u string, game bool) {
	if os.Getenv("CADIEUX_GAMES_NO_WINDOW") != "" {
		log.Printf("window: %s", u)
		return
	}
	if b := findChromium(); b != "" {
		args := []string{"--app=" + u, "--user-data-dir=" + filepath.Join(dataDir, "window"),
			"--no-first-run", "--no-default-browser-check", "--class=cadieux-games",
			"--autoplay-policy=no-user-gesture-required"}
		if game {
			args = append(args, "--start-maximized")
		} else {
			args = append(args, "--window-size=1440,900")
		}
		cmd := exec.Command(b, args...)
		hideConsole(cmd)
		if cmd.Start() == nil {
			go cmd.Wait()
			return
		}
	}
	openPath(u)
}

// openPath opens a folder, file or link with the computer's default app.
func openPath(p string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		if strings.HasPrefix(p, "http") {
			cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", p)
		} else {
			cmd = exec.Command("explorer", p)
		}
	case "darwin":
		cmd = exec.Command("open", p)
	default:
		cmd = exec.Command("xdg-open", p)
	}
	if cmd.Start() == nil {
		go cmd.Wait()
	}
}

// ---------- shortcuts ----------

func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func startMenuDir() string {
	return filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs", appName)
}

func windowsShortcut(lnk, target, workdir string) {
	_ = os.MkdirAll(filepath.Dir(lnk), 0o755)
	script := fmt.Sprintf("$s=(New-Object -ComObject WScript.Shell).CreateShortcut(%s);$s.TargetPath=%s;$s.WorkingDirectory=%s;$s.Save()",
		psQuote(lnk), psQuote(target), psQuote(workdir))
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", script)
	hideConsole(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		log.Printf("shortcut %s: %v %s", lnk, err, out)
	}
}

var unsafeName = strings.NewReplacer(`\`, "", "/", "", ":", "", "*", "", "?", "", `"`, "", "<", "", ">", "", "|", "")

// addShortcut puts an installed game in the app menu (Linux) or Start menu (Windows).
func (a *App) addShortcut(id, title, execPath string) {
	switch platform {
	case "linux":
		home, err := os.UserHomeDir()
		if err != nil {
			return
		}
		dir := filepath.Join(home, ".local", "share", "applications")
		if os.MkdirAll(dir, 0o755) != nil {
			return
		}
		icon := id
		root := filepath.Join(a.gamesDir, id)
		for _, s := range []string{"256x256", "128x128", "64x64", "48x48"} {
			p := filepath.Join(root, "usr", "share", "icons", "hicolor", s, "apps", id+".png")
			if _, err := os.Stat(p); err == nil {
				icon = p
				break
			}
		}
		entry := fmt.Sprintf("[Desktop Entry]\nType=Application\nName=%s\nComment=Installed by Cadieux Creations\nExec=\"%s\"\nPath=%s\nIcon=%s\nTerminal=false\nCategories=Game;\nStartupWMClass=%s\n",
			title, execPath, filepath.Dir(execPath), icon, filepath.Base(execPath))
		_ = os.WriteFile(filepath.Join(dir, "cadieux-games-"+id+".desktop"), []byte(entry), 0o644)
	case "windows":
		windowsShortcut(filepath.Join(startMenuDir(), unsafeName.Replace(title)+".lnk"), execPath, filepath.Dir(execPath))
	}
}

func (a *App) removeShortcut(id, title string) {
	switch platform {
	case "linux":
		if home, err := os.UserHomeDir(); err == nil {
			_ = os.Remove(filepath.Join(home, ".local", "share", "applications", "cadieux-games-"+id+".desktop"))
		}
	case "windows":
		_ = os.Remove(filepath.Join(startMenuDir(), unsafeName.Replace(title)+".lnk"))
	}
}

// On Windows the launcher is a plain .exe, so give it a Start menu entry once.
func (a *App) ensureMenuShortcut() {
	a.mu.Lock()
	done := a.store.MenuShortcutOK && a.store.MenuName == appName
	a.mu.Unlock()
	if done || platform != "windows" {
		return
	}
	// moving from the old name: carry game shortcuts into the new Start menu folder
	oldDir := filepath.Join(filepath.Dir(startMenuDir()), "Cadieux Games")
	if st, err := os.Stat(oldDir); err == nil && st.IsDir() && oldDir != startMenuDir() {
		_ = os.Remove(filepath.Join(oldDir, "Cadieux Games.lnk"))
		_ = os.MkdirAll(startMenuDir(), 0o755)
		if ents, err := os.ReadDir(oldDir); err == nil {
			for _, e := range ents {
				_ = os.Rename(filepath.Join(oldDir, e.Name()), filepath.Join(startMenuDir(), e.Name()))
			}
		}
		_ = os.Remove(oldDir)
	}
	if self, err := os.Executable(); err == nil {
		windowsShortcut(filepath.Join(startMenuDir(), appName+".lnk"), self, filepath.Dir(self))
	}
	a.mu.Lock()
	a.store.MenuShortcutOK, a.store.MenuName = true, appName
	a.saveLocked()
	a.mu.Unlock()
}

// ---------- start on login ----------

func setStartOnLogin(on bool) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	switch platform {
	case "linux":
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		p := filepath.Join(home, ".config", "autostart", "cadieux-games.desktop")
		if !on {
			_ = os.Remove(p)
			return nil
		}
		if strings.HasPrefix(self, "/usr/bin/") {
			self = "cadieux-games"
		}
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		return os.WriteFile(p, []byte(fmt.Sprintf("[Desktop Entry]\nType=Application\nName=Cadieux Creations\nComment=Keeps your games up to date\nExec=%s --background\nIcon=cadieux-games\nTerminal=false\nX-GNOME-Autostart-enabled=true\nNoDisplay=true\n", self)), 0o644)
	case "windows":
		key := `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
		var cmd *exec.Cmd
		if on {
			cmd = exec.Command("reg", "add", key, "/v", "CadieuxGames", "/t", "REG_SZ", "/d", `"`+self+`" --background`, "/f")
		} else {
			cmd = exec.Command("reg", "delete", key, "/v", "CadieuxGames", "/f")
		}
		hideConsole(cmd)
		out, err := cmd.CombinedOutput()
		if err != nil && on {
			return fmt.Errorf("couldn't turn on start at login: %s", strings.TrimSpace(string(out)))
		}
		return nil
	}
	return errors.New("not supported on this computer")
}

// ---------- updating the launcher itself ----------

func (a *App) runLauncherUpdate(ctx context.Context) error {
	a.mu.Lock()
	f := a.launcher
	a.mu.Unlock()
	ff, _ := pickFile(f)
	if ff == nil || ff.File == "" && ff.URL == "" {
		return errors.New("no launcher download for this computer")
	}
	src, err := fileURL(f, ff)
	if err != nil {
		return err
	}
	name := filepath.Base(ff.File)
	if name == "." || name == "" {
		name = filepath.Base(strings.SplitN(src, "?", 2)[0])
	}
	dl := filepath.Join(a.dataDir, "downloads")
	_ = os.MkdirAll(dl, 0o755)
	file := filepath.Join(dl, launcherJob+"--"+name)
	a.removeParts(launcherJob, file+".part")
	if err := a.download(ctx, launcherJob, src, file, ff.Sha256); err != nil {
		return err
	}
	a.setPhase(launcherJob, "Installing")
	self, err := os.Executable()
	if err != nil {
		return err
	}
	self, _ = filepath.EvalSymlinks(self)
	low := strings.ToLower(name)

	switch {
	case platform == "linux" && strings.HasSuffix(low, ".deb"):
		if pk, err := exec.LookPath("pkexec"); err == nil {
			// apt-get also installs anything new the launcher needs (like the
			// library for its own window); plain dpkg is the fallback.
			abs, _ := filepath.Abs(file)
			out, err := exec.Command(pk, "apt-get", "install", "-y", "--allow-downgrades", abs).CombinedOutput()
			if err != nil {
				log.Printf("pkexec apt-get: %v %s", err, out)
				out, err = exec.Command(pk, "dpkg", "-i", abs).CombinedOutput()
			}
			if err == nil {
				_ = os.Remove(file)
				a.restartSoon("/usr/bin/cadieux-games")
				return nil
			}
			log.Printf("pkexec dpkg: %v %s", err, out)
		}
		openPath(file) // let Ubuntu's installer finish it
		a.mu.Lock()
		a.emitLocked("info", "", "Finish the launcher update in the installer that just opened")
		a.mu.Unlock()
		return nil
	case platform == "windows" && strings.HasSuffix(low, ".zip"):
		stage := filepath.Join(dl, "launcher-new")
		_ = os.RemoveAll(stage)
		if err := unzip(file, stage); err != nil {
			return err
		}
		_ = os.Remove(file)
		var newExe string
		_ = filepath.WalkDir(stage, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.EqualFold(d.Name(), "CadieuxGames.exe") {
				newExe = p
			}
			return nil
		})
		if newExe == "" {
			return errors.New("the update didn't contain CadieuxGames.exe")
		}
		// Windows lets a running .exe be renamed but not overwritten.
		_ = os.Remove(self + ".old")
		if err := os.Rename(self, self+".old"); err != nil {
			return err
		}
		if err := copyFile(newExe, self, 0o755); err != nil {
			_ = os.Rename(self+".old", self)
			return err
		}
		_ = os.RemoveAll(stage)
		a.restartSoon(self)
		return nil
	default:
		openPath(file)
		return nil
	}
}

// restartSoon starts the new launcher a moment after this one exits.
func (a *App) restartSoon(exe string) {
	a.mu.Lock()
	a.emitLocked("restart", "", "Restarting to finish the update…")
	a.mu.Unlock()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command",
			"Start-Sleep -Seconds 2; Start-Process -FilePath "+psQuote(exe))
	} else {
		cmd = exec.Command("sh", "-c", `sleep 2; exec "$0"`, exe)
	}
	hideConsole(cmd)
	_ = cmd.Start()
	go func() {
		time.Sleep(1500 * time.Millisecond)
		_ = os.Remove(filepath.Join(a.dataDir, "instance.json"))
		os.Exit(0)
	}()
}

// syncUninstallEntry keeps the version shown in Windows' installed apps list
// right after the launcher updates itself (only when the installer was used).
func syncUninstallEntry() {
	if platform != "windows" {
		return
	}
	key := `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\CadieuxCreations`
	q := exec.Command("reg", "query", key, "/v", "DisplayVersion")
	hideConsole(q)
	out, err := q.CombinedOutput()
	if err != nil || strings.Contains(string(out), Version) {
		return
	}
	c := exec.Command("reg", "add", key, "/v", "DisplayVersion", "/t", "REG_SZ", "/d", Version, "/f")
	hideConsole(c)
	_ = c.Run()
}

func cleanupAfterSelfUpdate() {
	if self, err := os.Executable(); err == nil {
		_ = os.Remove(self + ".old")
	}
}

// systemNotify shows a desktop notification. The launcher's own window can't
// show web notifications, so the launcher asks the system to.
func systemNotify(title, text string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		q := func(v string) string { return "'" + strings.ReplaceAll(v, "'", "''") + "'" }
		ps := `Add-Type -AssemblyName System.Windows.Forms, System.Drawing; ` +
			`$n = New-Object System.Windows.Forms.NotifyIcon; ` +
			`$n.Icon = [System.Drawing.Icon]::ExtractAssociatedIcon((Get-Process -Id ` + strconv.Itoa(os.Getpid()) + `).Path); ` +
			`$n.Visible = $true; $n.ShowBalloonTip(6000, ` + q(title) + `, ` + q(text) + `, 'None'); Start-Sleep -Seconds 7; $n.Dispose()`
		cmd = exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", ps)
	case "linux":
		cmd = exec.Command("notify-send", "--app-name="+title, "--icon=cadieux-games", title, text)
	default:
		return
	}
	hideConsole(cmd)
	if cmd.Start() == nil {
		go cmd.Wait()
	}
}
