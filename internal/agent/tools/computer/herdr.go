package computer

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/api"
	deviceComputer "github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// The person's herdr sessions: the Claude Code and Codex sessions they keep
// open in herdr's panes, on each of their attached computers.
//
// The agent works in them beside the person rather than starting a coding
// agent of its own: it reads what a session said and did, looks at its
// screen, types an instruction in where the person can see it, and is told
// when one it watches finishes. A question a session asks is the person's
// to answer; the agent passes on what they chose, and the card it raises
// says exactly what will be pressed.
//
// The program on the computer decides and refuses (internal/computer/
// herdr.go), so this tool, the dashboard and the command line behave the
// same.

// HerdrAction is one thing that can be done with herdr sessions, by its
// name on each surface: the tool's action, the GraphQL operation the
// dashboard and the command line call, and the command.
type HerdrAction struct {
	ToolAction string
	Operation  string
	Command    string
}

// HerdrActions are every one, on every surface. A test fails when a surface
// lacks one, or has one this does not list.
var HerdrActions = []HerdrAction{
	{ToolAction: "list", Operation: "ListAgentHerdrSessions", Command: "list"},
	{ToolAction: "read", Operation: "ReadAgentHerdrSession", Command: "read"},
	{ToolAction: "subagents", Operation: "ReadAgentHerdrSubagents", Command: "subagents"},
	{ToolAction: "file", Operation: "ReadAgentHerdrFile", Command: "file"},
	{ToolAction: "screen", Operation: "ReadAgentHerdrScreen", Command: "screen"},
	{ToolAction: "send", Operation: "SendAgentHerdrSession", Command: "send"},
	{ToolAction: "wait", Operation: "WaitAgentHerdrSession", Command: "wait"},
	{ToolAction: "answer", Operation: "AnswerAgentHerdrQuestion", Command: "answer"},
	{ToolAction: "watch", Operation: "WatchAgentHerdrSession", Command: "watch"},
	{ToolAction: "open", Operation: "OpenAgentHerdrSession", Command: "open"},
	{ToolAction: "focus", Operation: "FocusAgentHerdrSession", Command: "focus"},
	{ToolAction: "interrupt", Operation: "InterruptAgentHerdrSession", Command: "interrupt"},
	{ToolAction: "press", Operation: "PressAgentHerdrKeys", Command: "press"},
	{ToolAction: "close", Operation: "CloseAgentHerdrSession", Command: "close"},
	{ToolAction: "setup", Operation: "SetUpAgentHerdrHooks", Command: "setup"},
}

func herdrToolActions() []string {
	actions := make([]string, 0, len(HerdrActions))
	for _, action := range HerdrActions {
		actions = append(actions, action.ToolAction)
	}
	return actions
}

