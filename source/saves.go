package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Save keeping for browser games.
//
// Each browser game opens at its own address, http://<id>.localhost:<port>,
// so it gets its own browser storage instead of sharing one 5 MB space with
// every other game. The script the launcher adds to game pages copies the
// game's storage to saves/<id>.json while it plays, keeps the copy before
// that as <id>.prev.json, and puts a save back before the game starts if
// the browser's copy is ever empty (a reset profile, a new computer).

func (a *App) savesDir() string { return filepath.Join(a.dataDir, "saves") }

func (a *App) gameOrigin(id string) string { return fmt.Sprintf("http://%s.localhost:%d", id, a.port) }

// fromGame reports whether a request really comes from the game's own page.
// Origin can't be faked by another website, so it's what keeps them out.
func (a *App) fromGame(r *http.Request, id string, allowShared bool) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		// same-origin GETs may carry no Origin; browsers mark where they came from
		s := r.Header.Get("Sec-Fetch-Site")
		host := strings.SplitN(r.Host, ":", 2)[0]
		return (s == "" || s == "same-origin") && (host == id+".localhost" || (allowShared && host == "127.0.0.1"))
	}
	return o == a.gameOrigin(id) || (allowShared && o == a.baseURL)
}

type saveInfo struct {
	At, Bytes int64
	Prev      bool
}

func (a *App) saveInfo(id string) saveInfo {
	var si saveInfo
	if st, err := os.Stat(filepath.Join(a.savesDir(), id+".json")); err == nil {
		si.At, si.Bytes = st.ModTime().Unix(), st.Size()
	}
	if _, err := os.Stat(filepath.Join(a.savesDir(), id+".prev.json")); err == nil {
		si.Prev = true
	}
	return si
}

