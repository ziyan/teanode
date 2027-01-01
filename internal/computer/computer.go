// Package computer is the person's own computer as their agent reaches it:
// the program `teanode computer` runs there, answering the agent's requests
// over a websocket to the server, as the person, anywhere on the machine,
// and running what the server sends.
//
// Nothing here decides whether a command looks dangerous. A rule that
// matched a command line against a list of dangerous-looking shapes lived
// in this package and was removed: it could not name everything dangerous,
// a wrapper script walked past it, and a control that catches some of the
// bad cases reads as one that catches them all. The program is not confined
// to a list of directories: it reaches everything the person can, and only
// its file tool leaves out the files `teanode passwords` keeps. What stands
// between a request and the machine is their yes.
package computer

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/ziyan/teanode/internal/passwords"
	"github.com/ziyan/teanode/internal/util/deferutil"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// The program's side of the relay. It says hello with the person's token,
// then answers the agent's requests one by one: a command through the
// shell, a file read or written, a directory listed or searched — as the
// person, anywhere on the machine, the way a terminal of theirs would. A
// command that runs too long is stopped.

// Protocol is the version of the exchange this program speaks; the server
// refuses another.
// Protocol 2 added `scan`, which is the one action a server may ask for
// with nobody watching. A server that needs it and meets a program
// speaking 1 says so rather than failing obscurely.
const Protocol = 2

// pingEvery is how often the program pings the server, which answers each
// ping; silentMost is how long nothing may arrive before the connection is
// taken as dead. A connection can die in one direction only: the program's
// pings still leave, so the server goes on thinking it is attached, while
// its requests never arrive and every one waits out its full time. Vars,
// so a test can shorten them.
var (
	pingEvery  = 30 * time.Second
	silentMost = 3 * pingEvery
)

// The bounds of one request.
const (
	defaultTimeout = 120 * time.Second
	longestTimeout = 600 * time.Second
	outputBytes    = 256 << 10 // per stream
	readBytes      = 4 << 20   // the largest file read at once
	fetchBytes     = 32 << 20  // the largest file handed over whole
	readLines      = 2000      // lines given when no limit is asked
	listEntries    = 500
	searchEntries  = 200
	grepMatches    = 200
	grepLineBytes  = 2000 // a matching line longer than this is cut, and says how long it was
	welcomeWait    = 15 * time.Second
)

// TerminalOptions attach the terminal this program is running in: the
// person's own shell in a pty, which they type into and read as usual, and
// which their agent can read and type into as well. The pty is a session
// like any other; what is different is that somebody is sitting in it.
type TerminalOptions struct {
	// Input is what the person types; Output is their screen.
	Input  io.Reader
	Output io.Writer
	// Shell is what to run in it; their $SHELL by default.
	Shell string
	// Size is the terminal's size now, asked for as the person resizes it.
	Size func() (columns, rows int)
}

// AttachedSession is the identifier the attached terminal's session has.
// One per connection, so it needs no other name.
const AttachedSession = "attached"

// Options say what the program offers.
type Options struct {
	// Terminal, when set, attaches the terminal this program runs in.
	Terminal *TerminalOptions

	// Background holds the commands running on after their call, across
	// connections; a program that reconnects passes the same one each
	// time. When nil, the program does not offer background commands.
	Background *BackgroundCommands

	// Herdr watches the person's herdr sessions across connections, as
	// Background holds commands. When nil, the program does not offer
	// them.
	Herdr *Herdr

	// Token is the person's, from `teanode auth login`.
	Token string
	// Name is what the computer is called to the agent; the host name by
	// default. System is the operating system, for the agent to know what
	// commands it may use.
	Name   string
	System string
	// Description is what the computer is and what it is for, in the
	// person's words, so the agent can tell it from their others: which
	// one is for work, which one reaches which network.
	Description string
	// Home is where a command runs unless a directory is given, and what
	// ~ and a relative path are from; the person's home directory by
	// default.
	Home string

	// Notice is where the program says what it was asked and how long it
	// took. Optional; nothing is said when it is not set.
	//
	// The server can only report that this end did not answer within ten
	// minutes. Which request, and whether it ran at all or never arrived,
	// is known here and nowhere else -- and a source that timed out every
	// pass for an evening could not be told apart from one that was never
	// asked, because the program that was or was not asked said nothing.
	Notice func(text string)
}

// Connection is what Serve needs of the websocket: JSON in, JSON out.
type Connection interface {
	ReadJSON(value any) error
	WriteJSON(value any) error
}

