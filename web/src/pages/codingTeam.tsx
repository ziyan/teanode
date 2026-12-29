import { useEffect, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'

import { useAddressParameters } from '../hooks/useAddressParameters'
import { PageHeadingActions, useHeadingActionSlot } from '../components/breadcrumb'
import {
  AccountsCard,
  allSessionsOf,
  codingProjectPath,
  CodingLoading,
  CodingViews,
  ComputersCard,
  FactRows,
  projectCountsText,
  runOnTeam,
  ScreenQuestion,
  sessionKeyOf,
  SessionsTable,
  TEAM_EVERY_MS,
  TeamQuestionRow,
  type CodingProject,
  type CodingTeam,
  type SuggestedProject,
} from '../components/codingTeam'
import {
  AssignWorkDialog,
  CodingProjectDialog,
  CodingProjectsDialog,
  OneByOneDialog,
  type AssignStart,
} from '../components/codingTeamDialogs'
import { announceHerdrAsking } from '../components/herdrPresence'
import { codingPagePath, HerdrOpenDialog } from '../components/herdrSessions'
import { ChevronDownIcon, ChevronRightIcon, PlusIcon } from '../components/icons'
import { PageToolbar } from '../components/pageToolbar'
import { SegmentedControl } from '../components/segmentedControl'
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
  const [isOpening, setOpening] = useState(false)
  const [areProjectsShown, setProjectsShown] = useState(false)
  const [isOneByOne, setOneByOne] = useState(false)
  // The project whose settings are open; 'new' for one being made.
  const [edited, setEdited] = useState<CodingProject | 'new' | null>(null)
  const [suggested, setSuggested] = useState<SuggestedProject | undefined>()
  const chosenProjectId = parameters.get('questions') ?? ''

  useEffect(() => {
    if (error) toast.failure(error, t('coding.readFailed'))
  }, [error, toast, t])

  const screenQuestions = team ? allSessionsOf(team).filter((session) => session.question) : []
  const shownCount = team ? team.projects.reduce((total, project) => total + project.shownQuestions.length, 0) : 0
  const waitingCount = team ? screenQuestions.length + shownCount : null
  useEffect(() => {
    if (waitingCount !== null) announceHerdrAsking(waitingCount)
  }, [waitingCount])

  if (team === null) {
    return (
      <div className="coding-team">
        <PageToolbar>
          <CodingViews selectedView="team" />
        </PageToolbar>
        {error ? <SettingsEmpty>{t('coding.readFailed')}</SettingsEmpty> : <CodingLoading hasOverview />}
      </div>
    )
  }

  const setParameter = (name: string, value: string) =>
    setParameters((previous) => {
      const changed = new URLSearchParams(previous)
      if (value) changed.set(name, value)
      else changed.delete(name)
      return changed
    })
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

  const computerNames = team.computers.map((computer) => computer.computerName)
  const chosenProject = team.projects.find((each) => each.project.id === chosenProjectId)
  const questionProjects = chosenProject ? [chosenProject] : team.projects
  const shownQuestions = questionProjects.flatMap((project) => project.shownQuestions)
  const shownScreenQuestions = chosenProject
    ? chosenProject.sessions.filter((session) => session.question)
    : screenQuestions
  const laterCount = questionProjects.reduce((total, project) => total + project.laterQuestionCount, 0)
  const actions = (
    <>
      <button type="button" onClick={() => setAssignStart({})} disabled={allSessionsOf(team).length === 0}>
        {t('coding.assignWork')}
      </button>
      <button type="button" className="with-icon" onClick={() => setOpening(true)}>
        <PlusIcon size={16} />
        {t('herdr.open')}
      </button>
    </>
  )
  const closeEdited = () => {
    setEdited(null)
    setSuggested(undefined)
  }
  const otherCounts = projectCountsText(team.otherSessions, { t, plural })

  return (
    <div className="coding-team">
      {computerNames.length > 0 && headingActionSlot ? <PageHeadingActions>{actions}</PageHeadingActions> : null}
      <PageToolbar
        end={
          <>
            {computerNames.length > 0 && !headingActionSlot ? actions : null}
            <button
              type="button"
              onClick={() => (team.projects.length > 0 ? setProjectsShown(true) : setEdited('new'))}
            >
              {t(team.projects.length > 0 ? 'coding.editProjects' : 'coding.newProject')}
            </button>
          </>
        }
      >
        <CodingViews selectedView="team" />
      </PageToolbar>
      {computerNames.length === 0 ? <SettingsEmpty>{t('herdr.noComputer')}</SettingsEmpty> : null}

      {waitingCount || laterCount > 0 ? (
        <section className="card coding-card" aria-label={t('coding.waitingOnYou')}>
          <div className="coding-card-head">
            <h3>{t('coding.waitingOnYou')}</h3>
            {shownCount > 1 ? (
              <button type="button" onClick={() => setOneByOne(true)}>
                {t('coding.oneByOne')}
              </button>
            ) : null}
          </div>
          {team.projects.length > 1 ? (
            <div className="coding-question-projects">
              <SegmentedControl
                size="compact"
                label={t('coding.waitingOnYou')}
                selectedKey={chosenProject?.project.id ?? 'all'}
                onSelect={(key) => setParameter('questions', key === 'all' ? '' : key)}
                options={[
                  { key: 'all', label: t('coding.allCount', { count: waitingCount ?? 0 }) },
                  ...team.projects
                    .filter(
                      (project) =>
                        project.shownQuestions.length > 0 ||
                        project.laterQuestionCount > 0 ||
                        project.sessions.some((session) => session.question) ||
                        project === chosenProject,
                    )
                    .map((project) => ({
                      key: project.project.id,
                      label: `${project.project.projectName} ${
                        project.shownQuestions.length + project.sessions.filter((session) => session.question).length
                      }`,
                    })),
                ]}
              />
            </div>
          ) : null}
          {shownScreenQuestions.map((session) => (
            <ScreenQuestion key={sessionKeyOf(session)} session={session} onDone={reload} />
          ))}
          {shownQuestions.map((teamQuestion) => (
            <TeamQuestionRow
              key={teamQuestion.question.id}
              teamQuestion={teamQuestion}
              isProjectNamed={!chosenProject && team.projects.length > 1}
              onDone={reload}
            />
          ))}
          {laterCount > 0 ? (
            <p className="muted coding-card-foot">
              {plural(laterCount, { one: 'coding.laterOne', other: 'coding.laterOther' })}
            </p>
          ) : null}
        </section>
      ) : null}

      {computerNames.length > 0 ? (
        <div className="coding-overview">
          <AccountsCard
            accounts={team.accounts}
            onHandOff={(account) => setAssignStart({ isHandoff: true, account })}
          />
          <ComputersCard computers={team.computers} />
        </div>
      ) : null}

      {team.projects.length === 0 && computerNames.length > 0 ? (
        <SettingsEmpty>{t('coding.noProjects')}</SettingsEmpty>
      ) : null}
      {team.projects.map((teamProject) => {
        const { project } = teamProject
        const isOpen = openIds.includes(project.id)
        const { countsText, attentionText } = projectCountsText(teamProject.sessions, { t, plural })
        return (
          <section key={project.id} className="card coding-card" aria-label={project.projectName}>
            <div className="coding-card-head">
              <IconButton
                label={t(isOpen ? 'coding.hide' : 'coding.show')}
                icon={isOpen ? <ChevronDownIcon size={18} /> : <ChevronRightIcon size={18} />}
                aria-expanded={isOpen}
                onClick={() => toggle(project.id)}
              />
              <h3>
                <Link to={codingProjectPath(project.id)}>{project.projectName}</Link>
              </h3>
              <span className="muted">{countsText}</span>
              {attentionText ? <span className="warn">{attentionText}</span> : null}
              {teamProject.isLeadMissing ? <span className="warn">{t('coding.leadMissing')}</span> : null}
            </div>
            {isOpen ? (
              <>
                <FactRows factRows={project.factRows} />
                <SessionsTable sessions={teamProject.sessions} observedAt={team.observedAt} onChanged={reload} />
              </>
            ) : null}
          </section>
        )
      })}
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
            <SessionsTable sessions={team.otherSessions} observedAt={team.observedAt} onChanged={reload} />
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
      {isOpening ? (
        <HerdrOpenDialog
          computerNames={computerNames}
          onOpened={(session) => navigate(codingPagePath(session))}
          onClose={() => setOpening(false)}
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
