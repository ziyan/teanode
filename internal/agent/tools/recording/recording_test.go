package recording

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

type recordingTestRun struct {
	tools.Run
	operations            tools.Operations
	observedEvidenceCount int
}

func (self *recordingTestRun) ObserveRecordingEvidence() { self.observedEvidenceCount++ }

func (self *recordingTestRun) Operations() tools.Operations { return self.operations }

type recordingTestOperations struct {
	operationName string
	variables     map[string]any
	responseJson  string
	err           error
}

func (self *recordingTestOperations) Permissions() *models.EffectivePermissions {
	return &models.EffectivePermissions{}
}
func (self *recordingTestOperations) Execute(ctx context.Context, document string, variables map[string]any, answered any) error {
	self.variables = variables
	if self.err != nil {
		return self.err
	}
	if self.responseJson != "" {
		return json.Unmarshal([]byte(self.responseJson), answered)
	}
	response := `{"ListRecordings":[]}`
	if strings.Contains(document, "ReadRecording(") {
		self.operationName = "ReadRecording"
		response = `{"ReadRecording":{"recording":{"id":"fixture-recording"},"mediaFiles":[{"id":"fixture-media","recordingUploadState":"complete"}]}}`
	}
	return json.Unmarshal([]byte(response), answered)
}

func TestSuccessfulOwnedEvidenceReadsNotifyTheTrustedObserver(test *testing.T) {
	for _, testCase := range []struct{ operation, operationName string }{
		{"read-playback", "ReadRecordingPlayback"}, {"list", "ListRecordings"}, {"read", "ReadRecording"}, {"versions", "ReadRecordingProcessing"},
		{"timeline", "ReadRecordingTranscriptTimeline"}, {"transcript", "ReadRecordingTranscript"},
		{"speakers", "ReadRecordingSpeakers"}, {"text-corrections", "ReadRecordingTranscriptTextCorrections"},
		{"reference-invalidations", "ReadRecordingReferenceInvalidations"}, {"learning", "ReadRecordingLearning"},
		{"limits", "ReadRecordingLimits"}, {"availability", "ReadRecordingTranscriptionAvailability"},
		{"models", "ListAgentModels"}, {"passage-offset", "ReadRecordingTranscriptPassageOffset"},
	} {
		test.Run(testCase.operation, func(test *testing.T) {
			responseJson, err := json.Marshal(map[string]any{testCase.operationName: map[string]any{}})
			if err != nil {
				test.Fatal(err)
			}
			operations := &recordingTestOperations{responseJson: string(responseJson)}
			run := &recordingTestRun{operations: operations}
			arguments, err := json.Marshal(map[string]any{"operation": testCase.operation, "recording_id": "fixture-recording", "media_id": "fixture-media", "transcript_run_id": "fixture-run", "passage_start_ms": 200, "passage_end_ms": 500})
			if err != nil {
				test.Fatal(err)
			}
			result, err := runRecording(tools.WithRun(test.Context(), run), &tools.Call{Arguments: arguments})
			if err != nil {
				test.Fatal(err)
			}
			expectedEvidenceCount := 1
			switch testCase.operation {
			case "limits", "availability", "models", "passage-offset":
				expectedEvidenceCount = 0
			}
			if run.observedEvidenceCount != expectedEvidenceCount || !result.Untrusted {
				test.Fatal("incorrect evidence observer notification")
			}
			operations.err = errorprefix.New("recording: owned read refused")
			if _, err := runRecording(tools.WithRun(test.Context(), run), &tools.Call{Arguments: arguments}); err == nil || run.observedEvidenceCount != expectedEvidenceCount {
				test.Fatal("failed read notified the observer")
			}
		})
	}
}
func TestRecordingToolUsesAccountAPIAndMarksEvidenceUntrusted(test *testing.T) {
	operations := &recordingTestOperations{}
	run := &recordingTestRun{operations: operations}
	result, err := runRecording(tools.WithRun(test.Context(), run), &tools.Call{Arguments: json.RawMessage(`{"operation":"read","recording_id":"fixture-recording"}`)})
	if err != nil {
		test.Fatal(err)
	}
	if !result.Untrusted || operations.operationName != "ReadRecording" || operations.variables["recordingId"] != "fixture-recording" || !strings.Contains(result.Content, "/api/v1/recordings/media/fixture-media") {
		test.Fatal("tool bypassed shared semantics or trusted source evidence")
	}
	for _, arguments := range []string{`{"operation":"activate_microphone"}`, `{"operation":"read"}`, `{"operation":"delete"}`} {
		if _, err := runRecording(tools.WithRun(context.Background(), run), &tools.Call{Arguments: json.RawMessage(arguments)}); err == nil {
			test.Fatal("invalid recording action accepted")
		}
	}
}

