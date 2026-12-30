package apigraph

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/ziyan/teanode/internal/agent"
	agenttools "github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/mcp"
	"github.com/ziyan/teanode/internal/mcpserve"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
	"github.com/ziyan/teanode/internal/version"
)

// The other end of the Model Context Protocol.
//
// internal/mcp calls out to servers the person has connected. This is the
// same protocol answered rather than spoken: a harness -- a coding agent,
// an editor -- points at this endpoint with an API token and gets the
// person's own tools, including the tools of every server they have
// connected, because those are already part of the catalog.
//
// The protocol itself is in internal/mcpserve, which knows nothing about
// HTTP or about this server. This file is the transport and the caller:
// who is asking, what they may reach, and turning one POST into one
// answer.
//
// There is no session. The protocol lets a server hand out an identifier
// on initialize and demand it afterwards, and this one does not: every
// request carries the token that says who it is. The one thing kept between
// requests is the rest of a long answer, in memory for half an hour so that
// result_more can read on; a restart loses it, and result_more then says to
// make the call again.

// mcpSurface is where a run started here says it came from, so that a turn
// asked for by a harness is distinguishable in the runs list and in usage
// from one somebody typed in the dashboard.
const mcpSurface = "mcp"

// mcpToolResultCharacters is what a tool called over MCP sizes its answer
// to (tools.ResultCharactersOf): one page of mcpserve's, less room for the
// untrusted-content wrapping put round it here, so that a tool that pages
// itself, with its own way to read on, fits whole rather than being paged
// a second time.
const mcpToolResultCharacters = mcpserve.ResultCharacters - 256

// mcpRequestBytes bounds one message. A tool's arguments are words and
// identifiers, not files; files go up the way they always did.
const mcpRequestBytes = 1 << 20

func (self *graph) mcpView(response http.ResponseWriter, request *http.Request) {
	owner, person, permissions, ok := self.mcpPerson(response, request)
	if !ok {
		return
	}
	worker := self.agentWorker()
	if worker == nil {
		writeJSON(response, http.StatusServiceUnavailable, map[string]string{"error": "this server has no agent running"})
		return
	}
	// The API as this person, which is what every tool reaches through:
	// each call in its own transaction with their permissions, audited as
	// them with the agent as the actor. Built here rather than asked of
	// the worker, because the caller is themselves -- the worker's factory
	// is for the operator speaking as somebody else.
	impersonator, err := self.impersonatorOf(request, owner)
	if err != nil {
		writeJSON(response, http.StatusUnauthorized, map[string]string{"error": "not signed in"})
		return
	}
	var operations agenttools.Operations = &agentOperations{graph: self, user: owner, permissions: permissions, impersonator: impersonator}

	request.Body = http.MaxBytesReader(response, request.Body, mcpRequestBytes)
	var message mcp.Request
	if err := json.NewDecoder(request.Body).Decode(&message); err != nil {
		writeJSON(response, http.StatusBadRequest, &mcp.Response{
			JSONRPC: "2.0",
			Error:   &mcp.Error{Code: -32700, Message: "the body is not a JSON-RPC message"},
		})
		return
	}
	if refusal := mcpLoop(&message); refusal != nil {
		writeJSON(response, http.StatusOK, refusal)
		return
	}

	caller := self.callerOf(request)
	// A long answer's rest is held for whoever asked: the account, and the
	// program within it, so that one program cannot read on in what
	// another was answered.
	server := mcpserve.New("teanode", version.Version(), &mcpCatalog{
		graph: self, worker: worker, owner: owner, person: person, operations: operations,
		caller: caller, origin: self.originOf(request),
	}).WithResults(self.mcpResults, owner.ID+"/"+caller.programID)
	answer := server.Handle(request.Context(), &message)
	if answer == nil {
		// A notification. Accepted, with nothing to say back.
		response.WriteHeader(http.StatusAccepted)
		return
	}
	writeJSON(response, http.StatusOK, answer)
}

// mcpLoop refuses this server's own client.
//
// Nothing stops an operator declaring this endpoint as one of the agent's
// connected servers. The agent would then discover a copy of its own
// catalog, namespaced, and a call into it would come back out here and go
// round again. The client in internal/mcp says who it is on the way in, so
// the handshake is where this is caught and said plainly, rather than left
// to whatever runs out first.
func mcpLoop(message *mcp.Request) *mcp.Response {
	if message.Method != "initialize" {
		return nil
	}
	var parameters struct {
		ClientInfo struct {
			Name string `json:"name"`
		} `json:"clientInfo"`
	}
	if len(message.Parameters) > 0 {
		_ = json.Unmarshal(message.Parameters, &parameters)
	}
	if !strings.EqualFold(strings.TrimSpace(parameters.ClientInfo.Name), "teanode") {
		return nil
	}
	return &mcp.Response{
		JSONRPC: "2.0", ID: message.ID,
		Error: &mcp.Error{
			Code: -32600,
			Message: "this is TeaNode, and so are you: connecting a server to itself would " +
				"give the agent a copy of its own tools and a call that never ends",
		},
	}
}

