package identity

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/security"
)

// How long somebody has to collect an approval.
//
// Minutes rather than hours. The program asking is waiting on the answer with
// a request already open; anything longer is a window in which a stolen
// approval is still worth something.
const authorizationLifetime = 5 * time.Minute

type OAuthQuery interface {
	// Describe the program asking to be authorized, for the page that asks
	// somebody whether to allow it.
	ReadOAuthAuthorizationRequest(ctx context.Context, arguments ReadOAuthAuthorizationRequestArguments) (*OAuthAuthorizationRequest, error)
}

type OAuthMutation interface {
	// Approve a program, returning the address to send the person back to.
	ApproveOAuthAuthorization(ctx context.Context, arguments ApproveOAuthAuthorizationArguments) (*OAuthApproval, error)

	// Make a one-time code that connects the TeaNode phone app to this
	// server as you: a link and a QR code for your phone's camera, good for
	// ten minutes and one phone. Show it to nobody else.
	CreateOAuthConnectCode(ctx context.Context) (*OAuthConnectCode, error)
}

type ReadOAuthAuthorizationRequestArguments struct {
	// ClientID of the program, as it registered
	ClientID string `json:"clientId"`

	// RedirectURI it asked to be sent back to
	RedirectURI string `json:"redirectUri"`

	// Resource it asked a token for, as the approval will be asked
	Resource *string `json:"resource" graphapi:"nullable"`
}

// OAuthAuthorizationRequest is what the page shows.
type OAuthAuthorizationRequest struct {
	// ClientName is what the program calls itself. Chosen by whoever
	// registered it and shown as such: the page says the name is claimed
	// rather than verified, because anybody may register under any name.
	ClientName string `json:"clientName"`

	// RedirectHost is where approving would send the person, shown because
	// it is the one part of this a reader can actually judge.
	RedirectHost string `json:"redirectHost"`

	// Username is the account that would be acted as.
	Username string `json:"username"`

	// Registered is when the program introduced itself. A registration made
	// seconds ago is the one you just started; an old one you do not
	// recognize is worth a second look.
	Registered time.Time `json:"registered"`

	// IsWholeAccount says approving gives the whole account, not only the agent tools: an app installed on a device signing in, as a connect code would sign it in
	IsWholeAccount bool `json:"isWholeAccount"`

	// IsTeaNodeApp says the program is registered as the TeaNode phone app
	// (and approving signs it in as the whole account). The page then tells
	// the reader to approve only a sign-in they just started in that app,
	// because its return address is a private-use scheme that another app on
	// the same phone can also claim.
	IsTeaNodeApp bool `json:"isTeaNodeApp"`
}

type ApproveOAuthAuthorizationArguments struct {
	ClientID      string `json:"clientId"`
	RedirectURI   string `json:"redirectUri"`
	CodeChallenge string `json:"codeChallenge"`

	// State is handed back untouched, which is how the program recognizes
	// its own request.
	State *string `json:"state" graphapi:"nullable"`

	// Resource is what the token will be good for, and is why a token from
	// this flow cannot be spent against the rest of the API.
	Resource *string `json:"resource" graphapi:"nullable"`
}

// OAuthApproval is where to send the person next.
type OAuthApproval struct {
	// RedirectURL carries the approval and the state, ready to open.
	RedirectURL string `json:"redirectUrl"`
}

// requireClient is the registered program an argument names, with its
// redirect address checked.
//
// The address is checked here rather than trusted because this is the check
// that stops an approval being sent somewhere the program never registered,
// which is the whole of what somebody attacking this would want.
func (self *IdentityResolver) requireClient(clientId, redirectUri string) (*models.OAuthClient, error) {
	client, err := self.Database.GetOAuthClient(strings.TrimSpace(clientId))
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, fmt.Errorf("%w: no program is registered under that identifier", api.ErrNotFound)
	}
	if !allowsRedirect(client, redirectUri) {
		return nil, fmt.Errorf("%w: that program did not register this address", api.ErrInvalidArguments)
	}
	return client, nil
}

