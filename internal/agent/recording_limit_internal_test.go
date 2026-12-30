package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// refusingProvider is an OpenAI-shaped server that answers every request with
// 429 and a Retry-After, as a provider out of allowance does.
func refusingProvider(test *testing.T, retryAfterSeconds string) (*httptest.Server, *int) {
	test.Helper()
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		requestCount++
		writer.Header().Set("Retry-After", retryAfterSeconds)
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusTooManyRequests)
		_, _ = writer.Write([]byte(`{"error":{"message":"rate limit reached for the fixture","type":"rate_limit_exceeded"}}`))
	}))
	test.Cleanup(server.Close)
	return server, &requestCount
}

// refusedTranscriber answers with whatever error it is given until it is
// told to succeed.
type refusedTranscriber struct {
	recordingFixtureTranscriber
	refusal error
}

func (self *refusedTranscriber) Transcribe(ctx context.Context, request *llm.TranscriptionRequest) (*llm.TranscriptionResponse, error) {
	if self.refusal != nil {
		self.callCount++
		return nil, self.refusal
	}
	return self.recordingFixtureTranscriber.Transcribe(ctx, request)
}

func TestRecordingChunkRefusedForWantOfAllowanceIsSentAgain(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name    string
		refusal error
	}{
		{name: "limit", refusal: &llm.LimitError{Provider: "fixture", Until: time.Now().Add(time.Hour), Err: errorprefix.New("agent: out of allowance")}},
		{name: "too many requests", refusal: &llm.APIError{Status: http.StatusTooManyRequests, Message: "slow down"}},
		{name: "payment required", refusal: &llm.APIError{Status: http.StatusPaymentRequired, Message: "pay up"}},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			database, closeDatabase := dbtest.AcquireDatabase(test)
			defer closeDatabase()
			files, err := storage.Open(&storage.Settings{Directory: test.TempDir()})
			if err != nil {
				test.Fatal(err)
			}
			defer func() { _ = files.Close() }()
			configuration := config.Default()
			configuration.Agent.Enabled = true
			configuration.Agent.Models.Transcription = "fixture:speaker-model"
			configuration.Agent.Providers = []config.AgentProvider{{Name: "fixture", Kind: "openai", ModelEntries: []config.AgentModelEntry{{Model: "speaker-model"}}}}
			ownerId := dbtest.CreateUser(test, database, "recording-limit-owner")
			var owner *models.User
			var assistant *models.Agent
			var transcriptRun *models.RecordingTranscriptRun
			var chunk *models.RecordingAudioChunk
			var job *models.AgentJob
			content := []byte("derived fixture bytes")
			digest := sha256.Sum256(content)
			digestText := hex.EncodeToString(digest[:])
			dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
				role, err := transaction.CreateRole(&models.Role{Name: "Recording access", Permissions: []models.Permission{models.PermissionAgentUse}})
				if err != nil {
					test.Fatal(err)
				}
				if _, err := transaction.CreateGroup(&models.Group{Name: "Recording people", RoleIDs: []string{role.ID}, UserIDs: []string{ownerId}}); err != nil {
					test.Fatal(err)
				}
				owner, _ = transaction.GetUser(ownerId)
				assistant, err = transaction.CreateAgent(&models.Agent{UserID: ownerId, Enabled: true, Name: "Recording assistant"})
				if err != nil {
					test.Fatal(err)
				}
				source, err := transaction.CreateRecording(&models.Recording{UserID: ownerId, ClientRecordingID: "limit-source", RecordingOrigin: models.RecordingOriginAudioImport})
				if err != nil {
					test.Fatal(err)
				}
				media, err := transaction.CreateRecordingMedia(ownerId, &models.RecordingMedia{RecordingID: source.ID, ClientMediaID: "limit-media", OriginalFilename: "fixture.wav", OriginalContentType: "audio/wav", OriginalSizeBytes: int64(len(content)), OriginalSHA256: digestText}, 1024, 4096)
				if err != nil {
					test.Fatal(err)
				}
				if _, err := transaction.PutRecordingMediaPart(ownerId, &models.RecordingMediaPart{RecordingMediaID: media.ID, PartIndex: 0, PartSizeBytes: int64(len(content)), PartSHA256: digestText}); err != nil {
					test.Fatal(err)
				}
				if _, _, err := transaction.CompleteRecordingMedia(ownerId, media.ID, digestText); err != nil {
					test.Fatal(err)
				}
				transcriptRun, err = transaction.CreateRecordingTranscriptRun(ownerId, media.ID, assistant.ID, "initial", "fixture:speaker-model", false)
				if err != nil {
					test.Fatal(err)
				}
				if _, err := transaction.EnqueueAgentJob(&models.AgentJob{AgentID: assistant.ID, Kind: models.AgentJobRecording, SubjectID: transcriptRun.ID}); err != nil {
					test.Fatal(err)
				}
				jobs, err := transaction.ClaimAgentJobs("limit-worker", 1, time.Now())
				if err != nil || len(jobs) != 1 {
					test.Fatal("claim failed", err)
				}
				job = jobs[0]
				claim := db.RecordingWorkerClaim{JobID: job.ID, ClaimID: job.ClaimID}
				if err := transaction.UpdateRecordingTranscriptProgress(ownerId, transcriptRun.ID, claim, models.RecordingProcessingPreparing, "", 0); err != nil {
					test.Fatal(err)
				}
				blob := &models.RecordingBlob{ID: db.RecordingAudioFileID(transcriptRun.ID, 0), BlobSizeBytes: int64(len(content)), BlobSHA256: digestText}
				chunk, err = transaction.CreateRecordingAudioChunk(ownerId, transcriptRun.ID, claim, &models.RecordingAudioChunk{ChunkIndex: 0, TimelineStartMS: 0, AudioDurationMS: 1000}, blob, 4096)
				if err != nil {
					test.Fatal(err)
				}
				if err := files.PutFile(test.Context(), blob.ID, content); err != nil {
					test.Fatal(err)
				}
				if err := transaction.VerifyRecordingBlob(ownerId, blob.ID, digestText); err != nil {
					test.Fatal(err)
				}
				if err := transaction.UpdateRecordingTranscriptProgress(ownerId, transcriptRun.ID, claim, models.RecordingProcessingTranscribing, "", 1000); err != nil {
					test.Fatal(err)
				}
			})
			transcriptRun.DerivedDurationMS = 1000
			transcriptRun.RecordingProcessingState = models.RecordingProcessingTranscribing
			worker := New(&Settings{Database: database, Storage: files, Configuration: func() *config.Configuration { return configuration }})
			run := &Run{Job: job, Agent: assistant, Owner: owner, settings: worker.settings}
			provider := &refusedTranscriber{refusal: testCase.refusal}
			selection := &llm.TranscriptionSelection{Transcriber: provider, Name: "fixture:speaker-model", Model: "speaker-model", Capabilities: provider.TranscriptionCapabilities("speaker-model")}
			streamFiles := files.(storage.StreamFiles)

			shouldContinue, err := worker.Recordings().TranscribeChunk(test.Context(), worker.recordingRun(run), transcriptRun, selection, streamFiles, chunk, "", &models.RecordingMedia{})
			if shouldContinue || err == nil {
				test.Fatal("a refused request was taken for a transcript", err)
			}
			var deferral *Deferral
			if errors.As(err, &deferral) {
				test.Fatal("the refusal came back as a deferral and lost the reset time", err)
			}
			if _, isLimit := llm.LimitOf(err); isLimit != (testCase.name == "limit") {
				test.Fatalf("the limit was not carried back to the queue: %v", err)
			}
			dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
				attempts, err := transaction.ListRecordingTranscriptionAttempts(ownerId, transcriptRun.ID)
				if err != nil || len(attempts) != 1 || attempts[0].RecordingAttemptState != models.RecordingAttemptRefused {
					test.Fatal("a refusal before any work was not marked as refused", attempts, err)
				}
				current, err := transaction.GetRecordingTranscriptRun(ownerId, transcriptRun.ID)
				if err != nil || current.RecordingProcessingState != models.RecordingProcessingTranscribing {
					test.Fatal("the run left transcribing, so its next job would skip it", current, err)
				}
			})

			// An account out of credit is probed again and again: six more
			// refusals, seven in all, do not use up the chunk's six tries.
			for refusalIndex := 1; refusalIndex < 7; refusalIndex++ {
				if shouldContinue, err = worker.Recordings().TranscribeChunk(test.Context(), worker.recordingRun(run), transcriptRun, selection, streamFiles, chunk, "", &models.RecordingMedia{}); shouldContinue || err == nil || errors.Is(err, db.ErrTooMuchAsked) {
					test.Fatalf("refusal %d was not taken as a refusal: %v", refusalIndex+1, err)
				}
			}

			// The next run of the job sends the chunk again, as attempt eight.
			provider.refusal = nil
			shouldContinue, err = worker.Recordings().TranscribeChunk(test.Context(), worker.recordingRun(run), transcriptRun, selection, streamFiles, chunk, "", &models.RecordingMedia{})
			if err != nil || !shouldContinue || provider.callCount != 8 {
				test.Fatal("the chunk was not transcribed after the refusal", shouldContinue, err, provider.callCount)
			}
			dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
				attempts, err := transaction.ListRecordingTranscriptionAttempts(ownerId, transcriptRun.ID)
				if err != nil || len(attempts) != 8 || attempts[7].RecordingAttemptState != models.RecordingAttemptComplete {
					test.Fatal("the attempt after seven refusals did not complete", attempts, err)
				}
			})
		})
	}
}

