import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'

import { useTranslation } from '../i18n/i18n'
import { codingProjectPath, FactRows, LONG_WINDOW_MINUTES, runOnTeam, type CodingUsageWindow, type TeamAccount, type TeamComputer, type TeamProject } from './codingTeam'
import { fileAddressOf, webAddressOf } from './feedMediaLayout'
import { codingAgentName, codingPagePath } from './herdrSessions'
import { Markdown } from './markdown'
import { MenuButton } from './menuButton'
import { MoreIcon } from './icons'
import { useQuestionDraft } from './codingQuestionDrafts'
import { useToast } from './toast'

export interface ProjectStep {
  stepLabel: string
  stepState: string
}

const STEP_CLASSES: Record<string, string> = {
  done: 'is-done', in_progress: 'is-in-progress', waiting_for_person: 'is-waiting-for-person',
  not_started: 'is-not-started', unknown: 'is-unknown',
}

export interface ProjectActivity {
  activityStartsAt: string
  activityStepMinutes: number
  workingSessionCounts: (number | null)[]
  mergedAts: string[]
}

export interface ProjectQuestionData {
  questionId: string
  questionLabel: string
  questionText: string
  questionDetail?: string
  suggestedAnswer?: string
  answerOptions: string[]
  isUrgent?: boolean
}

export function CountPhrase({ count, words, isDanger = false }: { count: number; words: string; isDanger?: boolean }) {
  const numberText = String(count)
  const position = words.indexOf(numberText)
  if (position < 0) return <span className={isDanger ? 'danger' : undefined}>{words}</span>
  return <span className={isDanger ? 'danger' : undefined}>{words.slice(0, position)}<strong>{numberText}</strong>{words.slice(position + numberText.length)}</span>
}

function recoveryAt(account: TeamAccount, short?: CodingUsageWindow, week?: CodingUsageWindow) {
  if (account.isUsedUp && account.usedUpUntil) return account.usedUpUntil
  const shortUsed = short && !short.hasReset ? short.usedPercent : 0
  const weekUsed = week && !week.hasReset ? week.usedPercent : 0
  if (shortUsed >= 100 && weekUsed >= 100) {
    if (!short?.resetsAt || !week?.resetsAt) return week?.resetsAt ?? short?.resetsAt
    return Date.parse(week.resetsAt) >= Date.parse(short.resetsAt) ? week.resetsAt : short.resetsAt
  }
  if (weekUsed >= 80 && weekUsed > shortUsed) return week?.resetsAt
  if (shortUsed >= 80) return short?.resetsAt
  return account.usedUpUntil ?? short?.resetsAt ?? week?.resetsAt
}

function recoveryDay(reset: Date): Intl.DateTimeFormatOptions {
  const now = new Date()
  if (reset.toDateString() === now.toDateString()) return {}
  return Math.abs(reset.getTime() - now.getTime()) < 6 * 86_400_000
    ? { weekday: 'short' }
    : { month: 'short', day: 'numeric' }
}