// message is what goes over the relay, either way.
type message struct {
	Type     string `json:"type"`
	Protocol int    `json:"protocol,omitempty"`
	Token    string `json:"token,omitempty"`
	Name     string `json:"name,omitempty"`
	System   string `json:"system,omitempty"`
	Home     string `json:"home,omitempty"`
	// Description is optional, and a server that predates it ignores it,
	// so it needs no new protocol version.
	Description  string          `json:"description,omitempty"`
	Reason       string          `json:"reason,omitempty"`
	Username     string          `json:"username,omitempty"`
	ID           int64           `json:"id,omitempty"`
	Action       string          `json:"action,omitempty"`
	Arguments    json.RawMessage `json:"args,omitempty"`
	IsSuccessful bool            `json:"ok,omitempty"`
	Data         json.RawMessage `json:"data,omitempty"`
	Error        string          `json:"error,omitempty"`

	// A session says what it did without being asked, so these carry no
	// request number: the session's own identifier is what names it.
	Session string `json:"session,omitempty"`
	Event   string `json:"event,omitempty"`
	Stream  string `json:"stream,omitempty"`
	Code    int    `json:"code,omitempty"`

	// Features are what this program offers beyond the protocol's
	// version, said in the hello. Optional in both directions: a server
	// that predates it ignores it, and one that reads it asks only for
	// what is named.
	Features []string `json:"features,omitempty"`
}

// FeatureBackground is background commands: a command started to run on,
// one left running when its wait runs out, and the actions that read,
// list and stop them.
const FeatureBackground = "background"

// RefusedError is the server turning the program away in words: a token it
// does not take, a protocol it does not speak. Not worth reconnecting for.
type RefusedError struct {
	Reason string
}

func (self *RefusedError) Error() string {
	return "computer: the server refused: " + self.Reason
}

// Serve says hello, then answers requests until the connection ends or
// the context is done. It returns what ended it; a RefusedError means the
// server said no.
func Serve(ctx context.Context, connection Connection, options *Options) error {
	options = withDefaults(options)
	writes := &sync.Mutex{}
	write := func(value any) error {
		writes.Lock()
		defer writes.Unlock()
		return connection.WriteJSON(value)
	}
	held := newSessions()
	// A session belongs to the connection that opened it. When this ends --
	// the person stopped the program, the network went -- the processes it
	// started have nobody to answer and are not left running.
	defer held.closeAll()
	// Without one of the program's own, an empty one for this connection:
	// the feature is not offered, and a server that asks anyway is
	// answered rather than left to a panic.
	background := options.Background
	if background == nil {
		background = NewBackgroundCommands()
		defer background.Close()
	}
	output := func(session, stream, data string) {
		_ = write(message{Type: "session", Session: session, Event: "output", Stream: stream, Data: json.RawMessage(quoted(data))})
	}
	ended := func(session string, code int) {
		_ = write(message{Type: "session", Session: session, Event: "ended", Code: code})
	}

	hello := message{Type: "hello", Protocol: Protocol, Token: options.Token, Name: options.Name, System: options.System, Home: options.Home, Description: strings.TrimSpace(options.Description)}
	// Offered only by a program that keeps them across its connections.
	// One that keeps them for this connection alone would kill them when
	// it ends, before their endings could be told, and the agent, told it
	// would be woken, would never hear.
	if options.Background != nil {
		hello.Features = append(hello.Features, FeatureBackground)
	}
	hello.Features = append(hello.Features, FeatureAuthorizationForward)
	if options.Herdr != nil {
		hello.Features = append(hello.Features, FeatureHerdr, FeatureHerdrFiles, FeatureHerdrOpenBeside, FeatureHerdrSubagents, FeatureHerdrTurnFiles, FeatureHerdrHistoryPages, FeatureCodingTeam, FeatureTeamRuns)
	}
	// Closed when the shell the person attached ends. Leaving the shell is
	// how they detach, so this program ends with it rather than sitting on
	// a dead pty until they find the key that kills it.
	var attachedEnded <-chan struct{}
	if options.Terminal != nil {
		// The person's own terminal, opened before the hello so that the
		// server is told about it in the same breath as the computer.
		attached, err := held.attachTerminal(ctx, options, ended)
		if err != nil {
			return err
		}
		attachedEnded = attached.done
		hello.Session = AttachedSession
	}
	if err := write(hello); err != nil {
		return err
	}
	welcome := make(chan message, 1)
	readErrors := make(chan error, 1)
	requests := make(chan message, 16)
	// When anything last arrived, in Unix nanoseconds.
	var receivedAt atomic.Int64
	receivedAt.Store(time.Now().UnixNano())
	go func() {
		defer deferutil.Recover()
		readErrors <- deferutil.Protect(func() error {
			for {
				var received message
				if err := connection.ReadJSON(&received); err != nil {
					return err
				}
				receivedAt.Store(time.Now().UnixNano())
				switch received.Type {
				case "welcome", "refused":
					welcome <- received
				case "act":
					requests <- received
				}
			}
		})
	}()
	select {
	case received := <-welcome:
		if received.Type == "refused" {
			return &RefusedError{Reason: received.Reason}
		}
	case err := <-readErrors:
		return err
	case <-time.After(welcomeWait):
		return errors.New("computer: the server did not answer the hello")
	case <-ctx.Done():
		return ctx.Err()
	}
	// Endings are told from here on, the ones nobody has acknowledged
	// first: what ended while the connection was down is told now.
	defer background.listen(func(status *BackgroundStatus) {
		data, err := json.Marshal(status)
		if err != nil {
			return
		}
		_ = write(message{Type: "background", Session: status.ID, Event: "ended", Code: status.ExitCode, Data: data})
	})()
	// What came and went in herdr is told the same way, and said again
	// until acknowledged.
	if options.Herdr != nil {
		defer options.Herdr.listen(func(event *HerdrEvent) {
			data, err := json.Marshal(event)
			if err != nil {
				return
			}
			_ = write(message{Type: "herdr", Event: event.HerdrEventKind, Data: data})
		})()
	}
	// A request belongs to the connection that asked it. When the
	// connection ends -- the server restarted, the network went -- its
	// answer has nowhere to go, and a scan left running took the computer
	// for up to half an hour outside the server's turns, while the server,
	// reconnected, asked for the same thing again beside it. Commands
	// started to run in the background are not requests and are kept.
	requestContext, cancelRequests := context.WithCancel(ctx)
	defer cancelRequests()
	pings := time.NewTicker(pingEvery)
	defer pings.Stop()
	for {
		select {
		case request := <-requests:
			// Every request runs beside the others: the person's machine
			// decides how much it can take, not a count here, and the loop
			// goes on pinging and reading whatever the requests do.
			go func() {
				defer deferutil.Recover()
				// Asked every few seconds while the person looks, and said
				// nothing about, like the background commands' list. What
				// types into a pane or changes settings is said, as any
				// other request is.
				if strings.HasPrefix(request.Action, "background_") || isQuietHerdrAction[request.Action] {
					data, err := handleSafely(requestContext, options, request.Action, request.Arguments, held, background, output, ended)
					answer := message{Type: "result", ID: request.ID, IsSuccessful: err == nil, Data: data}
					if err != nil {
						answer.Error = errorprefix.ForPerson(err)
					}
					_ = write(answer)
					return
				}
				started := time.Now()
				what := request.Action + whatWasAsked(request.Arguments)
				options.Notice("asked to " + what)
				data, err := handleSafely(requestContext, options, request.Action, request.Arguments, held, background, output, ended)
				answer := message{Type: "result", ID: request.ID, IsSuccessful: err == nil, Data: data}
				if err != nil {
					answer.Error = errorprefix.ForPerson(err)
				}
				took := time.Since(started).Round(time.Millisecond)
				if err != nil {
					options.Notice(fmt.Sprintf("%s failed after %s: %s", what, took, err))
				} else {
					options.Notice(fmt.Sprintf("%s answered in %s, %d bytes", what, took, len(data)))
				}
				_ = write(answer)
			}()
		case <-pings.C:
			if silent := time.Since(time.Unix(0, receivedAt.Load())); silent > silentMost {
				return fmt.Errorf("computer: nothing came from the server for %s, not even an answer to a ping; reconnecting", silent.Round(time.Second))
			}
			if err := write(message{Type: "ping"}); err != nil {
				return err
			}
		case err := <-readErrors:
			return err
		case <-attachedEnded:
			_ = write(message{Type: "bye"})
			return ErrTerminalEnded
		case <-ctx.Done():
			_ = write(message{Type: "bye"})
			return ctx.Err()
		}
	}
}

