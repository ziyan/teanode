package voice

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// fakeProvider is a realtime transcription endpoint that accepts the
// session, keeps the audio it is sent, and says what the test scripts.
type fakeProvider struct {
	mutex         sync.Mutex
	authorization string
	query         string
	configured    map[string]any
	audioBytes    int
	script        func(connection *websocket.Conn)
}

func (self *fakeProvider) serve(t *testing.T) *httptest.Server {
	t.Helper()
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		func() {
			self.mutex.Lock()
			defer self.mutex.Unlock()
			self.authorization = request.Header.Get("Authorization")
			self.query = request.URL.Path + "?" + request.URL.RawQuery
		}()
		connection, err := upgrader.Upgrade(writer, request, nil)
		if err != nil {
			return
		}
		defer func() { _ = connection.Close() }()
		var configure map[string]any
		if err := connection.ReadJSON(&configure); err != nil {
			return
		}
		func() {
			self.mutex.Lock()
			defer self.mutex.Unlock()
			self.configured = configure
		}()
		_ = connection.WriteJSON(map[string]any{"type": "session.updated"})
		go func() {
			for {
				var message map[string]any
				if err := connection.ReadJSON(&message); err != nil {
					return
				}
				if message["type"] == "input_audio_buffer.append" {
					decoded, _ := base64.StdEncoding.DecodeString(message["audio"].(string))
					func() {
						self.mutex.Lock()
						defer self.mutex.Unlock()
						self.audioBytes += len(decoded)
					}()
				}
			}
		}()
		self.script(connection)
		time.Sleep(100 * time.Millisecond)
		_ = connection.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	}))
	t.Cleanup(server.Close)
	return server
}

// Two utterances, the second finished first: the drawer hears the speech
// boundaries and the words as they come, and the two final transcripts in
// the order they were spoken, each once, with what each cost.
func TestASessionTellsUtterancesInTheOrderSpoken(t *testing.T) {
	provider := &fakeProvider{script: func(connection *websocket.Conn) {
		for _, event := range []map[string]any{
			{"type": "input_audio_buffer.speech_started", "item_id": "first"},
			{"type": "input_audio_buffer.speech_stopped", "item_id": "first"},
			{"type": "input_audio_buffer.committed", "item_id": "first", "previous_item_id": nil},
			{"type": "input_audio_buffer.speech_started", "item_id": "second"},
			{"type": "conversation.item.input_audio_transcription.delta", "item_id": "first", "delta": "What is"},
			{"type": "input_audio_buffer.committed", "item_id": "second", "previous_item_id": "first"},
			{"type": "conversation.item.input_audio_transcription.completed", "item_id": "second", "transcript": " Also the plumber. ", "usage": map[string]any{"input_tokens": 20, "output_tokens": 5}},
			{"type": "conversation.item.input_audio_transcription.completed", "item_id": "first", "transcript": "What is on tomorrow?", "usage": map[string]any{"input_tokens": 30, "output_tokens": 8, "input_token_details": map[string]any{"text_tokens": 6, "audio_tokens": 24}}},
			// Said again: told once, and paid for once.
			{"type": "conversation.item.input_audio_transcription.completed", "item_id": "first", "transcript": "What is on tomorrow?", "usage": map[string]any{"input_tokens": 30, "output_tokens": 8}},
		} {
			_ = connection.WriteJSON(event)
		}
	}}
	server := provider.serve(t)
	session, err := Open(context.Background(), &Settings{BaseURL: "http" + strings.TrimPrefix(server.URL, "http") + "/v1", APIKey: "test-key", TranscriptionModel: "gpt-4o-transcribe", TranscriptionPrompt: "A person talking to their agent, Bertie.", SilenceMS: 500})
	if err != nil {
		t.Fatalf("Open: %s", err)
	}
	if err := session.Append(make([]byte, 4800)); err != nil {
		t.Fatalf("Append: %s", err)
	}
	if err := session.Append(make([]byte, 3)); err == nil {
		t.Fatal("an odd number of bytes is not 16-bit audio")
	}
	var told []*Event
	var costs []*Usage
	if err := session.Read(func(event *Event) { told = append(told, event) }, func(usage *Usage) { costs = append(costs, usage) }); err != nil {
		t.Fatalf("Read: %s", err)
	}
	var said []string
	for _, event := range told {
		said = append(said, event.VoiceEvent+":"+event.UtteranceID+":"+event.TranscriptText)
	}
	want := []string{
		"speechStarted:first:", "speechStopped:first:", "speechStarted:second:", "transcriptDelta:first:What is",
		"transcriptFinal:first:What is on tomorrow?", "transcriptFinal:second:Also the plumber.",
	}
	if strings.Join(said, "|") != strings.Join(want, "|") {
		t.Fatalf("told\n%s\nwant\n%s", strings.Join(said, "\n"), strings.Join(want, "\n"))
	}
	if told[4].UtteranceSequence != 1 || told[5].UtteranceSequence != 2 {
		t.Fatalf("numbered in the order spoken: %+v %+v", told[4], told[5])
	}
	if len(costs) != 2 || costs[0].InputTokens != 20 || costs[0].AudioInputTokens != 0 || costs[1].InputTokens != 6 || costs[1].AudioInputTokens != 24 {
		t.Fatalf("each transcription's cost: %+v", costs)
	}
	provider.mutex.Lock()
	defer provider.mutex.Unlock()
	if provider.authorization != "Bearer test-key" || provider.query != "/v1/realtime?intent=transcription" {
		t.Fatalf("reached as %q at %q", provider.authorization, provider.query)
	}
	encoded, _ := json.Marshal(provider.configured)
	for _, fragment := range []string{`"type":"transcription"`, `"rate":24000`, `"model":"gpt-4o-transcribe"`, `"prompt":"A person talking to their agent, Bertie."`, `"type":"server_vad"`, `"silence_duration_ms":500`} {
		if !strings.Contains(string(encoded), fragment) {
			t.Errorf("the session is configured with %s: %s", fragment, encoded)
		}
	}
	if provider.audioBytes != 4800 {
		t.Errorf("the audio reached the provider: %d bytes", provider.audioBytes)
	}
}

