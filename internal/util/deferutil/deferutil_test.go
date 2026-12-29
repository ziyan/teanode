package deferutil_test

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/ziyan/teanode/internal/util/deferutil"
)

// TestRecoverContainsThePanic is the whole point: a panic in one goroutine
// must not reach the runtime and take the process with it. Without the guard,
// this test binary would crash rather than fail.
func TestRecoverContainsThePanic(t *testing.T) {
	var waitGroup sync.WaitGroup
	waitGroup.Add(1)

	go func() {
		defer waitGroup.Done()
		defer deferutil.Recover()
		panic("deferutil_test: a malformed message tripped something")
	}()

	waitGroup.Wait()
}

func TestRecoverIsHarmlessWithoutAPanic(t *testing.T) {
	var reached bool
	func() {
		defer deferutil.Recover()
		reached = true
	}()
	if !reached {
		t.Error("the guarded function did not run")
	}
}

func TestRecoverWith(t *testing.T) {
	var waitGroup sync.WaitGroup
	waitGroup.Add(1)

	go func() {
		defer waitGroup.Done()
		defer deferutil.RecoverWith("delivering a message")
		var deliveries []string
		_ = deliveries[5] // out of range on purpose
	}()

	waitGroup.Wait()
}

// TestProtectSaysWhatPanicked checks that somebody waiting for an outcome gets
// one, whatever happens in what they wait for.
func TestProtectSaysWhatPanicked(t *testing.T) {
	t.Parallel()
	if err := deferutil.Protect(func() error { return nil }); err != nil {
		t.Errorf("a run that worked answers %v", err)
	}
	failure := errors.New("deferutil_test: it did not work")
	if err := deferutil.Protect(func() error { return failure }); !errors.Is(err, failure) {
		t.Errorf("a run that failed answers %v", err)
	}
	if err := deferutil.Protect(func() error { panic("deferutil_test: a bug") }); err == nil || !strings.Contains(err.Error(), "a bug") {
		t.Errorf("a run that panicked answers %v", err)
	}
}
