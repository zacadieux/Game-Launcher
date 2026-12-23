package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// On Windows, a program that only has an Ubuntu version, or whose Windows
// version won't install, can still run through WSL (Windows Subsystem for
// Linux), which shows Linux apps in their own Windows windows. The launcher
// looks for the Ubuntu copy inside WSL, can install a .deb into it, and opens
// the program with `wsl.exe -e <path>`.

type wslState struct {
	checked   bool
	available bool
	apps      map[string]string // app id -> path inside Ubuntu
	checking  bool
}

// wslEnabled: WSL only exists on Windows. CADIEUX_GAMES_FAKE_WSL points at a
// stand-in wsl.exe so this can be tested elsewhere.
func wslEnabled() bool { return platform == "windows" || os.Getenv("CADIEUX_GAMES_FAKE_WSL") != "" }

func wslExe() string {
	if p := os.Getenv("CADIEUX_GAMES_FAKE_WSL"); p != "" {
		return p
	}
	return "wsl.exe"
}

func wslCommand(ctx context.Context, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, wslExe(), args...)
	hideConsole(c)
	return c
}

var safeLinuxPath = regexp.MustCompile(`^/[A-Za-z0-9._/+-]+$`)

// checkWSL looks for WSL and for each app's Ubuntu copy inside it. It runs in
// the background because starting WSL can take a few seconds.
func (a *App) checkWSL(force bool) {
	if !wslEnabled() {
		return
	}
	a.mu.Lock()
	if a.wsl.checking {
		a.mu.Unlock()
		return
	}
	a.wsl.checking = true
	// Looking inside WSL starts its Linux system, so only look for apps with no
	// working Windows copy, or that the player switched to WSL, unless asked.
	var apps []CatGame
	for _, cg := range a.catalog.Games {
		if cg.Kind != "app" || len(cg.Detect["linux"]) == 0 {
			continue
		}
		g := a.store.Games[cg.ID]
		if force || detectApp(cg) == "" || (g != nil && g.UseWSL) {
			apps = append(apps, cg)
		}
	}
	prev := a.wsl.apps
	a.mu.Unlock()

	found := map[string]string{}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	// listing installed Linux systems doesn't start one (the output is UTF-16)
	list, _ := wslCommand(ctx, "-l", "-q").Output()
	ok := strings.TrimSpace(strings.ReplaceAll(string(list), "\x00", "")) != ""
	if ok && len(apps) > 0 {
		for _, cg := range apps {
			var paths []string
			for _, p := range cg.Detect["linux"] {
				if safeLinuxPath.MatchString(p) {
					paths = append(paths, p)
				}
			}
			if len(paths) == 0 {
				continue
			}
			script := `for p in "$@"; do if [ -x "$p" ]; then echo "$p"; exit 0; fi; done; exit 1`
			out, err := wslCommand(ctx, append([]string{"-e", "sh", "-c", script, "sh"}, paths...)...).Output()
			if err == nil {
				if p := strings.TrimSpace(string(out)); safeLinuxPath.MatchString(p) {
					found[cg.ID] = p
				}
			}
		}
	}
	// keep earlier finds for apps not looked at this time
	for id, p := range prev {
		if _, looked := found[id]; !looked && !contains(apps, id) {
			found[id] = p
		}
	}
	a.mu.Lock()
	a.wsl = wslState{checked: true, available: ok, apps: found}
	a.mu.Unlock()
}

func contains(list []CatGame, id string) bool {
	for _, c := range list {
		if c.ID == id {
			return true
		}
	}
	return false
}

// installDebInWSL installs a .deb the player chose into WSL's Ubuntu.
func (a *App) installDebInWSL(id string, r *http.Request) error {
	if !wslEnabled() {
		return errors.New("WSL is only on Windows")
	}
	if err := r.ParseMultipartForm(1 << 30); err != nil {
		return err
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		return errors.New("choose the program's .deb file")
	}
	defer f.Close()
	if !strings.HasSuffix(strings.ToLower(hdr.Filename), ".deb") {
		return errors.New("that isn't a .deb file; pick the Ubuntu package (it ends in .deb)")
	}
	dl := filepath.Join(a.dataDir, "downloads")
	_ = os.MkdirAll(dl, 0o755)
	dst := filepath.Join(dl, "wsl-"+id+".deb")
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, f); err != nil {
		out.Close()
		return err
	}
	out.Close()

	a.mu.Lock()
	if j := a.jobs[id]; j != nil && j.Phase != "Failed" && j.Phase != "Paused" {
		a.mu.Unlock()
		return errors.New("already busy with this program")
	}
	a.jobs[id] = &Job{Phase: "Installing"}
	a.mu.Unlock()

	go func() {
		defer os.Remove(dst)
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
		defer cancel()
		// as root inside WSL (no password needed there); apt fetches anything it depends on
		script := `p=$(wslpath -a "$1") || exit 3; export DEBIAN_FRONTEND=noninteractive; apt-get update -qq >/dev/null 2>&1; apt-get install -y "$p"`
		var buf bytes.Buffer
		c := wslCommand(ctx, "-u", "root", "-e", "sh", "-c", script, "sh", dst)
		c.Stdout, c.Stderr = &buf, &buf
		err := c.Run()
		a.checkWSL(true)
		a.mu.Lock()
		defer a.mu.Unlock()
		if err != nil {
			msg := strings.TrimSpace(tailText(buf.String(), 3))
			if msg == "" {
				msg = err.Error()
			}
			log.Printf("wsl install %s: %v\n%s", id, err, buf.String())
			a.jobs[id] = &Job{Phase: "Failed", Err: "Installing the Ubuntu version failed: " + msg}
			return
		}
		delete(a.jobs, id)
		a.emitLocked("installed", id, a.titleOf(id)+" (Ubuntu version) is ready to open")
	}()
	return nil
}

// setupWSL starts Windows' own WSL installer; Windows asks for permission.
func setupWSL() error {
	if platform != "windows" {
		return errors.New("WSL is only on Windows")
	}
	c := exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command",
		"Start-Process -FilePath wsl.exe -ArgumentList '--install','-d','Ubuntu' -Verb RunAs")
	hideConsole(c)
	if out, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("couldn't start the WSL installer: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

func tailText(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
