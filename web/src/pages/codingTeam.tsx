import { useEffect, useState, type ReactNode } from 'react'
import { Link, useNavigate } from 'react-router-dom'

import { useAddressParameters } from '../hooks/useAddressParameters'
import { PageHeadingActions, useHeadingActionSlot } from '../components/breadcrumb'
import {
  AccountsCard,
  accountNameOf,
  shortMomentText,
  type TeamAccount,
  LONG_WINDOW_MINUTES,
  visibleAccounts,
  allSessionsOf,
  CodingLoading,
  ComputersCard,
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
  type SuggestedProject,
  type TeamProject,
} from '../components/codingTeam'
import { ForecastSummary, UsageGraph } from '../components/codingForecast'
import { CodingAccountsOverview, CodingComputersOverview, CodingProjectCard, CountPhrase } from '../components/codingStatus'
import { codingProjectVisitSinceAt, isCodingProjectFresh, rememberCodingProject, rememberCodingTeam } from '../components/codingProjectCache'
import {
  AssignWorkDialog,
  CodingProjectDialog,
  CodingProjectsDialog,
  OneByOneDialog,
  type AssignStart,
} from '../components/codingTeamDialogs'
import { announceHerdrAsking } from '../components/herdrPresence'
import { codingPagePath, HerdrOpenDialog } from '../components/herdrSessions'
import { ChevronDownIcon, ChevronRightIcon, MoreIcon, PlusIcon } from '../components/icons'
import { MenuButton } from '../components/menuButton'
import { PageToolbar } from '../components/pageToolbar'
import { IconButton } from '../components/iconButton'
import { SettingsEmpty } from '../components/settingsList'
import { useToast } from '../components/toast'
import { useVisiblePolling } from '../components/visiblePolling'
import { useTranslation } from '../i18n/i18n'

// The Coding page: every coding session as one team. The accounts they run on
// and the computers, what waits on the person, and each project with who does
// what in it. The sessions one by one, to read and type into, are its other
// view (/coding/sessions).

// The projects opened in the page are in the address, so a reload and Back
// find them open; without any, the first project is.
const OPEN_PARAMETER = 'open'
const OTHER_SESSIONS = 'other'