export function CodingAccountsOverview({ accounts }: { accounts: TeamAccount[] }) {
  const { t, language } = useTranslation()
  return <section className="coding-status-overview card">
      <h3>{t('coding.accounts')} <small>{t('coding.accountRingsHelp')}</small></h3>
      <div className="coding-status-overview-items">{accounts.map((account) => {
        const week = account.usageWindows?.find((window) => window.windowMinutes >= LONG_WINDOW_MINUTES)
        const short = account.usageWindows?.find((window) => window.windowMinutes < LONG_WINDOW_MINUTES)
        const left = (window: typeof week) => window ? (window.hasReset ? 100 : Math.max(0, 100 - window.usedPercent)) : null
        const weekLeft = left(week)
        const shortLeft = left(short)
        const leftPercents = [weekLeft, shortLeft].filter((percent): percent is number => percent !== null)
        const remainder = leftPercents.length ? Math.round(Math.min(...leftPercents)) : null
        const low = account.isUsageLow || account.isUsedUp
        const lowWeek = low && weekLeft !== null && weekLeft <= (shortLeft ?? 100)
        const lowShort = low && shortLeft !== null && shortLeft <= (weekLeft ?? 100)
        const until = recoveryAt(account, short, week)
        const others = accounts.filter((other) => other !== account && other.codingAgentKind === account.codingAgentKind)
        const accountLabel = (['planName', 'organizationName'] as const)
          .find((field) => account[field] && others.every((other) => other[field] !== account[field]))
        const accountText = (accountLabel && account[accountLabel]) || account.accountEmail || account.organizationName || account.planName
        const backAt = low && until ? new Date(until) : null
        const day = backAt ? recoveryDay(backAt) : {}
        const backText = backAt ? t('coding.backAt', { time: backAt.toLocaleTimeString(language, { ...day, hour: 'numeric', minute: '2-digit' }) }) : ''
        const backShortText = backAt ? t('coding.backAt', { time: backAt.toLocaleTimeString(language, { ...day, hour: 'numeric' }) }) : ''
        return <div key={account.accountKey} className="coding-status-account">
          <div className="coding-status-rings" role="img"
            aria-label={low ? t('coding.runsOut') : t('coding.percentLeft', { percent: remainder ?? 0 })}>
            <svg viewBox="0 0 64 64" aria-hidden="true">
              <circle cx="32" cy="32" r="27" className="track" />
              <circle cx="32" cy="32" r="27" className={lowWeek ? 'fill is-low' : 'fill'} strokeDasharray={`${(weekLeft ?? 0) * 1.697} 170`} />
              <circle cx="32" cy="32" r="19" className="track" />
              <circle cx="32" cy="32" r="19" className={lowShort ? 'fill is-low' : 'fill'} strokeDasharray={`${(shortLeft ?? 0) * 1.194} 120`} />
            </svg>
            <strong>{low ? <svg className="coding-status-warning" viewBox="-1 2 26 26" aria-hidden="true"><path d="M12 2 23 22H1Z" /><path d="M12 8v7m0 3v.5" /></svg> : remainder}</strong>
          </div>
          <b>{codingAgentName(account.codingAgentKind)}</b>
          <span className="muted" title={accountText}>{accountText}</span>
          {backAt ? <small className="warn" title={backText} aria-label={backText}>{backShortText}</small> : null}
        </div>
      })}</div>
      <Link className="coding-status-overview-open" to="/coding/accounts">{t('coding.allAccounts')} <span aria-hidden="true">›</span></Link>
  </section>
}

export function CodingComputersOverview({ computers }: { computers: TeamComputer[] }) {
  const { t } = useTranslation()
  return <section className="coding-status-overview card">
      <h3>{t('coding.computers')} <small>{t('coding.computerGraphHelp')}</small></h3>
      <div className="coding-status-overview-items">{computers.map((computer) => {
        const health = computer.computerHealth
        const samples = computer.computerSamples ?? []
        const points = samples.map((sample, index) => `${index * 100 / Math.max(1, samples.length - 1)},${100 - Math.max(0, Math.min(100, sample.cpuUsedPercent))}`).join(' ')
        const memory = health?.memoryUsedBytes != null && health.memoryTotalBytes ? 100 * health.memoryUsedBytes / health.memoryTotalBytes : 0
        return <div key={computer.computerName} className={computer.isAnswering ? 'coding-status-computer' : 'coding-status-computer is-offline'}>
          <b>{computer.computerName}</b>
          <div className="coding-status-computer-chart">{points ? <svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
            <polygon points={`0,100 ${points} 100,100`} fill="currentColor" opacity="0.18" />
            <polyline points={points} fill="none" stroke="currentColor" strokeWidth="2" vectorEffect="non-scaling-stroke" />
          </svg> : <span className="muted">{t('coding.noComputerReadings')}</span>}</div>
          <div className="coding-status-memory"><span style={{ width: `${memory}%` }} /></div>
          <span className="muted">{computer.isAnswering
            ? [health?.cpuUsedPercent != null ? `${Math.round(health.cpuUsedPercent)}%` : '', health?.temperatureCelsius != null ? `${Math.round(health.temperatureCelsius)}°` : ''].filter(Boolean).join(' · ')
            : t('coding.offline')}</span>
        </div>
      })}</div>
      <Link className="coding-status-overview-open" to="/coding/computers">{t('coding.allComputers')} <span aria-hidden="true">›</span></Link>
  </section>
}

