package apigraph

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/graphql-go/graphql"

	"github.com/ziyan/teanode/internal/util/deferutil"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

func (self *graph) webSocketView(response http.ResponseWriter, request *http.Request) {
	// upgrade to websocket
	upgrader := websocket.Upgrader{
		Subprotocols: []string{"graphql-ws"},
		// The library's own rule, written down rather than inherited,
		// because it is the whole of what stands between another site and
		// this socket: a browser says which page opened it, and it has to
		// be a page from here. Nothing asks permission across origins the
		// way a fetch does -- the handshake goes straight through with the
		// reader's cookie on it.
		CheckOrigin: api.FromThisServer,
	}
	connection, err := upgrader.Upgrade(response, request, nil)
	if err != nil {
		log.Errorf("failed to upgrade websocket connection from %q: %s", request.RemoteAddr, err)
		return
	}
	defer func() { _ = connection.Close() }()
	// What a stranger may cost before saying who they are.
	//
	// The library reads a whole message into one slice and applies a size
	// limit only when it has been given one; the default is none. Nothing
	// here had given it one, so an anonymous caller -- this path is public,
	// and a handshake with no Origin is let through on purpose -- could make
	// the server allocate as much as it cared to send, and hold it, because
	// the upgrade also clears the server's read deadline. The POST half of
	// this same endpoint has capped the body at a megabyte all along for
	// exactly this reason.
	connection.SetReadLimit(maximumRequestSize)
	_ = connection.SetReadDeadline(time.Now().Add(helloWait))

	// handle the connection
	if err := newWebSocketConnection(self, request, connection).handle(request.Context()); err != nil {
		log.Errorf("failed to handle websocket connection from %q: %s", request.RemoteAddr, err)
		return
	}
}

