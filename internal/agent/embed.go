package agent

import (
	"context"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// Search by meaning: each message of a mailbox that searches this way gets
// a vector when it arrives (and every earlier one when the mailbox is
// granted), and a search embeds its words and ranks the mailbox's vectors
// by cosine, in the database when it has the vector extension.

// embedCharacters is how much of a message goes into its vector: the subject
// and the start of the text, which is where the meaning is.
const embedCharacters = 4000

// embedText is what is embedded of a message.
func embedText(message *MessageContext) string {
	text := "Subject: " + message.Subject + "\nFrom: " + message.From + "\n\n" + message.Text
	if len(text) > embedCharacters {
		text = text[:embedCharacters]
	}
	return text
}

// runEmbed is the handler for an embed job; its subject is the message.
func (self *Agent) runEmbed(ctx context.Context, run *Run) error {
	if run.Mailbox == nil || run.Source == nil || !run.Source.Granted || !run.Source.Search {
		return nil
	}
	configuration := run.Configuration()
	if !FeatureAllowed(configuration, "search") {
		return nil
	}
	registry := run.Registry()
	if !registry.HasEmbedding() {
		return nil
	}
	selection, err := registry.Embedding()
	if err != nil {
		return err
	}
	var mail *models.Mail
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) error {
		if err := RequireBudget(tx, configuration, run.Agent, run.Owner, time.Now()); err != nil {
			return err
		}
		found, err := tx.GetMails([]string{run.Job.SubjectID}, nil)
		if err != nil {
			return err
		}
		if len(found) > 0 {
			mail = found[0]
		}
		return nil
	}); err != nil {
		return err
	}
	if mail == nil {
		return nil
	}
	message, err := BuildMessageContext(ctx, run.Storage(), mail, embedCharacters, false)
	if err != nil {
		return err
	}
	vectors, usage, err := selection.Embedder.Embed(ctx, llm.EmbedRequest{
		Model: selection.Model, Inputs: []string{embedText(message)},
		Dimensions: selection.Dimensions,
	})
	modelName := selection.Name
	RecordUsage(run.Database(), run.Agent.ID, run.Mailbox.ID, modelName, string(models.AgentJobEmbed), usage)
	if err != nil {
		return errorprefix.Errorf("agent: embedding: %w", err)
	}
	if len(vectors) == 0 || len(vectors[0]) == 0 {
		return errorprefix.Errorf("agent: the model answered with no vector")
	}
	return run.Database().TransactionContext(ctx, func(tx db.Transaction) error {
		return tx.PutMailEmbedding(run.Mailbox.ID, mail.ID, modelName, vectors[0])
	})
}

// backfillEmbeddings queues vectors for every message without one, newest
// first, when the mailbox searches by meaning.
func (self *Agent) backfillEmbeddings(ctx context.Context, run *Run) error {
	configuration := run.Configuration()
	if !run.Source.Search || !FeatureAllowed(configuration, "search") {
		return nil
	}
	registry := run.Registry()
	if !registry.HasEmbedding() {
		return nil
	}
	selection, err := registry.Embedding()
	if err != nil {
		return err
	}
	return run.Database().TransactionContext(ctx, func(tx db.Transaction) error {
		ids, err := tx.ListMailWithoutEmbedding(run.Mailbox.ID, selection.Name, 0)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if _, err := self.Enqueue(tx, models.AgentJobEmbed, run.Agent.ID, run.Mailbox.ID, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// meaningSearch ranks a mailbox's messages against a query and returns the
// closest, best first. Nil when the mailbox has no vectors.
func (self *Agent) meaningSearch(ctx context.Context, agent *models.Agent, mailboxId, query string, limit int) ([]string, error) {
	configuration := self.settings.Configuration()
	if !self.settings.Registry.HasEmbedding() || !FeatureAllowed(configuration, "search") {
		return nil, nil
	}
	selection, err := self.settings.Registry.Embedding()
	if err != nil {
		return nil, err
	}
	modelName := selection.Name
	var hasVectors bool
	if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		hasVectors, err = tx.HasMailEmbedding(mailboxId, modelName)
		return err
	}); err != nil {
		return nil, err
	}
	if !hasVectors {
		return nil, nil
	}
	vectors, usage, err := selection.Embedder.Embed(ctx, llm.EmbedRequest{
		Model: selection.Model, Inputs: []string{strings.TrimSpace(query)},
		Dimensions: selection.Dimensions,
	})
	if agent != nil {
		RecordUsage(self.settings.Database, agent.ID, mailboxId, modelName, "search", usage)
	}
	if err != nil {
		return nil, errorprefix.Errorf("agent: embedding the query: %w", err)
	}
	if len(vectors) == 0 || db.VectorNorm(vectors[0]) == 0 {
		return nil, nil
	}
	var scores []db.Scored
	if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		scores, err = tx.Nearest(db.MailEmbeddingTable, mailboxId, modelName, vectors[0], limit, db.VectorQuery{Floor: meaningFloor})
		return err
	}); err != nil {
		return nil, err
	}
	if len(scores) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(scores))
	for _, score := range scores {
		ids = append(ids, score.ID)
	}
	return ids, nil
}

// meaningFloor is the least similarity a message needs to count as found.
// Embedding models put unrelated text around 0.1 to 0.3 apart; a quarter
// keeps out noise without losing a paraphrase.
const meaningFloor = 0.25

// MeaningSearch is meaningSearch for the API and for tests.
func (self *Agent) MeaningSearch(ctx context.Context, agent *models.Agent, mailboxId, query string, limit int) ([]string, error) {
	return self.meaningSearch(ctx, agent, mailboxId, query, limit)
}
