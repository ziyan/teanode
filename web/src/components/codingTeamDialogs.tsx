import { useState } from 'react'

import { useTranslation, type Key } from '../i18n/i18n'
import {
  accountNameOf,
  allSessionsOf,
  runOnTeam,
  sessionKeyOf,
  TeamQuestionRow,
  type CodingAccountSettings,
  type CodingProject,
  type CodingPrompt,
  type CodingTeam,
  type TeamAccount,
  type TeamProject,
  type TeamSession,
  type SuggestedProject,
} from './codingTeam'
import { Loading } from './common'
import { RelativeTime } from './relativeTime'
import { ConfirmDialog, FormDialog } from './dialog'
import { codingAgentName } from './herdrSessions'
import { IconButton } from './iconButton'
import { ArrowDownIcon, ArrowUpIcon, SettingsIcon } from './icons'
import { Pager } from './pager'
import { SegmentedControl } from './segmentedControl'
import { SettingsEmpty } from './settingsList'
import { useToast } from './toast'
import { useQuery } from './useQuery'

// The dialogs of the Coding page: giving work to a session or handing it from
// one to another, a project's settings, the order of the projects, and the
// command prompts that were answered with yes.

function messageOf(caught: unknown): string {
  return caught instanceof Error ? caught.message : String(caught)
}

function SessionSelect({
  label,
  sessions,
  value,
  onChange,
  noneLabel,
}: {
  label: string
  sessions: TeamSession[]
  value: string
  onChange: (sessionKey: string) => void
  noneLabel: string
}) {
  const { t } = useTranslation()
  const computerNames = [...new Set(sessions.map((session) => session.computerName))].sort()
  return (
    <label>
      <span>{label}</span>
      <select value={value} onChange={(event) => onChange(event.target.value)}>
        <option value="">{noneLabel}</option>
        {computerNames.map((computerName) => (
          <optgroup key={computerName} label={computerName}>
            {sessions
              .filter((session) => session.computerName === computerName)
              .map((session) => (
                <option key={sessionKeyOf(session)} value={sessionKeyOf(session)}>
                  {[
                    session.sessionName,
                    codingAgentName(session.codingAgentKind),
                    t(`herdr.state.${session.herdrSessionState}` as 'herdr.state.idle'),
                  ].join(' · ')}
                </option>
              ))}
          </optgroup>
        ))}
      </select>
    </label>
  )
}

export interface AssignStart {
  isHandoff?: boolean
  targetKey?: string
  sourceKey?: string
  // Only the sessions of this account are offered to hand off from.
  account?: TeamAccount
}

