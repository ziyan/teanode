package contracts

import (
	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/models"
)

// AgentToolView is one tool as the caller sees it.
type AgentToolView struct {
	Name        string `json:"name"`
	Family      string `json:"family"`
	Risk        string `json:"risk"`
	Description string `json:"description"`
	Confirms    bool   `json:"confirms"`
	Core        bool   `json:"core"`

	// Actions are the verbs a tool takes, for the tools that are one thing
	// with several: one line of policy covers all of them, and a page that
	// does not say which is a page that cannot be reasoned about.
	Actions []string `json:"actions"`
}

// AskAgentArguments are one turn.
type AskAgentArguments struct {
	ConversationID string         `json:"conversationId" graphapi:"nullable"`
	Message        string         `json:"message"`
	Viewing        *agent.Viewing `json:"viewing" graphapi:"nullable"`
	Surface        string         `json:"surface" graphapi:"nullable"`

	// InterruptedAnswer is how much of a spoken answer the person heard
	// before they talked over it.
	InterruptedAnswer *agent.InterruptedAnswer `json:"interruptedAnswer" graphapi:"nullable"`

	// ReadOnly leaves out every tool that changes anything: what a
	// read-only profile of the command line asks for.
	ReadOnly bool `json:"readOnly" graphapi:"nullable"`

	// AttachmentIDs are files uploaded for this turn; References the
	// threads the person pointed at.
	AttachmentIDs []string                `json:"attachmentIds" graphapi:"nullable"`
	References    []models.AgentReference `json:"references" graphapi:"nullable"`

	// VoiceMessageAttachmentID is, in a chat, the recording to post as a
	// voice message: an upload of the caller's made with the voice message
	// parameter (api.AgentAttachmentVoiceMessageParameter). The message has
	// no words, no other file, no addressed agent and no mention. Elsewhere
	// it is refused.
	VoiceMessageAttachmentID string `json:"voiceMessageAttachmentId" graphapi:"nullable"`

	// Effort is how hard the model thinks before it answers: low, medium
	// or high. Empty leaves it to the agent.
	Effort string `json:"effort" graphapi:"nullable"`

	// DrawerID names the open drawer that sent the turn, for the browser a
	// location call asks (agent.AskSettings.DrawerID).
	DrawerID string `json:"drawerId" graphapi:"nullable"`

	// AddressedAgentIDs are, in a chat, the agents the message is for: those
	// the composer's @ chose, and the agent of a message it replies to. An
	// agent's name in the words addresses nothing. Elsewhere it is ignored.
	AddressedAgentIDs []string `json:"addressedAgentIds" graphapi:"nullable"`

	// ShouldAddressOwnAgent addresses the caller's own agent in a chat, for a
	// client that does not know its id, such as the command line's
	// --ask-agent.
	ShouldAddressOwnAgent bool `json:"shouldAddressOwnAgent" graphapi:"nullable"`

	// MentionedUserIDs are, in a chat, the members the message mentions by
	// name, as the composer's @ chose them, and IsAllMentioned says it
	// mentions everybody. A member told only of mentions is told of it.
	// Mentioning a person is not addressing their agent: that is
	// AddressedAgentIDs. Elsewhere both are ignored.
	MentionedUserIDs []string `json:"mentionedUserIds" graphapi:"nullable"`
	IsAllMentioned   bool     `json:"isAllMentioned" graphapi:"nullable"`
}

// AgentTurnView is the run to follow.
type AgentTurnView struct {
	RunID          string `json:"runId"`
	ConversationID string `json:"conversationId"`
}

// ShareAgentAttachmentArguments name one file.
type ShareAgentAttachmentArguments struct {
	AttachmentID string `json:"attachmentId"`
}

// SendAgentFileArguments name the file to send, and the line to send with
// it.
type SendAgentFileArguments struct {
	Name        string `json:"name"`
	ContentType string `json:"contentType" graphapi:"nullable"`
	Caption     string `json:"caption" graphapi:"nullable"`
}

// AgentFileUpload is a file waiting for its bytes, and where to send them.
type AgentFileUpload struct {
	AttachmentID string `json:"attachmentId"`
	Name         string `json:"name"`
	// UploadURL takes one PUT of the bytes, signed for this file, within an
	// hour of being made.
	UploadURL string `json:"uploadUrl"`
	// MaxBytes is the most the file may be.
	MaxBytes int64 `json:"maxBytes"`
}
