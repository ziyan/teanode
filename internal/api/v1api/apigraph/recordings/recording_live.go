package recordings

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gorilla/mux"
	"github.com/gorilla/websocket"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/voicesocket"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/deferutil"
	"github.com/ziyan/teanode/internal/util/errorprefix"
	"github.com/ziyan/teanode/internal/voice"
)

// Live words of a recording: a phone or browser capturing a recording
// streams the microphone over a websocket, this server streams it on to the
// provider's realtime transcription as voice mode does (internal/voice), and
// tells the socket what is heard with times on the recording's timeline.
// Each finished utterance is kept (models.RecordingLiveUtterance) until the
// saved audio has been transcribed with speakers; it is shown in the
// timeline meanwhile. The audio streamed here is not kept, and what the
// provider says is never given to the agent, to memory or to knowledge.

// recordingLiveStreamStartMaximumMS bounds where on the timeline a stream
// may say it begins: the longest a recording can be.
const recordingLiveStreamStartMaximumMs int64 = 7 * 24 * 60 * 60 * 1000

// recordingLiveTextBytesMaximum bounds the words of one utterance kept and
// told; the provider's words are somebody else's, and a limit is cheaper
// than trusting them to be short.
const recordingLiveTextBytesMaximum = 4096

// recordingLiveBeyondAudioMS is how far past the audio it was given the
// provider may place an utterance before its times are not believed.
const recordingLiveBeyondAudioMs int64 = 5000

// recordingLiveCleanText makes the provider's words safe to keep and show:
// valid UTF-8, no control characters, at most recordingLiveTextBytesMaximum
// bytes, and trimmed unless it is part of an utterance still being heard.
func recordingLiveCleanText(text string, isPartial bool) string {
	text = strings.ToValidUTF8(text, "")
	text = strings.Map(func(character rune) rune {
		switch {
		case character == '\n' || character == '\t':
			return ' '
		case unicode.IsControl(character) || character == ' ' || character == ' ':
			return -1
		}
		return character
	}, text)
	if len(text) > recordingLiveTextBytesMaximum {
		cut := recordingLiveTextBytesMaximum
		for cut > 0 && !utf8.RuneStart(text[cut]) {
			cut--
		}
		text = text[:cut]
	}
	if isPartial {
		return text
	}
	return strings.TrimSpace(text)
}

// recordingLiveTimes places an utterance on the recording's timeline from
// the session-relative times the provider gave, or from the audio handed to
// it when it gave none. previousEndMS is where the last utterance ended.
func recordingLiveTimes(startMs, endMs, previousEndMs, appendedMs, streamStartMs int64) (int64, int64) {
	if endMs <= 0 || endMs < startMs {
		startMs, endMs = max(startMs, previousEndMs), appendedMs
	}
	endMs = min(endMs, appendedMs+recordingLiveBeyondAudioMs)
	startMs = max(0, min(startMs, endMs))
	return streamStartMs + startMs, streamStartMs + endMs
}