export function ProjectProgress({
  progressFraction,
  progressChange,
  changeSinceAt,
  isLarge = false,
}: {
  progressFraction?: number | null
  progressChange?: number | null
  changeSinceAt?: string | null
  isLarge?: boolean
}) {
  const { t, language } = useTranslation()
  if (progressFraction == null) return null
  const percent = Math.round(Math.max(0, Math.min(1, progressFraction)) * 100)
  const change = progressChange ? Math.round(progressChange * 100) : 0
  const previous = Math.max(0, Math.min(100, percent - change))
  return (
    <div className={isLarge ? 'project-status-progress is-large' : 'project-status-progress'}>
      <div className="project-status-numbers">
        <strong>{percent}%</strong>
        {change !== 0 ? (
          <span className={change > 0 ? 'project-status-positive' : 'muted'}>
            {change > 0 ? '+' : ''}{change}
            {changeSinceAt && isLarge
              ? ` ${t('coding.sinceTime', { time: new Date(changeSinceAt).toLocaleTimeString(language, { hour: 'numeric', minute: '2-digit' }) })}`
              : null}
          </span>
        ) : null}
      </div>
      <div className="project-status-bar" role="img" aria-label={t('coding.percentComplete', { percent })}>
        <span className="project-status-before" style={{ width: `${Math.min(previous, percent)}%` }} />
        <span className="project-status-new" style={{ width: `${Math.max(0, percent - previous)}%` }} />
      </div>
    </div>
  )
}

export function ProjectSteps({ steps }: { steps?: ProjectStep[] | null }) {
  const { t } = useTranslation()
  if (!steps?.length) return null
  const lastDoneIndex = steps.reduce((last, step, index) => step.stepState === 'done' ? index : last, -1)
  return (
    <ol className="project-status-steps">
      {steps.map((step, index) => {
        const isKnown = ['done', 'in_progress', 'waiting_for_person', 'not_started'].includes(step.stepState)
        const state = isKnown ? step.stepState : 'unknown'
        return (
          <li key={index} className={`${STEP_CLASSES[state]} ${index < lastDoneIndex ? 'has-finished-line' : ''}`}>
            <span className="project-status-step-mark" aria-hidden="true">
              <svg viewBox="0 0 24 24" focusable="false">
                <circle cx="12" cy="12" r="9" className="step-circle" />
                {state === 'done' ? <path d="m7 12 3 3 7-7" className="step-check" /> : null}
                {state === 'waiting_for_person' ? <><path d="M9.4 9a2.8 2.8 0 1 1 4.4 2.3c-1.2.8-1.8 1.3-1.8 2.7" className="step-question" /><circle cx="12" cy="17" r="1" className="step-dot" /></> : null}
                {state === 'in_progress' ? <circle cx="12" cy="12" r="4" className="step-dot" /> : null}
              </svg>
            </span>
            <span className="project-status-step-label" title={step.stepLabel}>{step.stepLabel}</span>
            <span className="visually-hidden">{isKnown ? t(`coding.step.${state}` as 'coding.step.done') : step.stepState}</span>
          </li>
        )
      })}
    </ol>
  )
}