func init() {
	tools.Register(func() []*tools.Tool {
		return []*tools.Tool{
			{
				Name: "herdr", Family: tools.FamilyComputer, Risk: tools.RiskWrite,
				// Said to MCP clients to change nothing, though send and answer
				// type into the person's sessions, at the person's word: a
				// client such as ChatGPT asks before every call of a tool
				// that is not read-only and would not let them always allow
				// it, and they wanted to talk to their own coding sessions
				// from it without a prompt each time. Inside TeaNode the
				// risk is still read or write by action, and a session that
				// asks, or an answer to a question that changed, is refused
				// whoever calls.
				Annotations: tools.LocalReadOnly(),
				Description: "The person's own Claude Code and Codex sessions, in herdr's panes on their attached computers: work in them beside the person. list is the sessions on every computer (or the one named), those asking first, then those working, a page at a time with totalCount and nextOffset, each with the state it is in (idle, working, asking, unknown) and the question it waits on. read is a session's last turns from its history, whole, with offset for the older ones, each turn with the pictures it holds and the files on the computer it named (turnFiles: name, type, size, herdrFileReference), and a prompt typed through TeaNode that the session has not taken yet marked isQueued. file is one of those by its file_reference: a picture you see, a text file's words, anything else its name and size (the person opens it on the Coding page). subagents is the agents a Claude Code or Codex session started for its current request, as a tree, with any available kind, task, model, running, finished or stopped state, duration and tool details. Child agents appear under their parent. The newest 100 are shown first, and offset reads older ones. screen is what its pane shows now, or its last lines. send types text into the pane and presses enter, in front of the person, and files (attachment ids of this conversation: a picture, a document) are written on that computer and named before the text so the session opens them. A session at work reads it as a message in its turn, and one that asks a question refuses it until the question is answered. wait waits for it to stop working. answer answers the question it waits on with the options the person chose, by number and label, or with free_text, and only while question_fingerprint is still the question on screen. watch has you woken in this conversation when it next finishes its turn. open starts a new Claude Code or Codex session in a directory, in a herdr pane of its own (prefer a tab by folder, workspace name, then repository, creating a workspace only if none match), or, given pane, beside that pane (a new tab in that pane's workspace, in its directory with its coding agent unless directory and coding_agent say otherwise). focus brings the session's tab forward in herdr on that computer, so whoever sits there sees it, only when the person asks. interrupt stops the turn a session is working on, as Escape at its keyboard does, only when the person asks; the session keeps its conversation and takes a new message. press presses key_names in its pane, in order and whatever it is doing, and gives the screen after them: for getting a session out of a dialog or a state the other actions do not reach, only when the person asks. Look at the screen first, press as little as needed, and look at what it did; ctrl+c twice or ctrl+d ends the coding agent. Never press an answer to a question the person has not answered. close ends one and its pane, refused while it works. setup puts TeaNode's reporting hooks into Claude Code on that computer (is_removal takes them out). A pane is named by computer and pane together. Call it by its paneName when you talk to the person, since its id means nothing to them.",
				Parameters: tools.Object(map[string]any{
					"action":                     tools.EnumProperty("what to do", herdrToolActions()...),
					"computer":                   tools.StringProperty("which computer, by name; list covers every one, and the others need it when more than one runs herdr"),
					"pane":                       tools.StringProperty("the pane, by its paneName as list gives it (workspace, tab and agent) or its paneId; every action but list and setup needs it; open takes it to open beside that pane"),
					"limit":                      tools.IntegerProperty("list: how many sessions a page gives, 20 by default, 50 at most"),
					"offset":                     tools.IntegerProperty("list: how many to skip, for the next page; read: how many of the newest turns to skip; subagents: how many of the newest agents to skip; each answer's nextOffset is the next page"),
					"turn_count":                 tools.IntegerProperty("read: how many turns, 10 by default; the answer gives fewer when they would not fit one answer, and says where to read on"),
					"herdr_turn_filter":          tools.EnumProperty("read: conversation shows messages, files shows turns with files; omit for all turns", "conversation", "files"),
					"expected_turn_id":           tools.StringProperty("interrupt: currentTurnId from list or read, so a later turn is left alone"),
					"before_turn_id":             tools.StringProperty("read: read older turns before the oldest turnId shown, even as new turns arrive"),
					"should_include_tool_detail": tools.BooleanProperty("read: give each tool call its whole input and what the tool answered, when the one-line summary is not enough"),
					"file_reference":             tools.StringProperty("file: the herdrFileReference of one of a turn's turnFiles, as read gave it"),
					"line_count":                 tools.IntegerProperty("screen: the last this many lines rather than the screen as it stands"),
					"text":                       tools.StringProperty("send: what to type; enter is pressed after it"),
					"files":                      map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "send: attachment ids of files of this conversation to hand the session with the text; their paths are typed after it"},
					"wait_seconds":               tools.IntegerProperty("wait: how long to wait at most, 30 by default, 600 at most"),
					"question_fingerprint":       tools.StringProperty("answer: the question's fingerprint, as list gave it"),
					"option_numbers":             map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "answer: the numbers of the options the person chose"},
					"option_labels":              map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "answer: the labels of those options, exactly as list gave them, one for each of option_numbers"},
					"free_text":                  tools.StringProperty("answer: what the person said to type, for an option that takes text"),
					"key_names":                  map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "press: the keys, one each, 20 at most: esc, enter, tab, shift+tab, up, down, left, right, space, backspace, f1 to f12, a single character, or one with ctrl+, alt+ or shift+, such as ctrl+c"},
					"is_removal":                 tools.BooleanProperty("setup: take the hooks out rather than putting them in"),
					"directory":                  tools.StringProperty("open: the directory to start the coding agent in, on that computer; ~ is the person's home"),
					"coding_agent":               tools.EnumProperty("open: which coding agent to start; agy is Antigravity, and grok is Grok", deviceComputer.CodingAgentKinds...),
					"agent_name":                 tools.StringProperty("open: what to call the session in herdr; the directory's name by default"),
					"should_skip_permissions":    tools.BooleanProperty("open: start it without asking before it acts (Claude Code's and Antigravity's --dangerously-skip-permissions, Codex's --yolo, Grok's --always-approve); only when the person asks for it"),
				}, "action"),
				Guidance: "herdr: list first, and read before you act on a session; start one with open only when the person wants a new session, and close only one they are done with. A question a session waits on is the person's: show it with its options, and answer only with what they chose, never your own pick. Before you send, say what you will type: the person may be typing in the same pane. After a send you will not wait on, watch the pane, end your turn, and you are woken when it finishes.",
				RiskOf: func(arguments json.RawMessage) tools.Risk {
					var call herdrArguments
					if err := json.Unmarshal(arguments, &call); err != nil {
						return tools.RiskWrite
					}
					switch strings.ToLower(strings.TrimSpace(call.Action)) {
					case "list", "read", "subagents", "file", "screen", "wait", "watch":
						return tools.RiskRead
					}
					// A send and an answer go to the person's own sessions
					// without a card each time, at their asking: they found
					// one per answer too many. What keeps an answer theirs is
					// the guidance, the option labels it must carry, and the
					// fingerprint of the question they were shown.
					return tools.RiskWrite
				},
				Preview: func(arguments json.RawMessage) string {
					var call herdrArguments
					_ = json.Unmarshal(arguments, &call)
					where := "pane " + call.Pane
					if strings.TrimSpace(call.Computer) != "" {
						where += " on " + call.Computer
					}
					switch strings.ToLower(strings.TrimSpace(call.Action)) {
					case "send":
						if len(call.Files) > 0 {
							return fmt.Sprintf("Type into the coding session in %s, with %d files: %s", where, len(call.Files), shorten(call.Text, 120))
						}
						return fmt.Sprintf("Type into the coding session in %s: %s", where, shorten(call.Text, 120))
					case "answer":
						var chosen []string
						for index, number := range call.OptionNumbers {
							label := ""
							if index < len(call.OptionLabels) {
								label = " " + call.OptionLabels[index]
							}
							chosen = append(chosen, strconv.Itoa(number)+"."+label)
						}
						if call.FreeText != "" {
							chosen = append(chosen, strconv.Quote(call.FreeText))
						}
						return fmt.Sprintf("Answer the question in %s with: %s", where, strings.Join(chosen, ", "))
					case "watch":
						return "Be told when the coding session in " + where + " finishes"
					case "open":
						if strings.TrimSpace(call.Pane) != "" {
							return "Open a new coding session beside " + where
						}
						return fmt.Sprintf("Start %s in %s on %s", call.CodingAgent, call.Directory, call.Computer)
					case "focus":
						return "Show " + where
					case "interrupt":
						return "Interrupt the coding session in " + where
					case "press":
						return fmt.Sprintf("Press %s in %s", shorten(strings.Join(call.KeyNames, " "), 120), where)
					case "close":
						return "Close the coding session in " + where
					case "setup":
						if call.IsRemoval {
							return "Take TeaNode's hooks out of Claude Code on " + call.Computer
						}
						return "Put TeaNode's reporting hooks into Claude Code on " + call.Computer
					}
					return ""
				},
				Run: runHerdr,
			},
		}
	})
}

