package main

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Browser games run in their own window, so the launcher can't watch a
// process. Instead every game page it serves gets a tiny script that checks in
// every 20 seconds while the game is visible. That gives browser games play
// time and a "Playing" state, keeps the launcher running while one is open,
// and stops updates from swapping files out from under a game in use.

type webSession struct {
	started time.Time
	last    time.Time
	saved   time.Time
}

const sessionJS = `(() => {
  const id = new URL(document.currentScript.src).searchParams.get('g');
  const beat = (end) => { try { navigator.sendBeacon('/__session/' + id + (end ? '?end=1' : '')); } catch (e) {} };
  beat();
  setInterval(() => { if (!document.hidden) beat(); }, 20000);
  document.addEventListener('visibilitychange', () => { if (!document.hidden) beat(); });
  addEventListener('pagehide', () => beat(true));

  // save keeping: only on the game's own address, where storage is its alone
  if (location.hostname !== id + '.localhost') return;
  let ls; try { ls = window.localStorage; } catch (e) { return; }
  try {
    // before the game runs: put a backup back if the browser has none (or one was asked for)
    const x = new XMLHttpRequest();
    x.open('GET', '/__saves/' + id + '?empty=' + (ls.length ? 0 : 1), false);
    x.send();
    if (x.status === 200) {
      const r = JSON.parse(x.responseText || '{}');
      if (r.data) { ls.clear(); for (const k of Object.keys(r.data)) ls.setItem(k, r.data[k]); }
    }
  } catch (e) {}
  const snap = () => { const o = {}; for (let i = 0; i < ls.length; i++) { const k = ls.key(i); o[k] = ls.getItem(k); } return JSON.stringify(o); };
  let last = snap(), dirty = !!ls.length;
  const P = Storage.prototype;
  for (const m of ['setItem', 'removeItem', 'clear']) {
    const f = P[m];
    P[m] = function () { const r = f.apply(this, arguments); if (this === ls) dirty = true; return r; };
  }
  const push = () => {
    if (!dirty) return;
    dirty = false;
    const s = snap();
    if (s === last) return;
    last = s;
    try { fetch('/__saves/' + id, { method: 'POST', body: s, keepalive: s.length < 60000, headers: { 'Content-Type': 'application/json' } }); } catch (e) {}
  };
  setInterval(push, 15000);
  document.addEventListener('visibilitychange', () => { if (document.hidden) push(); });
  addEventListener('pagehide', push);
})();`

// busyLocked reports whether a game is open right now, native or browser.
func (a *App) busyLocked(id string) bool {
	return a.running[id] != nil || a.web[id] != nil || a.launching[id]
}

func (a *App) serveSessionJS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write([]byte(sessionJS))
}

// handleBeat records a check-in from an open browser game.
func (a *App) handleBeat(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/__session/")
	if r.Method != "POST" || !idRe.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	if !a.fromGame(r, id, true) { // other websites can't add play time
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	end := r.URL.Query().Get("end") != ""
	now := time.Now()
	a.mu.Lock()
	defer a.mu.Unlock()
	known := false
	if g := a.store.Games[id]; g != nil && g.Installed != nil && g.Installed.Kind == "web" {
		known = true
	} else if lg, i := a.localGame(id); i >= 0 && lg.Kind == "web" {
		known = true
	}
	if !known {
		w.WriteHeader(204)
		return
	}
	s := a.web[id]
	if s == nil && !end {
		s = &webSession{started: now, last: now, saved: now}
		a.web[id] = s
		a.gs(id).LastPlayed = now.Unix()
	} else if s != nil {
		// count the time since the last check-in, but never more than one
		// missed beat's worth (a sleeping computer shouldn't add hours)
		gap := now.Sub(s.last)
		if gap > 45*time.Second {
			gap = 20 * time.Second
		}
		a.gs(id).PlaytimeSec += int64(gap.Seconds())
		a.gs(id).LastPlayed = now.Unix()
		s.last = now
	}
	if end && s != nil {
		a.endWebLocked(id)
	} else if s != nil && now.Sub(s.saved) > 2*time.Minute {
		s.saved = now
		a.saveLocked()
	}
	w.WriteHeader(204)
}

// endWebLocked closes a browser game's session and installs a waiting update.
func (a *App) endWebLocked(id string) {
	if a.web[id] == nil {
		return
	}
	delete(a.web, id)
	a.saveLocked()
	a.updateAfterCloseLocked(id)
}

// sweepWebLocked ends sessions whose window stopped checking in.
func (a *App) sweepWebLocked() {
	for id, s := range a.web {
		if time.Since(s.last) > 60*time.Second {
			a.endWebLocked(id)
		}
	}
}

// updateAfterCloseLocked starts an update that was held back while the game was open.
func (a *App) updateAfterCloseLocked(id string) {
	if a.wantsAutoUpdateLocked(id) && a.updateAvailableLocked(id) && a.jobs[id] == nil {
		go a.enqueue(id)
	}
}

var headRe = regexp.MustCompile(`(?i)<head[^>]*>`)

// serveGameHTML sends a game page with the check-in script added.
func serveGameHTML(w http.ResponseWriter, r *http.Request, p, id string) bool {
	b, err := os.ReadFile(p)
	if err != nil {
		return false
	}
	tag := []byte(`<script src="/__session.js?g=` + id + `"></script>`)
	if loc := headRe.FindIndex(b); loc != nil {
		b = append(b[:loc[1]:loc[1]], append(tag, b[loc[1]:]...)...)
	} else {
		b = append(tag, b...)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, filepath.Base(p), time.Time{}, bytes.NewReader(b))
	return true
}
