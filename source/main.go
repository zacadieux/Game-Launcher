// Cadieux Creations: a launcher that downloads, updates and plays all of Zac's games.
//
// It runs a small web server on 127.0.0.1 and shows its window in an app-mode
// Chromium/Edge window (or the default browser when none is found).
// Native games (.deb / .zip / AppImage) are installed per-user without root;
// browser games (.html / .zip) are installed locally and served from this
// launcher so they play offline.
package main

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const Version = "1.16.0"

// appName is the name people see. Package, program and folder names stay
// "cadieux-games" so existing installs keep their games and update in place.
const appName = "Cadieux Creations"

// Where the shared game list lives. Add a game to this file in the
// Game-Launcher repo and every launcher picks it up on its next refresh.
var catalogURL = func() string {
	if u := os.Getenv("CADIEUX_GAMES_CATALOG"); u != "" {
		return u // for testing a catalog before publishing it
	}
	return "https://raw.githubusercontent.com/zacadieux/Game-Launcher/main/catalog.json"
}()

//go:embed catalog.json
var builtinCatalog []byte

//go:embed ui
var uiFS embed.FS

// ---------- data types ----------

type Catalog struct {
	Name     string `json:"name"`
	Launcher struct {
		Feed string `json:"feed"`
	} `json:"launcher"`
	Games []CatGame `json:"games"`
}

type CatGame struct {
	ID          string              `json:"id"`
	Title       string              `json:"title"`
	Tagline     string              `json:"tagline"`
	Description string              `json:"description"`
	Genre       string              `json:"genre"`
	Accent      string              `json:"accent"`
	Art         string              `json:"art"`
	Cover       string              `json:"cover"`
	Feed        string              `json:"feed"`
	Exec        map[string]string   `json:"exec"`
	Entry       string              `json:"entry"`
	Type        string              `json:"type,omitempty"`   // "program" puts it on the Programs shelf; games by default
	Kind        string              `json:"kind,omitempty"`   // "app": installed outside the launcher
	Detect      map[string][]string `json:"detect,omitempty"` // where to find an installed app, per platform
	URL         string              `json:"url,omitempty"`
	LaunchArgs  []string            `json:"launchArgs,omitempty"`
	WindowsApp  *WinApp             `json:"windowsApp,omitempty"` // find it in Windows' installed apps list // an app's own startup options, before the player's    // an app's online version
}

type FeedFile struct {
	File   string `json:"file"`
	URL    string `json:"url"`
	Sha256 string `json:"sha256"`
	Size   int64  `json:"size"`
	Exec   string `json:"exec"`
	Entry  string `json:"entry"`
	// "system": a Linux .deb installed with the system package manager (asks for the password)
	// instead of unpacked into the launcher's games folder; Exec is then an absolute path
	Install string `json:"install,omitempty"`
}

type Feed struct {
	Build   int       `json:"build"`
	Version string    `json:"version"`
	Notes   string    `json:"notes"`
	Base    string    `json:"base"`
	Linux   *FeedFile `json:"linux"`
	// a Linux .deb to install system-wide; under its own key so launchers before 1.12, which
	// can only unpack packages, keep using the browser build
	LinuxSystem *FeedFile `json:"linuxSystem"`
	Windows     *FeedFile `json:"windows"`
	Mac         *FeedFile `json:"mac"`
	Web         *FeedFile `json:"web"`
	FeedURL     string    `json:"feedURL,omitempty"`
}

type Installed struct {
	Version     string `json:"version"`
	Build       int    `json:"build"`
	Kind        string `json:"kind"` // native | web
	Exec        string `json:"exec,omitempty"`
	Entry       string `json:"entry,omitempty"`
	Pkg         string `json:"pkg,omitempty"` // system package name, for installs made with the package manager
	InstalledAt int64  `json:"installedAt"`
}

type Change struct {
	Version string `json:"version"`
	Notes   string `json:"notes"`
	Seen    int64  `json:"seen"`
}

type Crash struct {
	At   int64  `json:"at"`
	Code int    `json:"code"`
	Tail string `json:"tail"`
}

