import { useState } from 'react'
import { Link } from 'react-router-dom'

import { graphql } from '../api'
import { useTranslation, type Key, type Translation } from '../i18n/i18n'
import type { ProjectActivity } from './projectActivity'
import { ForecastSummary } from './codingForecast'
import { Loading, Tag } from './common'
import { ConfirmDialog, FormDialog } from './dialog'
import {
  codingAgentName,
  codingPagePath,
  HERDR_DOCUMENTS,
  HerdrQuestionAnswer,
  type HerdrQuestion,
  type HerdrSession,
  type HerdrSessionState,
  type HerdrSubagentsRead,
} from './herdrSessions'
import { agentDurationText, HerdrSubagentsView } from './herdrSubagents'
import { IconButton } from './iconButton'
import { HandOffIcon, MoreIcon } from './icons'
import { Markdown } from './markdown'
import { MenuButton } from './menuButton'
import { RelativeTime } from './relativeTime'
import { useQuestionDraft } from './codingQuestionDrafts'
import { useToast } from './toast'
import { useVisiblePolling } from './visiblePolling'

// The person's coding sessions as a team: the accounts they run on, the
// computers, the projects with a lead, and the questions that wait. What the
// Coding page and a project's page are drawn from.

export interface CodingUsageWindow {
  windowMinutes: number
  usedPercent: number
  resetsAt?: string | null
  hasReset: boolean
  forecast?: {
    observedAt: string
    projectedAt: string
    projectedPercent: number
    isAverage: boolean
    isStale: boolean
    isWarning: boolean
    isFirst: boolean
    samples?: { observedAt: string; usedPercent: number }[]
  } | null
}

export interface TeamAccount {
  accountKey: string
  codingAgentKind: string
  accountEmail: string
  organizationName: string
  planName: string
  computerNames: string[]
  sessionCount: number
  usageObservedAt?: string | null
  usageWindows: CodingUsageWindow[]
  isUsageLow: boolean
  isUsedUp?: boolean
  usedUpUntil?: string | null
}

export interface ComputerHealth {
  loadAverage?: number | null
  coreCount: number
  cpuUsedPercent?: number | null
  memoryUsedBytes?: number | null
  memoryTotalBytes?: number | null
  temperatureCelsius?: number | null
  disks: { mountPath: string; freeBytes: number; totalBytes: number }[]
}

export interface TeamComputer {
  computerName: string
  sessionCount: number
  workingSessionCount: number
  isProgramTooOld: boolean
  isAnswering: boolean
  computerHealth?: ComputerHealth | null
  computerSamples?: { sampledAt: string; cpuUsedPercent: number }[]
}

export interface TeamSession {
  computerName: string
  paneId: string
  paneName: string
  codingAgentKind: string
  herdrSessionState: HerdrSessionState
  workingDirectory: string
  repositoryUrl: string
  accountKey: string
  sessionName: string
  isLead: boolean
  goalText: string
  codingGoalState: string
  goalReason: string
  lastAgentText: string
  lastAgentTextAt?: string | null
  lastAgentOpeningText?: string
  lastWrittenAt?: string | null
  changes: { changeLabel: string; changeUrl: string }[]
  runningCommandCount: number
  oldestCommandAt?: string | null
  runningSubagentCount: number
  teamAttention: string
  // How far it says it is with its work, from 0 to 1, and where that is.
  progressFraction?: number | null
  progressText?: string
  progressReportedAt?: string | null
  // Set while it retires: it is closed once it is done.
  retiringAssignmentId?: string
  question?: HerdrQuestion | null
}

export interface TeamFactRow {
  factLabel: string
  factValue: string
}

export interface CodingProject {
  id: string
  projectName: string
  projectKey: string
  sessionMatches: string[]
  leadComputerName: string
  leadPaneId: string
  isLeadKeptRunning: boolean
  questionAsker: 'lead' | 'session' | 'nobody'
  questionsShownMost: number
  commonQuestions: string[]
  statusUpdateMinutes: number
  leadMessageMinutes: number
  commandPromptPolicy: 'ask' | 'always_yes'
  isAskingBeforeDelete: boolean
  isAskingBeforeSudoOrForcePush: boolean
  factRows: TeamFactRow[]
  factsPublishedAt?: string | null
  lastLookedAt?: string | null
  headlineText?: string
  projectSteps?: { stepLabel: string; stepState: string }[]
  nextText?: string
  pictureAttachmentId?: string
  reportedAt?: string | null
}

export interface TeamQuestion {
  questionLabel: string
  projectName: string
  question: {
    id: string
    questionText: string
    questionDetail: string
    suggestedAnswer: string
    answerOptions: string[]
    isUrgent: boolean
    askerName: string
    askerComputerName: string
    createdAt: string
  }
}

// Where sessions of a project work, on one computer.
export interface ProjectFolder {
  computerName: string
  workingDirectory: string
  sessionCount: number
}

export interface TeamProject {
  project: CodingProject
  sessions: TeamSession[]
  projectFolders: ProjectFolder[]
  isLeadMissing: boolean
  workingSessionCount: number
  attentionCount: number
  shownQuestions: TeamQuestion[]
  laterQuestionCount: number
  progressFraction?: number | null
  progressChange?: number | null
  changeSinceAt?: string | null
  isPaused?: boolean
  pausedUntil?: string | null
  changeCounts?: { mergedTodayCount: number; openCount: number; failingCount: number } | null
  pictureUrl?: string
}

export interface CodingAssignment {
  id: string
  computerName: string
  paneId: string
  paneName: string
  taskName: string
  goalText: string
  instructionText: string
  sourcePaneName: string
  assignmentStatus:
    | 'waiting_for_handoff'
    | 'waiting_for_idle'
    | 'sent'
    | 'failed'
    | 'canceled'
    | 'waiting_to_retire'
    | 'retired'
    | 'retire_failed'
  failureText: string
  createdAt: string
}

