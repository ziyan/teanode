import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { MemoryRouter, Route, Routes } from 'react-router-dom'

import { graphql } from '../api'
import {
  CODING_TEAM_DOCUMENTS,
  SessionsTable,
  visibleAccounts,
  type CodingAssignment,
  type CodingProject,
  type CodingProjectRead,
  type CodingTeam,
  type CodingSuggestion,
  type TeamProject,
  type TeamSession,
  type TeamWorkItem,
} from '../components/codingTeam'
import { OPEN_CODING_SESSION_DOCUMENT } from '../components/herdrSessions'
import { AssignWorkDialog } from '../components/codingTeamDialogs'
import { forgetCodingProjectCache, rememberCodingProject } from '../components/codingProjectCache'
import { ToastProvider } from '../components/toast'
import { TranslationProvider } from '../i18n/i18n'
import { CodingProjectPage } from './codingProject'
import { CodingAccountsPage, CodingTeamPage } from './codingTeam'

vi.mock('../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api')>()),
  graphql: vi.fn(),
}))
const execute = vi.mocked(graphql)

const NOW = '2026-05-04T12:00:00Z'

function sessionOf(fields: Partial<TeamSession>): TeamSession {
  return {
    computerName: 'maple',
    paneId: 'w1:p1',
    paneName: 'garden · 1',
    codingAgentKind: 'claude',
    herdrSessionState: 'working',
    workingDirectory: '~/garden',
    repositoryUrl: '',
    accountKey: 'one',
    sessionName: 'Garden lead',
    isLead: false,
    goalText: '',
    codingGoalState: '',
    goalReason: '',
    lastAgentText: '',
    lastAgentOpeningText: '',
    changes: [],
    runningCommandCount: 0,
    runningSubagentCount: 0,
    teamAttention: '',
    ...fields,
  }
}

const project: CodingProject = {
  id: 'project-1',
  projectName: 'Garden',
  projectKey: 'GAR',
  sessionMatches: ['example/garden'],
  leadComputerName: 'maple',
  leadPaneId: 'w1:p1',
  isLeadKeptRunning: false,
  questionAsker: 'lead',
  questionsShownMost: 1,
  commonQuestions: ["What's left?"],
  statusUpdateMinutes: 0,
  leadMessageMinutes: 10,
  commandPromptPolicy: 'ask',
  isAskingBeforeDelete: true,
  isAskingBeforeSudoOrForcePush: true,
  factRows: [{ factLabel: 'Beds planted', factValue: '7 of 9' }],
}

const teamProject: TeamProject = {
  project,
  sessions: [
    sessionOf({
      isLead: true,
      lastAgentText: 'Two beds are left.',
      lastAgentOpeningText: 'Two beds are left.',
      progressFraction: 0.6,
      progressText: 'Raking the third bed',
    }),
  ],
  projectFolders: [
    { computerName: 'maple', workingDirectory: '~/garden', sessionCount: 2 },
    { computerName: 'birch', workingDirectory: '~/garden', sessionCount: 1 },
  ],
  isLeadMissing: false,
  workingSessionCount: 1,
  attentionCount: 0,
  shownQuestions: [
    {
      questionLabel: 'GAR-4',
      projectName: 'Garden',
      question: {
        id: 'question-4',
        questionText: 'Water on rainy days?',
        questionDetail: '',
        suggestedAnswer: 'No',
        answerOptions: ['Yes', 'No'],
        isUrgent: false,
        askerName: 'Garden lead',
        askerComputerName: 'maple',
        createdAt: NOW,
      },
    },
  ],
  laterQuestionCount: 2,
}

const team: CodingTeam = {
  observedAt: NOW,
  accounts: [
    {
      accountKey: 'one',
      codingAgentKind: 'claude',
      accountEmail: 'robin@example.com',
      organizationName: '',
      planName: 'max',
      computerNames: ['maple'],
      sessionCount: 1,
      usageWindows: [{ windowMinutes: 10080, usedPercent: 94, resetsAt: NOW, hasReset: false }],
      isUsageLow: true,
    },
  ],
  computers: [
    { computerName: 'maple', sessionCount: 1, workingSessionCount: 1, isProgramTooOld: false, isAnswering: true },
  ],
  projects: [teamProject],
  otherSessions: [],
  suggestedProjects: [],
  assignments: [],
  waitingQuestionCount: 3,
}

it('keeps old usage and stops without windows, hiding only accounts with no usage', () => {
  const unknown = { ...team.accounts[0], usageWindows: [], isUsageLow: false }
  const known = { ...unknown, usageWindows: [{ windowMinutes: 300, usedPercent: 0, resetsAt: NOW, hasReset: true }] }
  const stopped = { ...unknown, isUsedUp: true }
  const timed = { ...unknown, usedUpUntil: NOW }
  expect(visibleAccounts([unknown])).toEqual([])
  expect(visibleAccounts([unknown, known, stopped, timed])).toEqual([known, stopped, timed])
})