// A provider that refuses the configuration is said as the error of Open.
func TestARefusedSessionSaysWhy(t *testing.T) {
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		connection, err := upgrader.Upgrade(writer, request, nil)
		if err != nil {
			return
		}
		defer func() { _ = connection.Close() }()
		var configure map[string]any
		_ = connection.ReadJSON(&configure)
		_ = connection.WriteJSON(map[string]any{"type": "error", "error": map[string]any{"message": "model not supported in transcription sessions"}})
	}))
	defer server.Close()
	_, err := Open(context.Background(), &Settings{BaseURL: server.URL, APIKey: "k", TranscriptionModel: "something"})
	if err == nil || !strings.Contains(err.Error(), "model not supported") {
		t.Fatalf("refused: %v", err)
	}
}

// A failure holds its place in the order, and a later utterance waits for
// it; an utterance said to be committed twice is placed once.
func TestTheOrderHoldsAFailureInPlace(t *testing.T) {
	var order utteranceOrder
	var told []*Event
	for _, event := range []providerEvent{
		{Type: "input_audio_buffer.committed", ItemID: "a"},
		{Type: "input_audio_buffer.committed", ItemID: "b", PreviousItemID: "a"},
		{Type: "input_audio_buffer.committed", ItemID: "b", PreviousItemID: "a"},
		{Type: "conversation.item.input_audio_transcription.completed", ItemID: "b", Transcript: "second"},
		{Type: "conversation.item.input_audio_transcription.failed", ItemID: "a"},
		{Type: "conversation.item.input_audio_transcription.completed", ItemID: "c", Transcript: "third, finished before it was committed"},
		{Type: "input_audio_buffer.committed", ItemID: "c", PreviousItemID: "b"},
	} {
		told = append(told, order.translate(&event)...)
	}
	if len(told) != 3 || told[0].VoiceEvent != EventTranscriptFailed || told[0].UtteranceID != "a" ||
		told[1].UtteranceID != "b" || told[1].UtteranceSequence != 2 || told[2].UtteranceID != "c" || told[2].UtteranceSequence != 3 {
		t.Fatalf("told %+v", told)
	}
}

