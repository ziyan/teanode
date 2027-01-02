import { useState, type PointerEvent } from 'react'

import { useTranslation } from '../i18n/i18n'
import type { CodingUsageWindow } from './codingTeam'
import { formatRelative } from './relativeTime'

function momentText(at: string | number, language: string) {
  const day: Intl.DateTimeFormatOptions = typeof at === 'number'
    ? { month: 'short', day: 'numeric' } : { weekday: 'short' }
  return new Date(at).toLocaleString(language, { ...day, hour: 'numeric', minute: '2-digit' }).replace(/ (?=[AP]M$)/, '\u00a0')
}

export function ForecastSummary({ usage }: { usage?: CodingUsageWindow }) {
  const { t, language } = useTranslation()
  const forecast = usage?.forecast
  if (!forecast || !usage?.resetsAt || usage.hasReset) return null
  if (forecast.isStale) return <small className="coding-forecast muted">
    {t('coding.lastReading', { time: formatRelative(new Date(forecast.observedAt), language) })}
  </small>
  const reset = momentText(usage.resetsAt, language)
  const summary = usage.usedPercent >= 100 ? t('coding.stoppedUntil', { time: reset })
    : Date.parse(forecast.projectedAt) < Date.parse(usage.resetsAt)
      ? t('coding.usedUpAbout', { time: momentText(forecast.projectedAt, language), reset })
      : t('coding.usedAtReset', { percent: Math.round(forecast.projectedPercent), reset })
  return <small className={forecast.isWarning ? 'coding-forecast warn' : 'coding-forecast muted'}>
    {summary}{forecast.isAverage ? ' · ' + t('coding.windowAverage') : ''}
  </small>
}

export function UsageGraph({ usage }: { usage: CodingUsageWindow }) {
  const { t, language } = useTranslation()
  const [cursorPercent, setCursorPercent] = useState<number | null>(null)
  const forecast = usage.forecast
  if (!forecast || !usage?.resetsAt || usage.hasReset || usage.windowMinutes <= 0) return null
  const resetMs = Date.parse(usage.resetsAt)
  const durationMs = usage.windowMinutes * 60_000
  const startMs = resetMs - durationMs
  const position = (atMs: number) => Math.max(0, Math.min(100, 100 * (atMs - startMs) / durationMs))
  const observed = (forecast.samples ?? []).map(({ observedAt, usedPercent }) => ({
    atMs: Date.parse(observedAt), usedPercent,
  }))
  const last = { atMs: Date.parse(forecast.observedAt), usedPercent: usage.usedPercent }
  if (observed[observed.length - 1]?.atMs !== last.atMs) observed.push(last)
  const projected = { atMs: Date.parse(forecast.projectedAt), usedPercent: forecast.projectedPercent }
  const points = (readings: typeof observed) => readings.map(({ atMs, usedPercent }) =>
    `${position(atMs)},${100 - usedPercent}`).join(' ')
  const inspect = (event: PointerEvent<HTMLDivElement>) => {
    const bounds = event.currentTarget.getBoundingClientRect()
    setCursorPercent(100 * (event.clientX - bounds.left) / bounds.width)
  }
  const cursorMs = cursorPercent == null ? last.atMs : startMs + durationMs * cursorPercent / 100
  const isProjected = !forecast.isStale && cursorMs > last.atMs && projected.atMs > last.atMs
  const selected = isProjected ? {
    atMs: Math.min(cursorMs, projected.atMs),
    usedPercent: last.usedPercent + (projected.usedPercent - last.usedPercent) *
      Math.min(1, (cursorMs - last.atMs) / (projected.atMs - last.atMs)),
  } : observed.reduce((nearest, sample) =>
    Math.abs(sample.atMs - cursorMs) < Math.abs(nearest.atMs - cursorMs) ? sample : nearest)
  const reading = t(isProjected ? 'coding.projectedReading' : 'coding.usedReading', {
    time: momentText(selected.atMs, language), percent: Math.round(selected.usedPercent),
  })
  return (
    <div className="coding-forecast-graph">
      <strong>{reading}</strong>
      <div className="coding-forecast-chart" role="slider" tabIndex={0}
        aria-label={t('coding.usageGraph')} aria-valuetext={reading} aria-valuenow={position(selected.atMs)}
        onKeyDown={(event) => {
          if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return
          event.preventDefault()
          const forward = event.key === 'ArrowRight'
          const nearby = forward ? observed.find((sample) => sample.atMs > selected.atMs)
            : observed.slice().reverse().find((sample) => sample.atMs < selected.atMs)
          setCursorPercent(event.key === 'Home' ? 0 : event.key === 'End' ? 100
            : nearby ? position(nearby.atMs) : forward ? 100 : 0)
        }}
        onPointerMove={inspect} onPointerDown={inspect}
        onPointerLeave={(event) => { if (event.pointerType === 'mouse') setCursorPercent(null) }}>
        <svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
          <polyline points={points(observed)} />
          {!forecast.isStale ? <polyline points={points([last, projected])} strokeDasharray="6 4" /> : null}
        </svg>
        <span style={{ left: position(selected.atMs) + '%', bottom: selected.usedPercent + '%' }} />
      </div>
      <div className="coding-forecast-dates muted">
        <span>{momentText(startMs, language)}</span>
        <span>{t('coding.resetsAt', { time: momentText(resetMs, language) })}</span>
      </div>
    </div>
  )
}
