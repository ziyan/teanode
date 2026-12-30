package agent

import (
	"context"

	"github.com/ziyan/teanode/internal/db"
)

// The turn itself can use one connection for history, tools or prompt assembly.
// All work beside it shares the other three, including usage writes.
type recallDatabase struct {
	db.Database
	slots chan struct{}
}

type recallDatabaseKey struct{}

func (self *Agent) withRecallDatabase(ctx context.Context) context.Context {
	if ctx.Value(recallDatabaseKey{}) != nil {
		return ctx
	}
	return context.WithValue(ctx, recallDatabaseKey{}, &recallDatabase{Database: self.settings.Database, slots: make(chan struct{}, 3)})
}

func (self *Agent) recallDatabase(ctx context.Context) db.Database {
	if ctx != nil {
		if database, ok := ctx.Value(recallDatabaseKey{}).(*recallDatabase); ok {
			return database
		}
	}
	return self.settings.Database
}

func (self *recallDatabase) Transaction(run func(db.Transaction) error) error {
	return self.TransactionContext(context.Background(), run)
}

func (self *recallDatabase) TransactionContext(ctx context.Context, run func(db.Transaction) error) error {
	select {
	case self.slots <- struct{}{}:
		defer func() { <-self.slots }()
	case <-ctx.Done():
		return ctx.Err()
	}
	return self.Database.TransactionContext(ctx, run)
}

// The first probe may install the extension.
func (self *recallDatabase) VectorIndexing() bool {
	self.slots <- struct{}{}
	defer func() { <-self.slots }()
	return self.Database.VectorIndexing()
}
