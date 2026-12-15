import { authorization } from '../api'
import { AnswerPlayer, AnswerVoice, type AnswerRunEvent, type InterruptedAnswer } from './voiceAnswer'
import { Backchannel, BackchannelTiming, withoutBackchannel } from './voiceBackchannel'
import {
  CuePlayer,
  CueRotation,
  CueTiming,
  HANG_UP_WITHIN_MS,
  TurnTimingMeter,
  isAcknowledgementWanted,
  withoutCueWords,
  type CueKind,
  type VoiceCues,
} from './voiceCues'

// Voice: the person talking to their agent in the drawer. The microphone
// streams to the server over a websocket as they speak; the server has it
// transcribed and says back what it heard (internal/voice). Each finished
// utterance is handed to the drawer once, in the order spoken, and the
// drawer sends it the way it sends what was typed. The answers are spoken
// back through the same socket (voiceAnswer).

// VoiceEvent is one thing the server says on the voice socket.
export type VoiceEvent = {
  voiceEvent: string
  utteranceId?: string
  utteranceSequence?: number
  transcriptText?: string
  errorMessage?: string
  sampleRate?: number
  answerSegmentId?: string
  // Some of a spoken answer's audio: base64 of mono 16-bit PCM.
  answerAudio?: string
  // With ready, on a call: the words of the sounds the drawer makes by
  // itself, in the agent's language.
  voiceCues?: VoiceCues
}

// VoiceCallbacks are what a session tells the drawer.
export type VoiceCallbacks = {
  // Listening: the server and the provider are ready for speech.
  onListening: () => void
  // The provider hears somebody talking, or no longer does.
  onHearing: (isHearing: boolean) => void
  // The words of the utterance being heard, so far; empty clears them.
  onCaption: (captionText: string) => void
  // A finished utterance: once each, in the order spoken. When it cut in
  // on a spoken answer, how much of that answer was heard.
  onTranscript: (transcriptText: string, interruptedAnswer?: InterruptedAnswer) => void
  // An answer is being spoken, or no longer is.
  onSpeaking: (isSpeaking: boolean) => void
  // Something the person should be told; isEnding says listening stopped.
  onProblem: (problemText: string, isEnding: boolean) => void
  // Listening stopped, for whatever reason.
  onEnded: () => void
}

// TranscriptTracker keeps the caption of each utterance being heard and
// lets each finished one through once, whatever the socket repeats.
export class TranscriptTracker {
  private captions = new Map<string, string>()
  private told = new Set<string>()
  private currentId = ''

  // accept reads one event and says what changed: the caption to show
  // now, a finished transcript to send, or a failed utterance.
  accept(event: VoiceEvent): { captionText?: string; transcriptText?: string; isNotHeard?: boolean } {
    const utteranceId = event.utteranceId ?? ''
    switch (event.voiceEvent) {
      case 'speechStarted':
        this.currentId = utteranceId
        if (!this.captions.has(utteranceId)) this.captions.set(utteranceId, '')
        return { captionText: this.captions.get(utteranceId) ?? '' }
      case 'transcriptDelta': {
        if (this.told.has(utteranceId)) return {}
        const captionText = (this.captions.get(utteranceId) ?? '') + (event.transcriptText ?? '')
        this.captions.set(utteranceId, captionText)
        return { captionText }
      }
      case 'transcriptFinal':
      case 'transcriptFailed': {
        if (!utteranceId || this.told.has(utteranceId)) return {}
        this.told.add(utteranceId)
        this.captions.delete(utteranceId)
        const next = this.currentId === utteranceId ? '' : (this.captions.get(this.currentId) ?? '')
        if (event.voiceEvent === 'transcriptFailed') return { captionText: next, isNotHeard: true }
        const transcriptText = (event.transcriptText ?? '').trim()
        return transcriptText ? { captionText: next, transcriptText } : { captionText: next }
      }
    }
    return {}
  }
}

