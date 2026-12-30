package agent

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// A device is something on the person's side that keeps a websocket open
// to the server so that the agent can ask it to do things: their own
// browser tab through the extension, their computer through `teanode
// computer`. The device does the acting; the server only carries a
// numbered request across and waits for the numbered answer. Only a turn
// with the person present may use one, and the refusals that matter are
// the device's own.

// DeviceConnection is what the relay needs of a device's websocket.
type DeviceConnection interface {
	Send(message []byte) error
}

// deviceMessage is what goes over the relay, either way.
type deviceMessage struct {
	Type         string          `json:"type"`
	ID           int64           `json:"id,omitempty"`
	Action       string          `json:"action,omitempty"`
	Arguments    json.RawMessage `json:"args,omitempty"`
	Title        string          `json:"title,omitempty"`
	URL          string          `json:"url,omitempty"`
	Name         string          `json:"name,omitempty"`
	System       string          `json:"system,omitempty"`
	Home         string          `json:"home,omitempty"`
	IsSuccessful bool            `json:"ok,omitempty"`
	Data         json.RawMessage `json:"data,omitempty"`
	Error        string          `json:"error,omitempty"`
}

type deviceAnswer struct {
	IsSuccessful bool            `json:"ok"`
	Data         json.RawMessage `json:"data,omitempty"`
	Error        string          `json:"error,omitempty"`
}

// deviceAnswerWait is how long a request waits for the device.
const deviceAnswerWait = 60 * time.Second

// deviceLink is one attached device: its connection and the requests
// waiting on it.
type deviceLink struct {
	// what the device is called in an error: "the attached tab", "the
	// computer".
	what       string
	connection DeviceConnection
	attachedAt time.Time

	mutex   sync.Mutex
	pending map[int64]chan deviceAnswer

	// The programs this device holds open for us. Unlike pending, which is
	// one entry per request in flight, these outlive the request that
	// started them and are spoken about by name.
	sessions map[string]*deviceSession
}

func newDeviceLink(what string, connection DeviceConnection) *deviceLink {
	return &deviceLink{what: what, connection: connection, attachedAt: time.Now(), pending: map[int64]chan deviceAnswer{}}
}

// ErrDeviceDetached is the device leaving while a question was open, or
// before it could be sent. A caller that can wait treats it like the
// device not being there.
var ErrDeviceDetached = tools.ErrDeviceDetached

// deviceRequestCount numbers the requests of every link, so that no two
// links ever use the same number. Numbered per link, a browser that
// reconnected counted from 1 again, and an answer the extension sent late,
// on its new socket, to a request of the old one could be taken as the
// answer to the new request with the same number.
var deviceRequestCount atomic.Int64

// Ask sends an action to the device and waits a minute for its answer.
func (self *deviceLink) Ask(ctx context.Context, action string, arguments any) (json.RawMessage, error) {
	return self.AskFor(ctx, action, arguments, deviceAnswerWait)
}

// AskFor sends an action to the device and waits up to wait for its
// answer: as long as the request itself may take, plus a margin, so that
// a slow command is not given up on while it still runs.
func (self *deviceLink) AskFor(ctx context.Context, action string, arguments any, wait time.Duration) (json.RawMessage, error) {
	if wait < deviceAnswerWait {
		wait = deviceAnswerWait
	}
	encoded, err := json.Marshal(arguments)
	if err != nil {
		return nil, err
	}
	id := deviceRequestCount.Add(1)
	channel := self.awaitAnswer(id)
	forget := func() {
		self.mutex.Lock()
		defer self.mutex.Unlock()
		delete(self.pending, id)
	}
	message, _ := json.Marshal(deviceMessage{Type: "act", ID: id, Action: action, Arguments: encoded})
	if err := self.connection.Send(message); err != nil {
		forget()
		return nil, errorprefix.Errorf("agent: %s is gone: %w: %w", self.what, ErrDeviceDetached, err)
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case answer, ok := <-channel:
		if !ok {
			return nil, &unansweredError{errorprefix.Errorf("agent: %s: %w", self.what, ErrDeviceDetached)}
		}
		if !answer.IsSuccessful {
			return nil, errorprefix.Errorf("agent: %s refused: %s", self.what, answer.Error)
		}
		return answer.Data, nil
	case <-timer.C:
		forget()
		return nil, &unansweredError{errorprefix.Errorf("agent: %s did not answer within %s", self.what, wait.Round(time.Second))}
	case <-ctx.Done():
		forget()
		return nil, &unansweredError{ctx.Err()}
	}
}

// awaitAnswer is where the answer to a request will arrive.
func (self *deviceLink) awaitAnswer(id int64) chan deviceAnswer {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	channel := make(chan deviceAnswer, 1)
	self.pending[id] = channel
	return channel
}

// unansweredError is a request that reached the device and was not answered:
// what it asked for may have been done.
type unansweredError struct{ error }

func (self *unansweredError) Unwrap() error { return self.error }

// answered is the device answering a request.
func (self *deviceLink) answered(id int64, ok bool, data json.RawMessage, failure string) {
	channel, found := self.takePending(id)
	if found {
		channel <- deviceAnswer{IsSuccessful: ok, Data: data, Error: failure}
	}
}

// takePending is who waits for a request's answer, no longer waiting.
func (self *deviceLink) takePending(id int64) (chan deviceAnswer, bool) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	channel, found := self.pending[id]
	if found {
		delete(self.pending, id)
	}
	return channel, found
}

// drop tells whoever is waiting that the device went.
func (self *deviceLink) drop() {
	sessions := self.releaseWaiting()
	// And whatever it was holding open is over, as far as this side is
	// concerned: the device kills those processes when its own connection
	// ends, and anybody reading one should be told rather than left waiting.
	for _, held := range sessions {
		held.finished(-1)
	}
}

// releaseWaiting closes every waiting request and takes the held sessions.
func (self *deviceLink) releaseWaiting() map[string]*deviceSession {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	for id, channel := range self.pending {
		close(channel)
		delete(self.pending, id)
	}
	sessions := self.sessions
	self.sessions = nil
	return sessions
}

// AttachedAt is when the device was attached.
func (self *deviceLink) AttachedAt() time.Time { return self.attachedAt }
