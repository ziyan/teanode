import { expect, it } from 'vitest'
import { joinCodingTurns } from './codingTranscript'

const turn = (turnId: string) => ({ turnId, turnText: turnId, herdrTurnRole: 'agent' as const })

it('keeps the first turn while reading back and refreshes the overlapping reply', () => {
  const previous = Array.from({ length: 50 }, (_, index) => turn(String(index + 1)))
  const latest = [...previous.slice(1, -1), { ...turn('50'), turnText: 'Finished' }, turn('51')]
  expect(joinCodingTurns(previous, latest, true)).toEqual([previous[0], ...latest])
  expect(joinCodingTurns(previous, latest, false)).toEqual(latest)
})

it('holds a disconnected page for the reader to open', () => {
  const latest = [turn('new')]
  expect(joinCodingTurns([turn('old')], latest, true)).toBeNull()
  expect(joinCodingTurns([], latest, true)).toEqual(latest)
})

it('keeps loaded tool detail without losing new words', () => {
  const previous = { ...turn('tool'), toolInputText: 'details' }
  const latest = { ...turn('tool'), turnText: 'Finished' }
  expect(joinCodingTurns([previous], [latest], true)).toEqual([{ ...latest, toolInputText: 'details' }])
})