// A repository several sessions of no project work on.
export interface SuggestedProject {
  projectName: string
  repositoryMatch: string
  sessionCount: number
}

export interface CodingTeam {
  observedAt: string
  accounts: TeamAccount[]
  computers: TeamComputer[]
  projects: TeamProject[]
  otherSessions: TeamSession[]
  suggestedProjects: SuggestedProject[]
  assignments: CodingAssignment[]
  waitingQuestionCount: number
}

export interface TeamWorkItem {
  teamWorkState: 'merging' | 'open' | 'in_work' | 'not_started' | 'merged'
  itemLabel: string
  itemTitle: string
  readyCommit?: string
  proofText?: string
  itemUrl: string
  isChange: boolean
  isDraft: boolean
  hasConflict: boolean
  changeChecksState: '' | 'passed' | 'failed' | 'running'
  updatedAt: string | null
  mergedAt: string | null
  sessionName: string
  computerName: string
  paneId: string
}

export interface CodingSuggestion {
  suggestionId: string
  suggestionKind: 'move' | 'open' | 'retire' | 'none'
  accountLabel: string
  targetAccountLabel: string
  computerName: string
  codingAgentKind: string
  sessionNames: string[]
  waitingNames: string[]
  pausedNames: string[]
  isUrgent: boolean
  isUsedUp: boolean
  projectedAt: string | null
  resetsAt: string | null
  targetProjectedPercent: number
  targetResetsAt: string | null
  workingCount: number
  idleCount: number
  openChangeCount: number
  waitingCount: number
  usedPercent: number
  cpuUsedPercent: number
  memoryUsedPercent: number
  diskFreeGb: number
}

export interface CodingAccountSettings {
  accountChoices: { accountKey: string; accountLabel: string }[]
  allowedAccountKeys: string[]
}

export interface CodingProjectRead extends CodingAccountSettings {
  suggestions: CodingSuggestion[]
  freshStartNotice: string
  teamProject: TeamProject
  sinceAt: string
  workItems: TeamWorkItem[]
  workFailures: string[]
  isWorkTruncated: boolean
  metGoalSessionNames: string[]
  answeredPromptCount: number
  leadWaitingCount: number
  activity?: ProjectActivity
}

export interface CodingPrompt {
  computerName: string
  paneName: string
  promptText: string
  answeredWith: string
  createdAt: string
}

const PROJECT_FIELDS = `id projectName projectKey sessionMatches leadComputerName leadPaneId isLeadKeptRunning questionAsker
  questionsShownMost commonQuestions statusUpdateMinutes leadMessageMinutes commandPromptPolicy isAskingBeforeDelete isAskingBeforeSudoOrForcePush
  factRows { factLabel factValue } factsPublishedAt lastLookedAt headlineText projectSteps { stepLabel stepState }
  nextText pictureAttachmentId reportedAt`

const TEAM_SESSION_FIELDS = `computerName paneId paneName codingAgentKind herdrSessionState workingDirectory repositoryUrl accountKey
  sessionName isLead goalText codingGoalState goalReason lastAgentText lastAgentTextAt lastAgentOpeningText lastWrittenAt changes { changeLabel changeUrl }
  runningCommandCount oldestCommandAt runningSubagentCount teamAttention progressFraction progressText progressReportedAt retiringAssignmentId
  question { questionFingerprint herdrQuestionKind questionText isMultipleChoice isFromTranscript
    options { optionNumber optionLabel optionDescription herdrOptionKind } }`

const QUESTION_FIELDS = `questionLabel projectName question { id questionText questionDetail suggestedAnswer answerOptions isUrgent
  askerName askerComputerName createdAt }`

const TEAM_PROJECT_FIELDS = `project { ${PROJECT_FIELDS} } sessions { ${TEAM_SESSION_FIELDS} }
  projectFolders { computerName workingDirectory sessionCount } isLeadMissing workingSessionCount
  attentionCount shownQuestions { ${QUESTION_FIELDS} } laterQuestionCount progressFraction progressChange
  changeSinceAt isPaused pausedUntil changeCounts { mergedTodayCount openCount failingCount } pictureUrl`

const ASSIGNMENT_FIELDS = `id computerName paneId paneName taskName goalText instructionText sourcePaneName assignmentStatus
  failureText createdAt`

const QUESTION_RESULT_FIELDS = `question { ${QUESTION_FIELDS} } nextQuestion { ${QUESTION_FIELDS} } waitingCount deliveryText`

const ACCOUNT_FIELDS = `accountKey codingAgentKind accountEmail organizationName planName computerNames sessionCount usageObservedAt
  isUsageLow isUsedUp usedUpUntil`
const ACCOUNT_SETTINGS = `accountChoices { accountKey accountLabel } allowedAccountKeys`
const WINDOW_FIELDS = `windowMinutes usedPercent resetsAt hasReset`
const FORECAST_FIELDS = `observedAt projectedAt projectedPercent isAverage isStale isWarning isFirst`