// The times the provider heard an utterance begin and end are told with it,
// and an utterance with no times is told with zeros.
func TestAnUtteranceIsToldWhereItWasHeard(t *testing.T) {
	var order utteranceOrder
	var told []*Event
	for _, event := range []providerEvent{
		{Type: "input_audio_buffer.speech_started", ItemID: "a", AudioStartMS: 1200},
		{Type: "input_audio_buffer.speech_stopped", ItemID: "a", AudioEndMS: 3400},
		{Type: "input_audio_buffer.committed", ItemID: "a"},
		{Type: "conversation.item.input_audio_transcription.completed", ItemID: "a", Transcript: "Hello there."},
		{Type: "input_audio_buffer.committed", ItemID: "b", PreviousItemID: "a"},
		{Type: "conversation.item.input_audio_transcription.completed", ItemID: "b", Transcript: "No times."},
	} {
		told = append(told, order.translate(&event)...)
	}
	if len(told) != 4 || told[0].UtteranceStartMS != 1200 || told[1].UtteranceEndMS != 3400 ||
		told[2].UtteranceStartMS != 1200 || told[2].UtteranceEndMS != 3400 || told[3].UtteranceStartMS != 0 || told[3].UtteranceEndMS != 0 {
		t.Fatalf("told %+v", told)
	}
	if len(order.startedMS) != 0 || len(order.stoppedMS) != 0 {
		t.Fatalf("the times of released utterances are forgotten: %v %v", order.startedMS, order.stoppedMS)
	}
}

func TestTheRealtimeAddressFollowsTheProvidersAddress(t *testing.T) {
	for base, want := range map[string]string{
		"":                           "wss://api.openai.com/v1/realtime?intent=transcription",
		"https://api.openai.com/v1/": "wss://api.openai.com/v1/realtime?intent=transcription",
		"http://localhost:8080/v1":   "ws://localhost:8080/v1/realtime?intent=transcription",
	} {
		if got, err := realtimeUrl(base); err != nil || got != want {
			t.Errorf("%q: %q %v", base, got, err)
		}
	}
	if _, err := realtimeUrl("ftp://example.com"); err == nil {
		t.Error("an address that is not http is refused")
	}
}

// Speak streams the audio as it comes, says what it cost, and says what a
// refusal said.
func TestSpeakStreamsTheAnswer(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var asked map[string]any
		_ = json.NewDecoder(request.Body).Decode(&asked)
		if asked["voice"] == "nobody" {
			writer.WriteHeader(http.StatusBadRequest)
			_, _ = writer.Write([]byte(`{"error":{"message":"no such voice"}}`))
			return
		}
		if request.Header.Get("Authorization") != "Bearer test-key" || asked["stream_format"] != "sse" || asked["instructions"] == nil {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		writer.Header().Set("Content-Type", "text/event-stream")
		_, _ = writer.Write([]byte("data: {\"type\":\"speech.audio.delta\",\"audio\":\"" + base64.StdEncoding.EncodeToString([]byte{1, 0, 2, 0}) + "\"}\n\n"))
		_, _ = writer.Write([]byte("data: {\"type\":\"speech.audio.done\",\"usage\":{\"input_tokens\":5,\"output_tokens\":7}}\n\n"))
	}))
	defer provider.Close()
	settings := &SpeechSettings{BaseURL: provider.URL + "/v1", APIKey: "test-key", SpeechModel: "gpt-4o-mini-tts", SpeechVoice: "marin"}
	var audio []byte
	usage, err := Speak(context.Background(), settings, "Hello there.", func(pcm []byte) error {
		audio = append(audio, pcm...)
		return nil
	})
	if err != nil || usage == nil || usage.InputTokens != 5 || usage.OutputTokens != 7 || string(audio) != "\x01\x00\x02\x00" {
		t.Fatalf("spoken %v %+v %v", audio, usage, err)
	}
	settings.SpeechVoice = "nobody"
	if _, err := Speak(context.Background(), settings, "Hello.", func([]byte) error { return nil }); err == nil || !strings.Contains(err.Error(), "no such voice") {
		t.Fatalf("a refusal says why: %v", err)
	}
	if _, err := Speak(context.Background(), settings, strings.Repeat("a", MaximumAnswerTextLength+1), func([]byte) error { return nil }); err == nil {
		t.Fatalf("a piece too long is refused")
	}
}