// isQuietHerdrAction says a herdr action only looks.
var isQuietHerdrAction = map[string]bool{
	"herdr_list": true, "herdr_read": true, "herdr_subagents": true, "herdr_screen": true, "herdr_wait": true, "herdr_acknowledge": true,
	"herdr_team": true, "herdr_work": true,
}

// ErrTerminalEnded is how Serve ends when the shell the person attached
// has: not a failure, the way they detach.
var ErrTerminalEnded = errors.New("computer: the shell ended")

func withDefaults(options *Options) *Options {
	filled := &Options{}
	if options != nil {
		*filled = *options
	}
	if filled.Name == "" {
		filled.Name, _ = os.Hostname()
		if filled.Name == "" {
			filled.Name = "computer"
		}
	}
	if filled.System == "" {
		filled.System = runtime.GOOS + "/" + runtime.GOARCH
	}
	if filled.Home == "" {
		filled.Home, _ = os.UserHomeDir()
	}
	filled.Home = filepath.Clean(filled.Home)
	if filled.Notice == nil {
		filled.Notice = func(string) {}
	}
	return filled
}

// whatWasAsked names the thing a request is about, so that a line about
// a request that took ten minutes says which source or which file.
//
// What it will say is fixed here and small on purpose: this goes to the
// person's terminal, and a request carries whatever the server sent --
// the text of a command, the contents of a file. A path and a cursor are
// enough to find the pass again, and nothing else is printed.
func whatWasAsked(arguments json.RawMessage) string {
	var asked struct {
		Root  string `json:"root"`
		Path  string `json:"path"`
		After string `json:"after"`
	}
	if err := json.Unmarshal(arguments, &asked); err != nil {
		return ""
	}
	where := asked.Root
	if where == "" {
		where = asked.Path
	}
	switch {
	case where == "":
		return ""
	case asked.After == "":
		return " " + where
	default:
		return " " + where + " after " + asked.After
	}
}

