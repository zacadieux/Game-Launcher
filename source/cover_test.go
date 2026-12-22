package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestCoverCachesAndServesOffline(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n" + string(make([]byte, 64)))
	up := true
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !up {
			http.Error(w, "down", 500)
			return
		}
		if r.URL.Path == "/bad" {
			w.Write([]byte("<html>not a picture</html>"))
			return
		}
		w.Write(png)
	}))
	defer srv.Close()
	dir := t.TempDir()
	a := &App{dataDir: dir, client: srv.Client()}
	a.catalog.Games = []CatGame{{ID: "g", Cover: srv.URL + "/c.png"}, {ID: "b", Cover: srv.URL + "/bad"}}

	get := func(id string) int {
		rec := httptest.NewRecorder()
		a.serveCover(rec, httptest.NewRequest("GET", "/cover/"+id, nil))
		return rec.Code
	}
	if c := get("g"); c != 200 {
		t.Fatalf("first fetch %d", c)
	}
	up = false
	os.Chtimes(filepath.Join(dir, "covers", "g"), oldTime, oldTime) // stale, server down
	if c := get("g"); c != 200 {
		t.Fatalf("offline copy not served: %d", c)
	}
	up = true
	if c := get("b"); c != 404 {
		t.Fatalf("non-image accepted: %d", c)
	}
	if c := get("nope"); c != 404 {
		t.Fatalf("unknown game: %d", c)
	}
}

var oldTime = mustTime("2020-01-01T00:00:00Z")
