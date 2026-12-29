package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/ziyan/teanode/internal/util/deferutil"
)

// StdioTransport runs a server as a subprocess and speaks to it over its
// standard input and output, one JSON message per line. Only the operator
// declares one, in the configuration: a subprocess runs as this server, on
// its host.
type StdioTransport struct {
	command *exec.Cmd
	stdin   io.WriteCloser
	stdout  *bufio.Scanner

	// closer ends whatever is behind the pipes when there is no command
	// of our own to wait for: a session on somebody's computer.
	closer func() error

	writeMutex sync.Mutex
	pending    map[int64]chan *Response
	mutex      sync.Mutex
	closed     chan struct{}
	failure    error
}

// StdioSettings are what a subprocess needs.
type StdioSettings struct {
	Command          string
	Arguments        []string
	Env              map[string]string
	WorkingDirectory string
}

// NewStdioTransport starts the subprocess.
func NewStdioTransport(settings *StdioSettings) (*StdioTransport, error) {
	if strings.TrimSpace(settings.Command) == "" {
		return nil, fmt.Errorf("mcp: no command")
	}
	command := exec.Command(settings.Command, settings.Arguments...)
	command.Dir = settings.WorkingDirectory
	command.Env = os.Environ()
	for key, value := range settings.Env {
		command.Env = append(command.Env, key+"="+value)
	}
	command.Stderr = io.Discard
	stdin, err := command.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("mcp: cannot start %s: %w", settings.Command, err)
	}
	self := newPipedTransport(stdin, stdout, nil)
	self.command = command
	return self, nil
}

// NewPipedTransport speaks the protocol over a writer and a reader that
// belong to something else -- a program held open on the person's own
// computer, whose input and output arrive through a session rather than
// through pipes of ours. Close calls closer, which is what ends the program
// at the other end.
func NewPipedTransport(writer io.WriteCloser, reader io.Reader, closer func() error) *StdioTransport {
	return newPipedTransport(writer, reader, closer)
}

func newPipedTransport(writer io.WriteCloser, reader io.Reader, closer func() error) *StdioTransport {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 64<<10), 16<<20)
	self := &StdioTransport{stdin: writer, stdout: scanner, closer: closer, pending: map[int64]chan *Response{}, closed: make(chan struct{})}
	go func() {
		defer deferutil.Recover()
		self.read()
	}()
	return self
}

// read dispatches responses to the calls waiting for them.
func (self *StdioTransport) read() {
	defer close(self.closed)
	for self.stdout.Scan() {
		line := strings.TrimSpace(self.stdout.Text())
		if line == "" {
			continue
		}
		var response Response
		if err := json.Unmarshal([]byte(line), &response); err != nil || response.ID == nil {
			continue // a notification, or noise on stdout
		}
		channel, ok := self.takePending(*response.ID)
		if ok {
			channel <- &response
		}
	}
	self.mutex.Lock()
	defer self.mutex.Unlock()
	self.failure = fmt.Errorf("mcp: the server closed its output")
	for id, channel := range self.pending {
		delete(self.pending, id)
		close(channel)
	}
}

// takePending stops waiting for a response, and returns who was.
func (self *StdioTransport) takePending(id int64) (chan *Response, bool) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	channel, ok := self.pending[id]
	if ok {
		delete(self.pending, id)
	}
	return channel, ok
}

// addPending waits for a response, unless the server is already gone.
func (self *StdioTransport) addPending(id int64, channel chan *Response) error {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if self.failure != nil {
		return self.failure
	}
	self.pending[id] = channel
	return nil
}

func (self *StdioTransport) write(message any) error {
	encoded, err := json.Marshal(message)
	if err != nil {
		return err
	}
	self.writeMutex.Lock()
	defer self.writeMutex.Unlock()
	_, err = self.stdin.Write(append(encoded, '\n'))
	return err
}

// Call writes a request and waits for its response.
func (self *StdioTransport) Call(ctx context.Context, request *Request) (*Response, error) {
	if request.ID == nil {
		return nil, fmt.Errorf("mcp: a request needs an id")
	}
	channel := make(chan *Response, 1)
	if err := self.addPending(*request.ID, channel); err != nil {
		return nil, err
	}
	if err := self.write(request); err != nil {
		self.takePending(*request.ID)
		return nil, err
	}
	select {
	case response, ok := <-channel:
		if !ok {
			return nil, fmt.Errorf("mcp: the server went away")
		}
		return response, nil
	case <-ctx.Done():
		self.takePending(*request.ID)
		return nil, ctx.Err()
	}
}

// Gone says the far end has closed its output: nothing sent will be
// answered, and whoever cached this transport should let it go.
func (self *StdioTransport) Gone() bool {
	select {
	case <-self.closed:
		return true
	default:
		return false
	}
}

// Notify writes a notification.
func (self *StdioTransport) Notify(ctx context.Context, notification *Request) error {
	return self.write(notification)
}

// Close ends the subprocess: its input is closed, and it is killed if it
// does not leave within a moment.
func (self *StdioTransport) Close() error {
	_ = self.stdin.Close()
	if self.command == nil {
		// Not a process of ours: whatever is at the other end is closed
		// by whoever holds it.
		if self.closer != nil {
			return self.closer()
		}
		return nil
	}
	done := make(chan error, 1)
	go func() {
		defer deferutil.Recover()
		done <- deferutil.Protect(self.command.Wait)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		_ = self.command.Process.Kill()
		<-done
	}
	return nil
}
