//go:build linux && cgo

package main

import (
	"os"
	"path/filepath"

	webview "github.com/webview/webview_go"
)

const nativeWindowAvailable = true

// runNativeWindow shows the launcher in its own window (WebKitGTK) and
// returns when the window is closed. It must run on the main thread.
func runNativeWindow(dataDir, u string, size *WindowSize) bool {
	// NVIDIA's driver can show a blank page with WebKit's DMA-BUF renderer.
	// Only switch it off there: elsewhere it's the faster, GPU-accelerated path.
	if os.Getenv("WEBKIT_DISABLE_DMABUF_RENDERER") == "" && needsDMABUFWorkaround() {
		os.Setenv("WEBKIT_DISABLE_DMABUF_RENDERER", "1")
	}
	w := webview.New(false)
	if w == nil {
		return false
	}
	defer w.Destroy()
	w.SetTitle(appName)
	sw, sh := size.startSize()
	mw, mh := size.limit()
	w.SetSize(min(1000, mw), min(640, mh), webview.HintMin)
	w.SetSize(sw, sh, webview.HintNone)
	resize := func(cw, ch int) { w.Dispatch(func() { w.SetSize(cw, ch, webview.HintNone) }) }
	resizeWindow.Store(&resize)
	defer resizeWindow.Store(nil)
	w.Navigate(u)
	w.Run()
	return true
}

func needsDMABUFWorkaround() bool {
	if _, err := os.Stat("/proc/driver/nvidia/version"); err == nil {
		return true
	}
	// no GPU device at all (some VMs): the fallback renderer is the one that works
	if m, _ := filepath.Glob("/dev/dri/renderD*"); len(m) == 0 {
		return true
	}
	return false
}
