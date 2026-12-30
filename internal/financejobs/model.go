package financejobs

import (
	"context"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/decide"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
)

// Model keeps budget checks, calls and usage accounting with the caller.
type Model interface {
	Ask(ctx context.Context, title, prompt string, pictures []llm.ContentPart, kind models.AgentJobKind, work config.AgentWork, modelName string) (*Thought, error)
	Categorize(ctx context.Context, configuration *config.Configuration, lines []string, instructions string, choices map[string]string) ([]CategoryDecision, string, error)
	ReceiptModelReady(*config.Configuration) string
	Retitle(context.Context, *models.AgentConversation, string)
}

type Thought struct {
	Conversation *models.AgentConversation
	Text         string
}

type CategoryDecision struct {
	Answer *decide.Answer
	Err    error
}
