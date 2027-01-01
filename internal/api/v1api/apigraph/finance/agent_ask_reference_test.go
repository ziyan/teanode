package finance_test

import (
	"context"
	"errors"
	"testing"

	agentpackage "github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/apigraph"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

// A turn pointing at a finance transaction is refused unless the
// transaction is the asking agent's own, as a file that is not its own
// is; the owner's passes the check and goes on to the agent, which here
// has no model to answer with.
func TestAskAgentRefusesAnotherAgentsFinanceTransaction(test *testing.T) {
	fixture := newFinanceFixture(test, true)
	_, _, transactions := fixture.seedFinanceSource(test)
	arguments := apigraph.AskAgentArguments{
		Message:    "What is this charge?",
		References: []models.AgentReference{{FinanceTransactionID: transactions[0].ID}},
	}
	fixture.as(test, fixture.stranger, func(ctx context.Context, tx db.Transaction) {
		if _, err := fixture.resolver.AskAgent(ctx, arguments); !errors.Is(err, api.ErrNotFound) {
			test.Errorf("another person's transaction answered %v", err)
		}
	})
	fixture.as(test, fixture.owner, func(ctx context.Context, tx db.Transaction) {
		if _, err := fixture.resolver.AskAgent(ctx, arguments); !errors.Is(err, agentpackage.ErrUnavailable) {
			test.Errorf("the owner's transaction answered %v", err)
		}
	})
}

// A turn pointing at a recording is refused unless the recording is the
// asking person's own, the same way.
func TestAskAgentRefusesAnotherPersonsRecording(test *testing.T) {
	fixture := newFinanceFixture(test, true)
	var recording *models.Recording
	fixture.as(test, fixture.owner, func(ctx context.Context, tx db.Transaction) {
		var err error
		if recording, err = tx.CreateRecording(&models.Recording{UserID: fixture.owner.ID, ClientRecordingID: "invented", RecordingOrigin: models.RecordingOriginAudioImport}); err != nil {
			test.Fatalf("CreateRecording: %s", err)
		}
	})
	arguments := apigraph.AskAgentArguments{
		Message:    "What was said?",
		References: []models.AgentReference{{RecordingID: recording.ID}},
	}
	fixture.as(test, fixture.stranger, func(ctx context.Context, tx db.Transaction) {
		if _, err := fixture.resolver.AskAgent(ctx, arguments); !errors.Is(err, api.ErrNotFound) {
			test.Errorf("another person's recording answered %v", err)
		}
	})
	fixture.as(test, fixture.owner, func(ctx context.Context, tx db.Transaction) {
		if _, err := fixture.resolver.AskAgent(ctx, arguments); !errors.Is(err, agentpackage.ErrUnavailable) {
			test.Errorf("the owner's recording answered %v", err)
		}
	})
}

// A turn pointing at a photo is refused unless the photo is the asking
// person's own and not deleted, the same way.
func TestAskAgentRefusesAnotherPersonsPhoto(test *testing.T) {
	fixture := newFinanceFixture(test, true)
	var photo *models.Photo
	fixture.as(test, fixture.owner, func(ctx context.Context, tx db.Transaction) {
		var err error
		if photo, _, err = tx.CreatePhoto(&models.Photo{UserID: fixture.owner.ID, ClientPhotoID: "invented", PhotoKind: models.PhotoKindPicture, PhotoSource: models.PhotoSourceCommandLine}); err != nil {
			test.Fatalf("CreatePhoto: %s", err)
		}
	})
	arguments := apigraph.AskAgentArguments{
		Message:    "Where was this?",
		References: []models.AgentReference{{PhotoID: photo.ID}},
	}
	fixture.as(test, fixture.stranger, func(ctx context.Context, tx db.Transaction) {
		if _, err := fixture.resolver.AskAgent(ctx, arguments); !errors.Is(err, api.ErrNotFound) {
			test.Errorf("another person's photo answered %v", err)
		}
	})
	fixture.as(test, fixture.owner, func(ctx context.Context, tx db.Transaction) {
		if _, err := fixture.resolver.AskAgent(ctx, arguments); !errors.Is(err, agentpackage.ErrUnavailable) {
			test.Errorf("the owner's photo answered %v", err)
		}
	})
}
