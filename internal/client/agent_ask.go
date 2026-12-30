package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// The person talking to their agent, from a terminal or a script.

// AgentConversation is a conversation with the agent.
type AgentConversation struct {
	ID               string     `json:"id"`
	Kind             string     `json:"kind"`
	Title            string     `json:"title"`
	Summary          string     `json:"summary"`
	JobKind          string     `json:"jobKind"`
	SubjectID        string     `json:"subjectId"`
	Surface          string     `json:"surface"`
	LastAt           time.Time  `json:"lastAt"`
	ArchivedAt       *time.Time `json:"archivedAt"`
	CompactedThrough string     `json:"compactedThrough"`

	// On a goal's own conversation, the goal: its description, where it
	// stands (working, waiting, met, dropped), its status line, and when
	// it takes its next turn.
	Goal       string     `json:"goal"`
	GoalState  string     `json:"goalState"`
	GoalNote   string     `json:"goalNote"`
	GoalNextAt *time.Time `json:"goalNextAt"`
	GoalSetAt  *time.Time `json:"goalSetAt"`

	// Chat is, on a chat, the people in it, how much you have not read and
	// whether you silenced it; null on every other conversation.
	Chat *AgentChat `json:"chat"`
}

// AgentRunSummary is one run as a list shows it, with what it cost.
type AgentRunSummary struct {
	ID        string    `json:"id"`
	AgentID   string    `json:"agentId"`
	Kind      string    `json:"kind"`
	Title     string    `json:"title"`
	JobID     string    `json:"jobId"`
	JobKind   string    `json:"jobKind"`
	SubjectID string    `json:"subjectId"`
	LastAt    time.Time `json:"lastAt"`
	Usage     struct {
		PromptTokens     int     `json:"promptTokens"`
		CacheReadTokens  int     `json:"cacheReadTokens"`
		CompletionTokens int     `json:"completionTokens"`
		Cost             float64 `json:"cost"`
	} `json:"usage"`

	// OwnerUsername, OwnerName and IsRunning are told only in the operator's
	// listing: whose agent it is, and whether a turn is in flight in it.
	OwnerUsername string `json:"ownerUsername"`
	OwnerName     string `json:"ownerName"`
	IsRunning     bool   `json:"isRunning"`
}

// AgentFailedTurn is a turn that ended in a failed note, in the operator's
// list of failed turns.
type AgentFailedTurn struct {
	ConversationID    string    `json:"conversationId"`
	ConversationKind  string    `json:"conversationKind"`
	ConversationTitle string    `json:"conversationTitle"`
	OwnerUsername     string    `json:"ownerUsername"`
	OwnerName         string    `json:"ownerName"`
	FailedAt          time.Time `json:"failedAt"`
	ErrorText         string    `json:"errorText"`
	AgentID           string    `json:"agentId"`
}

const runFields = `{ id agentId title jobId jobKind subjectId lastAt usage { promptTokens cacheReadTokens completionTokens cost } }`

// oversightRunFields are a run's fields as the operator's listing tells them:
// the kind of conversation, whose it is, and whether a turn is in flight.
const oversightRunFields = `{ id agentId kind title jobId jobKind subjectId lastAt isRunning ownerUsername ownerName usage { promptTokens cacheReadTokens completionTokens cost } }`

const failedTurnFields = `{ conversationId conversationKind conversationTitle ownerUsername ownerName failedAt errorText agentId }`

// AgentMessage is one turn, tool call or result of a conversation.
type AgentMessage struct {
	ID          string            `json:"id"`
	CreatedAt   time.Time         `json:"createdAt"`
	Role        string            `json:"role"`
	Content     string            `json:"content"`
	Name        string            `json:"name"`
	ToolCallID  string            `json:"toolCallId"`
	ToolCalls   []AgentToolCall   `json:"toolCalls"`
	Usage       *AgentUsageNote   `json:"usage"`
	Attachments []AgentAttachment `json:"attachments"`
	References  []AgentReference  `json:"references"`
	// Reactions are the emoji you and the agent put on the message; in a
	// chat, the emoji of each person who reacted.
	Reactions []AgentMessageReaction `json:"reactions"`

	// Who wrote it: a person or an agent, by name. IsMine says you or your
	// agent did. A deleted message has IsDeleted and no words.
	AuthorKind    string `json:"authorKind"`
	AuthorUserID  string `json:"authorUserId"`
	AuthorName    string `json:"authorName"`
	AuthorAgentID string `json:"authorAgentId"`
	// AuthorOwnerName is, on an agent's message, whose agent it is.
	AuthorOwnerName string `json:"authorOwnerName"`
	IsMine          bool   `json:"isMine"`

	// IsAgentWork says that, in a chat, the row is what your agent did to
	// answer, and not something said there.
	IsAgentWork bool       `json:"isAgentWork"`
	EditedAt    *time.Time `json:"editedAt"`
	IsDeleted   bool       `json:"isDeleted"`

	// A voice message in a chat is one recording, with no words of its own:
	// TranscriptText is what the server heard in it, and TranscriptState says
	// how that stands (waiting, done, failed, or off when there will be none).
	IsVoiceMessage  bool   `json:"isVoiceMessage"`
	TranscriptText  string `json:"transcriptText"`
	TranscriptState string `json:"transcriptState"`
}

