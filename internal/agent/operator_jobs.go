package agent

import (
	"context"
	"time"

	"github.com/ziyan/teanode/internal/models"
)

func (self *Agent) CheckProviderPrices(ctx context.Context, isForced bool) ([]*models.AgentBillingCheck, error) {
	return self.operatorJobs.CheckProviderPrices(ctx, isForced)
}

func (self *Agent) SampleStorage(ctx context.Context, now time.Time) error {
	return self.operatorJobs.SampleStorage(ctx, now)
}
