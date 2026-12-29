package apigraph

import (
	"errors"
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/graphapi"
)

// An operator signed in as a person makes no credential that outlives the
// visit: not a token, not a longer life for one, not a passkey, not an app
// password. The person makes them; the same calls work for them.
func TestAnImpersonatorMakesNoLastingCredential(test *testing.T) {
	test.Parallel()
	fixture := newSetupProfileFixture(test)
	operatorId := dbtest.CreateUser(test, fixture.database, "an-operator")
	dbtest.RunTransactionOn(test, fixture.database, func(transaction db.Transaction) {
		user, err := transaction.GetUser(fixture.owner.User.ID)
		if err != nil {
			test.Fatal(err)
		}
		principal := &api.Principal{
			User:           user,
			Impersonator:   &models.User{ID: operatorId},
			Permissions:    models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionMailboxManage}}),
			CredentialKind: models.CredentialSession,
		}
		ctx := api.ContextWithTransaction(api.ContextWithPrincipal(test.Context(), principal), transaction)
		lifetime := "30d"

		if _, err := fixture.world.CreateToken(ctx, CreateTokenArguments{Name: "kept"}); !errors.Is(err, api.ErrPermissionDenied) {
			test.Fatal("a token was not refused while signed in as the person", err)
		}
		if _, err := fixture.world.UpdateToken(ctx, UpdateTokenArguments{TokenID: "any", Lifetime: &lifetime}); !errors.Is(err, api.ErrPermissionDenied) {
			test.Fatal("a longer token life was not refused while signed in as the person", err)
		}
		if _, err := fixture.world.BeginPasskeyRegistration(ctx); !errors.Is(err, api.ErrPermissionDenied) {
			test.Fatal("a passkey was not refused while signed in as the person", err)
		}
		if _, err := fixture.world.FinishPasskeyRegistration(ctx, FinishPasskeyRegistrationArguments{CeremonyID: "any", Response: "{}"}); !errors.Is(err, api.ErrPermissionDenied) {
			test.Fatal("finishing a passkey was not refused while signed in as the person", err)
		}
		if _, err := fixture.world.CreateMailboxAppPassword(ctx, CreateMailboxAppPasswordArguments{MailboxID: fixture.mailboxId, Name: "kept"}); !errors.Is(err, api.ErrPermissionDenied) {
			test.Fatal("an app password was not refused while signed in as the person", err)
		}
		passwords, err := transaction.ListAppPasswords(fixture.mailboxId)
		if err != nil {
			test.Fatal(err)
		}
		if len(passwords) != 0 {
			test.Fatalf("%d app passwords were made while signed in as the person", len(passwords))
		}

		principal.Impersonator = nil
		if _, err := fixture.world.CreateMailboxAppPassword(ctx, CreateMailboxAppPasswordArguments{MailboxID: fixture.mailboxId, Name: "own"}); err != nil {
			test.Fatal("the person could not make their own app password", err)
		}
	})
}

// A turn an operator started while signed in as the person is held to the
// same refusal: asking the person's agent for a token makes none, though
// the person's own turn is not refused.
func TestAnImpersonatorsAgentTurnMakesNoLastingCredential(test *testing.T) {
	test.Parallel()
	fixture := newSetupProfileFixture(test)
	operatorId := dbtest.CreateUser(test, fixture.database, "an-operator")
	var operator, owner *models.User
	var permissions *models.EffectivePermissions
	dbtest.RunTransactionOn(test, fixture.database, func(transaction db.Transaction) {
		var err error
		if operator, err = transaction.GetUser(operatorId); err != nil {
			test.Fatal(err)
		}
		if owner, err = transaction.GetUser(fixture.owner.User.ID); err != nil {
			test.Fatal(err)
		}
		if permissions, err = transaction.EffectivePermissions(owner.ID); err != nil {
			test.Fatal(err)
		}
	})
	graphApi := graphapi.New()
	var query Query = fixture.world
	var mutation Mutation = fixture.world
	if err := graphApi.Register(&query, &mutation, nil); err != nil {
		test.Fatalf("cannot register the schema: %s", err)
	}
	schema, err := graphApi.Build()
	if err != nil {
		test.Fatalf("cannot build the schema: %s", err)
	}
	fixture.world.schema = schema
	const create = `mutation { CreateToken(name: "kept") { secret } }`

	operatorsTurn := &agentOperations{graph: fixture.world, user: owner, permissions: permissions, impersonator: operator}
	err = operatorsTurn.Execute(test.Context(), create, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "not while signed in as them") {
		test.Fatal("a turn the operator started while signed in as the person was not refused a token", err)
	}
	// The person's own turn gets past the refusal (this fixture has no
	// authenticator to issue the token with, so it stops there).
	personsTurn := &agentOperations{graph: fixture.world, user: owner, permissions: permissions}
	if err := personsTurn.Execute(test.Context(), create, nil, nil); err != nil && strings.Contains(err.Error(), "not while signed in as them") {
		test.Fatal("the person's own turn was refused as an impersonation", err)
	}
}
