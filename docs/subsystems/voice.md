# Voice

A person can talk to their agent in the drawer, like a phone call. They press
the telephone beside send; what they say streams to this server while they say
it, the server streams it on to the provider's realtime transcription, and each
utterance the provider finishes hearing is sent as an ordinary turn, the way a
typed message is. The answer is written for the ear and read aloud as it is
written, and the person can cut in on it.

## The path

```
microphone ── AudioWorklet (24 kHz PCM16, 100 ms frames)
   │  binary frames over /api/v1/agent/voice
   ▼
voice socket (internal/api/v1api/apigraph/agent_voice.go)
   │  input_audio_buffer.append
   ▼
provider realtime transcription (internal/voice)
   │  speech started/stopped, committed, transcript deltas and completions
   ▼
voice socket ── speechStarted, transcriptDelta, transcriptFinal … ──▶ drawer
                                                                      │
                               AskAgent, surface "voice" ◀────────────┘
```

**The provider detects speech.** The session asks for `semantic_vad`: the
provider says when somebody starts and stops talking and commits each
utterance itself, judging from what was said whether the person has
finished, so a pause after the agent's name or in the middle of a thought
does not send half a sentence. Nothing in TeaNode decides where a turn ends.
When `agent.voice.silenceMS` is set, or the provider refuses `semantic_vad`,
the session asks for `server_vad` instead, which ends a turn after a pause
that long (500 milliseconds for the fallback). That is why
`gpt-live-transcribe` and `gpt-realtime-whisper`, which need the application
to commit each turn, are refused by the configuration. Speech-start events
reach the drawer as soon as the provider sends them, which is what cutting in
on a spoken answer will be built on.

**The socket transcribes and speaks; it starts no turns.** It signs the person in (a token in the
first message, or the session cookie from a page of this server), finds their
agent, checks the agent's budget, opens the provider's session with the
operator's key, which never leaves the server, and relays both ways. Each
transcription's usage is recorded against the agent with the kind `voice`, so
it counts toward the day like any model call. A session lasts at most 30
minutes and ends after a minute in which the drawer sends nothing; a muted
microphone sends `stillHere` every 20 seconds instead of audio.

**The drawer sends the turn.** A final transcript goes through the drawer's
own `send`, with what the person is viewing, exactly as if typed, except that
its surface is `voice`. So a spoken turn steers a running turn, answers an open
question card, and crosses instances the way a typed one does. A pause longer
than the provider waits in the middle of a request makes two utterances,
and the second reaches the running turn as a follow-up.

**Order and duplicates.** The provider commits utterances in the order they
were spoken (each names the one before it) but may finish transcribing them in
any order. `internal/voice` holds each finished transcript until every earlier
one is finished or has failed, numbers them, and tells each once; the drawer
sends each utterance id once.

**What the agent is told.** The `voice` surface says the words were
transcribed, so a name may be misheard, and asks for answers written for the
ear: the answer first, a few short spoken sentences, no tables, headings or
code, numbers said as a person says them, at most one question, and a check
before acting on a misheard name, sum or day. The transcription itself is told
whom the person is talking to, which is what gets the agent's name spelled
right.

**Speaking the answer.** The drawer follows the conversation's events as it
always does; in voice mode it also cuts each turn's text into sentences as the
deltas stream in (the first sentence alone, so the answer starts at once, then
a few at a time), leaves out code blocks and what only means something on a
screen (Markdown marks, web addresses), and asks the socket to speak each
piece (`speakAnswer`). The socket calls the provider's text-to-speech
(`gpt-4o-mini-tts` by default) with the operator's key and streams the audio
back (`answerAudio`, then `answerAudioDone`), and the drawer plays the pieces
in order in the same audio context the microphone is read in, asking for the
next few while one plays. The stored `message` event repeats what the deltas
said, so only what they missed is spoken, and an event replayed after a
reconnection is never spoken twice. A question card is read out; a
confirmation card says it needs approving on screen. A turn is spoken when
voice mode saw it start, or from the moment the person spoke into it. Each
person chooses the voice on their agent's settings, with a sample to listen
to, or tells the agent mid-call (`agent_profile`, `speech_voice`); the next
sentence is read in it. Empty is the server's `speechVoice`.

**Cutting in.** When the provider says somebody started talking while an
answer plays, the answer drops to a murmur at once and pauses where it is if
they keep on for more than 0.6 seconds. What they said then decides: if its
words follow the answer's own, it is the answer heard back through the
microphone, so it is dropped and the answer goes on from where it paused; a
noise that transcribes to nothing also lets it go on. Anything else is the
person: the answer ends, the audio still being made is cancelled, the rest
of the message being written at that moment is not spoken, and the turn they
said goes with `interruptedAnswer`, what was played to them (a piece cut off
counts only up to its last whole word) and what was not. The agent reads
that ahead of their words for that turn, so it never assumes they heard what
they did not. Their turn steers the running turn as a typed one would; the
stop button stops it.

