package passwords_test

import (
	"context"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/apigraph"
	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// Passwords is open only to a run the person started with their own tap. The
// surface a request names is the client's word: a command line token that
// says "drawer" starts a run that cannot list or read anything in Passwords,
// and neither can a run an operator started as the person or in their
// conversation. The dashboard's session and the phone app can.
func TestOnlyThePersonsOwnTapStartsARunThatMayUsePasswords(t *testing.T) {
	t.Parallel()
	world := newChatWorld(t)
	world.WithModel(t, []string{graphtest.DentistRound})
	var conversation *models.AgentConversation
	dbtest.RunTransactionOn(t, world.Database, func(tx db.Transaction) {
		var err error
		if conversation, err = tx.CreateAgentConversation(&models.AgentConversation{AgentID: world.carolAgent.ID, Kind: models.AgentConversationNamed, Surface: "drawer", LastAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
	})

	personGrants := models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionAgentUse}})
	operatorGrants := models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionAgentUse}, {Permission: models.PermissionAgentAct}})
	for name, test := range map[string]struct {
		principal      *api.Principal
		conversationId string
		surface        string
		expected       bool
	}{
		"the dashboard's session":                   {principal: &api.Principal{User: world.Frank, Permissions: personGrants, CredentialKind: models.CredentialSession}, surface: "drawer", expected: true},
		"the dashboard's session naming the cli":    {principal: &api.Principal{User: world.Frank, Permissions: personGrants, CredentialKind: models.CredentialSession}, surface: "cli", expected: true},
		"the phone app":                             {principal: &api.Principal{User: world.Frank, Permissions: personGrants, CredentialKind: models.CredentialApp}, surface: "ios", expected: true},
		"a command line token naming the drawer":    {principal: &api.Principal{User: world.Frank, Permissions: personGrants, CredentialKind: models.CredentialToken}, surface: "drawer"},
		"a command line token naming the phone":     {principal: &api.Principal{User: world.Frank, Permissions: personGrants, CredentialKind: models.CredentialToken}, surface: "ios"},
		"a token naming the extension":              {principal: &api.Principal{User: world.Frank, Permissions: personGrants, CredentialKind: models.CredentialToken}, surface: "extension"},
		"a request with no credential kind":         {principal: &api.Principal{User: world.Frank, Permissions: personGrants}, surface: "drawer"},
		"an operator signed in as the person":       {principal: &api.Principal{User: world.Frank, Impersonator: world.Heidi, Permissions: personGrants, CredentialKind: models.CredentialSession}, surface: "drawer"},
		"an operator speaking into their dashboard": {principal: &api.Principal{User: world.Frank, Permissions: operatorGrants, CredentialKind: models.CredentialSession}, conversationId: conversation.ID, surface: "drawer"},
		"an operator's phone speaking into theirs":  {principal: &api.Principal{User: world.Frank, Permissions: operatorGrants, CredentialKind: models.CredentialApp}, conversationId: conversation.ID, surface: "ios"},
	} {
		t.Run(name, func(t *testing.T) {
			var turn *apigraph.AgentTurnView
			dbtest.RunTransactionOn(t, world.Database, func(tx db.Transaction) {
				ctx := api.ContextWithTransaction(api.ContextWithPrincipal(context.Background(), test.principal), tx)
				var err error
				if turn, err = world.graph.AskAgent(ctx, apigraph.AskAgentArguments{Message: "What is on tomorrow?", ConversationID: test.conversationId, Surface: test.surface}); err != nil {
					t.Fatalf("AskAgent: %s", err)
				}
			})
			run := world.Worker.FindRun(turn.RunID)
			if run == nil {
				t.Fatal("the run is not known")
			}
			if got := run.IsStartedByPerson(); got != test.expected {
				t.Fatalf("IsStartedByPerson = %v, want %v", got, test.expected)
			}
		})
	}
}

