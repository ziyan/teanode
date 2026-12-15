// Cues: the small sounds of a call the drawer makes by itself, so that the
// line is never dead. A greeting when the call opens; "Okay." when what the
// person said is taking a moment to answer; "Got it." when they add
// something while a turn is still working; "Still on it." when a turn has
// been quiet a long while. The server sends their words in the agent's
// language with `ready`; each is spoken once at the start of the call, in
// the agent's own voice, and played from memory after that. The decisions
// are kept here, apart from the audio, so that they can be told the time.

// VoiceCues are the words of the cues, from the server's `ready`.
export type VoiceCues = {
  greetingText: string
  acknowledgementTexts: string[]
  busyAcknowledgementTexts: string[]
  stillWorkingTexts: string[]
  backchannelTexts: string[]
  noAcknowledgementPhrases: string[]
}

// How long a new turn may go without its answer being heard before it is
// acknowledged.
export const ACKNOWLEDGEMENT_AFTER_MS = 700
// How long a running turn may be quiet before saying it is still working.
export const STILL_WORKING_AFTER_MS = 7000
// The least time between two still-working cues.
export const STILL_WORKING_BETWEEN_MS = 20000
// How many still-working cues one turn may have.
export const STILL_WORKING_PER_TURN = 2
// How long after the call opens a greeting still fits.
export const GREETING_WITHIN_MS = 4000
// How long a hang-up waits for the goodbye to finish playing.
export const HANG_UP_WITHIN_MS = 8000

// CueKind is which cue to play.
export type CueKind = 'greeting' | 'acknowledgement' | 'busyAcknowledgement' | 'stillWorking'

// CueRotation picks the next of a list of cues, in turn, so that the same
// one is never played twice running.
export class CueRotation {
  private nextIndexes = new Map<string, number>()

  // next is the next of the texts that isAvailable (whose audio is there),
  // in turn; none when no text is available.
  next(listName: string, texts: string[], isAvailable: (text: string) => boolean = () => true): string | undefined {
    const start = this.nextIndexes.get(listName) ?? 0
    for (let offset = 0; offset < texts.length; offset++) {
      const index = (start + offset) % texts.length
      if (!isAvailable(texts[index])) continue
      this.nextIndexes.set(listName, (index + 1) % texts.length)
      return texts[index]
    }
    return undefined
  }
}

// isAcknowledgementWanted says whether what the person said wants an
// acknowledgement: not a thanks or a goodbye, which want nothing, or an
// answer straight away.
export function isAcknowledgementWanted(transcriptText: string, cues: VoiceCues): boolean {
  const said = transcriptText.toLowerCase()
  return !cues.noAcknowledgementPhrases.some((phrase) => phrase && said.includes(phrase.toLowerCase()))
}

// cueWordsOf is the words of a cue as compared: lowercase, without the
// marks around them.
function cueWordsOf(text: string): string[] {
  return text
    .toLowerCase()
    .split(/\s+/)
    .map((word) => word.replace(/^[^\p{L}\p{N}]+|[^\p{L}\p{N}]+$/gu, ''))
    .filter((word) => word !== '')
}

// withoutCueWords takes out of what the person said the cues the drawer
// played while they said it, which the microphone may have heard back: a
// cue's words, whole and in order, wherever they stand. A language written
// without spaces is matched as the cue's text itself.
export function withoutCueWords(transcriptText: string, cueTexts: string[]): string {
  let words = transcriptText.split(/\s+/).filter((word) => word !== '')
  const compared = () => words.map((word) => cueWordsOf(word).join(' '))
  for (const cueText of cueTexts) {
    const cueWords = cueWordsOf(cueText)
    if (cueWords.length === 0) continue
    let found = true
    while (found) {
      found = false
      const current = compared()
      for (let start = 0; start + cueWords.length <= current.length; start++) {
        if (cueWords.every((word, offset) => current[start + offset] === word)) {
          words = [...words.slice(0, start), ...words.slice(start + cueWords.length)]
          found = true
          break
        }
      }
    }
  }
  let remaining = words.join(' ')
  for (const cueText of cueTexts) {
    const bare = cueText.replace(/[\s\p{P}]+/gu, '')
    // Only a cue with no spaces in it is matched inside the words.
    if (bare && !/\s/.test(cueText.trim()) && !/^[\p{Script=Latin}\p{N}]+$/u.test(bare)) {
      remaining = remaining.split(bare).join('')
    }
  }
  // What a removed cue leaves at the start (its full stop) goes with it.
  return remaining
    .replace(/^[\s\p{P}]+/u, '')
    .replace(/\s+/g, ' ')
    .trim()
}

