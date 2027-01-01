import { Route, Routes } from 'react-router-dom'

import { CodingTeamPage, CodingAccountsPage, CodingComputersPage } from '../pages/codingTeam'
import { CodingProjectPage } from '../pages/codingProject'
import { CodingPage } from '../pages/coding'
import { FeedLayoutContent, type FeedLayout } from '../components/feedLayouts'

const now = new Date()
const since = new Date(now.getTime() - 60 * 60_000).toISOString()
const later = new Date(now.getTime() + 60 * 60_000).toISOString()
const samples = Array.from({ length: 30 }, (_, index) => ({
  sampledAt: new Date(now.getTime() - (29 - index) * 2 * 60_000).toISOString(),
  cpuUsedPercent: 25 + Math.round(Math.sin(index / 3) * 12),
}))
const session = (name: string, state: string, progress: number) => ({
  computerName: 'desk', paneId: `workspace:${name}`, paneName: name, codingAgentKind: 'codex',
  herdrSessionState: state, workingDirectory: '/invented/work', repositoryUrl: '', accountKey: 'account',
  sessionName: name, isLead: false, goalText: '', codingGoalState: '', goalReason: '',
  lastAgentText: '', lastAgentOpeningText: '', changes: [], runningCommandCount: 0,
  runningSubagentCount: 0, teamAttention: '', progressFraction: progress, progressText: 'moving the frame',
  retiringAssignmentId: '', question: null,
})
const project = (id: string, name: string, progress: number | null, headline: string, steps: object[], isPaused = false) => ({
  project: {
    id, projectName: name, projectKey: name.toLowerCase(), sessionMatches: [],
    leadComputerName: 'desk', leadPaneId: 'workspace:lead', isLeadKeptRunning: false,
    questionAsker: 'lead', questionsShownMost: 2, commonQuestions: [], statusUpdateMinutes: 60,
    commandPromptPolicy: 'ask', isAskingBeforeDelete: true, isAskingBeforeSudoOrForcePush: true,
    factRows: [], headlineText: headline, projectSteps: steps, nextText: 'the lights, about 2 h',
    pictureAttachmentId: '', reportedAt: now.toISOString(),
  },
  sessions: [{ ...session('Lead', 'working', 0.6), isLead: true },
    session('Greenhouse', 'working', 0.35), session('Paths', 'working', 0.9), session('Pond', 'working', 0.8)],
  projectFolders: [], isLeadMissing: false, workingSessionCount: 4, attentionCount: 1,
  shownQuestions: id === 'garden' ? [{ questionLabel: 'G-1', projectName: name, question: {
    id: 'question-1', questionText: 'Keep the old gate, or order a new one?', questionDetail: '',
    suggestedAnswer: 'Order a new one', answerOptions: ['Order a new one', 'Keep it'],
    isUrgent: false, askerName: 'Lead', askerComputerName: 'desk', createdAt: now.toISOString(),
  } }] : [], laterQuestionCount: 0,
  progressFraction: progress, progressChange: id === 'garden' ? 0.18 : null,
  changeSinceAt: since, isPaused, pausedUntil: isPaused ? later : null,
  changeCounts: id === 'garden' ? { mergedTodayCount: 4, openCount: 2, failingCount: 1 }
    : { mergedTodayCount: 0, openCount: 1, failingCount: 0 },
  pictureUrl: id === 'garden' ? '/assets/demo-garden.svg' : '',
})
const ago = (hours: number) => new Date(now.getTime() - hours * 60 * 60_000).toISOString()
const work = (state: string, itemNumber: number, title: string, hours: number, sessionName = '', more: object = {}) => ({
  teamWorkState: state, itemLabel: `#${itemNumber}`, itemTitle: title, itemUrl: `https://git.example.com/garden/${itemNumber}`,
  isChange: state !== 'not_started', isDraft: false, hasConflict: false, changeChecksState: '',
  updatedAt: ago(hours), mergedAt: state === 'merged' ? ago(hours) : null,
  sessionName, computerName: sessionName ? 'desk' : '', paneId: sessionName ? `workspace:${sessionName}` : '', ...more,
})
const workItems = [
  work('merged', 41, 'The paths are laid and open', 0.4, 'Paths'),
  work('merged', 39, 'The pond keeps its water through a dry week, and says so when it is low', 3, 'Pond'),
  work('merged', 38, 'Seed list for spring', 26),
  work('merging', 44, 'Lamps along the main path', 0.1, 'Paths', { changeChecksState: 'running' }),
  work('open', 43, 'Move the greenhouse to the sunny side', 1, 'Greenhouse', { isDraft: true, changeChecksState: 'failed', hasConflict: true }),
  work('open', 42, 'A bench by the pond', 5, 'Pond', { changeChecksState: 'passed' }),
  work('in_work', 36, 'Water the beds before sunrise', 8, 'Greenhouse'),
  ...Array.from({ length: 10 }, (_, index) => work('not_started', 20 + index, `Bed ${index + 1}: choose what grows there`, 30 + index * 40)),
]
const garden = project('garden', 'Garden', 0.6,
  'Paths are laid. The greenhouse is moving, and the gate waits for you.', [
    { stepLabel: 'Paths', stepState: 'done' }, { stepLabel: 'Pond', stepState: 'done' },
    { stepLabel: 'Gate', stepState: 'waiting_for_person' }, { stepLabel: 'Greenhouse', stepState: 'in_progress' },
    { stepLabel: 'Lights', stepState: 'not_started' },
  ])
