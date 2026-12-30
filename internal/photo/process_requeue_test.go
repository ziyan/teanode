package photo

import (
	"context"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
)

type previewRepairDatabase struct {
	db.Database
	transactionCount int
}

func (self *previewRepairDatabase) TransactionContext(ctx context.Context, work func(db.Transaction) error) error {
	self.transactionCount++
	return self.Database.TransactionContext(ctx, work)
}

func TestIdlePreviewRepairSkipsTheDatabaseUntilTomorrow(test *testing.T) {
	test.Parallel()
	database, release := dbtest.AcquireDatabase(test)
	defer release()
	counted := &previewRepairDatabase{Database: database}
	store := New(counted, nil, nil)
	now := time.Now()
	store.now = func() time.Time { return now }
	check := func(elapsed time.Duration, wantCount int) {
		test.Helper()
		now = now.Add(elapsed)
		if err := store.requeuePhotosWithoutPreviews(test.Context()); err != nil {
			test.Fatal(err)
		}
		if counted.transactionCount != wantCount {
			test.Fatalf("after another %s: got %d transactions, want %d", elapsed, counted.transactionCount, wantCount)
		}
	}
	check(0, 1)
	check(time.Minute, 1)
	check(24*time.Hour-time.Minute, 2)
}
