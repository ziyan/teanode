package agent

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/recording"
	"github.com/ziyan/teanode/internal/recordingjobs"
	"github.com/ziyan/teanode/internal/storage"
)

// fakeTranscriptionSegment is one passage the fake provider answers with, in
// milliseconds from the start of the audio it was sent.
type fakeTranscriptionSegment struct {
	SpeakerLabel string
	StartMS      int64
	EndMS        int64
	Text         string
}

// fakeTranscriptionRequest is what the fake provider received for one piece.
type fakeTranscriptionRequest struct {
	AudioDurationMS   int64
	KnownSpeakerNames []string
	// WaveBytes is the whole file the provider was sent.
	WaveBytes []byte
	// Model and Prompt are the form fields of the request. Only the plain
	// model takes a prompt.
	Model  string
	Prompt string
	// IsMergeCheck is a request that carries one speaker's sample clip, which
	// is how the server asks whether a new label is an earlier one, not a piece.
	IsMergeCheck bool
}

// fakeMergeCheckClipLimitMS is the longest request that counts as a merge check
// when the fake is told to expect them: a sample clip is at most six seconds.
const fakeMergeCheckClipLimitMs = 6200

// fakeTranscriptionProvider speaks the file-transcription protocol of the
// speaker-separating model, so the whole job runs against the real client.
type fakeTranscriptionProvider struct {
	server   *httptest.Server
	lock     sync.Mutex
	requests []fakeTranscriptionRequest
	// answer decides the passages for the n-th request (counting from zero).
	answer func(requestIndex int, request fakeTranscriptionRequest) []fakeTranscriptionSegment
	// plainAnswer decides the words for the n-th request to a plain model
	// (counting from zero); plainStatus, when set, is the error status
	// they are refused with instead.
	plainAnswer func(plainIndex int, request fakeTranscriptionRequest) string
	plainStatus int
	// checkAnswer decides the passages for a merge check, which never reaches
	// answer. Without it the provider hears a voice it does not know and answers
	// with a letter. checkStatus, when set, is the error status checks are refused with.
	checkAnswer func(request fakeTranscriptionRequest) []fakeTranscriptionSegment
	checkStatus int
	// hasMergeChecks says the test uses pieces longer than a sample clip, so a
	// request of clip length is a merge check; other tests have short pieces.
	hasMergeChecks bool
	// hold, when set, is called with each request before it is answered, and
	// may block until the test lets it go or the client hangs up.
	hold func(requestContext context.Context, request fakeTranscriptionRequest)
	// inFlight is how many requests are being answered now, and maxInFlight
	// the most there have been at once.
	inFlight    int
	maxInFlight int
}

func (self *fakeTranscriptionProvider) setDiarizedAnswer(answer func(int, fakeTranscriptionRequest) []fakeTranscriptionSegment) {
	self.lock.Lock()
	defer self.lock.Unlock()
	self.answer = answer
}

func (self *fakeTranscriptionProvider) setMergeCheckAnswer(answer func(fakeTranscriptionRequest) []fakeTranscriptionSegment) {
	self.lock.Lock()
	defer self.lock.Unlock()
	self.checkAnswer = answer
}