// It did other work before, so new work asks how it starts.
garden.sessions[1].lastAgentText = 'The frame stands, and the glass is in.'
const kitchen = project('kitchen', 'Kitchen', null, '', [])
kitchen.sessions = []
kitchen.shownQuestions = []
const workshop = project('workshop', 'Workshop', 0.72,
  'The second bench waits for a test.', [
    { stepLabel: 'First bench', stepState: 'done' }, { stepLabel: 'Second bench', stepState: 'in_progress' },
    { stepLabel: 'Saw', stepState: 'not_started' },
  ], true)
const assignment = (paneName: string, assignmentStatus: string, taskName: string, goalText: string, more: object = {}) => ({
  id: `assignment-${paneName}`, computerName: 'desk', paneId: `workspace:${paneName}`, paneName, taskName, goalText,
  instructionText: 'Start with the bed at the wall, then the long one. Say what you need before you order it.',
  sourcePaneName: '', assignmentStatus, failureText: '', createdAt: ago(0.2), ...more,
})
const assignments = [
  assignment('Greenhouse', 'waiting_for_idle', 'Autumn beds',
    'Plant the garlic and the winter onions before the first frost, and cover the beds that stay empty.'),
  assignment('Paths', 'waiting_for_handoff', 'Lamps', 'Every path has light after sunset, without a cable across the grass.',
    { sourcePaneName: 'Pond' }),
  assignment('Pond', 'failed', 'A quieter pump', 'The pump cannot be heard from the bench.',
    { failureText: 'The session is gone.' }),
]
const team = {
  observedAt: now.toISOString(), waitingQuestionCount: 1,
  accounts: [
    { accountKey: 'grok-desk', codingAgentKind: 'grok', accountEmail: '', organizationName: '',
      planName: '', computerNames: ['desk'], sessionCount: 1, usageWindows: [], isUsageLow: false, isUsedUp: false, usedUpUntil: null },
    { accountKey: 'account', codingAgentKind: 'claude', accountEmail: '', organizationName: '',
      planName: 'Max', computerNames: ['desk'], sessionCount: 5, usageWindows: [
        { windowMinutes: 10080, usedPercent: 78, hasReset: false, resetsAt: later },
        { windowMinutes: 300, usedPercent: 95, hasReset: false, resetsAt: later },
      ], isUsageLow: true, isUsedUp: false, usedUpUntil: null },
    { accountKey: 'account-2', codingAgentKind: 'codex', accountEmail: '', organizationName: '',
      planName: 'Pro', computerNames: ['laptop'], sessionCount: 2, usageWindows: [
        { windowMinutes: 10080, usedPercent: 42, hasReset: false, resetsAt: later },
        { windowMinutes: 300, usedPercent: 56, hasReset: false, resetsAt: later },
      ], isUsageLow: false, isUsedUp: false, usedUpUntil: null },
    { accountKey: 'account-3', codingAgentKind: 'claude', accountEmail: '', organizationName: '',
      planName: 'home', computerNames: ['tower'], sessionCount: 1, usageWindows: [
        { windowMinutes: 10080, usedPercent: 26, hasReset: false, resetsAt: later },
        { windowMinutes: 300, usedPercent: 18, hasReset: false, resetsAt: later },
      ], isUsageLow: false, isUsedUp: false, usedUpUntil: null },
    { accountKey: 'account-4', codingAgentKind: 'codex', accountEmail: '', organizationName: '',
      planName: 'team', computerNames: ['attic'], sessionCount: 1, usageWindows: [
        { windowMinutes: 10080, usedPercent: 55, hasReset: false, resetsAt: later },
        { windowMinutes: 300, usedPercent: 31, hasReset: false, resetsAt: later },
      ], isUsageLow: false, isUsedUp: false, usedUpUntil: null },
    { accountKey: 'account-5', codingAgentKind: 'claude', accountEmail: '', organizationName: '',
      planName: 'lab', computerNames: ['laptop'], sessionCount: 1, usageWindows: [
        { windowMinutes: 10080, usedPercent: 7, hasReset: false, resetsAt: later },
        { windowMinutes: 300, usedPercent: 4, hasReset: false, resetsAt: later },
      ], isUsageLow: false, isUsedUp: false, usedUpUntil: null },
  ],
  computers: [
    { computerName: 'desk', sessionCount: 4, workingSessionCount: 3, isProgramTooOld: false, isAnswering: true,
      computerHealth: { loadAverage: 2, coreCount: 8, cpuUsedPercent: 34, memoryUsedBytes: 7, memoryTotalBytes: 16,
        temperatureCelsius: 58, disks: [] }, computerSamples: samples },
    { computerName: 'laptop', sessionCount: 0, workingSessionCount: 0, isProgramTooOld: false, isAnswering: true,
      computerHealth: { loadAverage: 1, coreCount: 8, cpuUsedPercent: 33, memoryUsedBytes: 5, memoryTotalBytes: 16,
        temperatureCelsius: 63, disks: [] }, computerSamples: samples.map((sample, index) => ({ ...sample, cpuUsedPercent: 28 + Math.round(Math.sin(index / 4) * 10) })) },
    { computerName: 'tower', sessionCount: 1, workingSessionCount: 1, isProgramTooOld: false, isAnswering: true,
      computerHealth: { loadAverage: 5, coreCount: 8, cpuUsedPercent: 73, memoryUsedBytes: 9, memoryTotalBytes: 16,
        temperatureCelsius: 74, disks: [] }, computerSamples: samples.map((sample, index) => ({ ...sample, cpuUsedPercent: 68 + Math.round(Math.sin(index / 5) * 9) })) },
    { computerName: 'attic', sessionCount: 1, workingSessionCount: 1, isProgramTooOld: false, isAnswering: true,
      computerHealth: { loadAverage: 1, coreCount: 8, cpuUsedPercent: 9, memoryUsedBytes: 4, memoryTotalBytes: 16,
        temperatureCelsius: 41, disks: [] }, computerSamples: samples.map((sample, index) => ({ ...sample, cpuUsedPercent: 9 + Math.round(Math.sin(index / 6) * 4) })) },
    { computerName: 'spare', sessionCount: 0, workingSessionCount: 0, isProgramTooOld: false, isAnswering: false,
      computerHealth: null, computerSamples: [] },
  ],
  projects: [garden, kitchen, workshop], otherSessions: [], suggestedProjects: [], assignments,
}
const herdrSession = {
  computer: 'desk', paneId: 'workspace:Greenhouse', paneName: 'Garden / Greenhouse', codingAgentKind: 'codex',
  codingSessionId: 'invented-session', herdrSessionState: 'working', herdrAgentStatus: 'working',
  paneTitle: 'Greenhouse', workingDirectory: '/invented/work', transcriptPath: '/invented/transcript',
  isWatched: false, workspaceId: 'workspace', workspaceLabel: 'Garden', workspaceNumber: 1,
  tabId: 'tab', tabLabel: 'Greenhouse', tabNumber: 1, isTabFocused: true,
}