const projectSettings = {
  accountChoices: [{ accountKey: 'one', accountLabel: 'Orchard' }, { accountKey: 'two', accountLabel: 'Atrium' }],
  allowedAccountKeys: ['one'],
  freshStartNotice: 'Finish the background tasks first.',
  suggestions: [],
}
const move: CodingSuggestion = {
  suggestionId: 'move', suggestionKind: 'move', accountLabel: 'Orchard', targetAccountLabel: 'Atrium',
  computerName: 'birch', codingAgentKind: 'codex', sessionNames: ['Gate', 'Lead'], waitingNames: ['Paths'],
  pausedNames: ['Pond'], isUrgent: true, isUsedUp: false, projectedAt: NOW, resetsAt: NOW,
  targetProjectedPercent: 86, targetResetsAt: NOW, workingCount: 2, idleCount: 1, openChangeCount: 3,
  waitingCount: 4, usedPercent: 95, cpuUsedPercent: 33, memoryUsedPercent: 42, diskFreeGb: 80,
}
let suggestions: CodingSuggestion[]

const answered: { document: string; variables: Record<string, unknown> }[] = []
let teamAnswered: CodingTeam

beforeEach(() => {
  forgetCodingProjectCache()
  answered.length = 0
  teamAnswered = team
  suggestions = []
  execute.mockReset()
  execute.mockImplementation(async (document: string, variables: Record<string, unknown> = {}) => {
    answered.push({ document, variables })
    if (document === OPEN_CODING_SESSION_DOCUMENT) {
      return { OpenCodingSession: { computer: 'maple', paneId: 'w1:p9', paneName: 'garden, tab 9' } } as never
    }
    const operation = Object.entries(CODING_TEAM_DOCUMENTS).find((entry) => entry[1] === document)?.[0] ?? ''
    const answers: Record<string, unknown> = {
      GetCodingTeam: teamAnswered,
      SaveCodingProject: project,
      ApplyCodingSuggestion: true,
      FreshStartCodingLead: 'Queued for the lead.',
      CodingAccountSettings: projectSettings,
      GetCodingAccount: teamAnswered.accounts.find((account) => account.accountKey === variables.accountKey),
      CodingLeadInbox: {
        teamProject,
        leadMessages: [
          { id: 'paths', senderName: 'Paths', messageText: 'Open the gate.', createdAt: NOW, toldAt: null, isUrgent: false },
          { id: 'lights', senderName: 'Lights', messageText: 'The lamps are ready.', createdAt: NOW, toldAt: NOW, isUrgent: true },
        ],
      },
      GetCodingProject: {
        ...projectSettings,
        suggestions,
        teamProject,
        sinceAt: '2026-05-04T08:00:00Z',
        workItems: [
          {
            teamWorkState: 'open',
            itemLabel: '#12',
            itemTitle: 'Plant the last beds',
            itemUrl: 'https://git.example.com/garden/12',
            isChange: true,
            isDraft: true,
            hasConflict: false,
            changeChecksState: 'failed',
            sessionName: '',
            computerName: '',
          },
          {
            teamWorkState: 'open', itemLabel: '#13', itemTitle: 'Plant the herbs',
            itemUrl: 'https://git.example.com/garden/13', isChange: true, isDraft: true, hasConflict: false,
            changeChecksState: 'passed', readyCommit: 'a7'.repeat(20), proofText: 'The soil drains.',
            sessionName: '', computerName: '',
          },
        ],
        workFailures: [],
        isWorkTruncated: false,
        metGoalSessionNames: [],
        answeredPromptCount: 0,
        leadWaitingCount: 1,
      },
      MarkCodingProjectLooked: true,
      AnswerCodingQuestion: { question: null, nextQuestion: null, waitingCount: 2, deliveryText: 'Told the lead' },
      AskCodingLead: { herdrSessionState: 'working' },
      RetireCodingSession: { id: 'assignment-1', assignmentStatus: 'waiting_to_retire' },
      CancelCodingAssignment: { id: 'assignment-1' },
    }
    return { [operation]: answers[operation] } as never
  })
})
afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

function open(path: string) {
  render(
    <TranslationProvider>
      <ToastProvider>
        <MemoryRouter initialEntries={[path]}>
          <Routes>
            <Route path="/coding" element={<CodingTeamPage />} />
            <Route path="/coding/accounts" element={<CodingAccountsPage />} />
            <Route path="/coding/projects/:projectId" element={<CodingProjectPage />} />
          </Routes>
        </MemoryRouter>
      </ToastProvider>
    </TranslationProvider>,
  )
}

const sent = (operation: keyof typeof CODING_TEAM_DOCUMENTS) =>
  answered.filter((each) => each.document === CODING_TEAM_DOCUMENTS[operation]).map((each) => each.variables)