**Voice mode in the drawer.** Pressing the telephone puts the drawer in
voice mode: the box is replaced by a meter of five bars that follows how loud
the microphone or the answer is, green while the provider says it hears speech,
in the accent while the answer plays, and breathing slowly while the agent
works; beside it the words heard so far, stop for a running turn, the
microphone button, and the red handset that hangs up. The conversation stays visible above it. The box comes back only
when the person hangs up, or listening stops on its own (a lost
connection, a refused microphone).

**Muting the microphone.** The microphone button lets the person say a word
to somebody else without the agent hearing it. The microphone's track is
disabled, so nothing of them is heard, drawn on the meter, or taken for
speaking over an answer, and answers go on being read aloud. Silence is sent
for six seconds, longer than the longest `silenceMS` allowed and than the
four seconds the provider waits on an unfinished sentence, so that what
was being said ends there as an utterance; after that no audio is sent, so
nothing is transcribed or counted. The mute lasts for that call only.

**Safari on a phone.** The audio context is made and resumed in the same tap
that asks for the microphone, before anything is waited on, and the capture
node is connected to the speakers through a gain of zero, since WebKit only
runs nodes that reach them. Nothing is played.

**Echo.** The answer would be heard back through the microphone and taken
for the person, and on a phone, where the speaker sits beside the
microphone, the browser's echo cancellation leaves a good deal of it. Four
things stand against it:

- The browser's echo cancellation, asked for and reported in the first
  message (the server logs what was granted), with the answer played in the
  same audio context the microphone is read in.
- How loud it is. While the answer plays and the provider hears nobody, the
  drawer learns how much of the answer reaches the microphone. When the
  provider then says somebody started talking, the drawer listens for 0.4
  seconds: only a microphone well above that echo (two and a half times)
  counts as the person and quietens the answer. Anything else is the echo:
  the answer plays on and that utterance is dropped, whatever it was
  transcribed as.
- Its words. An utterance of three words or more that follows what was just
  played is the echo too.
- The person's hand. While an answer plays, tapping the meter cuts it short,
  and what they say next carries how much they heard. A browser that grants
  no echo cancellation at all sends nothing while the answer plays.

On a phone Safari is asked for its play-and-record audio session, so the
answer comes out of the speaker. Headphones avoid the echo altogether.

The iPhone and Android apps rely on the phone's own echo cancelling, and it
is not enough out of the speaker or the earpiece: most at the start of a
call, the greeting by the person's name came back transcribed as words they
never said. So unless the call plays into headphones or AirPods, the apps
send nothing while the answer or one of their own sounds plays, and for 0.4
seconds after; tapping cuts an answer short. In headphones the microphone
stays open and the person can talk over the answer. The "mm-hmm" below is
made only in headphones, since it plays while the person talks.

**Never silent for long.** A call feels live when the other side answers at
once. The model says nothing before or between looks: the client itself says
"One second" and "Still on it" in the agent's voice while it works (below),
so words of the model's own there were said twice, and a small model asked
for a few words before each look said a new one in every round of a long
turn. While the person talks at length, the client itself
makes the small sounds a listener makes: "mm-hmm" and "uh-huh", spoken once at
the start of the call in the agent's voice, played quietly at a pause after
four seconds of talking and at most every six seconds, never over an answer or
with the microphone muted. A sound the microphone hears back is taken out of the
transcript. The line of suggested replies the dashboard draws as buttons is
never read out.

**Sounds the call makes by itself.** A call with gaps in it feels like a
dead line, so the drawer and the apps fill them, in the agent's voice. The
server sends their words with `ready`, in the agent's language
(`internal/voice/cues.go`, `voiceCues`: English, Chinese and Japanese), and
the client has each spoken once at the start of the call and keeps it in
memory. They are:

- a greeting by the person's first name, played when the call opens unless
  the person spoke first;
- an acknowledgement ("Okay.", "Sure.", in turn so the same one never plays
  twice running) when a new turn has had no answer heard for 0.7 seconds,
  but not for a thanks or a goodbye (`noAcknowledgementPhrases`);
- a busy acknowledgement ("Got it.") when the person adds something while a
  turn they started is still running;
- "Still on it." when such a turn has been quiet for seven seconds, at most
  every twenty seconds and twice a turn.

None plays over an answer, over the person, while the microphone is muted
or over another cue, and a cue fades out the moment an answer starts. When
the person talked while one played, its words are taken out of what they
were heard saying, and an utterance that was only the cue is dropped.

**Ending the call.** On a spoken surface the agent is offered `end_call`.
When the person says goodbye or that they are done, it says a short
goodbye and calls it, and the turn ends there: nobody is left on the line to
hear more, and a model asked again after its goodbye went on looking things
up. A call is never ended when the person's last words were a question: a
small model that answered one hung up on them. The client hangs up as the red handset would, once the
turn is done and the goodbye has played, or eight seconds after at the
latest, and not if the person is heard talking first.

**After the call.** A spoken turn marks its conversation
(`agent_conversation.last_spoken_at`). For fifteen minutes after, a turn the
agent wakes into by itself in that conversation (background work finishing,
a resumed turn, an answer it promised later) is worded to be read aloud, so a
report on long work that was handed to a subagent during the call is heard
like the rest of it.