export const CODING_TEAM_DOCUMENTS = {
  GetCodingAccount: `query ($accountKey: String!) {
    GetCodingAccount(accountKey: $accountKey) { ${ACCOUNT_FIELDS} usageWindows { ${WINDOW_FIELDS}
      forecast { ${FORECAST_FIELDS} samples { observedAt usedPercent } } } } }`,
  CodingLeadInbox: `query ($project: String!) {
    CodingLeadInbox: GetCodingProject(project: $project, isKeptWorkEnough: true) {
      teamProject { project { projectName } }
      leadMessages { id senderName messageText createdAt toldAt isUrgent }
    } }`,
  GetCodingTeam: `query { GetCodingTeam { observedAt waitingQuestionCount
    accounts { ${ACCOUNT_FIELDS} usageWindows { ${WINDOW_FIELDS} forecast { ${FORECAST_FIELDS} } } }
    computers { computerName sessionCount workingSessionCount isProgramTooOld isAnswering computerHealth { loadAverage coreCount
      cpuUsedPercent memoryUsedBytes memoryTotalBytes temperatureCelsius disks { mountPath freeBytes totalBytes } }
      computerSamples { sampledAt cpuUsedPercent } }
    projects { ${TEAM_PROJECT_FIELDS} } otherSessions { ${TEAM_SESSION_FIELDS} }
    suggestedProjects { projectName repositoryMatch sessionCount } assignments { ${ASSIGNMENT_FIELDS} } } }`,
  CodingAccountSettings: `query ($project: String!) {
    CodingAccountSettings: GetCodingProject(project: $project, isKeptWorkEnough: true) { ${ACCOUNT_SETTINGS} }
  }`,
  ApplyCodingSuggestion: `mutation ($project: String!, $suggestionId: String!, $isDismissed: Boolean!) {
    ApplyCodingSuggestion(project: $project, suggestionId: $suggestionId, isDismissed: $isDismissed)
  }`,
  FreshStartCodingLead: `mutation ($project: String!, $noteText: String!) {
    FreshStartCodingLead(project: $project, noteText: $noteText)
  }`,
  GetCodingProject: `query ($project: String!, $since: DateTime, $isKeptWorkEnough: Boolean!) {
    GetCodingProject(project: $project, since: $since, isKeptWorkEnough: $isKeptWorkEnough) {
    ${ACCOUNT_SETTINGS} freshStartNotice
    suggestions { suggestionId suggestionKind accountLabel targetAccountLabel computerName codingAgentKind
      sessionNames waitingNames pausedNames isUrgent isUsedUp projectedAt resetsAt targetProjectedPercent targetResetsAt
      workingCount idleCount openChangeCount waitingCount usedPercent cpuUsedPercent memoryUsedPercent diskFreeGb }
    teamProject { ${TEAM_PROJECT_FIELDS} } sinceAt workItems { readyCommit proofText teamWorkState itemLabel itemTitle itemUrl isChange isDraft hasConflict
      changeChecksState updatedAt mergedAt sessionName computerName paneId } workFailures isWorkTruncated metGoalSessionNames answeredPromptCount leadWaitingCount
      activity { activityStartsAt activityStepMinutes workingSessionCounts mergedAts mergedItems { itemLabel itemTitle itemUrl mergedAt } } } }`,
  ListCodingPrompts: `query ($project: String!, $limit: Int, $offset: Int) {
    ListCodingPrompts(project: $project, limit: $limit, offset: $offset) { totalCount
      prompts { computerName paneName promptText answeredWith createdAt } } }`,
  SaveCodingProject: `mutation ($project: String, $projectName: String, $projectKey: String, $sessionMatches: [String!],
    $leadComputer: String, $leadPane: String, $isLeadKeptRunning: Boolean, $questionAsker: String, $questionsShownMost: Int,
    $commonQuestions: [String!], $allowedAccountKeys: [String!], $statusUpdateMinutes: Int, $leadMessageMinutes: Int, $commandPromptPolicy: String, $isAskingBeforeDelete: Boolean,
    $isAskingBeforeSudoOrForcePush: Boolean) {
    SaveCodingProject(project: $project, projectName: $projectName, projectKey: $projectKey, sessionMatches: $sessionMatches,
      leadComputer: $leadComputer, leadPane: $leadPane, isLeadKeptRunning: $isLeadKeptRunning, questionAsker: $questionAsker,
      questionsShownMost: $questionsShownMost, commonQuestions: $commonQuestions, allowedAccountKeys: $allowedAccountKeys, statusUpdateMinutes: $statusUpdateMinutes,
      leadMessageMinutes: $leadMessageMinutes, commandPromptPolicy: $commandPromptPolicy, isAskingBeforeDelete: $isAskingBeforeDelete,
      isAskingBeforeSudoOrForcePush: $isAskingBeforeSudoOrForcePush) { ${PROJECT_FIELDS} } }`,
  DeleteCodingProject: `mutation ($project: String!) { DeleteCodingProject(project: $project) }`,
  OrderCodingProjects: `mutation ($projects: [String!]!) { OrderCodingProjects(projects: $projects) { id } }`,
  MarkCodingProjectLooked: `mutation ($project: String!) { MarkCodingProjectLooked(project: $project) }`,
  AnswerCodingQuestion: `mutation ($question: String!, $answerText: String!) {
    AnswerCodingQuestion(question: $question, answerText: $answerText) { ${QUESTION_RESULT_FIELDS} } }`,
  PostponeCodingQuestion: `mutation ($question: String!) { PostponeCodingQuestion(question: $question) { ${QUESTION_RESULT_FIELDS} } }`,
  AssignCodingWork: `mutation ($computer: String, $pane: String!, $taskName: String, $goalText: String, $instructionText: String,
    $isGoalCleared: Boolean, $shouldReplaceGoal: Boolean, $codingWorkStart: String, $fromComputer: String,
    $fromPane: String) {
    AssignCodingWork(computer: $computer, pane: $pane, taskName: $taskName, goalText: $goalText, instructionText: $instructionText,
      isGoalCleared: $isGoalCleared, shouldReplaceGoal: $shouldReplaceGoal, codingWorkStart: $codingWorkStart,
      fromComputer: $fromComputer, fromPane: $fromPane) {
      ${ASSIGNMENT_FIELDS} } }`,
  RetireCodingSession: `mutation ($computer: String, $pane: String!) {
    RetireCodingSession(computer: $computer, pane: $pane) { ${ASSIGNMENT_FIELDS} } }`,
  CancelCodingAssignment: `mutation ($assignmentId: String!) { CancelCodingAssignment(assignmentId: $assignmentId) { id } }`,
  AskCodingLead: `mutation ($project: String!, $text: String!) { AskCodingLead(project: $project, text: $text) { herdrSessionState } }`,
}