// Something the provider minded and went on after is told as a problem,
// which the drawer shows without ending the call; and a piece cut short is
// counted from its words.
func TestAProviderErrorIsAProblemNotTheEnd(t *testing.T) {
	var order utteranceOrder
	minded := providerEvent{Type: "error"}
	minded.Error = &struct {
		Message string `json:"message"`
		Code    string `json:"code"`
	}{Message: "the buffer was empty"}
	told := order.translate(&minded)
	if len(told) != 1 || told[0].VoiceEvent != EventProblem || told[0].ErrorMessage != "the buffer was empty" {
		t.Fatalf("told %+v", told)
	}
	if usage := EstimateSpeechUsage("twenty characters ok"); usage.InputTokens != 6 || usage.OutputTokens != 32 {
		t.Fatalf("estimated %+v", usage)
	}
}

// Without a pause set, the provider judges from the words when somebody
// has finished; a provider that cannot is asked again with a pause.
func TestATurnEndsByTheWordsOrAfterAPause(t *testing.T) {
	upgrader := websocket.Upgrader{}
	var mutex sync.Mutex
	var configurations []string
	isRefusingWords := false
	read := func() []string {
		mutex.Lock()
		defer mutex.Unlock()
		return append([]string(nil), configurations...)
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		connection, err := upgrader.Upgrade(writer, request, nil)
		if err != nil {
			return
		}
		defer func() { _ = connection.Close() }()
		for {
			_, message, err := connection.ReadMessage()
			if err != nil {
				return
			}
			var isRefusing bool
			func() {
				mutex.Lock()
				defer mutex.Unlock()
				configurations = append(configurations, string(message))
				isRefusing = isRefusingWords
			}()
			if isRefusing && strings.Contains(string(message), `"semantic_vad"`) {
				_ = connection.WriteJSON(map[string]any{"type": "error", "error": map[string]any{"message": "semantic_vad is not supported"}})
				continue
			}
			_ = connection.WriteJSON(map[string]any{"type": "session.updated"})
		}
	}))
	defer server.Close()

	session, err := Open(context.Background(), &Settings{BaseURL: server.URL, APIKey: "k", TranscriptionModel: "gpt-4o-transcribe"})
	if err != nil {
		t.Fatalf("open: %s", err)
	}
	_ = session.Close()
	if sent := read(); len(sent) != 1 || !strings.Contains(sent[0], `"type":"semantic_vad"`) || !strings.Contains(sent[0], `"eagerness":"medium"`) {
		t.Fatalf("the provider was not asked to judge from the words: %q", sent)
	}

	func() {
		mutex.Lock()
		defer mutex.Unlock()
		configurations, isRefusingWords = nil, true
	}()
	session, err = Open(context.Background(), &Settings{BaseURL: server.URL, APIKey: "k", TranscriptionModel: "gpt-4o-transcribe"})
	if err != nil {
		t.Fatalf("open with the fallback: %s", err)
	}
	_ = session.Close()
	if sent := read(); len(sent) != 2 || !strings.Contains(sent[1], `"type":"server_vad"`) || !strings.Contains(sent[1], `"silence_duration_ms":500`) {
		t.Fatalf("the fallback was not a pause: %q", sent)
	}
}
