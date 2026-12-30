import { Link } from 'react-router-dom'

import type { AgentReference } from '../api'
import { useTranslation } from '../i18n/i18n'
import { mailPath, memoryPath } from './dashboardPath'
import { feedClockTextOf } from './feedClock'
import { FeedRowEmptyThumbnail, FeedRowThumbnail } from './feedMedia'
import { FeedMediaGallery } from './feedMedia'
import { ProjectFinished, ProjectProgress, ProjectQuestion, ProjectSteps, type ProjectQuestionData, type ProjectStep } from './codingStatus'
import { ProjectActivityGraph, type ProjectActivity } from './projectActivity'
import { webAddressOf, type FeedMedia } from './feedMediaLayout'
import { WeatherIcon } from './icons'
import { Markdown } from './markdown'

export { webAddressOf }

// The structured layouts a feed card can be drawn in besides text: a list of
// rows, the weather, a day's agenda. The server sends the content as a JSON
// string; anything that does not have the shape of its layout is drawn as a
// plain text card, whose body is always filled in, so a card is never blank.

export interface ListRow {
  rowTitle: string
  rowDetail: string
  rowMeta: string
  rowUrl: string
  rowRecordReference: AgentReference | null
}

export interface HourlyForecast {
  forecastHour: string
  forecastTemperature: number
  forecastSymbol: string
  precipitationChancePercent: number
}

export interface WeatherContent {
  placeName: string
  currentTemperature: number
  temperatureUnit: string
  conditionText: string
  conditionSymbol: string
  highTemperature: number | null
  lowTemperature: number | null
  hourlyForecast: HourlyForecast[]
}

export type AgendaEntryKind = 'meeting' | 'focus' | 'task' | 'break'

export interface AgendaEntry {
  startsAt: string
  endsAt: string
  agendaTitle: string
  agendaEntryKind: AgendaEntryKind
  agendaDetail: string
  agendaRecordReference: AgentReference | null
}

export type FeedLayout =
  | { kind: 'list'; listRows: ListRow[] }
  | { kind: 'weather'; weather: WeatherContent }
  | { kind: 'agenda'; agendaEntries: AgendaEntry[] }
  | { kind: 'project'; project: {
      projectId: string; projectName: string; progressFraction: number | null; progressChange: number | null;
      changeSinceAt: string; headlineText: string; projectSteps: ProjectStep[]; nextText: string;
      finishedItems: { itemLabel: string; itemTitle: string; itemUrl: string }[]; finishedCount: number;
      activity: ProjectActivity | null; question: ProjectQuestionData | null
    } }

type Json = Record<string, unknown>

const isObject = (value: unknown): value is Json => typeof value === 'object' && value !== null && !Array.isArray(value)
const textOf = (value: unknown): string => (typeof value === 'string' ? value : '')
const numberOf = (value: unknown): number | null => (typeof value === 'number' && Number.isFinite(value) ? value : null)
const referenceOf = (value: unknown): AgentReference | null => (isObject(value) ? (value as AgentReference) : null)