export function AssignWorkDialog({
  team,
  start,
  onDone,
  onClose,
}: {
  team: CodingTeam
  start: AssignStart
  onDone: () => void
  onClose: () => void
}) {
  const { t } = useTranslation()
  const toast = useToast()
  const [isHandoff, setHandoff] = useState(start.isHandoff ?? false)
  const [targetKey, setTargetKey] = useState(start.targetKey ?? '')
  const [sourceKey, setSourceKey] = useState(start.sourceKey ?? '')
  const [taskName, setTaskName] = useState('')
  const [goalText, setGoalText] = useState('')
  const [instructionText, setInstructionText] = useState('')
  const [shouldReplaceGoal, setShouldReplaceGoal] = useState(false)
  const [workStart, setWorkStart] = useState<'fresh' | 'continue' | null>(null)
  const [isBusy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const sessions = allSessionsOf(team)
  const sources = start.account
    ? sessions.filter((session) => session.accountKey === start.account?.accountKey)
    : sessions
  const target = sessions.find((session) => sessionKeyOf(session) === targetKey)
  const source = sessions.find((session) => sessionKeyOf(session) === sourceKey)
  const hasGoal = target !== undefined && target.codingGoalState === 'active' && target.goalText !== ''
  const isGoalGiven = isHandoff || goalText.trim() !== ''
  // A lead always keeps what it knows of its project.
  const isStartAsked =
    target !== undefined &&
    !target.isLead &&
    target.lastAgentText !== '' &&
    (isGoalGiven || instructionText.trim() !== '')
  const isStartComplete =
    !isStartAsked ||
    workStart === 'continue' ||
    (workStart === 'fresh' && (isHandoff || (taskName.trim() !== '' && goalText.trim() !== '')))
  const isComplete = isHandoff
    ? source !== undefined
    : taskName.trim() !== '' || goalText.trim() !== '' || instructionText.trim() !== ''
  const submit = async () => {
    if (!target) return
    setBusy(true)
    setError(null)
    try {
      await runOnTeam('AssignCodingWork', {
        computer: target.computerName,
        pane: target.paneId,
        taskName: taskName.trim() || null,
        goalText: isHandoff ? null : goalText.trim() || null,
        instructionText: isHandoff ? null : instructionText.trim() || null,
        shouldReplaceGoal: hasGoal && shouldReplaceGoal,
        codingWorkStart: isStartAsked ? workStart : null,
        fromComputer: isHandoff ? source?.computerName : null,
        fromPane: isHandoff ? source?.paneId : null,
      })
      toast.done(
        isHandoff
          ? t('coding.handoffStarted', { source: source?.sessionName ?? '', target: target.sessionName })
          : t(target.herdrSessionState === 'idle' ? 'coding.assigned' : 'coding.assignedLater', {
              session: target.sessionName,
            }),
      )
      onDone()
    } catch (caught) {
      setError(messageOf(caught))
    } finally {
      setBusy(false)
    }
  }
  return (
    <FormDialog
      wide
      title={t('coding.assignTitle')}
      submitLabel={t(isHandoff ? 'coding.handOff' : 'coding.assign')}
      busy={isBusy}
      error={error}
      canSubmit={
        target !== undefined &&
        isComplete &&
        isStartComplete &&
        targetKey !== sourceKey &&
        !(hasGoal && isGoalGiven && !shouldReplaceGoal)
      }
      onSubmit={() => void submit()}
      onClose={onClose}
    >
      <div className="coding-assign-kind">
        <SegmentedControl
          label={t('coding.assignKind')}
          selectedKey={isHandoff ? 'handoff' : 'new'}
          onSelect={(kind) => setHandoff(kind === 'handoff')}
          options={[
            { key: 'new', label: t('coding.newWork') },
            { key: 'handoff', label: t('coding.handOff') },
          ]}
        />
      </div>
      {isHandoff ? (
        <>
          <p className="muted">{t('coding.handOffHint')}</p>
          <SessionSelect
            label={
              start.account
                ? t('coding.fromOnAccount', { account: accountNameOf(start.account) })
                : t('coding.fromSession')
            }
            noneLabel={t('coding.chooseSession')}
            sessions={sources}
            value={sourceKey}
            onChange={setSourceKey}
          />
        </>
      ) : null}
      <SessionSelect
        label={t(isHandoff ? 'coding.toSession' : 'coding.session')}
        noneLabel={t('coding.chooseSession')}
        sessions={sessions.filter((session) => !isHandoff || sessionKeyOf(session) !== sourceKey)}
        value={targetKey}
        onChange={(sessionKey) => {
          setTargetKey(sessionKey)
          setShouldReplaceGoal(false)
          setWorkStart(null)
        }}
      />
      <label>
        <span>{t('coding.taskName')}</span>
        <input
          type="text"
          value={taskName}
          placeholder={isHandoff ? source?.sessionName : undefined}
          onChange={(event) => setTaskName(event.target.value)}
        />
      </label>
      {isHandoff ? null : (
        <>
          <label>
            <span>{t('coding.goal')}</span>
            <textarea
              rows={2}
              value={goalText}
              placeholder={t('coding.goalHint')}
              onChange={(event) => setGoalText(event.target.value)}
            />
          </label>
          <label>
            <span>{t('coding.instruction')}</span>
            <textarea rows={3} value={instructionText} onChange={(event) => setInstructionText(event.target.value)} />
          </label>
        </>
      )}
      {hasGoal && isGoalGiven ? (
        <label className="checkbox is-plain">
          <input
            type="checkbox"
            checked={shouldReplaceGoal}
            onChange={(event) => setShouldReplaceGoal(event.target.checked)}
          />
          <span>
            {t('coding.replaceGoal')} <span className="muted">{target?.goalText}</span>
          </span>
        </label>
      ) : null}
      {isStartAsked ? (
        <fieldset className="coding-choice">
          <legend>{t('coding.workStart')}</legend>
          <Choice
            name="workStart"
            isChosen={workStart === 'fresh'}
            label={t('coding.workStartFresh')}
            hint={t(isHandoff ? 'coding.workStartFreshHandoffHint' : 'coding.workStartFreshHint')}
            onChoose={() => setWorkStart('fresh')}
          />
          <Choice
            name="workStart"
            isChosen={workStart === 'continue'}
            label={t('coding.workStartContinue')}
            hint={t('coding.workStartContinueHint')}
            onChoose={() => setWorkStart('continue')}
          />
        </fieldset>
      ) : null}
    </FormDialog>
  )
}

const ASKERS: { asker: CodingProject['questionAsker']; label: Key; hint: Key }[] = [
  { asker: 'lead', label: 'coding.askerLead', hint: 'coding.askerLeadHint' },
  { asker: 'session', label: 'coding.askerSession', hint: 'coding.askerSessionHint' },
  { asker: 'nobody', label: 'coding.askerNobody', hint: 'coding.askerNobodyHint' },
]

const STATUS_MINUTES = [0, 15, 30, 60, 120, 240, 480]

function linesOf(text: string): string[] {
  return text
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean)
}

