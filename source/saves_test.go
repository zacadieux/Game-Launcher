package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSavesKeepRestoreAndGuard(t *testing.T) {
	dir := t.TempDir()
	a := &App{dataDir: dir, port: 47821, baseURL: "http://127.0.0.1:47821", store: Store{Games: map[string]*GameState{}}}
	sd := a.savesDir()
	os.MkdirAll(sd, 0o755)
	post := func(origin, body string) int {
		r := httptest.NewRequest("POST", "/__saves/g", strings.NewReader(body))
		r.Host = "g.localhost:47821"
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		a.handleSaves(w, r)
		return w.Code
	}
	get := func(q string) string {
		r := httptest.NewRequest("GET", "/__saves/g"+q, nil)
		r.Host = "g.localhost:47821"
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		w := httptest.NewRecorder()
		a.handleSaves(w, r)
		return w.Body.String()
	}
	if c := post("https://evil.example", `{"k":"v"}`); c != 403 {
		t.Fatalf("other site allowed: %d", c)
	}
	if c := post("http://g.localhost:47821", `{"k":"big save"}`); c != 204 {
		t.Fatalf("save refused: %d", c)
	}
	if c := post("http://g.localhost:47821", `{}`); c != 204 { // a reset: much smaller
		t.Fatalf("second save: %d", c)
	}
	if b, _ := os.ReadFile(filepath.Join(sd, "g.prev.json")); !strings.Contains(string(b), "big save") {
		t.Fatalf("older save not kept: %s", b)
	}
	if s := get("?empty=0"); strings.Contains(s, "data") {
		t.Fatalf("game with its own storage shouldn't be overwritten: %s", s)
	}
	if err := a.restoreSaves("g", true); err != nil {
		t.Fatal(err)
	}
	if s := get("?empty=0"); !strings.Contains(s, "big save") {
		t.Fatalf("asked-for restore not handed over: %s", s)
	}
	if s := get("?empty=0"); strings.Contains(s, "data") {
		t.Fatalf("restore should happen once: %s", s)
	}
	if s := get("?empty=1"); !strings.Contains(s, "big save") {
		t.Fatalf("empty browser not refilled: %s", s)
	}
	// another site reading saves
	r := httptest.NewRequest("GET", "/__saves/g?empty=1", nil)
	r.Host = "127.0.0.1:47821"
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	w := httptest.NewRecorder()
	a.handleSaves(w, r)
	if w.Code != 403 {
		t.Fatalf("cross-site read allowed: %d", w.Code)
	}
	_ = http.StatusOK
}

func TestMentions(t *testing.T) {
	code := `const SK = 'underkarst1'; localStorage.getItem("slinger-" + lvl); x='abyssal-salvage-v1'`
	for k, want := range map[string]bool{"underkarst1": true, "slinger-best": true, "abyssal-salvage-v1": true, "seaseeker_v2": false, "selected": false} {
		if got := mentions(code, k); got != want {
			t.Errorf("%s: got %v", k, got)
		}
	}
}
