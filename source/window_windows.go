//go:build windows

package main

import (
	"path/filepath"
	"runtime"

	webview2 "github.com/jchv/go-webview2"
)

const nativeWindowAvailable = true

// runNativeWindow shows the launcher in its own window (Microsoft Edge
// WebView2, built into Windows 10 and 11) and returns when it is closed.
// It returns false when WebView2 isn't installed, so a browser is used.
func runNativeWindow(dataDir, u string, size *WindowSize) bool {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// WebView2 sizes windows in the screen's own pixels
	k := size.scale()
	px := func(n int) uint { return uint(float64(n) * k) }
	sw, sh := size.startSize()
	mw, mh := size.limit()
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		DataPath:  filepath.Join(dataDir, "webview2"),
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title:  appName,
			Width:  px(sw),
			Height: px(sh),
			IconId: 1, // the app icon in the exe's resources
			Center: true,
		},
	})
	if w == nil {
		return false
	}
	defer w.Destroy()
	w.SetSize(int(px(min(1000, mw))), int(px(min(640, mh))), webview2.HintMin)
	resize := func(cw, ch int) { w.Dispatch(func() { w.SetSize(int(px(cw)), int(px(ch)), webview2.HintNone) }) }
	resizeWindow.Store(&resize)
	defer resizeWindow.Store(nil)
	w.Navigate(u)
	w.Run()
	return true
}

func (ws *WindowSize) scale() float64 {
	if ws == nil || ws.DPR < 1 || ws.DPR > 4 {
		return 1
	}
	return ws.DPR
}
