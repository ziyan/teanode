package apigraph

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/graphql-go/graphql"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
	"github.com/ziyan/teanode/internal/web"
)

// asJSONValues is what a map of variables looks like once it has been through
// JSON: objects as maps, numbers as float64, and nothing that only a Go value
// could be.
func asJsonValues(variables map[string]any) (map[string]any, error) {
	if len(variables) == 0 {
		return variables, nil
	}
	written, err := json.Marshal(variables)
	if err != nil {
		return nil, errorprefix.Errorf("apigraph: those arguments cannot be sent: %w", err)
	}
	var asked map[string]any
	if err := json.Unmarshal(written, &asked); err != nil {
		return nil, errorprefix.Errorf("apigraph: those arguments cannot be sent: %w", err)
	}
	return asked, nil
}

// agentOperations is the API as the person, for the agent's tools. Every
// call runs in its own transaction with the person's permissions resolved
// afresh, and the audit trail names the person with the agent as the
// actor.
type agentOperations struct {
	graph       *graph
	user        *models.User
	permissions *models.EffectivePermissions

	// permissionLimit, when set, is what every call is held to besides
	// the person's own permissions: work that must never do more than the
	// turn that started it. See NarrowedTo.
	permissionLimit *models.EffectivePermissions

	// impersonator is the operator signed in as the person when the turn
	// was asked for, named beside the agent on every audit row it writes.
	impersonator *models.User
}

// IsOperatorActingAsPerson says an operator signed in as the person makes
// these calls, not the person or a program of theirs.
func (self *agentOperations) IsOperatorActingAsPerson() bool { return self.impersonator != nil }

// NarrowedTo is these operations held to the limit as well: each call is
// made with the person's permissions as they are at the call, less
// whatever the limit does not allow.
func (self *agentOperations) NarrowedTo(limit *models.EffectivePermissions) agent.Operations {
	narrowed := *self
	narrowed.permissions = self.permissions.Within(limit)
	narrowed.permissionLimit = limit
	if self.permissionLimit != nil {
		narrowed.permissionLimit = self.permissionLimit.Within(limit)
	}
	return &narrowed
}

func (self *agentOperations) Execute(ctx context.Context, document string, variables map[string]any, result any) error {
	// As the values a request would have arrived with. A tool calls this
	// with whatever Go values it has to hand -- a slice of structs for a
	// list of rules, say -- and the query engine checks an input object by
	// asserting it is a map, so a struct is "not an object" to it and the
	// whole call is refused. Over HTTP the same variables have been through
	// JSON and are maps already, so this is the one door where it matters:
	// every rule the agent tried to write failed on it, with an error about
	// element numbers that named neither the tool nor the reason.
	variables, err := asJsonValues(variables)
	if err != nil {
		return err
	}
	prepared, rejected := self.graph.prepareGraphRequest(&graphRequest{Query: document, Variables: variables})
	if rejected != nil {
		personGraphErrors(rejected)
		return errors.New(rejected.Errors[0].Message)
	}
	ctx = api.ContextWithAuthenticatedUsername(ctx, self.user.Username)
	auditPrincipal := db.AuditPrincipal{ActorKind: models.AuditActorAgent, UserID: self.user.ID}
	if self.impersonator != nil {
		auditPrincipal.ImpersonatorUserID = self.impersonator.ID
	}
	ctx = db.ContextWithAuditPrincipal(ctx, auditPrincipal)
	var outcome *graphql.Result
	if operation, err := selectGraphOperation(prepared.AST, prepared.OperationName); err == nil && hasOnlyTransactionFreeMutations(operation) {
		// A mutation that does slow work reads and writes in short
		// transactions of its own, as it does over HTTP; the agent's limits
		// on what it may do are applied there.
		prepared.Context = context.WithValue(ctx, queryExecutionKey{}, &queryExecution{
			Username: self.user.Username, User: self.user, Impersonator: self.impersonator, PermissionLimit: self.permissionLimit,
		})
		if outcome = graphql.Execute(prepared); len(outcome.Errors) > 0 {
			personGraphErrors(outcome)
			return errors.New(outcome.Errors[0].Message)
		}
	} else if err := self.graph.database.TransactionContext(ctx, func(tx db.Transaction) error {
		ctx := api.ContextWithTransaction(ctx, tx)
		principal, err := self.graph.resolvePrincipal(tx, self.user.Username, self.user)
		if err != nil {
			return err
		}
		if principal == nil {
			return api.ErrNotLoggedIn
		}
		// A turn an operator started while signed in as the person is still
		// theirs: every refusal of a lasting credential reads this.
		principal.Impersonator = self.impersonator
		if self.permissionLimit != nil {
			principal.Permissions = principal.Permissions.Within(self.permissionLimit)
		}
		ctx = api.ContextWithPrincipal(ctx, principal)
		prepared.Context = ctx
		outcome = graphql.Execute(prepared)
		if len(outcome.Errors) > 0 {
			personGraphErrors(outcome)
			// A failed operation must not leave half of itself behind.
			return errors.New(outcome.Errors[0].Message)
		}
		return nil
	}); err != nil {
		return err
	}
	if result == nil {
		return nil
	}
	encoded, err := json.Marshal(outcome.Data)
	if err != nil {
		return err
	}
	return json.Unmarshal(encoded, result)
}

func (self *agentOperations) Permissions() *models.EffectivePermissions {
	return self.permissions
}

// Bind the caller here so area resolvers need no access to the graph.
func (self *graph) newAgentOperations(user *models.User, permissions *models.EffectivePermissions, impersonator *models.User) agent.Operations {
	return &agentOperations{graph: self, user: user, permissions: permissions, impersonator: impersonator}
}

// operationsFor is the API as a person, for a run nobody started from a
// request: the agent's schedules.
func (self *graph) operationsFor(ctx context.Context, owner *models.User) (agent.Operations, error) {
	var permissions *models.EffectivePermissions
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		permissions, err = tx.EffectivePermissions(owner.ID)
		return err
	}); err != nil {
		return nil, err
	}
	return NewAgentOperations(self, owner, permissions)
}

// NewAgentOperations runs in-process requests with the supplied agent permissions.
func NewAgentOperations(component web.Component, owner *models.User, permissions *models.EffectivePermissions) (agent.Operations, error) {
	built, isGraph := component.(*graph)
	if !isGraph {
		return nil, fmt.Errorf("apigraph: not the graph")
	}
	return built.newAgentOperations(owner, permissions, nil), nil
}