function Choice({
  name,
  isChosen,
  label,
  hint,
  onChoose,
}: {
  name: string
  isChosen: boolean
  label: string
  hint?: string
  onChoose: () => void
}) {
  return (
    <label className="checkbox is-plain">
      <input type="radio" name={name} checked={isChosen} onChange={onChoose} />
      <span>
        {label}
        {hint ? <span className="muted coding-sub">{hint}</span> : null}
      </span>
    </label>
  )
}

// CodingProjectDialog makes a project, or changes one. Only what was changed
// is sent, so that a lead whose computer is away is not looked for again.
export function CodingProjectDialog({
  team,
  project,
  accountSettings,
  suggested,
  onDone,
  onDeleted,
  onClose,
}: {
  team: CodingTeam
  project: CodingProject | null
  accountSettings?: CodingAccountSettings
  // What a new project starts from.
  suggested?: SuggestedProject
  onDone: (project: CodingProject) => void
  onDeleted?: () => void
  onClose: () => void
}) {
  const { t } = useTranslation()
  const toast = useToast()
  const [projectName, setProjectName] = useState(project?.projectName ?? suggested?.projectName ?? '')
  const [projectKey, setProjectKey] = useState(project?.projectKey ?? '')
  const [matchesText, setMatchesText] = useState(
    (project?.sessionMatches ?? (suggested ? [suggested.repositoryMatch] : [])).join('\n'),
  )
  const leadBefore = project && project.leadPaneId ? `${project.leadComputerName}/${project.leadPaneId}` : ''
  const [leadKey, setLeadKey] = useState(leadBefore)
  const [isLeadKeptRunning, setLeadKeptRunning] = useState(project?.isLeadKeptRunning ?? false)
  const [questionAsker, setQuestionAsker] = useState<CodingProject['questionAsker']>(
    project?.questionAsker ?? 'session',
  )
  const [questionsShownMost, setQuestionsShownMost] = useState(project?.questionsShownMost ?? 3)
  const [commonText, setCommonText] = useState((project?.commonQuestions ?? []).join('\n'))
  const { data: savedAccounts, error: accountsError } = useQuery(
    async () => accountSettings ?? (project ? runOnTeam<CodingAccountSettings>('CodingAccountSettings', { project: project.id }) : null),
    [project?.id], { refresh: false },
  )
  const [chosenKeys, setChosenKeys] = useState<string[] | null>(null)
  const allowedAccountKeys = chosenKeys ?? savedAccounts?.allowedAccountKeys ?? []
  const [leadMessageMinutes, setLeadMessageMinutes] = useState(String(project?.leadMessageMinutes ?? 10))
  const [statusUpdateMinutes, setStatusUpdateMinutes] = useState(project?.statusUpdateMinutes ?? 0)
  const [commandPromptPolicy, setCommandPromptPolicy] = useState(project?.commandPromptPolicy ?? 'ask')
  const [isAskingBeforeDelete, setAskingBeforeDelete] = useState(project?.isAskingBeforeDelete ?? true)
  const [isAskingBeforeSudo, setAskingBeforeSudo] = useState(project?.isAskingBeforeSudoOrForcePush ?? true)
  const [isBusy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [isDeleting, setDeleting] = useState(false)
  const [arePromptsShown, setPromptsShown] = useState(false)

  const sessions = allSessionsOf(team)
  const lead = sessions.find((session) => sessionKeyOf(session) === leadKey)
  const repositories = [
    ...new Set(team.otherSessions.map((session) => session.repositoryUrl.replace(/^https:\/\//, '')).filter(Boolean)),
  ].filter((repository) => !linesOf(matchesText).includes(repository))

  const save = async () => {
    const isChanged = (before: unknown, after: unknown) =>
      project === null || JSON.stringify(before) !== JSON.stringify(after)
    const changes: Record<string, unknown> = { project: project?.id ?? null }
    if (isChanged(project?.projectName, projectName.trim())) changes.projectName = projectName.trim()
    if (projectKey.trim() && isChanged(project?.projectKey, projectKey.trim())) changes.projectKey = projectKey.trim()
    if (isChanged(project?.sessionMatches, linesOf(matchesText))) changes.sessionMatches = linesOf(matchesText)
    if (leadKey !== leadBefore) {
      changes.leadComputer = lead?.computerName ?? ''
      changes.leadPane = lead?.paneId ?? ''
    }
    if (isChanged(project?.isLeadKeptRunning, isLeadKeptRunning)) changes.isLeadKeptRunning = isLeadKeptRunning
    if (isChanged(project?.questionAsker, questionAsker)) changes.questionAsker = questionAsker
    if (isChanged(project?.questionsShownMost, questionsShownMost)) changes.questionsShownMost = questionsShownMost
    // Left empty, a new project gets the usual questions.
    if (project ? isChanged(project.commonQuestions, linesOf(commonText)) : linesOf(commonText).length > 0)
      changes.commonQuestions = linesOf(commonText)
    if (chosenKeys && savedAccounts && (chosenKeys.length !== savedAccounts.allowedAccountKeys.length ||
      chosenKeys.some((key) => !savedAccounts.allowedAccountKeys.includes(key)))) changes.allowedAccountKeys = chosenKeys
    if (isChanged(project?.leadMessageMinutes, Number(leadMessageMinutes))) changes.leadMessageMinutes = Number(leadMessageMinutes)
    if (isChanged(project?.statusUpdateMinutes, statusUpdateMinutes)) changes.statusUpdateMinutes = statusUpdateMinutes
    if (isChanged(project?.commandPromptPolicy, commandPromptPolicy)) changes.commandPromptPolicy = commandPromptPolicy
    if (isChanged(project?.isAskingBeforeDelete, isAskingBeforeDelete))
      changes.isAskingBeforeDelete = isAskingBeforeDelete
    if (isChanged(project?.isAskingBeforeSudoOrForcePush, isAskingBeforeSudo))
      changes.isAskingBeforeSudoOrForcePush = isAskingBeforeSudo
    setBusy(true)
    setError(null)
    try {
      const saved = await runOnTeam<CodingProject>('SaveCodingProject', changes)
      toast.done(t('coding.projectSaved', { project: saved.projectName }))
      onDone(saved)
    } catch (caught) {
      setError(messageOf(caught))
    } finally {
      setBusy(false)
    }
  }

  if (project && arePromptsShown)
    return <CodingPromptsDialog project={project} onClose={() => setPromptsShown(false)} />
  if (project && isDeleting) {
    return (
      <ConfirmDialog
        title={t('coding.deleteProjectTitle', { project: project.projectName })}
        body={t('coding.deleteProjectBody')}
        confirmLabel={t('common.delete')}
        busy={isBusy}
        error={error}
        onConfirm={() => {
          setBusy(true)
          setError(null)
          runOnTeam('DeleteCodingProject', { project: project.id })
            .then(() => onDeleted?.())
            .catch((caught) => setError(messageOf(caught)))
            .finally(() => setBusy(false))
        }}
        onClose={() => setDeleting(false)}
      />
    )
  }
  return (
    <FormDialog
      wide
      title={project ? t('coding.projectSettings', { project: project.projectName }) : t('coding.newProject')}
      submitLabel={project ? t('common.save') : t('common.create')}
      busy={isBusy}
      error={error}
      canSubmit={projectName.trim() !== ''}
      otherAction={
        project && onDeleted ? (
          <button type="button" className="danger" onClick={() => setDeleting(true)}>
            {t('common.delete')}
          </button>
        ) : undefined
      }
      onSubmit={() => void save()}
      onClose={onClose}
    >
      <div className="coding-form-pair">
        <label>
          <span>{t('coding.projectName')}</span>
          <input type="text" value={projectName} onChange={(event) => setProjectName(event.target.value)} />
        </label>
        <label>
          <span>{t('coding.projectKey')}</span>
          <input
            type="text"
            value={projectKey}
            placeholder={t('coding.projectKeyHint')}
            onChange={(event) => setProjectKey(event.target.value.toUpperCase())}
          />
        </label>
      </div>
      <label>
        <span>{t('coding.matches')}</span>
        <textarea
          rows={3}
          className="mono"
          value={matchesText}
          placeholder={'github.com/example/website\n~/src/website'}
          onChange={(event) => setMatchesText(event.target.value)}
        />
        <span className="hint muted">{t('coding.matchesHint')}</span>
      </label>
      {repositories.length > 0 ? (
        <div className="coding-chips" role="group" aria-label={t('coding.addRepository')}>
          {repositories.slice(0, 6).map((repository) => (
            <button
              key={repository}
              type="button"
              className="compact"
              onClick={() => setMatchesText([...linesOf(matchesText), repository].join('\n'))}
            >
              + {repository}
            </button>
          ))}
        </div>
      ) : null}
      {leadBefore && leadKey === leadBefore && !lead ? (
        <p className="warn">{t('coding.leadGone', { computer: project?.leadComputerName ?? '' })}</p>
      ) : null}
      <SessionSelect
        label={t('coding.lead')}
        noneLabel={t('coding.noLead')}
        sessions={sessions}
        value={lead ? leadKey : ''}
        onChange={setLeadKey}
      />
      <label className="checkbox is-plain">
        <input
          type="checkbox"
          checked={isLeadKeptRunning}
          onChange={(event) => setLeadKeptRunning(event.target.checked)}
        />
        <span>
          {t('coding.keepLead')} <span className="muted">{t('coding.keepLeadHint')}</span>
        </span>
      </label>
      {savedAccounts?.accountChoices.length ? (
        <fieldset className="coding-choice">
          <legend>{t('coding.allowedAccounts')}</legend>
          <span className="hint muted">{t('coding.allowedAccountsHint')}</span>
          {savedAccounts.accountChoices.map(({ accountKey, accountLabel }) => (
            <label key={accountKey} className="checkbox is-plain">
              <input type="checkbox" checked={allowedAccountKeys.includes(accountKey)}
                onChange={(event) => setChosenKeys(event.target.checked
                  ? [...allowedAccountKeys, accountKey] : allowedAccountKeys.filter((key) => key !== accountKey))} />
              <span>{accountLabel}</span>
            </label>
          ))}
        </fieldset>
      ) : accountsError ? <p className="warn">{messageOf(accountsError)}</p> : null}
      <label>
        <span>{t('coding.leadMessageMinutes')}</span>
        <input type="number" min={0} max={1440} required value={leadMessageMinutes}
          onChange={(event) => setLeadMessageMinutes(event.target.value)} />
        <span className="hint muted">{t('coding.leadMessageHint')}</span>
      </label>
      <label>
        <span>{t('coding.statusEvery')}</span>
        <select value={statusUpdateMinutes} onChange={(event) => setStatusUpdateMinutes(Number(event.target.value))}>
          {STATUS_MINUTES.map((minutes) => (
            <option key={minutes} value={minutes}>
              {minutes === 0
                ? t('coding.statusNever')
                : minutes < 60
                  ? t('coding.everyMinutes', { count: minutes })
                  : minutes === 60
                    ? t('coding.everyHour')
                    : t('coding.everyHours', { count: minutes / 60 })}
            </option>
          ))}
        </select>
        <span className="hint muted">{t('coding.statusHint')}</span>
      </label>
      <fieldset className="coding-choice">
        <legend>{t('coding.whoMayAsk')}</legend>
        {ASKERS.map(({ asker, label, hint }) => (
          <Choice
            key={asker}
            name="questionAsker"
            isChosen={questionAsker === asker}
            label={t(label)}
            hint={t(hint)}
            onChoose={() => setQuestionAsker(asker)}
          />
        ))}
      </fieldset>
      <label>
        <span>{t('coding.shownAtOnce')}</span>
        <input
          type="number"
          min={0}
          max={20}
          value={questionsShownMost}
          onChange={(event) => setQuestionsShownMost(Math.max(0, Math.min(20, Number(event.target.value))))}
        />
        <span className="hint muted">{t('coding.shownAtOnceHint')}</span>
      </label>
      <label>
        <span>{t('coding.commonQuestions')}</span>
        <textarea rows={3} value={commonText} onChange={(event) => setCommonText(event.target.value)} />
        <span className="hint muted">{t('coding.commonQuestionsHint')}</span>
      </label>
      <fieldset className="coding-choice">
        <legend>{t('coding.commandPrompts')}</legend>
        <Choice
          name="commandPromptPolicy"
          isChosen={commandPromptPolicy === 'ask'}
          label={t('coding.promptsAsk')}
          onChoose={() => setCommandPromptPolicy('ask')}
        />
        <Choice
          name="commandPromptPolicy"
          isChosen={commandPromptPolicy === 'always_yes'}
          label={t('coding.promptsYes')}
          hint={t('coding.promptsYesHint')}
          onChoose={() => setCommandPromptPolicy('always_yes')}
        />
        {commandPromptPolicy === 'always_yes' ? (
          <div className="coding-indented">
            <label className="checkbox is-plain">
              <input
                type="checkbox"
                checked={isAskingBeforeDelete}
                onChange={(event) => setAskingBeforeDelete(event.target.checked)}
              />
              {t('coding.askBeforeDelete')}
            </label>
            <label className="checkbox is-plain">
              <input
                type="checkbox"
                checked={isAskingBeforeSudo}
                onChange={(event) => setAskingBeforeSudo(event.target.checked)}
              />
              {t('coding.askBeforeSudo')}
            </label>
            <p className="muted">{t('coding.bestEffort')}</p>
          </div>
        ) : null}
        {project ? (
          <button type="button" onClick={() => setPromptsShown(true)}>
            {t('coding.seePrompts')}
          </button>
        ) : null}
      </fieldset>
    </FormDialog>
  )
}

const PROMPTS_PER_PAGE = 25

// CodingPromptsDialog lists the prompts that were answered with yes.
export function CodingPromptsDialog({ project, onClose }: { project: CodingProject; onClose: () => void }) {
  const { t } = useTranslation()
  const [pageIndex, setPageIndex] = useState(0)
  const { data, error } = useQuery(
    () =>
      runOnTeam<{ prompts: CodingPrompt[]; totalCount: number }>('ListCodingPrompts', {
        project: project.id,
        limit: PROMPTS_PER_PAGE,
        offset: pageIndex * PROMPTS_PER_PAGE,
      }),
    [project.id, pageIndex],
  )
  return (
    <ConfirmDialog
      wide
      title={t('coding.promptsTitle', { project: project.projectName })}
      error={error ? messageOf(error) : null}
      body={
        data === null ? (
          error ? null : (
            <Loading isInline />
          )
        ) : data.totalCount === 0 ? (
          <SettingsEmpty>{t('coding.noPrompts')}</SettingsEmpty>
        ) : (
          <>
            <ul className="coding-prompts">
              {data.prompts.map((prompt, index) => (
                <li key={`${prompt.createdAt}/${index}`}>
                  <span className="muted">
                    <RelativeTime value={prompt.createdAt} />
                    {[prompt.paneName, prompt.computerName]
                      .filter(Boolean)
                      .map((text) => ` · ${text}`)
                      .join('')}
                  </span>
                  <pre>{prompt.promptText}</pre>
                </li>
              ))}
            </ul>
            <Pager
              pageIndex={pageIndex}
              pageSize={PROMPTS_PER_PAGE}
              shownCount={data.prompts.length}
              totalCount={data.totalCount}
              onPageIndex={setPageIndex}
            />
          </>
        )
      }
      onClose={onClose}
    />
  )
}

// CodingProjectsDialog orders the projects, which is whose questions come
// first, and says how many of each project's questions show at once.
export function CodingProjectsDialog({
  team,
  onChanged,
  onSettings,
  onNew,
  onClose,
}: {
  team: CodingTeam
  onChanged: () => void
  onSettings: (project: CodingProject) => void
  onNew: () => void
  onClose: () => void
}) {
  const { t } = useTranslation()
  const [projects, setProjects] = useState<TeamProject[]>(team.projects)
  const [isBusy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const move = (index: number, by: number) => {
    const next = [...projects]
    const [moved] = next.splice(index, 1)
    next.splice(index + by, 0, moved)
    setProjects(next)
  }
  const setShownMost = (projectId: string, questionsShownMost: number) =>
    setProjects(
      projects.map((each) =>
        each.project.id === projectId ? { ...each, project: { ...each.project, questionsShownMost } } : each,
      ),
    )
  const save = async () => {
    setBusy(true)
    setError(null)
    try {
      for (const { project } of projects) {
        const before = team.projects.find((each) => each.project.id === project.id)
        if (before && before.project.questionsShownMost !== project.questionsShownMost)
          await runOnTeam('SaveCodingProject', {
            project: project.id,
            questionsShownMost: project.questionsShownMost,
          })
      }
      if (projects.some((each, index) => each.project.id !== team.projects[index]?.project.id))
        await runOnTeam('OrderCodingProjects', { projects: projects.map((each) => each.project.id) })
      onChanged()
      onClose()
    } catch (caught) {
      setError(messageOf(caught))
    } finally {
      setBusy(false)
    }
  }
  return (
    <FormDialog
      wide
      title={t('coding.projects')}
      submitLabel={t('common.save')}
      busy={isBusy}
      error={error}
      otherAction={
        <button type="button" onClick={onNew}>
          {t('coding.newProject')}
        </button>
      }
      onSubmit={() => void save()}
      onClose={onClose}
    >
      <p className="muted">{t('coding.projectsHint')}</p>
      <div className="table-wrap">
        <table className="coding-order">
          <thead>
            <tr>
              <th>{t('coding.project')}</th>
              <th>{t('coding.shown')}</th>
              <th className="numeric">{t('coding.heldBack')}</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {projects.map((each, index) => (
              <tr key={each.project.id}>
                <td>
                  <strong>{each.project.projectName}</strong>
                  <span className="coding-sub muted">{each.project.projectKey}</span>
                </td>
                <td>
                  <input
                    type="number"
                    className="coding-number"
                    min={0}
                    max={20}
                    aria-label={`${each.project.projectName}: ${t('coding.shown')}`}
                    value={each.project.questionsShownMost}
                    onChange={(event) =>
                      setShownMost(each.project.id, Math.max(0, Math.min(20, Number(event.target.value))))
                    }
                  />
                </td>
                <td className="numeric">{each.laterQuestionCount}</td>
                <td>
                  <div className="row-actions">
                    <IconButton
                      size="compact"
                      label={t('coding.moveUp')}
                      accessibleLabel={`${each.project.projectName}: ${t('coding.moveUp')}`}
                      icon={<ArrowUpIcon />}
                      disabled={index === 0}
                      onClick={() => move(index, -1)}
                    />
                    <IconButton
                      size="compact"
                      label={t('coding.moveDown')}
                      accessibleLabel={`${each.project.projectName}: ${t('coding.moveDown')}`}
                      icon={<ArrowDownIcon />}
                      disabled={index === projects.length - 1}
                      onClick={() => move(index, 1)}
                    />
                    <IconButton
                      size="compact"
                      label={t('coding.settings')}
                      accessibleLabel={`${each.project.projectName}: ${t('coding.settings')}`}
                      icon={<SettingsIcon />}
                      onClick={() => onSettings(each.project)}
                    />
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </FormDialog>
  )
}

// OneByOneDialog goes through the questions that show, one at a time.
export function OneByOneDialog({
  team,
  onChanged,
  onClose,
}: {
  team: CodingTeam
  onChanged: () => void
  onClose: () => void
}) {
  const { t } = useTranslation()
  // The ones dealt with here, which the next read of the team may still have.
  const [doneIds, setDoneIds] = useState<string[]>([])
  const questions = team.projects
    .flatMap((project) => project.shownQuestions)
    .filter((each) => !doneIds.includes(each.question.id))
  const current = questions[0]
  return (
    <ConfirmDialog
      wide
      title={current ? t('coding.leftToAnswer', { count: questions.length }) : t('coding.allAnswered')}
      body={
        current ? (
          <TeamQuestionRow
            key={current.question.id}
            teamQuestion={current}
            isProjectNamed
            onDone={(isDealtWith) => {
              if (isDealtWith) setDoneIds((previous) => [...previous, current.question.id])
              onChanged()
            }}
          />
        ) : undefined
      }
      onClose={onClose}
    />
  )
}