// handle does one request and returns its answer as JSON.
// handleSafely is handle with a panic turned into an answer. A panic in
// one scan took the whole program down, and with it every other request
// open on the computer; the server saw only that the computer had gone.
func handleSafely(ctx context.Context, options *Options, action string, arguments json.RawMessage,
	held *sessions, background *BackgroundCommands, output pushOutput, ended pushEnded) (data json.RawMessage, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if recoveredError, isError := recovered.(error); isError {
				err = fmt.Errorf("computer: %s failed on this computer: %w", action, recoveredError)
			} else {
				err = fmt.Errorf("computer: %s failed on this computer: %v", action, recovered)
			}
		}
	}()
	return handle(ctx, options, action, arguments, held, background, output, ended)
}

func handle(ctx context.Context, options *Options, action string, rawArguments json.RawMessage,
	held *sessions, background *BackgroundCommands, output pushOutput, ended pushEnded) (json.RawMessage, error) {
	var result any
	var err error
	switch action {
	case "shell":
		var arguments ShellArguments
		if err := json.Unmarshal(rawArguments, &arguments); err != nil {
			return nil, fmt.Errorf("computer: the request is not readable: %w", err)
		}
		result, err = RunShell(ctx, options, background, &arguments)
	case "background_list":
		result = background.list()
	case "background_read":
		var arguments BackgroundReadArguments
		if err := json.Unmarshal(rawArguments, &arguments); err != nil {
			return nil, fmt.Errorf("computer: the request is not readable: %w", err)
		}
		result, err = background.read(&arguments)
	case "background_stop":
		var arguments BackgroundStopArguments
		if err := json.Unmarshal(rawArguments, &arguments); err != nil {
			return nil, fmt.Errorf("computer: the request is not readable: %w", err)
		}
		result, err = background.stopOne(&arguments)
	case "background_acknowledge":
		var arguments BackgroundAcknowledgeArguments
		if err := json.Unmarshal(rawArguments, &arguments); err != nil {
			return nil, fmt.Errorf("computer: the request is not readable: %w", err)
		}
		result, err = background.acknowledge(&arguments)
	case "http":
		var arguments HTTPArguments
		if err := json.Unmarshal(rawArguments, &arguments); err != nil {
			return nil, fmt.Errorf("computer: the request is not readable: %w", err)
		}
		result, err = RunHTTP(ctx, &arguments)
	case "authorization_forward":
		var arguments AuthorizationForwardArguments
		if err := json.Unmarshal(rawArguments, &arguments); err != nil {
			return nil, fmt.Errorf("computer: the request is not readable: %w", err)
		}
		result, err = RunAuthorizationForward(&arguments)
	case "filesystem":
		var arguments FilesystemArguments
		if err := json.Unmarshal(rawArguments, &arguments); err != nil {
			return nil, fmt.Errorf("computer: the request is not readable: %w", err)
		}
		result, err = RunFilesystem(options, &arguments)
	case "scan":
		var arguments ScanArguments
		if err := json.Unmarshal(rawArguments, &arguments); err != nil {
			return nil, fmt.Errorf("computer: the request is not readable: %w", err)
		}
		result, err = RunScan(ctx, options, &arguments)
	case "blob":
		// Beside the scan rather than part of it: a page of a scan is
		// bounded at a few megabytes and one file may be twenty-five, so
		// the bytes are asked for one file at a time, after the server
		// has decided it does not already hold them.
		var arguments BlobArguments
		if err := json.Unmarshal(rawArguments, &arguments); err != nil {
			return nil, fmt.Errorf("computer: the request is not readable: %w", err)
		}
		result, err = RunBlob(options, &arguments)
	case "session_start":
		var arguments SessionStartArguments
		if err := json.Unmarshal(rawArguments, &arguments); err != nil {
			return nil, fmt.Errorf("computer: the request is not readable: %w", err)
		}
		result, err = held.start(ctx, options, &arguments, output, ended)
	case "session_write":
		var arguments SessionWriteArguments
		if err := json.Unmarshal(rawArguments, &arguments); err != nil {
			return nil, fmt.Errorf("computer: the request is not readable: %w", err)
		}
		result, err = held.write(&arguments)
	case "session_signal":
		var arguments SessionSignalArguments
		if err := json.Unmarshal(rawArguments, &arguments); err != nil {
			return nil, fmt.Errorf("computer: the request is not readable: %w", err)
		}
		result, err = held.signal(&arguments)
	case "session_read":
		var arguments SessionReadArguments
		if err := json.Unmarshal(rawArguments, &arguments); err != nil {
			return nil, fmt.Errorf("computer: the request is not readable: %w", err)
		}
		result, err = held.readScreen(&arguments)
	case "session_resize":
		var arguments SessionResizeArguments
		if err := json.Unmarshal(rawArguments, &arguments); err != nil {
			return nil, fmt.Errorf("computer: the request is not readable: %w", err)
		}
		result, err = held.resizeTerminal(&arguments)
	case "session_close":
		var arguments SessionCloseArguments
		if err := json.Unmarshal(rawArguments, &arguments); err != nil {
			return nil, fmt.Errorf("computer: the request is not readable: %w", err)
		}
		result, err = held.close(&arguments)
	default:
		// Every herdr action goes to RunHerdr, which says which it does, so
		// a new one is not refused here for want of a second list.
		if !strings.HasPrefix(action, "herdr_") {
			return nil, fmt.Errorf("computer: %q is not something this program does", action)
		}
		var arguments HerdrArguments
		if len(rawArguments) > 0 {
			if err := json.Unmarshal(rawArguments, &arguments); err != nil {
				return nil, fmt.Errorf("computer: the request is not readable: %w", err)
			}
		}
		result, err = RunHerdr(ctx, options.Herdr, action, &arguments)
	}
	if err != nil {
		return nil, err
	}
	return json.Marshal(result)
}