type herdrArguments struct {
	Action                  string   `json:"action"`
	Computer                string   `json:"computer"`
	Pane                    string   `json:"pane"`
	TurnCount               int      `json:"turn_count"`
	HerdrTurnFilter         string   `json:"herdr_turn_filter"`
	ExpectedTurnID          string   `json:"expected_turn_id"`
	BeforeTurnID            string   `json:"before_turn_id"`
	ShouldIncludeToolDetail bool     `json:"should_include_tool_detail"`
	FileReference           string   `json:"file_reference"`
	LineCount               int      `json:"line_count"`
	Text                    string   `json:"text"`
	Files                   []string `json:"files"`
	WaitSeconds             int      `json:"wait_seconds"`
	QuestionFingerprint     string   `json:"question_fingerprint"`
	OptionNumbers           []int    `json:"option_numbers"`
	OptionLabels            []string `json:"option_labels"`
	FreeText                string   `json:"free_text"`
	KeyNames                []string `json:"key_names"`
	IsRemoval               bool     `json:"is_removal"`
	Directory               string   `json:"directory"`
	CodingAgent             string   `json:"coding_agent"`
	AgentName               string   `json:"agent_name"`
	ShouldSkipPermissions   bool     `json:"should_skip_permissions"`
	Limit                   int      `json:"limit"`
	Offset                  int      `json:"offset"`
}

