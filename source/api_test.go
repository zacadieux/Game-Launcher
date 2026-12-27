package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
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
