package agent

import (
	"context"

	"github.com/ziyan/teanode/internal/models"
)

// RunAnswerLater runs the answer_later handler for a job, as the queue does
// once the job's time has come.
func (self *Agent) RunAnswerLater(ctx context.Context, job *models.AgentJob, found *models.Agent, owner *models.User) error {
	return self.runAnswerLater(ctx, &Run{Job: job, Agent: found, Owner: owner, settings: self.settings})
}
