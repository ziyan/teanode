package apigraph

import (
	"net/http"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// socketRecheckInterval is how long an open socket goes on trusting what
// signed it in before asking again. A variable so that a test can shorten it.
var socketRecheckInterval = time.Minute

// socketCredential is what signed a long-lived socket in: the token it said
// in its first message, or the request's own cookie when it said none.
//
// A socket looked at its caller once, at the hello, and every ping after that
// only moved the deadline, so revoking a token, ending a session, disabling
// the account or changing the password left the sockets already open working
// for as long as they cared to stay. The socket asks again with the same
// function the hello used, and closes when the answer is no longer the same
// person.
//
// Used only from the goroutine that reads the socket.
type socketCredential struct {
	graph    *graph
	request  *http.Request
	token    string
	username string

	checkedAt time.Time
}

func (self *graph) newSocketCredential(request *http.Request, token, username string) *socketCredential {
	return &socketCredential{graph: self, request: request, token: token, username: username, checkedAt: time.Now()}
}

// StillHolds says whether the credential still names the same person. It asks
// at most once every socketRecheckInterval, and says yes in between.
func (self *socketCredential) StillHolds() bool {
	if time.Since(self.checkedAt) < socketRecheckInterval {
		return true
	}
	self.checkedAt = time.Now()
	return self.resolve() == self.username
}

func (self *socketCredential) resolve() string {
	if self.token != "" {
		return self.graph.usernameOfToken(self.request, self.token)
	}
	if self.graph.authenticator == nil {
		return ""
	}
	username, _ := self.graph.authenticator.Authenticate(self.request)
	return username
}

// helloWait is how long a socket has to say who it is.
const helloWait = 15 * time.Second

// usernameOfToken is whose a token is, verified exactly as an Authorization
// header would be: the request it came on, with that header set, is put to
// the authenticator. Empty when the token is not one this server takes, or
// is the server's own local token, which is nobody.
func (self *graph) usernameOfToken(request *http.Request, token string) string {
	if self.authenticator == nil {
		return ""
	}
	carrier := request.Clone(request.Context())
	carrier.Header = http.Header{}
	carrier.Header.Set("Authorization", "Bearer "+token)
	// Where the token is used from is recorded on it; that is read from
	// these, which the socket's request carries.
	for _, name := range []string{"X-Forwarded-For", "X-Real-IP", "User-Agent"} {
		if value := request.Header.Get(name); value != "" {
			carrier.Header.Set(name, value)
		}
	}
	username, ok := self.authenticator.Authenticate(carrier)
	if !ok || username == "" || username == localUsername {
		return ""
	}
	return username
}

// agentOfPerson is the agent a device attaches to: the person must exist,
// be allowed to use an agent, and have one that is on.
func (self *graph) agentOfPerson(username string) (*models.Agent, error) {
	if username == "" || username == localUsername {
		return nil, errorprefix.Errorf("apigraph: sign in first")
	}
	user, err := self.database.GetUserByUsername(username)
	if err != nil || user == nil || user.Disabled() {
		return nil, errorprefix.Errorf("apigraph: sign in first")
	}
	var found *models.Agent
	if err := self.database.Transaction(func(tx db.Transaction) error {
		permissions, err := tx.EffectivePermissions(user.ID)
		if err != nil {
			return err
		}
		if !permissions.Has(models.PermissionAgentUse) {
			return errorprefix.Errorf("apigraph: no agent")
		}
		found, err = tx.GetAgentByUser(user.ID)
		return err
	}); err != nil || found == nil || !found.Active() {
		return nil, errorprefix.Errorf("apigraph: you have no agent to attach to")
	}
	return found, nil
}