// voiceSocketAddress is the voice websocket on this server.
export function voiceSocketAddress(location: Location): string {
  return `${location.protocol === 'https:' ? 'wss:' : 'ws:'}//${location.host}/api/v1/agent/voice`
}

// END_CALL_TOOL is the tool the agent ends a call with, after its goodbye.
const END_CALL_TOOL = 'end_call'

// CUE_TICK_MS is how often the call looks for a cue that fits.
const CUE_TICK_MS = 100

// SPOKEN_RUN_FORGOTTEN_MS is how long a spoken turn may say nothing before
// it is taken for ended.
const SPOKEN_RUN_FORGOTTEN_MS = 10 * 60 * 1000

// MAXIMUM_BUFFERED_BYTES is how much audio may wait to be sent before
// frames are dropped rather than queued: a connection that slow is better
// told about than heard seconds late.
const MAXIMUM_BUFFERED_BYTES = 1 << 20

// MUTED_TAIL_MS is how long silence goes on being sent once the microphone
// is muted: longer than the longest pause the server may be set to wait
// for, so that what was being said ends there as an utterance.
const MUTED_TAIL_MS = 6000

// STILL_HERE_INTERVAL_MS is how often a muted microphone tells the server
// the call goes on; it ends a socket that sends nothing for a minute.
const STILL_HERE_INTERVAL_MS = 20000

// MicrophoneMute decides what a muted microphone sends: silence for a
// moment, then no audio at all (nothing to transcribe, nothing to count),
// and now and then a word that the call goes on.
export class MicrophoneMute {
  private mutedAt?: number
  private lastSentAt = 0

  isMuted(): boolean {
    return this.mutedAt !== undefined
  }

  setMuted(isMuted: boolean, now: number) {
    if (isMuted === this.isMuted()) return
    this.mutedAt = isMuted ? now : undefined
  }

  // frame says what to do with one frame of captured audio: send it,
  // send that the call goes on instead, or send nothing.
  frame(now: number): 'audio' | 'stillHere' | 'nothing' {
    if (this.mutedAt === undefined || now - this.mutedAt < MUTED_TAIL_MS) {
      this.lastSentAt = now
      return 'audio'
    }
    if (now - this.lastSentAt < STILL_HERE_INTERVAL_MS) return 'nothing'
    this.lastSentAt = now
    return 'stillHere'
  }
}

// VoiceSession is one stretch of listening, from the button pressed to the
// button pressed again.
export class VoiceSession {
  private socket?: WebSocket
  private stream?: MediaStream
  private context?: AudioContext
  private analyser?: AnalyserNode
  private samples?: Float32Array<ArrayBuffer>
  private answers?: AnswerVoice
  private backchannel?: Backchannel
  private backchannelTiming = new BackchannelTiming()
  private backchannelTimer?: number
  private microphoneMute = new MicrophoneMute()
  private isEnded = false
  private isReady = false
  private tracker = new TranscriptTracker()
  // The cues (voiceCues): what they say, their audio, and when they fit.
  private cues?: VoiceCues
  private cuePlayer?: CuePlayer
  private cueTiming = new CueTiming()
  private cueRotation = new CueRotation()
  private cueTimer?: number
  private turnTimingMeter = new TurnTimingMeter('voice', (turnTiming) =>
    this.sendJSON({ voiceEvent: 'turnTiming', turnTiming }),
  )
  // The turns the person started or spoke into on this call that are still
  // running: when each was last heard of, and whether it waits on the
  // person (a question or a confirmation), which is not working.
  private spokenRuns = new Map<string, { lastEventAt: number; isWaitingOnPerson: boolean }>()
  // Whether the provider hears the person talking now.
  private isPersonTalking = false
  // Whether the utterance being heard overlapped a cue, which the
  // microphone may have heard back.
  private hasUtteranceOverlappedCue = false
  // The agent said goodbye and ended the call: hung up once its turn is
  // done and its goodbye played, or after a while.
  private pendingHangUp?: { agentRunId: string; at: number; isRunDone: boolean }