// mcpPerson is who is asking, and the agent that is theirs.
//
// The middleware has already turned away a request with no credential, so
// reaching here without a username means the credential is the server's
// own console rather than an account -- which has no agent and no mail,
// and nothing to offer a harness.
func (self *graph) mcpPerson(response http.ResponseWriter, request *http.Request) (*models.User, *models.Agent, *models.EffectivePermissions, bool) {
	username := api.UsernameFromRequest(request)
	if username == "" || username == config.LocalUsername {
		writeJSON(response, http.StatusUnauthorized, map[string]string{
			"error": "this endpoint needs an API token belonging to an account",
		})
		return nil, nil, nil, false
	}
	user, err := self.database.GetUserByUsername(username)
	if err != nil {
		log.Errorf("reading the account %q failed: %s", username, err)
		writeJSON(response, http.StatusInternalServerError, map[string]string{"error": "the account could not be read"})
		return nil, nil, nil, false
	}
	if user == nil || user.Disabled() {
		writeJSON(response, http.StatusUnauthorized, map[string]string{"error": "not signed in"})
		return nil, nil, nil, false
	}
	var person *models.Agent
	var permissions *models.EffectivePermissions
	if err := self.database.Transaction(func(tx db.Transaction) error {
		found, err := tx.EffectivePermissions(user.ID)
		if err != nil {
			return err
		}
		if !found.Has(models.PermissionAgentUse) {
			return api.ErrPermissionDenied
		}
		permissions = found
		person, err = tx.GetAgentByUser(user.ID)
		return err
	}); err != nil || person == nil || !person.Active() {
		writeJSON(response, http.StatusForbidden, map[string]string{
			"error": "you have no agent for a harness to use",
		})
		return nil, nil, nil, false
	}
	return user, person, permissions, true
}

// mcpCatalog is the person's tools, as the protocol wants them.
type mcpCatalog struct {
	graph      *graph
	worker     *agent.Agent
	owner      *models.User
	person     *models.Agent
	operations agenttools.Operations

	// caller is who is on the other end: the program's name, and whether it
	// holds a token it was given by approval rather than one minted by hand.
	caller mcpCaller

	// origin is the address the caller reached this server by, which is
	// what a link handed back to it has to be written in terms of.
	origin string
}

// credentialTools make something to sign in with: an API token, an app
// password, a sending credential, an account with a password.
//
// Withheld from a program that was authorized by approval. What it may do
// through the tools is what the person may do, which is what the approval
// page says; what it must not do is leave behind a credential of its own.
// Its token is bound to this endpoint and is revoked by revoking the program,
// and a token or password it minted through a tool would be neither: it would
// work everywhere, and it would outlive the program being revoked.
//
// "credential" is the grouped tool that makes, changes, lists and removes a
// domain's sending credentials; it is withheld whole, which also takes away
// listing them, rather than reaching into its actions.
var credentialTools = map[string]bool{
	"token_manage":        true,
	"app_password_manage": true,
	"credential":          true,
	"user":                true,
}

// mcpCaller is who a call over MCP came from.
type mcpCaller struct {
	// name is what the activity list calls it: the name the program
	// registered under, or the name of the token somebody minted by hand.
	name string

	// isProgramHeld is a token a program was given by approval.
	isProgramHeld bool

	// programID is what the program is known by across its calls: its
	// registration when it was approved, which outlives each token it is
	// given, or the token when somebody minted one by hand for it. Empty for
	// a caller that is not a program: a signed-in browser, the console.
	programID string
}

// callerOf is who the credential on a request belongs to.
//
// Only a bearer token can be a program's, and one that reached here has
// already been verified by the middleware. When it cannot be read back it is
// taken to be a program's: withholding tools from somebody who should have
// had them costs a retry with a token minted by hand, and the other mistake
// costs a credential nobody can see.
func (self *graph) callerOf(request *http.Request) mcpCaller {
	scheme, value, found := strings.Cut(request.Header.Get("Authorization"), " ")
	if !found || !strings.EqualFold(strings.TrimSpace(scheme), "Bearer") {
		return mcpCaller{name: "a signed-in browser"}
	}
	tokenId, ok := self.authenticator.TokenIDOf(strings.TrimSpace(value))
	if !ok {
		// Not an API token: the console's own credential, which is not a
		// program's.
		return mcpCaller{name: "the server console"}
	}
	token, _, err := self.database.GetToken(tokenId)
	if err != nil || token == nil {
		return mcpCaller{name: "an unknown program", isProgramHeld: true}
	}
	name := strings.TrimSpace(token.Name)
	if name == "" {
		name = "a program"
	}
	programId := token.ID
	if token.ClientID != "" {
		programId = token.ClientID
	}
	return mcpCaller{name: name, isProgramHeld: token.ClientID != "", programID: programId}
}

