package periodic_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/util/periodic"
)

// TestARunThatPanicsIsFollowedByTheNext checks that one bad run costs that run,
// not the process and not the runs after it.
func TestARunThatPanicsIsFollowedByTheNext(t *testing.T) {
	t.Parallel()
	var waitGroup sync.WaitGroup
	hasRunAgain := make(chan struct{})
	runCount := 0
	worker := periodic.New(context.Background(), &waitGroup, func(context.Context) error {
		runCount++
		switch runCount {
		case 1:
			panic("periodic_test: a bug")
		case 2:
			close(hasRunAgain)
		}
		return nil
	}, &periodic.Settings{Name: "a job", Interval: time.Millisecond})
	worker.Start()
	select {
	case <-hasRunAgain:
	case <-time.After(10 * time.Second):
		t.Error("nothing ran after the panic")
	}
	worker.Stop()
	waitGroup.Wait()
}