type webSocketMessage struct {
	ID      string          `json:"id,omitempty"`
	Type    string          `json:"type,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

type webSocketConnection struct {
	graph      *graph
	request    *http.Request
	connection *websocket.Conn

	isAuthenticated bool

	mutex sync.Mutex
}

func newWebSocketConnection(graph *graph, request *http.Request, connection *websocket.Conn) *webSocketConnection {
	return &webSocketConnection{
		graph:      graph,
		request:    request,
		connection: connection,
	}
}

func (self *webSocketConnection) receiveMessage() (*webSocketMessage, error) {
	_, rawMessage, err := self.connection.ReadMessage()
	if err != nil {
		if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway) {
			log.Errorf("failed to read message from websocket at %q: %s", self.connection.RemoteAddr(), err)
			return nil, err
		}
		return nil, nil // connection close normally
	}
	var message webSocketMessage
	if err := json.Unmarshal(rawMessage, &message); err != nil {
		log.Errorf("failed to decode message in json: %s", err)
		return nil, err
	}
	return &message, nil
}

func (self *webSocketConnection) sendMessage(id, messageType string, payload interface{}) error {
	message := &webSocketMessage{
		ID:   id,
		Type: messageType,
	}
	if payload != nil {
		var err error
		message.Payload, err = json.Marshal(payload)
		if err != nil {
			log.Errorf("failed to encode payload in json: %s", err)
			return err
		}
	}
	rawMessage, err := json.Marshal(message)
	if err != nil {
		log.Errorf("failed to encode message in json: %s", err)
		return err
	}

	self.mutex.Lock()
	defer self.mutex.Unlock()

	if err := self.connection.WriteMessage(websocket.TextMessage, rawMessage); err != nil {
		log.Errorf("failed to write message to websocket at %q: %s", self.connection.RemoteAddr(), err)
		return err
	}
	return nil
}

func (self *webSocketConnection) handle(ctx context.Context) error {
	// log the connection
	log.Debugf("established websocket connection from %q", self.connection.RemoteAddr())
	defer log.Debugf("closing websocket connection from %q", self.connection.RemoteAddr())

	// wait for everything to be done before closing
	var waitGroup sync.WaitGroup
	defer waitGroup.Wait()

	// cancel all ongoing subscriptions before closing
	mapCancels := make(map[string]context.CancelFunc)
	defer func() {
		for _, cancel := range mapCancels {
			cancel()
		}
	}()

	// signal to stop the keep alive gorountine
	done := make(chan struct{})
	defer close(done)

	for {
		message, err := self.receiveMessage()
		if err != nil {
			return err
		}
		if message == nil {
			return nil // connection closing normally
		}
		switch message.Type {
		case "connection_init":
			if self.isAuthenticated {
				log.Errorf("already previously received \"connection_init\" from websocket at %q", self.connection.RemoteAddr())
				return fmt.Errorf("apigraph: protocol error")
			}
			var headers map[string]string
			if err := json.Unmarshal(message.Payload, &headers); err != nil {
				log.Errorf("failed to decode payload in json: %s", err)
				return err
			}
			httpHeader := make(http.Header)
			for key, value := range headers {
				httpHeader.Add(key, value)
			}
			// What signed the socket in, to ask about again while it stays
			// open: the token, or none for the cookie the upgrade carried.
			credentialToken := ""
			// A token in the first message is the sign-in of a page that
			// has no session — the dashboard's drawer framed by another
			// site — verified as an Authorization header would be. A
			// token is nothing a cookie sent by itself, so the CSRF check
			// is for sessions alone.
			if token := httpHeader.Get("Authorization"); token != "" {
				credentialToken = strings.TrimPrefix(token, "Bearer ")
				username := self.graph.usernameOfToken(self.request, credentialToken)
				if username == "" {
					log.Warningf("the token a websocket at %q opened with is not one this server takes", self.connection.RemoteAddr())
					return fmt.Errorf("apigraph: the token is not one this server takes")
				}
				self.request.Header.Set(api.AuthenticatedUsernameHeader, username)
				// A token is never an impersonation, whatever cookie came
				// with the upgrade.
				self.request.Header.Del(api.ImpersonatorUsernameHeader)
				self.request.Header.Del(api.CredentialKindHeader)
			} else if self.request.Header.Get("Origin") == "" || !api.FromThisServer(self.request) {
				// A session, then, and a session is a cookie: the browser
				// attached it without being asked, so the page that opened
				// the socket has to be one of this server's own.
				//
				// What stood here compared an "X-CSRFToken" header against
				// a "csrftoken" cookie. Nothing in this program has ever
				// set that cookie, so both were empty and every connection
				// passed -- and the line that reported a mismatch printed
				// both values into the log.
				log.Warningf("a websocket at %q opened from %q, which is not this server", self.connection.RemoteAddr(), self.request.Header.Get("Origin"))
				return fmt.Errorf("apigraph: the page that opened this socket is not from this server")
			}
			// Nobody signed in: every subscription needs a signed-in person,
			// so there is nothing for this socket to do. Acknowledging it
			// would lift the deadline above and let a stranger hold it open.
			// A server with no accounts yet is open to everyone, by design,
			// until it is claimed.
			if api.UsernameFromRequest(self.request) == "" && self.graph.authenticator.Required() {
				log.Warningf("a websocket at %q said connection_init without being signed in", self.connection.RemoteAddr())
				return fmt.Errorf("apigraph: not signed in")
			}
			if err := self.sendMessage("", "connection_ack", nil); err != nil {
				return err
			}
			self.isAuthenticated = true
			// Said who they are, so the pre-authentication deadline is
			// lifted: a subscription is meant to sit open and quiet.
			_ = self.connection.SetReadDeadline(time.Time{})
			// A subscription resolved its principal once, so a token revoked
			// or an account disabled afterwards would be streamed to for as
			// long as the socket stayed open. Nobody signed in has nothing to
			// revoke.
			var credential *socketCredential
			if username := api.UsernameFromRequest(self.request); username != "" && username != localUsername {
				credential = self.graph.newSocketCredential(self.request, credentialToken, username)
			}
			waitGroup.Add(1)
			go func() {
				defer deferutil.Recover()
				defer waitGroup.Done()
				// However this ends, nothing checks the credential after it.
				defer func() { _ = self.connection.Close() }()
				for {
					select {
					case <-done:
						return
					case <-time.After(time.Second):
						if credential != nil && !credential.StillHolds() {
							log.Noticef("closing the websocket at %q: what signed it in no longer holds", self.connection.RemoteAddr())
							// Closing ends the read in handle, which cancels
							// every subscription.
							return
						}
						if err := self.sendMessage("", "ka", nil); err != nil {
							return
						}
					}
				}
			}()
		case "stop":
			if !self.isAuthenticated {
				log.Errorf("expecting \"connection_init\" first, but got \"stop\" from websocket at %q", self.connection.RemoteAddr())
				return fmt.Errorf("apigraph: protocol error")
			}
			if cancel, ok := mapCancels[message.ID]; ok {
				cancel()
				delete(mapCancels, message.ID)
			}
		case "start":
			if !self.isAuthenticated {
				log.Errorf("expecting \"connection_init\" first, but got \"start\" from websocket at %q", self.connection.RemoteAddr())
				return fmt.Errorf("apigraph: protocol error")
			}

			var data graphRequest
			if err := json.Unmarshal(message.Payload, &data); err != nil {
				log.Errorf("failed to decode payload in json: %s", err)
				return err
			}

			ctxWithCancel, cancel := context.WithCancel(ctx)
			mapCancels[message.ID] = cancel

			waitGroup.Add(1)
			go func() {
				defer deferutil.Recover()
				defer waitGroup.Done()

				// As the signed-in person, resolved the way a request is:
				// the subscription's resolver authorizes like any other,
				// inside a short transaction that ends once it has.
				channel, err := self.subscribe(ctxWithCancel, &data)
				if err != nil {
					_ = self.sendMessage(message.ID, "error", map[string]any{"message": errorprefix.ForPerson(err)})
					return
				}
				for result := range channel {
					personGraphErrors(result)
					if err := self.sendMessage(message.ID, "data", result); err != nil {
						return
					}
				}
				// The subscription ended of itself: say so, so the client
				// can tell an end from a dropped connection.
				_ = self.sendMessage(message.ID, "complete", nil)
			}()
		default:
			log.Warningf("received unhandled message type %q from websocket at %q", message.Type, self.connection.RemoteAddr())
		}
	}
}

// subscribe starts a subscription as the person the socket belongs to.
func (self *webSocketConnection) subscribe(ctx context.Context, data *graphRequest) (chan *graphql.Result, error) {
	prepared, rejected := self.graph.prepareGraphRequest(data)
	if rejected != nil {
		channel := make(chan *graphql.Result, 1)
		channel <- rejected
		close(channel)
		return channel, nil
	}
	username := api.UsernameFromRequest(self.request)
	var user *models.User
	if username != "" && username != localUsername {
		found, err := self.graph.database.GetUserByUsername(username)
		if err != nil {
			return nil, err
		}
		if found == nil || found.Disabled() {
			username = ""
		} else {
			user = found
		}
	}
	ctx = api.ContextWithRequest(ctx, self.request)
	ctx = api.ContextWithAuthenticatedUsername(ctx, username)
	var principal *api.Principal
	if err := self.graph.database.TransactionContext(ctx, func(tx db.Transaction) error {
		var err error
		principal, err = self.graph.resolvePrincipal(tx, username, user)
		return err
	}); err != nil {
		return nil, err
	}
	// A stream an operator opened while signed in as the person says so, as
	// a query does, for any resolver that refuses one.
	if principal != nil && principal.User != nil {
		impersonator, err := self.graph.impersonatorOf(self.request, principal.User)
		if err != nil {
			return nil, err
		}
		principal.Impersonator = impersonator
	}
	// Subscription resolvers perform their own short lookups. Start them only
	// after principal resolution commits, and never retain that transaction
	// in the context of a long-lived stream.
	prepared.Context = api.ContextWithPrincipal(ctx, principal)
	return graphql.ExecuteSubscription(prepared), nil
}