it('answers a waiting question with one press and reads the team again', async () => {
  open('/coding')
  const question = await screen.findByRole('article', { name: 'GAR-4' })
  expect(screen.getByText(/2 more later/)).toBeTruthy()
  const readCount = sent('GetCodingTeam').length
  fireEvent.click(within(question).getByRole('button', { name: 'No' }))
  await waitFor(() => expect(sent('AnswerCodingQuestion')).toEqual([{ question: 'question-4', answerText: 'No' }]))
  await waitFor(() => expect(sent('GetCodingTeam').length).toBeGreaterThan(readCount))
})

it('says which account runs out, with the plan as its tool names it', async () => {
  open('/coding')
  expect(await screen.findByText('Claude Code')).toBeTruthy()
  expect(screen.getByRole('img', { name: 'Runs out soon. Hand off a session' })).toBeTruthy()
  expect(screen.getByRole('link', { name: 'All accounts' }).getAttribute('href')).toBe('/coding/accounts')
  expect(screen.getByRole('link', { name: 'All computers' }).getAttribute('href')).toBe('/coding/computers')
})

it('leads to the project, to each session, and to all sessions one by one', async () => {
  open('/coding')
  expect(await screen.findByRole('button', { name: 'Garden' })).toBeTruthy()
  expect(screen.getByRole('link', { name: /All sessions/ }).getAttribute('href')).toBe('/coding/sessions')
})

it('shows only working sessions in a project card and counts those left over', async () => {
  teamAnswered = {
    ...team,
    projects: [
      {
        ...teamProject,
        sessions: [
          teamProject.sessions[0],
          sessionOf({ paneId: 'idle-1', sessionName: 'Idle one', herdrSessionState: 'idle' }),
          sessionOf({ paneId: 'working-1', sessionName: 'Working one' }),
          sessionOf({ paneId: 'idle-2', sessionName: 'Idle two', herdrSessionState: 'idle' }),
          sessionOf({ paneId: 'working-2', sessionName: 'Working two' }),
          sessionOf({ paneId: 'working-3', sessionName: 'Working three' }),
          sessionOf({ paneId: 'working-4', sessionName: 'Working four' }),
        ],
      },
    ],
  }
  open('/coding')
  const card = await screen.findByRole('region', { name: 'Garden' })
  expect(within(card).getByRole('button', { name: /Working one/ })).toBeTruthy()
  expect(within(card).getByRole('button', { name: /Working two/ })).toBeTruthy()
  expect(within(card).getByRole('button', { name: /Working three/ })).toBeTruthy()
  expect(within(card).queryByRole('button', { name: /Working four/ })).toBeNull()
  expect(within(card).queryByRole('button', { name: /Idle one/ })).toBeNull()
  expect(within(card).getByText('3 more sessions, 1 working')).toBeTruthy()
})

it('offers a first project where there is none', async () => {
  teamAnswered = { ...team, projects: [], otherSessions: teamProject.sessions }
  open('/coding')
  fireEvent.click(await screen.findByRole('button', { name: 'Page actions' }))
  expect(screen.getByRole('menuitem', { name: 'New project' })).toBeTruthy()
  expect(screen.getByRole('link', { name: 'Garden lead' })).toBeTruthy()
})

it('makes a project of the sessions that share a repository', async () => {
  teamAnswered = {
    ...team,
    otherSessions: teamProject.sessions,
    suggestedProjects: [{ projectName: 'pantry', repositoryMatch: 'github.com/example/pantry', sessionCount: 2 }],
  }
  open('/coding')
  expect(await screen.findByText('2 sessions work on github.com/example/pantry.')).toBeTruthy()
  fireEvent.click(screen.getByRole('button', { name: 'Make pantry a project' }))
  const dialog = await screen.findByRole('dialog')
  const written = [...dialog.querySelectorAll<HTMLInputElement | HTMLTextAreaElement>('input, textarea')].map(
    (field) => field.value,
  )
  expect(written).toContain('pantry')
  expect(written).toContain('github.com/example/pantry')
})

it('shows what is left and asks the lead', async () => {
  open('/coding/projects/project-1')
  expect((await screen.findByRole('link', { name: '#12' })).getAttribute('href')).toBe(
    'https://git.example.com/garden/12',
  )
  expect(screen.getByText('checks failed')).toBeTruthy()
  // The first read asks for what is new since the last visit, which then ends.
  expect(sent('GetCodingProject')[0]).toEqual({ project: 'project-1', since: null, isKeptWorkEnough: true })
  await waitFor(() => expect(sent('MarkCodingProjectLooked')).toHaveLength(1))
  fireEvent.click(screen.getByRole('button', { name: "What's left?" }))
  await waitFor(() => expect(sent('AskCodingLead')).toEqual([{ project: 'project-1', text: "What's left?" }]))
  // Read again after asking, for the same visit.
  await waitFor(() =>
    expect(sent('GetCodingProject')).toContainEqual({
      project: 'project-1',
      since: '2026-05-04T08:00:00Z',
      isKeptWorkEnough: true,
    }),
  )
  expect(sent('MarkCodingProjectLooked')).toHaveLength(1)
})

