package apigraph

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"strings"

	"github.com/graphql-go/graphql"
	"github.com/graphql-go/graphql/gqlerrors"

	"github.com/ziyan/teanode/internal/api"
	passwordapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/passwords"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
	"github.com/ziyan/teanode/internal/web"
)

type graphRequest struct {
	Query         string                 `json:"query"`
	Variables     map[string]interface{} `json:"variables"`
	OperationName string                 `json:"operationName"`
}

// maximumRequestSize bounds a GraphQL request body. This endpoint is reached
// before authentication, because logging in is a mutation, so what it reads
// from a stranger has to be bounded; a query is a few kilobytes and a draft
// with files goes through its own route, which has its own cap.
const maximumRequestSize = 1 << 20

// maximumSignedInRequestSize is the bound once the authentication middleware
// has established who is asking. A person's picture goes up inside the
// mutation as base64, and eight megabytes of picture is eleven of text; a
// stranger still gets the small bound.
const maximumSignedInRequestSize = 12 << 20

// maximumAnonymousRootFieldCount is how many root fields a request may select
// when nobody is signed in. The sign-in page asks for one at a time, so this
// leaves room without leaving a stranger a way to start thousands of
// transactions in one request.
const maximumAnonymousRootFieldCount = 8

// readableAsJson refuses a request that is not declared as JSON, when the
// thing authorizing it is a cookie.
//
// A form on another site can post to this address with the person's cookie
// attached, and the browser sends it without asking permission first as long
// as the request looks like one a form could make -- which means a content
// type of text/plain, a form encoding, or none. It cannot read the answer,
// but the mutation has already run. Requiring the JSON type takes that shape
// away, because a browser will not let a cross-origin page set it without
// asking this server first.
//
// Only for a cookie, because that is the only credential a browser attaches
// by itself. A request carrying a token is one somebody wrote on purpose, and
// a script posting with no content type at all should keep working.
func readableAsJson(request *http.Request) error {
	if request.Method != http.MethodPost {
		return nil
	}
	if request.Header.Get("Authorization") != "" {
		return nil
	}
	if _, err := request.Cookie(web.SessionCookieName); err != nil {
		return nil
	}
	kind, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || !strings.EqualFold(kind, "application/json") {
		return errorprefix.Errorf("apigraph: this address takes application/json")
	}
	return nil
}

func (self *graph) graphView(response http.ResponseWriter, request *http.Request) {
	if err := readableAsJson(request); err != nil {
		http.Error(response, errorprefix.ForPerson(err), http.StatusUnsupportedMediaType)
		return
	}
	var data graphRequest
	bodyLimit := int64(maximumRequestSize)
	if api.UsernameFromRequest(request) != "" {
		bodyLimit = maximumSignedInRequestSize
	}
	request.Body = http.MaxBytesReader(response, request.Body, bodyLimit)
	if err := json.NewDecoder(request.Body).Decode(&data); err != nil {
		http.Error(response, fmt.Sprintf("failed to decode request: %s", errorprefix.ForPerson(err)), http.StatusBadRequest)
		return
	}

	prepared, rejected := self.prepareGraphRequest(&data)
	if rejected != nil {
		WriteGraphResult(response, rejected, nil)
		return
	}

	// Authentication is handled by the session middleware in internal/web
	// rather than here; the username it established is what the principal is
	// built from. The account is read outside the transaction, like every
	// authenticated request reads it; what it may do is resolved inside, so
	// that a role change committed a moment ago is what this request sees.
	username := api.UsernameFromRequest(request)
	var user *models.User
	if username != "" && username != config.LocalUsername {
		found, err := self.database.GetUserByUsername(username)
		if err != nil {
			log.Errorf("failed to read the account %q: %s", username, err)
			http.Error(response, "failed to execute request", http.StatusInternalServerError)
			return
		}
		if found == nil || found.Disabled() {
			// Signed in as somebody who no longer exists, or may no longer
			// sign in: the session outlived the account. Neither the name
			// nor the account is kept, so no principal is built from it.
			username = ""
		} else {
			user = found
		}
	}

	// The operator behind an impersonation, who answers for what is done
	// in it: on every audit row it writes, and in the check below.
	impersonator, err := self.impersonatorOf(request, user)
	if errors.Is(err, api.ErrNotLoggedIn) {
		WriteGraphResult(response, &graphql.Result{Errors: gqlerrors.FormatErrors(
			fmt.Errorf("%w: you may no longer be signed in as this account", api.ErrNotLoggedIn))}, nil)
		return
	}
	if err != nil {
		log.Errorf("failed to read who is behind %q: %s", username, err)
		http.Error(response, "failed to execute request", http.StatusInternalServerError)
		return
	}

	ctx := request.Context()
	ctx = api.ContextWithRequest(ctx, request)
	// Logging in and out set a cookie, which is a response header.
	ctx = api.ContextWithResponse(ctx, response)
	ctx = api.ContextWithAuthenticatedUsername(ctx, username)
	ctx = db.ContextWithAuditPrincipal(ctx, self.auditPrincipal(request, user, impersonator))
	// What a resolver holds until its answer is written (the one list of
	// Passwords a person may have in memory at a time) is let go when this
	// request is done, whichever way it ends.
	ctx, afterResponse := passwordapi.ContextWithAfterResponse(ctx)
	defer passwordapi.Run(afterResponse)

	operation, err := selectGraphOperation(prepared.AST, prepared.OperationName)
	// A stranger's request is answered before any transaction is opened, and
	// each root field of a mutation runs in a transaction of its own, so the
	// number of them is the number of transactions a stranger can start with
	// one request.
	if err == nil && username == "" && countRootFields(prepared.AST, operation) > maximumAnonymousRootFieldCount {
		WriteGraphResult(response, &graphql.Result{Errors: gqlerrors.FormatErrors(
			errorprefix.Errorf("apigraph: sign in to ask for more than %d things in one request", maximumAnonymousRootFieldCount))}, nil)
		return
	}
	if err == nil && (operation.Operation == "query" || hasOnlyTransactionFreeMutations(operation)) {
		prepared.Context = context.WithValue(ctx, queryExecutionKey{}, &queryExecution{Username: username, User: user, Impersonator: impersonator, CredentialKind: api.CredentialKindFromRequest(request)})
		result := graphql.Execute(prepared)
		WriteGraphResult(response, result, afterResponse)
		return
	}

	var result *graphql.Result
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		ctx := api.ContextWithTransaction(ctx, tx)

		principal, err := self.resolvePrincipal(tx, username, user)
		if err != nil {
			return err
		}
		if principal != nil {
			principal.Impersonator = impersonator
			principal.CredentialKind = api.CredentialKindFromRequest(request)
		}
		ctx = api.ContextWithPrincipal(ctx, principal)

		prepared.Context = ctx
		result = graphql.Execute(prepared)
		return nil
	}); err != nil {
		log.Errorf("failed to execute request: %s", err)
		http.Error(response, fmt.Sprintf("failed to execute request: %s", errorprefix.ForPerson(err)), http.StatusInternalServerError)
		return
	}
	WriteGraphResult(response, result, afterResponse)
}

