//go:build linux && cgo

package main

import (
	"os"

	webview "github.com/webview/webview_go"
)

const nativeWindowAvailable = true

// runNativeWindow shows the launcher in its own window (WebKitGTK) and
// returns when the window is closed. It must run on the main thread.
func runNativeWindow(dataDir, u string) bool {
	// Some graphics drivers (NVIDIA, VMs) show a blank WebKit page with the
	// DMA-BUF renderer; the fallback renderer works everywhere.
	if os.Getenv("WEBKIT_DISABLE_DMABUF_RENDERER") == "" {
		os.Setenv("WEBKIT_DISABLE_DMABUF_RENDERER", "1")
	}
	w := webview.New(false)
	if w == nil {
		return false
	}
	defer w.Destroy()
	w.SetTitle(appName)
	w.SetSize(1440, 900, webview.HintNone)
	w.SetSize(1000, 640, webview.HintMin)
	w.Navigate(u)
	w.Run()
	return true
}
