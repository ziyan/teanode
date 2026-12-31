package agent

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

type graphOverlapDatabase struct {
	db.Database
	first   chan struct{}
	second  chan struct{}
	release chan struct{}
	calls   atomic.Int32
}

func (self *graphOverlapDatabase) TransactionContext(ctx context.Context, _ func(db.Transaction) error) error {
	switch self.calls.Add(1) {
	case 1:
		close(self.first)
		select {
		case <-self.release:
		case <-ctx.Done():
			return ctx.Err()
		}
	case 2:
		close(self.second)
	}
	return errorprefix.New("agent: fixture read failed")
}

func TestGraphWordSearchOverlapsMeaningAndWaitsForBoth(test *testing.T) {
	for _, cancelFirst := range []bool{false, true} {
		test.Run(map[bool]string{false: "finished", true: "cancelled"}[cancelFirst], func(test *testing.T) {
			database := &graphOverlapDatabase{
				first: make(chan struct{}), second: make(chan struct{}), release: make(chan struct{}),
			}
			defer func() {
				select {
				case <-database.release:
				default:
					close(database.release)
				}
			}()
			run := &AskRun{
				agent:    &Agent{settings: &Settings{Database: database}},
				settings: &AskSettings{Agent: &models.Agent{ID: "fixture-agent"}, Owner: &models.User{Username: "fixture-owner"}},
				meanings: map[string]*meaning{"fixture words": {ModelName: "fixture", Vector: []float32{1}}},
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			completed := make(chan *graphSearch, 1)
			go func() { completed <- run.searchGraph(ctx, "fixture words", 10, nil) }()
			select {
			case <-database.first:
			case <-time.After(3 * time.Second):
				test.Fatal("first read did not start")
			}
			select {
			case <-database.second:
			case <-time.After(3 * time.Second):
				test.Fatal("word and meaning reads did not overlap")
			}
			if cancelFirst {
				cancel()
			} else {
				select {
				case <-completed:
					test.Fatal("recall finished before its first read")
				default:
				}
				close(database.release)
			}
			select {
			case found := <-completed:
				if found == nil || len(found.nodes) != 0 || len(found.facts) != 0 {
					test.Fatalf("failed searches returned %+v", found)
				}
			case <-time.After(3 * time.Second):
				test.Fatal("recall did not wait for the reads to finish")
			}
		})
	}
}
