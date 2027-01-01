//go:build !windows

package cmd

import (
	"os/exec"
	"syscall"
)

// Detach puts the background program in a session of its own, so that
// closing the terminal that started it does not end it.
func Detach(child *exec.Cmd) {
	child.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