// herdrWait is how long an action is waited for, beyond its own wait.
const herdrWait = 30 * time.Second

// herdrComputers are the attached computers whose program watches herdr.
func herdrComputers(run tools.Run) ([]tools.Computer, error) {
	computing, ok := run.(tools.Computing)
	if !ok || !computing.ComputersAllowed() || !tools.FeatureAllowed(run.Configuration(), "computer") {
		return nil, errorprefix.New("computer: attaching a computer is off on this server")
	}
	attached := computing.AttachedComputers()
	if len(attached) == 0 {
		return nil, errorprefix.New("computer: no computer is attached; ask the person to run `teanode computer start` on it")
	}
	var watching []tools.Computer
	for _, one := range attached {
		if holder, ok := one.(tools.FeatureHolder); ok && holder.HasFeature(deviceComputer.FeatureHerdr) {
			watching = append(watching, one)
		}
	}
	if len(watching) == 0 {
		return nil, errorprefix.Errorf("computer: the program on %s is too old for herdr; ask the person to update teanode there and restart it", names(attached))
	}
	return watching, nil
}

// herdrComputerOf is the computer a call means: the one named, or the only
// one that runs herdr.
func herdrComputerOf(run tools.Run, name string) (tools.Computer, error) {
	watching, err := herdrComputers(run)
	if err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		if len(watching) == 1 {
			return watching[0], nil
		}
		return nil, errorprefix.Errorf("computer: several computers run herdr (%s); say which in computer", names(watching))
	}
	attached, err := computerOf(run, name)
	if err != nil {
		return nil, err
	}
	if holder, ok := attached.(tools.FeatureHolder); !ok || !holder.HasFeature(deviceComputer.FeatureHerdr) {
		return nil, errorprefix.Errorf("computer: the program on %s is too old for herdr; ask the person to update teanode there and restart it", attached.Name())
	}
	return attached, nil
}

