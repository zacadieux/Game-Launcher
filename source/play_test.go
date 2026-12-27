//go:build linux

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Many quick clicks on Play start the program once and count one launch.
func TestPlayStartsOnce(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "logs"), 0o755)
	a := &App{dataDir: dir, gamesDir: filepath.Join(dir, "games"),
		store: Store{Games: map[string]*GameState{"local-sleep": {Args: "1"}}, Local: []LocalGame{{ID: "local-sleep", Kind: "native", Path: "/bin/sleep"}}},
		jobs:  map[string]*Job{}, running: map[string]*exec.Cmd{}, startedAt: map[string]time.Time{},
		stopped: map[string]bool{}, web: map[string]*webSession{}, launching: map[string]bool{}}
	var wg sync.WaitGroup
	var mu sync.Mutex
	okCount := 0
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := a.play("local-sleep"); err == nil {
				mu.Lock()
				okCount++
				mu.Unlock()
			} else if !strings.Contains(err.Error(), "already running") {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	a.mu.Lock()
	launches := a.store.Games["local-sleep"].Launches
	a.mu.Unlock()
	if okCount != 1 || launches != 1 {
		t.Fatalf("started %d times, counted %d launches; want 1 and 1", okCount, launches)
	}
	// a program that can't start doesn't count as played
	a.store.Local = append(a.store.Local, LocalGame{ID: "local-gone", Kind: "native", Path: filepath.Join(dir, "missing")})
	if err := a.play("local-gone"); err == nil {
		t.Fatal("missing program started")
	}
	if g := a.store.Games["local-gone"]; g != nil && g.Launches != 0 {
		t.Fatal("failed start counted as a launch")
	}
	// the uninstall-side check sees a starting program as busy
	a.mu.Lock()
	a.launching["x"] = true
	busy := a.busyLocked("x")
	a.mu.Unlock()
	if !busy {
		t.Fatal("a starting program should count as busy")
	}
	time.Sleep(1200 * time.Millisecond)
}