func newFakeTranscriptionProvider(test *testing.T) *fakeTranscriptionProvider {
	test.Helper()
	provider := &fakeTranscriptionProvider{}
	provider.server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if err := request.ParseMultipartForm(64 << 20); err != nil {
			http.Error(writer, err.Error(), http.StatusBadRequest)
			return
		}
		file, _, err := request.FormFile("file")
		if err != nil {
			http.Error(writer, err.Error(), http.StatusBadRequest)
			return
		}
		defer func() { _ = file.Close() }()
		waveBytes, err := io.ReadAll(file)
		if err != nil {
			http.Error(writer, err.Error(), http.StatusBadRequest)
			return
		}
		received := fakeTranscriptionRequest{AudioDurationMS: int64(len(waveBytes)-44) / 32, KnownSpeakerNames: request.MultipartForm.Value["known_speaker_names[]"], WaveBytes: waveBytes, Model: request.FormValue("model"), Prompt: request.FormValue("prompt")}
		var requestIndex int
		var plainIndex int
		var answer func(requestIndex int, request fakeTranscriptionRequest) []fakeTranscriptionSegment
		var plainAnswer func(plainIndex int, request fakeTranscriptionRequest) string
		var plainStatus int
		var checkAnswer func(request fakeTranscriptionRequest) []fakeTranscriptionSegment
		var checkStatus int
		var hold func(requestContext context.Context, request fakeTranscriptionRequest)
		func() {
			provider.lock.Lock()
			defer provider.lock.Unlock()
			received.IsMergeCheck = provider.hasMergeChecks && strings.Contains(received.Model, "diarize") && received.AudioDurationMS <= fakeMergeCheckClipLimitMs
			requestIndex = len(provider.requests)
			plainIndex = 0
			for _, earlier := range provider.requests {
				if !strings.Contains(earlier.Model, "diarize") {
					plainIndex++
				}
			}
			provider.requests = append(provider.requests, received)
			answer = provider.answer
			plainAnswer, plainStatus = provider.plainAnswer, provider.plainStatus
			checkAnswer, checkStatus = provider.checkAnswer, provider.checkStatus
			hold = provider.hold
			provider.inFlight++
			provider.maxInFlight = max(provider.maxInFlight, provider.inFlight)
		}()
		defer func() {
			func() {
				provider.lock.Lock()
				defer provider.lock.Unlock()
				provider.inFlight--
			}()
		}()
		if hold != nil {
			hold(request.Context(), received)
		}
		if !strings.Contains(received.Model, "diarize") {
			if plainStatus != 0 {
				http.Error(writer, "refused", plainStatus)
				return
			}
			words := ""
			if plainAnswer != nil {
				words = plainAnswer(plainIndex, received)
			}
			writer.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(writer).Encode(map[string]any{"text": words, "usage": map[string]any{"type": "tokens", "input_tokens": 100, "output_tokens": 10, "input_token_details": map[string]any{"audio_tokens": 90, "text_tokens": 10}}})
			return
		}
		var segments []fakeTranscriptionSegment
		switch {
		case received.IsMergeCheck && checkStatus != 0:
			http.Error(writer, "refused", checkStatus)
			return
		case received.IsMergeCheck && checkAnswer != nil:
			segments = checkAnswer(received)
		case received.IsMergeCheck:
			segments = []fakeTranscriptionSegment{{SpeakerLabel: "A", StartMS: 100, EndMS: received.AudioDurationMS - 100, Text: "A voice."}}
		case answer != nil:
			segments = answer(requestIndex, received)
		}
		type wireSegment struct {
			ID      string  `json:"id"`
			Speaker string  `json:"speaker"`
			Start   float64 `json:"start"`
			End     float64 `json:"end"`
			Text    string  `json:"text"`
		}
		wireSegments := []wireSegment{}
		text := ""
		for index, segment := range segments {
			wireSegments = append(wireSegments, wireSegment{ID: "segment-" + string(rune('a'+index)), Speaker: segment.SpeakerLabel, Start: float64(segment.StartMS) / 1000, End: float64(segment.EndMS) / 1000, Text: segment.Text})
			text += segment.Text + " "
		}
		writer.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(writer).Encode(map[string]any{"text": text, "segments": wireSegments, "usage": map[string]any{"type": "duration", "seconds": float64(received.AudioDurationMS) / 1000}})
	}))
	test.Cleanup(provider.server.Close)
	return provider
}

func (self *fakeTranscriptionProvider) requestAt(index int) fakeTranscriptionRequest {
	self.lock.Lock()
	defer self.lock.Unlock()
	return self.requests[index]
}

func (self *fakeTranscriptionProvider) mostInFlight() int {
	self.lock.Lock()
	defer self.lock.Unlock()
	return self.maxInFlight
}

