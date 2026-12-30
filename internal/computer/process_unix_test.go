//go:build !windows

package computer

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A request belongs to the connection that asked it: when the connection
// ends, what it started is stopped rather than left running for an answer
// nobody will read.
func TestARequestEndsWithItsConnection(t *testing.T) {
	root := t.TempDir()
	connection := &fakeConnection{incoming: make(chan message, 8), outgoing: make(chan message, 8)}
	done := make(chan error, 1)
	go func() {
		done <- Serve(context.Background(), connection, &Options{Token: "t", Name: "laptop", Home: root})
	}()
	connection.next(t, "hello")
	connection.incoming <- message{Type: "welcome", Protocol: Protocol}

	started := filepath.Join(root, "started")
	encoded, _ := json.Marshal(ShellArguments{Command: "echo $$ > starting && mv starting started && exec sleep 10", Timeout: 60})
	connection.incoming <- message{Type: "act", ID: 1, Action: "shell", Arguments: encoded}
	waitForFile(t, started)
	processIdBytes, err := os.ReadFile(started)
	if err != nil {
		t.Fatal(err)
	}
	processId, err := strconv.Atoi(strings.TrimSpace(string(processIdBytes)))
	if err != nil || processId <= 0 {
		t.Fatalf("invalid process id %q", processIdBytes)
	}
	close(connection.incoming)

	// Catch a missing group kill before exec.Cmd.WaitDelay kills the shell itself.
	deadline := time.After(1500 * time.Millisecond)
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		err := syscall.Kill(processId, 0)
		if err == syscall.ESRCH {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		select {
		case <-deadline:
			t.Fatalf("process %d survived the connection", processId)
		case <-ticker.C:
		}
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("Serve did not return when the connection ended")
	}
	if answer := connection.next(t, "result"); answer.IsSuccessful || answer.ID != 1 {
		t.Fatalf("the request was not canceled: %+v", answer)
	}
}