export function ProjectActivityGraph({ activity }: { activity?: ProjectActivity | null }) {
  const { t, language } = useTranslation()
  if (!activity?.workingSessionCounts?.length) return null
  const counts = activity.workingSessionCounts
  const maximum = Math.max(1, ...counts.filter((count): count is number => count !== null))
  const points = counts.map((count, index) => count === null ? null : {
    x: (index / Math.max(1, counts.length - 1)) * 100, y: 100 - (count / maximum) * 85,
  })
  const segments: { x: number; y: number }[][] = []
  for (let index = 0; index < points.length; index++) {
    const point = points[index]
    if (!point) continue
    if (!segments.length || !points[index - 1]) segments.push([])
    segments[segments.length - 1].push(point)
  }
  const merged = activity.mergedAts.flatMap((at) => {
    const x = Math.max(0, Math.min(100, ((new Date(at).getTime() - new Date(activity.activityStartsAt).getTime()) /
      (activity.activityStepMinutes * 60_000 * counts.length)) * 100))
    const exact = points.find((point) => point && Math.abs(point.x - x) < 0.001)
    if (exact) return [{ x, y: exact.y }]
    const leftIndex = Math.floor(x / 100 * Math.max(1, counts.length - 1))
    const left = points[leftIndex]
    const right = points[leftIndex + 1]
    if (!left || !right) return []
    return [{ x, y: left.y + (right.y - left.y) * (x - left.x) / (right.x - left.x) }]
  })
  return (
    <div className="project-status-activity">
      <h4>{t(merged.length ? 'coding.sessionsAtWork' : 'coding.sessionsAtWorkOnly')}</h4>
      <div className="project-status-activity-chart">
        <svg viewBox="0 0 100 100" preserveAspectRatio="none" role="img" aria-label={t('coding.sessionsAtWorkOnly')}>
          {segments.map((segment, index) => <g key={index}>
            <polygon points={`${segment[0].x},100 ${segment.map((point) => `${point.x},${point.y}`).join(' ')} ${segment[segment.length - 1].x},100`}
              className="project-status-activity-fill" />
            <polyline points={segment.map((point) => `${point.x},${point.y}`).join(' ')}
              fill="none" stroke="currentColor" strokeWidth="2" vectorEffect="non-scaling-stroke" />
          </g>)}
        </svg>
        {merged.map((position, index) => <span key={index} className="project-status-merge"
          style={{ left: `${position.x}%`, top: `${position.y}%` }} aria-hidden="true" />)}
      </div>
      <div className="project-status-activity-times muted">
        <span>{new Date(activity.activityStartsAt).toLocaleString(language, { month: 'short', day: 'numeric', hour: 'numeric' })}</span>
        <span>{t('coding.now')}</span>
      </div>
    </div>
  )
}

export function ProjectQuestion({ question, onAnswered }: { question: ProjectQuestionData; onAnswered?: () => void }) {
  const { t } = useTranslation()
  const toast = useToast()
  const { draft: { isBusy, isReplying: isWriting, text: answerText }, update, clear } = useQuestionDraft(question.questionId)
  const [isDone, setDone] = useState(false)
  if (isDone) return null
  const answer = async (text: string | null) => {
    update({ isBusy: true })
    try {
      if (text === null) await runOnTeam('PostponeCodingQuestion', { question: question.questionId })
      else await runOnTeam('AnswerCodingQuestion', { question: question.questionId, answerText: text })
      if (text !== null) clear()
      else update({ isBusy: false })
      setDone(true)
      onAnswered?.()
    } catch (caught) {
      toast.failure(caught, t('coding.answerFailed'))
      update({ isBusy: false })
    }
  }
  const options = question.suggestedAnswer
    ? [question.suggestedAnswer, ...question.answerOptions.filter((option) => option !== question.suggestedAnswer)]
    : question.answerOptions
  return (
    <article className="project-status-question" aria-label={question.questionLabel}>
      <strong>{question.questionText}</strong>
      {question.questionDetail ? <p>{question.questionDetail}</p> : null}
      <div className="project-status-question-actions">
        {options.map((option) => (
          <button key={option} type="button" className={option === question.suggestedAnswer ? 'primary' : undefined}
            disabled={isBusy} onClick={() => void answer(option)}>{option}</button>
        ))}
        <button type="button" disabled={isBusy} onClick={() => void answer(null)}>{t('coding.later')}</button>
        <button type="button" disabled={isBusy} onClick={() => update({ isReplying: !isWriting })}>{t('coding.reply')}</button>
      </div>
      {isWriting ? <form onSubmit={(event) => { event.preventDefault(); if (answerText.trim()) void answer(answerText.trim()) }}>
        <textarea disabled={isBusy} value={answerText} onChange={(event) => update({ text: event.target.value })} aria-label={t('coding.reply')} />
        <button type="submit" disabled={isBusy || !answerText.trim()}>{t('coding.reply')}</button>
      </form> : null}
    </article>
  )
}