// ShellArguments are a command to run.
type ShellArguments struct {
	Command     string            `json:"command"`
	Directory   string            `json:"directory,omitempty"`
	Timeout     int               `json:"timeout,omitempty"`
	Environment map[string]string `json:"environment,omitempty"`

	// IsBackground starts it and answers at once, leaving it running.
	// ShouldKeepOnTimeout leaves it running when the call's wait runs
	// out, rather than killing it. Both hand it to the background
	// commands, which a server that predates them never asks for.
	IsBackground        bool `json:"isBackground,omitempty"`
	ShouldKeepOnTimeout bool `json:"shouldKeepOnTimeout,omitempty"`

	// Origin is the server's own note of who started it, handed back
	// untouched when it ends so the server knows whom to tell.
	Origin json.RawMessage `json:"origin,omitempty"`
}

// ShellResult is what a command did.
type ShellResult struct {
	Stdout          string  `json:"stdout"`
	Stderr          string  `json:"stderr"`
	ExitCode        int     `json:"exitCode"`
	StdoutTruncated bool    `json:"stdoutTruncated,omitempty"`
	StderrTruncated bool    `json:"stderrTruncated,omitempty"`
	TimedOut        bool    `json:"timedOut,omitempty"`
	Seconds         float64 `json:"seconds"`

	// BackgroundID names the command when it is still running in the
	// background: started there, or moved there when the wait ran out.
	// The output is then what it had written so far.
	BackgroundID string `json:"backgroundId,omitempty"`

	// OutputID names the command when it ended and wrote more than an
	// answer carries: all of its output stays readable by this id, with an
	// offset, as a background command's is.
	OutputID string `json:"outputId,omitempty"`
}

// RunShell runs a command through the person's shell, in a directory of
// theirs, and reports what it printed: when it ends, or when the timeout
// comes -- killing it then, or leaving it in the background when the
// call asked for that and there is somewhere to leave it.
func RunShell(ctx context.Context, options *Options, background *BackgroundCommands, arguments *ShellArguments) (*ShellResult, error) {
	options = withDefaults(options)
	if strings.TrimSpace(arguments.Command) == "" {
		return nil, errors.New("computer: there is no command")
	}
	if (arguments.IsBackground || arguments.ShouldKeepOnTimeout) && background == nil {
		return nil, errors.New("computer: this program holds no background commands")
	}
	timeout := defaultTimeout
	if arguments.Timeout > 0 {
		timeout = min(time.Duration(arguments.Timeout)*time.Second, longestTimeout)
	}
	held, err := startCommand(options, arguments)
	if err != nil {
		return nil, err
	}
	if arguments.IsBackground {
		background.adopt(held)
		return shellResultOf(held, false, true), nil
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-held.done:
		return endedResult(held, background, false), nil
	case <-timer.C:
	case <-ctx.Done():
		// The connection went with the call: nobody is waiting for the
		// answer, and nobody asked for it to go on.
		held.stop()
		<-held.done
		held.discard()
		return nil, ctx.Err()
	}
	// Ended as the wait ran out: it did not time out, and it is not left
	// in the background to be told about a second time.
	if held.hasEnded() {
		return endedResult(held, background, false), nil
	}
	if arguments.ShouldKeepOnTimeout {
		background.adopt(held)
		return shellResultOf(held, false, true), nil
	}
	held.stop()
	<-held.done
	return endedResult(held, background, true), nil
}

// endedResult is the answer for a command that ended inside its call. When
// it wrote more than an answer carries, it is kept, ended, so that the rest
// can be read by its id; otherwise nothing of it is kept.
func endedResult(held *backgroundCommand, background *BackgroundCommands, isTimedOut bool) *ShellResult {
	result := shellResultOf(held, isTimedOut, false)
	if (result.StdoutTruncated || result.StderrTruncated) && background != nil {
		background.keepEnded(held)
		result.OutputID = held.id
		return result
	}
	held.discard()
	return result
}

