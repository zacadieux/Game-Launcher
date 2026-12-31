package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

const launcherJob = "_launcher"

// renameRetry renames, retrying briefly: on Windows a virus scanner or the
// search indexer often holds a just-written file open for a moment.
func renameRetry(from, to string) error {
	var err error
	for i := 0; i < 12; i++ {
		if err = os.Rename(from, to); err == nil || runtime.GOOS != "windows" {
			return err
		}
		time.Sleep(time.Duration(150*(i+1)) * time.Millisecond)
	}
	if strings.Contains(err.Error(), "used by another process") || strings.Contains(err.Error(), "Access is denied") {
		return errors.New("a game file is in use; close the game (and anything that has its folder open), then try again")
	}
	return err
}

func newRequest(ctx context.Context, u string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err == nil {
		req.Header.Set("User-Agent", "CadieuxGames/"+Version)
	}
	return req, err
}

// ---------- queue ----------

// enqueue adds a download. One download runs at a time so each finishes fast.
func (a *App) enqueue(id string) {
	a.mu.Lock()
	if cg, ok := a.catGame(id); ok && cg.Kind == "app" {
		a.mu.Unlock()
		return // apps update themselves
	}
	if j := a.jobs[id]; j != nil && (j.Phase == "Queued" || j.Phase == "Downloading" || j.Phase == "Installing") {
		a.mu.Unlock()
		return
	}
	if a.busyLocked(id) {
		a.mu.Unlock()
		return
	}
	a.jobs[id] = &Job{Phase: "Queued"}
	a.queue = append(a.queue, id)
	a.mu.Unlock()
	a.poke()
}

