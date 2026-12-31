import { useRef, useState } from 'react'

import { useTranslation } from '../i18n/i18n'
import { webAddressOf } from './feedMediaLayout'
import { axisWidthFor, chartScale } from './seriesChart'

export interface ProjectActivity {
  activityStartsAt: string
  activityStepMinutes: number
  workingSessionCounts: (number | null)[]
  mergedAts: string[]
  mergedItems?: { itemLabel: string; itemTitle: string; itemUrl: string; mergedAt: string }[]
}

const HOUR_MS = 60 * 60_000

export function activityHours(activity: ProjectActivity) {
  const start = Date.parse(activity.activityStartsAt)
  const step = activity.activityStepMinutes * 60_000
  const duration = step * activity.workingSessionCounts.length
  const end = start + duration
  const merges = activity.mergedAts.map(Date.parse)
  const hours = []
  // Feed content may supply a bad step. The day includes partial half hours at both ends.
  if (duration <= 0 || duration > 25 * HOUR_MS) return []
  // Subtract elapsed minutes rather than setting the clock back across a repeated hour.
  const first = (Math.floor(start / 60_000) - new Date(start).getMinutes()) * 60_000
  for (let hour = first; hour < end; hour += HOUR_MS) {
    const left = Math.max(start, hour)
    const right = Math.min(end, hour + HOUR_MS)
    const contains = (at: number) => at >= left && at < right
    const readings = activity.workingSessionCounts.filter((sessions, index): sessions is number =>
      sessions !== null && contains(start + (index + 0.5) * step))
    hours.push({
      hour, left: (left - start) / duration, width: (right - left) / duration,
      average: readings.length ? readings.reduce((sum, sessions) => sum + sessions, 0) / readings.length : null,
      mergeCount: merges.filter(contains).length,
      isTick: left === hour && new Date(hour).getHours() % 6 === 0,
    })
  }
  return hours
}

function scaleTop(counts: number[]) {
  return Math.max(2, 2 * Math.ceil(chartScale(counts).ceiling / 2))
}

function Scale({ top }: { top: number }) {
  return <div className="activity-scale muted" aria-hidden="true">
    {[top, top / 2, 0].map((label) => <span key={label}>{label}</span>)}
  </div>
}

function SessionLine({ counts, top }: { counts: (number | null)[]; top: number }) {
  const segments: { x: number; y: number }[][] = []
  counts.forEach((sessions, index) => {
    if (sessions === null) return
    if (!index || counts[index - 1] === null) segments.push([])
    segments[segments.length - 1].push({ x: (index + 0.5) * 100 / counts.length, y: 100 - sessions * 100 / top })
  })
  return <svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
    {segments.map((segment) => {
      const points = segment.map(({ x, y }) => `${x},${y}`).join(' ')
      return <g key={segment[0].x}>
        <polygon points={`${segment[0].x},100 ${points} ${segment[segment.length - 1].x},100`} fill="currentColor" opacity=".16" />
        <polyline points={segment.length === 1 ? `${points} ${points}` : points} fill="none"
          stroke="currentColor" strokeWidth="2" strokeLinejoin="round" strokeLinecap="round" vectorEffect="non-scaling-stroke" />
      </g>
    })}
  </svg>
}