// AgentMessageReaction is an emoji on a message, and who put it there:
// person or agent, and in a chat which person.
type AgentMessageReaction struct {
	Emoji         string    `json:"emoji"`
	ReactorKind   string    `json:"reactorKind"`
	ReactedAt     time.Time `json:"reactedAt"`
	ReactorUserID string    `json:"reactorUserId"`
	ReactorName   string    `json:"reactorName"`
}

// AgentUsageNote is what one model call cost.
type AgentUsageNote struct {
	Model            string `json:"model"`
	Kind             string `json:"kind"`
	PromptTokens     int    `json:"promptTokens"`
	CompletionTokens int    `json:"completionTokens"`
}

// AgentAttachment is a file handed to the agent with a turn.
type AgentAttachment struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	ContentType string `json:"contentType"`
	Size        int64  `json:"size"`

	// AudioDurationMS is the length of a voice message's recording, zero on
	// any other file; AudioWaveform is its peaks, 48 levels of 0 to 255 in
	// base64.
	AudioDurationMS int64  `json:"audioDurationMS"`
	AudioWaveform   string `json:"audioWaveform"`
}

// AgentReference is what the person pointed at with a turn: a thread, a
// recording, a photo, or a message of the conversation they are replying to.
type AgentReference struct {
	ItemID   string `json:"itemId,omitempty"`
	ThreadID string `json:"threadId,omitempty"`
	Subject  string `json:"subject,omitempty"`
	From     string `json:"from,omitempty"`

	// RecordingID is a recording the person asks about; the server reads
	// its title into RecordingTitle, and refuses one that is not theirs.
	RecordingID    string `json:"recordingId,omitempty"`
	RecordingTitle string `json:"recordingTitle,omitempty"`

	// PhotoID is a photo the person asks about; the server reads its place,
	// date or file name into PhotoTitle, and refuses one that is not theirs.
	PhotoID    string `json:"photoId,omitempty"`
	PhotoTitle string `json:"photoTitle,omitempty"`

	// AgentMessageID is the message replied to; the server reads its words
	// into QuotedRole and QuotedText.
	AgentMessageID string `json:"agentMessageId,omitempty"`
	QuotedRole     string `json:"quotedRole,omitempty"`
	QuotedText     string `json:"quotedText,omitempty"`
}

// AskAgentRequest is one turn with everything that may come with it.
type AskAgentRequest struct {
	ConversationID string
	Message        string
	Surface        string
	AttachmentIDs  []string
	References     []AgentReference

	// Effort is how hard the model thinks: low, medium or high; empty
	// leaves it to the agent.
	Effort string

	// In a chat, which agents the message is for: those by id, and your own
	// without knowing its id. A message that addresses none goes to the people
	// alone.
	AddressedAgentIDs     []string
	ShouldAddressOwnAgent bool

	// In a chat, the people the message mentions, by account, and whether
	// it mentions everybody. A member told only of mentions is told of it.
	// Mentioning a person does not ask their agent.
	MentionedUserIDs []string
	IsAllMentioned   bool

	// VoiceMessageAttachmentID is, in a chat, the recording to post as a
	// voice message, from UploadVoiceMessage. The message has no words.
	VoiceMessageAttachmentID string
}

// AgentToolCall is a tool the model asked for.
type AgentToolCall struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
	// Intention is the agent's words for what the call does; "" when it
	// gave none.
	Intention string `json:"intention"`
}