func (a *App) poke() {
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

func (a *App) removeFromQueueLocked(id string) {
	q := a.queue[:0]
	for _, x := range a.queue {
		if x != id {
			q = append(q, x)
		}
	}
	a.queue = q
}

func (a *App) pause(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	j := a.jobs[id]
	if j == nil {
		return
	}
	switch j.Phase {
	case "Queued":
		a.removeFromQueueLocked(id)
		j.Phase, j.Speed = "Paused", 0
	case "Downloading":
		j.stop = "pause"
		if j.cancel != nil {
			j.cancel()
		}
	}
}

func (a *App) resume(id string) {
	a.mu.Lock()
	j := a.jobs[id]
	if j == nil || (j.Phase != "Paused" && j.Phase != "Failed") {
		a.mu.Unlock()
		return
	}
	j.Phase, j.Err, j.stop = "Queued", "", ""
	a.queue = append(a.queue, id)
	a.mu.Unlock()
	a.poke()
}

func (a *App) cancelJob(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	j := a.jobs[id]
	if j == nil {
		return
	}
	switch j.Phase {
	case "Downloading":
		j.stop = "cancel"
		if j.cancel != nil {
			j.cancel()
		}
	case "Installing":
		// too late to stop safely
	default:
		a.removeFromQueueLocked(id)
		delete(a.jobs, id)
		a.removeParts(id, "")
	}
}

// removeParts deletes half-finished downloads for a game, except keep.
func (a *App) removeParts(id, keep string) {
	matches, _ := filepath.Glob(filepath.Join(a.dataDir, "downloads", id+"--*"))
	for _, m := range matches {
		if m != keep {
			_ = os.Remove(m)
		}
	}
}

func (a *App) worker() {
	for {
		a.mu.Lock()
		if len(a.queue) == 0 {
			a.mu.Unlock()
			<-a.wake
			continue
		}
		id := a.queue[0]
		a.queue = a.queue[1:]
		j := a.jobs[id]
		if j == nil || j.Phase != "Queued" {
			a.mu.Unlock()
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		j.cancel, j.Phase, j.Done, j.Total, j.Speed = cancel, "Downloading", 0, 0, 0
		a.mu.Unlock()

		var err error
		if id == launcherJob {
			err = a.runLauncherUpdate(ctx)
		} else {
			err = a.installGame(ctx, id)
		}
		cancel()

		a.mu.Lock()
		switch {
		case err == nil:
			delete(a.jobs, id)
		case ctx.Err() != nil && j.stop == "pause":
			j.Phase, j.Speed, j.stop = "Paused", 0, ""
		case ctx.Err() != nil && j.stop == "cancel":
			delete(a.jobs, id)
			a.removeParts(id, "")
		default:
			log.Printf("install %s: %v", id, err)
			j.Phase, j.Err, j.Speed = "Failed", err.Error(), 0
			a.emitLocked("error", id, a.titleOf(id)+": "+err.Error())
		}
		a.mu.Unlock()
	}
}

// ---------- install ----------

func (a *App) installGame(ctx context.Context, id string) error {
	a.mu.Lock()
	cg, ok := a.catGame(id)
	f := a.feeds[id]
	wasInstalled := a.store.Games[id] != nil && a.store.Games[id].Installed != nil
	ff, kind := a.pickGameLocked(id, f)
	a.mu.Unlock()
	if !ok {
		return errors.New("game not in the catalog")
	}
	if ff == nil {
		return fmt.Errorf("no download for %s yet", platformName())
	}
	src, err := fileURL(f, ff)
	if err != nil {
		return err
	}
	name := ff.File
	if name == "" {
		name = path.Base(strings.SplitN(src, "?", 2)[0])
	}
	name = filepath.Base(name)

	dl := filepath.Join(a.dataDir, "downloads")
	_ = os.MkdirAll(dl, 0o755)
	file := filepath.Join(dl, id+"--"+name)
	a.removeParts(id, file+".part")
	if err := a.download(ctx, id, src, file, ff.Sha256); err != nil {
		return err
	}
	defer os.Remove(file)

	a.setPhase(id, "Installing")
	if kind == "native" && platform == "linux" && ff.Install == "system" && strings.HasSuffix(strings.ToLower(name), ".deb") {
		return a.installSystemDeb(id, cg, f, ff, file, wasInstalled)
	}
	dest := filepath.Join(a.gamesDir, id)
	stage := dest + ".new"
	_ = os.RemoveAll(stage)
	if err := os.MkdirAll(stage, 0o755); err != nil {
		return err
	}
	if err := unpack(file, name, stage, kind); err != nil {
		_ = os.RemoveAll(stage)
		return err
	}

	inst := &Installed{Version: f.Version, Build: f.Build, Kind: kind, InstalledAt: time.Now().Unix()}
	if kind == "native" {
		want := ff.Exec
		if want == "" && cg.Exec != nil {
			want = cg.Exec[platform]
		}
		ex, err := findExec(stage, want)
		if err != nil {
			_ = os.RemoveAll(stage)
			return err
		}
		inst.Exec = ex
		_ = os.Chmod(filepath.Join(stage, filepath.FromSlash(ex)), 0o755)
	} else {
		want := ff.Entry
		if want == "" {
			want = cg.Entry
		}
		en, err := findEntry(stage, want)
		if err != nil {
			_ = os.RemoveAll(stage)
			return err
		}
		inst.Entry = en
	}
	size := dirSize(stage)

	a.mu.Lock()
	busy := a.busyLocked(id)
	a.mu.Unlock()
	if busy {
		_ = os.RemoveAll(stage)
		return errors.New("close the game first, then update")
	}
	// Swap the folders without holding the lock: renames can wait on a virus
	// scanner for seconds. The game can't start meanwhile (play refuses while
	// it's Installing).
	old := dest + ".old"
	_ = os.RemoveAll(old)
	if _, err := os.Stat(dest); err == nil {
		if err := renameRetry(dest, old); err != nil {
			_ = os.RemoveAll(stage)
			return err
		}
	}
	if err := renameRetry(stage, dest); err != nil {
		_ = os.Rename(old, dest)
		_ = os.RemoveAll(stage)
		return err
	}
	a.mu.Lock()
	g := a.gs(id)
	g.Installed = inst
	g.SizeBytes = size
	a.recordChangeLocked(id, f)
	if wasInstalled {
		a.emitLocked("updated", id, fmt.Sprintf("%s updated to %s", cg.Title, f.Version))
	} else {
		a.emitLocked("installed", id, cg.Title+" is ready to play")
	}
	a.saveLocked()
	a.mu.Unlock()
	_ = os.RemoveAll(old)
	if kind == "native" {
		a.addShortcut(id, cg.Title, filepath.Join(dest, filepath.FromSlash(inst.Exec)))
	}
	return nil
}

// installSystemDeb installs a game's .deb with the system package manager, the way
// double-clicking it would: it lands in /opt or /usr, its own setup scripts run (an
// Electron game's sandbox helper, its menu entry), and the player types their password.
func (a *App) installSystemDeb(id string, cg CatGame, f *Feed, ff *FeedFile, file string, wasInstalled bool) error {
	field := func(k string) string {
		out, err := exec.Command("dpkg-deb", "-f", file, k).Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	pkg := field("Package")
	if pkg == "" {
		return errors.New("couldn't read the package (is dpkg-deb installed?)")
	}
	pk, err := exec.LookPath("pkexec")
	if err != nil {
		return errors.New("installing the desktop version needs pkexec (sudo apt install pkexec), or choose the browser version in Options")
	}
	abs, _ := filepath.Abs(file)
	// apt fetches anything the package depends on; plain dpkg if apt is busy or missing
	out, err := exec.Command(pk, "apt-get", "install", "-y", "--allow-downgrades", "--reinstall", abs).CombinedOutput()
	if err != nil {
		log.Printf("pkexec apt-get install %s: %v %s", pkg, err, out)
		if ee := (*exec.ExitError)(nil); errors.As(err, &ee) && (ee.ExitCode() == 126 || ee.ExitCode() == 127) {
			return errors.New("install cancelled: the password prompt was closed")
		}
		out2, err2 := exec.Command(pk, "dpkg", "-i", abs).CombinedOutput()
		if err2 != nil {
			log.Printf("pkexec dpkg -i %s: %v %s", pkg, err2, out2)
			return fmt.Errorf("the system install failed: %s", lastLine(string(out2)))
		}
	}
	ex := ff.Exec
	if ex == "" && cg.Exec != nil {
		ex = cg.Exec[platform]
	}
	if !filepath.IsAbs(ex) {
		ex = ""
		if lst, err := exec.Command("dpkg", "-L", pkg).Output(); err == nil {
			for _, pre := range []string{"/usr/games/", "/usr/bin/"} {
				for _, l := range strings.Split(string(lst), "\n") {
					if strings.HasPrefix(l, pre) && ex == "" {
						ex = strings.TrimSpace(l)
					}
				}
			}
		}
	}
	if ex == "" {
		return errors.New("installed, but couldn't find the game's program")
	}
	var size int64
	if kb, err := strconv.ParseInt(field("Installed-Size"), 10, 64); err == nil {
		size = kb * 1024
	}
	a.mu.Lock()
	g := a.gs(id)
	g.Installed = &Installed{Version: f.Version, Build: f.Build, Kind: "native", Exec: ex, Pkg: pkg, InstalledAt: time.Now().Unix()}
	g.SizeBytes = size
	a.recordChangeLocked(id, f)
	if wasInstalled {
		a.emitLocked("updated", id, fmt.Sprintf("%s updated to %s", cg.Title, f.Version))
	} else {
		a.emitLocked("installed", id, cg.Title+" is ready to play")
	}
	a.saveLocked()
	a.mu.Unlock()
	_ = trash(filepath.Join(a.gamesDir, id)) // an earlier browser or unpacked copy
	a.removeShortcut(id, cg.Title)           // the package brings its own menu entry
	return nil
}

func removeSystemPkg(pkg string) error {
	if _, err := exec.Command("dpkg", "-s", pkg).Output(); err != nil {
		return nil // already gone
	}
	pk, err := exec.LookPath("pkexec")
	if err != nil {
		return fmt.Errorf("remove it with: sudo apt remove %s", pkg)
	}
	out, err := exec.Command(pk, "apt-get", "remove", "-y", pkg).CombinedOutput()
	if err != nil {
		log.Printf("pkexec apt-get remove %s: %v %s", pkg, err, out)
		return errors.New("uninstall cancelled or failed: " + lastLine(string(out)))
	}
	return nil
}

func lastLine(s string) string {
	ls := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(ls[len(ls)-1])
}

func (a *App) setPhase(id, phase string) {
	a.mu.Lock()
	if j := a.jobs[id]; j != nil {
		j.Phase, j.Speed = phase, 0
	}
	a.mu.Unlock()
}

type progressWriter struct {
	a     *App
	id    string
	n     int64
	lastN int64
	t     time.Time
	speed float64
}

func (p *progressWriter) Write(b []byte) (int, error) {
	p.n += int64(len(b))
	if dt := time.Since(p.t).Seconds(); dt > .5 {
		inst := float64(p.n-p.lastN) / dt
		if p.speed == 0 {
			p.speed = inst
		} else {
			p.speed = p.speed*.6 + inst*.4
		}
		p.t, p.lastN = time.Now(), p.n
		n, s := p.n, p.speed
		p.a.mu.Lock()
		if j := p.a.jobs[p.id]; j != nil {
			j.Done, j.Speed = n, s
		}
		p.a.mu.Unlock()
	}
	return len(b), nil
}

// download fetches src to dst, picking up a half-finished .part file where it
// left off and retrying dropped connections. sum, when given, must match.
func (a *App) download(ctx context.Context, id, src, dst, sum string) error {
	part := dst + ".part"
	var lastErr error
	var streamSum string // checksum worked out while downloading, when the file came in one go
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt*2) * time.Second):
			}
		}
		var got string
		got, lastErr = a.downloadOnce(ctx, id, src, part)
		if lastErr == nil {
			streamSum = got
			break
		}
		if errors.Is(lastErr, errNoSpace) {
			return lastErr // trying again won't help
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var he httpErr
		if errors.As(lastErr, &he) && he.code >= 400 && he.code < 500 {
			return lastErr
		}
		log.Printf("download %s attempt %d: %v", id, attempt+1, lastErr)
	}
	if lastErr != nil {
		return fmt.Errorf("download failed: %v", lastErr)
	}
	if sum != "" {
		got := streamSum
		if got == "" { // resumed download: check the whole file
			var err error
			if got, err = fileSHA256(part); err != nil {
				return err
			}
		}
		if !strings.EqualFold(got, strings.TrimSpace(sum)) {
			_ = os.Remove(part)
			return errors.New("the download was damaged (checksum didn't match); try again")
		}
	}
	return renameRetry(part, dst)
}

