package memoryjobs

import (
	"context"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

type DreamRun struct {
	ReadPicture func(context.Context, *DreamBudget, *models.AgentDocument, string) bool
	*Run
	Database              func() db.Database
	CompletionTimeout     time.Duration
	WithRecordingEvidence func(context.Context, []*models.AgentDocument) context.Context
	DigestParts           func(context.Context, *models.AgentDocument) []*DigestPart
	Request               func(context.Context, []*models.AgentDocument, map[string]*DigestPart, bool) (*DigestRequest, error)
	Parse                 func(context.Context, *DreamBudget, string) (*RememberAnswer, error)
	Thought               func(context.Context, *DreamBudget, string, string, bool) (*Thought, error)
	Think                 func(context.Context, *DreamBudget, string, string, bool) (string, error)
	StopReason            func(context.Context) string
	NoteStall             func(context.Context)
	Ideas                 func(context.Context, *DreamBudget)
	Journal               func(context.Context, *models.AgentDream, *DreamBudget)
	Timeline              func(context.Context, *models.AgentDream, *DreamBudget)
	Overviews             func(context.Context, *models.AgentDream, *DreamBudget)
	Themes                func(context.Context, *models.AgentDream, *DreamBudget)
	Reflect               func(context.Context, *models.AgentDream, *DreamBudget)
}

type DigestRequest struct {
	Prompt string
	Shown  map[string]string
}

type Thought struct {
	Conversation *models.AgentConversation
	Text         string
}

// DigestPart is one stretch of a document too long for one reading call,
// read in a call of its own: the text of that stretch, and where it
// falls.
type DigestPart struct {
	Text   string
	Number int
	Count  int
}