// shellResultOf is the answer to a call: how it ended, or, once it is in
// the background, its name there and what it wrote so far. One adopted is
// answered by its name even when it has ended in the meantime: its ending
// is told as every background ending is, and an exit code here as well
// would tell it twice.
func shellResultOf(held *backgroundCommand, isTimedOut, isAdopted bool) *ShellResult {
	result := &ShellResult{Seconds: time.Since(held.startedAt).Seconds(), TimedOut: isTimedOut}
	result.Stdout, result.StdoutTruncated = held.stdout.text()
	result.Stderr, result.StderrTruncated = held.stderr.text()
	switch {
	case isAdopted:
		result.BackgroundID = held.id
	case isTimedOut:
		result.ExitCode = -1
	default:
		result.ExitCode = held.exitCode
	}
	return result
}

// FilesystemArguments are one thing to do with the files.
type FilesystemArguments struct {
	Action  string `json:"action"`
	Path    string `json:"path"`
	Content string `json:"content,omitempty"`

	// Base64 is the content of a file being put here, encoded, for the
	// bytes that are not text. The server sends it; nothing types it.
	Base64 string `json:"base64,omitempty"`

	Destination string `json:"destination,omitempty"`
	Pattern     string `json:"pattern,omitempty"`
	Find        string `json:"find,omitempty"`
	Replace     string `json:"replace,omitempty"`
	All         bool   `json:"all,omitempty"`
	Offset      int    `json:"offset,omitempty"`
	Limit       int    `json:"limit,omitempty"`
	Recursive   bool   `json:"recursive,omitempty"`
}

// Entry is one file or directory as listed.
type Entry struct {
	Name     string    `json:"name"`
	Path     string    `json:"path,omitempty"`
	Kind     string    `json:"kind"` // file, directory, link, other
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

// resolve is a path of the person's as an absolute one: ~ is their home,
// a relative path is from it, and an absolute path is where it says.
func resolve(home, path string) string {
	path = strings.TrimSpace(path)
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		path = filepath.Join(home, path[1:])
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(home, path)
	}
	return filepath.Clean(path)
}

// RunFilesystem does one thing with the files and reports it.
func RunFilesystem(options *Options, arguments *FilesystemArguments) (any, error) {
	options = withDefaults(options)
	if strings.TrimSpace(arguments.Path) == "" {
		return nil, errors.New("computer: a path is needed")
	}
	path := resolve(options.Home, arguments.Path)
	// The files `teanode passwords` keeps on this computer (the opened keys
	// and the known keys of the people it shares with) are not read, changed,
	// copied or moved through this tool: the agent runs as the person, and
	// the opened keys open every item whatever "Let the agent use this" says.
	// This stops the obvious route; a program the agent runs can still read
	// the file as the person (see docs/subsystems/passwords.md).
	switch arguments.Action {
	case "read", "fetch", "put", "write", "append", "edit", "copy", "move":
		if passwords.IsLocalFile(path) {
			return nil, fmt.Errorf("computer: %s", passwordsFileRefusalWords)
		}
		if arguments.Action == "copy" || arguments.Action == "move" {
			if passwords.IsLocalFile(resolve(options.Home, arguments.Destination)) {
				return nil, fmt.Errorf("computer: %s", passwordsFileRefusalWords)
			}
		}
	}
	var err error
	switch arguments.Action {
	case "read":
		return readFile(path, arguments.Offset, arguments.Limit)
	case "fetch":
		return fetchFile(path)
	case "put":
		return putFile(path, arguments.Base64)
	case "write":
		// The directories on the way are made: a file is written where
		// it is wanted, not where a directory happens to be.
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, []byte(arguments.Content), 0o644); err != nil {
			return nil, err
		}
		return map[string]any{"path": path, "bytes": len(arguments.Content)}, nil
	case "append":
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
		file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return nil, err
		}
		_, err = file.WriteString(arguments.Content)
		if closeError := file.Close(); err == nil {
			err = closeError
		}
		if err != nil {
			return nil, err
		}
		return map[string]any{"path": path, "appended": len(arguments.Content)}, nil
	case "edit":
		return edit(path, arguments.Find, arguments.Replace, arguments.All)
	case "copy":
		if strings.TrimSpace(arguments.Destination) == "" {
			return nil, errors.New("computer: copy needs a destination")
		}
		destination := resolve(options.Home, arguments.Destination)
		if err := copyFile(path, destination); err != nil {
			return nil, err
		}
		return map[string]any{"from": path, "to": destination}, nil
	case "list":
		return listDirectory(path, arguments.Offset, arguments.Limit)
	case "info":
		info, err := os.Lstat(path)
		if err != nil {
			return nil, err
		}
		return entryOf(path, info, true), nil
	case "mkdir":
		if arguments.Recursive {
			err = os.MkdirAll(path, 0o755)
		} else {
			err = os.Mkdir(path, 0o755)
		}
		if err != nil {
			return nil, err
		}
		return map[string]any{"path": path, "made": true}, nil
	case "delete":
		if arguments.Recursive {
			err = os.RemoveAll(path)
		} else {
			err = os.Remove(path)
		}
		if err != nil {
			return nil, err
		}
		return map[string]any{"path": path, "deleted": true}, nil
	case "move":
		if strings.TrimSpace(arguments.Destination) == "" {
			return nil, errors.New("computer: move needs a destination")
		}
		destination := resolve(options.Home, arguments.Destination)
		if err := os.Rename(path, destination); err != nil {
			return nil, err
		}
		return map[string]any{"from": path, "to": destination}, nil
	case "search":
		return search(path, arguments.Pattern, arguments.Offset, arguments.Limit)
	case "grep":
		return grep(path, arguments.Pattern, arguments.Offset, arguments.Limit)
	}
	return nil, fmt.Errorf("computer: %q is not something the filesystem does", arguments.Action)
}

