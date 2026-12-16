# Natural voice calls: answer at once, never leave silence, and let work go on while the person talks

This ExecPlan is a living document. The sections Progress, Surprises & Discoveries, Decision Log, and Outcomes & Retrospective must be kept up to date as work proceeds.

It builds on the voice call described in `docs/subsystems/voice.md` (the drawer's voice mode, `ios_voice` and `android_voice` calls) and on the study of an open-source voice and screen agent that starts acting while the person is still talking and keeps talking while its tools run.


## Purpose / Big Picture

A call with the agent works today, but it does not yet sound like a person on the other end. After a request there is a silence of a second or more before anything is heard; on the iPhone and Android the silence is longer still, because a call turn there is judged for depth and searches longer before the model is asked anything; nobody answers when the call connects; the small sounds a listener makes ("mm-hmm") exist only in the dashboard and only in English; when the agent is busy with a long piece of work the person hears nothing until it is done; when they say something while it works nothing tells them they were heard; work handed to the background reports back in words written for a screen; and the call can only be ended with a button.

After this plan:

- The agent picks up: when a call connects the person hears a short greeting in the agent's voice and language ("Hi, Sam."), at once.
- The silence after a request is masked the way people mask it: if no answer has started a moment after they stop talking, a short acknowledgement plays ("Okay.", "Sure.", "Mm, let me see."), chosen to fit, never twice in a row the same, and never over an answer.
- What they say while the agent works is acknowledged at once ("Got it."), and steers the running turn as it does today.
- A long stretch of tool work is not dead air: after several seconds with nothing played, a short "Still on it." plays, at most once in a while.
- "Mm-hmm" and "uh-huh" while the person talks at length play on all three clients, in the agent's language.
- Long work is handed to the background and reported back, spoken, when it ends, while the line stays free.
- "Thanks, bye" ends the call: the agent says goodbye and the client hangs up when the goodbye has played.
- Calls from the iPhone and Android start answering as fast as the dashboard's.
- Every spoken turn records where the time went, from the moment the person stopped talking to the moment they heard the answer, on all three clients; the dashboard, the CLI and the agent's own usage tool show the medians, so the next improvement is chosen from numbers.

To see it working: start a call in the drawer (or the app), hear the greeting, ask "what's on my calendar tomorrow", hear "Okay." or the agent's own "Let me check." within about a second, then the answer; ask for something long ("find every receipt from last month and total them"), hear it handed off, keep talking about something else, and hear the result when it is ready; say "thanks, bye" and the call ends after the goodbye. `teanode agent voice timings` prints the medians of the last spoken turns.


## Progress

- [x] (2026-12-15) Studied the open-source agent (partial transcripts judged for a complete request, tool calls run beside the conversation, delegated jobs that report back, per-step timing logs) and TeaNode's voice call, socket, surfaces, ask loop and the three clients.
- [x] (2026-12-15) Milestone 1: server: spoken-surface parity, voice cues and greeting in the `ready` event, `end_call`, background work reported in the voice style, eagerness setting, timing storage and reads (GraphQL, CLI, tool).
- [x] (2026-12-15) Milestone 2: dashboard drawer: greeting, acknowledgements, busy acknowledgement, still-working cue, localized backchannel, hang up on `end_call`, timings sent; the voice settings show the medians.
- [x] (2026-12-15) Milestone 3: iPhone: the same as the drawer, including backchannel; the speaking voice page shows the medians, the server's voice page sets eagerness.
- [x] (2026-12-15) Milestone 4: Android: the same.
- [x] (2026-12-15) Milestone 5: docs (`voice.md`, `command-line.md`, configuration), deployed, TestFlight and Android tester builds sent.
- [x] (2026-12-15) First call on an iPhone, on the speaker: it heard itself, hung up after a question, and said "One second" in every round. Fixed (see below) and deployed; Android build 501900 and a TestFlight build carry the app half.
- [ ] Try a call again on each of the dashboard, the iPhone and Android, and read the timings back.


## Surprises & Discoveries

- Three checks in the ask loop name only the drawer's spoken surface `voice`, not `ios_voice` and `android_voice` (`ask.go` graph recall started early, `effort.go` skipping the depth judgement, `graph_recall.go` the shorter knowledge search). A call from the phone is therefore judged for depth before the model is asked anything, a second or more of silence the dashboard does not have. `isSpokenSurface` exists and is used elsewhere.
- The provider's transcription (`gpt-4o-transcribe`) writes words only after it has decided the utterance ended, so there are no words to act on mid-sentence. Starting before the person finishes, as the studied agent does, would need a second transcription of the audio so far every second (twice the cost) or a model that streams words while the person talks and leaves the end of the turn to the application (`gpt-realtime-whisper`, refused by our configuration today). That is left for after the timings say how much of the silence is the end-of-turn wait.
- The backchannel words are English only (`BACKCHANNEL_WORDS`), so an agent speaking Chinese or Japanese says "Mm-hmm." in English.
- A turn woken by finished background work has the surface `background`, whose prompt says nothing about voice, so on a call its answer is written for a screen and then read aloud.
- The server makes at most four pieces of speech at once for a call. Asking for every cue's sound when the call opens took that room from the first answer, so cues got an allowance of their own (three) and clients ask for them one at a time.
- On the iPhone's speaker the phone's echo cancelling let the call's own voice through, most in the first seconds: the greeting by the person's first name came back transcribed as two short phrases the person never said, each taken as a turn. The apps now hold the microphone while they speak, unless the call is in headphones, and make the backchannel only there.
- A small quick model called `end_call` right after answering a question, in the same message as the answer, and the loop asked it again after the goodbye: it went on calling the weather tool four more times, saying a new "One second" before each, after the call had hung up. Asked for a few words before each look, the model said them in every round despite "once a turn".
- A failed tool result comes back wrapped as untrusted data, so the loop's check for three identical failures, which looked for `{"error"` at the start, never counted one.
- A new table must be given a storage usage area (`internal/storageusage/areas.go`); the test that says so runs only against a database, so a run without one passes.


## Decision Log

- Decision: mask latency with short cues played by the client, in the agent's voice, rendered once per call through the existing `speakAnswer`, rather than asking the model to speak first. Rationale: the model's own "Let me check." comes only after its first tokens; a cue plays the moment the person stops. The cue texts come from the server in the `ready` event, in the agent's language, so all three clients say the same words. Date: 2026-12-15.
- Decision: the acknowledgement plays only when no answer audio has started 700 ms after the final transcript was sent, and not for a turn whose text is a thanks or a goodbye. Rationale: a fast answer needs no filler, and "Okay." before "You're welcome" sounds wrong. Date: 2026-12-15.
- Decision: `end_call` is a tool offered on spoken surfaces only; clients hang up after the audio playing when its call is seen. Rationale: the model knows when the person is done; a client rule on the words "bye" would cut off "bye the way". Date: 2026-12-15.
- Decision: a turn woken in a conversation that had a spoken turn in the last fifteen minutes is written for the ear. Recorded as `last_spoken_at` on the conversation, set when a spoken turn starts. Rationale: the wake does not know whether a call is open (it may be on another instance), and a recent spoken turn is what makes reading it aloud likely; a screen reader of the same words loses only formatting. Date: 2026-12-15.
- Decision: timings are kept per spoken turn in a table for 30 days, and shown as medians and the 90th percentile of the last 100. Rationale: the point is to choose the next improvement from where the time goes. Date: 2026-12-15.
- Decision: not in this plan: acting on partial words mid-sentence, a speech-to-speech model in front, and ignoring speech not meant for the agent. Each costs a second transcription, a second model or a judgement on every utterance; the timings decide whether they are worth it. Date: 2026-12-15.
- Decision: off headphones the apps send nothing while the answer or a cue plays, and for 0.4 seconds after; the person cuts in by tapping. Rationale: echo cancelling on the speaker leaves enough to be transcribed, and a mistranscribed echo (a name heard as other words) cannot be matched against what was said. In headphones nothing comes back, so the microphone stays open there. Date: 2026-12-15.
- Decision: `end_call` ends the turn, and is refused when the person's last words end in a question mark. The model says nothing before tools; the client's cues fill the wait. Rationale: the first real call. Date: 2026-12-15.
- Decision: cue words are taken out of a transcript as whole words in order, and only for an utterance that overlapped a cue playing; a cue in a language written without spaces is matched as its text. Rationale: "Okay." is also the start of real words, and matching inside Chinese or Japanese words is safe only when the cue was surely heard back. Date: 2026-12-15.
- Decision: a client measures the first turn to begin after the words were sent, by its `asked` event or AskAgent's answer, whichever comes first. Rationale: neither alone is always seen first; a turn the agent woke into at that very moment would be measured instead, which skews one sample at most. Date: 2026-12-15.

## Outcomes & Retrospective

Built on every surface in one change and deployed. The first call on a real iPhone showed the phone's echo cancelling does not keep the call's own voice out of the microphone on the speaker, and that a small model hangs up and narrates when asked to; both were fixed the same morning. Still not heard: the cue audio and its fade under an answer with the microphone held, a call in headphones with the backchannel, and the hang up after a real goodbye. The first timings read back will say whether the end-of-turn wait or the first words of the model is the larger part, which decides the next step.


## Context and Orientation

The call path: the client streams 24 kHz PCM16 over `/api/v1/agent/voice` (`internal/api/v1api/apigraph/agent_voice.go`); the socket relays it to the provider's realtime transcription (`internal/voice/voice.go`) with `semantic_vad`, and sends back `speechStarted`, `speechStopped`, `transcriptDelta`, `transcriptFinal`. The client sends each final transcript as an ordinary turn (`AskAgent`) with surface `voice`, `ios_voice` or `android_voice`, follows the conversation's events, cuts the answer into sentences and asks the socket to speak them (`speakAnswer`, answered by `answerAudio`, `answerAudioDone`); `cancelAnswer` drops pieces. The web client is `web/src/voice/voiceSession.ts` (the socket, capture, backchannel) and `web/src/voice/voiceAnswer.ts` (following turns, playing, echo, cutting in); the iPhone's is `ios/TeaNode/Sources/VoiceCall.swift`, Android's `android/app/src/main/java/com/teanode/app/calls/AgentVoiceCall.kt`.

The prompt for a spoken turn is `voiceOverlay` in `internal/agent/surface.go`. Spoken surfaces are recognized by `isSpokenSurface` in `internal/agent/ask.go`. Background work (`subagent`, `survey` left running) wakes the conversation through `internal/agent/background.go` with surface `background`.


## Plan of Work

Server. Replace the three `Surface == "voice"` checks with `isSpokenSurface`. Add to the voice socket's `ready` event a `voiceCues` object for the agent's language (`greeting` with the person's first name, `acknowledgements`, `busyAcknowledgements`, `stillWorking`, `backchannels`, `goodbyeWords` not needed), built in `internal/voice/cues.go` for `en`, `zh`, `ja`, English for anything else. Add `agent.voice.eagerness` (`low`, `medium`, `high`, `auto`; empty is `medium`) passed to `semantic_vad`. Add the `end_call` tool (risk read, spoken surfaces only) whose result tells the model to say a short goodbye if it has not. Add `last_spoken_at` to `agent_conversation`, set when a spoken turn starts; a `background` turn in a conversation spoken in within fifteen minutes gets the voice overlay and a situation line saying the person may be listening. Extend `voiceOverlay` with: hand work that will take more than a minute to the background (`subagent` without waiting) and say it will report back; use contractions and plain spoken openers; call `end_call` when the person says goodbye. Add the socket message `turnTiming` (run id and the measured durations), stored in `agent_voice_turn_timing`; `ReadAgentVoiceTimings` (GraphQL, medians and 90th percentile of the last 100 for the caller's agent, by client), `teanode agent voice timings`, and the `agent_usage` tool's `voice_timings` action.

Clients (each the same rules). On `ready`, render each cue text once through `speakAnswer` (they are a handful of short pieces, paid like any speech) and keep the audio. Play the greeting when the call is ready. After a final transcript is sent, start a 700 ms timer; if nothing of an answer has played by then, and the words are not a thanks or goodbye, play an acknowledgement (rotate, never the same twice running). When the person's utterance goes into a turn that is already running, play a busy acknowledgement instead, at once. While a spoken turn runs and nothing has played for 7 seconds, play "still working", at most every 20 seconds. Backchannel uses the server's words. On a `tool_call` event named `end_call` in a followed turn, hang up once the answer audio has finished (at most 8 seconds later). Measure and send `turnTiming`. Cues never play over an answer, while muted, or while an answer is paused for a cut-in; a cue that is playing stops the moment an answer starts.


## Concrete Steps

From the repository root, on `feat/natural-voice-calls`. Server tests: `make test`, or one package with `TEANODE_TEST_DATABASE_HOST=<container ip> go test -mod=vendor ./internal/agent/ ./internal/voice/ ./internal/api/v1api/apigraph/ -run <names>`. Web: `npx tsc`, `npx vitest run src/voice`. iPhone: `ios.yml` in CI. Android: `./gradlew :kit:test :app:testDebugUnitTest` in `android/`.


## Validation and Acceptance

- A call from each client: the greeting plays within a second of connecting; a calendar question is followed by an acknowledgement or the answer within about a second of stopping; "thanks, bye" ends the call after the goodbye.
- Unit tests: cue texts per language; `isSpokenSurface` used by all three checks; the eagerness setting reaches `semantic_vad`; `end_call` offered only on spoken surfaces; a background wake after a spoken turn gets the voice overlay and one after a typed turn does not; timings stored and summarized; client cue timing rules (acknowledgement only after 700 ms of silence, never over an answer, rotation).
- `teanode agent voice timings` prints medians after a few calls.


## Idempotence and Recovery

The migration adds a nullable column and a table; its reverse drops them. Cues are rendered per call and cached in memory only. Nothing here changes what a turn does with the person's data.


## Interfaces and Dependencies

`voice.Event` gains `VoiceCues *Cues` on `ready`. `internal/voice` gains `CuesFor(language, firstName string) *Cues`. The socket accepts `{"voiceEvent":"turnTiming", ...}`. `models.AgentConversation` gains `LastSpokenAt *time.Time`; `models.AgentVoiceTurnTiming` is new. `db.Transaction` gains `CreateAgentVoiceTurnTiming`, `ListAgentVoiceTurnTimings`, `MarkAgentConversationSpoken`.