type httpErr struct{ code int }

func (e httpErr) Error() string {
	return fmt.Sprintf("server said %d %s", e.code, http.StatusText(e.code))
}

// downloadOnce returns the file's SHA-256 when it downloaded the whole file.
func (a *App) downloadOnce(ctx context.Context, id, src, part string) (string, error) {
	var off int64
	if st, err := os.Stat(part); err == nil {
		off = st.Size()
	}
	req, err := newRequest(ctx, src)
	if err != nil {
		return "", err
	}
	if off > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", off))
	}
	client := &http.Client{Transport: a.client.Transport} // no overall timeout for big files
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	flags := os.O_CREATE | os.O_WRONLY
	switch resp.StatusCode {
	case 206:
		flags |= os.O_APPEND
	case 200:
		flags |= os.O_TRUNC
		off = 0
	case 416:
		return "", nil // already have all of it
	default:
		return "", httpErr{resp.StatusCode}
	}
	total := int64(-1)
	if resp.ContentLength >= 0 {
		total = off + resp.ContentLength
		if err := checkSpace(filepath.Dir(part), resp.ContentLength, total); err != nil {
			return "", err
		}
	}
	a.mu.Lock()
	if j := a.jobs[id]; j != nil {
		j.Total, j.Done = total, off
	}
	a.mu.Unlock()
	out, err := os.OpenFile(part, flags, 0o644)
	if err != nil {
		return "", err
	}
	pw := &progressWriter{a: a, id: id, n: off, lastN: off, t: time.Now()}
	h := sha256.New()
	ws := []io.Writer{out, pw}
	if off == 0 {
		ws = append(ws, h)
	}
	// bigger chunks mean fewer disk writes for large games
	_, err = io.CopyBuffer(io.MultiWriter(ws...), resp.Body, make([]byte, 1<<20))
	cerr := out.Close()
	a.mu.Lock()
	if j := a.jobs[id]; j != nil {
		j.Done = pw.n
	}
	a.mu.Unlock()
	if err != nil {
		return "", err
	}
	if total > 0 && pw.n < total {
		return "", io.ErrUnexpectedEOF
	}
	if cerr != nil || off != 0 {
		return "", cerr
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func fileSHA256(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ---------- unpacking ----------

func unpack(file, name, dest, kind string) error {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".deb"):
		if _, err := exec.LookPath("dpkg-deb"); err != nil {
			return errors.New("dpkg-deb is needed to unpack .deb games")
		}
		out, err := exec.Command("dpkg-deb", "-x", file, dest).CombinedOutput()
		if err != nil {
			return fmt.Errorf("unpack failed: %s", strings.TrimSpace(string(out)))
		}
		return nil
	case strings.HasSuffix(lower, ".zip"):
		return unzip(file, dest)
	case strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"):
		return untargz(file, dest)
	case strings.HasSuffix(lower, ".html"), strings.HasSuffix(lower, ".htm"):
		target := "index.html"
		if kind == "native" {
			target = name
		}
		return copyFile(file, filepath.Join(dest, target), 0o644)
	default:
		return copyFile(file, filepath.Join(dest, name), 0o755)
	}
}

