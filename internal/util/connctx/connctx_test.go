package connctx_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/util/connctx"
)

type testConnection struct {
	close            chan struct{}
	allowSetDeadline bool
	deadline         time.Time
}

func newTestConnection(allowSetDeadline bool) *testConnection {
	return &testConnection{
		close:            make(chan struct{}),
		allowSetDeadline: allowSetDeadline,
	}
}

func (self *testConnection) Close() error {
	close(self.close)
	return nil
}

func (self *testConnection) SetDeadline(deadline time.Time) error {
	if !self.allowSetDeadline {
		return fmt.Errorf("connctx_test: setting deadline is not allowed")
	}
	self.deadline = deadline
	return nil
}

func TestCancel(t *testing.T) {
	t.Parallel()
	connection := newTestConnection(true)
	ctx, cancel := context.WithCancel(context.Background())
	cleanUp := connctx.SetDeadlineAndWatchForCancel(ctx, connection)

	if !connection.deadline.IsZero() {
		t.Fatalf("deadline should not have been set: %v", connection.deadline)
	}

	cancel()

	select {
	case <-connection.close:
	case <-time.After(250 * time.Millisecond):
		t.Fatalf("cancel did not close the connection in time")
	}

	cleanUp()
}

func TestDeadline(t *testing.T) {
	t.Parallel()
	connection := newTestConnection(true)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	cleanUp := connctx.SetDeadlineAndWatchForCancel(ctx, connection)

	if connection.deadline.IsZero() {
		t.Fatalf("deadline should have been set")
	}

	select {
	case <-connection.close:
		t.Fatalf("should have let deadline close the connection")
	case <-time.After(250 * time.Millisecond):
	}

	cleanUp()
	cancel()
}

func TestFakeDeadline(t *testing.T) {
	t.Parallel()
	connection := newTestConnection(false)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	cleanUp := connctx.SetDeadlineAndWatchForCancel(ctx, connection)

	if !connection.deadline.IsZero() {
		t.Fatalf("deadline should not have been allowed: %v", connection.deadline)
	}

	select {
	case <-connection.close:
	case <-time.After(250 * time.Millisecond):
		t.Fatalf("daedline did not close the connection in time")
	}

	cleanUp()
	cancel()
}
