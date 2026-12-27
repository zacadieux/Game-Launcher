package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// splitArgs splits launch options like a shell would, keeping quoted parts together.
func splitArgs(s string) []string {
	var out []string
	var cur strings.Builder
	var quote rune
	has := false
	for _, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote, has = r, true
		case r == ' ' || r == '\t':
			if cur.Len() > 0 || has {
				out = append(out, cur.String())
				cur.Reset()
				has = false
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 || has {
		out = append(out, cur.String())
	}
	return out
}

func (a *App) logPath(id string) string { return filepath.Join(a.dataDir, "logs", id+".log") }

func (a *App) play(id string) error {
	a.mu.Lock()
	if a.running[id] != nil || a.launching[id] {
		a.mu.Unlock()
		return errors.New("already running")
	}
	if j := a.jobs[id]; j != nil && (j.Phase == "Downloading" || j.Phase == "Installing") {
		a.mu.Unlock()
		return errors.New("wait for the update to finish")
	}
	g := a.gs(id)
	var exe, webURL string
	viaWSL := ""
	if cg, ok := a.catGame(id); ok && cg.Kind == "app" {
		exe = detectApp(cg)
		if p := a.wsl.apps[id]; p != "" && (exe == "" || g.UseWSL) {
			exe, viaWSL = "", p // the Ubuntu copy, through WSL
		}
		if exe == "" && viaWSL == "" {
			if !strings.HasPrefix(cg.URL, "https://") {
				a.mu.Unlock()
				return errors.New("it isn't installed on this computer")
			}
			a.countLaunchLocked(g)
			a.mu.Unlock()
			openWindow(a.dataDir, cg.URL, true) // the online version
			return nil
		}
	} else if lg, i := a.localGame(id); i >= 0 {
		if lg.Kind == "web" {
			webURL = a.gameOrigin(id) + "/play/" + id + "/"
		} else {
			exe = lg.Path
		}
	} else {
		if g.Installed == nil {
			a.mu.Unlock()
			return errors.New("not installed")
		}
		if g.Installed.Kind == "web" {
			entry := g.Installed.Entry
			if strings.EqualFold(entry, "index.html") {
				entry = ""
			}
			webURL = a.gameOrigin(id) + "/play/" + id + "/" + entry
		} else {
			exe = filepath.Join(a.gamesDir, id, filepath.FromSlash(g.Installed.Exec))
			if filepath.IsAbs(g.Installed.Exec) {
				exe = g.Installed.Exec // installed system-wide
			}
		}
	}
	args := splitArgs(g.Args)
	if cg, ok := a.catGame(id); ok && cg.Kind == "app" && len(cg.LaunchArgs) > 0 {
		args = append(append([]string(nil), cg.LaunchArgs...), args...)
	}
	if webURL != "" {
		// two copies of a browser game would overwrite each other's saves
		if s := a.web[id]; (s != nil && time.Since(s.last) < 30*time.Second) || time.Since(a.webOpened[id]) < 8*time.Second {
			a.mu.Unlock()
			return errors.New("it's already open")
		}
		a.webOpened[id] = time.Now()
		a.countLaunchLocked(g)
		a.mu.Unlock()
		openWindow(a.dataDir, webURL, true)
		return nil
	}
	// a second click while it starts mustn't start it twice
	a.launching[id] = true
	a.mu.Unlock()
	started := false
	defer func() {
		a.mu.Lock()
		delete(a.launching, id)
		if started {
			a.countLaunchLocked(a.gs(id))
		}
		a.mu.Unlock()
	}()

	if viaWSL == "" {
		if _, err := os.Stat(exe); err != nil {
			return errors.New("the game's files are missing; use Repair in Options")
		}
	}
	// Windows shortcuts and links can't be run directly; hand them to Windows
	if platform == "windows" {
		switch strings.ToLower(filepath.Ext(exe)) {
		case ".lnk", ".url":
			openPath(exe)
			started = true
			return nil
		}
	}
	cmd := exec.Command(exe, args...)
	if viaWSL != "" {
		cmd = exec.Command(wslExe(), append([]string{"-e", viaWSL}, args...)...)
		exe = viaWSL
	}
	if platform == "windows" {
		switch strings.ToLower(filepath.Ext(exe)) {
		case ".bat", ".cmd":
			cmd = exec.Command("cmd", append([]string{"/c", exe}, args...)...)
		}
	}
	cmd.Dir = filepath.Dir(exe)
	logf, _ := os.Create(a.logPath(id))
	if logf != nil {
		fmt.Fprintf(logf, "# %s %s %s\n", time.Now().Format(time.RFC3339), exe, strings.Join(args, " "))
		cmd.Stdout, cmd.Stderr = logf, logf
	}
	hideConsole(cmd)
	if err := cmd.Start(); err != nil {
		if logf != nil {
			logf.Close()
		}
		return fmt.Errorf("couldn't start the game: %v", err)
	}
	started = true
	a.mu.Lock()
	a.running[id] = cmd
	a.startedAt[id] = time.Now()
	a.mu.Unlock()
	go func() {
		err := cmd.Wait()
		if logf != nil {
			logf.Close()
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		ran := time.Since(a.startedAt[id])
		g := a.gs(id)
		g.PlaytimeSec += int64(ran.Seconds())
		g.LastPlayed = time.Now().Unix()
		delete(a.running, id)
		delete(a.startedAt, id)
		var ee *exec.ExitError
		stopped := a.stopped[id]
		delete(a.stopped, id)
		if stopped {
			g.LastCrash = nil // the player pressed Stop game
		} else if err != nil {
			code := -1
			if errors.As(err, &ee) {
				code = ee.ExitCode()
			}
			g.LastCrash = &Crash{At: time.Now().Unix(), Code: code, Tail: tailFile(a.logPath(id), 14)}
			a.emitLocked("crash", id, a.titleOf(id)+" closed unexpectedly")
		} else {
			g.LastCrash = nil
		}
		a.saveLocked()
		a.updateAfterCloseLocked(id)
	}()
	return nil
}

func (a *App) countLaunchLocked(g *GameState) {
	g.LastPlayed = time.Now().Unix()
	g.Launches++
	a.saveLocked()
}

// tailFile returns the last lines of a log, reading only its end: a chatty
// game's log can be very large.
func tailFile(p string, lines int) string {
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && st.Size() > 64<<10 {
		_, _ = f.Seek(-64<<10, io.SeekEnd)
	}
	b, err := io.ReadAll(io.LimitReader(f, 64<<10))
	if err != nil {
		return ""
	}
	ls := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	var keep []string
	for _, l := range ls {
		if !strings.HasPrefix(l, "# ") {
			keep = append(keep, l)
		}
	}
	if len(keep) > lines {
		keep = keep[len(keep)-lines:]
	}
	return strings.Join(keep, "\n")
}