it('holds the project page until its first read, then opens immediately from a kept read', () => {
  open('/coding/projects/first-visit')
  expect(screen.getAllByRole('status', { name: 'loading…' }).length).toBeGreaterThan(0)
  expect(screen.queryByText('Since you last looked')).toBeNull()
  cleanup()

  rememberCodingProject(
    'kept-visit',
    {
      ...projectSettings,
      teamProject,
      sinceAt: NOW,
      workItems: [],
      workFailures: [],
      isWorkTruncated: false,
      metGoalSessionNames: [],
      answeredPromptCount: 0,
      leadWaitingCount: 1,
    },
    team,
  )
  open('/coding/projects/kept-visit')
  expect(screen.getByText('Since you last looked')).toBeTruthy()
})

it('keeps an unread preview visible while read-ahead is due again', async () => {
  const fetchedAt = Date.now()
  rememberCodingProject(
    'stale-preview',
    {
      ...projectSettings,
      teamProject,
      sinceAt: NOW,
      workItems: [],
      workFailures: [],
      isWorkTruncated: false,
      metGoalSessionNames: [],
      answeredPromptCount: 0,
      leadWaitingCount: 1,
    },
    team,
  )
  vi.spyOn(Date, 'now').mockReturnValue(fetchedAt + 61_000)
  open('/coding/projects/stale-preview')
  expect(screen.getByText('Since you last looked')).toBeTruthy()
  expect(await screen.findByRole('link', { name: '#12' })).toBeTruthy()
})

it('waits for a fresh read after an unread preview is ten minutes old', () => {
  const fetchedAt = Date.now()
  rememberCodingProject(
    'expired-preview',
    {
      ...projectSettings,
      teamProject,
      sinceAt: NOW,
      workItems: [],
      workFailures: [],
      isWorkTruncated: false,
      metGoalSessionNames: [],
      answeredPromptCount: 0,
      leadWaitingCount: 1,
    },
    team,
  )
  vi.spyOn(Date, 'now').mockReturnValue(fetchedAt + 10 * 60_000 + 1)
  open('/coding/projects/expired-preview')
  expect(screen.getAllByRole('status', { name: 'loading…' }).length).toBeGreaterThan(0)
  expect(screen.queryByText('Since you last looked')).toBeNull()
})

it('keeps the merged list and its since moment on a return to the project', async () => {
  const mergedItem: TeamWorkItem = {
    teamWorkState: 'merged',
    itemLabel: '#33',
    itemTitle: 'Finish the gate',
    itemUrl: 'https://git.example.com/garden/33',
    isChange: true,
    isDraft: false,
    hasConflict: false,
    changeChecksState: '',
    updatedAt: NOW,
    mergedAt: NOW,
    sessionName: '',
    computerName: '',
    paneId: '',
  }
  const projectRead: CodingProjectRead = {
    ...projectSettings,
    teamProject,
    sinceAt: NOW,
    workItems: [mergedItem],
    workFailures: [],
    isWorkTruncated: false,
    metGoalSessionNames: [],
    answeredPromptCount: 0,
    leadWaitingCount: 1,
  }
  const openedAt = Date.now()
  rememberCodingProject('return-visit', projectRead, team, true, NOW)
  vi.spyOn(Date, 'now').mockReturnValue(openedAt + 9 * 60_000)
  execute.mockImplementation(async (document, variables = {}) => {
    answered.push({ document, variables })
    if (document === CODING_TEAM_DOCUMENTS.GetCodingProject)
      return {
        GetCodingProject: {
          ...projectRead,
          workItems: variables.since === NOW ? [mergedItem] : [],
        },
      } as never
    if (document === CODING_TEAM_DOCUMENTS.GetCodingTeam) return { GetCodingTeam: team } as never
    return { MarkCodingProjectLooked: true } as never
  })
  open('/coding/projects/return-visit')
  expect(screen.getByRole('link', { name: '#33' })).toBeTruthy()
  await act(async () => {
    await Promise.resolve()
  })
  expect(sent('GetCodingProject')[0]).toEqual({ project: 'return-visit', since: NOW, isKeptWorkEnough: true })
  expect(screen.getByRole('link', { name: '#33' })).toBeTruthy()
  expect(sent('MarkCodingProjectLooked')).toHaveLength(0)
})

