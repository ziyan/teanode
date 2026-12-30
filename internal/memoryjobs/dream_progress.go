package memoryjobs

import (
	"context"
	"sync"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

// DreamBookkeeping gives completed work a bounded time to be filed after cancellation.
func DreamBookkeeping(ctx context.Context, run *DreamRun, apply func(db.Transaction) error) error {
	completionContext, cancelCompletion := context.WithTimeout(context.WithoutCancel(ctx), run.CompletionTimeout)
	defer cancelCompletion()
	return run.Database().TransactionContext(completionContext, apply)
}

type DigestCompletion func(db.Transaction, []*models.AgentDocument, int) error

func DreamDigestCompletion(record *models.AgentDream, budget *DreamBudget, mutex *sync.Mutex) DigestCompletion {
	return func(transaction db.Transaction, documents []*models.AgentDocument, filedCount int) error {
		documentIds := make([]string, 0, len(documents))
		for _, document := range documents {
			documentIds = append(documentIds, document.ID)
		}
		if err := transaction.MarkAgentDocumentsDigested(documentIds, time.Now()); err != nil {
			return err
		}
		progress := &models.AgentDream{ID: record.ID, AgentID: record.AgentID, Backlog: record.Backlog, Tokens: budget.spentSoFar()}
		if err := transaction.AdvanceAgentDreamProgress(progress, len(documents), filedCount); err != nil {
			return err
		}
		transaction.AfterCommit(func() {
			mutex.Lock()
			defer mutex.Unlock()
			record.Digested += len(documents)
			record.Filed += filedCount
		})
		return nil
	}
}

func CompleteDigestWithoutFacts(ctx context.Context, run *DreamRun, documents []*models.AgentDocument, complete DigestCompletion) bool {
	if complete == nil {
		return true
	}
	if err := DreamBookkeeping(ctx, run, func(transaction db.Transaction) error {
		return complete(transaction, documents, 0)
	}); err != nil {
		log.Warningf("cannot record a completed dream batch: %s", err)
		return false
	}
	return true
}