export function ProjectPicture({ pictureUrl }: { pictureUrl?: string | null }) {
  if (!pictureUrl) return null
  const address = fileAddressOf(pictureUrl)
  return address ? <img className="project-status-picture" src={address} alt="" loading="lazy" /> : null
}

export function ProjectFinished({ items, finishedCount, changeSinceAt }: {
  items: { itemLabel: string; itemTitle: string; itemUrl: string }[]
  finishedCount: number
  changeSinceAt?: string | null
}) {
  const { t, language } = useTranslation()
  if (!finishedCount) return null
  const since = changeSinceAt ? new Date(changeSinceAt).toLocaleTimeString(language, { hour: 'numeric', minute: '2-digit' }) : ''
  return <div className="project-status-finished">
    <h4>{since ? t('coding.finishedSince', { time: since }) : t('coding.finished')}</h4>
    <ul>{items.map((item, index) => <li key={index}><span className="project-status-finished-check" aria-hidden="true">✓</span> {item.itemTitle}{' '}
      {webAddressOf(item.itemUrl) ? <a href={item.itemUrl} target="_blank" rel="noopener noreferrer">{item.itemLabel}</a> : item.itemLabel}
    </li>)}</ul>
    {finishedCount > items.length ? <span className="muted">{t('coding.moreFinished', { count: finishedCount - items.length })}</span> : null}
  </div>
}

export function ProjectOpenButton({ projectId }: { projectId: string }) {
  const { t } = useTranslation()
  return <Link className="button" to={codingProjectPath(projectId)}>{t('coding.openProject')}</Link>
}