// originOf is the address a request reached this server by: https behind a
// proxy that terminates it, as the discovery documents write it.
func (self *graph) originOf(request *http.Request) string {
	scheme := "http"
	if api.IsSecure(request, self.config.Current().Server.TrustedProxies) {
		scheme = "https"
	}
	return scheme + "://" + request.Host
}

func (self *mcpCatalog) List(ctx context.Context) ([]mcp.Tool, error) {
	offered := self.worker.DirectTools(ctx, self.person, self.operations)
	// The question put in words goes first, because it is the one thing
	// here that is not in the agent's own catalog and the one a caller
	// reaches for when it does not know which of the rest it wants.
	listed := make([]mcp.Tool, 0, len(offered)+1)
	listed = append(listed, mcpAskTool())
	for _, tool := range offered {
		if self.caller.isProgramHeld && credentialTools[tool.Name] {
			continue
		}
		schema := tool.Parameters
		if schema == nil {
			schema = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		// What the tool does, in the protocol's hints, so a program using
		// these tools can tell a look from a change the way the agent does:
		// a connected server's as it gave them, the agent's own read off
		// their risk.
		listed = append(listed, mcp.Tool{
			Name:        tool.Name,
			Description: tool.Description,
			InputSchema: schema,
			Annotations: tool.Hints(),
		})
	}
	return listed, nil
}

// Call runs a tool and files what happened where the person can read it.
//
// Not a question through teanode_ask: that is a turn in a conversation, which
// already holds the question and the answer where the person reads them, and
// a run beside it only said the same thing twice.
func (self *mcpCatalog) Call(ctx context.Context, name string, arguments json.RawMessage) (mcpserve.Answer, error) {
	answer, isSecret, err := self.call(ctx, name, arguments)
	if name != mcpAskName {
		recorded := answer.Text
		if answer.IsUntrusted {
			recorded = mcpserve.WrapUntrusted(recorded)
		}
		self.record(name, arguments, recorded, err, isSecret || credentialTools[name])
	}
	return answer, err
}

// call runs one tool, and says whether its answer is one that is shown once
// and never kept: a token or a password made just now.
//
// An answer that came from outside is marked rather than wrapped here: the
// server wraps it, and wraps each page of it on its own when it is long,
// so that a page read on later is marked as the first one was.
func (self *mcpCatalog) call(ctx context.Context, name string, arguments json.RawMessage) (mcpserve.Answer, bool, error) {
	if name == mcpAskName {
		answer, err := self.ask(ctx, arguments)
		return mcpserve.Answer{Text: answer}, false, err
	}
	// Refused here as well as left out of the list, because a caller can
	// name a tool it was never shown.
	if self.caller.isProgramHeld && credentialTools[name] {
		return mcpserve.Answer{}, false, errorprefix.Errorf("apigraph: a program authorized by approval cannot make credentials; make one from the dashboard instead")
	}
	// A file the program sends to the main chat says it came from it.
	ctx = agenttools.WithSenderName(ctx, self.caller.name)
	result, err := self.worker.CallDirect(ctx, self.owner, self.person, self.operations, mcpSurface, self.origin, mcpToolResultCharacters, name, arguments)
	if err != nil {
		return mcpserve.Answer{}, false, err
	}
	if result == nil {
		return mcpserve.Answer{}, false, nil
	}
	return mcpAnswerOf(result), result.ShowVerbatim, nil
}

// mcpAnswerOf is a tool's result as the protocol's answer: its text, and the
// pictures it gave (a screenshot) beside it, which a model over MCP otherwise
// never saw.
func mcpAnswerOf(result *agenttools.Result) mcpserve.Answer {
	answer := mcpserve.Answer{Text: result.Content, IsUntrusted: result.Untrusted}
	for _, image := range result.Images {
		if image.Type != "image" || len(image.Data) == 0 {
			continue
		}
		// Bigger than a model takes a picture (a whole long page): left out,
		// and said, rather than sent to be refused.
		if len(image.Data) > mcpImageBytes {
			answer.Text += fmt.Sprintf("\n(a picture of %d bytes was left out: a picture over MCP is at most %d; take a screenshot of the viewport instead)", len(image.Data), mcpImageBytes)
			continue
		}
		answer.Images = append(answer.Images, mcpserve.AnswerImage{MediaType: image.MediaType, Data: image.Data})
	}
	return answer
}

// mcpImageBytes is the largest picture an MCP answer carries, the largest a
// model is given one.
const mcpImageBytes = 5 << 20
