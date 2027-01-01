//go:build !windows

package computer

import (
	"errors"
	"syscall"
)

// processAlive says whether a process is there to be signalled.
func processAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// stopProcess asks a process to end.
func stopProcess(pid int) error {
	return syscall.Kill(pid, syscall.SIGTERM)
}
