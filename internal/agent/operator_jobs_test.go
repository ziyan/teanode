package agent

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
)

type blockedStorageSample struct {
	db.Database
	started chan struct{}
	release chan struct{}
}

func (self *blockedStorageSample) TransactionContext(ctx context.Context, _ func(db.Transaction) error) error {
	close(self.started)
	<-self.release
	return ctx.Err()
}

func TestStopWaitsForStorageSample(test *testing.T) {
	test.Parallel()
	synctest.Test(test, func(test *testing.T) {
		database := &blockedStorageSample{started: make(chan struct{}), release: make(chan struct{})}
		worker := New(&Settings{Database: database, Configuration: config.Default})
		worker.operatorJobs.SampleStorageInBackground(worker.ctx, time.Now())
		<-database.started
		stopped := make(chan struct{})
		go func() {
			worker.Stop()
			close(stopped)
		}()
		<-worker.ctx.Done()
		synctest.Wait()
		select {
		case <-stopped:
			test.Error("Stop returned before the storage sample finished")
		default:
		}
		close(database.release)
		<-stopped
	})
}