// diarizedRequestCount is how many requests went to the speaker-separating model.
func (self *fakeTranscriptionProvider) diarizedRequestCount() int {
	self.lock.Lock()
	defer self.lock.Unlock()
	count := 0
	for _, received := range self.requests {
		if strings.Contains(received.Model, "diarize") {
			count++
		}
	}
	return count
}

// mergeCheckRequests are the requests that asked whether a new label is an earlier one.
func (self *fakeTranscriptionProvider) mergeCheckRequests() []fakeTranscriptionRequest {
	self.lock.Lock()
	defer self.lock.Unlock()
	var checks []fakeTranscriptionRequest
	for _, received := range self.requests {
		if received.IsMergeCheck {
			checks = append(checks, received)
		}
	}
	return checks
}

func (self *fakeTranscriptionProvider) requestCount() int {
	self.lock.Lock()
	defer self.lock.Unlock()
	return len(self.requests)
}

// liveRecordingFixture is a capture whose pieces are added and transcribed one
// at a time, the way a phone uploads them while recording.
type liveRecordingFixture struct {
	test          *testing.T
	database      db.Database
	worker        *Agent
	files         storage.StreamFiles
	provider      *fakeTranscriptionProvider
	userId        string
	owner         *models.User
	assistant     *models.Agent
	source        *models.Recording
	nextStartMs   int64
	pieceCount    int
	configuration *config.Configuration
	claimedJobs   map[string]*models.AgentJob // by run
	pieceWaves    [][]byte
}

func newLiveRecordingFixture(test *testing.T) *liveRecordingFixture {
	test.Helper()
	if _, err := recording.NewAudioDecoder(test.Context()); err != nil {
		if os.Getenv("TEANODE_RECORDING_DECODER_REQUIRED") == "1" {
			test.Fatal(err)
		}
		test.Skip("descriptor-capable local media readers are unavailable")
	}
	database, closeDatabase := dbtest.AcquireDatabase(test)
	test.Cleanup(closeDatabase)
	store, err := storage.Open(&storage.Settings{Directory: test.TempDir()})
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { _ = store.Close() })
	provider := newFakeTranscriptionProvider(test)
	configuration := config.Default()
	configuration.Agent.Enabled = true
	configuration.Agent.Models.Transcription = "fixture:gpt-4o-transcribe-diarize"
	configuration.Agent.Models.Default = "fixture:summary-model"
	// The second pass is a request of its own, so tests that count the
	// provider's requests start without it and a test turns it on.
	configuration.Agent.Recording.IsAccurateWordsEnabled = new(false)
	configuration.Agent.Providers = []config.AgentProvider{{Name: "fixture", Kind: "openai", BaseURL: provider.server.URL, APIKey: "fixture-key", ModelEntries: []config.AgentModelEntry{{Model: "gpt-4o-transcribe-diarize"}, {Model: "summary-model"}}}}
	registry, err := llm.Open(&configuration.Agent)
	if err != nil {
		test.Fatal(err)
	}
	fixture := &liveRecordingFixture{test: test, database: database, files: store.(storage.StreamFiles), provider: provider, userId: dbtest.CreateUser(test, database, "live-owner"), configuration: configuration, claimedJobs: map[string]*models.AgentJob{}}
	fixture.worker = New(&Settings{Database: database, Storage: store, Registry: registry, Configuration: func() *config.Configuration { return configuration }})
	test.Cleanup(fixture.worker.Stop)
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		role, err := transaction.CreateRole(&models.Role{Name: "Live recording", Permissions: []models.Permission{models.PermissionAgentUse}})
		if err != nil {
			test.Fatal(err)
		}
		if _, err := transaction.CreateGroup(&models.Group{Name: "Live recorders", RoleIDs: []string{role.ID}, UserIDs: []string{fixture.userId}}); err != nil {
			test.Fatal(err)
		}
		fixture.owner, err = transaction.GetUser(fixture.userId)
		if err != nil {
			test.Fatal(err)
		}
		fixture.assistant, err = transaction.CreateAgent(&models.Agent{UserID: fixture.userId, Name: "Live assistant", Enabled: true})
		if err != nil {
			test.Fatal(err)
		}
		fixture.source, err = transaction.CreateRecording(&models.Recording{UserID: fixture.userId, ClientRecordingID: "live-capture", RecordingOrigin: models.RecordingOriginCapture})
		if err != nil {
			test.Fatal(err)
		}
	})
	return fixture
}

