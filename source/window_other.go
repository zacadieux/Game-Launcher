//go:build !windows && !(linux && cgo)

package main

const nativeWindowAvailable = false

func runNativeWindow(dataDir, u string) bool { return false }