// AgentConversationView is a conversation, a page of its messages, and the
// task list the agent is keeping in it.
type AgentConversationView struct {
	Conversation *AgentConversation `json:"conversation"`
	Messages     []*AgentMessage    `json:"messages"`
	Total        int                `json:"total"`
	Todos        []*AgentTodo       `json:"todos"`

	// ActingAs is whose conversation it is when it is not yours, and
	// IsObserved is true then: you are reading it, read-only.
	ActingAs   string `json:"actingAs"`
	IsObserved bool   `json:"isObserved"`
}

// AgentTodo is one item of a conversation's task list.
type AgentTodo struct {
	ID             string     `json:"id"`
	ConversationID string     `json:"conversationId"`
	Text           string     `json:"text"`
	CreatedAt      time.Time  `json:"createdAt"`
	DoneAt         *time.Time `json:"doneAt"`
}

// AgentTurn is the run a turn started.
type AgentTurn struct {
	RunID          string `json:"runId"`
	ConversationID string `json:"conversationId"`
}

// AgentEvent is one thing that happened in a run.
type AgentEvent struct {
	Kind      string    `json:"kind"`
	RunID     string    `json:"runId"`
	Sequence  int       `json:"sequence"`
	Text      string    `json:"text"`
	Tool      string    `json:"tool"`
	CallID    string    `json:"callId"`
	Arguments string    `json:"arguments"`
	Intention string    `json:"intention"`
	Risk      string    `json:"risk"`
	Note      string    `json:"note"`
	Error     string    `json:"error"`
	At        time.Time `json:"at"`
}

// AgentRun is what happened in a run from a point on.
type AgentRun struct {
	RunID  string        `json:"runId"`
	Events []*AgentEvent `json:"events"`
	Done   bool          `json:"done"`
}

// AgentTool is one tool as the caller sees it.
type AgentTool struct {
	Name        string `json:"name"`
	Family      string `json:"family"`
	Risk        string `json:"risk"`
	Description string `json:"description"`
	Confirms    bool   `json:"confirms"`
	Core        bool   `json:"core"`
}

const conversationFields = `{ id kind title summary jobKind subjectId surface lastAt archivedAt compactedThrough goal goalState goalNote goalNextAt goalSetAt chat ` + chatFields + ` }`

const todoFields = `{ id conversationId text createdAt doneAt }`