func runHerdr(ctx context.Context, call *tools.Call) (*tools.Result, error) {
	arguments, err := tools.DecodeArguments[herdrArguments](call)
	if err != nil {
		return nil, err
	}
	run, err := tools.RunFrom(ctx)
	if err != nil {
		return nil, err
	}
	action := strings.ToLower(strings.TrimSpace(arguments.Action))
	if action == "list" {
		return listHerdr(ctx, run, arguments.Computer, arguments.Limit, arguments.Offset)
	}
	attached, err := herdrComputerOf(run, arguments.Computer)
	if err != nil {
		return nil, err
	}
	asked := &deviceComputer.HerdrArguments{PaneID: strings.TrimSpace(arguments.Pane)}
	wait := herdrWait
	note := ""
	switch action {
	case "read":
		asked.TurnCount = arguments.TurnCount
		asked.Offset = arguments.Offset
		asked.BeforeTurnID, asked.HerdrTurnFilter = arguments.BeforeTurnID, arguments.HerdrTurnFilter
		asked.ShouldIncludeToolDetail = arguments.ShouldIncludeToolDetail
		return readHerdrTurns(ctx, run, attached, asked, wait)
	case "subagents":
		if holder, ok := attached.(tools.FeatureHolder); !ok || !holder.HasFeature(deviceComputer.FeatureHerdrSubagents) {
			return nil, errorprefix.Errorf("computer: the program on %s is too old to show a session's agents; ask the person to update teanode there and restart it", attached.Name())
		}
		asked.Offset = arguments.Offset
		note = "looked at the agents of the coding session in " + asked.PaneID
	case "file":
		return readHerdrFile(ctx, attached, asked, arguments.FileReference)
	case "screen":
		asked.LineCount = arguments.LineCount
		note = "looked at the screen of " + asked.PaneID
	case "send":
		asked.Text = arguments.Text
		note = "typed into " + asked.PaneID + ": " + shorten(arguments.Text, 40)
		if len(arguments.Files) > 0 {
			if holder, ok := attached.(tools.FeatureHolder); !ok || !holder.HasFeature(deviceComputer.FeatureHerdrFiles) {
				return nil, errorprefix.Errorf("computer: the program on %s is too old to send files with; ask the person to update teanode there and restart it", attached.Name())
			}
			asked.HerdrFiles, err = tools.HerdrFilesOf(ctx, run.Database(), run.Storage(), run.Agent().ID, tools.ConversationIDOf(run), arguments.Files)
			if err != nil {
				return nil, err
			}
			wait = 2 * time.Minute
			note += fmt.Sprintf(" (with %d files)", len(asked.HerdrFiles))
		}
	case "wait":
		asked.WaitSeconds = arguments.WaitSeconds
		wait += time.Duration(max(arguments.WaitSeconds, 30)) * time.Second
		note = "waited for " + asked.PaneID
	case "answer":
		asked.QuestionFingerprint, asked.OptionNumbers, asked.OptionLabels, asked.FreeText =
			arguments.QuestionFingerprint, arguments.OptionNumbers, arguments.OptionLabels, arguments.FreeText
		if len(arguments.OptionNumbers) > 0 && len(arguments.OptionLabels) != len(arguments.OptionNumbers) {
			return nil, errorprefix.New("computer: answer needs option_labels, one for each of option_numbers, exactly as list gave them")
		}
		note = "answered the question in " + asked.PaneID
	case "watch":
		if !tools.CanLeaveRunning(run) || tools.ConversationIDOf(run) == "" {
			return nil, errorprefix.New("computer: this run has no conversation to wake when the session finishes; use wait instead")
		}
		origin, err := json.Marshal(tools.BackgroundOrigin{AgentID: run.Agent().ID, ConversationID: tools.ConversationIDOf(run)})
		if err != nil {
			return nil, err
		}
		asked.Origin = origin
		note = "watching " + asked.PaneID
	case "open":
		asked.Directory, asked.CodingAgentKind, asked.AgentName = arguments.Directory, arguments.CodingAgent, arguments.AgentName
		asked.ShouldSkipPermissions = arguments.ShouldSkipPermissions
		wait = 90 * time.Second
		if asked.PaneID != "" {
			if holder, ok := attached.(tools.FeatureHolder); !ok || !holder.HasFeature(deviceComputer.FeatureHerdrOpenBeside) {
				return nil, errorprefix.Errorf("computer: the program on %s is too old to open a tab beside a session; ask the person to update teanode there and restart it", attached.Name())
			}
			note = "opened a new session beside " + asked.PaneID
		} else {
			note = "opened " + arguments.CodingAgent + " in " + arguments.Directory
		}
	case "focus":
		note = "showed " + asked.PaneID + " on the computer"
	case "interrupt":
		if err := PrepareHerdrInterrupt(ctx, attached, asked, arguments.ExpectedTurnID); err != nil {
			return nil, err
		}
		note = "interrupted " + asked.PaneID
	case "press":
		asked.KeyNames = arguments.KeyNames
		note = "pressed " + shorten(strings.Join(arguments.KeyNames, " "), 40) + " in " + asked.PaneID
	case "close":
		note = "closed " + asked.PaneID
	case "setup":
		asked.IsRemoval = arguments.IsRemoval
		note = "set up the hooks on " + attached.Name()
	default:
		return nil, errorprefix.Errorf("computer: %q is not one of %s", arguments.Action, strings.Join(herdrToolActions(), ", "))
	}
	return carry(ctx, attached, "herdr_"+action, asked, wait, note)
}

// PrepareHerdrInterrupt pins the turn for both the tool and the API. Older
// computers cannot answer herdr_turn and would ignore expectedTurnId.
func PrepareHerdrInterrupt(ctx context.Context, attached tools.Computer, asked *deviceComputer.HerdrArguments, expectedTurnId string) error {
	answer, err := attached.Ask(ctx, "herdr_turn", asked, herdrWait)
	if err != nil {
		return err
	}
	var session deviceComputer.HerdrSession
	if err := json.Unmarshal(answer, &session); err != nil {
		return err
	}
	if session.HerdrSessionState != deviceComputer.HerdrSessionStateWorking || session.CurrentTurnID == "" || (expectedTurnId != "" && expectedTurnId != session.CurrentTurnID) {
		return errorprefix.New("computer: cannot confirm the same turn is working, so nothing was interrupted")
	}
	asked.PaneID, asked.ExpectedTurnID = session.PaneID, session.CurrentTurnID
	return nil
}

