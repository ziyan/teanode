package apigraph

import (
	"testing"

	"github.com/ziyan/teanode/internal/api"
	turnsapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/turns"
	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

func alertApiFixture(t *testing.T) (db.Database, *graph, *api.Principal, *models.Agent) {
	t.Helper()
	database, store, principal, created := graphtest.NewListener(t)
	resolver := &graph{database: database, config: store, settings: &api.Settings{}}
	resolver.initializeSources()
	resolver.initializeTurns()
	return database, resolver, principal, created
}

// A new agent alerts. The quiet hours, the day's most and the look around
// are no longer used: an older app still sends them, and they are accepted
// and ignored, so nothing it sends is refused and nothing changes.
func TestAlertSettingsRoundTrip(t *testing.T) {
	t.Parallel()
	database, resolver, principal, created := alertApiFixture(t)
	if !created.IsAlertsEnabled || created.AlertQuietStart != "" || created.AlertDailyMost != 0 {
		t.Fatalf("a new agent alerts, with nothing else set: %+v", created)
	}
	isOff, quietStart, dailyMost := false, "21:30", 3
	lookAroundWeekday, lookAroundTime := "saturday", "09:15"
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		view, err := resolver.UpdateAgent(graphtest.AsListener(principal, tx), UpdateAgentArguments{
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
		if _, err := resolver.UpdateAgent(graphtest.AsListener(principal, tx), UpdateAgentArguments{AlertQuietStart: &badNight, AlertDailyMost: &badMost}); err != nil {
			t.Fatalf("retired fields are ignored, not validated: %s", err)
		}
	})
}

// A person chooses the voice their answers are read aloud in, one of the
// provider's, and an empty choice goes back to the server's.
func TestTheSpeakingVoiceIsThePersons(t *testing.T) {
	t.Parallel()
	database, resolver, principal, created := alertApiFixture(t)
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		view, err := resolver.UpdateAgent(graphtest.AsListener(principal, tx), UpdateAgentArguments{SpeechVoice: new(" Cedar ")})
		if err != nil || view.Agent.SpeechVoice != "cedar" {
			t.Fatalf("chosen: %+v %v", view, err)
		}
	})
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		stored, err := tx.GetAgent(created.ID)
		if err != nil || stored.SpeechVoice != "cedar" {
			t.Fatalf("kept: %+v %v", stored, err)
		}
		if _, err := resolver.UpdateAgent(graphtest.AsListener(principal, tx), UpdateAgentArguments{SpeechVoice: new("robot")}); err == nil {
			t.Fatalf("a voice the provider does not have is refused")
		}
		view, err := resolver.UpdateAgent(graphtest.AsListener(principal, tx), UpdateAgentArguments{SpeechVoice: new("")})
		if err != nil || view.Agent.SpeechVoice != "" {
			t.Fatalf("back to the server's: %+v %v", view, err)
		}
	})
	if got := turnsapi.SpeechVoiceOf(resolver.config.Current(), &models.Agent{SpeechVoice: "onyx"}); got != "onyx" {
		t.Fatalf("the person's voice: %s", got)
	}
	if got := turnsapi.SpeechVoiceOf(resolver.config.Current(), &models.Agent{}); got != config.VoiceSpeechVoiceDefault {
		t.Fatalf("the server's voice: %s", got)
	}
}