// passwordsFileRefusalWords is the answer to a file of Passwords on this
// computer.
const passwordsFileRefusalWords = "that file belongs to Passwords on this computer and is not open to the agent"

// fetchFile is the file's bytes for the server to keep: a picture, a
// video, a document the agent hands to the person. Base64 across the
// socket, with the type the name or the bytes say.
func fetchFile(path string) (any, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("computer: %s is a directory; list it", path)
	}
	if info.Size() > fetchBytes {
		return nil, fmt.Errorf("computer: %s is %d bytes, more than %d; it is too large to hand over", path, info.Size(), fetchBytes)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	contentType := mime.TypeByExtension(strings.ToLower(filepath.Ext(path)))
	if contentType == "" {
		contentType = http.DetectContentType(content)
	}
	return map[string]any{"path": path, "name": filepath.Base(path), "bytes": len(content), "content_type": contentType, "base64": base64.StdEncoding.EncodeToString(content)}, nil
}

// putFile writes a file the server sent across, bytes and all.
//
// The other half of fetch. A file the person handed their agent -- a PDF, a
// spreadsheet, a photograph -- is on the server and useless there: what can
// open it is on their own machine. This puts it where the shell can reach
// it, and nothing about the bytes passes through the model.
func putFile(path, encoded string) (any, error) {
	content, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("computer: the content is not base64: %w", err)
	}
	if len(content) > fetchBytes {
		return nil, fmt.Errorf("computer: %d bytes is more than %d; it is too large to put here", len(content), fetchBytes)
	}
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return nil, fmt.Errorf("computer: %s is a directory", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		return nil, err
	}
	return map[string]any{"path": path, "name": filepath.Base(path), "bytes": len(content)}, nil
}

func readFile(path string, offset, limit int) (any, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("computer: %s is a directory; list it", path)
	}
	if info.Size() > readBytes {
		return nil, fmt.Errorf("computer: %s is %d bytes, more than is read at once; use the shell to read part of it", path, info.Size())
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if bytes.IndexByte(content, 0) >= 0 {
		return map[string]any{"path": path, "bytes": len(content), "binary": true}, nil
	}
	lines := strings.Split(string(content), "\n")
	total := len(lines)
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	if limit <= 0 {
		limit = readLines
	}
	end := min(offset+limit, total)
	return map[string]any{"path": path, "lines": total, "offset": offset, "content": strings.Join(lines[offset:end], "\n"), "more": end < total}, nil
}

func entryOf(path string, info fs.FileInfo, withPath bool) Entry {
	entry := Entry{Name: info.Name(), Kind: "file", Size: info.Size(), Modified: info.ModTime()}
	switch {
	case info.IsDir():
		entry.Kind = "directory"
	case info.Mode()&fs.ModeSymlink != 0:
		entry.Kind = "link"
	case !info.Mode().IsRegular():
		entry.Kind = "other"
	}
	if withPath {
		entry.Path = path
	}
	return entry
}

func listDirectory(path string, offset, limit int) (any, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = listEntries
	}
	sort.Slice(entries, func(left, right int) bool { return entries[left].Name() < entries[right].Name() })
	offset = min(max(offset, 0), len(entries))
	listed := make([]Entry, 0, min(len(entries)-offset, limit))
	next := offset
	for _, entry := range entries[offset:] {
		if len(listed) >= limit {
			break
		}
		next++
		info, err := entry.Info()
		if err != nil {
			continue
		}
		listed = append(listed, entryOf("", info, false))
	}
	return pagedFields(map[string]any{"path": path, "entries": listed, "total": len(entries)}, offset, next, len(entries)-next), nil
}

