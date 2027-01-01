// Package mcpserve answers the Model Context Protocol, the other way round
// from internal/mcp: that package calls out to servers somebody else runs,
// and this one lets somebody else's program -- a coding harness, an editor
// -- call in and use what this server can do.
//
// Only the tool half of the protocol is answered: tools/list and
// tools/call, after the initialize handshake. Not prompts, not resources,
// not sampling. That is the half a harness wants and the half this server
// has something to put in.
//
// A tool's text longer than ResultCharacters goes back a page at a time:
// the first page, a line saying how to read on, and result_more, which this
// package lists and answers itself, for the rest. See results.go.
//
// Nothing here knows about HTTP or about what a tool is, and the only thing
// it asks of the database is to hold the rest of a long result for
// result_more: it takes one decoded JSON-RPC message and gives back the
// message to send in reply, and asks a Tools for the catalog and for the
// work. A
// transport wraps it -- the HTTP one in internal/api/v1api/apimcp, the
// standard input and output one in the command line -- and both get the
// same protocol.
package mcpserve

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"

	"github.com/ziyan/teanode/internal/mcp"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// The JSON-RPC error codes this server answers with. They are the
// protocol's own, not ours, and a client reads them by number.
const (
	codeInvalidRequest    = -32600
	codeMethodNotFound    = -32601
	codeInvalidParameters = -32602
	codeInternal          = -32603
)

// Tools is what the server offers and how it runs one.
//
// Call returns what the tool said. An error from Call is the tool failing,
// which the protocol carries as a successful response holding isError --
// not as a JSON-RPC error, which means the call never happened. The
// difference matters to the model on the other end: a failed call is
// something it can read and try differently, and a broken transport is
// not.
type Tools interface {
	List(ctx context.Context) ([]mcp.Tool, error)
	Call(ctx context.Context, name string, arguments json.RawMessage) (Answer, error)
}

// ToolFunctions implements Tools for a resolver whose exported methods are API operations.
type ToolFunctions struct {
	ListTools func(context.Context) ([]mcp.Tool, error)
	CallTool  func(context.Context, string, json.RawMessage) (Answer, error)
}

func (self ToolFunctions) List(ctx context.Context) ([]mcp.Tool, error) {
	return self.ListTools(ctx)
}

func (self ToolFunctions) Call(ctx context.Context, name string, arguments json.RawMessage) (Answer, error) {
	return self.CallTool(ctx, name, arguments)
}

// Answer is what a tool said.
type Answer struct {
	Text string

	// IsUntrusted is text that came from outside. The server wraps it as
	// data, and wraps each page of it on its own when it is paged, so that
	// a page read on with result_more is marked as the first one was.
	IsUntrusted bool

	// Images are pictures the tool gave to look at, such as a screenshot.
	// They go beside the text as image parts; the text says what they are.
	Images []AnswerImage
}

// AnswerImage is one picture of an answer.
type AnswerImage struct {
	MediaType string
	Data      []byte
}

// Server answers one client's messages.
type Server struct {
	name    string
	version string
	tools   Tools

	// results holds the rest of a long result for result_more, under
	// holder, which is who the caller is.
	results *ResultStore
	holder  string

	// resultCharacters is how much of a tool's text one answer carries.
	resultCharacters int
}

// New builds a server that says it is called name, at version, offering
// what tools holds. It holds no long results until WithResults gives it a
// store: past one answer's budget it says the rest is too long to hold.
func New(name, version string, tools Tools) *Server {
	return &Server{
		name: name, version: version, tools: tools,
		resultCharacters: ResultCharacters,
	}
}

// WithResults holds long results in results, for holder: a transport that
// builds a server per request passes the same store to each, and the same
// holder for the same caller, so that result_more on the next request
// finds what this one held.
func (self *Server) WithResults(results *ResultStore, holder string) *Server {
	if results != nil {
		self.results = results
	}
	self.holder = holder
	return self
}

