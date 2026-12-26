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
func runNativeWindow(dataDir, u string) bool {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		DataPath:  filepath.Join(dataDir, "webview2"),
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title:  appName,
			Width:  1440,
			Height: 900,
			IconId: 1, // the app icon in the exe's resources
			Center: true,
		},
	})
	if w == nil {
		return false
	}
	defer w.Destroy()
	w.SetSize(1000, 640, webview2.HintMin)
	w.Navigate(u)
	w.Run()
	return true
}
