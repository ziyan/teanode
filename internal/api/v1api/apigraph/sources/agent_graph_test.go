package sources_test

import (
	"context"
	"errors"
	"testing"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/apigraph"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// A source that reads a mailbox is the one place in the graph's API where
// a person names something that is not their own.
//
// The ingest run opens the Sent folder of whatever identifier the source
// carries and makes no check of its own, so the check has to be here. It
// is the same one every mailbox resolver makes: a mailbox that is not
// theirs is not found, because whose it is would otherwise be answered by
// the error.
func TestAKnowledgeSourceTakesOnlyTheCallersOwnMailbox(t *testing.T) {
	t.Parallel()
	database, release := dbtest.AcquireDatabase(t)
	defer release()

	var owner *models.User
	var ownMailbox, strangersMailbox *models.Mailbox
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		if owner, err = tx.CreateUser(&models.User{Username: "source-owner", Name: "Alice Example"}); err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
		if _, err = tx.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true, Name: "Bertie"}); err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
		if ownMailbox, err = tx.CreateMailbox(&models.Mailbox{UserID: owner.ID, Name: "Personal"}); err != nil {
			t.Fatalf("CreateMailbox: %s", err)
		}
		stranger, err := tx.CreateUser(&models.User{Username: "source-stranger", Name: "Carol Example"})
		if err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
		if strangersMailbox, err = tx.CreateMailbox(&models.Mailbox{UserID: stranger.ID, Name: "Personal"}); err != nil {
			t.Fatalf("CreateMailbox: %s", err)
		}
	})

	principal := &api.Principal{
		User: owner,
		Permissions: models.NewEffectivePermissions([]models.Grant{
			{Permission: models.PermissionAgentUse},
			{Permission: models.PermissionMailRead},
		}),
	}
	resolver := newEndpoint(t, database)

	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		ctx := api.ContextWithTransaction(api.ContextWithPrincipal(context.Background(), principal), tx)

		if _, err := resolver.SaveAgentKnowledgeSource(ctx, apigraph.SaveAgentKnowledgeSourceArguments{
			Kind: string(models.SourceSent), Name: "somebody else's sent mail",
			MailboxID: strangersMailbox.ID,
		}); err == nil {
			t.Errorf("a mailbox belonging to somebody else is refused")
		} else if !errors.Is(err, api.ErrNotFound) {
			t.Errorf("and refused as not found rather than as forbidden, which would say it exists: %s", err)
		}

		saved, err := resolver.SaveAgentKnowledgeSource(ctx, apigraph.SaveAgentKnowledgeSourceArguments{
			Kind: string(models.SourceSent), Name: "my sent mail", MailboxID: ownMailbox.ID,
		})
		if err != nil {
			t.Fatalf("their own mailbox is taken: %s", err)
		}
		if saved.Specification.MailboxID != ownMailbox.ID {
			t.Errorf("the source reads %q, want %q", saved.Specification.MailboxID, ownMailbox.ID)
		}
	})
}

// An empty cron means the source is read only when the person asks for
// it (migration 0068), and a save that fills one in takes that away.
//
// The default belongs to a source being made, where "every night at
// twenty past three" is the right answer to a question nobody asked. On
// an update it is an answer to a question nobody asked either, and the
// wrong one: pausing a source and resuming it -- which is one field, done
// from a button -- handed it a nightly schedule it had been deliberately
// set without, and it began reading a checkout every night for ever.
func TestAPausedSourceKeepsAnEmptyCronEmpty(t *testing.T) {
	t.Parallel()
	database, release := dbtest.AcquireDatabase(t)
	defer release()

	var owner *models.User
	var sourceId string
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		if owner, err = tx.CreateUser(&models.User{Username: "cron-owner", Name: "Alice Example"}); err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
		agent, err := tx.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true, Name: "Bertie"})
		if err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
		source, err := tx.PutAgentSource(&models.AgentKnowledgeSource{
			AgentID: agent.ID, Kind: models.SourceComputer, Name: "work", Enabled: true,
			Specification: models.AgentKnowledgeSpecification{
				Computer: "laptop", Path: "/srv/work", Format: models.FormatFiles,
			},
		})
		if err != nil {
			t.Fatalf("PutAgentSource: %s", err)
		}
		if source.Cron != "" {
			t.Fatalf("a source may be stored with no schedule at all, and this one has %q", source.Cron)
		}
		sourceId = source.ID
	})

	principal := &api.Principal{
		User: owner,
		Permissions: models.NewEffectivePermissions([]models.Grant{
			{Permission: models.PermissionAgentUse},
		}),
	}
	resolver := newEndpoint(t, database)

	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		ctx := api.ContextWithTransaction(api.ContextWithPrincipal(context.Background(), principal), tx)

		paused, resumed := false, true
		for _, step := range []struct {
			what    string
			enabled *bool
		}{
			{"pausing it", &paused},
			{"resuming it", &resumed},
			{"renaming it", nil},
		} {
			arguments := apigraph.SaveAgentKnowledgeSourceArguments{SourceID: sourceId, Enabled: step.enabled}
			if step.enabled == nil {
				arguments.Name = "work, the checkout"
			}
			saved, err := resolver.SaveAgentKnowledgeSource(ctx, arguments)
			if err != nil {
				t.Fatalf("%s: %s", step.what, err)
			}
			if saved.Cron != "" {
				t.Errorf("%s left it reading on %q, and it was read only when asked", step.what, saved.Cron)
			}
		}

		// A source being made still gets the nightly default, which is
		// what the field is for.
		made, err := resolver.SaveAgentKnowledgeSource(ctx, apigraph.SaveAgentKnowledgeSourceArguments{
			Kind: string(models.SourceComputer), Name: "notes",
			Computer: "laptop", Path: "/srv/notes",
		})
		if err != nil {
			t.Fatalf("SaveAgentKnowledgeSource: %s", err)
		}
		if made.Cron == "" {
			t.Errorf("a new source is read nightly unless the person says otherwise")
		}
	})
}
