package agent

import (
	"context"
	"time"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/ingest"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
)

type ingestBridge struct{ agent *Agent }

func (self *Agent) ingestJobs() *ingest.Service {
	bridge := ingestBridge{agent: self}
	return ingest.New(self.settings.Database, self.settings.Storage, bridge, bridge, ingest.Helpers{
		OwnAddresses: self.ownAddresses, OpenSecret: self.OpenSecret, NextRun: self.nextRunOf,
		DescribedHeads: &self.describedHeads, ErrDeviceDetached: ErrDeviceDetached,
		MemoryLines: func(tx db.Transaction, agentId string) ([]string, error) {
			return memoryLines(tx, agentId, models.AudienceAsk, 10, false)
		},
		SentMessage: func(ctx context.Context, mail *models.Mail) (ingest.SentMessage, error) {
			message, err := buildMessageContext(ctx, self.settings.Storage, mail, 0, false, false)
			if err != nil {
				return ingest.SentMessage{}, err
			}
			return ingest.SentMessage{To: message.To, Subject: message.Subject, Text: message.Text}, nil
		},
	})
}

func (self *Agent) ingestRun(run *Run) *ingest.Run {
	return &ingest.Run{Agent: run.Agent, Owner: run.Owner, Location: Location(run.Owner), PersonName: personName(run.Owner),
		Describe: func(ctx context.Context, path string, fields map[string]any) (string, error) {
			prompt, err := render("describe_project.txt", fields)
			if err != nil {
				return "", err
			}
			thinking, err := self.think(ctx, run, "Described the checkout "+path, prompt, lookupTools, 0, models.AgentJobIngest, config.AgentWorkScan)
			if err != nil {
				return "", err
			}
			return thinking.Text, nil
		},
	}
}

func (self ingestBridge) Find(agentId, name string) ingest.Device {
	device := self.agent.computerNamed(agentId, name)
	if device == nil {
		return nil
	}
	return device
}

func (self ingestBridge) Claim(name, sourceId string, requestedAt *time.Time) (bool, bool, string) {
	turn := self.agent.claimComputer(name, sourceId, requestedAt)
	return turn.isFree, turn.isReading, turn.other
}

func (self ingestBridge) Release(name, sourceId string) { self.agent.releaseComputer(name, sourceId) }

func (self ingestBridge) EmbeddingModel() (string, bool) {
	_, _, modelName, _, ok := self.agent.embedderFor()
	return modelName, ok
}

func (self ingestBridge) Embed(ctx context.Context, agentId string, texts []string) ([][]float32, error) {
	vectors, _, err := self.agent.embedOrError(ctx, agentId, "ingest", texts)
	return vectors, err
}

func (self *Agent) embedChunks(ctx context.Context, agent *models.Agent, most int) (int, int64, error) {
	return self.ingestJobs().EmbedChunks(ctx, agent, most)
}

func (self *Agent) markSource(ctx context.Context, source *models.AgentKnowledgeSource, cursor map[string]any, counts db.SourceCounts, more bool, failure string, nextRun time.Time) error {
	return self.ingestJobs().MarkSource(ctx, source, cursor, counts, more, failure, nextRun)
}

func (self *Agent) checkSourceRead(ctx context.Context, source *models.AgentKnowledgeSource) error {
	return self.ingestJobs().CheckSourceRead(ctx, source)
}

func DocumentBytes(ctx context.Context, files storage.Files, document *models.AgentDocument) ([]byte, error) {
	return ingest.DocumentBytes(ctx, files, document)
}

type ingestPage = ingest.Page

func (self *Agent) fileComputerPage(ctx context.Context, run *Run, source *models.AgentKnowledgeSource, page ingest.Page, fetch func(computer.ScanEntry) ingest.BlobFetcher) (string, db.SourceCounts, error) {
	return self.ingestJobs().FileComputerPage(ctx, self.ingestRun(run), source, page, fetch)
}

const (
	checkoutFactKey  = ingest.CheckoutFactKey
	componentFactKey = ingest.ComponentFactKey
)

var (
	chunkText              = ingest.ChunkText
	checkoutLocationOf     = ingest.CheckoutLocationOf
	componentLocationOf    = ingest.ComponentLocationOf
	repositoryKeyOf        = ingest.RepositoryKeyOf
	lockIngestSource       = ingest.LockSource
	errIngestSourceChanged = ingest.ErrSourceChanged
)
