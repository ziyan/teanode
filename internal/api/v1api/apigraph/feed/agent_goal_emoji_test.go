package feed_test

import (
	"context"
	"testing"
	"time"

	agentpackage "github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/apigraph/feed"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// A goal has one emoji: the one it was started with, else one chosen from its
// words; the person changes it, a text that is not one emoji is refused, and
// a goal stored with none is read with the one its words call for.
func TestAGoalHasOneEmojiThatCanBeChosenAndChanged(t *testing.T) {
	t.Parallel()
	database, release := dbtest.AcquireDatabase(t)
	defer release()

	var person *models.User
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		if person, err = tx.CreateUser(&models.User{Username: "emojikeeper", Name: "Example Keeper"}); err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
		if _, err := tx.CreateAgent(&models.Agent{UserID: person.ID, Enabled: true}); err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
	})
	configuration := config.Default()
	configuration.Agent.Enabled = true
	worker := agentpackage.New(&agentpackage.Settings{
		Database:      database,
		Configuration: func() *config.Configuration { return configuration },
		Instance:      "test", Tick: time.Hour,
	})
	resolver := newEndpoint(t, database, config.NewMemoryStore(configuration), nil, &api.Settings{Agent: worker})
	principal := &api.Principal{User: person, Permissions: models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionAgentUse}})}
	within := func(function func(ctx context.Context)) {
		dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
			function(api.ContextWithTransaction(api.ContextWithPrincipal(context.Background(), principal), tx))
		})
	}
	text := func(value string) *string { return &value }

	var chosenId, givenId string
	within(func(ctx context.Context) {
		chosen, err := resolver.StartAgentGoal(ctx, feed.StartAgentGoalArguments{GoalTitle: "Plan the autumn trip", GoalDescription: "Find flights and a hotel."})
		if err != nil || chosen.GoalEmoji != "✈️" {
			t.Fatalf("started with none: %+v %v", chosen, err)
		}
		chosenId = chosen.ConversationID
		given, err := resolver.StartAgentGoal(ctx, feed.StartAgentGoalArguments{GoalTitle: "Plan the autumn trip", GoalDescription: "Find flights and a hotel.", GoalEmoji: text("🍂")})
		if err != nil || given.GoalEmoji != "🍂" {
			t.Fatalf("started with one: %+v %v", given, err)
		}
		givenId = given.ConversationID
		for _, refused := range []string{"trip", "🍂🍂", "🍂 x"} {
			if _, err := resolver.StartAgentGoal(ctx, feed.StartAgentGoalArguments{GoalTitle: "Refused", GoalDescription: "Nothing.", GoalEmoji: text(refused)}); err == nil {
				t.Errorf("started with the emoji %q", refused)
			}
		}
	})

	within(func(ctx context.Context) {
		changed, err := resolver.UpdateAgentGoal(ctx, feed.UpdateAgentGoalArguments{ConversationID: givenId, GoalEmoji: text("🌱")})
		if err != nil || changed.GoalEmoji != "🌱" || changed.GoalTitle != "Plan the autumn trip" {
			t.Fatalf("changed: %+v %v", changed, err)
		}
		if _, err := resolver.UpdateAgentGoal(ctx, feed.UpdateAgentGoalArguments{ConversationID: givenId, GoalEmoji: text("seed")}); err == nil {
			t.Errorf("changed to text that is not an emoji")
		}
		// An empty one asks for a fresh choice from the words.
		fresh, err := resolver.UpdateAgentGoal(ctx, feed.UpdateAgentGoalArguments{ConversationID: givenId, GoalTitle: text("Weekly grocery list"), GoalEmoji: text("")})
		if err != nil || fresh.GoalEmoji != "🛒" {
			t.Fatalf("chosen afresh: %+v %v", fresh, err)
		}
		// Changing something else leaves the emoji.
		renamed, err := resolver.UpdateAgentGoal(ctx, feed.UpdateAgentGoalArguments{ConversationID: givenId, GoalTitle: text("Pantry list")})
		if err != nil || renamed.GoalEmoji != "🛒" {
			t.Fatalf("renamed: %+v %v", renamed, err)
		}
	})

	// A goal stored with no emoji, as every one before the migration is, is
	// read with the one its words call for, and the row is not rewritten.
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		if _, err := tx.UpdateAgentConversation(chosenId, func(goal *models.AgentConversation) error {
			goal.GoalEmoji = ""
			return nil
		}); err != nil {
			t.Fatalf("UpdateAgentConversation: %s", err)
		}
	})
	within(func(ctx context.Context) {
		read, err := resolver.GetAgentGoal(ctx, feed.GetAgentGoalArguments{ConversationID: chosenId})
		if err != nil || read.GoalEmoji != "✈️" {
			t.Fatalf("read with none stored: %+v %v", read, err)
		}
	})
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		goal, err := tx.GetAgentConversation(chosenId)
		if err != nil || goal.GoalEmoji != "" {
			t.Errorf("the stored emoji is %q (%v), expected it left empty", goal.GoalEmoji, err)
		}
	})
}