func safeJoin(root, name string) (string, error) {
	p := filepath.Join(root, filepath.FromSlash(name))
	rel, err := filepath.Rel(root, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("bad path in archive: %s", name)
	}
	return p, nil
}

func unzip(file, dest string) error {
	r, err := zip.OpenReader(file)
	if err != nil {
		return err
	}
	defer r.Close()
	for _, f := range r.File {
		p, err := safeJoin(dest, f.Name)
		if err != nil {
			return err
		}
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(p, 0o755)
			continue
		}
		if f.Mode()&fs.ModeSymlink != 0 {
			continue
		}
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		mode := f.Mode().Perm()
		if mode == 0 {
			mode = 0o644
		}
		mode |= 0o200
		rc, err := f.Open()
		if err != nil {
			return err
		}
		w, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(w, rc)
		rc.Close()
		if cerr := w.Close(); err == nil {
			err = cerr // a full disk can show up only here
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func untargz(file, dest string) error {
	fh, err := os.Open(file)
	if err != nil {
		return err
	}
	defer fh.Close()
	gz, err := gzip.NewReader(fh)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		p, err := safeJoin(dest, h.Name)
		if err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir:
			_ = os.MkdirAll(p, 0o755)
		case tar.TypeReg:
			_ = os.MkdirAll(filepath.Dir(p), 0o755)
			w, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, fs.FileMode(h.Mode).Perm()|0o200)
			if err != nil {
				return err
			}
			_, err = io.Copy(w, tr)
			if cerr := w.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				return err
			}
		}
	}
}