// A card the person's own run raised, answered after that run had ended,
// carries on as the person's run only when the answer was also the person's
// own tap. The same late answer made with a command line token, an app
// password or by an operator signed in as the person resumes the run, but it
// may not use Passwords.
func TestALateAnswerCarriesOnAsThePersonsRunOnlyWhenItWasTheirTap(t *testing.T) {
	t.Parallel()
	world := newChatWorld(t)
	world.WithModel(t, []string{graphtest.DentistRound, graphtest.DentistRound, graphtest.DentistRound, graphtest.DentistRound})
	frankAgent := world.AgentOf(t, world.Frank)
	grants := models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionAgentUse}})

	for name, test := range map[string]struct {
		principal *api.Principal
		expected  bool
	}{
		"the dashboard's session":             {principal: &api.Principal{User: world.Frank, Permissions: grants, CredentialKind: models.CredentialSession}, expected: true},
		"the phone app":                       {principal: &api.Principal{User: world.Frank, Permissions: grants, CredentialKind: models.CredentialApp}, expected: true},
		"a command line token":                {principal: &api.Principal{User: world.Frank, Permissions: grants, CredentialKind: models.CredentialToken}},
		"an operator signed in as the person": {principal: &api.Principal{User: world.Frank, Impersonator: world.Heidi, Permissions: grants, CredentialKind: models.CredentialSession}},
	} {
		t.Run(name, func(t *testing.T) {
			var conversation *models.AgentConversation
			var card *models.AgentInteraction
			dbtest.RunTransactionOn(t, world.Database, func(tx db.Transaction) {
				var err error
				if conversation, err = tx.CreateAgentConversation(&models.AgentConversation{AgentID: frankAgent.ID, Kind: models.AgentConversationNamed, Surface: "drawer", LastAt: time.Now()}); err != nil {
					t.Fatal(err)
				}
				// The run that raised the card ended long ago, and the person's own tap started it.
				if card, err = tx.CreateAgentInteraction(&models.AgentInteraction{
					AgentID: frankAgent.ID, ConversationID: conversation.ID, RunID: "run-" + conversation.ID, CallID: "call-" + conversation.ID,
					InteractionKind: models.InteractionQuestion, ToolName: "ask_user", InteractionText: "Which account?", IsStartedByPerson: true,
				}); err != nil {
					t.Fatal(err)
				}
			})
			dbtest.RunTransactionOn(t, world.Database, func(tx db.Transaction) {
				ctx := api.ContextWithTransaction(api.ContextWithPrincipal(context.Background(), test.principal), tx)
				if isAnswered, err := world.graph.AnswerAgentQuestion(ctx, apigraph.AnswerAgentQuestionArguments{RunID: card.RunID, CallID: card.CallID, Answer: "Work"}); err != nil || !isAnswered {
					t.Fatalf("AnswerAgentQuestion: %v %v", isAnswered, err)
				}
			})
			run := world.Worker.LatestIn(conversation.ID)
			if run == nil {
				t.Fatal("the late answer started no run")
			}
			if got := run.IsStartedByPerson(); got != test.expected {
				t.Fatalf("the run that carries the answer on IsStartedByPerson = %v, want %v", got, test.expected)
			}
			world.Worker.Wait()
		})
	}
}

type chatWorld struct {
	*graphtest.Chat
	graph      apigraph.Mutation
	carolAgent *models.Agent
}

func newChatWorld(t *testing.T) *chatWorld {
	t.Helper()
	server := graphtest.NewServer(t)
	settings := &api.Settings{}
	component, err := apigraph.New(server.Database, server.Config, server.Files, nil, nil, nil, nil, server.Authenticator, nil, settings)
	if err != nil {
		t.Fatal(err)
	}
	people := graphtest.NewCirclePeople(t, server.Database)
	shared := graphtest.NewChat(t, server.Database, settings, true)
	shared.Operations = func(owner *models.User, permissions *models.EffectivePermissions) (agent.Operations, error) {
		return apigraph.NewAgentOperations(component, owner, permissions)
	}
	return &chatWorld{Chat: shared, graph: component.(apigraph.Mutation), carolAgent: people.CarolAgent}
}