export function ProjectActivityGraph({ activity, postedAt }: { activity?: ProjectActivity | null; postedAt?: string }) {
  const { t, language } = useTranslation()
  const [chosen, setChosen] = useState<number | null>(null)
  const [hover, setHover] = useState<number | null>(null)
  const press = useRef<{ x: number; y: number; isDragging: boolean } | null>(null)
  if (!activity?.workingSessionCounts.length || !(activity.activityStepMinutes > 0)) return null
  const hours = activityHours(activity)
  if (!hours.length) return null
  const pinned = hours.find(({ hour }) => hour === chosen)
  const selected = pinned ?? hours.find(({ hour }) => hour === hover)
  const counts = activity.workingSessionCounts
  const sessionTop = scaleTop(counts.filter((sessions) => sessions !== null))
  const mergeTop = scaleTop(hours.map(({ mergeCount }) => mergeCount))
  const mergeTotal = hours.reduce((sum, { mergeCount }) => sum + mergeCount, 0)
  const axisWidth = axisWidthFor([String(sessionTop), String(mergeTop)])
  const clock = new Intl.DateTimeFormat(undefined, { hour: 'numeric', minute: '2-digit' })
  const ticks = hours.filter(({ isTick }) => isTick)
  const tick = new Intl.DateTimeFormat(undefined, { hour: 'numeric' })
  const number = new Intl.NumberFormat(language, { maximumFractionDigits: 1 })
  const isFeed = postedAt !== undefined
  const latest = counts[counts.length - 1] ?? counts[counts.length - 2] ?? null
  const today = new Date()
  const yesterday = new Date(today)
  yesterday.setDate(today.getDate() - 1)
  const dayLabel = (date: Date, time: string) => {
    const isToday = date.toDateString() === today.toDateString()
    const day = isToday ? t('agentDrawer.today') : date.toDateString() === yesterday.toDateString()
      ? t('agentDrawer.yesterday') : date.toLocaleDateString(language, { month: 'short', day: 'numeric' })
    return t('coding.activityDay', { day, time })
  }
  const heading = () => {
    if (selected) return hourLabel(selected.hour)
    if (!isFeed) return t('agentOversight.range24h')
    const end = new Date(postedAt)
    if (Number.isNaN(end.getTime())) return t('coding.sessionsAtWork')
    const time = clock.format(end)
    return t('coding.activityUntil', { time: end.toDateString() === today.toDateString() ? time : dayLabel(end, time) })
  }
  const hourLabel = (hour: number) => {
    const end = hour + HOUR_MS
    const repeats = clock.format(hour) === clock.format(end) || clock.format(hour) === clock.format(hour - HOUR_MS)
    const formatter = repeats ? new Intl.DateTimeFormat(undefined, { hour: 'numeric', minute: '2-digit', timeZoneName: 'short' }) : clock
    return dayLabel(new Date(hour), t('coding.activityHour', { start: formatter.format(hour), end: formatter.format(end) }))
  }
  const sessionLabel = (sessions: number | null, isAverage: boolean) => sessions === null ? t('coding.noReading') :
    t(isAverage ? 'coding.averageWorking' : isFeed ? 'coding.workingAtEnd' : 'coding.workingNow', { count: number.format(sessions) })
  const items = !isFeed && selected ? activity.mergedItems?.filter(({ mergedAt }) => {
    const at = Date.parse(mergedAt)
    return at >= selected.hour && at < selected.hour + HOUR_MS
  }).sort((first, second) => Date.parse(second.mergedAt) - Date.parse(first.mergedAt)) : null

  return <div className="project-status-activity" onClick={(event) => event.stopPropagation()}>
    <h4>{heading()}</h4>
    <div className="activity-heading">
      <span>{t('coding.sessionsAtWorkOnly')}</span>
      <strong>{selected ? sessionLabel(selected.average, true) : sessionLabel(latest, false)}</strong>
    </div>
    <div className="activity-plots" style={{ marginRight: axisWidth }}>
      <div className="activity-line">
        <Scale top={sessionTop} />
        <SessionLine counts={counts} top={sessionTop} />
        {selected && selected.average !== null && <span className="activity-dot"
          style={{ left: `${(selected.left + selected.width / 2) * 100}%`, bottom: `${selected.average * 100 / sessionTop}%` }} />}
      </div>
      {mergeTotal > 0 && <>
        <div className="activity-heading activity-merged" style={{ marginRight: -axisWidth }}>
          <span>{t('coding.activityMerged')}</span>
          <strong>{selected ? t('coding.mergedInHour', { count: selected.mergeCount }) :
            t('coding.mergedInDay', { count: mergeTotal })}</strong>
        </div>
        <div className="activity-bars">
          <Scale top={mergeTop} />
          {hours.map(({ hour, left, width, mergeCount }) => mergeCount > 0 && <span key={hour} className="activity-bar"
            style={{ left: `${100 * (left + width * 0.1)}%`, width: `${80 * width}%`, height: `${100 * mergeCount / mergeTop}%`,
              opacity: !selected || selected.hour === hour ? 1 : 0.35 }} />)}
        </div>
      </>}
      <div className="activity-hours" role="group" aria-label={t('coding.sessionsAtWork')}
        onPointerLeave={() => setHover(null)}
        onPointerCancel={() => { press.current = null }}
        onPointerDown={(event) => {
          press.current = { x: event.clientX, y: event.clientY, isDragging: false }
        }}
        onPointerMove={(event) => {
          const start = press.current
          if (!start || !event.buttons) return
          const distance = Math.abs(event.clientX - start.x)
          if (distance < 4 || distance < Math.abs(event.clientY - start.y)) return
          start.isDragging = true
          if (isFeed) { setHover(null); return }
          const bounds = event.currentTarget.getBoundingClientRect()
          const fraction = (event.clientX - bounds.left) / bounds.width
          const target = hours.find(({ left, width }) => fraction >= left && fraction < left + width)
          if (target) setChosen(target.hour)
        }}>
        {hours.map(({ hour, left, width, average, mergeCount }, index) => (
          <button key={hour} type="button" style={{ left: `${100 * left}%`, width: `${100 * width}%` }}
            aria-label={`${hourLabel(hour)}, ${t('coding.sessionsAtWorkOnly')} ${sessionLabel(average, true)}, ${t('coding.activityMerged')} ${mergeCount}`}
            aria-pressed={chosen === hour} tabIndex={hour === (pinned ?? hours[hours.length - 1]).hour ? 0 : -1}
            className={selected?.hour === hour ? 'is-selected' : ''}
            onPointerEnter={(event) => { if (event.pointerType === 'mouse' && !event.buttons) setHover(hour) }}
            onClick={(event) => {
              if (event.detail && press.current?.isDragging) return
              setHover(null)
              setChosen(chosen === hour ? null : hour)
            }}
            onKeyDown={(event) => {
              if (event.key === 'Escape') { setChosen(null); setHover(null); return }
              if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return
              event.preventDefault()
              const next = index + (event.key === 'ArrowLeft' ? -1 : 1)
              if (!hours[next]) return
              setChosen(hours[next].hour)
              const sibling = event.key === 'ArrowLeft' ? event.currentTarget.previousElementSibling : event.currentTarget.nextElementSibling
              if (sibling instanceof HTMLButtonElement) sibling.focus()
            }} />
        ))}
      </div>
    </div>
    <div className="activity-times muted" style={{ marginRight: axisWidth }} aria-hidden="true">
      {ticks.map(({ hour, left }) => <span key={hour}
        style={ticks.length < 5 ? { marginLeft: `${100 * left}%`, transform: `translateX(-${left < 0.08 ? 0 : 50}%)` } : undefined}>
        {tick.format(hour)}
      </span>)}
    </div>
    {items?.map((item) => <div key={item.itemUrl} className="activity-item">
      <span>{item.itemTitle}</span>
      <a href={webAddressOf(item.itemUrl)} target="_blank" rel="noreferrer">{item.itemLabel}</a>
    </div>)}
  </div>
}
