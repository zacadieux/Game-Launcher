package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type GameView struct {
	ID              string   `json:"id"`
	Title           string   `json:"title"`
	Tagline         string   `json:"tagline"`
	Description     string   `json:"description"`
	Genre           string   `json:"genre"`
	Accent          string   `json:"accent"`
	Art             string   `json:"art"`
	Cover           string   `json:"cover,omitempty"`
	Local           bool     `json:"local"`
	Available       bool     `json:"available"`
	Kind            string   `json:"kind,omitempty"`
	LatestVersion   string   `json:"latestVersion,omitempty"`
	Notes           string   `json:"notes,omitempty"`
	Installed       bool     `json:"installed"`
	InstalledKind   string   `json:"installedKind,omitempty"`
	Version         string   `json:"version,omitempty"`
	InstalledAt     int64    `json:"installedAt,omitempty"`
	UpdateAvailable bool     `json:"updateAvailable"`
	Job             *Job     `json:"job,omitempty"`
	QueuePos        int      `json:"queuePos,omitempty"`
	Running         bool     `json:"running"`
	PlaytimeSec     int64    `json:"playtimeSec"`
	LastPlayed      int64    `json:"lastPlayed"`
	Launches        int      `json:"launches"`
	SizeBytes       int64    `json:"sizeBytes"`
	Args            string   `json:"args"`
	AutoUpdate      string   `json:"autoUpdate"`
	Favorite        bool     `json:"favorite"`
	History         []Change `json:"history,omitempty"`
	LastCrash       *Crash   `json:"lastCrash,omitempty"`
	FeedError       string   `json:"feedError,omitempty"`
	AppPath         string   `json:"appPath,omitempty"`
	AppPlatforms    []string `json:"appPlatforms,omitempty"`
	WSLPath         string   `json:"wslPath,omitempty"`
	UseWSL          bool     `json:"useWSL"`
	CanBrowser      bool     `json:"canBrowser"` // both a desktop and a browser build exist
	PlayIn          string   `json:"playIn"`
	ViaWSL          bool     `json:"viaWSL"`
	CanWSL          bool     `json:"canWSL"`
	SaveAt          int64    `json:"saveAt,omitempty"`
	SaveBytes       int64    `json:"saveBytes,omitempty"`
	SavePrev        bool     `json:"savePrev,omitempty"`
	Shelf           string   `json:"shelf"`
	URL             string   `json:"url,omitempty"`
}

// shelfFor says which shelf an entry sits on: the player's choice, else the
// catalog's (or the add dialog's) type, else Games.
func (a *App) shelfFor(id, typ string) string {
	if g := a.store.Games[id]; g != nil && (g.Shelf == "games" || g.Shelf == "programs") {
		return g.Shelf
	}
	if typ == "program" {
		return "programs"
	}
	return "games"
}

func (a *App) fillPlayer(v *GameView, id string) {
	si := a.saveInfo(id)
	v.SaveAt, v.SaveBytes, v.SavePrev = si.At, si.Bytes, si.Prev
	if g := a.store.Games[id]; g != nil {
		v.PlaytimeSec, v.LastPlayed, v.Launches = g.PlaytimeSec, g.LastPlayed, g.Launches
		v.SizeBytes, v.Args, v.AutoUpdate, v.Favorite = g.SizeBytes, g.Args, g.AutoUpdate, g.Favorite
		v.History, v.LastCrash = g.History, g.LastCrash
		if g.Installed != nil {
			v.Installed, v.Version, v.InstalledKind, v.InstalledAt = true, g.Installed.Version, g.Installed.Kind, g.Installed.InstalledAt
		}
	}
	v.Running = a.busyLocked(id)
	if s, ok := a.startedAt[id]; ok {
		v.PlaytimeSec += int64(time.Since(s).Seconds())
	}
	if j := a.jobs[id]; j != nil {
		jc := *j
		v.Job = &jc
		for i, q := range a.queue {
			if q == id {
				v.QueuePos = i + 1
			}
		}
	}
}

