package operatorjobs

import (
	"sync"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/config"
)

func TestForcedPriceCheckDuringTick(test *testing.T) {
	test.Parallel()
	var waitGroup sync.WaitGroup
	worker := New(nil, config.Default, nil, &waitGroup, nil, nil)
	defer waitGroup.Wait()
	finished := make(chan error)
	go func() {
		_, err := worker.CheckProviderPrices(test.Context(), true)
		finished <- err
	}()
	worker.CheckPricesInBackground(test.Context(), time.Now())
	if err := <-finished; err != nil {
		test.Fatal(err)
	}
}
