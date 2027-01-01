//go:build windows

package computer

import (
	"os"
	"syscall"
)

// processAlive says whether a process is there.
func processAlive(pid int) bool {
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	_ = process.Release()
	return true
}

// stopProcess ends a process; Windows has no gentler signal for a program
// without a console.
func stopProcess(pid int) error {
	process, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return process.Kill()
}