// parseFeedLayout reads a card's layout and its content, and says null for a
// card that is to be drawn as text: the text layout, content that is not JSON,
// content of the wrong shape, or a layout with nothing in it to draw.
export function parseFeedLayout(feedCardLayout: string, layoutContent: string): FeedLayout | null {
  if (feedCardLayout !== 'list' && feedCardLayout !== 'weather' && feedCardLayout !== 'agenda' && feedCardLayout !== 'project') return null
  let content: unknown
  try {
    content = JSON.parse(layoutContent)
  } catch {
    return null
  }
  if (!isObject(content)) return null
  if (feedCardLayout === 'project') {
    if (!textOf(content.projectId) || !textOf(content.projectName)) return null
    const question = isObject(content.question) && textOf(content.question.questionId)
      ? { questionId: textOf(content.question.questionId), questionLabel: textOf(content.question.questionLabel),
          questionText: textOf(content.question.questionText), questionDetail: textOf(content.question.questionDetail),
          suggestedAnswer: textOf(content.question.suggestedAnswer),
          answerOptions: Array.isArray(content.question.answerOptions) ? content.question.answerOptions.filter((option): option is string => typeof option === 'string') : [],
          isUrgent: content.question.isUrgent === true } : null
    const activity = isObject(content.activity) && Array.isArray(content.activity.workingSessionCounts)
      ? { activityStartsAt: textOf(content.activity.activityStartsAt),
          activityStepMinutes: numberOf(content.activity.activityStepMinutes) ?? 30,
          workingSessionCounts: content.activity.workingSessionCounts.map((count) => numberOf(count)),
          mergedAts: Array.isArray(content.activity.mergedAts) ? content.activity.mergedAts.filter((at): at is string => typeof at === 'string') : [] } : null
    return { kind: 'project', project: {
      projectId: textOf(content.projectId), projectName: textOf(content.projectName),
      progressFraction: numberOf(content.progressFraction), progressChange: numberOf(content.progressChange),
      changeSinceAt: textOf(content.changeSinceAt), headlineText: textOf(content.headlineText),
      projectSteps: Array.isArray(content.projectSteps) ? content.projectSteps.filter(isObject).map((step) => ({
        stepLabel: textOf(step.stepLabel), stepState: textOf(step.stepState),
      })) : [], nextText: textOf(content.nextText),
      finishedItems: Array.isArray(content.finishedItems) ? content.finishedItems.filter(isObject).map((item) => ({
        itemLabel: textOf(item.itemLabel), itemTitle: textOf(item.itemTitle), itemUrl: textOf(item.itemUrl),
      })) : [], finishedCount: numberOf(content.finishedCount) ?? 0, activity, question,
    } }
  }
  if (feedCardLayout === 'list') {
    if (!Array.isArray(content.listRows)) return null
    const rows = content.listRows.filter(isObject).map((row) => ({
      rowTitle: textOf(row.rowTitle),
      rowDetail: textOf(row.rowDetail),
      rowMeta: textOf(row.rowMeta),
      rowUrl: textOf(row.rowUrl),
      rowRecordReference: referenceOf(row.rowRecordReference),
    }))
    if (rows.length === 0 || rows.some((row) => row.rowTitle === '')) return null
    return { kind: 'list', listRows: rows }
  }
  if (feedCardLayout === 'weather') {
    const currentTemperature = numberOf(content.currentTemperature)
    if (currentTemperature === null) return null
    const hourly = Array.isArray(content.hourlyForecast) ? content.hourlyForecast.filter(isObject) : []
    return {
      kind: 'weather',
      weather: {
        placeName: textOf(content.placeName),
        currentTemperature,
        temperatureUnit: textOf(content.temperatureUnit),
        conditionText: textOf(content.conditionText),
        conditionSymbol: textOf(content.conditionSymbol),
        highTemperature: numberOf(content.highTemperature),
        lowTemperature: numberOf(content.lowTemperature),
        hourlyForecast: hourly.flatMap((hour) => {
          const forecastTemperature = numberOf(hour.forecastTemperature)
          const forecastHour = textOf(hour.forecastHour)
          if (forecastTemperature === null || Number.isNaN(new Date(forecastHour).getTime())) return []
          return [
            {
              forecastHour,
              forecastTemperature,
              forecastSymbol: textOf(hour.forecastSymbol),
              precipitationChancePercent: numberOf(hour.precipitationChancePercent) ?? 0,
            },
          ]
        }),
      },
    }
  }
  if (!Array.isArray(content.agendaEntries)) return null
  const entries = content.agendaEntries.filter(isObject).map((entry) => ({
    startsAt: textOf(entry.startsAt),
    endsAt: textOf(entry.endsAt),
    agendaTitle: textOf(entry.agendaTitle),
    agendaEntryKind: (['meeting', 'focus', 'task', 'break'].includes(textOf(entry.agendaEntryKind))
      ? entry.agendaEntryKind
      : 'task') as AgendaEntryKind,
    agendaDetail: textOf(entry.agendaDetail),
    agendaRecordReference: referenceOf(entry.agendaRecordReference),
  }))
  if (
    entries.length === 0 ||
    entries.some((entry) => entry.agendaTitle === '' || Number.isNaN(new Date(entry.startsAt).getTime()))
  )
    return null
  return { kind: 'agenda', agendaEntries: entries }
}

