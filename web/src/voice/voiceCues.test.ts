import { describe, expect, it } from 'vitest'
import {
  CuePlayer,
  CueRotation,
  CueTiming,
  TurnTimingMeter,
  isAcknowledgementWanted,
  withoutCueWords,
  type CueConditions,
  type CueKind,
  type TurnTiming,
  type VoiceCues,
} from './voiceCues'

const cues: VoiceCues = {
  greetingText: 'Hi, Ada.',
  acknowledgementTexts: ['Okay.', 'Sure.', 'Mm, okay.'],
  busyAcknowledgementTexts: ['Got it.'],
  stillWorkingTexts: ['Still on it.'],
  backchannelTexts: ['Mm-hmm.'],
  noAcknowledgementPhrases: ['thank', 'bye'],
}

const idle: CueConditions = {
  isAnswerSpeaking: false,
  isCuePlaying: false,
  isPersonTalking: false,
  isMicrophoneMuted: false,
  isSpokenTurnRunning: false,
}

// Asks the timing every 100 ms from a start to an end, and says which cue
// it gave when.
function watch(timing: CueTiming, from: number, until: number, conditions: (now: number) => CueConditions) {
  const given: [number, CueKind][] = []
  for (let now = from; now <= until; now += 100) {
    const cueKind = timing.due(now, conditions(now), true)
    if (cueKind) {
      given.push([now, cueKind])
      timing.sounded(now)
    }
  }
  return given
}

describe('CueRotation', () => {
  it('never plays the same cue twice running', () => {
    const rotation = new CueRotation()
    const picked = [1, 2, 3, 4].map(() => rotation.next('acknowledgement', cues.acknowledgementTexts))
    expect(picked).toEqual(['Okay.', 'Sure.', 'Mm, okay.', 'Okay.'])
    expect(rotation.next('busy', [])).toBeUndefined()
  })

  it('passes over a cue whose audio is not there yet', () => {
    const rotation = new CueRotation()
    const isReady = (text: string) => text !== 'Okay.'
    expect(rotation.next('acknowledgement', cues.acknowledgementTexts, isReady)).toBe('Sure.')
    expect(rotation.next('acknowledgement', cues.acknowledgementTexts, isReady)).toBe('Mm, okay.')
    expect(rotation.next('acknowledgement', cues.acknowledgementTexts, () => false)).toBeUndefined()
  })
})

describe('CuePlayer', () => {
  it('asks for one cue at a time, each once, in order', () => {
    const node = { connect: () => undefined, gain: { value: 1 } }
    const context = {
      createGain: () => node,
      destination: {},
      createBuffer: () => ({ getChannelData: () => new Float32Array(4), duration: 0.1 }),
    } as unknown as AudioContext
    const requested: string[] = []
    const player = new CuePlayer(context, (answerSegmentId, answerText) =>
      requested.push(`${answerSegmentId}:${answerText}`),
    )
    player.prepare(['Hi, Ada.', 'Okay.', 'Hi, Ada.', 'Sure.'])
    expect(requested).toEqual(['cue-0:Hi, Ada.'])
    player.accept('cue-0', new Int16Array([1, 2]))
    player.complete('cue-0')
    expect(player.isReady('Hi, Ada.')).toBe(true)
    expect(requested).toEqual(['cue-0:Hi, Ada.', 'cue-1:Okay.'])
    // One the server could not make is passed over, and the next asked for.
    player.complete('cue-1')
    expect(player.isReady('Okay.')).toBe(false)
    expect(requested[requested.length - 1]).toBe('cue-2:Sure.')
  })
})

describe('isAcknowledgementWanted', () => {
  it('wants none for a thanks or a goodbye', () => {
    expect(isAcknowledgementWanted("What's on tomorrow?", cues)).toBe(true)
    expect(isAcknowledgementWanted('Thanks, that is all.', cues)).toBe(false)
    expect(isAcknowledgementWanted('OK bye', cues)).toBe(false)
  })
})

describe('withoutCueWords', () => {
  it('takes a cue heard back out of what the person said', () => {
    expect(withoutCueWords('Okay. What is on tomorrow?', ['Okay.'])).toBe('What is on tomorrow?')
    expect(withoutCueWords('mm okay and the weather', ['Mm, okay.'])).toBe('and the weather')
    expect(withoutCueWords('Still on it.', ['Still on it.'])).toBe('')
    // A word that only starts like a cue stays.
    expect(withoutCueWords('Okayama is far', ['Okay.'])).toBe('Okayama is far')
    expect(withoutCueWords('好的。明天有什么安排？', ['好的。'])).toBe('明天有什么安排？')
  })
})

