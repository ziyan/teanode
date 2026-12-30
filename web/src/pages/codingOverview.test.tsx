import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, expect, it, vi } from 'vitest'

import { graphql } from '../api'
import { CodingAccountsOverview, ProjectActivityGraph } from '../components/codingStatus'
import { CODING_TEAM_DOCUMENTS } from '../components/codingTeam'
import { HERDR_DOCUMENTS } from '../components/herdrSessions'
import { ToastProvider } from '../components/toast'
import { TranslationProvider } from '../i18n/i18n'
import { CodingPage } from './coding'
import { CodingTeamPage } from './codingTeam'

vi.mock('../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api')>()),
  graphql: vi.fn(),
}))

afterEach(cleanup)

it.each([
  ['week low', 25, 91, false, true, 'week'],
  ['five hours low', 94, 40, false, true, 'short'],
  ['both exhausted', 100, 100, true, false, 'week'],
  ['used up until', 100, 100, true, true, 'until'],
  ['nearly equal', 90.1, 90.2, false, false, 'week'],
] as const)('shows the local recovery day and time for %s', (_, shortUsed, weekUsed, isUsedUp, hasUntil, expected) => {
  const today = new Date()
  const short = new Date(today.getFullYear(), today.getMonth(), today.getDate(), 18, 15)
  const week = new Date(today.getFullYear(), today.getMonth(), today.getDate() + 3, 12, 30)
  const until = new Date(today.getFullYear(), today.getMonth(), today.getDate() + 7, 9, 45)
  render(
    <TranslationProvider>
      <MemoryRouter>
        <CodingAccountsOverview
          accounts={[
            {
              accountKey: 'paint',
              codingAgentKind: 'codex',
              accountEmail: '',
              organizationName: '',
              planName: '',
              computerNames: [],
              sessionCount: 0,
              isUsageLow: true,
              isUsedUp,
              usedUpUntil: hasUntil ? until.toISOString() : null,
              usageWindows: [
                { windowMinutes: 300, usedPercent: shortUsed, resetsAt: short.toISOString(), hasReset: false },
                { windowMinutes: 10080, usedPercent: weekUsed, resetsAt: week.toISOString(), hasReset: false },
              ],
            },
          ]}
        />
      </MemoryRouter>
    </TranslationProvider>,
  )
  const recovery = { short, week, until }[expected]
  const day: Intl.DateTimeFormatOptions =
    expected === 'short' ? {} : expected === 'week' ? { weekday: 'short' } : { month: 'short', day: 'numeric' }
  const label = screen.getByTitle(/^back /)
  expect(label.title).toBe('back ' + recovery.toLocaleTimeString('en', { ...day, hour: 'numeric', minute: '2-digit' }))
  expect(label.textContent).toBe('back ' + recovery.toLocaleTimeString('en', { ...day, hour: 'numeric' }))
})

it('places two merges in the final half hour at their respective times', () => {
  const { container } = render(
    <TranslationProvider>
      <ProjectActivityGraph
        activity={{
          activityStartsAt: new Date(0).toISOString(),
          activityStepMinutes: 30,
          workingSessionCounts: Array(48).fill(2),
          mergedAts: [1414, 1436].map((minutes) => new Date(minutes * 60_000).toISOString()),
        }}
      />
    </TranslationProvider>,
  )
  const markers = container.querySelectorAll<HTMLElement>('.project-status-merge')
  expect(markers).toHaveLength(2)
  expect(parseFloat(markers[0].style.left)).toBeCloseTo((1414 / 1440) * 100)
  expect(parseFloat(markers[1].style.left)).toBeCloseTo((1436 / 1440) * 100)
})

it('returns to the project cards from a session opened there', async () => {
  const session = {
    computer: 'desk',
    paneId: 'w1:p1',
    paneName: 'Sketch',
    codingAgentKind: 'codex',
    codingSessionId: 'draft',
    herdrSessionState: 'working',
    herdrAgentStatus: 'working',
    paneTitle: '',
    workingDirectory: '',
    transcriptPath: '',
    isWatched: false,
  }
  const teamProject = {
    project: { id: 'studio', projectName: 'Studio', factRows: [] },
    sessions: [
      {
        computerName: session.computer,
        paneId: session.paneId,
        sessionName: session.paneName,
        herdrSessionState: session.herdrSessionState,
        isLead: false,
      },
    ],
    shownQuestions: [],
  }
  vi.mocked(graphql).mockImplementation(async (document) => {
    if (document === CODING_TEAM_DOCUMENTS.GetCodingTeam)
      return {
        GetCodingTeam: {
          projects: [teamProject],
          computers: [{ computerName: session.computer, isAnswering: true }],
          accounts: [],
          assignments: [],
          otherSessions: [],
          waitingQuestionCount: 0,
        },
      }
    if (document === CODING_TEAM_DOCUMENTS.GetCodingProject)
      return { GetCodingProject: { teamProject, sinceAt: new Date(0).toISOString() } }
    if (document === HERDR_DOCUMENTS.ListAgentHerdrSessions)
      return { ListAgentHerdrSessions: { computerNames: ['desk'], failedComputerNames: [], sessions: [session] } }
    if (document === HERDR_DOCUMENTS.ReadAgentHerdrScreen)
      return { ReadAgentHerdrScreen: { herdrSession: session, screenText: 'busy' } }
    return { ReadAgentHerdrSession: { herdrSession: session, turns: [], isTruncated: false } }
  })
  render(
    <TranslationProvider>
      <ToastProvider>
        <MemoryRouter initialEntries={['/coding']}>
          <Routes>
            <Route path="/coding" element={<CodingTeamPage />} />
            <Route path="/coding/sessions" element={<CodingPage />} />
          </Routes>
        </MemoryRouter>
      </ToastProvider>
    </TranslationProvider>,
  )
  fireEvent.click(await screen.findByRole('button', { name: /Sketch/ }))
  fireEvent.click(await screen.findByRole('button', { name: 'Show the screen' }))
  await screen.findByText('busy')
  fireEvent.click(await screen.findByRole('button', { name: /^Back\b/ }))
  expect(await screen.findByRole('button', { name: 'Studio' })).toBeTruthy()
})