func copyFile(src, dst string, mode fs.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	_ = os.MkdirAll(filepath.Dir(dst), 0o755)
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// findExec returns the game's program, relative to root, with forward slashes.
func findExec(root, want string) (string, error) {
	if want != "" {
		if st, err := os.Stat(filepath.Join(root, filepath.FromSlash(want))); err == nil && !st.IsDir() {
			return filepath.ToSlash(want), nil
		}
	}
	var cands []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if strings.Count(rel, "/") > 3 {
			return nil
		}
		low := strings.ToLower(d.Name())
		if platform == "windows" {
			if strings.HasSuffix(low, ".exe") && !strings.HasPrefix(low, "unins") && !strings.Contains(low, "crash") {
				cands = append(cands, rel)
			}
			return nil
		}
		if strings.HasPrefix(rel, "usr/games/") || strings.HasPrefix(rel, "usr/bin/") || strings.HasSuffix(low, ".appimage") || strings.HasSuffix(low, ".x86_64") {
			cands = append(cands, rel)
			return nil
		}
		if info, err := d.Info(); err == nil && info.Mode()&0o111 != 0 && !strings.Contains(low, ".so") && !strings.HasSuffix(low, ".sh") {
			cands = append(cands, rel)
		}
		return nil
	})
	if len(cands) == 0 {
		return "", errors.New("couldn't find the game's program in the download")
	}
	sort.Slice(cands, func(i, j int) bool {
		si, sj := strings.Count(cands[i], "/"), strings.Count(cands[j], "/")
		pi, pj := strings.HasPrefix(cands[i], "usr/games/"), strings.HasPrefix(cands[j], "usr/games/")
		if pi != pj {
			return pi
		}
		if si != sj {
			return si < sj
		}
		return cands[i] < cands[j]
	})
	return cands[0], nil
}