// liveSpeechWave is mono 16 kHz speech-like audio: a tone with a short silence
// every second, which passes the screening a voice sample goes through.
func liveSpeechWave(durationMs int64, toneStep float64) []byte {
	samples := make([]byte, durationMs*32)
	for sampleIndex := 0; sampleIndex < len(samples)/2; sampleIndex++ {
		if sampleIndex%16000 > 2000 {
			binary.LittleEndian.PutUint16(samples[sampleIndex*2:], uint16(int16(4000*math.Sin(float64(sampleIndex)*toneStep))))
		}
	}
	return recordingjobs.ReferenceWave(samples)
}

// addPiece uploads the next piece of the capture, starting gapMS after the
// previous one ended, and returns its media.
func (self *liveRecordingFixture) addPiece(durationMs, gapMs int64) *models.RecordingMedia {
	self.test.Helper()
	self.nextStartMs += gapMs
	self.pieceCount++
	// Each piece has its own tone, so a test can tell whose audio it was sent.
	waveBytes := liveSpeechWave(durationMs, 0.05+0.03*float64(self.pieceCount))
	self.pieceWaves = append(self.pieceWaves, waveBytes)
	digest := sha256.Sum256(waveBytes)
	digestText := hex.EncodeToString(digest[:])
	var media *models.RecordingMedia
	dbtest.RunTransactionOn(self.test, self.database, func(transaction db.Transaction) {
		var err error
		media, err = transaction.CreateRecordingMedia(self.userId, &models.RecordingMedia{RecordingID: self.source.ID, ClientMediaID: "piece-" + string(rune('a'+self.pieceCount)), OriginalFilename: "piece.wav", OriginalContentType: "audio/wav", OriginalSizeBytes: int64(len(waveBytes)), OriginalSHA256: digestText, TimelineStartMS: self.nextStartMs, MediaDurationMS: durationMs}, 16<<20, 64<<20)
		if err != nil {
			self.test.Fatal(err)
		}
	})
	mediaStore := recording.New(self.database, self.files)
	if _, err := mediaStore.PutPart(self.test.Context(), self.userId, media.ID, 0, digestText, waveBytes); err != nil {
		self.test.Fatal(err)
	}
	if _, _, err := mediaStore.Complete(self.test.Context(), self.userId, media.ID); err != nil {
		self.test.Fatal(err)
	}
	self.nextStartMs += durationMs
	return media
}

// queue makes the run for a piece, the way the sweep does, and claims its job
// without running it.
func (self *liveRecordingFixture) queue(media *models.RecordingMedia) *models.RecordingTranscriptRun {
	self.test.Helper()
	var transcriptRun *models.RecordingTranscriptRun
	dbtest.RunTransactionOn(self.test, self.database, func(transaction db.Transaction) {
		var err error
		transcriptRun, err = self.worker.Recordings().QueueRecordingTranscription(transaction, self.userId, media.ID, "initial", false)
		if err != nil {
			self.test.Fatal(err)
		}
	})
	dbtest.RunTransactionOn(self.test, self.database, func(transaction db.Transaction) {
		jobs, err := transaction.ClaimAgentJobs("live-worker", 100, time.Now())
		if err != nil {
			self.test.Fatal(err)
		}
		for _, claimed := range jobs {
			if claimed.Kind == models.AgentJobRecording && claimed.SubjectID == transcriptRun.ID {
				self.claimedJobs[transcriptRun.ID] = claimed
			}
		}
	})
	if self.claimedJobs[transcriptRun.ID] == nil {
		self.test.Fatal("the piece's job was not claimed")
	}
	return transcriptRun
}

// execute runs the claimed job of a queued run and returns what the job returned.
func (self *liveRecordingFixture) execute(transcriptRun *models.RecordingTranscriptRun) error {
	self.test.Helper()
	return self.executeIn(self.test.Context(), transcriptRun)
}

