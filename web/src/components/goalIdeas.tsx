import { useEffect, useState } from 'react'
import { Navigate, useLocation } from 'react-router-dom'

import { graphql, openAgentConversation, sendToAgentConversation } from '../api'
import { Key, useTranslation } from '../i18n/i18n'
import { ErrorMessage, Tag, formatTime } from './common'
import { Column, DataTable } from './dataTable'
import { CheckIcon, RestartIcon } from './icons'
import { Idea, IdeaList, IdeaRow, LIST_IDEAS, setIdeaStatus, startIdea } from './ideaRow'
import { SettingsSection } from './settingsList'
import { useToast } from './toast'
import { useQuery } from './useQuery'

// The Ideas section of the Goals tab: what the agent offers to do for the
// person, the ones found in their own mail and memory first and then the
// rest by area, and at the end the history of every idea taken up, finished,
// dismissed or gone stale. The same list the command line's agent idea shows
// and the agent manages with its idea tool. The old Ideas tab's address
// opens the Goals tab at this section.

type ClosedStatus = 'started' | 'done' | 'dismissed' | 'expired'

const HISTORY_STATUSES: ClosedStatus[] = ['started', 'done', 'dismissed', 'expired']

// ideaStatusKey is the words for what became of an idea in the history: for
// an expired one, why, when the server says; "out of date" for one that
// expired before it kept a reason.
export function ideaStatusKey(idea: Pick<Idea, 'ideaStatus' | 'expiredReason'>): Key {
  if (idea.ideaStatus === 'expired' && idea.expiredReason) return `ideas.expiredReason.${idea.expiredReason}` as Key
  return `ideas.status.${idea.ideaStatus}` as Key
}

// IdeasRedirect is where the old Ideas tab's address leads: the Goals tab, at
// its Ideas section.
export function IdeasRedirect() {
  return <Navigate to="/settings/agent/goals#ideas" replace />
}

export function GoalIdeas() {
  const { t, language } = useTranslation()
  const toast = useToast()
  const location = useLocation()
  const [busy, setBusy] = useState(false)
  const [isShowingHistory, setShowingHistory] = useState(false)
  const { data, error, reload } = useQuery(() => graphql<IdeaList>(LIST_IDEAS, { language }), [language])
  const ideas = data?.ListAgentIdeas.ideas ?? []
  const categories = data?.ListAgentIdeas.ideaCategories ?? []
  const open = ideas.filter((idea) => idea.ideaStatus === 'open')
  const history = ideas.filter((idea) => idea.ideaStatus !== 'open')
  const isShown = open.length > 0 || history.length > 0

  // A link to #ideas, the old Ideas tab's address among them, scrolls here
  // once the section has been drawn.
  useEffect(() => {
    if (!isShown || location.hash !== '#ideas') return
    document.getElementById('ideas')?.scrollIntoView?.()
  }, [isShown, location.hash])

  if (error) return <ErrorMessage error={error} />
  if (!isShown) return null

  async function act(work: () => Promise<void>, done?: string) {
    setBusy(true)
    try {
      await work()
      if (done) toast.done(done)
      await reload()
    } catch (caught) {
      toast.failure(caught, t('ideas.failed'))
    } finally {
      setBusy(false)
    }
  }
  const onStart = (idea: Idea) =>
    void act(async () => {
      const started = await startIdea(idea, language)
      sendToAgentConversation(started.conversationId, started.openingRequest)
    })
  const onDismiss = (idea: Idea) => void act(() => setIdeaStatus(idea, 'dismissed'), t('ideas.dismissed'))

  const personal = open.filter((idea) => idea.ideaKind === 'personal')
  const catalog = categories.flatMap((category) =>
    open.filter((idea) => idea.ideaKind === 'catalog' && idea.ideaCategory === category.ideaCategory),
  )
  const offered = [...personal, ...catalog]

  return (
    <SettingsSection id="ideas" card title={t('goals.ideas')} description={t('goals.ideasHint')}>
      {offered.length > 0 ? (
        <div className="idea-list">
          {offered.map((idea) => (
            <IdeaRow key={idea.id} idea={idea} busy={busy} onStart={onStart} onDismiss={onDismiss} />
          ))}
        </div>
      ) : null}
      {history.length === 0 ? null : isShowingHistory ? (
        <IdeaHistory
          ideas={history}
          busy={busy}
          onMarkDone={(idea) => void act(() => setIdeaStatus(idea, 'done'), t('ideas.markedDone'))}
          onRestore={(idea) => {
            // A catalog idea expires when the agent stops offering it. One
            // that needs a tool the person has not connected would only
            // expire again, so the server refuses it, and it comes back on
            // its own with the tool. One they already do can come back, and
            // stays. A personal idea restored past its date comes back with
            // no date at all.
            if (idea.ideaKind === 'catalog' && idea.ideaStatus === 'expired' && idea.expiredReason !== 'already_used') {
              toast.failed(
                t(idea.expiredReason === 'missing_tool' ? 'ideas.cannotRestoreMissingTool' : 'ideas.cannotRestore'),
              )
              return
            }
            void act(() => setIdeaStatus(idea, 'open'), t('ideas.restored'))
          }}
        />
      ) : (
        <button type="button" onClick={() => setShowingHistory(true)}>
          {t('goals.showIdeaHistory', { count: String(history.length) })}
        </button>
      )}
    </SettingsSection>
  )
}