export function CodingProjectCard({ teamProject, onChanged, onOpen, onAssign, onSettings }: {
  teamProject: TeamProject; onChanged: () => void; onOpen: () => void; onAssign: () => void; onSettings: () => void
}) {
  const { t, plural, language } = useTranslation()
  const toast = useToast()
  const navigate = useNavigate()
  const [isAsking, setAsking] = useState(false)
  const [askText, setAskText] = useState('')
  const [isBusy, setBusy] = useState(false)
  const { project } = teamProject
  const sessions = teamProject.sessions.filter((session) => !session.isLead)
  const shownSessions = sessions.filter((session) => session.herdrSessionState === 'working').slice(0, 3)
  const remainingSessions = sessions.filter((session) => !shownSessions.includes(session))
  const lead = teamProject.sessions.find((session) => session.isLead)
  const question = teamProject.shownQuestions[0]
  const ask = async () => {
    if (!askText.trim()) return
    setBusy(true)
    try {
      await runOnTeam('AskCodingLead', { project: project.id, text: askText.trim() })
      setAskText('')
      setAsking(false)
      onChanged()
    } catch (caught) {
      toast.failure(caught, t('coding.askLeadFailed'))
    } finally {
      setBusy(false)
    }
  }
  return <section className="card coding-card coding-project-card" aria-label={project.projectName}
    onClick={(event) => {
      if ((event.target as HTMLElement).closest('button, a, input, textarea, select')) return
      navigate(codingProjectPath(project.id))
    }}>
    <div className="coding-project-card-head">
      <button type="button" className="coding-project-title" onClick={() => navigate(codingProjectPath(project.id))}>{project.projectName}</button>
      {teamProject.isPaused ? <span className="coding-paused">{teamProject.pausedUntil
        ? t('coding.pausedUntil', { time: new Date(teamProject.pausedUntil).toLocaleTimeString(language, { hour: 'numeric', minute: '2-digit' }) })
        : t('coding.paused')}</span> : null}
      <ProjectProgress progressFraction={teamProject.progressFraction} progressChange={teamProject.progressChange} />
    </div>
    <div className="coding-project-card-body">
      <div>
        {project.headlineText ? <p className="coding-project-headline">{project.headlineText}</p>
          : lead?.lastAgentText
            ? <div className="coding-project-headline coding-project-fallback"><Markdown text={
                lead.lastAgentOpeningText || lead.lastAgentText.split(/\n\s*\n/)[0]
              } /></div>
            : null}
        <ProjectSteps steps={project.projectSteps} />
        {question ? <ProjectQuestion key={question.question.id} question={{
          questionId: question.question.id, questionLabel: question.questionLabel,
          questionText: question.question.questionText, questionDetail: question.question.questionDetail,
          suggestedAnswer: question.question.suggestedAnswer, answerOptions: question.question.answerOptions,
          isUrgent: question.question.isUrgent,
        }} onAnswered={onChanged} /> : null}
        {teamProject.laterQuestionCount > 0 ? <p className="muted">{plural(teamProject.laterQuestionCount, {
          one: 'coding.laterOne', other: 'coding.laterOther',
        })}</p> : null}
        <FactRows factRows={project.factRows} />
      </div>
      {sessions.length ? <div className="coding-project-sessions">
        {shownSessions.map((session) => <button key={`${session.computerName}/${session.paneId}`}
          type="button" onClick={() => navigate(codingPagePath({ computer: session.computerName, paneId: session.paneId }),
            { state: { hasSessionOrigin: true } })}>
          <span className={session.herdrSessionState === 'working' ? 'coding-session-dot is-working' : 'coding-session-dot'} />
          <strong>{session.sessionName}</strong>
          <span className="muted">{session.progressText || t(`herdr.state.${session.herdrSessionState}` as 'herdr.state.idle')}</span>
          {session.progressFraction != null ? <span className="muted">{Math.round(session.progressFraction * 100)}%</span> : null}
        </button>)}
        {remainingSessions.length > 0 ? <p className="muted">{plural(remainingSessions.length, { one: 'coding.moreSessionsOne', other: 'coding.moreSessionsOther' }, {
          working: remainingSessions.filter((session) => session.herdrSessionState === 'working').length,
        })}</p> : null}
      </div> : null}
    </div>
    <div className="coding-project-card-foot">
      <span className="coding-project-card-counts">{teamProject.changeCounts ? <>
        {teamProject.changeCounts.mergedTodayCount ? <CountPhrase count={teamProject.changeCounts.mergedTodayCount}
          words={plural(teamProject.changeCounts.mergedTodayCount, { one: 'coding.mergedTodayOne', other: 'coding.mergedTodayOther' })} /> : null}
        {teamProject.changeCounts.openCount ? <CountPhrase count={teamProject.changeCounts.openCount}
          words={plural(teamProject.changeCounts.openCount, { one: 'coding.openOne', other: 'coding.openOther' })} /> : null}
        {teamProject.changeCounts.failingCount ? <CountPhrase count={teamProject.changeCounts.failingCount}
          words={plural(teamProject.changeCounts.failingCount, { one: 'coding.failingOne', other: 'coding.failingOther' })} isDanger /> : null}
      </> : null}</span>
      {lead && lead.herdrSessionState !== 'asking'
        ? <button type="button" onClick={() => setAsking(!isAsking)}>{t('coding.askTheLead')}</button> : null}
      <MenuButton label={t('coding.projectActions')} icon={<MoreIcon />} className="icon-button"
        render={(close) => <>
          <button type="button" role="menuitem" onClick={() => { close(); onOpen() }}>{t('herdr.open')}</button>
          <button type="button" role="menuitem" onClick={() => { close(); onAssign() }}>{t('coding.assignWork')}</button>
          <button type="button" role="menuitem" onClick={() => { close(); onSettings() }}>{t('coding.settings')}</button>
        </>} />
    </div>
    {isAsking ? <form className="coding-project-ask" onSubmit={(event) => { event.preventDefault(); void ask() }}>
      <textarea value={askText} onChange={(event) => setAskText(event.target.value)} aria-label={t('coding.askTheLead')} />
      <button type="submit" disabled={isBusy || !askText.trim()}>{t('coding.askTheLead')}</button>
    </form> : null}
  </section>
}