**Where the time goes.** For each spoken turn the client measures, on its
own clock, the waits from the person stopping talking to the words being
transcribed, to the turn beginning, to its first words, to the first of the
answer heard, and to the first cue, and sends them on the socket
(`turnTiming`). The server keeps them thirty days
(`agent_voice_turn_timing`). `ReadAgentVoiceTimings`, `teanode agent voice
timings` and the `agent_usage` tool with `whose: calls` give the medians and
the slowest tenth over the latest hundred turns, all together and by
surface; the speaking voice setting shows how quickly calls answer.

**A quick model, and a larger one for hard questions.** Where the operator
set `agent.voice.askModel`, a spoken turn is answered by that model, which
starts speaking sooner. It is offered `think_harder`: for a hard question,
several steps of reasoning, advice, a calculation, code, it says a short line
("Let me think about that properly"), which is spoken at once, and calls the
tool; the next round, and the rest of the turn, is the model typed turns use,
with the same conversation and tools.

The same hand-off serves typed turns. Where the operator set
`agent.models.quick`, a turn a person types in the dashboard, the extension,
the app or a chat app starts on that model, is offered `think_harder`, and
hands anything that needs reasoning to the ask model. A turn from the command
line, the API or mail, one the agent started itself (a goal's check-in, a subagent, background work), one whose person chose their own
model, and one the depth judgement chose to dig on all start on the ask model
as before.

## Dictation

Dictation puts the words a person says into a box and sends nothing: the agent
conversation's box, a chat's box, the journal's "Your words", or the box that
sends an instruction to a coding session. It is the same socket as a call,
`/api/v1/agent/voice`, opened with a hello that says `purpose: "dictation"` and
`dictationPlace`: `agent`, `chat`, `journal` or `coding`. A
hello with no purpose is a call, as before; any other purpose or place is
refused. The socket already only transcribes and starts no turn, so dictation
changes two things: the transcription is told what the words are for (a message
to the agent, to people in a chat, a page of the journal's own words, or an
instruction to a coding agent, which names files, functions and commands, where
a call is told whom the person is talking to), and nothing is read aloud (a
`speakAnswer` is answered with `answerAudioFailed`). The socket streams
`transcriptDelta` and `transcriptFinal` for each utterance, and the client puts
each final transcript into the box at the cursor, to be edited and sent or saved
by the person. It needs what a call needs: voice on, an agent that is on, and
budget; each transcription is paid for by the agent as `voice`, and the log says
"started dictating". A client offers it when `ReadAgentVoice.isVoiceAvailable`
is true.

## Voice messages

A voice message is a recording sent in a chat, with its words written under it.
It does not use the realtime socket: the app or the page records a file
(AAC in an m4a on the iPhone and in Safari, WebM and Opus in Chrome and
Firefox), uploads it with `isVoiceMessage=true`, and posts it with `AskAgent`
and `voiceMessageAttachmentId`. The server makes the recording one mono AAC file
(`internal/voicemessage`, ffmpeg and ffprobe reading the upload through a file
descriptor under the protocol and format whitelist recordings use), measures it,
and, after the message is posted, writes its words through the provider's file
transcription: the model of `agent.voice` (`transcriptionModel`), through its
provider, with the names of the people in the chat as the prompt. Every voice
message gets its words, so that the people and the agents reading the chat have
them as text beside the recording: the sender's agent pays, as `voice`, or when
it cannot, the agent of a member who has it read the chat, or else any other
member's (`VoiceMessagePayer`). With voice off, or no agent in the chat on and
within its budget, the message is posted with `transcript_state` `off` and plays
with no words. Any member of the chat can then ask for them
(`TranscribeChatVoiceMessage`, Transcribe under the bubble, `teanode agent
conversation transcribe`, the conversation tool's `transcribe`): their own
agent pays, the words are written at once (or not at all, leaving the message as
it was), and every member sees them. The same goes for words that failed. A
message is between half a second and two minutes long. A voice message
is not a call and starts no agent turn; what an agent reads of one, and how a
transcript is retried, is in `conversations.md`.

`ReadAgentVoice.isVoiceMessageAvailable` is true when ffmpeg was found on the
server, and is answered for a person whose agent is off, or who may only chat.

## Configuration

`agent.voice` in `docs/configuration.md`: on or off, which provider of kind
`openai`, the model (`gpt-4o-transcribe` by default), the pause that ends a
turn, and, when no pause is set, how eagerly the provider judges from the
words that the person has finished (`eagerness`: low waits longer, high
answers sooner, medium by default). It is on the server's agent settings page and in `teanode settings`. The
drawer asks `ReadAgentVoice` whether to show the microphone. The transcripts of
voice messages and recordings' second pass use its provider and
`transcriptionModel` too; they need voice on only for voice messages.

## What it does not do yet

- Approve a confirmation card by voice: it is read out, and approved on
  screen.
- Measure interruption latency and false cut-ins across devices and rooms
  (#347); headphones avoid echo altogether.
- Refresh what the transcription is told as the conversation moves on (#346).
- Voice in the browser extension's drawer, whose page has a microphone
  permission of its own.
- Keep listening across a dropped connection: the drawer says it stopped, and
  the person presses the button again.