it('lists the project page in the order it is read, with what is merged and left in tables', async () => {
  const item: TeamWorkItem = {
    teamWorkState: 'open',
    itemLabel: '#34',
    itemTitle: 'Water the beds',
    itemUrl: 'https://git.example.com/garden/34',
    isChange: true,
    isDraft: true,
    hasConflict: false,
    changeChecksState: 'failed',
    updatedAt: NOW,
    mergedAt: null,
    sessionName: 'Hedges',
    computerName: 'maple',
    paneId: 'w1:p2',
  }
  const workItems: TeamWorkItem[] = [
    {
      ...item,
      teamWorkState: 'merged',
      itemLabel: '#33',
      itemTitle: 'Finish the gate',
      itemUrl: 'https://git.example.com/garden/33',
      isDraft: false,
      changeChecksState: '',
      mergedAt: NOW,
    },
    item,
    ...Array.from({ length: 9 }, (_, index): TeamWorkItem => ({
      ...item,
      teamWorkState: 'not_started',
      itemLabel: `#${50 + index}`,
      itemUrl: `https://git.example.com/garden/${50 + index}`,
      isDraft: false,
      changeChecksState: '',
    })),
  ]
  const projectRead: CodingProjectRead = {
    ...projectSettings,
    teamProject,
    sinceAt: NOW,
    workItems,
    workFailures: [],
    isWorkTruncated: false,
    metGoalSessionNames: [],
    answeredPromptCount: 0,
    leadWaitingCount: 1,
  }
  rememberCodingProject('in-order', projectRead, team, true, NOW)
  execute.mockImplementation(async (document) => {
    if (document === CODING_TEAM_DOCUMENTS.GetCodingProject) return { GetCodingProject: projectRead } as never
    if (document === CODING_TEAM_DOCUMENTS.GetCodingTeam) return { GetCodingTeam: team } as never
    return { MarkCodingProjectLooked: true } as never
  })
  open('/coding/projects/in-order')
  const headings = screen.getAllByRole('heading', { level: 3 }).map((heading) => heading.textContent)
  const order = ['Sessions', 'Ask the lead', 'Since you last looked', 'What is left']
  expect(headings.filter((heading) => order.includes(heading ?? ''))).toEqual(order)
  const merged = screen.getByRole('table', { name: 'Since you last looked' })
  expect(
    within(merged)
      .getAllByRole('columnheader')
      .map((cell) => cell.textContent),
  ).toEqual(['Number', 'Title', 'Session', 'Merged'])
  const left = screen.getByRole('table', { name: 'What is left' })
  const row = within(left).getByRole('link', { name: '#34' }).closest('tr') as HTMLElement
  expect(within(row).getByText('Water the beds')).toBeTruthy()
  expect(within(row).getByRole('link', { name: 'Hedges' })).toBeTruthy()
  expect(row.querySelector('time')?.getAttribute('dateTime')).toBe(new Date(NOW).toISOString())
  expect(within(left).queryByRole('link', { name: '#58' })).toBeNull()
  fireEvent.click(within(left).getByRole('button', { name: 'Show all 9' }))
  expect(within(left).getByRole('link', { name: '#58' })).toBeTruthy()
})

it('draws a bar for a session that says how far it is, and none for one that does not', async () => {
  const drawn = render(
    <TranslationProvider>
      <MemoryRouter>
        <ToastProvider>
          <SessionsTable
            sessions={[
              sessionOf({ progressFraction: 0.6, progressText: 'Raking the third bed' }),
              sessionOf({ paneId: 'w1:p2', sessionName: 'Hedges' }),
            ]}
            observedAt={NOW}
            onChanged={() => undefined}
          />
        </ToastProvider>
      </MemoryRouter>
    </TranslationProvider>,
  )
  const bar = await drawn.findByRole('progressbar', { name: 'Progress: 60%' })
  expect(bar.getAttribute('value')).toBe('60')
  expect(drawn.getByText('Raking the third bed')).toBeTruthy()
  expect(drawn.getAllByRole('progressbar')).toHaveLength(1)
})

it('opens a session for a project without typing its folder', async () => {
  open('/coding/projects/project-1')
  fireEvent.click(await screen.findByRole('button', { name: 'Open a session' }))
  const dialog = await screen.findByRole('dialog')
  expect(within(dialog).queryByLabelText('Directory')).toBeNull()
  fireEvent.change(within(dialog).getByLabelText('Coding agent'), { target: { value: 'codex' } })
  fireEvent.click(within(dialog).getByRole('button', { name: 'Open a session' }))
  await waitFor(() =>
    expect(answered.filter((each) => each.document === OPEN_CODING_SESSION_DOCUMENT)).toEqual([
      {
        document: OPEN_CODING_SESSION_DOCUMENT,
        variables: {
          project: 'project-1',
          computer: 'maple',
          directory: '~/garden',
          codingAgentKind: 'codex',
          agentName: null,
          shouldSkipPermissions: false,
        },
      },
    ]),
  )
})

it('asks for a folder only when it is another one', async () => {
  open('/coding/projects/project-1')
  fireEvent.click(await screen.findByRole('button', { name: 'Open a session' }))
  const dialog = await screen.findByRole('dialog')
  fireEvent.change(within(dialog).getByLabelText('Folder'), { target: { value: '2' } })
  expect(within(dialog).getByLabelText('Directory')).toBeTruthy()
  expect(within(dialog).getByRole<HTMLButtonElement>('button', { name: 'Open a session' }).disabled).toBe(true)
})

