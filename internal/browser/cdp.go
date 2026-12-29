// Package browser drives a Chrome the operator runs beside the server,
// over the DevTools protocol: a fresh, isolated context per run, a page in
// it, and the few things a model needs — navigate, read the page as a
// tree it can point into, click, type, scroll, wait, screenshot. Every
// navigation and every request the page makes go through the same address
// guard as fetching a page: nothing private, nothing link-local, unless the
// operator listed it. Downloads are refused.
//
// Nothing here launches Chrome. It connects to an endpoint, and tests speak
// to an in-process fake.
package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"github.com/ziyan/teanode/internal/util/deferutil"
)

// connection is one DevTools websocket: commands out, responses and events
// in, multiplexed by id and session.
type connection struct {
	socket *websocket.Conn
	next   atomic.Int64

	writeMutex sync.Mutex

	mutex     sync.Mutex
	pending   map[int64]chan *message
	listeners map[string][]chan *message // by session id ("" for the browser)
	closed    chan struct{}
	failure   error
}

// message is what goes over the wire, either way.
type message struct {
	ID         int64           `json:"id,omitempty"`
	SessionID  string          `json:"sessionId,omitempty"`
	Method     string          `json:"method,omitempty"`
	Parameters json.RawMessage `json:"params,omitempty"`
	Result     json.RawMessage `json:"result,omitempty"`
	Error      *commandError   `json:"error,omitempty"`
}

type commandError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func dial(ctx context.Context, address string) (*connection, error) {
	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second, ReadBufferSize: 1 << 20, WriteBufferSize: 1 << 20}
	// Chrome refuses a debugger connection whose Host is a name, as it
	// would be across a compose network, and takes one that says localhost.
	socket, response, err := dialer.DialContext(ctx, address, http.Header{"Host": {"localhost"}})
	if err != nil {
		return nil, fmt.Errorf("browser: cannot connect to %s: %w", address, err)
	}
	if response != nil && response.Body != nil {
		_ = response.Body.Close()
	}
	self := &connection{socket: socket, pending: map[int64]chan *message{}, listeners: map[string][]chan *message{}, closed: make(chan struct{})}
	go self.read()
	return self, nil
}

func (self *connection) read() {
	defer deferutil.Recover()
	defer close(self.closed)
	failure := errors.New("browser: what the browser said could not be read")
	defer func() {
		self.mutex.Lock()
		defer self.mutex.Unlock()
		self.failure = failure
		for id, channel := range self.pending {
			delete(self.pending, id)
			close(channel)
		}
	}()
	for {
		_, data, err := self.socket.ReadMessage()
		if err != nil {
			failure = fmt.Errorf("browser: the connection closed: %w", err)
			return
		}
		var decoded message
		if err := json.Unmarshal(data, &decoded); err != nil {
			continue
		}
		if decoded.ID != 0 {
			if channel, ok := self.takePending(decoded.ID); ok {
				channel <- &decoded
			}
			continue
		}
		if decoded.Method != "" {
			for _, listener := range self.listenersOf(decoded.SessionID) {
				select {
				case listener <- &decoded:
				default:
				}
			}
		}
	}
}

// takePending gives the channel a call waits on, and forgets the call.
func (self *connection) takePending(id int64) (chan *message, bool) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	channel, ok := self.pending[id]
	if ok {
		delete(self.pending, id)
	}
	return channel, ok
}

func (self *connection) listenersOf(sessionId string) []chan *message {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	return append([]chan *message{}, self.listeners[sessionId]...)
}