func findEntry(root, want string) (string, error) {
	if want != "" {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(want))); err == nil {
			return filepath.ToSlash(want), nil
		}
	}
	best := ""
	score := func(r string) int {
		s := strings.Count(r, "/") * 10
		if !strings.HasPrefix(strings.ToLower(path.Base(r)), "index.") {
			s += 5
		}
		return s
	}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		low := strings.ToLower(d.Name())
		if !strings.HasSuffix(low, ".html") && !strings.HasSuffix(low, ".htm") {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if best == "" || score(rel) < score(best) {
			best = rel
		}
		return nil
	})
	if best == "" {
		return "", errors.New("no .html page found in the download")
	}
	return best, nil
}

// trash moves a folder out of the way at once and deletes it in the
// background, so removing a big game doesn't hold everything else up.
func trash(dir string) error {
	if _, err := os.Stat(dir); err != nil {
		return nil
	}
	tmp := fmt.Sprintf("%s.removing-%d", dir, time.Now().UnixNano())
	if err := renameRetry(dir, tmp); err != nil {
		return err
	}
	go os.RemoveAll(tmp)
	return nil
}

func (a *App) uninstall(id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.busyLocked(id) {
		return errors.New("close the game first")
	}
	if cg, ok := a.catGame(id); ok && cg.Kind == "app" {
		return errors.New(cg.Title + " installs and updates itself; uninstall it the way you installed it")
	}
	if j := a.jobs[id]; j != nil && (j.Phase == "Downloading" || j.Phase == "Installing") {
		return errors.New("wait for the download to finish, or cancel it")
	}
	delete(a.jobs, id)
	a.removeFromQueueLocked(id)
	a.removeParts(id, "")
	if lg, i := a.localGame(id); i >= 0 {
		a.store.Local = append(a.store.Local[:i], a.store.Local[i+1:]...)
		if lg.Kind == "web" {
			_ = trash(filepath.Join(a.gamesDir, id))
		}
		delete(a.store.Games, id)
		a.saveLocked()
		return nil
	}
	if g := a.store.Games[id]; g != nil && g.Installed != nil && g.Installed.Pkg != "" {
		pkg := g.Installed.Pkg
		a.mu.Unlock() // the password prompt can take a while
		err := removeSystemPkg(pkg)
		a.mu.Lock()
		if err != nil {
			return err
		}
	}
	if err := trash(filepath.Join(a.gamesDir, id)); err != nil {
		return err
	}
	if g := a.store.Games[id]; g != nil {
		g.Installed, g.SizeBytes, g.LastCrash = nil, 0, nil
	}
	a.removeShortcut(id, a.titleOf(id))
	a.saveLocked()
	return nil
}

var errNoSpace = errors.New("not enough free disk space")

// checkSpace fails early when the disk can't hold the rest of the download
// plus the unpacked game, rather than filling it up partway through.
func checkSpace(dir string, remaining, total int64) error {
	free, ok := freeSpace(dir)
	if !ok {
		return nil // can't tell: go ahead
	}
	need := remaining + total + 50<<20 // the download, its unpacked copy, and a little room
	if free < need {
		return fmt.Errorf("%w: this needs about %s and %s is free. Free up some space or remove a game you don't play, then try again",
			errNoSpace, humanBytes(need), humanBytes(free))
	}
	return nil
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%d KB", n>>10)
}
