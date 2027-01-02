import { useEffect, useRef, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'

import { PageHeadingActions, useBreadcrumbDetail, useHeadingActionSlot } from '../components/breadcrumb'
import {
  CodingLoading,
  codingProjectPath,
  FactRows,
  projectCountsText,
  runOnTeam,
  ScreenQuestion,
  sessionKeyOf,
  SessionsTable,
  TEAM_EVERY_MS,
  TeamQuestionRow,
  type CodingProject,
  type CodingProjectRead,
  type CodingTeam,
  type TeamSession,
  type TeamWorkItem,
} from '../components/codingTeam'
import { AssignWorkDialog, CodingProjectDialog, CodingPromptsDialog, type AssignStart } from '../components/codingTeamDialogs'
import { ProjectPicture, ProjectProgress, ProjectSteps } from '../components/codingStatus'
import { CodingSuggestions, FreshStartDialog } from '../components/codingSuggestions'
import { ProjectActivityGraph } from '../components/projectActivity'
import { isCodingProjectVisitActive, rememberedCodingProject, rememberedCodingTeam, rememberCodingProject } from '../components/codingProjectCache'
import { useAddressParameters } from '../hooks/useAddressParameters'
import { DataTable } from '../components/dataTable'
import { Tag } from '../components/common'
import { codingPagePath, HerdrOpenDialog } from '../components/herdrSessions'
import { Markdown } from '../components/markdown'
import { MenuButton } from '../components/menuButton'
import { PageToolbar } from '../components/pageToolbar'
import { RelativeTime } from '../components/relativeTime'
import { SettingsEmpty } from '../components/settingsList'
import { useToast } from '../components/toast'
import { useVisiblePolling } from '../components/visiblePolling'
import { useTranslation, type Key } from '../i18n/i18n'
import { MoreIcon } from '../components/icons'

// One project of the Coding page: what happened since the person last looked,
// what is left, a word with its lead, its questions, and who does what.

// This many items of a kind are listed; the rest are counted, and opened.
const WORK_ITEMS_SHOWN = 8

const WORK_GROUPS: { state: TeamWorkItem['teamWorkState']; label: Key }[] = [
  { state: 'merging', label: 'coding.workMerging' },
  { state: 'open', label: 'coding.workOpen' },
  { state: 'in_work', label: 'coding.workInWork' },
  { state: 'not_started', label: 'coding.workNotStarted' },
]

interface WorkGroup {
  state: TeamWorkItem['teamWorkState'] | 'ready'
  label?: Key
  items: TeamWorkItem[]
}

function WorkItemRow({ item }: { item: TeamWorkItem }) {
  const { t } = useTranslation()
  const isMerged = item.teamWorkState === 'merged'
  const changedAt = isMerged ? item.mergedAt : item.updatedAt
  return (
    <tr>
      <td className="nowrap">
        <a href={item.itemUrl} target="_blank" rel="noreferrer">
          {item.itemLabel}
        </a>
      </td>
      <td>
        {item.itemTitle}
        {item.readyCommit ? <>
          <code className="coding-sub muted" title={item.readyCommit}>{item.readyCommit.slice(0, 9)}</code>
          {item.proofText ? <span className="coding-sub coding-next-text">{item.proofText}</span> : null}
        </> : null}
      </td>
      {isMerged ? null : (
        <td>
          <span className="coding-work-tags">
            {item.isDraft ? <Tag value={t('coding.draft')} /> : null}
            {item.hasConflict ? <Tag value={t('coding.conflict')} tone="bad" /> : null}
            {item.changeChecksState ? (
              <Tag
                value={t(`coding.checks.${item.changeChecksState}` as 'coding.checks.passed')}
                tone={item.changeChecksState === 'passed' ? 'good' : item.changeChecksState === 'failed' ? 'bad' : undefined}
              />
            ) : null}
          </span>
        </td>
      )}
      <td>
        {item.sessionName && item.paneId ? (
          <Link to={codingPagePath({ computer: item.computerName, paneId: item.paneId })} state={{ hasSessionOrigin: true }}>{item.sessionName}</Link>
        ) : (
          item.sessionName
        )}
      </td>
      <td className="nowrap muted">{changedAt ? <RelativeTime value={changedAt} /> : null}</td>
    </tr>
  )
}

// WorkTable lists work in columns, a kind under its own heading. Kinds share
// the columns, so states and sessions line up through the whole table.
function WorkTable({ groups, label }: { groups: WorkGroup[]; label: string }) {
  const { t } = useTranslation()
  const [openStates, setOpenStates] = useState<string[]>([])
  const areMerged = groups.every((group) => group.state === 'merged')
  const columnCount = areMerged ? 4 : 5
  return (
    <div className="table-wrap">
      <table className={areMerged ? 'coding-work coding-work-merged' : 'coding-work'} aria-label={label}>
        <thead>
          <tr>
            <th>{t('coding.workNumber')}</th>
            <th>{t('coding.workTitle')}</th>
            {areMerged ? null : <th>{t('coding.state')}</th>}
            <th>{t('coding.workSession')}</th>
            <th>{areMerged ? t('coding.workMergedAt') : t('coding.workUpdatedAt')}</th>
          </tr>
        </thead>
        {groups.map(({ state, label: groupLabel, items }) => {
          const isAllShown = openStates.includes(state) || items.length <= WORK_ITEMS_SHOWN
          return (
            <tbody key={state}>
              {groupLabel ? (
                <tr className="coding-work-group">
                  <th colSpan={columnCount} scope="colgroup">
                    {t(groupLabel)} <span className="muted">{items.length}</span>
                  </th>
                </tr>
              ) : null}
              {(isAllShown ? items : items.slice(0, WORK_ITEMS_SHOWN)).map((item) => (
                <WorkItemRow key={item.itemUrl} item={item} />
              ))}
              {items.length > WORK_ITEMS_SHOWN ? (
                <tr>
                  <td colSpan={columnCount}>
                    <button
                      type="button"
                      className="compact"
                      aria-expanded={isAllShown}
                      onClick={() =>
                        setOpenStates(isAllShown ? openStates.filter((each) => each !== state) : [...openStates, state])
                      }
                    >
                      {isAllShown ? t('coding.showFewer') : t('coding.showAll', { count: items.length })}
                    </button>
                  </td>
                </tr>
              ) : null}
            </tbody>
          )
        })}
      </table>
    </div>
  )
}

function WhatIsLeft({ read }: { read: CodingProjectRead }) {
  const { t } = useTranslation()
  const ready = read.workItems.filter((item) => item.readyCommit && item.teamWorkState !== 'merged')
  const groups: WorkGroup[] = WORK_GROUPS.map((group) => ({
    ...group,
    items: read.workItems.filter((item) => !item.readyCommit && item.teamWorkState === group.state),
  })).filter((group) => group.items.length > 0)
  if (ready.length) groups.unshift({ state: 'ready', label: 'coding.workReady', items: ready })
  if (groups.length === 0 && read.workFailures.length === 0) return null
  return (
    <section className="card coding-card" aria-label={t('coding.whatIsLeft')}>
      <h3>{t('coding.whatIsLeft')}</h3>
      {groups.length > 0 ? <WorkTable groups={groups} label={t('coding.whatIsLeft')} /> : null}
      {read.isWorkTruncated ? <p className="muted">{t('coding.workTruncated')}</p> : null}
      {read.workFailures.map((failure) => (
        <p key={failure} className="warn">
          {failure}
        </p>
      ))}
    </section>
  )
}

function AskTheLead({
  project,
  lead,
  onAsked,
}: {
  project: CodingProject
  lead: TeamSession | undefined
  onAsked: () => void
}) {
  const { t } = useTranslation()
  const toast = useToast()
  const [text, setText] = useState('')
  const [isBusy, setBusy] = useState(false)
  const ask = async (said: string) => {
    setBusy(true)
    try {
      const asked = await runOnTeam<{ herdrSessionState: string }>('AskCodingLead', { project: project.id, text: said })
      toast.done(t(asked.herdrSessionState === 'working' ? 'coding.leadWillRead' : 'coding.leadAsked'))
      setText('')
    } catch (caught) {
      toast.failure(caught, t('coding.askLeadFailed'))
    }
    setBusy(false)
    onAsked()
  }
  if (!lead) {
    return (
      <section id="ask-lead" className="card coding-card" aria-label={t('coding.askTheLead')}>
        <h3>{t('coding.askTheLead')}</h3>
        <p className={project.leadPaneId ? 'warn' : 'muted'}>
          {t(project.leadPaneId ? 'coding.leadMissing' : 'coding.noLeadYet')}
        </p>
      </section>
    )
  }
  const canAsk = lead.herdrSessionState !== 'asking'
  // The time in the middle of the words is a component of its own.
  const lastSaidWords = t('coding.lastSaid', { time: '\n' }).split('\n')
  return (
    <section id="ask-lead" className="card coding-card" aria-label={t('coding.askTheLead')}>
      <div className="coding-card-head">
        <h3>{t('coding.askTheLead')}</h3>
        <span className="muted">
          {[lead.sessionName, lead.computerName, t(`herdr.state.${lead.herdrSessionState}` as 'herdr.state.idle')].join(
            ' · ',
          )}
        </span>
      </div>
      {lead.lastAgentText ? (
        <div className="coding-last-said">
          <span className="muted">
            {lastSaidWords[0]}
            {lead.lastAgentTextAt ? <RelativeTime value={lead.lastAgentTextAt} /> : null}
            {lastSaidWords[1]}
          </span>
          <Markdown text={lead.lastAgentText} />
        </div>
      ) : null}
      {canAsk ? null : <p className="warn">{t('coding.leadAsks')}</p>}
      <div className="coding-chips">
        {project.commonQuestions.map((question) => (
          <button key={question} type="button" disabled={isBusy || !canAsk} onClick={() => void ask(question)}>
            {question}
          </button>
        ))}
      </div>
      <form
        className="coding-ask"
        onSubmit={(event) => {
          event.preventDefault()
          if (text.trim()) void ask(text.trim())
        }}
      >
        <input
          type="text"
          value={text}
          disabled={!canAsk}
          placeholder={t('coding.askElse')}
          aria-label={t('coding.askElse')}
          onChange={(event) => setText(event.target.value)}
        />
        <button type="submit" disabled={isBusy || !canAsk || !text.trim()}>
          {t('herdr.send')}
        </button>
      </form>
    </section>
  )
}

interface LeadMessage {
  id: string
  senderName: string
  messageText: string
  createdAt: string
  toldAt: string | null
  isUrgent: boolean
}

function CodingLeadInbox({ projectId }: { projectId: string }) {
  const { t, plural } = useTranslation()
  const toast = useToast()
  const { data: inbox, error } = useVisiblePolling(
    () => runOnTeam<{ teamProject: { project: { projectName: string } }; leadMessages: LeadMessage[] }>(
      'CodingLeadInbox', { project: projectId },
    ), TEAM_EVERY_MS, projectId,
  )
  useEffect(() => {
    if (error) toast.failure(error, t('coding.readFailed'))
  }, [error, toast, t])
  useBreadcrumbDetail(t('coding.leadMessages'))
  return <div className="coding-team">
    <PageToolbar><Link to={codingProjectPath(projectId)}>{inbox?.teamProject.project.projectName || t('coding.project')}</Link></PageToolbar>
    <section className="card coding-card coding-inbox">
      <h3>{t('coding.leadMessages')}</h3>
      <DataTable
        rows={inbox?.leadMessages ?? []}
        loading={!inbox && !error}
        rowKey={(entry) => entry.id}
        emptyMessage={t(error ? 'coding.readFailed' : 'coding.noLeadMessages')}
        countLabel={(messageCount) => plural(messageCount, { one: 'coding.messageOne', other: 'coding.messageOther' })}
        columns={[
          { key: 'senderName', header: t('coding.fromSession'), width: '22%', wrap: true,
            render: (entry) => <><strong>{entry.senderName}</strong><span className="coding-sub muted"><RelativeTime value={entry.createdAt} /></span></> },
          { key: 'messageText', header: t('coding.messageText'), wrap: true,
            render: (entry) => <span className="coding-next-text">{entry.messageText}</span> },
          { key: 'toldAt', header: t('coding.delivery'), width: '14%', wrap: true, render: (entry) => <span className="coding-work-tags">
            <Tag tone={entry.toldAt ? undefined : 'warn'} value={t(entry.toldAt ? 'coding.told' : 'coding.waiting')} />
            {entry.isUrgent ? <Tag tone="warn" value={t('coding.urgent')} /> : null}
          </span> },
        ]}
      />
    </section>
  </div>
}

export function CodingProjectPage() {
  const [parameters] = useAddressParameters()
  const { projectId = '' } = useParams()
  return parameters.has('inbox') ? <CodingLeadInbox projectId={projectId} /> : <CodingProjectOverview projectId={projectId} />
}

function CodingProjectOverview({ projectId }: { projectId: string }) {
  const { t, plural } = useTranslation()
  const toast = useToast()
  const navigate = useNavigate()
  const headingActionSlot = useHeadingActionSlot()
  const [assignStart, setAssignStart] = useState<AssignStart | null>(null)
  const [isOpening, setOpening] = useState(false)
  const [isStartingFresh, setStartingFresh] = useState(false)
  const [isEditing, setEditing] = useState(false)
  const [arePromptsShown, setPromptsShown] = useState(false)
  // The moment the person last looked before this visit. The first read says
  // it, the later ones ask for the same, so what is new stays on the page
  // while they read it.
  const since = useRef<{ projectId: string; sinceAt: string } | null>(null)
  const {
    data: read,
    error,
    reload,
  } = useVisiblePolling(
    async () => {
      const isKnown = since.current?.projectId === projectId
      const keptSinceAt = isKnown ? since.current?.sinceAt : rememberedCodingProject(projectId)?.sinceAt ?? null
      const [projectRead, team] = await Promise.all([
        runOnTeam<CodingProjectRead>('GetCodingProject', {
          project: projectId,
          since: keptSinceAt,
          isKeptWorkEnough: true,
        }),
        runOnTeam<CodingTeam>('GetCodingTeam'),
      ])
      if (!isKnown) {
        const shouldMarkLooked = !isCodingProjectVisitActive(projectId)
        since.current = { projectId, sinceAt: keptSinceAt || projectRead.sinceAt }
        if (shouldMarkLooked) {
          // Not being able to note it is nothing to tell the person of.
          void runOnTeam('MarkCodingProjectLooked', { project: projectId }).catch(() => undefined)
        }
      }
      rememberCodingProject(projectId, projectRead, team, true, since.current?.sinceAt)
      return { projectRead, team }
    },
    TEAM_EVERY_MS,
    projectId,
  )
  useEffect(() => {
    if (error) toast.failure(error, t('coding.readFailed'))
  }, [error, toast, t])
  const shownRead = read ?? rememberedCodingProject(projectId)
  const projectName = shownRead?.projectRead.teamProject.project.projectName
    || rememberedCodingTeam()?.projects.find((project) => project.project.id === projectId)?.project.projectName
    || ''
  useBreadcrumbDetail(projectName)
  if (shownRead === null) {
    return error ? (
      <SettingsEmpty>{t('coding.projectGone')}</SettingsEmpty>
    ) : (
      <div className="coding-team">
        <div className="coding-project-placeholder" role="status" aria-label={t('common.loading')}>
          <section className="card coding-card coding-outline" aria-hidden="true"><span /><span /><span /><span /></section>
          <CodingLoading />
        </div>
      </div>
    )
  }

  const { projectRead, team } = shownRead
  const { teamProject } = projectRead
  const { project, sessions } = teamProject
  const lead = sessions.find((session) => session.isLead)
  const { countsText, attentionText } = projectCountsText(sessions, { t, plural })
  const merged = projectRead.workItems.filter((item) => item.teamWorkState === 'merged')
  const newsTexts = [
    projectRead.metGoalSessionNames.length > 0
      ? t('coding.goalsMet', { sessions: projectRead.metGoalSessionNames.join(', ') })
      : '',
  ].filter(Boolean)
  const actions = (
    <>
      <button type="button" onClick={() => setOpening(true)}>
        {t('herdr.open')}
      </button>
      <MenuButton label={t('coding.projectActions')} icon={<MoreIcon />} className="icon-button"
        render={(close) => <>
          <button type="button" role="menuitem" onClick={() => { close(); setAssignStart({}) }}>{t('coding.assignWork')}</button>
          {lead ? <button type="button" role="menuitem"
            onClick={() => { close(); setStartingFresh(true) }}>{t('coding.freshStart')}</button> : null}
          <button type="button" role="menuitem" onClick={() => { close(); setEditing(true) }}>{t('coding.settings')}</button>
          {projectRead.answeredPromptCount > 0 ? <button type="button" role="menuitem" onClick={() => { close(); setPromptsShown(true) }}>{t('coding.permissionPrompts')}</button> : null}
        </>} />
    </>
  )
  const screenQuestions = sessions.filter((session) => session.question)

  return (
    <div className="coding-team">
      {headingActionSlot ? (
        <PageHeadingActions>{actions}</PageHeadingActions>
      ) : (
        <PageToolbar end={actions}>{null}</PageToolbar>
      )}
      <section className="card coding-card coding-project-detail">
        <ProjectProgress progressFraction={teamProject.progressFraction} progressChange={teamProject.progressChange}
          changeSinceAt={teamProject.changeSinceAt} isLarge />
        {project.headlineText ? <p className="coding-project-headline">{project.headlineText}</p>
          : lead?.lastAgentText
            ? <div className="coding-project-headline coding-project-fallback"><Markdown text={
                lead.lastAgentOpeningText
                || lead.lastAgentText.split(/\n\s*\n/)[0] || ''
              } /></div>
            : null}
        <ProjectSteps steps={project.projectSteps} />
        <ProjectPicture pictureUrl={teamProject.pictureUrl} />
        {project.nextText ? <p>{t('coding.nextText', { text: project.nextText })}</p> : null}
        <ProjectActivityGraph activity={projectRead.activity} />
        <Link className="coding-status-overview-open" to="?inbox">
          {t('coding.leadMessages')}
          <span>{t('coding.leadWaiting', { count: projectRead.leadWaitingCount })} <span aria-hidden="true">›</span></span>
        </Link>
      </section>
      {screenQuestions.length > 0 || teamProject.shownQuestions.length > 0 || teamProject.laterQuestionCount > 0 ? (
        <section className="card coding-card" aria-label={t('coding.waitingOnYou')}>
          <h3>{t('coding.waitingOnYou')}</h3>
          {screenQuestions.map((session) => (
            <ScreenQuestion key={sessionKeyOf(session)} session={session} onDone={reload} />
          ))}
          {teamProject.shownQuestions.map((teamQuestion) => (
            <TeamQuestionRow
              key={teamQuestion.question.id}
              teamQuestion={teamQuestion}
              isProjectNamed={false}
              onDone={reload}
            />
          ))}
          {teamProject.laterQuestionCount > 0 ? (
            <p className="muted coding-card-foot">
              {plural(teamProject.laterQuestionCount, { one: 'coding.laterOne', other: 'coding.laterOther' })}
            </p>
          ) : null}
        </section>
      ) : null}

      <CodingSuggestions projectId={project.id} suggestions={projectRead.suggestions} onDone={reload} />
      <section className="card coding-card" aria-label={t('coding.sessions')}>
        <h3>{t('coding.sessions')}</h3>
        <SessionsTable sessions={sessions} assignments={team.assignments} observedAt={team.observedAt} onChanged={reload}
          onAssign={(session, isHandoff) => setAssignStart(isHandoff
            ? { isHandoff: true, sourceKey: sessionKeyOf(session) }
            : { targetKey: sessionKeyOf(session) })} />
      </section>
      <AskTheLead project={project} lead={lead} onAsked={reload} />
      <section className="card coding-card" aria-label={t('coding.sinceYouLooked')}>
        <div className="coding-card-head">
          <h3>{t('coding.sinceYouLooked')}</h3>
          <span className="muted"><RelativeTime value={projectRead.sinceAt} /></span>
        </div>
        <p>
          {[
            countsText,
            plural(merged.length, { one: 'coding.mergedOne', other: 'coding.mergedOther' }),
            ...newsTexts,
          ].join(' · ')}
          {attentionText ? <span className="warn">{` · ${attentionText}`}</span> : null}
        </p>
        {merged.length > 0 ? (
          <WorkTable groups={[{ state: 'merged', items: merged }]} label={t('coding.sinceYouLooked')} />
        ) : null}
        <FactRows factRows={project.factRows} />
        {projectRead.answeredPromptCount > 0 ? (
          <div className="coding-notice">
            <span className="muted">
              {plural(projectRead.answeredPromptCount, {
                one: 'coding.promptsAnsweredOne',
                other: 'coding.promptsAnsweredOther',
              })}
            </span>
          </div>
        ) : null}
      </section>
      <WhatIsLeft read={projectRead} />

      {isOpening ? (
        <HerdrOpenDialog
          computerNames={team.computers.map((computer) => computer.computerName)}
          project={{ projectId: project.id, folders: teamProject.projectFolders }}
          onOpened={(session) => navigate(codingPagePath(session), { state: { hasSessionOrigin: true } })}
          onClose={() => setOpening(false)}
        />
      ) : null}
      {assignStart ? (
        <AssignWorkDialog
          team={team}
          start={assignStart}
          onDone={() => {
            setAssignStart(null)
            reload()
          }}
          onClose={() => setAssignStart(null)}
        />
      ) : null}
      {isStartingFresh && lead ? <FreshStartDialog projectId={project.id} notice={projectRead.freshStartNotice}
        codingAgentKind={lead.codingAgentKind}
        onDone={() => { setStartingFresh(false); reload() }} onClose={() => setStartingFresh(false)} /> : null}
      {isEditing ? (
        <CodingProjectDialog
          accountSettings={projectRead}
          team={team}
          project={project}
          onDone={() => {
            setEditing(false)
            reload()
          }}
          onDeleted={() => navigate('/coding')}
          onClose={() => setEditing(false)}
        />
      ) : null}
      {arePromptsShown ? <CodingPromptsDialog project={project} onClose={() => setPromptsShown(false)} /> : null}
    </div>
  )
}
