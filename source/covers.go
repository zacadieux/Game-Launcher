package main

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// serveCover sends a game's cover picture. A game sets "cover" in the catalog
// to an https link (usually a cover.png in its own repo); the launcher keeps a
// copy so covers still show offline, and refreshes it once a day.
func (a *App) serveCover(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/cover/")
	if !idRe.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	a.mu.Lock()
	cg, ok := a.catGame(id)
	a.mu.Unlock()
	if !ok || !strings.HasPrefix(cg.Cover, "https://") {
		http.NotFound(w, r)
		return
	}
	dir := filepath.Join(a.dataDir, "covers")
	_ = os.MkdirAll(dir, 0o755)
	p := filepath.Join(dir, id)
	meta := p + ".src"
	st, err := os.Stat(p)
	src, _ := os.ReadFile(meta)
	fresh := err == nil && string(src) == cg.Cover && time.Since(st.ModTime()) < 24*time.Hour
	if !fresh {
		if a.fetchCover(cg.Cover, p) == nil {
			_ = os.WriteFile(meta, []byte(cg.Cover), 0o644)
		} else if err != nil {
			http.NotFound(w, r) // nothing cached either
			return
		}
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, p)
}

func (a *App) fetchCover(u, dst string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := newRequest(ctx, u)
	if err != nil {
		return err
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return httpErr{resp.StatusCode}
	}
	tmp := dst + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, io.LimitReader(resp.Body, 8<<20))
	f.Close()
	if err != nil {
		os.Remove(tmp)
		return err
	}
	// only keep it if it's really a picture
	head := make([]byte, 512)
	if fh, err := os.Open(tmp); err == nil {
		n, _ := fh.Read(head)
		fh.Close()
		if !strings.HasPrefix(http.DetectContentType(head[:n]), "image/") {
			os.Remove(tmp)
			return httpErr{415}
		}
	}
	return os.Rename(tmp, dst)
}
