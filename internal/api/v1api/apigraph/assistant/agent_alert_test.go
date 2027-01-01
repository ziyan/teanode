package assistant_test

import (
	"testing"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/apigraph"
	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
)

// A new agent alerts. The quiet hours, the day's most and the look around
// are no longer used: an older app still sends them, and they are accepted
// and ignored, so nothing it sends is refused and nothing changes.
func TestAlertSettingsRoundTrip(t *testing.T) {
	t.Parallel()
	database, store, principal, created := graphtest.NewListener(t)
	component, err := apigraph.New(database, store, nil, nil, nil, nil, nil, nil, nil, &api.Settings{})
	if err != nil {
		t.Fatal(err)
	}
	resolver := component.(apigraph.AgentMutation)
	if !created.IsAlertsEnabled || created.AlertQuietStart != "" || created.AlertDailyMost != 0 {
		t.Fatalf("a new agent alerts, with nothing else set: %+v", created)
	}
	isOff, quietStart, dailyMost := false, "21:30", 3
	lookAroundWeekday, lookAroundTime := "saturday", "09:15"
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		view, err := resolver.UpdateAgent(graphtest.AsListener(principal, tx), apigraph.UpdateAgentArguments{
			IsAlertsEnabled: &isOff, AlertQuietStart: &quietStart, AlertDailyMost: &dailyMost,
			LookAroundWeekday: &lookAroundWeekday, LookAroundTime: &lookAroundTime,
		})
		if err != nil {
			t.Fatalf("UpdateAgent: %s", err)
		}
		if view.Agent.IsAlertsEnabled || view.Agent.AlertQuietStart != "" || view.Agent.AlertDailyMost != 0 ||
			view.Agent.LookAroundWeekday != "" || view.Agent.LookAroundTime != "" {
			t.Fatalf("the switch is kept and the retired fields are ignored: %+v", view.Agent)
		}
	})
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		stored, err := tx.GetAgent(created.ID)
		if err != nil || stored.IsAlertsEnabled || stored.AlertQuietStart != "" || stored.AlertDailyMost != 0 || stored.LookAroundWeekday != "" {
			t.Fatalf("and kept so: %+v %v", stored, err)
		}
	})
	// What an old app sends that used to be refused is accepted now.
	badNight, badMost := "late", -1
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		if _, err := resolver.UpdateAgent(graphtest.AsListener(principal, tx), apigraph.UpdateAgentArguments{AlertQuietStart: &badNight, AlertDailyMost: &badMost}); err != nil {
			t.Fatalf("retired fields are ignored, not validated: %s", err)
		}
	})
}