// runOnTeam runs one of the operations above and gives its answer.
export async function runOnTeam<Answer>(
  operation: keyof typeof CODING_TEAM_DOCUMENTS,
  variables: Record<string, unknown> = {},
): Promise<Answer> {
  const document = CODING_TEAM_DOCUMENTS[operation]
  const read = async (query: string) => (await graphql<Record<string, Answer>>(query, variables))[operation]
  try {
    return await read(document)
  } catch (error) {
    if (operation !== 'GetCodingProject' || !(error instanceof Error) || !error.message.includes('mergedItems'))
      throw error
    return read(document.replace(/mergedItems \{[^}]+\}/, ''))
  }
}

// The Coding page is read again this often while it is in view.
export const TEAM_EVERY_MS = 5_000

export function codingProjectPath(projectId: string): string {
  return `/coding/projects/${encodeURIComponent(projectId)}`
}

export function sessionKeyOf(session: { computerName: string; paneId: string }): string {
  return `${session.computerName}/${session.paneId}`
}

// allSessionsOf is every session of the team, those of a project first.
export function allSessionsOf(team: CodingTeam): TeamSession[] {
  return [...team.projects.flatMap((project) => project.sessions), ...team.otherSessions]
}

export function visibleAccounts(accounts: TeamAccount[]): TeamAccount[] {
  return accounts.filter((account) => account.usageWindows.length > 0 || account.isUsedUp || account.usedUpUntil != null)
}

export function accountPath(account: TeamAccount): string {
  return `/coding/accounts?account=${encodeURIComponent(account.accountKey)}`
}

// accountNameOf is what an account is called: its tool and its plan, the plan
// exactly as the tool names it.
export function accountNameOf(account: TeamAccount): string {
  return [codingAgentName(account.codingAgentKind), account.planName].filter(Boolean).join(' ')
}

// spanText is how long something runs, in minutes and hours.
export function spanText(milliseconds: number, t: Translation['t']): string {
  if (milliseconds < 60_000) return t('coding.underAMinute')
  return agentDurationText(Math.floor(milliseconds / 60_000) * 60_000, t)
}