// call sends a command, in a session or to the browser, and waits.
func (self *connection) call(ctx context.Context, sessionId, method string, parameters any, result any) error {
	id := self.next.Add(1)
	encoded, err := json.Marshal(parameters)
	if err != nil {
		return err
	}
	if parameters == nil {
		encoded = json.RawMessage(`{}`)
	}
	channel := make(chan *message, 1)
	if err := self.keepPending(id, channel); err != nil {
		return err
	}
	if err := self.write(&message{ID: id, SessionID: sessionId, Method: method, Parameters: encoded}); err != nil {
		self.takePending(id)
		return err
	}
	select {
	case response, ok := <-channel:
		if !ok {
			return fmt.Errorf("browser: the connection closed")
		}
		if response.Error != nil {
			return fmt.Errorf("browser: %s: %s", method, response.Error.Message)
		}
		if result != nil && len(response.Result) > 0 {
			return json.Unmarshal(response.Result, result)
		}
		return nil
	case <-ctx.Done():
		self.takePending(id)
		return ctx.Err()
	}
}

// keepPending records a call to be answered, unless the connection has failed.
func (self *connection) keepPending(id int64, channel chan *message) error {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if self.failure != nil {
		return self.failure
	}
	self.pending[id] = channel
	return nil
}

func (self *connection) write(command *message) error {
	self.writeMutex.Lock()
	defer self.writeMutex.Unlock()
	return self.socket.WriteJSON(command)
}

// listen subscribes to a session's events.
func (self *connection) listen(sessionId string) (<-chan *message, func()) {
	channel := make(chan *message, 256)
	self.addListener(sessionId, channel)
	return channel, func() {
		self.mutex.Lock()
		defer self.mutex.Unlock()
		listeners := self.listeners[sessionId]
		for index, candidate := range listeners {
			if candidate == channel {
				self.listeners[sessionId] = append(listeners[:index], listeners[index+1:]...)
				break
			}
		}
	}
}

func (self *connection) addListener(sessionId string, channel chan *message) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	self.listeners[sessionId] = append(self.listeners[sessionId], channel)
}

func (self *connection) close() error {
	self.writeClose()
	return self.socket.Close()
}

func (self *connection) writeClose() {
	self.writeMutex.Lock()
	defer self.writeMutex.Unlock()
	_ = self.socket.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(time.Second))
}

// endpointAddress turns an endpoint — host:9222, http://host:9222, or a
// ws:// address — into the browser's websocket address.
func endpointAddress(ctx context.Context, endpoint string) (string, error) {
	endpoint = strings.TrimSpace(endpoint)
	if strings.HasPrefix(endpoint, "ws://") || strings.HasPrefix(endpoint, "wss://") {
		return endpoint, nil
	}
	// host:port is what the configuration asks for; the address needs a
	// scheme.
	if !strings.Contains(endpoint, "://") {
		endpoint = "http://" + endpoint
	}
	base, err := url.Parse(strings.TrimSuffix(endpoint, "/"))
	if err != nil || base.Host == "" {
		return "", fmt.Errorf("browser: %q is not a debugger address", endpoint)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, base.String()+"/json/version", nil)
	if err != nil {
		return "", err
	}
	// Chrome answers only a Host that is an address or localhost.
	request.Host = "localhost"
	client := &http.Client{Timeout: 10 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return "", fmt.Errorf("browser: cannot reach %s: %w", endpoint, err)
	}
	defer func() { _ = response.Body.Close() }()
	var version struct {
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if err := json.NewDecoder(response.Body).Decode(&version); err != nil {
		return "", fmt.Errorf("browser: %s did not answer as a browser: %w", endpoint, err)
	}
	if version.WebSocketDebuggerURL == "" {
		return "", fmt.Errorf("browser: %s names no debugger address", endpoint)
	}
	return reachableDebugger(version.WebSocketDebuggerURL, base.Host)
}

// reachableDebugger is the debugger's websocket address at the host it was
// found at. Asked as localhost, Chrome names itself localhost, which from
// this server is this server rather than the Chrome beside it.
func reachableDebugger(address, host string) (string, error) {
	debugger, err := url.Parse(address)
	if err != nil {
		return "", fmt.Errorf("browser: the debugger address %q cannot be read: %w", address, err)
	}
	debugger.Host = host
	return debugger.String(), nil
}