type GameState struct {
	Installed   *Installed `json:"installed,omitempty"`
	PlaytimeSec int64      `json:"playtimeSec"`
	LastPlayed  int64      `json:"lastPlayed"`
	Launches    int        `json:"launches"`
	SizeBytes   int64      `json:"sizeBytes"`
	Args        string     `json:"args,omitempty"`
	AutoUpdate  string     `json:"autoUpdate,omitempty"` // "" follow launcher, "on", "off"
	History     []Change   `json:"history,omitempty"`
	LastCrash   *Crash     `json:"lastCrash,omitempty"`
	Favorite    bool       `json:"favorite,omitempty"`
	Shelf       string     `json:"shelf,omitempty"`
	UseWSL      bool       `json:"useWSL,omitempty"`
	PlayIn      string     `json:"playIn,omitempty"` // "" the desktop build when there is one, "browser" the browser build // open the Ubuntu copy through WSL even if a Windows one exists // player's choice: "games" or "programs"
}

type LocalGame struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Kind   string `json:"kind"` // native | web
	Path   string `json:"path,omitempty"`
	Accent string `json:"accent"`
	Added  int64  `json:"added"`
	Type   string `json:"type,omitempty"`
}

type Settings struct {
	AutoUpdate   bool `json:"autoUpdate"`
	KeepRunning  bool `json:"keepRunning"`
	StartOnLogin bool `json:"startOnLogin"`
	Notify       bool `json:"notify"`
	// OpenInBrowser opens the launcher in a browser window instead of its own window.
	OpenInBrowser bool `json:"openInBrowser"`
}

type Store struct {
	Games          map[string]*GameState `json:"games"`
	Local          []LocalGame           `json:"local"`
	Settings       Settings              `json:"settings"`
	MenuShortcutOK bool                  `json:"menuShortcutOK,omitempty"`
	MenuName       string                `json:"menuName,omitempty"`
	SavesMoved     bool                  `json:"savesMoved,omitempty"` // browser-game saves moved off the shared address
	Window         *WindowSize           `json:"window,omitempty"`     // size of the launcher's own window
}

// WindowSize is the launcher window's inside size and the screen it was on,
// in the page's pixels (DPR converts them to the screen's own on Windows).
type WindowSize struct {
	W   int     `json:"w"`
	H   int     `json:"h"`
	SW  int     `json:"sw"`
	SH  int     `json:"sh"`
	DPR float64 `json:"dpr"`
}

// limit is the biggest inside size that fits on the screen with the
// window's title bar and the taskbar or dock.
func (ws *WindowSize) limit() (int, int) {
	if ws == nil || ws.SW < 640 || ws.SH < 480 {
		return 1 << 20, 1 << 20
	}
	return ws.SW - 40, ws.SH - 90
}

// startSize is the size to open the window at: the size it was last time,
// or 1440 by 900, never bigger than the screen it was last on.
func (ws *WindowSize) startSize() (w, h int) {
	w, h = 1440, 900
	if ws != nil && ws.W >= 600 && ws.H >= 400 {
		w, h = ws.W, ws.H
	}
	mw, mh := ws.limit()
	return min(w, mw), min(h, mh)
}

type Job struct {
	Phase  string  `json:"phase"` // Queued, Downloading, Installing, Paused, Failed
	Done   int64   `json:"done"`
	Total  int64   `json:"total"`
	Speed  float64 `json:"speed"`
	Err    string  `json:"error,omitempty"`
	cancel context.CancelFunc
	stop   string // "", "pause", "cancel"
}

// ---------- app state ----------

type App struct {
	sizeCache  map[string]sizeHit // local game sizes (see localSize)
	launching  map[string]bool    // programs being started (see play)
	webOpened  map[string]time.Time
	mu         sync.Mutex
	dataDir    string
	gamesDir   string
	store      Store
	catalog    Catalog
	feeds      map[string]*Feed
	feedErr    map[string]string
	jobs       map[string]*Job
	queue      []string
	wake       chan struct{}
	running    map[string]*exec.Cmd
	startedAt  map[string]time.Time
	stopped    map[string]bool
	web        map[string]*webSession
	wsl        wslState
	refreshing bool
	launcher   *Feed
	lastPing   time.Time
	refreshed  time.Time
	offline    bool
	background bool
	token      string
	baseURL    string
	port       int
	client     *http.Client
	events     []Event
	eventSeq   int
}