func TestPlaybackPreparationIsAWriteAndReadyPlaybackIsARead(test *testing.T) {
	recordingTool := tools.Build().Get("recording")
	for _, fixture := range []struct {
		operation    string
		expectedRisk tools.Risk
	}{{"prepare-playback", tools.RiskWrite}, {"read-playback", tools.RiskRead}} {
		arguments, err := json.Marshal(map[string]any{"operation": fixture.operation, "media_id": "fixture-media"})
		if err != nil {
			test.Fatal(err)
		}
		if recordingTool.RiskOf(arguments) != fixture.expectedRisk {
			test.Fatal("local playback preparation has the wrong risk")
		}
	}
}

// The tool shows the generated summary and who wrote the title, and only sets the owner flag when asked.
func TestRecordingToolReadsTheSummaryAndOffersTheOwnerFlag(test *testing.T) {
	operations := &recordingTestOperations{responseJson: `{"ReadRecording":{"recording":{"id":"fixture-recording","recordingTitle":"Launch plan","recordingTitleSource":"generated","recordingSummary":"They moved the launch."},"mediaFiles":[]}}`}
	run := &recordingTestRun{operations: operations}
	result, err := runRecording(tools.WithRun(test.Context(), run), &tools.Call{Arguments: json.RawMessage(`{"operation":"read","recording_id":"fixture-recording"}`)})
	if err != nil || !strings.Contains(result.Content, "recordingSummary") || !strings.Contains(result.Content, "recordingTitleSource") {
		test.Fatal("read dropped the summary or the title source", err)
	}
	properties := recordingParameters(map[string]any{})
	property, isPresent := properties["is_account_owner"].(map[string]any)
	if !isPresent || !strings.Contains(property["description"].(string), "only when the person says") {
		test.Fatal("is_account_owner is missing or does not say when to set it")
	}
	operations.responseJson = `{"CorrectRecordingSpeaker":{}}`
	arguments := `{"operation":"speaker-confirm","recording_id":"fixture-recording","expected_source_generation":2,"client_correction_id":"stable","attempt_id":"fixture-attempt","local_speaker_id":"local","passage_start_ms":-1,"passage_end_ms":-1,"is_account_owner":true}`
	if _, err := runRecording(tools.WithRun(test.Context(), run), &tools.Call{Arguments: json.RawMessage(arguments)}); err != nil || operations.variables["isAccountOwner"] != true {
		test.Fatal("the owner flag did not reach the mutation", err)
	}
	operations.responseJson = `{"NameRecordingTemporarySpeaker":true}`
	if _, err := runRecording(tools.WithRun(test.Context(), run), &tools.Call{Arguments: json.RawMessage(`{"operation":"temporary-speaker-name","recording_id":"fixture-recording","speaker_label":"Speaker 2","confirmed_name":"Participant Two"}`)}); err != nil || operations.variables["speakerLabel"] != "Speaker 2" || operations.variables["confirmedName"] != "Participant Two" {
		test.Fatal("naming a temporary speaker did not reach the mutation", err, operations.variables)
	}
	if tools.Build().Get("recording").RiskOf(json.RawMessage(`{"operation":"temporary-speaker-name"}`)) != tools.RiskWrite {
		test.Fatal("naming a speaker is not a write")
	}
	operations.responseJson = `{"SeparateRecordingTemporarySpeaker":true}`
	if _, err := runRecording(tools.WithRun(test.Context(), run), &tools.Call{Arguments: json.RawMessage(`{"operation":"speaker-separate","recording_id":"fixture-recording","speaker_label":"Speaker 9"}`)}); err != nil || operations.variables["speakerLabel"] != "Speaker 9" || operations.variables["recordingId"] != "fixture-recording" {
		test.Fatal("separating a merged speaker did not reach the mutation", err, operations.variables)
	}
	if tools.Build().Get("recording").RiskOf(json.RawMessage(`{"operation":"speaker-separate"}`)) != tools.RiskWrite {
		test.Fatal("separating a speaker is not a write")
	}
	operations.responseJson = `{"UpdateRecordingMetadata":{}}`
	if _, err := runRecording(tools.WithRun(test.Context(), run), &tools.Call{Arguments: json.RawMessage(`{"operation":"metadata","recording_id":"fixture-recording","expected_source_generation":2,"recorded_at":"2031-03-04T05:06:00Z"}`)}); err != nil {
		test.Fatal("the tool requires a title to change the date", err)
	}
	if _, isPresent := operations.variables["recordingTitle"]; isPresent {
		test.Fatal("an absent title was sent")
	}
}
