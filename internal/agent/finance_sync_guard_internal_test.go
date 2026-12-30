package agent

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/finance"
	"github.com/ziyan/teanode/internal/financejobs"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

type echoingLinker struct {
	isError bool
}

func (self echoingLinker) CreateLinkToken(_ context.Context, _, credential string) (string, error) {
	if self.isError {
		return "", errorprefix.Errorf("agent: cannot repair %s", credential)
	}
	return credential, nil
}

func TestFinanceSyncKeepsAnEchoedCredentialOutOfTheSourceError(t *testing.T) {
	fixture := newFinanceFixture(t, "")
	fixture.provider.result = &finance.SyncResult{Accounts: []finance.Account{inventedAccount()}, NextCursor: "saved"}
	fixture.sync(t)
	fixture.provider.result.NextCursor = "next"
	fixture.provider.err = errorprefix.Errorf("agent: cannot sync %s: %w", financeFixtureCredential, context.Canceled)
	interrupted := fixture.sync(t)
	if interrupted.LastError != "cannot sync the credential: context canceled" {
		t.Fatalf("the stored source error changed: %q", interrupted.LastError)
	}
	if interrupted.Cursor[models.FinanceCursorProviderCursor] != "saved" {
		t.Fatal("an interrupted read advanced the cursor")
	}
	fixture.provider.err = nil
	resumed := fixture.sync(t)
	if len(fixture.provider.cursors) != 3 || fixture.provider.cursors[2] != "saved" || resumed.Cursor[models.FinanceCursorProviderCursor] != "next" {
		t.Fatal("the retry did not continue from the saved cursor")
	}
	fixture.provider.result.NextCursor = financeFixtureCredential
	source := fixture.sync(t)
	if source.LastError == "" || source.Cursor[models.FinanceCursorProviderCursor] != "next" {
		t.Fatal("a credential returned as a cursor must not be saved")
	}
	sealed, err := fixture.worker.SealSecret("https://reader:1@bridge.example.com/simplefin")
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.database.TransactionContext(t.Context(), func(tx db.Transaction) error {
		for _, isError := range []bool{true, false} {
			token, err := fixture.worker.RepairFinanceLinkToken(t.Context(), tx, source, func() (financejobs.Linker, error) {
				return echoingLinker{isError: isError}, nil
			})
			if token != "" || err == nil || strings.Contains(err.Error(), financeFixtureCredential) {
				t.Error("repair must reject a credential echoed in a token or error")
			}
			if isError && err != nil && err.Error() != "cannot repair the credential" {
				t.Errorf("the repair error changed: %q", err.Error())
			}
		}
		return tx.PutAgentSourceSecret(fixture.agent.ID, &models.AgentSourceSecret{SourceID: source.ID, Key: models.FinanceCredentialSecretKey, Value: sealed})
	}); err != nil {
		t.Fatal(err)
	}
	fixture.provider.result.NextCursor = `{"account":12345}`
	if saved := fixture.sync(t); saved.Cursor[models.FinanceCursorProviderCursor] != fixture.provider.result.NextCursor {
		t.Fatal("a timestamp sharing a digit with a password is a valid cursor")
	}
}

const (
	financeCatchUpEvery           = 5 * time.Minute
	financeSignInRequiredError    = "the institution needs you to sign in again"
	financeCredentialRefusedError = "the institution's access was revoked at the provider; delete this finance source and link the institution again"
)

func (self *Agent) afterFinanceSync(ctx context.Context, run *Run, source *models.AgentKnowledgeSource, applied *db.FinanceSyncApplied, syncedOn string, isWholeHistory, isRemappingDue bool) error {
	return self.financeJobs().AfterFinanceSync(ctx, self.financeRun(run), source, applied, syncedOn, isWholeHistory, isRemappingDue)
}