// CueConditions is what the call is doing now, for deciding a cue.
export type CueConditions = {
  // An answer is playing, or waits to.
  isAnswerSpeaking: boolean
  // A cue is playing.
  isCuePlaying: boolean
  // The person is heard talking.
  isPersonTalking: boolean
  isMicrophoneMuted: boolean
  // A turn the person started by speaking is still running.
  isSpokenTurnRunning: boolean
}

// CueTiming decides when a cue plays. It is told what happens on the call
// and asked, now and then, which cue fits now.
export class CueTiming {
  private acknowledgementDueAt?: number
  private busyAcknowledgementDue = false
  private lastSoundAt = 0
  private lastStillWorkingAt = -Infinity
  private stillWorkingCountInTurn = 0
  private isGreetingDue = false
  private greetingDueUntil = 0

  // callOpened: the greeting may play once its audio is there, for a
  // moment.
  callOpened(now: number) {
    this.isGreetingDue = true
    this.greetingDueUntil = now + GREETING_WITHIN_MS
    this.lastSoundAt = now
  }

  // personSpoke: the person started talking; a greeting would talk over
  // them.
  personSpoke() {
    this.isGreetingDue = false
  }

  // turnSent: what the person said was sent, as a new turn or into one
  // still running.
  turnSent(now: number, isIntoRunningTurn: boolean, isAcknowledged: boolean) {
    this.isGreetingDue = false
    this.lastSoundAt = now
    if (isIntoRunningTurn) {
      this.busyAcknowledgementDue = isAcknowledged
      return
    }
    this.acknowledgementDueAt = isAcknowledged ? now + ACKNOWLEDGEMENT_AFTER_MS : undefined
    this.stillWorkingCountInTurn = 0
  }

  // answerStarted: the answer is heard; no acknowledgement is owed.
  answerStarted(now: number) {
    this.acknowledgementDueAt = undefined
    this.busyAcknowledgementDue = false
    this.isGreetingDue = false
    this.lastSoundAt = now
  }

  // sounded: something was heard from the drawer, an answer or a cue.
  sounded(now: number) {
    this.lastSoundAt = now
  }

  // due says which cue fits now, if any; the greeting only once its audio
  // is ready (isGreetingReady).
  due(now: number, conditions: CueConditions, isGreetingReady: boolean): CueKind | undefined {
    if (now > this.greetingDueUntil) this.isGreetingDue = false
    const isFree =
      !conditions.isAnswerSpeaking &&
      !conditions.isCuePlaying &&
      !conditions.isPersonTalking &&
      !conditions.isMicrophoneMuted
    if (conditions.isAnswerSpeaking) this.lastSoundAt = now
    if (!isFree) return undefined
    if (this.isGreetingDue && isGreetingReady) {
      this.isGreetingDue = false
      return 'greeting'
    }
    if (this.busyAcknowledgementDue) {
      this.busyAcknowledgementDue = false
      return 'busyAcknowledgement'
    }
    if (this.acknowledgementDueAt !== undefined && now >= this.acknowledgementDueAt) {
      this.acknowledgementDueAt = undefined
      return 'acknowledgement'
    }
    if (
      conditions.isSpokenTurnRunning &&
      now - this.lastSoundAt >= STILL_WORKING_AFTER_MS &&
      now - this.lastStillWorkingAt >= STILL_WORKING_BETWEEN_MS &&
      this.stillWorkingCountInTurn < STILL_WORKING_PER_TURN
    ) {
      this.lastStillWorkingAt = now
      this.stillWorkingCountInTurn += 1
      return 'stillWorking'
    }
    return undefined
  }
}

