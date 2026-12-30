// Package ingest reads knowledge sources and files their documents and search vectors.
package ingest

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
)

var log = logging.MustGetLogger("agent")

type Database interface {
	TransactionContext(context.Context, func(db.Transaction) error) error
}

type Device interface {
	Ask(context.Context, string, any, time.Duration) (json.RawMessage, error)
}

type Devices interface {
	Find(agentId, name string) Device
	Claim(name, sourceId string, requestedAt *time.Time) (isFree, isReading bool, otherId string)
	Release(name, sourceId string)
}

type Model interface {
	EmbeddingModel() (string, bool)
	Embed(ctx context.Context, agentId string, texts []string) ([][]float32, error)
}

type SentMessage struct{ To, Subject, Text string }

type Helpers struct {
	OwnAddresses      func(context.Context, *models.User) map[string]bool
	OpenSecret        func(string) (string, error)
	SentMessage       func(context.Context, *models.Mail) (SentMessage, error)
	NextRun           func(*models.AgentKnowledgeSource, *models.User) time.Time
	MemoryLines       func(db.Transaction, string) ([]string, error)
	DescribedHeads    *sync.Map
	ErrDeviceDetached error
}

type Service struct {
	database Database
	files    storage.Files
	devices  Devices
	model    Model
	helpers  Helpers
}

func New(database Database, files storage.Files, devices Devices, model Model, helpers Helpers) *Service {
	return &Service{database: database, files: files, devices: devices, model: model, helpers: helpers}
}

type Run struct {
	Agent      *models.Agent
	Owner      *models.User
	Location   *time.Location
	PersonName string
	Describe   func(ctx context.Context, path string, fields map[string]any) (string, error)
}

func cutRunes(text string, characters int) string {
	runes := []rune(text)
	if len(runes) <= characters {
		return text
	}
	return string(runes[:characters])
}