// The documents.
const (
	DocumentAskAgent = `mutation ($conversationId: String, $message: String!, $surface: String, $readOnly: Boolean, $attachmentIds: [String!], $references: [AgentReferenceInput!], $effort: String, $addressedAgentIds: [String!], $shouldAddressOwnAgent: Boolean, $mentionedUserIds: [String!], $isAllMentioned: Boolean, $voiceMessageAttachmentId: String) {
		AskAgent(conversationId: $conversationId, message: $message, surface: $surface, readOnly: $readOnly, attachmentIds: $attachmentIds, references: $references, effort: $effort, addressedAgentIds: $addressedAgentIds, shouldAddressOwnAgent: $shouldAddressOwnAgent, mentionedUserIds: $mentionedUserIds, isAllMentioned: $isAllMentioned, voiceMessageAttachmentId: $voiceMessageAttachmentId) { runId conversationId }
	}`
	DocumentReadAgentRun = `query ($runId: String!, $after: Int, $wait: Int) {
		ReadAgentRun(runId: $runId, after: $after, wait: $wait) { runId done events { kind runId sequence text tool callId arguments intention risk note error at } }
	}`
	DocumentResolveAgentConfirmation = `mutation ($runId: String!, $callId: String!, $approve: Boolean!) {
		ResolveAgentConfirmation(runId: $runId, callId: $callId, approve: $approve)
	}`
	DocumentStopAgentRun            = `mutation ($runId: String!) { StopAgentRun(runId: $runId) }`
	DocumentListAgentConversations  = `query ($archived: Boolean, $query: String, $kind: String) { ListAgentConversations(archived: $archived, query: $query, kind: $kind) ` + conversationFields + ` }`
	DocumentDeleteAgentConversation = `mutation ($conversationId: String!) { DeleteAgentConversation(conversationId: $conversationId) }`
	DocumentListAgentRuns           = `query ($first: Int, $offset: Int, $jobId: String, $kinds: [String!], $query: String) { ListAgentRuns(first: $first, offset: $offset, jobId: $jobId, kinds: $kinds, query: $query) { total runs ` + runFields + ` } }`
	DocumentListAllAgentRuns        = `query ($first: Int, $offset: Int, $agentId: String, $kinds: [String!], $query: String, $since: String, $until: String, $isRunningOnly: Boolean) { ListAllAgentRuns(first: $first, offset: $offset, agentId: $agentId, kinds: $kinds, query: $query, since: $since, until: $until, isRunningOnly: $isRunningOnly) { total totalCount runs ` + oversightRunFields + ` } }`
	DocumentListFailedAgentTurns    = `query ($first: Int, $offset: Int, $since: String, $agentId: String) { ListFailedAgentTurns(first: $first, offset: $offset, since: $since, agentId: $agentId) { totalCount failedTurns ` + failedTurnFields + ` } }`
	DocumentReadAgentConversation   = `query ($conversationId: String, $first: Int, $offset: Int) {
		ReadAgentConversation(conversationId: $conversationId, first: $first, offset: $offset) {
			conversation ` + conversationFields + `
			messages { id createdAt role content name toolCallId toolCalls { id name arguments intention } usage { model kind promptTokens completionTokens } attachments { id name contentType size audioDurationMS audioWaveform } references { itemId threadId subject from recordingId recordingTitle agentMessageId quotedRole quotedText } reactions { emoji reactorKind reactedAt reactorUserId reactorName } authorKind authorUserId authorName authorOwnerName authorAgentId isMine isAgentWork editedAt isDeleted isVoiceMessage transcriptText transcriptState }
			total
			actingAs
			isObserved
			todos ` + todoFields + `
		}
	}`
	DocumentStartAgentConversation  = `mutation ($title: String) { StartAgentConversation(title: $title) ` + conversationFields + ` }`
	DocumentUpdateAgentConversation = `mutation ($conversationId: String!, $title: String, $archived: Boolean) {
		UpdateAgentConversation(conversationId: $conversationId, title: $title, archived: $archived) ` + conversationFields + `
	}`
	DocumentSetAgentMainConversation = `mutation ($conversationId: String) {
		SetAgentMainConversation(conversationId: $conversationId) ` + conversationFields + `
	}`
	DocumentListAgentTools      = `query { ListAgentTools { name family risk description confirms core } }`
	DocumentReactToAgentMessage = `mutation ($messageId: String!, $emoji: String!) { ReactToAgentMessage(messageId: $messageId, emoji: $emoji) }`
)

// ReactToAgentMessage puts your emoji on a message of one of your
// conversations, replacing the one you had there; an empty emoji takes it
// away.
func ReactToAgentMessage(ctx context.Context, connection *Client, messageId, reactionEmoji string) error {
	var result struct {
		ReactToAgentMessage bool `json:"ReactToAgentMessage"`
	}
	return connection.Execute(ctx, DocumentReactToAgentMessage, map[string]any{"messageId": messageId, "emoji": reactionEmoji}, &result)
}

// AskAgent says something to the agent and returns the run to follow. A
// read-only client asks with every changing tool left out, which is why it
// may send this one mutation.
func AskAgent(ctx context.Context, connection *Client, conversationId, message, surface string) (*AgentTurn, error) {
	return AskAgentWith(ctx, connection, &AskAgentRequest{ConversationID: conversationId, Message: message, Surface: surface})
}

// AskAgentWith is AskAgent with files and references.
func AskAgentWith(ctx context.Context, connection *Client, request *AskAgentRequest) (*AgentTurn, error) {
	var result struct {
		AskAgent *AgentTurn `json:"AskAgent"`
	}
	variables := map[string]any{"message": request.Message, "surface": request.Surface, "readOnly": connection.ReadOnly()}
	if request.ConversationID != "" {
		variables["conversationId"] = request.ConversationID
	}
	if len(request.AttachmentIDs) > 0 {
		variables["attachmentIds"] = request.AttachmentIDs
	}
	if len(request.References) > 0 {
		variables["references"] = request.References
	}
	if request.Effort != "" {
		variables["effort"] = request.Effort
	}
	if len(request.AddressedAgentIDs) > 0 {
		variables["addressedAgentIds"] = request.AddressedAgentIDs
	}
	if request.ShouldAddressOwnAgent {
		variables["shouldAddressOwnAgent"] = true
	}
	if len(request.MentionedUserIDs) > 0 {
		variables["mentionedUserIds"] = request.MentionedUserIDs
	}
	if request.IsAllMentioned {
		variables["isAllMentioned"] = true
	}
	if request.VoiceMessageAttachmentID != "" {
		variables["voiceMessageAttachmentId"] = request.VoiceMessageAttachmentID
	}
	if err := connection.executeAllowed(ctx, DocumentAskAgent, variables, &result); err != nil {
		return nil, err
	}
	return result.AskAgent, nil
}