  constructor(
    private callbacks: VoiceCallbacks,
    private messages: {
      microphoneRefused: string
      notHeard: string
      connectionLost: string
      confirmationNeeded: string
      answerNotSpoken: string
    },
  ) {}

  // start begins listening. It is called from the person's tap: Safari on a
  // phone starts an audio context only within the gesture that asked for
  // it, so the context is made and resumed before anything is waited on.
  async start(sampleRate: number) {
    // Safari on a phone: recording and playing at once, through the
    // speaker rather than the earpiece.
    const audioSession = (navigator as Navigator & { audioSession?: { type: string } }).audioSession
    if (audioSession) {
      try {
        audioSession.type = 'play-and-record'
      } catch {
        // Older Safari, which decides for itself.
      }
    }
    const context = new AudioContext()
    this.context = context
    void context.resume().catch(() => undefined)
    // The answers play in the same context the microphone is read in, so
    // that what the browser cancels as echo is what it plays.
    let hasToldAnswerFailure = false
    const player = new AnswerPlayer(
      context,
      {
        request: (answerSegmentId, answerText) =>
          this.sendJSON({ voiceEvent: 'speakAnswer', answerSegmentId, answerText }),
        cancel: (answerSegmentIds) => this.sendJSON({ voiceEvent: 'cancelAnswer', answerSegmentIds }),
      },
      (isSpeaking) => {
        this.answers?.answering(isSpeaking)
        if (isSpeaking) {
          // A cue gives way to the answer, which is the turn's answer heard.
          this.cuePlayer?.giveWay()
          this.cueTiming.answerStarted(performance.now())
          this.turnTimingMeter.answerHeard(performance.now())
        }
        this.callbacks.onSpeaking(isSpeaking)
      },
    )
    this.answers = new AnswerVoice(
      player,
      { confirmationNeeded: this.messages.confirmationNeeded },
      () => ({ microphoneRms: this.microphoneRms(), answerRms: player.rootMeanSquare() }),
      () => {
        // The person talking, not the answer's echo: a goodbye they talk
        // over does not hang up on them.
        this.pendingHangUp = undefined
        this.callbacks.onHearing(true)
      },
    )
    const answers = this.answers
    try {
      this.stream = await navigator.mediaDevices.getUserMedia({
        audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true, autoGainControl: true },
      })
    } catch (caught) {
      this.end(`${this.messages.microphoneRefused} ${caught instanceof Error ? caught.message : String(caught)}`)
      return
    }
    if (this.isEnded) return this.release()
    this.applyMicrophoneMute()
    await context.audioWorklet.addModule('/assets/voice-capture-worklet.js')
    if (this.isEnded) return this.release()
    if (context.state !== 'running') await context.resume().catch(() => undefined)
    const source = context.createMediaStreamSource(this.stream)
    // How loud the microphone is, for the drawer to draw.
    this.analyser = context.createAnalyser()
    this.analyser.fftSize = 512
    this.samples = new Float32Array(this.analyser.fftSize)
    const capture = new AudioWorkletNode(context, 'voice-capture', {
      numberOfInputs: 1,
      numberOfOutputs: 1,
      processorOptions: { targetRate: sampleRate },
    })
    // WebKit renders only what reaches the speakers, so the capture is
    // connected to them through a gain of nothing: it runs everywhere and
    // plays nothing back.
    const silent = context.createGain()
    silent.gain.value = 0
    source.connect(this.analyser)
    this.analyser.connect(capture)
    capture.connect(silent)
    silent.connect(context.destination)

