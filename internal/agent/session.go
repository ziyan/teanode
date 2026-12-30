package agent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/util/deferutil"
	"github.com/ziyan/teanode/internal/util/errorprefix"
	"github.com/ziyan/teanode/internal/util/security"
)

// Sessions: a program on a device that stays open.
//
// Everything else a device does is one request to one answer, which is all
// the shell and the filesystem ever needed. A program that stays open needs
// two things that shape does not have -- output arriving when the program
// feels like it, and input written to something started earlier -- so the
// messages about a session carry its own identifier rather than a request
// number, and arrive unasked.
//
// What is kept here is what arrived: a bounded buffer per session, read by
// whoever is driving it. Bounded because a program that prints forever must
// not be a way to fill this server's memory from somebody's own machine.

const (
	// sessionBuffer is how much of one session's output is kept. What a
	// reader has taken is dropped, so this bounds what nobody has read yet,
	// not the total a session may produce.
	sessionBuffer = 256 << 10

	// sessionIdle is how long a session with nobody reading it is left
	// before it is closed. A turn that ended without closing one should not
	// leave a process running on somebody's machine.
	sessionIdle = 30 * time.Minute
)

// deviceSession is one open program, as this side sees it.
type deviceSession struct {
	id   string
	kind string

	mutex   sync.Mutex
	output  []byte
	dropped int
	ended   bool
	code    int
	touched time.Time
	waiting chan struct{}

	// adopted says the device opened this itself -- the terminal the person
	// is sitting in -- rather than this side asking for it. The idle sweep
	// leaves it alone: nothing here touches its clock when the person types
	// in it, and closing it would close the shell in front of them.
	adopted bool
}

// sweepable says whether the idle sweep may close it: untouched for the
// idle time, and something this side opened. Called with the lock held.
func (self *deviceSession) sweepable(now time.Time) bool {
	return !self.adopted && now.Sub(self.touched) > sessionIdle
}

// take returns what has arrived since the last take, and empties it.
func (self *deviceSession) take() ([]byte, int, bool, int) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	taken, dropped := self.output, self.dropped
	self.output, self.dropped = nil, 0
	return taken, dropped, self.ended, self.code
}

// arrived adds output, dropping the oldest when the buffer is full: what a
// program said most recently is what somebody driving it wants.
func (self *deviceSession) arrived(data []byte) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	self.touched = time.Now()
	self.output = append(self.output, data...)
	if excess := len(self.output) - sessionBuffer; excess > 0 {
		// Copied rather than resliced: a slice cut from the front keeps the
		// whole old array alive underneath it, and a session that runs for
		// an hour would hold twice the bound it claims to.
		kept := make([]byte, sessionBuffer)
		copy(kept, self.output[excess:])
		self.output = kept
		self.dropped += excess
	}
	self.wake()
}

func (self *deviceSession) finished(code int) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	self.ended, self.code, self.touched = true, code, time.Now()
	self.wake()
}

// wake releases anybody waiting for something to happen. Called with the
// lock held.
func (self *deviceSession) wake() {
	if self.waiting != nil {
		close(self.waiting)
		self.waiting = nil
	}
}

// settled waits until something arrives or the wait is over, so that a
// reader need not poll.
func (self *deviceSession) settled(ctx context.Context, wait time.Duration) {
	channel := self.arrivalChannel()
	if channel == nil {
		return
	}

	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-channel:
	case <-timer.C:
	case <-ctx.Done():
	}
}

// arrivalChannel is closed when something next happens, or nil when there
// is already something to read.
func (self *deviceSession) arrivalChannel() chan struct{} {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if len(self.output) > 0 || self.ended {
		return nil
	}
	if self.waiting == nil {
		self.waiting = make(chan struct{})
	}
	return self.waiting
}

// StartSession opens a program on the device and returns its identifier.
func (self *deviceLink) StartSession(ctx context.Context, kind, command string, arguments []string,
	directory string, environment map[string]string, columns, rows int) (string, error) {
	held, err := self.startSession(ctx, kind, command, arguments, directory, environment, columns, rows)
	if err != nil {
		return "", err
	}
	return held.id, nil
}