// Handle answers one message.
//
// A notification -- a message with no id -- gets no answer, and this
// returns nil for one. The transport must send nothing at all in that
// case rather than sending a response with a null id, which a strict
// client refuses.
func (self *Server) Handle(ctx context.Context, request *mcp.Request) *mcp.Response {
	if request == nil {
		return nil
	}
	if request.JSONRPC != "" && request.JSONRPC != "2.0" {
		return self.failure(request, codeInvalidRequest, "this server speaks JSON-RPC 2.0")
	}
	switch request.Method {
	case "initialize":
		return self.initialize(request)
	case "notifications/initialized", "notifications/cancelled":
		// Said to us, not asked of us.
		return nil
	case "ping":
		// The protocol's keep-alive: an empty result is the whole answer.
		return self.success(request, map[string]any{})
	case "tools/list":
		return self.list(ctx, request)
	case "tools/call":
		return self.call(ctx, request)
	}
	if request.ID == nil {
		// An unknown notification is not an error. A client that sends a
		// notification we have not heard of is a client speaking a later
		// version of the protocol, and the right answer is silence.
		return nil
	}
	return self.failure(request, codeMethodNotFound, fmt.Sprintf("this server has no method %q", request.Method))
}

// initialize is the handshake. The version asked for is answered with the
// version spoken rather than echoed: a client asking for a version this
// server does not speak is told what it will get, and decides.
func (self *Server) initialize(request *mcp.Request) *mcp.Response {
	return self.success(request, map[string]any{
		"protocolVersion": mcp.ProtocolVersion,
		"capabilities": map[string]any{
			// listChanged says the catalog can change under a client and
			// that it will be told. It can -- a person connecting another
			// server adds tools -- but nothing here sends the
			// notification yet, so it would be a promise this does not
			// keep.
			"tools": map[string]any{},
		},
		"serverInfo": map[string]any{"name": self.name, "version": self.version},
	})
}

func (self *Server) list(ctx context.Context, request *mcp.Request) *mcp.Response {
	catalog, err := self.tools.List(ctx)
	if err != nil {
		return self.failure(request, codeInternal, errorprefix.ForPerson(err))
	}
	if catalog == nil {
		catalog = []mcp.Tool{}
	}
	catalog = append(catalog, resultMoreTool())
	// No cursor: the whole catalog goes in one page. It is tens of tools,
	// not thousands, and a client that asked for a page it cannot get is
	// worse served by pagination than by the list.
	return self.success(request, map[string]any{"tools": catalog})
}

func (self *Server) call(ctx context.Context, request *mcp.Request) *mcp.Response {
	var parameters struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if len(request.Parameters) > 0 {
		if err := json.Unmarshal(request.Parameters, &parameters); err != nil {
			return self.failure(request, codeInvalidParameters, "the parameters of tools/call are not an object")
		}
	}
	if parameters.Name == "" {
		return self.failure(request, codeInvalidParameters, "tools/call needs the name of a tool")
	}
	if len(parameters.Arguments) == 0 {
		parameters.Arguments = json.RawMessage(`{}`)
	}
	// A failed tool is an answer, not a broken call, and so is a page of a
	// failure read on with result_more; both carry isError.
	var text string
	var isError bool
	var images []AnswerImage
	if parameters.Name == resultMoreName {
		// Already a page, and holding it again would only hand out a
		// second id for the same text.
		text, isError = self.resultMore(ctx, parameters.Arguments)
	} else if answer, err := self.tools.Call(ctx, parameters.Name, parameters.Arguments); err != nil {
		text, isError = self.paged(ctx, Answer{Text: errorprefix.ForPerson(err)}, true), true
	} else {
		text, images = self.paged(ctx, answer, false), answer.Images
	}
	content := []mcp.Content{{Type: "text", Text: text}}
	for _, image := range images {
		content = append(content, mcp.Content{Type: "image", MIMEType: image.MediaType, Data: base64.StdEncoding.EncodeToString(image.Data)})
	}
	return self.success(request, &mcp.CallResult{
		Content: content,
		IsError: isError,
	})
}

func (self *Server) success(request *mcp.Request, result any) *mcp.Response {
	if request.ID == nil {
		return nil
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		return self.failure(request, codeInternal, errorprefix.ForPerson(err))
	}
	return &mcp.Response{JSONRPC: "2.0", ID: request.ID, Result: encoded}
}

func (self *Server) failure(request *mcp.Request, code int, message string) *mcp.Response {
	if request.ID == nil {
		return nil
	}
	return &mcp.Response{
		JSONRPC: "2.0", ID: request.ID,
		Error: &mcp.Error{Code: code, Message: message},
	}
}