// shortMomentText is a moment near now, short enough for a line of a list.
export function shortMomentText(moment: string, language: string): string {
  const at = new Date(moment)
  const isSoon = Math.abs(at.getTime() - Date.now()) < 6 * 24 * 3600_000
  return at.toLocaleString(
    language,
    isSoon
      ? { weekday: 'short', hour: 'numeric', minute: '2-digit' }
      : { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' },
  )
}

// sizeText is a memory's or a disk's size, in the units their sizes are told in.
function sizeText(bytes: number, language: string): string {
  const gigabytes = bytes / 1024 ** 3
  return gigabytes < 1000
    ? `${gigabytes.toLocaleString(language, { maximumFractionDigits: gigabytes < 10 ? 1 : 0 })} GB`
    : `${(gigabytes / 1024).toLocaleString(language, { maximumFractionDigits: 1 })} TB`
}

function UsageMeter({ percent, isLow, label }: { percent: number; isLow?: boolean; label: string }) {
  return (
    <progress className={isLow ? 'coding-meter low' : 'coding-meter'} max={100} value={percent} aria-label={label} />
  )
}

// A plan has a long window, the week, and a short one, of hours.
export const LONG_WINDOW_MINUTES = 2 * 24 * 60

function UsageCell({ window: usage, isLow }: { window: CodingUsageWindow; isLow: boolean }) {
  const { t, language } = useTranslation()
  // The window began again since it was last seen, and nothing said how much
  // of the new one is used.
  if (usage.hasReset) return <span className="muted">{t('coding.usageReset')}</span>
  const leftPercent = Math.round(100 - usage.usedPercent)
  return (
    <div className="coding-usage">
      <span>
        <strong>{t('coding.percentLeft', { percent: leftPercent })}</strong>
        {usage.resetsAt ? (
          <span className={leftPercent <= 0 ? 'warn' : 'muted'}>
            {t(leftPercent <= 0 ? 'coding.stoppedUntil' : 'coding.resetsAt', {
              time: shortMomentText(usage.resetsAt, language),
            })}
          </span>
        ) : null}
      </span>
      <UsageMeter percent={leftPercent} isLow={isLow} label={t('coding.percentLeft', { percent: leftPercent })} />
    </div>
  )
}

export function AccountsCard({
  accounts,
  onHandOff,
}: {
  accounts: TeamAccount[]
  onHandOff: (account: TeamAccount) => void
}) {
  const { t } = useTranslation()
  return (
    <section className="card coding-card" aria-label={t('coding.accounts')}>
      <h3>{t('coding.accounts')}</h3>
      {accounts.length === 0 ? <p className="muted">{t('coding.noAccounts')}</p> : null}
      {accounts.length > 0 ? (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>{t('coding.account')}</th>
                <th>{t('coding.week')}</th>
                <th>{t('coding.hours')}</th>
                <th className="numeric">{t('coding.sessions')}</th>
              </tr>
            </thead>
            <tbody>
              {accounts.map((account) => {
                const long = account.usageWindows.find((usage) => usage.windowMinutes >= LONG_WINDOW_MINUTES)
                const short = account.usageWindows.find((usage) => usage.windowMinutes < LONG_WINDOW_MINUTES)
                return (
                  <tr key={account.accountKey}>
                    <td>
                      <span className="coding-account-name">
                        <Link to={accountPath(account)} title={account.accountEmail || undefined}><strong>{accountNameOf(account)}</strong></Link>
                        {(account.isUsageLow || account.usageWindows.some((usage) => usage.forecast?.isWarning)) && account.sessionCount > 0 ? (
                          <IconButton
                            size="compact"
                            className="warn"
                            icon={<HandOffIcon />}
                            label={t('coding.runsOut')}
                            accessibleLabel={`${accountNameOf(account)}: ${t('coding.runsOut')}`}
                            onClick={() => onHandOff(account)}
                          />
                        ) : null}
                      </span>
                      <span className="coding-sub muted">{account.computerNames.join(', ')}</span>
                      <ForecastSummary usage={account.usageWindows.find((usage) => usage.forecast?.isFirst)} />
                    </td>
                    <td>
                      {long ? <UsageCell window={long} isLow={account.isUsageLow} /> : null}
                    </td>
                    <td>{short ? <UsageCell window={short} isLow={short.usedPercent >= 90} /> : null}</td>
                    <td className="numeric">{account.sessionCount}</td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      ) : null}
    </section>
  )
}

export function ComputersCard({ computers }: { computers: TeamComputer[] }) {
  const { t, language } = useTranslation()
  const oneDecimal = (value: number) => value.toLocaleString(language, { maximumFractionDigits: 1 })
  return (
    <section className="card coding-card" aria-label={t('coding.computers')}>
      <h3>{t('coding.computers')}</h3>
      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>{t('coding.computer')}</th>
              <th>{t('coding.load')}</th>
              <th>{t('coding.processor')}</th>
              <th>{t('coding.memory')}</th>
              <th>{t('coding.temperature')}</th>
              <th>{t('coding.diskFree')}</th>
              <th className="numeric">{t('coding.sessions')}</th>
            </tr>
          </thead>
          <tbody>
            {computers.map((computer) => {
              const health = computer.computerHealth
              return (
                <tr key={computer.computerName}>
                  <td>
                    <strong>{computer.computerName}</strong>
                    {!computer.isAnswering ? (
                      <span className="coding-sub warn">{t('coding.notAnswering')}</span>
                    ) : computer.isProgramTooOld ? (
                      <span className="coding-sub warn">{t('coding.programTooOld')}</span>
                    ) : null}
                  </td>
                  <td>
                    {health?.loadAverage != null ? oneDecimal(health.loadAverage) : null}
                    {health && health.coreCount > 0 ? (
                      <span className="coding-sub muted">{t('coding.cores', { count: health.coreCount })}</span>
                    ) : null}
                  </td>
                  <td>
                    {health?.cpuUsedPercent != null ? (
                      <>
                        {Math.round(health.cpuUsedPercent)}%
                        <UsageMeter percent={health.cpuUsedPercent} label={t('coding.processor')} />
                      </>
                    ) : null}
                  </td>
                  <td className="nowrap">
                    {health?.memoryUsedBytes != null ? sizeText(health.memoryUsedBytes, language) : null}
                    {health?.memoryTotalBytes != null ? (
                      <span className="coding-sub muted">
                        {t('coding.of', { total: sizeText(health.memoryTotalBytes, language) })}
                      </span>
                    ) : null}
                  </td>
                  <td className="nowrap">
                    {health?.temperatureCelsius != null ? `${Math.round(health.temperatureCelsius)} °C` : null}
                  </td>
                  <td>
                    <ul className="coding-disks">
                      {(health?.disks ?? []).map((disk) => (
                        <li key={disk.mountPath}>
                          <span className="mono">{disk.mountPath}</span>
                          <span className="numeric">{sizeText(disk.freeBytes, language)}</span>
                          <span className="muted">
                            {t('coding.full', {
                              percent: Math.round(100 - (100 * disk.freeBytes) / Math.max(1, disk.totalBytes)),
                            })}
                          </span>
                        </li>
                      ))}
                    </ul>
                  </td>
                  <td className="numeric">{computer.sessionCount}</td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
    </section>
  )
}

// herdrSessionOf is a session as the question form knows one.
function herdrSessionOf(session: TeamSession): HerdrSession {
  return {
    computer: session.computerName,
    paneId: session.paneId,
    paneName: session.sessionName,
    codingAgentKind: session.codingAgentKind,
    codingSessionId: '',
    herdrSessionState: session.herdrSessionState,
    herdrAgentStatus: '',
    paneTitle: '',
    workingDirectory: session.workingDirectory,
    transcriptPath: '',
    isWatched: false,
    question: session.question,
  }
}

// TeamQuestionRow is one question of a project's list: what is asked, and the
// answers as buttons, the suggested one first among equals.
export function TeamQuestionRow({
  teamQuestion,
  isProjectNamed,
  onDone,
}: {
  teamQuestion: TeamQuestion
  isProjectNamed: boolean
  // Told whether the question was dealt with, or refused.
  onDone: (isDealtWith: boolean) => void
}) {
  const { t } = useTranslation()
  const toast = useToast()
  const { question, questionLabel } = teamQuestion
  const { draft: { isBusy, isReplying, text: replyText }, update, clear } = useQuestionDraft(question.id)
  const options =
    question.answerOptions.length > 0
      ? question.answerOptions
      : question.suggestedAnswer
        ? [question.suggestedAnswer]
        : []
  const run = async (operation: () => Promise<{ deliveryText: string }>, isPostponing = false) => {
    update({ isBusy: true })
    let isDealtWith = false
    try {
      const result = await operation()
      isDealtWith = true
      if (result.deliveryText) toast.done(result.deliveryText)
    } catch (caught) {
      toast.failure(caught, t('coding.answerFailed'))
    }
    if (isDealtWith && !isPostponing) clear()
    else update({ isBusy: false })
    onDone(isDealtWith)
  }
  const answer = (answerText: string) =>
    void run(() => runOnTeam('AnswerCodingQuestion', { question: question.id, answerText }))
  return (
    <article className="coding-question" aria-label={questionLabel}>
      <div className="coding-question-words">
        <div className="coding-question-title">
          <Markdown text={question.questionText} />
          {question.isUrgent ? <Tag value={t('coding.urgent')} tone="warn" /> : null}
        </div>
        {question.questionDetail ? (
          <div className="muted">
            <Markdown text={question.questionDetail} />
          </div>
        ) : null}
        <p className="muted coding-question-from">
          {[
            questionLabel,
            isProjectNamed ? teamQuestion.projectName : '',
            [question.askerName, question.askerComputerName].filter(Boolean).join(', '),
          ]
            .filter(Boolean)
            .map((text) => `${text} · `)
            .join('')}
          <RelativeTime value={question.createdAt} />
          {question.suggestedAnswer && question.answerOptions.length > 0
            ? ` · ${t('coding.suggested', { answer: question.suggestedAnswer })}`
            : null}
        </p>
      </div>
      <div className="coding-question-answers">
        {options.map((option) => (
          <button
            key={option}
            type="button"
            className={option === question.suggestedAnswer ? 'primary' : undefined}
            disabled={isBusy}
            onClick={() => answer(option)}
          >
            {option}
          </button>
        ))}
        <button type="button" disabled={isBusy} aria-expanded={isReplying} onClick={() => update({ isReplying: !isReplying })}>
          {t('coding.reply')}
        </button>
        <button
          type="button"
          disabled={isBusy}
          onClick={() => void run(() => runOnTeam('PostponeCodingQuestion', { question: question.id }), true)}
        >
          {t('coding.later')}
        </button>
      </div>
      {isReplying ? (
        <form
          className="coding-question-reply"
          onSubmit={(event) => {
            event.preventDefault()
            if (replyText.trim()) answer(replyText.trim())
          }}
        >
          <textarea
            disabled={isBusy}
            rows={2}
            autoFocus
            value={replyText}
            aria-label={t('coding.reply')}
            placeholder={t('herdr.typeAnswer')}
            onChange={(event) => update({ text: event.target.value })}
          />
          <button type="submit" className="primary" disabled={isBusy || !replyText.trim()}>
            {t('herdr.sendAnswer')}
          </button>
        </form>
      ) : null}
    </article>
  )
}

// ScreenQuestion is a form a session shows on its screen, which stands still
// until it is answered: an approval, a plan, a choice.
export function ScreenQuestion({ session, onDone }: { session: TeamSession; onDone: () => void }) {
  if (!session.question) return null
  return (
    <article className="coding-question on-screen" aria-label={session.sessionName}>
      <p className="muted coding-question-from">
        <Link
          to={codingPagePath({ computer: session.computerName, paneId: session.paneId })}
          state={{ hasSessionOrigin: true }}
        >
          {session.sessionName}
        </Link>
        {` · ${codingAgentName(session.codingAgentKind)} · ${session.computerName}`}
      </p>
      <HerdrQuestionAnswer session={herdrSessionOf(session)} question={session.question} onAnswered={onDone} />
    </article>
  )
}

const ATTENTION_KEYS: Record<string, Key> = {
  asking: 'coding.attention.asking',
  goal_failed: 'coding.attention.goalFailed',
  idle_with_goal: 'coding.attention.idleWithGoal',
  silent: 'coding.attention.silent',
  forgotten: 'coding.attention.forgotten',
  changes_merged: 'coding.attention.changesMerged',
}

// The agents under a session, read while they are shown.
function SessionAgents({ session }: { session: TeamSession }) {
  const { t } = useTranslation()
  const read = useVisiblePolling<HerdrSubagentsRead>(
    async () =>
      (
        await graphql<{ ReadAgentHerdrSubagents: HerdrSubagentsRead }>(HERDR_DOCUMENTS.ReadAgentHerdrSubagents, {
          computer: session.computerName,
          paneId: session.paneId,
        })
      ).ReadAgentHerdrSubagents,
    TEAM_EVERY_MS,
    sessionKeyOf(session),
  )
  if (read.data) return <HerdrSubagentsView read={read.data} />
  return read.error ? <p className="muted">{t('herdr.readFailed')}</p> : <Loading isInline />
}

// SessionProgress is how far a session says it is with its work.
function SessionProgress({ session }: { session: TeamSession }) {
  const { t, language } = useTranslation()
  if (session.progressFraction === null || session.progressFraction === undefined) return null
  const percentText = session.progressFraction.toLocaleString(language, { style: 'percent', maximumFractionDigits: 0 })
  return (
    <div
      className="coding-progress"
      title={
        session.progressReportedAt
          ? t('coding.progressSaid', { when: new Date(session.progressReportedAt).toLocaleString(language) })
          : undefined
      }
    >
      <UsageMeter percent={session.progressFraction * 100} label={t('coding.progress', { percent: percentText })} />
      <span>{percentText}</span>
      {session.progressText ? <span className="muted coding-progress-words">{session.progressText}</span> : null}
    </div>
  )
}

// The work a session gets next, or could not be given. What it is comes first:
// a name alone does not say it.
function nextWorkWords(assignment: CodingAssignment): string {
  return assignment.goalText || assignment.instructionText || assignment.taskName || assignment.paneName
}

function isWaitingWork(assignment: CodingAssignment): boolean {
  return assignment.assignmentStatus === 'waiting_for_handoff' || assignment.assignmentStatus === 'waiting_for_idle'
}

function isFailedWork(assignment: CodingAssignment): boolean {
  return assignment.assignmentStatus === 'failed' || assignment.assignmentStatus === 'retire_failed'
}

function NextWork({ assignment }: { assignment: CodingAssignment }) {
  const { t } = useTranslation()
  const text = nextWorkWords(assignment)
  if (isFailedWork(assignment)) {
    const failedText =
      assignment.assignmentStatus === 'retire_failed'
        ? t('coding.assignment.retireFailed', { session: assignment.paneName })
        : t('coding.assignment.failed', { text })
    return <span className="warn coding-next">{[failedText, assignment.failureText].filter(Boolean).join(' · ')}</span>
  }
  return (
    <span className="coding-goal coding-next" title={text}>
      {assignment.assignmentStatus === 'waiting_for_handoff'
        ? t('coding.assignment.nextAfterNote', { source: assignment.sourcePaneName, text })
        : t('coding.nextText', { text })}
    </span>
  )
}

function SessionRow({
  session,
  assignments,
  observedAt,
  onChanged,
  onAssign,
  onRetireAsked,
  onNextAsked,
}: {
  session: TeamSession
  assignments: CodingAssignment[]
  observedAt: string
  onChanged: () => void
  onAssign?: (session: TeamSession, isHandoff: boolean) => void
  onRetireAsked: (session: TeamSession) => void
  onNextAsked: (assignment: CodingAssignment) => void
}) {
  const { t, plural } = useTranslation()
  const toast = useToast()
  const [areAgentsShown, setAgentsShown] = useState(false)
  const attentionKey = ATTENTION_KEYS[session.teamAttention]
  const waitingWork = assignments.filter(isWaitingWork)
  const now = new Date(observedAt).getTime()
  const clearGoal = async () => {
    try {
      await runOnTeam('AssignCodingWork', {
        computer: session.computerName,
        pane: session.paneId,
        isGoalCleared: true,
      })
      toast.done(t('coding.goalCleared', { session: session.sessionName }))
    } catch (caught) {
      toast.failure(caught, t('coding.assignFailed'))
    }
    onChanged()
  }
  const keepOpen = async () => {
    try {
      await runOnTeam('CancelCodingAssignment', { assignmentId: session.retiringAssignmentId })
      toast.done(t('coding.keptOpen', { session: session.sessionName }))
    } catch (caught) {
      toast.failure(caught, t('coding.cancelFailed'))
    }
    onChanged()
  }
  const tone =
    session.herdrSessionState === 'working' ? 'good' : session.herdrSessionState === 'asking' ? 'warn' : undefined
  return (
    <>
      <tr className={session.isLead ? 'coding-lead' : undefined}>
        <td>
          <Link
            to={codingPagePath({ computer: session.computerName, paneId: session.paneId })}
            state={{ hasSessionOrigin: true }}
          >
            <strong>{session.sessionName}</strong>
          </Link>
          {session.isLead ? <Tag value={t('coding.lead')} /> : null}
          {session.goalText ? (
            <span className="muted coding-goal" title={session.goalText}>
              {session.goalText}
            </span>
          ) : null}
          {session.changes.length > 0 ? (
            <span className="coding-changes">
              {session.changes.map((change) => (
                <a key={change.changeUrl} href={change.changeUrl} target="_blank" rel="noreferrer">
                  {change.changeLabel}
                </a>
              ))}
            </span>
          ) : null}
          <SessionProgress session={session} />
        </td>
        <td className="coding-now">
          {session.lastAgentOpeningText || session.lastAgentText ? (
            <div className="coding-now-words">
              <Markdown text={session.lastAgentOpeningText || session.lastAgentText.split(/\n\s*\n/)[0]} />
            </div>
          ) : (
            <span className="muted">{t('coding.nothingSaid')}</span>
          )}
          {attentionKey ? (
            <div className="coding-attention">
              <span className="warn">
                {t(attentionKey)}
                {session.teamAttention === 'goal_failed' && session.goalReason ? `: ${session.goalReason}` : ''}
              </span>
            </div>
          ) : null}
          {assignments.map((assignment) => (
            <NextWork key={assignment.id} assignment={assignment} />
          ))}
        </td>
        <td>
          <Tag value={t(`herdr.state.${session.herdrSessionState}` as 'herdr.state.idle')} tone={tone} />
          {session.retiringAssignmentId ? (
            <div className="coding-attention">
              <span className="muted">{t('coding.closesOnceDone')}</span>
              <button type="button" className="compact" onClick={() => void keepOpen()}>
                {t('coding.keepOpen')}
              </button>
            </div>
          ) : null}
        </td>
        <td>
          {session.runningCommandCount > 0 ? (
            <span className="coding-sub-first">
              {plural(session.runningCommandCount, { one: 'coding.commandsOne', other: 'coding.commandsOther' })}
              {session.oldestCommandAt ? `, ${spanText(now - new Date(session.oldestCommandAt).getTime(), t)}` : null}
            </span>
          ) : null}
          {session.runningSubagentCount > 0 ? (
            <span>
              {plural(session.runningSubagentCount, { one: 'herdr.agents.countOne', other: 'herdr.agents.countOther' })}
            </span>
          ) : null}
        </td>
        <td>
          {codingAgentName(session.codingAgentKind)}
          <span className="coding-sub muted">
            {[session.computerName, session.paneName].filter(Boolean).join(', ')}
          </span>
        </td>
        <td className="shrink">
          {(onAssign ||
            session.goalText ||
            !session.isLead ||
            session.runningSubagentCount > 0 ||
            waitingWork.length > 0) &&
          !session.retiringAssignmentId ? (
            <MenuButton
              label={t('coding.sessionActions')}
              icon={<MoreIcon />}
              className="icon-button"
              render={(close) => (
                <>
                  {waitingWork.map((assignment) => (
                    <button
                      key={assignment.id}
                      type="button"
                      role="menuitem"
                      onClick={() => {
                        close()
                        onNextAsked(assignment)
                      }}
                    >
                      {waitingWork.length > 1
                        ? t('coding.nextText', { text: assignment.taskName || nextWorkWords(assignment) })
                        : t('coding.whatIsNext')}
                    </button>
                  ))}
                  {onAssign ? (
                    <button
                      type="button"
                      role="menuitem"
                      onClick={() => {
                        close()
                        onAssign(session, false)
                      }}
                    >
                      {t('coding.giveWork')}
                    </button>
                  ) : null}
                  {onAssign ? (
                    <button
                      type="button"
                      role="menuitem"
                      onClick={() => {
                        close()
                        onAssign(session, true)
                      }}
                    >
                      {t('coding.handOff')}
                    </button>
                  ) : null}
                  {session.goalText ? (
                    <button
                      type="button"
                      role="menuitem"
                      onClick={() => {
                        close()
                        void clearGoal()
                      }}
                    >
                      {t('coding.clearGoal')}
                    </button>
                  ) : null}
                  {!session.isLead ? (
                    <button
                      type="button"
                      role="menuitem"
                      onClick={() => {
                        close()
                        onRetireAsked(session)
                      }}
                    >
                      {t('coding.retire')}
                    </button>
                  ) : null}
                  {session.runningSubagentCount > 0 ? (
                    <button
                      type="button"
                      role="menuitem"
                      onClick={() => {
                        close()
                        setAgentsShown(!areAgentsShown)
                      }}
                    >
                      {t(areAgentsShown ? 'coding.hideAgents' : 'coding.showAgents')}
                    </button>
                  ) : null}
                </>
              )}
            />
          ) : null}
        </td>
      </tr>
      {areAgentsShown ? (
        <tr className="coding-agents-row">
          <td colSpan={6}>
            <SessionAgents session={session} />
          </td>
        </tr>
      ) : null}
    </>
  )
}

// SessionsTable is who does what: each session's task, its last words, what
// it runs, and where.
export function SessionsTable({
  sessions,
  assignments = [],
  observedAt,
  onChanged,
  onAssign,
}: {
  sessions: TeamSession[]
  assignments?: CodingAssignment[]
  observedAt: string
  onChanged: () => void
  onAssign?: (session: TeamSession, isHandoff: boolean) => void
}) {
  const { t } = useTranslation()
  const toast = useToast()
  const [retireSession, setRetireSession] = useState<TeamSession | null>(null)
  const [nextAssignment, setNextAssignment] = useState<CodingAssignment | null>(null)
  const openAssignments = assignments.filter((assignment) => isWaitingWork(assignment) || isFailedWork(assignment))
  const takeBack = async (assignment: CodingAssignment) => {
    setNextAssignment(null)
    try {
      await runOnTeam('CancelCodingAssignment', { assignmentId: assignment.id })
      toast.done(t('coding.takenBack'))
    } catch (caught) {
      toast.failure(caught, t('coding.cancelFailed'))
    }
    onChanged()
  }
  const retire = async () => {
    if (!retireSession) return
    const session = retireSession
    setRetireSession(null)
    try {
      await runOnTeam('RetireCodingSession', { computer: session.computerName, pane: session.paneId })
      toast.done(t('coding.retiring', { session: session.sessionName }))
    } catch (caught) {
      toast.failure(caught, t('coding.retireFailed'))
    }
    onChanged()
  }
  if (sessions.length === 0) return <p className="muted coding-none">{t('coding.noSessions')}</p>
  return (
    <>
      <div className="table-wrap">
        <table className="coding-sessions">
          <thead>
            <tr>
              <th>{t('coding.task')}</th>
              <th>{t('coding.now')}</th>
              <th>{t('coding.state')}</th>
              <th>{t('coding.running')}</th>
              <th>{t('coding.where')}</th>
              <th className="shrink">
                <span className="visually-hidden">{t('coding.sessionActions')}</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {sessions.map((session) => (
              <SessionRow
                key={sessionKeyOf(session)}
                session={session}
                observedAt={observedAt}
                assignments={openAssignments.filter((assignment) => sessionKeyOf(assignment) === sessionKeyOf(session))}
                onChanged={onChanged}
                onAssign={onAssign}
                onRetireAsked={setRetireSession}
                onNextAsked={setNextAssignment}
              />
            ))}
          </tbody>
        </table>
      </div>
      {retireSession ? (
        <ConfirmDialog
          title={t('coding.retireTitle', { session: retireSession.sessionName })}
          body={t('coding.retireBody')}
          confirmLabel={t('coding.retire')}
          destructive={false}
          onConfirm={() => void retire()}
          onClose={() => setRetireSession(null)}
        />
      ) : null}
      {nextAssignment ? (
        <FormDialog
          title={nextAssignment.taskName || t('coding.whatIsNext')}
          submitLabel={t('coding.takeBack')}
          closeLabel={t('common.close')}
          onSubmit={() => void takeBack(nextAssignment)}
          onClose={() => setNextAssignment(null)}
        >
          {[nextAssignment.goalText, nextAssignment.instructionText].filter(Boolean).map((text) => (
            <p key={text} className="coding-next-text">
              {text}
            </p>
          ))}
        </FormDialog>
      ) : null}
    </>
  )
}

// projectCountsText is a project's size in a line: its sessions, how many
// work, how many need a look.
export function projectCountsText(
  sessions: TeamSession[],
  { t, plural }: Pick<Translation, 't' | 'plural'>,
): { countsText: string; attentionText: string } {
  const workingCount = sessions.filter((session) => session.herdrSessionState === 'working').length
  const attentionCount = sessions.filter((session) => session.teamAttention !== '').length
  return {
    countsText: [
      plural(sessions.length, { one: 'herdr.sessionCountOne', other: 'herdr.sessionCountOther' }),
      workingCount > 0 ? t('herdr.workingCount', { count: workingCount }) : '',
    ]
      .filter(Boolean)
      .join(' · '),
    attentionText:
      attentionCount > 0 ? plural(attentionCount, { one: 'coding.needLookOne', other: 'coding.needLookOther' }) : '',
  }
}

// FactRows are figures a project's own sessions published, shown as they are.
export function FactRows({ factRows }: { factRows: TeamFactRow[] }) {
  if (factRows.length === 0) return null
  return (
    <dl className="coding-facts">
      {factRows.map((row) => (
        <div key={row.factLabel}>
          <dt>{row.factLabel}</dt>
          <dd>{row.factValue}</dd>
        </div>
      ))}
    </dl>
  )
}

// CodingLoading stands where the Coding page's cards will be until the first
// answer: their outlines, so that nothing jumps when they are filled.
export function CodingLoading({ hasOverview }: { hasOverview?: boolean }) {
  const { t } = useTranslation()
  const outline = (lineCount: number) => (
    <section className="card coding-card coding-outline" aria-hidden="true">
      {Array.from({ length: lineCount }, (_, index) => (
        <span key={index} />
      ))}
    </section>
  )
  return (
    <div role="status" aria-label={t('common.loading')}>
      {hasOverview ? (
        <div className="coding-status-overviews">
          {outline(4)}
          {outline(4)}
        </div>
      ) : null}
      {outline(6)}
      {hasOverview ? null : outline(4)}
    </div>
  )
}