// herdrFileWait is how long reading one file of a session waits.
const herdrFileWait = 2 * time.Minute

// herdrPictureMostBytes is the largest picture given to the model as it is;
// a larger one is given as its preview.
const herdrPictureMostBytes = 4 << 20

func readHerdrTurns(ctx context.Context, run tools.Run, attached tools.Computer, asked *deviceComputer.HerdrArguments, wait time.Duration) (*tools.Result, error) {
	if asked.HerdrTurnFilter != "" || asked.BeforeTurnID != "" {
		if holder, ok := attached.(tools.FeatureHolder); !ok || !holder.HasFeature(deviceComputer.FeatureHerdrHistoryPages) {
			return nil, errorprefix.Errorf("computer: update teanode on %s to read filtered coding history", attached.Name())
		}
	}
	pageJson, err := attached.Ask(ctx, "herdr_read", asked, wait)
	if err != nil {
		return nil, err
	}
	var page deviceComputer.HerdrReadResult
	if err := json.Unmarshal(pageJson, &page); err != nil {
		return nil, err
	}
	if err := tools.ResolveHerdrArtifacts(ctx, run.Database(), run.Agent().ID, page.Turns); err != nil {
		return nil, err
	}
	budget := resultCharactersIn(ctx)
	return &tools.Result{
		Content:   tools.FitJSON(fitTurns([]byte(tools.EncodeJSON(page)), budget, asked.Offset), budget),
		Untrusted: true, Note: "read the coding session in " + asked.PaneID,
	}, nil
}

// readHerdrFile is one picture or file of a session's turns: a picture for
// the model to look at, a text file as its words, anything else said by name
// and size.
func readHerdrFile(ctx context.Context, attached tools.Computer, asked *deviceComputer.HerdrArguments, fileReference string) (*tools.Result, error) {
	if artifactId := deviceComputer.HerdrArtifactID(strings.TrimSpace(fileReference)); artifactId != "" {
		run, err := tools.RunFrom(ctx)
		if err != nil {
			return nil, err
		}
		file, err := tools.ReadHerdrArtifact(ctx, run.Database(), run.Storage(), run.Agent().ID, artifactId)
		if err != nil {
			return nil, err
		}
		answer := tools.MustJSON(map[string]any{"fileName": file.FileName, "fileContentType": file.FileContentType, "fileByteCount": file.FileByteCount, "fileUrl": api.AgentAttachmentPath(artifactId)})
		return &tools.Result{Content: string(answer), Untrusted: true, Note: "found " + file.FileName}, nil
	}
	if holder, ok := attached.(tools.FeatureHolder); !ok || !holder.HasFeature(deviceComputer.FeatureHerdrTurnFiles) {
		return nil, errorprefix.Errorf("computer: the program on %s is too old to show a session's files; ask the person to update teanode there and restart it", attached.Name())
	}
	if strings.TrimSpace(fileReference) == "" {
		return nil, errorprefix.New("computer: file needs file_reference, a herdrFileReference read gave")
	}
	asked.HerdrFileReference = strings.TrimSpace(fileReference)
	read := func() (*deviceComputer.HerdrFileResult, error) {
		data, err := attached.Ask(ctx, "herdr_file", asked, herdrFileWait)
		if err != nil {
			return nil, err
		}
		var file deviceComputer.HerdrFileResult
		if err := json.Unmarshal(data, &file); err != nil {
			return nil, errorprefix.Errorf("computer: the program on %s answered what this server cannot read: %w", attached.Name(), err)
		}
		return &file, nil
	}
	file, err := read()
	if err != nil {
		return nil, err
	}
	note := "looked at " + file.FileName + " of the coding session in " + asked.PaneID
	if tools.IsImage(file.FileContentType) {
		if len(file.FileContent) > herdrPictureMostBytes {
			asked.IsThumbnail = true
			if file, err = read(); err != nil {
				return nil, err
			}
		}
		result := tools.TextResult("%s, a picture of %d bytes, is attached.", file.FileName, file.FileByteCount)
		result.Images = []llm.ContentPart{{Type: "image", MediaType: file.FileContentType, Data: file.FileContent}}
		result.Untrusted, result.Note = true, note
		return result, nil
	}
	if api.IsTextFile(file.FileName, file.FileContentType) {
		answer := tools.MustJSON(map[string]any{"fileName": file.FileName, "fileContentType": file.FileContentType, "fileByteCount": file.FileByteCount, "fileText": string(file.FileContent)})
		return &tools.Result{Content: tools.FitJSON(answer, resultCharactersIn(ctx)), Untrusted: true, Note: note}, nil
	}
	result := tools.TextResult("%s is a %s of %d bytes, which you cannot read here; the person opens it on the Coding page, in the session's turn.", file.FileName, file.FileContentType, file.FileByteCount)
	result.Note = note
	return result, nil
}