// UploadAgentAttachment hands the agent a file for the next turn and
// returns its record; AskAgentWith names it by id.
func UploadAgentAttachment(ctx context.Context, connection *Client, filename string, content []byte) (*AgentAttachment, error) {
	return uploadAgentAttachment(ctx, connection, api.PathAgentAttachments, filename, content)
}

// UploadTaxDocument hands the agent a paystub's or a tax form's file,
// whose text, which holds the person's taxpayer number, the server never
// keeps; ReadTaxDocument then names it by id.
func UploadTaxDocument(ctx context.Context, connection *Client, filename string, content []byte) (*AgentAttachment, error) {
	return uploadAgentAttachment(ctx, connection, api.PathAgentAttachments+"?"+api.AgentAttachmentTaxDocumentParameter+"=true", filename, content)
}

// UploadVoiceMessage hands the server the recording of a voice message, which
// it makes one mono AAC file and measures; AskAgentWith names the result by id
// in a chat. A recording the server refuses (too short, too long, with no
// sound) comes back as an error with the reason in words.
func UploadVoiceMessage(ctx context.Context, connection *Client, filename string, content []byte) (*AgentAttachment, error) {
	return uploadAgentAttachment(ctx, connection, api.PathAgentAttachments+"?"+api.AgentAttachmentVoiceMessageParameter+"=true", filename, content)
}