it('retires a session once asked twice, and keeps it open on second thoughts', async () => {
  const table = (session: TeamSession) => (
    <TranslationProvider>
      <MemoryRouter>
        <ToastProvider>
          <SessionsTable sessions={[session]} observedAt={NOW} onChanged={() => undefined} />
        </ToastProvider>
      </MemoryRouter>
    </TranslationProvider>
  )
  const drawn = render(table(sessionOf({ sessionName: 'Hedges' })))
  fireEvent.click(await drawn.findByRole('button', { name: 'Session actions' }))
  fireEvent.click(screen.getByRole('menuitem', { name: 'Retire' }))
  const dialog = await screen.findByRole('alertdialog')
  expect(sent('RetireCodingSession')).toEqual([])
  fireEvent.click(within(dialog).getByRole('button', { name: 'Retire' }))
  await waitFor(() => expect(sent('RetireCodingSession')).toHaveLength(1))
  drawn.rerender(table(sessionOf({ sessionName: 'Hedges', retiringAssignmentId: 'assignment-1' })))
  fireEvent.click(await drawn.findByRole('button', { name: 'Keep open' }))
  await waitFor(() => expect(sent('CancelCodingAssignment')).toEqual([{ assignmentId: 'assignment-1' }]))
  drawn.rerender(table(sessionOf({ isLead: true })))
  expect(drawn.queryByRole('button', { name: 'Retire' })).toBeNull()
})

it('says on a session what it works on next, and takes it back', async () => {
  const assignment: CodingAssignment = {
    id: 'assignment-7',
    computerName: 'maple',
    paneId: 'w1:p1',
    paneName: 'garden · 1',
    taskName: 'Autumn beds',
    goalText: 'Plant the garlic before the first frost.',
    instructionText: 'Start with the bed at the wall.',
    sourcePaneName: '',
    assignmentStatus: 'waiting_for_idle',
    failureText: '',
    createdAt: NOW,
  }
  const table = (assignments: CodingAssignment[]) => (
    <TranslationProvider>
      <MemoryRouter>
        <ToastProvider>
          <SessionsTable
            sessions={[sessionOf({ sessionName: 'Hedges' }), sessionOf({ paneId: 'w1:p2', sessionName: 'Pond' })]}
            assignments={assignments}
            observedAt={NOW}
            onChanged={() => undefined}
          />
        </ToastProvider>
      </MemoryRouter>
    </TranslationProvider>
  )
  const drawn = render(table([assignment, { ...assignment, id: 'assignment-8', assignmentStatus: 'sent' }]))
  const line = await drawn.findByText('Next: Plant the garlic before the first frost.')
  expect(within(line.closest('tr')!).getByText('Hedges')).toBeTruthy()
  fireEvent.click(drawn.getAllByRole('button', { name: 'Session actions' })[0])
  fireEvent.click(screen.getByRole('menuitem', { name: 'What is next' }))
  const dialog = await screen.findByRole('dialog', { name: 'Autumn beds' })
  expect(within(dialog).getByText('Start with the bed at the wall.')).toBeTruthy()
  expect(sent('CancelCodingAssignment')).toEqual([])
  fireEvent.click(within(dialog).getByRole('button', { name: 'Take it back' }))
  await waitFor(() => expect(sent('CancelCodingAssignment')).toEqual([{ assignmentId: 'assignment-7' }]))

  drawn.rerender(table([{ ...assignment, assignmentStatus: 'failed', failureText: 'The session is gone.' }]))
  const failure = drawn.getByText('Could not be given: Plant the garlic before the first frost. · The session is gone.')
  expect(failure.className).toContain('warn')
})

it('asks whether work builds on what the session did before', async () => {
  const drawn = render(
    <TranslationProvider>
      <MemoryRouter>
        <ToastProvider>
          <AssignWorkDialog
            team={{
              ...team,
              projects: [],
              otherSessions: [
                sessionOf({ sessionName: 'Hedges', lastAgentText: 'The hedge is cut.', herdrSessionState: 'idle' }),
              ],
            }}
            start={{ targetKey: 'maple/w1:p1' }}
            onDone={() => undefined}
            onClose={() => undefined}
          />
        </ToastProvider>
      </MemoryRouter>
    </TranslationProvider>,
  )
  const submit = () => drawn.getByRole('button', { name: 'Assign' }) as HTMLButtonElement
  expect(drawn.queryByRole('radio', { name: /Start fresh/ })).toBeNull()
  fireEvent.change(drawn.getByLabelText('Goal'), { target: { value: 'The pond holds water.' } })
  expect(submit().disabled).toBe(true)
  fireEvent.click(drawn.getByRole('radio', { name: /Build on that work/ }))
  expect(submit().disabled).toBe(false)
  fireEvent.click(drawn.getByRole('radio', { name: /Start fresh/ }))
  expect(submit().disabled).toBe(true)
  fireEvent.change(drawn.getByLabelText('Name of the task'), { target: { value: 'Pond' } })
  fireEvent.click(submit())
  await waitFor(() =>
    expect(sent('AssignCodingWork')).toEqual([
      expect.objectContaining({ taskName: 'Pond', goalText: 'The pond holds water.', codingWorkStart: 'fresh' }),
    ]),
  )
})