// handleSaves: GET hands a backup to a starting game when it needs one;
// POST stores the game's current storage.
func (a *App) handleSaves(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/__saves/")
	if !idRe.MatchString(id) || !a.fromGame(r, id, false) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	dir := a.savesDir()
	_ = os.MkdirAll(dir, 0o755)
	cur := filepath.Join(dir, id+".json")
	pending := filepath.Join(dir, id+".restore")
	w.Header().Set("Cache-Control", "no-store")
	switch r.Method {
	case "GET":
		_, restore := os.Stat(pending)
		want := restore == nil || r.URL.Query().Get("empty") == "1"
		b, err := os.ReadFile(cur)
		if !want || err != nil || !json.Valid(b) {
			writeJSON(w, map[string]any{})
			return
		}
		_ = os.Remove(pending)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"data":%s}`, b)
	case "POST":
		b, err := io.ReadAll(io.LimitReader(r.Body, 24<<20))
		if err != nil {
			http.Error(w, "read", 400)
			return
		}
		var m map[string]string
		if json.Unmarshal(b, &m) != nil {
			http.Error(w, "bad save", 400)
			return
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		if err := writeSave(dir, id, b); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.WriteHeader(204)
	default:
		http.Error(w, "method", http.StatusMethodNotAllowed)
	}
}

// writeSave keeps the newest save and, as a fallback, an older one: the old
// copy is kept when it is 10+ minutes old or the new save is much smaller
// (a game reset, or a save that went wrong).
func writeSave(dir, id string, b []byte) error {
	cur := filepath.Join(dir, id+".json")
	prev := filepath.Join(dir, id+".prev.json")
	if old, err := os.ReadFile(cur); err == nil {
		if string(old) == string(b) {
			return nil
		}
		st, _ := os.Stat(cur)
		pst, perr := os.Stat(prev)
		older := perr != nil || time.Since(pst.ModTime()) > 10*time.Minute
		shrank := len(b) < len(old)/2
		if (older || shrank) && st != nil && len(old) > 2 {
			_ = os.WriteFile(prev, old, 0o644)
		}
	}
	tmp := cur + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return renameRetry(tmp, cur)
}

// restoreSaves makes the game load a backup the next time it starts.
// With previous, the older backup is used (the current one is kept aside).
func (a *App) restoreSaves(id string, previous bool) error {
	dir := a.savesDir()
	cur := filepath.Join(dir, id+".json")
	if previous {
		prev := filepath.Join(dir, id+".prev.json")
		b, err := os.ReadFile(prev)
		if err != nil {
			return fmt.Errorf("there's no older backup")
		}
		if old, err := os.ReadFile(cur); err == nil {
			_ = os.WriteFile(filepath.Join(dir, id+".before-restore.json"), old, 0o644)
		}
		if err := os.WriteFile(cur, b, 0o644); err != nil {
			return err
		}
	} else if _, err := os.Stat(cur); err != nil {
		return fmt.Errorf("there's no backup yet; play the game once and it makes one")
	}
	return os.WriteFile(filepath.Join(dir, id+".restore"), []byte("1"), 0o644)
}

// The launcher window used to share its address with every browser game, so
// their saves are in its storage. The window sends them here once; each key
// goes to the game whose files mention it.
var launcherKeys = map[string]bool{"selected": true, "shelf": true, "filter": true, "sort": true}

func (a *App) adoptLegacySaves(all map[string]string) (map[string]int, error) {
	dir := a.savesDir()
	_ = os.MkdirAll(dir, 0o755)
	if b, err := json.Marshal(all); err == nil {
		_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("_shared-before-%s.json", time.Now().Format("20060102-150405"))), b, 0o644)
	}
	a.mu.Lock()
	var ids []string
	for id, g := range a.store.Games {
		if g.Installed != nil && g.Installed.Kind == "web" {
			ids = append(ids, id)
		}
	}
	for _, lg := range a.store.Local {
		if lg.Kind == "web" {
			ids = append(ids, lg.ID)
		}
	}
	a.mu.Unlock()

	counts := map[string]int{}
	for _, id := range ids {
		text := gameText(filepath.Join(a.gamesDir, id))
		mine := map[string]string{}
		for k, v := range all {
			if launcherKeys[k] || strings.HasPrefix(k, "selected-") {
				continue
			}
			if mentions(text, k) {
				mine[k] = v
			}
		}
		if len(mine) == 0 {
			continue
		}
		cur := filepath.Join(dir, id+".json")
		existing := map[string]string{}
		if b, err := os.ReadFile(cur); err == nil {
			_ = json.Unmarshal(b, &existing)
		}
		for k, v := range mine {
			if _, ok := existing[k]; !ok { // a newer save from the game's own address wins
				existing[k] = v
			}
		}
		b, _ := json.Marshal(existing)
		a.mu.Lock()
		err := writeSave(dir, id, b)
		a.mu.Unlock()
		if err != nil {
			return counts, err
		}
		counts[id] = len(mine)
	}
	a.mu.Lock()
	a.store.SavesMoved = true
	a.saveLocked()
	a.mu.Unlock()
	return counts, nil
}

// gameText is the game's own code (not bundled libraries), for finding which
// storage keys it uses.
func gameText(root string) string {
	var sb strings.Builder
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if d.Name() == "vendor" || d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		low := strings.ToLower(d.Name())
		if !(strings.HasSuffix(low, ".js") || strings.HasSuffix(low, ".html") || strings.HasSuffix(low, ".htm") || strings.HasSuffix(low, ".mjs")) {
			return nil
		}
		if info, err := d.Info(); err == nil && info.Size() < 8<<20 && sb.Len() < 40<<20 {
			if b, err := os.ReadFile(p); err == nil {
				sb.Write(b)
				sb.WriteByte('\n')
			}
		}
		return nil
	})
	return sb.String()
}

// mentions reports whether code contains the key as a quoted string, or as
// the fixed start of a quoted string (keys built like "name-" + level).
func mentions(text, key string) bool {
	for _, q := range []string{`'`, `"`, "`"} {
		if strings.Contains(text, q+key+q) {
			return true
		}
	}
	if m := keyStem.FindStringSubmatch(key); m != nil && len(m[1]) >= 5 {
		for _, q := range []string{`'`, `"`, "`"} {
			if strings.Contains(text, q+m[1]) {
				return true
			}
		}
	}
	return false
}

var keyStem = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9_.-]*?[_.-])[A-Za-z0-9]+$`)