// TurnTiming is where the time went in one spoken turn, as the server
// keeps it: each wait in whole milliseconds, absent when one of its two
// ends was not seen.
export type TurnTiming = {
  agentRunId: string
  surface: string
  transcriptWaitMS?: number
  sendWaitMS?: number
  firstWordsWaitMS?: number
  speechWaitMS?: number
  answerWaitMS?: number
  cueWaitMS?: number
}

type MeasuredTurn = {
  speechStoppedAt?: number
  transcriptAt: number
  agentRunId?: string
  askedAt?: number
  firstTextAt?: number
  firstAudioAt?: number
  firstCueAt?: number
}

// waitBetween is the wait from one moment to another, when both were seen.
function waitBetween(from?: number, to?: number): number | undefined {
  if (from === undefined || to === undefined) return undefined
  return Math.max(0, Math.round(to - from))
}

// TurnTimingMeter measures the latest spoken turn sent as a new turn, from
// when the person stopped talking to when they heard the answer, and says
// it once: when the answer is first heard or the turn is done.
export class TurnTimingMeter {
  private lastSpeechStoppedAt?: number
  private measuring?: MeasuredTurn

  constructor(
    private surface: string,
    private send: (turnTiming: TurnTiming) => void,
  ) {}

  speechStopped(now: number) {
    this.lastSpeechStoppedAt = now
  }

  // transcriptSent: a new turn begins to be measured.
  transcriptSent(now: number) {
    this.measuring = { speechStoppedAt: this.lastSpeechStoppedAt, transcriptAt: now }
  }

  // asked: a turn began, as its event or as AskAgent's answer said. The
  // first turn to begin after the words were sent is theirs.
  asked(agentRunId: string, now: number) {
    if (!this.measuring || this.measuring.agentRunId) return
    this.measuring.agentRunId = agentRunId
    this.measuring.askedAt = now
  }

  // measuredRunId is the turn being measured, once it began.
  measuredRunId(): string | undefined {
    return this.measuring?.agentRunId
  }

  firstText(agentRunId: string, now: number) {
    if (this.measuring?.agentRunId === agentRunId && this.measuring.firstTextAt === undefined) {
      this.measuring.firstTextAt = now
    }
  }

  cuePlayed(now: number) {
    if (this.measuring && this.measuring.firstCueAt === undefined) this.measuring.firstCueAt = now
  }

  answerHeard(now: number) {
    if (!this.measuring?.agentRunId) return
    this.measuring.firstAudioAt = now
    this.finish()
  }

  done(agentRunId: string) {
    if (this.measuring?.agentRunId === agentRunId) this.finish()
  }

  private finish() {
    const measured = this.measuring
    this.measuring = undefined
    if (!measured?.agentRunId) return
    this.send({
      agentRunId: measured.agentRunId,
      surface: this.surface,
      transcriptWaitMS: waitBetween(measured.speechStoppedAt, measured.transcriptAt),
      sendWaitMS: waitBetween(measured.transcriptAt, measured.askedAt),
      firstWordsWaitMS: waitBetween(measured.askedAt, measured.firstTextAt),
      speechWaitMS: waitBetween(measured.firstTextAt, measured.firstAudioAt),
      answerWaitMS: waitBetween(measured.speechStoppedAt, measured.firstAudioAt),
      cueWaitMS: waitBetween(measured.speechStoppedAt, measured.firstCueAt),
    })
  }
}

// How long a cue fades out when an answer starts over it.
const CUE_FADE_SECONDS = 0.08

