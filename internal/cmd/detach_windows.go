//go:build windows

package cmd

import (
	"os/exec"
	"syscall"
)

// Detach starts the background program in a process group and without
// the console that started it, so that closing that window, or a Ctrl+C
// in it later, does not end the program.
func Detach(child *exec.Cmd) {
	const detachedProcess = 0x00000008
	child.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP | detachedProcess}
}
