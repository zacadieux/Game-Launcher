package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

var errNotPublished = errors.New("not published yet")

// remote catalog wins for games it lists; built-in games it doesn't list stay.
func mergeCatalog(base, remote Catalog) Catalog {
	out := remote
	if out.Launcher.Feed == "" {
		out.Launcher = base.Launcher
	}
	seen := map[string]bool{}
	for _, g := range remote.Games {
		seen[g.ID] = true
	}
	for _, g := range base.Games {
		if !seen[g.ID] {
			out.Games = append(out.Games, g)
		}
	}
	return out
}

func (a *App) getJSON(ctx context.Context, u string, v any) error {
	req, err := newRequest(ctx, u)
	if err != nil {
		return err
	}
	req.Header.Set("Cache-Control", "no-cache")
	resp, err := a.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		return errNotPublished
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("server said %s", resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(v)
}

func (a *App) refresh() {
	a.mu.Lock()
	if a.refreshing {
		a.mu.Unlock()
		return
	}
	a.refreshing = true
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.refreshing = false
		a.mu.Unlock()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	var remote Catalog
	catErr := a.getJSON(ctx, catalogURL, &remote)
	if catErr == nil && len(remote.Games) > 0 {
		var builtin Catalog
		_ = json.Unmarshal(builtinCatalog, &builtin)
		merged := mergeCatalog(builtin, remote)
		a.mu.Lock()
		a.catalog = merged
		a.mu.Unlock()
		if b, err := json.Marshal(remote); err == nil {
			_ = os.WriteFile(filepath.Join(a.dataDir, "catalog-cache.json"), b, 0o644)
		}
	}

	a.mu.Lock()
	games := append([]CatGame(nil), a.catalog.Games...)
	lfeed := a.catalog.Launcher.Feed
	a.mu.Unlock()

	var wg sync.WaitGroup
	var reached, tried int
	var cmu sync.Mutex
	for _, g := range games {
		if g.Feed == "" {
			continue
		}
		wg.Add(1)
		go func(g CatGame) {
			defer wg.Done()
			var f Feed
			err := a.getJSON(ctx, g.Feed, &f)
			cmu.Lock()
			tried++
			if err == nil || errors.Is(err, errNotPublished) {
				reached++
			}
			cmu.Unlock()
			a.mu.Lock()
			defer a.mu.Unlock()
			if err != nil {
				if errors.Is(err, errNotPublished) {
					delete(a.feeds, g.ID)
				}
				a.feedErr[g.ID] = err.Error()
				return
			}
			f.FeedURL = g.Feed
			a.feeds[g.ID] = &f
			delete(a.feedErr, g.ID)
			a.recordChangeLocked(g.ID, &f)
		}(g)
	}
	if lfeed != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var f Feed
			if a.getJSON(ctx, lfeed, &f) == nil {
				f.FeedURL = lfeed
				a.mu.Lock()
				a.launcher = &f
				a.mu.Unlock()
			}
		}()
	}
	wg.Wait()

	a.mu.Lock()
	a.refreshed = time.Now()
	a.offline = tried > 0 && reached == 0
	if b, err := json.Marshal(a.feeds); err == nil {
		_ = os.WriteFile(filepath.Join(a.dataDir, "feeds-cache.json"), b, 0o644)
	}
	var toUpdate []string
	for id, g := range a.store.Games {
		if g.Installed != nil && a.wantsAutoUpdateLocked(id) && a.updateAvailableLocked(id) && !a.busyLocked(id) && a.jobs[id] == nil {
			toUpdate = append(toUpdate, id)
		}
	}
	a.saveLocked()
	a.mu.Unlock()
	go a.checkWSL(false)
	for _, id := range toUpdate {
		a.enqueue(id)
	}
}

// Keep a short history of the versions this launcher has seen, so the
// Changes tab shows more than the newest notes.
func (a *App) recordChangeLocked(id string, f *Feed) {
	if f.Version == "" {
		return
	}
	g := a.gs(id)
	for _, c := range g.History {
		if c.Version == f.Version {
			return
		}
	}
	g.History = append([]Change{{Version: f.Version, Notes: f.Notes, Seen: time.Now().Unix()}}, g.History...)
	if len(g.History) > 40 {
		g.History = g.History[:40]
	}
}

func (a *App) wantsAutoUpdateLocked(id string) bool {
	g := a.store.Games[id]
	if g != nil {
		switch g.AutoUpdate {
		case "on":
			return true
		case "off":
			return false
		}
	}
	return a.store.Settings.AutoUpdate
}

// pick the file for this computer: a native build first, else the browser build.
func pickFile(f *Feed) (*FeedFile, string) { return pickFileFor(f, "") }

// pickGameLocked picks a game's build, honouring the player's "play in browser" choice.
func (a *App) pickGameLocked(id string, f *Feed) (*FeedFile, string) {
	pref := ""
	if g := a.store.Games[id]; g != nil {
		pref = g.PlayIn
	}
	return pickFileFor(f, pref)
}

func hasWeb(f *Feed) bool    { return f != nil && f.Web != nil && (f.Web.File != "" || f.Web.URL != "") }
func hasNative(f *Feed) bool { ff, k := pickFileFor(f, ""); return ff != nil && k == "native" }

func pickFileFor(f *Feed, pref string) (*FeedFile, string) {
	if f == nil {
		return nil, ""
	}
	if pref == "browser" && hasWeb(f) {
		return f.Web, "web"
	}
	var native *FeedFile
	switch platform {
	case "linux":
		native = f.Linux
		if (native == nil || (native.File == "" && native.URL == "")) && f.LinuxSystem != nil {
			c := *f.LinuxSystem // a copy: the feed itself is shared
			c.Install = "system"
			native = &c
		}
	case "windows":
		native = f.Windows
	case "mac":
		native = f.Mac
	}
	if native != nil && (native.File != "" || native.URL != "") {
		return native, "native"
	}
	if f.Web != nil && (f.Web.File != "" || f.Web.URL != "") {
		return f.Web, "web"
	}
	return nil, ""
}

func fileURL(f *Feed, ff *FeedFile) (string, error) {
	if ff.URL != "" {
		return ff.URL, nil
	}
	base := f.Base
	if base == "" {
		u, err := url.Parse(f.FeedURL)
		if err != nil {
			return "", err
		}
		u.Path = path.Dir(u.Path)
		u.RawQuery = ""
		base = u.String()
	}
	return strings.TrimRight(base, "/") + "/" + url.PathEscape(ff.File), nil
}

func newer(f *Feed, in *Installed) bool {
	if f == nil || in == nil {
		return false
	}
	if f.Build > 0 && in.Build > 0 {
		return f.Build > in.Build
	}
	return compareVersions(f.Version, in.Version) > 0
}

func compareVersions(a, b string) int {
	pa := strings.FieldsFunc(a, func(r rune) bool { return r == '.' || r == '-' })
	pb := strings.FieldsFunc(b, func(r rune) bool { return r == '.' || r == '-' })
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			if x > y {
				return 1
			}
			return -1
		}
	}
	return 0
}

func (a *App) updateAvailableLocked(id string) bool {
	g := a.store.Games[id]
	if g == nil || g.Installed == nil {
		return false
	}
	f := a.feeds[id]
	ff, kind := a.pickGameLocked(id, f)
	if ff == nil {
		return false
	}
	// a browser build installed but a native build now exists (or the other way round,
	// after the player switches) counts as an update
	if kind != g.Installed.Kind {
		return true
	}
	return newer(f, g.Installed)
}
