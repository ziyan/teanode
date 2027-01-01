// Package tabsocket writes to the browser extension and its dashboard viewers.
package tabsocket

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/ziyan/teanode/internal/util/deferutil"
)

// Extension is the websocket as the relay sends to it.
type Extension struct {
	connection *websocket.Conn
	mutex      sync.Mutex
}

func NewExtension(connection *websocket.Conn) *Extension { return &Extension{connection: connection} }

// Send writes a message. A write that fails closes the connection: a
// websocket that failed a write fails every one after it, and one whose
// reads still worked stayed attached, so every request to it waited for a
// reconnect that the closing is what brings.
func (self *Extension) Send(message []byte) error {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	_ = self.connection.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if err := self.connection.WriteMessage(websocket.TextMessage, message); err != nil {
		_ = self.connection.Close()
		return err
	}
	return nil
}

// Viewer is the page's websocket as the relay writes to it. One
// goroutine writes; the relay only queues, so a viewer on a slow network
// never holds up the extension's socket, a turn, or a hand-back.
type Viewer struct {
	connection *websocket.Conn
	// writeMutex keeps the writer and a refusal from writing at once.
	writeMutex sync.Mutex

	// messages are the ones a viewer must not miss, in order; a viewer
	// too far behind to take them is closed. pendingState and pendingFrame
	// are the newest state and picture not yet written, which replace older
	// ones,
	// and ready says there is one.
	messages     chan []byte
	frameMutex   sync.Mutex
	pendingState []byte
	pendingFrame []byte
	ready        chan struct{}
	closed       chan struct{}
	closeOnce    sync.Once
}

// tabViewerBacklog is how many messages may wait for a viewer.
const tabViewerBacklog = 64

func NewViewer(connection *websocket.Conn) *Viewer {
	socket := &Viewer{connection: connection, messages: make(chan []byte, tabViewerBacklog), ready: make(chan struct{}, 1), closed: make(chan struct{})}
	go socket.write()
	return socket
}

// Send queues a message for the writer.
func (self *Viewer) Send(message []byte) error {
	select {
	case <-self.closed:
		return websocket.ErrCloseSent
	default:
	}
	select {
	case self.messages <- message:
		return nil
	default:
		self.Close()
		return websocket.ErrCloseSent
	}
}

// SendState keeps how things stand for the writer, replacing a state it
// has not written yet.
func (self *Viewer) SendState(message []byte) {
	self.keepState(message)
	self.wake()
}

func (self *Viewer) keepState(message []byte) {
	self.frameMutex.Lock()
	defer self.frameMutex.Unlock()
	self.pendingState = message
}

// SendFrame keeps the picture for the writer, replacing one it has not
// written yet.
func (self *Viewer) SendFrame(message []byte) {
	self.keepFrame(message)
	self.wake()
}

func (self *Viewer) keepFrame(message []byte) {
	self.frameMutex.Lock()
	defer self.frameMutex.Unlock()
	self.pendingFrame = message
}

// wake tells the writer there is a state or a picture.
func (self *Viewer) wake() {
	select {
	case self.ready <- struct{}{}:
	default:
	}
}

// write writes what is queued: messages, then the newest state, then the
// newest picture. A write that fails closes the socket, which ends the
// reader and with it the view.
func (self *Viewer) write() {
	defer deferutil.Recover()
	for {
		var batch [][]byte
		select {
		case <-self.closed:
			return
		case message := <-self.messages:
			batch = append(batch, message)
		case <-self.ready:
			state, frame := self.takePending()
			batch = append(batch, state, frame)
		}
		for _, message := range batch {
			if message == nil {
				continue
			}
			if err := self.writeNow(message); err != nil {
				self.Close()
				return
			}
		}
	}
}

// takePending gives the state and the picture not written yet, and forgets them.
func (self *Viewer) takePending() ([]byte, []byte) {
	self.frameMutex.Lock()
	defer self.frameMutex.Unlock()
	state, frame := self.pendingState, self.pendingFrame
	self.pendingState, self.pendingFrame = nil, nil
	return state, frame
}

// writeNow writes one message, waiting up to ten seconds.
func (self *Viewer) writeNow(message []byte) error {
	self.writeMutex.Lock()
	defer self.writeMutex.Unlock()
	_ = self.connection.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return self.connection.WriteMessage(websocket.TextMessage, message)
}

// Refuse says why the view is not opened, written before the socket is
// closed behind it.
func (self *Viewer) Refuse(reason string) {
	refused, _ := json.Marshal(map[string]any{"type": "refused", "reason": reason})
	_ = self.writeNow(refused)
}

func (self *Viewer) Close() {
	self.closeOnce.Do(func() {
		close(self.closed)
		_ = self.connection.Close()
	})
}
