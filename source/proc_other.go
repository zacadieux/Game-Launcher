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