// allowsRedirect says whether an approval may be sent to an address.
//
// Exactly one of the addresses the program registered, with one exception
// RFC 8252 requires: a loopback address matches whatever its port. A program
// on somebody's own machine listens on whichever port is free that time, so
// the port it registered with is rarely the port it is listening on later;
// holding it to that port meant the approval page refused the same program
// the second time it asked. Scheme, host and path still have to match, and
// the exception is for plain HTTP on loopback only, which cannot leave the
// machine.
func allowsRedirect(client *models.OAuthClient, address string) bool {
	if client.AllowsRedirect(address) {
		return true
	}
	asked, err := url.Parse(address)
	if err != nil || asked.Scheme != "http" || !api.IsLoopbackHost(asked.Hostname()) {
		return false
	}
	for _, registered := range client.RedirectURIs {
		known, err := url.Parse(registered)
		if err != nil || known.Scheme != "http" || !api.IsLoopbackHost(known.Hostname()) {
			continue
		}
		if known.Hostname() == asked.Hostname() && known.Path == asked.Path &&
			known.RawQuery == asked.RawQuery && asked.Fragment == "" && asked.User == nil {
			return true
		}
	}
	return false
}

func (self *IdentityResolver) ReadOAuthAuthorizationRequest(ctx context.Context, arguments ReadOAuthAuthorizationRequestArguments) (*OAuthAuthorizationRequest, error) {
	principal, err := self.requireSignedIn(ctx)
	if err != nil {
		return nil, err
	}
	// The console is the command line run on the server itself, which is not
	// an account. There is nobody for a program to act as, so there is
	// nothing to approve.
	if principal.User == nil {
		return nil, fmt.Errorf("%w: a program is authorized to act as an account", api.ErrInvalidArguments)
	}
	client, err := self.requireClient(arguments.ClientID, arguments.RedirectURI)
	if err != nil {
		return nil, err
	}
	_, isWholeAccount, err := tokenResource(client, valueOrEmpty(arguments.Resource))
	if err != nil {
		return nil, err
	}
	host := arguments.RedirectURI
	if parsed, parseError := url.Parse(arguments.RedirectURI); parseError == nil && parsed.Host != "" {
		host = parsed.Host
	}
	return &OAuthAuthorizationRequest{
		ClientName:     client.Name,
		RedirectHost:   host,
		Username:       principal.User.Username,
		Registered:     client.CreatedAt,
		IsWholeAccount: isWholeAccount,
		IsTeaNodeApp:   isWholeAccount && isTeaNodeApp(client),
	}, nil
}

func (self *IdentityResolver) ApproveOAuthAuthorization(ctx context.Context, arguments ApproveOAuthAuthorizationArguments) (*OAuthApproval, error) {
	principal, err := self.requireSignedIn(ctx)
	if err != nil {
		return nil, err
	}
	if principal.User == nil {
		return nil, fmt.Errorf("%w: a program is authorized to act as an account", api.ErrInvalidArguments)
	}
	client, err := self.requireClient(arguments.ClientID, arguments.RedirectURI)
	if err != nil {
		return nil, err
	}

	// A challenge is required, and only the hashing method is accepted. A
	// flow without one is a flow where an approval captured in transit is
	// enough to collect the token, and this server publishes S256 as the
	// only method it supports.
	challenge := strings.TrimSpace(arguments.CodeChallenge)
	if !usableChallenge(challenge) {
		return nil, fmt.Errorf("%w: this server authorizes only with a PKCE challenge, hashed with S256", api.ErrInvalidArguments)
	}

	resource, isWholeAccount, err := tokenResource(client, valueOrEmpty(arguments.Resource))
	if err != nil {
		return nil, err
	}
	// An operator signed in as somebody is not that somebody: an app they
	// signed in would go on as the person after the impersonation ended, as
	// a phone connected with a code would, whether it holds the whole
	// account or only the agent's tools.
	if principal.IsImpersonation() {
		return nil, fmt.Errorf("%w: an app is signed in by the person themselves, not while signed in as them", api.ErrPermissionDenied)
	}

	// The app's own sign-in is marked as such only when the approval was a
	// person's tap, on the dashboard or in the app, and the program is the
	// TeaNode app itself. An approval made with a command line token could
	// have been made by a program on the person's computer, which would then
	// hold an app's token and with it the right to approve a call that
	// spends money. And any other app that registers an address of its own
	// and asks for the API is signed in as the whole account, but its token
	// is not a person's tap: the person approved that program, not the
	// TeaNode app. Either still gets its token, unmarked.
	var clientKind models.TokenClientKind
	if isWholeAccount && principal.IsPersonsTap() && isTeaNodeApp(client) {
		clientKind = models.ClientKindApp
	}

	// The secret half of the approval. The program collects by presenting it
	// alongside the verifier, and only the hash is kept here.
	key := security.GenerateRandomString(32, security.LowerAlphaNumeric)
	authorization, err := self.Database.CreateOAuthAuthorization(&models.OAuthAuthorization{
		ID:            security.NewULID(),
		ClientID:      client.ID,
		UserID:        principal.User.ID,
		RedirectURI:   arguments.RedirectURI,
		CodeChallenge: challenge,
		Resource:      resource,
		ClientKind:    clientKind,
		ExpiresAt:     time.Now().Add(authorizationLifetime),
	}, hashOf(key))
	if err != nil {
		return nil, err
	}
	if err := self.Database.TouchOAuthClientApproval(client.ID, time.Now()); err != nil {
		// Worth a line and not worth refusing over: this only decides when a
		// registration nobody used is swept.
		log.Warningf("could not record that %s was approved: %s", client.ID, err)
	}

	redirect, err := url.Parse(arguments.RedirectURI)
	if err != nil {
		return nil, fmt.Errorf("%w: that address cannot be returned to", api.ErrInvalidArguments)
	}
	query := redirect.Query()
	query.Set("code", authorization.ID+"."+key)
	if arguments.State != nil && *arguments.State != "" {
		query.Set("state", *arguments.State)
	}
	redirect.RawQuery = query.Encode()

	log.Noticef("%s authorized the client %s (%q)", principal.User.Username, client.ID, client.Name)
	return &OAuthApproval{RedirectURL: redirect.String()}, nil
}