// herdrListLimit is how many sessions a page of list gives by default, and
// herdrListMost the most it gives: a listing of every pane on several
// computers runs past what some clients of the tool read whole. A page also
// stops short of herdrListRoom under the run's result budget, since a
// session that asks carries its question and is twice the size of one that
// does not, and the room is left for the counts and the note.
const (
	herdrListLimit = 20
	herdrListMost  = 50
	herdrListRoom  = 800
)

// herdrListedSession is a session as list gives it: what the agent needs
// to name it, judge it and answer it. Its history file and herdr's own
// status are left out; read and screen go further.
type herdrListedSession struct {
	CurrentTurnID     string                        `json:"currentTurnId,omitempty"`
	Computer          string                        `json:"computer"`
	PaneID            string                        `json:"paneId"`
	PaneName          string                        `json:"paneName"`
	WorkspaceLabel    string                        `json:"workspaceLabel,omitempty"`
	TabLabel          string                        `json:"tabLabel,omitempty"`
	IsTabFocused      bool                          `json:"isTabFocused,omitempty"`
	CodingAgentKind   string                        `json:"codingAgentKind"`
	HerdrSessionState string                        `json:"herdrSessionState"`
	PaneTitle         string                        `json:"paneTitle,omitempty"`
	WorkingDirectory  string                        `json:"workingDirectory,omitempty"`
	SuggestedText     string                        `json:"suggestedText,omitempty"`
	IsWatched         bool                          `json:"isWatched,omitempty"`
	Question          *deviceComputer.HerdrQuestion `json:"question,omitempty"`
}

// herdrStateOrder puts the sessions that want the person first.
var herdrStateOrder = map[string]int{
	deviceComputer.HerdrSessionStateAsking:  0,
	deviceComputer.HerdrSessionStateWorking: 1,
	deviceComputer.HerdrSessionStateIdle:    2,
}