// recordPathOf is the dashboard page a record reference opens: a mail by its
// item or thread, a page of memory by its path, a calendar record by the
// calendar the caller names. Null for a reference this cannot place.
function recordPathOf(reference: AgentReference | null, calendarPath?: string): string | null {
  if (!reference) return null
  if (reference.itemId) return calendarPath ?? mailPath(reference.itemId, reference.threadId)
  if (reference.threadId && !calendarPath) return mailPath(undefined, reference.threadId)
  if (reference.path) return memoryPath(reference.path)
  return null
}

// weatherKindOf maps a symbol name the agent chose to the dashboard's own
// weather drawing.
function weatherKindOf(symbol: string): string {
  if (symbol.includes('bolt')) return 'thunderstorm'
  if (symbol.includes('snow')) return 'snow'
  if (symbol.includes('rain') || symbol.includes('drizzle')) return 'rain'
  if (symbol.includes('fog')) return 'fog'
  if (symbol.includes('cloud') && symbol.includes('sun')) return 'partlyCloudy'
  if (symbol.includes('cloud')) return 'cloudy'
  if (symbol.includes('sun') || symbol.includes('moon')) return 'clear'
  return 'cloudy'
}

function degrees(value: number, unit?: string): string {
  const suffix = unit ? unit.replace(/^°/, '') : ''
  return `${Math.round(value)}°${suffix}`
}

export function FeedLayoutContent({
  layout,
  postedAt,
  rowMediaByIndex,
  cardMedia,
  body,
}: {
  layout: FeedLayout
  postedAt: string
  rowMediaByIndex?: Map<number, FeedMedia>
  cardMedia?: FeedMedia[]
  body?: string
}) {
  if (layout.kind === 'list') return <FeedListRows rows={layout.listRows} rowMediaByIndex={rowMediaByIndex} />
  if (layout.kind === 'weather') return <FeedWeather weather={layout.weather} />
  if (layout.kind === 'project') return <FeedProject project={layout.project} postedAt={postedAt} cardMedia={cardMedia ?? []} body={body ?? ''} />
  return <FeedAgenda entries={layout.agendaEntries} />
}

function FeedProject({ project, postedAt, cardMedia, body }: {
  postedAt: string
  project: Extract<FeedLayout, { kind: 'project' }>['project']; cardMedia: FeedMedia[]; body: string
}) {
  const { t } = useTranslation()
  return <div className="feed-project">
    <ProjectProgress progressFraction={project.progressFraction} progressChange={project.progressChange}
      changeSinceAt={project.changeSinceAt} isLarge />
    {project.headlineText ? <p className="feed-project-headline">{project.headlineText}</p>
      : body ? <div className="feed-project-headline"><Markdown text={body} /></div> : null}
    <ProjectSteps steps={project.projectSteps} />
    {cardMedia.length > 0 ? <FeedMediaGallery cardMedia={cardMedia} /> : null}
    <ProjectFinished items={project.finishedItems} finishedCount={project.finishedCount} changeSinceAt={project.changeSinceAt} />
    <ProjectActivityGraph activity={project.activity} postedAt={postedAt} />
    {project.question ? <ProjectQuestion key={project.question.questionId} question={project.question} /> : null}
    <div className="feed-project-foot">
      {project.nextText ? <span>{t('coding.nextText', { text: project.nextText })}</span> : null}
      <Link className="button" to={`/coding/projects/${encodeURIComponent(project.projectId)}`}>{t('coding.openProject')}</Link>
      <Link className="button" to={`/coding/projects/${encodeURIComponent(project.projectId)}#ask-lead`}>{t('coding.askTheLead')}</Link>
    </div>
  </div>
}