// Event is something the window should tell the player about (a game finished
// installing, an update was applied in the background, a game crashed).
type Event struct {
	Seq  int    `json:"seq"`
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Text string `json:"text"`
}

func (a *App) emitLocked(kind, id, text string) {
	a.eventSeq++
	a.events = append(a.events, Event{Seq: a.eventSeq, Kind: kind, ID: id, Text: text})
	if len(a.events) > 30 {
		a.events = a.events[len(a.events)-30:]
	}
}

var platform = func() string {
	switch runtime.GOOS {
	case "darwin":
		return "mac"
	default:
		return runtime.GOOS
	}
}()

func platformName() string {
	switch platform {
	case "linux":
		return "Linux"
	case "windows":
		return "Windows"
	case "mac":
		return "Mac"
	}
	return platform
}

func dataDirectory() string {
	if d := os.Getenv("CADIEUX_GAMES_HOME"); d != "" {
		return d
	}
	if runtime.GOOS == "windows" {
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			return filepath.Join(d, "CadieuxGames")
		}
	}
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "cadieux-games")
	}
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "Application Support", "CadieuxGames")
	}
	return filepath.Join(home, ".local", "share", "cadieux-games")
}

func (a *App) storePath() string { return filepath.Join(a.dataDir, "library.json") }

func (a *App) load() {
	a.store = Store{Games: map[string]*GameState{}, Settings: Settings{AutoUpdate: true, Notify: true}}
	if b, err := os.ReadFile(a.storePath()); err == nil {
		_ = json.Unmarshal(b, &a.store)
	}
	if a.store.Games == nil {
		a.store.Games = map[string]*GameState{}
	}
	_ = json.Unmarshal(builtinCatalog, &a.catalog)
	if b, err := os.ReadFile(filepath.Join(a.dataDir, "catalog-cache.json")); err == nil {
		var c Catalog
		if json.Unmarshal(b, &c) == nil && len(c.Games) > 0 {
			a.catalog = mergeCatalog(a.catalog, c)
		}
	}
	if b, err := os.ReadFile(filepath.Join(a.dataDir, "feeds-cache.json")); err == nil {
		var m map[string]*Feed
		if json.Unmarshal(b, &m) == nil {
			for k, f := range m {
				if f != nil {
					a.feeds[k] = f
				}
			}
		}
	}
	// finish deleting anything a previous run was removing when it closed
	if left, _ := filepath.Glob(filepath.Join(a.gamesDir, "*.removing-*")); len(left) > 0 {
		go func() {
			for _, p := range left {
				_ = os.RemoveAll(p)
			}
		}()
	}
	// sizes for games installed by v1.0
	for id, g := range a.store.Games {
		if g.Installed != nil && g.SizeBytes == 0 {
			g.SizeBytes = dirSize(filepath.Join(a.gamesDir, id))
		}
	}
}

// saveLocked writes library.json. Caller holds a.mu.
func (a *App) saveLocked() {
	b, _ := json.MarshalIndent(a.store, "", "  ")
	tmp := a.storePath() + ".tmp"
	err := os.WriteFile(tmp, b, 0o644)
	if err == nil {
		err = os.Rename(tmp, a.storePath())
	}
	if err != nil {
		log.Printf("saving library: %v", err)
	}
}

func (a *App) gs(id string) *GameState {
	g := a.store.Games[id]
	if g == nil {
		g = &GameState{}
		a.store.Games[id] = g
	}
	return g
}

func (a *App) catGame(id string) (CatGame, bool) {
	for _, g := range a.catalog.Games {
		if g.ID == id {
			return g, true
		}
	}
	return CatGame{}, false
}

func (a *App) localGame(id string) (LocalGame, int) {
	for i, g := range a.store.Local {
		if g.ID == id {
			return g, i
		}
	}
	return LocalGame{}, -1
}