// recordingLiveView is the websocket a capture streams its microphone to.
func (self *RecordingResolver) recordingLiveView(response http.ResponseWriter, request *http.Request) {
	configuration := self.Config.Current()
	provider := configuration.Agent.VoiceProvider()
	if !configuration.Agent.Recording.IsLiveTranscriptionOn() || provider == nil || self.AgentWorker() == nil {
		http.Error(response, "live transcription is off on this server", http.StatusForbidden)
		return
	}
	recordingId := mux.Vars(request)["recordingId"]
	// The session cookie is taken only from a page of this server, as voice
	// takes it; a token in the hello is taken from anywhere.
	isFromThisServer := request.Header.Get("Origin") != "" && api.FromThisServer(request)
	sessionUsername := api.UsernameFromRequest(request)
	upgrader := websocket.Upgrader{CheckOrigin: api.FromThisServer}
	connection, err := upgrader.Upgrade(response, request, nil)
	if err != nil {
		return
	}
	defer func() { _ = connection.Close() }()
	connection.SetReadLimit(voice.MaximumFrameBytes + 1024)
	socket := voicesocket.New(connection)
	refuse := func(refusalReason string) {
		_ = socket.Say(&voice.Event{VoiceEvent: voice.EventRefused, ErrorMessage: refusalReason})
	}

	// Who this is, and where on the timeline the stream begins, come with
	// the first message.
	_ = connection.SetReadDeadline(time.Now().Add(self.HelloWait))
	var hello struct {
		VoiceEvent    string `json:"voiceEvent"`
		Authorization string `json:"authorization"`
		StreamStartMS int64  `json:"streamStartMS"`
	}
	if messageType, helloBytes, err := connection.ReadMessage(); err != nil || messageType != websocket.TextMessage || json.Unmarshal(helloBytes, &hello) != nil || hello.VoiceEvent != "hello" {
		refuse("the first message says hello")
		return
	}
	if hello.StreamStartMS < 0 || hello.StreamStartMS > recordingLiveStreamStartMaximumMs {
		refuse("the stream starts somewhere on the recording's timeline")
		return
	}
	username := ""
	switch {
	case strings.TrimSpace(hello.Authorization) != "":
		username = self.UsernameOfToken(request, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(hello.Authorization), "Bearer ")))
	case isFromThisServer:
		username = sessionUsername
	}
	if username == "" {
		refuse("sign in first")
		return
	}
	found, err := self.AgentOfPerson(username)
	if err != nil {
		refuse(errorprefix.ForPerson(err))
		return
	}
	var owner *models.User
	// requireCapture is what has to stay true for the stream to go on: the
	// agent's day has room, the recording is the caller's and its capture
	// has not stopped. A recording that is not the caller's is not found,
	// as it is nowhere else.
	requireCapture := func() error {
		return self.Database.Transaction(func(tx db.Transaction) (err error) {
			if owner == nil {
				if owner, err = tx.GetUserByUsername(username); err != nil || owner == nil {
					return errorprefix.Errorf("apigraph: sign in first")
				}
			}
			if !self.Config.Current().Agent.Recording.IsLiveTranscriptionOn() {
				return errorprefix.Errorf("apigraph: live transcription was turned off")
			}
			recording, err := tx.GetRecording(owner.ID, recordingId)
			if err != nil {
				return errorprefix.Errorf("apigraph: that recording was not found")
			}
			if !db.IsRecordingCaptureLive(recording.RecordingCaptureState) {
				return errorprefix.Errorf("apigraph: that recording is not being captured")
			}
			return agent.RequireBudget(tx, self.Config.Current(), found, owner, time.Now())
		})
	}
	if err := requireCapture(); err != nil {
		refuse(errorprefix.ForPerson(err))
		return
	}

	ctx, cancel := context.WithTimeout(request.Context(), self.VoiceSessionLongest)
	defer cancel()
	model := configuration.Agent.Voice.EffectiveTranscriptionModel()
	session, err := voice.Open(ctx, &voice.Settings{
		BaseURL: provider.BaseURL, APIKey: provider.APIKey,
		TranscriptionModel:  model,
		TranscriptionPrompt: recordingLivePrompt(owner),
		SilenceMS:           configuration.Agent.Voice.SilenceMS,
	})
	if err != nil {
		log.Warningf("%s's live transcription of a recording could not start: %s", username, err)
		refuse("the transcription could not start: " + errorprefix.ForPerson(err))
		return
	}
	defer func() { _ = session.Close() }()
	if err := socket.Say(&voice.Event{VoiceEvent: voice.EventReady, SampleRate: voice.SampleRate}); err != nil {
		return
	}
	started := time.Now()
	log.Noticef("%s started live transcription of a recording at %d ms", username, hello.StreamStartMS)
	defer func() {
		log.Noticef("%s stopped live transcription of a recording after %s", username, time.Since(started).Round(time.Second))
	}()

	// What the provider hears goes back as it comes, on the recording's
	// timeline, and each transcription is paid for from the agent's day like
	// any model call.
	usageModel := provider.Name + ":" + model
	var previousEndMs int64
	read := make(chan error, 1)
	go func() {
		defer deferutil.Recover()
		read <- deferutil.Protect(func() error {
			return session.Read(func(event *voice.Event) {
				switch event.VoiceEvent {
				case voice.EventTranscriptDelta:
					event.TranscriptText = recordingLiveCleanText(event.TranscriptText, true)
				case voice.EventSpeechStarted:
					event.UtteranceStartMS += hello.StreamStartMS
				case voice.EventSpeechStopped:
					event.UtteranceEndMS += hello.StreamStartMS
				case voice.EventTranscriptFinal:
					event.TranscriptText = recordingLiveCleanText(event.TranscriptText, false)
					startMs, endMs := recordingLiveTimes(event.UtteranceStartMS, event.UtteranceEndMS, previousEndMs, session.AppendedMS(), hello.StreamStartMS)
					previousEndMs = endMs - hello.StreamStartMS
					event.UtteranceStartMS, event.UtteranceEndMS = startMs, endMs
					if event.TranscriptText != "" {
						self.saveRecordingLiveUtterance(username, owner.ID, recordingId, event)
					}
				}
				_ = socket.Say(event)
			}, func(usage *voice.Usage) {
				agent.RecordUsage(self.Database, found.ID, "", usageModel, "voice", llm.Usage{PromptTokens: usage.InputTokens, AudioInputTokens: usage.AudioInputTokens, CompletionTokens: usage.OutputTokens})
			})
		})
	}()
	go func() {
		defer deferutil.Recover()
		select {
		case err := <-read:
			if err != nil {
				_ = socket.Say(&voice.Event{VoiceEvent: voice.EventError, ErrorMessage: "the transcription stopped: " + errorprefix.ForPerson(err)})
			}
		case <-ctx.Done():
			_ = socket.Say(&voice.Event{VoiceEvent: voice.EventError, ErrorMessage: "the session reached its end; stream again"})
		}
		// Either way the socket ends with it, which ends the loop below.
		_ = connection.Close()
	}()

	checkedAt := time.Now()
	for {
		_ = connection.SetReadDeadline(time.Now().Add(self.VoiceSilenceLongest))
		messageType, messageBytes, err := connection.ReadMessage()
		if err != nil {
			return
		}
		if messageType == websocket.BinaryMessage {
			if time.Since(checkedAt) > self.VoiceBudgetRecheck {
				checkedAt = time.Now()
				if err := requireCapture(); err != nil {
					_ = socket.Say(&voice.Event{VoiceEvent: voice.EventError, ErrorMessage: errorprefix.ForPerson(err)})
					return
				}
			}
			if err := session.Append(messageBytes); err != nil {
				_ = socket.Say(&voice.Event{VoiceEvent: voice.EventError, ErrorMessage: errorprefix.ForPerson(err)})
				return
			}
			continue
		}
		var said struct {
			VoiceEvent string `json:"voiceEvent"`
		}
		if json.Unmarshal(messageBytes, &said) != nil {
			continue
		}
		if said.VoiceEvent == "stop" {
			return
		}
	}
}

// saveRecordingLiveUtterance keeps one utterance for the timeline. A
// capture that stopped while it was being transcribed refuses it, which is
// right: the saved audio has it.
func (self *RecordingResolver) saveRecordingLiveUtterance(username, userId, recordingId string, event *voice.Event) {
	utteranceId := event.UtteranceID
	if len(utteranceId) > 128 {
		utteranceId = utteranceId[:128]
	}
	if err := self.Database.Transaction(func(tx db.Transaction) error {
		return tx.SaveRecordingLiveUtterance(userId, recordingId, &models.RecordingLiveUtterance{
			UtteranceID: utteranceId, UtteranceStartMS: event.UtteranceStartMS, UtteranceEndMS: event.UtteranceEndMS, TranscriptText: event.TranscriptText,
		})
	}); err != nil {
		log.Warningf("%s's live words of a recording could not be kept: %s", username, err)
	}
}

// recordingLivePrompt tells the transcription what is being heard, which
// helps it spell names.
func recordingLivePrompt(owner *models.User) string {
	prompt := "People talking in a meeting that is being recorded."
	if name := strings.TrimSpace(owner.Name); name != "" {
		prompt += " One of them is " + name + "."
	}
	return prompt
}