func search(root, pattern string, offset, limit int) (any, error) {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" {
		return nil, errors.New("computer: a pattern is needed")
	}
	if _, err := filepath.Match(pattern, ""); err != nil {
		return nil, fmt.Errorf("computer: the pattern is not one: %w", err)
	}
	if limit <= 0 {
		limit = searchEntries
	}
	offset = max(offset, 0)
	var found []Entry
	matchedCount := 0
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() && path != root && skipped(entry.Name()) {
			return filepath.SkipDir
		}
		if matched, _ := filepath.Match(pattern, entry.Name()); !matched {
			return nil
		}
		matchedCount++
		if matchedCount <= offset || len(found) >= limit {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			matchedCount--
			return nil
		}
		found = append(found, entryOf(path, info, true))
		return nil
	})
	if err != nil {
		return nil, err
	}
	return pagedFields(map[string]any{"root": root, "pattern": pattern, "entries": found}, offset, offset+len(found), matchedCount-offset-len(found)), nil
}

// Match is one line of a file that matched.
type Match struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Text string `json:"text"`

	// LineBytes is how long the line was, when Text is only the start of
	// it; zero when Text is the whole line.
	LineBytes int `json:"lineBytes,omitempty"`
}

// pagedFields adds to a page's fields how to read on: more, how many are
// left, and the offset that continues from here.
func pagedFields(fields map[string]any, offset, nextOffset, leftCount int) map[string]any {
	leftCount = max(leftCount, 0)
	fields["offset"] = offset
	fields["more"] = leftCount > 0
	fields["leftCount"] = leftCount
	if leftCount > 0 {
		fields["nextOffset"] = nextOffset
	}
	return fields
}

// skipped are the directories a walk leaves alone: what a tool made, not
// what the person wrote.
func skipped(name string) bool {
	return name == ".git" || name == "node_modules" || name == "vendor" || name == ".cache"
}

// grep finds the lines under a path — a file, or a directory walked —
// that match a regular expression, up to limit of them; binary files and
// very large ones are left out.
func grep(root, pattern string, offset, limit int) (any, error) {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" {
		return nil, errors.New("computer: a pattern is needed")
	}
	expression, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("computer: the pattern is not a regular expression: %w", err)
	}
	if limit <= 0 {
		limit = grepMatches
	}
	offset = max(offset, 0)
	var found []Match
	matchedCount := 0
	searched := 0
	scan := func(path string) error {
		// Passwords' own files are not searched (see RunFilesystem).
		if passwords.IsLocalFile(path) {
			return nil
		}
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() > readBytes {
			return nil
		}
		file, err := os.Open(path)
		if err != nil {
			return nil
		}
		defer func() { _ = file.Close() }()
		head := make([]byte, 512)
		read, _ := file.Read(head)
		if bytes.IndexByte(head[:read], 0) >= 0 {
			return nil
		}
		if _, err := file.Seek(0, 0); err != nil {
			return nil
		}
		searched++
		scanner := bufio.NewScanner(file)
		scanner.Buffer(make([]byte, 64<<10), 1<<20)
		for number := 1; scanner.Scan(); number++ {
			line := scanner.Text()
			if !expression.MatchString(line) {
				continue
			}
			matchedCount++
			if matchedCount <= offset || len(found) >= limit {
				continue
			}
			match := Match{Path: path, Line: number, Text: line}
			if len(line) > grepLineBytes {
				cut := grepLineBytes
				for cut > 0 && !utf8.RuneStart(line[cut]) {
					cut--
				}
				match.Text, match.LineBytes = line[:cut], len(line)
			}
			found = append(found, match)
		}
		return nil
	}
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			if path != root && skipped(entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		return scan(path)
	})
	if err != nil {
		return nil, err
	}
	return pagedFields(map[string]any{"root": root, "pattern": pattern, "matches": found, "files": searched}, offset, offset+len(found), matchedCount-offset-len(found)), nil
}

// edit replaces text in a file: the one place it occurs, or every place
// when all is asked. A find that occurs nowhere, or in more than one place
// when only one was asked for, changes nothing and says so, so that the
// wrong line is never the one changed.
func edit(path, find, replace string, all bool) (any, error) {
	if find == "" {
		return nil, errors.New("computer: edit needs find: the text to replace, exactly as it is in the file")
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	text := string(content)
	count := strings.Count(text, find)
	switch {
	case count == 0:
		return nil, fmt.Errorf("computer: %s does not contain the text to find; read it and copy the text exactly, spaces and all", path)
	case count > 1 && !all:
		return nil, fmt.Errorf("computer: %s contains the text to find %d times; include more of its surroundings so that it occurs once, or set all", path, count)
	}
	replaced := count
	if !all {
		replaced = 1
	}
	text = strings.Replace(text, find, replace, replaced)
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, []byte(text), info.Mode().Perm()); err != nil {
		return nil, err
	}
	return map[string]any{"path": path, "replaced": replaced}, nil
}

// copyFile copies one file, mode and all, making the directories on the
// way.
func copyFile(from, to string) error {
	info, err := os.Stat(from)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("computer: %s is a directory; copy the files in it, or use the shell", from)
	}
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	target, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := target.ReadFrom(source); err != nil {
		_ = target.Close()
		return err
	}
	return target.Close()
}