// executeIn is execute with the context the job runs in, which a test cancels
// to stop the server in the middle of a request.
func (self *liveRecordingFixture) executeIn(ctx context.Context, transcriptRun *models.RecordingTranscriptRun) error {
	run := &Run{Job: self.claimedJobs[transcriptRun.ID], Agent: self.assistant, Owner: self.owner, settings: self.worker.settings}
	return self.worker.handlerFor(models.AgentJobRecording)(ctx, run)
}

// finishJob records how a claimed job ended, the way the worker does, so a
// Deferral puts it back in the queue with its wait.
func (self *liveRecordingFixture) finishJob(transcriptRun *models.RecordingTranscriptRun, jobError error) {
	self.test.Helper()
	job := self.claimedJobs[transcriptRun.ID]
	outcome := outcomeForJob(job, jobError, time.Now())
	dbtest.RunTransactionOn(self.test, self.database, func(transaction db.Transaction) {
		if _, err := transaction.FinishAgentJob(job.ID, job.ClaimID, outcome); err != nil {
			self.test.Fatal(err)
		}
	})
}

// claimAgain claims the jobs that are due at a moment, and keeps the ones for
// runs of this capture, as the worker's next tick would.
func (self *liveRecordingFixture) claimAgain(at time.Time) {
	self.test.Helper()
	dbtest.RunTransactionOn(self.test, self.database, func(transaction db.Transaction) {
		jobs, err := transaction.ClaimAgentJobs("live-worker", 100, at)
		if err != nil {
			self.test.Fatal(err)
		}
		for _, claimed := range jobs {
			if claimed.Kind == models.AgentJobRecording {
				self.claimedJobs[claimed.SubjectID] = claimed
			}
		}
	})
}

// queueWithoutClaim makes the run for a piece and its job, and leaves the job
// as the queue holds it.
func (self *liveRecordingFixture) queueWithoutClaim(media *models.RecordingMedia) *models.RecordingTranscriptRun {
	self.test.Helper()
	var transcriptRun *models.RecordingTranscriptRun
	dbtest.RunTransactionOn(self.test, self.database, func(transaction db.Transaction) {
		var err error
		transcriptRun, err = self.worker.Recordings().QueueRecordingTranscription(transaction, self.userId, media.ID, "initial", false)
		if err != nil {
			self.test.Fatal(err)
		}
	})
	return transcriptRun
}

// transcribe queues a piece and runs its job to the end.
func (self *liveRecordingFixture) transcribe(media *models.RecordingMedia) *models.RecordingTranscriptRun {
	self.test.Helper()
	transcriptRun := self.queue(media)
	if err := self.execute(transcriptRun); err != nil {
		self.test.Fatal(err)
	}
	dbtest.RunTransactionOn(self.test, self.database, func(transaction db.Transaction) {
		var err error
		transcriptRun, err = transaction.GetRecordingTranscriptRun(self.userId, transcriptRun.ID)
		if err != nil || transcriptRun.RecordingProcessingState != models.RecordingProcessingComplete {
			self.test.Fatal("the piece did not complete", err, transcriptRun)
		}
	})
	return transcriptRun
}

// timeline reads what a client would draw: segments in order with corrections
// and speakers projected.
func (self *liveRecordingFixture) timeline() []*models.RecordingTranscriptSegment {
	self.test.Helper()
	var segments []*models.RecordingTranscriptSegment
	dbtest.RunTransactionOn(self.test, self.database, func(transaction db.Transaction) {
		var err error
		segments, _, _, err = transaction.ReadRecordingTranscriptTimelinePage(self.userId, self.source.ID, 0, 250)
		if err != nil {
			self.test.Fatal(err)
		}
		if err := transaction.ProjectRecordingTranscriptTextCorrections(self.userId, segments); err != nil {
			self.test.Fatal(err)
		}
		if err := transaction.ProjectRecordingSpeakerCorrections(self.userId, segments); err != nil {
			self.test.Fatal(err)
		}
	})
	return segments
}