// CuePlayer speaks the cues: each asked for once, one at a time (the
// server speaks only a few cues at once), kept in memory, and played one at
// a time through the audio context the microphone is read in, so that the
// browser's echo cancellation knows them.
export class CuePlayer {
  private pending = new Map<string, { text: string; chunks: Float32Array[] }>()
  private toRequest: string[] = []
  private clips = new Map<string, AudioBuffer>()
  private output: GainNode
  private playing?: { source: AudioBufferSourceNode; gain: GainNode; endsAt: number }
  private counter = 0

  constructor(
    private context: AudioContext,
    private request: (answerSegmentId: string, answerText: string) => void,
  ) {
    this.output = context.createGain()
    this.output.connect(context.destination)
  }

  // prepare asks for each text's audio once, in the order given.
  prepare(texts: string[]) {
    const asked = new Set([
      ...this.clips.keys(),
      ...[...this.pending.values()].map((entry) => entry.text),
      ...this.toRequest,
    ])
    for (const text of texts) {
      if (!text.trim() || asked.has(text)) continue
      asked.add(text)
      this.toRequest.push(text)
    }
    this.requestNext()
  }

  private requestNext() {
    if (this.pending.size > 0) return
    const text = this.toRequest.shift()
    if (text === undefined) return
    const answerSegmentId = `cue-${this.counter++}`
    this.pending.set(answerSegmentId, { text, chunks: [] })
    this.request(answerSegmentId, text)
  }

  owns(answerSegmentId: string): boolean {
    return this.pending.has(answerSegmentId)
  }

  accept(answerSegmentId: string, pcm: Int16Array) {
    const entry = this.pending.get(answerSegmentId)
    if (!entry) return
    const chunk = new Float32Array(pcm.length)
    for (let index = 0; index < pcm.length; index++) chunk[index] = pcm[index] / 32768
    entry.chunks.push(chunk)
  }

  complete(answerSegmentId: string) {
    const entry = this.pending.get(answerSegmentId)
    if (!entry) return
    this.pending.delete(answerSegmentId)
    this.requestNext()
    const sampleCount = entry.chunks.reduce((sum, chunk) => sum + chunk.length, 0)
    if (sampleCount === 0) return
    const buffer = this.context.createBuffer(1, sampleCount, 24000)
    const channel = buffer.getChannelData(0)
    let offset = 0
    for (const chunk of entry.chunks) {
      channel.set(chunk, offset)
      offset += chunk.length
    }
    this.clips.set(entry.text, buffer)
  }

  isReady(text: string): boolean {
    return this.clips.has(text)
  }

  isPlaying(): boolean {
    return this.playing !== undefined && this.context.currentTime < this.playing.endsAt
  }

  // play plays a cue's clip, if it is ready and nothing else is playing.
  play(text: string): boolean {
    const clip = this.clips.get(text)
    if (!clip || this.isPlaying()) return false
    const source = this.context.createBufferSource()
    source.buffer = clip
    const gain = this.context.createGain()
    source.connect(gain)
    gain.connect(this.output)
    source.start()
    const playing = { source, gain, endsAt: this.context.currentTime + clip.duration }
    this.playing = playing
    source.onended = () => {
      if (this.playing === playing) this.playing = undefined
    }
    return true
  }

  // giveWay fades out the cue playing: an answer starts.
  giveWay() {
    const playing = this.playing
    if (!playing) return
    this.playing = undefined
    const now = this.context.currentTime
    playing.gain.gain.setValueAtTime(playing.gain.gain.value, now)
    playing.gain.gain.linearRampToValueAtTime(0, now + CUE_FADE_SECONDS)
    try {
      playing.source.stop(now + CUE_FADE_SECONDS)
    } catch {
      // Already stopped.
    }
  }

  close() {
    this.giveWay()
    this.toRequest = []
    this.pending.clear()
    this.clips.clear()
  }
}
