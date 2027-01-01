import type { HerdrTurn } from '../components/herdrSessions'

// A gap leaves the current page in place until the reader asks for the latest.
export function joinCodingTurns(
  previous: HerdrTurn[],
  latest: HerdrTurn[],
  isReadingEarlier: boolean,
): HerdrTurn[] | null {
  if (!previous.length) return latest
  const firstId = latest[0]?.turnId
  const boundary = isReadingEarlier ? previous.findIndex((turn) => firstId && turn.turnId === firstId) : 0
  if (boundary < 0) return null
  const detailed = new Map(
    previous
      .filter((turn) => turn.turnId && (turn.toolInputText || turn.toolResultText))
      .map((turn) => [turn.turnId, turn]),
  )
  const refreshed = latest.map((turn) => {
    const loaded = detailed.get(turn.turnId)
    if (!loaded || turn.toolInputText || turn.toolResultText) return turn
    return { ...turn, toolInputText: loaded.toolInputText, toolResultText: loaded.toolResultText }
  })
  return [...previous.slice(0, boundary), ...refreshed]
}