// WriteGraphResult encodes the answer, then starts the write deadline the
// request asked for (none when afterResponse is nil) and writes it. Encoding a
// large answer can take seconds on a slow server, which must not be taken from
// the time the reader has to receive it.
func WriteGraphResult(response http.ResponseWriter, result *graphql.Result, afterResponse *passwordapi.AfterResponse) {
	personGraphErrors(result)
	encoded, err := json.Marshal(result)
	if err != nil {
		log.Errorf("failed to encode response: %s", err)
		http.Error(response, "failed to encode response", http.StatusInternalServerError)
		return
	}
	if afterResponse != nil {
		passwordapi.StartWriteDeadline(afterResponse, response)
	}
	response.Header().Set("Content-Type", mime.FormatMediaType("application/json", map[string]string{"charset": "utf-8"}))
	response.WriteHeader(http.StatusOK)
	if _, err := response.Write(append(encoded, '\n')); err != nil {
		log.Errorf("failed to write response: %s", err)
	}
}

func personGraphErrors(result *graphql.Result) {
	if result == nil {
		return
	}
	for index := range result.Errors {
		formatted := &result.Errors[index]
		original := formatted.OriginalError()
		if located, isLocated := original.(*gqlerrors.Error); isLocated {
			original = located.OriginalError
		}
		if original != nil && formatted.Message == original.Error() { // error-text-audit: compare raw text before stripping its prefix.
			formatted.Message = errorprefix.ForPerson(original)
		}
	}
}

// localUsername is what the authentication middleware calls the console.
const localUsername = config.LocalUsername

// resolvePrincipal is who this request is, and what it may do.
//
// The console — the command line run on the server itself with the local
// token — is not an account and may do everything: whoever can read the
// server secret holds the database anyway.
func (self *graph) resolvePrincipal(tx db.Transaction, username string, user *models.User) (*api.Principal, error) {
	if username == localUsername {
		grants := make([]models.Grant, 0, len(models.Permissions()))
		for _, permission := range models.Permissions() {
			grants = append(grants, models.Grant{Permission: permission})
		}
		return &api.Principal{IsServiceEnabled: self.isServiceEnabled, Console: true, Permissions: models.NewEffectivePermissions(grants)}, nil
	}
	if user == nil {
		return nil, nil
	}
	permissions, err := tx.EffectivePermissions(user.ID)
	if err != nil {
		return nil, err
	}
	return &api.Principal{IsServiceEnabled: self.isServiceEnabled, User: user, Permissions: permissions}, nil
}

// auditPrincipal is who the audit rows this request writes will name.
func (self *graph) auditPrincipal(request *http.Request, user, impersonator *models.User) db.AuditPrincipal {
	principal := db.AuditPrincipal{ActorKind: models.AuditActorUser, SourceIP: self.remoteAddress(request)}
	if user != nil {
		principal.UserID = user.ID
	}
	if impersonator != nil {
		principal.ImpersonatorUserID = impersonator.ID
	}
	// A command the agent ran on the person's computer reaches here with the
	// person's own token. The command line says so (api.AgentCommandHeader),
	// and the request is then the agent's, as its tools are: refused what the
	// agent is refused, and named as the agent in the audit trail.
	if user != nil && request.Header.Get(api.AgentCommandHeader) != "" {
		principal.ActorKind = models.AuditActorAgent
	}
	return principal
}

// remoteAddress is who asked, through whatever is in front of this server.
func (self *graph) remoteAddress(request *http.Request) string {
	return api.RemoteAddress(request, self.config.Current().Server.TrustedProxies)
}
