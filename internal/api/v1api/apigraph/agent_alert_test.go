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
	resolver.initializeAssistant()
	resolver.initializeSources()
	resolver.initializeTurns()
	return database, resolver, principal, created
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