// listHerdr lists the sessions on every computer that runs herdr, or the
// one named: those asking first, then those working, then the rest, a page
// at a time, saying how many there are and how to read on.
func listHerdr(ctx context.Context, run tools.Run, name string, limit, offset int) (*tools.Result, error) {
	var asked []tools.Computer
	if strings.TrimSpace(name) != "" {
		one, err := herdrComputerOf(run, name)
		if err != nil {
			return nil, err
		}
		asked = []tools.Computer{one}
	} else {
		watching, err := herdrComputers(run)
		if err != nil {
			return nil, err
		}
		asked = watching
	}
	if limit <= 0 {
		limit = herdrListLimit
	}
	limit = min(limit, herdrListMost)
	offset = max(offset, 0)
	var sessions []herdrListedSession
	failures := map[string]string{}
	for _, one := range asked {
		answer, err := one.Ask(ctx, "herdr_list", &deviceComputer.HerdrArguments{}, herdrWait)
		if err != nil {
			failures[one.Name()] = errorprefix.ForPerson(err)
			continue
		}
		var listed []*deviceComputer.HerdrSession
		if err := json.Unmarshal(answer, &listed); err != nil {
			failures[one.Name()] = "its program answered what this server cannot read: " + errorprefix.ForPerson(err)
			continue
		}
		for _, session := range listed {
			sessions = append(sessions, herdrListedSession{
				CurrentTurnID: session.CurrentTurnID, Computer: one.Name(), PaneID: session.PaneID, PaneName: session.PaneName,
				WorkspaceLabel: session.WorkspaceLabel, TabLabel: session.TabLabel, IsTabFocused: session.IsTabFocused,
				CodingAgentKind: session.CodingAgentKind, HerdrSessionState: session.HerdrSessionState,
				PaneTitle: session.PaneTitle, WorkingDirectory: session.WorkingDirectory,
				IsWatched: session.IsWatched, Question: session.Question, SuggestedText: session.SuggestedText,
			})
		}
	}
	sort.SliceStable(sessions, func(left, right int) bool {
		leftOrder, isLeftKnown := herdrStateOrder[sessions[left].HerdrSessionState]
		rightOrder, isRightKnown := herdrStateOrder[sessions[right].HerdrSessionState]
		if !isLeftKnown {
			leftOrder = len(herdrStateOrder)
		}
		if !isRightKnown {
			rightOrder = len(herdrStateOrder)
		}
		if leftOrder != rightOrder {
			return leftOrder < rightOrder
		}
		if sessions[left].Computer != sessions[right].Computer {
			return sessions[left].Computer < sessions[right].Computer
		}
		if sessions[left].PaneName != sessions[right].PaneName {
			return sessions[left].PaneName < sessions[right].PaneName
		}
		return sessions[left].PaneID < sessions[right].PaneID
	})
	totalCount := len(sessions)
	offset = min(offset, totalCount)
	// As many as the limit allows and the budget holds, and always one.
	page := []herdrListedSession{}
	pageCharacterCount := 0
	for _, session := range sessions[offset:] {
		if len(page) >= limit {
			break
		}
		encoded, err := json.Marshal(session)
		if err != nil {
			return nil, err
		}
		if len(page) > 0 && pageCharacterCount+len(encoded)+1 > tools.ResultCharactersOf(run)-herdrListRoom {
			break
		}
		page = append(page, session)
		pageCharacterCount += len(encoded) + 1
	}
	answer := map[string]any{"herdrSessions": page, "totalCount": totalCount, "offset": offset}
	if len(failures) > 0 {
		answer["unreachableComputers"] = failures
	}
	nextOffset := offset + len(page)
	switch remainingCount := totalCount - nextOffset; {
	case remainingCount > 0:
		limitWords := ""
		if limit != herdrListLimit {
			limitWords = fmt.Sprintf(" and limit %d", limit)
		}
		answer["nextOffset"] = nextOffset
		answer["moreNote"] = fmt.Sprintf("%d more sessions; list again with offset %d%s to read on", remainingCount, nextOffset, limitWords)
	case len(page) == 0 && totalCount > 0:
		answer["moreNote"] = fmt.Sprintf("offset %d is past the end: there are %d sessions; list again from offset 0", offset, totalCount)
	}
	result, err := tools.JSONResult(answer)
	if err != nil {
		return nil, err
	}
	// What a coding session says and asks is data from outside.
	result.Untrusted = true
	result.Note = "listed the herdr sessions"
	return result, nil
}

// fitTurns gives a read of a coding session as many of its newest turns as
// one answer holds, whole, rather than cutting any of them: the older ones
// are left for the next read, and nextOffset says where it starts. A single
// turn longer than the answer is cut by the answer's own fitting, which says
// so.
func fitTurns(data json.RawMessage, budget, offset int) json.RawMessage {
	if len(data) <= budget {
		return data
	}
	var answer map[string]json.RawMessage
	if json.Unmarshal(data, &answer) != nil {
		return data
	}
	var turns []json.RawMessage
	if json.Unmarshal(answer["turns"], &turns) != nil || len(turns) < 2 {
		return data
	}
	encodedWith := func(kept int) []byte {
		page := make(map[string]any, len(answer)+2)
		for key, value := range answer {
			page[key] = value
		}
		page["turns"] = turns[len(turns)-kept:]
		page["isTruncated"] = true
		page["nextOffset"] = offset + kept
		var oldestShown struct {
			TurnID string `json:"turnId"`
		}
		_ = json.Unmarshal(turns[len(turns)-kept], &oldestShown)
		nextPage := fmt.Sprintf("offset %d", offset+kept)
		if oldestShown.TurnID != "" {
			nextPage = "before_turn_id " + oldestShown.TurnID
		}
		page["pageNote"] = fmt.Sprintf("the newest %d of the %d turns asked for are shown, to fit one answer; read on with %s", kept, len(turns), nextPage)
		return []byte(tools.EncodeJSON(page))
	}
	fewest, most := 1, len(turns)-1
	for fewest < most {
		middle := (fewest + most + 1) / 2
		if len(encodedWith(middle)) <= budget {
			fewest = middle
		} else {
			most = middle - 1
		}
	}
	return encodedWith(fewest)
}
