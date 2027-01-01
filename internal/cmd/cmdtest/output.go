// Package cmdtest captures command output for tests.
package cmdtest

import (
	"io"
	"os"
	"sync"
	"testing"
)

// stdoutLock keeps tests that take over standard output from doing so at once.
var stdoutLock sync.Mutex

// CaptureStandardOutput runs a function and returns what it printed. A test
// that calls it must not be parallel: os.Stdout is swapped for the whole
// process, and every command another parallel test runs reads it.
func CaptureStandardOutput(test *testing.T, run func()) string {
	test.Helper()
	stdoutLock.Lock()
	defer stdoutLock.Unlock()
	reader, writer, err := os.Pipe()
	if err != nil {
		test.Fatal(err)
	}
	original := os.Stdout
	os.Stdout = writer
	done := make(chan string)
	go func() {
		content, _ := io.ReadAll(reader)
		done <- string(content)
	}()
	run()
	os.Stdout = original
	_ = writer.Close()
	return <-done
}
