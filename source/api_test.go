package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Saving one setting leaves the others alone.
func TestSettingsKeepUnsentFields(t *testing.T) {
	dir := t.TempDir()
	a := &App{dataDir: dir, token: "t", store: Store{Games: map[string]*GameState{},
		Settings: Settings{AutoUpdate: true, KeepRunning: true, Notify: true}}}
	req := httptest.NewRequest("POST", "/api/settings", strings.NewReader(`{"notify":false}`))
	req.Header.Set("X-Launcher-Token", "t")
	w := httptest.NewRecorder()
	a.api(w, req)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if s := a.store.Settings; !s.KeepRunning || !s.AutoUpdate || s.Notify {
		t.Fatalf("settings now %+v", s)
	}
}

// Removing a game moves its folder away at once and deletes it afterwards.
func TestTrash(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "game")
	os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
	os.WriteFile(filepath.Join(dir, "sub", "f"), []byte("x"), 0o644)
	if err := trash(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("folder still there")
	}
	for i := 0; i < 50; i++ {
		if m, _ := filepath.Glob(dir + ".removing-*"); len(m) == 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("removed folder wasn't deleted")
}

func TestWindowStartSize(t *testing.T) {
	for _, c := range []struct {
		ws   *WindowSize
		w, h int
	}{
		{nil, 1440, 900}, // first run
		{&WindowSize{W: 1200, H: 800}, 1200, 800},   // last size, screen unknown
		{&WindowSize{SW: 1366, SH: 728}, 1326, 638}, // laptop screen: default shrunk to fit
		{&WindowSize{W: 1100, H: 700, SW: 1920, SH: 1040}, 1100, 700},
		{&WindowSize{W: 50, H: 50, SW: 1920, SH: 1040}, 1440, 900}, // nonsense size ignored
	} {
		if w, h := c.ws.startSize(); w != c.w || h != c.h {
			t.Errorf("%+v: got %dx%d, want %dx%d", c.ws, w, h, c.w, c.h)
		}
	}
}

func TestCheckSpace(t *testing.T) {
	dir := t.TempDir()
	if err := checkSpace(dir, 1<<20, 1<<20); err != nil {
		t.Fatal(err)
	}
	err := checkSpace(dir, 1<<60, 1<<60)
	if err == nil || !strings.Contains(err.Error(), "free") {
		t.Fatalf("got %v", err)
	}
}

// A window bigger than its screen is shrunk, and its size is remembered.
func TestWindowReport(t *testing.T) {
	a := &App{dataDir: t.TempDir(), token: "t", store: Store{Games: map[string]*GameState{}}}
	var got [2]int
	f := func(w, h int) { got = [2]int{w, h} }
	resizeWindow.Store(&f)
	defer resizeWindow.Store(nil)
	req := httptest.NewRequest("POST", "/api/window", strings.NewReader(`{"w":1440,"h":900,"sw":1366,"sh":728,"dpr":1}`))
	req.Header.Set("X-Launcher-Token", "t")
	a.api(httptest.NewRecorder(), req)
	if got != [2]int{1326, 638} || a.store.Window == nil || a.store.Window.W != 1326 {
		t.Fatalf("resized to %v, saved %+v", got, a.store.Window)
	}
}

// Every action the window asks for has a handler.
func TestUIActionsHandled(t *testing.T) {
	js, _ := os.ReadFile("ui/app.js")
	src, _ := os.ReadFile("api.go")
	seen := map[string]bool{}
	for _, m := range regexp.MustCompile(`api\('([a-z-]+)'`).FindAllStringSubmatch(string(js), -1) {
		seen[m[1]] = true
	}
	if len(seen) < 10 {
		t.Fatalf("found only %d actions in app.js", len(seen))
	}
	for act := range seen {
		if !regexp.MustCompile(`case [^\n]*"` + act + `"`).Match(src) {
			t.Errorf("the window calls %q but api.go has no case for it", act)
		}
	}
}
