// Package journal resolves journal entries and settings.
package journal

import (
	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/config"
)

var log = logging.MustGetLogger("apigraph")

type JournalResolver struct {
	Config config.Store
}