func TestRecordingTermsDefersToTheResetWhenTheProviderIsOutOfAllowance(test *testing.T) {
	test.Parallel()
	fixture := newTermsFixture(test, "{}")
	fixture.addNode(test, "projects/ferncroft", "Ferncroft", models.NodeProject)
	server, requestCount := refusingProvider(test, "120")
	configuration := config.Default()
	configuration.Agent.Enabled = true
	configuration.Agent.Providers = []config.AgentProvider{{Name: "p", Kind: "openai", BaseURL: server.URL, APIKey: "k"}}
	configuration.Agent.Models.Default = "p:corrector"
	registry, err := llm.Open(&configuration.Agent)
	if err != nil {
		test.Fatal(err)
	}
	fixture.worker.settings.Configuration = func() *config.Configuration { return configuration }
	fixture.worker.settings.Registry = registry
	fixture.worker.registerRecordingJobs()

	var job *models.AgentJob
	dbtest.RunTransactionOn(test, fixture.database, func(transaction db.Transaction) {
		if _, err := fixture.worker.Enqueue(transaction, models.AgentJobRecordingTerms, fixture.assistant.ID, "", fixture.source.ID); err != nil {
			test.Fatal(err)
		}
		jobs, err := transaction.ClaimAgentJobs("terms-limit-worker", 10, time.Now())
		if err != nil {
			test.Fatal(err)
		}
		for _, claimed := range jobs {
			if claimed.Kind == models.AgentJobRecordingTerms {
				job = claimed
			}
		}
	})
	if job == nil {
		test.Fatal("the terms job was not queued")
	}
	before := time.Now()
	err = fixture.worker.handlerFor(models.AgentJobRecordingTerms)(context.Background(), &Run{Job: job, Agent: fixture.assistant, Owner: fixture.owner, Now: time.Now(), settings: fixture.worker.settings})
	limit, isLimit := llm.LimitOf(err)
	if !isLimit {
		test.Fatalf("the refusal was swallowed instead of deferring the job: %v", err)
	}
	if limit.Until.Before(before.Add(100 * time.Second)) {
		test.Fatalf("the reset time was lost: %s", limit.Until)
	}
	if outcome := outcomeForJob(job, err, time.Now()); outcome.JobStatus != models.AgentJobQueued || outcome.FailureCount != 0 || outcome.NotBefore == nil || outcome.NotBefore.Before(limit.Until) {
		test.Fatalf("the job was not queued for the reset without a failure: %+v", outcome)
	}
	if *requestCount == 0 {
		test.Fatal("the fixture provider was never asked")
	}
}
