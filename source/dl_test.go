package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestResumeAndPause(t *testing.T) {
	data := bytes.Repeat([]byte("cadieux-games-"), 200000) // 2.8 MB
	sum := sha256.Sum256(data)
	var ranged int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "" {
			atomic.AddInt32(&ranged, 1)
		}
		// slow writer so a pause lands mid-download
		http.ServeContent(slowWriter{w}, r, "f.bin", time.Now(), bytes.NewReader(data))
	}))
	defer srv.Close()
	dir := t.TempDir()
	a := &App{dataDir: dir, jobs: map[string]*Job{"g": {Phase: "Downloading"}}, client: &http.Client{Transport: http.DefaultTransport}}
	dst := filepath.Join(dir, "g--f.bin")

	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(300 * time.Millisecond); cancel() }()
	if err := a.download(ctx, "g", srv.URL, dst, hex.EncodeToString(sum[:])); err == nil {
		t.Fatal("expected pause to stop the download")
	}
	st, err := os.Stat(dst + ".part")
	if err != nil || st.Size() == 0 || st.Size() >= int64(len(data)) {
		t.Fatalf("expected a partial file, got %v %v", st, err)
	}
	t.Logf("paused at %d of %d bytes", st.Size(), len(data))

	if err := a.download(context.Background(), "g", srv.URL, dst, hex.EncodeToString(sum[:])); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(dst)
	if !bytes.Equal(got, data) {
		t.Fatal("resumed file differs")
	}
	if atomic.LoadInt32(&ranged) == 0 {
		t.Fatal("resume did not use a Range request")
	}
	// bad checksum is caught
	os.Remove(dst)
	if err := a.download(context.Background(), "g", srv.URL, dst, "00"); err == nil {
		t.Fatal("bad checksum accepted")
	}
}

type slowWriter struct{ http.ResponseWriter }

func (s slowWriter) Write(b []byte) (int, error) {
	n := 0
	for len(b) > 0 {
		c := 32 << 10
		if c > len(b) {
			c = len(b)
		}
		m, err := s.ResponseWriter.Write(b[:c])
		n += m
		if err != nil {
			return n, err
		}
		b = b[c:]
		time.Sleep(20 * time.Millisecond)
	}
	return n, nil
}

func TestSplitArgs(t *testing.T) {
	got := splitArgs(`--width 2560 --name "Zac C" ''`)
	want := []string{"--width", "2560", "--name", "Zac C", ""}
	if len(got) != len(want) {
		t.Fatalf("%q", got)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("%q", got)
		}
	}
}

// A file that downloads in one go is checked against the sum worked out while
// it downloaded; a server that ignores Range starts over and still checks out.
func TestStreamedChecksum(t *testing.T) {
	data := bytes.Repeat([]byte("abyssal-"), 300000)
	sum := sha256.Sum256(data)
	want := hex.EncodeToString(sum[:])
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(data) // never honours Range
	}))
	defer srv.Close()
	dir := t.TempDir()
	a := &App{dataDir: dir, jobs: map[string]*Job{"g": {}}, client: &http.Client{Transport: http.DefaultTransport}}
	dst := filepath.Join(dir, "f.bin")
	if err := a.download(context.Background(), "g", srv.URL, dst, want); err != nil {
		t.Fatal(err)
	}
	// stale half-file left from before: the 200 reply restarts it from zero
	os.Remove(dst)
	os.WriteFile(dst+".part", []byte("junk-from-an-old-attempt"), 0o644)
	if err := a.download(context.Background(), "g", srv.URL, dst, want); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dst); !bytes.Equal(got, data) {
		t.Fatal("file differs")
	}
}