it('opens the project inbox without acknowledging reports for the lead', async () => {
  open('/coding/projects/project-1')
  const link = await screen.findByRole('link', { name: /Messages to the lead/ })
  expect(link.textContent).toContain('1 waiting')
  expect(sent('CodingLeadInbox')).toHaveLength(0)
  fireEvent.click(link)
  expect(await screen.findByRole('row', { name: /Paths.*Open the gate.*Waiting/ })).toBeTruthy()
  expect(screen.getByRole('row', { name: /Lights.*The lamps are ready.*Told.*Urgent/ })).toBeTruthy()
  expect(sent('CodingLeadInbox')).toEqual([{ project: 'project-1' }])
  expect(sent('AskCodingLead')).toHaveLength(0)
})

it('opens the limiting window and reads the forecast at its endpoint', async () => {
  const observedAt = new Date(Date.parse(NOW) - 60 * 60_000).toISOString()
  const projectedAt = new Date(Date.parse(NOW) - 30 * 60_000).toISOString()
  teamAnswered = { ...team, accounts: [{ ...team.accounts[0], usageWindows: [{
    windowMinutes: 300, usedPercent: 94, resetsAt: NOW, hasReset: false,
    forecast: { observedAt, projectedAt, projectedPercent: 100, isFirst: true, isStale: false, isAverage: true,
      isWarning: true, samples: [{ observedAt, usedPercent: 94 }] },
  }] }] }
  open('/coding')
  const link = await screen.findByRole('link', { name: /Used up around.*Average since reset/ })
  expect(sent('GetCodingAccount')).toHaveLength(0)
  expect(CODING_TEAM_DOCUMENTS.GetCodingTeam).not.toMatch(/\bsamples\b/)
  expect(CODING_TEAM_DOCUMENTS.GetCodingAccount).toMatch(/\bsamples\b/)
  fireEvent.click(link)
  const graph = await screen.findByRole('slider')
  expect(sent('GetCodingAccount')).toEqual([{ accountKey: 'one' }])
  expect(graph.getAttribute('aria-valuetext')).toContain('94% used')
  fireEvent.keyDown(graph, { key: 'End' })
  expect(graph.getAttribute('aria-valuetext')).toContain('100% projected')
  fireEvent.keyDown(graph, { key: 'ArrowLeft' })
  expect(graph.getAttribute('aria-valuetext')).toContain('94% used')
})

it('saves immediate lead delivery as zero minutes', async () => {
  open('/coding/projects/project-1')
  fireEvent.click(await screen.findByRole('button', { name: 'Project actions' }))
  fireEvent.click(await screen.findByRole('menuitem', { name: 'Settings' }))
  const interval = screen.getByRole('spinbutton', { name: /Minutes between reports/ })
  fireEvent.change(interval, { target: { value: '0' } })
  fireEvent.click(screen.getByRole('button', { name: 'Save' }))
  await waitFor(() => expect(sent('SaveCodingProject')).toEqual([{ project: 'project-1', leadMessageMinutes: 0 }]))
})

it('shows the age of a stale reading and never draws a projection for it', async () => {
  const observedAt = new Date(Date.now() - 8 * 3600_000).toISOString()
  const resetsAt = new Date(Date.now() + 2 * 3600_000).toISOString()
  teamAnswered = { ...team, accounts: [{ ...team.accounts[0], usageWindows: [{
    windowMinutes: 10080, usedPercent: 70, resetsAt, hasReset: false,
    forecast: { observedAt, projectedAt: resetsAt, projectedPercent: 70, isFirst: true, isStale: true, isAverage: false,
      isWarning: false, samples: [{ observedAt, usedPercent: 70 }] },
  }] }] }
  open('/coding/accounts?account=one')
  expect(await screen.findByText('Last reading 8 hours ago')).toBeTruthy()
  const graph = screen.getByRole('slider')
  fireEvent.keyDown(graph, { key: 'End' })
  expect(graph.getAttribute('aria-valuetext')).toContain('70% used')
  expect(graph.querySelector('[stroke-dasharray]')).toBeNull()
})

it('keeps a stopped account readable when no usage windows were returned', async () => {
  teamAnswered = { ...team, accounts: [{ ...team.accounts[0], usageWindows: [], isUsedUp: true, usedUpUntil: NOW }] }
  open('/coding/accounts?account=one')
  expect(await screen.findByText(/^stopped until /)).toBeTruthy()
  expect(screen.queryByRole('slider')).toBeNull()
})

it('groups ready changes first with the full commit on hover and its proof', async () => {
  open('/coding/projects/project-1')
  const work = within(await screen.findByRole('table', { name: 'What is left' }))
  expect(work.getAllByRole('link').map((link) => link.textContent)).toEqual(['#13', '#12'])
  expect(work.getByText('a7a7a7a7a').title).toBe('a7'.repeat(20))
  expect(work.getByText('The soil drains.')).toBeTruthy()
})