    const socket = new WebSocket(voiceSocketAddress(window.location))
    socket.binaryType = 'arraybuffer'
    this.socket = socket
    // What the browser granted, which is not always what was asked for:
    // without echo cancellation a spoken answer would be heard back.
    const granted = this.stream.getAudioTracks()[0]?.getSettings() ?? {}
    socket.onopen = () => {
      socket.send(
        JSON.stringify({
          voiceEvent: 'hello',
          authorization: authorization().Authorization,
          captureSettings: {
            echoCancellation: granted.echoCancellation,
            noiseSuppression: granted.noiseSuppression,
            autoGainControl: granted.autoGainControl,
            sampleRate: granted.sampleRate,
          },
        }),
      )
    }
    // Without echo cancellation the answer would be heard as the person:
    // nothing is sent while it plays, and a tap cuts it short instead.
    const isHalfDuplex = granted.echoCancellation === false
    capture.port.onmessage = (event: MessageEvent<ArrayBuffer>) => {
      // Before the server is ready there is nobody to hear it.
      if (!this.isReady || socket.readyState !== WebSocket.OPEN) return
      if (isHalfDuplex && answers.isSpeaking()) return
      if (socket.bufferedAmount > MAXIMUM_BUFFERED_BYTES) return
      const sending = this.microphoneMute.frame(performance.now())
      if (sending === 'audio') socket.send(event.data)
      if (sending === 'stillHere') socket.send(JSON.stringify({ voiceEvent: 'stillHere' }))
    }
    socket.onmessage = (message) => {
      let event: VoiceEvent
      try {
        event = JSON.parse(String(message.data)) as VoiceEvent
      } catch {
        return
      }
      switch (event.voiceEvent) {
        case 'answerAudio':
          if (event.answerSegmentId && event.answerAudio) {
            if (this.cuePlayer?.owns(event.answerSegmentId)) {
              this.cuePlayer.accept(event.answerSegmentId, pcmOf(event.answerAudio))
            } else if (this.backchannel?.owns(event.answerSegmentId)) {
              this.backchannel.accept(event.answerSegmentId, pcmOf(event.answerAudio))
            } else {
              answers.accept(event.answerSegmentId, pcmOf(event.answerAudio))
            }
          }
          return
        case 'answerAudioDone':
          if (event.answerSegmentId && this.cuePlayer?.owns(event.answerSegmentId)) {
            this.cuePlayer.complete(event.answerSegmentId)
          } else if (event.answerSegmentId && this.backchannel?.owns(event.answerSegmentId)) {
            this.backchannel.complete(event.answerSegmentId)
          } else if (event.answerSegmentId) {
            answers.complete(event.answerSegmentId, false)
          }
          return
        case 'answerAudioFailed':
          // A sound that could not be made is simply not made.
          if (event.answerSegmentId && this.cuePlayer?.owns(event.answerSegmentId)) {
            this.cuePlayer.complete(event.answerSegmentId)
            return
          }
          if (event.answerSegmentId && this.backchannel?.owns(event.answerSegmentId)) {
            this.backchannel.complete(event.answerSegmentId)
            return
          }
          if (event.answerSegmentId) answers.complete(event.answerSegmentId, true)
          // Said once a session, not once a sentence.
          if (!hasToldAnswerFailure) {
            hasToldAnswerFailure = true
            this.callbacks.onProblem(`${this.messages.answerNotSpoken} ${event.errorMessage ?? ''}`.trim(), false)
          }
          return
        case 'ready':
          this.isReady = true
          this.callbacks.onListening()
          this.cues = event.voiceCues
          this.startCues(context)
          this.startBackchannel(context)
          return
        case 'problem':
          // Something the provider minded, which the call goes on after.
          if (event.errorMessage) this.callbacks.onProblem(event.errorMessage, false)
          return
        case 'refused':
        case 'error':
          this.end(event.errorMessage ?? this.messages.connectionLost)
          return
      }
      if (event.voiceEvent === 'speechStarted') {
        this.backchannelTiming.speechStarted(performance.now())
        this.isPersonTalking = true
        this.hasUtteranceOverlappedCue = this.cuePlayer?.isPlaying() ?? false
        this.cueTiming.personSpoke()
      }
      if (event.voiceEvent === 'speechStopped') {
        this.backchannelTiming.speechStopped()
        this.isPersonTalking = false
        this.turnTimingMeter.speechStopped(performance.now())
      }
      if (event.voiceEvent === 'speechStarted') {
        // Over an answer it is shown as heard only once it is judged the
        // person's (onPersonHeard), not the answer's own echo.
        if (!answers.isSpeaking()) this.callbacks.onHearing(true)
        answers.speechStarted(event.utteranceId)
      }
      if (event.voiceEvent === 'speechStopped') {
        this.callbacks.onHearing(false)
        answers.speechStopped()
      }
      const changed = this.tracker.accept(event)
      if (changed.captionText !== undefined && !answers.isEchoUtterance(event.utteranceId)) {
        this.callbacks.onCaption(changed.captionText)
      }
      // A sound made while they talked, heard back, is not their words.
      let transcriptText =
        changed.transcriptText && this.backchannelTiming.takeSounded()
          ? withoutCueWords(withoutBackchannel(changed.transcriptText), this.cues?.backchannelTexts ?? [])
          : changed.transcriptText
      if (transcriptText && this.hasUtteranceOverlappedCue)
        transcriptText = withoutCueWords(transcriptText, this.cueTexts())
      if (changed.transcriptText !== undefined || changed.isNotHeard) this.hasUtteranceOverlappedCue = false
      if (transcriptText) {
        const verdict = answers.transcript(transcriptText, event.utteranceId)
        // The answer heard back through the microphone is not the person.
        if (!verdict.isEcho) {
          this.transcriptSent(transcriptText, verdict.interruptedAnswer !== undefined)
          this.callbacks.onTranscript(transcriptText, verdict.interruptedAnswer)
        }
      } else if (event.voiceEvent === 'transcriptFinal' || changed.isNotHeard) {
        answers.notHeard(event.utteranceId)
      }
      if (changed.isNotHeard && !answers.isSpeaking()) this.callbacks.onProblem(this.messages.notHeard, false)
    }
    socket.onclose = () => this.end(this.isEnded ? undefined : this.messages.connectionLost)
  }

  // follow hands the session an event of the conversation, whose answers
  // it speaks.
  follow(event: AnswerRunEvent) {
    this.answers?.follow(event)
    const now = performance.now()
    if (event.kind === 'asked') {
      this.turnTimingMeter.asked(event.runId, now)
      if (this.turnTimingMeter.measuredRunId() === event.runId) this.noteSpokenRun(event.runId, now)
    }
    const spokenRun = this.spokenRuns.get(event.runId)
    if (!spokenRun) return
    spokenRun.lastEventAt = now
    spokenRun.isWaitingOnPerson = event.kind === 'question' || event.kind === 'confirmation'
    switch (event.kind) {
      case 'text':
        this.turnTimingMeter.firstText(event.runId, now)
        return
      case 'tool_call':
        if (event.tool === END_CALL_TOOL) this.pendingHangUp = { agentRunId: event.runId, at: now, isRunDone: false }
        return
      case 'done':
      case 'error':
        this.spokenRuns.delete(event.runId)
        this.turnTimingMeter.done(event.runId)
        if (this.pendingHangUp?.agentRunId === event.runId) this.pendingHangUp.isRunDone = true
        return
    }
  }

  // adopt speaks the turns running now from here on: the person spoke
  // into them.
  adopt(runIds: string[]) {
    this.answers?.adopt(runIds)
    for (const runId of runIds) this.noteSpokenRun(runId, performance.now())
  }

  private noteSpokenRun(runId: string, now: number) {
    if (!this.spokenRuns.has(runId)) this.spokenRuns.set(runId, { lastEventAt: now, isWaitingOnPerson: false })
  }

  // turnStarted: what the person said started, or went into, this turn,
  // as AskAgent answered.
  turnStarted(agentRunId: string) {
    const now = performance.now()
    this.turnTimingMeter.asked(agentRunId, now)
    this.noteSpokenRun(agentRunId, now)
  }

  // transcriptSent: what the person said goes to the agent, as a new turn
  // or into one still running, which says it was heard.
  private transcriptSent(transcriptText: string, isCutIn: boolean) {
    this.pendingHangUp = undefined
    const now = performance.now()
    const isIntoRunningTurn = !isCutIn && this.isSpokenTurnRunning(now)
    const isAcknowledged = this.cues !== undefined && isAcknowledgementWanted(transcriptText, this.cues)
    this.cueTiming.turnSent(now, isIntoRunningTurn, isAcknowledged)
    if (!isIntoRunningTurn) this.turnTimingMeter.transcriptSent(now)
  }

  // isSpokenTurnRunning says whether a turn the person started or spoke
  // into on this call is still running; one not heard of for long is
  // forgotten, having ended while the feed was down. With isWorking, only
  // one that is not waiting on the person counts.
  private isSpokenTurnRunning(now: number, isWorking = false): boolean {
    let isRunning = false
    for (const [runId, spokenRun] of this.spokenRuns) {
      if (now - spokenRun.lastEventAt > SPOKEN_RUN_FORGOTTEN_MS) this.spokenRuns.delete(runId)
      else if (!isWorking || !spokenRun.isWaitingOnPerson) isRunning = true
    }
    return isRunning
  }

  // cueTexts is the words of every cue, for taking them out of what the
  // microphone heard while one played.
  private cueTexts(): string[] {
    const cues = this.cues
    if (!cues) return []
    return [
      cues.greetingText,
      ...cues.acknowledgementTexts,
      ...cues.busyAcknowledgementTexts,
      ...cues.stillWorkingTexts,
      ...cues.backchannelTexts,
    ]
  }

  // startCues has the cues spoken once, greets the person when the
  // greeting is ready, and looks now and then for a cue that fits, or for
  // the moment to hang up after the agent said goodbye.
  private startCues(context: AudioContext) {
    if (this.cueTimer !== undefined) return
    const cues = this.cues
    if (cues) {
      this.cuePlayer = new CuePlayer(context, (answerSegmentId, answerText) =>
        this.sendJSON({ voiceEvent: 'speakAnswer', answerSegmentId, answerText }),
      )
      this.cuePlayer.prepare([
        cues.greetingText,
        ...cues.acknowledgementTexts,
        ...cues.busyAcknowledgementTexts,
        ...cues.stillWorkingTexts,
      ])
      this.cueTiming.callOpened(performance.now())
    }
    this.cueTimer = window.setInterval(() => this.tickCues(), CUE_TICK_MS)
  }

  private tickCues() {
    const now = performance.now()
    const isAnswerSpeaking = this.answers?.isSpeaking() ?? false
    const hangUp = this.pendingHangUp
    if (hangUp) {
      const isGoodbyeHeard = hangUp.isRunDone && !isAnswerSpeaking && !this.cuePlayer?.isPlaying()
      if (isGoodbyeHeard || now - hangUp.at > HANG_UP_WITHIN_MS) this.stop()
      return
    }
    const cues = this.cues
    const player = this.cuePlayer
    if (!cues || !player) return
    const cueKind = this.cueTiming.due(
      now,
      {
        isAnswerSpeaking,
        isCuePlaying: player.isPlaying(),
        isPersonTalking: this.isPersonTalking,
        isMicrophoneMuted: this.microphoneMute.isMuted(),
        isSpokenTurnRunning: this.isSpokenTurnRunning(now, true),
      },
      player.isReady(cues.greetingText),
    )
    if (!cueKind) return
    const cueText = this.cueTextFor(cueKind, cues)
    if (!cueText || !player.play(cueText)) return
    this.cueTiming.sounded(now)
    if (cueKind !== 'greeting') this.turnTimingMeter.cuePlayed(now)
  }

  private cueTextFor(cueKind: CueKind, cues: VoiceCues): string | undefined {
    const isReady = (text: string) => this.cuePlayer?.isReady(text) ?? false
    switch (cueKind) {
      case 'greeting':
        return cues.greetingText
      case 'acknowledgement':
        return this.cueRotation.next(cueKind, cues.acknowledgementTexts, isReady)
      case 'busyAcknowledgement':
        return this.cueRotation.next(cueKind, cues.busyAcknowledgementTexts, isReady)
      case 'stillWorking':
        return this.cueRotation.next(cueKind, cues.stillWorkingTexts, isReady)
    }
  }

  // setMicrophoneMuted stops the agent hearing the person, or lets it hear
  // them again; the call and its answers go on.
  setMicrophoneMuted(isMuted: boolean) {
    this.microphoneMute.setMuted(isMuted, performance.now())
    this.applyMicrophoneMute()
  }

  // applyMicrophoneMute silences the microphone itself, so that nothing of
  // the person is heard, drawn or taken for speaking over an answer.
  private applyMicrophoneMute() {
    for (const track of this.stream?.getAudioTracks() ?? []) track.enabled = !this.microphoneMute.isMuted()
  }

  // cutAnswer ends the answer being spoken at the person's tap.
  cutAnswer() {
    this.answers?.cutByTap()
  }

  // level is how loud the microphone or the answer is now, from 0 to 1,
  // for drawing.
  level(): number {
    const answerLevel = this.answers?.level() ?? 0
    if (answerLevel > 0) return answerLevel
    // Speech at a normal distance sits around a tenth in root mean square;
    // scaled so that it fills most of the range.
    return Math.min(1, this.microphoneRms() * 6)
  }

  // microphoneRms is how loud the microphone is now, as captured.
  private microphoneRms(): number {
    if (!this.analyser || !this.samples) return 0
    this.analyser.getFloatTimeDomainData(this.samples)
    let sum = 0
    for (const sample of this.samples) sum += sample * sample
    return Math.sqrt(sum / this.samples.length)
  }

  // stop ends listening at the person's word.
  stop() {
    if (this.socket?.readyState === WebSocket.OPEN) {
      this.socket.send(JSON.stringify({ voiceEvent: 'stop' }))
    }
    this.end()
  }

  private sendJSON(message: object) {
    if (this.socket?.readyState === WebSocket.OPEN) this.socket.send(JSON.stringify(message))
  }

  private end(problemText?: string) {
    if (this.isEnded) return
    this.isEnded = true
    this.answers?.close()
    this.callbacks.onSpeaking(false)
    this.release()
    if (problemText) this.callbacks.onProblem(problemText, true)
    this.callbacks.onHearing(false)
    this.callbacks.onCaption('')
    this.callbacks.onEnded()
  }

  // startBackchannel has the sounds spoken once, and listens for where one
  // fits while the person talks: not while an answer plays, and not while
  // the microphone is muted.
  private startBackchannel(context: AudioContext) {
    if (this.backchannel) return
    this.backchannel = new Backchannel(
      context,
      (answerSegmentId, answerText) => this.sendJSON({ voiceEvent: 'speakAnswer', answerSegmentId, answerText }),
      this.cues?.backchannelTexts.length ? this.cues.backchannelTexts : undefined,
    )
    this.backchannelTimer = window.setInterval(() => {
      if (this.microphoneMute.isMuted() || this.answers?.isSpeaking()) return
      if (this.backchannelTiming.isTime(performance.now(), this.microphoneRms())) this.backchannel?.play()
    }, 50)
  }

  private release() {
    window.clearInterval(this.backchannelTimer)
    window.clearInterval(this.cueTimer)
    this.cuePlayer?.close()
    this.socket?.close()
    this.stream?.getTracks().forEach((track) => track.stop())
    void this.context?.close().catch(() => undefined)
  }
}

// pcmOf reads a piece of an answer's audio off the socket.
export function pcmOf(answerAudio: string): Int16Array {
  const binary = atob(answerAudio)
  const bytes = new Uint8Array(binary.length - (binary.length % 2))
  for (let index = 0; index < bytes.length; index++) bytes[index] = binary.charCodeAt(index)
  return new Int16Array(bytes.buffer)
}
