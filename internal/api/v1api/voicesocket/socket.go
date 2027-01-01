// Package voicesocket serializes events written by voice and recording sessions.
package voicesocket

import (
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/ziyan/teanode/internal/voice"
)

// Socket is the drawer's websocket as both directions write to it.
type Socket struct {
	connection *websocket.Conn
	mutex      sync.Mutex
}

func New(connection *websocket.Conn) *Socket {
	return &Socket{connection: connection}
}

func (self *Socket) Say(event *voice.Event) error {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	_ = self.connection.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return self.connection.WriteJSON(event)
}