function FeedListRows({ rows, rowMediaByIndex }: { rows: ListRow[]; rowMediaByIndex?: Map<number, FeedMedia> }) {
  const hasPictureColumn = (rowMediaByIndex?.size ?? 0) > 0
  return (
    <ul className="feed-rows">
      {rows.map((row, index) => {
        const address = webAddressOf(row.rowUrl)
        const recordPath = recordPathOf(row.rowRecordReference)
        const thumbnail = rowMediaByIndex?.get(index)
        const inside = (
          <>
            {thumbnail ? <FeedRowThumbnail media={thumbnail} /> : hasPictureColumn && <FeedRowEmptyThumbnail />}
            <span className="feed-row-text">
              <span className="feed-row-title">{row.rowTitle}</span>
              {row.rowDetail && <span className="feed-row-detail">{row.rowDetail}</span>}
              {row.rowMeta && <span className="feed-row-meta muted">{row.rowMeta}</span>}
            </span>
          </>
        )
        return (
          <li key={`${row.rowTitle}-${index}`}>
            {address ? (
              <a className="feed-row" href={address} target="_blank" rel="noopener noreferrer">
                {inside}
              </a>
            ) : recordPath ? (
              <Link className="feed-row" to={recordPath}>
                {inside}
              </Link>
            ) : (
              <div className="feed-row">{inside}</div>
            )}
          </li>
        )
      })}
    </ul>
  )
}

function FeedWeather({ weather }: { weather: WeatherContent }) {
  const { t } = useTranslation()
  return (
    <div className="feed-weather">
      {weather.placeName && <p className="muted feed-weather-place">{weather.placeName}</p>}
      <div className="feed-weather-now">
        <WeatherIcon kind={weatherKindOf(weather.conditionSymbol)} size={40} />
        <span className="feed-weather-temperature">{degrees(weather.currentTemperature, weather.temperatureUnit)}</span>
        <span className="feed-weather-condition">
          {weather.conditionText && <span>{weather.conditionText}</span>}
          {weather.highTemperature !== null && weather.lowTemperature !== null && (
            <span className="muted">
              {t('feed.weatherHighLow', {
                high: degrees(weather.highTemperature),
                low: degrees(weather.lowTemperature),
              })}
            </span>
          )}
        </span>
      </div>
      {weather.hourlyForecast.length > 0 && (
        <ul className="feed-weather-hours">
          {weather.hourlyForecast.map((hour) => (
            <li key={hour.forecastHour}>
              <span className="muted">{hourOf(hour.forecastHour)}</span>
              <WeatherIcon kind={weatherKindOf(hour.forecastSymbol)} size={20} />
              <span>{degrees(hour.forecastTemperature)}</span>
              {hour.precipitationChancePercent > 0 && (
                <span className="feed-weather-rain">{Math.round(hour.precipitationChancePercent)}%</span>
              )}
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

// clockOf and hourOf say a written time in the zone it was written in, and
// name that zone when it is not the viewer's.
function clockOf(written: string): string {
  return feedClockTextOf(written)
}

function hourOf(written: string): string {
  return feedClockTextOf(written, { isHourOnly: true })
}

function FeedAgenda({ entries }: { entries: AgendaEntry[] }) {
  return (
    <ol className="feed-agenda">
      {entries.map((entry, index) => {
        const recordPath = recordPathOf(entry.agendaRecordReference, '/calendar')
        const inside = (
          <>
            <span className="feed-agenda-title">{entry.agendaTitle}</span>
            {entry.agendaDetail && <span className="feed-row-detail">{entry.agendaDetail}</span>}
          </>
        )
        const end = clockOf(entry.endsAt)
        return (
          <li key={`${entry.startsAt}-${index}`} className={`feed-agenda-entry is-${entry.agendaEntryKind}`}>
            <span className="feed-agenda-time muted">
              {clockOf(entry.startsAt)}
              {end && <span className="feed-agenda-end">{end}</span>}
            </span>
            <span className="feed-agenda-marker" aria-hidden="true" />
            {recordPath ? (
              <Link className="feed-agenda-body" to={recordPath}>
                {inside}
              </Link>
            ) : (
              <span className="feed-agenda-body">{inside}</span>
            )}
          </li>
        )
      })}
    </ol>
  )
}