func (a *App) titleOf(id string) string {
	if id == launcherJob {
		return appName
	}
	if g, ok := a.catGame(id); ok {
		return g.Title
	}
	if g, i := a.localGame(id); i >= 0 {
		return g.Title
	}
	return id
}

func dirSize(p string) int64 {
	var n int64
	_ = filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if info, err := d.Info(); err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
}

// ---------- main ----------

// persistentToken keeps the same key across restarts, so a launcher window
// that's already open keeps working after the launcher updates and restarts.
func persistentToken(dd string) string {
	p := filepath.Join(dd, "token")
	if b, err := os.ReadFile(p); err == nil && len(strings.TrimSpace(string(b))) >= 32 {
		return strings.TrimSpace(string(b))
	}
	t := randomToken()
	_ = os.WriteFile(p, []byte(t), 0o600)
	return t
}

func randomToken() string {
	b := make([]byte, 18)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

type instanceInfo struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
}

func main() {
	background := flag.Bool("background", false, "run without a window, keeping games updated")
	flag.Parse()

	dd := dataDirectory()
	_ = os.MkdirAll(dd, 0o755)
	_ = os.Rename(filepath.Join(dd, "launcher.log"), filepath.Join(dd, "launcher.prev.log")) // keep the last run's log
	if f, err := os.OpenFile(filepath.Join(dd, "launcher.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644); err == nil {
		log.SetOutput(io.MultiWriter(f, os.Stderr))
	}
	cleanupAfterSelfUpdate()
	go syncUninstallEntry()

	// One launcher at a time: if it's already open, just show its window.
	instFile := filepath.Join(dd, "instance.json")
	if b, err := os.ReadFile(instFile); err == nil {
		var ii instanceInfo
		if json.Unmarshal(b, &ii) == nil && ii.Port > 0 {
			req, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/api/ping", ii.Port), nil)
			req.Header.Set("X-Launcher-Token", ii.Token)
			c := &http.Client{Timeout: 1500 * time.Millisecond}
			if resp, err := c.Do(req); err == nil {
				resp.Body.Close()
				if resp.StatusCode == 200 {
					if !*background {
						st := readStore(dd)
						showLauncher(dd, fmt.Sprintf("http://127.0.0.1:%d/#%s", ii.Port, ii.Token), st.Settings.OpenInBrowser, st.Window, func() {
							// tell the running launcher its window is gone, so it can quit soon
							req, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/api/window-closed", ii.Port), nil)
							req.Header.Set("X-Launcher-Token", ii.Token)
							if resp, err := c.Do(req); err == nil {
								resp.Body.Close()
							}
						})
					}
					return
				}
			}
		}
	}

	a := &App{
		dataDir:    dd,
		gamesDir:   filepath.Join(dd, "games"),
		feeds:      map[string]*Feed{},
		feedErr:    map[string]string{},
		jobs:       map[string]*Job{},
		wake:       make(chan struct{}, 1),
		running:    map[string]*exec.Cmd{},
		startedAt:  map[string]time.Time{},
		launching:  map[string]bool{},
		webOpened:  map[string]time.Time{},
		stopped:    map[string]bool{},
		web:        map[string]*webSession{},
		token:      persistentToken(dd),
		background: *background,
		lastPing:   time.Now().Add(60 * time.Second), // grace while the window opens
		client:     &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{Proxy: http.ProxyFromEnvironment}},
	}
	_ = os.MkdirAll(a.gamesDir, 0o755)
	_ = os.MkdirAll(filepath.Join(dd, "logs"), 0o755)
	a.load()
	if a.store.Settings.StartOnLogin {
		go setStartOnLogin(true) // refresh the login entry (e.g. after a rename), without holding up the window
	}
	if platform == "windows" {
		installedApps() // start reading the installed-programs list now, so it's ready when the window asks
	}

	port := 0
	if p := os.Getenv("CADIEUX_GAMES_PORT"); p != "" {
		port, _ = strconv.Atoi(p)
	}
	// A fixed port keeps browser games' saves (stored per address) between runs.
	if port == 0 {
		port = 47821
	}
	// Windows can reserve port ranges (Hyper-V, WSL), so try a few fixed
	// backups before a random port: a random one would hide browser-game saves.
	var ln net.Listener
	var err error
	for _, p := range []int{port, 38517, 29733, 51847} {
		if ln, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p)); err == nil {
			break
		}
		log.Printf("port %d unavailable: %v", p, err)
	}
	if ln == nil {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			log.Fatal(err)
		}
	}
	port = ln.Addr().(*net.TCPAddr).Port
	a.baseURL = fmt.Sprintf("http://127.0.0.1:%d", port)
	a.port = port
	ib, _ := json.Marshal(instanceInfo{Port: port, Token: a.token})
	_ = os.WriteFile(instFile, ib, 0o600)

	ui, _ := fs.Sub(uiFS, "ui")
	mux := http.NewServeMux()
	mux.HandleFunc("/api/", a.api)
	mux.HandleFunc("/play/", a.servePlay)
	mux.HandleFunc("/__session.js", a.serveSessionJS)
	mux.HandleFunc("/__session/", a.handleBeat)
	mux.HandleFunc("/__saves/", a.handleSaves)
	mux.HandleFunc("/cover/", a.serveCover)
	mux.Handle("/", http.FileServer(http.FS(ui)))

	go a.worker()
	go func() {
		a.refresh()
		a.ensureMenuShortcut()
	}()
	go func() {
		t := time.NewTicker(30 * time.Minute)
		for range t.C {
			a.refresh()
		}
	}()
	// Quit when the window has been closed for a while and nothing is running,
	// unless the player asked the launcher to keep games updated in the background.
	go func() {
		for range time.NewTicker(5 * time.Second).C {
			a.mu.Lock()
			a.sweepWebLocked()
			idle := time.Since(a.lastPing) > 40*time.Second && len(a.running) == 0 && len(a.web) == 0 &&
				!a.background && !a.store.Settings.KeepRunning
			for _, j := range a.jobs {
				if j.Phase == "Queued" || j.Phase == "Downloading" || j.Phase == "Installing" {
					idle = false
				}
			}
			a.mu.Unlock()
			if idle && os.Getenv("CADIEUX_GAMES_NO_WINDOW") == "" {
				log.Println("window closed, exiting")
				_ = os.Remove(instFile)
				os.Exit(0)
			}
		}
	}()

	log.Printf(appName+" %s on %s (data in %s, background=%v)", Version, a.baseURL, dd, a.background)
	go func() { log.Fatal(http.Serve(ln, mux)) }()
	if !a.background {
		a.mu.Lock()
		inBrowser, size := a.store.Settings.OpenInBrowser, a.store.Window
		a.mu.Unlock()
		showLauncher(dd, a.baseURL+"/#"+a.token, inBrowser, size, a.windowClosed)
	}
	select {}
}

// showLauncher opens the launcher's UI: in its own window unless the player
// chose a browser window in Settings (or the computer can't show one). With
// its own window it returns when the window is closed, then calls closed.
func showLauncher(dataDir, u string, inBrowser bool, size *WindowSize, closed func()) {
	// "?w=app" tells the page it's in the launcher's own window.
	if !inBrowser && os.Getenv("CADIEUX_GAMES_NO_WINDOW") == "" && runNativeWindow(dataDir, strings.Replace(u, "/#", "/?w=app#", 1), size) {
		log.Println("window closed")
		if closed != nil {
			closed()
		}
		return
	}
	openWindow(dataDir, u, false)
}

// readStore reads the saved library without loading the whole launcher.
func readStore(dataDir string) Store {
	var st Store
	if b, err := os.ReadFile(filepath.Join(dataDir, "library.json")); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	return st
}

// resizeWindow changes the size of the launcher's own window, when this
// process shows one (set by runNativeWindow, used by the web server).
var resizeWindow atomic.Pointer[func(w, h int)]

// windowClosed lets the idle check quit soon if nothing else is going on.
func (a *App) windowClosed() {
	a.mu.Lock()
	a.lastPing = time.Now().Add(-35 * time.Second)
	a.mu.Unlock()
}
