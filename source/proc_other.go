//go:build !windows

package main

import (
	"os/exec"
	"syscall"
)

// games keep running in their own session if the launcher quits
func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

// freeSpace is how many bytes the user can still write on dir's disk.
func freeSpace(dir string) (int64, bool) {
	var st syscall.Statfs_t
	if syscall.Statfs(dir, &st) != nil {
		return 0, false
	}
	return int64(st.Bavail) * int64(st.Bsize), true
}