func (a *App) stateJSON(since int) map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	views := []GameView{}
	var total int64
	for _, cg := range a.catalog.Games {
		v := GameView{ID: cg.ID, Title: cg.Title, Tagline: cg.Tagline, Description: cg.Description,
			Genre: cg.Genre, Accent: cg.Accent, Art: cg.Art, Cover: cg.Cover}
		v.Shelf = a.shelfFor(cg.ID, cg.Type)
		if cg.Kind == "app" {
			path := detectAppCached(cg)
			v.Kind, v.AppPath, v.URL = "app", path, cg.URL
			for p := range cg.Detect {
				v.AppPlatforms = append(v.AppPlatforms, p)
			}
			if _, ok := cg.Detect["windows"]; !ok && cg.WindowsApp != nil {
				v.AppPlatforms = append(v.AppPlatforms, "windows")
			}
			sort.Strings(v.AppPlatforms)
			wp := a.wsl.apps[cg.ID]
			v.WSLPath, v.CanWSL = wp, wslEnabled() && len(cg.Detect["linux"]) > 0
			if g := a.store.Games[cg.ID]; g != nil {
				v.UseWSL = g.UseWSL
			}
			v.ViaWSL = wp != "" && (path == "" || v.UseWSL)
			v.Available = path != "" || wp != "" || strings.HasPrefix(cg.URL, "https://")
			a.fillPlayer(&v, cg.ID)
			v.Installed = path != "" || wp != ""
			v.InstalledKind = map[bool]string{true: "native", false: ""}[v.Installed]
			views = append(views, v)
			continue
		}
		f := a.feeds[cg.ID]
		if ff, kind := a.pickGameLocked(cg.ID, f); ff != nil {
			v.Available, v.Kind, v.LatestVersion, v.Notes = true, kind, f.Version, f.Notes
		}
		v.CanBrowser = hasWeb(f) && hasNative(f)
		if g := a.store.Games[cg.ID]; g != nil {
			v.PlayIn = g.PlayIn
		}
		v.FeedError = a.feedErr[cg.ID]
		a.fillPlayer(&v, cg.ID)
		v.UpdateAvailable = a.updateAvailableLocked(cg.ID)
		total += v.SizeBytes
		views = append(views, v)
	}
	for _, lg := range a.store.Local {
		v := GameView{ID: lg.ID, Title: lg.Title, Accent: lg.Accent, Local: true, Available: true,
			Installed: true, Kind: lg.Kind, Art: "local", Genre: "Added by you",
			Tagline: map[string]string{"web": "Browser game on this computer", "native": "Program on this computer"}[lg.Kind]}
		v.Shelf = a.shelfFor(lg.ID, lg.Type)
		if v.Shelf == "programs" {
			v.Genre = "Added by you"
		}
		a.fillPlayer(&v, lg.ID)
		v.Installed, v.InstalledKind = true, lg.Kind
		if lg.Kind == "native" {
			v.Description = lg.Path
		} else if v.SizeBytes == 0 {
			v.SizeBytes = a.localSize(lg.ID)
		}
		total += v.SizeBytes
		views = append(views, v)
	}
	var lu any
	if a.launcher != nil && compareVersions(a.launcher.Version, Version) > 0 {
		m := map[string]any{"version": a.launcher.Version, "notes": a.launcher.Notes}
		if ff, _ := pickFile(a.launcher); ff != nil {
			m["canInstall"] = true
		}
		if j := a.jobs[launcherJob]; j != nil {
			jc := *j
			m["job"] = &jc
		}
		lu = m
	}
	var evs []Event
	for _, e := range a.events {
		if e.Seq > since {
			evs = append(evs, e)
		}
	}
	return map[string]any{
		"version":         Version,
		"platform":        platformName(),
		"games":           views,
		"settings":        a.store.Settings,
		"launcherUpdate":  lu,
		"gamesDir":        a.gamesDir,
		"totalSize":       total,
		"refreshedAt":     a.refreshed.Unix(),
		"offline":         a.offline,
		"savesMoved":      a.store.SavesMoved,
		"wsl":             map[string]bool{"enabled": wslEnabled(), "checked": a.wsl.checked, "available": a.wsl.available},
		"events":          evs,
		"eventSeq":        a.eventSeq,
		"canStartOnLogin": platform == "linux" || platform == "windows",
		"nativeWindow":    nativeWindowAvailable,
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(400)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

var idRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

func (a *App) api(w http.ResponseWriter, r *http.Request) {
	// a custom header can't be sent cross-site without a CORS preflight,
	// which this server never approves, so web pages can't drive the launcher.
	if r.Header.Get("X-Launcher-Token") != a.token {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	a.mu.Lock()
	a.lastPing = time.Now()
	a.mu.Unlock()

	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/"), "/"), "/")
	action := parts[0]
	id := ""
	if len(parts) > 1 {
		id = parts[1]
		if !idRe.MatchString(id) {
			writeErr(w, errors.New("bad id"))
			return
		}
	}
	if action != "state" && r.Method != "POST" {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	ok := func() { writeJSON(w, map[string]bool{"ok": true}) }
	switch action {
	case "state":
		// a window opening after a long gap gets fresh update info
		a.mu.Lock()
		stale := time.Since(a.refreshed) > 20*time.Minute && !a.refreshing
		a.mu.Unlock()
		if stale {
			go a.refresh()
		}
		since, _ := strconv.Atoi(r.URL.Query().Get("since"))
		writeJSON(w, a.stateJSON(since))
	case "refresh":
		forgetDetected()
		a.refresh()
		writeJSON(w, a.stateJSON(1<<30))
	case "install", "repair":
		a.enqueue(id)
		ok()
	case "pause":
		a.pause(id)
		ok()
	case "resume":
		a.resume(id)
		ok()
	case "cancel":
		a.cancelJob(id)
		ok()
	case "launcher-update":
		a.enqueue(launcherJob)
		ok()
	case "launcher-cancel":
		a.cancelJob(launcherJob)
		ok()
	case "play":
		if err := a.play(id); err != nil {
			writeErr(w, err)
			return
		}
		ok()
	case "stop":
		a.mu.Lock()
		cmd := a.running[id]
		a.stopped[id] = cmd != nil
		a.mu.Unlock()
		if cmd != nil && cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		ok()
	case "uninstall":
		if err := a.uninstall(id); err != nil {
			writeErr(w, err)
			return
		}
		ok()
	case "folder":
		a.mu.Lock()
		p := a.gamesDir
		if id != "" {
			if lg, i := a.localGame(id); i >= 0 && lg.Kind == "native" {
				p = filepath.Dir(lg.Path)
			} else if g := a.store.Games[id]; g != nil && g.Installed != nil && filepath.IsAbs(g.Installed.Exec) {
				p = filepath.Dir(g.Installed.Exec)
				if r, err := filepath.EvalSymlinks(g.Installed.Exec); err == nil {
					p = filepath.Dir(r)
				}
			} else if _, err := os.Stat(filepath.Join(a.gamesDir, id)); err == nil {
				p = filepath.Join(a.gamesDir, id)
			}
		}
		a.mu.Unlock()
		_ = os.MkdirAll(p, 0o755)
		openPath(p)
		ok()
	case "log":
		p := a.logPath(id)
		if _, err := os.Stat(p); err != nil {
			writeErr(w, errors.New("this game hasn't written a log yet"))
			return
		}
		openPath(p)
		ok()
	case "settings":
		a.mu.Lock()
		prev := a.store.Settings
		a.mu.Unlock()
		s := prev // settings left out of the request stay as they are
		if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
			writeErr(w, err)
			return
		}
		if s.StartOnLogin != prev.StartOnLogin {
			if err := setStartOnLogin(s.StartOnLogin); err != nil {
				writeErr(w, err)
				return
			}
		}
		a.mu.Lock()
		a.store.Settings = s
		a.saveLocked()
		a.mu.Unlock()
		if s.AutoUpdate && !prev.AutoUpdate {
			go a.refresh()
		}
		ok()
	case "game":
		var body struct {
			Args       *string `json:"args"`
			AutoUpdate *string `json:"autoUpdate"`
			Favorite   *bool   `json:"favorite"`
			Shelf      *string `json:"shelf"`
			UseWSL     *bool   `json:"useWSL"`
			PlayIn     *string `json:"playIn"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, err)
			return
		}
		a.mu.Lock()
		g := a.gs(id)
		if body.Args != nil {
			g.Args = strings.TrimSpace(*body.Args)
		}
		if body.AutoUpdate != nil {
			switch *body.AutoUpdate {
			case "", "on", "off":
				g.AutoUpdate = *body.AutoUpdate
			}
		}
		if body.Favorite != nil {
			g.Favorite = *body.Favorite
		}
		if body.UseWSL != nil {
			g.UseWSL = *body.UseWSL
		}
		switchBuild := false
		if body.PlayIn != nil && (*body.PlayIn == "" || *body.PlayIn == "browser") && g.PlayIn != *body.PlayIn {
			g.PlayIn = *body.PlayIn
			switchBuild = g.Installed != nil // fetch the other build now
		}
		if body.Shelf != nil && (*body.Shelf == "games" || *body.Shelf == "programs" || *body.Shelf == "") {
			g.Shelf = *body.Shelf
		}
		a.saveLocked()
		a.mu.Unlock()
		if switchBuild {
			a.enqueue(id)
		}
		ok()
	case "add":
		nid, err := a.addLocal(r)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, map[string]string{"id": nid})
	case "window":
		// The page in the launcher's own window reports its size and screen:
		// remember them for next time, and shrink a window that's too big.
		var ws WindowSize
		if json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&ws) != nil || ws.W < 200 || ws.H < 200 {
			ok()
			return
		}
		mw, mh := ws.limit()
		fit := ws.W > mw || ws.H > mh
		if fit {
			ws.W, ws.H = min(ws.W, mw), min(ws.H, mh)
		}
		a.mu.Lock()
		a.store.Window = &ws
		a.saveLocked()
		a.mu.Unlock()
		if f := resizeWindow.Load(); fit && f != nil {
			(*f)(ws.W, ws.H)
		}
		ok()
	case "window-closed": // a second launcher's window onto this one closed
		a.windowClosed()
		ok()
	case "notify":
		var body struct{ Text string }
		_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body)
		if body.Text != "" {
			go systemNotify(appName, body.Text)
		}
		ok()
	case "open":
		var body struct{ URL string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		if strings.HasPrefix(body.URL, "https://") {
			openPath(body.URL)
		}
		ok()
	case "legacy-saves":
		var all map[string]string
		if err := json.NewDecoder(io.LimitReader(r.Body, 32<<20)).Decode(&all); err != nil {
			writeErr(w, err)
			return
		}
		counts, err := a.adoptLegacySaves(all)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, map[string]any{"moved": counts})
	case "restore-saves":
		var body struct{ Previous bool }
		_ = json.NewDecoder(r.Body).Decode(&body)
		a.mu.Lock()
		busy := a.busyLocked(id)
		a.mu.Unlock()
		if busy {
			writeErr(w, errors.New("close the game first, then restore"))
			return
		}
		if err := a.restoreSaves(id, body.Previous); err != nil {
			writeErr(w, err)
			return
		}
		ok()
	case "saves-folder":
		_ = os.MkdirAll(a.savesDir(), 0o755)
		openPath(a.savesDir())
		ok()
	case "wsl-install":
		defer forgetDetected()
		if err := a.installDebInWSL(id, r); err != nil {
			writeErr(w, err)
			return
		}
		ok()
	case "wsl-setup":
		if err := setupWSL(); err != nil {
			writeErr(w, err)
			return
		}
		a.mu.Lock()
		a.emitLocked("info", "", "Follow the WSL setup window. Restart Windows if it asks, open Ubuntu once from the Start menu to finish, then come back here.")
		a.mu.Unlock()
		ok()
	case "wsl-check":
		a.checkWSL(true)
		writeJSON(w, a.stateJSON(1<<30))
	case "ping":
		ok()
	case "quit":
		ok()
		go func() { time.Sleep(200 * time.Millisecond); os.Exit(0) }()
	default:
		http.NotFound(w, r)
	}
}

var (
	slugRe   = regexp.MustCompile(`[^a-z0-9]+`)
	accentRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

func (a *App) addLocal(r *http.Request) (string, error) {
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		return "", err
	}
	defer r.MultipartForm.RemoveAll() // big uploads are spooled to temp files
	title := strings.TrimSpace(r.FormValue("title"))
	exePath := strings.TrimSpace(strings.Trim(strings.TrimSpace(r.FormValue("path")), `"'`))
	accent := r.FormValue("accent")
	if !accentRe.MatchString(accent) {
		accent = "#d4a63a"
	}
	slugSrc := title
	if slugSrc == "" {
		slugSrc = filepath.Base(exePath)
		if fh := r.MultipartForm.File["file"]; len(fh) > 0 {
			slugSrc = fh[0].Filename
		}
		slugSrc = strings.TrimSuffix(slugSrc, filepath.Ext(slugSrc))
	}
	slug := strings.Trim(slugRe.ReplaceAllString(strings.ToLower(slugSrc), "-"), "-")
	if slug == "" {
		slug = "game"
	}
	if len(slug) > 40 {
		slug = strings.Trim(slug[:40], "-")
	}
	a.mu.Lock()
	id := "local-" + slug
	for n := 2; ; n++ {
		if _, i := a.localGame(id); i < 0 {
			break
		}
		id = fmt.Sprintf("local-%s-%d", slug, n)
	}
	a.mu.Unlock()

	lg := LocalGame{ID: id, Title: title, Accent: accent, Added: time.Now().Unix()}
	if r.FormValue("type") == "program" {
		lg.Type = "program"
	}
	if lg.Title == "" {
		lg.Title = slugSrc
	}
	dest := filepath.Join(a.gamesDir, id)
	if exePath != "" {
		if strings.HasPrefix(exePath, "~/") {
			if home, err := os.UserHomeDir(); err == nil {
				exePath = filepath.Join(home, exePath[2:])
			}
		}
		st, err := os.Stat(exePath)
		if err != nil || st.IsDir() {
			return "", errors.New("that file wasn't found on this computer")
		}
		low := strings.ToLower(exePath)
		if strings.HasSuffix(low, ".html") || strings.HasSuffix(low, ".htm") {
			if err := copyFile(exePath, filepath.Join(dest, "index.html"), 0o644); err != nil {
				return "", err
			}
			lg.Kind = "web"
		} else {
			lg.Kind, lg.Path = "native", exePath
		}
	} else {
		f, hdr, err := r.FormFile("file")
		if err != nil {
			return "", errors.New("choose a game file or type its path")
		}
		defer f.Close()
		_ = os.RemoveAll(dest)
		_ = os.MkdirAll(dest, 0o755)
		low := strings.ToLower(hdr.Filename)
		tmp := filepath.Join(a.dataDir, "downloads", id+"--upload")
		_ = os.MkdirAll(filepath.Dir(tmp), 0o755)
		out, err := os.Create(tmp)
		if err != nil {
			return "", err
		}
		_, err = io.Copy(out, f)
		out.Close()
		defer os.Remove(tmp)
		if err != nil {
			return "", err
		}
		switch {
		case strings.HasSuffix(low, ".html"), strings.HasSuffix(low, ".htm"):
			if err := copyFile(tmp, filepath.Join(dest, "index.html"), 0o644); err != nil {
				return "", err
			}
		case strings.HasSuffix(low, ".zip"):
			if err := unzip(tmp, dest); err != nil {
				return "", err
			}
			en, err := findEntry(dest, "")
			if err != nil {
				_ = os.RemoveAll(dest)
				return "", err
			}
			if en != "index.html" {
				// keep the play address simple: a small page that forwards to the real one
				_ = os.WriteFile(filepath.Join(dest, "index.html"),
					[]byte(`<!doctype html><meta http-equiv="refresh" content="0;url=`+en+`">`), 0o644)
			}
		default:
			_ = os.RemoveAll(dest)
			return "", errors.New("upload a .html or .zip browser game; for a program, type its path instead")
		}
		lg.Kind = "web"
	}
	a.mu.Lock()
	a.store.Local = append(a.store.Local, lg)
	if lg.Kind == "web" {
		a.gs(id).SizeBytes = dirSize(dest)
	}
	a.saveLocked()
	a.mu.Unlock()
	return id, nil
}

func (a *App) servePlay(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/play/")
	id, file, _ := strings.Cut(rest, "/")
	if !idRe.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	root := filepath.Join(a.gamesDir, id)
	if file == "" {
		file = "index.html"
	}
	p, err := safeJoin(root, path.Clean("/" + file)[1:])
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if low := strings.ToLower(p); strings.HasSuffix(low, ".html") || strings.HasSuffix(low, ".htm") {
		if serveGameHTML(w, r, p, id) {
			return
		}
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, p)
}

// localSize is the size of a game you added, measured once a minute at most
// rather than walking its folder on every status check.
func (a *App) localSize(id string) int64 {
	if a.sizeCache == nil {
		a.sizeCache = map[string]sizeHit{}
	}
	if h, ok := a.sizeCache[id]; ok && time.Since(h.at) < time.Minute {
		return h.n
	}
	n := dirSize(filepath.Join(a.gamesDir, id))
	a.sizeCache[id] = sizeHit{n, time.Now()}
	return n
}

type sizeHit struct {
	n  int64
	at time.Time
}
