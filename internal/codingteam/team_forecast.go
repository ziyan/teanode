package codingteam

import (
	"context"
	"time"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

const usageHistory = 15 * 24 * time.Hour

func usageSamples(agentId string, accounts []*TeamAccount, now time.Time) []*models.CodingUsageSample {
	var samples []*models.CodingUsageSample
	for _, account := range accounts {
		if account.UsageObservedAt == nil || account.UsageObservedAt.Before(now.Add(-usageHistory)) || account.UsageObservedAt.After(now) {
			continue
		}
		for _, window := range account.UsageWindows {
			if window.ResetsAt == nil || window.WindowMinutes <= 0 || window.HasReset {
				continue
			}
			samples = append(samples, &models.CodingUsageSample{AgentID: agentId, AccountKey: account.AccountKey, WindowMinutes: window.WindowMinutes, ResetsAt: *window.ResetsAt, ObservedAt: *account.UsageObservedAt, UsedPercent: window.UsedPercent})
		}
	}
	return samples
}

func (self *Team) CodingAccount(ctx context.Context, agentId, accountKey string) (*TeamAccount, error) {
	if accountKey == "" {
		return nil, teamRefusal("give an account key")
	}
	view, err := self.viewTeam(ctx, agentId)
	if err != nil {
		return nil, err
	}
	for _, account := range view.accounts {
		if account.AccountKey != accountKey {
			continue
		}
		var samples []*models.CodingUsageSample
		if err := self.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
			samples, err = tx.ListUsageSamples(agentId, accountKey, view.observedAt.Add(-usageHistory))
			return err
		}); err != nil {
			return nil, err
		}
		forecastAccounts([]*TeamAccount{account}, samples, view.observedAt, true)
		return account, nil
	}
	return nil, teamRefusal("no such coding account")
}

func forecastAccounts(accounts []*TeamAccount, samples []*models.CodingUsageSample, now time.Time, includeSamples bool) {
	for _, account := range accounts {
		if account.UsageObservedAt == nil {
			continue
		}
		var first *computer.CodingForecast
		firstRunsOut := false
		for _, window := range account.UsageWindows {
			forecast := forecastWindow(account.AccountKey, window, samples, *account.UsageObservedAt, now, includeSamples)
			window.Forecast = forecast
			if forecast == nil {
				continue
			}
			// A limit reached before reset takes precedence over a shorter window that lasts.
			runsOut := forecast.ProjectedAt.Before(*window.ResetsAt)
			if first == nil || runsOut && !firstRunsOut || runsOut == firstRunsOut && forecast.ProjectedAt.Before(first.ProjectedAt) {
				firstRunsOut = runsOut
				first = forecast
			}
		}
		if first != nil {
			first.IsFirst = true
		}
	}
}

func forecastWindow(accountKey string, window *computer.CodingUsageWindow, history []*models.CodingUsageSample, observedAt, now time.Time, includeSamples bool) *computer.CodingForecast {
	if window.ResetsAt == nil || !window.ResetsAt.After(now) || window.WindowMinutes <= 0 || observedAt.After(now) {
		return nil
	}
	start := window.ResetsAt.Add(-time.Duration(window.WindowMinutes) * time.Minute)
	if !observedAt.After(start) {
		return nil
	}
	forecast := &computer.CodingForecast{ObservedAt: observedAt, ProjectedAt: *window.ResetsAt, ProjectedPercent: window.UsedPercent, IsStale: now.Sub(observedAt) > 6*time.Hour}
	cutoff := now.Add(-24 * time.Hour)
	var basis *computer.CodingUsagePoint
	for _, sample := range history {
		if sample.AccountKey != accountKey || sample.WindowMinutes != window.WindowMinutes || sample.ObservedAt.Before(start) || !sample.ObservedAt.Before(observedAt.Truncate(time.Microsecond)) {
			continue
		}
		if sample.ResetsAt.Sub(*window.ResetsAt).Abs() > 5*time.Minute {
			forecast.Samples = nil
			basis = nil
			continue
		}
		point := &computer.CodingUsagePoint{ObservedAt: sample.ObservedAt, UsedPercent: sample.UsedPercent}
		if includeSamples {
			forecast.Samples = append(forecast.Samples, point)
		}
		if basis == nil && !point.ObservedAt.Before(cutoff) {
			basis = point
		}
	}
	if includeSamples {
		forecast.Samples = append(forecast.Samples, &computer.CodingUsagePoint{ObservedAt: observedAt, UsedPercent: window.UsedPercent})
	}
	if forecast.IsStale {
		return forecast
	}
	if basis == nil || observedAt.Sub(basis.ObservedAt) < 3*time.Hour {
		basis = &computer.CodingUsagePoint{ObservedAt: start}
		forecast.IsAverage = true
	}
	growth := max(0, window.UsedPercent-basis.UsedPercent)
	remaining := window.ResetsAt.Sub(observedAt)
	increase := growth * float64(remaining) / float64(observedAt.Sub(basis.ObservedAt))
	forecast.ProjectedPercent = min(100, window.UsedPercent+increase)
	if window.UsedPercent >= 100 {
		forecast.ProjectedAt = observedAt
	} else if window.UsedPercent+increase > 100 {
		forecast.ProjectedAt = observedAt.Add(time.Duration(float64(remaining) * ((100 - window.UsedPercent) / increase)))
	}
	forecast.IsWarning = forecast.ProjectedAt.Before(*window.ResetsAt) && forecast.ProjectedAt.Sub(now) < 48*time.Hour
	return forecast
}