func uploadAgentAttachment(ctx context.Context, connection *Client, path, filename string, content []byte) (*AgentAttachment, error) {
	response, err := connection.Upload(ctx, path, "file", filename, content)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	var result struct {
		Attachments []*AgentAttachment `json:"attachments"`
		Error       string             `json:"error"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return nil, errorprefix.Errorf("client: %s answered HTTP %d", connection.url, response.StatusCode)
	}
	if response.StatusCode != http.StatusOK {
		if result.Error != "" {
			return nil, errors.New(result.Error)
		}
		return nil, errorprefix.Errorf("client: %s answered HTTP %d", connection.url, response.StatusCode)
	}
	if len(result.Attachments) == 0 {
		return nil, errorprefix.New("client: the server stored nothing")
	}
	return result.Attachments[0], nil
}

// ReadAgentRun is the events of a run from a sequence number on, waiting
// up to wait seconds for more.
func ReadAgentRun(ctx context.Context, connection *Client, runId string, after, wait int) (*AgentRun, error) {
	var result struct {
		ReadAgentRun *AgentRun `json:"ReadAgentRun"`
	}
	if err := connection.Execute(ctx, DocumentReadAgentRun, map[string]any{"runId": runId, "after": after, "wait": wait}, &result); err != nil {
		return nil, err
	}
	return result.ReadAgentRun, nil
}

// ResolveAgentConfirmation answers a confirmation card.
func ResolveAgentConfirmation(ctx context.Context, connection *Client, runId, callId string, approve bool) (bool, error) {
	var result struct {
		ResolveAgentConfirmation bool `json:"ResolveAgentConfirmation"`
	}
	if err := connection.executeAllowed(ctx, DocumentResolveAgentConfirmation, map[string]any{"runId": runId, "callId": callId, "approve": approve}, &result); err != nil {
		return false, err
	}
	return result.ResolveAgentConfirmation, nil
}

// StopAgentRun stops a turn where it is.
func StopAgentRun(ctx context.Context, connection *Client, runId string) error {
	var result struct {
		StopAgentRun bool `json:"StopAgentRun"`
	}
	return connection.executeAllowed(ctx, DocumentStopAgentRun, map[string]any{"runId": runId}, &result)
}

// ListAgentConversations is the main conversation and the named ones.
func ListAgentConversations(ctx context.Context, connection *Client, archived bool) ([]*AgentConversation, error) {
	return SearchAgentConversations(ctx, connection, archived, "")
}

// SearchAgentConversations lists conversations, or finds them by words in
// the title or in what was said.
func SearchAgentConversations(ctx context.Context, connection *Client, archived bool, query string) ([]*AgentConversation, error) {
	return ListAgentConversationsOfKind(ctx, connection, archived, query, "")
}

// ListAgentConversationsOfKind is SearchAgentConversations narrowed to one
// kind of conversation: main, named or chat; empty is all of them.
func ListAgentConversationsOfKind(ctx context.Context, connection *Client, archived bool, query, conversationKind string) ([]*AgentConversation, error) {
	var result struct {
		ListAgentConversations []*AgentConversation `json:"ListAgentConversations"`
	}
	variables := map[string]any{"archived": archived}
	if query != "" {
		variables["query"] = query
	}
	if conversationKind != "" {
		variables["kind"] = conversationKind
	}
	if err := connection.Execute(ctx, DocumentListAgentConversations, variables, &result); err != nil {
		return nil, err
	}
	return result.ListAgentConversations, nil
}

// AgentRunFilter narrows a listing of runs: to the runs one job made, to
// some kinds of run, or to the titles carrying some words. Since, Until and
// IsRunningOnly are for the operator's listing only, which also takes the
// kinds main and named.
type AgentRunFilter struct {
	JobID         string
	Kinds         []string
	Query         string
	Since         *time.Time
	Until         *time.Time
	IsRunningOnly bool
}

// apply puts the filter's variables on a listing, leaving out what was
// not asked for: an empty list of kinds is every kind, not none of them.
func (self *AgentRunFilter) apply(variables map[string]any) {
	if self == nil {
		return
	}
	if self.JobID != "" {
		variables["jobId"] = self.JobID
	}
	if len(self.Kinds) > 0 {
		variables["kinds"] = self.Kinds
	}
	if self.Query != "" {
		variables["query"] = self.Query
	}
	if self.Since != nil {
		variables["since"] = self.Since.Format(time.RFC3339)
	}
	if self.Until != nil {
		variables["until"] = self.Until.Format(time.RFC3339)
	}
	if self.IsRunningOnly {
		variables["isRunningOnly"] = true
	}
}

// ListAgentRuns is a page of the transcripts of runs, newest first, and
// how many there are in all.
func ListAgentRuns(ctx context.Context, connection *Client, first, offset int, jobId string) ([]*AgentRunSummary, int64, error) {
	return SearchAgentRuns(ctx, connection, first, offset, &AgentRunFilter{JobID: jobId})
}

// SearchAgentRuns is ListAgentRuns narrowed by a filter.
func SearchAgentRuns(ctx context.Context, connection *Client, first, offset int, filter *AgentRunFilter) ([]*AgentRunSummary, int64, error) {
	var result struct {
		ListAgentRuns struct {
			Total int64              `json:"total"`
			Runs  []*AgentRunSummary `json:"runs"`
		} `json:"ListAgentRuns"`
	}
	variables := map[string]any{"first": first, "offset": offset}
	filter.apply(variables)
	if err := connection.Execute(ctx, DocumentListAgentRuns, variables, &result); err != nil {
		return nil, 0, err
	}
	return result.ListAgentRuns.Runs, result.ListAgentRuns.Total, nil
}

// ListAllAgentRuns is every person's conversations and runs, for an operator
// with agent:observe or agent:act; an agent narrows it to one person's.
func ListAllAgentRuns(ctx context.Context, connection *Client, first, offset int, agentId string) ([]*AgentRunSummary, int64, error) {
	return SearchAllAgentRuns(ctx, connection, first, offset, agentId, nil)
}

// SearchAllAgentRuns is ListAllAgentRuns narrowed by a filter.
func SearchAllAgentRuns(ctx context.Context, connection *Client, first, offset int, agentId string, filter *AgentRunFilter) ([]*AgentRunSummary, int64, error) {
	var result struct {
		ListAllAgentRuns struct {
			Total int64              `json:"total"`
			Runs  []*AgentRunSummary `json:"runs"`
		} `json:"ListAllAgentRuns"`
	}
	variables := map[string]any{"first": first, "offset": offset}
	if agentId != "" {
		variables["agentId"] = agentId
	}
	filter.apply(variables)
	if err := connection.Execute(ctx, DocumentListAllAgentRuns, variables, &result); err != nil {
		return nil, 0, err
	}
	return result.ListAllAgentRuns.Runs, result.ListAllAgentRuns.Total, nil
}

// ListFailedAgentTurns is a page of the turns of every person's agent that
// ended in a failed note, newest first, and how many there are in all; for an
// operator with agent:observe or agent:act.
func ListFailedAgentTurns(ctx context.Context, connection *Client, first, offset int, since *time.Time, agentId string) ([]*AgentFailedTurn, int64, error) {
	var result struct {
		ListFailedAgentTurns struct {
			TotalCount  int64              `json:"totalCount"`
			FailedTurns []*AgentFailedTurn `json:"failedTurns"`
		} `json:"ListFailedAgentTurns"`
	}
	variables := map[string]any{"first": first, "offset": offset}
	if since != nil {
		variables["since"] = since.Format(time.RFC3339)
	}
	if agentId != "" {
		variables["agentId"] = agentId
	}
	if err := connection.Execute(ctx, DocumentListFailedAgentTurns, variables, &result); err != nil {
		return nil, 0, err
	}
	return result.ListFailedAgentTurns.FailedTurns, result.ListFailedAgentTurns.TotalCount, nil
}

// ReadAgentConversation is a conversation and its newest messages.
func ReadAgentConversation(ctx context.Context, connection *Client, conversationId string, first, offset int) (*AgentConversationView, error) {
	var result struct {
		ReadAgentConversation *AgentConversationView `json:"ReadAgentConversation"`
	}
	variables := map[string]any{"first": first, "offset": offset}
	if conversationId != "" {
		variables["conversationId"] = conversationId
	}
	if err := connection.Execute(ctx, DocumentReadAgentConversation, variables, &result); err != nil {
		return nil, err
	}
	return result.ReadAgentConversation, nil
}

// StartAgentConversation begins a named conversation, with a goal on it
// when one is given.
func StartAgentConversation(ctx context.Context, connection *Client, title string) (*AgentConversation, error) {
	var result struct {
		StartAgentConversation *AgentConversation `json:"StartAgentConversation"`
	}
	variables := map[string]any{}
	if title != "" {
		variables["title"] = title
	}
	if err := connection.Execute(ctx, DocumentStartAgentConversation, variables, &result); err != nil {
		return nil, err
	}
	return result.StartAgentConversation, nil
}

// DeleteAgentConversation removes a named conversation and everything in it.
func DeleteAgentConversation(ctx context.Context, connection *Client, conversationId string) error {
	var result struct {
		DeleteAgentConversation bool `json:"DeleteAgentConversation"`
	}
	return connection.Execute(ctx, DocumentDeleteAgentConversation, map[string]any{"conversationId": conversationId}, &result)
}

// SetAgentMainConversation makes a named conversation the main one, or
// starts a fresh main one when none is named; the old main is kept as a
// named conversation.
func SetAgentMainConversation(ctx context.Context, connection *Client, conversationId string) (*AgentConversation, error) {
	var result struct {
		SetAgentMainConversation *AgentConversation `json:"SetAgentMainConversation"`
	}
	variables := map[string]any{}
	if conversationId != "" {
		variables["conversationId"] = conversationId
	}
	if err := connection.Execute(ctx, DocumentSetAgentMainConversation, variables, &result); err != nil {
		return nil, err
	}
	return result.SetAgentMainConversation, nil
}

// UpdateAgentConversation renames a conversation, archives it, or sets the
// goal it works toward; a goal of "" clears the goal, and a nil goal
// leaves it alone.
func UpdateAgentConversation(ctx context.Context, connection *Client, conversationId, title string, archived *bool) (*AgentConversation, error) {
	var result struct {
		UpdateAgentConversation *AgentConversation `json:"UpdateAgentConversation"`
	}
	variables := map[string]any{"conversationId": conversationId}
	if title != "" {
		variables["title"] = title
	}
	if archived != nil {
		variables["archived"] = *archived
	}
	if err := connection.Execute(ctx, DocumentUpdateAgentConversation, variables, &result); err != nil {
		return nil, err
	}
	return result.UpdateAgentConversation, nil
}

// ListAgentTools is the catalog as the caller sees it.
func ListAgentTools(ctx context.Context, connection *Client) ([]*AgentTool, error) {
	var result struct {
		ListAgentTools []*AgentTool `json:"ListAgentTools"`
	}
	if err := connection.Execute(ctx, DocumentListAgentTools, nil, &result); err != nil {
		return nil, err
	}
	return result.ListAgentTools, nil
}
