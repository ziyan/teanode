import { useState } from 'react'

import { useTranslation } from '../i18n/i18n'
import { runOnTeam, shortMomentText, type CodingSuggestion } from './codingTeam'
import { Tag } from './common'
import { FormDialog } from './dialog'
import { codingAgentName } from './herdrSessions'
import { useToast } from './toast'

interface ProjectAction {
  projectId: string
  onDone: () => void
}

export function FreshStartDialog({ projectId, notice, codingAgentKind, onDone, onClose }: ProjectAction & {
  notice: string
  codingAgentKind: string
  onClose: () => void
}) {
  const { t, language } = useTranslation()
  const toolNotice = (noticeText: string) => language === 'en' ? noticeText :
    codingAgentKind === 'claude' ? t('coding.freshStartClaude') :
    codingAgentKind === 'codex' ? t('coding.freshStartCodex') :
    t('coding.freshStartOther', { tool: codingAgentName(codingAgentKind) })
  const toast = useToast()
  const [noteText, setNoteText] = useState('')
  const [isBusy, setBusy] = useState(false)
  const submit = async () => {
    setBusy(true)
    try {
      const answer = await runOnTeam<string>('FreshStartCodingLead', { project: projectId, noteText })
      toast.done([t('coding.freshStartQueued'), toolNotice(answer)].join(' · '))
      onDone()
    } catch (caught) {
      toast.failure(caught, t('coding.freshStartFailed'))
    } finally {
      setBusy(false)
    }
  }
  return (
    <FormDialog title={t('coding.freshStart')} submitLabel={t('coding.workStartFresh')}
      canSubmit={Boolean(noteText.trim())} busy={isBusy} onSubmit={() => void submit()} onClose={onClose}>
      <p>{t('coding.freshStartHint')}</p>
      {notice ? <p className="warn">{toolNotice(notice)}</p> : null}
      <label>
        <span>{t('coding.freshStartNote')}</span>
        <textarea rows={6} value={noteText} onChange={(event) => setNoteText(event.target.value)} />
      </label>
    </FormDialog>
  )
}

function Recommendation({ suggestion }: { suggestion: CodingSuggestion }) {
  const { t, language } = useTranslation()
  const { suggestionKind, accountLabel, targetAccountLabel, computerName, sessionNames, waitingNames, pausedNames } = suggestion
  const moment = (timestamp: string) => shortMomentText(timestamp, language).replace(/ (?=[AP]M$)/, '\u00a0')
  const title = {
    move: targetAccountLabel ? t('coding.moveTo', { account: accountLabel, target: targetAccountLabel, computer: computerName })
      : t('coding.noRoom', { account: accountLabel }),
    open: t('coding.openOn', { account: accountLabel, tool: codingAgentName(suggestion.codingAgentKind), computer: computerName }),
    retire: t('coding.retireOn', { sessions: sessionNames.join(', '), computer: computerName }),
    none: null,
  }[suggestionKind]
  return (
    <div>
      <strong>{title}</strong>{suggestion.isUrgent ? <> <Tag tone="warn" value={t('coding.urgent')} /></> : null}
      {suggestionKind === 'move' ? <>
        {suggestion.isUsedUp ? <div className="warn">
          {t('coding.noNote')}{suggestion.resetsAt ? <> · {t('coding.resetsAt', { time: moment(suggestion.resetsAt) })}</> : null}
        </div>
          : suggestion.projectedAt && suggestion.resetsAt ? <div>{t('coding.usedUpAbout', {
              time: moment(suggestion.projectedAt), reset: moment(suggestion.resetsAt),
            })}</div> : null}
        {sessionNames.length ? <div>{t('coding.sessionsMoving', { sessions: sessionNames.join(', ') })}</div> : null}
        {waitingNames.length ? <div className="warn">{t('coding.sessionsWaiting', { sessions: waitingNames.join(', ') })}</div> : null}
        {pausedNames.length ? <div>{t('coding.sessionsPaused', { sessions: pausedNames.join(', ') })}</div> : null}
        {targetAccountLabel && suggestion.targetResetsAt ? (
          suggestion.targetProjectedPercent > 100
            ? <div className="warn">{t('coding.targetEarly', { account: targetAccountLabel, reset: moment(suggestion.targetResetsAt) })}</div>
            : <div>{t('coding.targetUsage', { account: targetAccountLabel, percent: Math.round(suggestion.targetProjectedPercent),
                reset: moment(suggestion.targetResetsAt) })}</div>
        ) : null}
      </> : null}
      <details className="coding-sub muted">
        <summary>{t('coding.why')}</summary>
        <div>{t('coding.suggestionCounts', {
          working: suggestion.workingCount, idle: suggestion.idleCount, open: suggestion.openChangeCount,
          waiting: suggestion.waitingCount,
        })}</div>
        {accountLabel && suggestionKind !== 'retire' ? <div>
          {t('coding.accountUsed', { account: accountLabel, percent: Math.round(suggestion.usedPercent) })}
          {suggestionKind === 'open' && suggestion.resetsAt ? <> · {t('coding.resetsAt', { time: moment(suggestion.resetsAt) })}</> : null}
        </div> : null}
        {computerName ? <div>
          {t('coding.computerLoad', {
            computer: computerName, cpu: Math.round(suggestion.cpuUsedPercent),
            memory: Math.round(suggestion.memoryUsedPercent), free: Math.round(suggestion.diskFreeGb),
          })}
        </div> : null}
      </details>
    </div>
  )
}

export function CodingSuggestions({ projectId, suggestions, onDone }: ProjectAction & { suggestions: CodingSuggestion[] }) {
  const { t } = useTranslation()
  const toast = useToast()
  const [isBusy, setBusy] = useState(false)
  const visible = suggestions?.filter((suggestion) => suggestion.suggestionKind !== 'none')
  if (!visible?.length) return null
  const apply = async (suggestionId: string, isDismissed: boolean) => {
    setBusy(true)
    try {
      const didApply = await runOnTeam<boolean>('ApplyCodingSuggestion', { project: projectId, suggestionId, isDismissed })
      if (didApply) toast.done(t(isDismissed ? 'coding.dismissed' : 'coding.suggestionApplied'))
      else toast.failure(new Error(t('coding.suggestionChanged')), t('coding.suggestionFailed'))
    } catch (caught) {
      toast.failure(caught, t('coding.suggestionFailed'))
    } finally {
      setBusy(false)
      onDone()
    }
  }
  return <section className="card coding-card coding-suggestions" aria-label={t('coding.suggestions')}>
    <h3>{t('coding.suggestions')}</h3>
    {visible.map((suggestion) => {
      const { suggestionKind, suggestionId } = suggestion
      const canApply = suggestionKind !== 'move' ||
        Boolean(suggestion.targetAccountLabel && suggestion.sessionNames.length)
      return <div key={suggestionId} className="coding-suggestion">
        <Recommendation suggestion={suggestion} />
        <div className="coding-work-tags">
          {canApply ? <button type="button" disabled={isBusy} onClick={() => void apply(suggestionId, false)}>
            {t(suggestionKind === 'move' ? 'coding.moveSessions' : suggestionKind === 'open' ? 'herdr.open' : 'coding.retire')}
          </button> : null}
          <button type="button" disabled={isBusy} onClick={() => void apply(suggestionId, true)}>{t('coding.dismiss')}</button>
        </div>
      </div>
    })}
  </section>
}