func (self *deviceLink) startSession(ctx context.Context, kind, command string, arguments []string,
	directory string, environment map[string]string, columns, rows int) (*deviceSession, error) {
	id := security.NewULID()
	held := &deviceSession{id: id, kind: kind, touched: time.Now()}
	// Kept before the request goes, because output can arrive before the
	// answer to the request that started it does -- a program that greets
	// is faster than a round trip.
	self.keepSession(held)

	if _, err := self.Ask(ctx, "session_start", &computer.SessionStartArguments{
		Session: id, Kind: kind, Command: command, Arguments: arguments,
		Directory: directory, Environment: environment, Columns: columns, Rows: rows,
	}); err != nil {
		self.forgetSession(id)
		return nil, err
	}
	return held, nil
}

func (self *deviceLink) keepSession(held *deviceSession) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if self.sessions == nil {
		self.sessions = map[string]*deviceSession{}
	}
	self.sessions[held.id] = held
}

// WriteSession writes to an open session's input.
func (self *deviceLink) WriteSession(ctx context.Context, id string, data []byte) error {
	self.touchSession(id)
	_, err := self.Ask(ctx, "session_write", &computer.SessionWriteArguments{
		Session: id, Data: base64.StdEncoding.EncodeToString(data),
	})
	return err
}

// ReadScreen is a terminal session's screen as the device holds it. The
// screen lives on the device, so this is one request however much the
// program has drawn since.
func (self *deviceLink) ReadScreen(ctx context.Context, id string) (*tools.Screen, error) {
	self.touchSession(id)
	answer, err := self.Ask(ctx, "session_read", &computer.SessionReadArguments{Session: id})
	if err != nil {
		return nil, err
	}
	var read computer.SessionScreen
	if err := json.Unmarshal(answer, &read); err != nil {
		return nil, errorprefix.Errorf("agent: %s answered something unreadable: %w", self.what, err)
	}
	return &tools.Screen{
		Columns: read.Columns, Rows: read.Rows, Text: read.Text,
		CursorX: read.CursorX, CursorY: read.CursorY,
		Changed: read.Changed, Ended: read.Ended, Code: read.Code,
	}, nil
}

// ResizeSession changes a terminal's size.
func (self *deviceLink) ResizeSession(ctx context.Context, id string, columns, rows int) error {
	self.touchSession(id)
	_, err := self.Ask(ctx, "session_resize", &computer.SessionResizeArguments{Session: id, Columns: columns, Rows: rows})
	return err
}

// touchSession notes that somebody is still driving it, for the idle sweep.
func (self *deviceLink) touchSession(id string) {
	if held := self.Session(id); held != nil {
		held.touch()
	}
}

func (self *deviceSession) touch() {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	self.touched = time.Now()
}

// SignalSession sends a signal to one.
func (self *deviceLink) SignalSession(ctx context.Context, id, signal string) error {
	_, err := self.Ask(ctx, "session_signal", &computer.SessionSignalArguments{Session: id, Signal: signal})
	return err
}

// CloseSession ends one and forgets it.
func (self *deviceLink) CloseSession(ctx context.Context, id string) error {
	defer self.forgetSession(id)
	_, err := self.Ask(ctx, "session_close", &computer.SessionCloseArguments{Session: id})
	return err
}

// Session is an open one by its identifier.
func (self *deviceLink) Session(id string) *deviceSession {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	return self.sessions[id]
}

func (self *deviceLink) forgetSession(id string) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	delete(self.sessions, id)
}

// sessionSaid is the device saying something about a session without being
// asked: output, or that it finished.
func (self *deviceLink) sessionSaid(id, event, stream, data string, code int) {
	held := self.Session(id)
	if held == nil {
		// A session this side has forgotten -- closed, or belonging to a
		// connection that went. Nothing to keep it in.
		return
	}
	switch event {
	case "output":
		decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(data))
		if err != nil {
			log.Warningf("unreadable output from session %s: %s", id, err)
			return
		}
		held.arrived(decoded)
	case "ended":
		held.finished(code)
	}
}

// ComputerSessionSaid routes what a computer said about a session.
func (self *Agent) ComputerSessionSaid(agentId string, connection DeviceConnection, id, event, stream, data string, code int) {
	found := self.computerOnConnection(agentId, connection)
	if found != nil {
		found.sessionSaid(id, event, stream, data, code)
	}
}