const halfHour = 30 * 60_000
const activityStart = new Date((Math.floor(now.getTime() / halfHour) - 48) * halfHour)
const firstHour = activityStart.getTime() - activityStart.getMinutes() * 60_000
const titles = ['Keep the pond filter running at night', 'Seed list for spring', 'Fix the gate latch',
  'Label the greenhouse beds', 'Quieter pump']
const mergedItems = [2, 3, 1, 2, 4, 1, 0, 2, 3, 1, 0, 0, 1, 2, 0, 3, 4, 2, 5, 2, 1, 3, 2, 1].flatMap((mergeCount, index) =>
  Array.from({ length: mergeCount }, (_, offset) => {
    const itemNumber = 100 + index * 5 + offset
    const mergedAt = new Date(firstHour + (index * 60 + 59 - offset * 5) * 60_000)
    return {
      itemLabel: `#${itemNumber}`, itemTitle: titles[offset], itemUrl: `https://git.example.com/garden/${itemNumber}`,
      mergedAt: new Date(Math.min(mergedAt.getTime(), now.getTime())).toISOString(),
    }
  }))
const activity = {
  activityStartsAt: activityStart.toISOString(), activityStepMinutes: 30,
  workingSessionCounts: [5, 5, 5.5, 6, 6, 4.5, 4, 4, 4.5, 5, 5.5, 3.5, 2, 2, 3, 4, 5, 5.5, 5, 4.5, 4, 3, 1.5, 1, 1,
    1.5, 3, 4.5, 5, 6, 6.5, 7, 6.5, 5.5, 5, 4.5, 5, 6, 6.5, 6, 5, 4, 4.5, 5.5, 6, 6.5, 6, 5.5, 6],
  mergedAts: mergedItems.map((item) => item.mergedAt), mergedItems,
}