describe('CueTiming', () => {
  it('greets once its audio is ready, unless the person spoke first', () => {
    const timing = new CueTiming()
    timing.callOpened(0)
    expect(timing.due(100, idle, false)).toBeUndefined()
    expect(timing.due(200, idle, true)).toBe('greeting')
    expect(timing.due(300, idle, true)).toBeUndefined()

    const interrupted = new CueTiming()
    interrupted.callOpened(0)
    interrupted.personSpoke()
    expect(interrupted.due(200, idle, true)).toBeUndefined()

    const late = new CueTiming()
    late.callOpened(0)
    expect(late.due(5000, idle, true)).toBeUndefined()
  })

  it('acknowledges a new turn whose answer has not come within 700 ms', () => {
    const timing = new CueTiming()
    timing.turnSent(1000, false, true)
    expect(watch(timing, 1000, 2000, () => ({ ...idle, isSpokenTurnRunning: true }))).toEqual([
      [1700, 'acknowledgement'],
    ])

    const answered = new CueTiming()
    answered.turnSent(1000, false, true)
    answered.answerStarted(1500)
    expect(watch(answered, 1000, 2000, () => ({ ...idle, isSpokenTurnRunning: true }))).toEqual([])

    const thanked = new CueTiming()
    thanked.turnSent(1000, false, false)
    expect(watch(thanked, 1000, 2000, () => ({ ...idle, isSpokenTurnRunning: true }))).toEqual([])
  })

  it('never plays over an answer, the person or a muted microphone', () => {
    for (const busy of [
      { isAnswerSpeaking: true },
      { isPersonTalking: true },
      { isMicrophoneMuted: true },
      { isCuePlaying: true },
    ]) {
      const timing = new CueTiming()
      timing.turnSent(0, false, true)
      expect(watch(timing, 0, 1500, () => ({ ...idle, ...busy }))).toEqual([])
    }
  })

  it('says it got what was added to a running turn, at once', () => {
    const timing = new CueTiming()
    timing.turnSent(0, true, true)
    expect(timing.due(0, { ...idle, isSpokenTurnRunning: true }, true)).toBe('busyAcknowledgement')
  })

  it('says it is still working after a quiet while, twice a turn at most', () => {
    const timing = new CueTiming()
    timing.turnSent(0, false, false)
    const given = watch(timing, 0, 120000, () => ({ ...idle, isSpokenTurnRunning: true }))
    expect(given).toEqual([
      [7000, 'stillWorking'],
      [27000, 'stillWorking'],
    ])
    // Nothing once the turn is over.
    const ended = new CueTiming()
    ended.turnSent(0, false, false)
    expect(watch(ended, 0, 30000, () => idle)).toEqual([])
  })
})

describe('TurnTimingMeter', () => {
  it('measures a turn from the end of speech to the answer heard, once', () => {
    const sent: TurnTiming[] = []
    const meter = new TurnTimingMeter('voice', (turnTiming) => sent.push(turnTiming))
    meter.speechStopped(1000)
    meter.transcriptSent(1300)
    meter.asked('run-1', 1350)
    meter.asked('run-other', 1400)
    meter.cuePlayed(1950)
    meter.firstText('run-other', 1500)
    meter.firstText('run-1', 1900.4)
    meter.answerHeard(2400)
    meter.answerHeard(2500)
    meter.done('run-1')
    expect(sent).toEqual([
      {
        agentRunId: 'run-1',
        surface: 'voice',
        transcriptWaitMS: 300,
        sendWaitMS: 50,
        firstWordsWaitMS: 550,
        speechWaitMS: 500,
        answerWaitMS: 1400,
        cueWaitMS: 950,
      },
    ])
  })

  it('says a turn with no answer heard when it is done', () => {
    const sent: TurnTiming[] = []
    const meter = new TurnTimingMeter('voice', (turnTiming) => sent.push(turnTiming))
    meter.transcriptSent(0)
    meter.asked('run-1', 40)
    meter.done('run-1')
    expect(sent).toEqual([{ agentRunId: 'run-1', surface: 'voice', sendWaitMS: 40 }])
  })
})