// computerOnConnection is the attached computer behind a connection, or nil.
func (self *Agent) computerOnConnection(agentId string, connection DeviceConnection) *attachedComputer {
	self.computersMutex.Lock()
	defer self.computersMutex.Unlock()
	for _, attached := range self.computers[agentId] {
		if attached.connection == connection {
			return attached
		}
	}
	return nil
}

// sweepSessions closes the ones nobody has touched in a while.
func (self *Agent) sweepSessions() {
	stale := self.staleSessions()

	// Each on its own, and not waited for: closing asks the device and
	// waits up to a minute for the answer, and a device that has stopped
	// answering must not hold the tick for a minute per session.
	for _, one := range stale {
		log.Noticef("closing session %s: nothing has touched it in %s", one.id, sessionIdle)
		go func(computer *attachedComputer, id string) {
			defer deferutil.Recover()
			ctx, cancel := context.WithTimeout(context.Background(), deviceAnswerWait)
			defer cancel()
			_ = computer.CloseSession(ctx, id)
		}(one.computer, one.id)
	}
}

// staleSession is one session the idle sweep is to close.
type staleSession struct {
	computer *attachedComputer
	id       string
}

func (self *Agent) staleSessions() []staleSession {
	self.computersMutex.Lock()
	defer self.computersMutex.Unlock()
	var stale []staleSession
	for _, computers := range self.computers {
		for _, computer := range computers {
			for _, id := range computer.sweepableSessions() {
				stale = append(stale, staleSession{computer, id})
			}
		}
	}
	return stale
}

func (self *deviceLink) sweepableSessions() []string {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	var ids []string
	for id, held := range self.sessions {
		if held.isIdle() {
			ids = append(ids, id)
		}
	}
	return ids
}

func (self *deviceSession) isIdle() bool {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	return self.sweepable(time.Now())
}

// DecodedSessionData is what a session message carries, for the websocket
// handler that has it as raw JSON.
func DecodedSessionData(data json.RawMessage) string {
	var text string
	if len(data) == 0 {
		return ""
	}
	if err := json.Unmarshal(data, &text); err != nil {
		return ""
	}
	return text
}

// sessionWriter is a session's input as an io.WriteCloser: what a protocol
// written for a subprocess's pipes wants, over a program that is on somebody
// else's machine.
type sessionWriter struct {
	link *deviceLink
	id   string
}

func (self *sessionWriter) Write(data []byte) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), deviceAnswerWait)
	defer cancel()
	if err := self.link.WriteSession(ctx, self.id, data); err != nil {
		return 0, err
	}
	return len(data), nil
}

func (self *sessionWriter) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), deviceAnswerWait)
	defer cancel()
	return self.link.CloseSession(ctx, self.id)
}

// sessionReader is a session's output as an io.Reader. It blocks until
// something has arrived, hands over what has, and reports the end of the
// stream once the program has ended and everything it said has been read.
type sessionReader struct {
	held    *deviceSession
	pending []byte
}

func (self *sessionReader) Read(into []byte) (int, error) {
	for len(self.pending) == 0 {
		taken, _, ended, _ := self.held.take()
		if len(taken) > 0 {
			self.pending = taken
			break
		}
		if ended {
			return 0, io.EOF
		}
		// Nothing yet: wait for the device to say something, or for the
		// session to end. A long wait is fine here; a server that is idle
		// says nothing, and the reader is on a goroutine of its own.
		self.held.settled(context.Background(), time.Minute)
	}
	read := copy(into, self.pending)
	self.pending = self.pending[read:]
	return read, nil
}

// SessionPipes is a stdio session on the device as the pipes a protocol
// expects: something to write to, something to read, and a way to end it.
func (self *deviceLink) SessionPipes(ctx context.Context, command string, arguments []string,
	directory string, environment map[string]string) (io.WriteCloser, io.Reader, func() error, error) {
	held, err := self.startSession(ctx, "stdio", command, arguments, directory, environment, 0, 0)
	if err != nil {
		return nil, nil, nil, err
	}
	writer := &sessionWriter{link: self, id: held.id}
	return writer, &sessionReader{held: held}, writer.Close, nil
}

// adoptSession records a session the device opened on its own -- the
// terminal the person attached -- so that it is read and written like one
// started from here.
func (self *deviceLink) adoptSession(id, kind string) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if self.sessions == nil {
		self.sessions = map[string]*deviceSession{}
	}
	self.sessions[id] = &deviceSession{id: id, kind: kind, touched: time.Now(), adopted: true}
}