// teaNodeAppRedirectAddress is the only return address of the TeaNode phone
// app. A phone hands an address in this scheme to the app that claimed it, so
// an approval that returns here reaches the TeaNode app and no other.
const teaNodeAppRedirectAddress = api.TeaNodeAppRedirectAddress

// isTeaNodeApp says the client registered as the TeaNode phone app, and
// nothing else.
func isTeaNodeApp(client *models.OAuthClient) bool {
	return api.IsTeaNodeAppClient(client.RedirectURIs)
}

// tokenResource is what an approved token will be good for, and whether that
// is the whole account.
//
// The agent tools, for every program but one: an app installed on a device
// (every address it registered is its own private-use scheme, as a connect
// code requires) that asks for the API itself by naming its path. That is
// the TeaNode app signing in with a password rather than a code, and it gets
// what a connect code would give it. Its approval can only return to an app
// on the device the person approved it on, so a link sent to somebody cannot
// collect it elsewhere, and the page tells them it is their whole account.
// A program that names no resource, an installed one included, still gets
// the agent tools: some desktop programs register a scheme of their own too.
func tokenResource(client *models.OAuthClient, asked string) (string, bool, error) {
	if asked != "" && api.IsNativeAppClient(client.RedirectURIs) {
		if parsed, err := url.Parse(asked); err == nil && parsed.Path == api.Prefix && parsed.RawQuery == "" && parsed.Fragment == "" {
			return "", true, nil
		}
	}
	resource, err := agentToolsResource(asked)
	return resource, false, err
}

// agentToolsResource is what an approved token will be good for: the agent
// tools endpoint, and nothing else.
//
// A program may leave the resource out, and some do. Taken as given, an empty
// resource meant a token good for the whole API, because an empty resource is
// what a token minted by hand carries. So a missing one becomes the agent tools
// endpoint. A program may also name something else, and naming the management
// API would have turned a page that says "use your agent tools" into a way to
// hand out a token for everything. That is refused.
//
// Compared by path, the same way the token is checked when it is used, because
// one server answers on more than one host name.
func agentToolsResource(asked string) (string, error) {
	if asked == "" {
		return api.PathAgentMCP, nil
	}
	parsed, err := url.Parse(asked)
	if err != nil || parsed.Path != api.PathAgentMCP {
		return "", fmt.Errorf("%w: a program can be authorized only for the agent tools", api.ErrInvalidArguments)
	}
	return asked, nil
}

// usableChallenge is a PKCE challenge this server will accept.
//
// The length range is what a base64url encoding of a SHA-256 digest comes to,
// and the character set is that alphabet. Checking it here means a malformed
// challenge is refused while somebody is watching, rather than at collection
// when only the program would see it.
func usableChallenge(challenge string) bool {
	if len(challenge) < 43 || len(challenge) > 128 {
		return false
	}
	for _, character := range challenge {
		switch {
		case character >= 'A' && character <= 'Z':
		case character >= 'a' && character <= 'z':
		case character >= '0' && character <= '9':
		case character == '-' || character == '_':
		default:
			return false
		}
	}
	return true
}

// hashOf is how a secret is written down here: hex, like every other hashed
// secret in this server, so the column and the comparison mean the same thing
// wherever they are read.
func hashOf(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}