const originalFetch = window.fetch.bind(window)
window.fetch = async (input, options) => {
  if (input !== '/api/v1/graphql' || !options?.body) return originalFetch(input, options)
  const request = JSON.parse(String(options.body)) as { query: string }
  const query = request.query
  let data: Record<string, unknown> = {}
  if (query.includes('GetCodingTeam')) data = { GetCodingTeam: team }
  else if (query.includes('GetCodingProject')) data = { GetCodingProject: {
    teamProject: garden, sinceAt: since, workItems, workFailures: [], isWorkTruncated: false,
    metGoalSessionNames: [], answeredPromptCount: 0,
    activity,
  } }
  else if (query.includes('ListAgentHerdrSessions')) data = { ListAgentHerdrSessions: {
    computerNames: ['desk'], failedComputerNames: [], shownQuestionCount: 0,
    sessions: [herdrSession],
  } }
  else if (query.includes('ReadAgentHerdrScreen')) data = { ReadAgentHerdrScreen: {
    herdrSession, screenText: 'Garden / Greenhouse\n\nWorking on the frame\n> ',
  } }
  else if (query.includes('ReadAgentHerdrSession')) data = { ReadAgentHerdrSession: {
    herdrSession, turns: [], isTruncated: false, nextOffset: 0,
  } }
  else if (query.includes('MarkCodingProjectLooked')) data = { MarkCodingProjectLooked: true }
  return new Response(JSON.stringify({ data }), { status: 200, headers: { 'Content-Type': 'application/json' } })
}

const feedLayout: FeedLayout = { kind: 'project', project: {
  projectId: 'garden', projectName: 'Garden', progressFraction: 0.6, progressChange: 0.18,
  changeSinceAt: since, headlineText: garden.project.headlineText,
  projectSteps: garden.project.projectSteps as { stepLabel: string; stepState: string }[],
  nextText: garden.project.nextText,
  finishedItems: [{ itemLabel: '#41', itemTitle: 'The paths are laid and open', itemUrl: '' }],
  finishedCount: 2, activity,
  question: { questionId: 'question-1', questionLabel: 'G-1',
    questionText: 'Keep the old gate, or order a new one?',
    suggestedAnswer: 'Order a new one', answerOptions: ['Order a new one', 'Keep it'] },
} }

export function ProjectStatusDemo() {
  return <main className="content coding-status-demo">
    <Routes>
      <Route path="/coding" element={<CodingTeamPage />} />
      <Route path="/coding/accounts" element={<CodingAccountsPage />} />
      <Route path="/coding/computers" element={<CodingComputersPage />} />
      <Route path="/coding/projects/:projectId" element={<CodingProjectPage />} />
      <Route path="/coding/sessions" element={<CodingPage />} />
      <Route path="/feed" element={<article className="card feed-card"><div className="feed-content">
        <p className="muted">Coding · Garden</p><FeedLayoutContent layout={feedLayout} postedAt={now.toISOString()}
          cardMedia={[{ mediaKey: 'garden-picture', feedMediaKind: 'file', imageUrl: '/assets/demo-garden.svg',
            videoUrl: '', linkUrl: '', siteName: '', mediaCaption: 'How the garden looks now',
            widthPixels: 800, heightPixels: 360, listRowIndex: null,
            fileUrl: '/assets/demo-garden.svg', fileName: 'garden.svg' }]} />
      </div></article>} />
    </Routes>
  </main>
}
