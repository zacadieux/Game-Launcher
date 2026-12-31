//go:build !windows && !(linux && cgo)

package main

const nativeWindowAvailable = false

func runNativeWindow(dataDir, u string, size *WindowSize) bool { return false }