export function CodingTeamPage() {
  const { t, plural } = useTranslation()
  const toast = useToast()
  const navigate = useNavigate()
  const [parameters, setParameters] = useAddressParameters()
  const headingActionSlot = useHeadingActionSlot()
  const {
    data: team,
    error,
    reload,
  } = useVisiblePolling(() => runOnTeam<CodingTeam>('GetCodingTeam'), TEAM_EVERY_MS, 'team')
  const [assignStart, setAssignStart] = useState<AssignStart | null>(null)
  const [openingProject, setOpeningProject] = useState<TeamProject | 'any' | null>(null)
  const [areProjectsShown, setProjectsShown] = useState(false)
  const [isOneByOne, setOneByOne] = useState(false)
  // The project whose settings are open; 'new' for one being made.
  const [edited, setEdited] = useState<CodingProject | 'new' | null>(null)
  const [suggested, setSuggested] = useState<SuggestedProject | undefined>()

  useEffect(() => {
    if (error) toast.failure(error, t('coding.readFailed'))
  }, [error, toast, t])

  const waitingCount = team ? team.waitingQuestionCount : null
  useEffect(() => {
    if (waitingCount !== null) announceHerdrAsking(waitingCount)
  }, [waitingCount])

  useEffect(() => {
    if (!team) return
    rememberCodingTeam(team)
    let isStopped = false
    let isRunning = false
    const readAhead = async () => {
      if (isRunning || document.visibilityState !== 'visible') return
      isRunning = true
      try {
        for (const project of team.projects) {
          if (isStopped || document.visibilityState !== 'visible') break
          const projectId = project.project.id
          if (isCodingProjectFresh(projectId)) continue
          try {
            const projectRead = await runOnTeam<CodingProjectRead>('GetCodingProject', {
              project: projectId, since: codingProjectVisitSinceAt(projectId), isKeptWorkEnough: true,
            })
            if (!isStopped && document.visibilityState === 'visible') rememberCodingProject(projectId, projectRead, team)
          } catch {
            // The page itself will show a read error if this project is opened.
          }
        }
      } finally {
        isRunning = false
      }
    }
    void readAhead()
    const onVisible = () => void readAhead()
    document.addEventListener('visibilitychange', onVisible)
    return () => {
      isStopped = true
      document.removeEventListener('visibilitychange', onVisible)
    }
  }, [team])

  if (team === null) {
    return (
      <div className="coding-team">
        <PageToolbar>
          {null}
        </PageToolbar>
        {error ? <SettingsEmpty>{t('coding.readFailed')}</SettingsEmpty> : <CodingLoading hasOverview />}
      </div>
    )
  }

  const openWritten = parameters.get(OPEN_PARAMETER)
  const openIds =
    openWritten !== null
      ? openWritten.split(',').filter(Boolean)
      : [team.projects.length > 0 ? team.projects[0].project.id : OTHER_SESSIONS]
  const toggle = (id: string) =>
    setParameters((previous) => {
      const changed = new URLSearchParams(previous)
      // Written even when empty, which is every project folded.
      changed.set(
        OPEN_PARAMETER,
        (openIds.includes(id) ? openIds.filter((each) => each !== id) : [...openIds, id]).join(','),
      )
      return changed
    })

  const accounts = visibleAccounts(team.accounts)
  const computerNames = team.computers.map((computer) => computer.computerName)
  const actions = (
    <>
      <button type="button" className="with-icon" onClick={() => setOpeningProject('any')}>
        <PlusIcon size={16} />
        {t('herdr.open')}
      </button>
      <MenuButton label={t('coding.pageActions')} icon={<MoreIcon />} className="icon-button"
        render={(close) => <>
          {allSessionsOf(team).length > 0 ? <button type="button" role="menuitem" onClick={() => { close(); setAssignStart({}) }}>{t('coding.assignWork')}</button> : null}
          <button type="button" role="menuitem" onClick={() => { close(); setEdited('new') }}>{t('coding.newProject')}</button>
          {team.projects.length > 0 ? <button type="button" role="menuitem" onClick={() => { close(); setProjectsShown(true) }}>{t('coding.editProjects')}</button> : null}
        </>} />
    </>
  )
  const closeEdited = () => {
    setEdited(null)
    setSuggested(undefined)
  }
  const otherCounts = projectCountsText(team.otherSessions, { t, plural })
  const otherQuestions = allSessionsOf(team).filter((session) => session.question)
  const remainingQuestions = team.projects.flatMap((project) => project.shownQuestions.slice(1))
  const workingCount = allSessionsOf(team).filter((session) => session.herdrSessionState === 'working').length
  const pausedCount = team.projects.filter((project) => project.isPaused).length

  return (
    <div className="coding-team">
      {computerNames.length > 0 && headingActionSlot ? <PageHeadingActions>{actions}</PageHeadingActions> : null}
      <PageToolbar
        end={computerNames.length > 0 && !headingActionSlot ? actions : null}
      >
        {null}
      </PageToolbar>
      {computerNames.length === 0 ? <SettingsEmpty>{t('herdr.noComputer')}</SettingsEmpty> : null}

      {computerNames.length > 0 ? <div className="coding-status-overviews">
        {accounts.length > 0 ? <CodingAccountsOverview accounts={accounts} /> : null}
        <CodingComputersOverview computers={team.computers} />
      </div> : null}
      <p className="coding-status-summary">
        {workingCount ? <CountPhrase count={workingCount} words={t('coding.workingSummary', { count: workingCount })} /> : null}
        {team.waitingQuestionCount ? <CountPhrase count={team.waitingQuestionCount}
          words={t(team.waitingQuestionCount === 1 ? 'coding.questionSummary' : 'coding.questionsSummary', { count: team.waitingQuestionCount })} /> : null}
        {pausedCount ? <CountPhrase count={pausedCount} words={t('coding.pausedSummary', { count: pausedCount })} /> : null}
      </p>

      {team.projects.length === 0 && computerNames.length > 0 ? (
        <SettingsEmpty>{t('coding.noProjects')}</SettingsEmpty>
      ) : null}
      <div>
        {team.projects.map((teamProject) => (
          <CodingProjectCard key={teamProject.project.id} teamProject={teamProject} onChanged={reload}
            onOpen={() => setOpeningProject(teamProject)} onAssign={() => setAssignStart({})}
            onSettings={() => setEdited(teamProject.project)} />
        ))}
      </div>
      {otherQuestions.length > 0 || remainingQuestions.length > 0 ? <section className="card coding-card">
        <div className="coding-card-head">
          <h3>{t('coding.waitingOnYou')}</h3>
          <button type="button" onClick={() => setOneByOne(true)}>{t('coding.oneByOne')}</button>
        </div>
        {otherQuestions.map((session) => <ScreenQuestion key={sessionKeyOf(session)} session={session} onDone={reload} />)}
        {remainingQuestions.map((question) => <TeamQuestionRow key={question.question.id} teamQuestion={question}
          isProjectNamed onDone={reload} />)}
      </section> : null}
      <div className="coding-all-sessions">
        <Link className="button" to="/coding/sessions">
          {t('coding.viewSessions')} · {t(allSessionsOf(team).length === 1 ? 'coding.sessionSummaryOne' : 'coding.sessionsSummary', { count: allSessionsOf(team).length, working: allSessionsOf(team).filter((session) => session.herdrSessionState === 'working').length })}
        </Link>
      </div>
      {team.otherSessions.length > 0 ? (
        <section className="card coding-card" aria-label={t('coding.everythingElse')}>
          <div className="coding-card-head">
            <IconButton
              label={t(openIds.includes(OTHER_SESSIONS) ? 'coding.hide' : 'coding.show')}
              icon={openIds.includes(OTHER_SESSIONS) ? <ChevronDownIcon size={18} /> : <ChevronRightIcon size={18} />}
              aria-expanded={openIds.includes(OTHER_SESSIONS)}
              onClick={() => toggle(OTHER_SESSIONS)}
            />
            <h3>{t(team.projects.length > 0 ? 'coding.everythingElse' : 'coding.sessions')}</h3>
            <span className="muted">{otherCounts.countsText}</span>
            {otherCounts.attentionText ? <span className="warn">{otherCounts.attentionText}</span> : null}
          </div>
          {team.suggestedProjects.map((each) => (
            <div key={each.repositoryMatch} className="coding-notice">
              <span>
                {t('coding.suggestedProject', { count: each.sessionCount, repository: each.repositoryMatch })}
              </span>
              <button
                type="button"
                onClick={() => {
                  setSuggested(each)
                  setEdited('new')
                }}
              >
                {t('coding.makeProject', { project: each.projectName })}
              </button>
            </div>
          ))}
          {openIds.includes(OTHER_SESSIONS) ? (
            <SessionsTable sessions={team.otherSessions} assignments={team.assignments} observedAt={team.observedAt} onChanged={reload}
              onAssign={(session, isHandoff) => setAssignStart(isHandoff
                ? { isHandoff: true, sourceKey: sessionKeyOf(session) }
                : { targetKey: sessionKeyOf(session) })} />
          ) : null}
        </section>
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
      {openingProject ? (
        <HerdrOpenDialog
          computerNames={computerNames}
          project={openingProject === 'any' ? undefined : {
            projectId: openingProject.project.id, folders: openingProject.projectFolders,
          }}
          onOpened={(session) => navigate(codingPagePath(session), { state: { hasSessionOrigin: true } })}
          onClose={() => setOpeningProject(null)}
        />
      ) : null}
      {areProjectsShown ? (
        <CodingProjectsDialog
          team={team}
          onChanged={reload}
          onNew={() => {
            setProjectsShown(false)
            setEdited('new')
          }}
          onSettings={(project) => {
            setProjectsShown(false)
            setEdited(project)
          }}
          onClose={() => setProjectsShown(false)}
        />
      ) : null}
      {isOneByOne ? <OneByOneDialog team={team} onChanged={reload} onClose={() => setOneByOne(false)} /> : null}
      {edited ? (
        <CodingProjectDialog
          team={team}
          project={edited === 'new' ? null : edited}
          suggested={suggested}
          onDone={() => {
            closeEdited()
            reload()
          }}
          onDeleted={() => {
            closeEdited()
            reload()
          }}
          onClose={closeEdited}
        />
      ) : null}
    </div>
  )
}

function CodingAccountPage({ accountKey }: { accountKey: string }) {
  const { t, language } = useTranslation()
  const toast = useToast()
  const { data: account, error } = useVisiblePolling(
    () => runOnTeam<TeamAccount>('GetCodingAccount', { accountKey }), 60_000, accountKey,
  )
  useEffect(() => {
    if (error) toast.failure(error, t('coding.readFailed'))
  }, [error, toast, t])
  return <div className="coding-team">
    <PageToolbar><Link to="/coding/accounts">{t('coding.allAccounts')}</Link></PageToolbar>
    {account ? <>
      <h2>{accountNameOf(account)} <small className="muted">{account.accountEmail || account.computerNames.join(', ')}</small></h2>
      {account.usageWindows.length === 0 ? <SettingsEmpty>{account.usedUpUntil
        ? t('coding.stoppedUntil', { time: shortMomentText(account.usedUpUntil, language) })
        : account.isUsedUp ? t('coding.percentLeft', { percent: 0 }) : t('coding.noReading')}</SettingsEmpty> : null}
      {account.usageWindows.map((usage) => (
        <section key={usage.windowMinutes} className="card coding-card">
          <h3>{t(usage.windowMinutes >= LONG_WINDOW_MINUTES ? 'coding.week' : 'coding.hours')}</h3>
          {usage.forecast && !usage.hasReset ? <>
            <ForecastSummary usage={usage} />
            <UsageGraph usage={usage} />
          </> : <span className="muted">{usage.hasReset ? t('coding.usageReset')
            : t('coding.percentLeft', { percent: Math.round(100 - usage.usedPercent) })}</span>}
        </section>
      ))}
    </> : error ? <SettingsEmpty>{t('coding.readFailed')}</SettingsEmpty> : <CodingLoading />}
  </div>
}

export function CodingAccountsPage() {
  const [parameters] = useAddressParameters()
  const accountKey = parameters.get('account')
  const [assignStart, setAssignStart] = useState<AssignStart | null>(null)
  if (accountKey) return <CodingAccountPage accountKey={accountKey} />
  return <CodingDetailPage assignStart={assignStart} onAssignClose={() => setAssignStart(null)}>
    {(team) => <AccountsCard accounts={visibleAccounts(team.accounts)} onHandOff={(account) => setAssignStart({ isHandoff: true, account })} />}
  </CodingDetailPage>
}

export function CodingComputersPage() {
  return <CodingDetailPage>{(team) => <ComputersCard computers={team.computers} />}</CodingDetailPage>
}

function CodingDetailPage({ children, assignStart, onAssignClose }: {
  children: (team: CodingTeam) => ReactNode
  assignStart?: AssignStart | null
  onAssignClose?: () => void
}) {
  const { t } = useTranslation()
  const { data: team, error, reload } = useVisiblePolling(() => runOnTeam<CodingTeam>('GetCodingTeam'), TEAM_EVERY_MS, 'coding-detail')
  return <div className="coding-team">
    <PageToolbar><Link to="/coding">{t('coding.viewTeam')}</Link></PageToolbar>
    {team ? <div className="coding-overview">{children(team)}</div> : error ? <SettingsEmpty>{t('coding.readFailed')}</SettingsEmpty> : <CodingLoading hasOverview />}
    {team && assignStart ? <AssignWorkDialog team={team} start={assignStart}
      onDone={() => { onAssignClose?.(); reload() }} onClose={() => onAssignClose?.()} /> : null}
  </div>
}
