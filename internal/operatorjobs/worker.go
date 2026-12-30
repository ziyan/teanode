// Package operatorjobs checks provider prices and samples server storage.
package operatorjobs

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
)

var log = logging.MustGetLogger("agent")

type Worker struct {
	database            db.Database
	configuration       func() *config.Configuration
	updateConfiguration func(func(*config.Configuration) error) error
	waitGroup           *sync.WaitGroup
	tellAgent           func(context.Context, db.Database, string, string, string) error
	turnRunning         error

	priceCheckMutex   sync.Mutex
	lastPriceCheck    time.Time
	checkingPrices    atomic.Bool
	lastStorageSample time.Time
	samplingStorage   atomic.Bool
}

func New(database db.Database, configuration func() *config.Configuration,
	updateConfiguration func(func(*config.Configuration) error) error, waitGroup *sync.WaitGroup,
	tellAgent func(context.Context, db.Database, string, string, string) error, turnRunning error,
) *Worker {
	return &Worker{
		database:            database,
		configuration:       configuration,
		updateConfiguration: updateConfiguration,
		waitGroup:           waitGroup,
		tellAgent:           tellAgent,
		turnRunning:         turnRunning,
	}
}