// IdeaHistory is every idea that is no longer only on offer: taken up,
// finished, dismissed or gone stale, the latest first, shown when the person
// asks for it. Any of them can be restored to the open ideas, to be taken up
// afresh.
function IdeaHistory({
  ideas,
  busy,
  onMarkDone,
  onRestore,
}: {
  ideas: Idea[]
  busy: boolean
  onMarkDone: (idea: Idea) => void
  onRestore: (idea: Idea) => void
}) {
  const { t, plural } = useTranslation()
  const when = (idea: Idea) => idea.closedAt ?? idea.startedAt ?? idea.createdAt
  const rows = [...ideas].sort((first, second) => when(second).localeCompare(when(first)))
  const tone = (idea: Idea) =>
    idea.ideaStatus === 'done' ? 'good' : idea.ideaStatus === 'started' ? 'warn' : undefined
  const columns: Column<Idea>[] = [
    {
      key: 'headline',
      header: t('ideas.idea'),
      truncate: true,
      value: (idea) => idea.headline,
      render: (idea) =>
        idea.startedConversationId ? (
          <button
            type="button"
            className="idea-history-title"
            title={idea.headline}
            onClick={() => openAgentConversation(idea.startedConversationId)}
          >
            {idea.emoji} {idea.headline}
          </button>
        ) : (
          <span className="idea-history-title" title={idea.headline}>
            {idea.emoji} {idea.headline}
          </span>
        ),
    },
    {
      key: 'ideaStatus',
      header: t('ideas.status'),
      width: '15rem',
      filter: 'select',
      options: HISTORY_STATUSES.map((status) => ({ value: status, label: t(`ideas.status.${status}` as Key) })),
      value: (idea) => idea.ideaStatus,
      render: (idea) => <Tag value={t(ideaStatusKey(idea))} tone={tone(idea)} />,
    },
    {
      key: 'when',
      header: t('ideas.when'),
      width: '11rem',
      value: (idea) => formatTime(when(idea)),
      sort: (first, second) => when(first).localeCompare(when(second)),
    },
    {
      key: 'actions',
      header: '',
      width: '5rem',
      render: (idea) => (
        <div className="row-actions">
          {idea.ideaStatus === 'started' ? (
            <button
              type="button"
              className="icon-action"
              disabled={busy}
              title={t('ideas.markDone')}
              aria-label={`${idea.headline}: ${t('ideas.markDone')}`}
              onClick={() => onMarkDone(idea)}
            >
              <CheckIcon size={16} />
            </button>
          ) : null}
          <button
            type="button"
            className="icon-action"
            disabled={busy}
            title={t('ideas.restore')}
            aria-label={`${idea.headline}: ${t('ideas.restore')}`}
            onClick={() => onRestore(idea)}
          >
            <RestartIcon size={16} />
          </button>
        </div>
      ),
    },
  ]
  return (
    <DataTable
      columns={columns}
      rows={rows}
      rowKey={(idea) => idea.id}
      emptyMessage={t('ideas.noHistory')}
      countLabel={(count) => plural(count, { one: 'ideas.countOne', other: 'ideas.countOther' })}
    />
  )
}