it.each([false, true])('requires a choice to apply or dismiss the suggested move (dismiss %s)', async (isDismissed) => {
  suggestions = [move]
  open('/coding/projects/project-1')
  const advice = within(await screen.findByRole('region', { name: 'Team suggestions' }))
  expect(advice.getByText('Moving · Gate, Lead')).toBeTruthy()
  expect(advice.getByText('Waiting for room · Paths')).toBeTruthy()
  expect(advice.getByText('Paused until reset · Pond')).toBeTruthy()
  expect(advice.getByText(/Atrium will use about 86%/)).toBeTruthy()
  expect(sent('ApplyCodingSuggestion')).toHaveLength(0)
  fireEvent.click(advice.getByRole('button', { name: isDismissed ? 'Dismiss' : 'Move work' }))
  await waitFor(() => expect(sent('ApplyCodingSuggestion')).toEqual([{ project: project.id, suggestionId: 'move', isDismissed }]))
})

it('keeps the forecast visible and the figures behind Why until expanded', async () => {
  suggestions = [move]
  open('/coding/projects/project-1')
  const advice = within(await screen.findByRole('region', { name: 'Team suggestions' }))
  const why = advice.getByText('Why')
  const details = why.closest('details')!
  expect(details.open).toBe(false)
  expect(details.contains(advice.getByText(/Used up around/))).toBe(false)
  expect(details.contains(advice.getByText(/Atrium will use about 86%/))).toBe(false)
  fireEvent.click(why)
  expect(details.open).toBe(true)
  expect(within(details).getByText(/2 working · 1 idle · 3 open changes · 4 waiting/)).toBeTruthy()
  expect(within(details).getByText('Orchard · 95% used')).toBeTruthy()
  expect(within(details).getByText('birch · CPU 33% · Memory 42% · 80 GB free')).toBeTruthy()
  expect(sent('ApplyCodingSuggestion')).toHaveLength(0)
})

it('shows a used up account without offering a move when no session fits', async () => {
  suggestions = [{ ...move, isUsedUp: true, targetAccountLabel: '', sessionNames: [] }]
  open('/coding/projects/project-1')
  const advice = within(await screen.findByRole('region', { name: 'Team suggestions' }))
  expect(advice.getByText(/without a handoff note/)).toBeTruthy()
  expect(advice.queryByRole('button', { name: 'Move work' })).toBeNull()
})

it('sends an explicit empty list to stop suggesting every account', async () => {
  open('/coding/projects/project-1')
  fireEvent.click(await screen.findByRole('button', { name: 'Project actions' }))
  fireEvent.click(await screen.findByRole('menuitem', { name: 'Settings' }))
  const choice = await screen.findByRole<HTMLInputElement>('checkbox', { name: 'Orchard' })
  const lead = within(screen.getByRole('dialog')).getByText('Lead')
  expect(lead.compareDocumentPosition(choice) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  expect(choice.checked).toBe(true)
  fireEvent.click(choice)
  fireEvent.click(screen.getByRole('button', { name: 'Save' }))
  await waitFor(() => expect(sent('SaveCodingProject')).toEqual([{ project: project.id, allowedAccountKeys: [] }]))
})

it('shows the tool notice and requires a note before starting the lead afresh', async () => {
  open('/coding/projects/project-1')
  fireEvent.click(await screen.findByRole('button', { name: 'Project actions' }))
  fireEvent.click(await screen.findByRole('menuitem', { name: 'Start the lead afresh' }))
  const dialog = within(await screen.findByRole('dialog'))
  expect(dialog.getByText(projectSettings.freshStartNotice)).toBeTruthy()
  const submit = dialog.getByRole<HTMLButtonElement>('button', { name: 'Start fresh' })
  expect(submit.disabled).toBe(true)
  const noteText = 'Check the gate before planting.'
  fireEvent.change(dialog.getByRole('textbox'), { target: { value: noteText } })
  fireEvent.click(submit)
  await waitFor(() => expect(sent('FreshStartCodingLead')).toEqual([{ project: project.id, noteText }]))
  expect(await screen.findByText(/New conversation queued/)).toBeTruthy()
})

it.each([['open', 'Open a session'], ['retire', 'Retire']] as const)('requests the suggested %s only on press', async (suggestionKind, button) => {
  suggestions = [{ ...move, suggestionKind, suggestionId: suggestionKind, sessionNames: ['Bench'], isUrgent: false }]
  open('/coding/projects/project-1')
  const advice = within(await screen.findByRole('region', { name: 'Team suggestions' }))
  expect(sent('ApplyCodingSuggestion')).toHaveLength(0)
  fireEvent.click(advice.getByRole('button', { name: button }))
  await waitFor(() => expect(sent('ApplyCodingSuggestion')).toEqual([{ project: project.id, suggestionId: suggestionKind, isDismissed: false }]))
})

it('hides the entire suggestions card when the project has enough sessions', async () => {
  suggestions = [{ ...move, suggestionKind: 'none', accountLabel: '', isUrgent: false }]
  open('/coding/projects/project-1')
  await screen.findByRole('table', { name: 'What is left' })
  expect(screen.queryByRole('region', { name: 'Team suggestions' })).toBeNull()
})
