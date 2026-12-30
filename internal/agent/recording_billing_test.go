package agent

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
)

func spendRecordingBudget(test *testing.T, database db.Database, agentId string, configuration *config.Configuration) {
	test.Helper()
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		if err := RecordUsageIn(tx, agentId, "", "fixture:prior", "prior", llm.Usage{PromptTokens: 1}); err != nil {
			test.Fatal(err)
		}
	})
	configuration.Agent.Limits.DailyTokensPerAgent = 1
}

func checkRecordingCharge(test *testing.T, database db.Database, agentId string, kind models.AgentJobKind, model string) {
	test.Helper()
	got := dbtest.QueryString(test, database, `SELECT model || '/' || SUM("values"[5])::text FROM agent_usage WHERE agent_id = '`+agentId+`' AND kind = '`+string(kind)+`' GROUP BY model`)
	if got != model+"/1" {
		test.Fatalf("charge for %s: %q, want one call to %s", kind, got, model)
	}
}

func TestRecordingSummaryChecksBudgetAndChargesTheSummaryModel(test *testing.T) {
	test.Parallel()
	fixture := newRecordingCurationFixture(test, 1)
	model := newSummaryModel(test, `{"recordingTitle":"A title","recordingSummary":"A summary."}`)
	run := summaryRun(test, fixture, model)
	configuration := run.Configuration()
	roles := &fixture.worker.settings.Registry.Configuration().Models
	roles.Summarize, roles.Default = roles.Default, "other:default"
	spendRecordingBudget(test, fixture.database, run.Agent.ID, configuration)
	var deferral *Deferral
	if err := fixture.worker.handlerFor(models.AgentJobRecordingSummary)(test.Context(), run); !errors.As(err, &deferral) || model.requestCount() != 0 {
		test.Fatalf("spent budget: %v, %d calls", err, model.requestCount())
	}
	configuration.Agent.Limits.DailyTokensPerAgent = 0
	if err := fixture.worker.handlerFor(models.AgentJobRecordingSummary)(test.Context(), run); err != nil {
		test.Fatal(err)
	}
	checkRecordingCharge(test, fixture.database, run.Agent.ID, models.AgentJobRecordingSummary, "fake:summarizer")
}

func TestRecordingTermsCheckBudgetAndChargeTheCompactModel(test *testing.T) {
	test.Parallel()
	fixture := newTermsFixture(test, `{"termCorrections":[]}`)
	fixture.addNode(test, "projects/ferncroft", "Ferncroft", models.NodeProject)
	run := &Run{Job: &models.AgentJob{Kind: models.AgentJobRecordingTerms, SubjectID: fixture.source.ID}, Agent: fixture.assistant, Owner: fixture.owner, Now: time.Now(), settings: fixture.worker.settings}
	configuration := run.Configuration()
	roles := &fixture.worker.settings.Registry.Configuration().Models
	roles.Compact, roles.Default = roles.Default, "other:default"
	spendRecordingBudget(test, fixture.database, run.Agent.ID, configuration)
	var deferral *Deferral
	if err := fixture.worker.Recordings().CorrectTranscript(test.Context(), fixture.worker.recordingRun(run)); !errors.As(err, &deferral) || fixture.model.callCount() != 0 {
		test.Fatalf("spent budget: %v, %d calls", err, fixture.model.callCount())
	}
	configuration.Agent.Limits.DailyTokensPerAgent = 0
	fixture.run(test)
	checkRecordingCharge(test, fixture.database, run.Agent.ID, models.AgentJobRecordingTerms, "p:corrector")
}

func TestRecordingSpeakerCheckWaitsForBudgetBeforeClaiming(test *testing.T) {
	test.Parallel()
	fixture := newLiveRecordingFixture(test)
	// The fourth piece starts curation as soon as its answer arrives.
	fixture.configuration.Agent.Limits.DailyTokensPerAgent = 1
	fixture.provider.hold = func(_ context.Context, _ fakeTranscriptionRequest) {
		if fixture.provider.requestCount() == 4 {
			if err := fixture.database.Transaction(func(tx db.Transaction) error {
				return RecordUsageIn(tx, fixture.assistant.ID, "", "fixture:prior", "prior", llm.Usage{PromptTokens: 1})
			}); err != nil {
				test.Error(err)
			}
		}
	}
	fiveVoiceCapture(test, fixture)
	fixture.worker.Wait()
	fixture.curate()
	if len(fixture.provider.mergeCheckRequests()) != 0 || fixture.recordingUsageCount() != "4" {
		test.Fatalf("a spent budget allowed a check or a charge: %d checks, %s charges", len(fixture.provider.mergeCheckRequests()), fixture.recordingUsageCount())
	}
	fixture.configuration.Agent.Limits.DailyTokensPerAgent = 0
	fixture.curate()
	if len(fixture.provider.mergeCheckRequests()) != 1 || fixture.recordingUsageCount() != "5" {
		test.Fatal("the deferred speaker check must run and be charged once")
	}
}

func TestRecordingRolesChoosePlanOrKeyWithoutCrossingProviders(test *testing.T) {
	test.Parallel()
	configuration := config.Default()
	configuration.Agent.Enabled = true
	configuration.Agent.Providers = []config.AgentProvider{
		{Name: "plan", Kind: config.AgentProviderKindCodex, RefreshToken: "fixture", Account: "fixture"},
		{Name: "metered", Kind: "openai", APIKey: "fixture"},
	}
	roles := &configuration.Agent.Models
	roles.Summarize, roles.Compact = "plan:writer", "metered:editor"
	roles.Transcription = "metered:gpt-4o-transcribe-diarize"
	registry, err := llm.Open(&configuration.Agent)
	if err != nil {
		test.Fatal(err)
	}
	for _, choice := range []struct {
		work                    config.AgentWork
		providerKind, modelName string
	}{
		{config.AgentWorkSummarize, config.AgentProviderKindCodex, "writer"},
		{config.AgentWorkCompact, "openai", "editor"},
	} {
		provider, model, err := registry.ForWork(choice.work)
		if err != nil || provider.Kind() != choice.providerKind || model != choice.modelName {
			test.Fatalf("%s selected %s: %v", choice.work, model, err)
		}
	}
	for _, hasReferences := range []bool{false, true} {
		selection, err := registry.TranscribingFor(roles.Transcription, true, hasReferences)
		if err != nil || selection.Name != roles.Transcription {
			test.Fatalf("transcription: %+v, %v", selection, err)
		}
	}
	if _, err := registry.TranscribingFor(roles.Summarize, false, false); err == nil {
		test.Fatal("a plan without transcription must not fall back to the key")
	}
}
