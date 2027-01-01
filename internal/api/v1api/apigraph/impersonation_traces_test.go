package apigraph

import (
	"context"
	"testing"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// An operator signed in as a person leaves no trace of having looked: the
// cards they scrolled past stay unread, the ideas stay unshown, and the
// page they hold open does not say the person is here. The person's own
// calls still do all three.
func TestAnImpersonatorLeavesNoTraceOfLooking(t *testing.T) {
	t.Parallel()
	world := graphtest.NewFeedWorld(t)
	component, err := New(world.Database, world.Config, nil, nil, nil, nil, nil, nil, nil, world.Settings)
	if err != nil {
		t.Fatal(err)
	}
	resolver := component.(*graph)
	var operator *models.User
	dbtest.RunTransactionOn(t, world.Database, func(tx db.Transaction) {
		var err error
		if operator, err = tx.CreateUser(&models.User{Username: "operator", Name: "Example Operator"}); err != nil {
			t.Fatal(err)
		}
	})
	asOperator := func(function func(ctx context.Context)) {
		principal := &api.Principal{
			User:           world.Person,
			Impersonator:   operator,
			Permissions:    models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionAgentUse}}),
			CredentialKind: models.CredentialSession,
		}
		dbtest.RunTransactionOn(t, world.Database, func(tx db.Transaction) {
			function(api.ContextWithTransaction(api.ContextWithPrincipal(context.Background(), principal), tx))
		})
	}

	var cardId string
	world.Within(world.Person, func(ctx context.Context) {
		card, err := resolver.PostAgentFeedItem(ctx, PostAgentFeedItemArguments{Title: "A card to read"})
		if err != nil {
			t.Fatal(err)
		}
		cardId = card.FeedItemID
	})

	isTrue := true
	asOperator(func(ctx context.Context) {
		if readCount, err := resolver.MarkAgentFeedRead(ctx, MarkAgentFeedReadArguments{FeedItemIDs: []string{cardId}}); err != nil || readCount != 0 {
			t.Fatalf("the operator marked %d cards read (%v)", readCount, err)
		}
		if isShown, err := resolver.MarkAgentIdeasShown(ctx, MarkAgentIdeasShownArguments{IdeaIDs: []string{"an-idea"}}); err != nil || isShown {
			t.Fatalf("the operator marked ideas shown: %v %v", isShown, err)
		}
		if isReported, err := resolver.ReportAgentPresence(ctx, ReportAgentPresenceArguments{IsVisible: true}); err != nil || isReported {
			t.Fatalf("the operator's page was reported as the person here: %v %v", isReported, err)
		}
	})
	world.Within(world.Person, func(ctx context.Context) {
		unread, err := resolver.ListAgentFeed(ctx, ListAgentFeedArguments{IsUnreadOnly: &isTrue})
		if err != nil || len(unread.FeedItems) != 1 {
			t.Fatalf("the card the operator saw is no longer unread: %+v %v", unread, err)
		}
		if readCount, err := resolver.MarkAgentFeedRead(ctx, MarkAgentFeedReadArguments{FeedItemIDs: []string{cardId}}); err != nil || readCount != 1 {
			t.Fatalf("the person could not read their own card: %d %v", readCount, err)
		}
	})
}
